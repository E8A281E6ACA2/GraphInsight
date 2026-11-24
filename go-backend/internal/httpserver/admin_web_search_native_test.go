package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type fakeWebSearchStore struct {
	mu           sync.Mutex
	providers    map[string]adminstore.WebSearchProviderItem
	probeTargets map[string]adminstore.WebSearchProbeTarget
	lastUpdate   map[string]adminstore.WebSearchTestResultUpdate
}

func newFakeWebSearchStore() *fakeWebSearchStore {
	return &fakeWebSearchStore{
		providers:    make(map[string]adminstore.WebSearchProviderItem),
		probeTargets: make(map[string]adminstore.WebSearchProbeTarget),
		lastUpdate:   make(map[string]adminstore.WebSearchTestResultUpdate),
	}
}

func (f *fakeWebSearchStore) ListWebSearchProviders(_ context.Context) ([]adminstore.WebSearchProviderItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]adminstore.WebSearchProviderItem, 0, len(f.providers))
	for _, p := range f.providers {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeWebSearchStore) GetWebSearchProvider(_ context.Context, uid string) (adminstore.WebSearchProviderItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.providers[uid]
	if !ok {
		return adminstore.WebSearchProviderItem{}, adminstore.ErrWebSearchNotFound
	}
	return p, nil
}

func (f *fakeWebSearchStore) GetWebSearchProbeTarget(_ context.Context, uid string) (adminstore.WebSearchProbeTarget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.probeTargets[uid]
	if !ok {
		return adminstore.WebSearchProbeTarget{}, adminstore.ErrWebSearchNotFound
	}
	return t, nil
}

func (f *fakeWebSearchStore) CreateWebSearchProviderWithAudit(_ context.Context, req adminstore.WebSearchCreateRequest, _ adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := adminstore.WebSearchProviderItem{
		ID:           int64(len(f.providers) + 1),
		ProviderUID:  req.ProviderUID,
		Name:         req.Name,
		ProviderType: req.ProviderType,
		BaseURL:      req.BaseURL,
		APIKeyMasked: adminstore.MaskModelAPIKey(req.APIKey),
		HasAPIKey:    strings.TrimSpace(req.APIKey) != "",
		IsDefault:    req.IsDefault,
		IsEnabled:    true,
	}
	f.providers[req.ProviderUID] = item
	f.probeTargets[req.ProviderUID] = adminstore.WebSearchProbeTarget{
		ProviderUID:  req.ProviderUID,
		Name:         req.Name,
		ProviderType: req.ProviderType,
		BaseURL:      req.BaseURL,
		PlainAPIKey:  req.APIKey,
		IsEnabled:    true,
	}
	return item, nil
}

func (f *fakeWebSearchStore) UpdateWebSearchProviderWithAudit(_ context.Context, uid string, req adminstore.WebSearchUpdateRequest, _ adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.providers[uid]
	if !ok {
		return adminstore.WebSearchProviderItem{}, adminstore.ErrWebSearchNotFound
	}
	if req.Name != nil {
		item.Name = *req.Name
	}
	f.providers[uid] = item
	return item, nil
}

func (f *fakeWebSearchStore) DeleteWebSearchProviderWithAudit(_ context.Context, uid string, _ adminstore.ModelAuditContext) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.providers[uid]; !ok {
		return adminstore.ErrWebSearchNotFound
	}
	delete(f.providers, uid)
	delete(f.probeTargets, uid)
	return nil
}

func (f *fakeWebSearchStore) RecordWebSearchTestWithAudit(_ context.Context, uid string, upd adminstore.WebSearchTestResultUpdate, _ adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.providers[uid]
	if !ok {
		return adminstore.WebSearchProviderItem{}, adminstore.ErrWebSearchNotFound
	}
	st := upd.TestStatus
	lat := upd.LatencyMS
	item.LastTestStatus = &st
	item.LastTestLatencyMS = &lat
	f.providers[uid] = item
	f.lastUpdate[uid] = upd
	return item, nil
}

func TestAdminWebSearchNativeAuthzAndSSRFProbe(t *testing.T) {
	secret := "stage16-websearch-http-secret"
	cfg := config.Config{
		AdminSecretKey:             secret,
		RBACEnable:                 true,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	authzStore := newFakeModelAuthzAndStore()
	wsStore := newFakeWebSearchStore()
	logger := slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil))
	handler := buildAdminWebSearchHandler(cfg, logger, authzStore, authzStore, wsStore, authzStore)

	tok := issueVersionedTestJWT(t, "ops@example.invalid", 1, 1, secret)

	// 1. Scope leak rejected with 400 INVALID_SCOPE
	reqScope := httptest.NewRequest(http.MethodGet, webSearchCanonicalPath+"?kb_id=kb-1", nil)
	reqScope.Header.Set("Authorization", "Bearer "+tok)
	recScope := httptest.NewRecorder()
	handler(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d", recScope.Code)
	}

	// 2. Non-global 403 + rejection audit
	authzStore.mu.Lock()
	authzStore.authOutcome = adminstore.ConfigGlobalAuthzDenied
	authzStore.mu.Unlock()
	reqDeny := httptest.NewRequest(http.MethodGet, webSearchCanonicalPath, nil)
	reqDeny.Header.Set("Authorization", "Bearer "+tok)
	recDeny := httptest.NewRecorder()
	handler(recDeny, reqDeny)
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recDeny.Code)
	}
	authzStore.mu.Lock()
	authzStore.authOutcome = adminstore.ConfigGlobalAuthzAllowed
	authzStore.mu.Unlock()

	// 3. Create searxng pointing to 127.0.0.1 and verify Phase 1 SSRF probe blocks it with 400
	reqCreate := httptest.NewRequest(http.MethodPost, webSearchCanonicalPath, strings.NewReader(`{
		"provider_uid":"ws-local-ssrf",
		"name":"Local SSRF",
		"provider_type":"searxng",
		"base_url":"http://127.0.0.1:8888/search",
		"api_key":"tvly-secret-token-value-123"
	}`))
	reqCreate.Header.Set("Authorization", "Bearer "+tok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	handler(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), "tvly-secret-token-value-123") {
		t.Fatal("raw API key must never be returned in HTTP response")
	}

	reqProbeSSRF := httptest.NewRequest(http.MethodPost, webSearchRoutePrefix+"ws-local-ssrf/test", nil)
	reqProbeSSRF.Header.Set("Authorization", "Bearer "+tok)
	recProbeSSRF := httptest.NewRecorder()
	handler(recProbeSSRF, reqProbeSSRF)
	if recProbeSSRF.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF block, got %d body=%s", recProbeSSRF.Code, recProbeSSRF.Body.String())
	}

	// 4. Test 3-phase non-blocking probe using customRoundTripper (no real internet access)
	wsStore.mu.Lock()
	wsStore.probeTargets["ws-public-1"] = adminstore.WebSearchProbeTarget{
		ProviderUID:  "ws-public-1",
		Name:         "Public SearXNG",
		ProviderType: "searxng",
		BaseURL:      "https://93.184.216.34/search",
		PlainAPIKey:  "secret-key-xyz-999",
		IsEnabled:    true,
	}
	wsStore.providers["ws-public-1"] = adminstore.WebSearchProviderItem{
		ProviderUID:  "ws-public-1",
		Name:         "Public SearXNG",
		ProviderType: "searxng",
		BaseURL:      "https://93.184.216.34/search",
	}
	wsStore.mu.Unlock()

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"results":[]}`)
			return rec.Result(), nil
		}),
	}
	probeHandler := buildAdminWebSearchHandler(cfg, logger, authzStore, authzStore, wsStore, authzStore, mockClient)
	reqProbeOK := httptest.NewRequest(http.MethodPost, webSearchRoutePrefix+"ws-public-1/test", nil)
	reqProbeOK.Header.Set("Authorization", "Bearer "+tok)
	recProbeOK := httptest.NewRecorder()
	probeHandler(recProbeOK, reqProbeOK)
	if recProbeOK.Code != http.StatusOK {
		t.Fatalf("expected 200 on probe, got %d body=%s", recProbeOK.Code, recProbeOK.Body.String())
	}
	var probeBody map[string]interface{}
	if err := json.Unmarshal(recProbeOK.Body.Bytes(), &probeBody); err != nil {
		t.Fatalf("decode probe body: %v", err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
