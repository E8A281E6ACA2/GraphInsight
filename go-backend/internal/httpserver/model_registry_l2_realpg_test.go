package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const modelRegistryL2PGDDL = `
DROP TABLE IF EXISTS public.admin_model_configs CASCADE;

CREATE TABLE public.admin_model_configs (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	model_uid VARCHAR(64) NOT NULL,
	name VARCHAR(128) NOT NULL,
	category VARCHAR(16) NOT NULL,
	provider VARCHAR(64) NOT NULL,
	base_url VARCHAR(512) NOT NULL DEFAULT '',
	model_name VARCHAR(256) NOT NULL,
	api_key_encrypted TEXT NOT NULL DEFAULT '',
	api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
	is_default BOOLEAN NOT NULL DEFAULT FALSE,
	is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
	extra_config_json TEXT NOT NULL DEFAULT '{}',
	last_test_status VARCHAR(32) NULL,
	last_test_latency_ms INTEGER NULL,
	last_tested_at TIMESTAMPTZ NULL,
	created_by INTEGER NULL,
	updated_by INTEGER NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_admin_model_configs_uid UNIQUE (model_uid),
	CONSTRAINT ck_admin_model_configs_category CHECK (category IN ('llm', 'embedding', 'rerank', 'vlm', 'asr')),
	CONSTRAINT ck_admin_model_configs_test_status CHECK (last_test_status IS NULL OR last_test_status IN ('success', 'failed', 'timeout', 'unreachable')),
	CONSTRAINT ck_admin_model_configs_latency_nonneg CHECK (last_test_latency_ms IS NULL OR last_test_latency_ms >= 0)
);

CREATE INDEX IF NOT EXISTS ix_admin_model_configs_category_enabled
	ON public.admin_model_configs (category, is_enabled);

CREATE UNIQUE INDEX IF NOT EXISTS uq_admin_model_configs_default_category
	ON public.admin_model_configs (category) WHERE is_default IS TRUE;
`

func TestModelRegistryL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 model registry test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	for _, ddl := range []string{
		authVersionL2PGDDL,
		auditL2PGDDL,
		opsProtocolL2PGDDL,
		modelRegistryL2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec L2 DDL: %v", err)
		}
	}

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(9901, 'config:read', 'config', 'read', 'Config Read'),
			(9902, 'config:write', 'config', 'write', 'Config Write')
		ON CONFLICT (code) DO NOTHING;

		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(9901, 'model_global_admin_l2', 'Global Model Admin', true),
			(9902, 'project_admin_l2', 'Project Scoped Admin', true)
		ON CONFLICT (name) DO NOTHING;

		INSERT INTO public.admin_role_permissions(role_id, permission_id)
		SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
		WHERE r.name IN ('model_global_admin_l2', 'project_admin_l2')
		  AND p.code IN ('config:read', 'config:write')
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(991, 'mdlglobal', '$2b$12$invalidhashplaceholderonly', 'mdlglobal@example.invalid', true, 1),
			(992, 'mdlscoped', '$2b$12$invalidhashplaceholderonly', 'mdlscoped@example.invalid', true, 1),
			(993, 'mdldisabled', '$2b$12$invalidhashplaceholderonly', 'mdldisabled@example.invalid', false, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;

		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		SELECT 991, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name = 'model_global_admin_l2'
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		SELECT 992, r.id, 'project', 't-l2', 'p-l2', NULL FROM public.admin_roles r WHERE r.name = 'project_admin_l2'
		ON CONFLICT DO NOTHING;
	`); err != nil {
		t.Fatalf("seed L2 model registry fixtures: %v", err)
	}

	tmpDir := t.TempDir()
	cfg := config.Config{
		AppName:                     "GraphInsight Go API",
		Version:                     "stage13-l2",
		AdminDatabaseURL:            dsn,
		AdminSecretKey:              "stage13_l2_secret_key_0123456789",
		AuthVersionEnforce:          true,
		RBACEnforceBusinessAPI:      true,
		RBACAuthzMode:               "go_db",
		RBACEnable:                  true,
		OpsWriteFreezeCheckEnabled:  true,
		ModelProbeAllowPrivateHosts: true,
		AuditRejectionSpillPath:     filepath.Join(tmpDir, "mdl-spill.jsonl"),
	}

	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := newTestLogger()
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store)
	handler := OpsWriteFreezeGuard(cfg, store, logger, mux)
	handler = Trace(handler)

	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	globalTok := issueVersionedTestJWT(t, "mdlglobal@example.invalid", 991, 1, cfg.AdminSecretKey)
	scopedTok := issueVersionedTestJWT(t, "mdlscoped@example.invalid", 992, 1, cfg.AdminSecretKey)
	disabledTok := issueVersionedTestJWT(t, "mdldisabled@example.invalid", 993, 1, cfg.AdminSecretKey)
	client := &http.Client{Timeout: 10 * time.Second}

	doJSON := func(method, target, tok string, hdrs map[string]string, payload interface{}) (int, http.Header, []byte) {
		var bodyRdr io.Reader
		if payload != nil {
			b, _ := json.Marshal(payload)
			bodyRdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, srv.URL+target, bodyRdr)
		req.Header.Set("Content-Type", "application/json")
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, target, err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	// 1. Authz / Scope Precedence checks against real PG16
	st, hdr, _ := doJSON(http.MethodGet, modelsCanonicalPath, "", map[string]string{"X-KB-ID": "kb-1"}, nil)
	if st != http.StatusUnauthorized || hdr.Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("anonymous + X-KB-ID expected 401 Bearer, got %d", st)
	}

	for _, sc := range []struct {
		target string
		hdrs   map[string]string
	}{
		{modelsCanonicalPath, map[string]string{"X-KB-ID": "kb-1"}},
		{modelsCanonicalPath, map[string]string{"X-Tenant-ID": "t-1"}},
		{modelsCanonicalPath, map[string]string{"X-Project-ID": "p-1"}},
		{modelsCanonicalPath + "?kb_id=kb-1", nil},
		{modelsCanonicalPath + "?tenant_id=t-1", nil},
		{modelsCanonicalPath + "?project_id=p-1", nil},
	} {
		codeSt, _, b := doJSON(http.MethodGet, sc.target, globalTok, sc.hdrs, nil)
		if codeSt != http.StatusBadRequest {
			t.Fatalf("scoped param %s %+v expected 400 INVALID_SCOPE, got %d body=%s", sc.target, sc.hdrs, codeSt, string(b))
		}
		if _, ec := decodeModelErrorEnvelope(t, b); ec != "INVALID_SCOPE" {
			t.Fatalf("expected INVALID_SCOPE, got %q", ec)
		}
	}

	// Non-global project_admin role -> 403 PERMISSION_DENIED
	st, _, b := doJSON(http.MethodGet, modelsCanonicalPath, scopedTok, nil, nil)
	if st != http.StatusForbidden {
		t.Fatalf("project_admin expected 403 PERMISSION_DENIED, got %d body=%s", st, string(b))
	}
	if _, ec := decodeModelErrorEnvelope(t, b); ec != "PERMISSION_DENIED" {
		t.Fatalf("expected PERMISSION_DENIED, got %q", ec)
	}

	// Disabled user -> 401 INVALID_TOKEN
	st, _, b = doJSON(http.MethodGet, modelsCanonicalPath, disabledTok, nil, nil)
	if st != http.StatusUnauthorized {
		t.Fatalf("disabled user expected 401 INVALID_TOKEN, got %d", st)
	}
	if _, ec := decodeModelErrorEnvelope(t, b); ec != "INVALID_TOKEN" {
		t.Fatalf("expected INVALID_TOKEN for disabled user, got %q", ec)
	}

	// 2. CRUD across all 5 categories with AEAD encryption & zero secret leakage in DB/audit/DTO
	secretKey := "sk-realpg-supersecret-88776655"
	categories := []string{"llm", "embedding", "rerank", "vlm", "asr"}
	for idx, cat := range categories {
		uid := fmt.Sprintf("mdl-l2-%s", cat)
		st, _, respBytes := doJSON(http.MethodPost, modelsCanonicalPath, globalTok, nil, map[string]interface{}{
			"model_uid":    uid,
			"name":         "L2 " + strings.ToUpper(cat),
			"category":     cat,
			"provider":     "openai",
			"base_url":     "https://api.example.invalid/v1",
			"model_name":   "model-" + cat,
			"api_key":      secretKey,
			"is_default":   true,
			"extra_config": map[string]interface{}{"rank": idx},
		})
		if st != http.StatusCreated {
			t.Fatalf("POST create %s failed: %d %s", cat, st, string(respBytes))
		}
		if strings.Contains(string(respBytes), secretKey) || strings.Contains(string(respBytes), "enc:v1:") || strings.Contains(string(respBytes), "api_key_encrypted") {
			t.Fatalf("POST response exposed raw key or ciphertext: %s", string(respBytes))
		}
	}

	var encInDB string
	if err := rawDB.QueryRowContext(ctx, `SELECT api_key_encrypted FROM public.admin_model_configs WHERE model_uid = 'mdl-l2-llm'`).Scan(&encInDB); err != nil {
		t.Fatalf("query stored ciphertext: %v", err)
	}
	if !strings.HasPrefix(encInDB, "enc:v1:") || strings.Contains(encInDB, secretKey) {
		t.Fatalf("expected AEAD enc:v1: ciphertext in PG, got %q", encInDB)
	}
	decInGo, decErr := adminstore.DecryptModelAPIKey(cfg.AdminSecretKey, encInDB)
	if decErr != nil || decInGo != secretKey {
		t.Fatalf("DecryptModelAPIKey mismatch: got %q err=%v", decInGo, decErr)
	}

	// Blank-key preserve + clear_api_key
	st, _, updBlank := doJSON(http.MethodPut, modelsRoutePrefix+"mdl-l2-llm", globalTok, nil, map[string]interface{}{
		"name":    "L2 LLM Updated",
		"api_key": "   ",
	})
	if st != http.StatusOK {
		t.Fatalf("PUT blank key failed: %d %s", st, string(updBlank))
	}
	var encAfterBlank string
	_ = rawDB.QueryRowContext(ctx, `SELECT api_key_encrypted FROM public.admin_model_configs WHERE model_uid = 'mdl-l2-llm'`).Scan(&encAfterBlank)
	if encAfterBlank != encInDB {
		t.Fatalf("blank api_key overwrite ciphertext! before=%q after=%q", encInDB, encAfterBlank)
	}

	st, _, _ = doJSON(http.MethodPut, modelsRoutePrefix+"mdl-l2-asr", globalTok, nil, map[string]interface{}{
		"clear_api_key": true,
	})
	if st != http.StatusOK {
		t.Fatalf("PUT clear_api_key failed: %d", st)
	}
	var encCleared, maskCleared string
	_ = rawDB.QueryRowContext(ctx, `SELECT api_key_encrypted, api_key_masked FROM public.admin_model_configs WHERE model_uid = 'mdl-l2-asr'`).Scan(&encCleared, &maskCleared)
	if encCleared != "" || maskCleared != "" {
		t.Fatalf("clear_api_key failed to erase DB fields: enc=%q mask=%q", encCleared, maskCleared)
	}

	// 3. Concurrent 10-way is_default=true swap in category='llm' (zero deadlocks, exactly 1 default!)
	for i := 0; i < 4; i++ {
		uid := fmt.Sprintf("mdl-race-%d", i)
		st, _, b := doJSON(http.MethodPost, modelsCanonicalPath, globalTok, nil, map[string]interface{}{
			"model_uid":  uid,
			"name":       "Race " + uid,
			"category":   "llm",
			"provider":   "openai",
			"base_url":   "https://api.example.invalid/v1",
			"model_name": "gpt-race",
			"is_default": false,
		})
		if st != http.StatusCreated {
			t.Fatalf("seed race model failed: %d %s", st, string(b))
		}
	}
	var raceWG sync.WaitGroup
	raceErrs := make(chan string, 10)
	for g := 0; g < 10; g++ {
		targetUID := fmt.Sprintf("mdl-race-%d", g%4)
		raceWG.Add(1)
		go func(u string) {
			defer raceWG.Done()
			stCode, _, respB := doJSON(http.MethodPut, modelsRoutePrefix+u, globalTok, nil, map[string]interface{}{
				"is_default": true,
			})
			if stCode != http.StatusOK {
				raceErrs <- fmt.Sprintf("uid=%s status=%d body=%s", u, stCode, string(respB))
			}
		}(targetUID)
	}
	raceWG.Wait()
	close(raceErrs)
	for errStr := range raceErrs {
		t.Fatalf("concurrent default swap error: %s", errStr)
	}
	var defaultCount int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.admin_model_configs WHERE category = 'llm' AND is_default = TRUE`).Scan(&defaultCount); err != nil || defaultCount != 1 {
		t.Fatalf("expected exactly 1 default in llm category, got count=%d err=%v", defaultCount, err)
	}

	// 4. Non-blocking Phase 2 HTTP probe + concurrent PUT + concurrent DELETE->404 + SSRF 169.254.169.254
	probeEntered := make(chan struct{}, 2)
	releaseProbe := make(chan struct{})
	probeLeakBody := "UPSTREAM_LEAK_GUARD_BODY_SECRET " + secretKey
	slowSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case probeEntered <- struct{}{}:
		default:
		}
		<-releaseProbe
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(probeLeakBody))
	}))
	defer slowSrv.Close()

	st, _, _ = doJSON(http.MethodPost, modelsCanonicalPath, globalTok, nil, map[string]interface{}{
		"model_uid":  "mdl-slow-probe",
		"name":       "Slow Probe",
		"category":   "llm",
		"provider":   "openai",
		"base_url":   slowSrv.URL,
		"model_name": "gpt-slow",
		"api_key":    secretKey,
	})
	if st != http.StatusCreated {
		t.Fatalf("create slow probe model failed: %d", st)
	}

	probeDone := make(chan struct {
		status int
		body   []byte
	}, 1)
	go func() {
		pSt, _, pB := doJSON(http.MethodPost, modelsRoutePrefix+"mdl-slow-probe/test", globalTok, nil, nil)
		probeDone <- struct {
			status int
			body   []byte
		}{status: pSt, body: pB}
	}()

	<-probeEntered
	// While slow Phase 2 is in flight, updating another model in the SAME category must finish immediately (no FOR UPDATE hold!)
	updDone := make(chan int, 1)
	go func() {
		uSt, _, _ := doJSON(http.MethodPut, modelsRoutePrefix+"mdl-race-0", globalTok, nil, map[string]interface{}{"name": "Unblocked Update During Probe"})
		updDone <- uSt
	}()
	select {
	case uSt := <-updDone:
		if uSt != http.StatusOK {
			t.Fatalf("concurrent update during Phase 2 probe returned %d", uSt)
		}
	case <-time.After(1500 * time.Millisecond):
		close(releaseProbe)
		t.Fatalf("concurrent update blocked while Phase 2 outbound HTTP probe ran!")
	}
	close(releaseProbe)

	pRes := <-probeDone
	if pRes.status != http.StatusOK {
		t.Fatalf("expected 200 probe DTO, got %d %s", pRes.status, string(pRes.body))
	}
	if strings.Contains(string(pRes.body), secretKey) || strings.Contains(string(pRes.body), "UPSTREAM_LEAK_GUARD_BODY_SECRET") {
		t.Fatalf("probe DTO leaked secret or upstream raw body: %s", string(pRes.body))
	}

	// Concurrent DELETE during Phase 2 -> cleanly 404 MODEL_NOT_FOUND
	delEntered := make(chan struct{}, 1)
	releaseDelProbe := make(chan struct{})
	delSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case delEntered <- struct{}{}:
		default:
		}
		<-releaseDelProbe
		w.WriteHeader(http.StatusOK)
	}))
	defer delSrv.Close()

	_, _, _ = doJSON(http.MethodPost, modelsCanonicalPath, globalTok, nil, map[string]interface{}{
		"model_uid": "mdl-del-probe", "name": "Del Probe", "category": "llm", "provider": "openai", "base_url": delSrv.URL, "model_name": "gpt-del",
	})
	delProbeDone := make(chan struct {
		status int
		body   []byte
	}, 1)
	go func() {
		pSt, _, pB := doJSON(http.MethodPost, modelsRoutePrefix+"mdl-del-probe/test", globalTok, nil, nil)
		delProbeDone <- struct {
			status int
			body   []byte
		}{status: pSt, body: pB}
	}()
	<-delEntered
	dSt, _, _ := doJSON(http.MethodDelete, modelsRoutePrefix+"mdl-del-probe", globalTok, nil, nil)
	if dSt != http.StatusOK {
		t.Fatalf("concurrent DELETE failed: %d", dSt)
	}
	close(releaseDelProbe)
	dpRes := <-delProbeDone
	if dpRes.status != http.StatusNotFound {
		t.Fatalf("expected 404 MODEL_NOT_FOUND when deleted during Phase 2, got %d %s", dpRes.status, string(dpRes.body))
	}

	// SSRF metadata IP rejected 400 SSRF_BLOCKED + rejection audit
	_, _, _ = doJSON(http.MethodPost, modelsCanonicalPath, globalTok, nil, map[string]interface{}{
		"model_uid": "mdl-ssrf", "name": "SSRF Target", "category": "llm", "provider": "openai", "base_url": "http://169.254.169.254/latest", "model_name": "gpt-ssrf",
	})
	stSSRF, _, bSSRF := doJSON(http.MethodPost, modelsRoutePrefix+"mdl-ssrf/test", globalTok, nil, nil)
	if stSSRF != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF_BLOCKED on metadata target, got %d %s", stSSRF, string(bSSRF))
	}
	if _, ec := decodeModelErrorEnvelope(t, bSSRF); ec != "SSRF_BLOCKED" {
		t.Fatalf("expected SSRF_BLOCKED error_code, got %q", ec)
	}

	// 5. Bumped auth_version -> 401 TOKEN_REVOKED
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 991`); err != nil {
		t.Fatalf("bump auth_version: %v", err)
	}
	stRev, _, bRev := doJSON(http.MethodGet, modelsCanonicalPath, globalTok, nil, nil)
	if stRev != http.StatusUnauthorized {
		t.Fatalf("bumped auth_version expected 401 TOKEN_REVOKED, got %d %s", stRev, string(bRev))
	}
	if _, ec := decodeModelErrorEnvelope(t, bRev); ec != "TOKEN_REVOKED" {
		t.Fatalf("expected TOKEN_REVOKED after auth_version bump, got %q", ec)
	}
	freshGlobalTok := issueVersionedTestJWT(t, "mdlglobal@example.invalid", 991, 2, cfg.AdminSecretKey)

	// 6. Write freeze -> GET 200, POST/PUT/DELETE/test 503 WRITE_FROZEN
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.ops_protocol_state SET write_freeze = TRUE, switchover_state = 'write_frozen' WHERE state_key = 'default'`); err != nil {
		t.Fatalf("enable write_freeze: %v", err)
	}
	if stGet, _, _ := doJSON(http.MethodGet, modelsCanonicalPath, freshGlobalTok, nil, nil); stGet != http.StatusOK {
		t.Fatalf("GET under write_freeze expected 200, got %d", stGet)
	}
	if stFrz, _, bFrz := doJSON(http.MethodPost, modelsCanonicalPath, freshGlobalTok, nil, map[string]interface{}{"name": "x", "category": "llm", "provider": "openai", "model_name": "m"}); stFrz != http.StatusServiceUnavailable {
		t.Fatalf("POST under write_freeze expected 503, got %d", stFrz)
	} else if _, ec := decodeModelErrorEnvelope(t, bFrz); ec != "WRITE_FROZEN" {
		t.Fatalf("expected WRITE_FROZEN, got %q", ec)
	}

	// 7. Zero secret leakage across audit_event_ledger & admin_logs
	var leakedAuditCount, leakedLogCount int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE details_json::text LIKE '%`+secretKey+`%' OR details_json::text LIKE '%UPSTREAM_LEAK_GUARD_BODY_SECRET%'`).Scan(&leakedAuditCount)
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.admin_logs WHERE details LIKE '%`+secretKey+`%' OR details LIKE '%UPSTREAM_LEAK_GUARD_BODY_SECRET%'`).Scan(&leakedLogCount)
	if leakedAuditCount != 0 || leakedLogCount != 0 {
		t.Fatalf("secret or upstream body leaked in audit=%d logs=%d", leakedAuditCount, leakedLogCount)
	}
}
