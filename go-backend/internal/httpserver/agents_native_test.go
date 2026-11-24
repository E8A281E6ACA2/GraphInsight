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
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

type fakeAgentStore struct {
	mu          sync.Mutex
	agents      map[string]adminstore.AgentProfileItem
	liveAuthErr error
}

func newFakeAgentStore() *fakeAgentStore {
	return &fakeAgentStore{
		agents: map[string]adminstore.AgentProfileItem{
			"builtin-smart-react": {
				ID:           1,
				AgentUID:     "builtin-smart-react",
				Name:         "Smart ReAct",
				Mode:         "react",
				IsBuiltin:    true,
				IsEnabled:    true,
				MaxIterations: 6,
				Temperature:  0.2,
				EnabledTools: []string{"search_kb", "read_doc", "think"},
			},
		},
	}
}

func (f *fakeAgentStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	return authz.CheckResult{Allowed: true, UserID: 1}, nil
}

func (f *fakeAgentStore) CheckPermissionWithAuthVersion(ctx context.Context, s string, p string, sc map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	return f.CheckPermission(ctx, s, p, sc)
}

func (f *fakeAgentStore) VerifyPrincipalLiveAuth(_ context.Context, _ int, _ *int64) error {
	return f.liveAuthErr
}

func (f *fakeAgentStore) ListAgentProfiles(_ context.Context, enabledOnly bool) ([]adminstore.AgentProfileItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]adminstore.AgentProfileItem, 0, len(f.agents))
	for _, item := range f.agents {
		if enabledOnly && !item.IsEnabled {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (f *fakeAgentStore) GetAgentProfile(_ context.Context, uid string) (adminstore.AgentProfileItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.agents[uid]
	if !ok {
		return adminstore.AgentProfileItem{}, adminstore.ErrAgentNotFound
	}
	return item, nil
}

func (f *fakeAgentStore) CreateAgentProfileWithAudit(_ context.Context, req adminstore.AgentProfileCreateRequest, _ adminstore.ModelAuditContext) (adminstore.AgentProfileItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.agents[req.AgentUID]; exists {
		return adminstore.AgentProfileItem{}, adminstore.ErrAgentConflict
	}
	maxIter := 6
	if req.MaxIterations != nil {
		maxIter = *req.MaxIterations
	}
	item := adminstore.AgentProfileItem{
		ID:            int64(len(f.agents) + 1),
		AgentUID:      req.AgentUID,
		Name:          req.Name,
		Mode:          req.Mode,
		IsBuiltin:     false,
		IsEnabled:     true,
		MaxIterations: maxIter,
		EnabledTools:  req.EnabledTools,
	}
	f.agents[req.AgentUID] = item
	return item, nil
}

func (f *fakeAgentStore) UpdateAgentProfileWithAudit(_ context.Context, uid string, req adminstore.AgentProfileUpdateRequest, _ adminstore.ModelAuditContext) (adminstore.AgentProfileItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.agents[uid]
	if !ok {
		return adminstore.AgentProfileItem{}, adminstore.ErrAgentNotFound
	}
	if req.Name != nil {
		item.Name = *req.Name
	}
	f.agents[uid] = item
	return item, nil
}

func (f *fakeAgentStore) DeleteAgentProfileWithAudit(_ context.Context, uid string, _ adminstore.ModelAuditContext) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.agents[uid]
	if !ok {
		return adminstore.ErrAgentNotFound
	}
	if item.IsBuiltin {
		return adminstore.ErrBuiltinAgentProtected
	}
	delete(f.agents, uid)
	return nil
}

func TestAgentsNativeRoutesAndBuiltinProtection(t *testing.T) {
	secret := "stage16-agent-http-secret"
	cfg := config.Config{
		AdminSecretKey:             secret,
		RBACEnable:                 true,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	authzStore := newFakeModelAuthzAndStore()
	agentStore := newFakeAgentStore()
	logger := slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil))
	guard := newBusinessPermissionGuard(cfg, logger, agentStore)

	mux := http.NewServeMux()
	registerNativeAgentRoutes(mux, cfg, logger, guard, authzStore, agentStore, authzStore)

	// 1. POST unauthenticated -> 401
	reqUnauth := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, strings.NewReader(`{}`))
	recUnauth := httptest.NewRecorder()
	mux.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", recUnauth.Code)
	}

	// 2. POST with X-KB-ID scope -> 400 INVALID_SCOPE
	tok := issueVersionedTestJWT(t, "ops@example.invalid", 1, 1, secret)
	reqScope := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, strings.NewReader(`{}`))
	reqScope.Header.Set("Authorization", "Bearer "+tok)
	reqScope.Header.Set("X-KB-ID", "kb-1")
	recScope := httptest.NewRecorder()
	mux.ServeHTTP(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d", recScope.Code)
	}
	if _, code := decodeModelErrorEnvelope(t, recScope.Body.Bytes()); code != "INVALID_SCOPE" {
		t.Fatalf("expected INVALID_SCOPE, got %q", code)
	}

	// 3. POST permission denied -> 403 + rejection audit
	authzStore.mu.Lock()
	authzStore.authOutcome = adminstore.ConfigGlobalAuthzDenied
	authzStore.mu.Unlock()
	reqDenied := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, strings.NewReader(`{}`))
	reqDenied.Header.Set("Authorization", "Bearer "+tok)
	recDenied := httptest.NewRecorder()
	mux.ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", recDenied.Code)
	}
	authzStore.mu.Lock()
	rejCount := len(authzStore.rejections)
	authzStore.authOutcome = adminstore.ConfigGlobalAuthzAllowed
	authzStore.mu.Unlock()
	if rejCount == 0 {
		t.Fatal("expected rejection audit on 403")
	}

	// 4. POST create -> 201
	reqCreate := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, strings.NewReader(`{
		"agent_uid":"custom-ag-1",
		"name":"Custom AG",
		"mode":"react",
		"enabled_tools":["search_kb","think"]
	}`))
	reqCreate.Header.Set("Authorization", "Bearer "+tok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}

	// 5. PATCH trying to unset is_builtin -> 400 INVALID_BODY (DisallowUnknownFields)
	reqBadPatch := httptest.NewRequest(http.MethodPatch, agentsRoutePrefix+"builtin-smart-react", strings.NewReader(`{"is_builtin":false}`))
	reqBadPatch.Header.Set("Authorization", "Bearer "+tok)
	reqBadPatch.Header.Set("Content-Type", "application/json")
	recBadPatch := httptest.NewRecorder()
	mux.ServeHTTP(recBadPatch, reqBadPatch)
	if recBadPatch.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on immutable is_builtin, got %d", recBadPatch.Code)
	}

	// 6. DELETE builtin -> 409 BUILTIN_AGENT_PROTECTED
	reqDelBuiltin := httptest.NewRequest(http.MethodDelete, agentsRoutePrefix+"builtin-smart-react", nil)
	reqDelBuiltin.Header.Set("Authorization", "Bearer "+tok)
	recDelBuiltin := httptest.NewRecorder()
	mux.ServeHTTP(recDelBuiltin, reqDelBuiltin)
	if recDelBuiltin.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict for builtin delete, got %d body=%s", recDelBuiltin.Code, recDelBuiltin.Body.String())
	}
	if _, code := decodeModelErrorEnvelope(t, recDelBuiltin.Body.Bytes()); code != "BUILTIN_AGENT_PROTECTED" {
		t.Fatalf("expected BUILTIN_AGENT_PROTECTED, got %q", code)
	}

	// 7. Write freeze active -> 503 WRITE_FROZEN
	authzStore.mu.Lock()
	authzStore.freezeErr = adminstore.ErrOpsWriteFrozen
	authzStore.mu.Unlock()
	reqFrozen := httptest.NewRequest(http.MethodDelete, agentsRoutePrefix+"custom-ag-1", nil)
	reqFrozen.Header.Set("Authorization", "Bearer "+tok)
	recFrozen := httptest.NewRecorder()
	mux.ServeHTTP(recFrozen, reqFrozen)
	if recFrozen.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 under write freeze, got %d", recFrozen.Code)
	}
	authzStore.mu.Lock()
	authzStore.freezeErr = nil
	authzStore.mu.Unlock()

	// 8. GET /api/v1/agents (qa:ask guard + live auth)
	reqList := httptest.NewRequest(http.MethodGet, agentsCanonicalPath, nil)
	reqList.Header.Set("Authorization", "Bearer "+tok)
	reqList.Header.Set("x-auth-user-id", "1")
	reqList.Header.Set("x-auth-version", "1")
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /api/v1/agents, got %d body=%s", recList.Code, recList.Body.String())
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal(recList.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode GET /api/v1/agents: %v", err)
	}
}

func TestKBParserRoutingValidation(t *testing.T) {
	if err := ValidateKBParserRoutingConfig(map[string]interface{}{
		"default_parser":    "mineru",
		"extension_parsers": map[string]interface{}{".pdf": "mineru", ".docx": "docreader", ".md": "markitdown"},
		"parent_chunk_size": float64(1200),
		"child_chunk_size":  float64(320),
		"chunk_overlap":     float64(64),
	}); err != nil {
		t.Fatalf("expected valid parser routing config, got %v", err)
	}
	if err := ValidateKBParserRoutingConfig(map[string]interface{}{
		"default_parser": "unknown_exec",
	}); err == nil {
		t.Fatal("expected error for unknown parser adapter")
	}
	if err := ValidateKBParserRoutingConfig(map[string]interface{}{
		"parent_chunk_size": float64(300),
		"child_chunk_size":  float64(400),
	}); err == nil {
		t.Fatal("expected error when parent_chunk_size <= child_chunk_size")
	}
	if err := ValidateKBParserRoutingConfig(map[string]interface{}{
		"parent_chunk_size": float64(1200),
		"child_chunk_size":  float64(320),
		"chunk_overlap":     float64(320),
	}); err == nil {
		t.Fatal("expected error when chunk_overlap >= child_chunk_size")
	}
}

type ioDiscardWriter struct{}

func (ioDiscardWriter) Write(p []byte) (int, error) { return len(p), nil }
