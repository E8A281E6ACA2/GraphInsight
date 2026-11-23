package httpserver

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
)

type fakeGenHTTPStore struct {
	*scopeAwareFakeStore
	mu              sync.Mutex
	userIDBySub     map[string]int
	userKBs         map[string][]string
	generations     map[string]adminstore.DocQAGeneration
	byStream        map[string]string
	idemIndex       map[string]string
	eventsByStream  map[string][]adminstore.DocQAStreamEvent
	seqCounter      int
	revokedRuntime  map[int]bool
	fetchHook       func(streamID string, afterSeq int)
	verifyLiveHook  func()
	terminateErr    error
	terminatedCalls []string
}

func newFakeGenHTTPStore(t *testing.T) (*fakeGenHTTPStore, *scopeAwareFakeStore) {
	t.Helper()
	_, _, base, _ := testLifecycleMux(t, t.TempDir(), true)
	base.kbRows["kb-c"] = adminstore.KnowledgeBaseItem{ID: "kb-c", TenantID: "t-1", ProjectID: "p-1", Status: adminstore.KBStatusActive}
	st := &fakeGenHTTPStore{
		scopeAwareFakeStore: base,
		userIDBySub: map[string]int{
			"alice@example.com": 7,
			"bob@example.com":   8,
			"multi@example.com": 11,
			"noqa@example.com":  12,
		},
		userKBs: map[string][]string{
			"alice@example.com": {"kb-a"},
			"bob@example.com":   {"kb-b"},
			"multi@example.com": {"kb-a", "kb-b"},
		},
		generations:    make(map[string]adminstore.DocQAGeneration),
		byStream:       make(map[string]string),
		idemIndex:      make(map[string]string),
		eventsByStream: make(map[string][]adminstore.DocQAStreamEvent),
		revokedRuntime: make(map[int]bool),
	}
	return st, base
}

func (s *fakeGenHTTPStore) CheckPermission(_ context.Context, subject string, _ string, scopeMap map[string]string) (authz.CheckResult, error) {
	sub := strings.ToLower(strings.TrimSpace(subject))
	kbs, ok := s.userKBs[sub]
	if !ok || len(kbs) == 0 {
		return authz.CheckResult{Allowed: false, Reason: "no_role"}, nil
	}
	if reqKB := strings.TrimSpace(scopeMap["x-kb-id"]); reqKB != "" {
		found := false
		for _, kb := range kbs {
			if kb == reqKB {
				found = true
				break
			}
		}
		if !found {
			return authz.CheckResult{Allowed: false, Reason: "cross_kb_denied"}, nil
		}
	}
	return authz.CheckResult{
		Allowed:     true,
		User:        subject,
		UserID:      s.userIDBySub[sub],
		AuthVersion: 1,
		Reason:      "allow",
		Scope:       scopeMap,
	}, nil
}

func (s *fakeGenHTTPStore) CheckPermissionWithAuthVersion(ctx context.Context, subject string, permission string, scopeMap map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	if s.revokedUIDs[check.UID] || s.revokedRuntime[int(check.UID)] {
		return authz.CheckResult{}, authz.ErrTokenRevoked
	}
	return s.CheckPermission(ctx, subject, permission, scopeMap)
}

func (s *fakeGenHTTPStore) AuthorizedKBIDs(_ context.Context, subject string, _ ...string) ([]string, bool, error) {
	sub := strings.ToLower(strings.TrimSpace(subject))
	kbs := append([]string(nil), s.userKBs[sub]...)
	return kbs, false, nil
}

func (s *fakeGenHTTPStore) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, check adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	if s.revokedUIDs[check.UID] || s.revokedRuntime[int(check.UID)] {
		return nil, false, authz.ErrTokenRevoked
	}
	return s.AuthorizedKBIDs(ctx, subject, perms...)
}

func (s *fakeGenHTTPStore) VerifyPrincipalLiveAuth(_ context.Context, principalID int, _ *int64) error {
	s.mu.Lock()
	hook := s.verifyLiveHook
	s.mu.Unlock()
	if hook != nil {
		hook()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revokedRuntime[principalID] || s.revokedUIDs[int64(principalID)] {
		return adminstore.ErrAuthVersionRevoked
	}
	return nil
}

func (s *fakeGenHTTPStore) CreateOrGetGeneration(_ context.Context, req adminstore.CreateGenerationRequest) (adminstore.CreateGenerationResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revokedRuntime[req.PrincipalID] {
		return adminstore.CreateGenerationResult{}, adminstore.ErrAuthVersionRevoked
	}
	if strings.TrimSpace(req.KBID) == "" {
		return adminstore.CreateGenerationResult{}, adminstore.ErrGenerationScopeInvalid
	}
	fp := adminstore.ComputeGenerationRequestFingerprint(req.KBID, req.Question, req.TopK, req.ReasoningProfile, req.History)
	idemPtr := adminstore.NormalizeGenerationIdempotencyKey(req.IdempotencyKey)
	if !req.Regenerate && idemPtr != nil {
		k := fmt.Sprintf("%d::%s::%s", req.PrincipalID, req.KBID, *idemPtr)
		if existingID, ok := s.idemIndex[k]; ok {
			g := s.generations[existingID]
			if g.RequestFingerprint != fp {
				return adminstore.CreateGenerationResult{}, adminstore.ErrGenerationIdempotencyConflict
			}
			return adminstore.CreateGenerationResult{Generation: g, Replayed: true}, nil
		}
	}
	s.seqCounter++
	id := fmt.Sprintf("gen-http-%d", s.seqCounter)
	streamID := fmt.Sprintf("str-http-%d", s.seqCounter)
	attempt := 1
	var parentPtr *string
	if req.Regenerate && strings.TrimSpace(req.ParentGenerationID) != "" {
		parent, ok := s.generations[req.ParentGenerationID]
		if !ok {
			return adminstore.CreateGenerationResult{}, adminstore.ErrGenerationNotFound
		}
		if parent.PrincipalID != req.PrincipalID {
			return adminstore.CreateGenerationResult{}, adminstore.ErrGenerationForbidden
		}
		attempt = parent.Attempt + 1
		pid := parent.GenerationID
		parentPtr = &pid
	}
	now := time.Now().UTC()
	ret := now.Add(5 * time.Minute)
	g := adminstore.DocQAGeneration{
		GenerationID:       id,
		StreamID:           streamID,
		ParentGenerationID: parentPtr,
		Attempt:            attempt,
		IsRegenerate:       req.Regenerate,
		PrincipalID:        req.PrincipalID,
		AuthVersion:        1,
		KBID:               req.KBID,
		IdempotencyKey:     idemPtr,
		RequestFingerprint: fp,
		State:              "accepted",
		GenerationEpoch:    0,
		LastProgressAt:     now,
		NoProgressDeadline: now.Add(30 * time.Second),
		AbsoluteDeadline:   now.Add(2 * time.Minute),
		RetentionUntil:     &ret,
		MinAvailableSeq:    1,
		CreatedAt:          now,
		UpdatedAt:          now,
	}
	s.generations[id] = g
	s.byStream[streamID] = id
	if !req.Regenerate && idemPtr != nil {
		k := fmt.Sprintf("%d::%s::%s", req.PrincipalID, req.KBID, *idemPtr)
		s.idemIndex[k] = id
	}
	return adminstore.CreateGenerationResult{Generation: g, Replayed: false}, nil
}

func (s *fakeGenHTTPStore) GetGeneration(_ context.Context, generationID string) (adminstore.DocQAGeneration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.generations[generationID]
	if !ok {
		return adminstore.DocQAGeneration{}, adminstore.ErrGenerationNotFound
	}
	return g, nil
}

func (s *fakeGenHTTPStore) CancelGeneration(_ context.Context, req adminstore.CancelGenerationRequest) (adminstore.DocQAGeneration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g, ok := s.generations[req.GenerationID]
	if !ok {
		return adminstore.DocQAGeneration{}, adminstore.ErrGenerationNotFound
	}
	if g.PrincipalID != req.CallerPrincipalID {
		return adminstore.DocQAGeneration{}, adminstore.ErrGenerationForbidden
	}
	if req.ExpectedKBID != "" && req.ExpectedKBID != g.KBID {
		return adminstore.DocQAGeneration{}, adminstore.ErrGenerationCrossScope
	}
	revoked := s.revokedRuntime[req.CallerPrincipalID] ||
		s.revokedUIDs[int64(req.CallerPrincipalID)] ||
		(req.ExpectedAuthVer != nil && *req.ExpectedAuthVer != g.AuthVersion) ||
		(req.RequireAuthVersion && (req.ExpectedAuthVer == nil || *req.ExpectedAuthVer < 1))
	if revoked {
		if g.State == "accepted" || g.State == "running" {
			g.State = "failed"
			code := "AUTHORIZATION_REVOKED"
			msg := "principal authorization revoked before cancel"
			g.ErrorCode = &code
			g.ErrorMessage = &msg
			g.GenerationEpoch++
			now := time.Now().UTC()
			g.FinishedAt = &now
			s.generations[req.GenerationID] = g
			hasTerm := false
			for _, ev := range s.eventsByStream[g.StreamID] {
				if ev.Kind == "completed" || ev.Kind == "failed" || ev.Kind == "cancelled" {
					hasTerm = true
				}
			}
			if !hasTerm {
				nextSeq := len(s.eventsByStream[g.StreamID]) + 1
				s.eventsByStream[g.StreamID] = append(s.eventsByStream[g.StreamID], adminstore.DocQAStreamEvent{
					ID: int64(nextSeq), GenerationID: g.GenerationID, StreamID: g.StreamID,
					Seq: nextSeq, Kind: "failed",
					PayloadJSON:     `{"error_code":"AUTHORIZATION_REVOKED","message":"principal authorization revoked before cancel"}`,
					GenerationEpoch: g.GenerationEpoch,
				})
			}
			return g, adminstore.ErrAuthVersionRevoked
		}
		return adminstore.DocQAGeneration{}, adminstore.ErrAuthVersionRevoked
	}
	if req.TerminateRevokedOnly {
		return g, nil
	}
	if g.State == "accepted" || g.State == "running" {
		g.State = "cancelled"
		now := time.Now().UTC()
		g.FinishedAt = &now
		s.generations[req.GenerationID] = g
		nextSeq := len(s.eventsByStream[g.StreamID]) + 1
		s.eventsByStream[g.StreamID] = append(s.eventsByStream[g.StreamID], adminstore.DocQAStreamEvent{
			ID: int64(nextSeq), GenerationID: g.GenerationID, StreamID: g.StreamID,
			Seq: nextSeq, Kind: "cancelled", PayloadJSON: `{"reason":"user_cancelled"}`, GenerationEpoch: g.GenerationEpoch,
		})
	}
	return g, nil
}

func (s *fakeGenHTTPStore) CheckStreamReplayAfterCursor(_ context.Context, req adminstore.ReplayCheckRequest) (adminstore.ReplayCheckResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.revokedRuntime[req.CallerPrincipalID] {
		return adminstore.ReplayCheckResult{}, adminstore.ErrAuthVersionRevoked
	}
	if req.LastSeq < 0 {
		return adminstore.ReplayCheckResult{}, adminstore.ErrInvalidLastSeq
	}
	g, ok := s.generations[req.GenerationID]
	if !ok {
		return adminstore.ReplayCheckResult{}, adminstore.ErrGenerationNotFound
	}
	if g.PrincipalID != req.CallerPrincipalID {
		return adminstore.ReplayCheckResult{}, adminstore.ErrGenerationForbidden
	}
	if req.ExpectedKBID != "" && req.ExpectedKBID != g.KBID {
		return adminstore.ReplayCheckResult{}, adminstore.ErrGenerationCrossScope
	}
	// 4. Retention/truncation BEFORE > high_water (`BLOCKER-10A-01`)
	if (g.RetentionUntil != nil && !time.Now().UTC().Before(*g.RetentionUntil)) || req.LastSeq < g.MinAvailableSeq-1 {
		return adminstore.ReplayCheckResult{}, adminstore.ErrStreamExpired
	}
	evs := s.eventsByStream[g.StreamID]
	highWater := 0
	hasTerm := false
	for _, ev := range evs {
		if !ev.Quarantined {
			if ev.Seq > highWater {
				highWater = ev.Seq
			}
			if ev.Kind == "completed" || ev.Kind == "failed" || ev.Kind == "cancelled" {
				hasTerm = true
			}
		}
	}
	if req.LastSeq > highWater {
		return adminstore.ReplayCheckResult{}, adminstore.ErrInvalidLastSeq
	}
	return adminstore.ReplayCheckResult{
		Generation:    g,
		HighWaterSeq:  highWater,
		HasTerminalEv: hasTerm,
	}, nil
}

func (s *fakeGenHTTPStore) FetchGenerationStreamSlice(_ context.Context, streamID string, afterSeq int) (adminstore.DocQAGeneration, []adminstore.DocQAStreamEvent, bool, error) {
	if s.fetchHook != nil {
		s.fetchHook(streamID, afterSeq)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	genID, ok := s.byStream[streamID]
	if !ok {
		return adminstore.DocQAGeneration{}, nil, false, adminstore.ErrGenerationNotFound
	}
	g := s.generations[genID]
	var out []adminstore.DocQAStreamEvent
	hasTerm := false
	for _, ev := range s.eventsByStream[streamID] {
		if ev.Quarantined {
			continue
		}
		if ev.Kind == "completed" || ev.Kind == "failed" || ev.Kind == "cancelled" {
			hasTerm = true
		}
		if ev.Seq > afterSeq {
			out = append(out, ev)
		}
	}
	return g, out, hasTerm, nil
}

func (s *fakeGenHTTPStore) TerminateRevokedGeneration(_ context.Context, _ int, generationID string, quarantineAfterSeq *int) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.terminateErr != nil {
		return nil, s.terminateErr
	}
	s.terminatedCalls = append(s.terminatedCalls, generationID)
	g, ok := s.generations[generationID]
	if !ok || (g.State != "accepted" && g.State != "running") {
		return nil, nil
	}
	g.State = "failed"
	code := "AUTHORIZATION_REVOKED"
	g.ErrorCode = &code
	g.GenerationEpoch++
	s.generations[generationID] = g
	if quarantineAfterSeq != nil {
		evs := s.eventsByStream[g.StreamID]
		for i := range evs {
			if evs[i].Seq > *quarantineAfterSeq && evs[i].Kind != "completed" && evs[i].Kind != "failed" && evs[i].Kind != "cancelled" {
				evs[i].Quarantined = true
			}
		}
		s.eventsByStream[g.StreamID] = evs
	}
	hasTerm := false
	maxSeq := 0
	for _, ev := range s.eventsByStream[g.StreamID] {
		if ev.Seq > maxSeq {
			maxSeq = ev.Seq
		}
		if ev.Kind == "completed" || ev.Kind == "failed" || ev.Kind == "cancelled" {
			hasTerm = true
		}
	}
	if !hasTerm {
		nextSeq := maxSeq + 1
		s.eventsByStream[g.StreamID] = append(s.eventsByStream[g.StreamID], adminstore.DocQAStreamEvent{
			ID: int64(nextSeq), GenerationID: g.GenerationID, StreamID: g.StreamID,
			Seq: nextSeq, Kind: "failed",
			PayloadJSON:     `{"error_code":"AUTHORIZATION_REVOKED","message":"authorization revoked mid-generation"}`,
			GenerationEpoch: g.GenerationEpoch,
		})
	}
	return []string{generationID}, nil
}

func (s *fakeGenHTTPStore) pushEvent(genID string, kind string, payloadJSON string, nextState string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.generations[genID]
	seq := len(s.eventsByStream[g.StreamID]) + 1
	s.eventsByStream[g.StreamID] = append(s.eventsByStream[g.StreamID], adminstore.DocQAStreamEvent{
		ID: int64(seq), GenerationID: genID, StreamID: g.StreamID,
		Seq: seq, Kind: kind, PayloadJSON: payloadJSON, GenerationEpoch: 1,
	})
	if nextState != "" {
		g.State = nextState
		s.generations[genID] = g
	}
}

func TestNativeDocQAGenerationLifecycleAndReplayMatrix(t *testing.T) {
	t.Parallel()
	st, base := newFakeGenHTTPStore(t)
	_, cfg, _, _ := testLifecycleMux(t, t.TempDir(), true)
	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()
	guard := newBusinessPermissionGuard(cfg, logger, st)
	registerNativeDocQAGenerationRoutes(mux, logger, guard, st, st, st, hub, GenerationSSEOptions{
		MaxQueueSize: 16,
		PollInterval: 5 * time.Millisecond,
		PermitTTL:    30 * time.Second,
	})

	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "bob@example.com", 8, 1, cfg.AdminSecretKey)
	multiTok := issueVersionedTestJWT(t, "multi@example.com", 11, 1, cfg.AdminSecretKey)

	doJSON := func(method, path, tok string, body interface{}, hdrs map[string]string) *httptest.ResponseRecorder {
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
		mux.ServeHTTP(rec, req)
		return rec
	}

	// Multi-KB user without explicit KB -> 400 SCOPE_INVALID (or MULTI_KB check)
	rec := doJSON(http.MethodPost, "/api/v1/docqa/generations", multiTok, map[string]interface{}{"question": "q?"}, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on multi-KB missing kb_id, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Create 201 -> replay 200 -> conflict 409 -> blank idem not deduplicated -> regenerate lineage
	rec = doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "What is A?", "kb_id": "kb-a", "idempotency_key": "  idem-1 ",
	}, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 create, got %d body=%s", rec.Code, rec.Body.String())
	}
	var createEnvelope struct {
		Data struct {
			GenerationID string `json:"generation_id"`
			StreamID     string `json:"stream_id"`
			Attempt      int    `json:"attempt"`
			Replayed     bool   `json:"replayed"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createEnvelope); err != nil {
		t.Fatalf("decode create response: %v", err)
	}
	gen1ID := createEnvelope.Data.GenerationID
	if gen1ID == "" || createEnvelope.Data.Attempt != 1 || createEnvelope.Data.Replayed {
		t.Fatalf("unexpected create payload: %+v", createEnvelope.Data)
	}

	rec = doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "What is A?", "kb_id": "kb-a", "idempotency_key": "idem-1",
	}, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"replayed":true`) {
		t.Fatalf("expected 200 idempotent replay, got %d body=%s", rec.Code, rec.Body.String())
	}

	rec = doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "Different question", "kb_id": "kb-a", "idempotency_key": "idem-1",
	}, nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "IDEMPOTENCY_CONFLICT") {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Blank idempotency_key never deduplicates
	recBlank1 := doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "Blank Q", "kb_id": "kb-a", "idempotency_key": "   ",
	}, nil)
	recBlank2 := doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "Blank Q", "kb_id": "kb-a", "idempotency_key": "",
	}, nil)
	if recBlank1.Code != http.StatusCreated || recBlank2.Code != http.StatusCreated || recBlank1.Body.String() == recBlank2.Body.String() {
		t.Fatalf("blank idempotency keys must create distinct rows")
	}

	// Regenerate lineage
	rec = doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "What is A?", "kb_id": "kb-a", "regenerate": true, "parent_generation_id": gen1ID,
	}, nil)
	if rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), `"attempt":2`) || !strings.Contains(rec.Body.String(), `"is_regenerate":true`) {
		t.Fatalf("expected 201 regenerate attempt=2, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Cross-principal 403 + KB cross-scope 400 + missing 404
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID, bobTok, nil, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on bob GET, got %d", r.Code)
	}
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID, aliceTok, nil, map[string]string{"X-KB-ID": "kb-b"}); r.Code != http.StatusForbidden && r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400/403 on mismatching X-KB-ID, got %d", r.Code)
	}
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/gen-does-not-exist", aliceTok, nil, nil); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 NOT_FOUND, got %d", r.Code)
	}

	// BLOCKER-10A-01 exact replay error order on GET /events:
	// syntactic last_seq=abc -> 400 INVALID_LAST_SEQ EVEN ON NON-EXISTENT generation
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/gen-missing/events?last_seq=abc", aliceTok, nil, nil); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "INVALID_LAST_SEQ") {
		t.Fatalf("expected 400 INVALID_LAST_SEQ before 404, got %d body=%s", r.Code, r.Body.String())
	}
	// Negative last_seq -> 400 INVALID_LAST_SEQ
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=-1", aliceTok, nil, nil); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "INVALID_LAST_SEQ") {
		t.Fatalf("expected 400 INVALID_LAST_SEQ for -1, got %d", r.Code)
	}
	// Multi-KB caller mismatch X-KB-ID -> 400 KB_CROSS_SCOPE before 410/400 high_water
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=99", multiTok, nil, nil); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 FORBIDDEN on other owner, got %d", r.Code)
	}
	// Ownership check passes; Seed 2 events & expire retention -> last_seq=99 must return 410 STREAM_EXPIRED (BEFORE > high_water 400!)
	st.pushEvent(gen1ID, "started", `{"step":"init"}`, "running")
	st.pushEvent(gen1ID, "text_delta", `{"delta":"hi"}`, "running")
	st.mu.Lock()
	g1 := st.generations[gen1ID]
	past := time.Now().UTC().Add(-1 * time.Minute)
	g1.RetentionUntil = &past
	st.generations[gen1ID] = g1
	st.mu.Unlock()
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=99", aliceTok, nil, nil); r.Code != http.StatusGone || !strings.Contains(r.Body.String(), "STREAM_EXPIRED") {
		t.Fatalf("expected 410 STREAM_EXPIRED before last_seq>high_water, got %d body=%s", r.Code, r.Body.String())
	}
	// Restore retention, test last_seq=99 -> 400 INVALID_LAST_SEQ (> high_water=2)
	st.mu.Lock()
	future := time.Now().UTC().Add(5 * time.Minute)
	g1.RetentionUntil = &future
	st.generations[gen1ID] = g1
	st.mu.Unlock()
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=99", aliceTok, nil, nil); r.Code != http.StatusBadRequest || !strings.Contains(r.Body.String(), "INVALID_LAST_SEQ") {
		t.Fatalf("expected 400 INVALID_LAST_SEQ when last_seq > high_water, got %d body=%s", r.Code, r.Body.String())
	}

	// Terminal state missing terminal event -> 500 STREAM_INTEGRITY_ERROR
	st.mu.Lock()
	g1.State = "completed"
	st.generations[gen1ID] = g1
	st.mu.Unlock()
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/"+gen1ID+"/events?last_seq=0", aliceTok, nil, nil); r.Code != http.StatusInternalServerError || !strings.Contains(r.Body.String(), "STREAM_INTEGRITY_ERROR") {
		t.Fatalf("expected 500 STREAM_INTEGRITY_ERROR, got %d body=%s", r.Code, r.Body.String())
	}

	// Cancel running generation -> persists cancelled terminal event & terminates
	rec2 := doJSON(http.MethodPost, "/api/v1/docqa/generations", aliceTok, map[string]interface{}{
		"question": "Cancel me", "kb_id": "kb-a",
	}, nil)
	var env2 struct{ Data struct{ GenerationID string `json:"generation_id"` } `json:"data"` }
	_ = json.Unmarshal(rec2.Body.Bytes(), &env2)
	cancelRec := doJSON(http.MethodPost, "/api/v1/docqa/generations/"+env2.Data.GenerationID+":cancel", aliceTok, nil, nil)
	if cancelRec.Code != http.StatusOK || !strings.Contains(cancelRec.Body.String(), `"state":"cancelled"`) {
		t.Fatalf("expected 200 state=cancelled, got %d body=%s", cancelRec.Code, cancelRec.Body.String())
	}

	// Revoked principal -> 401 TOKEN_REVOKED before all checks
	base.revokedUIDs[7] = true
	if r := doJSON(http.MethodGet, "/api/v1/docqa/generations/gen-missing/events?last_seq=abc", aliceTok, nil, nil); r.Code != http.StatusUnauthorized || !strings.Contains(r.Body.String(), "TOKEN_REVOKED") {
		t.Fatalf("expected 401 TOKEN_REVOKED first, got %d body=%s", r.Code, r.Body.String())
	}
}

func TestGenerationSSEMissedNotifySlowClientAndPermitCutoff(t *testing.T) {
	t.Parallel()
	st, _ := newFakeGenHTTPStore(t)
	_, cfg, _, _ := testLifecycleMux(t, t.TempDir(), true)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()
	guard := newBusinessPermissionGuard(cfg, logger, st)

	var clockMu sync.Mutex
	curTime := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		clockMu.Lock()
		defer clockMu.Unlock()
		return curTime
	}

	mux := http.NewServeMux()
	registerNativeDocQAGenerationRoutes(mux, logger, guard, st, st, st, hub, GenerationSSEOptions{
		MaxQueueSize: 2,
		PollInterval: 500 * time.Millisecond, // Long poll interval proves missed-notify rescan handles seq 6 WITHOUT waiting for poll!
		PermitTTL:    100 * time.Millisecond,
		NowFn:        nowFn,
	})
	srv := httptest.NewServer(Trace(RequestLogging(logger, mux)))
	defer srv.Close()

	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)

	// 1. Missed-notification rescan: seq 1..5 exist during CheckStreamReplayAfterCursor;
	// seq 6 + completed arrive BEFORE FetchGenerationStreamSlice inside rescan()!
	resCreate, err := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Q",
	})
	if err != nil {
		t.Fatalf("CreateOrGetGeneration: %v", err)
	}
	genMissed := resCreate.Generation
	for i := 1; i <= 5; i++ {
		st.pushEvent(genMissed.GenerationID, "text_delta", fmt.Sprintf(`{"seq":%d}`, i), "running")
	}
	injected := false
	st.fetchHook = func(streamID string, _ int) {
		if streamID == genMissed.StreamID && !injected {
			injected = true
			// Notify skipped on purpose — immediate post-Subscribe rescan must pick up seq 6 & completed!
			st.pushEvent(genMissed.GenerationID, "completed", `{"answer":"done6"}`, "completed")
		}
	}

	req, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+genMissed.GenerationID+"/events?last_seq=4", nil)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("SSE request: %v", err)
	}
	rawSSE, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	st.fetchHook = nil
	bodyStr := string(rawSSE)
	if !strings.Contains(bodyStr, "id: 5\n") || !strings.Contains(bodyStr, "id: 6\n") || !strings.Contains(bodyStr, "event: completed\n") || strings.Contains(bodyStr, "id: 4\n") {
		t.Fatalf("expected immediate rescan delivering seq 5..6 without seq 4 or poll delay, got:\n%s", bodyStr)
	}

	// 2. Bounded slow-client queue (MaxQueueSize=2) disconnects cleanly on >2 pending events
	resSlow, _ := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Slow",
	})
	genSlow := resSlow.Generation
	for i := 1; i <= 6; i++ {
		st.pushEvent(genSlow.GenerationID, "text_delta", fmt.Sprintf(`{"i":%d}`, i), "running")
	}
	st.pushEvent(genSlow.GenerationID, "completed", `{"answer":"slow-done"}`, "completed")
	// Inject 7 frames directly into rescan while reader reads only after opening -> queue capacity 2 overflows!
	reqSlow, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+genSlow.GenerationID+"/events?last_seq=0", nil)
	reqSlow.Header.Set("Authorization", "Bearer "+aliceTok)
	respSlow, err := http.DefaultClient.Do(reqSlow)
	if err != nil {
		t.Fatalf("slow SSE req: %v", err)
	}
	slowBytes, _ := io.ReadAll(respSlow.Body)
	_ = respSlow.Body.Close()
	if strings.Contains(string(slowBytes), "event: completed\n") {
		t.Fatalf("expected slow queue overflow B=2 to terminate connection BEFORE full 7-event stream completed, got:\n%s", string(slowBytes))
	}

	// 3. SenderPermit expiry + mid-stream auth_version revocation cuts off SSE promptly
	resRev, _ := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Revoke",
	})
	genRev := resRev.Generation
	st.pushEvent(genRev.GenerationID, "started", `{"step":"ok"}`, "running")

	reqRev, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+genRev.GenerationID+"/events?last_seq=0", nil)
	reqRev.Header.Set("Authorization", "Bearer "+aliceTok)
	respRev, err := http.DefaultClient.Do(reqRev)
	if err != nil {
		t.Fatalf("revoke SSE req: %v", err)
	}
	defer respRev.Body.Close()
	sc := bufio.NewScanner(respRev.Body)
	gotStarted := false
	for sc.Scan() {
		if sc.Text() == "event: started" {
			gotStarted = true
			break
		}
	}
	if !gotStarted {
		t.Fatalf("expected initial started event before revocation")
	}
	// Advance clock past PermitTTL -> next rescan/frame cuts off cleanly without waiting for server idle!
	clockMu.Lock()
	curTime = curTime.Add(200 * time.Millisecond)
	clockMu.Unlock()
	hub.Notify(genRev.StreamID)
	restBytes, _ := io.ReadAll(respRev.Body)
	if strings.Contains(string(restBytes), "text_delta") {
		t.Fatalf("unexpected delta after SenderPermit expiry: %s", string(restBytes))
	}
}


func TestGenerationSSERevocationEmitsPersistedFailedNotSyntheticError(t *testing.T) {
	t.Parallel()

	// A. Rescan-path mid-stream revocation emits persisted `id: 2\nevent: failed` (never `event: error`)
	st, _ := newFakeGenHTTPStore(t)
	_, cfg, _, _ := testLifecycleMux(t, t.TempDir(), true)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()
	guard := newBusinessPermissionGuard(cfg, logger, st)
	mux := http.NewServeMux()
	registerNativeDocQAGenerationRoutes(mux, logger, guard, st, st, st, hub, GenerationSSEOptions{
		MaxQueueSize: 16,
		PollInterval: 500 * time.Millisecond,
		PermitTTL:    30 * time.Second,
	})
	srv := httptest.NewServer(Trace(RequestLogging(logger, mux)))
	defer srv.Close()
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)

	res1, _ := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Rescan revoke",
	})
	g1 := res1.Generation
	st.pushEvent(g1.GenerationID, "started", `{"step":"init"}`, "running")
	req1, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+g1.GenerationID+"/events?last_seq=0", nil)
	req1.Header.Set("Authorization", "Bearer "+aliceTok)
	resp1, err := http.DefaultClient.Do(req1)
	if err != nil {
		t.Fatalf("SSE open: %v", err)
	}
	sc1 := bufio.NewScanner(resp1.Body)
	seenStart := false
	for sc1.Scan() {
		if sc1.Text() == "event: started" {
			seenStart = true
			break
		}
	}
	if !seenStart {
		t.Fatalf("expected started frame")
	}
	st.mu.Lock()
	st.revokedRuntime[7] = true
	st.mu.Unlock()
	hub.Notify(g1.StreamID)
	rest1, _ := io.ReadAll(resp1.Body)
	_ = resp1.Body.Close()
	s1 := string(rest1)
	if !strings.Contains(s1, "id: 2\n") || !strings.Contains(s1, "event: failed\n") || !strings.Contains(s1, "AUTHORIZATION_REVOKED") || strings.Contains(s1, "event: error\n") {
		t.Fatalf("expected persisted id:2 event:failed AUTHORIZATION_REVOKED without event:error, got:\n%s", s1)
	}

	// B. Writer-loop cutoff: seq 1 (started) + seq 2 (text_delta) queued in frameCh;
	// revocation hits right before writer sends seq 2 -> seq 2 quarantined & dropped, persisted id: 3 event: failed emitted!
	st.mu.Lock()
	st.revokedRuntime[7] = false
	st.mu.Unlock()
	res2, _ := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Writer cutoff revoke",
	})
	g2 := res2.Generation
	st.pushEvent(g2.GenerationID, "started", `{"step":"ok"}`, "running")
	st.pushEvent(g2.GenerationID, "text_delta", `{"delta":"SECRET_POST_REVOKE"}`, "running")

	var calls atomic.Int32
	st.verifyLiveHook = func() {
		if calls.Add(1) == 4 { // 1=resolveLiveCaller, 2=rescan, 3=writer seq1, 4=writer seq2!
			st.mu.Lock()
			st.revokedRuntime[7] = true
			st.mu.Unlock()
		}
	}
	req2, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+g2.GenerationID+"/events?last_seq=0", nil)
	req2.Header.Set("Authorization", "Bearer "+aliceTok)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatalf("SSE open g2: %v", err)
	}
	body2, _ := io.ReadAll(resp2.Body)
	_ = resp2.Body.Close()
	st.verifyLiveHook = nil
	s2 := string(body2)
	if !strings.Contains(s2, "id: 1\nevent: started\n") || strings.Contains(s2, "SECRET_POST_REVOKE") || !strings.Contains(s2, "id: 3\nevent: failed\n") || !strings.Contains(s2, "AUTHORIZATION_REVOKED") || strings.Contains(s2, "event: error\n") {
		t.Fatalf("writer cutoff failed to drop/quarantine seq 2 and emit persisted seq 3 failed, got:\n%s", s2)
	}

	// C. DB failure during TerminateRevokedGeneration fails closed (0 fake AUTHORIZATION_REVOKED frames!)
	st.mu.Lock()
	st.revokedRuntime[7] = false
	st.terminateErr = errors.New("simulated db failure")
	st.mu.Unlock()
	res3, _ := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
		PrincipalID: 7, KBID: "kb-a", Question: "Fail closed revoke",
	})
	g3 := res3.Generation
	st.pushEvent(g3.GenerationID, "started", `{"step":"ok"}`, "running")
	st.pushEvent(g3.GenerationID, "text_delta", `{"delta":"NEVER_SEND"}`, "running")
	calls.Store(0)
	st.verifyLiveHook = func() {
		if calls.Add(1) == 4 {
			st.mu.Lock()
			st.revokedRuntime[7] = true
			st.mu.Unlock()
		}
	}
	req3, _ := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/docqa/generations/"+g3.GenerationID+"/events?last_seq=0", nil)
	req3.Header.Set("Authorization", "Bearer "+aliceTok)
	resp3, err := http.DefaultClient.Do(req3)
	if err != nil {
		t.Fatalf("SSE open g3: %v", err)
	}
	body3, _ := io.ReadAll(resp3.Body)
	_ = resp3.Body.Close()
	st.verifyLiveHook = nil
	s3 := string(body3)
	if strings.Contains(s3, "NEVER_SEND") || strings.Contains(s3, "AUTHORIZATION_REVOKED") {
		t.Fatalf("expected fail-closed stream drop without fake AUTHORIZATION_REVOKED on DB termination failure, got:\n%s", s3)
	}
}


func TestHTTPCancelRevokedJWTMatrix6Cases(t *testing.T) {
	t.Parallel()
	st, base := newFakeGenHTTPStore(t)
	_, cfg, _, _ := testLifecycleMux(t, t.TempDir(), true)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	hub := newGenerationStreamHub()
	guard := newBusinessPermissionGuard(cfg, logger, st)
	mux := http.NewServeMux()
	registerNativeDocQAGenerationRoutes(mux, logger, guard, st, st, st, hub, GenerationSSEOptions{
		MaxQueueSize: 16,
		PollInterval: 10 * time.Millisecond,
		PermitTTL:    30 * time.Second,
	})
	srv := httptest.NewServer(Trace(RequestLogging(logger, mux)))
	defer srv.Close()

	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "bob@example.com", 8, 1, cfg.AdminSecretKey)
	noQATok := issueVersionedTestJWT(t, "noqa@example.com", 12, 1, cfg.AdminSecretKey)
	forgedTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, "wrong-signing-secret")

	mkRunning := func(ownerID int, kbID string, q string) adminstore.DocQAGeneration {
		res, err := st.CreateOrGetGeneration(context.Background(), adminstore.CreateGenerationRequest{
			PrincipalID: ownerID, KBID: kbID, Question: q,
		})
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		st.pushEvent(res.Generation.GenerationID, "started", `{"step":"run"}`, "running")
		g, _ := st.GetGeneration(context.Background(), res.Generation.GenerationID)
		return g
	}
	postCancel := func(genID, tok string) (int, string) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/v1/docqa/generations/"+genID+":cancel", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("post cancel: %v", err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	// 1. Revoked JWT (auth_version bumped) on caller's own untouched running generation (+ SSE wake!)
	g1 := mkRunning(7, "kb-a", "case1")
	wakeCh, unsub := hub.Subscribe(g1.StreamID)
	defer unsub()
	st.mu.Lock()
	st.revokedRuntime[7] = true
	st.mu.Unlock()
	code1, body1 := postCancel(g1.GenerationID, aliceTok)
	if code1 != http.StatusUnauthorized || !strings.Contains(body1, "TOKEN_REVOKED") {
		t.Fatalf("case 1 expected 401 TOKEN_REVOKED, got %d body=%s", code1, body1)
	}
	select {
	case <-wakeCh:
	case <-time.After(time.Second):
		t.Fatalf("expected SSE hub wake notification on HTTP revoked cancel")
	}
	g1After, _ := st.GetGeneration(context.Background(), g1.GenerationID)
	if g1After.State != "failed" || g1After.ErrorCode == nil || *g1After.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("case 1 expected failed/AUTHORIZATION_REVOKED, got %+v", g1After)
	}
	_, evs1, _, _ := st.FetchGenerationStreamSlice(context.Background(), g1.StreamID, 0)
	if len(evs1) != 2 || evs1[1].Kind != "failed" {
		t.Fatalf("case 1 expected 1 terminal failed event, got %+v", evs1)
	}

	// 2. Deactivated user JWT on caller's own running generation
	st.mu.Lock()
	st.revokedRuntime[7] = false
	base.revokedUIDs[7] = false
	st.mu.Unlock()
	g2 := mkRunning(7, "kb-a", "case2")
	st.mu.Lock()
	base.revokedUIDs[7] = true
	st.mu.Unlock()
	code2, body2 := postCancel(g2.GenerationID, aliceTok)
	if code2 != http.StatusUnauthorized || !strings.Contains(body2, "TOKEN_REVOKED") {
		t.Fatalf("case 2 expected 401 TOKEN_REVOKED, got %d body=%s", code2, body2)
	}
	g2After, _ := st.GetGeneration(context.Background(), g2.GenerationID)
	if g2After.State != "failed" || g2After.ErrorCode == nil || *g2After.ErrorCode != "AUTHORIZATION_REVOKED" {
		t.Fatalf("case 2 expected failed/AUTHORIZATION_REVOKED, got %+v", g2After)
	}

	// 3. Revoked JWT on caller's own already-completed generation -> 401 TOKEN_REVOKED, completed preserved
	st.mu.Lock()
	base.revokedUIDs[7] = false
	st.mu.Unlock()
	g3 := mkRunning(7, "kb-a", "case3")
	st.pushEvent(g3.GenerationID, "completed", `{"answer":"done"}`, "completed")
	st.mu.Lock()
	st.revokedRuntime[7] = true
	st.mu.Unlock()
	code3, body3 := postCancel(g3.GenerationID, aliceTok)
	if code3 != http.StatusUnauthorized || !strings.Contains(body3, "TOKEN_REVOKED") {
		t.Fatalf("case 3 expected 401 TOKEN_REVOKED, got %d body=%s", code3, body3)
	}
	g3After, _ := st.GetGeneration(context.Background(), g3.GenerationID)
	if g3After.State != "completed" {
		t.Fatalf("case 3 expected completed preserved, got %+v", g3After)
	}
	_, evs3, _, _ := st.FetchGenerationStreamSlice(context.Background(), g3.StreamID, 0)
	if len(evs3) != 2 || evs3[1].Kind != "completed" {
		t.Fatalf("case 3 expected 0 extra terminal events, got %+v", evs3)
	}

	// 4. Bob's revoked JWT against Alice's running generation -> 401 TOKEN_REVOKED, Alice row untouched running!
	st.mu.Lock()
	st.revokedRuntime[7] = false
	st.revokedRuntime[8] = true
	st.mu.Unlock()
	g4 := mkRunning(7, "kb-a", "case4")
	code4, body4 := postCancel(g4.GenerationID, bobTok)
	if code4 != http.StatusUnauthorized || !strings.Contains(body4, "TOKEN_REVOKED") {
		t.Fatalf("case 4 expected 401 TOKEN_REVOKED, got %d body=%s", code4, body4)
	}
	g4After, _ := st.GetGeneration(context.Background(), g4.GenerationID)
	if g4After.State != "running" {
		t.Fatalf("case 4 Alice running row must stay running, got %+v", g4After)
	}

	// 5. Forged/invalid-signature JWT against Alice's running generation -> 401 INVALID_TOKEN, Alice row untouched!
	code5, body5 := postCancel(g4.GenerationID, forgedTok)
	if code5 != http.StatusUnauthorized || !strings.Contains(body5, "INVALID_TOKEN") {
		t.Fatalf("case 5 expected 401 INVALID_TOKEN, got %d body=%s", code5, body5)
	}
	g4After5, _ := st.GetGeneration(context.Background(), g4.GenerationID)
	if g4After5.State != "running" {
		t.Fatalf("case 5 Alice running row must stay running, got %+v", g4After5)
	}

	// 6. Active JWT lacking qa:ask permission -> 403, row untouched running!
	g6 := mkRunning(12, "kb-a", "case6")
	code6, _ := postCancel(g6.GenerationID, noQATok)
	if code6 != http.StatusForbidden {
		t.Fatalf("case 6 expected 403 Forbidden, got %d", code6)
	}
	g6After, _ := st.GetGeneration(context.Background(), g6.GenerationID)
	if g6After.State != "running" {
		t.Fatalf("case 6 active user without qa:ask must NOT modify generation, got %+v", g6After)
	}
}
