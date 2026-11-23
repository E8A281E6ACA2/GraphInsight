package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/scope"
)

const (
	chatSessionsCanonicalPath = "/api/v1/chat/sessions"
	chatSessionsRoutePrefix   = "/api/v1/chat/sessions/"
	chatSessionJSONBodyLimit  = 256 * 1024 // 256 KiB
)

type chatSessionStore interface {
	VerifyPrincipalLiveAuth(ctx context.Context, principalID int, expectedAuthVersion *int64) error
	ListChatSessions(ctx context.Context, ownerUserID int, includeArchived bool, limit int) ([]adminstore.ChatSessionItem, error)
	CreateChatSessionWithAudit(ctx context.Context, req adminstore.CreateChatSessionRequest, meta adminstore.ChatAuditContext) (adminstore.ChatSessionItem, error)
	GetChatSession(ctx context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) (adminstore.ChatSessionItem, []adminstore.ChatMessageItem, error)
	ListChatMessages(ctx context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) ([]adminstore.ChatMessageItem, error)
	UpdateChatSessionWithAudit(ctx context.Context, sessionUID string, callerUserID int, req adminstore.UpdateChatSessionRequest, meta adminstore.ChatAuditContext) (adminstore.ChatSessionItem, error)
	DeleteChatSessionWithAudit(ctx context.Context, sessionUID string, callerUserID int, meta adminstore.ChatAuditContext) error
	AppendChatMessageWithAudit(ctx context.Context, sessionUID string, callerUserID int, req adminstore.AppendChatMessageRequest, meta adminstore.ChatAuditContext) (adminstore.ChatMessageItem, adminstore.ChatSessionItem, error)
}

var _ chatSessionStore = (*adminstore.Client)(nil)

func asChatSessionStore(store interface{}) chatSessionStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(chatSessionStore)
	return typed
}

type createChatSessionPayload struct {
	Title    string   `json:"title"`
	KBID     *string  `json:"kb_id,omitempty"`
	KBIDs    []string `json:"kb_ids,omitempty"`
	ModelUID *string  `json:"model_uid,omitempty"`
}

type updateChatSessionPayload struct {
	Title      *string   `json:"title,omitempty"`
	KBID       *string   `json:"kb_id,omitempty"`
	ClearKBID  bool      `json:"clear_kb_id,omitempty"`
	KBIDs      *[]string `json:"kb_ids,omitempty"`
	ModelUID   *string   `json:"model_uid,omitempty"`
	ClearModel bool      `json:"clear_model_uid,omitempty"`
	Pinned     *bool     `json:"pinned,omitempty"`
	Archived   *bool     `json:"archived,omitempty"`
}

type appendChatMessagePayload struct {
	Role          string        `json:"role"`
	Content       string        `json:"content"`
	GenerationID  *string       `json:"generation_id,omitempty"`
	Citations     []interface{} `json:"citations,omitempty"`
	GraphEntities []interface{} `json:"graph_entities,omitempty"`
	MentionDocIDs []string      `json:"mention_doc_ids,omitempty"`
}

func registerNativeChatSessionRoutes(
	mux *http.ServeMux,
	logger *slog.Logger,
	guard businessPermissionGuard,
	chatStore chatSessionStore,
	logStore adminLogStore,
) {
	mux.HandleFunc(chatSessionsCanonicalPath, guard.wrap("qa:ask", buildChatSessionsCollectionHandler(logger, guard, chatStore, logStore)))
	mux.HandleFunc(chatSessionsRoutePrefix, guard.wrap("qa:ask", buildChatSessionItemRouter(logger, guard, chatStore, logStore)))
}

func resolveChatLiveCaller(w http.ResponseWriter, r *http.Request, guard businessPermissionGuard, chatStore chatSessionStore) (int, *int64, adminstore.ChatAuditContext, bool) {
	if chatStore == nil {
		WriteJSON(w, http.StatusServiceUnavailable, "会话存储服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return 0, nil, adminstore.ChatAuditContext{}, false
	}
	opID, opAV, _, ok := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
	if !ok || opID == nil || *opID < 1 {
		guard.emitRejectionAudit(r, "qa:ask", "chat_caller_rejected", "chat_session", "rejected", "TOKEN_REVOKED", "missing_or_invalid_caller_attribution", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
		return 0, nil, adminstore.ChatAuditContext{}, false
	}
	if err := chatStore.VerifyPrincipalLiveAuth(r.Context(), *opID, opAV); err != nil {
		if errors.Is(err, adminstore.ErrAuthVersionRevoked) {
			guard.emitRejectionAudit(r, "qa:ask", "chat_caller_rejected", "chat_session", "rejected", "TOKEN_REVOKED", "principal_auth_version_revoked", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
			return 0, nil, adminstore.ChatAuditContext{}, false
		}
		guard.emitRejectionAudit(r, "qa:ask", "chat_caller_rejected", "chat_session", "rejected", "AUTHZ_UNAVAILABLE", "live_auth_verify_error", opID, r.Header.Get("x-auth-user-name"), opAV, nil)
		WriteJSON(w, http.StatusServiceUnavailable, "认证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
		return 0, nil, adminstore.ChatAuditContext{}, false
	}
	check := adminstore.AuthVersionCheck{}
	if opAV != nil && *opAV >= 1 {
		check = adminstore.AuthVersionCheck{HasAuthVersion: true, AuthVersion: *opAV}
	}
	var subjPtr *string
	if subj := strings.TrimSpace(r.Header.Get("x-auth-user-name")); subj != "" {
		subjPtr = &subj
	}
	meta := adminstore.ChatAuditContext{
		TraceID:          optionalStringHeader(r, traceHeader),
		ActorID:          opID,
		Subject:          subjPtr,
		AuthVersion:      opAV,
		AuthVersionCheck: check,
		IPAddress:        optionalString(firstRemoteAddr(r)),
		UserAgent:        optionalString(r.UserAgent()),
	}
	return *opID, opAV, meta, true
}

func authorizeOptionalChatKBScope(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	logStore adminLogStore,
	bodyKB string,
	bodyKBIDs []string,
) (bool, bool) {
	hasBodyKB := strings.TrimSpace(bodyKB) != ""
	hasBodyKBIDs := false
	for _, k := range bodyKBIDs {
		if strings.TrimSpace(k) != "" {
			hasBodyKBIDs = true
			break
		}
	}
	hasHeaderOrQueryKB := strings.TrimSpace(r.Header.Get("X-KB-ID")) != "" || strings.TrimSpace(r.URL.Query().Get("kb_id")) != ""
	if !hasBodyKB && !hasBodyKBIDs && !hasHeaderOrQueryKB {
		return false, true
	}
	target, scopeErr := resolveQARequestScope(r, bodyKB, bodyKBIDs)
	if scopeErr != nil {
		writeQAScopeRejectionAudit(r, logger, logStore, "qa:ask", scopeErr)
		writeScopeError(w, scopeErr)
		return true, false
	}
	effective, authOK := guard.authorizeQAEffectiveKBIDs(w, r, logStore, "qa:ask", target)
	if !authOK {
		return true, false
	}
	if len(effective) != len(target.KBIDs) {
		writeQAAuthzDeniedAudit(r, logger, logStore, "qa:ask", target, false)
		WriteJSON(w, http.StatusForbidden, "请求的知识库包含未授权范围", map[string]string{"error_code": scope.CodeAccessDenied})
		return true, false
	}
	return true, true
}

func decodeChatJSONBody(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	if r.Body == nil {
		WriteJSON(w, http.StatusBadRequest, "请求体不能为空", map[string]string{"error_code": "INVALID_BODY"})
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, chatSessionJSONBodyLimit+1))
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, "读取请求体失败", map[string]string{"error_code": "INVALID_BODY"})
		return false
	}
	if len(raw) > chatSessionJSONBodyLimit {
		WriteJSON(w, http.StatusBadRequest, "请求体过大", map[string]string{"error_code": "INVALID_BODY"})
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
		return false
	}
	return true
}

func writeChatStoreError(w http.ResponseWriter, logger *slog.Logger, err error) bool {
	if err == nil {
		return true
	}
	switch {
	case errors.Is(err, adminstore.ErrAuthVersionRevoked):
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", map[string]string{"error_code": "WRITE_FROZEN"})
	case errors.Is(err, adminstore.ErrOpsWriteFreezeUnavailable):
		WriteJSON(w, http.StatusServiceUnavailable, "写冻结状态不可用", map[string]string{"error_code": "WRITE_FREEZE_UNAVAILABLE"})
	case errors.Is(err, adminstore.ErrChatSessionNotFound):
		WriteJSON(w, http.StatusNotFound, "对话会话不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrChatSessionForbidden):
		WriteJSON(w, http.StatusForbidden, "无权访问其他用户的对话会话", map[string]string{"error_code": "FORBIDDEN"})
	case errors.Is(err, adminstore.ErrGenerationNotFound):
		WriteJSON(w, http.StatusNotFound, "关联的生成任务不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrGenerationForbidden):
		WriteJSON(w, http.StatusForbidden, "无权绑定其他主体的生成任务", map[string]string{"error_code": "FORBIDDEN"})
	case errors.Is(err, adminstore.ErrChatSessionValidation):
		WriteJSON(w, http.StatusBadRequest, err.Error(), map[string]string{"error_code": "INVALID_BODY"})
	default:
		logger.Error("chat session store error", "error", err.Error())
		WriteJSON(w, http.StatusServiceUnavailable, "会话服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
	}
	return false
}

func parseChatSessionSubpath(rawPath string) (sessionUID string, isMessages bool, valid bool) {
	if !strings.HasPrefix(rawPath, chatSessionsRoutePrefix) {
		return "", false, false
	}
	rest := strings.TrimPrefix(rawPath, chatSessionsRoutePrefix)
	if rest == "" || strings.HasPrefix(rest, "/") || strings.HasSuffix(rest, "/") ||
		strings.Contains(rest, "//") || strings.Contains(rest, `\`) {
		return "", false, false
	}
	parts := strings.Split(rest, "/")
	switch len(parts) {
	case 1:
		if strings.TrimSpace(parts[0]) == "" {
			return "", false, false
		}
		return parts[0], false, true
	case 2:
		if strings.TrimSpace(parts[0]) == "" || parts[1] != "messages" {
			return "", false, false
		}
		return parts[0], true, true
	default:
		return "", false, false
	}
}

func parsePositiveQueryInt(r *http.Request, name string, fallback int, minVal int, maxVal int) int {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return fallback
	}
	val, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	if val < minVal {
		return minVal
	}
	if val > maxVal {
		return maxVal
	}
	return val
}

func buildChatSessionsCollectionHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	chatStore chatSessionStore,
	logStore adminLogStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		callerID, _, meta, ok := resolveChatLiveCaller(w, r, guard, chatStore)
		if !ok {
			return
		}
		switch r.Method {
		case http.MethodGet:
			includeArchived := r.URL.Query().Get("include_archived") == "1" || strings.EqualFold(r.URL.Query().Get("include_archived"), "true")
			limit := parsePositiveQueryInt(r, "limit", 50, 1, 200)
			items, err := chatStore.ListChatSessions(r.Context(), callerID, includeArchived, limit)
			if !writeChatStoreError(w, logger, err) {
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
				"items": items,
				"total": len(items),
			})
		case http.MethodPost:
			var payload createChatSessionPayload
			if !decodeChatJSONBody(w, r, &payload) {
				return
			}
			bodyKB := ""
			if payload.KBID != nil {
				bodyKB = *payload.KBID
			}
			if _, scopeOK := authorizeOptionalChatKBScope(w, r, logger, guard, logStore, bodyKB, payload.KBIDs); !scopeOK {
				return
			}
			created, err := chatStore.CreateChatSessionWithAudit(r.Context(), adminstore.CreateChatSessionRequest{
				OwnerUserID: callerID,
				Title:       payload.Title,
				KBID:        payload.KBID,
				KBIDs:       payload.KBIDs,
				ModelUID:    payload.ModelUID,
			}, meta)
			if !writeChatStoreError(w, logger, err) {
				return
			}
			WriteJSON(w, http.StatusCreated, "创建成功", created)
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}

func buildChatSessionItemRouter(
	logger *slog.Logger,
	guard businessPermissionGuard,
	chatStore chatSessionStore,
	logStore adminLogStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		sessionUID, isMessages, valid := parseChatSessionSubpath(r.URL.Path)
		if !valid {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		callerID, _, meta, ok := resolveChatLiveCaller(w, r, guard, chatStore)
		if !ok {
			return
		}

		if isMessages {
			switch r.Method {
			case http.MethodGet:
				limit := parsePositiveQueryInt(r, "limit", 200, 1, 500)
				afterSeq := parsePositiveQueryInt(r, "after_seq", 0, 0, 1_000_000_000)
				items, err := chatStore.ListChatMessages(r.Context(), sessionUID, callerID, limit, afterSeq)
				if !writeChatStoreError(w, logger, err) {
					return
				}
				WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
					"items": items,
					"total": len(items),
				})
			case http.MethodPost:
				var payload appendChatMessagePayload
				if !decodeChatJSONBody(w, r, &payload) {
					return
				}
				msg, sess, err := chatStore.AppendChatMessageWithAudit(r.Context(), sessionUID, callerID, adminstore.AppendChatMessageRequest{
					Role:          payload.Role,
					Content:       payload.Content,
					GenerationID:  payload.GenerationID,
					Citations:     payload.Citations,
					GraphEntities: payload.GraphEntities,
					MentionDocIDs: payload.MentionDocIDs,
				}, meta)
				if !writeChatStoreError(w, logger, err) {
					return
				}
				WriteJSON(w, http.StatusCreated, "消息已保存", map[string]interface{}{
					"message": msg,
					"session": sess,
				})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			}
			return
		}

		switch r.Method {
		case http.MethodGet:
			limit := parsePositiveQueryInt(r, "limit", 200, 1, 500)
			afterSeq := parsePositiveQueryInt(r, "after_seq", 0, 0, 1_000_000_000)
			sess, msgs, err := chatStore.GetChatSession(r.Context(), sessionUID, callerID, limit, afterSeq)
			if !writeChatStoreError(w, logger, err) {
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
				"session":  sess,
				"messages": msgs,
			})
		case http.MethodPatch:
			var payload updateChatSessionPayload
			if !decodeChatJSONBody(w, r, &payload) {
				return
			}
			if !payload.ClearKBID {
				bodyKB := ""
				if payload.KBID != nil {
					bodyKB = *payload.KBID
				}
				var bodyKBIDs []string
				if payload.KBIDs != nil {
					bodyKBIDs = *payload.KBIDs
				}
				if strings.TrimSpace(bodyKB) != "" || len(bodyKBIDs) > 0 {
					if _, scopeOK := authorizeOptionalChatKBScope(w, r, logger, guard, logStore, bodyKB, bodyKBIDs); !scopeOK {
						return
					}
				}
			}
			updated, err := chatStore.UpdateChatSessionWithAudit(r.Context(), sessionUID, callerID, adminstore.UpdateChatSessionRequest{
				Title:      payload.Title,
				KBID:       payload.KBID,
				ClearKBID:  payload.ClearKBID,
				KBIDs:      payload.KBIDs,
				ModelUID:   payload.ModelUID,
				ClearModel: payload.ClearModel,
				Pinned:     payload.Pinned,
				Archived:   payload.Archived,
			}, meta)
			if !writeChatStoreError(w, logger, err) {
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", updated)
		case http.MethodDelete:
			err := chatStore.DeleteChatSessionWithAudit(r.Context(), sessionUID, callerID, meta)
			if !writeChatStoreError(w, logger, err) {
				return
			}
			WriteJSON(w, http.StatusOK, "删除成功", map[string]interface{}{
				"session_uid": sessionUID,
				"deleted":     true,
			})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}
