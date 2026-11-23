package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
)

const generationsL2PGDDL = `
DROP TABLE IF EXISTS public.docqa_stream_events CASCADE;
DROP TABLE IF EXISTS public.docqa_generations CASCADE;

CREATE TABLE public.docqa_generations (
	generation_id VARCHAR(128) PRIMARY KEY,
	stream_id VARCHAR(128) NOT NULL,
	parent_generation_id VARCHAR(128) NULL,
	attempt INTEGER NOT NULL DEFAULT 1,
	is_regenerate BOOLEAN NOT NULL DEFAULT FALSE,
	principal_id INTEGER NOT NULL REFERENCES public.admin_users(id) ON DELETE CASCADE,
	auth_version BIGINT NOT NULL,
	tenant_id VARCHAR(100) NULL,
	project_id VARCHAR(100) NULL,
	kb_id VARCHAR(100) NOT NULL,
	idempotency_key VARCHAR(128) NULL,
	request_fingerprint VARCHAR(128) NOT NULL,
	state VARCHAR(32) NOT NULL DEFAULT 'accepted',
	error_code VARCHAR(64) NULL,
	error_message TEXT NULL,
	generation_epoch BIGINT NOT NULL DEFAULT 0,
	claimed_by VARCHAR(128) NULL,
	lease_expires_at TIMESTAMP WITH TIME ZONE NULL,
	last_progress_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
	no_progress_deadline TIMESTAMP WITH TIME ZONE NOT NULL,
	absolute_deadline TIMESTAMP WITH TIME ZONE NOT NULL,
	evidence_manifest_json TEXT NULL,
	final_answer TEXT NULL,
	final_citations_json TEXT NULL,
	retention_until TIMESTAMP WITH TIME ZONE NULL,
	min_available_seq INTEGER NOT NULL DEFAULT 1,
	trace_id VARCHAR(100) NULL,
	created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
	updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
	finished_at TIMESTAMP WITH TIME ZONE NULL,
	CONSTRAINT uq_docqa_gen_stream_id UNIQUE (stream_id),
	CONSTRAINT chk_docqa_gen_attempt_positive CHECK (attempt >= 1),
	CONSTRAINT chk_docqa_gen_auth_version_positive CHECK (auth_version >= 1),
	CONSTRAINT chk_docqa_gen_state CHECK (state IN ('accepted','running','completed','failed','cancelled')),
	CONSTRAINT chk_docqa_gen_epoch_non_negative CHECK (generation_epoch >= 0),
	CONSTRAINT chk_docqa_gen_min_seq_positive CHECK (min_available_seq >= 1)
);

CREATE UNIQUE INDEX uq_docqa_gen_scope_idem
ON public.docqa_generations (principal_id, kb_id, idempotency_key)
WHERE idempotency_key IS NOT NULL;

CREATE INDEX ix_docqa_gen_state_lease
ON public.docqa_generations (state, lease_expires_at, no_progress_deadline, absolute_deadline);

CREATE TABLE public.docqa_stream_events (
	id BIGSERIAL PRIMARY KEY,
	generation_id VARCHAR(128) NOT NULL REFERENCES public.docqa_generations(generation_id) ON DELETE CASCADE,
	stream_id VARCHAR(128) NOT NULL,
	seq INTEGER NOT NULL,
	kind VARCHAR(32) NOT NULL,
	payload_json TEXT NOT NULL DEFAULT '{}',
	generation_epoch BIGINT NOT NULL DEFAULT 0,
	quarantined BOOLEAN NOT NULL DEFAULT FALSE,
	created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
	CONSTRAINT uq_docqa_stream_events_stream_seq UNIQUE (stream_id, seq),
	CONSTRAINT chk_docqa_stream_event_seq_positive CHECK (seq >= 1),
	CONSTRAINT chk_docqa_stream_event_kind CHECK (kind IN ('started','text_delta','citation','completed','failed','cancelled')),
	CONSTRAINT chk_docqa_stream_event_epoch_non_negative CHECK (generation_epoch >= 0)
);

CREATE UNIQUE INDEX uq_docqa_stream_events_terminal
ON public.docqa_stream_events (stream_id)
WHERE kind IN ('completed','failed','cancelled');

CREATE INDEX ix_docqa_stream_events_gen_seq
ON public.docqa_stream_events (generation_id, quarantined, seq);
`

func TestGenerationsAndStreamL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG L2 generations test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	for _, ddl := range []string{authVersionL2PGDDL, documentLifecycleL2PGDDL, delegationL2JobTablesDDL, publicationL2PGDDL, generationsL2PGDDL} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec DDL: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = rawDB.ExecContext(context.Background(), `DELETE FROM public.docqa_stream_events; DELETE FROM public.docqa_generations;`)
	})

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(951, 'qa:ask', 'qa', 'ask', 'QA Ask')
		ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES (951, 'qa_role_l2', 'QA L2 Role', false) ON CONFLICT (name) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id)
			SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p WHERE r.name = 'qa_role_l2' AND p.code = 'qa:ask' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(951, 'genalice', 'hash', 'genalice@example.invalid', true, 1),
			(952, 'genbob',   'hash', 'genbob@example.invalid',   true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-gen-a', 't-gen', 'p-gen', 'KB Gen A', 'active', 'kb-gen-a', 951, 951),
			('kb-gen-b', 't-gen', 'p-gen', 'KB Gen B', 'active', 'kb-gen-b', 952, 952)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 951, r.id, 'kb', 't-gen', 'p-gen', 'kb-gen-a' FROM public.admin_roles r WHERE r.name = 'qa_role_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 952, r.id, 'kb', 't-gen', 'p-gen', 'kb-gen-b' FROM public.admin_roles r WHERE r.name = 'qa_role_l2' ON CONFLICT DO NOTHING;
	`); err != nil {
		t.Fatalf("seed PG16 generation test rows: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:       dsn,
		AdminSecretKey:         "l2-gen-secret",
		AuthVersionEnforce:     true,
		RBACEnforceBusinessAPI: true,
		RBACAuthzMode:          "go_db",
		RBACEnable:             true,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := newTestLogger()
	hub := newGenerationStreamHub()
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, store)

	// Separate real TCP server with fast poll & small queue to exercise real SSE + slow-client disconnect cleanly
	sseMux := http.NewServeMux()
	guard := newBusinessPermissionGuard(cfg, logger, store)
	registerNativeDocQAGenerationRoutes(sseMux, logger, guard, store, store, store, hub, GenerationSSEOptions{
		MaxQueueSize: 2,
		PollInterval: 10 * time.Millisecond,
		PermitTTL:    30 * time.Second,
	})
	srv := httptest.NewServer(sseMux)
	defer srv.Close()

	aliceTok := issueVersionedTestJWT(t, "genalice@example.invalid", 951, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "genbob@example.invalid", 952, 1, cfg.AdminSecretKey)

	doJSON := func(method, urlStr, tok string, body interface{}) (int, []byte) {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		req, _ := http.NewRequest(method, urlStr, rdr)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s failed: %v", method, urlStr, err)
		}
		defer resp.Body.Close()
		rb, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, rb
	}

	// 1. Live POST /api/v1/docqa/generations via full registerRoutes mux + replay + 409 conflict
	postViaMux := func(body interface{}) *httptest.ResponseRecorder {
		b, _ := json.Marshal(body)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/docqa/generations", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+aliceTok)
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	rec1 := postViaMux(map[string]interface{}{"question": "What does PG16 guarantee?", "kb_id": "kb-gen-a", "idempotency_key": "l2-k1"})
	if rec1.Code != http.StatusCreated {
		t.Fatalf("expected 201 via registerRoutes, got %d body=%s", rec1.Code, rec1.Body.String())
	}
	var cEnv struct{ Data struct{ GenerationID string `json:"generation_id"`; StreamID string `json:"stream_id"` } `json:"data"` }
	_ = json.Unmarshal(rec1.Body.Bytes(), &cEnv)
	gen1ID := cEnv.Data.GenerationID

	recReplay := postViaMux(map[string]interface{}{"question": "What does PG16 guarantee?", "kb_id": "kb-gen-a", "idempotency_key": "l2-k1"})
	if recReplay.Code != http.StatusOK || !strings.Contains(recReplay.Body.String(), `"replayed":true`) {
		t.Fatalf("expected 200 replay, got %d body=%s", recReplay.Code, recReplay.Body.String())
	}
	recConflict := postViaMux(map[string]interface{}{"question": "Mutated question", "kb_id": "kb-gen-a", "idempotency_key": "l2-k1"})
	if recConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d", recConflict.Code)
	}

	// Cross-user GET forbidden via TCP SSE server
	if code, _ := doJSON(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID, bobTok, nil); code != http.StatusForbidden {
		t.Fatalf("expected 403 cross-user GET, got %d", code)
	}

	// 2. Worker claim -> persist seq 1..2 -> HTTP SSE consumes 1..2 -> disconnects -> worker writes 3..4+completed -> reconnect last_seq=2 delivers gap-free 3..5 EOF
	claimed, err := store.ClaimGeneration(ctx, gen1ID, "worker-pg-1", 10*time.Second, 20*time.Second)
	if err != nil {
		t.Fatalf("ClaimGeneration: %v", err)
	}
	for seq, kind := range map[int]string{1: "started", 2: "text_delta"} {
		if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
			GenerationID: gen1ID, ExpectedEpoch: claimed.GenerationEpoch, WorkerID: "worker-pg-1",
			Kind: kind, PayloadJSON: fmt.Sprintf(`{"seq":%d}`, seq), LeaseTTL: 10 * time.Second, NoProgressTTL: 20 * time.Second,
		}); err != nil {
			t.Fatalf("AppendStreamEventFenced seq %d: %v", seq, err)
		}
	}

	reqSSE1, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=0", nil)
	reqSSE1.Header.Set("Authorization", "Bearer "+aliceTok)
	respSSE1, err := http.DefaultClient.Do(reqSSE1)
	if err != nil {
		t.Fatalf("SSE1 open: %v", err)
	}
	sc1 := bufio.NewScanner(respSSE1.Body)
	var firstPart strings.Builder
	for sc1.Scan() {
		line := sc1.Text()
		firstPart.WriteString(line + "\n")
		if strings.Contains(firstPart.String(), "id: 2\n") && line == "" {
			break
		}
	}
	_ = respSSE1.Body.Close()
	if !strings.Contains(firstPart.String(), "id: 1\n") || !strings.Contains(firstPart.String(), "id: 2\n") {
		t.Fatalf("expected initial events 1 and 2, got:\n%s", firstPart.String())
	}

	// Append seq 3, 4 & complete after client disconnect
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID: gen1ID, ExpectedEpoch: claimed.GenerationEpoch, WorkerID: "worker-pg-1",
		Kind: "text_delta", PayloadJSON: `{"seq":3}`, LeaseTTL: 10 * time.Second, NoProgressTTL: 20 * time.Second,
	}); err != nil {
		t.Fatalf("append 3: %v", err)
	}
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID: gen1ID, ExpectedEpoch: claimed.GenerationEpoch, WorkerID: "worker-pg-1",
		Kind: "citation", PayloadJSON: `{"seq":4}`, LeaseTTL: 10 * time.Second, NoProgressTTL: 20 * time.Second,
	}); err != nil {
		t.Fatalf("append 4: %v", err)
	}
	if _, err := store.CompleteGenerationFenced(ctx, adminstore.CompleteGenerationRequest{
		GenerationID: gen1ID, ExpectedEpoch: claimed.GenerationEpoch, WorkerID: "worker-pg-1",
		FinalAnswer: "PG16 ok", FinalCitationsJSON: `[]`, RetentionTTL: 5 * time.Minute,
	}); err != nil {
		t.Fatalf("CompleteGenerationFenced: %v", err)
	}

	// Reconnect ?last_seq=2 -> receives seq 3, 4, 5 (completed) & closes with EOF (NO 1 or 2)
	codeRe, bodyRe := doJSON(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=2", aliceTok, nil)
	if codeRe != http.StatusOK {
		t.Fatalf("reconnect last_seq=2 status=%d body=%s", codeRe, string(bodyRe))
	}
	reStr := string(bodyRe)
	if strings.Contains(reStr, "id: 1\n") || strings.Contains(reStr, "id: 2\n") ||
		!strings.Contains(reStr, "id: 3\n") || !strings.Contains(reStr, "id: 4\n") || !strings.Contains(reStr, "event: completed\n") {
		t.Fatalf("expected gap-free 3..5 without 1..2 on reconnect, got:\n%s", reStr)
	}

	// Reconnect ?last_seq=5 (== high_water) -> 200 immediate clean EOF without duplicate events
	codeHW, bodyHW := doJSON(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=5", aliceTok, nil)
	if codeHW != http.StatusOK || len(strings.TrimSpace(string(bodyHW))) != 0 {
		t.Fatalf("expected empty clean EOF at last_seq==high_water, got status=%d body=%q", codeHW, string(bodyHW))
	}
	// last_seq=99 (> high_water) -> 400 INVALID_LAST_SEQ
	if codeOOB, bodyOOB := doJSON(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=99", aliceTok, nil); codeOOB != http.StatusBadRequest || !strings.Contains(string(bodyOOB), "INVALID_LAST_SEQ") {
		t.Fatalf("expected 400 INVALID_LAST_SEQ for >high_water, got %d body=%s", codeOOB, string(bodyOOB))
	}

	// 3. Real PG16 slow-client bounded queue overflow (MaxQueueSize=2 vs 5 buffered events) + reconnect ?last_seq=0
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.docqa_generations SET min_available_seq = 1 WHERE generation_id = $1`, gen1ID); err != nil {
		t.Fatalf("reset min_available_seq: %v", err)
	}
	// Overflow on initial burst of 5 events with MaxQueueSize=2 must abort before delivering completed event!
	_, overflowBody := doJSON(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=0", aliceTok, nil)
	if strings.Contains(string(overflowBody), "event: completed\n") {
		t.Fatalf("expected MaxQueueSize=2 overflow to cut stream before full 5-event replay completed, got:\n%s", string(overflowBody))
	}

	// 4. Concurrent cancel vs append/complete barrier on real PG16 row
	_, bCancel := doJSON(http.MethodPost, srv.URL+"/api/v1/docqa/generations", aliceTok, map[string]interface{}{"question": "Race cancel", "kb_id": "kb-gen-a"})
	var envC struct{ Data struct{ GenerationID string `json:"generation_id"` } `json:"data"` }
	_ = json.Unmarshal(bCancel, &envC)
	cID := envC.Data.GenerationID
	cClaimed, err := store.ClaimGeneration(ctx, cID, "w-cancel", 10*time.Second, 20*time.Second)
	if err != nil {
		t.Fatalf("claim cID: %v", err)
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var cancelCode int
	var appendErr error
	go func() {
		defer wg.Done()
		cancelCode, _ = doJSON(http.MethodPost, srv.URL+"/api/v1/docqa/generations/"+cID+":cancel", aliceTok, nil)
	}()
	go func() {
		defer wg.Done()
		_, appendErr = store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
			GenerationID: cID, ExpectedEpoch: cClaimed.GenerationEpoch, WorkerID: "w-cancel",
			Kind: "text_delta", PayloadJSON: `{"delta":"race"}`, LeaseTTL: 10 * time.Second, NoProgressTTL: 20 * time.Second,
		})
	}()
	wg.Wait()
	if cancelCode != http.StatusOK {
		t.Fatalf("expected 200 cancel, got %d", cancelCode)
	}
	if appendErr != nil && !errors.Is(appendErr, adminstore.ErrGenerationLost) {
		t.Fatalf("unexpected non-fencing error on concurrent append vs cancel: %v", appendErr)
	}
	cAfter, _ := store.GetGeneration(ctx, cID)
	if cAfter.State != "cancelled" {
		t.Fatalf("expected terminal cancelled state, got %s", cAfter.State)
	}

	// 5. ReapExpiredGenerationsOnce: NO_PROGRESS_TIMEOUT vs DEADLINE_EXCEEDED
	_, bReap := doJSON(http.MethodPost, srv.URL+"/api/v1/docqa/generations", aliceTok, map[string]interface{}{"question": "Timeout NP", "kb_id": "kb-gen-a"})
	var envR struct{ Data struct{ GenerationID string `json:"generation_id"` } `json:"data"` }
	_ = json.Unmarshal(bReap, &envR)
	rID := envR.Data.GenerationID
	_, _ = store.ClaimGeneration(ctx, rID, "w-np", 30*time.Second, 20*time.Second)
	_, _ = rawDB.ExecContext(ctx, `UPDATE public.docqa_generations SET no_progress_deadline = clock_timestamp() - interval '2 seconds' WHERE generation_id = $1`, rID)
	reaped, err := store.ReapExpiredGenerationsOnce(ctx, 10, 5*time.Minute)
	if err != nil || len(reaped) == 0 || reaped[0].ErrorCode != "NO_PROGRESS_TIMEOUT" {
		t.Fatalf("expected NO_PROGRESS_TIMEOUT reap, got %+v err=%v", reaped, err)
	}

	// 6. AuthVersion revocation while SSE client is live -> stream cuts off + DB generation AUTHORIZATION_REVOKED
	_, bRev := doJSON(http.MethodPost, srv.URL+"/api/v1/docqa/generations", aliceTok, map[string]interface{}{"question": "Revoke live", "kb_id": "kb-gen-a"})
	var envRev struct{ Data struct{ GenerationID string `json:"generation_id"` } `json:"data"` }
	_ = json.Unmarshal(bRev, &envRev)
	revID := envRev.Data.GenerationID
	revClaimed, err := store.ClaimGeneration(ctx, revID, "w-rev", 20*time.Second, 20*time.Second)
	if err != nil {
		t.Fatalf("claim revID: %v", err)
	}
	if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
		GenerationID: revID, ExpectedEpoch: revClaimed.GenerationEpoch, WorkerID: "w-rev",
		Kind: "started", PayloadJSON: `{"step":"start"}`, LeaseTTL: 20 * time.Second, NoProgressTTL: 20 * time.Second,
	}); err != nil {
		t.Fatalf("append started on revID: %v", err)
	}

	reqLive, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+revID+"/events?last_seq=0", nil)
	reqLive.Header.Set("Authorization", "Bearer "+aliceTok)
	respLive, err := http.DefaultClient.Do(reqLive)
	if err != nil {
		t.Fatalf("open live SSE for revocation: %v", err)
	}
	defer respLive.Body.Close()
	scLive := bufio.NewScanner(respLive.Body)
	seenStart := false
	for scLive.Scan() {
		if scLive.Text() == "event: started" {
			seenStart = true
			break
		}
	}
	if !seenStart {
		t.Fatalf("expected started event before live revocation")
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 951`); err != nil {
		t.Fatalf("bump auth_version: %v", err)
	}
	restLive, _ := io.ReadAll(respLive.Body)
	restStr := string(restLive)
	if !strings.Contains(restStr, "id: 2\n") || !strings.Contains(restStr, "event: failed\n") || strings.Contains(restStr, "event: error\n") || !strings.Contains(restStr, "AUTHORIZATION_REVOKED") {
		t.Fatalf("expected persisted id:2 event:failed AUTHORIZATION_REVOKED without event:error on live SSE, got:\n%s", restStr)
	}
	revAfter, _ := store.GetGeneration(ctx, revID)
	if revAfter.State != "failed" || revAfter.ErrorCode == nil || *revAfter.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("expected DB state=failed AUTHORIZATION_REVOKED, got %+v", revAfter)
	}

	// 7. BLOCKER-10D-02: Direct CancelGeneration with revoked ExpectedAuthVer on untouched running row & already-completed row (no 23505)
	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(953, 'gencancelrev', 'hash', 'gencancelrev@example.invalid', true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
	`); err != nil {
		t.Fatalf("seed user 953: %v", err)
	}
	expAV1 := int64(1)
	crRun, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
		PrincipalID: 953, ExpectedAuthVer: &expAV1, RequireAuthVersion: true, KBID: "kb-gen-a", Question: "Cancel while revoked",
	})
	if err != nil {
		t.Fatalf("create crRun: %v", err)
	}
	_, err = store.ClaimGeneration(ctx, crRun.Generation.GenerationID, "w-crev", 20*time.Second, 20*time.Second)
	if err != nil {
		t.Fatalf("claim crRun: %v", err)
	}
	// Bump auth_version -> 2; cancel with stale ExpectedAuthVer=1 MUST terminate untouched running row!
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 953`); err != nil {
		t.Fatalf("bump auth_version 953: %v", err)
	}
	if _, cErr := store.CancelGeneration(ctx, adminstore.CancelGenerationRequest{
		GenerationID: crRun.Generation.GenerationID, CallerPrincipalID: 953, ExpectedAuthVer: &expAV1, RequireAuthVersion: true, ExpectedKBID: "kb-gen-a",
	}); !errors.Is(cErr, adminstore.ErrAuthVersionRevoked) {
		t.Fatalf("expected ErrAuthVersionRevoked on revoked cancel, got %v", cErr)
	}
	crRunAfter, _ := store.GetGeneration(ctx, crRun.Generation.GenerationID)
	if crRunAfter.State != "failed" || crRunAfter.ErrorCode == nil || *crRunAfter.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("expected untouched running row converged to failed/AUTHORIZATION_REVOKED, got %+v", crRunAfter)
	}
	_, evAfter, hasTermAfter, _ := store.FetchGenerationStreamSlice(ctx, crRunAfter.StreamID, 0)
	if !hasTermAfter || len(evAfter) != 1 || evAfter[0].Kind != "failed" {
		t.Fatalf("expected single persisted failed event on revoked cancel, got %+v", evAfter)
	}

	// Deactivate user 952 and cancel already-completed generation -> ErrAuthVersionRevoked, completed preserved, 0 23505
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 1, is_active = true WHERE id = 952`); err != nil {
		t.Fatalf("reset 952: %v", err)
	}
	crComp, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
		PrincipalID: 952, ExpectedAuthVer: &expAV1, RequireAuthVersion: true, KBID: "kb-gen-b", Question: "Completed before deactivate",
	})
	if err != nil {
		t.Fatalf("create crComp: %v", err)
	}
	clComp, _ := store.ClaimGeneration(ctx, crComp.Generation.GenerationID, "w-comp", 20*time.Second, 20*time.Second)
	if _, err := store.CompleteGenerationFenced(ctx, adminstore.CompleteGenerationRequest{
		GenerationID: crComp.Generation.GenerationID, ExpectedEpoch: clComp.GenerationEpoch, WorkerID: "w-comp",
		FinalAnswer: "Done", FinalCitationsJSON: "[]", RetentionTTL: 5 * time.Minute,
	}); err != nil {
		t.Fatalf("complete crComp: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET is_active = false WHERE id = 952`); err != nil {
		t.Fatalf("deactivate 952: %v", err)
	}
	if _, cErr := store.CancelGeneration(ctx, adminstore.CancelGenerationRequest{
		GenerationID: crComp.Generation.GenerationID, CallerPrincipalID: 952, ExpectedAuthVer: &expAV1, RequireAuthVersion: true, ExpectedKBID: "kb-gen-b",
	}); !errors.Is(cErr, adminstore.ErrAuthVersionRevoked) {
		t.Fatalf("expected ErrAuthVersionRevoked on inactive completed cancel, got %v", cErr)
	}
	crCompAfter, _ := store.GetGeneration(ctx, crComp.Generation.GenerationID)
	if crCompAfter.State != "completed" {
		t.Fatalf("expected completed preserved without 23505, got %s", crCompAfter.State)
	}
}


func TestStage10HTTPCancelRevocationL2RealPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_L2_PG_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("GI_L2_PG_DSN"))
	}
	if dsn == "" {
		t.Skip("skipping real PG Stage 10 HTTP cancel revocation test (GRAPHINSIGHT_L2_PG_DSN not set)")
	}

	ctx := context.Background()
	rawDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open pgx: %v", err)
	}
	t.Cleanup(func() { _ = rawDB.Close() })

	for _, ddl := range []string{authVersionL2PGDDL, documentLifecycleL2PGDDL, delegationL2JobTablesDDL, publicationL2PGDDL, generationsL2PGDDL} {
		if _, err := rawDB.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("exec DDL: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = rawDB.ExecContext(context.Background(), `DELETE FROM public.docqa_stream_events; DELETE FROM public.docqa_generations;`)
	})

	if _, err := rawDB.ExecContext(ctx, `
		INSERT INTO public.admin_permissions(id, code, resource_type, action, description) VALUES
			(951, 'qa:ask', 'qa', 'ask', 'QA Ask')
		ON CONFLICT (code) DO NOTHING;
		INSERT INTO public.admin_roles(id, name, description, is_system) VALUES (951, 'qa_role_l2', 'QA L2 Role', false) ON CONFLICT (name) DO NOTHING;
		INSERT INTO public.admin_role_permissions(role_id, permission_id)
			SELECT r.id, p.id FROM public.admin_roles r, public.admin_permissions p WHERE r.name = 'qa_role_l2' AND p.code = 'qa:ask' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_users(id, username, password_hash, email, is_active, auth_version) VALUES
			(971, 'httpcancelalice', 'hash', 'httpcancelalice@example.invalid', true, 1),
			(972, 'httpcancelbob',   'hash', 'httpcancelbob@example.invalid',   true, 1),
			(973, 'httpcanceldeact', 'hash', 'httpcanceldeact@example.invalid', true, 1),
			(974, 'httpcancelnoqa',  'hash', 'httpcancelnoqa@example.invalid',  true, 1)
		ON CONFLICT (id) DO UPDATE SET is_active = EXCLUDED.is_active, auth_version = EXCLUDED.auth_version;
		INSERT INTO public.knowledge_bases(id, tenant_id, project_id, name, status, storage_prefix, created_by, updated_by) VALUES
			('kb-http-a', 't-hc', 'p-hc', 'KB HC A', 'active', 'kb-http-a', 971, 971),
			('kb-http-b', 't-hc', 'p-hc', 'KB HC B', 'active', 'kb-http-b', 972, 972)
		ON CONFLICT (id) DO UPDATE SET status = EXCLUDED.status;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 971, r.id, 'kb', 't-hc', 'p-hc', 'kb-http-a' FROM public.admin_roles r WHERE r.name = 'qa_role_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 972, r.id, 'kb', 't-hc', 'p-hc', 'kb-http-b' FROM public.admin_roles r WHERE r.name = 'qa_role_l2' ON CONFLICT DO NOTHING;
		INSERT INTO public.admin_user_role_bindings(user_id, role_id, scope_type, tenant_id, project_id, kb_id)
			SELECT 973, r.id, 'kb', 't-hc', 'p-hc', 'kb-http-a' FROM public.admin_roles r WHERE r.name = 'qa_role_l2' ON CONFLICT DO NOTHING;
	`); err != nil {
		t.Fatalf("seed HTTP cancel L2 rows: %v", err)
	}

	cfg := config.Config{
		AdminDatabaseURL:       dsn,
		AdminSecretKey:         "l2-http-cancel-secret",
		AuthVersionEnforce:     true,
		RBACEnforceBusinessAPI: true,
		RBACAuthzMode:          "go_db",
		RBACEnable:             true,
	}
	store, err := adminstore.New(cfg)
	if err != nil {
		t.Fatalf("adminstore.New: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	logger := newTestLogger()
	hub := newGenerationStreamHub()
	mux := http.NewServeMux()
	guard := newBusinessPermissionGuard(cfg, logger, store)
	registerNativeDocQAGenerationRoutes(mux, logger, guard, store, store, store, hub, GenerationSSEOptions{
		MaxQueueSize: 16,
		PollInterval: 10 * time.Millisecond,
		PermitTTL:    30 * time.Second,
	})
	srv := httptest.NewServer(Trace(RequestLogging(logger, mux)))
	defer srv.Close()

	aliceTok := issueVersionedTestJWT(t, "httpcancelalice@example.invalid", 971, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "httpcancelbob@example.invalid", 972, 1, cfg.AdminSecretKey)
	deactTok := issueVersionedTestJWT(t, "httpcanceldeact@example.invalid", 973, 1, cfg.AdminSecretKey)
	noQATok := issueVersionedTestJWT(t, "httpcancelnoqa@example.invalid", 974, 1, cfg.AdminSecretKey)
	forgedTok := issueVersionedTestJWT(t, "httpcancelalice@example.invalid", 971, 1, "wrong-secret")

	mkRunning := func(uid int, kbID string, q string) adminstore.DocQAGeneration {
		av := int64(1)
		res, err := store.CreateOrGetGeneration(ctx, adminstore.CreateGenerationRequest{
			PrincipalID: uid, ExpectedAuthVer: &av, RequireAuthVersion: true, KBID: kbID, Question: q,
		})
		if err != nil {
			t.Fatalf("CreateOrGetGeneration(%d): %v", uid, err)
		}
		cl, err := store.ClaimGeneration(ctx, res.Generation.GenerationID, "w-hc", 20*time.Second, 20*time.Second)
		if err != nil {
			t.Fatalf("ClaimGeneration: %v", err)
		}
		if _, err := store.AppendStreamEventFenced(ctx, adminstore.AppendStreamEventRequest{
			GenerationID: res.Generation.GenerationID, ExpectedEpoch: cl.GenerationEpoch, WorkerID: "w-hc",
			Kind: "started", PayloadJSON: `{"step":"run"}`, LeaseTTL: 20 * time.Second, NoProgressTTL: 20 * time.Second,
		}); err != nil {
			t.Fatalf("AppendStreamEventFenced: %v", err)
		}
		g, _ := store.GetGeneration(ctx, res.Generation.GenerationID)
		return g
	}
	postCancel := func(genID, tok string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/docqa/generations/"+genID+":cancel", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST :cancel: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// 1. Revoked JWT (auth_version bumped) on caller's own untouched running generation -> 401 TOKEN_REVOKED + DB failed/AUTHORIZATION_REVOKED + SSE woken
	g1 := mkRunning(971, "kb-http-a", "PG case 1")
	wakeCh, unsub := hub.Subscribe(g1.StreamID)
	defer unsub()
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 971`); err != nil {
		t.Fatalf("bump auth_version 971: %v", err)
	}
	code1, body1 := postCancel(g1.GenerationID, aliceTok)
	if code1 != http.StatusUnauthorized || !strings.Contains(body1, "TOKEN_REVOKED") {
		t.Fatalf("PG case 1 expected 401 TOKEN_REVOKED, got %d body=%s", code1, body1)
	}
	select {
	case <-wakeCh:
	case <-time.After(time.Second):
		t.Fatalf("PG case 1 expected SSE hub wake notification")
	}
	g1After, _ := store.GetGeneration(ctx, g1.GenerationID)
	if g1After.State != "failed" || g1After.ErrorCode == nil || *g1After.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("PG case 1 expected failed/AUTHORIZATION_REVOKED, got %+v", g1After)
	}
	_, evs1, hasTerm1, _ := store.FetchGenerationStreamSlice(ctx, g1.StreamID, 0)
	if !hasTerm1 || len(evs1) != 2 || evs1[1].Kind != "failed" {
		t.Fatalf("PG case 1 expected 1 terminal failed event, got %+v", evs1)
	}

	// 2. Deactivated user JWT on caller's own running generation -> 401 TOKEN_REVOKED + DB failed/AUTHORIZATION_REVOKED
	g2 := mkRunning(973, "kb-http-a", "PG case 2")
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET is_active = false WHERE id = 973`); err != nil {
		t.Fatalf("deactivate 973: %v", err)
	}
	code2, body2 := postCancel(g2.GenerationID, deactTok)
	if code2 != http.StatusUnauthorized || !strings.Contains(body2, "TOKEN_REVOKED") {
		t.Fatalf("PG case 2 expected 401 TOKEN_REVOKED, got %d body=%s", code2, body2)
	}
	g2After, _ := store.GetGeneration(ctx, g2.GenerationID)
	if g2After.State != "failed" || g2After.ErrorCode == nil || *g2After.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("PG case 2 expected failed/AUTHORIZATION_REVOKED, got %+v", g2After)
	}

	// 3. Revoked JWT on caller's own already-completed generation -> 401 TOKEN_REVOKED, completed preserved, 0 extra terminal events, 0 23505
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 1, is_active = true WHERE id = 971`); err != nil {
		t.Fatalf("reset 971: %v", err)
	}
	g3 := mkRunning(971, "kb-http-a", "PG case 3")
	if _, err := store.CompleteGenerationFenced(ctx, adminstore.CompleteGenerationRequest{
		GenerationID: g3.GenerationID, ExpectedEpoch: g3.GenerationEpoch, WorkerID: "w-hc",
		FinalAnswer: "ok", FinalCitationsJSON: "[]", RetentionTTL: 5 * time.Minute,
	}); err != nil {
		t.Fatalf("CompleteGenerationFenced: %v", err)
	}
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 971`); err != nil {
		t.Fatalf("bump auth_version 971 case 3: %v", err)
	}
	code3, body3 := postCancel(g3.GenerationID, aliceTok)
	if code3 != http.StatusUnauthorized || !strings.Contains(body3, "TOKEN_REVOKED") {
		t.Fatalf("PG case 3 expected 401 TOKEN_REVOKED, got %d body=%s", code3, body3)
	}
	g3After, _ := store.GetGeneration(ctx, g3.GenerationID)
	if g3After.State != "completed" {
		t.Fatalf("PG case 3 expected completed preserved, got %+v", g3After)
	}
	_, evs3, _, _ := store.FetchGenerationStreamSlice(ctx, g3.StreamID, 0)
	if len(evs3) != 2 || evs3[1].Kind != "completed" {
		t.Fatalf("PG case 3 expected 0 extra terminal events, got %+v", evs3)
	}

	// 4. Bob's revoked JWT against Alice's running generation -> 401 TOKEN_REVOKED, Alice row untouched running!
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 1 WHERE id = 971`); err != nil {
		t.Fatalf("reset 971 case 4: %v", err)
	}
	g4 := mkRunning(971, "kb-http-a", "PG case 4")
	if _, err := rawDB.ExecContext(ctx, `UPDATE public.admin_users SET auth_version = 2 WHERE id = 972`); err != nil {
		t.Fatalf("bump auth_version 972: %v", err)
	}
	code4, body4 := postCancel(g4.GenerationID, bobTok)
	if code4 != http.StatusUnauthorized || !strings.Contains(body4, "TOKEN_REVOKED") {
		t.Fatalf("PG case 4 expected 401 TOKEN_REVOKED, got %d body=%s", code4, body4)
	}
	g4After, _ := store.GetGeneration(ctx, g4.GenerationID)
	if g4After.State != "running" {
		t.Fatalf("PG case 4 Alice running row must stay running, got %+v", g4After)
	}

	// 5. Forged/invalid-signature JWT against Alice's running generation -> 401 INVALID_TOKEN, Alice row untouched!
	code5, body5 := postCancel(g4.GenerationID, forgedTok)
	if code5 != http.StatusUnauthorized || !strings.Contains(body5, "INVALID_TOKEN") {
		t.Fatalf("PG case 5 expected 401 INVALID_TOKEN, got %d body=%s", code5, body5)
	}
	g4After5, _ := store.GetGeneration(ctx, g4.GenerationID)
	if g4After5.State != "running" {
		t.Fatalf("PG case 5 Alice running row must stay running, got %+v", g4After5)
	}

	// 6. Active JWT lacking qa:ask permission -> 403, row untouched running!
	g6 := mkRunning(974, "kb-http-a", "PG case 6")
	code6, _ := postCancel(g6.GenerationID, noQATok)
	if code6 != http.StatusForbidden {
		t.Fatalf("PG case 6 expected 403 Forbidden, got %d", code6)
	}
	g6After, _ := store.GetGeneration(ctx, g6.GenerationID)
	if g6After.State != "running" {
		t.Fatalf("PG case 6 active user without qa:ask must stay running, got %+v", g6After)
	}
}
