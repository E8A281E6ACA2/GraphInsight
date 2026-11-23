package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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

type fakeChatHTTPStore struct {
	*scopeAwareFakeStore
	mu             sync.Mutex
	userIDBySub    map[string]int
	userKBs        map[string][]string
	revokedUsers   map[int]bool
	writeFrozen    bool
	sessions       map[string]adminstore.ChatSessionItem
	messages       map[string][]adminstore.ChatMessageItem
	genOwnerByID   map[string]int
	seq            int64
}

func newFakeChatHTTPStore(t *testing.T) *fakeChatHTTPStore {
	t.Helper()
	_, _, base, _ := testLifecycleMux(t, t.TempDir(), true)
	return &fakeChatHTTPStore{
		scopeAwareFakeStore: base,
		userIDBySub: map[string]int{
			"alice@example.com": 7,
			"bob@example.com":   8,
		},
		userKBs: map[string][]string{
			"alice@example.com": {"kb-a"},
			"bob@example.com":   {"kb-b"},
		},
		revokedUsers: make(map[int]bool),
		sessions:     make(map[string]adminstore.ChatSessionItem),
		messages:     make(map[string][]adminstore.ChatMessageItem),
		genOwnerByID: map[string]int{
			"gen-alice-1": 7,
			"gen-bob-1":   8,
		},
	}
}

func (s *fakeChatHTTPStore) CheckPermission(_ context.Context, subject string, _ string, scopeMap map[string]string) (authz.CheckResult, error) {
	sub := strings.ToLower(strings.TrimSpace(subject))
	kbs, ok := s.userKBs[sub]
	if !ok {
		return authz.CheckResult{Allowed: false, Reason: "no_role"}, nil
	}
	uid := s.userIDBySub[sub]
	if reqKB := strings.TrimSpace(scopeMap["x-kb-id"]); reqKB != "" {
		for _, kb := range kbs {
			if kb == reqKB {
				return authz.CheckResult{Allowed: true, UserID: uid, User: sub, Email: sub, AuthVersion: 1}, nil
			}
		}
		return authz.CheckResult{Allowed: false, Reason: "kb_denied"}, nil
	}
	return authz.CheckResult{Allowed: true, UserID: uid, User: sub, Email: sub, AuthVersion: 1}, nil
}

func (s *fakeChatHTTPStore) CheckPermissionWithAuthVersion(ctx context.Context, subject string, perm string, scopeMap map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	s.mu.Lock()
	uid := s.userIDBySub[strings.ToLower(strings.TrimSpace(subject))]
	revoked := s.revokedUsers[uid]
	s.mu.Unlock()
	if revoked {
		return authz.CheckResult{}, authz.ErrTokenRevoked
	}
	return s.CheckPermission(ctx, subject, perm, scopeMap)
}

func (s *fakeChatHTTPStore) AuthorizedKBIDs(_ context.Context, subject string, _ ...string) ([]string, bool, error) {
	kbs := s.userKBs[strings.ToLower(strings.TrimSpace(subject))]
	return append([]string(nil), kbs...), false, nil
}

func (s *fakeChatHTTPStore) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, check adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	s.mu.Lock()
	uid := s.userIDBySub[strings.ToLower(strings.TrimSpace(subject))]
	revoked := s.revokedUsers[uid]
	s.mu.Unlock()
	if revoked {
		return nil, false, authz.ErrTokenRevoked
	}
	return s.AuthorizedKBIDs(ctx, subject, perms...)
}

func (s *fakeChatHTTPStore) CheckOpsWriteAllowed(_ context.Context) error {
	s.mu.Lock()
	frozen := s.writeFrozen
	s.mu.Unlock()
	if frozen {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (s *fakeChatHTTPStore) VerifyPrincipalLiveAuth(_ context.Context, principalID int, _ *int64) error {
	s.mu.Lock()
	revoked := s.revokedUsers[principalID]
	s.mu.Unlock()
	if revoked {
		return adminstore.ErrAuthVersionRevoked
	}
	return nil
}

func (s *fakeChatHTTPStore) ListChatSessions(_ context.Context, ownerUserID int, includeArchived bool, _ int) ([]adminstore.ChatSessionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]adminstore.ChatSessionItem, 0)
	for _, item := range s.sessions {
		if item.OwnerUserID != ownerUserID {
			continue
		}
		if !includeArchived && item.Archived {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (s *fakeChatHTTPStore) CreateChatSessionWithAudit(_ context.Context, req adminstore.CreateChatSessionRequest, _ adminstore.ChatAuditContext) (adminstore.ChatSessionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeFrozen {
		return adminstore.ChatSessionItem{}, adminstore.ErrOpsWriteFrozen
	}
	s.seq++
	uid := fmt.Sprintf("cs-fake-%d", s.seq)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "新对话"
	}
	kbIDs := append([]string(nil), req.KBIDs...)
	if kbIDs == nil {
		kbIDs = []string{}
	}
	if req.KBID != nil && *req.KBID != "" && len(kbIDs) == 0 {
		kbIDs = []string{*req.KBID}
	}
	now := time.Now().UTC()
	item := adminstore.ChatSessionItem{
		ID:          s.seq,
		SessionUID:  uid,
		OwnerUserID: req.OwnerUserID,
		Title:       title,
		KBID:        req.KBID,
		KBIDs:       kbIDs,
		ModelUID:    req.ModelUID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	s.sessions[uid] = item
	return item, nil
}

func (s *fakeChatHTTPStore) GetChatSession(_ context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) (adminstore.ChatSessionItem, []adminstore.ChatMessageItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.sessions[sessionUID]
	if !ok {
		return adminstore.ChatSessionItem{}, nil, adminstore.ErrChatSessionNotFound
	}
	if item.OwnerUserID != callerUserID {
		return adminstore.ChatSessionItem{}, nil, adminstore.ErrChatSessionForbidden
	}
	all := s.messages[sessionUID]
	out := make([]adminstore.ChatMessageItem, 0, len(all))
	for _, m := range all {
		if m.Seq > afterSeq {
			out = append(out, m)
			if limit > 0 && len(out) >= limit {
				break
			}
		}
	}
	return item, out, nil
}

func (s *fakeChatHTTPStore) ListChatMessages(ctx context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) ([]adminstore.ChatMessageItem, error) {
	_, msgs, err := s.GetChatSession(ctx, sessionUID, callerUserID, limit, afterSeq)
	return msgs, err
}

func (s *fakeChatHTTPStore) UpdateChatSessionWithAudit(_ context.Context, sessionUID string, callerUserID int, req adminstore.UpdateChatSessionRequest, _ adminstore.ChatAuditContext) (adminstore.ChatSessionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeFrozen {
		return adminstore.ChatSessionItem{}, adminstore.ErrOpsWriteFrozen
	}
	item, ok := s.sessions[sessionUID]
	if !ok {
		return adminstore.ChatSessionItem{}, adminstore.ErrChatSessionNotFound
	}
	if item.OwnerUserID != callerUserID {
		return adminstore.ChatSessionItem{}, adminstore.ErrChatSessionForbidden
	}
	if req.Title != nil {
		item.Title = strings.TrimSpace(*req.Title)
	}
	if req.Pinned != nil {
		item.Pinned = *req.Pinned
	}
	if req.Archived != nil {
		item.Archived = *req.Archived
	}
	if req.KBID != nil {
		item.KBID = req.KBID
	}
	if req.KBIDs != nil {
		item.KBIDs = append([]string(nil), *req.KBIDs...)
	}
	if req.ModelUID != nil {
		item.ModelUID = req.ModelUID
	}
	item.UpdatedAt = time.Now().UTC()
	s.sessions[sessionUID] = item
	return item, nil
}

func (s *fakeChatHTTPStore) DeleteChatSessionWithAudit(_ context.Context, sessionUID string, callerUserID int, _ adminstore.ChatAuditContext) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeFrozen {
		return adminstore.ErrOpsWriteFrozen
	}
	item, ok := s.sessions[sessionUID]
	if !ok {
		return adminstore.ErrChatSessionNotFound
	}
	if item.OwnerUserID != callerUserID {
		return adminstore.ErrChatSessionForbidden
	}
	delete(s.sessions, sessionUID)
	delete(s.messages, sessionUID)
	return nil
}

func (s *fakeChatHTTPStore) AppendChatMessageWithAudit(_ context.Context, sessionUID string, callerUserID int, req adminstore.AppendChatMessageRequest, _ adminstore.ChatAuditContext) (adminstore.ChatMessageItem, adminstore.ChatSessionItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeFrozen {
		return adminstore.ChatMessageItem{}, adminstore.ChatSessionItem{}, adminstore.ErrOpsWriteFrozen
	}
	item, ok := s.sessions[sessionUID]
	if !ok {
		return adminstore.ChatMessageItem{}, adminstore.ChatSessionItem{}, adminstore.ErrChatSessionNotFound
	}
	if item.OwnerUserID != callerUserID {
		return adminstore.ChatMessageItem{}, adminstore.ChatSessionItem{}, adminstore.ErrChatSessionForbidden
	}
	if req.GenerationID != nil && *req.GenerationID != "" {
		owner, exists := s.genOwnerByID[*req.GenerationID]
		if !exists {
			return adminstore.ChatMessageItem{}, adminstore.ChatSessionItem{}, adminstore.ErrGenerationNotFound
		}
		if owner != callerUserID {
			return adminstore.ChatMessageItem{}, adminstore.ChatSessionItem{}, adminstore.ErrGenerationForbidden
		}
	}
	s.seq++
	nextSeq := len(s.messages[sessionUID]) + 1
	msg := adminstore.ChatMessageItem{
		ID:            s.seq,
		MessageUID:    fmt.Sprintf("cm-fake-%d", s.seq),
		SessionID:     item.ID,
		SessionUID:    sessionUID,
		OwnerUserID:   callerUserID,
		Seq:           nextSeq,
		Role:          req.Role,
		Content:       req.Content,
		GenerationID:  req.GenerationID,
		Citations:     req.Citations,
		GraphEntities: req.GraphEntities,
		MentionDocIDs: req.MentionDocIDs,
		CreatedAt:     time.Now().UTC(),
	}
	s.messages[sessionUID] = append(s.messages[sessionUID], msg)
	item.MessageCount = nextSeq
	if req.GenerationID != nil {
		item.LastGenerationID = req.GenerationID
	}
	s.sessions[sessionUID] = item
	return msg, item, nil
}

func buildChatTestRouter(t *testing.T, st *fakeChatHTTPStore) http.Handler {
	t.Helper()
	cfg := config.Config{
		AdminSecretKey:             "chat-test-secret",
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
	}
	guard := newBusinessPermissionGuard(cfg, newTestLogger(), st)
	mux := http.NewServeMux()
	registerNativeChatSessionRoutes(mux, newTestLogger(), guard, st, st)
	return OpsWriteFreezeGuard(cfg, st, newTestLogger(), mux)
}

func chatReq(t *testing.T, method, path string, body string, uid int, sub string, secret string) *http.Request {
	t.Helper()
	var bodyReader *bytes.Reader
	if body != "" {
		bodyReader = bytes.NewReader([]byte(body))
	} else {
		bodyReader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("Content-Type", "application/json")
	tok := issueVersionedTestJWT(t, sub, int64(uid), 1, secret)
	req.Header.Set("Authorization", "Bearer "+tok)
	return req
}

func TestChatSessionsLifecycleIsolationAndGuards(t *testing.T) {
	t.Parallel()
	st := newFakeChatHTTPStore(t)
	handler := buildChatTestRouter(t, st)
	secret := "chat-test-secret"

	// 1. Cross-KB creation denied
	recBadKB := httptest.NewRecorder()
	handler.ServeHTTP(recBadKB, chatReq(t, http.MethodPost, "/api/v1/chat/sessions", `{"title":"Cross","kb_id":"kb-b"}`, 7, "alice@example.com", secret))
	if recBadKB.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthorized KB, got %d (%s)", recBadKB.Code, recBadKB.Body.String())
	}

	// 2. Alice creates authorized session
	recCreate := httptest.NewRecorder()
	handler.ServeHTTP(recCreate, chatReq(t, http.MethodPost, "/api/v1/chat/sessions", `{"title":"Alice Chat","kb_id":"kb-a"}`, 7, "alice@example.com", secret))
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d (%s)", recCreate.Code, recCreate.Body.String())
	}
	var createEnv struct {
		Data adminstore.ChatSessionItem `json:"data"`
	}
	_ = json.Unmarshal(recCreate.Body.Bytes(), &createEnv)
	sessUID := createEnv.Data.SessionUID
	if sessUID == "" {
		t.Fatalf("missing session_uid")
	}

	// 3. Bob cannot read, patch, append, or delete Alice's session
	for _, tc := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/chat/sessions/" + sessUID, ""},
		{http.MethodPatch, "/api/v1/chat/sessions/" + sessUID, `{"title":"Hijack"}`},
		{http.MethodPost, "/api/v1/chat/sessions/" + sessUID + "/messages", `{"role":"user","content":"hijack"}`},
		{http.MethodDelete, "/api/v1/chat/sessions/" + sessUID, ""},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, chatReq(t, tc.method, tc.path, tc.body, 8, "bob@example.com", secret))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for Bob %s %s, got %d", tc.method, tc.path, rec.Code)
		}
	}

	// 4. ADV-14A-04: Alice cannot attach Bob's generation_id (403) or non-existent generation_id (404)
	recOtherGen := httptest.NewRecorder()
	handler.ServeHTTP(recOtherGen, chatReq(t, http.MethodPost, "/api/v1/chat/sessions/"+sessUID+"/messages", `{"role":"assistant","content":"ans","generation_id":"gen-bob-1"}`, 7, "alice@example.com", secret))
	if recOtherGen.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-owner generation_id, got %d", recOtherGen.Code)
	}

	recMissingGen := httptest.NewRecorder()
	handler.ServeHTTP(recMissingGen, chatReq(t, http.MethodPost, "/api/v1/chat/sessions/"+sessUID+"/messages", `{"role":"assistant","content":"ans","generation_id":"gen-missing"}`, 7, "alice@example.com", secret))
	if recMissingGen.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing generation_id, got %d", recMissingGen.Code)
	}

	// 5. Alice appends user + assistant messages and checks pagination (?limit=&after_seq=)
	recM1 := httptest.NewRecorder()
	handler.ServeHTTP(recM1, chatReq(t, http.MethodPost, "/api/v1/chat/sessions/"+sessUID+"/messages", `{"role":"user","content":"Q1","mention_doc_ids":["doc-1"]}`, 7, "alice@example.com", secret))
	if recM1.Code != http.StatusCreated {
		t.Fatalf("expected 201 for msg 1, got %d", recM1.Code)
	}
	recM2 := httptest.NewRecorder()
	handler.ServeHTTP(recM2, chatReq(t, http.MethodPost, "/api/v1/chat/sessions/"+sessUID+"/messages", `{"role":"assistant","content":"A1","generation_id":"gen-alice-1","graph_entities":["EntityX"]}`, 7, "alice@example.com", secret))
	if recM2.Code != http.StatusCreated {
		t.Fatalf("expected 201 for msg 2, got %d", recM2.Code)
	}

	recSlice := httptest.NewRecorder()
	handler.ServeHTTP(recSlice, chatReq(t, http.MethodGet, "/api/v1/chat/sessions/"+sessUID+"/messages?after_seq=1&limit=10", "", 7, "alice@example.com", secret))
	if recSlice.Code != http.StatusOK {
		t.Fatalf("expected 200 for message slice, got %d", recSlice.Code)
	}
	var sliceEnv struct {
		Data struct {
			Items []adminstore.ChatMessageItem `json:"items"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recSlice.Body.Bytes(), &sliceEnv)
	if len(sliceEnv.Data.Items) != 1 || sliceEnv.Data.Items[0].Seq != 2 {
		t.Fatalf("expected seq=2 slice, got %+v", sliceEnv.Data.Items)
	}

	// 6. OpsWriteFreezeGuard blocks POST/PATCH/DELETE with 503 WRITE_FROZEN while GET remains allowed
	st.mu.Lock()
	st.writeFrozen = true
	st.mu.Unlock()

	recFreezePost := httptest.NewRecorder()
	handler.ServeHTTP(recFreezePost, chatReq(t, http.MethodPost, "/api/v1/chat/sessions", `{"title":"Frozen"}`, 7, "alice@example.com", secret))
	if recFreezePost.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 under write freeze, got %d", recFreezePost.Code)
	}
	recFreezeGet := httptest.NewRecorder()
	handler.ServeHTTP(recFreezeGet, chatReq(t, http.MethodGet, "/api/v1/chat/sessions", "", 7, "alice@example.com", secret))
	if recFreezeGet.Code != http.StatusOK {
		t.Fatalf("expected 200 for GET under write freeze, got %d", recFreezeGet.Code)
	}

	// 7. Revoked auth_version fails closed with 401
	st.mu.Lock()
	st.writeFrozen = false
	st.revokedUsers[7] = true
	st.mu.Unlock()

	recRevoked := httptest.NewRecorder()
	handler.ServeHTTP(recRevoked, chatReq(t, http.MethodGet, "/api/v1/chat/sessions", "", 7, "alice@example.com", secret))
	if recRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when auth_version revoked, got %d", recRevoked.Code)
	}
}
