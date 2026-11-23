package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

type fakeAdminAuditStore struct {
	globalRes     adminstore.GlobalAuditAuthzResult
	globalErr     error
	scopesRes     adminstore.AuditReadScopes
	scopesErr     error
	listRes       adminstore.AuditEventListResult
	listErr       error
	snap          adminstore.AuditObservabilitySnapshot
	replayRes     adminstore.ReplayResult
	replayErr     error
	lastPerm      string
	lastQuery     adminstore.AuditEventListQuery
	lastScopes    *adminstore.AuditReadScopes
	rejections    []adminstore.AuditEventRequest
	permCheckRes  authz.CheckResult
	permCheckErr  error
	permCheckSaw  []map[string]string
}

func (f *fakeAdminAuditStore) CheckPermission(_ context.Context, _ string, _ string, scope map[string]string) (authz.CheckResult, error) {
	f.permCheckSaw = append(f.permCheckSaw, scope)
	return f.permCheckRes, f.permCheckErr
}

func (f *fakeAdminAuditStore) CheckPermissionWithAuthVersion(_ context.Context, _ string, _ string, scope map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	f.permCheckSaw = append(f.permCheckSaw, scope)
	return f.permCheckRes, f.permCheckErr
}

func (f *fakeAdminAuditStore) RecordRejectionAudit(_ context.Context, req adminstore.AuditEventRequest) adminstore.RejectionAuditOutcome {
	f.rejections = append(f.rejections, req)
	return adminstore.RejectionAuditOutcome{State: "persisted_db", EventID: req.EventID}
}

func (f *fakeAdminAuditStore) AuthorizeGlobalAuditWithAuthVersion(_ context.Context, _ string, perm string, _ adminstore.AuthVersionCheck) (adminstore.GlobalAuditAuthzResult, error) {
	f.lastPerm = perm
	return f.globalRes, f.globalErr
}

func (f *fakeAdminAuditStore) ResolveAuditReadScopesWithAuthVersion(_ context.Context, _ string, perm string, _ adminstore.AuthVersionCheck) (adminstore.AuditReadScopes, error) {
	f.lastPerm = perm
	return f.scopesRes, f.scopesErr
}

func (f *fakeAdminAuditStore) ListAuditEvents(_ context.Context, query adminstore.AuditEventListQuery, scopes *adminstore.AuditReadScopes) (adminstore.AuditEventListResult, error) {
	f.lastQuery = query
	f.lastScopes = scopes
	return f.listRes, f.listErr
}

func (f *fakeAdminAuditStore) AuditObservabilitySnapshot() adminstore.AuditObservabilitySnapshot {
	return f.snap
}

func (f *fakeAdminAuditStore) ReplayDurableSpill(_ context.Context) (adminstore.ReplayResult, error) {
	return f.replayRes, f.replayErr
}

type fakeAuditKBStore struct {
	items map[string]adminstore.KnowledgeBaseItem
}

func (f *fakeAuditKBStore) ListKnowledgeBases(_ context.Context, _ adminstore.KBListQuery) (adminstore.KBListResult, error) {
	return adminstore.KBListResult{}, nil
}

func (f *fakeAuditKBStore) GetKnowledgeBase(_ context.Context, kbID string) (adminstore.KnowledgeBaseItem, error) {
	item, ok := f.items[kbID]
	if !ok {
		return adminstore.KnowledgeBaseItem{}, adminstore.ErrKBNotFound
	}
	return item, nil
}

func (f *fakeAuditKBStore) CreateKnowledgeBase(_ context.Context, _ adminstore.KBCreateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (f *fakeAuditKBStore) UpdateKnowledgeBase(_ context.Context, _ adminstore.KBUpdateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (f *fakeAuditKBStore) ArchiveKnowledgeBase(_ context.Context, _ adminstore.KBArchiveRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (f *fakeAuditKBStore) DeleteKnowledgeBase(_ context.Context, _ adminstore.KBDeleteRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func TestAdminAuditEventsGlobalStatusAndReplayMatrix(t *testing.T) {
	const secret = "stage11-audit-http-secret-0123456789"
	cfg := config.Config{
		AdminSecretKey:         secret,
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	token := issueVersionedTestJWT(t, "superadmin@test.local", 1, 3, secret)
	expiredToken := signRawJWTPayloadForTest(t, `{"sub":"superadmin@test.local","uid":1,"av":3,"exp":1000}`, secret)

	// 1. Nil auditStore -> 503 ADMIN_STORE_UNAVAILABLE + spill fallback when configured
	spillPath := filepath.Join(t.TempDir(), "nil-store-spill.jsonl")
	cfgSpill := cfg
	cfgSpill.AuditRejectionSpillPath = spillPath
	nilGuard := newBusinessPermissionGuard(cfgSpill, logger)
	nilHandler := Trace(buildAdminAuditEventsHandler(logger, nilGuard, nil, nil))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events/status", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Trace-Id", "trace-nil-store-503")
	rec := httptest.NewRecorder()
	nilHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on nil auditStore, got %d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ADMIN_STORE_UNAVAILABLE") {
		t.Fatalf("expected ADMIN_STORE_UNAVAILABLE, got %s", rec.Body.String())
	}
	if rec.Header().Get("X-GraphInsight-Route-Owner") != "go-native" || rec.Header().Get("X-Trace-Id") != "trace-nil-store-503" {
		t.Fatalf("unexpected headers: owner=%q trace=%q", rec.Header().Get("X-GraphInsight-Route-Owner"), rec.Header().Get("X-Trace-Id"))
	}
	spillBytes, err := os.ReadFile(spillPath)
	if err != nil || !strings.Contains(string(spillBytes), "trace-nil-store-503") {
		t.Fatalf("expected rejection buffered to spill on nil store, err=%v bytes=%q", err, string(spillBytes))
	}

	// 2. Global status & replay with fake store
	store := &fakeAdminAuditStore{
		globalRes: adminstore.GlobalAuditAuthzResult{Allowed: true, UserID: 1, Subject: "superadmin@test.local", AuthVersion: 3},
		snap:      adminstore.AuditObservabilitySnapshot{SpillBufferedCount: 2, SpillPendingLines: 1},
		replayRes: adminstore.ReplayResult{ReplayedCount: 1},
	}
	guard := newBusinessPermissionGuard(cfg, logger, store)
	h := Trace(buildAdminAuditEventsHandler(logger, guard, store, nil))

	// Expired JWT -> 401 TOKEN_EXPIRED
	rExp := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events/status", nil)
	rExp.Header.Set("Authorization", "Bearer "+expiredToken)
	wExp := httptest.NewRecorder()
	h.ServeHTTP(wExp, rExp)
	if wExp.Code != http.StatusUnauthorized || !strings.Contains(wExp.Body.String(), "TOKEN_EXPIRED") {
		t.Fatalf("expected 401 TOKEN_EXPIRED, got %d %s", wExp.Code, wExp.Body.String())
	}

	// Scoped param on /status -> 400 SCOPE_INVALID
	rScope := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events/status?tenant_id=t1", nil)
	rScope.Header.Set("Authorization", "Bearer "+token)
	wScope := httptest.NewRecorder()
	h.ServeHTTP(wScope, rScope)
	if wScope.Code != http.StatusBadRequest || !strings.Contains(wScope.Body.String(), "SCOPE_INVALID") {
		t.Fatalf("expected 400 SCOPE_INVALID on /status, got %d %s", wScope.Code, wScope.Body.String())
	}

	// Superadmin 200 OK on /status (logs:read) and /replay (logs:clean)
	rOK := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events/status", nil)
	rOK.Header.Set("Authorization", "Bearer "+token)
	wOK := httptest.NewRecorder()
	h.ServeHTTP(wOK, rOK)
	if wOK.Code != http.StatusOK || store.lastPerm != "logs:read" || !strings.Contains(wOK.Body.String(), `"spill_buffered_count":2`) {
		t.Fatalf("expected 200 on /status, got %d perm=%q body=%s", wOK.Code, store.lastPerm, wOK.Body.String())
	}

	rRep := httptest.NewRequest(http.MethodPost, "/api/v1/admin/audit/events/replay", nil)
	rRep.Header.Set("Authorization", "Bearer "+token)
	wRep := httptest.NewRecorder()
	h.ServeHTTP(wRep, rRep)
	if wRep.Code != http.StatusOK || store.lastPerm != "logs:clean" || !strings.Contains(wRep.Body.String(), `"replayed_count":1`) {
		t.Fatalf("expected 200 on /replay, got %d perm=%q body=%s", wRep.Code, store.lastPerm, wRep.Body.String())
	}

	// Scoped user denied 403 PERMISSION_DENIED on /replay
	store.globalRes = adminstore.GlobalAuditAuthzResult{Allowed: false, UserID: 2, Subject: "scoped@test.local", AuthVersion: 1, ErrorCode: "PERMISSION_DENIED"}
	rDen := httptest.NewRequest(http.MethodPost, "/api/v1/admin/audit/events/replay", nil)
	rDen.Header.Set("Authorization", "Bearer "+token)
	wDen := httptest.NewRecorder()
	h.ServeHTTP(wDen, rDen)
	if wDen.Code != http.StatusForbidden || !strings.Contains(wDen.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("expected 403 PERMISSION_DENIED on /replay, got %d %s", wDen.Code, wDen.Body.String())
	}

	// Revoked auth_version -> 401 TOKEN_REVOKED
	store.globalRes = adminstore.GlobalAuditAuthzResult{Allowed: false, ErrorCode: "TOKEN_REVOKED"}
	rRev := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events/status", nil)
	rRev.Header.Set("Authorization", "Bearer "+token)
	wRev := httptest.NewRecorder()
	h.ServeHTTP(wRev, rRev)
	if wRev.Code != http.StatusUnauthorized || !strings.Contains(wRev.Body.String(), "TOKEN_REVOKED") {
		t.Fatalf("expected 401 TOKEN_REVOKED on /status, got %d %s", wRev.Code, wRev.Body.String())
	}
	if len(store.rejections) < 4 {
		t.Fatalf("expected rejection audits recorded for every failure, got %d", len(store.rejections))
	}
}

func TestAdminAuditEventsScopeCoalescingAndPartitioning(t *testing.T) {
	const secret = "stage11-audit-list-secret-0123456789"
	cfg := config.Config{
		AdminSecretKey:         secret,
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	token := issueVersionedTestJWT(t, "kbadmin@test.local", 7, 2, secret)

	kbStore := &fakeAuditKBStore{
		items: map[string]adminstore.KnowledgeBaseItem{
			"kb-a": {ID: "kb-a", TenantID: "t-a", ProjectID: "p-a"},
		},
	}
	store := &fakeAdminAuditStore{
		scopesRes: adminstore.AuditReadScopes{
			UserID:      7,
			Subject:     "kbadmin@test.local",
			AuthVersion: 2,
			KBs:         []adminstore.ScopeKBTuple{{TenantID: "t-a", ProjectID: "p-a", KBID: "kb-a"}},
		},
		permCheckRes: authz.CheckResult{Allowed: true, UserID: 7, User: "kbadmin@test.local", AuthVersion: 2},
		listRes: adminstore.AuditEventListResult{
			Items: []adminstore.AuditEventItem{{ID: 1, EventID: "evt-1", OccurredAt: time.Now().UTC()}},
			Total: 1,
		},
	}
	guard := newBusinessPermissionGuard(cfg, logger, store)
	h := Trace(buildAdminAuditEventsHandler(logger, guard, store, kbStore))

	// 1. Conflicting header vs query -> 400 KB_CROSS_SCOPE
	r1 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-b", nil)
	r1.Header.Set("Authorization", "Bearer "+token)
	r1.Header.Set("X-KB-ID", "kb-a")
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, r1)
	if w1.Code != http.StatusBadRequest || !strings.Contains(w1.Body.String(), "KB_CROSS_SCOPE") {
		t.Fatalf("expected 400 KB_CROSS_SCOPE, got %d %s", w1.Code, w1.Body.String())
	}

	// 2. Header-only X-KB-ID routes into Case A, runs checkPermissionWithScope, fills tenant/project/kb
	r2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events", nil)
	r2.Header.Set("Authorization", "Bearer "+token)
	r2.Header.Set("X-KB-ID", "kb-a")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != http.StatusOK || store.lastQuery.KBID != "kb-a" || store.lastQuery.TenantID != "t-a" {
		t.Fatalf("expected Case A header X-KB-ID 200 scoped to kb-a/t-a, got %d query=%+v body=%s", w2.Code, store.lastQuery, w2.Body.String())
	}
	if len(store.permCheckSaw) != 1 || store.permCheckSaw[0]["x-kb-id"] != "kb-a" {
		t.Fatalf("expected stage-2 scoped check for kb-a, got %+v", store.permCheckSaw)
	}

	// 3. Unknown KB -> 404 KB_NOT_FOUND
	r3 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-missing", nil)
	r3.Header.Set("Authorization", "Bearer "+token)
	w3 := httptest.NewRecorder()
	h.ServeHTTP(w3, r3)
	if w3.Code != http.StatusNotFound || !strings.Contains(w3.Body.String(), "KB_NOT_FOUND") {
		t.Fatalf("expected 404 KB_NOT_FOUND, got %d %s", w3.Code, w3.Body.String())
	}

	// 4. Case A with conflicting tenant header -> 400 KB_CROSS_SCOPE
	r4 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-a&tenant_id=t-other", nil)
	r4.Header.Set("Authorization", "Bearer "+token)
	w4 := httptest.NewRecorder()
	h.ServeHTTP(w4, r4)
	if w4.Code != http.StatusBadRequest || !strings.Contains(w4.Body.String(), "KB_CROSS_SCOPE") {
		t.Fatalf("expected 400 KB_CROSS_SCOPE, got %d %s", w4.Code, w4.Body.String())
	}

	// 5. KB-only caller requesting Case B ?tenant_id=t-a without effKB -> 403 PERMISSION_DENIED
	r5 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events?tenant_id=t-a", nil)
	r5.Header.Set("Authorization", "Bearer "+token)
	w5 := httptest.NewRecorder()
	h.ServeHTTP(w5, r5)
	if w5.Code != http.StatusForbidden || !strings.Contains(w5.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("expected 403 PERMISSION_DENIED for kb-only caller filtering by tenant, got %d %s", w5.Code, w5.Body.String())
	}

	// 6. Case A denied by stage-2 checkPermissionWithScope -> 403 PERMISSION_DENIED
	store.permCheckRes = authz.CheckResult{Allowed: false, Reason: "no_kb_binding"}
	r6 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-a", nil)
	r6.Header.Set("Authorization", "Bearer "+token)
	w6 := httptest.NewRecorder()
	h.ServeHTTP(w6, r6)
	if w6.Code != http.StatusForbidden || !strings.Contains(w6.Body.String(), "PERMISSION_DENIED") {
		t.Fatalf("expected 403 PERMISSION_DENIED when stage-2 denies, got %d %s", w6.Code, w6.Body.String())
	}
}

func TestAuthzMiddlewareRejectionSpillAndZeroCanary(t *testing.T) {
	const tokenCanary = "TOKEN_CANARY_http_authz_middleware_987654"
	spillPath := filepath.Join(t.TempDir(), "authz-reject.jsonl")
	cfg := config.Config{
		AdminSecretKey:          tokenCanary,
		RBACAuthzMode:           "go_db",
		RBACEnforceBusinessAPI:  true,
		AuthVersionEnforce:      true,
		AuditRejectionSpillPath: spillPath,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger) // adminStore nil -> triggers 401/503 + spill!

	h := Trace(guard.wrap("config:read", func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, "ok", nil)
	}))

	// Unauthenticated -> 401 UNAUTHORIZED + buffered to spill
	r1 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	r1.Header.Set("X-Trace-Id", "trace-authz-spill-1")
	w1 := httptest.NewRecorder()
	h.ServeHTTP(w1, r1)
	if w1.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w1.Code)
	}

	// Valid JWT while adminStore nil -> 503 AUTHZ_UNAVAILABLE + buffered to spill without leaking tokenCanary
	tok := issueVersionedTestJWT(t, "u@test.local", 1, 1, tokenCanary)
	r2 := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config", nil)
	r2.Header.Set("Authorization", "Bearer "+tok)
	r2.Header.Set("X-Trace-Id", "trace-authz-spill-2")
	w2 := httptest.NewRecorder()
	h.ServeHTTP(w2, r2)
	if w2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503, got %d", w2.Code)
	}

	raw, err := os.ReadFile(spillPath)
	if err != nil {
		t.Fatalf("read spill file: %v", err)
	}
	content := string(raw)
	if !strings.Contains(content, "trace-authz-spill-1") || !strings.Contains(content, "trace-authz-spill-2") {
		t.Fatalf("expected both trace_ids in spill file, got: %s", content)
	}
	if strings.Contains(content, tokenCanary) || strings.Contains(content, tok) {
		t.Fatalf("secret or raw JWT leaked to spill file: %s", content)
	}
}

func TestRequestLoggingIncludesTraceID(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	h := Trace(RequestLogging(logger, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		WriteJSON(w, http.StatusOK, "ok", nil)
	})))

	req := httptest.NewRequest(http.MethodGet, "/health?secret=TOKEN_CANARY_never_logged", nil)
	req.Header.Set("X-Trace-Id", "trace-log-continuity-001")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec.Code)
	}
	var entry map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log json: %v (%s)", err, buf.String())
	}
	if entry["trace_id"] != "trace-log-continuity-001" {
		t.Fatalf("expected trace_id in log, got %+v", entry)
	}
	if strings.Contains(buf.String(), "TOKEN_CANARY") {
		t.Fatalf("query secret leaked in log: %s", buf.String())
	}
}
