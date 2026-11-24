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

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/orchestrator"
)

type mcpMockKBStore struct {
	*stage19SnapStore
}

func (m *mcpMockKBStore) ListAuthorizedKnowledgeBases(_ context.Context, kbIDs []string, allKBs bool) ([]adminstore.KnowledgeBaseItem, error) {
	all := []adminstore.KnowledgeBaseItem{
		{ID: "kb-alpha", Name: "Alpha KB"},
		{ID: "kb-beta", Name: "Beta KB"},
	}
	if allKBs {
		return all, nil
	}
	allowed := make(map[string]struct{}, len(kbIDs))
	for _, id := range kbIDs {
		allowed[id] = struct{}{}
	}
	out := make([]adminstore.KnowledgeBaseItem, 0)
	for _, item := range all {
		if _, ok := allowed[item.ID]; ok {
			out = append(out, item)
		}
	}
	return out, nil
}

type mcpMockGraphService struct {
	lastCypher string
	lastParams map[string]interface{}
	lastExpand graph.ExpandRequest
	lastSchema string
}

func (g *mcpMockGraphService) CheckHealth(_ context.Context) error { return nil }
func (g *mcpMockGraphService) RuntimeConnectionInfo() graph.RuntimeConnectionInfo {
	return graph.RuntimeConnectionInfo{}
}
func (g *mcpMockGraphService) CountGraph(_ context.Context) (graph.GraphCounts, error) {
	return graph.GraphCounts{}, nil
}
func (g *mcpMockGraphService) GetDocumentGraphTotals(_ context.Context) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) GetDocumentGraphTotalsForKB(_ context.Context, _ string) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) PreviewDeleteDocumentGraph(_ context.Context, _ string, _ string) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) DeleteDocumentGraph(_ context.Context, _ string, _ string) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) PreviewClearDocumentGraph(_ context.Context, _ string) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) ClearDocumentGraph(_ context.Context, _ string) (graph.DocumentGraphStats, error) {
	return graph.DocumentGraphStats{}, nil
}
func (g *mcpMockGraphService) ExecuteQuery(_ context.Context, cypher string, parameters map[string]interface{}) (graph.QueryResponse, error) {
	g.lastCypher = cypher
	g.lastParams = parameters
	return graph.QueryResponse{
		Nodes: []graph.Node{{ID: "node-1", Labels: []string{"Entity"}}},
	}, nil
}
func (g *mcpMockGraphService) DiscoverSchema(_ context.Context, kbID string) (graph.GraphSchemaResponse, error) {
	g.lastSchema = kbID
	return graph.GraphSchemaResponse{
		Labels: []graph.GraphLabelSummary{{Label: "Entity", Count: 5}},
	}, nil
}
func (g *mcpMockGraphService) ExpandNode(_ context.Context, req graph.ExpandRequest) (graph.QueryResponse, error) {
	g.lastExpand = req
	return graph.QueryResponse{
		Nodes: []graph.Node{{ID: req.NodeID, Labels: []string{"Entity"}}},
	}, nil
}
func (g *mcpMockGraphService) GetNodeDetail(_ context.Context, _ string, _ string) (graph.NodeDetail, error) {
	return graph.NodeDetail{}, nil
}

func TestOutboundMCPEndpointToolsAndSecurity(t *testing.T) {
	const jwtSecret = "stage20-mcp-test-secret-0123456789"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, `{"code":200,"data":{"answer":"MCP DocQA answer"}}`)
	}))
	defer upstream.Close()

	orchClient, err := orchestrator.New(config.Config{
		PythonBackendBaseURL:  upstream.URL,
		InternalServiceSecret: "internal-tok",
		AdminSecretKey:        jwtSecret,
	})
	if err != nil {
		t.Fatalf("orchestrator.New failed: %v", err)
	}

	baseStore := newStage19MockStore(true)
	store := &mcpMockKBStore{stage19SnapStore: &stage19SnapStore{stage19MockStore: baseStore}}
	graphSvc := &mcpMockGraphService{}
	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
		AdminSecretKey:         jwtSecret,
		InternalServiceSecret:  "internal-tok",
	}
	guard := newBusinessPermissionGuard(cfg, logger, store)
	handler := buildOutboundMCPHandler(logger, guard, graphSvc, orchClient, nil, false)

	_, apiKey, err := store.CreateScopedAPIKey(context.Background(), adminstore.CreateScopedAPIKeyInput{
		Name: "mcp-key", OwnerUserID: 1, OwnerSubject: "admin", AuthVersion: 1,
		KBIDs: []string{"kb-alpha"}, Permissions: []string{"qa:ask", "graph:read"}, RateLimitRPM: 30,
	})
	if err != nil {
		t.Fatalf("CreateScopedAPIKey failed: %v", err)
	}

	// 1. Unauthenticated fails closed 401
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	unauthRec := httptest.NewRecorder()
	handler.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 unauthenticated, got %d", unauthRec.Code)
	}

	// 2. GET SSE discovery
	sseReq := httptest.NewRequest(http.MethodGet, "/api/v1/mcp", nil)
	sseReq.Header.Set("X-API-Key", apiKey)
	sseRec := httptest.NewRecorder()
	handler.ServeHTTP(sseRec, sseReq)
	if sseRec.Code != http.StatusOK || !strings.Contains(sseRec.Header().Get("Content-Type"), "text/event-stream") || !strings.Contains(sseRec.Body.String(), "list_knowledge_bases") {
		t.Fatalf("unexpected SSE discovery response: code=%d headers=%v body=%s", sseRec.Code, sseRec.Header(), sseRec.Body.String())
	}

	// 3. initialize & tools/list
	initReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize"}`))
	initReq.Header.Set("Authorization", "Bearer "+apiKey)
	initRec := httptest.NewRecorder()
	handler.ServeHTTP(initRec, initReq)
	if initRec.Code != http.StatusOK || !strings.Contains(initRec.Body.String(), "GraphInsight MCP Server") {
		t.Fatalf("initialize failed: code=%d body=%s", initRec.Code, initRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`))
	listReq.Header.Set("X-API-Key", apiKey)
	listRec := httptest.NewRecorder()
	handler.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), "query_graph") || strings.Contains(listRec.Body.String(), `"cypher"`) {
		t.Fatalf("tools/list failed or exposed cypher: code=%d body=%s", listRec.Code, listRec.Body.String())
	}

	// 4. list_knowledge_bases -> scoped to kb-alpha ONLY (never leaks kb-beta)
	kbListReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_knowledge_bases","arguments":{}}}`))
	kbListReq.Header.Set("X-API-Key", apiKey)
	kbListRec := httptest.NewRecorder()
	handler.ServeHTTP(kbListRec, kbListReq)
	if kbListRec.Code != http.StatusOK || !strings.Contains(kbListRec.Body.String(), "kb-alpha") || strings.Contains(kbListRec.Body.String(), "kb-beta") {
		t.Fatalf("list_knowledge_bases scope violation: code=%d body=%s", kbListRec.Code, kbListRec.Body.String())
	}

	// 5. search_kb in-scope -> 200 + ReadSnapshot active; out-of-scope -> 403 API_KEY_SCOPE_DENIED
	searchOK := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search_kb","arguments":{"question":"What is GraphInsight?","kb_id":"kb-alpha"}}}`))
	searchOK.Header.Set("X-API-Key", apiKey)
	searchOKRec := httptest.NewRecorder()
	handler.ServeHTTP(searchOKRec, searchOK)
	if searchOKRec.Code != http.StatusOK || searchOKRec.Header().Get("X-Read-Snapshot-ID") == "" || !strings.Contains(searchOKRec.Body.String(), "MCP DocQA answer") {
		t.Fatalf("search_kb expected 200 + snapshot header, got %d body=%s", searchOKRec.Code, searchOKRec.Body.String())
	}

	searchDenied := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"search_kb","arguments":{"question":"leak","kb_id":"kb-beta"}}}`))
	searchDenied.Header.Set("X-API-Key", apiKey)
	searchDeniedRec := httptest.NewRecorder()
	handler.ServeHTTP(searchDeniedRec, searchDenied)
	if searchDeniedRec.Code != http.StatusForbidden || !strings.Contains(searchDeniedRec.Body.String(), "API_KEY_SCOPE_DENIED") {
		t.Fatalf("search_kb out-of-scope expected 403, got %d body=%s", searchDeniedRec.Code, searchDeniedRec.Body.String())
	}

	// 6. query_graph: reject raw cypher (ADV-20A-02), accept schema / neighbors / parameterized search
	cypherInject := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"query_graph","arguments":{"mode":"search","kb_id":"kb-alpha","cypher":"MATCH (n) DETACH DELETE n"}}}`))
	cypherInject.Header.Set("X-API-Key", apiKey)
	cypherInjectRec := httptest.NewRecorder()
	handler.ServeHTTP(cypherInjectRec, cypherInject)
	if cypherInjectRec.Code != http.StatusBadRequest || !strings.Contains(cypherInjectRec.Body.String(), "RAW_CYPHER_FORBIDDEN") {
		t.Fatalf("expected 400 RAW_CYPHER_FORBIDDEN, got %d body=%s", cypherInjectRec.Code, cypherInjectRec.Body.String())
	}

	for _, body := range []string{
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"query_graph","arguments":{"mode":"schema","kb_id":"kb-alpha"}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"query_graph","arguments":{"mode":"neighbors","kb_id":"kb-alpha","node_id":"node-1","limit":10}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"query_graph","arguments":{"mode":"search","kb_id":"kb-alpha","query":"Alpha","limit":5}}}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(body))
		req.Header.Set("X-API-Key", apiKey)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("query_graph call failed: body=%s code=%d resp=%s", body, rec.Code, rec.Body.String())
		}
	}
	if graphSvc.lastSchema != "kb-alpha" || graphSvc.lastExpand.KBID != "kb-alpha" || graphSvc.lastParams["kb_id"] != "kb-alpha" {
		t.Fatalf("expected parameterized kb_id='kb-alpha' on all graphSvc calls, got schema=%q expand=%+v params=%+v", graphSvc.lastSchema, graphSvc.lastExpand, graphSvc.lastParams)
	}

	// 7. Unknown tool -> -32601
	unkReq := httptest.NewRequest(http.MethodPost, "/api/v1/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"drop_database","arguments":{}}}`))
	unkReq.Header.Set("X-API-Key", apiKey)
	unkRec := httptest.NewRecorder()
	handler.ServeHTTP(unkRec, unkReq)
	var errResp map[string]interface{}
	_ = json.Unmarshal(unkRec.Body.Bytes(), &errResp)
	if unkRec.Code != http.StatusBadRequest || !strings.Contains(unkRec.Body.String(), "UNKNOWN_TOOL") {
		t.Fatalf("expected -32601 UNKNOWN_TOOL, got %d body=%s", unkRec.Code, unkRec.Body.String())
	}
}
