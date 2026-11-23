package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const l2PGSchemaDDL = `
DROP TABLE IF EXISTS public.admin_logs CASCADE;
DROP TABLE IF EXISTS public.admin_configs CASCADE;
DROP TABLE IF EXISTS public.admin_user_role_bindings CASCADE;
DROP TABLE IF EXISTS public.admin_role_permissions CASCADE;
DROP TABLE IF EXISTS public.admin_permissions CASCADE;
DROP TABLE IF EXISTS public.admin_roles CASCADE;
DROP TABLE IF EXISTS public.admin_users CASCADE;

CREATE TABLE public.admin_users (
	id integer PRIMARY KEY,
	username varchar(50) UNIQUE NOT NULL,
	password_hash varchar(255) NOT NULL,
	email varchar(100) UNIQUE NOT NULL,
	full_name varchar(100),
	avatar varchar(255),
	phone varchar(20),
	department varchar(100),
	preferred_home_path varchar(64) DEFAULT '/admin/dashboard',
	is_active boolean DEFAULT true,
	auth_version bigint NOT NULL DEFAULT 1 CHECK (auth_version >= 1),
	last_login timestamptz,
	last_login_ip varchar(45),
	login_count integer DEFAULT 0,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_roles (
	id serial PRIMARY KEY,
	name varchar(50) UNIQUE NOT NULL,
	description text,
	is_system boolean NOT NULL DEFAULT true,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_permissions (
	id serial PRIMARY KEY,
	code varchar(100) UNIQUE NOT NULL,
	resource_type varchar(50) NOT NULL,
	action varchar(50) NOT NULL,
	description text,
	created_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_role_permissions (
	id serial PRIMARY KEY,
	role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
	permission_id integer NOT NULL REFERENCES public.admin_permissions(id) ON DELETE CASCADE,
	created_at timestamptz DEFAULT now(),
	CONSTRAINT uq_admin_role_permission UNIQUE(role_id, permission_id)
);

CREATE TABLE public.admin_user_role_bindings (
	id serial PRIMARY KEY,
	user_id integer NOT NULL REFERENCES public.admin_users(id) ON DELETE CASCADE,
	role_id integer NOT NULL REFERENCES public.admin_roles(id) ON DELETE CASCADE,
	scope_type varchar(20) NOT NULL DEFAULT 'global',
	tenant_id varchar(100),
	project_id varchar(100),
	kb_id varchar(100),
	expires_at timestamptz,
	created_by integer REFERENCES public.admin_users(id),
	created_at timestamptz DEFAULT now()
);

CREATE TABLE public.admin_configs (
	id serial PRIMARY KEY,
	category varchar(50) NOT NULL,
	key varchar(100) NOT NULL,
	value text NOT NULL,
	description text,
	is_sensitive boolean DEFAULT false,
	is_encrypted boolean DEFAULT false,
	updated_by integer REFERENCES public.admin_users(id),
	updated_at timestamptz DEFAULT now(),
	version integer DEFAULT 1,
	CONSTRAINT uq_admin_config_category_key UNIQUE(category, key)
);

CREATE TABLE public.admin_logs (
	id serial PRIMARY KEY,
	user_id integer REFERENCES public.admin_users(id),
	operator_id integer REFERENCES public.admin_users(id),
	tenant_id varchar(100),
	project_id varchar(100),
	kb_id varchar(100),
	trace_id varchar(100),
	action varchar(100) NOT NULL,
	resource varchar(100),
	resource_id varchar(100),
	details text,
	ip_address varchar(50),
	user_agent varchar(500),
	status varchar(20) DEFAULT 'success',
	error_message text,
	created_at timestamptz DEFAULT now()
);

INSERT INTO public.admin_users(id, username, password_hash, email, is_active) VALUES
	(7, 'alice', 'NOT_AN_AUTH_CREDENTIAL', 'alice@example.invalid', true),
	(8, 'bob', 'NOT_AN_AUTH_CREDENTIAL', 'bob@example.invalid', true),
	(9, 'viewer', 'NOT_AN_AUTH_CREDENTIAL', 'viewer@example.invalid', true),
	(10, 'inactive_admin', 'NOT_AN_AUTH_CREDENTIAL', 'inactive@example.invalid', false),
	(11, 'scoped_admin', 'NOT_AN_AUTH_CREDENTIAL', 'scoped@example.invalid', true);

INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
	(1, 'super_admin', 'Super Admin', true),
	(2, 'viewer', 'Viewer', true);

INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
	(1, 'config:read', 'config', 'read', 'Config read'),
	(2, 'config:write', 'config', 'write', 'Config write'),
	(3, 'graph:read', 'graph', 'read', 'Graph read');

INSERT INTO public.admin_role_permissions(id, role_id, permission_id) VALUES
	(1, 1, 1),
	(2, 1, 2),
	(3, 2, 3);

INSERT INTO public.admin_user_role_bindings(id, user_id, role_id, scope_type, tenant_id, project_id, kb_id, expires_at) VALUES
	(1, 7, 1, 'global', NULL, NULL, NULL, NULL),
	(2, 8, 1, 'global', NULL, NULL, NULL, NULL),
	(3, 9, 2, 'global', NULL, NULL, NULL, NULL),
	(4, 10, 1, 'global', NULL, NULL, NULL, NULL),
	(5, 11, 1, 'tenant', 'tenant-a', NULL, NULL, NULL);

INSERT INTO public.admin_configs(id, category, key, value, description, is_sensitive, is_encrypted, updated_by, updated_at, version) VALUES
	(101, 'retrieval', 'mode', 'keyword', 'PROBE_SHOULD_NEVER_APPEAR_IN_LIST', false, false, NULL, '2030-01-01T00:00:00Z', 7),
	(102, 'retrieval', 'rrf_k', '60', 'RRF K', false, false, NULL, '2030-01-01T00:00:00Z', 1),
	(103, 'retrieval', 'candidate_multiplier', '6', 'Multiplier', false, false, NULL, '2030-01-01T00:00:00Z', 1),
	(104, 'system', 'fixture_marker', 'synthetic', 'Marker', false, false, NULL, '2030-01-01T00:00:00Z', 1);

INSERT INTO public.admin_logs(id, action, resource, details, status, created_at) VALUES
	(900, 'fixture_seed', 'fixture', '{}', 'success', '2030-01-01T00:00:00Z');

SELECT setval(pg_get_serial_sequence('public.admin_configs', 'id'), 104, true);
SELECT setval(pg_get_serial_sequence('public.admin_logs', 'id'), 900, true);
`

func doJSONRequest(t *testing.T, client *http.Client, method string, url string, token string, body string, extraHeaders map[string]string) (*http.Response, []byte, APIResponse) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("http client.Do(%s %s): %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp, raw, decodeAPIEnvelope(t, raw)
}

func TestRetrievalModeL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GI070_L2_PG_DSN"))
	if dsn == "" {
		t.Skip("GI070_L2_PG_DSN not set; skipping real-PG L2 integration test")
	}

	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	defer rawDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if _, err := rawDB.ExecContext(ctx, l2PGSchemaDDL); err != nil {
		t.Fatalf("apply L2 PG DDL: %v", err)
	}

	cfg := config.Config{
		AppName:                    "GraphInsight Go API L2 Test",
		Version:                    "0.1.0",
		AdminDatabaseURL:           dsn,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		RBACEnable:                 true,
		AdminSecretKey:             "gi070-l2-pg-test-secret",
		RetrievalModeReadGateOpen:  true,
		RetrievalModeWriteGateOpen: true,
		AllowedOrigins:             []string{"http://localhost:5173"},
	}

	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	defer store.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, errors.New("neo4j disabled"), nil, errors.New("proxy disabled"), nil, errors.New("orch disabled"), store, newAPIMetrics(100))

	fullChain := RetrievalModeTraceGuard(
		Trace(Recovery(logger, RequestLogging(logger, CORS(cfg.AllowedOrigins, mux)))),
		nil,
	)
	ts := httptest.NewServer(fullChain)
	defer ts.Close()

	client := ts.Client()
	aliceTok := testRetrievalToken(t, "alice@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))
	bobTok := testRetrievalToken(t, "bob@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))
	viewerTok := testRetrievalToken(t, "viewer@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))
	inactiveTok := testRetrievalToken(t, "inactive@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))
	scopedTok := testRetrievalToken(t, "scoped@example.invalid", cfg.AdminSecretKey, time.Now().Add(time.Hour))

	resp, raw, env := doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, aliceTok, "", map[string]string{
		"X-Trace-Id":     "client-spoofed-trace",
		"x-auth-user-id": "999",
	})
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("alice GET failed: status=%d body=%s", resp.StatusCode, string(raw))
	}
	if !validRetrievalTraceHex(resp.Header.Get("X-Trace-Id")) || env.TraceID != resp.Header.Get("X-Trace-Id") || env.TraceID == "client-spoofed-trace" {
		t.Fatalf("trace guard mismatch: header=%q body=%q", resp.Header.Get("X-Trace-Id"), env.TraceID)
	}
	dtoBytes, _ := json.Marshal(env.Data)
	var gotDTO map[string]any
	_ = json.Unmarshal(dtoBytes, &gotDTO)
	if gotDTO["value"] != "keyword" || gotDTO["version"] != float64(7) || gotDTO["description"] != nil {
		t.Fatalf("unexpected GET DTO: %s", string(dtoBytes))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, viewerTok, "", nil)
	if resp.StatusCode != http.StatusForbidden || decodeErrorCode(t, env) != "PERMISSION_DENIED" {
		t.Fatalf("viewer expected 403, got %d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, inactiveTok, "", nil)
	if resp.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, env) != "INVALID_TOKEN" || resp.Header.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("inactive expected 401 INVALID_TOKEN, got %d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, scopedTok, "", nil)
	if resp.StatusCode != http.StatusForbidden || decodeErrorCode(t, env) != "PERMISSION_DENIED" {
		t.Fatalf("tenant-scoped-only user expected 403 on global route, got %d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, aliceTok, "", map[string]string{"x-tenant-id": "tenant-a"})
	if resp.StatusCode != http.StatusBadRequest || decodeErrorCode(t, env) != "INVALID_SCOPE" {
		t.Fatalf("scoped header expected 400 INVALID_SCOPE, got %d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/config?page=1&page_size=2", aliceTok, "", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list config page 1 failed: %d %s", resp.StatusCode, string(raw))
	}
	if strings.Contains(string(raw), "PROBE_SHOULD_NEVER_APPEAR_IN_LIST") {
		t.Fatalf("R1 leaked retrieval/mode description in list response: %s", string(raw))
	}
	page1Data := env.Data.(map[string]any)
	if page1Data["total"] != float64(3) || len(page1Data["items"].([]any)) != 2 {
		t.Fatalf("expected total=3 and page1 len=2, got %#v", page1Data)
	}

	// Verify R1 SQL exclusion also omits non-canonical casing/whitespace rows matching isRetrievalModeTarget.
	if _, err := rawDB.ExecContext(ctx, `INSERT INTO public.admin_configs(category, key, value, description) VALUES (' Retrieval ', ' Mode ', 'hybrid', 'NON_CANONICAL_PROBE')`); err != nil {
		t.Fatalf("insert non-canonical retrieval/mode probe: %v", err)
	}
	_, rawProbeList, envProbeList := doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/config?page=1&page_size=10", aliceTok, "", nil)
	if strings.Contains(string(rawProbeList), "NON_CANONICAL_PROBE") || envProbeList.Data.(map[string]any)["total"] != float64(3) {
		t.Fatalf("R1 failed to omit non-canonical retrieval/mode row: %s", string(rawProbeList))
	}
	if _, err := rawDB.ExecContext(ctx, `DELETE FROM public.admin_configs WHERE description = 'NON_CANONICAL_PROBE'`); err != nil {
		t.Fatalf("cleanup non-canonical probe: %v", err)
	}

	resp, raw, _ = doJSONRequest(t, client, http.MethodGet, ts.URL+"/api/v1/admin/config/retrieval", aliceTok, "", nil)
	if resp.StatusCode != http.StatusOK || strings.Contains(string(raw), `"mode"`) || strings.Contains(string(raw), "PROBE_SHOULD_NEVER_APPEAR_IN_LIST") {
		t.Fatalf("R1 category retrieval leaked mode: status=%d body=%s", resp.StatusCode, string(raw))
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodPut, ts.URL+retrievalModeCanonicalPath, aliceTok, `{"value":"hybrid","expected_version":7}`, map[string]string{
		"X-Trace-Id":     "attacker-put-trace",
		"x-auth-user-id": "888",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT v7->v8 failed: %d %s", resp.StatusCode, string(raw))
	}
	putTrace := resp.Header.Get("X-Trace-Id")
	if !validRetrievalTraceHex(putTrace) || putTrace == "attacker-put-trace" || env.TraceID != putTrace {
		t.Fatalf("PUT trace invalid/spoofed: header=%q env=%q", putTrace, env.TraceID)
	}
	putDTO := env.Data.(map[string]any)
	if putDTO["version"] != float64(8) || putDTO["value"] != "hybrid" || putDTO["updated_by"] != float64(7) {
		t.Fatalf("unexpected PUT DTO: %#v", putDTO)
	}

	var auditCount int
	var auditUserID, auditOpID sql.NullInt64
	var auditTrace, auditResID, auditDetails sql.NullString
	var auditIP, auditUA sql.NullString
	if err := rawDB.QueryRowContext(ctx, `SELECT count(*) FROM public.admin_logs WHERE action='update' AND resource='config' AND status='success'`).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("expected 1 success audit row, got %d err=%v", auditCount, err)
	}
	if err := rawDB.QueryRowContext(ctx, `SELECT user_id, operator_id, trace_id, resource_id, details, ip_address, user_agent FROM public.admin_logs WHERE action='update' ORDER BY id DESC LIMIT 1`).Scan(&auditUserID, &auditOpID, &auditTrace, &auditResID, &auditDetails, &auditIP, &auditUA); err != nil {
		t.Fatalf("query audit row: %v", err)
	}
	if auditUserID.Int64 != 7 || auditOpID.Int64 != 7 || auditTrace.String != putTrace || auditResID.String != "101" || auditIP.Valid || auditUA.Valid {
		t.Fatalf("unexpected audit row: uid=%v op=%v trace=%v res=%v ip=%v ua=%v", auditUserID, auditOpID, auditTrace, auditResID, auditIP, auditUA)
	}
	if !strings.Contains(auditDetails.String, `"version_before":7`) || !strings.Contains(auditDetails.String, `"version_after":8`) {
		t.Fatalf("unexpected audit details: %s", auditDetails.String)
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodPut, ts.URL+retrievalModeCanonicalPath, bobTok, `{"value":"vector","expected_version":7}`, nil)
	if resp.StatusCode != http.StatusConflict || decodeErrorCode(t, env) != "VERSION_CONFLICT" {
		t.Fatalf("stale PUT expected 409 VERSION_CONFLICT, got %d %s", resp.StatusCode, string(raw))
	}

	start := make(chan struct{})
	var wg sync.WaitGroup
	type raceResult struct {
		actor  string
		status int
		code   string
		trace  string
	}
	results := make([]raceResult, 2)
	racers := []struct {
		idx   int
		actor string
		tok   string
		val   string
	}{
		{0, "A", aliceTok, "vector"},
		{1, "B", bobTok, "graph_hybrid"},
	}
	for _, r := range racers {
		wg.Add(1)
		go func(idx int, actor, tok, val string) {
			defer wg.Done()
			<-start
			req, _ := http.NewRequest(http.MethodPut, ts.URL+retrievalModeCanonicalPath, bytes.NewBufferString(`{"value":"`+val+`","expected_version":8}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+tok)
			httpResp, err := client.Do(req)
			if err != nil {
				t.Errorf("race %s request failed: %v", actor, err)
				return
			}
			defer httpResp.Body.Close()
			b, _ := io.ReadAll(httpResp.Body)
			var e APIResponse
			_ = json.Unmarshal(b, &e)
			errCode := ""
			if httpResp.StatusCode != http.StatusOK {
				if m, ok := e.Data.(map[string]any); ok {
					errCode, _ = m["error_code"].(string)
				}
			}
			results[idx] = raceResult{actor: actor, status: httpResp.StatusCode, code: errCode, trace: e.TraceID}
		}(r.idx, r.actor, r.tok, r.val)
	}
	close(start)
	wg.Wait()

	winners := 0
	conflicts := 0
	var winnerResult raceResult
	for _, r := range results {
		if r.status == http.StatusOK {
			winners++
			winnerResult = r
		} else if r.status == http.StatusConflict && r.code == "VERSION_CONFLICT" {
			conflicts++
		} else {
			t.Fatalf("unexpected race result: %#v", r)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatalf("expected 1 winner and 1 conflict, got %#v", results)
	}
	var dbVal string
	var dbVer, dbUpdBy int
	if err := rawDB.QueryRowContext(ctx, `SELECT value, version, updated_by FROM public.admin_configs WHERE category='retrieval' AND key='mode'`).Scan(&dbVal, &dbVer, &dbUpdBy); err != nil {
		t.Fatalf("query final row: %v", err)
	}
	wantVal, wantUID := "vector", 7
	if winnerResult.actor == "B" {
		wantVal, wantUID = "graph_hybrid", 8
	}
	if dbVer != 9 || dbVal != wantVal || dbUpdBy != wantUID {
		t.Fatalf("race DB mismatch: val=%s ver=%d uid=%d (want %s v9 uid=%d)", dbVal, dbVer, dbUpdBy, wantVal, wantUID)
	}
	if err := rawDB.QueryRowContext(ctx, `SELECT count(*) FROM public.admin_logs WHERE action='update' AND resource='config' AND status='success'`).Scan(&auditCount); err != nil || auditCount != 2 {
		t.Fatalf("expected 2 total success audit rows after race, got %d", auditCount)
	}

	resp, raw, env = doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/admin/config", aliceTok, `{"category":"retrieval","key":"mode","value":"keyword"}`, nil)
	if resp.StatusCode != http.StatusConflict || decodeErrorCode(t, env) != "CONFIG_CAS_REQUIRED" {
		t.Fatalf("POST create expected 409 CONFIG_CAS_REQUIRED, got %d %s", resp.StatusCode, string(raw))
	}
	resp, raw, env = doJSONRequest(t, client, http.MethodPost, ts.URL+"/api/v1/admin/config/batch", aliceTok, `{"configs":[{"category":"retrieval","key":"rrf_k","value":"99"},{"category":"retrieval","key":"mode","value":"keyword"}]}`, nil)
	if resp.StatusCode != http.StatusConflict || decodeErrorCode(t, env) != "CONFIG_CAS_REQUIRED" {
		t.Fatalf("batch expected 409 CONFIG_CAS_REQUIRED, got %d %s", resp.StatusCode, string(raw))
	}
	var rrfVal string
	var rrfVer int
	if err := rawDB.QueryRowContext(ctx, `SELECT value, version FROM public.admin_configs WHERE category='retrieval' AND key='rrf_k'`).Scan(&rrfVal, &rrfVer); err != nil || rrfVal != "60" || rrfVer != 1 {
		t.Fatalf("mixed batch mutated rrf_k unexpectedly: val=%s ver=%d err=%v", rrfVal, rrfVer, err)
	}
	var batchAuditCount int
	if err := rawDB.QueryRowContext(ctx, `SELECT count(*) FROM public.admin_logs WHERE action='batch_update'`).Scan(&batchAuditCount); err != nil || batchAuditCount != 0 {
		t.Fatalf("expected zero batch_update audit rows, got %d", batchAuditCount)
	}
	resp, raw, env = doJSONRequest(t, client, http.MethodDelete, ts.URL+retrievalModeCanonicalPath, aliceTok, "", nil)
	if resp.StatusCode != http.StatusConflict || decodeErrorCode(t, env) != "CONFIG_CAS_REQUIRED" {
		t.Fatalf("DELETE expected 409 CONFIG_CAS_REQUIRED, got %d %s", resp.StatusCode, string(raw))
	}

	t.Run("auth_version_revoked_and_missing_av_return_401_INVALID_TOKEN_with_zero_CAS_mutation", func(t *testing.T) {
		var beforeVersion int
		if err := rawDB.QueryRowContext(ctx, `SELECT version FROM public.admin_configs WHERE category='retrieval' AND key='mode'`).Scan(&beforeVersion); err != nil {
			t.Fatalf("query version before auth_version probe: %v", err)
		}

		// Revoked/stale av on non-enforced router still checked because claims.HasAuthVersion == true.
		revokedTok, err := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 99, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatalf("issueAdminJWTWithAuthVersion: %v", err)
		}
		for _, tc := range []struct {
			method string
			body   string
		}{
			{http.MethodGet, ""},
			{http.MethodPut, `{"value":"vector","expected_version":9}`},
		} {
			pResp, pRaw, pEnv := doJSONRequest(t, client, tc.method, ts.URL+retrievalModeCanonicalPath, revokedTok, tc.body, nil)
			if pResp.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, pEnv) != "INVALID_TOKEN" || pResp.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("revoked av %s expected 401 INVALID_TOKEN Bearer, got %d body=%s", tc.method, pResp.StatusCode, string(pRaw))
			}
		}

		// Enforced router rejects unversioned legacy JWT -> 401 INVALID_TOKEN and accepts valid av=1 JWT.
		cfgEnforced := cfg
		cfgEnforced.AuthVersionEnforce = true
		muxEnf := http.NewServeMux()
		registerRoutes(muxEnf, cfgEnforced, logger, nil, errors.New("neo4j disabled"), nil, errors.New("proxy disabled"), nil, errors.New("orch disabled"), store, newAPIMetrics(100))
		tsEnf := httptest.NewServer(RetrievalModeTraceGuard(Trace(Recovery(logger, RequestLogging(logger, CORS(cfgEnforced.AllowedOrigins, muxEnf)))), nil))
		defer tsEnf.Close()

		for _, tc := range []struct {
			method string
			body   string
		}{
			{http.MethodGet, ""},
			{http.MethodPut, `{"value":"vector","expected_version":9}`},
		} {
			pResp, pRaw, pEnv := doJSONRequest(t, tsEnf.Client(), tc.method, tsEnf.URL+retrievalModeCanonicalPath, aliceTok, tc.body, nil)
			if pResp.StatusCode != http.StatusUnauthorized || decodeErrorCode(t, pEnv) != "INVALID_TOKEN" || pResp.Header.Get("WWW-Authenticate") != "Bearer" {
				t.Fatalf("missing av enforced %s expected 401 INVALID_TOKEN Bearer, got %d body=%s", tc.method, pResp.StatusCode, string(pRaw))
			}
		}
		validAVTok, err := issueAdminJWTWithAuthVersion("alice@example.invalid", 7, 1, cfg.AdminSecretKey, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatalf("issue validAVTok: %v", err)
		}
		vResp, vRaw, _ := doJSONRequest(t, tsEnf.Client(), http.MethodGet, tsEnf.URL+retrievalModeCanonicalPath, validAVTok, "", nil)
		if vResp.StatusCode != http.StatusOK {
			t.Fatalf("valid av GET expected 200, got %d body=%s", vResp.StatusCode, string(vRaw))
		}

		var afterVersion int
		if err := rawDB.QueryRowContext(ctx, `SELECT version FROM public.admin_configs WHERE category='retrieval' AND key='mode'`).Scan(&afterVersion); err != nil {
			t.Fatalf("query version after auth_version probe: %v", err)
		}
		if afterVersion != beforeVersion {
			t.Fatalf("expected 0 CAS mutations from rejected auth_version requests: before=%d after=%d", beforeVersion, afterVersion)
		}
	})

	t.Run("negative_pg_catalog_rls_fails_closed_503", func(t *testing.T) {
		if _, err := rawDB.ExecContext(ctx, `ALTER TABLE public.admin_user_role_bindings ENABLE ROW LEVEL SECURITY`); err != nil {
			t.Fatalf("enable RLS: %v", err)
		}
		defer func() {
			_, _ = rawDB.ExecContext(context.Background(), `ALTER TABLE public.admin_user_role_bindings DISABLE ROW LEVEL SECURITY`)
		}()
		nResp, nRaw, nEnv := doJSONRequest(t, client, http.MethodGet, ts.URL+retrievalModeCanonicalPath, aliceTok, "", nil)
		if nResp.StatusCode != http.StatusServiceUnavailable || decodeErrorCode(t, nEnv) != "AUTHZ_POLICY_UNAVAILABLE" {
			t.Fatalf("expected 503 AUTHZ_POLICY_UNAVAILABLE when RLS enabled, got %d body=%s", nResp.StatusCode, string(nRaw))
		}
	})
}
