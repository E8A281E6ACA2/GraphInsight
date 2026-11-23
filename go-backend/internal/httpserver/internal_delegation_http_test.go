package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
	"graphinsight/go-backend/internal/proxy"
)

const (
	testDelegationAdminSecret    = "test-admin-secret-key-040-03-do-not-reuse"
	testDelegationInternalSecret = "test-internal-service-secret-040-03-distinct-key"
)

type fakeDelegationAuthKBStore struct {
	checkResult   authz.CheckResult
	checkErr      error
	kbIDs         []string
	allKBs        bool
	kbErr         error
	kbRows        map[string]adminstore.KnowledgeBaseItem
}

func (s *fakeDelegationAuthKBStore) CheckPermission(_ context.Context, _ string, _ string, _ map[string]string) (authz.CheckResult, error) {
	return s.checkResult, s.checkErr
}

func (s *fakeDelegationAuthKBStore) CheckPermissionWithAuthVersion(_ context.Context, _ string, _ string, _ map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	return s.checkResult, s.checkErr
}

func (s *fakeDelegationAuthKBStore) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	return s.kbIDs, s.allKBs, s.kbErr
}

func (s *fakeDelegationAuthKBStore) AuthorizedKBIDsWithAuthVersion(_ context.Context, _ string, _ adminstore.AuthVersionCheck, _ ...string) ([]string, bool, error) {
	return s.kbIDs, s.allKBs, s.kbErr
}

func (s *fakeDelegationAuthKBStore) ListKnowledgeBases(_ context.Context, _ adminstore.KBListQuery) (adminstore.KBListResult, error) {
	return adminstore.KBListResult{}, nil
}

func (s *fakeDelegationAuthKBStore) GetKnowledgeBase(_ context.Context, id string) (adminstore.KnowledgeBaseItem, error) {
	if item, ok := s.kbRows[id]; ok {
		return item, nil
	}
	return adminstore.KnowledgeBaseItem{}, adminstore.ErrKBNotFound
}

func (s *fakeDelegationAuthKBStore) ListAuthorizedKnowledgeBases(_ context.Context, _ []string, _ bool) ([]adminstore.KnowledgeBaseItem, error) {
	return nil, nil
}

func (s *fakeDelegationAuthKBStore) CreateKnowledgeBase(_ context.Context, _ adminstore.KBCreateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (s *fakeDelegationAuthKBStore) UpdateKnowledgeBase(_ context.Context, _ adminstore.KBUpdateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (s *fakeDelegationAuthKBStore) ArchiveKnowledgeBase(_ context.Context, _ adminstore.KBArchiveRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (s *fakeDelegationAuthKBStore) DeleteKnowledgeBase(_ context.Context, _ adminstore.KBDeleteRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}

func (s *fakeDelegationAuthKBStore) RecordBusinessAudit(_ context.Context, _ adminstore.BusinessAuditRequest) error {
	return nil
}

type fakeDelegationVerifyStore struct {
	verifyFn func(ctx context.Context, req adminstore.DelegationVerifyRequest) (adminstore.DelegationVerifyResult, error)
	calls    int
}

func (f *fakeDelegationVerifyStore) VerifyUserDelegation(ctx context.Context, req adminstore.DelegationVerifyRequest) (adminstore.DelegationVerifyResult, error) {
	f.calls++
	return f.verifyFn(ctx, req)
}

func testDelegationCfg(enforce bool) config.Config {
	return config.Config{
		RBACEnforceBusinessAPI:          true,
		RBACAuthzMode:                   "go_db",
		RBACEnable:                      true,
		RBACFailOpenWhenUnbound:         false,
		AdminSecretKey:                  testDelegationAdminSecret,
		AuthVersionEnforce:              true,
		InternalAuthEnforce:             enforce,
		InternalServiceSecret:           testDelegationInternalSecret,
		InternalDelegationTTLSeconds:    30,
		InternalDelegationMaxTTLSeconds: 60,
		InternalClockSkewSeconds:        5,
		SystemGovernanceEnabled:         true,
	}
}

func TestInternalScopeHashVectorsMatchPython(t *testing.T) {
	t.Parallel()
	empty := InternalScopeHash("", "", nil)
	if empty != "565d240f5343e625ae579a4d45a770f1f02c6368b5ed4d06da4fbe6f47c28866" {
		t.Fatalf("unexpected empty scope hash: %s", empty)
	}
	a := InternalScopeHash(" Tenant-A ", "Proj-1", []string{"KB-B", "kb-a", "kb-b"})
	b := InternalScopeHash("tenant-a", "proj-1", []string{"kb-a", "kb-b"})
	if a != b {
		t.Fatalf("expected canonical scope_hash parity, got %s vs %s", a, b)
	}
}

func TestInternalTokenDecoderStrictClaimsKeySeparationAndClockBoundary(t *testing.T) {
	t.Parallel()

	baseTime := time.Unix(1763800000, 0).UTC()
	cfg := testDelegationCfg(true)
	cfg.InternalClockSkewSeconds = 10

	tok, err := SignUserDelegationToken(
		cfg,
		DelegationPrincipal{UserID: 7, AuthVersion: 3, Subject: "alice@example.invalid"},
		"qa:ask",
		"/api/internal/docqa",
		http.MethodPost,
		"tenant-1",
		"project-1",
		[]string{"kb-b", "kb-a"},
		"trace-123",
		func() time.Time { return baseTime },
	)
	if err != nil {
		t.Fatalf("SignUserDelegationToken: %v", err)
	}

	opts := internalVerifyOptions{
		ExpectedIssuer:    internalIssGo,
		ExpectedAudience:  internalAudPython,
		ExpectedTokType:   internalTokTypeDelegation,
		ExpectedPlane:     internalPlaneUser,
		ExpectedPerm:      "qa:ask",
		ExpectedRoute:     "/api/internal/docqa",
		ExpectedMethod:    http.MethodPost,
		ExpectedTraceID:   "trace-123",
		ExpectedScopeHash: InternalScopeHash("tenant-1", "project-1", []string{"kb-a", "kb-b"}),
		Now:               func() time.Time { return baseTime.Add(29 * time.Second) },
	}
	claims, err := VerifyInternalToken(cfg, tok, opts)
	if err != nil || claims.UID != 7 || claims.AuthVer != 3 {
		t.Fatalf("expected valid claims at exp-1, got err=%v claims=%+v", err, claims)
	}

	// OV5-09: Boundary equality now == exp MUST reject even with skew = 10s
	for _, delta := range []time.Duration{30 * time.Second, 31 * time.Second} {
		opts.Now = func() time.Time { return baseTime.Add(delta) }
		if _, err := VerifyInternalToken(cfg, tok, opts); !errors.Is(err, errExpiredInternalToken) {
			t.Fatalf("expected errExpiredInternalToken at +%v, got %v", delta, err)
		}
	}

	// Key separation fail-closed
	badSecretCfg := cfg
	badSecretCfg.InternalServiceSecret = cfg.AdminSecretKey
	if _, err := SignUserDelegationToken(badSecretCfg, DelegationPrincipal{UserID: 7, AuthVersion: 1, Subject: "a"}, "qa:ask", "/r", "POST", "", "", nil, "t"); !errors.Is(err, errInternalAuthUnavailable) {
		t.Fatalf("expected errInternalAuthUnavailable when secrets match, got %v", err)
	}
	emptySecretCfg := cfg
	emptySecretCfg.InternalServiceSecret = "   "
	if _, err := VerifyInternalToken(emptySecretCfg, tok, opts); !errors.Is(err, errInternalAuthUnavailable) {
		t.Fatalf("expected errInternalAuthUnavailable for empty secret, got %v", err)
	}

	// alg=none & strict non-integer uid rejection
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	noneBody := base64.RawURLEncoding.EncodeToString([]byte(`{"iss":"graphinsight-go"}`))
	if _, err := VerifyInternalToken(cfg, noneHdr+"."+noneBody+".sig", internalVerifyOptions{}); !errors.Is(err, errInvalidInternalToken) {
		t.Fatalf("expected errInvalidInternalToken for alg=none, got %v", err)
	}

	badUIDPayload := map[string]interface{}{
		"iss": internalIssGo, "aud": internalAudPython, "tok_type": internalTokTypeDelegation,
		"plane": "user", "sub": "alice", "uid": true, "av": 1, "perm": "qa:ask",
		"route": "/r", "method": "POST", "scope": map[string]interface{}{"tenant_id": "", "project_id": "", "kb_ids": []string{}},
		"scope_hash": InternalScopeHash("", "", nil), "tid": "t", "jti": "j1",
		"iat": baseTime.Unix(), "nbf": baseTime.Unix(), "exp": baseTime.Unix() + 10,
	}
	badTok, _ := signInternalTokenPayload(badUIDPayload, cfg.InternalServiceSecret)
	optsReset := internalVerifyOptions{Now: func() time.Time { return baseTime.Add(time.Second) }}
	if _, err := VerifyInternalToken(cfg, badTok, optsReset); !errors.Is(err, errInvalidInternalToken) {
		t.Fatalf("expected errInvalidInternalToken for boolean uid, got %v", err)
	}
}

func TestGoToPythonForwardCanonicalizationStripsAuthAndRewritesBodyQuery(t *testing.T) {
	t.Parallel()

	type capturedCall struct {
		path     string
		rawQuery string
		headers  http.Header
		body     map[string]interface{}
	}
	calls := []capturedCall{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		bodyMap := map[string]interface{}{}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &bodyMap)
		}
		calls = append(calls, capturedCall{
			path:     r.URL.Path,
			rawQuery: r.URL.RawQuery,
			headers:  r.Header.Clone(),
			body:     bodyMap,
		})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200,"message":"ok","data":{"answer":"ok","citations":[],"status":"healthy","success":true,"cypher":"MATCH (n) RETURN n","query":"q","runs":{},"deleted":true}}`))
	}))
	defer upstream.Close()

	cfg := testDelegationCfg(true)
	cfg.PythonBackendBaseURL = upstream.URL
	cfg.PythonBackendTimeoutSeconds = 5
	cfg.PythonBackendForwardAuth = true // proxy.Capture must STILL strip Authorization on /api/internal/*

	orc, err := orchestrator.New(cfg)
	if err != nil {
		t.Fatalf("orchestrator.New: %v", err)
	}
	prx, err := proxy.New(cfg)
	if err != nil {
		t.Fatalf("proxy.New: %v", err)
	}

	store := &fakeDelegationAuthKBStore{
		checkResult: authz.CheckResult{Allowed: true, Reason: "ok", UserID: 7, User: "alice", Email: "alice@example.invalid", AuthVersion: 3},
		kbIDs:       []string{"kb-a"}, // authorizes ONLY kb-a when request asks for [kb-a, kb-b]!
		kbRows: map[string]adminstore.KnowledgeBaseItem{
			"kb-a": {ID: "kb-a", TenantID: "tenant-1", ProjectID: "project-1", Status: "active"},
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger, store)
	logStore := &fakeAdminLogStore{}
	cfgStore := &fakeAdminConfigStore{}

	humanJWT, err := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 3, cfg.AdminSecretKey, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatalf("issueAdminJWTWithAuthVersion: %v", err)
	}

	// 1. /api/docqa with kb_ids=[kb-a, kb-b], document_ids=[doc-1], and query ?kb_ids=kb-a,kb-b -> narrowed to [kb-a], document_ids preserved, query stripped, Authorization=""
	docqaHandler := guard.wrap("qa:ask", buildNativeDocQAHandler(logger, guard, orc, nil, newOrchestratorMetrics(), logStore, cfgStore, false))
	req1 := httptest.NewRequest(http.MethodPost, "/api/docqa?kb_ids=kb-a,kb-b&tenant_id=evil&keep=1", strings.NewReader(`{"question":"hello","kb_ids":["kb-a","kb-b"],"document_ids":["doc-1"],"reasoning_profile":"balanced"}`))
	req1.Header.Set("Authorization", "Bearer "+humanJWT)
	req1.Header.Set("X-Go-Internal-Token", "spoofed-client-token")
	req1.Header.Set("x-auth-user-id", "999")
	req1.Header.Set("X-Trace-Id", "trace-ov5-02-docqa")
	rec1 := httptest.NewRecorder()
	docqaHandler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200 docqa, got %d body=%s", rec1.Code, rec1.Body.String())
	}
	if len(calls) != 1 {
		t.Fatalf("expected 1 upstream call, got %d", len(calls))
	}
	c1 := calls[0]
	if c1.headers.Get("Authorization") != "" {
		t.Fatalf("expected empty Authorization forwarded upstream, got %q", c1.headers.Get("Authorization"))
	}
	if c1.headers.Get("x-auth-user-id") != "7" {
		t.Fatalf("expected authoritative x-auth-user-id=7, got %q", c1.headers.Get("x-auth-user-id"))
	}
	if _, hasKBID := c1.body["kb_id"]; hasKBID {
		t.Fatalf("expected kb_id removed from narrowed docqa body, got %#v", c1.body)
	}
	kbList, _ := c1.body["kb_ids"].([]interface{})
	if len(kbList) != 1 || kbList[0] != "kb-a" {
		t.Fatalf("expected narrowed kb_ids=[kb-a], got %#v", c1.body["kb_ids"])
	}
	docList, _ := c1.body["document_ids"].([]interface{})
	if len(docList) != 1 || docList[0] != "doc-1" {
		t.Fatalf("expected optional document_ids preserved (ADV-5B-01), got %#v", c1.body["document_ids"])
	}
	if c1.rawQuery != "keep=1" {
		t.Fatalf("expected scope query params stripped leaving keep=1, got %q", c1.rawQuery)
	}
	claims1, err := VerifyInternalToken(cfg, c1.headers.Get(internalTokenHeader), internalVerifyOptions{
		ExpectedIssuer:    internalIssGo,
		ExpectedAudience:  internalAudPython,
		ExpectedTokType:   internalTokTypeDelegation,
		ExpectedPlane:     internalPlaneUser,
		ExpectedPerm:      "qa:ask",
		ExpectedRoute:     "/api/internal/docqa",
		ExpectedMethod:    http.MethodPost,
		ExpectedTraceID:   "trace-ov5-02-docqa",
		ExpectedScopeHash: InternalScopeHash("evil", "", []string{"kb-a"}),
	})
	if err != nil || claims1.UID != 7 || claims1.AuthVer != 3 {
		t.Fatalf("invalid signed docqa token: err=%v claims=%+v", err, claims1)
	}

	// 2. /api/nl2cypher
	nlHandler := guard.wrap("nl2cypher:use", buildNativeNL2CypherGenerateHandler(logger, guard, orc, nil, newOrchestratorMetrics(), logStore))
	req2 := httptest.NewRequest(http.MethodPost, "/api/nl2cypher?kb_id=kb-a&kb_ids=kb-b", strings.NewReader(`{"natural_language":"find docs","kb_ids":["kb-a","kb-b"]}`))
	req2.Header.Set("Authorization", "Bearer "+humanJWT)
	req2.Header.Set("X-Trace-Id", "trace-ov5-02-nl")
	rec2 := httptest.NewRecorder()
	nlHandler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected 200 nl2cypher, got %d body=%s", rec2.Code, rec2.Body.String())
	}
	c2 := calls[len(calls)-1]
	if c2.headers.Get("Authorization") != "" || c2.rawQuery != "" {
		t.Fatalf("expected clean nl2cypher headers/query, got auth=%q query=%q", c2.headers.Get("Authorization"), c2.rawQuery)
	}
	if _, err := VerifyInternalToken(cfg, c2.headers.Get(internalTokenHeader), internalVerifyOptions{
		ExpectedPlane: "user", ExpectedPerm: "nl2cypher:use", ExpectedRoute: "/api/internal/nl2cypher",
		ExpectedMethod: "POST", ExpectedTraceID: "trace-ov5-02-nl", ExpectedScopeHash: InternalScopeHash("", "", []string{"kb-a"}),
	}); err != nil {
		t.Fatalf("invalid signed nl2cypher token: %v", err)
	}

	// 3. /api/v1/admin/qa/retrieval-diagnostics via proxy.Client (must strip Authorization & sign Schema A)
	diagHandler := buildAdminRetrievalDiagnosticsHandler(logger, guard, prx, store, logStore)
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/qa/retrieval-diagnostics", strings.NewReader(`{"question":"q","kb_id":"kb-a"}`))
	req3.Header.Set("Authorization", "Bearer "+humanJWT)
	req3.Header.Set("X-Go-Internal-Token", "spoofed-diag")
	req3.Header.Set("X-Trace-Id", "trace-ov5-02-diag")
	rec3 := httptest.NewRecorder()
	diagHandler.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("expected 200 diagnostics, got %d body=%s", rec3.Code, rec3.Body.String())
	}
	c3 := calls[len(calls)-1]
	if c3.headers.Get("Authorization") != "" {
		t.Fatalf("expected empty Authorization on diagnostics upstream, got %q", c3.headers.Get("Authorization"))
	}
	if _, err := VerifyInternalToken(cfg, c3.headers.Get(internalTokenHeader), internalVerifyOptions{
		ExpectedPlane: "user", ExpectedPerm: "qa:ask", ExpectedRoute: "/api/internal/docqa/retrieval-diagnostics",
		ExpectedMethod: "POST", ExpectedTraceID: "trace-ov5-02-diag", ExpectedScopeHash: InternalScopeHash("", "", []string{"kb-a"}),
	}); err != nil {
		t.Fatalf("invalid signed diagnostics token: %v", err)
	}

	// 4. Direct proxy.Client.Capture on /api/internal/* strips spoofed Authorization + X-Go-Internal-Token
	rawSpoofReq := httptest.NewRequest(http.MethodPost, "/api/internal/jobs/wake", strings.NewReader(`{}`))
	rawSpoofReq.Header.Set("Authorization", "Bearer "+humanJWT)
	rawSpoofReq.Header.Set("X-Go-Internal-Token", "client-injected")
	if _, err := prx.Capture(rawSpoofReq); err != nil {
		t.Fatalf("proxy.Capture: %v", err)
	}
	c4 := calls[len(calls)-1]
	if c4.headers.Get("Authorization") != "" || c4.headers.Get("X-Go-Internal-Token") != "" {
		t.Fatalf("expected proxy.Capture on /api/internal/* to strip Authorization & client X-Go-Internal-Token, got auth=%q tok=%q", c4.headers.Get("Authorization"), c4.headers.Get("X-Go-Internal-Token"))
	}
}

func TestDocQAHealthNonEscalationAndSystemProber(t *testing.T) {
	t.Parallel()

	upstreamCalls := 0
	var lastToken string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamCalls++
		lastToken = r.Header.Get(internalTokenHeader)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200,"message":"ok","data":{"status":"healthy"}}`))
	}))
	defer upstream.Close()

	cfg := testDelegationCfg(true)
	cfg.RBACEnforceBusinessAPI = false
	cfg.PythonBackendBaseURL = upstream.URL
	cfg.PythonBackendTimeoutSeconds = 2

	orc, err := orchestrator.New(cfg)
	if err != nil {
		t.Fatalf("orchestrator.New: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger, &fakeDelegationAuthKBStore{})
	h := guard.wrap("monitor:read", buildNativeDocQAHealthHandler(logger, orc, nil, newOrchestratorMetrics(), guard))

	// Unauthenticated GET /api/docqa/health with RBACEnforceBusinessAPI=false MUST NOT mint plane="system"
	req := httptest.NewRequest(http.MethodGet, "/api/docqa/health?probe_llm=false", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "MISSING_USER_CONTEXT") {
		t.Fatalf("expected 401 MISSING_USER_CONTEXT for unauthenticated docqa/health, got %d body=%s", rec.Code, rec.Body.String())
	}
	if upstreamCalls != 0 {
		t.Fatalf("expected 0 upstream calls on unauthenticated docqa/health, got %d", upstreamCalls)
	}

	// Server-internal system probe helper mints Schema B system:docqa:health
	status, _, err := probePythonDocQAHealthInternal(context.Background(), cfg, orc, "trace-sys-probe", false)
	if err != nil || status != http.StatusOK {
		t.Fatalf("expected 200 internal probe, got status=%d err=%v", status, err)
	}
	claims, err := VerifyInternalToken(cfg, lastToken, internalVerifyOptions{
		ExpectedPlane:     "system",
		ExpectedPerm:      "system:docqa:health",
		ExpectedRoute:     "/api/internal/docqa/health",
		ExpectedMethod:    "GET",
		ExpectedTraceID:   "trace-sys-probe",
		ExpectedScopeHash: InternalScopeHash("", "", nil),
	})
	if err != nil || claims.Subject != internalSystemSubGo {
		t.Fatalf("expected valid Schema B token, got err=%v claims=%+v", err, claims)
	}

	cfgDisabled := cfg
	cfgDisabled.SystemGovernanceEnabled = false
	if st, _, err := probePythonDocQAHealthInternal(context.Background(), cfgDisabled, orc, "trace-sys-off", false); err == nil || st != http.StatusForbidden {
		t.Fatalf("expected 403 when SystemGovernanceEnabled=false, got status=%d err=%v", st, err)
	}
}

func TestInternalDelegationVerifyEndpointAuthAndDispatch(t *testing.T) {
	t.Parallel()

	cfg := testDelegationCfg(true)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	vStore := &fakeDelegationVerifyStore{
		verifyFn: func(_ context.Context, req adminstore.DelegationVerifyRequest) (adminstore.DelegationVerifyResult, error) {
			return adminstore.DelegationVerifyResult{
				Valid:          req.AuthVersion == 3,
				ErrorCode:      "",
				Plane:          req.Plane,
				UID:            req.UID,
				AuthVersion:    3,
				EffectiveKBIDs: req.KBIDs,
			}, nil
		},
	}
	h := buildInternalDelegationVerifyHandler(cfg, logger, vStore)

	// 1. Missing token -> 401 MISSING_INTERNAL_TOKEN
	r1 := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(`{"plane":"user","uid":7,"av":3,"perm":"qa:ask"}`))
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, r1)
	if rec1.Code != http.StatusUnauthorized || !strings.Contains(rec1.Body.String(), "MISSING_INTERNAL_TOKEN") {
		t.Fatalf("expected 401 MISSING_INTERNAL_TOKEN, got %d %s", rec1.Code, rec1.Body.String())
	}

	// 2. Human JWT in X-Go-Internal-Token -> 401 INVALID_INTERNAL_TOKEN
	humanTok, _ := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 3, cfg.AdminSecretKey, time.Now().Add(time.Hour))
	r2 := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(`{"plane":"user","uid":7,"av":3,"perm":"qa:ask"}`))
	r2.Header.Set(internalTokenHeader, humanTok)
	r2.Header.Set("X-Trace-Id", "t-verify")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, r2)
	if rec2.Code != http.StatusUnauthorized || !strings.Contains(rec2.Body.String(), "INVALID_INTERNAL_TOKEN") {
		t.Fatalf("expected 401 INVALID_INTERNAL_TOKEN for human JWT, got %d %s", rec2.Code, rec2.Body.String())
	}

	// 3. Valid Schema C verifier token -> 200 valid=true
	nowTs := time.Now().UTC().Unix()
	verifierTok, _ := signInternalTokenPayload(map[string]interface{}{
		"iss": internalIssPython, "aud": internalAudGo, "tok_type": internalTokTypeVerifier,
		"plane": internalPlaneSystem, "sub": "system:python-capability", "perm": "system:delegation:verify",
		"route": "/api/v1/internal/delegation/verify", "method": "POST",
		"scope": map[string]interface{}{"tenant_id": "", "project_id": "", "kb_ids": []string{}},
		"scope_hash": InternalScopeHash("", "", nil), "tid": "t-verify-ok", "jti": "j-ver-1",
		"iat": nowTs, "nbf": nowTs, "exp": nowTs + 20,
	}, cfg.InternalServiceSecret)
	r3 := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(`{"plane":"user","uid":7,"av":3,"perm":"qa:ask","kb_ids":["kb-a"]}`))
	r3.Header.Set(internalTokenHeader, verifierTok)
	r3.Header.Set("X-Trace-Id", "t-verify-ok")
	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, r3)
	if rec3.Code != http.StatusOK || !strings.Contains(rec3.Body.String(), `"valid":true`) || vStore.calls != 1 {
		t.Fatalf("expected 200 valid=true from verify endpoint, got %d %s (calls=%d)", rec3.Code, rec3.Body.String(), vStore.calls)
	}

	// 4. Nil store -> 503 AUTHZ_UNAVAILABLE
	hNil := buildInternalDelegationVerifyHandler(cfg, logger, nil)
	r4 := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(`{"plane":"user","uid":7,"av":3,"perm":"qa:ask"}`))
	r4.Header.Set(internalTokenHeader, verifierTok)
	r4.Header.Set("X-Trace-Id", "t-verify-ok")
	rec4 := httptest.NewRecorder()
	hNil.ServeHTTP(rec4, r4)
	if rec4.Code != http.StatusServiceUnavailable || !strings.Contains(rec4.Body.String(), "AUTHZ_UNAVAILABLE") {
		t.Fatalf("expected 503 AUTHZ_UNAVAILABLE for nil store, got %d %s", rec4.Code, rec4.Body.String())
	}

	// Verify signature tampering rejected cleanly
	parts := strings.Split(verifierTok, ".")
	rawSig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	rawSig[0] ^= 0xff
	badTok := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(rawSig)
	mac := hmac.New(sha256.New, []byte(cfg.InternalServiceSecret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	_ = mac.Sum(nil)
	r5 := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(`{"plane":"user","uid":7,"av":3,"perm":"qa:ask"}`))
	r5.Header.Set(internalTokenHeader, badTok)
	r5.Header.Set("X-Trace-Id", "t-verify-ok")
	rec5 := httptest.NewRecorder()
	h.ServeHTTP(rec5, r5)
	if rec5.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on tampered verifier signature, got %d", rec5.Code)
	}
}

type recordingAdminJobStore struct {
	createdReqs []adminstore.JobCreateRequest
	retryReqs   []adminstore.JobRetryRequest
}

func (s *recordingAdminJobStore) ListJobs(_ context.Context, _ adminstore.JobListQuery) (adminstore.JobListResult, error) {
	return adminstore.JobListResult{}, nil
}
func (s *recordingAdminJobStore) GetJob(_ context.Context, _ int) (adminstore.JobItem, error) {
	return adminstore.JobItem{}, adminstore.ErrJobNotFound
}
func (s *recordingAdminJobStore) ListJobLogs(_ context.Context, _ int, _ int, _ int) (adminstore.JobLogListResult, error) {
	return adminstore.JobLogListResult{}, nil
}
func (s *recordingAdminJobStore) CreateJob(_ context.Context, req adminstore.JobCreateRequest) (adminstore.JobItem, error) {
	s.createdReqs = append(s.createdReqs, req)
	return adminstore.JobItem{ID: 42, JobType: req.JobType, Status: "pending", ExecutionPlane: adminstore.JobPlaneUser, RequestedBy: req.RequestedBy, RequestedAuthVersion: req.RequestedAuthVersion}, nil
}
func (s *recordingAdminJobStore) EnqueueReindexChunks(_ context.Context, _ adminstore.ReindexEnqueueRequest) (adminstore.ReindexEnqueueReport, error) {
	return adminstore.ReindexEnqueueReport{}, nil
}
func (s *recordingAdminJobStore) RetryJob(_ context.Context, req adminstore.JobRetryRequest) (adminstore.JobItem, error) {
	s.retryReqs = append(s.retryReqs, req)
	return adminstore.JobItem{ID: req.JobID, JobType: "clear_kb", Status: "pending", ExecutionPlane: adminstore.JobPlaneUser}, nil
}
func (s *recordingAdminJobStore) CancelJob(_ context.Context, _ adminstore.JobCancelRequest) (adminstore.JobItem, error) {
	return adminstore.JobItem{}, nil
}

func TestPublicJobRoutesStripSpoofedPlaneAndAttributeAuthVersion(t *testing.T) {
	t.Parallel()

	var wakeHeaders http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		wakeHeaders = r.Header.Clone()
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"code":200,"message":"ok","data":{"accepted":true}}`))
	}))
	defer upstream.Close()

	cfg := testDelegationCfg(true)
	cfg.PythonBackendBaseURL = upstream.URL
	cfg.PythonBackendTimeoutSeconds = 2
	prx, err := proxy.New(cfg)
	if err != nil {
		t.Fatalf("proxy.New: %v", err)
	}

	authStore := &fakeDelegationAuthKBStore{
		checkResult: authz.CheckResult{Allowed: true, Reason: "ok", UserID: 7, User: "alice", Email: "alice@example.invalid", AuthVersion: 4},
		kbIDs:       []string{"kb-a"},
		kbRows: map[string]adminstore.KnowledgeBaseItem{
			"kb-a": {ID: "kb-a", TenantID: "t1", ProjectID: "p1", Status: "active"},
		},
	}
	jobStore := &recordingAdminJobStore{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger, authStore)
	h := buildAdminJobsWriteNativeHandler(logger, guard, jobStore, &fakeAdminConfigStore{}, prx, authStore)

	humanJWT, _ := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 4, cfg.AdminSecretKey, time.Now().Add(time.Hour))
	body := `{"kb_id":"kb-a","payload":{"kb_id":"kb-a","plane":"system","execution_plane":"system","system_maintenance":true,"requested_auth_version":999}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/jobs/clear-kb", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+humanJWT)
	req.Header.Set("X-Trace-Id", "trace-job-spoof")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 job created, got %d body=%s", rec.Code, rec.Body.String())
	}
	if len(jobStore.createdReqs) != 1 {
		t.Fatalf("expected 1 CreateJob call, got %d", len(jobStore.createdReqs))
	}
	created := jobStore.createdReqs[0]
	if created.ExecutionPlane != adminstore.JobPlaneUser || !created.RequireAuthVersion || created.RequestedBy == nil || *created.RequestedBy != 7 || created.RequestedAuthVersion == nil || *created.RequestedAuthVersion != 4 {
		t.Fatalf("unexpected job attribution/plane: %+v", created)
	}
	for _, forbiddenKey := range []string{"plane", "execution_plane", "system_maintenance", "requested_auth_version"} {
		if _, exists := created.Payload[forbiddenKey]; exists {
			t.Fatalf("expected spoof key %q stripped from payload, got %#v", forbiddenKey, created.Payload)
		}
	}
	if wakeHeaders.Get("Authorization") != "" {
		t.Fatalf("expected wake call to strip Authorization header, got %q", wakeHeaders.Get("Authorization"))
	}
	wakeClaims, err := VerifyInternalToken(cfg, wakeHeaders.Get(internalTokenHeader), internalVerifyOptions{
		ExpectedPlane: "system", ExpectedPerm: "system:jobs:wake", ExpectedRoute: "/api/internal/jobs/wake",
		ExpectedMethod: "POST", ExpectedTraceID: "trace-job-spoof", ExpectedScopeHash: InternalScopeHash("", "", nil),
	})
	if err != nil || !wakeClaims.HasActor || wakeClaims.ActorUID != 7 {
		t.Fatalf("expected valid Schema B wake token with actor_uid=7, got err=%v claims=%+v", err, wakeClaims)
	}
}
