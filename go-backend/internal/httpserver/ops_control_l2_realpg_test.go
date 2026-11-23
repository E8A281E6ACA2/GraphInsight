package httpserver

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

func TestStage15OpsControlL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 Stage 15 ops control test (GRAPHINSIGHT_L2_PG_DSN not set)")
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
		chatSessionsL2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec L2 DDL failed: %v", err)
		}
	}

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(1501, 'config:read', 'config', 'read', 'Config Read'),
			(1502, 'config:write', 'config', 'write', 'Config Write'),
			(1503, 'qa:ask', 'qa', 'ask', 'QA Ask')
		ON CONFLICT (code) DO NOTHING;

		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(1501, 's15_global_ops', 'Stage 15 Global Ops', true),
			(1502, 's15_scoped_kb',  'Stage 15 Scoped KB Role', true)
		ON CONFLICT (name) DO NOTHING;

		INSERT INTO public.admin_role_permissions(role_id, permission_id)
		SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
		WHERE r.name IN ('s15_global_ops', 's15_scoped_kb')
		  AND p.code IN ('config:read', 'config:write', 'qa:ask')
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(1511, 's15global', '$2b$12$invalidhashplaceholderonly', 's15global@example.invalid', true, 1),
			(1512, 's15scoped', '$2b$12$invalidhashplaceholderonly', 's15scoped@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;

		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-s15-a', 't-s15', 'p-s15', 'KB S15 A', 'active', 'kb-s15-a', 1511, 1511)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;

		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		SELECT 1511, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name = 's15_global_ops'
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		SELECT 1512, r.id, 'kb', 't-s15', 'p-s15', 'kb-s15-a' FROM public.admin_roles r WHERE r.name = 's15_scoped_kb'
		ON CONFLICT DO NOTHING;
	`); err != nil {
		t.Fatalf("seed stage15 base rows failed: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:           dsn,
		AdminSecretKey:             "stage15-l2-secret",
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		RBACEnable:                 true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New failed: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	registerRoutesForServer(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store, serverRouteHooks{})
	handler := OpsWriteFreezeGuard(cfg, store, logger, mux)

	globalTok := issueVersionedTestJWT(t, "s15global@example.invalid", 1511, 1, cfg.AdminSecretKey)
	scopedTok := issueVersionedTestJWT(t, "s15scoped@example.invalid", 1512, 1, cfg.AdminSecretKey)

	doReq := func(method, path, tok string, body interface{}, hdrs map[string]string) *httptest.ResponseRecorder {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req := httptest.NewRequest(method, path, rdr)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		for k, v := range hdrs {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	// 1. Non-global scoped admin receives 403 + rejection audit
	if rec := doReq(http.MethodPost, "/api/v1/admin/ops/write-freeze", scopedTok, map[string]interface{}{
		"write_freeze": true,
		"reason":       "unauthorized attempt",
	}, nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for scoped user, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 2. Global admin sending scoped header/query receives 400 INVALID_SCOPE + rejection audit
	if rec := doReq(http.MethodGet, "/api/v1/admin/ops/status", globalTok, nil, map[string]string{"X-KB-ID": "kb-s15-a"}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_SCOPE on X-KB-ID header, got %d (%s)", rec.Code, rec.Body.String())
	}

	var rejCnt int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE action = 'ops_write_freeze_rejected' AND outcome = 'rejected'`).Scan(&rejCnt); err != nil {
		t.Fatalf("query rejection audit: %v", err)
	}
	if rejCnt < 1 {
		t.Fatalf("expected >= 1 ops_write_freeze_rejected audit row, got %d", rejCnt)
	}

	// 3. Global admin enables write_freeze=true
	recFreeze := doReq(http.MethodPost, "/api/v1/admin/ops/write-freeze", globalTok, map[string]interface{}{
		"write_freeze": true,
		"reason":       "Stage 15 PG16 freeze check",
	}, nil)
	if recFreeze.Code != http.StatusOK {
		t.Fatalf("expected 200 enabling freeze, got %d (%s)", recFreeze.Code, recFreeze.Body.String())
	}

	// 4. Business write blocked with 503 WRITE_FROZEN during active freeze
	recBlocked := doReq(http.MethodPost, "/api/v1/chat/sessions", globalTok, map[string]interface{}{
		"title": "Should Fail Frozen",
		"kb_id": "kb-s15-a",
	}, nil)
	if recBlocked.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 WRITE_FROZEN for chat session create during freeze, got %d (%s)", recBlocked.Code, recBlocked.Body.String())
	}

	// 5. Global admin lifts write_freeze=false deadlock-free
	recUnfreeze := doReq(http.MethodPost, "/api/v1/admin/ops/write-freeze", globalTok, map[string]interface{}{
		"write_freeze": false,
		"reason":       "Stage 15 PG16 recovery complete",
	}, nil)
	if recUnfreeze.Code != http.StatusOK {
		t.Fatalf("expected 200 deadlock-free unfreeze, got %d (%s)", recUnfreeze.Code, recUnfreeze.Body.String())
	}

	// 6. Business write resumes cleanly
	recResumed := doReq(http.MethodPost, "/api/v1/chat/sessions", globalTok, map[string]interface{}{
		"title": "Resumed After Unfreeze",
		"kb_id": "kb-s15-a",
	}, nil)
	if recResumed.Code != http.StatusCreated {
		t.Fatalf("expected 201 after unfreeze, got %d (%s)", recResumed.Code, recResumed.Body.String())
	}

	// 7. Verify same_tx ops_write_freeze_toggled audit rows in audit_event_ledger
	var toggleCnt int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE action = 'ops_write_freeze_toggled' AND delivery_mode = 'same_tx' AND outcome = 'success'`).Scan(&toggleCnt); err != nil {
		t.Fatalf("query same_tx toggle audit: %v", err)
	}
	if toggleCnt != 2 {
		t.Fatalf("expected 2 same_tx ops_write_freeze_toggled audit events (freeze + unfreeze), got %d", toggleCnt)
	}
}
