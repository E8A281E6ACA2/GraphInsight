package httpserver

import (
	"context"
	"bytes"
	"database/sql"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
)

func TestReadGatesAndProjectionL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 read gates test (GRAPHINSIGHT_L2_PG_DSN not set)")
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

	digestG0 := adminstore.ComputeRevisionDigest([]adminstore.ChunkRevisionPair{
		{ChunkID: "c-901", ContentRevision: 1},
	})
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(901, 'graph:read', 'graph', 'read', 'Graph Read')
		ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id)
		SELECT 1, id FROM public.admin_permissions WHERE code = 'graph:read'
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(901, 'readgate', 'hash', 'readgate@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-rg-l2', 'tenant-rg', 'project-rg', 'KB RG', 'active', 'kb-rg-l2', 901, 901)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
			(901, 1, 'kb', 'tenant-rg', 'project-rg', 'kb-rg-l2')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, version, delete_epoch, status) VALUES
			('doc-g0', 'kb-rg-l2', 'tenant-rg', 'project-rg', 'g0.txt', 'g0.txt', '0000000000000000000000000000000000000000000000000000000000000901', 1, 0, 'indexed'),
			('doc-st', 'kb-rg-l2', 'tenant-rg', 'project-rg', 'st.txt', 'st.txt', '0000000000000000000000000000000000000000000000000000000000000902', 1, 0, 'uploaded')
		ON CONFLICT (doc_id) DO NOTHING;
		DELETE FROM public.chunk_revisions WHERE kb_id = 'kb-rg-l2';
		INSERT INTO public.chunk_revisions(kb_id, tenant_id, project_id, doc_id, chunk_id, source_content, source_content_hash, content, content_hash, content_revision, revision_status, revision_source) VALUES
			('kb-rg-l2', 'tenant-rg', 'project-rg', 'doc-g0', 'c-901', 'v1', 'h1', 'v1', 'h1', 1, 'current', 'system_initial');
	`); err != nil {
		t.Fatalf("seed base RG rows: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.publication_manifests(
			manifest_id, kb_id, doc_id, generation, revision_digest, chunk_revision_set_json,
			graph_namespace, vector_namespace, file_key, graph_status, vector_status, state, retention_until, gc_legs_json
		) VALUES
			('rg-m-g0-old', 'kb-rg-l2', 'doc-g0', 1, $1, '{"c-901":1}', 'gns-rg-0', NULL, 'file-rg-0', 'ready', 'skipped', 'retired', clock_timestamp() - interval '5 minutes', '{"file":"file-rg-0","graph":"gns-rg-0","vector":""}'),
			('rg-m-g1-pub', 'kb-rg-l2', 'doc-g0', 2, $1, '{"c-901":1}', 'gns-rg-1', NULL, 'file-rg-1', 'ready', 'skipped', 'published', NULL, '{"file":"file-rg-1","graph":"gns-rg-1","vector":""}'),
			('rg-m-stage',  'kb-rg-l2', 'doc-st', 1, $1, '{"c-901":1}', 'gns-rg-st', NULL, 'file-rg-st', 'pending', 'pending', 'staging', NULL, '{"file":"file-rg-st","graph":"gns-rg-st","vector":""}'),
			('rg-m-clean',  'kb-rg-l2', 'doc-st', 2, $1, '{"c-901":1}', 'gns-rg-cl', NULL, 'file-rg-cl', 'ready', 'skipped', 'cleaning', NULL, '{"file":"file-rg-cl","graph":"gns-rg-cl","vector":""}')
		ON CONFLICT (manifest_id) DO UPDATE SET state = EXCLUDED.state, retention_until = EXCLUDED.retention_until
	`, digestG0); err != nil {
		t.Fatalf("seed RG manifests: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.document_publications(kb_id, doc_id, current_generation, current_manifest_id, current_source_version, current_delete_epoch, current_revision_digest, version) VALUES
			('kb-rg-l2', 'doc-g0', 2, 'rg-m-g1-pub', 1, 0, $1, 2)
		ON CONFLICT (kb_id, doc_id) DO UPDATE SET current_manifest_id = EXCLUDED.current_manifest_id, current_generation = EXCLUDED.current_generation
	`, digestG0); err != nil {
		t.Fatalf("seed document_publications: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:       dsn,
		AdminSecretKey:         "l2-rg-secret",
		AuthVersionEnforce:     true,
		RBACEnforceBusinessAPI: true,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	// 1. OpenReadSnapshot excludes staging, pins published, blocks GC on retired replay until CloseReadSnapshot
	opID := 901
	opAV := int64(1)
	replaySnap, err := store.OpenReadSnapshot(ctx, adminstore.ReadSnapshotRequest{
		KBIDs: []string{"kb-rg-l2"}, ManifestIDs: []string{"rg-m-g0-old"}, ReaderID: "l2-replay",
		TTL: 30 * time.Second, OperatorID: &opID, ExpectedAuthVersion: &opAV, RequireAuthVersion: true,
	})
	if err != nil || !replaySnap.AllowsSource("kb-rg-l2", "doc-g0", 1) {
		t.Fatalf("expected historical retired replay allowed, got snap=%+v err=%v", replaySnap, err)
	}
	gcBlocked, err := store.ClaimManifestForGC(ctx, "rg-m-g0-old", "gc-l2")
	if err != nil || gcBlocked.Claimed || gcBlocked.Reason != "ACTIVE_READER_PIN" {
		t.Fatalf("expected ACTIVE_READER_PIN blocking GC during snapshot, got %+v err=%v", gcBlocked, err)
	}
	if err := store.CloseReadSnapshot(ctx, replaySnap); err != nil {
		t.Fatalf("CloseReadSnapshot: %v", err)
	}
	// Cleaning/purged rejected cleanly
	if _, err := store.OpenReadSnapshot(ctx, adminstore.ReadSnapshotRequest{
		KBIDs: []string{"kb-rg-l2"}, ManifestIDs: []string{"rg-m-clean"}, ReaderID: "l2-clean", TTL: 10 * time.Second,
	}); !errors.Is(err, adminstore.ErrSnapshotManifestInvalid) {
		t.Fatalf("expected ErrSnapshotManifestInvalid on cleaning manifest, got %v", err)
	}

	// 2. Live HTTP /api/graph/schema with real PG16 ReadSnapshot + mid-flight pin expiry -> 503 SNAPSHOT_EXPIRED
	attrSvc := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{},
		subgraph: graph.AttributedGraphSubgraph{
			Entities: []graph.AttributedEntity{
				{
					ID: "ent-rg", KBID: "kb-rg-l2", GlobalLabels: []string{"SECRET1"},
					SourceFacts: []graph.SourceFact{
						{KBID: "kb-rg-l2", DocumentID: "doc-g0", Generation: 2, SourceFactID: "sf-pub", Name: "PubG1", Labels: []string{"PublishedLabel"}},
						{KBID: "kb-rg-l2", DocumentID: "doc-st", Generation: 1, SourceFactID: "sf-stg", Name: "SECRET1", Labels: []string{"SECRET1"}},
					},
				},
			},
		},
	}
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, newTestLogger(), attrSvc, nil, nil, nil, nil, nil, store)
	tok := issueVersionedTestJWT(t, "readgate@example.invalid", 901, 1, cfg.AdminSecretKey)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/graph/schema?kb_id=kb-rg-l2", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "SECRET1") || !strings.Contains(rec.Body.String(), "PublishedLabel") {
		t.Fatalf("L2 schema expected PublishedLabel without SECRET1, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Expire active pins mid-request via onGraphCall -> must fail 503 SNAPSHOT_EXPIRED with 0 payload
	attrSvc.onGraphCall = func() {
		_, _ = rawDB.ExecContext(ctx, `UPDATE public.publication_reader_pins SET expires_at = clock_timestamp() - interval '1 second' WHERE kb_id = 'kb-rg-l2'`)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/graph/schema?kb_id=kb-rg-l2", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "SNAPSHOT_EXPIRED") || strings.Contains(rec.Body.String(), "PublishedLabel") {
		t.Fatalf("expected 503 SNAPSHOT_EXPIRED on mid-flight expiry, got %d body=%s", rec.Code, rec.Body.String())
	}
	attrSvc.onGraphCall = nil

	// Mid-request auth_version bump -> 401 TOKEN_REVOKED (even on /api/node/missing NOTE-9A-V2-01!)
	attrSvc.stubGraphService.nodeErr = graph.ErrNodeNotFound
	attrSvc.onGraphCall = func() {
		_, _ = rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 901`)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/node/missing?kb_id=kb-rg-l2", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "TOKEN_REVOKED") {
		t.Fatalf("expected 401 TOKEN_REVOKED on pre-404 NOTE-9A-V2-01, got %d body=%s", rec.Code, rec.Body.String())
	}
}


func TestLiveRaceHTTPGraphGatewayRealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping live -race HTTP gateway real PG test (GRAPHINSIGHT_L2_PG_DSN not set)")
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
	digest := adminstore.ComputeRevisionDigest([]adminstore.ChunkRevisionPair{{ChunkID: "c-live", ContentRevision: 1}})
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES (901, 'graph:read', 'graph', 'read', 'Graph Read') ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id) SELECT 1, id FROM public.admin_permissions WHERE code = 'graph:read' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES (902, 'livegw', 'hash', 'livegw@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES ('kb-live-gw', 't-gw', 'p-gw', 'KB GW', 'active', 'kb-live-gw', 902, 902)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES (902, 1, 'kb', 't-gw', 'p-gw', 'kb-live-gw') ON CONFLICT DO NOTHING;
		INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, version, delete_epoch, status) VALUES
			('doc-pub', 'kb-live-gw', 't-gw', 'p-gw', 'pub.txt', 'pub.txt', '0000000000000000000000000000000000000000000000000000000000000903', 1, 0, 'indexed'),
			('doc-stg', 'kb-live-gw', 't-gw', 'p-gw', 'stg.txt', 'stg.txt', '0000000000000000000000000000000000000000000000000000000000000904', 1, 0, 'uploaded')
		ON CONFLICT (doc_id) DO NOTHING;
	`); err != nil {
		t.Fatalf("seed live gw rows: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.publication_manifests(manifest_id, kb_id, doc_id, generation, revision_digest, chunk_revision_set_json, graph_namespace, vector_namespace, file_key, graph_status, vector_status, state, gc_legs_json) VALUES
			('gw-m-pub', 'kb-live-gw', 'doc-pub', 1, $1, '{"c-live":1}', 'gns-gw-pub', NULL, 'f-pub', 'ready', 'skipped', 'published', '{}'),
			('gw-m-stg', 'kb-live-gw', 'doc-stg', 1, $1, '{"c-live":1}', 'gns-gw-stg', NULL, 'f-stg', 'pending', 'pending', 'staging', '{}')
		ON CONFLICT (manifest_id) DO UPDATE SET state = EXCLUDED.state
	`, digest); err != nil {
		t.Fatalf("seed live gw manifests: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.document_publications(kb_id, doc_id, current_generation, current_manifest_id, current_source_version, current_delete_epoch, current_revision_digest, version) VALUES
			('kb-live-gw', 'doc-pub', 1, 'gw-m-pub', 1, 0, $1, 1)
		ON CONFLICT (kb_id, doc_id) DO UPDATE SET current_manifest_id = EXCLUDED.current_manifest_id
	`, digest); err != nil {
		t.Fatalf("seed live gw doc_pubs: %v", err)
	}

	cfg := config.Config{AdminDatabaseURL: dsn, AdminSecretKey: "live-gw-secret", AuthVersionEnforce: true, RBACEnforceBusinessAPI: true}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	attrSvc := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{},
		nodeDetails: map[string]graph.NodeDetail{
			"ent-pub": {
				ID: "ent-pub", Labels: []string{"POISON"},
				Properties: map[string]interface{}{
					"name": "POISON",
					"source_facts": []graph.SourceFact{
						{KBID: "kb-live-gw", DocumentID: "doc-pub", Generation: 1, SourceFactID: "sf1", Name: "CleanNode", Labels: []string{"CleanLabel"}},
					},
				},
			},
			"ent-stg": {
				ID: "ent-stg", Labels: []string{"SECRET1"},
				Properties: map[string]interface{}{
					"source_facts": []graph.SourceFact{
						{KBID: "kb-live-gw", DocumentID: "doc-stg", Generation: 1, SourceFactID: "sf2", Name: "SECRET1"},
					},
				},
			},
		},
		expandResult: &graph.QueryResponse{
			Nodes: []graph.Node{
				{ID: "ent-pub", Properties: map[string]interface{}{"source_facts": []graph.SourceFact{{KBID: "kb-live-gw", DocumentID: "doc-pub", Generation: 1, SourceFactID: "sf1", Name: "CleanNode"}}}},
				{ID: "ent-stg", Properties: map[string]interface{}{"source_facts": []graph.SourceFact{{KBID: "kb-live-gw", DocumentID: "doc-stg", Generation: 1, SourceFactID: "sf2", Name: "SECRET1"}}}},
			},
			Edges: []graph.Edge{
				{ID: "edge-dangling", Source: "ent-pub", Target: "ent-stg", Type: "LINKS", Properties: map[string]interface{}{"source_facts": []graph.SourceFact{{KBID: "kb-live-gw", DocumentID: "doc-pub", Generation: 1, SourceFactID: "ef1", Type: "LINKS"}}}},
			},
			Stats: graph.Stats{NodeCount: 2, EdgeCount: 1},
		},
		subgraph: graph.AttributedGraphSubgraph{
			Entities: []graph.AttributedEntity{
				{ID: "ent-pub", KBID: "kb-live-gw", GlobalName: "POISON", SourceFacts: []graph.SourceFact{{KBID: "kb-live-gw", DocumentID: "doc-pub", Generation: 1, SourceFactID: "sf1", Name: "CleanNode", Labels: []string{"CleanLabel"}}}},
				{ID: "ent-stg", KBID: "kb-live-gw", GlobalLabels: []string{"SECRET1"}, SourceFacts: []graph.SourceFact{{KBID: "kb-live-gw", DocumentID: "doc-stg", Generation: 1, SourceFactID: "sf2", Name: "SECRET1", Labels: []string{"SECRET1"}}}},
			},
		},
	}

	mux := http.NewServeMux()
	registerRoutes(mux, cfg, newTestLogger(), attrSvc, nil, nil, nil, nil, nil, store)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	tok := issueVersionedTestJWT(t, "livegw@example.invalid", 902, 1, cfg.AdminSecretKey)
	client := srv.Client()

	var wg sync.WaitGroup
	errCh := make(chan error, 12)
	for i := 0; i < 4; i++ {
		wg.Add(3)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/graph/schema?kb_id=kb-live-gw", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := client.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "SECRET1") || !strings.Contains(string(body), "CleanLabel") {
				errCh <- errors.New("unexpected schema response: " + resp.Status + " " + string(body))
			}
		}()
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/expand?kb_id=kb-live-gw", bytes.NewReader([]byte(`{"nodeId":"ent-pub","limit":10}`)))
			req.Header.Set("Authorization", "Bearer "+tok)
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK || strings.Contains(string(body), "SECRET1") || strings.Contains(string(body), "edge-dangling") {
				errCh <- errors.New("unexpected expand response: " + resp.Status + " " + string(body))
			}
		}()
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/node/ent-stg?kb_id=kb-live-gw", nil)
			req.Header.Set("Authorization", "Bearer "+tok)
			resp, err := client.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound {
				errCh <- errors.New("expected 404 on hidden staging node, got " + resp.Status)
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatalf("live -race TCP gateway check failed: %v", e)
	}
}
