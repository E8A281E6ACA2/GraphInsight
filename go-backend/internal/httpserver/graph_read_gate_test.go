package httpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/graph"
)

type fakeReadSnapshotStore struct {
	*scopeAwareFakeStore
	mu          sync.Mutex
	openSnap    adminstore.ReadSnapshot
	openErr     error
	verifyErr   error
	closeCalls  int
	verifyCalls int
}

func (f *fakeReadSnapshotStore) OpenReadSnapshot(_ context.Context, _ adminstore.ReadSnapshotRequest) (adminstore.ReadSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.openErr != nil {
		return adminstore.ReadSnapshot{}, f.openErr
	}
	return f.openSnap, nil
}

func (f *fakeReadSnapshotStore) VerifyReadSnapshotActive(_ context.Context, _ adminstore.ReadSnapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.verifyCalls++
	return f.verifyErr
}

func (f *fakeReadSnapshotStore) CloseReadSnapshot(_ context.Context, _ adminstore.ReadSnapshot) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
	return nil
}

type fakeAttributedGraphService struct {
	*stubGraphService
	subgraph       graph.AttributedGraphSubgraph
	expandResult   *graph.QueryResponse
	nodeDetails    map[string]graph.NodeDetail
	subgraphCalls  int
	discoverCalls  int
	onGraphCall    func()
}

func (g *fakeAttributedGraphService) DiscoverSchema(ctx context.Context, kbID string) (graph.GraphSchemaResponse, error) {
	g.discoverCalls++
	return g.stubGraphService.DiscoverSchema(ctx, kbID)
}

func (g *fakeAttributedGraphService) DiscoverAttributedSubgraph(_ context.Context, _ string) (graph.AttributedGraphSubgraph, error) {
	g.subgraphCalls++
	if g.onGraphCall != nil {
		g.onGraphCall()
	}
	return g.subgraph, nil
}

func (g *fakeAttributedGraphService) GetNodeDetail(ctx context.Context, nodeID string, kbID string) (graph.NodeDetail, error) {
	if g.onGraphCall != nil {
		g.onGraphCall()
	}
	if g.nodeDetails != nil {
		if nd, ok := g.nodeDetails[nodeID]; ok {
			return nd, nil
		}
		return graph.NodeDetail{}, graph.ErrNodeNotFound
	}
	return g.stubGraphService.GetNodeDetail(ctx, nodeID, kbID)
}

func (g *fakeAttributedGraphService) ExpandNode(ctx context.Context, req graph.ExpandRequest) (graph.QueryResponse, error) {
	if g.onGraphCall != nil {
		g.onGraphCall()
	}
	if g.expandResult != nil {
		return *g.expandResult, nil
	}
	return g.stubGraphService.ExpandNode(ctx, req)
}

func newTestGraphGateEnv(t *testing.T, graphSvc graphService, snap adminstore.ReadSnapshot) (*http.ServeMux, *fakeReadSnapshotStore, string) {
	t.Helper()
	_, cfg, baseStore, _ := testLifecycleMux(t, t.TempDir(), true)
	snapStore := &fakeReadSnapshotStore{
		scopeAwareFakeStore: baseStore,
		openSnap:            snap,
	}
	mux := http.NewServeMux()
	registerRoutes(mux, cfg, newTestLogger(), graphSvc, nil, nil, nil, nil, nil, snapStore)
	tok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	return mux, snapStore, tok
}

func TestGraphReadGateSchemaPlainFallbackAndAttributedProjection(t *testing.T) {
	t.Parallel()

	// 1a. Plain graphService + empty AllowedDocs -> 200 empty schema (no unattributed DiscoverSchema call)
	plainSvc := &stubGraphService{}
	emptySnap := adminstore.ReadSnapshot{
		SnapshotID:  "rs-empty",
		AllowedDocs: map[string]adminstore.AllowedDocumentSnapshot{},
	}
	muxEmpty, snapEmpty, tokEmpty := newTestGraphGateEnv(t, plainSvc, emptySnap)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/graph/schema?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+tokEmpty)
	muxEmpty.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("empty KB plain fallback expected 200, got %d body=%s", rec.Code, rec.Body.String())
	}

	// 1b. Plain graphService + non-empty AllowedDocs -> fail closed 503 GRAPH_ATTRIBUTION_UNAVAILABLE
	nonEmptySnap := adminstore.ReadSnapshot{
		SnapshotID: "rs-1",
		AllowedDocs: map[string]adminstore.AllowedDocumentSnapshot{
			adminstore.SnapshotDocKey("kb-a", "doc-a"): {KBID: "kb-a", DocID: "doc-a", Generation: 1, VectorStatus: "skipped"},
		},
		PinIDs: []string{"pin-1"},
	}
	muxPlain, snapPlain, tokPlain := newTestGraphGateEnv(t, plainSvc, nonEmptySnap)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/graph/schema?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+tokPlain)
	muxPlain.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "GRAPH_ATTRIBUTION_UNAVAILABLE") {
		t.Fatalf("expected 503 GRAPH_ATTRIBUTION_UNAVAILABLE, got %d body=%s", rec.Code, rec.Body.String())
	}
	if snapPlain.closeCalls != 1 || snapEmpty.closeCalls != 0 {
		t.Fatalf("unexpected closeCalls plain=%d empty=%d", snapPlain.closeCalls, snapEmpty.closeCalls)
	}

	// 2. Attributed schema filters SECRET1 staging generation & counts only published doc-a
	attrSvc := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{},
		subgraph: graph.AttributedGraphSubgraph{
			Entities: []graph.AttributedEntity{
				{
					ID: "e1", KBID: "kb-a", GlobalName: "SECRET1", GlobalLabels: []string{"SECRET1"},
					SourceFacts: []graph.SourceFact{
						{KBID: "kb-a", DocumentID: "doc-a", Generation: 1, SourceFactID: "sf1", Name: "CleanA", Labels: []string{"Entity"}},
						{KBID: "kb-a", DocumentID: "doc-a", Generation: 2, SourceFactID: "sf2", Name: "SECRET1", Labels: []string{"SECRET1"}},
					},
				},
				{
					ID: "e2", KBID: "kb-a", GlobalLabels: []string{"SECRET1"},
					SourceFacts: []graph.SourceFact{
						{KBID: "kb-a", DocumentID: "doc-stage", Generation: 1, SourceFactID: "sf3", Name: "SECRET1", Labels: []string{"SECRET1"}},
					},
				},
			},
			Relations: []graph.AttributedRelation{
				{
					ID: "r1", Source: "e1", Target: "e2", KBID: "kb-a", Type: "SECRET_REL",
					SourceFacts: []graph.SourceFact{
						{KBID: "kb-a", DocumentID: "doc-a", Generation: 1, SourceFactID: "rf1", Type: "VISIBLE_IF_ENDPOINTS"},
					},
				},
			},
		},
	}
	muxAttr, snapAttr, tokAttr := newTestGraphGateEnv(t, attrSvc, nonEmptySnap)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/graph/schema?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+tokAttr)
	muxAttr.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "SECRET1") {
		t.Fatalf("schema leak or bad status %d body=%s", rec.Code, rec.Body.String())
	}
	var schemaResp APIResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &schemaResp)
	sData, _ := schemaResp.Data.(map[string]interface{})
	stats, _ := sData["stats"].(map[string]interface{})
	if stats["nodeCount"] != float64(1) || stats["edgeCount"] != float64(0) {
		t.Fatalf("expected 1 node 0 edges, got %+v", stats)
	}
	if snapAttr.closeCalls != 1 || attrSvc.discoverCalls != 0 {
		t.Fatalf("expected close=1 discoverCalls=0, got close=%d disc=%d", snapAttr.closeCalls, attrSvc.discoverCalls)
	}
}

func TestGraphReadGateNodeOracleAndExpandDanglingEdges(t *testing.T) {
	t.Parallel()

	snap := adminstore.ReadSnapshot{
		SnapshotID: "rs-node",
		AllowedDocs: map[string]adminstore.AllowedDocumentSnapshot{
			adminstore.SnapshotDocKey("kb-a", "doc-a"): {KBID: "kb-a", DocID: "doc-a", Generation: 1},
		},
		PinIDs: []string{"pin-node"},
	}

	// NOTE-9A-V2-01: ErrNodeNotFound + expired snapshot -> 503 SNAPSHOT_EXPIRED (never 404 oracle!)
	svcNotFound := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{nodeErr: graph.ErrNodeNotFound},
	}
	muxNF, snapNF, tokNF := newTestGraphGateEnv(t, svcNotFound, snap)
	svcNotFound.onGraphCall = func() {
		snapNF.mu.Lock()
		snapNF.verifyErr = adminstore.ErrSnapshotExpired
		snapNF.mu.Unlock()
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/node/missing-node?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+tokNF)
	muxNF.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "SNAPSHOT_EXPIRED") {
		t.Fatalf("NOTE-9A-V2-01 expected 503 SNAPSHOT_EXPIRED before 404, got %d body=%s", rec.Code, rec.Body.String())
	}

	// Hidden node when snapshot active -> 404 NODE_NOT_FOUND
	svcHidden := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{
			nodeDetail: graph.NodeDetail{
				ID:     "n-secret",
				Labels: []string{"SECRET1"},
				Properties: map[string]interface{}{
					"source_facts": []graph.SourceFact{
						{KBID: "kb-a", DocumentID: "doc-a", Generation: 2, SourceFactID: "sf", Name: "SECRET1"},
					},
				},
			},
		},
	}
	muxH, _, tokH := newTestGraphGateEnv(t, svcHidden, snap)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/node/n-secret?kb_id=kb-a", nil)
	req.Header.Set("Authorization", "Bearer "+tokH)
	muxH.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || !strings.Contains(rec.Body.String(), "NODE_NOT_FOUND") || strings.Contains(rec.Body.String(), "SECRET1") {
		t.Fatalf("expected 404 NODE_NOT_FOUND without SECRET1, got %d body=%s", rec.Code, rec.Body.String())
	}

	// /api/expand strips hidden node, strips polluted props, removes dangling edge, recomputes stats
	svcExpand := &fakeAttributedGraphService{
		stubGraphService: &stubGraphService{},
		expandResult: &graph.QueryResponse{
				Nodes: []graph.Node{
					{
						ID: "n1", Labels: []string{"POLLUTED"},
						Properties: map[string]interface{}{
							"name": "SECRET1",
							"source_facts": []graph.SourceFact{
								{KBID: "kb-a", DocumentID: "doc-a", Generation: 1, SourceFactID: "sf1", Name: "VisibleN1", Labels: []string{"Entity"}},
							},
						},
					},
					{
						ID: "n2", Labels: []string{"SECRET1"},
						Properties: map[string]interface{}{
							"source_facts": []graph.SourceFact{
								{KBID: "kb-a", DocumentID: "doc-a", Generation: 2, SourceFactID: "sf2", Name: "SECRET1"},
							},
						},
					},
				},
				Edges: []graph.Edge{
					{
						ID: "e1", Source: "n1", Target: "n2", Type: "RELATED",
						Properties: map[string]interface{}{
							"source_facts": []graph.SourceFact{
								{KBID: "kb-a", DocumentID: "doc-a", Generation: 1, SourceFactID: "ef1", Type: "RELATED"},
							},
						},
					},
				},
			Stats: graph.Stats{NodeCount: 2, EdgeCount: 1},
		},
	}
	muxE, _, tokE := newTestGraphGateEnv(t, svcExpand, snap)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/expand", strings.NewReader(`{"nodeId":"n1","kb_id":"kb-a"}`))
	req.Header.Set("Authorization", "Bearer "+tokE)
	req.Header.Set("Content-Type", "application/json")
	muxE.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), "SECRET1") {
		t.Fatalf("expand leak or failure: %d body=%s", rec.Code, rec.Body.String())
	}
	var expResp APIResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &expResp)
	eData, _ := expResp.Data.(map[string]interface{})
	eStats, _ := eData["stats"].(map[string]interface{})
	if eStats["nodeCount"] != float64(1) || eStats["edgeCount"] != float64(0) {
		t.Fatalf("expected 1 node 0 edges after dangling prune, got %+v", eStats)
	}
}
