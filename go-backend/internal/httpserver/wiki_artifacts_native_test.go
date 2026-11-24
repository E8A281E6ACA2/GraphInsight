package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

type fakeStage21Store struct {
	mu           sync.Mutex
	writeFreeze  bool
	pages        map[string]adminstore.WikiPageRecord
	artifacts    map[string]adminstore.GeneratedArtifactRecord
	automations  map[string]adminstore.AIAutomationRecord
	runs         map[string]adminstore.AutomationRunRecord
	leaseHeldFor map[string]bool
	seq          int
}

func newFakeStage21Store() *fakeStage21Store {
	return &fakeStage21Store{
		pages:        make(map[string]adminstore.WikiPageRecord),
		artifacts:    make(map[string]adminstore.GeneratedArtifactRecord),
		automations:  make(map[string]adminstore.AIAutomationRecord),
		runs:         make(map[string]adminstore.AutomationRunRecord),
		leaseHeldFor: make(map[string]bool),
	}
}

func (f *fakeStage21Store) CheckOpsWriteAllowed(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (f *fakeStage21Store) GetOpsProtocolStatus(_ context.Context) (adminstore.OpsProtocolStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return adminstore.OpsProtocolStatus{WriteFreeze: f.writeFreeze}, nil
}

func (f *fakeStage21Store) ListWikiPages(_ context.Context, kbID string) ([]adminstore.WikiPageRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.WikiPageRecord
	for _, p := range f.pages {
		if p.KBID == kbID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeStage21Store) GetWikiPage(_ context.Context, kbID, pageUID string) (adminstore.WikiPageRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.pages[kbID+"::"+pageUID]
	if !ok {
		return adminstore.WikiPageRecord{}, adminstore.ErrWikiPageNotFound
	}
	return p, nil
}

func (f *fakeStage21Store) UpsertWikiPage(_ context.Context, in adminstore.UpsertWikiPageInput) (adminstore.WikiPageRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeFreeze {
		return adminstore.WikiPageRecord{}, adminstore.ErrOpsWriteFrozen
	}
	if strings.TrimSpace(in.Slug) == "" || strings.TrimSpace(in.Title) == "" {
		return adminstore.WikiPageRecord{}, &adminstore.Stage21ValidationError{Code: "INVALID_WIKI_PAGE", Message: "slug and title required"}
	}
	f.seq++
	uid := in.PageUID
	if uid == "" {
		uid = "wp_1"
	}
	rec := adminstore.WikiPageRecord{
		ID:            int64(f.seq),
		PageUID:       uid,
		KBID:          in.KBID,
		Slug:          in.Slug,
		Title:         in.Title,
		Summary:       in.Summary,
		ContentMD:     in.ContentMD,
		SourceDocIDs:  in.SourceDocIDs,
		SourceEpochs:  in.SourceEpochs,
		GraphEntities: in.GraphEntities,
		Citations:     in.Citations,
		ReadSnapshotID: in.ReadSnapshotID,
		Version:       1,
		CreatedBy:     in.ActorID,
		UpdatedBy:     in.ActorID,
	}
	f.pages[in.KBID+"::"+uid] = rec
	return rec, nil
}

func (f *fakeStage21Store) SoftDeleteWikiPage(_ context.Context, kbID, pageUID string, _ *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	k := kbID + "::" + pageUID
	if _, ok := f.pages[k]; !ok {
		return adminstore.ErrWikiPageNotFound
	}
	delete(f.pages, k)
	return nil
}

func (f *fakeStage21Store) CompileWikiSnapshot(ctx context.Context, in adminstore.CompileWikiInput) ([]adminstore.WikiPageRecord, error) {
	var out []adminstore.WikiPageRecord
	for _, d := range in.Pages {
		snap := in.ReadSnapshotID
		var snapPtr *string
		if snap != "" {
			snapPtr = &snap
		}
		rec, err := f.UpsertWikiPage(ctx, adminstore.UpsertWikiPageInput{
			KBID:           in.KBID,
			Slug:           d.Slug,
			Title:          d.Title,
			Summary:        d.Summary,
			ContentMD:      d.ContentMD,
			SourceDocIDs:   d.SourceDocIDs,
			SourceEpochs:   map[string]int64{},
			GraphEntities:  d.GraphEntities,
			Citations:      d.Citations,
			ReadSnapshotID: snapPtr,
			ActorID:        in.ActorID,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, nil
}

func (f *fakeStage21Store) MarkWikiPagesStaleForDoc(_ context.Context, kbID, docID, reason string) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for k, p := range f.pages {
		if p.KBID == kbID {
			p.IsStale = true
			r := reason
			p.StaleReason = &r
			f.pages[k] = p
			n++
		}
	}
	return n, nil
}

func (f *fakeStage21Store) CreateArtifact(_ context.Context, in adminstore.CreateArtifactInput) (adminstore.GeneratedArtifactRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeFreeze {
		return adminstore.GeneratedArtifactRecord{}, adminstore.ErrOpsWriteFrozen
	}
	f.seq++
	uid := "art_" + string(rune('a'+f.seq))
	rec := adminstore.GeneratedArtifactRecord{
		ID:           int64(f.seq),
		ArtifactUID:  uid,
		KBID:         in.KBID,
		Title:        in.Title,
		ArtifactType: in.ArtifactType,
		MimeType:     "text/html",
		ContentText:  in.ContentText,
		Metadata:     in.Metadata,
		Version:      1,
		OwnerUserID:  in.OwnerUserID,
	}
	f.artifacts[uid] = rec
	return rec, nil
}

func (f *fakeStage21Store) ListArtifacts(_ context.Context, filter adminstore.ArtifactFilter) ([]adminstore.GeneratedArtifactRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.GeneratedArtifactRecord
	for _, a := range f.artifacts {
		if filter.OwnerUserID != nil && (a.OwnerUserID == nil || *a.OwnerUserID != *filter.OwnerUserID) {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (f *fakeStage21Store) GetArtifact(_ context.Context, uid string) (adminstore.GeneratedArtifactRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.artifacts[uid]
	if !ok {
		return adminstore.GeneratedArtifactRecord{}, adminstore.ErrArtifactNotFound
	}
	return a, nil
}

func (f *fakeStage21Store) UpdateArtifact(_ context.Context, uid string, in adminstore.UpdateArtifactInput) (adminstore.GeneratedArtifactRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.artifacts[uid]
	if !ok {
		return adminstore.GeneratedArtifactRecord{}, adminstore.ErrArtifactNotFound
	}
	if in.Title != nil {
		a.Title = *in.Title
	}
	if in.ContentText != nil {
		a.ContentText = *in.ContentText
	}
	a.Version++
	f.artifacts[uid] = a
	return a, nil
}

func (f *fakeStage21Store) SoftDeleteArtifact(_ context.Context, uid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.artifacts[uid]; !ok {
		return adminstore.ErrArtifactNotFound
	}
	delete(f.artifacts, uid)
	return nil
}

func (f *fakeStage21Store) CreateAutomation(_ context.Context, in adminstore.CreateAutomationInput) (adminstore.AIAutomationRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	uid := "auto_" + string(rune('a'+f.seq))
	hitl := true
	if in.RequiresHITLApproval != nil {
		hitl = *in.RequiresHITLApproval
	}
	rec := adminstore.AIAutomationRecord{
		ID:                   int64(f.seq),
		AutomationUID:        uid,
		Name:                 in.Name,
		KBID:                 in.KBID,
		PromptTemplate:       in.PromptTemplate,
		ScheduleType:         in.ScheduleType,
		ScheduleExpr:         in.ScheduleExpr,
		IsEnabled:            true,
		HasWriteActions:      in.HasWriteActions,
		RequiresHITLApproval: hitl,
		OwnerUserID:          in.OwnerUserID,
	}
	f.automations[uid] = rec
	return rec, nil
}

func (f *fakeStage21Store) ListAutomations(_ context.Context, kbID string) ([]adminstore.AIAutomationRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.AIAutomationRecord
	for _, a := range f.automations {
		if kbID == "" || a.KBID == kbID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (f *fakeStage21Store) GetAutomation(_ context.Context, uid string) (adminstore.AIAutomationRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.automations[uid]
	if !ok {
		return adminstore.AIAutomationRecord{}, adminstore.ErrAutomationNotFound
	}
	return a, nil
}

func (f *fakeStage21Store) UpdateAutomation(_ context.Context, uid string, in adminstore.UpdateAutomationInput) (adminstore.AIAutomationRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.automations[uid]
	if !ok {
		return adminstore.AIAutomationRecord{}, adminstore.ErrAutomationNotFound
	}
	if in.Name != nil {
		a.Name = *in.Name
	}
	f.automations[uid] = a
	return a, nil
}

func (f *fakeStage21Store) SoftDeleteAutomation(_ context.Context, uid string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.automations[uid]; !ok {
		return adminstore.ErrAutomationNotFound
	}
	delete(f.automations, uid)
	return nil
}

func (f *fakeStage21Store) AcquireAutomationLease(_ context.Context, uid, _ string, _ time.Duration) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, ok := f.automations[uid]
	if !ok {
		return 0, adminstore.ErrAutomationNotFound
	}
	if f.leaseHeldFor[uid] {
		return 0, adminstore.ErrLeaseHeld
	}
	f.leaseHeldFor[uid] = true
	a.LeaseEpoch++
	f.automations[uid] = a
	return a.LeaseEpoch, nil
}

func (f *fakeStage21Store) ReleaseAutomationLease(_ context.Context, uid, _ string, _ int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.leaseHeldFor[uid] = false
	return nil
}

func (f *fakeStage21Store) CreateAutomationRun(_ context.Context, in adminstore.CreateAutomationRunInput) (adminstore.AutomationRunRecord, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	uid := "run_" + string(rune('a'+f.seq))
	rec := adminstore.AutomationRunRecord{
		ID:            int64(f.seq),
		RunUID:        uid,
		AutomationUID: in.AutomationUID,
		KBID:          in.KBID,
		Status:        in.Status,
		FencingEpoch:  in.FencingEpoch,
		TriggerSource: in.TriggerSource,
		ActionPayload: in.ActionPayload,
		OutputSummary: in.OutputSummary,
		ErrorMessage:  in.ErrorMessage,
	}
	f.runs[uid] = rec
	tok := ""
	if in.Status == "pending_approval" {
		tok = "gi_hitl_testtoken"
	}
	return rec, tok, nil
}

func (f *fakeStage21Store) ListAutomationRuns(_ context.Context, uid string) ([]adminstore.AutomationRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.AutomationRunRecord
	for _, r := range f.runs {
		if r.AutomationUID == uid {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeStage21Store) GetAutomationRun(_ context.Context, runUID string) (adminstore.AutomationRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[runUID]
	if !ok {
		return adminstore.AutomationRunRecord{}, adminstore.ErrAutomationRunNotFound
	}
	return r, nil
}

func (f *fakeStage21Store) ListPendingApprovalRuns(_ context.Context, kbID string) ([]adminstore.AutomationRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.AutomationRunRecord
	for _, r := range f.runs {
		if r.Status == "pending_approval" && (kbID == "" || r.KBID == kbID) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (f *fakeStage21Store) ResolveAutomationRunApproval(_ context.Context, runUID string, approve bool, actorID int, reason string) (adminstore.AutomationRunRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.runs[runUID]
	if !ok {
		return adminstore.AutomationRunRecord{}, adminstore.ErrAutomationRunNotFound
	}
	if r.Status != "pending_approval" {
		return adminstore.AutomationRunRecord{}, adminstore.ErrApprovalConflict
	}
	if approve {
		r.Status = "approved"
	} else {
		r.Status = "rejected"
		if reason != "" {
			r.ErrorMessage = &reason
		}
	}
	r.ApprovedBy = &actorID
	f.runs[runUID] = r
	return r, nil
}

func (f *fakeStage21Store) VerifyPrincipalLiveAuth(_ context.Context, _ int, _ *int64) error {
	return nil
}

func (f *fakeStage21Store) CheckPermission(_ context.Context, subject string, perm string, _ map[string]string) (authz.CheckResult, error) {
	sub := strings.ToLower(strings.TrimSpace(subject))
	isAdmin := sub == "user-1" || sub == "user-10"
	if perm == "config:write" && !isAdmin {
		return authz.CheckResult{Allowed: false, Reason: "not_admin"}, nil
	}
	uid := 101
	switch sub {
	case "user-1":
		uid = 1
	case "user-10":
		uid = 10
	case "user-202":
		uid = 202
	}
	return authz.CheckResult{Allowed: true, UserID: uid, User: sub, Email: sub, AuthVersion: 1}, nil
}

func (f *fakeStage21Store) CheckPermissionWithAuthVersion(ctx context.Context, subject string, perm string, scopeMap map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	return f.CheckPermission(ctx, subject, perm, scopeMap)
}

func (f *fakeStage21Store) AuthorizedKBIDs(_ context.Context, _ string, _ ...string) ([]string, bool, error) {
	return []string{"kb-1"}, false, nil
}

func (f *fakeStage21Store) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, _ adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	return f.AuthorizedKBIDs(ctx, subject, perms...)
}

const stage21TestSecret = "stage21-test-jwt-secret"

func setupStage21TestServer(st *fakeStage21Store) http.Handler {
	cfg := config.Config{
		AdminSecretKey:             stage21TestSecret,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger, st)
	mux := http.NewServeMux()
	registerNativeStage21Routes(mux, cfg, logger, guard, st)
	return mux
}

func stage21Req(method, path string, body interface{}, userID string, role string) *http.Request {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	var uidInt int64 = 101
	switch userID {
	case "1":
		uidInt = 1
	case "10":
		uidInt = 10
	case "202":
		uidInt = 202
	}
	t := &testing.T{}
	tok := issueVersionedTestJWT(t, "user-"+userID, uidInt, 1, stage21TestSecret)
	req.Header.Set("Authorization", "Bearer "+tok)
	if role != "" {
		req.Header.Set("x-auth-user-role", role)
	}
	return req
}

func TestStage21WikiCompileAndWriteFreezeHTTP(t *testing.T) {
	st := newFakeStage21Store()
	h := setupStage21TestServer(st)

	// Compile wiki snapshot
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, stage21Req(http.MethodPost, "/api/v1/kbs/kb-1/wiki/compile", map[string]interface{}{
		"pages": []map[string]interface{}{{
			"slug":           "overview",
			"title":          "KB Overview",
			"summary":        "Intro",
			"content_md":     "# Intro",
			"source_doc_ids": []string{"doc-1"},
		}},
	}, "10", "admin"))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 compile, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Write freeze blocks POST with 503 WRITE_FROZEN, allows GET
	st.writeFreeze = true
	recFrozen := httptest.NewRecorder()
	h.ServeHTTP(recFrozen, stage21Req(http.MethodPost, "/api/v1/kbs/kb-1/wiki", map[string]interface{}{
		"slug": "s2", "title": "T2", "content_md": "x",
	}, "10", "admin"))
	if recFrozen.Code != http.StatusServiceUnavailable || !strings.Contains(recFrozen.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN, got %d body=%s", recFrozen.Code, recFrozen.Body.String())
	}

	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, stage21Req(http.MethodGet, "/api/v1/kbs/kb-1/wiki", nil, "10", "admin"))
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 GET wiki while frozen, got %d", recGet.Code)
	}
}

func TestStage21ArtifactsOwnerIsolationAndNosniff(t *testing.T) {
	st := newFakeStage21Store()
	h := setupStage21TestServer(st)

	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, stage21Req(http.MethodPost, "/api/v1/artifacts", map[string]interface{}{
		"title":         "Sandbox Report",
		"artifact_type": "html",
		"content_text":  "<h1>Hello</h1>",
	}, "101", "user"))
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	if recCreate.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options: nosniff header")
	}
	var createResp struct {
		Data struct {
			Artifact adminstore.GeneratedArtifactRecord `json:"artifact"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &createResp)
	artUID := createResp.Data.Artifact.ArtifactUID

	// Other non-admin user gets 403 ARTIFACT_FORBIDDEN
	recOther := httptest.NewRecorder()
	h.ServeHTTP(recOther, stage21Req(http.MethodGet, "/api/v1/artifacts/"+artUID, nil, "202", "user"))
	if recOther.Code != http.StatusForbidden || !strings.Contains(recOther.Body.String(), "ARTIFACT_FORBIDDEN") {
		t.Fatalf("expected 403 ARTIFACT_FORBIDDEN for other user, got %d body=%s", recOther.Code, recOther.Body.String())
	}
	if recOther.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff even on 403 response")
	}

	// Owner can update -> version increments to 2
	recUpd := httptest.NewRecorder()
	h.ServeHTTP(recUpd, stage21Req(http.MethodPut, "/api/v1/artifacts/"+artUID, map[string]interface{}{
		"title": "Updated Report",
	}, "101", "user"))
	if recUpd.Code != http.StatusOK || !strings.Contains(recUpd.Body.String(), `"version":2`) {
		t.Fatalf("expected 200 with version 2, got %d body=%s", recUpd.Code, recUpd.Body.String())
	}
}

func TestStage21AutomationsTriggerLeaseHITLAndDualWriteFreeze(t *testing.T) {
	st := newFakeStage21Store()
	h := setupStage21TestServer(st)

	// Create automation with write actions -> requires HITL approval
	recCreate := httptest.NewRecorder()
	h.ServeHTTP(recCreate, stage21Req(http.MethodPost, "/api/v1/automations", map[string]interface{}{
		"name":                   "Daily Digest",
		"kb_id":                  "kb-1",
		"prompt_template":        "Summarize recent docs",
		"schedule_type":          "cron",
		"schedule_expr":          "0 9 * * *",
		"has_write_actions":      true,
		"requires_hitl_approval": true,
	}, "1", "admin"))
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create automation, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	var createResp struct {
		Data struct {
			Automation adminstore.AIAutomationRecord `json:"automation"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &createResp)
	autoUID := createResp.Data.Automation.AutomationUID

	// Held lease returns 409 LEASE_HELD
	st.leaseHeldFor[autoUID] = true
	recHeld := httptest.NewRecorder()
	h.ServeHTTP(recHeld, stage21Req(http.MethodPost, "/api/v1/automations/"+autoUID+"/trigger", map[string]interface{}{
		"worker_id": "w2",
	}, "1", "admin"))
	if recHeld.Code != http.StatusConflict || !strings.Contains(recHeld.Body.String(), "LEASE_HELD") {
		t.Fatalf("expected 409 LEASE_HELD, got %d body=%s", recHeld.Code, recHeld.Body.String())
	}
	st.leaseHeldFor[autoUID] = false

	// Trigger succeeds -> pending_approval
	recTrig := httptest.NewRecorder()
	h.ServeHTTP(recTrig, stage21Req(http.MethodPost, "/api/v1/automations/"+autoUID+"/trigger", map[string]interface{}{
		"worker_id": "w1",
	}, "1", "admin"))
	if recTrig.Code != http.StatusOK || !strings.Contains(recTrig.Body.String(), `"pending_approval"`) {
		t.Fatalf("expected 200 pending_approval, got %d body=%s", recTrig.Code, recTrig.Body.String())
	}
	var trigResp struct {
		Data struct {
			Run adminstore.AutomationRunRecord `json:"run"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recTrig.Body.Bytes(), &trigResp)
	runUID := trigResp.Data.Run.RunUID

	// Pending inbox returns run
	recPend := httptest.NewRecorder()
	h.ServeHTTP(recPend, stage21Req(http.MethodGet, "/api/v1/automations/runs/pending", nil, "1", "admin"))
	if recPend.Code != http.StatusOK || !strings.Contains(recPend.Body.String(), runUID) {
		t.Fatalf("expected pending run %s, got %d body=%s", runUID, recPend.Code, recPend.Body.String())
	}

	// Approve once -> 200 approved; second approve -> 409 APPROVAL_CONFLICT
	recApp1 := httptest.NewRecorder()
	h.ServeHTTP(recApp1, stage21Req(http.MethodPost, "/api/v1/automations/runs/"+runUID+"/approve", nil, "1", "admin"))
	if recApp1.Code != http.StatusOK || !strings.Contains(recApp1.Body.String(), `"approved"`) {
		t.Fatalf("expected 200 approved, got %d body=%s", recApp1.Code, recApp1.Body.String())
	}
	recApp2 := httptest.NewRecorder()
	h.ServeHTTP(recApp2, stage21Req(http.MethodPost, "/api/v1/automations/runs/"+runUID+"/approve", nil, "1", "admin"))
	if recApp2.Code != http.StatusConflict || !strings.Contains(recApp2.Body.String(), "APPROVAL_CONFLICT") {
		t.Fatalf("expected 409 APPROVAL_CONFLICT, got %d body=%s", recApp2.Code, recApp2.Body.String())
	}

	// Dual write_freeze check:
	// 1. Direct ExecuteScheduledAutomationTrigger skips cleanly with status="skipped_write_freeze"
	st.writeFreeze = true
	skippedRun, _, err := ExecuteScheduledAutomationTrigger(context.Background(), nil, st, st, nil, autoUID, "cron-1", "schedule", nil)
	if err != nil {
		t.Fatalf("ExecuteScheduledAutomationTrigger failed: %v", err)
	}
	if skippedRun.Status != "skipped_write_freeze" {
		t.Fatalf("expected skipped_write_freeze, got %s", skippedRun.Status)
	}
	// 2. HTTP trigger is blocked by OpsWriteFreezeGuard with 503 WRITE_FROZEN
	recHTTPFreeze := httptest.NewRecorder()
	h.ServeHTTP(recHTTPFreeze, stage21Req(http.MethodPost, "/api/v1/automations/"+autoUID+"/trigger", nil, "1", "admin"))
	if recHTTPFreeze.Code != http.StatusServiceUnavailable || !strings.Contains(recHTTPFreeze.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN on HTTP trigger, got %d body=%s", recHTTPFreeze.Code, recHTTPFreeze.Body.String())
	}
	_ = errors.New("unused")
}
