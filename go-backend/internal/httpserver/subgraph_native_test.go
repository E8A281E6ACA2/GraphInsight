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
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
)

type fakeBoundedGraphSvc struct {
	lastSubgraphReq graph.BoundedSubgraphRequest
	lastExpandReq   graph.SubgraphExpandRequest
}

func (f *fakeBoundedGraphSvc) QueryBoundedSubgraph(_ context.Context, req graph.BoundedSubgraphRequest) (graph.BoundedSubgraphResponse, error) {
	f.lastSubgraphReq = req
	maxN, maxE := graph.ClampSubgraphLimits(req.MaxNodes, req.MaxEdges)
	return graph.BoundedSubgraphResponse{
		Nodes: []graph.SubgraphNodeDTO{
			{ID: "ek_1", EntityKey: "ek_1", Name: "Kiln A", EntityType: "Device", KBID: req.KBIDs[0]},
		},
		Edges:           []graph.SubgraphEdgeDTO{},
		Truncated:       req.MaxNodes > maxN,
		TotalCandidates: maxN + 1,
		AppliedMaxNodes: maxN,
		AppliedMaxEdges: maxE,
	}, nil
}

func (f *fakeBoundedGraphSvc) ExpandSubgraphNeighborhood(_ context.Context, req graph.SubgraphExpandRequest) (graph.BoundedSubgraphResponse, error) {
	f.lastExpandReq = req
	capN := graph.ClampExpandLimit(req.MaxNewNodes)
	return graph.BoundedSubgraphResponse{
		Nodes: []graph.SubgraphNodeDTO{
			{ID: req.EntityKey, EntityKey: req.EntityKey, Name: "Kiln A", EntityType: "Device", KBID: req.KBIDs[0]},
		},
		Edges:           []graph.SubgraphEdgeDTO{},
		Truncated:       req.MaxNewNodes > capN,
		TotalCandidates: capN + 1,
		AppliedMaxNodes: capN,
		AppliedMaxEdges: graph.MaxSubgraphEdgesHardCap,
	}, nil
}

type wp6MockStore struct {
	*stage19SnapStore
	kbs        map[string]adminstore.KnowledgeBaseItem
	fedMeta    map[string]adminstore.KBFederationMeta
	enrichment adminstore.SubgraphEnrichment
	apiKey     adminstore.AuthenticatedAPIKey
}

func newWP6MockStore() *wp6MockStore {
	return &wp6MockStore{
		stage19SnapStore: &stage19SnapStore{stage19MockStore: newStage19MockStore(true)},
		kbs: map[string]adminstore.KnowledgeBaseItem{
			"kb_a":      {ID: "kb_a", TenantID: "t1", ProjectID: "p1", Name: "KB A", Status: "active"},
			"kb_b":      {ID: "kb_b", TenantID: "t1", ProjectID: "p1", Name: "KB B", Status: "active"},
			"kb_bridge": {ID: "kb_bridge", TenantID: "t1", ProjectID: "p1", Name: "KB Bridge", Status: "active"},
		},
		fedMeta: map[string]adminstore.KBFederationMeta{
			"kb_a":      {KBID: "kb_a", KBKind: "standard"},
			"kb_b":      {KBID: "kb_b", KBKind: "standard"},
			"kb_bridge": {KBID: "kb_bridge", KBKind: "federation_bridge", SourceKBIDs: []string{"kb_a", "kb_b"}},
		},
		enrichment: adminstore.SubgraphEnrichment{
			Events: []adminstore.EventSummaryRecord{
				{EventID: "ev_1", KBID: "kb_a", DocID: "doc_1", ChunkID: "chk_1", EventType: "op", AnchorEntityKey: "ek_1", Evidence: "Kiln A fired", ReviewStatus: "auto_verified"},
			},
			Measurements: []adminstore.MeasurementSummaryRecord{
				{MeasureID: "m_1", KBID: "kb_a", DocID: "doc_1", ChunkID: "chk_1", TargetType: "event", TargetID: "ev_1", AttrName: "temp", RawValue: "1200 C", Unit: "C", ChangeDir: "exact", Evidence: "1200 C"},
			},
			MediaAssets: []adminstore.MediaAssetSummaryRecord{
				{MediaID: "med_1", KBID: "kb_a", DocID: "doc_1", StorageKey: "assets/kb_a/x.png", ThumbnailKey: "thumbs/kb_a/x_160.webp", ThumbnailURL: "/api/media/thumbs/kb_a/x_160.webp", OriginalURL: "/api/media/assets/kb_a/x.png"},
			},
			MediaLinks: []adminstore.EntityMediaLinkRecord{
				{LinkID: "lnk_1", KBID: "kb_a", EntityKey: "ek_1", MediaID: "med_1", Role: "illustration", Basis: "caption_exact"},
			},
			Evidences: []adminstore.ChunkProvenanceRecord{
				{ChunkID: "chk_1", KBID: "kb_a", DocID: "doc_1", WorkID: "work_1", Content: "Kiln A fired at 1200 C", SectionPath: "Chapter 1", TextLayer: "body"},
			},
		},
		apiKey: adminstore.AuthenticatedAPIKey{
			KeyUID:       "ak_test_1",
			Name:         "test-key",
			OwnerUserID:  1,
			OwnerSubject: "admin",
			OwnerEmail:   "admin@example.com",
			AuthVersion:  1,
			KBIDs:        []string{"kb_a"},
			Permissions:  []string{"graph:read", "qa:ask"},
			RateLimitRPM: 120,
		},
	}
}

func (m *wp6MockStore) GetKnowledgeBase(_ context.Context, kbID string) (adminstore.KnowledgeBaseItem, error) {
	item, ok := m.kbs[kbID]
	if !ok {
		return adminstore.KnowledgeBaseItem{}, adminstore.ErrKBNotFound
	}
	return item, nil
}

func (m *wp6MockStore) GetKBFederationMeta(_ context.Context, kbID string) (adminstore.KBFederationMeta, error) {
	meta, ok := m.fedMeta[kbID]
	if !ok {
		return adminstore.KBFederationMeta{}, adminstore.ErrKBNotFound
	}
	return meta, nil
}

func (m *wp6MockStore) QuerySubgraphEnrichment(_ context.Context, _ []string, _ []string, _ []string) (adminstore.SubgraphEnrichment, error) {
	return m.enrichment, nil
}

func (m *wp6MockStore) QueryChunkProvenanceByIDs(_ context.Context, _ []string, _ []string) ([]adminstore.ChunkProvenanceRecord, error) {
	return m.enrichment.Evidences, nil
}

func (m *wp6MockStore) AuthenticateAPIKey(_ context.Context, plaintext string) (adminstore.AuthenticatedAPIKey, error) {
	if plaintext != "gi_live_valid_key" {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrInvalidAPIKey
	}
	return m.apiKey, nil
}

func (m *wp6MockStore) AuthenticateAPIKeyByUID(_ context.Context, keyUID string) (adminstore.AuthenticatedAPIKey, error) {
	if keyUID != m.apiKey.KeyUID {
		return adminstore.AuthenticatedAPIKey{}, adminstore.ErrInvalidAPIKey
	}
	return m.apiKey, nil
}

func (m *wp6MockStore) RecordAPIKeyUsage(_ context.Context, _ string) error {
	return nil
}

func (m *wp6MockStore) ListKnowledgeBases(_ context.Context, _ adminstore.KBListQuery) (adminstore.KBListResult, error) {
	return adminstore.KBListResult{}, nil
}
func (m *wp6MockStore) CreateKnowledgeBase(_ context.Context, _ adminstore.KBCreateRequest) (adminstore.KnowledgeBaseItem, error) {
	return adminstore.KnowledgeBaseItem{}, nil
}
func (m *wp6MockStore) UpdateKnowledgeBase(_ context.Context, req adminstore.KBUpdateRequest) (adminstore.KnowledgeBaseItem, error) {
	return m.kbs[req.KBID], nil
}
func (m *wp6MockStore) ArchiveKnowledgeBase(_ context.Context, req adminstore.KBArchiveRequest) (adminstore.KnowledgeBaseItem, error) {
	return m.kbs[req.KBID], nil
}
func (m *wp6MockStore) DeleteKnowledgeBase(_ context.Context, req adminstore.KBDeleteRequest) (adminstore.KnowledgeBaseItem, error) {
	return m.kbs[req.KBID], nil
}

func TestClampLimitsAndWP6EndpointsWithScopedAPIKeyAndFederation(t *testing.T) {
	t.Parallel()
	const jwtSecret = "wp6-test-secret"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newWP6MockStore()
	graphSvc := &fakeBoundedGraphSvc{}

	pyClient := newProxyClientForTest(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/internal/docqa/retrieval-diagnostics" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"hits":[{"chunk_id":"chk_1","score":0.95}]}}`))
	})

	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
		AdminSecretKey:         jwtSecret,
	}
	_ = time.Second
	guard := newBusinessPermissionGuard(cfg, logger, store)

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/graph/subgraph", buildBoundedSubgraphHandler(logger, guard, graphSvc, store, nil, store))
	mux.HandleFunc("/api/v1/graph/expand", buildSubgraphExpandHandler(logger, guard, graphSvc, store, nil, store))
	mux.HandleFunc("/api/v1/retrieval/evidence-pack", buildRetrievalEvidencePackHandler(logger, guard, pyClient, store, nil, store))

	// 1. Scoped API key on kb_a with max_nodes=5000 clamps to 200 and enriches media/events
	reqSub := httptest.NewRequest(http.MethodPost, "/api/v1/graph/subgraph", strings.NewReader(`{
		"kb_id":"kb_a","max_nodes":5000,"max_edges":2000,"query":"Kiln"
	}`))
	reqSub.Header.Set("X-API-Key", "gi_live_valid_key")
	recSub := httptest.NewRecorder()
	mux.ServeHTTP(recSub, reqSub)
	if recSub.Code != http.StatusOK {
		t.Fatalf("expected 200 for scoped kb_a subgraph, got %d body=%s", recSub.Code, recSub.Body.String())
	}
	rawSub := recSub.Body.String()
	var subBody APIResponse
	if err := json.Unmarshal([]byte(rawSub), &subBody); err != nil {
		t.Fatalf("decode subgraph: %v body=%s", err, rawSub)
	}
	dataMap := subBody.Data.(map[string]interface{})
	if dataMap["truncated"] != true {
		t.Fatalf("expected truncated=true when max_nodes=5000")
	}
	limitsMap := dataMap["limits"].(map[string]interface{})
	if int(limitsMap["applied_max_nodes"].(float64)) != graph.MaxSubgraphNodesHardCap {
		t.Fatalf("expected clamped max_nodes=%d, got %v", graph.MaxSubgraphNodesHardCap, limitsMap["applied_max_nodes"])
	}
	if !strings.Contains(rawSub, "/api/media/thumbs/kb_a/x_160.webp") {
		t.Fatalf("expected primary thumbnail_url enrichment in subgraph response, got body=%s", rawSub)
	}

	// 2. Scoped API key authorized only for [kb_a] is DENIED on kb_b even though owner is admin
	reqDenied := httptest.NewRequest(http.MethodPost, "/api/v1/graph/subgraph", strings.NewReader(`{"kb_id":"kb_b"}`))
	reqDenied.Header.Set("X-API-Key", "gi_live_valid_key")
	recDenied := httptest.NewRecorder()
	mux.ServeHTTP(recDenied, reqDenied)
	if recDenied.Code != http.StatusForbidden {
		t.Fatalf("expected 403 API_KEY_SCOPE_DENIED for kb_b, got %d body=%s", recDenied.Code, recDenied.Body.String())
	}

	// 3. Expand clamps max_new_nodes=100 to 20
	reqExp := httptest.NewRequest(http.MethodPost, "/api/v1/graph/expand", strings.NewReader(`{
		"kb_id":"kb_a","entity_key":"ek_1","max_new_nodes":100
	}`))
	reqExp.Header.Set("X-API-Key", "gi_live_valid_key")
	recExp := httptest.NewRecorder()
	mux.ServeHTTP(recExp, reqExp)
	if recExp.Code != http.StatusOK || !strings.Contains(recExp.Body.String(), `"applied_max_new":20`) {
		t.Fatalf("expected expand applied_max_new=20, got %d body=%s", recExp.Code, recExp.Body.String())
	}

	// 4. Federation bridge denied for key without kb_bridge+kb_b, then allowed once granted
	reqFedDeny := httptest.NewRequest(http.MethodPost, "/api/v1/graph/subgraph", strings.NewReader(`{"kb_id":"kb_bridge"}`))
	reqFedDeny.Header.Set("X-API-Key", "gi_live_valid_key")
	recFedDeny := httptest.NewRecorder()
	mux.ServeHTTP(recFedDeny, reqFedDeny)
	if recFedDeny.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for bridge without full source grants, got %d", recFedDeny.Code)
	}

	store.apiKey.KBIDs = []string{"kb_bridge", "kb_a", "kb_b"}
	reqFedAllow := httptest.NewRequest(http.MethodPost, "/api/v1/graph/subgraph", strings.NewReader(`{"kb_id":"kb_bridge"}`))
	reqFedAllow.Header.Set("X-API-Key", "gi_live_valid_key")
	recFedAllow := httptest.NewRecorder()
	mux.ServeHTTP(recFedAllow, reqFedAllow)
	if recFedAllow.Code != http.StatusOK || !strings.Contains(recFedAllow.Body.String(), `"federation_bridge"`) {
		t.Fatalf("expected 200 for authorized federation_bridge, got %d body=%s", recFedAllow.Code, recFedAllow.Body.String())
	}

	// 5. Evidence pack delegates to /api/internal/docqa/retrieval-diagnostics & enriches provenance/events/media
	reqEv := httptest.NewRequest(http.MethodPost, "/api/v1/retrieval/evidence-pack", strings.NewReader(`{
		"kb_id":"kb_a","question":"Kiln A temperature"
	}`))
	reqEv.Header.Set("X-API-Key", "gi_live_valid_key")
	recEv := httptest.NewRecorder()
	mux.ServeHTTP(recEv, reqEv)
	if recEv.Code != http.StatusOK || !strings.Contains(recEv.Body.String(), "Kiln A fired at 1200 C") {
		t.Fatalf("expected 200 enriched evidence pack, got %d body=%s", recEv.Code, recEv.Body.String())
	}
}
