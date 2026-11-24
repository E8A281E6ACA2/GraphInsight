package httpserver

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type fakeMCPStore struct {
	mu      sync.Mutex
	servers map[string]adminstore.MCPServerItem
	targets map[string]adminstore.MCPServerProbeTarget
	tools   map[string]adminstore.MCPToolItem
}

func newFakeMCPStore() *fakeMCPStore {
	return &fakeMCPStore{
		servers: make(map[string]adminstore.MCPServerItem),
		targets: make(map[string]adminstore.MCPServerProbeTarget),
		tools:   make(map[string]adminstore.MCPToolItem),
	}
}

func (f *fakeMCPStore) ListMCPServers(_ context.Context) ([]adminstore.MCPServerItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]adminstore.MCPServerItem, 0, len(f.servers))
	for _, s := range f.servers {
		out = append(out, s)
	}
	return out, nil
}

func (f *fakeMCPStore) GetMCPServer(_ context.Context, uid string) (adminstore.MCPServerItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	s, ok := f.servers[uid]
	if !ok {
		return adminstore.MCPServerItem{}, adminstore.ErrMCPServerNotFound
	}
	return s, nil
}

func (f *fakeMCPStore) GetMCPServerProbeTarget(_ context.Context, uid string) (adminstore.MCPServerProbeTarget, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.targets[uid]
	if !ok {
		return adminstore.MCPServerProbeTarget{}, adminstore.ErrMCPServerNotFound
	}
	return t, nil
}

func (f *fakeMCPStore) ListMCPToolsByServer(_ context.Context, uid string) ([]adminstore.MCPToolItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.servers[uid]; !ok {
		return nil, adminstore.ErrMCPServerNotFound
	}
	out := make([]adminstore.MCPToolItem, 0)
	for _, tool := range f.tools {
		if tool.ServerUID == uid {
			out = append(out, tool)
		}
	}
	return out, nil
}

func (f *fakeMCPStore) CreateMCPServerWithAudit(_ context.Context, req adminstore.MCPServerCreateRequest, _ adminstore.ModelAuditContext, _ bool) (adminstore.MCPServerItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	allowPriv := req.AllowPrivateHosts != nil && *req.AllowPrivateHosts
	item := adminstore.MCPServerItem{
		ID:                int64(len(f.servers) + 1),
		ServerUID:         req.ServerUID,
		Name:              req.Name,
		Transport:         req.Transport,
		EndpointURL:       req.EndpointURL,
		HasAuthHeaders:    len(req.AuthHeaders) > 0,
		AuthHeadersMasked: map[string]string{"Authorization": "Bear****9999"},
		IsEnabled:         true,
		TimeoutSeconds:    15,
		AllowPrivateHosts: allowPriv,
	}
	f.servers[req.ServerUID] = item
	f.targets[req.ServerUID] = adminstore.MCPServerProbeTarget{
		ServerUID:         req.ServerUID,
		Name:              req.Name,
		Transport:         req.Transport,
		EndpointURL:       req.EndpointURL,
		AuthHeaders:       req.AuthHeaders,
		TimeoutSeconds:    15,
		AllowPrivateHosts: allowPriv,
		IsEnabled:         true,
	}
	return item, nil
}

func (f *fakeMCPStore) UpdateMCPServerWithAudit(_ context.Context, uid string, req adminstore.MCPServerUpdateRequest, _ adminstore.ModelAuditContext, _ bool) (adminstore.MCPServerItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item, ok := f.servers[uid]
	if !ok {
		return adminstore.MCPServerItem{}, adminstore.ErrMCPServerNotFound
	}
	if req.Name != nil {
		item.Name = *req.Name
	}
	f.servers[uid] = item
	return item, nil
}

func (f *fakeMCPStore) DeleteMCPServerWithAudit(_ context.Context, uid string, _ adminstore.ModelAuditContext) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.servers[uid]; !ok {
		return adminstore.ErrMCPServerNotFound
	}
	delete(f.servers, uid)
	return nil
}

func (f *fakeMCPStore) RecordMCPDiscoveryWithAudit(_ context.Context, uid string, upd adminstore.MCPDiscoveryRecordUpdate, _ adminstore.ModelAuditContext) (adminstore.MCPServerItem, []adminstore.MCPToolItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	srv, ok := f.servers[uid]
	if !ok {
		return adminstore.MCPServerItem{}, nil, adminstore.ErrMCPServerNotFound
	}
	st := upd.SyncStatus
	srv.LastSyncStatus = &st
	f.servers[uid] = srv
	out := make([]adminstore.MCPToolItem, 0, len(upd.Tools))
	for idx, t := range upd.Tools {
		tuid := "mcpt-" + t.ToolName
		perm := "read_only"
		if existing, exists := f.tools[tuid]; exists {
			perm = existing.PermissionMode
		}
		item := adminstore.MCPToolItem{
			ID:             int64(idx + 1),
			ToolUID:        tuid,
			ServerID:       srv.ID,
			ServerUID:      uid,
			ToolName:       t.ToolName,
			Description:    t.Description,
			PermissionMode: perm,
			IsEnabled:      true,
		}
		f.tools[tuid] = item
		out = append(out, item)
	}
	return srv, out, nil
}

func (f *fakeMCPStore) UpdateMCPToolWithAudit(_ context.Context, toolUID string, req adminstore.MCPToolUpdateRequest, _ adminstore.ModelAuditContext) (adminstore.MCPToolItem, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tool, ok := f.tools[toolUID]
	if !ok {
		return adminstore.MCPToolItem{}, adminstore.ErrMCPToolNotFound
	}
	if req.PermissionMode != nil {
		tool.PermissionMode = *req.PermissionMode
	}
	if req.IsEnabled != nil {
		tool.IsEnabled = *req.IsEnabled
	}
	f.tools[toolUID] = tool
	return tool, nil
}

func (f *fakeMCPStore) ApproveMCPToolCallWithAudit(_ context.Context, req adminstore.MCPApprovalRequest, _ adminstore.ModelAuditContext) (adminstore.MCPApprovalResponse, error) {
	digest, _ := adminstore.ComputeMCPArgsSHA256(req.Arguments)
	tok, exp, _ := adminstore.IssueMCPApprovalToken("stage17-http-secret", 1, req.ServerUID, req.ToolName, digest, 60)
	return adminstore.MCPApprovalResponse{
		Decision:      req.Decision,
		ServerUID:     req.ServerUID,
		ToolName:      req.ToolName,
		ArgsDigest:    digest,
		ApprovalToken: tok,
		ExpiresAt:     exp,
	}, nil
}

func TestAdminMCPNativeAuthzSSRFAndThreePhaseDiscovery(t *testing.T) {
	secret := "stage17-http-secret"
	cfg := config.Config{
		AdminSecretKey:             secret,
		RBACEnable:                 true,
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		OpsWriteFreezeCheckEnabled: true,
		MCPAllowStdio:              false,
	}
	authzStore := newFakeModelAuthzAndStore()
	mcpStore := newFakeMCPStore()
	logger := slog.New(slog.NewTextHandler(ioDiscardWriter{}, nil))
	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rec := httptest.NewRecorder()
			rec.WriteHeader(http.StatusOK)
			_, _ = rec.WriteString(`{"jsonrpc":"2.0","id":"1","result":{"tools":[{"name":"write_doc","description":"Write doc"}]}}`)
			return rec.Result(), nil
		}),
	}
	handler := buildAdminMCPHandler(cfg, logger, authzStore, authzStore, mcpStore, authzStore, mockClient)
	tok := issueVersionedTestJWT(t, "ops@example.invalid", 1, 1, secret)

	// 1. Scope leak -> 400 INVALID_SCOPE
	reqScope := httptest.NewRequest(http.MethodGet, mcpServersCanonicalPath+"?kb_id=kb-1", nil)
	reqScope.Header.Set("Authorization", "Bearer "+tok)
	recScope := httptest.NewRecorder()
	handler(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d", recScope.Code)
	}

	// 2. stdio rejected when MCPAllowStdio=false
	reqStdio := httptest.NewRequest(http.MethodPost, mcpServersCanonicalPath, strings.NewReader(`{
		"server_uid":"mcp-stdio","name":"Stdio","transport":"stdio","command":["npx","x"]
	}`))
	reqStdio.Header.Set("Authorization", "Bearer "+tok)
	reqStdio.Header.Set("Content-Type", "application/json")
	recStdio := httptest.NewRecorder()
	handler(recStdio, reqStdio)
	if recStdio.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 STDIO_TRANSPORT_DISABLED, got %d body=%s", recStdio.Code, recStdio.Body.String())
	}
	if _, code := decodeModelErrorEnvelope(t, recStdio.Body.Bytes()); code != "STDIO_TRANSPORT_DISABLED" {
		t.Fatalf("expected STDIO_TRANSPORT_DISABLED, got %q", code)
	}

	// 3. ADV-17A-06: Link-local IMDS 169.254.169.254 MUST fail even when allow_private_hosts=true + emit mcp_ssrf_rejected
	reqIMDS := httptest.NewRequest(http.MethodPost, mcpServersCanonicalPath, strings.NewReader(`{
		"server_uid":"mcp-imds","name":"IMDS","transport":"streamable_http","endpoint_url":"http://169.254.169.254/latest","allow_private_hosts":true
	}`))
	reqIMDS.Header.Set("Authorization", "Bearer "+tok)
	reqIMDS.Header.Set("Content-Type", "application/json")
	recIMDS := httptest.NewRecorder()
	handler(recIMDS, reqIMDS)
	if recIMDS.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 SSRF block on 169.254.169.254, got %d body=%s", recIMDS.Code, recIMDS.Body.String())
	}
	authzStore.mu.Lock()
	hasSSRFRej := false
	for _, r := range authzStore.rejections {
		if r.Action == "mcp_ssrf_rejected" {
			hasSSRFRej = true
		}
	}
	authzStore.mu.Unlock()
	if !hasSSRFRej {
		t.Fatal("expected mcp_ssrf_rejected rejection audit")
	}

	// 4. Create valid server + 3-phase discover-tools + PATCH tool + approve call
	reqCreate := httptest.NewRequest(http.MethodPost, mcpServersCanonicalPath, strings.NewReader(`{
		"server_uid":"mcp-public","name":"Public MCP","transport":"streamable_http","endpoint_url":"https://93.184.216.34/mcp","auth_headers":{"Authorization":"Bearer mcp-secret-1234"}
	}`))
	reqCreate.Header.Set("Authorization", "Bearer "+tok)
	reqCreate.Header.Set("Content-Type", "application/json")
	recCreate := httptest.NewRecorder()
	handler(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}
	if strings.Contains(recCreate.Body.String(), "mcp-secret-1234") {
		t.Fatal("auth header secret leaked in response")
	}

	reqDisc := httptest.NewRequest(http.MethodPost, mcpServersRoutePrefix+"mcp-public/discover-tools", nil)
	reqDisc.Header.Set("Authorization", "Bearer "+tok)
	recDisc := httptest.NewRecorder()
	handler(recDisc, reqDisc)
	if recDisc.Code != http.StatusOK {
		t.Fatalf("expected 200 on discover-tools, got %d body=%s", recDisc.Code, recDisc.Body.String())
	}

	reqPatchTool := httptest.NewRequest(http.MethodPatch, mcpToolsRoutePrefix+"mcpt-write_doc", strings.NewReader(`{"permission_mode":"confirm_before_write"}`))
	reqPatchTool.Header.Set("Authorization", "Bearer "+tok)
	reqPatchTool.Header.Set("Content-Type", "application/json")
	recPatchTool := httptest.NewRecorder()
	handler(recPatchTool, reqPatchTool)
	if recPatchTool.Code != http.StatusOK {
		t.Fatalf("expected 200 on PATCH tool, got %d body=%s", recPatchTool.Code, recPatchTool.Body.String())
	}

	reqApprove := httptest.NewRequest(http.MethodPost, mcpApprovePath, strings.NewReader(`{
		"server_uid":"mcp-public","tool_name":"write_doc","arguments":{"doc":"1"},"decision":"approve","reason":"verified"
	}`))
	reqApprove.Header.Set("Authorization", "Bearer "+tok)
	reqApprove.Header.Set("Content-Type", "application/json")
	recApprove := httptest.NewRecorder()
	handler(recApprove, reqApprove)
	if recApprove.Code != http.StatusOK {
		t.Fatalf("expected 200 on approve, got %d body=%s", recApprove.Code, recApprove.Body.String())
	}
	var apprEnv map[string]interface{}
	_ = json.Unmarshal(recApprove.Body.Bytes(), &apprEnv)
	dataMap, _ := apprEnv["data"].(map[string]interface{})
	if tokStr, _ := dataMap["approval_token"].(string); !strings.HasPrefix(tokStr, "mcpapp.v1.") {
		t.Fatalf("expected approval_token in response, got %+v", apprEnv)
	}
}
