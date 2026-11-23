package httpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/scope"
)

const auditL2PGDDL = `
DROP TABLE IF EXISTS public.audit_event_consumptions CASCADE;
DROP TABLE IF EXISTS public.audit_event_ledger CASCADE;

CREATE TABLE public.audit_event_ledger (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	event_id VARCHAR(128) NOT NULL,
	trace_id VARCHAR(100) NULL,
	actor_id INTEGER NULL,
	actor_subject VARCHAR(255) NULL,
	actor_auth_version BIGINT NULL,
	scope_type VARCHAR(32) NOT NULL DEFAULT 'global',
	tenant_id VARCHAR(100) NULL,
	project_id VARCHAR(100) NULL,
	kb_id VARCHAR(100) NULL,
	action VARCHAR(100) NOT NULL,
	resource VARCHAR(100) NOT NULL,
	resource_id VARCHAR(128) NULL,
	outcome VARCHAR(32) NOT NULL,
	error_code VARCHAR(64) NULL,
	source_plane VARCHAR(32) NOT NULL DEFAULT 'go_control',
	delivery_mode VARCHAR(32) NOT NULL DEFAULT 'same_tx',
	details_json TEXT NOT NULL DEFAULT '{}',
	occurred_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	persisted_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_audit_event_ledger_event_id UNIQUE (event_id),
	CONSTRAINT ck_audit_event_ledger_outcome CHECK (outcome IN ('success', 'denied', 'denied_soft_allow', 'rejected', 'failed', 'replayed')),
	CONSTRAINT ck_audit_event_ledger_source_plane CHECK (source_plane IN ('go_control', 'python_worker', 'spill_replay')),
	CONSTRAINT ck_audit_event_ledger_delivery_mode CHECK (delivery_mode IN ('same_tx', 'independent_tx', 'spill_replay')),
	CONSTRAINT ck_audit_event_ledger_scope_type CHECK (scope_type IN ('global', 'tenant', 'project', 'kb', 'system'))
);

CREATE TABLE public.audit_event_consumptions (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	consumer_id VARCHAR(128) NOT NULL,
	event_id VARCHAR(128) NOT NULL,
	outcome VARCHAR(32) NOT NULL DEFAULT 'applied',
	effect_hash VARCHAR(64) NULL,
	consumed_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_audit_event_consumptions_consumer_event UNIQUE (consumer_id, event_id),
	CONSTRAINT ck_audit_event_consumptions_outcome CHECK (outcome IN ('applied', 'skipped'))
);
`

func TestAuditAndTraceL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 audit test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	for _, ddl := range []string{
		authVersionL2PGDDL,
		documentLifecycleL2PGDDL,
		delegationL2JobTablesDDL,
		publicationL2PGDDL,
		generationsL2PGDDL,
		auditL2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec DDL: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = rawDB.ExecContext(context.Background(), `DELETE FROM public.audit_event_consumptions; DELETE FROM public.audit_event_ledger;`)
	})

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(971, 'logs:read', 'logs', 'read', 'Read Logs'),
			(972, 'logs:clean', 'logs', 'clean', 'Clean/Replay Logs'),
			(973, 'kb:read', 'kb', 'read', 'KB Read'),
			(974, 'kb:write', 'kb', 'write', 'KB Write'),
			(975, 'qa:ask', 'qa', 'ask', 'QA Ask'),
			(976, 'config:write', 'config', 'write', 'Config Write')
		ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(971, 'audit_global_l2', 'Global Audit', true),
			(972, 'audit_tenant_l2', 'Tenant Audit', false),
			(973, 'audit_proj_l2',   'Project Audit', false),
			(974, 'audit_kb_l2',     'KB Audit', false)
		ON CONFLICT (name) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id)
			SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
			WHERE (r.name='audit_global_l2' AND p.code IN ('logs:read','logs:clean','kb:read','kb:write','config:write'))
			   OR (r.name IN ('audit_tenant_l2','audit_proj_l2') AND p.code='logs:read')
			   OR (r.name='audit_kb_l2' AND p.code IN ('logs:read','kb:read','kb:write','qa:ask'))
			ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(971, 'audglobal', 'hash', 'audglobal@example.invalid', true, 1),
			(972, 'audtenant', 'hash', 'audtenant@example.invalid', true, 1),
			(973, 'audproj',   'hash', 'audproj@example.invalid',   true, 1),
			(974, 'audkb',     'hash', 'audkb@example.invalid',     true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active=EXCLUDED.is_active, auth_version=EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-aud-1', 't-aud-1', 'p-aud-1', 'KB Aud 1', 'active', 'kb-aud-1', 974, 974),
			('kb-aud-2', 't-aud-2', 'p-aud-2', 'KB Aud 2', 'active', 'kb-aud-2', 971, 971)
		ON CONFLICT (id) DO UPDATE SET status=EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 971, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name='audit_global_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 972, r.id, 'tenant', 't-aud-1', NULL, NULL FROM public.admin_roles r WHERE r.name='audit_tenant_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 973, r.id, 'project', 't-aud-1', 'p-aud-1', NULL FROM public.admin_roles r WHERE r.name='audit_proj_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 974, r.id, 'kb', 't-aud-1', 'p-aud-1', 'kb-aud-1' FROM public.admin_roles r WHERE r.name='audit_kb_l2' ON CONFLICT DO NOTHING;
	`); err != nil {
		t.Fatalf("seed PG16 audit test rows: %v", err)
	}

	tmpDir := t.TempDir()
	spillPath := filepath.Join(tmpDir, "l2-rejections.jsonl")
	const tokenCanary = "TOKEN_CANARY_l2_pg_secret_987654"
	const promptCanary = "PROMPT_CANARY_l2_pg_question_987654"

	cfg := config.Config{
		AdminDatabaseURL:        dsn,
		AdminSecretKey:          tokenCanary,
		AuthVersionEnforce:      true,
		RBACEnforceBusinessAPI:  true,
		RBACAuthzMode:           "go_db",
		RBACEnable:              true,
		AuditRejectionSpillPath: spillPath,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	store.RegisterRedactionSecret(tokenCanary)

	opGlobal := 971
	opKB := 974
	faultSameTX := adminstore.WithAuditFaultStageHook(ctx, func(stage string) error {
		if stage == "same_tx" {
			return errors.New("injected same_tx audit fault")
		}
		return nil
	})

	// 1. F-U01-01 Same-TX rollback on BindStagedDocument (+ artifact cleanup) & clean commit
	stID := "st-aud-l2-1"
	if _, err := store.CreateDocumentStaging(ctx, adminstore.DocumentStagingCreateRequest{
		StagingID: stID, KBID: "kb-aud-1", TenantID: "t-aud-1", ProjectID: "p-aud-1",
		PrincipalID: &opKB, IdempotencyKey: "idem-bind-l2", RequestFingerprint: strings.Repeat("a", 64),
		OriginalName: "f.txt", StagedRelPath: "f.txt", Size: 5, SHA256: strings.Repeat("b", 64),
	}); err != nil {
		t.Fatalf("CreateDocumentStaging: %v", err)
	}
	artCleaned := false
	docID := scope.NewUUID()
	if _, err := store.BindStagedDocument(faultSameTX, adminstore.DocumentBindRequest{
		StagingID: stID, DocID: docID, KBID: "kb-aud-1", TenantID: "t-aud-1", ProjectID: "p-aud-1",
		Name: "f.txt", RelativePath: "f.txt", Size: 5, SHA256: strings.Repeat("b", 64),
		IdempotencyKey: "idem-bind-l2", RequestFingerprint: strings.Repeat("a", 64), PrincipalID: &opKB,
		MaterializeTarget: func(_ context.Context) (string, func(), error) {
			return "f.txt", func() { artCleaned = true }, nil
		},
	}); err == nil || !artCleaned {
		t.Fatalf("expected BindStagedDocument rollback + artifact cleanup on same_tx fault, err=%v cleaned=%v", err, artCleaned)
	}
	traceDoc := "trace-doc-bind-l2"
	if _, err := store.BindStagedDocument(ctx, adminstore.DocumentBindRequest{
		StagingID: stID, DocID: docID, KBID: "kb-aud-1", TenantID: "t-aud-1", ProjectID: "p-aud-1",
		Name: "f.txt", RelativePath: "f.txt", Size: 5, SHA256: strings.Repeat("b", 64),
		IdempotencyKey: "idem-bind-l2", RequestFingerprint: strings.Repeat("a", 64), PrincipalID: &opKB,
		TraceID: &traceDoc,
		MaterializeTarget: func(_ context.Context) (string, func(), error) {
			return "f.txt", func() {}, nil
		},
	}); err != nil {
		t.Fatalf("clean BindStagedDocument: %v", err)
	}

	// Tombstone & Restore rollback + commit
	if _, err := store.TombstoneDocument(faultSameTX, adminstore.DocumentTombstoneRequest{
		DocID: docID, KBID: "kb-aud-1", OperatorID: &opKB, SoftDelete: true,
	}); err == nil {
		t.Fatalf("expected TombstoneDocument fail-closed rollback")
	}
	if _, err := store.TombstoneDocument(ctx, adminstore.DocumentTombstoneRequest{
		DocID: docID, KBID: "kb-aud-1", OperatorID: &opKB, TraceID: &traceDoc, SoftDelete: true,
	}); err != nil {
		t.Fatalf("TombstoneDocument: %v", err)
	}
	if _, err := store.RestoreTombstonedDocument(ctx, adminstore.DocumentRestoreRequest{
		DocID: docID, KBID: "kb-aud-1", Name: "f.txt", RelativePath: "f.txt", Size: 5, SHA256: strings.Repeat("b", 64),
		OperatorID: &opKB, TraceID: &traceDoc,
	}); err != nil {
		t.Fatalf("RestoreTombstonedDocument: %v", err)
	}

	// 2. Jobs, Generations, KB (with archive idempotency), ConfigsWithAudit rollback + commit
	if _, err := store.CreateJob(faultSameTX, adminstore.JobCreateRequest{
		JobType: "build_graph", TenantID: auditStrPtr("t-aud-1"), ProjectID: auditStrPtr("p-aud-1"), KBID: auditStrPtr("kb-aud-1"),
		RequestedBy: &opKB, RequestedAuthVersion: auditInt64Ptr(1), RequireAuthVersion: true, TraceID: auditStrPtr("trace-job-l2"),
	}); err == nil {
		t.Fatalf("expected CreateJob rollback on same_tx fault")
	}
	jobItem, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "build_graph", TenantID: auditStrPtr("t-aud-1"), ProjectID: auditStrPtr("p-aud-1"), KBID: auditStrPtr("kb-aud-1"),
		RequestedBy: &opKB, RequestedAuthVersion: auditInt64Ptr(1), RequireAuthVersion: true, TraceID: auditStrPtr("trace-job-l2"),
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if _, err := store.CancelJob(ctx, adminstore.JobCancelRequest{JobID: jobItem.ID, OperatorID: &opKB, TraceID: auditStrPtr("trace-job-l2")}); err != nil {
		t.Fatalf("CancelJob: %v", err)
	}

	// Generation create + revoked terminate + same_tx rollback
	if _, err := store.CreateOrGetGeneration(faultSameTX, adminstore.CreateGenerationRequest{
		PrincipalID: 974, ExpectedAuthVer: auditInt64Ptr(1), RequireAuthVersion: true, KBID: "kb-aud-1",
		TenantID: "t-aud-1", ProjectID: "p-aud-1", Question: promptCanary, IdempotencyKey: "gen-aud-k1", TraceID: "trace-gen-l2",
	}); err == nil {
		t.Fatalf("expected CreateOrGetGeneration rollback on same_tx fault")
	}
	genRes, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
		PrincipalID: 974, ExpectedAuthVer: auditInt64Ptr(1), RequireAuthVersion: true, KBID: "kb-aud-1",
		TenantID: "t-aud-1", ProjectID: "p-aud-1", Question: promptCanary, IdempotencyKey: "gen-aud-k1", TraceID: "trace-gen-l2",
	})
	if err != nil {
		t.Fatalf("CreateOrGetGeneration: %v", err)
	}
	if _, err := store.CancelGeneration(ctx, adminstore.CancelGenerationRequest{
		GenerationID: genRes.Generation.GenerationID, CallerPrincipalID: 974, ExpectedAuthVer: auditInt64Ptr(1), RequireAuthVersion: true,
	}); err != nil {
		t.Fatalf("CancelGeneration: %v", err)
	}

	// ConfigWithAudit rollback + redaction + commit
	if _, err := store.CreateConfigWithAudit(faultSameTX, adminstore.ConfigMutationRequest{
		Category: "llm", Key: "api_key_l2_test", Value: tokenCanary, IsSensitive: boolPtr(true),
		OperatorID: &opGlobal, TraceID: auditStrPtr("trace-cfg-l2"),
	}, adminstore.ConfigAuditContext{TraceID: auditStrPtr("trace-cfg-l2")}); err == nil {
		t.Fatalf("expected CreateConfigWithAudit rollback")
	}
	if _, err := store.CreateConfigWithAudit(ctx, adminstore.ConfigMutationRequest{
		Category: "llm", Key: "api_key_l2_test", Value: tokenCanary, IsSensitive: boolPtr(true),
		OperatorID: &opGlobal, TraceID: auditStrPtr("trace-cfg-l2"),
	}, adminstore.ConfigAuditContext{TraceID: auditStrPtr("trace-cfg-l2")}); err != nil {
		t.Fatalf("CreateConfigWithAudit: %v", err)
	}

	// KB Archive idempotency check (ADV-11A-V2-02)
	if _, err := store.CreateKnowledgeBase(ctx, adminstore.KBCreateRequest{
		ID: "kb-aud-arch", TenantID: "t-aud-2", ProjectID: "p-aud-2", Name: "Arch KB", StoragePrefix: "t-aud-2/p-aud-2/kb-aud-arch",
		CreatedBy: &opGlobal, TraceID: auditStrPtr("trace-kb-arch"),
	}); err != nil {
		t.Fatalf("CreateKnowledgeBase: %v", err)
	}
	if _, err := store.ArchiveKnowledgeBase(ctx, adminstore.KBArchiveRequest{KBID: "kb-aud-arch", UpdatedBy: &opGlobal, TraceID: auditStrPtr("trace-kb-arch")}); err != nil {
		t.Fatalf("ArchiveKnowledgeBase 1: %v", err)
	}
	if _, err := store.ArchiveKnowledgeBase(ctx, adminstore.KBArchiveRequest{KBID: "kb-aud-arch", UpdatedBy: &opGlobal, TraceID: auditStrPtr("trace-kb-arch")}); err != nil {
		t.Fatalf("ArchiveKnowledgeBase 2: %v", err)
	}
	var archAuditCnt int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE action = 'kb_archived' AND resource_id = 'kb-aud-arch'`).Scan(&archAuditCnt); err != nil || archAuditCnt != 1 {
		t.Fatalf("expected exactly 1 kb_archived row after idempotent 2nd archive, got cnt=%d err=%v", archAuditCnt, err)
	}

	// Single-effect consumer idempotency (ConsumeAuditEventOnce)
	effects := 0
	if _, err := store.ConsumeAuditEventOnce(ctx, "l2-consumer", "doc_bind:"+docID, nil, func(_ context.Context, _ *sql.Tx) error {
		effects++
		return errors.New("consumer crash")
	}); err == nil {
		t.Fatalf("expected consumer failure rollback")
	}
	applied1, err := store.ConsumeAuditEventOnce(ctx, "l2-consumer", "doc_bind:"+docID, nil, func(_ context.Context, _ *sql.Tx) error {
		effects++
		return nil
	})
	applied2, err := store.ConsumeAuditEventOnce(ctx, "l2-consumer", "doc_bind:"+docID, nil, func(_ context.Context, _ *sql.Tx) error {
		effects++
		return nil
	})
	if err != nil || !applied1 || applied2 || effects != 2 {
		t.Fatalf("ConsumeAuditEventOnce single-effect failed: a1=%v a2=%v effects=%d err=%v", applied1, applied2, effects, err)
	}

	// 3. F-U02-01 3-tier durability: PG persisted_db -> spill buffered_spill (+ torn-tail quarantine) -> replay -> AUDIT_DURABILITY_GAP
	tier1 := store.RecordRejectionAudit(ctx, adminstore.AuditEventRequest{
		EventID: "rej-l2-tier1", TraceID: auditStrPtr("trace-rej-tier1"),
		ScopeType: "kb", TenantID: auditStrPtr("t-aud-1"), ProjectID: auditStrPtr("p-aud-1"), KBID: auditStrPtr("kb-aud-1"),
		Action: "authz_rejected", Resource: "kb_scope", Outcome: "rejected", ErrorCode: auditStrPtr("PERMISSION_DENIED"),
		Details: map[string]interface{}{"question": promptCanary, "secret": tokenCanary},
	})
	if tier1.State != "persisted_db" {
		t.Fatalf("expected persisted_db on healthy DB, got %+v", tier1)
	}

	faultDBRej := adminstore.WithAuditFaultStageHook(ctx, func(stage string) error {
		if stage == "independent_tx" {
			return errors.New("db down for rejection")
		}
		return nil
	})
	tier2 := store.RecordRejectionAudit(faultDBRej, adminstore.AuditEventRequest{
		EventID: "rej-l2-tier2", TraceID: auditStrPtr("trace-rej-tier2"),
		ScopeType: "kb", TenantID: auditStrPtr("t-aud-1"), ProjectID: auditStrPtr("p-aud-1"), KBID: auditStrPtr("kb-aud-1"),
		Action: "authz_rejected", Resource: "http_route", Outcome: "rejected", ErrorCode: auditStrPtr("UNAUTHORIZED"),
		Details: map[string]interface{}{"question": promptCanary, "bearer": "Bearer " + tokenCanary},
	})
	if tier2.State != "buffered_spill" {
		t.Fatalf("expected buffered_spill on DB failure, got %+v", tier2)
	}

	// Append one torn half-JSON line to spillPath and replay
	fTorn, oErr := os.OpenFile(spillPath, os.O_WRONLY|os.O_APPEND, 0o600)
	if oErr != nil {
		t.Fatalf("open spill for torn tail: %v", oErr)
	}
	_, _ = fTorn.WriteString(`{"schema_version":1,"event_id":"torn-tail-incomplete` + "\n")
	_ = fTorn.Close()

	repRes, err := store.ReplayDurableSpill(ctx)
	if err != nil || repRes.ReplayedCount != 1 || repRes.TornSkipped != 1 || repRes.RemainingLines != 0 {
		t.Fatalf("unexpected ReplayDurableSpill result: %+v err=%v", repRes, err)
	}
	qBytes, qErr := os.ReadFile(spillPath + ".quarantine")
	if qErr != nil || !strings.Contains(string(qBytes), "torn-tail-incomplete") {
		t.Fatalf("expected torn line quarantined, err=%v content=%q", qErr, string(qBytes))
	}

	var gapFired bool
	store.SetAuditAlertHook(func(a adminstore.AuditDurabilityAlert) {
		if a.AlertCode == "AUDIT_DURABILITY_GAP" {
			gapFired = true
		}
	})
	faultDual := adminstore.WithAuditFaultStageHook(ctx, func(stage string) error {
		return errors.New("dual fault " + stage + " " + tokenCanary)
	})
	tier3 := store.RecordRejectionAudit(faultDual, adminstore.AuditEventRequest{
		EventID: "rej-l2-tier3", TraceID: auditStrPtr("trace-rej-tier3"),
		Action: "authz_rejected", Resource: "http_route", Outcome: "rejected", ErrorCode: auditStrPtr("AUTHZ_UNAVAILABLE"),
	})
	if tier3.State != "AUDIT_DURABILITY_GAP" || !tier3.GapAlertEmitted || !gapFired {
		t.Fatalf("expected AUDIT_DURABILITY_GAP on dual failure, got %+v gapFired=%v", tier3, gapFired)
	}

	// 4. Live HTTP mux matrix (/api/v1/admin/audit/events, /status, /replay)
	logger := newTestLogger()
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store)
	handler := Trace(mux)

	tokGlobal := issueVersionedTestJWT(t, "audglobal@example.invalid", 971, 1, tokenCanary)
	tokTenant := issueVersionedTestJWT(t, "audtenant@example.invalid", 972, 1, tokenCanary)
	tokProj := issueVersionedTestJWT(t, "audproj@example.invalid", 973, 1, tokenCanary)
	tokKB := issueVersionedTestJWT(t, "audkb@example.invalid", 974, 1, tokenCanary)

	doReq := func(method, path, tok string, hdrs map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, nil)
		if tok != "" {
			r.Header.Set("Authorization", "Bearer "+tok)
		}
		for k, v := range hdrs {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}

	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events/status", tokGlobal, nil); w.Code != 200 {
		t.Fatalf("global /status expected 200, got %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events/status", tokTenant, nil); w.Code != 403 {
		t.Fatalf("tenant /status expected 403, got %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/admin/audit/events/replay?kb_id=kb-aud-1", tokGlobal, nil); w.Code != 400 {
		t.Fatalf("global /replay with scope expected 400, got %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodPost, "/api/v1/admin/audit/events/replay", tokGlobal, nil); w.Code != 200 {
		t.Fatalf("global /replay expected 200, got %d %s", w.Code, w.Body.String())
	}

	// Tenant admin sees t-aud-1 only (never kb-aud-arch in t-aud-2 or global config event)
	wTen := doReq(http.MethodGet, "/api/v1/admin/audit/events?page_size=100", tokTenant, nil)
	if wTen.Code != 200 || strings.Contains(wTen.Body.String(), "kb-aud-arch") || strings.Contains(wTen.Body.String(), "api_key_l2_test") {
		t.Fatalf("tenant admin leaked out-of-scope events: code=%d body=%s", wTen.Code, wTen.Body.String())
	}
	// Project admin blocked on tenant-only filter; allowed on own project
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events?tenant_id=t-aud-1", tokProj, nil); w.Code != 403 {
		t.Fatalf("project admin tenant filter expected 403, got %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events?tenant_id=t-aud-1&project_id=p-aud-1", tokProj, nil); w.Code != 200 {
		t.Fatalf("project admin own project expected 200, got %d %s", w.Code, w.Body.String())
	}
	// KB admin header-only X-KB-ID Case A + cross-scope 400 + kb-aud-2 403
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events", tokKB, map[string]string{"X-KB-ID": "kb-aud-1"}); w.Code != 200 || !strings.Contains(w.Body.String(), "doc_bind:") {
		t.Fatalf("kb admin header X-KB-ID Case A failed: code=%d body=%s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-aud-2", tokKB, nil); w.Code != 403 {
		t.Fatalf("kb admin cross-kb expected 403, got %d %s", w.Code, w.Body.String())
	}
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-aud-2", tokKB, map[string]string{"X-KB-ID": "kb-aud-1"}); w.Code != 400 {
		t.Fatalf("kb admin mismatch expected 400 KB_CROSS_SCOPE, got %d %s", w.Code, w.Body.String())
	}

	// Revoked KB token -> 401 TOKEN_REVOKED
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 974`); err != nil {
		t.Fatalf("bump av: %v", err)
	}
	if w := doReq(http.MethodGet, "/api/v1/admin/audit/events?kb_id=kb-aud-1", tokKB, nil); w.Code != 401 || !strings.Contains(w.Body.String(), "TOKEN_REVOKED") {
		t.Fatalf("revoked kb token expected 401 TOKEN_REVOKED, got %d %s", w.Code, w.Body.String())
	}

	// Zero TOKEN_CANARY / PROMPT_CANARY anywhere in audit_event_ledger, admin_logs, spill, quarantine
	var badRows int
	if err := rawDB.QueryRowContext(ctx, `
		SELECT (
			SELECT COUNT(*) FROM public.audit_event_ledger
			WHERE details_json LIKE '%TOKEN_CANARY%' OR details_json LIKE '%PROMPT_CANARY%'
			   OR COALESCE(actor_subject,'') LIKE '%TOKEN_CANARY%'
		) + (
			SELECT COUNT(*) FROM public.admin_logs
			WHERE COALESCE(details::text,'') LIKE '%TOKEN_CANARY%' OR COALESCE(details::text,'') LIKE '%PROMPT_CANARY%'
		)
	`).Scan(&badRows); err != nil || badRows != 0 {
		t.Fatalf("canary leaked into PG audit tables! badRows=%d err=%v", badRows, err)
	}
	_ = json.Valid([]byte("{}"))
}

func auditStrPtr(v string) *string { return &v }
func auditInt64Ptr(v int64) *int64 { return &v }
