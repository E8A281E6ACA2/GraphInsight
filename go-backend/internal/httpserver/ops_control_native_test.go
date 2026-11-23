package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type fakeOpsControlStore struct {
	mu           sync.Mutex
	authOutcome  adminstore.ConfigGlobalAuthzOutcome
	authUserID   int64
	status       adminstore.OpsProtocolStatus
	getErr       error
	setErr       error
	rejections   []adminstore.AuditEventRequest
}

func newFakeOpsControlStore() *fakeOpsControlStore {
	return &fakeOpsControlStore{
		authOutcome: adminstore.ConfigGlobalAuthzAllowed,
		authUserID:  42,
		status: adminstore.OpsProtocolStatus{
			StateKey:         "default",
			ProtocolVersion:  1,
			SchemaVersion:    "stage12_ops_v1",
			SwitchoverState:  "active",
			WriteFreeze:      false,
			MinReaderVersion: 1,
			UpdatedAt:        time.Now().UTC(),
		},
	}
}

func (f *fakeOpsControlStore) AuthorizeGlobalConfig(_ context.Context, _ string, _ string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult {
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

func (f *fakeOpsControlStore) AuthorizeGlobalConfigWithAuthVersion(ctx context.Context, subject string, perm string, scopeValid func() bool, _ adminstore.AuthVersionCheck) adminstore.ConfigGlobalAuthzResult {
	return f.AuthorizeGlobalConfig(ctx, subject, perm, scopeValid)
}

func (f *fakeOpsControlStore) CheckOpsWriteAllowed(_ context.Context) error {
	f.mu.Lock()
	frozen := f.status.WriteFreeze
	f.mu.Unlock()
	if frozen {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (f *fakeOpsControlStore) GetOpsProtocolStatus(_ context.Context) (adminstore.OpsProtocolStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return adminstore.OpsProtocolStatus{}, f.getErr
	}
	return f.status, nil
}

func (f *fakeOpsControlStore) SetOpsWriteFreezeWithAudit(_ context.Context, req adminstore.SetOpsWriteFreezeRequest) (adminstore.OpsProtocolStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return adminstore.OpsProtocolStatus{}, f.setErr
	}
	f.status.WriteFreeze = req.WriteFreeze
	if req.WriteFreeze {
		f.status.SwitchoverState = "write_frozen"
	} else {
		f.status.SwitchoverState = "active"
	}
	uid := req.ActorID
	f.status.UpdatedBy = &uid
	f.status.UpdatedAt = time.Now().UTC()
	return f.status, nil
}

func (f *fakeOpsControlStore) RecordRejectionAudit(_ context.Context, req adminstore.AuditEventRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rejections = append(f.rejections, req)
	return nil
}

func buildOpsControlTestHandler(t *testing.T, st *fakeOpsControlStore) http.Handler {
	t.Helper()
	cfg := config.Config{
		AdminSecretKey:             "ops-control-test-secret",
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	logger := newTestLogger()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/admin/ops/status", buildAdminOpsStatusHandler(cfg, logger, st, st, st))
	mux.HandleFunc("/api/v1/admin/ops/write-freeze", buildAdminOpsWriteFreezeHandler(cfg, logger, st, st, st))
	mux.HandleFunc("/api/v1/admin/business-write-probe", withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		WriteJSON(w, http.StatusCreated, "ok", map[string]bool{"ok": true})
	}))
	return OpsWriteFreezeGuard(cfg, st, logger, mux)
}

func TestOpsControlAuthzStrictParsingAndDeadlockFreeUnfreeze(t *testing.T) {
	t.Parallel()
	st := newFakeOpsControlStore()
	handler := buildOpsControlTestHandler(t, st)
	secret := "ops-control-test-secret"
	tok := issueVersionedTestJWT(t, "global-ops@example.invalid", 42, 1, secret)

	// 1. 401 before scope check when unauthenticated even with X-KB-ID
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ops/status", nil)
	reqUnauth.Header.Set("X-KB-ID", "kb-1")
	recUnauth := httptest.NewRecorder()
	handler.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 before scope check, got %d", recUnauth.Code)
	}

	// 2. 400 INVALID_SCOPE on any scope header or query parameter
	for _, tc := range []struct {
		target string
		hdrK   string
		hdrV   string
	}{
		{"/api/v1/admin/ops/status?kb_id=kb-1", "", ""},
		{"/api/v1/admin/ops/status?tenant_id=t-1", "", ""},
		{"/api/v1/admin/ops/status", "X-KB-ID", "kb-1"},
		{"/api/v1/admin/ops/status", "X-Project-ID", "p-1"},
	} {
		req := httptest.NewRequest(http.MethodGet, tc.target, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		if tc.hdrK != "" {
			req.Header.Set(tc.hdrK, tc.hdrV)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 INVALID_SCOPE for %s (%s), got %d (%s)", tc.target, tc.hdrK, rec.Code, rec.Body.String())
		}
	}

	// 3. 403 PERMISSION_DENIED + rejection audit for non-global role
	st.mu.Lock()
	st.authOutcome = adminstore.ConfigGlobalAuthzDenied
	st.mu.Unlock()

	reqDenied := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/write-freeze", bytes.NewBufferString(`{"write_freeze":true,"reason":"test"}`))
	reqDenied.Header.Set("Authorization", "Bearer "+tok)
	recDenied := httptest.NewRecorder()
	handler.ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 PERMISSION_DENIED, got %d", recDenied.Code)
	}

	// 4. 503 AUTHZ_POLICY_UNAVAILABLE when policy store error
	st.mu.Lock()
	st.authOutcome = adminstore.ConfigGlobalAuthzUnavailable
	st.mu.Unlock()

	reqErr := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ops/status", nil)
	reqErr.Header.Set("Authorization", "Bearer "+tok)
	recErr := httptest.NewRecorder()
	handler.ServeHTTP(recErr, reqErr)
	if recErr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 AUTHZ_POLICY_UNAVAILABLE, got %d", recErr.Code)
	}

	// Restore allowed global admin
	st.mu.Lock()
	st.authOutcome = adminstore.ConfigGlobalAuthzAllowed
	st.mu.Unlock()

	// 5. Strict DisallowUnknownFields() & missing reason validation
	for _, badBody := range []string{
		`{"write_freeze":true,"reason":"ok","extra":1}`,
		`{"write_freeze":true,"reason":"   "}`,
		`{"reason":"missing bool"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/write-freeze", bytes.NewBufferString(badBody))
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 INVALID_BODY for %s, got %d (%s)", badBody, rec.Code, rec.Body.String())
		}
	}

	// 6. Enable freeze -> business write returns 503 WRITE_FROZEN -> deadlock-free unfreeze -> write succeeds
	reqFreeze := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/write-freeze", bytes.NewBufferString(`{"write_freeze":true,"reason":"PG maintenance"}`))
	reqFreeze.Header.Set("Authorization", "Bearer "+tok)
	recFreeze := httptest.NewRecorder()
	handler.ServeHTTP(recFreeze, reqFreeze)
	if recFreeze.Code != http.StatusOK {
		t.Fatalf("expected 200 enabling freeze, got %d (%s)", recFreeze.Code, recFreeze.Body.String())
	}

	reqBizBlocked := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business-write-probe", strings.NewReader("{}"))
	recBizBlocked := httptest.NewRecorder()
	handler.ServeHTTP(recBizBlocked, reqBizBlocked)
	if recBizBlocked.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 WRITE_FROZEN for business write while frozen, got %d", recBizBlocked.Code)
	}

	// Unfreeze while frozen MUST succeed (exempt in OpsWriteFreezeGuard + no checkOpsWriteAllowed in store)
	reqUnfreeze := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ops/write-freeze", bytes.NewBufferString(`{"write_freeze":false,"reason":"done"}`))
	reqUnfreeze.Header.Set("Authorization", "Bearer "+tok)
	recUnfreeze := httptest.NewRecorder()
	handler.ServeHTTP(recUnfreeze, reqUnfreeze)
	if recUnfreeze.Code != http.StatusOK {
		t.Fatalf("expected 200 deadlock-free unfreeze, got %d (%s)", recUnfreeze.Code, recUnfreeze.Body.String())
	}

	var statusResp struct {
		Data struct {
			Protocol                   adminstore.OpsProtocolStatus `json:"protocol"`
			OpsWriteFreezeCheckEnabled bool                         `json:"ops_write_freeze_check_enabled"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recUnfreeze.Body.Bytes(), &statusResp)
	if statusResp.Data.Protocol.WriteFreeze || statusResp.Data.Protocol.SwitchoverState != "active" || !statusResp.Data.OpsWriteFreezeCheckEnabled {
		t.Fatalf("unexpected status response after unfreeze: %+v", statusResp.Data)
	}

	reqBizOK := httptest.NewRequest(http.MethodPost, "/api/v1/admin/business-write-probe", strings.NewReader("{}"))
	recBizOK := httptest.NewRecorder()
	handler.ServeHTTP(recBizOK, reqBizOK)
	if recBizOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 for business write after unfreeze, got %d", recBizOK.Code)
	}
}
