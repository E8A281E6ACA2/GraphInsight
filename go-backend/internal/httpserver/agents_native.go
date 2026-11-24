package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	agentsCanonicalPath = "/api/v1/agents"
	agentsRoutePrefix   = "/api/v1/agents/"
	agentJSONBodyLimit  = 64 * 1024
)

type agentProfileStore interface {
	ListAgentProfiles(ctx context.Context, enabledOnly bool) ([]adminstore.AgentProfileItem, error)
	GetAgentProfile(ctx context.Context, agentUID string) (adminstore.AgentProfileItem, error)
	CreateAgentProfileWithAudit(ctx context.Context, req adminstore.AgentProfileCreateRequest, meta adminstore.ModelAuditContext) (adminstore.AgentProfileItem, error)
	UpdateAgentProfileWithAudit(ctx context.Context, agentUID string, req adminstore.AgentProfileUpdateRequest, meta adminstore.ModelAuditContext) (adminstore.AgentProfileItem, error)
	DeleteAgentProfileWithAudit(ctx context.Context, agentUID string, meta adminstore.ModelAuditContext) error
	VerifyPrincipalLiveAuth(ctx context.Context, userID int, expectedAuthVersion *int64) error
}

func asAgentProfileStore(store interface{}) agentProfileStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(agentProfileStore)
	return typed
}

type agentPatchPayload struct {
	Name           *string                `json:"name"`
	Description    *string                `json:"description"`
	Mode           *string                `json:"mode"`
	IsEnabled      *bool                  `json:"is_enabled"`
	ModelUID       *string                `json:"model_uid"`
	SystemPrompt   *string                `json:"system_prompt"`
	PromptTemplate *string                `json:"prompt_template"`
	MaxIterations  *int                   `json:"max_iterations"`
	Temperature    *float64               `json:"temperature"`
	EnabledTools   *[]string              `json:"enabled_tools"`
	KBScopeIDs     *[]string              `json:"kb_scope_ids"`
	ExtraConfig    map[string]interface{} `json:"extra_config"`
}

func decodeAgentStrictJSON(r *http.Request, dst interface{}) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("content-type must be application/json")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, agentJSONBodyLimit+1))
	if err != nil {
		return err
	}
	if len(raw) > agentJSONBodyLimit || len(strings.TrimSpace(string(raw))) == 0 {
		return errors.New("invalid request body size")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data after JSON body")
	}
	return nil
}

func parseAgentUIDPath(rawPath string) (string, bool) {
	if !strings.HasPrefix(rawPath, agentsRoutePrefix) {
		return "", false
	}
	rest := strings.TrimPrefix(rawPath, agentsRoutePrefix)
	if rest == "" || strings.Contains(rest, "/") || strings.Contains(rest, "..") || strings.Contains(rest, `\`) {
		return "", false
	}
	return strings.TrimSpace(rest), true
}

func verifyAgentReadCaller(w http.ResponseWriter, r *http.Request, guard businessPermissionGuard, store agentProfileStore) bool {
	if store == nil {
		WriteJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return false
	}
	opID, opAV, _, ok := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
	if !ok || opID == nil || *opID < 1 {
		guard.emitRejectionAudit(r, "qa:ask", "agent_caller_rejected", "agent_profile", "rejected", "TOKEN_REVOKED", "missing_or_invalid_caller_attribution", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
		return false
	}
	if err := store.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); err != nil {
		if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
			guard.emitRejectionAudit(r, "qa:ask", "agent_caller_rejected", "agent_profile", "rejected", "TOKEN_REVOKED", "principal_auth_version_revoked", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
			return false
		}
		WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
		return false
	}
	return true
}

func writeAgentMutationError(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	rawStore interface{},
	actor modelAuthContext,
	resourceID string,
	action string,
	err error,
) {
	var valErr *adminstore.AgentValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, asModelRegistryStore(rawStore), action, resourceID, valErr.Code, "validation_error", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusBadRequest, valErr.Message, valErr.Code, false)
	case errors.Is(err, adminstore.ErrBuiltinAgentProtected):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, asModelRegistryStore(rawStore), action, resourceID, "BUILTIN_AGENT_PROTECTED", "builtin_agent_delete_forbidden", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusConflict, "内置智能体不可删除", "BUILTIN_AGENT_PROTECTED", false)
	case errors.Is(err, adminstore.ErrAgentNotFound):
		writeModelErrorJSON(w, http.StatusNotFound, "智能体配置不存在", "AGENT_NOT_FOUND", false)
	case errors.Is(err, adminstore.ErrAgentConflict):
		writeModelErrorJSON(w, http.StatusConflict, "智能体标识已存在", "AGENT_CONFLICT", false)
	case errors.Is(err, adminstore.ErrAuthVersionRevoked):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, asModelRegistryStore(rawStore), action, resourceID, "TOKEN_REVOKED", "auth_version_revoked_in_tx", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", "TOKEN_REVOKED", true)
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, asModelRegistryStore(rawStore), "ops_write_freeze_rejected", resourceID, "WRITE_FROZEN", "ops_write_freeze_active", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", "WRITE_FROZEN", false)
	case errors.Is(err, adminstore.ErrOpsWriteFreezeUnavailable):
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, asModelRegistryStore(rawStore), "ops_write_freeze_rejected", resourceID, "WRITE_FREEZE_UNAVAILABLE", "ops_write_freeze_unavailable", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "写冻结状态不可用", "WRITE_FREEZE_UNAVAILABLE", false)
	default:
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
	}
}

func registerNativeAgentRoutes(
	mux *http.ServeMux,
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	authzStore modelConfigAuthzStore,
	agentStore agentProfileStore,
	rawStore interface{},
) {
	readRoot := guard.wrap("qa:ask", withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if !verifyAgentReadCaller(w, r, guard, agentStore) {
			return
		}
		enabledOnly := r.URL.Query().Get("enabled_only") == "1" || strings.EqualFold(r.URL.Query().Get("enabled_only"), "true")
		items, err := agentStore.ListAgentProfiles(r.Context(), enabledOnly)
		if err != nil {
			writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
			return
		}
		WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
			"items":         items,
			"total":         len(items),
			"allowed_tools": adminstore.AllowedAgentTools,
		})
	}))

	readItem := guard.wrap("qa:ask", withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if !verifyAgentReadCaller(w, r, guard, agentStore) {
			return
		}
		uid, ok := parseAgentUIDPath(r.URL.Path)
		if !ok {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		item, err := agentStore.GetAgentProfile(r.Context(), uid)
		if errors.Is(err, adminstore.ErrAgentNotFound) {
			writeModelErrorJSON(w, http.StatusNotFound, "智能体配置不存在", "AGENT_NOT_FOUND", false)
			return
		}
		if err != nil {
			writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
			return
		}
		WriteJSON(w, http.StatusOK, "获取成功", item)
	}))

	mux.HandleFunc(agentsCanonicalPath, withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path != agentsCanonicalPath {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			readRoot(w, r)
		case http.MethodPost:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, "config:write", "agent_profile_write_rejected", "")
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, actor, "") {
				return
			}
			if agentStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var req adminstore.AgentProfileCreateRequest
			if err := decodeAgentStrictJSON(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			created, err := agentStore.CreateAgentProfileWithAudit(r.Context(), req, actor.AuditMeta)
			if err != nil {
				writeAgentMutationError(w, r, cfg, logger, authzStore, rawStore, actor, req.AgentUID, "agent_profile_create_rejected", err)
				return
			}
			WriteJSON(w, http.StatusCreated, "创建成功", created)
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	}))

	mux.HandleFunc(agentsRoutePrefix, withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		uid, ok := parseAgentUIDPath(r.URL.Path)
		if !ok {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			readItem(w, r)
		case http.MethodPatch:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, "config:write", "agent_profile_write_rejected", uid)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, actor, uid) {
				return
			}
			if agentStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var payload agentPatchPayload
			if err := decodeAgentStrictJSON(r, &payload); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			req := adminstore.AgentProfileUpdateRequest{
				Name:           payload.Name,
				Description:    payload.Description,
				Mode:           payload.Mode,
				IsEnabled:      payload.IsEnabled,
				ModelUID:       payload.ModelUID,
				SystemPrompt:   payload.SystemPrompt,
				PromptTemplate: payload.PromptTemplate,
				MaxIterations:  payload.MaxIterations,
				Temperature:    payload.Temperature,
				ExtraConfig:    payload.ExtraConfig,
			}
			if payload.EnabledTools != nil {
				req.EnabledTools = *payload.EnabledTools
				req.HasTools = true
			}
			if payload.KBScopeIDs != nil {
				req.KBScopeIDs = *payload.KBScopeIDs
				req.HasKBScopeIDs = true
			}
			updated, err := agentStore.UpdateAgentProfileWithAudit(r.Context(), uid, req, actor.AuditMeta)
			if err != nil {
				writeAgentMutationError(w, r, cfg, logger, authzStore, rawStore, actor, uid, "agent_profile_update_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", updated)
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, "config:write", "agent_profile_write_rejected", uid)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, asModelRegistryStore(rawStore), rawStore, actor, uid) {
				return
			}
			if agentStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "智能体配置服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			if err := agentStore.DeleteAgentProfileWithAudit(r.Context(), uid, actor.AuditMeta); err != nil {
				writeAgentMutationError(w, r, cfg, logger, authzStore, rawStore, actor, uid, "agent_profile_delete_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "删除成功", map[string]interface{}{"agent_uid": uid, "deleted": true})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	}))
}
