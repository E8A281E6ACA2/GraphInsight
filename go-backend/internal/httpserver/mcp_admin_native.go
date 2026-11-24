package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	mcpServersCanonicalPath = "/api/v1/admin/mcp/servers"
	mcpServersRoutePrefix   = "/api/v1/admin/mcp/servers/"
	mcpToolsRoutePrefix     = "/api/v1/admin/mcp/tools/"
	mcpApprovePath          = "/api/v1/admin/mcp/tool-calls/approve"
	maxMCPResponseBytes     = 1024 * 1024 // 1 MiB cap
)

type mcpRegistryStore interface {
	ListMCPServers(ctx context.Context) ([]adminstore.MCPServerItem, error)
	GetMCPServer(ctx context.Context, serverUID string) (adminstore.MCPServerItem, error)
	GetMCPServerProbeTarget(ctx context.Context, serverUID string) (adminstore.MCPServerProbeTarget, error)
	ListMCPToolsByServer(ctx context.Context, serverUID string) ([]adminstore.MCPToolItem, error)
	CreateMCPServerWithAudit(ctx context.Context, req adminstore.MCPServerCreateRequest, meta adminstore.ModelAuditContext, allowStdio bool) (adminstore.MCPServerItem, error)
	UpdateMCPServerWithAudit(ctx context.Context, serverUID string, req adminstore.MCPServerUpdateRequest, meta adminstore.ModelAuditContext, allowStdio bool) (adminstore.MCPServerItem, error)
	DeleteMCPServerWithAudit(ctx context.Context, serverUID string, meta adminstore.ModelAuditContext) error
	RecordMCPDiscoveryWithAudit(ctx context.Context, serverUID string, upd adminstore.MCPDiscoveryRecordUpdate, meta adminstore.ModelAuditContext) (adminstore.MCPServerItem, []adminstore.MCPToolItem, error)
	UpdateMCPToolWithAudit(ctx context.Context, toolUID string, req adminstore.MCPToolUpdateRequest, meta adminstore.ModelAuditContext) (adminstore.MCPToolItem, error)
	ApproveMCPToolCallWithAudit(ctx context.Context, req adminstore.MCPApprovalRequest, meta adminstore.ModelAuditContext) (adminstore.MCPApprovalResponse, error)
}

func asMCPRegistryStore(store interface{}) mcpRegistryStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(mcpRegistryStore)
	return typed
}

type mcpServerPatchPayload struct {
	Name              *string           `json:"name"`
	Description       *string           `json:"description"`
	Transport         *string           `json:"transport"`
	EndpointURL       *string           `json:"endpoint_url"`
	Command           *[]string         `json:"command"`
	AuthHeaders       map[string]string `json:"auth_headers"`
	ClearAuthHeaders  bool              `json:"clear_auth_headers"`
	IsEnabled         *bool             `json:"is_enabled"`
	TimeoutSeconds    *int              `json:"timeout_seconds"`
	AllowPrivateHosts *bool             `json:"allow_private_hosts"`
}

func writeMCPMutationError(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	rawStore interface{},
	actor modelAuthContext,
	resourceID string,
	action string,
	err error,
) {
	var valErr *adminstore.MCPValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, action, resourceID, valErr.Code, "validation_error", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusBadRequest, valErr.Message, valErr.Code, false)
	case errors.Is(err, adminstore.ErrMCPStdioDisabled):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, action, resourceID, "STDIO_TRANSPORT_DISABLED", "stdio_disabled", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusBadRequest, "stdio 传输协议默认已禁用", "STDIO_TRANSPORT_DISABLED", false)
	case errors.Is(err, adminstore.ErrMCPServerNotFound):
		writeModelErrorJSON(w, http.StatusNotFound, "MCP 服务配置不存在", "MCP_SERVER_NOT_FOUND", false)
	case errors.Is(err, adminstore.ErrMCPToolNotFound):
		writeModelErrorJSON(w, http.StatusNotFound, "MCP 工具不存在", "MCP_TOOL_NOT_FOUND", false)
	case errors.Is(err, adminstore.ErrMCPServerConflict):
		writeModelErrorJSON(w, http.StatusConflict, "MCP 服务标识已存在", "MCP_SERVER_CONFLICT", false)
	case errors.Is(err, adminstore.ErrAuthVersionRevoked):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, action, resourceID, "TOKEN_REVOKED", "auth_version_revoked_in_tx", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", "TOKEN_REVOKED", true)
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "ops_write_freeze_rejected", resourceID, "WRITE_FROZEN", "ops_write_freeze_active", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", "WRITE_FROZEN", false)
	case errors.Is(err, adminstore.ErrOpsWriteFreezeUnavailable):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "ops_write_freeze_rejected", resourceID, "WRITE_FREEZE_UNAVAILABLE", "ops_write_freeze_unavailable", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "写冻结状态不可用", "WRITE_FREEZE_UNAVAILABLE", false)
	case errors.Is(err, adminstore.ErrModelCryptoUnavailable), errors.Is(err, adminstore.ErrModelDecryptFailed):
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 凭据加密服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
	default:
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
	}
}

func makeMCPRedactor(rawStore interface{}, modelStore modelRegistryStore, headers map[string]string) *adminstore.AuditRedactor {
	secrets := make([]string, 0, len(headers))
	for _, v := range headers {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			secrets = append(secrets, trimmed)
		}
	}
	if rp, ok := rawStore.(modelRequestRedactorProvider); ok && rp != nil {
		return rp.NewRequestRedactor(secrets...)
	}
	if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
		return rp.NewRequestRedactor(secrets...)
	}
	return (&adminstore.Client{}).NewRequestRedactor(secrets...)
}

func executeMCPDiscoverPhase2(
	ctx context.Context,
	client *http.Client,
	parsedBase *url.URL,
	target adminstore.MCPServerProbeTarget,
	redactor *adminstore.AuditRedactor,
) adminstore.MCPDiscoveryRecordUpdate {
	if client == nil {
		client = newSSRFGuardedProbeClient(target.AllowPrivateHosts)
	}
	timeout := time.Duration(target.TimeoutSeconds) * time.Second
	if timeout < time.Second {
		timeout = 15 * time.Second
	}
	if timeout > 60*time.Second {
		timeout = 60 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	rpcPayload, _ := json.Marshal(map[string]interface{}{
		"jsonrpc": "2.0",
		"id":      "disc-" + target.ServerUID,
		"method":  "tools/list",
		"params":  map[string]interface{}{},
	})
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, parsedBase.String(), bytes.NewReader(rpcPayload))
	if err != nil {
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: "failed",
			SyncError:  sanitizeProbeErrorMessage(err, redactor, "invalid mcp discovery request"),
			SyncedAt:   time.Now().UTC(),
		}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	for k, v := range target.AuthHeaders {
		if strings.TrimSpace(k) != "" && strings.TrimSpace(v) != "" {
			req.Header.Set(strings.TrimSpace(k), v)
		}
	}

	resp, err := client.Do(req)
	if err != nil {
		status := "unreachable"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			status = "timeout"
		}
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: status,
			SyncError:  sanitizeProbeErrorMessage(err, redactor, "mcp discovery transport failed"),
			SyncedAt:   time.Now().UTC(),
		}
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: "failed",
			SyncError:  fmt.Sprintf("upstream returned HTTP %d", resp.StatusCode),
			SyncedAt:   time.Now().UTC(),
		}
	}

	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxMCPResponseBytes+1))
	if err != nil {
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: "failed",
			SyncError:  sanitizeProbeErrorMessage(err, redactor, "failed reading mcp response"),
			SyncedAt:   time.Now().UTC(),
		}
	}
	if len(raw) > maxMCPResponseBytes {
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: "failed",
			SyncError:  "mcp response exceeds 1 MiB limit",
			SyncedAt:   time.Now().UTC(),
		}
	}

	var rpcResp struct {
		Error  interface{} `json:"error"`
		Result *struct {
			Tools []struct {
				Name        string                 `json:"name"`
				Description string                 `json:"description"`
				InputSchema map[string]interface{} `json:"inputSchema"`
				AltSchema   map[string]interface{} `json:"input_schema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &rpcResp); err != nil || rpcResp.Result == nil || rpcResp.Error != nil {
		return adminstore.MCPDiscoveryRecordUpdate{
			SyncStatus: "failed",
			SyncError:  "malformed json-rpc tools/list response",
			SyncedAt:   time.Now().UTC(),
		}
	}

	tools := make([]adminstore.MCPDiscoveredToolInput, 0, len(rpcResp.Result.Tools))
	for _, rt := range rpcResp.Result.Tools {
		if strings.TrimSpace(rt.Name) == "" {
			continue
		}
		schema := rt.InputSchema
		if schema == nil {
			schema = rt.AltSchema
		}
		tools = append(tools, adminstore.MCPDiscoveredToolInput{
			ToolName:    strings.TrimSpace(rt.Name),
			Description: strings.TrimSpace(rt.Description),
			InputSchema: schema,
		})
	}
	return adminstore.MCPDiscoveryRecordUpdate{
		SyncStatus: "success",
		Tools:      tools,
		SyncedAt:   time.Now().UTC(),
	}
}

func buildAdminMCPHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	mcpStore mcpRegistryStore,
	rawStore interface{},
	probeClientOverride ...*http.Client,
) http.HandlerFunc {
	var customProbeClient *http.Client
	if len(probeClientOverride) > 0 {
		customProbeClient = probeClientOverride[0]
	}

	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		reqPath := r.URL.Path
		if r.URL.RawPath != "" || strings.Contains(reqPath, "..") {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		// 1. POST /api/v1/admin/mcp/tool-calls/approve
		if reqPath == mcpApprovePath {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_tool_call_approval_rejected", "")
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "") {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var req adminstore.MCPApprovalRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			resp, err := mcpStore.ApproveMCPToolCallWithAudit(r.Context(), req, actor.AuditMeta)
			if err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ServerUID+":"+req.ToolName, "mcp_tool_call_approval_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "审批处理完成", resp)
			return
		}

		// 2. PATCH /api/v1/admin/mcp/tools/{tool_uid}
		if strings.HasPrefix(reqPath, mcpToolsRoutePrefix) {
			toolUID := strings.TrimSpace(strings.TrimPrefix(reqPath, mcpToolsRoutePrefix))
			if toolUID == "" || strings.Contains(toolUID, "/") {
				WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			if r.Method != http.MethodPatch {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_tool_write_rejected", toolUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, toolUID) {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var req adminstore.MCPToolUpdateRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			updated, err := mcpStore.UpdateMCPToolWithAudit(r.Context(), toolUID, req, actor.AuditMeta)
			if err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, toolUID, "mcp_tool_update_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", updated)
			return
		}

		// 3. Root /api/v1/admin/mcp/servers
		if reqPath == mcpServersCanonicalPath {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "mcp_server_read_rejected", ""); !ok {
					return
				}
				if mcpStore == nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				items, err := mcpStore.ListMCPServers(r.Context())
				if err != nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{"items": items, "total": len(items)})
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_server_write_rejected", "")
				if !ok {
					return
				}
				if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "") {
					return
				}
				if mcpStore == nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				var req adminstore.MCPServerCreateRequest
				if err := decodeModelJSONBody(r, &req); err != nil {
					writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
					return
				}
				transport, tErr := adminstore.NormalizeMCPTransport(req.Transport)
				if tErr != nil {
					writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ServerUID, "mcp_server_create_rejected", tErr)
					return
				}
				if transport == "stdio" && !cfg.MCPAllowStdio {
					writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ServerUID, "mcp_server_create_rejected", adminstore.ErrMCPStdioDisabled)
					return
				}
				if transport != "stdio" {
					allowPrivate := req.AllowPrivateHosts != nil && *req.AllowPrivateHosts
					if _, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), req.EndpointURL, allowPrivate); ssrfErr != nil {
						redactor := makeMCPRedactor(rawStore, modelStore, req.AuthHeaders)
						emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "mcp_ssrf_rejected", req.ServerUID, ssrfCode, "ssrf_endpoint_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
						writeModelErrorJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), ssrfCode, false)
						return
					}
				}
				created, err := mcpStore.CreateMCPServerWithAudit(r.Context(), req, actor.AuditMeta, cfg.MCPAllowStdio)
				if err != nil {
					writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ServerUID, "mcp_server_create_rejected", err)
					return
				}
				WriteJSON(w, http.StatusCreated, "创建成功", created)
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			}
			return
		}

		// 4. Subroutes /api/v1/admin/mcp/servers/{server_uid}[/discover-tools|/tools]
		if !strings.HasPrefix(reqPath, mcpServersRoutePrefix) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		rest := strings.TrimPrefix(reqPath, mcpServersRoutePrefix)
		parts := strings.Split(rest, "/")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		serverUID := strings.TrimSpace(parts[0])

		if len(parts) == 2 && parts[1] == "discover-tools" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			// Phase 1: Auth + Freeze Precheck + Short Read + Decrypt + SSRF Pre-Validation
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_discover_rejected", serverUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID) {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			target, err := mcpStore.GetMCPServerProbeTarget(r.Context(), serverUID)
			if err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_discover_rejected", err)
				return
			}
			if target.Transport == "stdio" && !cfg.MCPAllowStdio {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_discover_rejected", adminstore.ErrMCPStdioDisabled)
				return
			}
			if target.Transport == "stdio" {
				writeModelErrorJSON(w, http.StatusBadRequest, "stdio 运行时不支持 HTTP 工具探测", "STDIO_DISCOVERY_UNSUPPORTED", false)
				return
			}
			redactor := makeMCPRedactor(rawStore, modelStore, target.AuthHeaders)
			parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), target.EndpointURL, target.AllowPrivateHosts)
			if ssrfErr != nil {
				emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "mcp_ssrf_rejected", serverUID, ssrfCode, "ssrf_probe_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
				writeModelErrorJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), ssrfCode, false)
				return
			}

			// Phase 2: Bounded HTTP JSON-RPC tools/list with ZERO open DB TX
			probeClient := customProbeClient
			if probeClient == nil {
				probeClient = newSSRFGuardedProbeClient(target.AllowPrivateHosts)
			}
			outcome := executeMCPDiscoverPhase2(r.Context(), probeClient, parsedBase, target, redactor)

			// Phase 3: Short Write TX upserting discovered tools + same_tx audit
			updatedSrv, tools, err := mcpStore.RecordMCPDiscoveryWithAudit(r.Context(), serverUID, outcome, actor.AuditMeta)
			if err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_discover_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "探测完成", map[string]interface{}{
				"server":      updatedSrv,
				"tools":       tools,
				"sync_status": outcome.SyncStatus,
				"sync_error":  outcome.SyncError,
			})
			return
		}

		if len(parts) == 2 && parts[1] == "tools" {
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "mcp_tools_read_rejected", serverUID); !ok {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			tools, err := mcpStore.ListMCPToolsByServer(r.Context(), serverUID)
			if err != nil {
				if errors.Is(err, adminstore.ErrMCPServerNotFound) {
					writeModelErrorJSON(w, http.StatusNotFound, "MCP 服务配置不存在", "MCP_SERVER_NOT_FOUND", false)
					return
				}
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{"items": tools, "total": len(tools)})
			return
		}

		if len(parts) != 1 {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "mcp_server_read_rejected", serverUID); !ok {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			item, err := mcpStore.GetMCPServer(r.Context(), serverUID)
			if err != nil {
				if errors.Is(err, adminstore.ErrMCPServerNotFound) {
					writeModelErrorJSON(w, http.StatusNotFound, "MCP 服务配置不存在", "MCP_SERVER_NOT_FOUND", false)
					return
				}
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", item)
		case http.MethodPatch:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_server_write_rejected", serverUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID) {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var payload mcpServerPatchPayload
			if err := decodeModelJSONBody(r, &payload); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			req := adminstore.MCPServerUpdateRequest{
				Name:              payload.Name,
				Description:       payload.Description,
				Transport:         payload.Transport,
				EndpointURL:       payload.EndpointURL,
				AuthHeaders:       payload.AuthHeaders,
				ClearAuthHeaders:  payload.ClearAuthHeaders,
				IsEnabled:         payload.IsEnabled,
				TimeoutSeconds:    payload.TimeoutSeconds,
				AllowPrivateHosts: payload.AllowPrivateHosts,
			}
			if payload.Command != nil {
				req.Command = *payload.Command
				req.HasCommand = true
			}
			if payload.EndpointURL != nil || payload.AllowPrivateHosts != nil || payload.Transport != nil {
				cur, curErr := mcpStore.GetMCPServer(r.Context(), serverUID)
				if curErr != nil {
					writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_server_update_rejected", curErr)
					return
				}
				effTransport := cur.Transport
				if req.Transport != nil {
					var normErr error
					effTransport, normErr = adminstore.NormalizeMCPTransport(*req.Transport)
					if normErr != nil {
						writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_server_update_rejected", normErr)
						return
					}
				}
				effURL := cur.EndpointURL
				if req.EndpointURL != nil {
					effURL = *req.EndpointURL
				}
				effPriv := cur.AllowPrivateHosts
				if req.AllowPrivateHosts != nil {
					effPriv = *req.AllowPrivateHosts
				}
				if effTransport != "stdio" {
					if _, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), effURL, effPriv); ssrfErr != nil {
						redactor := makeMCPRedactor(rawStore, modelStore, req.AuthHeaders)
						emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "mcp_ssrf_rejected", serverUID, ssrfCode, "ssrf_endpoint_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
						writeModelErrorJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), ssrfCode, false)
						return
					}
				}
			}
			updated, err := mcpStore.UpdateMCPServerWithAudit(r.Context(), serverUID, req, actor.AuditMeta, cfg.MCPAllowStdio)
			if err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_server_update_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", updated)
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "mcp_server_write_rejected", serverUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID) {
				return
			}
			if mcpStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "MCP 服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			if err := mcpStore.DeleteMCPServerWithAudit(r.Context(), serverUID, actor.AuditMeta); err != nil {
				writeMCPMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, serverUID, "mcp_server_delete_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "删除成功", map[string]interface{}{"server_uid": serverUID, "deleted": true})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}
