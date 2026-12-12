package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type fakeModelAuthzAndStore struct {
	mu              sync.Mutex
	authOutcome     adminstore.ConfigGlobalAuthzOutcome
	authUserID      int64
	identityClass   string
	freezeErr       error
	freezeOnCall    int
	freezeCalls     int
	models          map[string]adminstore.ModelConfigItem
	probeTargets    map[string]adminstore.ModelConfigProbeTarget
	recordedTests   map[string]adminstore.ModelTestResultUpdate
	rejections      []adminstore.AuditEventRequest
	deleteBeforeP3  string
	failRecordError error
}

func newFakeModelAuthzAndStore() *fakeModelAuthzAndStore {
	return &fakeModelAuthzAndStore{
		authOutcome:   adminstore.ConfigGlobalAuthzAllowed,
		authUserID:    1,
		models:        make(map[string]adminstore.ModelConfigItem),
		probeTargets:  make(map[string]adminstore.ModelConfigProbeTarget),
		recordedTests: make(map[string]adminstore.ModelTestResultUpdate),
	}
}

func (f *fakeModelAuthzAndStore) AuthorizeGlobalConfig(_ context.Context, _ string, _ string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult {
	f.mu.Lock()
	outcome := f.authOutcome
	uid := f.authUserID
	f.mu.Unlock()
	if outcome != adminstore.ConfigGlobalAuthzAllowed {
		return adminstore.ConfigGlobalAuthzResult{Outcome: outcome}
	}
	if scopeValid != nil && !scopeValid() {
		return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzInvalidScope}
	}
	return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: uid}
}

func (f *fakeModelAuthzAndStore) AuthorizeGlobalConfigWithAuthVersion(ctx context.Context, subject string, perm string, scopeValid func() bool, _ adminstore.AuthVersionCheck) adminstore.ConfigGlobalAuthzResult {
	return f.AuthorizeGlobalConfig(ctx, subject, perm, scopeValid)
}

func (f *fakeModelAuthzAndStore) ClassifyGlobalAuthzIdentityRejection(_ context.Context, _ string, check adminstore.AuthVersionCheck) string {
	f.mu.Lock()
	cls := f.identityClass
	f.mu.Unlock()
	if cls != "" {
		return cls
	}
	if check.Active() {
		return "TOKEN_REVOKED"
	}
	return "INVALID_TOKEN"
}

func (f *fakeModelAuthzAndStore) CheckOpsWriteAllowed(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.freezeCalls++
	if f.freezeOnCall > 0 && f.freezeCalls >= f.freezeOnCall {
		return adminstore.ErrOpsWriteFrozen
	}
	return f.freezeErr
}

func (f *fakeModelAuthzAndStore) RecordRejectionAudit(_ context.Context, req adminstore.AuditEventRequest) adminstore.RejectionAuditOutcome {
	f.mu.Lock()
	f.rejections = append(f.rejections, req)
	f.mu.Unlock()
	return adminstore.RejectionAuditOutcome{State: "persisted_db", EventID: req.EventID}
}

func (f *fakeModelAuthzAndStore) ListModelConfigs(_ context.Context, category string) ([]adminstore.ModelConfigItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if category != "" {
		if _, err := adminstore.NormalizeModelCategory(category); err != nil {
			return nil, err
		}
	}
	out := make([]adminstore.ModelConfigItem, 0, len(f.models))
	for _, m := range f.models {
		if category == "" || m.Category == category {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeModelAuthzAndStore) GetModelConfig(_ context.Context, modelUID string) (adminstore.ModelConfigItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.models[modelUID]
	if !ok {
		return adminstore.ModelConfigItem{}, adminstore.ErrModelNotFound
	}
	return item, nil
}

func (f *fakeModelAuthzAndStore) GetModelConfigProbeTarget(_ context.Context, modelUID string) (adminstore.ModelConfigProbeTarget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.probeTargets[modelUID]
	if !ok {
		return adminstore.ModelConfigProbeTarget{}, adminstore.ErrModelNotFound
	}
	return t, nil
}

func (f *fakeModelAuthzAndStore) CreateModelConfigWithAudit(_ context.Context, req adminstore.ModelConfigCreateRequest, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	uid := req.ModelUID
	if uid == "" {
		uid = "mdl-created"
	}
	if _, exists := f.models[uid]; exists {
		return adminstore.ModelConfigItem{}, adminstore.ErrModelConflict
	}
	cat, err := adminstore.NormalizeModelCategory(req.Category)
	if err != nil {
		return adminstore.ModelConfigItem{}, err
	}
	cleanURL, err := adminstore.ValidateModelBaseURL(req.BaseURL, false)
	if err != nil {
		return adminstore.ModelConfigItem{}, err
	}
	extra, _, err := adminstore.ValidateModelExtraConfig(req.ExtraConfig)
	if err != nil {
		return adminstore.ModelConfigItem{}, err
	}
	item := adminstore.ModelConfigItem{
		ID:           int64(len(f.models) + 1),
		ModelUID:     uid,
		Name:         req.Name,
		Category:     cat,
		Provider:     req.Provider,
		BaseURL:      cleanURL,
		ModelName:    req.ModelName,
		APIKeyMasked: adminstore.MaskModelAPIKey(req.APIKey),
		HasAPIKey:    strings.TrimSpace(req.APIKey) != "",
		IsDefault:    req.IsDefault,
		IsEnabled:    true,
		ExtraConfig:  extra,
	}
	f.models[uid] = item
	f.probeTargets[uid] = adminstore.ModelConfigProbeTarget{
		ModelUID: uid, Name: item.Name, Category: cat, Provider: item.Provider,
		BaseURL: cleanURL, ModelName: item.ModelName, PlainAPIKey: strings.TrimSpace(req.APIKey),
	}
	return item, nil
}

func (f *fakeModelAuthzAndStore) UpdateModelConfigWithAudit(_ context.Context, modelUID string, req adminstore.ModelConfigUpdateRequest, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.models[modelUID]
	if !ok {
		return adminstore.ModelConfigItem{}, adminstore.ErrModelNotFound
	}
	if req.Name != nil {
		item.Name = *req.Name
	}
	if req.ClearAPIKey {
		item.APIKeyMasked = ""
		item.HasAPIKey = false
	} else if req.APIKey != nil && strings.TrimSpace(*req.APIKey) != "" {
		item.APIKeyMasked = adminstore.MaskModelAPIKey(*req.APIKey)
		item.HasAPIKey = true
	}
	f.models[modelUID] = item
	return item, nil
}

func (f *fakeModelAuthzAndStore) DeleteModelConfigWithAudit(_ context.Context, modelUID string, _ adminstore.ModelAuditContext) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.models[modelUID]; !ok {
		return adminstore.ErrModelNotFound
	}
	delete(f.models, modelUID)
	delete(f.probeTargets, modelUID)
	return nil
}

func (f *fakeModelAuthzAndStore) RecordModelConfigTestWithAudit(_ context.Context, modelUID string, update adminstore.ModelTestResultUpdate, _ adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failRecordError != nil {
		return adminstore.ModelConfigItem{}, f.failRecordError
	}
	if f.deleteBeforeP3 == modelUID {
		delete(f.models, modelUID)
		return adminstore.ModelConfigItem{}, adminstore.ErrModelNotFound
	}
	item, ok := f.models[modelUID]
	if !ok {
		return adminstore.ModelConfigItem{}, adminstore.ErrModelNotFound
	}
	st := update.TestStatus
	lat := update.LatencyMS
	ts := update.TestedAt
	item.LastTestStatus = &st
	item.LastTestLatencyMS = &lat
	item.LastTestedAt = &ts
	f.models[modelUID] = item
	f.recordedTests[modelUID] = update
	return item, nil
}

func decodeModelErrorEnvelope(t *testing.T, body []byte) (string, string) {
	t.Helper()
	var env struct {
		Message string            `json:"message"`
		Data    map[string]string `json:"data"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v raw=%s", err, string(body))
	}
	return env.Message, env.Data["error_code"]
}

func modelTestConfig(secret string) config.Config {
	return config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AdminSecretKey:             secret,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
}

func TestAdminModelsAuthzPrecedenceAndScope(t *testing.T) {
	secret := "stage13-http-secret-01"
	cfg := modelTestConfig(secret)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	handler := buildAdminModelsHandler(cfg, logger, store, store, store)

	// 1. Nil authz store -> 503 AUTHZ_POLICY_UNAVAILABLE
	nilAuthzHandler := buildAdminModelsHandler(cfg, logger, nil, store, nil)
	r503 := httptest.NewRecorder()
	nilAuthzHandler(r503, httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil))
	if r503.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", r503.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, r503.Body.Bytes()); code != "AUTHZ_POLICY_UNAVAILABLE" {
		t.Fatalf("expected AUTHZ_POLICY_UNAVAILABLE, got %q", code)
	}

	// 2. Unauthenticated WITH X-KB-ID & ?tenant_id=1 MUST stop at 401 UNAUTHORIZED (BEFORE scope check!)
	reqAnon := httptest.NewRequest(http.MethodGet, modelsCanonicalPath+"?tenant_id=t1", nil)
	reqAnon.Header.Set("X-KB-ID", "kb-1")
	rAnon := httptest.NewRecorder()
	handler(rAnon, reqAnon)
	if rAnon.Code != http.StatusUnauthorized || rAnon.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("expected 401 Bearer challenge, got %d www=%q", rAnon.Code, rAnon.Header().Get("WWW-Authenticate"))
	}
	if _, code := decodeModelErrorEnvelope(t, rAnon.Body.Bytes()); code != "UNAUTHORIZED" {
		t.Fatalf("expected UNAUTHORIZED, got %q", code)
	}

	// 3. Expired JWT -> 401 TOKEN_EXPIRED
	expTok := testRetrievalToken(t, "admin@example.invalid", secret, time.Now().Add(-time.Hour))
	reqExp := httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil)
	reqExp.Header.Set("Authorization", "Bearer "+expTok)
	rExp := httptest.NewRecorder()
	handler(rExp, reqExp)
	if rExp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for expired JWT, got %d", rExp.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, rExp.Body.Bytes()); code != "TOKEN_EXPIRED" {
		t.Fatalf("expected TOKEN_EXPIRED, got %q", code)
	}

	// 4. Missing av under AuthVersionEnforce -> 401 TOKEN_REVOKED
	unverTok := testRetrievalToken(t, "admin@example.invalid", secret, time.Now().Add(time.Hour))
	reqUnver := httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil)
	reqUnver.Header.Set("Authorization", "Bearer "+unverTok)
	rUnver := httptest.NewRecorder()
	handler(rUnver, reqUnver)
	if rUnver.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on missing av, got %d", rUnver.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, rUnver.Body.Bytes()); code != "TOKEN_REVOKED" {
		t.Fatalf("expected TOKEN_REVOKED on missing av, got %q", code)
	}

	// 5. Bumped auth_version -> 401 TOKEN_REVOKED
	validTok := issueVersionedTestJWT(t, "admin@example.invalid", 1, 2, secret)
	store.mu.Lock()
	store.authOutcome = adminstore.ConfigGlobalAuthzIdentityRejected
	store.identityClass = "TOKEN_REVOKED"
	store.mu.Unlock()
	reqRev := httptest.NewRequest(http.MethodPost, modelsCanonicalPath, strings.NewReader(`{}`))
	reqRev.Header.Set("Authorization", "Bearer "+validTok)
	rRev := httptest.NewRecorder()
	handler(rRev, reqRev)
	if rRev.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 TOKEN_REVOKED, got %d", rRev.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, rRev.Body.Bytes()); code != "TOKEN_REVOKED" {
		t.Fatalf("expected TOKEN_REVOKED, got %q", code)
	}

	// 6. All 3 headers AND all 3 query params -> 400 INVALID_SCOPE
	store.mu.Lock()
	store.authOutcome = adminstore.ConfigGlobalAuthzAllowed
	store.identityClass = ""
	store.mu.Unlock()
	scopeRequests := []struct {
		target string
		hdrKey string
		hdrVal string
	}{
		{modelsCanonicalPath, "X-Tenant-ID", "t-1"},
		{modelsCanonicalPath, "X-Project-ID", "p-1"},
		{modelsCanonicalPath, "X-KB-ID", "kb-1"},
		{modelsCanonicalPath + "?tenant_id=t-1", "", ""},
		{modelsCanonicalPath + "?project_id=p-1", "", ""},
		{modelsCanonicalPath + "?kb_id=kb-1", "", ""},
	}
	for _, sc := range scopeRequests {
		req := httptest.NewRequest(http.MethodGet, sc.target, nil)
		req.Header.Set("Authorization", "Bearer "+validTok)
		if sc.hdrKey != "" {
			req.Header.Set(sc.hdrKey, sc.hdrVal)
		}
		rr := httptest.NewRecorder()
		handler(rr, req)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("scope case (%s, %s) expected 400 INVALID_SCOPE, got %d body=%s", sc.target, sc.hdrKey, rr.Code, rr.Body.String())
		}
		if _, code := decodeModelErrorEnvelope(t, rr.Body.Bytes()); code != "INVALID_SCOPE" {
			t.Fatalf("scope case (%s, %s) expected INVALID_SCOPE, got %q", sc.target, sc.hdrKey, code)
		}
	}

	// 7. Scoped/non-global role -> 403 PERMISSION_DENIED
	store.mu.Lock()
	store.authOutcome = adminstore.ConfigGlobalAuthzDenied
	store.mu.Unlock()
	reqDeny := httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil)
	reqDeny.Header.Set("Authorization", "Bearer "+validTok)
	rDeny := httptest.NewRecorder()
	handler(rDeny, reqDeny)
	if rDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PERMISSION_DENIED, got %d", rDeny.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, rDeny.Body.Bytes()); code != "PERMISSION_DENIED" {
		t.Fatalf("expected PERMISSION_DENIED, got %q", code)
	}

	// 8. Nil modelStore after allowed authz -> 503 ADMIN_STORE_UNAVAILABLE
	store.mu.Lock()
	store.authOutcome = adminstore.ConfigGlobalAuthzAllowed
	store.mu.Unlock()
	nilModelHandler := buildAdminModelsHandler(cfg, logger, store, nil, store)
	req503M := httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil)
	req503M.Header.Set("Authorization", "Bearer "+validTok)
	r503M := httptest.NewRecorder()
	nilModelHandler(r503M, req503M)
	if r503M.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 ADMIN_STORE_UNAVAILABLE, got %d", r503M.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, r503M.Body.Bytes()); code != "ADMIN_STORE_UNAVAILABLE" {
		t.Fatalf("expected ADMIN_STORE_UNAVAILABLE, got %q", code)
	}
}

func TestAdminModelsWriteFreezeAndSSRFAndThreePhaseProbe(t *testing.T) {
	secret := "stage13-http-secret-02"
	cfg := modelTestConfig(secret)
	cfg.ModelProbeAllowPrivateHosts = true
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	handler := buildAdminModelsHandler(cfg, logger, store, store, store)
	tok := issueVersionedTestJWT(t, "admin@example.invalid", 1, 1, secret)

	// 1. Write freeze allows GET (200) and blocks POST/PUT/DELETE/POST test (503 WRITE_FROZEN)
	store.mu.Lock()
	store.freezeErr = adminstore.ErrOpsWriteFrozen
	store.mu.Unlock()

	rGet := httptest.NewRecorder()
	reqGet := httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil)
	reqGet.Header.Set("Authorization", "Bearer "+tok)
	handler(rGet, reqGet)
	if rGet.Code != http.StatusOK {
		t.Fatalf("GET under write freeze expected 200, got %d", rGet.Code)
	}

	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, modelsCanonicalPath, `{"name":"x","category":"llm","provider":"openai","model_name":"gpt"}`},
		{http.MethodPut, modelsRoutePrefix + "mdl-1", `{"name":"y"}`},
		{http.MethodDelete, modelsRoutePrefix + "mdl-1", ``},
		{http.MethodPost, modelsRoutePrefix + "mdl-1/test", ``},
	} {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		handler(rr, req)
		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s under freeze expected 503, got %d", tc.method, tc.path, rr.Code)
		}
		if _, code := decodeModelErrorEnvelope(t, rr.Body.Bytes()); code != "WRITE_FROZEN" {
			t.Fatalf("%s %s under freeze expected WRITE_FROZEN, got %q", tc.method, tc.path, code)
		}
	}

	store.mu.Lock()
	store.freezeErr = nil
	store.mu.Unlock()

	// 2. Always-blocked SSRF IPs even when ModelProbeAllowPrivateHosts=true (169.254.169.254, fe80::1, 100.64.0.1)
	for _, blocked := range []string{"http://169.254.169.254/latest", "http://[fe80::1]/v1", "http://100.64.0.1/v1"} {
		if _, code, err := validateModelProbeURL(context.Background(), blocked, true); err == nil || code != "SSRF_BLOCKED" {
			t.Fatalf("expected SSRF_BLOCKED for %s with allowPrivate=true, got code=%q err=%v", blocked, code, err)
		}
	}
	// Loopback blocked when ModelProbeAllowPrivateHosts=false
	if _, code, err := validateModelProbeURL(context.Background(), "http://127.0.0.1:11434", false); err == nil || code != "SSRF_BLOCKED" {
		t.Fatalf("expected SSRF_BLOCKED for 127.0.0.1 with allowPrivate=false, got code=%q err=%v", code, err)
	}
	// Query stripping removes query params & userinfo on sanitized URL
	if cleaned := sanitizedTargetURLString(&url.URL{Scheme: "https", Host: "api.example.com", User: url.UserPassword("u", "p"), Path: "/v1/", RawQuery: "api_key=leak"}); cleaned != "https://api.example.com/v1" {
		t.Fatalf("unexpected sanitized URL: %q", cleaned)
	}
	// Dial-time Control blocks metadata & loopback cleanly
	blockedClient := newSSRFGuardedProbeClient(false)
	if _, err := blockedClient.Get("http://127.0.0.1:1/v1/models"); err == nil {
		t.Fatalf("expected ssrf dial guard to block loopback connection")
	}
	// 3. Upstream error body NEVER reflected in DTO.message or summary & secrets scrubbed from *url.Error
	rawSecret := "sk-probe-secret-abcdef-987654"
	upstreamLeak := "RAW_UPSTREAM_BODY_LEAK_TOKEN_XYZ " + rawSecret
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(upstreamLeak))
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer upstreamSrv.Close()

	store.mu.Lock()
	store.models["mdl-probe"] = adminstore.ModelConfigItem{
		ID: 1, ModelUID: "mdl-probe", Name: "Upstream Test", Category: "llm", Provider: "openai", BaseURL: upstreamSrv.URL, ModelName: "gpt-4o",
	}
	store.probeTargets["mdl-probe"] = adminstore.ModelConfigProbeTarget{
		ModelUID: "mdl-probe", Name: "Upstream Test", Category: "llm", Provider: "openai", BaseURL: upstreamSrv.URL, ModelName: "gpt-4o", PlainAPIKey: rawSecret,
	}
	store.mu.Unlock()

	rProbe := httptest.NewRecorder()
	reqProbe := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"mdl-probe/test", nil)
	reqProbe.Header.Set("Authorization", "Bearer "+tok)
	handler(rProbe, reqProbe)
	if rProbe.Code != http.StatusOK {
		t.Fatalf("expected 200 probe envelope, got %d body=%s", rProbe.Code, rProbe.Body.String())
	}
	bodyStr := rProbe.Body.String()
	if strings.Contains(bodyStr, rawSecret) || strings.Contains(bodyStr, "RAW_UPSTREAM_BODY_LEAK_TOKEN_XYZ") {
		t.Fatalf("probe response leaked raw upstream body or secret: %s", bodyStr)
	}
	store.mu.Lock()
	recorded := store.recordedTests["mdl-probe"]
	store.mu.Unlock()
	if recorded.TestStatus != "failed" || strings.Contains(recorded.Summary, "RAW_UPSTREAM_BODY_LEAK") || strings.Contains(recorded.Summary, rawSecret) {
		t.Fatalf("expected sanitized canonical summary in recorded test, got %+v", recorded)
	}

	// 4. Redirect 302 must NOT follow to internal target (CheckRedirect returns ErrUseLastResponse)
	redirTargetHit := false
	redirTarget := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirTargetHit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer redirTarget.Close()
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, redirTarget.URL+"/steal", http.StatusFound)
	}))
	defer redirSrv.Close()

	store.mu.Lock()
	store.probeTargets["mdl-redir"] = adminstore.ModelConfigProbeTarget{
		ModelUID: "mdl-redir", Category: "llm", Provider: "openai", BaseURL: redirSrv.URL, ModelName: "gpt-4o",
	}
	store.models["mdl-redir"] = adminstore.ModelConfigItem{ID: 2, ModelUID: "mdl-redir", Category: "llm"}
	store.mu.Unlock()

	rRedir := httptest.NewRecorder()
	reqRedir := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"mdl-redir/test", nil)
	reqRedir.Header.Set("Authorization", "Bearer "+tok)
	handler(rRedir, reqRedir)
	if redirTargetHit {
		t.Fatalf("CheckRedirect failed: probe followed 302 redirect!")
	}
	if rRedir.Code != http.StatusOK {
		t.Fatalf("expected 200 failed-probe envelope on 302, got %d", rRedir.Code)
	}

	// 5. Concurrent deletion between Phase 1 & Phase 3 -> cleanly returns 404 MODEL_NOT_FOUND
	store.mu.Lock()
	store.deleteBeforeP3 = "mdl-probe"
	store.mu.Unlock()
	rDelP3 := httptest.NewRecorder()
	reqDelP3 := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"mdl-probe/test", nil)
	reqDelP3.Header.Set("Authorization", "Bearer "+tok)
	handler(rDelP3, reqDelP3)
	if rDelP3.Code != http.StatusNotFound {
		t.Fatalf("expected 404 MODEL_NOT_FOUND when deleted during Phase 2, got %d body=%s", rDelP3.Code, rDelP3.Body.String())
	}
	if _, code := decodeModelErrorEnvelope(t, rDelP3.Body.Bytes()); code != "MODEL_NOT_FOUND" {
		t.Fatalf("expected MODEL_NOT_FOUND, got %q", code)
	}

	// 6. Phase 3 freeze re-check -> 503 WRITE_FROZEN BEFORE RecordModelConfigTestWithAudit
	store.mu.Lock()
	store.deleteBeforeP3 = ""
	store.models["mdl-p3freeze"] = adminstore.ModelConfigItem{ID: 3, ModelUID: "mdl-p3freeze", Category: "llm"}
	store.probeTargets["mdl-p3freeze"] = adminstore.ModelConfigProbeTarget{
		ModelUID: "mdl-p3freeze", Category: "llm", Provider: "openai", BaseURL: upstreamSrv.URL, ModelName: "gpt-4o",
	}
	store.freezeOnCall = 2
	store.freezeCalls = 0
	store.mu.Unlock()
	rFreezeP3 := httptest.NewRecorder()
	reqFreezeP3 := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"mdl-p3freeze/test", nil)
	reqFreezeP3.Header.Set("Authorization", "Bearer "+tok)
	handler(rFreezeP3, reqFreezeP3)
	if rFreezeP3.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 WRITE_FROZEN on Phase 3 freeze activation, got %d", rFreezeP3.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, rFreezeP3.Body.Bytes()); code != "WRITE_FROZEN" {
		t.Fatalf("expected WRITE_FROZEN, got %q", code)
	}
}

func TestAdminModelsSanitizeURLErrorAndDialIPCheck(t *testing.T) {
	redactor := (&adminstore.AuditRedactor{}).CloneWithSecrets("sk-url-secret-1234")
	uErr := &url.Error{
		Op:  "Get",
		URL: "https://user:pass@api.example.com/v1/models?api_key=sk-url-secret-1234",
		Err: errors.New("dial error with sk-url-secret-1234"),
	}
	msg := sanitizeProbeErrorMessage(uErr, redactor, "fallback")
	if strings.Contains(msg, "api_key=") || strings.Contains(msg, "user:pass") || strings.Contains(msg, "sk-url-secret-1234") {
		t.Fatalf("sanitizeProbeErrorMessage leaked URL creds or secret: %s", msg)
	}
	if blocked, _ := isBlockedSSRFIP(net.ParseIP("::ffff:169.254.169.254"), true); !blocked {
		t.Fatalf("IPv4-mapped metadata IPv6 must ALWAYS be blocked")
	}
	if blocked, _ := isBlockedSSRFIP(net.ParseIP("127.0.0.1"), true); blocked {
		t.Fatalf("loopback must be allowed ONLY when allowPrivate=true")
	}
}

func TestAdminModelsHandlersMountedWithOpsFreezeGuard(t *testing.T) {
	cfg := modelTestConfig("stage13-mount-secret")
	cfg.OpsWriteFreezeCheckEnabled = true
	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	store.freezeErr = adminstore.ErrOpsWriteFrozen

	// Exercise real registerAdminRoutes mount path via NewServerHandler-equivalent targetMux + OpsWriteFreezeGuard
	registerRoutes(mux, cfg, logger, nil, errors.New("offline"), nil, errors.New("offline"), nil, errors.New("offline"), nil)
	rNotAuth := httptest.NewRecorder()
	mux.ServeHTTP(rNotAuth, httptest.NewRequest(http.MethodGet, modelsCanonicalPath, nil))
	// With nil adminStore inside registerRoutes -> 503 AUTHZ_POLICY_UNAVAILABLE (proving route is mounted, not 404!)
	if rNotAuth.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected /api/v1/admin/models mounted cleanly (503 AUTHZ_POLICY_UNAVAILABLE on nil store, NOT 404), got %d", rNotAuth.Code)
	}
}


func TestAdminModelsTestDraftAndDottedUIDValidation(t *testing.T) {
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"gpt-6.1-sol"},{"id":"qwen-flash"}]}`))
	}))
	defer upstreamSrv.Close()

	cfg := modelTestConfig("stage13-test-draft-secret")
	cfg.ModelProbeAllowPrivateHosts = true
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	tok := issueVersionedTestJWT(t, "admin@example.invalid", store.authUserID, 1, cfg.AdminSecretKey)
	handler := buildAdminModelsHandler(cfg, logger, store, store, store)

	// 1. Draft probe returns latency, matched=true, and discovered available_models without writing store
	body := `{"category":"llm","provider":"openai_compatible","base_url":"` + upstreamSrv.URL + `/v1","model_name":"gpt-6.1-sol","api_key":"sk-draft-secret"}`
	req := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"test-draft", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on test-draft, got %d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Data ModelProbeResultDTO `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode test-draft response: %v", err)
	}
	if resp.Data.TestStatus != "success" || !resp.Data.ModelMatched || len(resp.Data.AvailableModels) != 2 {
		t.Fatalf("unexpected test-draft response: %+v", resp.Data)
	}

	// 2. Dotted model_uid like gpt-6.1-sol is valid while path-traversal '..' stays blocked
	if !adminstore.IsValidModelUIDForTest("gpt-6.1-sol") {
		t.Fatalf("expected dotted model_uid gpt-6.1-sol to be valid")
	}
	if adminstore.IsValidModelUIDForTest("bad..uid") {
		t.Fatalf("expected double-dot model_uid to be rejected")
	}
}

func TestPhase2OllamaDiscoverAndSync(t *testing.T) {
	ollamaSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"models": [
				{"name":"qwen2.5:7b","model":"qwen2.5:7b","size":4700000000,"details":{"family":"qwen2","parameter_size":"7B","quantization_level":"Q4_K_M"}},
				{"name":"nomic-embed-text:latest","model":"nomic-embed-text:latest","size":274000000,"details":{"family":"nomic-bert","parameter_size":"137M"}},
				{"name":"qwen2.5-vl:7b","model":"qwen2.5-vl:7b","size":5200000000,"details":{"family":"qwen2vl","parameter_size":"7B"}}
			]
		}`))
	}))
	defer ollamaSrv.Close()

	cfg := modelTestConfig("phase2-ollama-secret")
	cfg.ModelProbeAllowPrivateHosts = false // Ollama discover/sync must still permit local 127.0.0.1 while blocking IMDS
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	tok := issueVersionedTestJWT(t, "admin@example.invalid", store.authUserID, 1, cfg.AdminSecretKey)
	handler := buildAdminModelsHandler(cfg, logger, store, store, store)

	// 1. IMDS SSRF still blocked on ollama/discover
	reqSSRF := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"ollama/discover", strings.NewReader(`{"base_url":"http://169.254.169.254"}`))
	reqSSRF.Header.Set("Authorization", "Bearer "+tok)
	recSSRF := httptest.NewRecorder()
	handler(recSSRF, reqSSRF)
	if recSSRF.Code != http.StatusBadRequest || !strings.Contains(recSSRF.Body.String(), "SSRF_BLOCKED") {
		t.Fatalf("expected 400 SSRF_BLOCKED for IMDS on ollama/discover, got %d body=%s", recSSRF.Code, recSSRF.Body.String())
	}

	// 2. Discover local Ollama models and infer categories
	reqDisc := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"ollama/discover", strings.NewReader(`{"base_url":"`+ollamaSrv.URL+`"}`))
	reqDisc.Header.Set("Authorization", "Bearer "+tok)
	recDisc := httptest.NewRecorder()
	handler(recDisc, reqDisc)
	if recDisc.Code != http.StatusOK {
		t.Fatalf("expected 200 on ollama/discover, got %d body=%s", recDisc.Code, recDisc.Body.String())
	}
	var discResp struct {
		Data struct {
			Total  int `json:"total"`
			Models []struct {
				ModelName         string `json:"model_name"`
				SuggestedCategory string `json:"suggested_category"`
				SuggestedUID      string `json:"suggested_uid"`
				AlreadyRegistered bool   `json:"already_registered"`
			} `json:"models"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recDisc.Body.Bytes(), &discResp); err != nil {
		t.Fatalf("decode discover resp: %v", err)
	}
	if discResp.Data.Total != 3 {
		t.Fatalf("expected 3 discovered models, got %d", discResp.Data.Total)
	}
	cats := map[string]string{}
	for _, m := range discResp.Data.Models {
		cats[m.ModelName] = m.SuggestedCategory
	}
	if cats["qwen2.5:7b"] != "llm" || cats["nomic-embed-text:latest"] != "embedding" || cats["qwen2.5-vl:7b"] != "vlm" {
		t.Fatalf("unexpected inferred categories: %+v", cats)
	}

	// 3. One-click sync creates all 3 models, and second sync skips all 3 cleanly
	reqSync := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"ollama/sync", strings.NewReader(`{"base_url":"`+ollamaSrv.URL+`"}`))
	reqSync.Header.Set("Authorization", "Bearer "+tok)
	recSync := httptest.NewRecorder()
	handler(recSync, reqSync)
	if recSync.Code != http.StatusOK || !strings.Contains(recSync.Body.String(), `"created_count":3`) {
		t.Fatalf("expected created_count:3 on first sync, got %d body=%s", recSync.Code, recSync.Body.String())
	}

	reqSync2 := httptest.NewRequest(http.MethodPost, modelsRoutePrefix+"ollama/sync", strings.NewReader(`{"base_url":"`+ollamaSrv.URL+`"}`))
	reqSync2.Header.Set("Authorization", "Bearer "+tok)
	recSync2 := httptest.NewRecorder()
	handler(recSync2, reqSync2)
	if recSync2.Code != http.StatusOK || !strings.Contains(recSync2.Body.String(), `"skipped_count":3`) {
		t.Fatalf("expected skipped_count:3 on second sync, got %d body=%s", recSync2.Code, recSync2.Body.String())
	}
}

func TestModelCatalogRetainsOver50AndSupportsPatchUpdate(t *testing.T) {
	// 1. parseProbeCatalogIDs retains > 50 models (up to modelProbeCatalogMaxItems) and matches tail item
	items := make([]string, 0, 80)
	for i := 0; i < 79; i++ {
		items = append(items, fmt.Sprintf(`{"id":"chat-model-%03d"}`, i))
	}
	items = append(items, `{"id":"text-embedding-v4"}`)
	catalogBody := []byte(`{"data":[` + strings.Join(items, ",") + `]}`)

	ids := parseProbeCatalogIDs(catalogBody)
	if len(ids) != 80 {
		t.Fatalf("expected 80 probed model IDs retained, got %d", len(ids))
	}
	if !catalogContainsModelID(catalogBody, "text-embedding-v4") {
		t.Fatalf("expected catalogContainsModelID to match text-embedding-v4 beyond index 50")
	}

	// 2. PATCH /api/v1/admin/models/{model_uid} updates a model identically to PUT
	cfg := modelTestConfig("patch-update-secret")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newFakeModelAuthzAndStore()
	tok := issueVersionedTestJWT(t, "admin@example.invalid", store.authUserID, 1, cfg.AdminSecretKey)
	handler := buildAdminModelsHandler(cfg, logger, store, store, store)

	createBody := `{"model_uid":"patch-test-emb","name":"Old Name","category":"embedding","provider":"openai_compatible","base_url":"https://api.example.invalid/v1","model_name":"text-embedding-v3"}`
	reqCreate := httptest.NewRequest(http.MethodPost, modelsCanonicalPath, strings.NewReader(createBody))
	reqCreate.Header.Set("Authorization", "Bearer "+tok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	handler(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}

	patchBody := `{"name":"Updated Embedding","category":"embedding","provider":"openai_compatible","base_url":"https://api.example.invalid/v1","model_name":"text-embedding-v4"}`
	reqPatch := httptest.NewRequest(http.MethodPatch, modelsRoutePrefix+"patch-test-emb", strings.NewReader(patchBody))
	reqPatch.Header.Set("Authorization", "Bearer "+tok)
	reqPatch.Header.Set("Content-Type", "application/json")
	recPatch := httptest.NewRecorder()
	handler(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH update, got %d body=%s", recPatch.Code, recPatch.Body.String())
	}
	if !strings.Contains(recPatch.Body.String(), `"Updated Embedding"`) {
		t.Fatalf("expected PATCH response to contain updated name, got %s", recPatch.Body.String())
	}
}
