package httpserver

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const publicationL2PGDDL = `
CREATE TABLE IF NOT EXISTS public.chunk_revisions (
	revision_id BIGSERIAL PRIMARY KEY,
	kb_id VARCHAR(100) NOT NULL,
	tenant_id VARCHAR(100) NOT NULL,
	project_id VARCHAR(100) NOT NULL,
	doc_id VARCHAR(64) NOT NULL,
	chunk_id VARCHAR(128) NOT NULL,
	source_content TEXT NOT NULL,
	source_content_hash VARCHAR(64) NOT NULL,
	content TEXT NOT NULL,
	content_hash VARCHAR(64) NOT NULL,
	content_revision INTEGER NOT NULL,
	revision_status VARCHAR(20) NOT NULL DEFAULT 'current',
	graph_status VARCHAR(20) NOT NULL DEFAULT 'pending',
	vector_status VARCHAR(20) NOT NULL DEFAULT 'pending',
	graph_content_revision INTEGER NULL,
	vector_content_revision INTEGER NULL,
	revision_source VARCHAR(32) NOT NULL,
	source_version VARCHAR(100) NULL,
	parser_version VARCHAR(50) NULL,
	edited_by INTEGER NULL,
	edited_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	reason VARCHAR(255) NULL,
	trace_id VARCHAR(100) NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_chunk_revisions_current ON public.chunk_revisions (kb_id, chunk_id) WHERE revision_status = 'current';
CREATE TABLE IF NOT EXISTS public.publication_manifests (
	manifest_id VARCHAR(128) PRIMARY KEY,
	kb_id VARCHAR(100) NOT NULL,
	doc_id VARCHAR(64) NOT NULL,
	generation BIGINT NOT NULL,
	job_id INTEGER NULL REFERENCES public.admin_jobs(id) ON DELETE SET NULL,
	target_claim_epoch BIGINT NOT NULL DEFAULT 0,
	worker_id VARCHAR(100) NULL,
	staging_id VARCHAR(64) NULL,
	source_version BIGINT NULL,
	delete_epoch BIGINT NOT NULL DEFAULT 0,
	expected_current_generation BIGINT NOT NULL DEFAULT 0,
	chunk_revision_set_json TEXT NOT NULL DEFAULT '{}',
	revision_digest VARCHAR(64) NOT NULL,
	config_version VARCHAR(128) NULL,
	graph_namespace VARCHAR(128) NOT NULL,
	vector_namespace VARCHAR(128) NULL,
	file_key VARCHAR(255) NOT NULL,
	graph_required BOOLEAN NOT NULL DEFAULT TRUE,
	vector_required BOOLEAN NOT NULL DEFAULT FALSE,
	graph_status VARCHAR(32) NOT NULL DEFAULT 'pending',
	vector_status VARCHAR(32) NOT NULL DEFAULT 'pending',
	readability_receipt_json TEXT NULL,
	state VARCHAR(32) NOT NULL DEFAULT 'staging',
	idempotency_key VARCHAR(128) NULL,
	legal_hold BOOLEAN NOT NULL DEFAULT FALSE,
	history_hold BOOLEAN NOT NULL DEFAULT FALSE,
	retention_until TIMESTAMPTZ NULL,
	retired_at TIMESTAMPTZ NULL,
	cleaning_claimed_by VARCHAR(100) NULL,
	cleaning_epoch BIGINT NOT NULL DEFAULT 0,
	full_purged BOOLEAN NOT NULL DEFAULT FALSE,
	gc_legs_json TEXT NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	CONSTRAINT uq_pub_manifest_kb_doc_gen UNIQUE (kb_id, doc_id, generation)
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_pub_manifest_kb_doc_idem ON public.publication_manifests (kb_id, doc_id, idempotency_key) WHERE idempotency_key IS NOT NULL;
CREATE INDEX IF NOT EXISTS ix_pub_manifest_kb_doc_state ON public.publication_manifests (kb_id, doc_id, state);
CREATE TABLE IF NOT EXISTS public.document_publications (
	id BIGSERIAL PRIMARY KEY,
	kb_id VARCHAR(100) NOT NULL,
	doc_id VARCHAR(64) NOT NULL,
	current_generation BIGINT NOT NULL,
	current_manifest_id VARCHAR(128) NOT NULL,
	current_source_version BIGINT NULL,
	current_delete_epoch BIGINT NOT NULL DEFAULT 0,
	current_revision_digest VARCHAR(64) NOT NULL,
	version INTEGER NOT NULL DEFAULT 1,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	CONSTRAINT uq_doc_pub_kb_doc UNIQUE (kb_id, doc_id)
);
CREATE TABLE IF NOT EXISTS public.publication_reader_pins (
	pin_id VARCHAR(128) PRIMARY KEY,
	manifest_id VARCHAR(128) NOT NULL REFERENCES public.publication_manifests(manifest_id) ON DELETE CASCADE,
	kb_id VARCHAR(100) NOT NULL,
	doc_id VARCHAR(64) NOT NULL,
	generation BIGINT NOT NULL,
	reader_id VARCHAR(128) NOT NULL,
	expires_at TIMESTAMPTZ NOT NULL,
	released_at TIMESTAMPTZ NULL,
	created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS public.publication_gc_ledger (
	id BIGSERIAL PRIMARY KEY,
	manifest_id VARCHAR(128) NOT NULL REFERENCES public.publication_manifests(manifest_id) ON DELETE CASCADE,
	leg VARCHAR(32) NOT NULL,
	artifact_key VARCHAR(255) NOT NULL,
	status VARCHAR(32) NOT NULL DEFAULT 'pending',
	attempts INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NULL,
	updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
	CONSTRAINT uq_pub_gc_ledger_manifest_leg UNIQUE (manifest_id, leg)
);
`

func TestPublicationAndGCL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 publication test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	for _, ddl := range []string{authVersionL2PGDDL, documentLifecycleL2PGDDL, delegationL2JobTablesDDL, publicationL2PGDDL} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec DDL: %v", err)
		}
	}

	digestG1 := adminstore.ComputeRevisionDigest([]adminstore.ChunkRevisionPair{
		{ChunkID: "c-2", ContentRevision: 1},
		{ChunkID: "c-1", ContentRevision: 1},
	})

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(801, 'kb:read', 'kb', 'read', 'Read KB')
		ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id)
		SELECT 1, id FROM public.admin_permissions WHERE code = 'kb:read'
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(801, 'pubalice', 'hash', 'pubalice@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-pub-l2', 'tenant-pub', 'project-pub', 'KB Pub', 'active', 'kb-pub-l2', 801, 801)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
			(801, 1, 'kb', 'tenant-pub', 'project-pub', 'kb-pub-l2')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, version, delete_epoch, status) VALUES
			('doc-pub-l2', 'kb-pub-l2', 'tenant-pub', 'project-pub', 'p.txt', 'p.txt', '0000000000000000000000000000000000000000000000000000000000000801', 1, 0, 'indexed'),
			('doc-stage-l2', 'kb-pub-l2', 'tenant-pub', 'project-pub', 's.txt', 's.txt', '0000000000000000000000000000000000000000000000000000000000000802', 1, 0, 'uploaded')
		ON CONFLICT (doc_id) DO NOTHING;
		DELETE FROM public.chunk_revisions WHERE kb_id = 'kb-pub-l2';
		INSERT INTO public.chunk_revisions(kb_id, tenant_id, project_id, doc_id, chunk_id, source_content, source_content_hash, content, content_hash, content_revision, revision_status, revision_source) VALUES
			('kb-pub-l2', 'tenant-pub', 'project-pub', 'doc-pub-l2', 'c-1', 'a', 'h1', 'a', 'h1', 1, 'current', 'system_initial'),
			('kb-pub-l2', 'tenant-pub', 'project-pub', 'doc-pub-l2', 'c-2', 'b', 'h2', 'b', 'h2', 1, 'current', 'system_initial');
		INSERT INTO public.admin_jobs(id, job_type, status, kb_id, tenant_id, project_id, requested_by) VALUES
			(801, 'build_graph', 'succeeded', 'kb-pub-l2', 'tenant-pub', 'project-pub', 801)
		ON CONFLICT (id) DO NOTHING;
		INSERT INTO public.admin_job_targets(job_id, kb_id, doc_id, state, publication_ref) VALUES
			(801, 'kb-pub-l2', 'doc-pub-l2', 'succeeded', 'pub-l2-g1')
		ON CONFLICT (job_id, doc_id) DO NOTHING;
	`); err != nil {
		t.Fatalf("seed publication L2 base rows: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.publication_manifests(
			manifest_id, kb_id, doc_id, generation, revision_digest, graph_namespace, vector_namespace,
			file_key, graph_status, vector_status, state, retention_until, gc_legs_json
		) VALUES
			('pub-l2-g1', 'kb-pub-l2', 'doc-pub-l2', 1, $1, 'gns-l2-g1', 'vns-l2-g1', 'file-l2-g1', 'ready', 'ready', 'retired', clock_timestamp() - interval '5 minutes', '{"file":"file-l2-g1","graph":"gns-l2-g1","vector":"vns-l2-g1"}'),
			('pub-l2-g2', 'kb-pub-l2', 'doc-pub-l2', 2, $1, 'gns-l2-g2', NULL, 'file-l2-g2', 'ready', 'skipped', 'published', NULL, '{"file":"file-l2-g2","graph":"gns-l2-g2","vector":""}'),
			('pub-l2-stage-only', 'kb-pub-l2', 'doc-stage-l2', 1, $1, 'gns-stage', NULL, 'file-stage', 'pending', 'pending', 'staging', NULL, '{"file":"file-stage","graph":"gns-stage","vector":""}')
		ON CONFLICT (manifest_id) DO UPDATE SET state = EXCLUDED.state, retention_until = EXCLUDED.retention_until
	`, digestG1); err != nil {
		t.Fatalf("seed publication L2 manifests: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.document_publications(kb_id, doc_id, current_generation, current_manifest_id, current_source_version, current_delete_epoch, current_revision_digest, version) VALUES
			('kb-pub-l2', 'doc-pub-l2', 2, 'pub-l2-g2', 1, 0, $1, 2)
		ON CONFLICT (kb_id, doc_id) DO UPDATE SET current_manifest_id = EXCLUDED.current_manifest_id, current_generation = EXCLUDED.current_generation, current_revision_digest = EXCLUDED.current_revision_digest
	`, digestG1); err != nil {
		t.Fatalf("seed document_publications: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:       dsn,
		AdminSecretKey:         "l2-pub-secret",
		AuthVersionEnforce:     true,
		RBACEnforceBusinessAPI: true,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store)
	tok := issueVersionedTestJWT(t, "pubalice@example.invalid", 801, 1, cfg.AdminSecretKey)

	// 1. Live non-stale read returns 200 stale=false
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub-l2/publication?kb_id=kb-pub-l2", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var resp APIResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	data, _ := resp.Data.(map[string]interface{})
	if data["current_generation"] != float64(2) || data["stale"] != false || data["vector_status"] != "skipped" {
		t.Fatalf("unexpected L2 publication payload: %#v", data)
	}

	// 2. Staging-only doc leaks nothing -> 404 PUBLICATION_NOT_FOUND
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-stage-l2/publication?kb_id=kb-pub-l2", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("staging-only doc expected 404, got %d", rec.Code)
	}

	// 3. Bump live chunk_revisions -> GetCurrentPublication detects stale=true immediately
	if _, err := rawDB.ExecContext(ctx, `
		UPDATE public.chunk_revisions SET revision_status = 'superseded' WHERE kb_id = 'kb-pub-l2' AND chunk_id = 'c-1';
		INSERT INTO public.chunk_revisions(kb_id, tenant_id, project_id, doc_id, chunk_id, source_content, source_content_hash, content, content_hash, content_revision, revision_status, revision_source)
		VALUES ('kb-pub-l2', 'tenant-pub', 'project-pub', 'doc-pub-l2', 'c-1', 'a2', 'h1b', 'a2', 'h1b', 2, 'current', 'user_edit');
	`); err != nil {
		t.Fatalf("bump chunk_revisions: %v", err)
	}
	pubInfo, err := store.GetCurrentPublication(ctx, "kb-pub-l2", "doc-pub-l2")
	if err != nil || !pubInfo.Stale {
		t.Fatalf("expected Stale=true after chunk edit, got %+v err=%v", pubInfo, err)
	}

	// 4. Pin blocks GC even with expired retention -> release pin -> succeeded target (g0) does NOT block GC -> competing GC barrier allows exactly 1 winner!
	pin, err := store.AcquireReaderPin(ctx, "pub-l2-g1", "reader-l2", 5*time.Minute)
	if err != nil {
		t.Fatalf("AcquireReaderPin: %v", err)
	}
	resBlocked, err := store.ClaimManifestForGC(ctx, "pub-l2-g1", "cleaner-0")
	if err != nil || resBlocked.Claimed || resBlocked.Reason != "ACTIVE_READER_PIN" {
		t.Fatalf("expected ACTIVE_READER_PIN block, got %+v err=%v", resBlocked, err)
	}
	if err := store.ReleaseReaderPin(ctx, pin.PinID); err != nil {
		t.Fatalf("ReleaseReaderPin: %v", err)
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make(chan adminstore.GCClaimResult, 2)
	for _, cid := range []string{"cleaner-A", "cleaner-B"} {
		wg.Add(1)
		go func(owner string) {
			defer wg.Done()
			<-start
			r, err := store.ClaimManifestForGC(ctx, "pub-l2-g1", owner)
			if err != nil {
				t.Errorf("ClaimManifestForGC(%s) err=%v", owner, err)
				return
			}
			results <- r
		}(cid)
	}
	close(start)
	wg.Wait()
	close(results)
	winners := 0
	for r := range results {
		if r.Claimed {
			winners++
		}
	}
	if winners != 1 {
		t.Fatalf("expected exactly 1 GC claim winner under barrier race, got %d", winners)
	}
}
