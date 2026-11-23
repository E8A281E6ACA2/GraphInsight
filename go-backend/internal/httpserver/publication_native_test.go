package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
)

type fakeAdminPublicationStore struct {
	*scopeAwareFakeStore
	pubs map[string]adminstore.PublicationInfo
	err  error
}

func (s *fakeAdminPublicationStore) CheckPermission(ctx context.Context, subject string, permission string, scopeMap map[string]string) (authz.CheckResult, error) {
	if strings.EqualFold(strings.TrimSpace(subject), "global@example.com") {
		return authz.CheckResult{Allowed: true, User: subject, Reason: "allow_global", Scope: scopeMap}, nil
	}
	return s.scopeAwareFakeStore.CheckPermission(ctx, subject, permission, scopeMap)
}

func (s *fakeAdminPublicationStore) CheckPermissionWithAuthVersion(ctx context.Context, subject string, permission string, scopeMap map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error) {
	if s.revokedUIDs[check.UID] {
		return authz.CheckResult{}, authz.ErrTokenRevoked
	}
	return s.CheckPermission(ctx, subject, permission, scopeMap)
}

func (s *fakeAdminPublicationStore) AuthorizedKBIDs(ctx context.Context, subject string, perms ...string) ([]string, bool, error) {
	if strings.EqualFold(strings.TrimSpace(subject), "global@example.com") {
		return nil, true, nil
	}
	return s.scopeAwareFakeStore.AuthorizedKBIDs(ctx, subject, perms...)
}

func (s *fakeAdminPublicationStore) AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, check adminstore.AuthVersionCheck, perms ...string) ([]string, bool, error) {
	if s.revokedUIDs[check.UID] {
		return nil, false, authz.ErrTokenRevoked
	}
	return s.AuthorizedKBIDs(ctx, subject, perms...)
}

func (s *fakeAdminPublicationStore) GetCurrentPublication(_ context.Context, kbID string, docID string) (adminstore.PublicationInfo, error) {
	if s.err != nil {
		return adminstore.PublicationInfo{}, s.err
	}
	pub, ok := s.pubs[kbID+"::"+docID]
	if !ok {
		return adminstore.PublicationInfo{}, adminstore.ErrPublicationNotFound
	}
	return pub, nil
}

func TestNativeDocumentPublicationRouteMatrix(t *testing.T) {
	t.Parallel()

	docDir := t.TempDir()
	_, cfg, baseStore, _ := testLifecycleMux(t, docDir, true)
	baseStore.kbRows["kb-archived"] = adminstore.KnowledgeBaseItem{ID: "kb-archived", TenantID: "t-1", ProjectID: "p-1", Status: adminstore.KBStatusArchived}
	baseStore.kbRows["kb-deleting"] = adminstore.KnowledgeBaseItem{ID: "kb-deleting", TenantID: "t-1", ProjectID: "p-1", Status: adminstore.KBStatusDeleting}
	baseStore.userAllowedKB["arch@example.com"] = "kb-archived"
	baseStore.userAllowedKB["del@example.com"] = "kb-deleting"

	now := time.Now().UTC()
	_, _ = baseStore.InsertDocument(context.Background(), adminstore.DocumentInsertRequest{
		DocID: "doc-pub", KBID: "kb-a", TenantID: "t-1", ProjectID: "p-1",
		Name: "a.txt", RelativePath: "a.txt", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
	})
	_, _ = baseStore.InsertDocument(context.Background(), adminstore.DocumentInsertRequest{
		DocID: "doc-staging", KBID: "kb-a", TenantID: "t-1", ProjectID: "p-1",
		Name: "s.txt", RelativePath: "s.txt", SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
	})
	_, _ = baseStore.InsertDocument(context.Background(), adminstore.DocumentInsertRequest{
		DocID: "doc-tomb", KBID: "kb-a", TenantID: "t-1", ProjectID: "p-1",
		Name: "t.txt", RelativePath: "t.txt", SHA256: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc",
	})
	rowTomb := baseStore.docs["doc-tomb"]
	rowTomb.DeletedAt = &now
	baseStore.docs["doc-tomb"] = rowTomb

	pubStore := &fakeAdminPublicationStore{
		scopeAwareFakeStore: baseStore,
		pubs: map[string]adminstore.PublicationInfo{
			"kb-a::doc-pub": {
				KBID:              "kb-a",
				DocID:             "doc-pub",
				CurrentGeneration: 2,
				CurrentManifestID: "pub-kb-a-doc-pub-g2",
				RevisionDigest:    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef",
				GraphNamespace:    "gi_pub_kb-a_doc-pub_g2_e1",
				GraphStatus:       "ready",
				VectorStatus:      "skipped",
				Stale:             false,
				Version:           2,
				UpdatedAt:         now,
			},
		},
	}

	mux := http.NewServeMux()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	registerRoutes(mux, cfg, logger, nil, nil, nil, nil, nil, nil, pubStore)

	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	archTok := issueVersionedTestJWT(t, "arch@example.com", 8, 1, cfg.AdminSecretKey)
	delTok := issueVersionedTestJWT(t, "del@example.com", 9, 1, cfg.AdminSecretKey)
	globalTok := issueVersionedTestJWT(t, "global@example.com", 10, 1, cfg.AdminSecretKey)
	revokedTok := issueVersionedTestJWT(t, "alice@example.com", 99, 1, cfg.AdminSecretKey)
	baseStore.revokedUIDs[99] = true

	// 1. Unknown admin doc subpath -> 404 NOT_FOUND with go-native owner
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub/unknown", nil)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || rec.Header().Get(routeOwnerHeader) != "go-native" {
		t.Fatalf("unknown subpath expected 404 go-native, got %d owner=%s", rec.Code, rec.Header().Get(routeOwnerHeader))
	}

	// 2. Non-GET method -> 405
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/admin/documents/doc-pub/publication?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST expected 405, got %d", rec.Code)
	}

	// 3. Unauthenticated / revoked token -> 401 BEFORE store nil check
	nilStoreMux := http.NewServeMux()
	registerRoutes(nilStoreMux, cfg, logger, nil, nil, nil, nil, nil, nil, nil)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub/publication?kb_id=kb-a", nil)
	nilStoreMux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated against nil store expected 401 before 503, got %d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub/publication?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+revokedTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token expected 401, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Archived / Deleting KB -> 409; cross-scope KB -> 403; missing KB -> 404
	for _, tc := range []struct {
		kbID string
		tok  string
		want int
	}{
		{"kb-archived", archTok, http.StatusConflict},
		{"kb-deleting", delTok, http.StatusConflict},
		{"kb-b", aliceTok, http.StatusForbidden},
		{"kb-missing", globalTok, http.StatusNotFound},
	} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub/publication?kb_id="+tc.kbID, nil)
		req.Header.Set("Authorization", "Bearer "+tc.tok)
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("kb=%s expected %d, got %d body=%s", tc.kbID, tc.want, rec.Code, rec.Body.String())
		}
	}

	// 5. Tombstoned / missing doc -> 404 KB_NOT_FOUND
	for _, docID := range []string{"doc-tomb", "doc-missing"} {
		rec = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/"+docID+"/publication?kb_id=kb-a", nil)
		req.Header.Set("Authorization", "Bearer "+aliceTok)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("doc=%s expected 404, got %d", docID, rec.Code)
		}
	}

	// 6. Unpublished / staging-only doc -> 404 PUBLICATION_NOT_FOUND
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-staging/publication?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unpublished doc expected 404, got %d", rec.Code)
	}
	var stagingResp APIResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &stagingResp)
	sData, _ := stagingResp.Data.(map[string]interface{})
	if sData["error_code"] != "PUBLICATION_NOT_FOUND" {
		t.Fatalf("expected PUBLICATION_NOT_FOUND, got %#v", sData)
	}

	// 7. Published doc -> 200 JSON with expected fields
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/admin/documents/doc-pub/publication?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+aliceTok)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Header().Get(routeOwnerHeader) != "go-native" {
		t.Fatalf("published doc expected 200 go-native, got %d body=%s", rec.Code, rec.Body.String())
	}
	var okResp APIResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &okResp); err != nil {
		t.Fatalf("decode ok response: %v", err)
	}
	data, _ := okResp.Data.(map[string]interface{})
	if data["current_generation"] != float64(2) || data["current_manifest_id"] != "pub-kb-a-doc-pub-g2" ||
		data["graph_status"] != "ready" || data["vector_status"] != "skipped" || data["stale"] != false {
		t.Fatalf("unexpected publication payload: %#v", data)
	}
}
