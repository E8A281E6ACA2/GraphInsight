package httpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/orchestrator"
)

type mcpJSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      interface{}     `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type mcpToolDefinition struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"inputSchema"`
}

var outboundMCPToolsCatalog = []mcpToolDefinition{
	{
		Name:        "list_knowledge_bases",
		Description: "List active knowledge bases authorized for the current caller or scoped API key.",
		InputSchema: map[string]interface{}{
			"type":                 "object",
			"properties":           map[string]interface{}{},
			"additionalProperties": false,
		},
	},
	{
		Name:        "search_kb",
		Description: "Search and answer questions across authorized knowledge bases under an active ReadSnapshot.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"question": map[string]interface{}{"type": "string", "description": "Natural language query"},
				"kb_id":    map[string]interface{}{"type": "string", "description": "Target knowledge base ID"},
				"kb_ids":   map[string]interface{}{"type": "array", "items": map[string]interface{}{"type": "string"}},
				"top_k":    map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 20},
			},
			"additionalProperties": false,
		},
	},
	{
		Name:        "query_graph",
		Description: "Structured read-only knowledge graph lookup within an authorized knowledge base (zero raw Cypher).",
		InputSchema: map[string]interface{}{
			"type":     "object",
			"required": []string{"mode"},
			"properties": map[string]interface{}{
				"kb_id":   map[string]interface{}{"type": "string"},
				"mode":    map[string]interface{}{"type": "string", "enum": []string{"search", "neighbors", "schema"}},
				"query":   map[string]interface{}{"type": "string"},
				"node_id": map[string]interface{}{"type": "string"},
				"limit":   map[string]interface{}{"type": "integer", "minimum": 1, "maximum": 100},
			},
			"additionalProperties": false,
		},
	},
}

func writeMCPRPCResult(w http.ResponseWriter, status int, id interface{}, result interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"result":  result,
	})
}

func writeMCPRPCError(w http.ResponseWriter, status int, id interface{}, code int, message string, extra map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	errObj := map[string]interface{}{
		"code":    code,
		"message": message,
	}
	if len(extra) > 0 {
		errObj["data"] = extra
	}
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      id,
		"error":   errObj,
	})
}

func mcpToolTextResult(payload interface{}) map[string]interface{} {
	raw, _ := json.Marshal(payload)
	return map[string]interface{}{
		"content": []map[string]interface{}{
			{
				"type": "text",
				"text": string(raw),
			},
		},
		"structuredContent": payload,
	}
}

func openMCPSnapshotIfConfigured(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbID string,
) (adminstore.ReadSnapshot, adminReadSnapshotStore, bool) {
	if _, hasKey := apiKeyPrincipalFromContext(r.Context()); hasKey {
		return openAPIKeyReadSnapshotIfConfigured(w, r, logger, guard, kbID)
	}
	snapshotStore := asAdminReadSnapshotStore(guard.adminStore)
	if snapshotStore == nil || strings.TrimSpace(kbID) == "" {
		return adminstore.ReadSnapshot{}, nil, true
	}
	snap, ok := openGraphRouteReadSnapshot(w, r, logger, guard, snapshotStore, kbID)
	if !ok {
		return adminstore.ReadSnapshot{}, nil, false
	}
	if err := snapshotStore.VerifyReadSnapshotActive(r.Context(), snap); err != nil {
		closeGraphRouteReadSnapshot(logger, snapshotStore, snap)
		writeReadSnapshotError(w, logger, err)
		return adminstore.ReadSnapshot{}, nil, false
	}
	if strings.TrimSpace(snap.SnapshotID) != "" {
		w.Header().Set("X-Read-Snapshot-ID", snap.SnapshotID)
	}
	return snap, snapshotStore, true
}

func buildOutboundMCPHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	graphSvc graphService,
	orchClient *orchestrator.Client,
	configStore adminConfigStore,
	safeRetry bool,
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Connection", "keep-alive")
			w.WriteHeader(http.StatusOK)
			capPayload, _ := json.Marshal(map[string]interface{}{
				"protocolVersion": "2025-03-26",
				"serverInfo": map[string]interface{}{
					"name":    "GraphInsight MCP Server",
					"version": "1.0.0",
				},
				"tools": outboundMCPToolsCatalog,
			})
			_, _ = fmt.Fprintf(w, "event: endpoint\ndata: {\"endpoint\":\"/api/v1/mcp\"}\n\n")
			_, _ = fmt.Fprintf(w, "event: capabilities\ndata: %s\n\n", string(capPayload))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			return

		case http.MethodPost:
			var req mcpJSONRPCRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeMCPRPCError(w, http.StatusBadRequest, nil, -32700, "invalid json-rpc payload", map[string]interface{}{"error_code": "INVALID_JSON"})
				return
			}
			if strings.TrimSpace(req.JSONRPC) != "" && req.JSONRPC != "2.0" {
				writeMCPRPCError(w, http.StatusBadRequest, req.ID, -32600, "jsonrpc must be 2.0", map[string]interface{}{"error_code": "INVALID_REQUEST"})
				return
			}

			switch req.Method {
			case "initialize":
				writeMCPRPCResult(w, http.StatusOK, req.ID, map[string]interface{}{
					"protocolVersion": "2025-03-26",
					"capabilities": map[string]interface{}{
						"tools": map[string]interface{}{
							"listChanged": false,
						},
					},
					"serverInfo": map[string]interface{}{
						"name":    "GraphInsight MCP Server",
						"version": "1.0.0",
					},
				})
				return

			case "notifications/initialized":
				w.WriteHeader(http.StatusAccepted)
				return

			case "tools/list":
				writeMCPRPCResult(w, http.StatusOK, req.ID, map[string]interface{}{
					"tools": outboundMCPToolsCatalog,
				})
				return

			case "tools/call":
				var callParams struct {
					Name      string                 `json:"name"`
					Arguments map[string]interface{} `json:"arguments"`
				}
				if err := json.Unmarshal(req.Params, &callParams); err != nil {
					writeMCPRPCError(w, http.StatusBadRequest, req.ID, -32602, "invalid tools/call params", map[string]interface{}{"error_code": "INVALID_PARAMS"})
					return
				}
				if callParams.Arguments == nil {
					callParams.Arguments = map[string]interface{}{}
				}

				switch strings.TrimSpace(callParams.Name) {
				case "list_knowledge_bases":
					handleMCPListKnowledgeBases(w, r, req.ID, guard)
				case "search_kb":
					handleMCPSearchKB(w, r, req.ID, callParams.Arguments, logger, guard, orchClient, configStore, safeRetry)
				case "query_graph":
					handleMCPQueryGraph(w, r, req.ID, callParams.Arguments, logger, guard, graphSvc)
				default:
					writeMCPRPCError(w, http.StatusBadRequest, req.ID, -32601, "unknown mcp tool", map[string]interface{}{
						"error_code": "UNKNOWN_TOOL",
						"tool":       callParams.Name,
					})
				}
				return

			default:
				writeMCPRPCError(w, http.StatusBadRequest, req.ID, -32601, "unsupported json-rpc method", map[string]interface{}{"error_code": "METHOD_NOT_FOUND"})
				return
			}

		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
	}))
}

func handleMCPListKnowledgeBases(w http.ResponseWriter, r *http.Request, rpcID interface{}, guard businessPermissionGuard) {
	kbStore := asWorkspaceKBStore(guard.adminStore)
	if kbStore == nil {
		writeMCPRPCError(w, http.StatusServiceUnavailable, rpcID, -32000, "knowledge base catalog unavailable", map[string]interface{}{"error_code": "KB_CATALOG_UNAVAILABLE"})
		return
	}
	subject := strings.TrimSpace(r.Header.Get("x-auth-user-name"))
	var (
		authorized []string
		allKBs     bool
		err        error
	)
	if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.Active() {
		if vStore, ok := guard.adminStore.(workspaceKBAuthVersionStore); ok {
			authorized, allKBs, err = vStore.AuthorizedKBIDsWithAuthVersion(r.Context(), subject, check, "graph:read")
		} else {
			authorized, allKBs, err = kbStore.AuthorizedKBIDs(r.Context(), subject, "graph:read")
		}
	} else {
		authorized, allKBs, err = kbStore.AuthorizedKBIDs(r.Context(), subject, "graph:read")
	}
	if err != nil {
		writeMCPRPCError(w, http.StatusServiceUnavailable, rpcID, -32000, "failed to resolve authorized knowledge bases", map[string]interface{}{"error_code": "AUTHZ_UNAVAILABLE"})
		return
	}

	if principal, hasKey := apiKeyPrincipalFromContext(r.Context()); hasKey {
		if len(principal.KBIDs) == 0 {
			writeMCPRPCError(w, http.StatusForbidden, rpcID, -32003, "api key has no kb scope", map[string]interface{}{"error_code": "API_KEY_SCOPE_DENIED"})
			return
		}
		if allKBs {
			authorized = append([]string(nil), principal.KBIDs...)
			allKBs = false
		} else {
			allowedSet := make(map[string]struct{}, len(principal.KBIDs))
			for _, id := range principal.KBIDs {
				allowedSet[strings.TrimSpace(id)] = struct{}{}
			}
			intersected := make([]string, 0, len(authorized))
			for _, id := range authorized {
				if _, ok := allowedSet[strings.TrimSpace(id)]; ok {
					intersected = append(intersected, id)
				}
			}
			authorized = intersected
		}
	}

	items, err := kbStore.ListAuthorizedKnowledgeBases(r.Context(), authorized, allKBs)
	if err != nil {
		writeMCPRPCError(w, http.StatusInternalServerError, rpcID, -32000, "failed to list knowledge bases", map[string]interface{}{"error_code": "INTERNAL_ERROR"})
		return
	}
	writeMCPRPCResult(w, http.StatusOK, rpcID, mcpToolTextResult(map[string]interface{}{
		"knowledge_bases": items,
		"total":           len(items),
	}))
}

func extractRequestedKBIDsFromArgs(args map[string]interface{}) []string {
	var requested []string
	if rawKB, ok := args["kb_id"].(string); ok && strings.TrimSpace(rawKB) != "" {
		requested = append(requested, strings.TrimSpace(rawKB))
	}
	if rawList, ok := args["kb_ids"].([]interface{}); ok {
		for _, elem := range rawList {
			if s, ok := elem.(string); ok && strings.TrimSpace(s) != "" {
				requested = append(requested, strings.TrimSpace(s))
			}
		}
	}
	return requested
}

func handleMCPSearchKB(
	w http.ResponseWriter,
	r *http.Request,
	rpcID interface{},
	args map[string]interface{},
	logger *slog.Logger,
	guard businessPermissionGuard,
	orchClient *orchestrator.Client,
	configStore adminConfigStore,
	safeRetry bool,
) {
	question, _ := args["question"].(string)
	if strings.TrimSpace(question) == "" {
		if qAlt, ok := args["query"].(string); ok {
			question = qAlt
		}
	}
	question = strings.TrimSpace(question)
	if question == "" {
		writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "question is required", map[string]interface{}{"error_code": "INVALID_PARAMS"})
		return
	}

	requested := extractRequestedKBIDsFromArgs(args)
	effectiveKBIDs, scopeOK := EnforceAPIKeyKBScope(r, requested)
	if !scopeOK {
		writeMCPRPCError(w, http.StatusForbidden, rpcID, -32003, "requested kb_id outside api key scope", map[string]interface{}{"error_code": "API_KEY_SCOPE_DENIED"})
		return
	}
	if len(effectiveKBIDs) == 0 {
		writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "kb_id is required", map[string]interface{}{"error_code": "KB_SCOPE_REQUIRED"})
		return
	}
	for _, kbID := range effectiveKBIDs {
		if !guard.checkPermissionWithScope(r, "qa:ask", map[string]string{"x-kb-id": kbID}) {
			writeMCPRPCError(w, http.StatusForbidden, rpcID, -32003, "missing qa:ask permission for target kb", map[string]interface{}{"error_code": "KB_ACCESS_DENIED", "kb_id": kbID})
			return
		}
	}

	snap, snapStore, snapOK := openMCPSnapshotIfConfigured(w, r, logger, guard, effectiveKBIDs[0])
	if !snapOK {
		return
	}
	if snapStore != nil {
		defer closeGraphRouteReadSnapshot(logger, snapStore, snap)
	}

	if orchClient == nil {
		writeMCPRPCError(w, http.StatusServiceUnavailable, rpcID, -32000, "orchestrator upstream unavailable", map[string]interface{}{"error_code": "UPSTREAM_UNAVAILABLE"})
		return
	}

	topK := 5
	if rawTopK, ok := args["top_k"].(float64); ok && rawTopK >= 1 && rawTopK <= 20 {
		topK = int(rawTopK)
	}
	profile := resolveScenarioReasoningProfile(r.Context(), configStore, "docqa", "balanced")
	forwardBody, _ := json.Marshal(map[string]interface{}{
		"question":          question,
		"kb_id":             effectiveKBIDs[0],
		"kb_ids":            effectiveKBIDs,
		"top_k":             topK,
		"reasoning_profile": profile,
	})
	headers := map[string]string{
		"X-KB-ID": strings.Join(effectiveKBIDs, ","),
	}
	if strings.TrimSpace(snap.SnapshotID) != "" {
		headers["X-Read-Snapshot-ID"] = snap.SnapshotID
	}
	if !attachSignedUserDelegationHeader(w, r, guard.cfg, headers, "qa:ask", "/api/internal/docqa", http.MethodPost, "", "", effectiveKBIDs) {
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	status, respBytes, err := orchClient.DoJSONWithOptions(
		ctx,
		http.MethodPost,
		"/api/internal/docqa",
		"",
		forwardBody,
		headers,
		orchestrator.RequestOptions{Retryable: safeRetry},
	)
	if err != nil {
		writeMCPRPCError(w, http.StatusBadGateway, rpcID, -32000, "search_kb upstream failed", map[string]interface{}{"error_code": "UPSTREAM_REQUEST_FAILED"})
		return
	}
	if status >= http.StatusBadRequest {
		writeMCPRPCError(w, status, rpcID, -32000, "search_kb returned upstream error", map[string]interface{}{"http_status": status})
		return
	}
	var parsed interface{}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		parsed = map[string]interface{}{"raw": string(respBytes)}
	}
	writeMCPRPCResult(w, http.StatusOK, rpcID, mcpToolTextResult(parsed))
}

func handleMCPQueryGraph(
	w http.ResponseWriter,
	r *http.Request,
	rpcID interface{},
	args map[string]interface{},
	logger *slog.Logger,
	guard businessPermissionGuard,
	graphSvc graphService,
) {
	// ADV-20A-02: Zero raw Cypher allowed from external MCP callers.
	if _, hasRawCypher := args["cypher"]; hasRawCypher {
		writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "raw cypher parameter is forbidden", map[string]interface{}{"error_code": "RAW_CYPHER_FORBIDDEN"})
		return
	}
	modeRaw, _ := args["mode"].(string)
	mode := strings.ToLower(strings.TrimSpace(modeRaw))
	if mode != "search" && mode != "neighbors" && mode != "schema" {
		writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "mode must be one of search, neighbors, schema", map[string]interface{}{"error_code": "INVALID_PARAMS"})
		return
	}

	requested := extractRequestedKBIDsFromArgs(args)
	effectiveKBIDs, scopeOK := EnforceAPIKeyKBScope(r, requested)
	if !scopeOK {
		writeMCPRPCError(w, http.StatusForbidden, rpcID, -32003, "requested kb_id outside api key scope", map[string]interface{}{"error_code": "API_KEY_SCOPE_DENIED"})
		return
	}
	if len(effectiveKBIDs) == 0 {
		writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "kb_id is required", map[string]interface{}{"error_code": "KB_SCOPE_REQUIRED"})
		return
	}
	kbID := effectiveKBIDs[0]
	if !guard.checkPermissionWithScope(r, "graph:read", map[string]string{"x-kb-id": kbID}) {
		writeMCPRPCError(w, http.StatusForbidden, rpcID, -32003, "missing graph:read permission for target kb", map[string]interface{}{"error_code": "KB_ACCESS_DENIED", "kb_id": kbID})
		return
	}
	if graphSvc == nil {
		writeMCPRPCError(w, http.StatusServiceUnavailable, rpcID, -32000, "graph service unavailable", map[string]interface{}{"error_code": "DATABASE_UNAVAILABLE"})
		return
	}

	snap, snapStore, snapOK := openMCPSnapshotIfConfigured(w, r, logger, guard, kbID)
	if !snapOK {
		return
	}
	if snapStore != nil {
		defer closeGraphRouteReadSnapshot(logger, snapStore, snap)
	}

	limit := 20
	if rawLimit, ok := args["limit"].(float64); ok {
		if rawLimit < 1 || rawLimit > 100 {
			writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "limit must be between 1 and 100", map[string]interface{}{"error_code": "INVALID_PARAMS"})
			return
		}
		limit = int(rawLimit)
	}

	switch mode {
	case "schema":
		schemaResp, err := graphSvc.DiscoverSchema(r.Context(), kbID)
		if err != nil {
			writeMCPRPCError(w, http.StatusBadGateway, rpcID, -32000, "schema discovery failed", map[string]interface{}{"error_code": "GRAPH_QUERY_FAILED"})
			return
		}
		writeMCPRPCResult(w, http.StatusOK, rpcID, mcpToolTextResult(schemaResp))
	case "neighbors":
		nodeID, _ := args["node_id"].(string)
		nodeID = strings.TrimSpace(nodeID)
		if nodeID == "" {
			writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "node_id is required for neighbors mode", map[string]interface{}{"error_code": "INVALID_PARAMS"})
			return
		}
		expResp, err := graphSvc.ExpandNode(r.Context(), graph.ExpandRequest{
			NodeID: nodeID,
			KBID:   kbID,
			Limit:  limit,
		})
		if err != nil {
			writeMCPRPCError(w, http.StatusBadGateway, rpcID, -32000, "graph expand failed", map[string]interface{}{"error_code": "GRAPH_QUERY_FAILED"})
			return
		}
		writeMCPRPCResult(w, http.StatusOK, rpcID, mcpToolTextResult(expResp))
	case "search":
		queryStr, _ := args["query"].(string)
		queryStr = strings.TrimSpace(queryStr)
		if queryStr == "" {
			writeMCPRPCError(w, http.StatusBadRequest, rpcID, -32602, "query is required for search mode", map[string]interface{}{"error_code": "INVALID_PARAMS"})
			return
		}
		const parameterizedSearchCypher = "MATCH (n) WHERE n.kb_id = $kb_id AND (toLower(coalesce(n.name, '')) CONTAINS toLower($query) OR toLower(coalesce(n.id, '')) CONTAINS toLower($query)) RETURN n LIMIT $limit"
		qResp, err := graphSvc.ExecuteQuery(r.Context(), parameterizedSearchCypher, map[string]interface{}{
			"kb_id": kbID,
			"query": queryStr,
			"limit": limit,
		})
		if err != nil {
			writeMCPRPCError(w, http.StatusBadGateway, rpcID, -32000, "graph search failed", map[string]interface{}{"error_code": "GRAPH_QUERY_FAILED"})
			return
		}
		writeMCPRPCResult(w, http.StatusOK, rpcID, mcpToolTextResult(qResp))
	}
}
