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
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

const delegationL2JobTablesDDL = `
DROP TABLE IF EXISTS public.admin_job_targets CASCADE;
DROP TABLE IF EXISTS public.admin_job_logs CASCADE;
DROP TABLE IF EXISTS public.admin_jobs CASCADE;

CREATE TABLE public.admin_jobs (
	id serial PRIMARY KEY,
	job_type varchar(50) NOT NULL,
	status varchar(20) NOT NULL DEFAULT 'pending',
	tenant_id varchar(100),
	project_id varchar(100),
	kb_id varchar(100),
	payload text,
	result text,
	error_message text,
	retry_count integer NOT NULL DEFAULT 0,
	max_retries integer NOT NULL DEFAULT 3,
	requested_by integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	requested_auth_version bigint NULL,
	execution_plane varchar(20) NOT NULL DEFAULT 'user' CHECK (execution_plane IN ('user', 'system')),
	trace_id varchar(100),
	claimed_by varchar(100),
	claim_expires_at timestamptz,
	last_heartbeat_at timestamptz,
	started_at timestamptz,
	finished_at timestamptz,
	created_at timestamptz DEFAULT now(),
	updated_at timestamptz DEFAULT now(),
	claim_epoch bigint NOT NULL DEFAULT 0 CONSTRAINT chk_admin_jobs_claim_epoch_non_negative CHECK (claim_epoch >= 0),
	run_round integer NOT NULL DEFAULT 1 CONSTRAINT chk_admin_jobs_run_round_positive CHECK (run_round >= 1),
	version integer NOT NULL DEFAULT 1 CONSTRAINT chk_admin_jobs_version_positive CHECK (version >= 1),
	cancel_requested boolean NOT NULL DEFAULT FALSE,
	targets_hash varchar(64) NULL
);

CREATE TABLE public.admin_job_targets (
	id serial PRIMARY KEY,
	job_id integer NOT NULL REFERENCES public.admin_jobs(id) ON DELETE CASCADE,
	kb_id varchar(100) NOT NULL,
	doc_id varchar(64) NOT NULL,
	state varchar(20) NOT NULL DEFAULT 'pending' CONSTRAINT chk_admin_job_targets_state CHECK (state IN ('pending', 'running', 'succeeded', 'failed', 'cancelled')),
	claim_epoch bigint NOT NULL DEFAULT 0 CONSTRAINT chk_admin_job_targets_claim_epoch_non_negative CHECK (claim_epoch >= 0),
	attempt integer NOT NULL DEFAULT 0 CONSTRAINT chk_admin_job_targets_attempt_non_negative CHECK (attempt >= 0),
	claimed_by varchar(100),
	claim_expires_at timestamptz,
	last_heartbeat_at timestamptz,
	source_version bigint,
	delete_epoch bigint,
	expected_current_version bigint,
	publication_ref varchar(128),
	no_op boolean NOT NULL DEFAULT FALSE,
	result text,
	error_message text,
	started_at timestamptz,
	finished_at timestamptz,
	created_at timestamptz NOT NULL DEFAULT now(),
	updated_at timestamptz NOT NULL DEFAULT now(),
	CONSTRAINT uq_admin_job_targets_job_doc UNIQUE (job_id, doc_id)
);

CREATE INDEX ix_admin_job_targets_job_state ON public.admin_job_targets (job_id, state);

CREATE UNIQUE INDEX uq_admin_jobs_targets_hash
	ON public.admin_jobs (job_type, kb_id, targets_hash)
	WHERE targets_hash IS NOT NULL;

CREATE TABLE public.admin_job_logs (
	id serial PRIMARY KEY,
	job_id integer NOT NULL REFERENCES public.admin_jobs(id) ON DELETE CASCADE,
	action varchar(100) NOT NULL,
	status varchar(20) NOT NULL DEFAULT 'success',
	error_message text,
	trace_id varchar(100),
	operator_id integer REFERENCES public.admin_users(id) ON DELETE SET NULL,
	created_at timestamptz DEFAULT now(),
	details text
);
`

func TestInternalDelegationL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		t.Skip("skipping real PG L2 delegation test (GRAPHINSIGHT_L2_PG_DSN not set)")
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
	if _, err := rawDB.ExecContext(ctx, delegationL2JobTablesDDL); err != nil {
		t.Fatalf("exec job DDL: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(6, 'graph:build', 'graph', 'build', 'Build graph'),
			(7, 'kb:delete', 'kb', 'delete', 'Delete KB'),
			(8, 'kb:write', 'kb', 'write', 'Write KB')
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_role_permissions(id, role_id, permission_id) VALUES
			(7, 1, 6), (8, 1, 7), (9, 1, 8)
		ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(7, 'alice', 'hash', 'alice@example.invalid', true, 1),
			(8, 'bob', 'hash', 'bob@example.invalid', true, 2)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id) VALUES
			(7, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha'),
			(8, 1, 'kb', 'tenant-a', 'project-a', 'kb-alpha');
	`); err != nil {
		t.Fatalf("seed users/bindings: %v", err)
	}

	cfg := testDelegationCfg(true)
	cfg.AdminDatabaseURL = dsn
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	verifyHandler := buildInternalDelegationVerifyHandler(cfg, logger, store)

	callVerify := func(handler http.Handler, bodyJSON string) (int, adminstore.DelegationVerifyResult) {
		nowTs := time.Now().UTC().Unix()
		verTok, _ := signInternalTokenPayload(map[string]interface{}{
			"iss": internalIssPython, "aud": internalAudGo, "tok_type": internalTokTypeVerifier,
			"plane": internalPlaneSystem, "sub": "system:python-capability", "perm": "system:delegation:verify",
			"route": "/api/v1/internal/delegation/verify", "method": "POST",
			"scope": map[string]interface{}{"tenant_id": "", "project_id": "", "kb_ids": []string{}},
			"scope_hash": InternalScopeHash("", "", nil), "tid": "t-pg-verify", "jti": "j-pg-1",
			"iat": nowTs, "nbf": nowTs, "exp": nowTs + 20,
		}, cfg.InternalServiceSecret)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/internal/delegation/verify", strings.NewReader(bodyJSON))
		req.Header.Set(internalTokenHeader, verTok)
		req.Header.Set("X-Trace-Id", "t-pg-verify")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		var env struct {
			Code int                               `json:"code"`
			Data adminstore.DelegationVerifyResult `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return rec.Code, env.Data
	}

	// OV5-05 (1) Active user + valid KB + case-folded sub matches inside RR-RO snapshot
	code, res := callVerify(verifyHandler, `{"plane":"user","uid":7,"sub":"ALICE@EXAMPLE.INVALID","av":1,"perm":"qa:ask","kb_ids":["kb-alpha"],"tenant_id":"tenant-a","project_id":"project-a","checkpoint":"pre_llm"}`)
	if code != http.StatusOK || !res.Valid {
		t.Fatalf("expected valid delegation, got code=%d res=%+v", code, res)
	}

	// OV5-05 (2) Subject mismatch rejected
	_, subMismatch := callVerify(verifyHandler, `{"plane":"user","uid":7,"sub":"mallory@example.invalid","av":1,"perm":"qa:ask","kb_ids":["kb-alpha"],"checkpoint":"pre_llm"}`)
	if subMismatch.Valid || subMismatch.ErrorCode != "SUBJECT_MISMATCH" {
		t.Fatalf("expected SUBJECT_MISMATCH, got %+v", subMismatch)
	}

	// OV5-05 (3) Wrong tenant_id -> KB_CROSS_SCOPE
	_, crossScope := callVerify(verifyHandler, `{"plane":"user","uid":7,"av":1,"perm":"qa:ask","kb_ids":["kb-alpha"],"tenant_id":"tenant-wrong","checkpoint":"pre_llm"}`)
	if crossScope.Valid || crossScope.ErrorCode != "KB_CROSS_SCOPE" {
		t.Fatalf("expected KB_CROSS_SCOPE, got %+v", crossScope)
	}

	// OV5-05 (4) auth_version bump -> immediate TOKEN_REVOKED
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 7`); err != nil {
		t.Fatalf("bump auth_version: %v", err)
	}
	_, revoked := callVerify(verifyHandler, `{"plane":"user","uid":7,"av":1,"perm":"qa:ask","kb_ids":["kb-alpha"],"checkpoint":"pre_llm"}`)
	if revoked.Valid || revoked.ErrorCode != "TOKEN_REVOKED" {
		t.Fatalf("expected TOKEN_REVOKED after auth_version bump, got %+v", revoked)
	}

	// OV5-05 (5) is_active=false -> USER_INACTIVE
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET is_active = false WHERE id = 7`); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	_, inactive := callVerify(verifyHandler, `{"plane":"user","uid":7,"av":2,"perm":"qa:ask","kb_ids":["kb-alpha"],"checkpoint":"pre_llm"}`)
	if inactive.Valid || inactive.ErrorCode != "USER_INACTIVE" {
		t.Fatalf("expected USER_INACTIVE, got %+v", inactive)
	}

	// OV5-05 (6) RBAC narrowing / delete -> KB_ACCESS_DENIED
	if _, err := rawDB.ExecContext(ctx, `DELETE FROM public.admin_user_role_bindings WHERE user_id = 8`); err != nil {
		t.Fatalf("delete bob rbac: %v", err)
	}
	_, denied := callVerify(verifyHandler, `{"plane":"user","uid":8,"av":2,"perm":"qa:ask","kb_ids":["kb-alpha"],"checkpoint":"pre_llm"}`)
	if denied.Valid || denied.ErrorCode != "KB_ACCESS_DENIED" {
		t.Fatalf("expected KB_ACCESS_DENIED after binding delete, got %+v", denied)
	}

	// OV5-05 (7) KB archived -> KB_ARCHIVED
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.knowledge_bases SET status = 'archived' WHERE id = 'kb-alpha'`); err != nil {
		t.Fatalf("archive kb: %v", err)
	}
	_, archived := callVerify(verifyHandler, `{"plane":"system","sub":"system:python-worker","perm":"system:cleanup:execute","kb_ids":["kb-alpha"],"checkpoint":"pre_graph_clear"}`)
	if archived.Valid || archived.ErrorCode != "KB_ARCHIVED" {
		t.Fatalf("expected KB_ARCHIVED, got %+v", archived)
	}

	// OV5-05 (8) SystemGovernanceEnabled=false -> SYSTEM_GOVERNANCE_REVOKED
	cfgDisabled := cfg
	cfgDisabled.SystemGovernanceEnabled = false
	verifyHandlerDisabled := buildInternalDelegationVerifyHandler(cfgDisabled, logger, store)
	_, sysRevoked := callVerify(verifyHandlerDisabled, `{"plane":"system","sub":"system:python-worker","perm":"system:cleanup:execute","checkpoint":"pre_index_ddl"}`)
	if sysRevoked.Valid || sysRevoked.ErrorCode != "SYSTEM_GOVERNANCE_REVOKED" {
		t.Fatalf("expected SYSTEM_GOVERNANCE_REVOKED, got %+v", sysRevoked)
	}

	// Restore active state for job store tests (OV5-07 / OV5-08)
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET is_active = true WHERE id = 7; UPDATE public.knowledge_bases SET status = 'active' WHERE id = 'kb-alpha';`); err != nil {
		t.Fatalf("restore user/kb: %v", err)
	}

	u7 := 7
	u8 := 8
	av2 := int64(2)
	kbAlpha := "kb-alpha"
	tenantA := "tenant-a"
	projectA := "project-a"

	// Atomic pairing check on CreateJob + RetryJob
	job1, err := store.CreateJob(ctx, adminstore.JobCreateRequest{
		JobType:              "build_graph",
		TenantID:             &tenantA,
		ProjectID:            &projectA,
		KBID:                 &kbAlpha,
		Payload:              map[string]interface{}{"kb_id": kbAlpha, "plane": "system", "execution_plane": "system", "requested_auth_version": 999},
		MaxRetries:           3,
		RequestedBy:          &u7,
		RequestedAuthVersion: &av2,
		RequireAuthVersion:   true,
		ExecutionPlane:       adminstore.JobPlaneUser,
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}
	if job1.ExecutionPlane != "user" || job1.RequestedBy == nil || *job1.RequestedBy != 7 || job1.RequestedAuthVersion == nil || *job1.RequestedAuthVersion != 2 {
		t.Fatalf("unexpected persisted CreateJob: %+v", job1)
	}

	// Fail job1 in DB and let user 8 (av=2) retry -> BOTH requested_by=8 and requested_auth_version=2 atomically updated
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status = 'failed' WHERE id = $1`, job1.ID); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	retried, err := store.RetryJob(ctx, adminstore.JobRetryRequest{
		JobID:               job1.ID,
		OperatorID:          &u8,
		OperatorAuthVersion: &av2,
		RequireAuthVersion:  true,
	})
	if err != nil {
		t.Fatalf("RetryJob: %v", err)
	}
	if retried.RequestedBy == nil || *retried.RequestedBy != 8 || retried.RequestedAuthVersion == nil || *retried.RequestedAuthVersion != 2 || retried.ExecutionPlane != "user" {
		t.Fatalf("RetryJob did not atomically pair operator & av: %+v", retried)
	}

	// Unpaired RetryJob when RequireAuthVersion=true rejected BEFORE DB mutation
	_, errUnpaired := store.RetryJob(ctx, adminstore.JobRetryRequest{JobID: job1.ID, OperatorID: &u7, RequireAuthVersion: true})
	if !errors.Is(errUnpaired, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation on unpaired RetryJob, got %v", errUnpaired)
	}

	// CreateSystemMaintenanceJob succeeds for clear_kb/reindex when enabled, rejects build_graph, and rejects when disabled
	_, errBuildSys := store.CreateSystemMaintenanceJob(ctx, adminstore.SystemMaintenanceJobRequest{
		JobType: "build_graph", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA, SystemGovernanceEnabled: true,
	})
	if !errors.Is(errBuildSys, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation for system build_graph, got %v", errBuildSys)
	}
	_, errSysOff := store.CreateSystemMaintenanceJob(ctx, adminstore.SystemMaintenanceJobRequest{
		JobType: "clear_kb", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA, SystemGovernanceEnabled: false, ActorOriginUID: &u7,
	})
	if !errors.Is(errSysOff, adminstore.ErrSystemGovernanceDisabled) {
		t.Fatalf("expected ErrSystemGovernanceDisabled when SystemGovernanceEnabled=false, got %v", errSysOff)
	}
	sysJob, err := store.CreateSystemMaintenanceJob(ctx, adminstore.SystemMaintenanceJobRequest{
		JobType: "clear_kb", KBID: &kbAlpha, TenantID: &tenantA, ProjectID: &projectA, SystemGovernanceEnabled: true, ActorOriginUID: &u7,
	})
	if err != nil {
		t.Fatalf("CreateSystemMaintenanceJob: %v", err)
	}
	if sysJob.ExecutionPlane != "system" || sysJob.RequestedBy == nil || *sysJob.RequestedBy != 7 || sysJob.RequestedAuthVersion != nil {
		t.Fatalf("unexpected persisted system job: %+v", sysJob)
	}
	// System job cannot be retried via user RetryJob
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status = 'failed' WHERE id = $1`, sysJob.ID); err != nil {
		t.Fatalf("mark sysJob failed: %v", err)
	}
	if _, err := store.RetryJob(ctx, adminstore.JobRetryRequest{JobID: sysJob.ID, OperatorID: &u7, OperatorAuthVersion: &av2, RequireAuthVersion: true}); !errors.Is(err, adminstore.ErrJobValidation) {
		t.Fatalf("expected ErrJobValidation retrying system job on user path, got %v", err)
	}

	// EnqueueReindexChunks & resetReindexJob atomic (requested_by, requested_auth_version) pairing
	rep1, err := store.EnqueueReindexChunks(ctx, adminstore.ReindexEnqueueRequest{
		Targets: []adminstore.ReindexTarget{{KBID: kbAlpha, DocID: "doc-1", TenantID: tenantA, ProjectID: projectA, ChunkID: "doc-1-000", TargetRevision: 1}},
		MaxRetries: 3, OperatorID: &u7, OperatorAuthVersion: &av2, RequireAuthVersion: true, TraceID: "t-rx-1",
	})
	if err != nil || rep1.Created != 1 || rep1.Jobs[0].Job.RequestedBy == nil || *rep1.Jobs[0].Job.RequestedBy != 7 || *rep1.Jobs[0].Job.RequestedAuthVersion != 2 {
		t.Fatalf("unexpected EnqueueReindexChunks create: err=%v rep=%+v", err, rep1)
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_jobs SET status = 'failed' WHERE id = $1`, rep1.Jobs[0].Job.ID); err != nil {
		t.Fatalf("mark reindex job failed: %v", err)
	}
	rep2, err := store.EnqueueReindexChunks(ctx, adminstore.ReindexEnqueueRequest{
		Targets: []adminstore.ReindexTarget{{KBID: kbAlpha, DocID: "doc-1", TenantID: tenantA, ProjectID: projectA, ChunkID: "doc-1-000", TargetRevision: 1}},
		MaxRetries: 3, OperatorID: &u8, OperatorAuthVersion: &av2, RequireAuthVersion: true, TraceID: "t-rx-2",
	})
	if err != nil || rep2.Retried != 1 || rep2.Jobs[0].Job.RequestedBy == nil || *rep2.Jobs[0].Job.RequestedBy != 8 || *rep2.Jobs[0].Job.RequestedAuthVersion != 2 {
		t.Fatalf("expected resetReindexJob atomic pair update to u8/av2, got err=%v rep=%+v", err, rep2)
	}
}
