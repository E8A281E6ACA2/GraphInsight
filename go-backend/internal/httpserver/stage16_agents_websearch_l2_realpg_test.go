package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const stage16L2PGDDL = `
CREATE TABLE IF NOT EXISTS public.agent_profiles (
	id BIGSERIAL PRIMARY KEY,
	agent_uid VARCHAR(64) NOT NULL,
	name VARCHAR(128) NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	mode VARCHAR(32) NOT NULL,
	is_builtin BOOLEAN NOT NULL DEFAULT FALSE,
	is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
	model_uid VARCHAR(64),
	system_prompt TEXT NOT NULL DEFAULT '',
	prompt_template TEXT NOT NULL DEFAULT '',
	max_iterations INTEGER NOT NULL DEFAULT 6,
	temperature DOUBLE PRECISION NOT NULL DEFAULT 0.2,
	enabled_tools_json TEXT NOT NULL DEFAULT '[]',
	kb_scope_ids_json TEXT NOT NULL DEFAULT '[]',
	extra_config_json TEXT NOT NULL DEFAULT '{}',
	created_by INTEGER,
	updated_by INTEGER,
	created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_agent_profiles_uid UNIQUE (agent_uid)
);

CREATE TABLE IF NOT EXISTS public.admin_web_search_providers (
	id BIGSERIAL PRIMARY KEY,
	provider_uid VARCHAR(64) NOT NULL,
	name VARCHAR(128) NOT NULL,
	provider_type VARCHAR(32) NOT NULL,
	base_url VARCHAR(512) NOT NULL DEFAULT '',
	api_key_encrypted TEXT NOT NULL DEFAULT '',
	api_key_masked VARCHAR(64) NOT NULL DEFAULT '',
	is_default BOOLEAN NOT NULL DEFAULT FALSE,
	is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
	extra_config_json TEXT NOT NULL DEFAULT '{}',
	last_test_status VARCHAR(32),
	last_test_latency_ms INTEGER,
	last_tested_at TIMESTAMPTZ,
	created_by INTEGER,
	updated_by INTEGER,
	created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_admin_web_search_providers_uid UNIQUE (provider_uid)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_web_search_single_default
	ON public.admin_web_search_providers (is_default)
	WHERE is_default IS TRUE;
`

func TestStage16AgentsAndWebSearchL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 Stage 16 test (GRAPHINSIGHT_L2_PG_DSN not set)")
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
		stage16L2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec Stage 16 L2 DDL failed: %v", err)
		}
	}

	// Ensure 4 builtin presets exist (idempotent with Python migrate_agent_profiles.py)
	for _, stmt := range []string{
		`INSERT INTO public.agent_profiles (agent_uid, name, description, mode, is_builtin, is_enabled, system_prompt, prompt_template, max_iterations, temperature, enabled_tools_json)
		 VALUES
			('builtin-fast-qa', 'Fast QA', 'Fast QA', 'fast_qa', true, true, 'Fast QA prompt', '{{question}}', 2, 0.1, '["search_kb","read_doc","review_history"]'),
			('builtin-smart-react', 'Smart ReAct', 'Smart ReAct', 'react', true, true, 'Smart ReAct prompt', '{{question}}', 6, 0.2, '["search_kb","read_doc","list_docs","query_graph","nl2cypher","web_search","think","plan","ask_user","review_history"]'),
			('builtin-graph-analyst', 'Graph Analyst', 'Graph Analyst', 'graph_analyst', true, true, 'Graph prompt', '{{question}}', 5, 0.15, '["query_graph","nl2cypher","search_kb","think","plan"]'),
			('builtin-wiki-qa', 'Wiki QA', 'Wiki QA', 'wiki_qa', true, true, 'Wiki prompt', '{{question}}', 4, 0.2, '["list_docs","read_doc","search_kb","think"]')
		 ON CONFLICT (agent_uid) DO NOTHING`,
		`INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(1601, 'config:read', 'config', 'read', 'Config Read'),
			(1602, 'config:write', 'config', 'write', 'Config Write'),
			(1603, 'qa:ask', 'qa', 'ask', 'QA Ask')
		 ON CONFLICT (code) DO NOTHING`,
		`INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(1601, 's16_global_ops', 'Stage 16 Global Ops', true),
			(1602, 's16_scoped_kb', 'Stage 16 Scoped KB', true)
		 ON CONFLICT (name) DO NOTHING`,
		`INSERT INTO public.admin_role_permissions(role_id, permission_id)
		 SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
		 WHERE r.name IN ('s16_global_ops', 's16_scoped_kb')
		   AND p.code IN ('config:read', 'config:write', 'qa:ask')
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(1611, 's16global', '$2b$12$invalidhashplaceholderonly', 's16global@example.invalid', true, 1),
			(1612, 's16scoped', '$2b$12$invalidhashplaceholderonly', 's16scoped@example.invalid', true, 1)
		 ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version`,
		`INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-s16-a', 't-s16', 'p-s16', 'KB S16 A', 'active', 'kb-s16-a', 1611, 1611)
		 ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status`,
		`INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		 SELECT 1611, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name = 's16_global_ops'
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		 SELECT 1612, r.id, 'kb', 't-s16', 'p-s16', 'kb-s16-a' FROM public.admin_roles r WHERE r.name = 's16_scoped_kb'
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.ops_protocol_state(state_key, switchover_state, write_freeze) VALUES ('default', 'active', false)
		 ON CONFLICT (state_key) DO UPDATE SET switchover_state = 'active', write_freeze = false`,
	} {
		if _, err := rawDB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed Stage 16 statement failed: %v\nsql=%s", err, stmt)
		}
	}

	secret := "stage16-realpg-secret-key-32bytes"
	cfg := config.Config{
		AdminDatabaseURL:           dsn,
		AdminSecretKey:             secret,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		RBACEnable:                 true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	adminClient, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New failed: %v", err)
	}
	t.Cleanup(func() { _ = adminClient.Close() })

	logger := slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil))
	guard := newBusinessPermissionGuard(cfg, logger, adminClient)

	agentsMux := http.NewServeMux()
	registerNativeAgentRoutes(agentsMux, cfg, logger, guard, asModelConfigAuthzStore(adminClient), asAgentProfileStore(adminClient), adminClient)
	guardedAgents := OpsWriteFreezeGuard(cfg, adminClient, logger, agentsMux)

	mockHTTPClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"results":[]}`)
			return rec.Result(), nil
		}),
	}
	wsMux := http.NewServeMux()
	wsHandler := buildAdminWebSearchHandler(cfg, logger, asModelConfigAuthzStore(adminClient), asModelRegistryStore(adminClient), asWebSearchConfigStore(adminClient), adminClient, mockHTTPClient)
	wsMux.HandleFunc("/api/v1/admin/web-search/providers", wsHandler)
	wsMux.HandleFunc("/api/v1/admin/web-search/providers/", wsHandler)
	guardedWS := OpsWriteFreezeGuard(cfg, adminClient, logger, wsMux)

	globalTok := issueVersionedTestJWT(t, "s16global", 1611, 1, secret)
	scopedTok := issueVersionedTestJWT(t, "s16scoped", 1612, 1, secret)

	// 1. GET /api/v1/agents returns all 4 builtin presets
	reqList := httptest.NewRequest(http.MethodGet, agentsCanonicalPath, nil)
	reqList.Header.Set("Authorization", "Bearer "+globalTok)
	recList := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/agents status=%d body=%s", recList.Code, recList.Body.String())
	}
	bodyList := recList.Body.String()
	for _, builtin := range []string{"builtin-fast-qa", "builtin-smart-react", "builtin-graph-analyst", "builtin-wiki-qa"} {
		if !strings.Contains(bodyList, builtin) {
			t.Fatalf("missing builtin preset %s in %s", builtin, bodyList)
		}
	}

	// 2. Builtin DELETE -> 409 BUILTIN_AGENT_PROTECTED
	reqDelBuiltin := httptest.NewRequest(http.MethodDelete, agentsRoutePrefix+"builtin-smart-react", nil)
	reqDelBuiltin.Header.Set("Authorization", "Bearer "+globalTok)
	recDelBuiltin := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recDelBuiltin, reqDelBuiltin)
	if recDelBuiltin.Code != http.StatusConflict {
		t.Fatalf("expected 409 on builtin delete, got %d body=%s", recDelBuiltin.Code, recDelBuiltin.Body.String())
	}

	// 3. Non-global scoped user -> 403 on custom agent POST and admin web search GET
	reqScopedPost := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, strings.NewReader(`{"name":"x","mode":"react","enabled_tools":["think"]}`))
	reqScopedPost.Header.Set("Authorization", "Bearer "+scopedTok)
	reqScopedPost.Header.Set("Content-Type", "application/json")
	recScopedPost := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recScopedPost, reqScopedPost)
	if recScopedPost.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for scoped user POST /agents, got %d", recScopedPost.Code)
	}

	reqScopedWS := httptest.NewRequest(http.MethodGet, webSearchCanonicalPath, nil)
	reqScopedWS.Header.Set("Authorization", "Bearer "+scopedTok)
	recScopedWS := httptest.NewRecorder()
	guardedWS.ServeHTTP(recScopedWS, reqScopedWS)
	if recScopedWS.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for scoped user GET /admin/web-search/providers, got %d", recScopedWS.Code)
	}

	// 4. Custom Agent CRUD + redacted prompt in audit_event_ledger + OpsWriteFreezeGuard
	promptSecret := "TOP-SECRET-AGENT-PROMPT-MARKER-9911"
	createBody, _ := json.Marshal(map[string]interface{}{
		"agent_uid":       "l2-custom-agent",
		"name":            "L2 Custom Agent",
		"mode":            "react",
		"system_prompt":   promptSecret,
		"prompt_template": "Ask: {{question}}",
		"enabled_tools":   []string{"search_kb", "web_search", "think"},
	})
	reqCreate := httptest.NewRequest(http.MethodPost, agentsCanonicalPath, bytes.NewReader(createBody))
	reqCreate.Header.Set("Authorization", "Bearer "+globalTok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/agents status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}

	var auditCount int
	var rawDetails string
	if err := rawDB.QueryRowContext(ctx, `
		SELECT COUNT(*), COALESCE(MAX(details_json), '')
		FROM public.audit_event_ledger
		WHERE resource = 'agent_profile' AND resource_id = 'l2-custom-agent' AND action = 'agent_profile_created'
	`).Scan(&auditCount, &rawDetails); err != nil || auditCount < 1 {
		t.Fatalf("expected same_tx audit_event_ledger row for agent_profile_created, count=%d err=%v", auditCount, err)
	}
	if strings.Contains(rawDetails, promptSecret) {
		t.Fatalf("audit_event_ledger leaked raw prompt secret: %s", rawDetails)
	}

	// Toggle OpsWriteFreeze -> 503 WRITE_FROZEN on custom agent delete, then unfreeze and delete cleanly
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.ops_protocol_state SET write_freeze = true, switchover_state = 'write_frozen' WHERE state_key = 'default'`); err != nil {
		t.Fatalf("freeze ops_protocol_state: %v", err)
	}
	reqFrozenDel := httptest.NewRequest(http.MethodDelete, agentsRoutePrefix+"l2-custom-agent", nil)
	reqFrozenDel.Header.Set("Authorization", "Bearer "+globalTok)
	recFrozenDel := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recFrozenDel, reqFrozenDel)
	if recFrozenDel.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 under write_freeze, got %d body=%s", recFrozenDel.Code, recFrozenDel.Body.String())
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.ops_protocol_state SET write_freeze = false, switchover_state = 'active' WHERE state_key = 'default'`); err != nil {
		t.Fatalf("unfreeze ops_protocol_state: %v", err)
	}
	reqDel := httptest.NewRequest(http.MethodDelete, agentsRoutePrefix+"l2-custom-agent", nil)
	reqDel.Header.Set("Authorization", "Bearer "+globalTok)
	recDel := httptest.NewRecorder()
	guardedAgents.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("DELETE /api/v1/agents/l2-custom-agent status=%d body=%s", recDel.Code, recDel.Body.String())
	}

	// 5. Web Search encrypted API key + SSRF block + 3-phase non-blocking probe
	wsSecretKey := "tvly-l2-supersecret-value-887766"
	wsCreateBody, _ := json.Marshal(map[string]interface{}{
		"provider_uid":  "l2-ws-public",
		"name":          "L2 Public SearXNG",
		"provider_type": "searxng",
		"base_url":      "https://93.184.216.34/search",
		"api_key":       wsSecretKey,
		"is_default":    true,
	})
	reqWSCreate := httptest.NewRequest(http.MethodPost, webSearchCanonicalPath, bytes.NewReader(wsCreateBody))
	reqWSCreate.Header.Set("Authorization", "Bearer "+globalTok)
	reqWSCreate.Header.Set("Content-Type", "application/json")
	recWSCreate := httptest.NewRecorder()
	guardedWS.ServeHTTP(recWSCreate, reqWSCreate)
	if recWSCreate.Code != http.StatusCreated {
		t.Fatalf("POST web-search status=%d body=%s", recWSCreate.Code, recWSCreate.Body.String())
	}
	if strings.Contains(recWSCreate.Body.String(), wsSecretKey) {
		t.Fatal("raw web search API key must never appear in HTTP response")
	}

	var storedEnc string
	if err := rawDB.QueryRowContext(ctx, `SELECT api_key_encrypted FROM public.admin_web_search_providers WHERE provider_uid = 'l2-ws-public'`).Scan(&storedEnc); err != nil {
		t.Fatalf("query stored enc key: %v", err)
	}
	if storedEnc == "" || strings.Contains(storedEnc, wsSecretKey) {
		t.Fatalf("api_key_encrypted must be encrypted, got %q", storedEnc)
	}

	reqWSProbe := httptest.NewRequest(http.MethodPost, webSearchRoutePrefix+"l2-ws-public/test", nil)
	reqWSProbe.Header.Set("Authorization", "Bearer "+globalTok)
	recWSProbe := httptest.NewRecorder()
	guardedWS.ServeHTTP(recWSProbe, reqWSProbe)
	if recWSProbe.Code != http.StatusOK {
		t.Fatalf("POST web-search probe status=%d body=%s", recWSProbe.Code, recWSProbe.Body.String())
	}

	// SSRF loopback provider probe blocked with 400
	wsSSRFBody, _ := json.Marshal(map[string]interface{}{
		"provider_uid":  "l2-ws-ssrf",
		"name":          "L2 SSRF",
		"provider_type": "searxng",
		"base_url":      "http://127.0.0.1:9000/search",
	})
	reqSSRFCreate := httptest.NewRequest(http.MethodPost, webSearchCanonicalPath, bytes.NewReader(wsSSRFBody))
	reqSSRFCreate.Header.Set("Authorization", "Bearer "+globalTok)
	reqSSRFCreate.Header.Set("Content-Type", "application/json")
	recSSRFCreate := httptest.NewRecorder()
	guardedWS.ServeHTTP(recSSRFCreate, reqSSRFCreate)
	if recSSRFCreate.Code != http.StatusCreated {
		t.Fatalf("POST SSRF provider status=%d body=%s", recSSRFCreate.Code, recSSRFCreate.Body.String())
	}

	reqSSRFProbe := httptest.NewRequest(http.MethodPost, webSearchRoutePrefix+"l2-ws-ssrf/test", nil)
	reqSSRFProbe.Header.Set("Authorization", "Bearer "+globalTok)
	recSSRFProbe := httptest.NewRecorder()
	guardedWS.ServeHTTP(recSSRFProbe, reqSSRFProbe)
	if recSSRFProbe.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF block, got %d body=%s", recSSRFProbe.Code, recSSRFProbe.Body.String())
	}

	// Cleanup created test rows
	_, _ = rawDB.ExecContext(ctx, `DELETE FROM public.admin_web_search_providers WHERE provider_uid IN ('l2-ws-public', 'l2-ws-ssrf')`)
}
