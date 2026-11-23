package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type fakeRetrievalModeAuthzStore struct {
	calls     int
	lastSub   string
	lastPerm  string
	scopePass bool
	result    adminstore.ConfigGlobalAuthzResult
}

func (f *fakeRetrievalModeAuthzStore) AuthorizeGlobalConfig(_ context.Context, subject string, perm string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult {
	f.calls++
	f.lastSub = subject
	f.lastPerm = perm
	if scopeValid != nil {
		f.scopePass = scopeValid()
		if !f.scopePass && f.result.Outcome == adminstore.ConfigGlobalAuthzAllowed {
			return adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzInvalidScope}
		}
	}
	return f.result
}

type fakeRetrievalModeCASStore struct {
	getCalls int
	putCalls int
	lastIn   adminstore.RetrievalModeInput
	lastAct  adminstore.RetrievalModeActor
	getDTO   adminstore.RetrievalModeDTO
	getErr   error
	putDTO   adminstore.RetrievalModeDTO
	putErr   error
}

func (f *fakeRetrievalModeCASStore) GetRetrievalMode(_ context.Context) (adminstore.RetrievalModeDTO, error) {
	f.getCalls++
	return f.getDTO, f.getErr
}

func (f *fakeRetrievalModeCASStore) CompareAndSwapRetrievalMode(_ context.Context, in adminstore.RetrievalModeInput, actor adminstore.RetrievalModeActor) (adminstore.RetrievalModeDTO, error) {
	f.putCalls++
	f.lastIn = in
	f.lastAct = actor
	return f.putDTO, f.putErr
}

type combinedRetrievalFakeConfigStore struct {
	fakeAdminConfigStore
	fakeRetrievalModeAuthzStore
	fakeRetrievalModeCASStore
}

func testRetrievalModeConfig() config.Config {
	return config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AdminSecretKey:             "unit-test-secret-key",
		RetrievalModeReadGateOpen:  true,
		RetrievalModeWriteGateOpen: true,
		AllowedOrigins:             []string{"http://localhost:5173"},
	}
}

func testRetrievalToken(t *testing.T, subject string, secret string, exp time.Time) string {
	t.Helper()
	tok, err := issueAdminJWT(subject, secret, exp)
	if err != nil {
		t.Fatalf("issueAdminJWT: %v", err)
	}
	return tok
}

func decodeAPIEnvelope(t *testing.T, body []byte) APIResponse {
	t.Helper()
	var env APIResponse
	if err := json.Unmarshal(body, &env); err != nil {
		t.Fatalf("decode envelope failed: %v body=%s", err, string(body))
	}
	return env
}

func decodeErrorCode(t *testing.T, env APIResponse) string {
	t.Helper()
	m, ok := env.Data.(map[string]interface{})
	if !ok {
		t.Fatalf("expected error data object, got %#v", env.Data)
	}
	if len(m) != 1 {
		t.Fatalf("expected only error_code in error data, got %#v", m)
	}
	code, _ := m["error_code"].(string)
	return code
}

func TestRetrievalModeTraceGuardStripsInboundAndHandlesRandFailure(t *testing.T) {
	t.Parallel()

	t.Run("strips_inbound_trace_and_propagation_headers_while_keeping_scope", func(t *testing.T) {
		fixedBytes := []byte{0x01, 0x23, 0x45, 0x67, 0x89, 0xab, 0xcd, 0xef, 0x10, 0x32, 0x54, 0x76, 0x98, 0xba, 0xdc, 0xfe}
		const wantTrace = "0123456789abcdef1032547698badcfe"

		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
			fakeRetrievalModeCASStore: fakeRetrievalModeCASStore{
				putDTO: adminstore.RetrievalModeDTO{
					ID:        101,
					Category:  "retrieval",
					Key:       "mode",
					Value:     "hybrid",
					UpdatedAt: func() *time.Time { tm := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC); return &tm }(),
					Version:   8,
				},
			},
		}

		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, newBusinessPermissionGuard(cfg, logger), store)

		chain := RetrievalModeTraceGuard(
			Trace(Recovery(logger, RequestLogging(logger, CORS(cfg.AllowedOrigins, mux)))),
			func(b []byte) (int, error) {
				copy(b, fixedBytes)
				return len(b), nil
			},
		)

		tok := testRetrievalToken(t, "alice@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))

		for _, target := range []string{
			"/api/v1/admin/config/retrieval/mode",
			"/api/v1/admin/config/Retrieval/Mode",
			"/api/v1/admin/config/%72etrieval/mode/",
		} {
			req := httptest.NewRequest(http.MethodPut, target, strings.NewReader(`{"value":"hybrid","expected_version":7}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Add("X-Trace-Id", "client-trace-1")
			req.Header.Add("X-Trace-Id", "secret-like-trace-2")
			req.Header.Set("x-auth-user-id", "999")
			req.Header.Set("x-auth-user-name", "spoofed")
			req.Header.Set("x-scope-tenant-id", "spoof-tenant")

			rec := httptest.NewRecorder()
			chain.ServeHTTP(rec, req)

			if gotTrace := rec.Header().Get(traceHeader); gotTrace != wantTrace {
				t.Fatalf("target=%s expected trace %q, got %q", target, wantTrace, gotTrace)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "no-store" {
				t.Fatalf("target=%s expected Cache-Control no-store, got %q", target, cc)
			}
			env := decodeAPIEnvelope(t, rec.Body.Bytes())
			if env.TraceID != wantTrace {
				t.Fatalf("target=%s expected envelope trace %q, got %q", target, wantTrace, env.TraceID)
			}
			if strings.Contains(rec.Body.String(), "client-trace-1") || strings.Contains(rec.Body.String(), "secret-like-trace-2") {
				t.Fatalf("target=%s reflected client trace in body: %s", target, rec.Body.String())
			}
			if req.Header.Get("x-auth-user-id") != "" || req.Header.Get("x-auth-user-name") != "" || req.Header.Get("x-scope-tenant-id") != "" {
				t.Fatalf("target=%s failed to strip propagation headers", target)
			}
		}
		if store.lastAct.ID != 7 || store.lastAct.TraceID != wantTrace {
			t.Fatalf("expected actor {7, %s}, got %#v", wantTrace, store.lastAct)
		}
	})

	t.Run("rand_failure_returns_503_with_no_trace_and_zero_downstream", func(t *testing.T) {
		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
		}
		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, newBusinessPermissionGuard(cfg, logger), store)

		chain := RetrievalModeTraceGuard(
			Trace(mux),
			func(b []byte) (int, error) { return 0, errors.New("entropy exhausted") },
		)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/config/retrieval/mode", nil)
		req.Header.Set("X-Trace-Id", "client-trace-must-not-echo")
		rec := httptest.NewRecorder()
		chain.ServeHTTP(rec, req)

		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("expected 503, got %d", rec.Code)
		}
		if rec.Header().Get(traceHeader) != "" {
			t.Fatalf("expected no X-Trace-Id header, got %q", rec.Header().Get(traceHeader))
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("expected no-store header")
		}
		if strings.Contains(rec.Body.String(), "trace_id") || strings.Contains(rec.Body.String(), "client-trace") {
			t.Fatalf("unexpected trace_id in body: %s", rec.Body.String())
		}
		env := decodeAPIEnvelope(t, rec.Body.Bytes())
		if decodeErrorCode(t, env) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("unexpected error code: %#v", env)
		}
		if store.fakeRetrievalModeAuthzStore.calls != 0 || store.fakeRetrievalModeCASStore.getCalls != 0 {
			t.Fatalf("expected zero downstream calls on rand failure")
		}
	})

	t.Run("non_target_route_preserves_normal_trace_behavior", func(t *testing.T) {
		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, newBusinessPermissionGuard(cfg, logger), &combinedRetrievalFakeConfigStore{})
		chain := RetrievalModeTraceGuard(Trace(mux), func(b []byte) (int, error) {
			return 0, errors.New("should not run for non-target")
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/monitor/health/simple", nil)
		req.Header.Set("X-Trace-Id", "keep-inbound-trace")
		rec := httptest.NewRecorder()
		chain.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || rec.Header().Get("X-Trace-Id") != "keep-inbound-trace" {
			t.Fatalf("unexpected non-target behavior: status=%d trace=%q", rec.Code, rec.Header().Get("X-Trace-Id"))
		}
	})
}

func TestRetrievalModeS0AuthzTableAndAliases(t *testing.T) {
	t.Parallel()

	secret := "unit-test-secret-key"
	validTok := testRetrievalToken(t, "alice@example.invalid", secret, time.Now().Add(time.Hour))
	expiredTok := testRetrievalToken(t, "alice@example.invalid", secret, time.Now().Add(-time.Hour))
	badSigTok := validTok[:len(validTok)-2] + "xx"

	cases := []struct {
		name          string
		method        string
		target        string
		cfgMod        func(*config.Config)
		nilAuthz      bool
		authHeaders   []string
		scopeHeader   [2]string
		scopeQuery    string
		authzOutcome  adminstore.ConfigGlobalAuthzOutcome
		wantStatus    int
		wantErrCode   string
		wantChallenge bool
		wantAuthzCall int
	}{
		{
			name:          "mode_not_go_db",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			cfgMod:        func(c *config.Config) { c.RBACAuthzMode = "local_jwt_soft" },
			authHeaders:   []string{"Bearer " + validTok},
			wantStatus:    http.StatusServiceUnavailable,
			wantErrCode:   "AUTHZ_POLICY_UNAVAILABLE",
			wantChallenge: false,
		},
		{
			name:          "enforce_false",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			cfgMod:        func(c *config.Config) { c.RBACEnforceBusinessAPI = false },
			authHeaders:   []string{"Bearer " + validTok},
			wantStatus:    http.StatusServiceUnavailable,
			wantErrCode:   "AUTHZ_POLICY_UNAVAILABLE",
			wantChallenge: false,
		},
		{
			name:          "nil_authz_store",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			nilAuthz:      true,
			authHeaders:   []string{"Bearer " + validTok},
			wantStatus:    http.StatusServiceUnavailable,
			wantErrCode:   "AUTHZ_POLICY_UNAVAILABLE",
			wantChallenge: false,
		},
		{
			name:          "missing_auth_header",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "UNAUTHORIZED",
			wantChallenge: true,
		},
		{
			name:          "whitespace_auth_header",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"   "},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "UNAUTHORIZED",
			wantChallenge: true,
		},
		{
			name:          "wrong_scheme_basic",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Basic dXNlcjpwYXNz"},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "UNAUTHORIZED",
			wantChallenge: true,
		},
		{
			name:          "empty_bearer",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer   "},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "UNAUTHORIZED",
			wantChallenge: true,
		},
		{
			name:          "duplicate_auth_headers",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok, "Bearer " + validTok},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "INVALID_TOKEN",
			wantChallenge: true,
		},
		{
			name:          "comma_merged_auth_header",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok + ", Bearer " + validTok},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "INVALID_TOKEN",
			wantChallenge: true,
		},
		{
			name:          "malformed_token",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer not-a-jwt"},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "INVALID_TOKEN",
			wantChallenge: true,
		},
		{
			name:          "bad_signature",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + badSigTok},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "INVALID_TOKEN",
			wantChallenge: true,
		},
		{
			name:          "expired_jwt",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + expiredTok},
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "TOKEN_EXPIRED",
			wantChallenge: true,
		},
		{
			name:          "s0_identity_rejected",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok},
			authzOutcome:  adminstore.ConfigGlobalAuthzIdentityRejected,
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "INVALID_TOKEN",
			wantChallenge: true,
			wantAuthzCall: 1,
		},
		{
			name:          "scope_header_rejected_after_s0",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok},
			scopeHeader:   [2]string{"x-tenant-id", "t1"},
			authzOutcome:  adminstore.ConfigGlobalAuthzAllowed,
			wantStatus:    http.StatusBadRequest,
			wantErrCode:   "INVALID_SCOPE",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
		{
			name:          "scope_query_rejected_after_s0",
			method:        http.MethodPut,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok},
			scopeQuery:    "?kb_id=kb1",
			authzOutcome:  adminstore.ConfigGlobalAuthzAllowed,
			wantStatus:    http.StatusBadRequest,
			wantErrCode:   "INVALID_SCOPE",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
		{
			name:          "denied_403",
			method:        http.MethodPut,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok},
			authzOutcome:  adminstore.ConfigGlobalAuthzDenied,
			wantStatus:    http.StatusForbidden,
			wantErrCode:   "PERMISSION_DENIED",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
		{
			name:          "unavailable_503",
			method:        http.MethodGet,
			target:        retrievalModeCanonicalPath,
			authHeaders:   []string{"Bearer " + validTok},
			authzOutcome:  adminstore.ConfigGlobalAuthzUnavailable,
			wantStatus:    http.StatusServiceUnavailable,
			wantErrCode:   "AUTHZ_POLICY_UNAVAILABLE",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
		{
			name:          "unauthenticated_alias_blocked_at_401_not_404",
			method:        http.MethodPut,
			target:        "/api/v1/admin/config/Retrieval/Mode/",
			wantStatus:    http.StatusUnauthorized,
			wantErrCode:   "UNAUTHORIZED",
			wantChallenge: true,
			wantAuthzCall: 0,
		},
		{
			name:          "authenticated_alias_rejected_with_404",
			method:        http.MethodPut,
			target:        "/api/v1/admin/config/Retrieval/Mode",
			authHeaders:   []string{"Bearer " + validTok},
			authzOutcome:  adminstore.ConfigGlobalAuthzAllowed,
			wantStatus:    http.StatusNotFound,
			wantErrCode:   "NOT_FOUND",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
		{
			name:          "authenticated_percent_encoded_alias_rejected_with_404",
			method:        http.MethodGet,
			target:        "/api/v1/admin/config/%72etrieval/mode",
			authHeaders:   []string{"Bearer " + validTok},
			authzOutcome:  adminstore.ConfigGlobalAuthzAllowed,
			wantStatus:    http.StatusNotFound,
			wantErrCode:   "NOT_FOUND",
			wantChallenge: false,
			wantAuthzCall: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := testRetrievalModeConfig()
			if tc.cfgMod != nil {
				tc.cfgMod(&cfg)
			}
			authz := &fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: tc.authzOutcome, UserID: 7},
			}
			cas := &fakeRetrievalModeCASStore{}
			var authzArg retrievalModeAuthzStore = authz
			if tc.nilAuthz {
				authzArg = nil
			}
			h := RetrievalModeTraceGuard(
				buildRetrievalModeNativeHandler(retrievalModeHandlerOptions{
					readGateOpen:  cfg.RetrievalModeReadGateOpen,
					writeGateOpen: cfg.RetrievalModeWriteGateOpen,
					authzStore:    authzArg,
					casStore:      cas,
					cfg:           cfg,
					logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
				}),
				nil,
			)

			req := httptest.NewRequest(tc.method, tc.target+tc.scopeQuery, nil)
			req.Header.Set("X-Trace-Id", "spoofed-inbound-trace")
			for _, av := range tc.authHeaders {
				req.Header.Add("Authorization", av)
			}
			if tc.scopeHeader[0] != "" {
				req.Header.Set(tc.scopeHeader[0], tc.scopeHeader[1])
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", rec.Code, tc.wantStatus, rec.Body.String())
			}
			if gotChallenge := rec.Header().Get("WWW-Authenticate"); (gotChallenge == "Bearer") != tc.wantChallenge {
				t.Fatalf("WWW-Authenticate=%q wantChallenge=%v", gotChallenge, tc.wantChallenge)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("expected Cache-Control no-store")
			}
			if strings.Contains(rec.Body.String(), "spoofed-inbound-trace") {
				t.Fatalf("reflected inbound trace in body")
			}
			env := decodeAPIEnvelope(t, rec.Body.Bytes())
			if gotCode := decodeErrorCode(t, env); gotCode != tc.wantErrCode {
				t.Fatalf("error_code=%q want=%q", gotCode, tc.wantErrCode)
			}
			if authz.calls != tc.wantAuthzCall {
				t.Fatalf("authz calls=%d want=%d", authz.calls, tc.wantAuthzCall)
			}
			if cas.getCalls != 0 || cas.putCalls != 0 {
				t.Fatalf("expected zero CAS calls on authz/alias rejection")
			}
		})
	}
}

func TestRetrievalModeClosedGatesValidationAndH05Bypasses(t *testing.T) {
	t.Parallel()

	secret := "unit-test-secret-key"
	tok := testRetrievalToken(t, "alice@example.invalid", secret, time.Now().Add(time.Hour))

	t.Run("closed_gates_precede_body_parsing", func(t *testing.T) {
		cfg := testRetrievalModeConfig()
		cfg.RetrievalModeReadGateOpen = false
		cfg.RetrievalModeWriteGateOpen = false
		authz := &fakeRetrievalModeAuthzStore{result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7}}
		cas := &fakeRetrievalModeCASStore{}
		h := RetrievalModeTraceGuard(
			buildRetrievalModeNativeHandler(retrievalModeHandlerOptions{
				readGateOpen:  false,
				writeGateOpen: false,
				authzStore:    authz,
				casStore:      cas,
				cfg:           cfg,
				logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
			}),
			nil,
		)

		getReq := httptest.NewRequest(http.MethodGet, retrievalModeCanonicalPath, nil)
		getReq.Header.Set("Authorization", "Bearer "+tok)
		getRec := httptest.NewRecorder()
		h.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, getRec.Body.Bytes())) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("closed read gate: status=%d body=%s", getRec.Code, getRec.Body.String())
		}

		putReq := httptest.NewRequest(http.MethodPut, retrievalModeCanonicalPath, strings.NewReader(`NOT EVEN JSON`))
		putReq.Header.Set("Authorization", "Bearer "+tok)
		putReq.Header.Set("Content-Type", "text/plain")
		putRec := httptest.NewRecorder()
		h.ServeHTTP(putRec, putReq)
		if putRec.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, putRec.Body.Bytes())) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("closed write gate must return 503 before body parse: status=%d body=%s", putRec.Code, putRec.Body.String())
		}
		if cas.getCalls != 0 || cas.putCalls != 0 {
			t.Fatalf("expected zero CAS calls on closed gate")
		}
	})

	t.Run("h05_write_bypasses_and_unsupported_method", func(t *testing.T) {
		cfg := testRetrievalModeConfig()
		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
		}
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		guard := newBusinessPermissionGuard(config.Config{RBACEnforceBusinessAPI: false}, logger)
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, guard, store)
		chain := RetrievalModeTraceGuard(Trace(mux), nil)

		delReq := httptest.NewRequest(http.MethodDelete, retrievalModeCanonicalPath, nil)
		delReq.Header.Set("Authorization", "Bearer "+tok)
		delRec := httptest.NewRecorder()
		chain.ServeHTTP(delRec, delReq)
		if delRec.Code != http.StatusConflict || decodeErrorCode(t, decodeAPIEnvelope(t, delRec.Body.Bytes())) != "CONFIG_CAS_REQUIRED" {
			t.Fatalf("DELETE retrieval/mode: status=%d body=%s", delRec.Code, delRec.Body.String())
		}

		postCanonicalReq := httptest.NewRequest(http.MethodPost, retrievalModeCanonicalPath, strings.NewReader(`{}`))
		postCanonicalReq.Header.Set("Authorization", "Bearer "+tok)
		postCanonicalRec := httptest.NewRecorder()
		chain.ServeHTTP(postCanonicalRec, postCanonicalReq)
		if postCanonicalRec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("POST retrieval/mode expected 405, got %d", postCanonicalRec.Code)
		}

		createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config", strings.NewReader(`{"category":"Retrieval","key":"mode","value":"hybrid"}`))
		createReq.Header.Set("Content-Type", "application/json")
		createRec := httptest.NewRecorder()
		chain.ServeHTTP(createRec, createReq)
		if createRec.Code != http.StatusConflict || decodeErrorCode(t, decodeAPIEnvelope(t, createRec.Body.Bytes())) != "CONFIG_CAS_REQUIRED" {
			t.Fatalf("POST create retrieval/mode: status=%d body=%s", createRec.Code, createRec.Body.String())
		}
		if store.fakeAdminConfigStore.createReq.Key != "" {
			t.Fatalf("expected zero CreateConfig store call")
		}

		for _, batchBody := range []string{
			`{"configs":[{"category":"retrieval","key":"mode","value":"hybrid"},{"category":"ai_service","key":"model","value":"gpt-4o"}]}`,
			`{"configs":[{"category":"ai_service","key":"provider","value":"openai"},{"category":"Retrieval","key":"Mode","value":"hybrid"},{"category":"nl2cypher","key":"enabled","value":"true"}]}`,
			`{"configs":[{"category":"ai_service","key":"model","value":"gpt-4o"},{"category":" retrieval ","key":" mode ","value":"vector"}]}`,
		} {
			bReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/config/batch", bytes.NewBufferString(batchBody))
			bReq.Header.Set("Content-Type", "application/json")
			bRec := httptest.NewRecorder()
			chain.ServeHTTP(bRec, bReq)
			if bRec.Code != http.StatusConflict || decodeErrorCode(t, decodeAPIEnvelope(t, bRec.Body.Bytes())) != "CONFIG_CAS_REQUIRED" {
				t.Fatalf("mixed batch %s: status=%d body=%s", batchBody, bRec.Code, bRec.Body.String())
			}
		}
		if len(store.fakeAdminConfigStore.batchReq.Items) != 0 {
			t.Fatalf("expected zero BatchUpdateConfigs store calls on rejected batches")
		}
	})
}

func TestRetrievalModeHTTPGetAndPutMappings(t *testing.T) {
	t.Parallel()

	secret := "unit-test-secret-key"
	tok := testRetrievalToken(t, "alice@example.invalid", secret, time.Now().Add(time.Hour))
	fixedTrace := strings.Repeat("a", 32)
	fixedRand := func(b []byte) (int, error) {
		for i := range b {
			b[i] = 0xaa
		}
		return len(b), nil
	}
	tm := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

	newHandler := func(cas *fakeRetrievalModeCASStore) http.Handler {
		cfg := testRetrievalModeConfig()
		authz := &fakeRetrievalModeAuthzStore{result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7}}
		return RetrievalModeTraceGuard(
			buildRetrievalModeNativeHandler(retrievalModeHandlerOptions{
				readGateOpen:  true,
				writeGateOpen: true,
				authzStore:    authz,
				casStore:      cas,
				cfg:           cfg,
				logger:        slog.New(slog.NewTextHandler(io.Discard, nil)),
			}),
			fixedRand,
		)
	}

	t.Run("get_200_404_503", func(t *testing.T) {
		uid := int64(7)
		casOK := &fakeRetrievalModeCASStore{
			getDTO: adminstore.RetrievalModeDTO{
				ID: 101, Category: "retrieval", Key: "mode", Value: "keyword",
				UpdatedBy: &uid, UpdatedAt: &tm, Version: 7,
			},
		}
		req := httptest.NewRequest(http.MethodGet, retrievalModeCanonicalPath, nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		newHandler(casOK).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET 200 got %d %s", rec.Code, rec.Body.String())
		}
		env := decodeAPIEnvelope(t, rec.Body.Bytes())
		if env.Message != "获取成功" || env.TraceID != fixedTrace {
			t.Fatalf("unexpected GET envelope: %#v", env)
		}

		cas404 := &fakeRetrievalModeCASStore{getErr: &adminstore.RetrievalModeError{Status: 404, Code: "NOT_FOUND", Message: "配置不存在"}}
		rec404 := httptest.NewRecorder()
		newHandler(cas404).ServeHTTP(rec404, req)
		if rec404.Code != http.StatusNotFound || decodeErrorCode(t, decodeAPIEnvelope(t, rec404.Body.Bytes())) != "NOT_FOUND" {
			t.Fatalf("GET 404 got %d %s", rec404.Code, rec404.Body.String())
		}

		cas503 := &fakeRetrievalModeCASStore{getErr: adminstore.RetrievalModeUnavailable()}
		rec503 := httptest.NewRecorder()
		newHandler(cas503).ServeHTTP(rec503, req)
		if rec503.Code != http.StatusServiceUnavailable || decodeErrorCode(t, decodeAPIEnvelope(t, rec503.Body.Bytes())) != "ADMIN_STORE_UNAVAILABLE" {
			t.Fatalf("GET 503 got %d %s", rec503.Code, rec503.Body.String())
		}
	})

	t.Run("put_media_body_and_cas_error_mappings", func(t *testing.T) {
		badRequests := []struct {
			name   string
			ct     []string
			body   string
		}{
			{"missing_ct", nil, `{"value":"hybrid","expected_version":7}`},
			{"plain_ct", []string{"text/plain"}, `{"value":"hybrid","expected_version":7}`},
			{"multi_ct", []string{"application/json", "application/json"}, `{"value":"hybrid","expected_version":7}`},
			{"dup_charset", []string{"application/json; charset=utf-8; charset=utf-8"}, `{"value":"hybrid","expected_version":7}`},
			{"legacy_no_version", []string{"application/json"}, `{"value":"hybrid"}`},
			{"unknown_field_description", []string{"application/json"}, `{"value":"hybrid","expected_version":7,"description":"x"}`},
			{"string_version", []string{"application/json"}, `{"value":"hybrid","expected_version":"7"}`},
			{"invalid_mode", []string{"application/json"}, `{"value":"HYBRID","expected_version":7}`},
		}
		for _, tc := range badRequests {
			cas := &fakeRetrievalModeCASStore{}
			req := httptest.NewRequest(http.MethodPut, retrievalModeCanonicalPath, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+tok)
			for _, ct := range tc.ct {
				req.Header.Add("Content-Type", ct)
			}
			rec := httptest.NewRecorder()
			newHandler(cas).ServeHTTP(rec, req)
			if rec.Code != http.StatusBadRequest || decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != "INVALID_BODY" {
				t.Fatalf("%s expected 400 INVALID_BODY, got %d %s", tc.name, rec.Code, rec.Body.String())
			}
			if cas.putCalls != 0 {
				t.Fatalf("%s must not invoke CAS on 400", tc.name)
			}
		}

		for _, errCase := range []struct {
			name     string
			err      error
			wantHTTP int
			wantCode string
		}{
			{"conflict", &adminstore.RetrievalModeError{Status: 409, Code: "VERSION_CONFLICT", Message: "配置版本已变更"}, 409, "VERSION_CONFLICT"},
			{"unknown", &adminstore.RetrievalModeError{Status: 503, Code: "UNKNOWN_COMMIT", Message: "保存结果待核实"}, 503, "UNKNOWN_COMMIT"},
			{"unavailable", adminstore.RetrievalModeUnavailable(), 503, "ADMIN_STORE_UNAVAILABLE"},
			{"missing", &adminstore.RetrievalModeError{Status: 404, Code: "NOT_FOUND", Message: "配置不存在"}, 404, "NOT_FOUND"},
		} {
			cas := &fakeRetrievalModeCASStore{putErr: errCase.err}
			req := httptest.NewRequest(http.MethodPut, retrievalModeCanonicalPath, strings.NewReader(`{"value":"hybrid","expected_version":7}`))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", `Application/JSON; Charset="UTF-8"`)
			rec := httptest.NewRecorder()
			newHandler(cas).ServeHTTP(rec, req)
			if rec.Code != errCase.wantHTTP || decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != errCase.wantCode {
				t.Fatalf("%s got %d %s", errCase.name, rec.Code, rec.Body.String())
			}
			if cas.putCalls != 1 || cas.lastAct.ID != 7 || cas.lastAct.TraceID != fixedTrace {
				t.Fatalf("%s actor/trace mismatch: %#v", errCase.name, cas.lastAct)
			}
		}
	})
}

func TestRetrievalModeTraceGuardDotSegmentsAndDoubleSlash(t *testing.T) {
	t.Parallel()

	dirtyPaths := []string{
		"/api/v1/admin/config/foo/../retrieval/mode",
		"/api/v1/admin/config/./retrieval/mode",
		"/api/v1/admin/foo/../config/retrieval/mode",
		"//api/v1/admin/config/retrieval/mode",
		"/api/v1/admin/config/foo/%2e%2e/retrieval/mode",
	}

	t.Run("negative_non_target_subpaths_return_false", func(t *testing.T) {
		for _, nonTarget := range []string{
			"/api/v1/admin/config/retrieval/mode/..",
			"/api/v1/admin/config/retrieval/mode/extra",
		} {
			u, err := url.Parse("http://example.invalid" + nonTarget)
			if err != nil {
				t.Fatalf("url.Parse(%q): %v", nonTarget, err)
			}
			if isRetrievalModeTraceTarget(u) {
				t.Fatalf("expected isRetrievalModeTraceTarget(%q) == false", nonTarget)
			}
		}
	})

	t.Run("full_mux_chain_replaces_spoofed_trace_on_301_and_encoded_401_404", func(t *testing.T) {
		fixedBytes := []byte{0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xaa, 0xbb, 0xcc, 0xdd, 0xee, 0xff, 0x00}
		const wantTrace = "112233445566778899aabbccddeeff00"

		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
		}
		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, newBusinessPermissionGuard(cfg, logger), store)
		chain := RetrievalModeTraceGuard(
			Trace(Recovery(logger, RequestLogging(logger, CORS(cfg.AllowedOrigins, mux)))),
			func(b []byte) (int, error) {
				copy(b, fixedBytes)
				return len(b), nil
			},
		)

		ts := httptest.NewServer(chain)
		defer ts.Close()
		client := &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		tok := testRetrievalToken(t, "alice@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))

		muxRedirectPaths := []string{
			"/api/v1/admin/config/foo/../retrieval/mode",
			"/api/v1/admin/config/./retrieval/mode",
			"/api/v1/admin/foo/../config/retrieval/mode",
			"//api/v1/admin/config/retrieval/mode",
		}
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			for _, p := range muxRedirectPaths {
				var body io.Reader
				if method == http.MethodPut {
					body = strings.NewReader(`{"value":"hybrid","expected_version":7}`)
				}
				req, err := http.NewRequest(method, ts.URL+p, body)
				if err != nil {
					t.Fatalf("NewRequest(%s %s): %v", method, p, err)
				}
				req.Header.Set("Authorization", "Bearer "+tok)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("X-Trace-Id", "spoofed-dirty")
				req.Header.Set("x-auth-user-id", "999")
				resp, err := client.Do(req)
				if err != nil {
					t.Fatalf("client.Do(%s %s): %v", method, p, err)
				}
				_ = resp.Body.Close()
				if resp.StatusCode != http.StatusMovedPermanently {
					t.Fatalf("%s %s expected 301 from ServeMux, got %d", method, p, resp.StatusCode)
				}
				if got := resp.Header.Get(traceHeader); got != wantTrace {
					t.Fatalf("%s %s expected X-Trace-Id %q, got %q (must never echo spoofed-dirty)", method, p, wantTrace, got)
				}
			}
		}
		if store.fakeRetrievalModeAuthzStore.calls != 0 || store.fakeRetrievalModeCASStore.getCalls != 0 || store.fakeRetrievalModeCASStore.putCalls != 0 {
			t.Fatalf("expected zero authz/CAS calls on 301 redirects")
		}

		// Go 1.22 ServeMux runs cleanPath on EscapedPath(), so %2e%2e bypasses 301
		// and enters buildAdminConfigHandler -> retrievalModeHandler directly.
		// RetrievalModeTraceGuard must still replace spoofed X-Trace-Id on both 401 and 404.
		encodedDotPath := "/api/v1/admin/config/foo/%2e%2e/retrieval/mode"
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			var unauthBody io.Reader
			if method == http.MethodPut {
				unauthBody = strings.NewReader(`{"value":"hybrid","expected_version":7}`)
			}
			unauthReq, err := http.NewRequest(method, ts.URL+encodedDotPath, unauthBody)
			if err != nil {
				t.Fatalf("NewRequest(unauth %s %s): %v", method, encodedDotPath, err)
			}
			unauthReq.Header.Set("Content-Type", "application/json")
			unauthReq.Header.Set("X-Trace-Id", "spoofed-dirty")
			unauthResp, err := client.Do(unauthReq)
			if err != nil {
				t.Fatalf("client.Do(unauth %s %s): %v", method, encodedDotPath, err)
			}
			_ = unauthResp.Body.Close()
			if unauthResp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("unauth %s %s expected 401, got %d", method, encodedDotPath, unauthResp.StatusCode)
			}
			if got := unauthResp.Header.Get(traceHeader); got != wantTrace {
				t.Fatalf("unauth %s %s expected X-Trace-Id %q, got %q", method, encodedDotPath, wantTrace, got)
			}

			var authBody io.Reader
			if method == http.MethodPut {
				authBody = strings.NewReader(`{"value":"hybrid","expected_version":7}`)
			}
			authReq, err := http.NewRequest(method, ts.URL+encodedDotPath, authBody)
			if err != nil {
				t.Fatalf("NewRequest(auth %s %s): %v", method, encodedDotPath, err)
			}
			authReq.Header.Set("Authorization", "Bearer "+tok)
			authReq.Header.Set("Content-Type", "application/json")
			authReq.Header.Set("X-Trace-Id", "spoofed-dirty")
			authReq.Header.Set("x-auth-user-id", "999")
			authResp, err := client.Do(authReq)
			if err != nil {
				t.Fatalf("client.Do(auth %s %s): %v", method, encodedDotPath, err)
			}
			rawAuthBody, _ := io.ReadAll(authResp.Body)
			_ = authResp.Body.Close()
			if authResp.StatusCode != http.StatusNotFound || decodeErrorCode(t, decodeAPIEnvelope(t, rawAuthBody)) != "NOT_FOUND" {
				t.Fatalf("auth %s %s expected 404 NOT_FOUND, got %d %s", method, encodedDotPath, authResp.StatusCode, string(rawAuthBody))
			}
			if got := authResp.Header.Get(traceHeader); got != wantTrace {
				t.Fatalf("auth %s %s expected X-Trace-Id %q, got %q", method, encodedDotPath, wantTrace, got)
			}
		}
		if store.fakeRetrievalModeAuthzStore.calls != 2 || store.fakeRetrievalModeCASStore.getCalls != 0 || store.fakeRetrievalModeCASStore.putCalls != 0 {
			t.Fatalf("expected 2 authz calls (auth GET+PUT %%2e%%2e) and zero CAS calls, got authz=%d get=%d put=%d", store.fakeRetrievalModeAuthzStore.calls, store.fakeRetrievalModeCASStore.getCalls, store.fakeRetrievalModeCASStore.putCalls)
		}
	})

	t.Run("rand_failure_on_dot_and_double_slash_paths_returns_503_no_trace", func(t *testing.T) {
		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
		}
		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		mux := http.NewServeMux()
		registerAdminControlPlaneRoutesWithContext(mux, cfg, logger, nil, nil, newAPIMetrics(10), nil, nil, newBusinessPermissionGuard(cfg, logger), store)
		chain := RetrievalModeTraceGuard(
			Trace(mux),
			func(b []byte) (int, error) { return 0, errors.New("rng down") },
		)

		for _, method := range []string{http.MethodGet, http.MethodPut} {
			for _, p := range dirtyPaths {
				req := httptest.NewRequest(method, "http://example.invalid"+p, nil)
				req.Header.Set("X-Trace-Id", "spoofed-dirty")
				rec := httptest.NewRecorder()
				chain.ServeHTTP(rec, req)
				if rec.Code != http.StatusServiceUnavailable {
					t.Fatalf("%s %s expected 503 on rng fail, got %d", method, p, rec.Code)
				}
				if rec.Header().Get(traceHeader) != "" || strings.Contains(rec.Body.String(), "trace_id") || strings.Contains(rec.Body.String(), "spoofed-dirty") {
					t.Fatalf("%s %s leaked trace on rng fail: hdr=%q body=%s", method, p, rec.Header().Get(traceHeader), rec.Body.String())
				}
				if decodeErrorCode(t, decodeAPIEnvelope(t, rec.Body.Bytes())) != "ADMIN_STORE_UNAVAILABLE" {
					t.Fatalf("%s %s unexpected error code: %s", method, p, rec.Body.String())
				}
			}
		}
		if store.fakeRetrievalModeAuthzStore.calls != 0 || store.fakeRetrievalModeCASStore.getCalls != 0 || store.fakeRetrievalModeCASStore.putCalls != 0 {
			t.Fatalf("expected zero downstream calls on rng failure")
		}
	})

	t.Run("direct_non_mux_admin_config_handler_rejects_unauthenticated_401_and_authenticated_404", func(t *testing.T) {
		cfg := testRetrievalModeConfig()
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		store := &combinedRetrievalFakeConfigStore{
			fakeRetrievalModeAuthzStore: fakeRetrievalModeAuthzStore{
				result: adminstore.ConfigGlobalAuthzResult{Outcome: adminstore.ConfigGlobalAuthzAllowed, UserID: 7},
			},
		}
		guard := newBusinessPermissionGuard(cfg, logger)
		configHandler := RetrievalModeTraceGuard(
			buildAdminConfigHandler(cfg, logger, nil, nil, guard, store, &adminModelConnectionSnapshotStore{}),
			nil,
		)
		tok := testRetrievalToken(t, "alice@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))

		for _, method := range []string{http.MethodGet, http.MethodPut} {
			for _, p := range dirtyPaths {
				var body io.Reader
				if method == http.MethodPut {
					body = strings.NewReader(`{"value":"hybrid","expected_version":7}`)
				}
				// Unauthenticated -> 401 UNAUTHORIZED (zero authz/CAS)
				unauthReq := httptest.NewRequest(method, "http://example.invalid"+p, body)
				unauthReq.Header.Set("X-Trace-Id", "spoofed-dirty")
				unauthRec := httptest.NewRecorder()
				configHandler.ServeHTTP(unauthRec, unauthReq)
				if unauthRec.Code != http.StatusUnauthorized || decodeErrorCode(t, decodeAPIEnvelope(t, unauthRec.Body.Bytes())) != "UNAUTHORIZED" {
					t.Fatalf("unauth %s %s expected 401 UNAUTHORIZED, got %d %s", method, p, unauthRec.Code, unauthRec.Body.String())
				}

				// Authenticated -> 404 NOT_FOUND (zero CAS/legacy writes)
				var authBody io.Reader
				if method == http.MethodPut {
					authBody = strings.NewReader(`{"value":"hybrid","expected_version":7}`)
				}
				authReq := httptest.NewRequest(method, "http://example.invalid"+p, authBody)
				authReq.Header.Set("Authorization", "Bearer "+tok)
				authReq.Header.Set("Content-Type", "application/json")
				authReq.Header.Set("X-Trace-Id", "spoofed-dirty")
				authRec := httptest.NewRecorder()
				configHandler.ServeHTTP(authRec, authReq)
				if authRec.Code != http.StatusNotFound || decodeErrorCode(t, decodeAPIEnvelope(t, authRec.Body.Bytes())) != "NOT_FOUND" {
					t.Fatalf("auth %s %s expected 404 NOT_FOUND, got %d %s", method, p, authRec.Code, authRec.Body.String())
				}
				if got := authRec.Header().Get(traceHeader); !validRetrievalTraceHex(got) || got == "spoofed-dirty" {
					t.Fatalf("auth %s %s invalid trace header %q", method, p, got)
				}
			}
		}
		if store.fakeRetrievalModeCASStore.getCalls != 0 || store.fakeRetrievalModeCASStore.putCalls != 0 || store.fakeAdminConfigStore.updateReq.Key != "" {
			t.Fatalf("expected zero CAS or legacy store calls on uncanonical paths")
		}
	})
}
