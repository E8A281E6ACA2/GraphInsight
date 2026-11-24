package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

type chunkOverrideAwareTestStore struct {
	*scopeAwareFakeStore
	ovMu        sync.Mutex
	overrides   map[string]adminstore.ChunkOverrideRecord
	writeFrozen bool
	audits      []string
}

func newChunkOverrideAwareTestStore(t *testing.T, docDir string) (*http.ServeMux, string, *chunkOverrideAwareTestStore, *countingGraphService) {
	t.Helper()
	_, cfg, baseStore, graphSvc := testLifecycleMux(t, docDir, true)
	cfg.OpsWriteFreezeCheckEnabled = true
	store := &chunkOverrideAwareTestStore{
		scopeAwareFakeStore: baseStore,
		overrides:           make(map[string]adminstore.ChunkOverrideRecord),
	}
	baseStore.fakeLifecycleDocStore.docs["doc-1"] = adminstore.DocumentRegistryItem{
		DocID:        "doc-1",
		KBID:         "kb-a",
		TenantID:     "t-1",
		ProjectID:    "p-1",
		Name:         "guide.md",
		RelativePath: "guide.md",
		Status:       adminstore.DocumentStatusUploaded,
		CreatedAt:    time.Now().UTC(),
	}
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, newDiscardLogger(), graphSvc, nil, nil, nil, nil, nil, store)
	return mux, cfg.AdminSecretKey, store, graphSvc
}

func (s *chunkOverrideAwareTestStore) CheckOpsWriteAllowed(_ context.Context) error {
	s.ovMu.Lock()
	defer s.ovMu.Unlock()
	if s.writeFrozen {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (s *chunkOverrideAwareTestStore) UpsertChunkOverride(_ context.Context, input adminstore.UpsertChunkOverrideInput) (adminstore.ChunkOverrideRecord, error) {
	s.ovMu.Lock()
	defer s.ovMu.Unlock()
	if s.writeFrozen {
		return adminstore.ChunkOverrideRecord{}, adminstore.ErrOpsWriteFrozen
	}
	if input.OverrideContent != nil && len(*input.OverrideContent) > adminstore.MaxChunkOverrideBytes {
		return adminstore.ChunkOverrideRecord{}, adminstore.ErrChunkOverrideTooLarge
	}
	if len(input.QAHints) > adminstore.MaxChunkOverrideQAHints {
		return adminstore.ChunkOverrideRecord{}, adminstore.ErrInvalidChunkOverride
	}
	if (input.OverrideContent == nil || strings.TrimSpace(*input.OverrideContent) == "") &&
		(input.IsEnabled == nil || *input.IsEnabled) && len(input.QAHints) == 0 {
		return adminstore.ChunkOverrideRecord{}, adminstore.ErrInvalidChunkOverride
	}
	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	rec := adminstore.ChunkOverrideRecord{
		KBID:            input.KBID,
		DocID:           input.DocID,
		ChunkID:         input.ChunkID,
		OverrideContent: input.OverrideContent,
		IsEnabled:       enabled,
		QAHints:         input.QAHints,
		UpdatedBy:       input.OperatorID,
		UpdatedAt:       time.Now().UTC(),
	}
	if rec.QAHints == nil {
		rec.QAHints = []string{}
	}
	s.overrides[input.KBID+"|"+input.DocID+"|"+input.ChunkID] = rec
	s.audits = append(s.audits, "chunk_override_updated:"+input.ChunkID)
	return rec, nil
}

func (s *chunkOverrideAwareTestStore) DeleteChunkOverride(_ context.Context, req adminstore.DeleteChunkOverrideInput) (bool, error) {
	s.ovMu.Lock()
	defer s.ovMu.Unlock()
	if s.writeFrozen {
		return false, adminstore.ErrOpsWriteFrozen
	}
	key := req.KBID + "|" + req.DocID + "|" + req.ChunkID
	_, exists := s.overrides[key]
	delete(s.overrides, key)
	s.audits = append(s.audits, "chunk_override_reset:"+req.ChunkID)
	return exists, nil
}

func TestStage26ChunkOverridePathValidation(t *testing.T) {
	t.Parallel()
	if docID, chunkID, ok := isChunkOverridePath("/api/documents/doc-1/chunks/chunk-9"); !ok || docID != "doc-1" || chunkID != "chunk-9" {
		t.Fatalf("expected valid path, got doc=%q chunk=%q ok=%v", docID, chunkID, ok)
	}
	for _, bad := range []string{
		"/api/documents/doc-1/chunks",
		"/api/documents/doc-1/chunks/",
		"/api/documents/doc-1/chunks/..",
		"/api/documents/../chunks/c1",
		"/api/documents/doc-1/chunks/a/b",
		"/api/documents/doc-1/chunks/a%2fb",
		"/api/documents/doc-1",
	} {
		if _, _, ok := isChunkOverridePath(bad); ok {
			t.Fatalf("expected invalid path %q rejected", bad)
		}
	}
}

func TestStage26ChunkOverrideHTTPRoutePrecedenceAuthScopeAndFreeze(t *testing.T) {
	t.Parallel()
	docDir := t.TempDir()
	mux, secret, store, graphSvc := newChunkOverrideAwareTestStore(t, docDir)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, secret)
	bobTok := issueVersionedTestJWT(t, "bob@example.com", 8, 1, secret)

	// 1. Missing X-KB-ID fails closed (400)
	reqMissingKB := httptest.NewRequest(http.MethodPut, "/api/documents/doc-1/chunks/c-1", bytes.NewBufferString(`{"override_content":"edited"}`))
	reqMissingKB.Header.Set("Authorization", "Bearer "+aliceTok)
	recMissingKB := httptest.NewRecorder()
	mux.ServeHTTP(recMissingKB, reqMissingKB)
	if recMissingKB.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 when X-KB-ID missing, got %d body=%s", recMissingKB.Code, recMissingKB.Body.String())
	}

	// 2. Cross-KB unauthorized user fails closed (403 KB_ACCESS_DENIED)
	reqBob := httptest.NewRequest(http.MethodPut, "/api/documents/doc-1/chunks/c-1", bytes.NewBufferString(`{"override_content":"edited"}`))
	reqBob.Header.Set("Authorization", "Bearer "+bobTok)
	reqBob.Header.Set("X-KB-ID", "kb-a")
	recBob := httptest.NewRecorder()
	mux.ServeHTTP(recBob, reqBob)
	if recBob.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthorized KB caller, got %d body=%s", recBob.Code, recBob.Body.String())
	}

	// 3. Revoked token (auth_version) fails closed (401)
	store.revokedUIDs[7] = true
	reqRevoked := httptest.NewRequest(http.MethodPut, "/api/documents/doc-1/chunks/c-1", bytes.NewBufferString(`{"override_content":"edited"}`))
	reqRevoked.Header.Set("Authorization", "Bearer "+aliceTok)
	reqRevoked.Header.Set("X-KB-ID", "kb-a")
	recRevoked := httptest.NewRecorder()
	mux.ServeHTTP(recRevoked, reqRevoked)
	if recRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for revoked token, got %d body=%s", recRevoked.Code, recRevoked.Body.String())
	}
	store.revokedUIDs[7] = false

	// 4. Non-existent document returns 404
	reqNoDoc := httptest.NewRequest(http.MethodPut, "/api/documents/doc-missing/chunks/c-1", bytes.NewBufferString(`{"override_content":"edited"}`))
	reqNoDoc.Header.Set("Authorization", "Bearer "+aliceTok)
	reqNoDoc.Header.Set("X-KB-ID", "kb-a")
	recNoDoc := httptest.NewRecorder()
	mux.ServeHTTP(recNoDoc, reqNoDoc)
	if recNoDoc.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for missing document, got %d body=%s", recNoDoc.Code, recNoDoc.Body.String())
	}

	// 5. PUT /api/documents/doc-1/chunks/c-1 succeeds 200 OK
	reqPut := httptest.NewRequest(http.MethodPut, "/api/documents/doc-1/chunks/c-1", bytes.NewBufferString(`{"override_content":"Refined content","is_enabled":false,"qa_hints":["Q1"]}`))
	reqPut.Header.Set("Authorization", "Bearer "+aliceTok)
	reqPut.Header.Set("X-KB-ID", "kb-a")
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK {
		t.Fatalf("expected 200 on PUT chunk override, got %d body=%s", recPut.Code, recPut.Body.String())
	}
	if _, ok := store.overrides["kb-a|doc-1|c-1"]; !ok {
		t.Fatalf("expected override saved in store")
	}

	// 6. OpsWriteFreezeGuard returns 503 WRITE_FROZEN
	store.ovMu.Lock()
	store.writeFrozen = true
	store.ovMu.Unlock()
	reqFrozen := httptest.NewRequest(http.MethodDelete, "/api/documents/doc-1/chunks/c-1", nil)
	reqFrozen.Header.Set("Authorization", "Bearer "+aliceTok)
	reqFrozen.Header.Set("X-KB-ID", "kb-a")
	recFrozen := httptest.NewRecorder()
	mux.ServeHTTP(recFrozen, reqFrozen)
	if recFrozen.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 WRITE_FROZEN during freeze, got %d body=%s", recFrozen.Code, recFrozen.Body.String())
	}
	store.ovMu.Lock()
	store.writeFrozen = false
	store.ovMu.Unlock()

	// 7. Traversal/multi-segment DELETE /api/documents/doc-1/chunks/a/b and bad..seg fail closed 400 and NEVER delete parent doc!
	for _, badURL := range []string{
		"/api/documents/doc-1/chunks/a/b",
		"/api/documents/doc-1/chunks/bad..seg",
		"/api/documents/doc-1/chunks/a%2fb",
	} {
		reqTrav := httptest.NewRequest(http.MethodDelete, badURL, nil)
		reqTrav.Header.Set("Authorization", "Bearer "+aliceTok)
		reqTrav.Header.Set("X-KB-ID", "kb-a")
		recTrav := httptest.NewRecorder()
		mux.ServeHTTP(recTrav, reqTrav)
		if recTrav.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for invalid chunk path %q, got %d body=%s", badURL, recTrav.Code, recTrav.Body.String())
		}
	}
	if _, docExists := store.fakeLifecycleDocStore.docs["doc-1"]; !docExists || graphSvc.deleteCalls != 0 {
		t.Fatalf("traversal DELETE must not delete parent doc or graph")
	}

	// 8. CRITICAL ROUTE PRECEDENCE: DELETE /api/documents/doc-1/chunks/c-1 resets chunk override ONLY and NEVER deletes parent doc!
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/documents/doc-1/chunks/c-1", nil)
	reqDel.Header.Set("Authorization", "Bearer "+aliceTok)
	reqDel.Header.Set("X-KB-ID", "kb-a")
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 on DELETE chunk override, got %d body=%s", recDel.Code, recDel.Body.String())
	}
	var delResp map[string]interface{}
	_ = json.Unmarshal(recDel.Body.Bytes(), &delResp)
	if _, stillHasOverride := store.overrides["kb-a|doc-1|c-1"]; stillHasOverride {
		t.Fatalf("expected chunk override deleted")
	}
	docRow, docExists := store.fakeLifecycleDocStore.docs["doc-1"]
	if !docExists || docRow.DeletedAt != nil || graphSvc.deleteCalls != 0 {
		t.Fatalf("CRITICAL BUG: DELETE chunk override touched parent doc! docExists=%v doc=%+v graphDeleteCalls=%d", docExists, docRow, graphSvc.deleteCalls)
	}
}
