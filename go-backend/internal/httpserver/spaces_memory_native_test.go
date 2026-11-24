package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/scope"
)

type fakeStage22Store struct {
	mu          sync.Mutex
	writeFreeze bool
	spaces      map[string]adminstore.SharedSpaceRecord
	members     map[string]map[int]adminstore.SpaceMemberRecord // space_uid -> user_id -> member
	invites     map[string]adminstore.SpaceInviteRecord         // invite_uid -> invite
	inviteHash  map[string]string                               // code_hash -> invite_uid
	resources   map[string]adminstore.SpaceResourceRecord       // resource_uid -> resource
	memories    map[string]adminstore.UserMemoryRecord          // memory_uid -> memory
	auditEvents []adminstore.AuditEventRequest
	seq         int
}

func newFakeStage22Store() *fakeStage22Store {
	return &fakeStage22Store{
		spaces:     make(map[string]adminstore.SharedSpaceRecord),
		members:    make(map[string]map[int]adminstore.SpaceMemberRecord),
		invites:    make(map[string]adminstore.SpaceInviteRecord),
		inviteHash: make(map[string]string),
		resources:  make(map[string]adminstore.SpaceResourceRecord),
		memories:   make(map[string]adminstore.UserMemoryRecord),
	}
}

func (f *fakeStage22Store) CheckOpsWriteAllowed(_ context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (f *fakeStage22Store) WriteAuditEvent(_ context.Context, req adminstore.AuditEventRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.auditEvents = append(f.auditEvents, req)
	return nil
}

func (f *fakeStage22Store) VerifyPrincipalLiveAuth(_ context.Context, _ int, _ *int64) error {
	return nil
}

func (f *fakeStage22Store) CheckPermission(_ context.Context, subject string, _ string, _ map[string]string) (authz.CheckResult, error) {
	sub := strings.ToLower(strings.TrimSpace(subject))
	uid := 1
	if sub == "user-2" {
		uid = 2
	}
	return authz.CheckResult{Allowed: true, UserID: uid, User: sub, Email: sub, AuthVersion: 1}, nil
}

func (f *fakeStage22Store) CheckPermissionWithAuthVersion(ctx context.Context, subject string, perm string, scopeMap map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	return f.CheckPermission(ctx, subject, perm, scopeMap)
}

func (f *fakeStage22Store) AuthorizedKBIDs(_ context.Context, subject string, _ ...string) ([]string, bool, error) {
	if strings.EqualFold(strings.TrimSpace(subject), "user-1") {
		return []string{"kb-shared"}, false, nil
	}
	// User-2 has NO direct RBAC KBs; relies strictly on SharedSpace grants
	return []string{}, false, nil
}

func (f *fakeStage22Store) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, _ adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	return f.AuthorizedKBIDs(ctx, subject, perms...)
}

func (f *fakeStage22Store) ResolveSpaceAuthorizedKBIDs(_ context.Context, userID int64) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for spaceUID, memMap := range f.members {
		m, ok := memMap[int(userID)]
		if !ok || m.Status != "active" {
			continue
		}
		for _, res := range f.resources {
			if res.SpaceUID == spaceUID && res.ResourceType == "kb" {
				out = append(out, res.ResourceID)
			}
		}
	}
	return out, nil
}

func (f *fakeStage22Store) CreateSharedSpace(_ context.Context, in adminstore.CreateSharedSpaceInput) (adminstore.SharedSpaceRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	uid := "sp_1"
	if f.seq > 1 {
		uid = "sp_" + string(rune('0'+f.seq))
	}
	rec := adminstore.SharedSpaceRecord{
		ID:           int64(f.seq),
		SpaceUID:     uid,
		Name:         in.Name,
		Description:  in.Description,
		OwnerUserID:  in.OwnerUserID,
		OwnerSubject: in.OwnerSubject,
		IsEnabled:    true,
		MemberRole:   "owner",
		GrantVersion: 1,
	}
	f.spaces[uid] = rec
	f.members[uid] = map[int]adminstore.SpaceMemberRecord{
		in.OwnerUserID: {
			MemberUID:    "sm_owner",
			SpaceUID:     uid,
			UserID:       in.OwnerUserID,
			UserSubject:  in.OwnerSubject,
			Role:         "owner",
			Status:       "active",
			GrantVersion: 1,
		},
	}
	return rec, nil
}

func (f *fakeStage22Store) ListUserSharedSpaces(_ context.Context, userID int) ([]adminstore.SharedSpaceRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.SharedSpaceRecord
	for uid, sp := range f.spaces {
		if m, ok := f.members[uid][userID]; ok && m.Status == "active" {
			sp.MemberRole = m.Role
			sp.GrantVersion = m.GrantVersion
			out = append(out, sp)
		}
	}
	return out, nil
}

func (f *fakeStage22Store) GetSharedSpaceDetail(_ context.Context, spaceUID string, userID int) (adminstore.SharedSpaceDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sp, ok := f.spaces[spaceUID]
	if !ok {
		return adminstore.SharedSpaceDetail{}, adminstore.ErrSpaceNotFound
	}
	m, okM := f.members[spaceUID][userID]
	if !okM || m.Status != "active" {
		return adminstore.SharedSpaceDetail{}, adminstore.ErrSpaceAccessDenied
	}
	sp.MemberRole = m.Role
	sp.GrantVersion = m.GrantVersion
	var mems []adminstore.SpaceMemberRecord
	for _, mm := range f.members[spaceUID] {
		mems = append(mems, mm)
	}
	var ress []adminstore.SpaceResourceRecord
	for _, rr := range f.resources {
		if rr.SpaceUID == spaceUID {
			ress = append(ress, rr)
		}
	}
	return adminstore.SharedSpaceDetail{Space: sp, Members: mems, Resources: ress}, nil
}

func (f *fakeStage22Store) CreateSpaceInvite(_ context.Context, in adminstore.CreateSpaceInviteInput) (adminstore.SpaceInviteRecord, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.members[in.SpaceUID][in.ActorID]
	if !ok || m.Status != "active" || m.Role != "owner" {
		return adminstore.SpaceInviteRecord{}, "", adminstore.ErrSpaceOwnerRequired
	}
	f.seq++
	plain := "gi_inv_abcdef1234567890abcdef12"
	sum := sha256.Sum256([]byte(plain))
	digest := hex.EncodeToString(sum[:])
	inv := adminstore.SpaceInviteRecord{
		ID:         int64(f.seq),
		InviteUID:  "inv_1",
		SpaceUID:   in.SpaceUID,
		CodePrefix: plain[:14],
		Role:       "contributor",
		MaxUses:    5,
		UsedCount:  0,
	}
	f.invites[inv.InviteUID] = inv
	f.inviteHash[digest] = inv.InviteUID
	return inv, plain, nil
}

func (f *fakeStage22Store) ListSpaceInvites(_ context.Context, spaceUID string, actorUserID int) ([]adminstore.SpaceInviteRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.members[spaceUID][actorUserID]
	if !ok || m.Status != "active" || m.Role != "owner" {
		return nil, adminstore.ErrSpaceOwnerRequired
	}
	var out []adminstore.SpaceInviteRecord
	for _, inv := range f.invites {
		if inv.SpaceUID == spaceUID {
			out = append(out, inv)
		}
	}
	return out, nil
}

func (f *fakeStage22Store) RevokeSpaceInvite(_ context.Context, spaceUID, inviteUID string, actorUserID int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.invites[inviteUID]; !ok {
		return adminstore.ErrInviteNotFound
	}
	delete(f.invites, inviteUID)
	return nil
}

func (f *fakeStage22Store) RedeemSpaceInvite(_ context.Context, userID int, userSubject, rawCode string) (adminstore.SharedSpaceRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawCode)))
	invUID, ok := f.inviteHash[hex.EncodeToString(sum[:])]
	if !ok {
		return adminstore.SharedSpaceRecord{}, adminstore.ErrInviteInvalid
	}
	inv := f.invites[invUID]
	if inv.UsedCount >= inv.MaxUses {
		return adminstore.SharedSpaceRecord{}, adminstore.ErrInviteExhausted
	}
	inv.UsedCount++
	f.invites[invUID] = inv
	f.members[inv.SpaceUID][userID] = adminstore.SpaceMemberRecord{
		MemberUID:    "sm_joined",
		SpaceUID:     inv.SpaceUID,
		UserID:       userID,
		UserSubject:  userSubject,
		Role:         inv.Role,
		Status:       "active",
		GrantVersion: 1,
	}
	sp := f.spaces[inv.SpaceUID]
	sp.MemberRole = inv.Role
	sp.GrantVersion = 1
	return sp, nil
}

func (f *fakeStage22Store) RevokeSpaceMember(_ context.Context, spaceUID string, targetUserID, actorUserID int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	sp := f.spaces[spaceUID]
	if targetUserID == sp.OwnerUserID {
		return adminstore.ErrCannotRevokeOwner
	}
	m, ok := f.members[spaceUID][targetUserID]
	if !ok {
		return adminstore.ErrSpaceMemberNotFound
	}
	m.Status = "revoked"
	m.GrantVersion++
	f.members[spaceUID][targetUserID] = m
	return nil
}

func (f *fakeStage22Store) AddSpaceResource(_ context.Context, in adminstore.AddSpaceResourceInput) (adminstore.SpaceResourceRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	rec := adminstore.SpaceResourceRecord{
		ID:           int64(f.seq),
		ResourceUID:  "sr_1",
		SpaceUID:     in.SpaceUID,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
		AccessLevel:  "read",
	}
	f.resources[rec.ResourceUID] = rec
	return rec, nil
}

func (f *fakeStage22Store) RemoveSpaceResource(_ context.Context, spaceUID, resourceUID string, _ int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.resources[resourceUID]; !ok {
		return adminstore.ErrSpaceResourceNotFound
	}
	delete(f.resources, resourceUID)
	return nil
}

func (f *fakeStage22Store) CreateUserMemory(_ context.Context, in adminstore.CreateUserMemoryInput) (adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	uid := "mem_" + string(rune('a'+f.seq))
	status := "pending_review"
	if in.AutoApprove {
		status = "active"
	}
	rec := adminstore.UserMemoryRecord{
		ID:          int64(f.seq),
		MemoryUID:   uid,
		UserID:      in.UserID,
		UserSubject: in.UserSubject,
		Category:    in.Category,
		Title:       in.Title,
		Content:     in.Content,
		Confidence:  80,
		Status:      status,
		Source:      "manual",
	}
	f.memories[uid] = rec
	return rec, nil
}

func (f *fakeStage22Store) ListUserMemories(_ context.Context, userID int, _ adminstore.UserMemoryFilter) ([]adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []adminstore.UserMemoryRecord
	for _, m := range f.memories {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeStage22Store) GetUserMemory(_ context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.memories[memoryUID]
	if !ok || m.UserID != userID {
		return adminstore.UserMemoryRecord{}, adminstore.ErrMemoryNotFound
	}
	return m, nil
}

func (f *fakeStage22Store) UpdateUserMemory(_ context.Context, userID int, memoryUID string, in adminstore.UpdateUserMemoryInput) (adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.memories[memoryUID]
	if !ok || m.UserID != userID {
		return adminstore.UserMemoryRecord{}, adminstore.ErrMemoryNotFound
	}
	if in.Title != nil {
		m.Title = *in.Title
	}
	f.memories[memoryUID] = m
	return m, nil
}

func (f *fakeStage22Store) ApproveUserMemory(_ context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.memories[memoryUID]
	if !ok || m.UserID != userID {
		return adminstore.UserMemoryRecord{}, adminstore.ErrMemoryNotFound
	}
	m.Status = "active"
	f.memories[memoryUID] = m
	return m, nil
}

func (f *fakeStage22Store) ArchiveUserMemory(_ context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.memories[memoryUID]
	if !ok || m.UserID != userID {
		return adminstore.UserMemoryRecord{}, adminstore.ErrMemoryNotFound
	}
	m.Status = "archived"
	f.memories[memoryUID] = m
	return m, nil
}

func (f *fakeStage22Store) SoftDeleteUserMemory(_ context.Context, userID int, memoryUID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, ok := f.memories[memoryUID]
	if !ok || m.UserID != userID {
		return adminstore.ErrMemoryNotFound
	}
	delete(f.memories, memoryUID)
	return nil
}

func (f *fakeStage22Store) ExportUserMemories(ctx context.Context, userID int) ([]adminstore.UserMemoryRecord, error) {
	return f.ListUserMemories(ctx, userID, adminstore.UserMemoryFilter{})
}

const stage22TestSecret = "stage22-test-jwt-secret"

func setupStage22TestServer(st *fakeStage22Store) (http.Handler, businessPermissionGuard) {
	cfg := config.Config{
		AdminSecretKey:             stage22TestSecret,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	guard := newBusinessPermissionGuard(cfg, logger, st)
	mux := http.NewServeMux()
	registerNativeStage22Routes(mux, cfg, logger, guard, st)
	// Also mount a QA scope test route exercised through guard.wrap + authorizeQAEffectiveKBIDs
	mux.HandleFunc("/api/v1/stage22-qa-probe", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		target := &scope.SearchTarget{KBIDs: []string{r.URL.Query().Get("kb_id")}}
		eff, ok := guard.authorizeQAEffectiveKBIDs(w, r, nil, "qa:ask", target)
		if !ok {
			return
		}
		WriteJSON(w, http.StatusOK, "ok", map[string]interface{}{"kb_ids": eff})
	}))
	return mux, guard
}

func stage22Req(t *testing.T, method, path string, body interface{}, uid int64) *http.Request {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Header.Set("Content-Type", "application/json")
	sub := "user-1"
	if uid == 2 {
		sub = "user-2"
	}
	tok := issueVersionedTestJWT(t, sub, uid, 1, stage22TestSecret)
	req.Header.Set("Authorization", "Bearer "+tok)
	return req
}

func TestStage22SharedSpacesInviteGrantRevocationAndQAScope(t *testing.T) {
	st := newFakeStage22Store()
	h, _ := setupStage22TestServer(st)

	// 1. User 1 creates space & shares kb-shared
	recSp := httptest.NewRecorder()
	h.ServeHTTP(recSp, stage22Req(t, http.MethodPost, "/api/v1/spaces", map[string]interface{}{"name": "Team Space"}, 1))
	if recSp.Code != http.StatusCreated {
		t.Fatalf("expected 201 create space, got %d body=%s", recSp.Code, recSp.Body.String())
	}
	var spResp struct {
		Data struct {
			Space adminstore.SharedSpaceRecord `json:"space"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recSp.Body.Bytes(), &spResp)
	spaceUID := spResp.Data.Space.SpaceUID

	recRes := httptest.NewRecorder()
	h.ServeHTTP(recRes, stage22Req(t, http.MethodPost, "/api/v1/spaces/"+spaceUID+"/resources", map[string]interface{}{
		"resource_type": "kb",
		"resource_id":   "kb-shared",
	}, 1))
	if recRes.Code != http.StatusCreated {
		t.Fatalf("expected 201 add resource, got %d body=%s", recRes.Code, recRes.Body.String())
	}

	// 2. Before joining, User 2 fails QA scope check on kb-shared (403 KB_ACCESS_DENIED)
	recDeny1 := httptest.NewRecorder()
	h.ServeHTTP(recDeny1, stage22Req(t, http.MethodGet, "/api/v1/stage22-qa-probe?kb_id=kb-shared", nil, 2))
	if recDeny1.Code != http.StatusForbidden {
		t.Fatalf("expected 403 before invite join, got %d body=%s", recDeny1.Code, recDeny1.Body.String())
	}

	// 3. User 1 issues invite -> copy-once code returned; ListSpaceInvites never reveals plaintext
	recInv := httptest.NewRecorder()
	h.ServeHTTP(recInv, stage22Req(t, http.MethodPost, "/api/v1/spaces/"+spaceUID+"/invites", map[string]interface{}{"role": "contributor"}, 1))
	if recInv.Code != http.StatusCreated {
		t.Fatalf("expected 201 create invite, got %d body=%s", recInv.Code, recInv.Body.String())
	}
	var invResp struct {
		Data struct {
			InviteCode string `json:"invite_code"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recInv.Body.Bytes(), &invResp)
	plainCode := invResp.Data.InviteCode
	if !strings.HasPrefix(plainCode, "gi_inv_") {
		t.Fatalf("expected gi_inv_ plaintext code once, got %q", plainCode)
	}

	recInvList := httptest.NewRecorder()
	h.ServeHTTP(recInvList, stage22Req(t, http.MethodGet, "/api/v1/spaces/"+spaceUID+"/invites", nil, 1))
	if strings.Contains(recInvList.Body.String(), plainCode) {
		t.Fatalf("ListSpaceInvites leaked plaintext invite code")
	}

	// 4. User 2 redeems invite -> immediately gains QA access to kb-shared
	recJoin := httptest.NewRecorder()
	h.ServeHTTP(recJoin, stage22Req(t, http.MethodPost, "/api/v1/spaces/join", map[string]interface{}{"code": plainCode}, 2))
	if recJoin.Code != http.StatusOK {
		t.Fatalf("expected 200 join space, got %d body=%s", recJoin.Code, recJoin.Body.String())
	}
	// Verify audit ledger scrubbed plaintext invite code
	for _, ev := range st.auditEvents {
		b, _ := json.Marshal(ev)
		if strings.Contains(string(b), plainCode) {
			t.Fatalf("plaintext invite code leaked to audit ledger: %s", string(b))
		}
	}

	recAllow := httptest.NewRecorder()
	h.ServeHTTP(recAllow, stage22Req(t, http.MethodGet, "/api/v1/stage22-qa-probe?kb_id=kb-shared", nil, 2))
	if recAllow.Code != http.StatusOK {
		t.Fatalf("expected 200 QA access after join, got %d body=%s", recAllow.Code, recAllow.Body.String())
	}

	// 5. User 1 revokes User 2 -> immediate 403 on next QA call
	recRev := httptest.NewRecorder()
	h.ServeHTTP(recRev, stage22Req(t, http.MethodPost, "/api/v1/spaces/"+spaceUID+"/members/2/revoke", nil, 1))
	if recRev.Code != http.StatusOK {
		t.Fatalf("expected 200 revoke member, got %d body=%s", recRev.Code, recRev.Body.String())
	}
	recDeny2 := httptest.NewRecorder()
	h.ServeHTTP(recDeny2, stage22Req(t, http.MethodGet, "/api/v1/stage22-qa-probe?kb_id=kb-shared", nil, 2))
	if recDeny2.Code != http.StatusForbidden {
		t.Fatalf("expected immediate 403 after member revocation, got %d body=%s", recDeny2.Code, recDeny2.Body.String())
	}
}

func TestStage22UserMemoriesPrivacyGDPRExportAndWriteFreeze(t *testing.T) {
	st := newFakeStage22Store()
	h, _ := setupStage22TestServer(st)

	// User 1 creates & approves memory
	recC1 := httptest.NewRecorder()
	h.ServeHTTP(recC1, stage22Req(t, http.MethodPost, "/api/v1/memories", map[string]interface{}{
		"category": "preference",
		"title":    "Private Note",
		"content":  "User 1 private workflow preference",
	}, 1))
	if recC1.Code != http.StatusCreated {
		t.Fatalf("expected 201 create memory, got %d body=%s", recC1.Code, recC1.Body.String())
	}
	var c1 struct {
		Data struct {
			Memory adminstore.UserMemoryRecord `json:"memory"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recC1.Body.Bytes(), &c1)
	memUID := c1.Data.Memory.MemoryUID

	// User 2 creates separate memory
	recC2 := httptest.NewRecorder()
	h.ServeHTTP(recC2, stage22Req(t, http.MethodPost, "/api/v1/memories", map[string]interface{}{
		"category": "fact",
		"title":    "User 2 Fact",
		"content":  "Only user 2 sees this",
	}, 2))
	if recC2.Code != http.StatusCreated {
		t.Fatalf("expected 201 create user2 memory, got %d", recC2.Code)
	}

	// Cross-user access fails closed (404)
	recCross := httptest.NewRecorder()
	h.ServeHTTP(recCross, stage22Req(t, http.MethodPost, "/api/v1/memories/"+memUID+"/approve", nil, 2))
	if recCross.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on cross-user approve, got %d body=%s", recCross.Code, recCross.Body.String())
	}

	// User 1 approves own memory
	recApp := httptest.NewRecorder()
	h.ServeHTTP(recApp, stage22Req(t, http.MethodPost, "/api/v1/memories/"+memUID+"/approve", nil, 1))
	if recApp.Code != http.StatusOK || !strings.Contains(recApp.Body.String(), `"active"`) {
		t.Fatalf("expected 200 active memory, got %d body=%s", recApp.Code, recApp.Body.String())
	}

	// GDPR export returns ONLY User 1 memories with required headers
	recExp := httptest.NewRecorder()
	h.ServeHTTP(recExp, stage22Req(t, http.MethodGet, "/api/v1/memories:export", nil, 1))
	if recExp.Code != http.StatusOK {
		t.Fatalf("expected 200 export, got %d body=%s", recExp.Code, recExp.Body.String())
	}
	if recExp.Header().Get("Content-Disposition") != `attachment; filename="graphinsight-memories.json"` {
		t.Fatalf("unexpected Content-Disposition: %q", recExp.Header().Get("Content-Disposition"))
	}
	if recExp.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("missing X-Content-Type-Options: nosniff")
	}
	if !strings.Contains(recExp.Body.String(), "Private Note") || strings.Contains(recExp.Body.String(), "User 2 Fact") {
		t.Fatalf("export leaked or missed memories: %s", recExp.Body.String())
	}

	// Write freeze blocks POST/PUT/DELETE with 503 WRITE_FROZEN, allows GET
	st.writeFreeze = true
	recFrozen := httptest.NewRecorder()
	h.ServeHTTP(recFrozen, stage22Req(t, http.MethodPost, "/api/v1/memories", map[string]interface{}{
		"category": "fact", "title": "X", "content": "Y",
	}, 1))
	if recFrozen.Code != http.StatusServiceUnavailable || !strings.Contains(recFrozen.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN, got %d body=%s", recFrozen.Code, recFrozen.Body.String())
	}

	recGet := httptest.NewRecorder()
	h.ServeHTTP(recGet, stage22Req(t, http.MethodGet, "/api/v1/memories", nil, 1))
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 GET memories while write frozen, got %d", recGet.Code)
	}
}
