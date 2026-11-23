package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

func TestADV14A02And03PathParsing(t *testing.T) {
	t.Parallel()

	// ADV-14A-02: parseDocumentReadSubpath
	docID, mode, ok := parseDocumentReadSubpath("/api/documents/doc-123/chunks")
	if !ok || docID != "doc-123" || mode != "chunks" {
		t.Fatalf("expected (doc-123, chunks, true), got (%q, %q, %v)", docID, mode, ok)
	}
	for _, bad := range []string{
		"/api/documents/doc-123/chunks/",
		"/api/documents/doc-123/chunks/extra",
		"/api/documents/doc-123/unknown",
	} {
		if _, _, valid := parseDocumentReadSubpath(bad); valid {
			t.Fatalf("expected invalid subpath for %s", bad)
		}
	}

	// ADV-14A-03: parseKBResourceID
	if got := parseKBResourceID("/api/v1/admin/knowledge-bases/preview-chunks"); got != "" {
		t.Fatalf("expected empty kb_id for preview-chunks, got %q", got)
	}
	if got := parseKBResourceID("/api/v1/admin/knowledge-bases/kb-abc/publications"); got != "kb-abc" {
		t.Fatalf("expected kb-abc for publications route, got %q", got)
	}
	if got := parseKBResourceID("/api/v1/admin/knowledge-bases/kb-abc/archive"); got != "kb-abc" {
		t.Fatalf("expected kb-abc for archive route, got %q", got)
	}
}

func TestBuildPreviewChunksStrategiesAndValidation(t *testing.T) {
	t.Parallel()

	// 1. Fixed strategy with UTF-8 Chinese + overlap
	sz := 64
	ov := 16
	respFixed, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         strings.Repeat("知识图谱智能问答系统。", 15),
		Strategy:     "fixed",
		ChunkSize:    &sz,
		ChunkOverlap: &ov,
	})
	if err != nil {
		t.Fatalf("fixed preview failed: %v", err)
	}
	if respFixed.TotalChunks < 3 || respFixed.Chunks[0].OverlapChars != 0 || respFixed.Chunks[1].OverlapChars != 16 {
		t.Fatalf("unexpected fixed chunks: %+v", respFixed)
	}

	// 2. Paragraph strategy
	respPara, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "First paragraph about Neo4j.\n\nSecond paragraph about Milvus.\n\nThird paragraph about GraphRAG.",
		Strategy:     "paragraph",
		ChunkSize:    &sz,
		ChunkOverlap: &ov,
	})
	if err != nil {
		t.Fatalf("paragraph preview failed: %v", err)
	}
	if respPara.TotalChunks < 2 {
		t.Fatalf("expected >= 2 paragraph chunks, got %d", respPara.TotalChunks)
	}

	// 3. Markdown heading strategy preserves breadcrumb
	respMD, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "# Overview\nIntro line.\n\n## Architecture\n" + strings.Repeat("Details about Go net/http server. ", 4),
		Strategy:     "markdown",
		ChunkSize:    &sz,
		ChunkOverlap: &ov,
	})
	if err != nil {
		t.Fatalf("markdown preview failed: %v", err)
	}
	if respMD.TotalChunks < 2 || !strings.Contains(respMD.Chunks[1].Text, "## Architecture") {
		t.Fatalf("expected heading breadcrumb in markdown chunks, got %+v", respMD.Chunks)
	}

	// 4. Regex strategy & validation errors
	respRegex, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "part1---part2---part3---part4---part5---part6---part7---part8---part9",
		Strategy:     "regex",
		ChunkSize:    &sz,
		ChunkOverlap: &ov,
		RegexPattern: `---+`,
	})
	if err != nil {
		t.Fatalf("regex preview failed: %v", err)
	}
	if respRegex.TotalChunks < 1 {
		t.Fatalf("expected regex chunks")
	}

	if _, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "abc",
		Strategy:     "regex",
		RegexPattern: "[invalid",
	}); err == nil {
		t.Fatalf("expected invalid regex error")
	}
	if _, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "abc",
		Strategy:     "regex",
		RegexPattern: strings.Repeat("a", 257),
	}); err == nil {
		t.Fatalf("expected >256 rune regex error")
	}
	badSize := 32
	if _, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:      "abc",
		Strategy:  "fixed",
		ChunkSize: &badSize,
	}); err == nil {
		t.Fatalf("expected chunk_size < 64 error")
	}
	badOv := 64
	if _, err := BuildPreviewChunks(ChunkPreviewRequest{
		Text:         "abc",
		Strategy:     "fixed",
		ChunkSize:    &sz,
		ChunkOverlap: &badOv,
	}); err == nil {
		t.Fatalf("expected chunk_overlap >= chunk_size error")
	}
}

type fakeStage14KBAndDocStore struct {
	*scopeAwareFakeStore
	chunksResult adminstore.DocumentChunksResult
	pubSummary   adminstore.KBPublicationsSummary
}

func (s *fakeStage14KBAndDocStore) CheckPermission(_ context.Context, subject string, perm string, _ map[string]string) (authz.CheckResult, error) {
	if strings.Contains(subject, "denied") {
		return authz.CheckResult{Allowed: false, Reason: "denied"}, nil
	}
	return authz.CheckResult{Allowed: true, UserID: 1, User: subject, Email: subject, AuthVersion: 1}, nil
}

func (s *fakeStage14KBAndDocStore) CheckPermissionWithAuthVersion(ctx context.Context, subject string, perm string, scopeMap map[string]string, _ adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	return s.CheckPermission(ctx, subject, perm, scopeMap)
}

func (s *fakeStage14KBAndDocStore) ListDocumentChunks(_ context.Context, req adminstore.DocumentChunksQuery) (adminstore.DocumentChunksResult, error) {
	if req.DocID == "doc-missing" {
		return adminstore.DocumentChunksResult{}, adminstore.ErrDocumentNotFound
	}
	return s.chunksResult, nil
}

func (s *fakeStage14KBAndDocStore) GetKBPublicationsSummary(_ context.Context, kbID string) (adminstore.KBPublicationsSummary, error) {
	return s.pubSummary, nil
}

func TestKBPreviewChunksPublicationsAndDocChunksHTTP(t *testing.T) {
	t.Parallel()
	_, _, base, _ := testLifecycleMux(t, t.TempDir(), true)
	base.kbRows["kb-1"] = adminstore.KnowledgeBaseItem{
		ID:        "kb-1",
		TenantID:  "t-1",
		ProjectID: "p-1",
		Name:      "KB One",
		Status:    adminstore.KBStatusActive,
	}
	base.docs["doc-1"] = adminstore.DocumentRegistryItem{
		DocID:     "doc-1",
		KBID:      "kb-1",
		TenantID:  "t-1",
		ProjectID: "p-1",
		Name:      "guide.md",
		Status:    adminstore.DocumentStatusIndexed,
	}

	st := &fakeStage14KBAndDocStore{
		scopeAwareFakeStore: base,
		chunksResult: adminstore.DocumentChunksResult{
			KBID:  "kb-1",
			DocID: "doc-1",
			Total: 1,
			Limit: 50,
			Chunks: []adminstore.DocumentChunkItem{
				{ChunkID: "c-1", Content: "chunk text", ContentRevision: 1, GraphStatus: "indexed", VectorStatus: "indexed", EditedAt: time.Now().UTC()},
			},
		},
		pubSummary: adminstore.KBPublicationsSummary{
			KBID:             "kb-1",
			PublishedCount:   1,
			PendingGCCount:   0,
			DeletedDocsCount: 2,
			Publications:     []adminstore.KBPublicationItem{},
		},
	}

	cfg := config.Config{
		AdminSecretKey:         "kb-test-secret",
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
	}
	guard := newBusinessPermissionGuard(cfg, newTestLogger(), st)
	kbHandler := buildAdminKnowledgeBasesHandler(newTestLogger(), guard, st, st)
	docReadHandler := buildNativeDocumentReadHandler(cfg, newTestLogger(), guard, st, st)

	// 1. POST /api/v1/admin/knowledge-bases/preview-chunks works cleanly
	reqPrev := httptest.NewRequest(http.MethodPost, "/api/v1/admin/knowledge-bases/preview-chunks", bytes.NewBufferString(`{"text":"hello world","strategy":"fixed","chunk_size":128,"chunk_overlap":16}`))
	reqPrev.Header.Set("Authorization", "Bearer "+issueVersionedTestJWT(t, "admin@example.com", 1, 1, "kb-test-secret"))
	recPrev := httptest.NewRecorder()
	kbHandler.ServeHTTP(recPrev, reqPrev)
	if recPrev.Code != http.StatusOK {
		t.Fatalf("expected 200 from preview-chunks, got %d (%s)", recPrev.Code, recPrev.Body.String())
	}
	var prevEnv struct {
		Data ChunkPreviewResponse `json:"data"`
	}
	_ = json.Unmarshal(recPrev.Body.Bytes(), &prevEnv)
	if prevEnv.Data.TotalChunks != 1 {
		t.Fatalf("expected 1 preview chunk, got %+v", prevEnv.Data)
	}

	// 2. GET /api/v1/admin/knowledge-bases/kb-1/publications
	reqPub := httptest.NewRequest(http.MethodGet, "/api/v1/admin/knowledge-bases/kb-1/publications", nil)
	reqPub.Header.Set("Authorization", "Bearer "+issueVersionedTestJWT(t, "admin@example.com", 1, 1, "kb-test-secret"))
	recPub := httptest.NewRecorder()
	kbHandler.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusOK {
		t.Fatalf("expected 200 from publications, got %d (%s)", recPub.Code, recPub.Body.String())
	}

	// 3. GET /api/documents/doc-1/chunks
	reqChunks := httptest.NewRequest(http.MethodGet, "/api/documents/doc-1/chunks?offset=0&limit=10", nil)
	reqChunks.Header.Set("Authorization", "Bearer "+issueVersionedTestJWT(t, "admin@example.com", 1, 1, "kb-test-secret"))
	reqChunks.Header.Set("X-KB-ID", "kb-1")
	recChunks := httptest.NewRecorder()
	docReadHandler.ServeHTTP(recChunks, reqChunks)
	if recChunks.Code != http.StatusOK {
		t.Fatalf("expected 200 from /api/documents/doc-1/chunks, got %d (%s)", recChunks.Code, recChunks.Body.String())
	}
}
