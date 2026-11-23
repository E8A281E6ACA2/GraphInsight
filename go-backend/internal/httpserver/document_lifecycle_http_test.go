package httpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
)

type fakeLifecycleDocStore struct {
	mu sync.Mutex

	docs       map[string]adminstore.DocumentRegistryItem
	stagings   map[string]adminstore.DocumentStagingItem
	audits     []string
	createErr  error
	getStageErr error
	claimErr   error
	bindErr    error
	tombErr    error
	restoreErr error
	markErr    error
	failAfterMaterialize bool
}

func newFakeLifecycleDocStore() *fakeLifecycleDocStore {
	return &fakeLifecycleDocStore{
		docs:     make(map[string]adminstore.DocumentRegistryItem),
		stagings: make(map[string]adminstore.DocumentStagingItem),
	}
}

func (s *fakeLifecycleDocStore) InsertDocument(_ context.Context, req adminstore.DocumentInsertRequest) (adminstore.DocumentRegistryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item := adminstore.DocumentRegistryItem{
		DocID:        req.DocID,
		KBID:         req.KBID,
		TenantID:     req.TenantID,
		ProjectID:    req.ProjectID,
		Name:         req.Name,
		RelativePath: req.RelativePath,
		SourceType:   adminstore.DocumentSourceTypeUpload,
		MimeType:     req.MimeType,
		Size:         req.Size,
		SHA256:       strings.ToLower(req.SHA256),
		Version:      maxInt(req.Version, 1),
		Status:       adminstore.DocumentStatusUploaded,
		GraphStatus:  adminstore.DocumentGraphStatusPending,
		VectorStatus: adminstore.DocumentVectorStatusPending,
		CreatedBy:    req.CreatedBy,
		UpdatedBy:    req.UpdatedBy,
		CreatedAt:    time.Now().UTC(),
	}
	s.docs[item.DocID] = item
	return item, nil
}

func (s *fakeLifecycleDocStore) GetDocument(_ context.Context, docID string) (adminstore.DocumentRegistryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.docs[docID]
	if !ok {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentNotFound
	}
	return item, nil
}

func (s *fakeLifecycleDocStore) ListDocumentsByKB(_ context.Context, query adminstore.DocumentListQuery) (adminstore.DocumentListResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	items := make([]adminstore.DocumentRegistryItem, 0)
	for _, doc := range s.docs {
		if doc.KBID == query.KBID && !isDocumentRowTombstoned(doc) {
			items = append(items, doc)
		}
	}
	return adminstore.DocumentListResult{Items: items, Total: len(items)}, nil
}

func (s *fakeLifecycleDocStore) MarkDocumentStatus(_ context.Context, req adminstore.DocumentStatusUpdate) (adminstore.DocumentRegistryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.markErr != nil {
		return adminstore.DocumentRegistryItem{}, s.markErr
	}
	if req.Status != nil && strings.EqualFold(strings.TrimSpace(*req.Status), adminstore.DocumentStatusDeleted) {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentValidation
	}
	doc, ok := s.docs[req.DocID]
	if !ok || isDocumentRowTombstoned(doc) {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentNotFound
	}
	if req.Status != nil {
		doc.Status = *req.Status
	}
	s.docs[req.DocID] = doc
	return doc, nil
}

func (s *fakeLifecycleDocStore) DeleteDocumentRow(_ context.Context, docID string, kbID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc, ok := s.docs[docID]
	if !ok || doc.KBID != kbID {
		return adminstore.ErrDocumentNotFound
	}
	delete(s.docs, docID)
	return nil
}

func (s *fakeLifecycleDocStore) DeleteDocumentRowsByKB(_ context.Context, kbID string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var n int64
	for id, doc := range s.docs {
		if doc.KBID == kbID {
			delete(s.docs, id)
			n++
		}
	}
	return n, nil
}

func (s *fakeLifecycleDocStore) CreateDocumentStaging(_ context.Context, req adminstore.DocumentStagingCreateRequest) (adminstore.DocumentStagingItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.createErr != nil {
		return adminstore.DocumentStagingItem{}, s.createErr
	}
	var idemPtr *string
	if strings.TrimSpace(req.IdempotencyKey) != "" {
		v := strings.TrimSpace(req.IdempotencyKey)
		idemPtr = &v
	}
	item := adminstore.DocumentStagingItem{
		ID:                 int64(len(s.stagings) + 1),
		StagingID:          req.StagingID,
		KBID:               req.KBID,
		TenantID:           req.TenantID,
		ProjectID:          req.ProjectID,
		PrincipalID:        req.PrincipalID,
		IdempotencyKey:     idemPtr,
		RequestFingerprint: strings.ToLower(req.RequestFingerprint),
		OriginalName:       req.OriginalName,
		StagedRelPath:      req.StagedRelPath,
		Size:               req.Size,
		SHA256:             strings.ToLower(req.SHA256),
		State:              adminstore.StagingStateStaged,
		StateEpoch:         1,
		CreatedAt:          time.Now().UTC(),
		UpdatedAt:          time.Now().UTC(),
	}
	s.stagings[item.StagingID] = item
	return item, nil
}

func (s *fakeLifecycleDocStore) GetDocumentStaging(_ context.Context, stagingID string) (adminstore.DocumentStagingItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.getStageErr != nil {
		return adminstore.DocumentStagingItem{}, s.getStageErr
	}
	item, ok := s.stagings[stagingID]
	if !ok {
		return adminstore.DocumentStagingItem{}, adminstore.ErrStagingNotFound
	}
	return item, nil
}

func (s *fakeLifecycleDocStore) GetBoundStagingByIdempotencyKey(_ context.Context, kbID string, idempotencyKey string) (adminstore.DocumentStagingItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, st := range s.stagings {
		if st.KBID == kbID && st.State == adminstore.StagingStateBound && st.IdempotencyKey != nil && *st.IdempotencyKey == idempotencyKey {
			return st, nil
		}
	}
	return adminstore.DocumentStagingItem{}, adminstore.ErrStagingNotFound
}

func (s *fakeLifecycleDocStore) MarkDocumentStagingAbandoned(_ context.Context, stagingID string, kbID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.stagings[stagingID]
	if ok && st.KBID == kbID && st.State == adminstore.StagingStateStaged {
		st.State = adminstore.StagingStateAbandoned
		st.StateEpoch++
		s.stagings[stagingID] = st
	}
	return nil
}

func (s *fakeLifecycleDocStore) ClaimStagingForCollection(_ context.Context, stagingID string, kbID string, cleanerOwner string, stagedCutoff time.Time) (adminstore.DocumentStagingItem, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.claimErr != nil {
		return adminstore.DocumentStagingItem{}, false, s.claimErr
	}
	st, ok := s.stagings[stagingID]
	if !ok || st.KBID != kbID {
		return adminstore.DocumentStagingItem{}, false, nil
	}
	if st.State == adminstore.StagingStateAbandoned || (st.State == adminstore.StagingStateStaged && !st.CreatedAt.After(stagedCutoff)) {
		st.State = adminstore.StagingStateCollectible
		st.StateEpoch++
		st.CleanerOwner = &cleanerOwner
		s.stagings[stagingID] = st
		return st, true, nil
	}
	return adminstore.DocumentStagingItem{}, false, nil
}

func (s *fakeLifecycleDocStore) CompleteStagingCollection(_ context.Context, stagingID string, expectedEpoch int64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.stagings[stagingID]
	if !ok || st.State != adminstore.StagingStateCollectible || st.StateEpoch != expectedEpoch {
		return adminstore.ErrStagingNotBindable
	}
	st.State = adminstore.StagingStateCollected
	st.StateEpoch++
	s.stagings[stagingID] = st
	return nil
}

func (s *fakeLifecycleDocStore) BindStagedDocument(ctx context.Context, req adminstore.DocumentBindRequest) (adminstore.DocumentBindResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.bindErr != nil {
		return adminstore.DocumentBindResult{}, s.bindErr
	}
	st, ok := s.stagings[req.StagingID]
	if !ok || st.KBID != req.KBID || st.State != adminstore.StagingStateStaged {
		return adminstore.DocumentBindResult{}, adminstore.ErrStagingNotBindable
	}
	if strings.TrimSpace(req.IdempotencyKey) != "" {
		for _, other := range s.stagings {
			if other.KBID == req.KBID && other.State == adminstore.StagingStateBound && other.IdempotencyKey != nil && *other.IdempotencyKey == req.IdempotencyKey {
				st.State = adminstore.StagingStateAbandoned
				st.StateEpoch++
				s.stagings[req.StagingID] = st
				if other.RequestFingerprint != req.RequestFingerprint {
					return adminstore.DocumentBindResult{}, adminstore.ErrIdempotencyConflict
				}
				doc := s.docs[*other.BoundDocID]
				return adminstore.DocumentBindResult{Document: doc, Staging: other, Replay: true}, nil
			}
		}
	}
	maxVer := 0
	for _, doc := range s.docs {
		if doc.KBID == req.KBID && doc.SHA256 == req.SHA256 {
			if doc.Version > maxVer {
				maxVer = doc.Version
			}
			if !isDocumentRowTombstoned(doc) {
				st.State = adminstore.StagingStateAbandoned
				st.StateEpoch++
				s.stagings[req.StagingID] = st
				return adminstore.DocumentBindResult{}, adminstore.ErrDocumentDuplicate
			}
		}
	}
	finalRel := req.RelativePath
	var rollbackArtifact func()
	if req.MaterializeTarget != nil {
		var matErr error
		finalRel, rollbackArtifact, matErr = req.MaterializeTarget(ctx)
		if matErr != nil {
			return adminstore.DocumentBindResult{}, matErr
		}
	}
	if s.failAfterMaterialize {
		if rollbackArtifact != nil {
			rollbackArtifact()
		}
		return adminstore.DocumentBindResult{}, errors.New("injected tx commit failure")
	}
	doc := adminstore.DocumentRegistryItem{
		DocID:        req.DocID,
		KBID:         req.KBID,
		TenantID:     req.TenantID,
		ProjectID:    req.ProjectID,
		Name:         finalRel,
		RelativePath: finalRel,
		SourceType:   adminstore.DocumentSourceTypeUpload,
		MimeType:     req.MimeType,
		Size:         req.Size,
		SHA256:       strings.ToLower(req.SHA256),
		Version:      maxVer + 1,
		Status:       adminstore.DocumentStatusUploaded,
		GraphStatus:  adminstore.DocumentGraphStatusPending,
		VectorStatus: adminstore.DocumentVectorStatusPending,
		CreatedBy:    req.PrincipalID,
		UpdatedBy:    req.PrincipalID,
		CreatedAt:    time.Now().UTC(),
	}
	s.docs[doc.DocID] = doc
	st.State = adminstore.StagingStateBound
	st.StateEpoch++
	st.BoundDocID = &doc.DocID
	s.stagings[st.StagingID] = st
	return adminstore.DocumentBindResult{Document: doc, Staging: st, Replay: false}, nil
}

func (s *fakeLifecycleDocStore) TombstoneDocument(_ context.Context, req adminstore.DocumentTombstoneRequest) (adminstore.DocumentRegistryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tombErr != nil {
		return adminstore.DocumentRegistryItem{}, s.tombErr
	}
	doc, ok := s.docs[req.DocID]
	if !ok || doc.KBID != req.KBID {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentNotFound
	}
	if isDocumentRowTombstoned(doc) {
		return doc, nil
	}
	now := time.Now().UTC()
	doc.Status = adminstore.DocumentStatusDeleted
	doc.DeletedAt = &now
	doc.DeleteEpoch++
	s.docs[req.DocID] = doc
	s.audits = append(s.audits, "document_deleted:"+doc.DocID)
	return doc, nil
}

func (s *fakeLifecycleDocStore) RestoreTombstonedDocument(_ context.Context, req adminstore.DocumentRestoreRequest) (adminstore.DocumentRegistryItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.restoreErr != nil {
		return adminstore.DocumentRegistryItem{}, s.restoreErr
	}
	doc, ok := s.docs[req.DocID]
	if !ok || doc.KBID != req.KBID {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentNotFound
	}
	if !isDocumentRowTombstoned(doc) {
		return adminstore.DocumentRegistryItem{}, adminstore.ErrDocumentNotDeleted
	}
	doc.Status = adminstore.DocumentStatusUploaded
	doc.DeletedAt = nil
	doc.Name = req.Name
	doc.RelativePath = req.RelativePath
	doc.Size = req.Size
	doc.SHA256 = req.SHA256
	s.docs[req.DocID] = doc
	s.audits = append(s.audits, "document_restored:"+doc.DocID)
	return doc, nil
}

type fakeDocLifecycleCompositeStore struct {
	*fakeAdminUserStore
	*fakeAdminConfigStore
	*fakeAdminLogStore
	*fakeAdminJobStore
	*fakeLifecycleDocStore
}

type countingGraphService struct {
	*stubGraphService
	deleteCalls int
}

func (g *countingGraphService) DeleteDocumentGraph(ctx context.Context, docID string, kbID string) (graph.DocumentGraphStats, error) {
	g.deleteCalls++
	return g.stubGraphService.DeleteDocumentGraph(ctx, docID, kbID)
}

func makeMultipartUploadReq(t *testing.T, urlPath string, filename string, content []byte, idemKey string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile("files", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = part.Write(content)
	_ = writer.Close()
	req := httptest.NewRequest(http.MethodPost, urlPath, &buf)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	return req
}

type scopeAwareFakeStore struct {
	*fakeAdminUserStore
	*fakeAdminConfigStore
	*fakeAdminLogStore
	*fakeLifecycleDocStore
	kbRows       map[string]adminstore.KnowledgeBaseItem
	userAllowedKB map[string]string
	revokedUIDs  map[int64]bool
}

func (s *scopeAwareFakeStore) GetKnowledgeBase(_ context.Context, id string) (adminstore.KnowledgeBaseItem, error) {
	if kb, ok := s.kbRows[id]; ok {
		return kb, nil
	}
	return adminstore.KnowledgeBaseItem{}, adminstore.ErrKBNotFound
}
func (s *scopeAwareFakeStore) ListKnowledgeBases(_ context.Context, _ adminstore.KBListQuery) (adminstore.KBListResult, error) {
	return adminstore.KBListResult{}, nil
}
func (s *scopeAwareFakeStore) ListAuthorizedKnowledgeBases(_ context.Context, _ []string, _ bool) ([]adminstore.KnowledgeBaseItem, error) {
	return nil, nil
}
func (s *scopeAwareFakeStore) CreateKnowledgeBase(_ context.Context, _ adminstore.KBCreateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}
func (s *scopeAwareFakeStore) UpdateKnowledgeBase(_ context.Context, _ adminstore.KBUpdateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}
func (s *scopeAwareFakeStore) ArchiveKnowledgeBase(_ context.Context, _ adminstore.KBArchiveRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}
func (s *scopeAwareFakeStore) DeleteKnowledgeBase(_ context.Context, _ adminstore.KBDeleteRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}
func (s *scopeAwareFakeStore) CheckPermission(_ context.Context, subject string, _ string, scopeMap map[string]string) (authz.CheckResult, error) {
	allowedKB, ok := s.userAllowedKB[strings.ToLower(strings.TrimSpace(subject))]
	if !ok {
		return authz.CheckResult{Allowed: false, Reason: "no_role"}, nil
	}
	if reqKB := strings.TrimSpace(scopeMap["x-kb-id"]); reqKB != "" && reqKB != allowedKB {
		return authz.CheckResult{Allowed: false, Reason: "cross_kb_denied"}, nil
	}
	return authz.CheckResult{Allowed: true, User: subject, Reason: "allow", Scope: scopeMap}, nil
}
func (s *scopeAwareFakeStore) CheckPermissionWithAuthVersion(ctx context.Context, subject string, permission string, scopeMap map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	if s.revokedUIDs[check.UID] {
		return authz.CheckResult{}, authz.ErrTokenRevoked
	}
	return s.CheckPermission(ctx, subject, permission, scopeMap)
}
func (s *scopeAwareFakeStore) AuthorizedKBIDs(_ context.Context, subject string, _ ...string) ([]string, bool, error) {
	if allowedKB, ok := s.userAllowedKB[strings.ToLower(strings.TrimSpace(subject))]; ok {
		return []string{allowedKB}, false, nil
	}
	return nil, false, nil
}
func (s *scopeAwareFakeStore) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, check adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	if s.revokedUIDs[check.UID] {
		return nil, false, authz.ErrTokenRevoked
	}
	return s.AuthorizedKBIDs(ctx, subject, perms...)
}

func testLifecycleMux(t *testing.T, docDir string, enforceAuth bool) (*http.ServeMux, config.Config, *scopeAwareFakeStore, *countingGraphService) {
	t.Helper()
	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := config.Config{
		AppName:                     "GraphInsight Go API",
		Version:                     "test",
		RBACEnforceBusinessAPI:      enforceAuth,
		AuthVersionEnforce:          enforceAuth,
		AdminSecretKey:              "test-secret",
		DocumentStoragePath:         docDir,
		DocumentStorageFallbackPath: docDir,
	}
	kbA := adminstore.KnowledgeBaseItem{ID: "kb-a", TenantID: "t-1", ProjectID: "p-1", Status: adminstore.KBStatusActive, StoragePrefix: "t-1/p-1/kb-a"}
	kbB := adminstore.KnowledgeBaseItem{ID: "kb-b", TenantID: "t-1", ProjectID: "p-1", Status: adminstore.KBStatusActive, StoragePrefix: "t-1/p-1/kb-b"}
	store := &scopeAwareFakeStore{
		fakeAdminUserStore:    &fakeAdminUserStore{},
		fakeAdminConfigStore:  &fakeAdminConfigStore{},
		fakeAdminLogStore:     &fakeAdminLogStore{},
		fakeLifecycleDocStore: newFakeLifecycleDocStore(),
		kbRows:                map[string]adminstore.KnowledgeBaseItem{"kb-a": kbA, "kb-b": kbB},
		userAllowedKB:         map[string]string{"alice@example.com": "kb-a", "bob@example.com": "kb-b"},
		revokedUIDs:           make(map[int64]bool),
	}
	graphSvc := &countingGraphService{stubGraphService: &stubGraphService{}}
	registerRoutes(mux, cfg, logger, graphSvc, nil, nil, nil, nil, nil, store)
	return mux, cfg, store, graphSvc
}

func issueVersionedTestJWT(t *testing.T, sub string, uid int64, av int64, secret string) string {
	t.Helper()
	now := time.Now().UTC().Unix()
	payload, _ := json.Marshal(map[string]interface{}{
		"sub": sub,
		"uid": uid,
		"av":  av,
		"iat": now,
		"exp": now + 3600,
	})
	return signRawJWTPayloadForTest(t, string(payload), secret)
}

func TestStagingManifestAndFailClosedOrphanDiscovery(t *testing.T) {
	t.Parallel()
	docDir := t.TempDir()
	mux, cfg, store, _ := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	kbA := store.kbRows["kb-a"]

	// Inject PG outage on CreateDocumentStaging -> 503, staging artifacts stay intact & secret-free.
	store.fakeLifecycleDocStore.createErr = errors.New("connection refused")
	secretIdemKey := "raw-idem-secret-header-123"
	req := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "orphan.txt", []byte("orphan-bytes"), secretIdemKey)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when staging DB down, got %d body=%s", rec.Code, rec.Body.String())
	}

	manifests, err := ScanStagingManifests(cfg, kbA)
	if err != nil || len(manifests) != 1 {
		t.Fatalf("expected 1 scanned manifest offline, got len=%d err=%v", len(manifests), err)
	}
	m := manifests[0]
	sum := sha256.Sum256([]byte("orphan-bytes"))
	if m.SHA256 != hex.EncodeToString(sum[:]) || m.Size != int64(len("orphan-bytes")) {
		t.Fatalf("unexpected manifest digest/size: %+v", m)
	}
	manifestBytes, _ := os.ReadFile(filepath.Join(docDir, kbA.StoragePrefix, ".staging", m.StagingID, "manifest.json"))
	manifestText := string(manifestBytes)
	for _, forbidden := range []string{secretIdemKey, aliceTok, docDir, "original_path", "trash_path"} {
		if strings.Contains(manifestText, forbidden) {
			t.Fatalf("manifest.json leaked forbidden string %q: %s", forbidden, manifestText)
		}
	}

	// Reconcile while DB returns error -> fail-closed 0 deletions!
	store.getStageErr = errors.New("pg down")
	repErr, recErr := ReconcileStagedOrphansForTest(context.Background(), cfg, kbA, store.fakeLifecycleDocStore, "cleaner-1", 0, time.Now().UTC().Add(time.Minute))
	if recErr == nil || len(repErr.CollectedOrphans) != 0 || len(repErr.CollectedStaged) != 0 {
		t.Fatalf("expected fail-closed reconcile error with 0 deletions, got rep=%+v err=%v", repErr, recErr)
	}
	if left, _ := ScanStagingManifests(cfg, kbA); len(left) != 1 {
		t.Fatalf("expected orphan staging directory preserved after DB error, got %d", len(left))
	}

	// Recover DB; even if an active doc shares the same sha256, ADV-6A-02 requires checking document_upload_stagings by staging_id ONLY.
	store.getStageErr = nil
	store.fakeLifecycleDocStore.createErr = nil
	_, _ = store.InsertDocument(context.Background(), adminstore.DocumentInsertRequest{
		DocID: "doc-existing-same-sha", KBID: kbA.ID, TenantID: kbA.TenantID, ProjectID: kbA.ProjectID,
		Name: "older.txt", RelativePath: "older.txt", Size: m.Size, SHA256: m.SHA256,
	})

	// Production default (gracePeriod <= 0 -> 5m) must spare fresh in-flight unrecorded manifests.
	repGrace, err := ReconcileStagedOrphans(context.Background(), cfg, kbA, store.fakeLifecycleDocStore, "cleaner-1", 0, time.Now().UTC())
	if err != nil || len(repGrace.CollectedOrphans) != 0 || repGrace.SkippedActive != 1 {
		t.Fatalf("expected default 5m grace period to spare fresh manifest, got rep=%+v err=%v", repGrace, err)
	}

	// Explicit test grace=0 collects the unrecorded orphan cleanly!
	repDone, err := ReconcileStagedOrphansForTest(context.Background(), cfg, kbA, store.fakeLifecycleDocStore, "cleaner-1", 0, time.Now().UTC().Add(time.Second))
	if err != nil || len(repDone.CollectedOrphans) != 1 || repDone.CollectedOrphans[0] != m.StagingID {
		t.Fatalf("expected unrecorded orphan collected despite matching active sha256, got rep=%+v err=%v", repDone, err)
	}
	if left, _ := ScanStagingManifests(cfg, kbA); len(left) != 0 {
		t.Fatalf("expected 0 remaining staging dirs, got %d", len(left))
	}
}

func TestExclusiveMaterializationAndNoOverwrite(t *testing.T) {
	t.Parallel()
	docDir := t.TempDir()
	mux, cfg, store, _ := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	kbA := store.kbRows["kb-a"]

	// Commit first upload alpha.txt with H1.
	req1 := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "alpha.txt", []byte("H1-original"), "k1")
	req1.Header.Set("Authorization", "Bearer "+aliceTok)
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("upload 1 failed: %d %s", rec1.Code, rec1.Body.String())
	}

	// Second upload ALSO named alpha.txt with H2 != H1 must NOT overwrite alpha.txt.
	req2 := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "alpha.txt", []byte("H2-distinct"), "k2")
	req2.Header.Set("Authorization", "Bearer "+aliceTok)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("upload 2 failed: %d %s", rec2.Code, rec2.Body.String())
	}
	var env2 struct {
		Data struct {
			Uploaded []map[string]interface{} `json:"uploaded"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &env2)
	rel2, _ := env2.Data.Uploaded[0]["relative_path"].(string)
	if rel2 == "" || rel2 == "alpha.txt" {
		t.Fatalf("expected distinct stamped filename on collision, got %q", rel2)
	}
	origBytes, _ := os.ReadFile(filepath.Join(docDir, kbA.StoragePrefix, "alpha.txt"))
	if string(origBytes) != "H1-original" {
		t.Fatalf("existing alpha.txt overwritten: %q", string(origBytes))
	}

	// Injected TX failure removes ONLY caller's newly created target file, preserving siblings.
	store.failAfterMaterialize = true
	req3 := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "alpha.txt", []byte("H3-rollback"), "k3")
	req3.Header.Set("Authorization", "Bearer "+aliceTok)
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on injected TX failure, got %d", rec3.Code)
	}
	origAfter, err1 := os.ReadFile(filepath.Join(docDir, kbA.StoragePrefix, "alpha.txt"))
	secondAfter, err2 := os.ReadFile(filepath.Join(docDir, kbA.StoragePrefix, rel2))
	if err1 != nil || string(origAfter) != "H1-original" || err2 != nil || string(secondAfter) != "H2-distinct" {
		t.Fatalf("sibling files corrupted on TX rollback: err1=%v err2=%v", err1, err2)
	}
}

func TestIdempotentUploadAuthFirstAndHTTPResponses(t *testing.T) {
	t.Parallel()
	docDir := t.TempDir()
	mux, cfg, store, _ := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)

	// Fresh idempotent upload
	req := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "doc.txt", []byte("body-1"), "idem-1")
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("fresh idempotent upload expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}
	var env struct {
		Data struct {
			IDReplay bool                     `json:"idempotent_replay"`
			Uploaded []map[string]interface{} `json:"uploaded"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Data.IDReplay || len(env.Data.Uploaded) != 1 {
		t.Fatalf("expected idempotent_replay=false and 1 doc, got %s", rec.Body.String())
	}
	docID := env.Data.Uploaded[0]["doc_id"].(string)

	// Same key + fingerprint -> 200 idempotent_replay=true with same docID
	reqReplay := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "doc.txt", []byte("body-1"), "idem-1")
	reqReplay.Header.Set("Authorization", "Bearer "+aliceTok)
	recReplay := httptest.NewRecorder()
	mux.ServeHTTP(recReplay, reqReplay)
	if recReplay.Code != http.StatusOK {
		t.Fatalf("replay expected 200, got %d body=%s", recReplay.Code, recReplay.Body.String())
	}
	var envReplay struct {
		Data struct {
			IDReplay bool                     `json:"idempotent_replay"`
			Uploaded []map[string]interface{} `json:"uploaded"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recReplay.Body.Bytes(), &envReplay)
	if !envReplay.Data.IDReplay || len(envReplay.Data.Uploaded) != 1 || envReplay.Data.Uploaded[0]["doc_id"] != docID {
		t.Fatalf("unexpected replay payload: %s", recReplay.Body.String())
	}

	// Same key + different body -> 409 IDEMPOTENCY_CONFLICT
	reqConflict := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "doc.txt", []byte("body-different"), "idem-1")
	reqConflict.Header.Set("Authorization", "Bearer "+aliceTok)
	recConflict := httptest.NewRecorder()
	mux.ServeHTTP(recConflict, reqConflict)
	if recConflict.Code != http.StatusConflict || !strings.Contains(recConflict.Body.String(), "IDEMPOTENCY_CONFLICT") {
		t.Fatalf("expected 409 IDEMPOTENCY_CONFLICT, got %d body=%s", recConflict.Code, recConflict.Body.String())
	}

	// Different key + identical content -> 409 DOCUMENT_DUPLICATE
	reqDup := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "doc.txt", []byte("body-1"), "idem-2")
	reqDup.Header.Set("Authorization", "Bearer "+aliceTok)
	recDup := httptest.NewRecorder()
	mux.ServeHTTP(recDup, reqDup)
	if recDup.Code != http.StatusConflict || !strings.Contains(recDup.Body.String(), "DOCUMENT_DUPLICATE") {
		t.Fatalf("expected 409 DOCUMENT_DUPLICATE, got %d body=%s", recDup.Code, recDup.Body.String())
	}

	// Revoke user -> retry (idem-1, body-1) fails 401 TOKEN_REVOKED with 0 metadata
	store.revokedUIDs[7] = true
	reqRev := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "doc.txt", []byte("body-1"), "idem-1")
	reqRev.Header.Set("Authorization", "Bearer "+aliceTok)
	recRev := httptest.NewRecorder()
	mux.ServeHTTP(recRev, reqRev)
	if recRev.Code != http.StatusUnauthorized || strings.Contains(recRev.Body.String(), docID) {
		t.Fatalf("expected 401 and 0 leaked metadata on revoked replay, got %d body=%s", recRev.Code, recRev.Body.String())
	}
}

func TestTombstoneFirstDeleteAndReadGateAntiTOCTOU(t *testing.T) {
	t.Parallel()
	docDir := t.TempDir()
	mux, cfg, store, graphSvc := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	bobTok := issueVersionedTestJWT(t, "bob@example.com", 8, 1, cfg.AdminSecretKey)
	kbB := store.kbRows["kb-b"]

	// Upload secret doc into KB-B as Bob.
	secretContent := []byte("B_SECRET_CONFIDENTIAL_PAYLOAD")
	reqUp := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-b", "secret.txt", secretContent, "kb-b-1")
	reqUp.Header.Set("Authorization", "Bearer "+bobTok)
	recUp := httptest.NewRecorder()
	mux.ServeHTTP(recUp, reqUp)
	if recUp.Code != http.StatusOK {
		t.Fatalf("kb-b upload failed: %d %s", recUp.Code, recUp.Body.String())
	}
	var upEnv struct {
		Data struct {
			Uploaded []map[string]interface{} `json:"uploaded"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recUp.Body.Bytes(), &upEnv)
	docB := upEnv.Data.Uploaded[0]["doc_id"].(string)

	// (a) No/spoofed headers -> 401, 0 secret bytes
	for _, ep := range []string{"/api/documents/" + docB + "?kb_id=kb-b", "/api/documents/" + docB + "/content?kb_id=kb-b", "/api/documents/" + docB + "/download?kb_id=kb-b"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		req.Header.Set("x-auth-user-id", "8")
		req.Header.Set("X-Go-Authz", "allow")
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "B_SECRET") {
			t.Fatalf("unauth %s expected 401 and 0 secret bytes, got %d body=%s", ep, rec.Code, rec.Body.String())
		}
	}

	// (b) Cross-KB: Alice (KB-A only) requesting kb_id=kb-b -> 403; requesting kb_id=kb-a with docB -> 404
	recCross1 := httptest.NewRecorder()
	reqCross1 := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"/content?kb_id=kb-b", nil)
	reqCross1.Header.Set("Authorization", "Bearer "+aliceTok)
	mux.ServeHTTP(recCross1, reqCross1)
	if recCross1.Code != http.StatusForbidden || strings.Contains(recCross1.Body.String(), "B_SECRET") {
		t.Fatalf("expected 403 KB_ACCESS_DENIED, got %d body=%s", recCross1.Code, recCross1.Body.String())
	}
	recCross2 := httptest.NewRecorder()
	reqCross2 := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"/download?kb_id=kb-a", nil)
	reqCross2.Header.Set("Authorization", "Bearer "+aliceTok)
	mux.ServeHTTP(recCross2, reqCross2)
	if recCross2.Code != http.StatusNotFound || strings.Contains(recCross2.Body.String(), "B_SECRET") {
		t.Fatalf("expected 404 KB_NOT_FOUND, got %d body=%s", recCross2.Code, recCross2.Body.String())
	}

	// (c) Authorized Bob reads metadata, /content, /download
	recMeta := httptest.NewRecorder()
	reqMeta := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"?kb_id=kb-b", nil)
	reqMeta.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recMeta, reqMeta)
	if recMeta.Code != http.StatusOK || strings.Contains(recMeta.Body.String(), docDir) {
		t.Fatalf("meta read failed or leaked host path: %d body=%s", recMeta.Code, recMeta.Body.String())
	}
	recContent := httptest.NewRecorder()
	reqContent := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"/download?kb_id=kb-b", nil)
	reqContent.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recContent, reqContent)
	if recContent.Code != http.StatusOK || recContent.Body.String() != string(secretContent) {
		t.Fatalf("download expected 200 exact bytes, got %d body=%q", recContent.Code, recContent.Body.String())
	}
	if recContent.Header().Get("Cache-Control") != "no-store" || recContent.Header().Get("X-Content-Type-Options") != "nosniff" || recContent.Header().Get("X-Document-SHA256") == "" {
		t.Fatalf("missing security/integrity headers: %+v", recContent.Header())
	}

	// (d) Tamper disk bytes -> 503 DOCUMENT_INTEGRITY_ERROR with ZERO leaked content bytes!
	physPath := filepath.Join(docDir, kbB.StoragePrefix, "secret.txt")
	_ = os.WriteFile(physPath, []byte("TAMPERED_SAME_LEN_CHECK_FAILS"), 0o644)
	recTamper := httptest.NewRecorder()
	reqTamper := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"/content?kb_id=kb-b", nil)
	reqTamper.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recTamper, reqTamper)
	if recTamper.Code != http.StatusServiceUnavailable || !strings.Contains(recTamper.Body.String(), "DOCUMENT_INTEGRITY_ERROR") || strings.Contains(recTamper.Body.String(), "TAMPERED") {
		t.Fatalf("expected 503 DOCUMENT_INTEGRITY_ERROR with 0 leaked file bytes, got %d body=%s", recTamper.Code, recTamper.Body.String())
	}
	_ = os.WriteFile(physPath, secretContent, 0o644)

	// (e) Tombstone DB outage -> 0 file moves, 0 graph deletes!
	store.tombErr = errors.New("pg down")
	recDelFail := httptest.NewRecorder()
	reqDelFail := httptest.NewRequest(http.MethodDelete, "/api/documents/"+docB+"?kb_id=kb-b&purge_graph=true", nil)
	reqDelFail.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recDelFail, reqDelFail)
	if recDelFail.Code != http.StatusServiceUnavailable || graphSvc.deleteCalls != 0 {
		t.Fatalf("expected 503 and 0 graph deletes on tombstone error, got %d deleteCalls=%d", recDelFail.Code, graphSvc.deleteCalls)
	}
	if _, statErr := os.Stat(physPath); statErr != nil {
		t.Fatalf("active file must remain untouched on tombstone outage: %v", statErr)
	}

	// (f) Succeed DELETE -> tombstones first, moves to trash, read gate immediately returns 404, MarkDocumentStatus rejects overwrite.
	store.tombErr = nil
	recDelOK := httptest.NewRecorder()
	reqDelOK := httptest.NewRequest(http.MethodDelete, "/api/documents/"+docB+"?kb_id=kb-b&purge_graph=false", nil)
	reqDelOK.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recDelOK, reqDelOK)
	if recDelOK.Code != http.StatusOK {
		t.Fatalf("delete expected 200, got %d body=%s", recDelOK.Code, recDelOK.Body.String())
	}
	recDelAgain := httptest.NewRecorder()
	reqDelAgain := httptest.NewRequest(http.MethodDelete, "/api/documents/"+docB+"?kb_id=kb-b&purge_graph=false", nil)
	reqDelAgain.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recDelAgain, reqDelAgain)
	if recDelAgain.Code != http.StatusOK || !strings.Contains(recDelAgain.Body.String(), `"already_deleted":true`) {
		t.Fatalf("repeated delete expected idempotent 200, got %d body=%s", recDelAgain.Code, recDelAgain.Body.String())
	}
	newStatus := adminstore.DocumentStatusIndexed
	if _, markErr := store.MarkDocumentStatus(context.Background(), adminstore.DocumentStatusUpdate{DocID: docB, Status: &newStatus}); !errors.Is(markErr, adminstore.ErrDocumentNotFound) {
		t.Fatalf("expected ErrDocumentNotFound updating tombstoned doc status, got %v", markErr)
	}

	recReadTomb := httptest.NewRecorder()
	reqReadTomb := httptest.NewRequest(http.MethodGet, "/api/documents/"+docB+"/content?kb_id=kb-b", nil)
	reqReadTomb.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recReadTomb, reqReadTomb)
	if recReadTomb.Code != http.StatusNotFound {
		t.Fatalf("expected 404 reading tombstoned doc, got %d body=%s", recReadTomb.Code, recReadTomb.Body.String())
	}

	// (g) Corrupt trash file before restore -> 503 DOCUMENT_INTEGRITY_ERROR; restore after fixing -> 200
	rec, err := findDeletedDocumentRecordByID(slog.New(slog.NewTextHandler(io.Discard, nil)), cfg, docB)
	if err != nil || rec == nil {
		t.Fatalf("expected trash record for docB: %v", err)
	}
	_ = os.WriteFile(rec.Meta.TrashPath, []byte("BAD_TRASH_DATA"), 0o644)
	recRestBad := httptest.NewRecorder()
	reqRestBad := httptest.NewRequest(http.MethodPost, "/api/documents/"+docB+"/restore?kb_id=kb-b", nil)
	reqRestBad.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recRestBad, reqRestBad)
	if recRestBad.Code != http.StatusServiceUnavailable || !strings.Contains(recRestBad.Body.String(), "DOCUMENT_INTEGRITY_ERROR") {
		t.Fatalf("expected 503 DOCUMENT_INTEGRITY_ERROR on tampered trash restore, got %d body=%s", recRestBad.Code, recRestBad.Body.String())
	}
	_ = os.WriteFile(rec.Meta.TrashPath, secretContent, 0o644)
	recRestOK := httptest.NewRecorder()
	reqRestOK := httptest.NewRequest(http.MethodPost, "/api/documents/"+docB+"/restore?kb_id=kb-b", nil)
	reqRestOK.Header.Set("Authorization", "Bearer "+bobTok)
	mux.ServeHTTP(recRestOK, reqRestOK)
	if recRestOK.Code != http.StatusOK || !strings.Contains(recRestOK.Body.String(), `"delete_epoch":1`) {
		t.Fatalf("expected 200 preserving delete_epoch=1 on restore, got %d body=%s", recRestOK.Code, recRestOK.Body.String())
	}
}
