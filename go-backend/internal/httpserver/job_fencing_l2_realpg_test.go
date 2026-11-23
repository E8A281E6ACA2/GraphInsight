package httpserver

import (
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

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

func TestJobFencingL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 job fencing test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	if _, err := rawDB.ExecContext(ctx, authVersionL2PGDDL); err != nil {
		t.Fatalf("exec base DDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, documentLifecycleL2PGDDL); err != nil {
		t.Fatalf("exec document lifecycle DDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, delegationL2JobTablesDDL); err != nil {
		t.Fatalf("exec job DDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(6, 'graph:build', 'graph', 'build', 'Build graph'),
			(7, 'kb:delete', 'kb', 'delete', 'Delete KB'),
			(8, 'kb:write', 'kb', 'write', 'Write KB'),
			(9, 'job:manage', 'job', 'manage', 'Manage jobs'),
			(10, 'job:read', 'job', 'read', 'Read jobs')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_role_permissions(id, role_id, permission_id) VALUES
			(7, 1, 6), (8, 1, 7), (9, 1, 8), (10, 1, 9), (11, 1, 10)
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(7, 'alice', 'hash', 'alice@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
			(7, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha'),
			(7, 1, 'kb', 'tenant-a', 'project-a', 'kb-empty');
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-alpha', 'tenant-a', 'project-a', 'KB Alpha', 'active', 'kb-alpha', 7, 7),
			('kb-empty', 'tenant-a', 'project-a', 'KB Empty', 'active', 'kb-empty', 7, 7)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.knowledge_base_documents(doc_id, kb_id, tenant_id, project_id, name, relative_path, sha256, delete_epoch, deleted_at)
		VALUES ('doc-tombstone', 'kb-empty', 'tenant-a', 'project-a', 'tomb.txt', 'tomb.txt', '0000000000000000000000000000000000000000000000000000000000000001', 1, clock_timestamp());
	`); err != nil {
		t.Fatalf("seed base data: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:       dsn,
		AdminSecretKey:         "l2-job-fencing-secret-key",
		AuthVersionEnforce:     true,
		RBACEnforceBusinessAPI: false,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	aliceTok := issueVersionedTestJWT(t, "alice@example.invalid", 7, 1, cfg.AdminSecretKey)
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store)

	// 1. OV7-06 Empty doc_ids=[] / [" "] & RejectIfResolvedEmptyDocIDs create 0 rows and return 400 INVALID_BODY
	u7 := 7
	av1 := int64(1)
	kbAlpha := "kb-alpha"
	kbEmpty := "kb-empty"
	tenantA := "tenant-a"
	projectA := "project-a"

	var beforeCnt int
	if err := rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.admin_jobs`).Scan(&beforeCnt); err != nil {
		t.Fatalf("count jobs before: %v", err)
	}
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/graph/build?kb_id=kb-alpha", `{"doc_ids":[]}`},
		{http.MethodPost, "/api/graph/build?kb_id=kb-alpha", `{"doc_ids":["  "]}`},
		{http.MethodPost, "/api/v1/admin/jobs/build-graph", `{"kb_id":"kb-alpha","payload":{"doc_ids":[]}}`},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+aliceTok)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s expected 400, got %d body=%s", tc.path, rec.Code, rec.Body.String())
		}
		var resp APIResponse
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		data, _ := resp.Data.(map[string]interface{})
		if data["error_code"] != "INVALID_BODY" || data["detail"] != "EMPTY_DOC_IDS_NOT_ALLOWED" {
			t.Fatalf("unexpected error payload: %#v", data)
		}
	}
	if _, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "build_graph", KBID: &kbEmpty, TenantID: &tenantA, ProjectID: &projectA,
		Payload: map[string]interface{}{}, MaxRetries: 1, RejectIfResolvedEmptyDocIDs: true,
		RequestedBy: &u7, RequestedAuthVersion: &av1, RequireAuthVersion: true, ExecutionPlane: adminstore.JobPlaneUser,
	}); !errors.Is(err, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation for empty KB doc resolution, got %v", err)
	}
	var afterCnt int
	_ = rawDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM public.admin_jobs`).Scan(&afterCnt)
	if afterCnt != beforeCnt {
		t.Fatalf("expected 0 jobs inserted on invalid empty doc_ids, got %d vs %d", afterCnt, beforeCnt)
	}

	// 2. OV7-02 + OV7-03: Barrier-synchronized competing claim & strict clock_timestamp() P < L boundary & reclaim
	competeJob, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "clear_kb", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA,
		Payload: map[string]interface{}{"kb_id": kbAlpha}, MaxRetries: 2,
		RequestedBy: &u7, RequestedAuthVersion: &av1, RequireAuthVersion: true, ExecutionPlane: adminstore.JobPlaneUser,
	})
	if err != nil {
		t.Fatalf("create competeJob: %v", err)
	}
	var wg sync.WaitGroup
	startCh := make(chan struct{})
	winners := make(chan string, 2)
	for _, wid := range []string{"W1", "W2"} {
		wid := wid
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-startCh
			var claimedID int
			err := rawDB.QueryRowContext(ctx, `
				WITH candidate AS (
					SELECT id FROM public.admin_jobs
					WHERE id = $1 AND status = 'pending' AND cancel_requested = FALSE
					FOR UPDATE SKIP LOCKED
				)
				UPDATE public.admin_jobs
				SET status = 'running',
					claim_epoch = COALESCE(claim_epoch, 0) + 1,
					claimed_by = $2,
					claim_expires_at = clock_timestamp() + interval '15 seconds',
					last_heartbeat_at = clock_timestamp(),
					started_at = clock_timestamp(),
					version = COALESCE(version, 1) + 1,
					updated_at = clock_timestamp()
				FROM candidate
				WHERE public.admin_jobs.id = candidate.id
				  AND public.admin_jobs.status = 'pending'
				  AND public.admin_jobs.cancel_requested = FALSE
				RETURNING public.admin_jobs.id
			`, competeJob.ID, wid).Scan(&claimedID)
			if err == nil && claimedID == competeJob.ID {
				winners <- wid
			}
		}()
	}
	close(startCh)
	wg.Wait()
	close(winners)
	if len(winners) != 1 {
		t.Fatalf("expected strictly 1 winner under barrier claim, got %d", len(winners))
	}
	winner := <-winners

	// P < L renew succeeds
	var renewedID int
	if err := rawDB.QueryRowContext(ctx, `
		UPDATE public.admin_jobs
		SET claim_expires_at = clock_timestamp() + interval '20 seconds',
			last_heartbeat_at = clock_timestamp()
		WHERE id = $1 AND status = 'running' AND cancel_requested = FALSE
		  AND claim_epoch = 1 AND claimed_by = $2 AND clock_timestamp() < claim_expires_at
		RETURNING id
	`, competeJob.ID, winner).Scan(&renewedID); err != nil {
		t.Fatalf("expected P < L renew to succeed: %v", err)
	}

	// Expire lease cleanly via clock_timestamp(), verify renew CAS fails (0 rows), reclaim preserves epoch=1 -> W-next gets epoch=2
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET claim_expires_at = clock_timestamp() WHERE id = $1`, competeJob.ID); err != nil {
		t.Fatalf("expire lease: %v", err)
	}
	var staleRenewID int
	if err := rawDB.QueryRowContext(ctx, `
		UPDATE public.admin_jobs
		SET claim_expires_at = clock_timestamp() + interval '20 seconds'
		WHERE id = $1 AND status = 'running' AND cancel_requested = FALSE
		  AND claim_epoch = 1 AND claimed_by = $2 AND clock_timestamp() < claim_expires_at
		RETURNING id
	`, competeJob.ID, winner).Scan(&staleRenewID); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected expired P >= L renew to affect 0 rows, got err=%v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		UPDATE public.admin_jobs
		SET status = 'pending', claimed_by = NULL, claim_expires_at = NULL, last_heartbeat_at = NULL,
			started_at = NULL, version = COALESCE(version, 1) + 1
		WHERE id = $1 AND status = 'running' AND claim_expires_at <= clock_timestamp()
	`, competeJob.ID); err != nil {
		t.Fatalf("reclaim expired job: %v", err)
	}
	var postReclaimEpoch int64
	_ = rawDB.QueryRowContext(ctx, `SELECT claim_epoch FROM public.admin_jobs WHERE id = $1`, competeJob.ID).Scan(&postReclaimEpoch)
	if postReclaimEpoch != 1 {
		t.Fatalf("reclaim must preserve claim_epoch=1, got %d", postReclaimEpoch)
	}

	// 3. OV7-05 + OV7-06: Deduplicated frozen batch targets, mixed aggregation, ADV-7A-01 cancel, selective retry, max_retries=400, immutable targets
	batchJob, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "build_graph", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA,
		Payload: map[string]interface{}{"kb_id": kbAlpha, "doc_ids": []string{"doc-b", "doc-a", " doc-b ", "doc-c"}},
		MaxRetries: 1, RequestedBy: &u7, RequestedAuthVersion: &av1, RequireAuthVersion: true, ExecutionPlane: adminstore.JobPlaneUser,
	})
	if err != nil {
		t.Fatalf("create batchJob: %v", err)
	}
	if len(batchJob.Targets) != 3 {
		t.Fatalf("expected 3 deduplicated targets, got %d", len(batchJob.Targets))
	}
	if err := store.AddJobTargets(ctx, batchJob.ID, []string{"doc-d"}); !errors.Is(err, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation on AddJobTargets expansion, got %v", err)
	}
	for _, stmt := range []string{
		`UPDATE public.admin_job_targets SET state='succeeded', claim_epoch=1, attempt=1 WHERE job_id=$1 AND doc_id='doc-a'`,
		`UPDATE public.admin_job_targets SET state='failed', claim_epoch=1, attempt=1, error_message='boom' WHERE job_id=$1 AND doc_id='doc-b'`,
		`UPDATE public.admin_job_targets SET state='cancelled', claim_epoch=0, attempt=0 WHERE job_id=$1 AND doc_id='doc-c'`,
	} {
		if _, err := rawDB.ExecContext(ctx, stmt, batchJob.ID); err != nil {
			t.Fatalf("set target states: %v", err)
		}
	}
	agg, err := store.AggregateJobTargets(ctx, batchJob.ID)
	if err != nil {
		t.Fatalf("AggregateJobTargets: %v", err)
	}
	if agg.Status != adminstore.JobStatusFailed || agg.TargetSummary == nil || agg.TargetSummary.Outcome != "partial_success" {
		t.Fatalf("expected failed + partial_success, got status=%s summary=%+v", agg.Status, agg.TargetSummary)
	}

	// ADV-7A-01: cancelling already-cancelled target doc-c when parent is failed returns 200 idempotently!
	idemReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/jobs/"+itoa(batchJob.ID)+":cancel", strings.NewReader(`{"target_doc_ids":["doc-c"]}`))
	idemReq.Header.Set("Content-Type", "application/json")
	idemReq.Header.Set("Authorization", "Bearer "+aliceTok)
	idemRec := httptest.NewRecorder()
	mux.ServeHTTP(idemRec, idemReq)
	if idemRec.Code != http.StatusOK {
		t.Fatalf("ADV-7A-01 idempotent target cancel expected 200, got %d body=%s", idemRec.Code, idemRec.Body.String())
	}

	// Selective retry on succeeded doc-a rejected; on failed doc-b succeeds -> status=pending, retry_count=1, run_round=2, doc-a stays succeeded
	if _, err := store.RetryJob(ctx, adminstore.JobRetryRequest{
		JobID: batchJob.ID, OperatorID: &u7, OperatorAuthVersion: &av1, RequireAuthVersion: true, TargetDocIDs: []string{"doc-a"},
	}); !errors.Is(err, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation retrying succeeded target doc-a, got %v", err)
	}
	retried, err := store.RetryJob(ctx, adminstore.JobRetryRequest{
		JobID: batchJob.ID, OperatorID: &u7, OperatorAuthVersion: &av1, RequireAuthVersion: true, TargetDocIDs: []string{"doc-b"},
	})
	if err != nil {
		t.Fatalf("selective RetryJob: %v", err)
	}
	if retried.Status != adminstore.JobStatusPending || retried.RetryCount != 1 || retried.RunRound != 2 || retried.CancelRequested {
		t.Fatalf("unexpected retried parent state: %+v", retried)
	}
	for _, tgt := range retried.Targets {
		switch tgt.DocID {
		case "doc-a":
			if tgt.State != adminstore.JobStatusSucceeded {
				t.Fatalf("doc-a must stay succeeded, got %+v", tgt)
			}
		case "doc-b":
			if tgt.State != adminstore.JobStatusPending || tgt.ClaimEpoch != 1 {
				t.Fatalf("doc-b must be pending keeping claim_epoch=1 before claim, got %+v", tgt)
			}
		}
	}

	// (MaxRetries+1)th retry -> 400 JOB_MAX_RETRIES_REACHED (never 409)
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status='failed' WHERE id=$1`, batchJob.ID); err != nil {
		t.Fatalf("fail parent: %v", err)
	}
	maxReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/jobs/"+itoa(batchJob.ID)+":retry", strings.NewReader(`{"target_doc_ids":["doc-b"]}`))
	maxReq.Header.Set("Content-Type", "application/json")
	maxReq.Header.Set("Authorization", "Bearer "+aliceTok)
	maxRec := httptest.NewRecorder()
	mux.ServeHTTP(maxRec, maxReq)
	if maxRec.Code != http.StatusBadRequest {
		t.Fatalf("max retry expected 400, got %d body=%s", maxRec.Code, maxRec.Body.String())
	}

	// Whole-job repeat cancel is idempotent (200) and resets cancelled reindex_chunks clears cancel_requested=FALSE
	cancelJob, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType: "reindex", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA,
		Payload: map[string]interface{}{"kb_id": kbAlpha}, MaxRetries: 1,
		RequestedBy: &u7, RequestedAuthVersion: &av1, RequireAuthVersion: true, ExecutionPlane: adminstore.JobPlaneUser,
	})
	if err != nil {
		t.Fatalf("create cancelJob: %v", err)
	}
	if _, err := store.CancelJob(ctx, adminstore.JobCancelRequest{JobID: cancelJob.ID, OperatorID: &u7}); err != nil {
		t.Fatalf("1st cancel: %v", err)
	}
	c2, err := store.CancelJob(ctx, adminstore.JobCancelRequest{JobID: cancelJob.ID, OperatorID: &u7})
	if err != nil || c2.Status != adminstore.JobStatusCancelled {
		t.Fatalf("2nd repeat cancel expected idempotent ok, got err=%v item=%+v", err, c2)
	}

	repRx1, err := store.EnqueueReindexChunks(ctx, adminstore.ReindexEnqueueRequest{
		Targets: []adminstore.ReindexTarget{{KBID: kbAlpha, DocID: "doc-rx", TenantID: tenantA, ProjectID: projectA, ChunkID: "c-1", TargetRevision: 1}},
		MaxRetries: 2, OperatorID: &u7, OperatorAuthVersion: &av1, RequireAuthVersion: true, TraceID: "t-rx-cancel-1",
	})
	if err != nil || repRx1.Created != 1 {
		t.Fatalf("enqueue reindex_chunks: err=%v rep=%+v", err, repRx1)
	}
	if _, err := store.CancelJob(ctx, adminstore.JobCancelRequest{JobID: repRx1.Jobs[0].Job.ID, OperatorID: &u7}); err != nil {
		t.Fatalf("cancel reindex_chunks: %v", err)
	}
	repRx2, err := store.EnqueueReindexChunks(ctx, adminstore.ReindexEnqueueRequest{
		Targets: []adminstore.ReindexTarget{{KBID: kbAlpha, DocID: "doc-rx", TenantID: tenantA, ProjectID: projectA, ChunkID: "c-1", TargetRevision: 1}},
		MaxRetries: 2, OperatorID: &u7, OperatorAuthVersion: &av1, RequireAuthVersion: true, TraceID: "t-rx-cancel-2",
	})
	if err != nil || repRx2.Reset != 1 || repRx2.Jobs[0].Job.CancelRequested {
		t.Fatalf("reset cancelled reindex_chunks must clear cancel_requested=false, got err=%v rep=%+v", err, repRx2)
	}
}

func itoa(v int) string {
	if v == 0 {
		return "0"
	}
	buf := [20]byte{}
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	return string(buf[i:])
}
