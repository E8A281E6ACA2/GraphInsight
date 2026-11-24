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

const stage17L2PGDDL = `
CREATE TABLE IF NOT EXISTS public.mcp_servers (
	id BIGSERIAL PRIMARY KEY,
	server_uid VARCHAR(64) NOT NULL,
	name VARCHAR(128) NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	transport VARCHAR(32) NOT NULL,
	endpoint_url VARCHAR(512) NOT NULL DEFAULT '',
	command_json TEXT NOT NULL DEFAULT '[]',
	auth_headers_encrypted TEXT NOT NULL DEFAULT '',
	auth_headers_masked_json TEXT NOT NULL DEFAULT '{}',
	has_auth_headers BOOLEAN NOT NULL DEFAULT FALSE,
	is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
	timeout_seconds INTEGER NOT NULL DEFAULT 15,
	allow_private_hosts BOOLEAN NOT NULL DEFAULT FALSE,
	last_sync_status VARCHAR(32),
	last_sync_error TEXT,
	last_synced_at TIMESTAMPTZ,
	created_by INTEGER,
	updated_by INTEGER,
	created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_mcp_servers_uid UNIQUE (server_uid)
);

CREATE TABLE IF NOT EXISTS public.mcp_tools (
	id BIGSERIAL PRIMARY KEY,
	tool_uid VARCHAR(64) NOT NULL,
	server_id BIGINT NOT NULL REFERENCES public.mcp_servers(id) ON DELETE CASCADE,
	server_uid VARCHAR(64) NOT NULL,
	tool_name VARCHAR(128) NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	input_schema_json TEXT NOT NULL DEFAULT '{}',
	permission_mode VARCHAR(32) NOT NULL DEFAULT 'read_only',
	is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
	created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_mcp_tools_uid UNIQUE (tool_uid),
	CONSTRAINT uq_mcp_tools_server_name UNIQUE (server_id, tool_name)
);
`

func TestStage17MCPGovernanceL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 Stage 17 test (GRAPHINSIGHT_L2_PG_DSN not set)")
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
		stage17L2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec Stage 17 L2 DDL failed: %v", err)
		}
	}

	for _, stmt := range []string{
		`INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(1701, 'config:read', 'config', 'read', 'Config Read'),
			(1702, 'config:write', 'config', 'write', 'Config Write')
		 ON CONFLICT (code) DO NOTHING`,
		`INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(1701, 's17_global_ops', 'Stage 17 Global Ops', true),
			(1702, 's17_scoped_kb', 'Stage 17 Scoped KB', true)
		 ON CONFLICT (name) DO NOTHING`,
		`INSERT INTO public.admin_role_permissions(role_id, permission_id)
		 SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
		 WHERE r.name IN ('s17_global_ops', 's17_scoped_kb')
		   AND p.code IN ('config:read', 'config:write')
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(1711, 's17global', '$2b$12$invalidhashplaceholderonly', 's17global@example.invalid', true, 1),
			(1712, 's17scoped', '$2b$12$invalidhashplaceholderonly', 's17scoped@example.invalid', true, 1)
		 ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version`,
		`INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-s17-a', 't-s17', 'p-s17', 'KB S17 A', 'active', 'kb-s17-a', 1711, 1711)
		 ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status`,
		`INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		 SELECT 1711, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name = 's17_global_ops'
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		 SELECT 1712, r.id, 'kb', 't-s17', 'p-s17', 'kb-s17-a' FROM public.admin_roles r WHERE r.name = 's17_scoped_kb'
		 ON CONFLICT DO NOTHING`,
		`INSERT INTO public.ops_protocol_state(state_key, switchover_state, write_freeze) VALUES ('default', 'active', false)
		 ON CONFLICT (state_key) DO UPDATE SET switchover_state = 'active', write_freeze = false`,
	} {
		if _, err := rawDB.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("seed Stage 17 statement failed: %v\nsql=%s", err, stmt)
		}
	}

	secret := "stage17-realpg-secret-key-32bytes"
	cfg := config.Config{
		AdminDatabaseURL:           dsn,
		AdminSecretKey:             secret,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		RBACEnable:                 true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
		MCPAllowStdio:              false,
	}
	adminClient, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New failed: %v", err)
	}
	t.Cleanup(func() { _ = adminClient.Close() })

	logger := slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil))
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"jsonrpc":"2.0","id":"1","result":{"tools":[{"name":"read_doc","description":"Read"},{"name":"write_doc","description":"Write"}]}}`)
			return rec.Result(), nil
		}),
	}
	mcpMux := http.NewServeMux()
	mcpHandler := buildAdminMCPHandler(cfg, logger, asModelConfigAuthzStore(adminClient), asModelRegistryStore(adminClient), asMCPRegistryStore(adminClient), adminClient, mockClient)
	mcpMux.HandleFunc("/api/v1/admin/mcp/servers", mcpHandler)
	mcpMux.HandleFunc("/api/v1/admin/mcp/servers/", mcpHandler)
	mcpMux.HandleFunc("/api/v1/admin/mcp/tools/", mcpHandler)
	mcpMux.HandleFunc("/api/v1/admin/mcp/tool-calls/approve", mcpHandler)
	guardedMCP := OpsWriteFreezeGuard(cfg, adminClient, logger, mcpMux)

	globalTok := issueVersionedTestJWT(t, "s17global", 1711, 1, secret)
	scopedTok := issueVersionedTestJWT(t, "s17scoped", 1712, 1, secret)

	// 1. Non-global scoped user -> 403
	reqScoped := httptest.NewRequest(http.MethodGet, mcpServersCanonicalPath, nil)
	reqScoped.Header.Set("Authorization", "Bearer "+scopedTok)
	recScoped := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recScoped, reqScoped)
	if recScoped.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for scoped user, got %d", recScoped.Code)
	}

	// 2. Link-local IMDS rejected even with allow_private_hosts=true + mcp_ssrf_rejected in audit_event_ledger
	reqIMDS := httptest.NewRequest(http.MethodPost, mcpServersCanonicalPath, strings.NewReader(`{
		"server_uid":"l2-mcp-imds","name":"IMDS","transport":"sse","endpoint_url":"http://169.254.169.254/sse","allow_private_hosts":true
	}`))
	reqIMDS.Header.Set("Authorization", "Bearer "+globalTok)
	reqIMDS.Header.Set("Content-Type", "application/json")
	recIMDS := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recIMDS, reqIMDS)
	if recIMDS.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF block, got %d", recIMDS.Code)
	}
	var ssrfRejCount int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE action = 'mcp_ssrf_rejected' AND resource_id = 'l2-mcp-imds'`).Scan(&ssrfRejCount); err != nil || ssrfRejCount < 1 {
		t.Fatalf("expected mcp_ssrf_rejected audit row, count=%d err=%v", ssrfRejCount, err)
	}

	// 3. Create server with encrypted auth header -> 3-phase discovery -> preserve permission_mode on re-discovery
	hdrSecret := "mcp-l2-bearer-secret-4455"
	createBody, _ := json.Marshal(map[string]interface{}{
		"server_uid":   "l2-mcp-docs",
		"name":         "L2 Docs MCP",
		"transport":    "streamable_http",
		"endpoint_url": "https://93.184.216.34/mcp",
		"auth_headers": map[string]string{"Authorization": "Bearer " + hdrSecret},
	})
	reqCreate := httptest.NewRequest(http.MethodPost, mcpServersCanonicalPath, bytes.NewReader(createBody))
	reqCreate.Header.Set("Authorization", "Bearer "+globalTok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("POST /mcp/servers status=%d body=%s", recCreate.Code, recCreate.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), hdrSecret) {
		t.Fatal("raw auth header leaked in POST response")
	}

	var storedEnc string
	if err := rawDB.QueryRowContext(ctx, `SELECT auth_headers_encrypted FROM public.mcp_servers WHERE server_uid = 'l2-mcp-docs'`).Scan(&storedEnc); err != nil {
		t.Fatalf("query auth_headers_encrypted: %v", err)
	}
	if !strings.HasPrefix(storedEnc, "enc:v1:") || strings.Contains(storedEnc, hdrSecret) {
		t.Fatalf("expected enc:v1: ciphertext without plaintext, got %q", storedEnc)
	}

	reqDisc := httptest.NewRequest(http.MethodPost, mcpServersRoutePrefix+"l2-mcp-docs/discover-tools", nil)
	reqDisc.Header.Set("Authorization", "Bearer "+globalTok)
	recDisc := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recDisc, reqDisc)
	if recDisc.Code != http.StatusOK {
		t.Fatalf("POST discover-tools status=%d body=%s", recDisc.Code, recDisc.Body.String())
	}

	var writeToolUID string
	if err := rawDB.QueryRowContext(ctx, `SELECT tool_uid FROM public.mcp_tools WHERE server_uid = 'l2-mcp-docs' AND tool_name = 'write_doc'`).Scan(&writeToolUID); err != nil {
		t.Fatalf("query write_doc tool_uid: %v", err)
	}

	// PATCH permission_mode -> confirm_before_write
	reqPatch := httptest.NewRequest(http.MethodPatch, mcpToolsRoutePrefix+writeToolUID, strings.NewReader(`{"permission_mode":"confirm_before_write"}`))
	reqPatch.Header.Set("Authorization", "Bearer "+globalTok)
	reqPatch.Header.Set("Content-Type", "application/json")
	recPatch := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("PATCH tool status=%d body=%s", recPatch.Code, recPatch.Body.String())
	}

	// Re-discover MUST preserve confirm_before_write!
	reqDisc2 := httptest.NewRequest(http.MethodPost, mcpServersRoutePrefix+"l2-mcp-docs/discover-tools", nil)
	reqDisc2.Header.Set("Authorization", "Bearer "+globalTok)
	recDisc2 := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recDisc2, reqDisc2)
	if recDisc2.Code != http.StatusOK {
		t.Fatalf("second discover-tools status=%d", recDisc2.Code)
	}
	var permAfter string
	if err := rawDB.QueryRowContext(ctx, `SELECT permission_mode FROM public.mcp_tools WHERE tool_uid = $1`, writeToolUID).Scan(&permAfter); err != nil || permAfter != "confirm_before_write" {
		t.Fatalf("expected confirm_before_write preserved on re-discovery, got %q err=%v", permAfter, err)
	}

	// Approve tool call -> issues HMAC token + same_tx audit_event_ledger
	reqApprove := httptest.NewRequest(http.MethodPost, mcpApprovePath, strings.NewReader(`{
		"server_uid":"l2-mcp-docs","tool_name":"write_doc","arguments":{"doc_id":"d-9"},"decision":"approve","reason":"approved in L2"
	}`))
	reqApprove.Header.Set("Authorization", "Bearer "+globalTok)
	reqApprove.Header.Set("Content-Type", "application/json")
	recApprove := httptest.NewRecorder()
	guardedMCP.ServeHTTP(recApprove, reqApprove)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("POST approve status=%d body=%s", recApprove.Code, recApprove.Body.String())
	}
	if !strings.Contains(recApprove.Body.String(), "mcpapp.v1.") {
		t.Fatalf("expected mcpapp.v1 token in approve response: %s", recApprove.Body.String())
	}

	var apprAuditCount int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE action = 'mcp_tool_call_approved' AND resource_id = $1`, writeToolUID).Scan(&apprAuditCount); err != nil || apprAuditCount < 1 {
		t.Fatalf("expected mcp_tool_call_approved audit row, count=%d err=%v", apprAuditCount, err)
	}

	// Cleanup
	_, _ = rawDB.ExecContext(ctx, `DELETE FROM public.mcp_servers WHERE server_uid = 'l2-mcp-docs'`)
}
