package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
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
	"graphinsight/go-backend/internal/scope"
)

const documentLifecycleL2PGDDL = `
DROP TABLE IF EXISTS public.document_upload_stagings CASCADE;
DROP TABLE IF EXISTS public.knowledge_base_documents CASCADE;

CREATE TABLE public.knowledge_base_documents (
	id serial PRIMARY KEY,
	doc_id varchar(64) NOT NULL UNIQUE,
	kb_id varchar(100) NOT NULL,
	tenant_id varchar(100) NOT NULL,
	project_id varchar(100) NOT NULL,
	name varchar(255) NOT NULL,
	relative_path varchar(500) NOT NULL,
	source_type varchar(20) NOT NULL DEFAULT 'upload',
	source_uri varchar(500),
	mime_type varchar(120),
	size bigint NOT NULL DEFAULT 0,
	sha256 varchar(64) NOT NULL,
	version integer NOT NULL DEFAULT 1,
	status varchar(20) NOT NULL DEFAULT 'uploaded',
	parser_provider varchar(50),
	parser_version varchar(50),
	graph_status varchar(20) NOT NULL DEFAULT 'pending',
	vector_status varchar(20) NOT NULL DEFAULT 'pending',
	error_summary text,
	delete_epoch bigint NOT NULL DEFAULT 0,
	deleted_at timestamptz NULL,
	created_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	updated_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now(),
	CONSTRAINT uq_kb_document_content_version UNIQUE (kb_id, sha256, version),
	CONSTRAINT chk_kb_documents_delete_epoch_nonneg CHECK (delete_epoch >= 0)
);

CREATE INDEX idx_kb_document_kb_status ON public.knowledge_base_documents (kb_id, status);

CREATE TABLE public.document_upload_stagings (
	id serial PRIMARY KEY,
	staging_id varchar(64) NOT NULL UNIQUE,
	kb_id varchar(100) NOT NULL,
	tenant_id varchar(100) NOT NULL,
	project_id varchar(100) NOT NULL,
	principal_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	idempotency_key varchar(128) NULL,
	request_fingerprint varchar(64) NOT NULL,
	original_name varchar(255) NOT NULL,
	staged_rel_path varchar(500) NOT NULL,
	size bigint NOT NULL DEFAULT 0,
	sha256 varchar(64) NOT NULL,
	state varchar(20) NOT NULL DEFAULT 'staged',
	state_epoch bigint NOT NULL DEFAULT 1,
	bound_doc_id varchar(64) NULL,
	cleaner_owner varchar(100) NULL,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT chk_doc_upload_staging_state CHECK (state IN ('staged', 'bound', 'abandoned', 'collectible', 'collected')),
	CONSTRAINT chk_doc_upload_staging_state_epoch CHECK (state_epoch >= 1)
);

CREATE INDEX idx_doc_upload_staging_kb_state ON public.document_upload_stagings (kb_id, state);
CREATE UNIQUE INDEX uq_doc_upload_staging_kb_idem_bound
	ON public.document_upload_stagings (kb_id, idempotency_key)
	WHERE idempotency_key IS NOT NULL AND state = 'bound';
`

func doHTTPMultipartUpload(t *testing.T, client *http.Client, url string, token string, filename string, payload []byte, idemKey string) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("files", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(payload)
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, url, &buf)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("HTTP POST %s: %v", url, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, body
}

func TestDocumentLifecycleL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GI_DOC_LIFECYCLE_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 document lifecycle test (GI_DOC_LIFECYCLE_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	if _, err := rawDB.ExecContext(ctx, authVersionL2PGDDL); err != nil {
		t.Fatalf("exec authVersionL2PGDDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, documentLifecycleL2PGDDL); err != nil {
		t.Fatalf("exec documentLifecycleL2PGDDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(10, 'kb:read', 'kb', 'read', 'Read KB'),
			(11, 'kb:write', 'kb', 'write', 'Write KB'),
			(12, 'kb:delete', 'kb', 'delete', 'Delete KB')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_role_permissions(id, role_id, permission_id) VALUES
			(20, 1, 10), (21, 1, 11), (22, 1, 12)
		ON CONFLICT DO NOTHING;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, slug, status, storage_prefix) VALUES
			('kb-beta', 'tenant-a', 'project-a', 'KB Beta', 'kb-beta', 'active', 'tenant-a/project-a/kb-beta')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(7, 'alice', 'hash', 'alice@example.invalid', true, 1),
			(8, 'bob', 'hash', 'bob@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
			(7, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha'),
			(8, 1, 'kb', 'tenant-a', 'project-a', 'kb-beta');
	`); err != nil {
		t.Fatalf("seed users/kbs/perms: %v", err)
	}

	docDir := t.TempDir()
	cfg := config.Config{
		AppName:                     "GraphInsight Go API",
		Version:                     "test-l2",
		AdminDatabaseURL:            dsn,
		AdminSecretKey:              "test-doc-lifecycle-l2-secret-045",
		RBACAuthzMode:               "go_db",
		RBACEnable:                  true,
		RBACEnforceBusinessAPI:      true,
		AuthVersionEnforce:          true,
		DocumentStoragePath:         docDir,
		DocumentStorageFallbackPath: docDir,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	graphSvc := &stubGraphService{}
	registerRoutes(mux, cfg, logger, graphSvc, nil, nil, nil, nil, nil, store)

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	httpClient := &http.Client{Timeout: 10 * time.Second}

	aliceTok := issueVersionedTestJWT(t, "alice@example.invalid", 7, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "bob@example.invalid", 8, 1, cfg.AdminSecretKey)
	kbAlpha, _ := store.GetKnowledgeBase(ctx, "kb-alpha")
	kbBeta, _ := store.GetKnowledgeBase(ctx, "kb-beta")

	// 1. OV6-03: Mutual exclusion between BindStagedDocument and ClaimStagingForCollection
	kbAlphaRoot, _ := ensureKBDocumentRoot(cfg, kbAlpha)
	stA, err := WriteStagedUploadFile(kbAlphaRoot, kbAlpha, "fence.txt", nil, "", strings.NewReader("fence-content-a"))
	if err != nil {
		t.Fatalf("WriteStagedUploadFile A: %v", err)
	}
	if _, err := store.CreateDocumentStaging(ctx, adminstore.DocumentStagingCreateRequest{
		StagingID: stA.Manifest.StagingID, KBID: kbAlpha.ID, TenantID: kbAlpha.TenantID, ProjectID: kbAlpha.ProjectID,
		RequestFingerprint: stA.Manifest.RequestFingerprint, OriginalName: "fence.txt", StagedRelPath: stA.StagedRelPath,
		Size: stA.Manifest.Size, SHA256: stA.Manifest.SHA256,
	}); err != nil {
		t.Fatalf("CreateDocumentStaging A: %v", err)
	}
	// Path A: cleaner claims first -> BindStagedDocument MUST fail ErrStagingNotBindable
	if _, claimed, err := store.ClaimStagingForCollection(ctx, stA.Manifest.StagingID, kbAlpha.ID, "cleaner-l2", time.Now().Add(time.Minute)); err != nil || !claimed {
		t.Fatalf("expected ClaimStagingForCollection to win, claimed=%v err=%v", claimed, err)
	}
	if _, err := store.BindStagedDocument(ctx, adminstore.DocumentBindRequest{
		StagingID: stA.Manifest.StagingID, DocID: scope.NewUUID(), KBID: kbAlpha.ID,
		TenantID: kbAlpha.TenantID, ProjectID: kbAlpha.ProjectID, Name: "fence.txt", RelativePath: "fence.txt",
		Size: stA.Manifest.Size, SHA256: stA.Manifest.SHA256,
	}); !errors.Is(err, adminstore.ErrStagingNotBindable) {
		t.Fatalf("expected ErrStagingNotBindable when cleaner won, got %v", err)
	}

	// 2. OV6-04 + BLOCKER-6A-01: Barrier-synchronized concurrent (K, Q) race across 6 goroutines
	const raceN = 6
	racePayload := []byte("concurrent-idempotent-payload-q")
	startBarrier := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]struct {
		code   int
		replay bool
		docID  string
		body   string
	}, raceN)

	for i := 0; i < raceN; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-startBarrier
			code, body := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-alpha", aliceTok, "race.txt", racePayload, "K-race")
			var env struct {
				Data struct {
					Replay   bool                     `json:"idempotent_replay"`
					Uploaded []map[string]interface{} `json:"uploaded"`
				} `json:"data"`
			}
			_ = json.Unmarshal(body, &env)
			results[idx].code = code
			results[idx].replay = env.Data.Replay
			results[idx].body = string(body)
			if len(env.Data.Uploaded) == 1 {
				results[idx].docID, _ = env.Data.Uploaded[0]["doc_id"].(string)
			}
		}(i)
	}
	close(startBarrier)
	wg.Wait()

	freshCount := 0
	replayCount := 0
	winnerDocID := ""
	for i, res := range results {
		if res.code != http.StatusOK || res.docID == "" {
			t.Fatalf("concurrent (K-race, Q) goroutine %d failed: code=%d body=%s", i, res.code, res.body)
		}
		if winnerDocID == "" {
			winnerDocID = res.docID
		} else if res.docID != winnerDocID {
			t.Fatalf("concurrent race produced multiple doc IDs: %s vs %s", winnerDocID, res.docID)
		}
		if res.replay {
			replayCount++
		} else {
			freshCount++
		}
	}
	if freshCount != 1 || replayCount != raceN-1 {
		t.Fatalf("expected 1 fresh bind and %d replays, got fresh=%d replay=%d", raceN-1, freshCount, replayCount)
	}
	var docCount int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.knowledge_base_documents WHERE kb_id = 'kb-alpha'`).Scan(&docCount)
	if docCount != 1 {
		t.Fatalf("expected exactly 1 row in knowledge_base_documents, got %d", docCount)
	}

	// Verify bound staging preserved by ReconcileStagedOrphans!
	repBound, err := ReconcileStagedOrphansForTest(ctx, cfg, kbAlpha, store, "cleaner-l2", 0, time.Now().Add(time.Hour))
	if err != nil || repBound.SkippedBound < 1 {
		t.Fatalf("expected bound staging preserved during reconcile, got rep=%+v err=%v", repBound, err)
	}

	// Conflicting fingerprint -> 409 IDEMPOTENCY_CONFLICT
	cCode, cBody := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-alpha", aliceTok, "race.txt", []byte("different-Q2"), "K-race")
	if cCode != http.StatusConflict || !strings.Contains(string(cBody), "IDEMPOTENCY_CONFLICT") {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d body=%s", cCode, string(cBody))
	}

	// 3. OV6-03 + BLOCKER-6A-02: Concurrent same-filename different-SHA256 uploads never clobber!
	sameBarrier := make(chan struct{})
	var sameWG sync.WaitGroup
	sameNames := make([]string, 2)
	for i, content := range [][]byte{[]byte("content-H1-unique"), []byte("content-H2-unique")} {
		sameWG.Add(1)
		go func(idx int, bodyBytes []byte) {
			defer sameWG.Done()
			<-sameBarrier
			code, respBody := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-alpha", aliceTok, "shared.txt", bodyBytes, "")
			if code != http.StatusOK {
				t.Errorf("concurrent same-filename upload %d failed: %d %s", idx, code, string(respBody))
				return
			}
			var env struct {
				Data struct {
					Uploaded []map[string]interface{} `json:"uploaded"`
				} `json:"data"`
			}
			_ = json.Unmarshal(respBody, &env)
			if len(env.Data.Uploaded) == 1 {
				sameNames[idx], _ = env.Data.Uploaded[0]["relative_path"].(string)
			}
		}(i, content)
	}
	close(sameBarrier)
	sameWG.Wait()
	if sameNames[0] == "" || sameNames[1] == "" || sameNames[0] == sameNames[1] {
		t.Fatalf("expected distinct non-clobbering filenames on concurrent same-filename upload, got %v", sameNames)
	}

	// 4. OV6-05 + OV6-06: Tombstone -> MarkDocumentStatus guard -> Restore (epoch preserved) -> Re-tombstone -> Re-upload version=2!
	delReq, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/documents/"+winnerDocID+"?kb_id=kb-alpha&purge_graph=false", nil)
	delReq.Header.Set("Authorization", "Bearer "+aliceTok)
	delResp, err := httpClient.Do(delReq)
	if err != nil || delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete winnerDoc failed: err=%v resp=%v", err, delResp)
	}
	_ = delResp.Body.Close()

	var statusStr, dbDelEpoch string
	var delAt sql.NullTime
	_ = rawDB.QueryRowContext(ctx, `SELECT status, delete_epoch::text, deleted_at FROM public.knowledge_base_documents WHERE doc_id = $1`, winnerDocID).Scan(&statusStr, &dbDelEpoch, &delAt)
	if statusStr != "deleted" || dbDelEpoch != "1" || !delAt.Valid {
		t.Fatalf("expected tombstoned row (deleted, epoch=1), got status=%s epoch=%s valid=%v", statusStr, dbDelEpoch, delAt.Valid)
	}
	details := queryLastAuditDetailsForAction(t, rawDB, "document_deleted")
	if details["doc_id"] != winnerDocID {
		t.Fatalf("expected document_deleted audit for %s, got %#v", winnerDocID, details)
	}

	// MarkDocumentStatus on tombstoned doc -> ErrDocumentNotFound
	idxStatus := adminstore.DocumentStatusIndexed
	if _, markErr := store.MarkDocumentStatus(ctx, adminstore.DocumentStatusUpdate{DocID: winnerDocID, Status: &idxStatus}); !errors.Is(markErr, adminstore.ErrDocumentNotFound) {
		t.Fatalf("expected ErrDocumentNotFound on MarkDocumentStatus of tombstone, got %v", markErr)
	}

	// Restore -> in-place update preserving version=1 and delete_epoch=1
	restReq, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/documents/"+winnerDocID+"/restore?kb_id=kb-alpha", nil)
	restReq.Header.Set("Authorization", "Bearer "+aliceTok)
	restResp, err := httpClient.Do(restReq)
	if err != nil || restResp.StatusCode != http.StatusOK {
		t.Fatalf("restore failed: err=%v resp=%v", err, restResp)
	}
	_ = restResp.Body.Close()

	var restVer int
	var restEpoch int64
	_ = rawDB.QueryRowContext(ctx, `SELECT version, delete_epoch FROM public.knowledge_base_documents WHERE doc_id = $1`, winnerDocID).Scan(&restVer, &restEpoch)
	if restVer != 1 || restEpoch != 1 {
		t.Fatalf("expected version=1, delete_epoch=1 preserved after restore, got ver=%d epoch=%d", restVer, restEpoch)
	}

	// Tombstone again -> delete_epoch=2, then re-upload identical bytes -> version=2!
	delReq2, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/documents/"+winnerDocID+"?kb_id=kb-alpha&purge_graph=false", nil)
	delReq2.Header.Set("Authorization", "Bearer "+aliceTok)
	delResp2, _ := httpClient.Do(delReq2)
	_ = delResp2.Body.Close()

	upV2Code, upV2Body := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-alpha", aliceTok, "race_v2.txt", racePayload, "")
	if upV2Code != http.StatusOK || !strings.Contains(string(upV2Body), `"version":2`) {
		t.Fatalf("expected version=2 re-upload after tombstone, got %d body=%s", upV2Code, string(upV2Body))
	}

	// 5. OV6-07: Cross-KB secret isolation + anti-TOCTOU byte serving on kb-beta
	secretPayload := []byte("B_SECRET_PG16_CONTENT")
	upBCode, upBBody := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-beta", bobTok, "beta.txt", secretPayload, "kb-b-1")
	if upBCode != http.StatusOK {
		t.Fatalf("kb-beta upload failed: %d %s", upBCode, string(upBBody))
	}
	var upBEnv struct {
		Data struct {
			Uploaded []map[string]interface{} `json:"uploaded"`
		} `json:"data"`
	}
	_ = json.Unmarshal(upBBody, &upBEnv)
	docB := upBEnv.Data.Uploaded[0]["doc_id"].(string)

	// Alice cannot read docB via kb-beta (403) or kb-alpha (404)
	for _, tc := range []struct {
		url      string
		wantCode int
	}{
		{srv.URL + "/api/documents/" + docB + "/content?kb_id=kb-beta", http.StatusForbidden},
		{srv.URL + "/api/documents/" + docB + "/download?kb_id=kb-alpha", http.StatusNotFound},
	} {
		req, _ := http.NewRequest(http.MethodGet, tc.url, nil)
		req.Header.Set("Authorization", "Bearer "+aliceTok)
		resp, _ := httpClient.Do(req)
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != tc.wantCode || strings.Contains(string(b), "B_SECRET") {
			t.Fatalf("%s expected %d and 0 secret bytes, got %d body=%s", tc.url, tc.wantCode, resp.StatusCode, string(b))
		}
	}

	// Bob reads /content cleanly with SHA-256 verification
	reqBob, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/documents/"+docB+"/content?kb_id=kb-beta", nil)
	reqBob.Header.Set("Authorization", "Bearer "+bobTok)
	respBob, _ := httpClient.Do(reqBob)
	bobBytes, _ := io.ReadAll(respBob.Body)
	_ = respBob.Body.Close()
	sumB := sha256.Sum256(secretPayload)
	if respBob.StatusCode != http.StatusOK || string(bobBytes) != string(secretPayload) || respBob.Header.Get("X-Document-SHA256") != hex.EncodeToString(sumB[:]) {
		t.Fatalf("bob /content mismatch: code=%d header=%s body=%q", respBob.StatusCode, respBob.Header.Get("X-Document-SHA256"), string(bobBytes))
	}

	// Corrupt disk file -> 503 DOCUMENT_INTEGRITY_ERROR with 0 leaked bytes
	_ = os.WriteFile(filepath.Join(docDir, kbBeta.StoragePrefix, "beta.txt"), []byte("B_CORRUPTED_BYTES_000"), 0o644)
	reqCorrupt, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/documents/"+docB+"/content?kb_id=kb-beta", nil)
	reqCorrupt.Header.Set("Authorization", "Bearer "+bobTok)
	respCorrupt, _ := httpClient.Do(reqCorrupt)
	corruptBody, _ := io.ReadAll(respCorrupt.Body)
	_ = respCorrupt.Body.Close()
	if respCorrupt.StatusCode != http.StatusServiceUnavailable || !strings.Contains(string(corruptBody), "DOCUMENT_INTEGRITY_ERROR") || strings.Contains(string(corruptBody), "CORRUPTED") {
		t.Fatalf("expected 503 DOCUMENT_INTEGRITY_ERROR with 0 leaked bytes, got %d body=%s", respCorrupt.StatusCode, string(corruptBody))
	}

	// 6. OV6-04(d): Revoke Alice's auth_version in PG -> idempotent replay (K-race) immediately returns 401 TOKEN_REVOKED!
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = auth_version + 1 WHERE id = 7`); err != nil {
		t.Fatalf("bump alice auth_version: %v", err)
	}
	revCode, revBody := doHTTPMultipartUpload(t, httpClient, srv.URL+"/api/documents/upload?kb_id=kb-alpha", aliceTok, "race.txt", racePayload, "K-race")
	if revCode != http.StatusUnauthorized || !strings.Contains(string(revBody), "TOKEN_REVOKED") || strings.Contains(string(revBody), winnerDocID) {
		t.Fatalf("expected 401 TOKEN_REVOKED and 0 leaked metadata after auth_version bump, got %d body=%s", revCode, string(revBody))
	}
}
