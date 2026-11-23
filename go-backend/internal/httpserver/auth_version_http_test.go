package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/scope"
)

func signRawJWTPayloadForTest(t *testing.T, payloadJSON string, secret string) string {
	t.Helper()
	h := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	p := base64.RawURLEncoding.EncodeToString([]byte(payloadJSON))
	si := h + "." + p
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(si))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return si + "." + sig
}

type fakeVersionedPermissionStore struct {
	checkResult    authz.CheckResult
	checkErr       error
	versionCalls   int
	lastCheck      adminstore.AuthVersionCheck
	kbIDs          []string
	kbAll          bool
	kbErr          error
	kbVersionCalls int
}

func (f *fakeVersionedPermissionStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	return authz.CheckResult{}, errors.New("unversioned CheckPermission must not be called when AuthVersionCheck is active")
}

func (f *fakeVersionedPermissionStore) CheckPermissionWithAuthVersion(_ context.Context, _ string, _ string, _ map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	f.versionCalls++
	f.lastCheck = check
	return f.checkResult, f.checkErr
}

func (f *fakeVersionedPermissionStore) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	return nil, false, errors.New("unversioned AuthorizedKBIDs must not be called when AuthVersionCheck is active")
}

func (f *fakeVersionedPermissionStore) AuthorizedKBIDsWithAuthVersion(_ context.Context, _ string, check adminstore.AuthVersionCheck, _ ...string) ([]string, bool, error) {
	f.kbVersionCalls++
	f.lastCheck = check
	return f.kbIDs, f.kbAll, f.kbErr
}

type fakeLegacyPermAndKBStore struct{}

func (f *fakeLegacyPermAndKBStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	return authz.CheckResult{Allowed: true, Reason: "legacy"}, nil
}
func (f *fakeLegacyPermAndKBStore) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	return nil, true, nil
}

type fakeLegacyOnlyPermStore struct {
	calls int
}

func (f *fakeLegacyOnlyPermStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	f.calls++
	return authz.CheckResult{Allowed: true, Reason: "legacy"}, nil
}

type fakeLegacyOnlyKBStore struct {
	authCalls int
}

func (f *fakeLegacyOnlyKBStore) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	f.authCalls++
	return nil, true, nil
}

func (f *fakeLegacyOnlyKBStore) ListAuthorizedKnowledgeBases(_ context.Context, _ []string, _ bool) ([]adminstore.KnowledgeBaseItem, error) {
	return []adminstore.KnowledgeBaseItem{}, nil
}

type fakeLegacyOnlyAuthStore struct {
	loginUser adminstore.UserItem
}

func (f *fakeLegacyOnlyAuthStore) LoginAdminUser(_ context.Context, _ adminstore.UserLoginRequest) (adminstore.UserItem, error) {
	return f.loginUser, nil
}
func (f *fakeLegacyOnlyAuthStore) RegisterAdminUser(_ context.Context, _ adminstore.UserRegisterRequest) (adminstore.UserItem, error) {
	return f.loginUser, nil
}
func (f *fakeLegacyOnlyAuthStore) LogoutAdminUser(_ context.Context, _ adminstore.UserLogoutRequest) error {
	return errors.New("legacy logout must not be called")
}
func (f *fakeLegacyOnlyAuthStore) ChangeProfilePasswordBySubject(_ context.Context, _ adminstore.ProfilePasswordChangeRequest) error {
	return errors.New("legacy change password must not be called")
}
func (f *fakeLegacyOnlyAuthStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	return authz.CheckResult{Allowed: true}, errors.New("legacy check permission must not be called")
}

func TestAuthVersionStrictJWTClaimDecoder(t *testing.T) {
	secret := "strict-jwt-secret"
	exp := time.Now().Add(time.Hour).Unix()
	verifier := newAdminJWTVerifier(secret)

	validTok, err := issueAdminJWTWithAuthVersion("alice@example.invalid", math.MaxInt64, math.MaxInt64, secret, time.Unix(exp, 0).UTC())
	if err != nil {
		t.Fatalf("issueAdminJWTWithAuthVersion failed: %v", err)
	}
	claims, err := verifier.verify(validTok)
	if err != nil {
		t.Fatalf("expected valid max int64 claims, got err=%v", err)
	}
	if !claims.HasUID || claims.UID != math.MaxInt64 || !claims.HasAuthVersion || claims.AuthVersion != math.MaxInt64 {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	legacyTok, err := issueAdminJWT("alice@example.invalid", secret, time.Unix(exp, 0).UTC())
	if err != nil {
		t.Fatalf("issueAdminJWT failed: %v", err)
	}
	legacyClaims, err := verifier.verify(legacyTok)
	if err != nil {
		t.Fatalf("expected legacy JWT structurally valid, got err=%v", err)
	}
	if legacyClaims.HasUID || legacyClaims.HasAuthVersion {
		t.Fatalf("expected legacy JWT HasUID/HasAuthVersion false, got %+v", legacyClaims)
	}


	cases := []struct {
		name string
		raw  string
	}{
		{"av_float_1_5", `{"sub":"alice@example.invalid","uid":7,"av":1.5,"exp":4102444800}`},
		{"av_float_1_0", `{"sub":"alice@example.invalid","uid":7,"av":1.0,"exp":4102444800}`},
		{"av_exp_1e2", `{"sub":"alice@example.invalid","uid":7,"av":1e2,"exp":4102444800}`},
		{"av_string", `{"sub":"alice@example.invalid","uid":7,"av":"1","exp":4102444800}`},
		{"av_bool", `{"sub":"alice@example.invalid","uid":7,"av":true,"exp":4102444800}`},
		{"av_null", `{"sub":"alice@example.invalid","uid":7,"av":null,"exp":4102444800}`},
		{"av_zero", `{"sub":"alice@example.invalid","uid":7,"av":0,"exp":4102444800}`},
		{"av_negative", `{"sub":"alice@example.invalid","uid":7,"av":-1,"exp":4102444800}`},
		{"av_overflow", `{"sub":"alice@example.invalid","uid":7,"av":9223372036854775808,"exp":4102444800}`},
		{"uid_float", `{"sub":"alice@example.invalid","uid":7.0,"av":1,"exp":4102444800}`},
		{"uid_string", `{"sub":"alice@example.invalid","uid":"7","av":1,"exp":4102444800}`},
		{"uid_null", `{"sub":"alice@example.invalid","uid":null,"av":1,"exp":4102444800}`},
		{"uid_zero", `{"sub":"alice@example.invalid","uid":0,"av":1,"exp":4102444800}`},
		{"uid_negative", `{"sub":"alice@example.invalid","uid":-2,"av":1,"exp":4102444800}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := signRawJWTPayloadForTest(t, tc.raw, secret)
			if _, err := verifier.verify(tok); !errors.Is(err, errAdminJWTInvalid) {
				t.Fatalf("%s: expected errAdminJWTInvalid, got %v", tc.name, err)
			}
		})
	}
}

func TestAuthVersionEnforcedHTTPPrecedenceAndFailClosed(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	secret := "auth-version-http-secret"
	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		RBACEnable:             true,
		AdminSecretKey:         secret,
		AuthVersionEnforce:     true,
	}

	legacyTok, err := issueAdminJWT("alice@example.invalid", secret, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("issueAdminJWT: %v", err)
	}
	versionedTok, err := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 2, secret, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("issueAdminJWTWithAuthVersion: %v", err)
	}

	t.Run("guard_missing_av_rejected_before_store", func(t *testing.T) {
		vStore := &fakeVersionedPermissionStore{}
		guard := newBusinessPermissionGuard(cfg, logger, vStore)
		downstreamCalled := false
		h := guard.wrap("graph:read", func(w http.ResponseWriter, _ *http.Request) {
			downstreamCalled = true
			WriteJSON(w, http.StatusOK, "ok", nil)
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/query", nil)
		req.Header.Set("Authorization", "Bearer "+legacyTok)
		h(rec, req)

		if rec.Code != http.StatusUnauthorized || rec.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("expected 401 Bearer, got %d %v", rec.Code, rec.Header())
		}
		if code := decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())); code != "TOKEN_REVOKED" {
			t.Fatalf("expected TOKEN_REVOKED, got %s", code)
		}
		if downstreamCalled || vStore.versionCalls != 0 {
			t.Fatalf("downstream (%v) and store (%d) must not be called", downstreamCalled, vStore.versionCalls)
		}
	})

	t.Run("guard_soft_rbac_false_never_soft_allows_revoked_or_store_errors", func(t *testing.T) {
		softCfg := cfg
		softCfg.RBACEnforceBusinessAPI = false

		for _, tc := range []struct {
			name     string
			store    adminPermissionStore
			wantCode int
			wantErr  string
		}{
			{"nil_store", nil, http.StatusServiceUnavailable, "AUTHZ_UNAVAILABLE"},
			{"legacy_unversioned_store", &fakeLegacyOnlyPermStore{}, http.StatusServiceUnavailable, "AUTHZ_UNAVAILABLE"},
			{"revoked_token", &fakeVersionedPermissionStore{checkErr: authz.ErrTokenRevoked}, http.StatusUnauthorized, "TOKEN_REVOKED"},
			{"db_error", &fakeVersionedPermissionStore{checkErr: errors.New("pg down")}, http.StatusServiceUnavailable, "AUTHZ_UNAVAILABLE"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				guard := newBusinessPermissionGuard(softCfg, logger, tc.store)
				downstreamCalled := false
				h := guard.wrap("graph:read", func(w http.ResponseWriter, _ *http.Request) {
					downstreamCalled = true
					WriteJSON(w, http.StatusOK, "ok", nil)
				})
				rec := httptest.NewRecorder()
				req := httptest.NewRequest(http.MethodGet, "/api/query", nil)
				req.Header.Set("Authorization", "Bearer "+versionedTok)
				h(rec, req)

				if rec.Code != tc.wantCode {
					t.Fatalf("%s: expected %d, got %d body=%s", tc.name, tc.wantCode, rec.Code, rec.Body.String())
				}
				if gotErr := decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())); gotErr != tc.wantErr {
					t.Fatalf("%s: expected error_code=%s, got %s", tc.name, tc.wantErr, gotErr)
				}
				if downstreamCalled {
					t.Fatalf("%s: downstream handler must NOT be called", tc.name)
				}
			})
		}
	})

	t.Run("qa_scope_uses_context_auth_version_and_fails_closed", func(t *testing.T) {
		vStore := &fakeVersionedPermissionStore{
			checkResult: authz.CheckResult{Allowed: true, Reason: "ok", UserID: 7, User: "alice", Email: "alice@example.invalid"},
			kbErr:       authz.ErrTokenRevoked,
		}
		guard := newBusinessPermissionGuard(cfg, logger, vStore)
		downstreamCalled := false
		h := guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
			target, sErr := resolveQARequestScope(r, "kb-1", nil)
			if sErr != nil {
				writeScopeError(w, sErr)
				return
			}
			if _, ok := guard.authorizeQAEffectiveKBIDs(w, r, nil, "qa:ask", target); !ok {
				return
			}
			downstreamCalled = true
			WriteJSON(w, http.StatusOK, "ok", nil)
		})
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/docqa?kb_id=kb-1", nil)
		req.Header.Set("Authorization", "Bearer "+versionedTok)
		h(rec, req)

		if rec.Code != http.StatusUnauthorized || decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != "TOKEN_REVOKED" {
			t.Fatalf("expected 401 TOKEN_REVOKED from qa_scope, got %d body=%s", rec.Code, rec.Body.String())
		}
		if downstreamCalled || vStore.kbVersionCalls != 1 {
			t.Fatalf("expected kbVersionCalls=1 and downstreamCalled=false, got calls=%d downstream=%v", vStore.kbVersionCalls, downstreamCalled)
		}

		// Legacy unversioned qaScopeAuthorizer must fail closed 503 when auth_version is active in ctx.
		_ = scope.SearchTarget{}
		guard2 := newBusinessPermissionGuard(cfg, logger, &fakeLegacyPermAndKBStore{})
		req2 := httptest.NewRequest(http.MethodPost, "/api/docqa?kb_id=kb-1", nil).WithContext(withAuthVersionCheckContext(context.Background(), adminstore.AuthVersionCheck{Enforce: true, HasAuthVersion: true, AuthVersion: 2}))
		req2.Header.Set("x-auth-user-name", "alice")
		rec2 := httptest.NewRecorder()
		target2, _ := resolveQARequestScope(req2, "kb-1", nil)
		if _, ok := guard2.authorizeQAEffectiveKBIDs(rec2, req2, nil, "qa:ask", target2); ok || rec2.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503 fail-closed on unversioned qaScopeAuthorizer, got ok=%v code=%d", ok, rec2.Code)
		}
	})

	t.Run("knowledge_bases_and_retrieval_mode_and_auth_routes", func(t *testing.T) {
		kbH := buildWorkspaceKnowledgeBasesHandler(logger, newBusinessPermissionGuard(cfg, logger, nil), &fakeLegacyOnlyKBStore{})
		for _, tc := range []struct {
			name   string
			tok    string
			status int
			code   string
		}{
			{"kb_missing_av", legacyTok, http.StatusUnauthorized, "TOKEN_REVOKED"},
			{"kb_unversioned_store", versionedTok, http.StatusServiceUnavailable, "AUTHZ_UNAVAILABLE"},
		} {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, workspaceKnowledgeBasesRoute, nil)
			req.Header.Set("Authorization", "Bearer "+tc.tok)
			kbH(rec, req)
			if rec.Code != tc.status || decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != tc.code {
				t.Fatalf("%s: expected %d %s, got %d body=%s", tc.name, tc.status, tc.code, rec.Code, rec.Body.String())
			}
		}

		// retrieval/mode missing av -> 401 INVALID_TOKEN (V2 §5.2); unversioned store with versioned token -> 503 AUTHZ_POLICY_UNAVAILABLE
		rmH := RetrievalModeTraceGuard(buildRetrievalModeNativeHandler(retrievalModeHandlerOptions{
			readGateOpen: true,
			authzStore:   &fakeRetrievalModeAuthzStore{result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7}},
			casStore:     &fakeRetrievalModeCASStore{},
			cfg:          cfg,
			logger:       logger,
		}), nil)

		recRM1 := httptest.NewRecorder()
		reqRM1 := httptest.NewRequest(http.MethodGet, retrievalModeCanonicalPath, nil)
		reqRM1.Header.Set("Authorization", "Bearer "+legacyTok)
		rmH.ServeHTTP(recRM1, reqRM1)
		if recRM1.Code != http.StatusUnauthorized || decodeErrorCode(t, decodeAPIEnvelope(t, recRM1.Body.Bytes())) != "INVALID_TOKEN" || recRM1.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Fatalf("retrieval/mode missing av expected 401 INVALID_TOKEN, got %d body=%s", recRM1.Code, recRM1.Body.String())
		}

		recRM2 := httptest.NewRecorder()
		reqRM2 := httptest.NewRequest(http.MethodGet, retrievalModeCanonicalPath, nil)
		reqRM2.Header.Set("Authorization", "Bearer "+versionedTok)
		rmH.ServeHTTP(recRM2, reqRM2)
		if recRM2.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, recRM2.Body.Bytes())) != "AUTHZ_POLICY_UNAVAILABLE" {
			t.Fatalf("retrieval/mode unversioned store expected 503 AUTHZ_POLICY_UNAVAILABLE, got %d body=%s", recRM2.Code, recRM2.Body.String())
		}

		// Login fail closed 503 TOKEN_ISSUE_FAILED when AuthVersionEnforce=true and user.AuthVersion <= 0
		loginH := buildAdminAuthLoginNativeHandler(logger, cfg, &fakeLegacyOnlyAuthStore{
			loginUser: adminstore.UserItem{ID: 7, Username: "alice", Email: "alice@example.invalid", AuthVersion: 0},
		})
		recLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(`{"username":"alice@example.invalid","password":"SafePass123"}`))
		loginH(recLogin, reqLogin)
		if recLogin.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, recLogin.Body.Bytes())) != "TOKEN_ISSUE_FAILED" {
			t.Fatalf("expected 503 TOKEN_ISSUE_FAILED when AuthVersion<=0 under enforce, got %d body=%s", recLogin.Code, recLogin.Body.String())
		}

		// Login emits uid+av when AuthVersion >= 1
		loginH2 := buildAdminAuthLoginNativeHandler(logger, cfg, &fakeLegacyOnlyAuthStore{
			loginUser: adminstore.UserItem{ID: 7, Username: "alice", Email: "alice@example.invalid", AuthVersion: 3},
		})
		recLogin2 := httptest.NewRecorder()
		reqLogin2 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/login", strings.NewReader(`{"username":"alice@example.invalid","password":"SafePass123"}`))
		loginH2(recLogin2, reqLogin2)
		if recLogin2.Code != http.StatusOK {
			t.Fatalf("expected 200 login, got %d body=%s", recLogin2.Code, recLogin2.Body.String())
		}
		envLogin := decodeAPIEnvelope(t, recLogin2.Body.Bytes())
		issuedTok := envLogin.Data.(map[string]any)["token"].(string)
		issuedClaims, err := newAdminJWTVerifier(secret).verify(issuedTok)
		if err != nil || !issuedClaims.HasUID || issuedClaims.UID != 7 || !issuedClaims.HasAuthVersion || issuedClaims.AuthVersion != 3 {
			t.Fatalf("unexpected issued claims: err=%v claims=%+v", err, issuedClaims)
		}

		// Profile/Auth endpoints reject missing av -> 401 TOKEN_REVOKED and fail closed 503 on unversioned store
		authHLogout := buildAdminAuthLogoutNativeHandler(logger, cfg, &fakeLegacyOnlyAuthStore{})
		recL := httptest.NewRecorder()
		reqL := httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/logout", nil)
		reqL.Header.Set("Authorization", "Bearer "+legacyTok)
		authHLogout(recL, reqL)
		if recL.Code != http.StatusUnauthorized || decodeErrorCode(t, decodeAPIEnvelope(t, recL.Body.Bytes())) != "TOKEN_REVOKED" {
			t.Fatalf("logout missing av expected 401 TOKEN_REVOKED, got %d body=%s", recL.Code, recL.Body.String())
		}

		recL2 := httptest.NewRecorder()
		reqL2 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/auth/logout", nil)
		reqL2.Header.Set("Authorization", "Bearer "+versionedTok)
		authHLogout(recL2, reqL2)
		if recL2.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, recL2.Body.Bytes())) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("logout unversioned store expected 503 ADMIN_STORE_UNAVAILABLE, got %d body=%s", recL2.Code, recL2.Body.String())
		}
	})

	t.Run("all_auth_and_profile_endpoints_enforce_and_fail_closed", func(t *testing.T) {
		legacyOnlyStore := &fakeAdminUserStore{
			profileUser: adminstore.UserItem{ID: 7, Username: "alice", Email: "alice@example.invalid"},
		}
		mux := http.NewServeMux()
		guard := newBusinessPermissionGuard(cfg, logger, &fakeLegacyOnlyPermStore{})
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, guard, legacyOnlyStore)

		endpoints := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodGet, "/api/v1/admin/auth/me", ""},
			{http.MethodGet, "/api/v1/admin/auth/profile", ""},
			{http.MethodPost, "/api/v1/admin/auth/logout", ""},
			{http.MethodPost, "/api/v1/admin/auth/change-password", `{"old_password":"OldPass123","new_password":"NewPass123"}`},
			{http.MethodGet, "/api/v1/admin/auth/authorize?permission=config:read", ""},
			{http.MethodGet, "/api/v1/admin/profile", ""},
			{http.MethodPut, "/api/v1/admin/profile", `{"full_name":"Alice B"}`},
			{http.MethodGet, "/api/v1/admin/profile/stats", ""},
			{http.MethodPut, "/api/v1/admin/profile/password", `{"old_password":"OldPass123","new_password":"NewPass123"}`},
		}

		for _, ep := range endpoints {
			// Legacy JWT without av under AuthVersionEnforce=true -> 401 TOKEN_REVOKED
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
			req.Header.Set("Authorization", "Bearer "+legacyTok)
			mux.ServeHTTP(rec, req)
			if rec.Code != http.StatusUnauthorized || decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != "TOKEN_REVOKED" || rec.Header().Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("%s %s missing av: expected 401 TOKEN_REVOKED, got %d body=%s", ep.method, ep.path, rec.Code, rec.Body.String())
			}

			// Versioned JWT against unversioned legacy store -> 503 fail closed (never degrades to legacy store)
			rec2 := httptest.NewRecorder()
			req2 := httptest.NewRequest(ep.method, ep.path, strings.NewReader(ep.body))
			req2.Header.Set("Authorization", "Bearer "+versionedTok)
			mux.ServeHTTP(rec2, req2)
			if rec2.Code != http.StatusServiceUnavailable {
				t.Fatalf("%s %s unversioned store: expected 503, got %d body=%s", ep.method, ep.path, rec2.Code, rec2.Body.String())
			}
		}

		// checkPermissionWithScope honors context authVersionCheck
		vPerm := &fakeVersionedPermissionStore{checkErr: authz.ErrTokenRevoked}
		gScoped := newBusinessPermissionGuard(cfg, logger, vPerm)
		reqScoped := httptest.NewRequest(http.MethodGet, "/api/documents/doc-1", nil).WithContext(
			withAuthVersionCheckContext(context.Background(), adminstore.AuthVersionCheck{Enforce: true, HasUID: true, UID: 7, HasAuthVersion: true, AuthVersion: 2}),
		)
		reqScoped.Header.Set("x-auth-user-name", "alice@example.invalid")
		if gScoped.checkPermissionWithScope(reqScoped, "kb:read", map[string]string{"x-kb-id": "kb-1"}) {
			t.Fatalf("expected checkPermissionWithScope to fail closed on ErrTokenRevoked")
		}
		if vPerm.versionCalls != 1 {
			t.Fatalf("expected CheckPermissionWithAuthVersion called once, got %d", vPerm.versionCalls)
		}
	})
}
