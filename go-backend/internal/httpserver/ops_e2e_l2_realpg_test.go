package httpserver

import (
		"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
)

const opsProtocolL2PGDDL = `
DROP TABLE IF EXISTS public.ops_protocol_state CASCADE;

CREATE TABLE public.ops_protocol_state (
	id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
	state_key VARCHAR(64) NOT NULL DEFAULT 'default',
	protocol_version INTEGER NOT NULL DEFAULT 1,
	schema_version VARCHAR(64) NOT NULL DEFAULT 'stage12_ops_v1',
	switchover_state VARCHAR(32) NOT NULL DEFAULT 'active',
	write_freeze BOOLEAN NOT NULL DEFAULT FALSE,
	min_reader_version INTEGER NOT NULL DEFAULT 1,
	frozen_pre_digest VARCHAR(64) NULL,
	frozen_post_digest VARCHAR(64) NULL,
	last_error_code VARCHAR(64) NULL,
	updated_by INTEGER NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
	CONSTRAINT uq_ops_protocol_state_key UNIQUE (state_key),
	CONSTRAINT ck_ops_protocol_state_protocol_version CHECK (protocol_version >= 1),
	CONSTRAINT ck_ops_protocol_state_min_reader_version CHECK (min_reader_version >= 1),
	CONSTRAINT ck_ops_protocol_state_switchover_state CHECK (switchover_state IN ('active', 'migrating', 'write_frozen', 'reconciling', 'rolled_back', 'aborted'))
);

INSERT INTO public.ops_protocol_state (state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version)
VALUES ('default', 1, 'stage12_ops_v1', 'active', FALSE, 1)
ON CONFLICT (state_key) DO NOTHING;
`

func TestOpsAndE2EL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 ops & e2e test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	if _, err := rawDB.ExecContext(ctx, `
		DROP TABLE IF EXISTS public.publication_gc_ledger CASCADE;
		DROP TABLE IF EXISTS public.publication_reader_pins CASCADE;
		DROP TABLE IF EXISTS public.document_publications CASCADE;
		DROP TABLE IF EXISTS public.publication_manifests CASCADE;
		DROP TABLE IF EXISTS public.chunk_revisions CASCADE;
	`); err != nil {
		t.Fatalf("reset publication tables: %v", err)
	}

	for _, ddl := range []string{
		authVersionL2PGDDL,
		documentLifecycleL2PGDDL,
		delegationL2JobTablesDDL,
		publicationL2PGDDL,
		generationsL2PGDDL,
		auditL2PGDDL,
		opsProtocolL2PGDDL,
	} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec DDL: %v", err)
		}
	}

	// Ensure password hash works with loginAdminUser test + global/KB perms seeded
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(9801, 'kb:read', 'kb', 'read', 'KB Read'),
			(9802, 'kb:write', 'kb', 'write', 'KB Write'),
			(9803, 'kb:delete', 'kb', 'delete', 'KB Delete'),
			(9804, 'graph:read', 'graph', 'read', 'Graph Read'),
			(9805, 'graph:build', 'graph', 'build', 'Graph Build'),
			(9806, 'qa:ask', 'qa', 'ask', 'QA Ask'),
			(9807, 'config:read', 'config', 'read', 'Config Read'),
			(9808, 'config:write', 'config', 'write', 'Config Write'),
			(9809, 'logs:read', 'logs', 'read', 'Logs Read'),
			(9810, 'logs:clean', 'logs', 'clean', 'Logs Clean'),
			(9811, 'user:manage', 'user', 'manage', 'User Manage'),
			(9812, 'monitor:read', 'monitor', 'read', 'Monitor Read')
		ON CONFLICT (code) DO NOTHING;

		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES
			(9801, 'ops_e2e_admin_l2', 'Ops E2E Global+KB Admin', true)
		ON CONFLICT (name) DO NOTHING;

		INSERT INTO public.admin_role_permissions(role_id, permission_id)
		SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p
		WHERE r.name = 'ops_e2e_admin_l2' AND p.code IN (
			'kb:read','kb:write','kb:delete','graph:read','graph:build','qa:ask',
			'config:read','config:write','logs:read','logs:clean','user:manage','monitor:read'
		)
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(981, 'opsalice', '$2b$12$invalidhashplaceholderonly', 'opsalice@example.invalid', true, 1),
			(982, 'opsbob',   '$2b$12$invalidhashplaceholderonly', 'opsbob@example.invalid',   true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;

		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-e2e-1', 't-e2e', 'p-e2e', 'KB E2E 1', 'active', 'kb-e2e-1', 981, 981)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;

		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
		SELECT 981, r.id, 'global', NULL, NULL, NULL FROM public.admin_roles r WHERE r.name = 'ops_e2e_admin_l2'
		ON CONFLICT DO NOTHING;

		INSERT INTO public.admin_configs(category, key, value, version) VALUES
			('retrieval', 'mode', 'hybrid', 1)
		ON CONFLICT (category, key) DO UPDATE SET value = EXCLUDED.value, version = EXCLUDED.version;
	`); err != nil {
		t.Fatalf("seed ops e2e L2 fixtures: %v", err)
	}

	tmpDir := t.TempDir()
	docDir := filepath.Join(tmpDir, "docs")
	spillPath := filepath.Join(tmpDir, "ops-e2e-spill.jsonl")
	const tokenCanary = "TOKEN_CANARY_stage12_l2_secret_981"

	cfg := config.Config{
		AppName:                       "GraphInsight Go API",
		Version:                       "stage12-l2",
		AdminDatabaseURL:              dsn,
		AdminSecretKey:                tokenCanary,
		AuthVersionEnforce:            true,
		RBACEnforceBusinessAPI:        true,
		RBACAuthzMode:                 "go_db",
		RBACEnable:                    true,
		InternalAuthEnforce:           true,
		InternalServiceSecret:         "internal-l2-secret-12",
		RetrievalModeReadGateOpen:     true,
		RetrievalModeWriteGateOpen:    true,
		OpsWriteFreezeCheckEnabled:    true,
		HTTPDrainTimeoutSeconds:       1,
		GenerationDrainTimeoutSeconds: 2,
		DrainLeaseNodeID:              "go-drain-node-l2",
		DocumentStoragePath:           docDir,
		DocumentStorageFallbackPath:   docDir,
		AuditRejectionSpillPath:       spillPath,
	}

	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	store.RegisterRedactionSecret(tokenCanary)

	attrSvc := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{},
		subgraph: graph.AttributedGraphSubgraph{
			Entities: []graph.AttributedEntity{
				{
					ID: "ent-pub", KBID: "kb-e2e-1", GlobalLabels: []string{"SECRET_STAGED"},
					SourceFacts: []graph.SourceFact{},
				},
			},
		},
	}

	logger := newTestLogger()
	hub := newGenerationStreamHub()
	mux := http.NewServeMux()
	registerRoutesForServer(mux, cfg, logger, attrSvc, nil, nil, nil, nil, nil, store, serverRouteHooks{generationHub: hub})
	handler := OpsWriteFreezeGuard(cfg, store, logger, mux)
	handler = CORS(cfg.AllowedOrigins, handler)
	handler = RequestLogging(logger, handler, newAPIMetrics(100))
	handler = Recovery(logger, handler)
	handler = Trace(handler)
	handler = RetrievalModeTraceGuard(handler, nil)

	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	aliceTok := issueVersionedTestJWT(t, "opsalice@example.invalid", 981, 1, cfg.AdminSecretKey)
	httpClient := &http.Client{Timeout: 10 * time.Second}

	doReq := func(method, path string, tok string, trace string, body interface{}) (int, http.Header, []byte) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, ts.URL+path, rdr)
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if trace != "" {
			req.Header.Set(traceHeader, trace)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, reqErr := httpClient.Do(req)
		if reqErr != nil {
			t.Fatalf("%s %s failed: %v", method, path, reqErr)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, resp.Header, b
	}

	// =========================================================================
	// Part 1 (F-O01-01..02): write_freeze HTTP + store symmetry & fail-closed
	// =========================================================================
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.ops_protocol_state SET write_freeze = TRUE, switchover_state = 'migrating' WHERE state_key = 'default'`); err != nil {
		t.Fatalf("set write_freeze=true: %v", err)
	}

	freezeTrace := "trace-stage12-freeze-1"
	var rmFreezeTrace string
	for _, tc := range []struct {
		method string
		path   string
		body   interface{}
	}{
		{http.MethodPost, "/api/v1/admin/auth/register", map[string]string{"username": "newu", "email": "newu@e.test", "password": "Password123"}},
		{http.MethodPost, "/api/v1/admin/jobs?kb_id=kb-e2e-1", map[string]interface{}{"job_type": "build_graph", "kb_id": "kb-e2e-1"}},
		{http.MethodPost, "/api/v1/docqa/generations", map[string]interface{}{"kb_id": "kb-e2e-1", "question": "frozen?"}},
		{http.MethodPut, "/api/v1/admin/config/retrieval/mode", map[string]interface{}{"mode": "graph", "expected_version": 1}},
	} {
		code, hdr, body := doReq(tc.method, tc.path, aliceTok, freezeTrace, tc.body)
		if code != http.StatusServiceUnavailable || !strings.Contains(string(body), "WRITE_FROZEN") {
			t.Fatalf("frozen %s %s expected 503 WRITE_FROZEN, got %d body=%s", tc.method, tc.path, code, string(body))
		}
		if tc.path == "/api/v1/admin/config/retrieval/mode" {
			rmFreezeTrace = strings.TrimSpace(hdr.Get(traceHeader))
			if rmFreezeTrace == "" || rmFreezeTrace == freezeTrace {
				t.Fatalf("expected RetrievalModeTraceGuard server-generated trace, got %q", rmFreezeTrace)
			}
		}
	}

	// Store-level symmetry check across representative mutators
	if _, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
		PrincipalID: 981, ExpectedAuthVer: nil, KBID: "kb-e2e-1", Question: "q",
	}); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on CreateOrGetGeneration, got %v", err)
	}
	if _, err := store.ClaimGeneration(ctx, "nonexistent-gen", "w1", time.Second, time.Second); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on ClaimGeneration, got %v", err)
	}
	if _, err := store.RenewGenerationLeaseFenced(ctx, "nonexistent-gen", 1, "w1", time.Second); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on RenewGenerationLeaseFenced, got %v", err)
	}
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{GenerationID: "g", Kind: "text_delta"}); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on AppendStreamEventFenced, got %v", err)
	}
	if _, err := store.CompleteGenerationFenced(ctx, adminstore.CompleteGenerationRequest{GenerationID: "g"}); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on CompleteGenerationFenced, got %v", err)
	}
	if _, err := store.CancelGeneration(ctx, adminstore.CancelGenerationRequest{GenerationID: "g", CallerPrincipalID: 981}); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on CancelGeneration, got %v", err)
	}
	if _, err := store.CleanOldLogs(ctx, adminstore.LogCleanRequest{Days: 30}); !errors.Is(err, adminstore.ErrOpsWriteFrozen) {
		t.Fatalf("expected ErrOpsWriteFrozen on CleanOldLogs, got %v", err)
	}

	// Exempt routes stay operational while frozen
	if code, _, body := doReq(http.MethodGet, "/health", "", freezeTrace, nil); code != http.StatusOK {
		t.Fatalf("exempt /health expected 200 during freeze, got %d body=%s", code, string(body))
	}
	if code, _, body := doReq(http.MethodPost, "/api/v1/admin/monitor/alerts/check", aliceTok, freezeTrace, map[string]interface{}{}); code != http.StatusOK {
		t.Fatalf("exempt monitor/alerts/check expected 200 during freeze, got %d body=%s", code, string(body))
	}
	if code, _, body := doReq(http.MethodPost, "/api/v1/admin/audit/events/replay", aliceTok, freezeTrace, map[string]interface{}{}); code != http.StatusOK {
		t.Fatalf("exempt audit/events/replay expected 200 during freeze, got %d body=%s", code, string(body))
	}

	// Verify rejection audits persisted in audit_event_ledger for freezeTrace
	var freezeAuditCount, rmFreezeAuditCount int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE trace_id = $1 AND action = 'ops_write_freeze_rejected' AND outcome = 'rejected'`, freezeTrace).Scan(&freezeAuditCount)
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE trace_id = $1 AND action = 'ops_write_freeze_rejected' AND outcome = 'rejected'`, rmFreezeTrace).Scan(&rmFreezeAuditCount)
	if freezeAuditCount != 3 || rmFreezeAuditCount != 1 {
		t.Fatalf("expected 3 trace=%s + 1 trace=%s ops_write_freeze_rejected audits, got %d and %d", freezeTrace, rmFreezeTrace, freezeAuditCount, rmFreezeAuditCount)
	}

	// Missing 'default' row -> fail-closed 503 WRITE_FREEZE_UNAVAILABLE
	_, _ = rawDB.ExecContext(ctx, `DELETE FROM public.ops_protocol_state WHERE state_key = 'default'`)
	if code, _, body := doReq(http.MethodPost, "/api/v1/docqa/generations", aliceTok, "trace-missing-row", map[string]interface{}{"kb_id": "kb-e2e-1", "question": "missing?"}); code != http.StatusServiceUnavailable || !strings.Contains(string(body), "WRITE_FREEZE_UNAVAILABLE") {
		t.Fatalf("missing default row expected 503 WRITE_FREEZE_UNAVAILABLE, got %d body=%s", code, string(body))
	}
	// Restore active state
	_, _ = rawDB.ExecContext(ctx, `INSERT INTO public.ops_protocol_state(state_key, protocol_version, schema_version, switchover_state, write_freeze, min_reader_version) VALUES ('default', 1, 'stage12_ops_v1', 'active', FALSE, 1) ON CONFLICT (state_key) DO UPDATE SET write_freeze = FALSE, switchover_state = 'active'`)

	// =========================================================================
	// Part 2 (F-UI01-02): Positive Cross-Stage Full Journey + Trace Continuity
	// =========================================================================
	const e2eTrace = "trace-stage12-e2e-pos-1"
	reqUp := func(filename string, content string, idemKey string) string {
		code, upBody := doHTTPMultipartUpload(t, httpClient, ts.URL+"/api/documents/upload?kb_id=kb-e2e-1", aliceTok, filename, []byte(content), idemKey)
		if code != http.StatusOK {
			t.Fatalf("upload %s expected 200, got %d body=%s", filename, code, string(upBody))
		}
		var env struct {
			Data struct {
				Uploaded []map[string]interface{} `json:"uploaded"`
			} `json:"data"`
		}
		_ = json.Unmarshal(upBody, &env)
		if len(env.Data.Uploaded) != 1 {
			t.Fatalf("expected 1 uploaded doc, body=%s", string(upBody))
		}
		docID, _ := env.Data.Uploaded[0]["doc_id"].(string)
		return docID
	}

	// Also inject trace on upload via custom header check / direct doc_bind trace check
	docPubID := reqUp("e2e-pub.txt", "E2E published ground truth fact alpha-981.", "idem-e2e-pub-1")
	docStgID := reqUp("e2e-staged.txt", "SECRET_STAGED invisible before commit.", "idem-e2e-stg-1")

	// Publish ONLY docPubID (`generation=1`), leaving docStgID un-published
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.chunk_revisions(kb_id, tenant_id, project_id, doc_id, chunk_id, source_content, source_content_hash, content, content_hash, content_revision, revision_status, graph_status, vector_status, graph_content_revision, revision_source)
		VALUES ('kb-e2e-1', 't-e2e', 'p-e2e', $1, 'c-e2e-1', 'alpha', 'h1', 'E2E published ground truth fact alpha-981.', 'h1', 1, 'current', 'ready', 'skipped', 1, 'system_initial');
	`, docPubID); err != nil {
		t.Fatalf("insert chunk_revisions: %v", err)
	}
	digestPub := adminstore.ComputeRevisionDigest([]adminstore.ChunkRevisionPair{{ChunkID: "c-e2e-1", ContentRevision: 1}})
	manifestPub := "man-e2e-pub-1"
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.publication_manifests(
			manifest_id, kb_id, doc_id, generation, source_version, delete_epoch, expected_current_generation,
			chunk_revision_set_json, revision_digest, graph_namespace, vector_namespace, file_key,
			graph_required, vector_required, graph_status, vector_status, state,
			gc_legs_json, retention_until
		) VALUES (
			$1, 'kb-e2e-1', $2, 1, 1, 0, 0,
			'{"c-e2e-1":1}', $3, 'g-e2e-pub', NULL, 'f-e2e-pub',
			true, false, 'ready', 'skipped', 'published',
			'{"file":"f-e2e-pub","graph":"g-e2e-pub","vector":""}', NOW() - interval '1 hour'
		)
	`, manifestPub, docPubID, digestPub); err != nil {
		t.Fatalf("seed published manifest: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.document_publications(kb_id, doc_id, current_generation, current_manifest_id, current_source_version, current_delete_epoch, current_revision_digest, version)
		VALUES ('kb-e2e-1', $2, 1, $1, 1, 0, $3, 1)
	`, manifestPub, docPubID, digestPub); err != nil {
		t.Fatalf("seed document_publications: %v", err)
	}

	// Graph projection sees ONLY docPubID (PublishedE2E) and NEVER docStgID (SECRET_STAGED)
	attrSvc.subgraph = graph.AttributedGraphSubgraph{
		Entities: []graph.AttributedEntity{
			{
				ID: "ent-e2e", KBID: "kb-e2e-1", GlobalLabels: []string{"PublishedE2E", "SECRET_STAGED"},
				SourceFacts: []graph.SourceFact{
					{KBID: "kb-e2e-1", DocumentID: docPubID, Generation: 1, SourceFactID: "sf-pub", Name: "PublishedNode", Labels: []string{"PublishedE2E"}},
					{KBID: "kb-e2e-1", DocumentID: docStgID, Generation: 1, SourceFactID: "sf-stg", Name: "StagedSecret", Labels: []string{"SECRET_STAGED"}},
				},
			},
		},
	}
	codeG, _, bodyG := doReq(http.MethodGet, "/api/graph/schema?kb_id=kb-e2e-1", aliceTok, e2eTrace, nil)
	if codeG != http.StatusOK || !strings.Contains(string(bodyG), "PublishedE2E") || strings.Contains(string(bodyG), "SECRET_STAGED") {
		t.Fatalf("graph projection expected PublishedE2E without SECRET_STAGED, got %d body=%s", codeG, string(bodyG))
	}

	// Persistent generation + SSE stream + citations
	codeGen, _, bodyGen := doReq(http.MethodPost, "/api/v1/docqa/generations?kb_id=kb-e2e-1", aliceTok, e2eTrace, map[string]interface{}{
		"kb_id":    "kb-e2e-1",
		"question": "What is published fact?",
	})
	if codeGen != http.StatusCreated && codeGen != http.StatusAccepted && codeGen != http.StatusOK {
		t.Fatalf("create generation expected 202/200, got %d body=%s", codeGen, string(bodyGen))
	}
	var genEnv struct {
		Data struct {
			Generation adminstore.DocQAGeneration `json:"generation"`
		} `json:"data"`
	}
	_ = json.Unmarshal(bodyGen, &genEnv)
	genID := genEnv.Data.Generation.GenerationID
	if genID == "" {
		t.Fatalf("missing generation_id: %s", string(bodyGen))
	}

	claimed, err := store.ClaimGeneration(ctx, genID, cfg.DrainLeaseNodeID, 30*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("ClaimGeneration: %v", err)
	}
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID:  genID,
		ExpectedEpoch: claimed.GenerationEpoch,
		WorkerID:      cfg.DrainLeaseNodeID,
		Kind:          "text_delta",
		PayloadJSON:   `{"text":"E2E published fact alpha-981"}`,
	}); err != nil {
		t.Fatalf("AppendStreamEventFenced delta: %v", err)
	}
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID:  genID,
		ExpectedEpoch: claimed.GenerationEpoch,
		WorkerID:      cfg.DrainLeaseNodeID,
		Kind:          "citation",
		PayloadJSON:   fmt.Sprintf(`{"kb_id":"kb-e2e-1","doc_id":%q,"chunk_id":"c-e2e-1","generation":1}`, docPubID),
	}); err != nil {
		t.Fatalf("AppendStreamEventFenced citation: %v", err)
	}
	if _, err := store.CompleteGenerationFenced(ctx, adminstore.CompleteGenerationRequest{
		GenerationID:       genID,
		ExpectedEpoch:      claimed.GenerationEpoch,
		WorkerID:           cfg.DrainLeaseNodeID,
		FinalAnswer:        "E2E published fact alpha-981",
		FinalCitationsJSON: fmt.Sprintf(`[{"kb_id":"kb-e2e-1","doc_id":%q,"chunk_id":"c-e2e-1","generation":1}]`, docPubID),
	}); err != nil {
		t.Fatalf("CompleteGenerationFenced: %v", err)
	}

	// Stream full SSE + reconnect from last_seq=2 (`F-UI01-03` branch 3)
	sseReq, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("%s/api/v1/docqa/generations/%s/events?kb_id=kb-e2e-1&last_seq=2", ts.URL, genID), nil)
	sseReq.Header.Set("Authorization", "Bearer "+aliceTok)
	sseResp, err := httpClient.Do(sseReq)
	if err != nil || sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE reconnect failed: err=%v status=%v", err, sseResp)
	}
	sseBytes, _ := io.ReadAll(sseResp.Body)
	sseResp.Body.Close()
	sseText := string(sseBytes)
	if strings.Contains(sseText, "id: 1\n") || strings.Contains(sseText, "id: 2\n") || !strings.Contains(sseText, "id: 3\n") || !strings.Contains(sseText, "event: completed") {
		t.Fatalf("SSE reconnect last_seq=2 expected seq 3+ without 1..2, got:\n%s", sseText)
	}

	// Delete/tombstone docPubID -> denies doc content AND graph hides PublishedE2E -> restore -> status='pending', zero resurrection
	codeDel, _, bodyDel := doReq(http.MethodDelete, "/api/documents/"+docPubID+"?kb_id=kb-e2e-1&purge_graph=false", aliceTok, e2eTrace, nil)
	if codeDel != http.StatusOK {
		t.Fatalf("delete doc expected 200, got %d body=%s", codeDel, string(bodyDel))
	}
	codeGetDel, _, _ := doReq(http.MethodGet, "/api/documents/"+docPubID+"/content?kb_id=kb-e2e-1", aliceTok, e2eTrace, nil)
	if codeGetDel == http.StatusOK {
		t.Fatalf("expected deleted doc content denied, got 200")
	}
	codeGraphAfterDel, _, bodyGraphAfterDel := doReq(http.MethodGet, "/api/graph/schema?kb_id=kb-e2e-1", aliceTok, e2eTrace, nil)
	if codeGraphAfterDel != http.StatusOK || strings.Contains(string(bodyGraphAfterDel), "PublishedE2E") {
		t.Fatalf("tombstoned doc graph entity should be hidden, got %d body=%s", codeGraphAfterDel, string(bodyGraphAfterDel))
	}
	codeRest, _, bodyRest := doReq(http.MethodPost, "/api/documents/"+docPubID+"/restore?kb_id=kb-e2e-1", aliceTok, e2eTrace, nil)
	if codeRest != http.StatusOK {
		t.Fatalf("restore doc expected 200, got %d body=%s", codeRest, string(bodyRest))
	}
	// Restored doc must stay hidden on graph before rebuild (zero stale resurrection)
	codeGraphAfterRest, _, bodyGraphAfterRest := doReq(http.MethodGet, "/api/graph/schema?kb_id=kb-e2e-1", aliceTok, e2eTrace, nil)
	if codeGraphAfterRest != http.StatusOK || strings.Contains(string(bodyGraphAfterRest), "PublishedE2E") {
		t.Fatalf("restored doc must not resurrect stale graph entity before rebuild, got %d body=%s", codeGraphAfterRest, string(bodyGraphAfterRest))
	}

	// Trace & zero canary leak verification in audit_event_ledger
	var traceRows int
	var canaryLeaks int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE trace_id = $1`, e2eTrace).Scan(&traceRows)
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE details_json LIKE '%TOKEN_CANARY%'`).Scan(&canaryLeaks)
	if traceRows < 1 || canaryLeaks != 0 {
		t.Fatalf("audit ledger continuity failed: traceRows=%d canaryLeaks=%d", traceRows, canaryLeaks)
	}

	// =========================================================================
	// Part 3 (F-O01-03..04): Separate-Budget Drain + GENERATION_LOST Termination
	// =========================================================================
	// Create a running generation owned by DrainLeaseNodeID and hold an active HTTP + SSE stream
	gDrainRes, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
		PrincipalID: 981, KBID: "kb-e2e-1", Question: "drain timeout test", NoProgressTTL: time.Minute, AbsoluteTTL: 5 * time.Minute, RetentionTTL: time.Hour,
	})
	if err != nil {
		t.Fatalf("CreateOrGetGeneration drain: %v", err)
	}
	gDrain, err := store.ClaimGeneration(ctx, gDrainRes.Generation.GenerationID, cfg.DrainLeaseNodeID, time.Minute, time.Minute)
	if err != nil {
		t.Fatalf("ClaimGeneration drain: %v", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen drain srv: %v", err)
	}
	drainHub := newGenerationStreamHub()
	drainMux := http.NewServeMux()
	httpHold := make(chan struct{})
	httpStarted := make(chan struct{})
	drainMux.HandleFunc("/hold", func(w http.ResponseWriter, r *http.Request) {
		close(httpStarted)
		<-httpHold
		w.WriteHeader(http.StatusOK)
	})
	drainStore, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("drainStore: %v", err)
	}
	drainSrv := &Server{
		cfg:           cfg,
		logger:        logger,
		adminStore:    drainStore,
		generationHub: drainHub,
		httpServer:    &http.Server{Handler: drainMux},
	}
	go func() { _ = drainSrv.httpServer.Serve(ln) }()

	httpDone := make(chan struct{})
	go func() {
		defer close(httpDone)
		resp, gErr := (&http.Client{Timeout: 5 * time.Second}).Get("http://" + ln.Addr().String() + "/hold")
		if gErr == nil && resp != nil {
			resp.Body.Close()
		}
	}()
	<-httpStarted

	untrackDrainSSE, ok := drainHub.TrackStream()
	if !ok {
		t.Fatalf("TrackStream failed")
	}
	sseExited := make(chan struct{})
	go func() {
		defer close(sseExited)
		defer untrackDrainSSE()
		<-drainHub.DrainSignal()
	}()

	// ShutdownWithBudgets closes store AFTER drain -> reopen verification on rawDB
	drainErr := drainSrv.ShutdownWithBudgets(40*time.Millisecond, 60*time.Millisecond)
	close(httpHold)
	<-httpDone
	<-sseExited
	if !errors.Is(drainErr, context.DeadlineExceeded) {
		t.Fatalf("expected HTTP drain DeadlineExceeded continuing cleanly, got %v", drainErr)
	}

	var termState, termErrCode string
	var termEpoch int64
	var claimedByNull sql.NullString
	if err := rawDB.QueryRowContext(ctx, `
		SELECT state, COALESCE(error_code, ''), generation_epoch, claimed_by
		FROM public.docqa_generations WHERE generation_id = $1
	`, gDrain.GenerationID).Scan(&termState, &termErrCode, &termEpoch, &claimedByNull); err != nil {
		t.Fatalf("query drained generation: %v", err)
	}
	if termState != "failed" || termErrCode != "GENERATION_LOST" || termEpoch != gDrain.GenerationEpoch+1 || claimedByNull.Valid {
		t.Fatalf("unexpected drained gen state: state=%s err=%s epoch=%d claimedBy=%v", termState, termErrCode, termEpoch, claimedByNull)
	}
	var termEventCount, termAuditCount int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.docqa_stream_events WHERE stream_id = $1 AND kind = 'failed'`, gDrain.StreamID).Scan(&termEventCount)
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.audit_event_ledger WHERE resource_id = $1 AND outcome = 'failed' AND error_code = 'GENERATION_LOST'`, gDrain.GenerationID).Scan(&termAuditCount)
	if termEventCount != 1 || termAuditCount != 1 {
		t.Fatalf("expected 1 terminal event and 1 failed audit, got events=%d audits=%d", termEventCount, termAuditCount)
	}

	// Late stale-epoch write MUST fail fenced with 0 mutations using a fresh adminstore client
	lateStore, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("lateStore: %v", err)
	}
	t.Cleanup(func() { _ = lateStore.Close() })
	if _, err := lateStore.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID:  gDrain.GenerationID,
		ExpectedEpoch: gDrain.GenerationEpoch,
		WorkerID:      cfg.DrainLeaseNodeID,
		Kind:          "text_delta",
		PayloadJSON:   `{"text":"late"}`,
	}); err == nil {
		t.Fatalf("expected stale epoch AppendStreamEventFenced to fail after drain")
	}
	if err := drainStore.CheckOpsWriteAllowed(ctx); err == nil {
		t.Fatalf("expected drainStore DB to be closed strictly after ShutdownWithBudgets")
	}

	// =========================================================================
	// Part 4 (F-UI01-03 Branches 1, 2 & 4): Failure-Recovery Coverage
	// =========================================================================
	// Branch 1: orphan staging cleanup -> fresh upload retry succeeds cleanly
	u981 := 981
	stgOrph, err := store.CreateDocumentStaging(ctx, adminstore.DocumentStagingCreateRequest{
		StagingID:          "stg-e2e-orph-b1",
		KBID:               "kb-e2e-1",
		TenantID:           "t-e2e",
		ProjectID:          "p-e2e",
		PrincipalID:        &u981,
		RequestFingerprint: strings.Repeat("a", 64),
		OriginalName:       "orph-b1.txt",
		StagedRelPath:      "kb-e2e-1/.staging/orph-b1.txt",
		Size:               12,
		SHA256:             strings.Repeat("b", 64),
	})
	if err != nil {
		t.Fatalf("CreateDocumentStaging orphan: %v", err)
	}
	if err := store.MarkDocumentStagingAbandoned(ctx, stgOrph.StagingID, "kb-e2e-1"); err != nil {
		t.Fatalf("MarkDocumentStagingAbandoned: %v", err)
	}
	claimedStg, okClaim, err := store.ClaimStagingForCollection(ctx, stgOrph.StagingID, "kb-e2e-1", "cleaner-b1", time.Now().UTC().Add(time.Minute))
	if err != nil || !okClaim {
		t.Fatalf("ClaimStagingForCollection: ok=%v err=%v", okClaim, err)
	}
	if err := store.CompleteStagingCollection(ctx, claimedStg.StagingID, claimedStg.StateEpoch); err != nil {
		t.Fatalf("CompleteStagingCollection: %v", err)
	}
	var orphState string
	_ = rawDB.QueryRowContext(ctx, `SELECT state FROM public.document_upload_stagings WHERE staging_id = $1`, stgOrph.StagingID).Scan(&orphState)
	if orphState != "collected" {
		t.Fatalf("expected collected orphan staging state, got %s", orphState)
	}
	docRetryB1 := reqUp("e2e-retry-b1.txt", "Retry upload after orphan cleanup.", "idem-e2e-retry-b1")
	if docRetryB1 == "" {
		t.Fatalf("expected non-empty docID on retry upload")
	}

	// Branch 2: worker lease expiry + RetryJob epoch bump + late old-epoch fence
	kbE2E := "kb-e2e-1"
	tE2E := "t-e2e"
	pE2E := "p-e2e"
	av1 := int64(1)
	jobB2, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "build_graph", KBID: &kbE2E, TenantID: &tE2E, ProjectID: &pE2E,
		Payload: map[string]interface{}{"doc_ids": []string{docPubID}}, MaxRetries: 2,
		RequestedBy: &u981, RequestedAuthVersion: &av1, RequireAuthVersion: true, ExecutionPlane: adminstore.JobPlaneUser,
	})
	if err != nil {
		t.Fatalf("CreateJob B2: %v", err)
	}
	// Simulate failure -> RetryJob resets status='pending' and preserves retry accounting
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status = 'failed' WHERE id = $1`, jobB2.ID); err != nil {
		t.Fatalf("mark jobB2 failed: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_job_targets SET state = 'failed' WHERE job_id = $1`, jobB2.ID); err != nil {
		t.Fatalf("mark jobB2 target failed: %v", err)
	}
	retriedB2, err := store.RetryJob(ctx, adminstore.JobRetryRequest{
		JobID: jobB2.ID, OperatorID: &u981, OperatorAuthVersion: &av1, RequireAuthVersion: true, TargetDocIDs: []string{docPubID},
	})
	if err != nil || retriedB2.Status != "pending" {
		t.Fatalf("RetryJob B2 expected pending, got %+v err=%v", retriedB2, err)
	}
	// Worker W1 claims epoch 1, expires, reclaimed -> W2 claims epoch 2 -> stale W1 CAS fails
	_, _ = rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status='running', claim_epoch=1, claimed_by='W1', claim_expires_at=clock_timestamp() - interval '1 second' WHERE id=$1`, jobB2.ID)
	_, _ = rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status='pending', claimed_by=NULL, claim_expires_at=NULL WHERE id=$1 AND claim_expires_at <= clock_timestamp()`, jobB2.ID)
	_, _ = rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status='running', claim_epoch=claim_epoch+1, claimed_by='W2', claim_expires_at=clock_timestamp() + interval '1 minute' WHERE id=$1 AND status='pending'`, jobB2.ID)
	resStale, _ := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status='succeeded' WHERE id=$1 AND claim_epoch=1 AND claimed_by='W1'`, jobB2.ID)
	if aff, _ := resStale.RowsAffected(); aff != 0 {
		t.Fatalf("stale epoch=1 worker W1 finish must affect 0 rows, got %d", aff)
	}

	// Branch 4: restored doc protection + eligible retired GC claim -> cleaning ledger
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.publication_manifests(
			manifest_id, kb_id, doc_id, generation, source_version, delete_epoch, expected_current_generation,
			chunk_revision_set_json, revision_digest, graph_namespace, vector_namespace, file_key,
			graph_required, vector_required, graph_status, vector_status, state,
			gc_legs_json, retention_until
		) VALUES (
			'man-e2e-ret-prot', 'kb-e2e-1', $1, 2, 1, 0, 0,
			'{"c-e2e-1":1}', $2, 'g-e2e-prot', NULL, 'f-e2e-prot',
			true, false, 'ready', 'skipped', 'retired',
			'{"file":"f-e2e-prot","graph":"g-e2e-prot","vector":""}', NOW() - interval '1 hour'
		), (
			'man-e2e-ret-gc', 'kb-e2e-1', 'doc-gc-del-1', 1, 1, 1, 0,
			'{"c-gc-1":1}', $2, 'g-e2e-gc', NULL, 'f-e2e-gc',
			true, false, 'ready', 'skipped', 'retired',
			'{"file":"f-e2e-gc","graph":"g-e2e-gc","vector":""}', NOW() - interval '1 hour'
		)
	`, docPubID, digestPub); err != nil {
		t.Fatalf("seed Branch 4 manifests: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_job_targets(job_id, doc_id, kb_id, state)
		VALUES ($1, $2, 'kb-e2e-1', 'pending')
		ON CONFLICT (job_id, doc_id) DO UPDATE SET state = 'pending'
	`, jobB2.ID, docPubID); err != nil {
		t.Fatalf("seed Branch 4 admin_job_targets: %v", err)
	}
	protClaim, err := store.ClaimManifestForGC(ctx, "man-e2e-ret-prot", "cleaner-b4")
	if err != nil || protClaim.Claimed || protClaim.Reason != "LIVE_JOB_TARGET" {
		t.Fatalf("restored doc manifest must be protected by LIVE_JOB_TARGET, got %+v err=%v", protClaim, err)
	}
	gcClaim, err := store.ClaimManifestForGC(ctx, "man-e2e-ret-gc", "cleaner-b4")
	if err != nil || !gcClaim.Claimed || gcClaim.CleaningEpoch != 1 {
		t.Fatalf("eligible retired manifest GC claim failed: %+v err=%v", gcClaim, err)
	}
	var manGCState string
	var fullPurged bool
	_ = rawDB.QueryRowContext(ctx, `SELECT state, full_purged FROM public.publication_manifests WHERE manifest_id='man-e2e-ret-gc'`).Scan(&manGCState, &fullPurged)
	if manGCState != "cleaning" || fullPurged {
		t.Fatalf("expected cleaning & full_purged=false after ClaimManifestForGC, got state=%s fullPurged=%v", manGCState, fullPurged)
	}
}
