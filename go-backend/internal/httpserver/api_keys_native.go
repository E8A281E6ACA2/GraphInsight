package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
)

type adminAPIKeysAndEmbedStore interface {
	CreateScopedAPIKey(ctx context.Context, input adminstore.CreateScopedAPIKeyInput) (adminstore.ScopedAPIKeyRecord, string, error)
	ListScopedAPIKeys(ctx context.Context) ([]adminstore.ScopedAPIKeyRecord, error)
	GetScopedAPIKey(ctx context.Context, keyUID string) (adminstore.ScopedAPIKeyRecord, error)
	RevokeScopedAPIKey(ctx context.Context, keyUID string, actorID *int) (adminstore.ScopedAPIKeyRecord, error)
	AuthenticateAPIKeyByUID(ctx context.Context, keyUID string) (adminstore.AuthenticatedAPIKey, error)
	RecordAPIKeyUsage(ctx context.Context, keyUID string) error
	CreateEmbedWidgetConfig(ctx context.Context, input adminstore.EmbedWidgetCreateInput) (adminstore.EmbedWidgetConfigRecord, error)
	ListEmbedWidgetConfigs(ctx context.Context) ([]adminstore.EmbedWidgetConfigRecord, error)
	GetEmbedWidgetConfig(ctx context.Context, widgetUID string) (adminstore.EmbedWidgetConfigRecord, error)
	UpdateEmbedWidgetConfig(ctx context.Context, widgetUID string, input adminstore.EmbedWidgetUpdateInput) (adminstore.EmbedWidgetConfigRecord, error)
	SoftDeleteEmbedWidgetConfig(ctx context.Context, widgetUID string, actorID *int) error
}

var _ adminAPIKeysAndEmbedStore = (*adminstore.Client)(nil)

func asAPIKeysAndEmbedStore(store interface{}) adminAPIKeysAndEmbedStore {
	typed, _ := store.(adminAPIKeysAndEmbedStore)
	return typed
}

var allowedPlaygroundPaths = map[string]struct{}{
	"/api/health":                     {},
	"/api/docqa":                      {},
	"/api/v1/docqa/generations":       {},
	"/api/workspace/knowledge-bases":  {},
	"/api/graph/search":               {},
	"/api/v1/graph/subgraph":          {},
	"/api/v1/graph/expand":            {},
	"/api/v1/retrieval/evidence-pack": {},
}

func canonicalPlaygroundPath(rawPath string) (string, string, bool) {
	trimmed := strings.TrimSpace(rawPath)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.Contains(trimmed, "..") || strings.Contains(trimmed, "\\") {
		return "", "", false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil {
		return "", "", false
	}
	cleanPath := strings.TrimRight(parsed.Path, "/")
	if cleanPath == "" {
		cleanPath = "/"
	}
	if _, ok := allowedPlaygroundPaths[cleanPath]; !ok {
		return "", "", false
	}
	return cleanPath, parsed.RawQuery, true
}

func newRedactorWithSecrets(rawStore interface{}, secrets ...string) *adminstore.AuditRedactor {
	if client, ok := rawStore.(*adminstore.Client); ok && client != nil {
		return client.NewRequestRedactor(secrets...)
	}
	return (&adminstore.Client{}).NewRequestRedactor(secrets...)
}

func emitDeveloperPortalAudit(
	ctx context.Context,
	r *http.Request,
	rawStore interface{},
	actor modelAuthContext,
	action string,
	resource string,
	resourceID string,
	status string,
	errMsg *string,
	details map[string]interface{},
	secrets ...string,
) {
	redactor := newRedactorWithSecrets(rawStore, secrets...)
	scrubbedDetails := redactor.RedactDetails(details)
	var scrubbedErr *string
	if errMsg != nil {
		s := redactor.RedactText(*errMsg, false)
		scrubbedErr = &s
	}
	var resPtr *string
	if strings.TrimSpace(resourceID) != "" {
		v := strings.TrimSpace(resourceID)
		resPtr = &v
	}
	if writer, ok := rawStore.(businessAuditWriter); ok && writer != nil {
		var opID *int
		if actor.UserID > 0 {
			id := int(actor.UserID)
			opID = &id
		}
		_ = writer.RecordBusinessAudit(ctx, adminstore.BusinessAuditRequest{
			OperatorID:   opID,
			TraceID:      optionalStringHeader(r, traceHeader),
			Action:       action,
			Resource:     resource,
			ResourceID:   resPtr,
			Details:      scrubbedDetails,
			IPAddress:    optionalString(firstRemoteAddr(r)),
			UserAgent:    optionalString(r.UserAgent()),
			Status:       status,
			ErrorMessage: scrubbedErr,
		})
	}
}

func writeAPIKeyStoreError(w http.ResponseWriter, err error) {
	var valErr *adminstore.APIKeyValidationError
	switch {
	case errors.As(err, &valErr):
		WriteJSON(w, http.StatusBadRequest, valErr.Message, map[string]string{"error_code": valErr.Code})
	case errors.Is(err, adminstore.ErrAPIKeyNotFound):
		WriteJSON(w, http.StatusNotFound, "API Key 不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrAPIKeyConflict):
		WriteJSON(w, http.StatusConflict, "同名有效的 API Key 已存在", map[string]string{"error_code": "API_KEY_CONFLICT"})
	case errors.Is(err, adminstore.ErrEmbedWidgetNotFound):
		WriteJSON(w, http.StatusNotFound, "嵌入组件不存在", map[string]string{"error_code": "NOT_FOUND"})
	case errors.Is(err, adminstore.ErrEmbedWidgetConflict):
		WriteJSON(w, http.StatusConflict, "同 Slug 的有效嵌入组件已存在", map[string]string{"error_code": "EMBED_WIDGET_CONFLICT"})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", map[string]string{"error_code": "WRITE_FROZEN"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

type createAPIKeyPayload struct {
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	KBIDs        []string `json:"kb_ids"`
	AgentUID     *string  `json:"agent_uid"`
	Permissions  []string `json:"permissions"`
	RateLimitRPM int      `json:"rate_limit_rpm"`
	ExpiresAt    *string  `json:"expires_at"`
}

type playgroundPayload struct {
	Method string                 `json:"method"`
	Path   string                 `json:"path"`
	APIKey string                 `json:"api_key"`
	KBID   string                 `json:"kb_id"`
	Body   map[string]interface{} `json:"body"`
}

type createEmbedWidgetPayload struct {
	Name           string   `json:"name"`
	Slug           string   `json:"slug"`
	APIKeyUID      string   `json:"api_key_uid"`
	KBID           string   `json:"kb_id"`
	AgentUID       *string  `json:"agent_uid"`
	Title          string   `json:"title"`
	WelcomeMessage string   `json:"welcome_message"`
	ThemeMode      string   `json:"theme_mode"`
	PrimaryColor   string   `json:"primary_color"`
	AllowedOrigins []string `json:"allowed_origins"`
	IsEnabled      *bool    `json:"is_enabled"`
}

type updateEmbedWidgetPayload struct {
	Name           *string   `json:"name"`
	Slug           *string   `json:"slug"`
	APIKeyUID      *string   `json:"api_key_uid"`
	KBID           *string   `json:"kb_id"`
	AgentUID       *string   `json:"agent_uid"`
	ClearAgentUID  bool      `json:"clear_agent_uid"`
	Title          *string   `json:"title"`
	WelcomeMessage *string   `json:"welcome_message"`
	ThemeMode      *string   `json:"theme_mode"`
	PrimaryColor   *string   `json:"primary_color"`
	AllowedOrigins *[]string `json:"allowed_origins"`
	IsEnabled      *bool     `json:"is_enabled"`
}

func buildAdminAPIKeysHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	keyStore adminAPIKeysAndEmbedStore,
	rawStore interface{},
	dispatchMux http.Handler,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimRight(r.URL.Path, "/")
		if path == "/api/v1/admin/api-keys/playground" {
			handleAdminPlayground(w, r, cfg, logger, authzStore, modelStore, rawStore, dispatchMux)
			return
		}
		if keyStore == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "API Key 存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		if path == "/api/v1/admin/api-keys" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "api_key_read_rejected", ""); !ok {
					return
				}
				items, err := keyStore.ListScopedAPIKeys(r.Context())
				if err != nil {
					writeAPIKeyStoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取 API Key 列表成功", map[string]interface{}{"items": items})
				return
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "api_key_write_rejected", "")
				if !ok {
					return
				}
				var payload createAPIKeyPayload
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				var expiresAt *time.Time
				if payload.ExpiresAt != nil && strings.TrimSpace(*payload.ExpiresAt) != "" {
					parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*payload.ExpiresAt))
					if err != nil {
						WriteJSON(w, http.StatusBadRequest, "expires_at 必须为 RFC3339 时间格式", map[string]string{"error_code": "INVALID_API_KEY_CONFIG"})
						return
					}
					expiresAt = &parsed
				}
				actorID := int(actor.UserID)
				rec, plaintextOnce, err := keyStore.CreateScopedAPIKey(r.Context(), adminstore.CreateScopedAPIKeyInput{
					Name:         payload.Name,
					Description:  payload.Description,
					OwnerUserID:  actorID,
					OwnerSubject: actor.Claims.Subject,
					AuthVersion:  actor.Check.AuthVersion,
					KBIDs:        payload.KBIDs,
					AgentUID:     payload.AgentUID,
					Permissions:  payload.Permissions,
					RateLimitRPM: payload.RateLimitRPM,
					ExpiresAt:    expiresAt,
					CreatedBy:    &actorID,
				})
				if err != nil {
					writeAPIKeyStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(
					r.Context(), r, rawStore, actor,
					"api_key_created", "api_key", rec.KeyUID, "success", nil,
					map[string]interface{}{
						"key_uid":        rec.KeyUID,
						"key_prefix":     rec.KeyPrefix,
						"kb_ids":         rec.KBIDs,
						"permissions":    rec.Permissions,
						"rate_limit_rpm": rec.RateLimitRPM,
					},
					plaintextOnce,
				)
				WriteJSON(w, http.StatusCreated, "创建 API Key 成功，请立即复制密钥", map[string]interface{}{
					"api_key":       rec,
					"plaintext_key": plaintextOnce,
				})
				return
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
		}

		rest := strings.TrimPrefix(path, "/api/v1/admin/api-keys/")
		isRevokeSub := strings.HasSuffix(rest, "/revoke")
		keyUID := strings.TrimSuffix(rest, "/revoke")
		if keyUID == "" || strings.Contains(keyUID, "/") {
			WriteJSON(w, http.StatusNotFound, "Not found", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if (isRevokeSub && r.Method == http.MethodPost) || (!isRevokeSub && r.Method == http.MethodDelete) {
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "api_key_revoke_rejected", keyUID)
			if !ok {
				return
			}
			actorID := int(actor.UserID)
			rec, err := keyStore.RevokeScopedAPIKey(r.Context(), keyUID, &actorID)
			if err != nil {
				writeAPIKeyStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"api_key_revoked", "api_key", rec.KeyUID, "success", nil,
				map[string]interface{}{"key_uid": rec.KeyUID, "key_prefix": rec.KeyPrefix},
			)
			WriteJSON(w, http.StatusOK, "API Key 已吊销", map[string]interface{}{"api_key": rec})
			return
		}
		if !isRevokeSub && r.Method == http.MethodGet {
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "api_key_read_rejected", keyUID); !ok {
				return
			}
			rec, err := keyStore.GetScopedAPIKey(r.Context(), keyUID)
			if err != nil {
				writeAPIKeyStoreError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "获取 API Key 详情成功", map[string]interface{}{"api_key": rec})
			return
		}
		WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
	})
}

func handleAdminPlayground(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	rawStore interface{},
	dispatchMux http.Handler,
) {
	if r.Method != http.MethodPost {
		WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		return
	}
	actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "api_playground_rejected", "")
	if !ok {
		return
	}
	var payload playgroundPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
		return
	}
	canonicalPath, rawQuery, allowed := canonicalPlaygroundPath(payload.Path)
	if !allowed {
		errMsg := "playground_path_not_allowed"
		emitDeveloperPortalAudit(
			r.Context(), r, rawStore, actor,
			"api_playground_rejected", "api_playground", "", "rejected", &errMsg,
			map[string]interface{}{"path": payload.Path, "api_key": payload.APIKey},
			payload.APIKey,
		)
		WriteJSON(w, http.StatusBadRequest, "调试路径不在安全允许清单内", map[string]string{"error_code": "INVALID_PLAYGROUND_PATH"})
		return
	}
	method := strings.ToUpper(strings.TrimSpace(payload.Method))
	if method == "" {
		if canonicalPath == "/api/docqa" || canonicalPath == "/api/v1/docqa/generations" {
			method = http.MethodPost
		} else {
			method = http.MethodGet
		}
	}
	if method != http.MethodGet && method != http.MethodPost {
		WriteJSON(w, http.StatusBadRequest, "仅支持 GET 或 POST 方法", map[string]string{"error_code": "INVALID_METHOD"})
		return
	}
	if dispatchMux == nil {
		WriteJSON(w, http.StatusServiceUnavailable, "内部路由分发器不可用", map[string]string{"error_code": "PLAYGROUND_UNAVAILABLE"})
		return
	}

	var reqBodyBytes []byte
	if method == http.MethodPost {
		bodyMap := payload.Body
		if bodyMap == nil {
			bodyMap = map[string]interface{}{}
		}
		var err error
		reqBodyBytes, err = json.Marshal(bodyMap)
		if err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体编码失败", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
	}

	executeDispatch := func(targetPath string) (*httptest.ResponseRecorder, int64) {
		targetURL := targetPath
		if rawQuery != "" {
			targetURL += "?" + rawQuery
		}
		var reader io.Reader
		if len(reqBodyBytes) > 0 {
			reader = bytes.NewReader(reqBodyBytes)
		}
		innerReq := httptest.NewRequest(method, targetURL, reader)
		innerReq = innerReq.WithContext(r.Context())
		if len(reqBodyBytes) > 0 {
			innerReq.Header.Set("Content-Type", "application/json")
		}
		if strings.TrimSpace(payload.APIKey) != "" {
			innerReq.Header.Set("X-API-Key", strings.TrimSpace(payload.APIKey))
		}
		if strings.TrimSpace(payload.KBID) != "" {
			innerReq.Header.Set("X-KB-ID", strings.TrimSpace(payload.KBID))
		}
		innerReq.Header.Set("X-Playground-Request", "true")
		rec := httptest.NewRecorder()
		started := time.Now()
		dispatchMux.ServeHTTP(rec, innerReq)
		latencyMs := time.Since(started).Milliseconds()
		return rec, latencyMs
	}

	rec, latencyMs := executeDispatch(canonicalPath)
	if rec.Code == http.StatusNotFound && canonicalPath == "/api/health" {
		rec, latencyMs = executeDispatch("/health")
	}

	respHeaders := make(map[string]string)
	for _, k := range []string{"Content-Type", "X-Read-Snapshot-ID", "Retry-After", "X-Route-Owner"} {
		if v := strings.TrimSpace(rec.Header().Get(k)); v != "" {
			respHeaders[k] = v
		}
	}

	rawResp := strings.TrimSpace(rec.Body.String())
	redactor := newRedactorWithSecrets(rawStore, payload.APIKey)
	var parsedBody interface{}
	if rawResp == "" {
		parsedBody = map[string]interface{}{}
	} else if err := json.Unmarshal(rec.Body.Bytes(), &parsedBody); err != nil {
		parsedBody = redactor.RedactText(rawResp, false)
	} else {
		parsedBody = redactor.RedactValue(parsedBody, "")
	}

	emitDeveloperPortalAudit(
		r.Context(), r, rawStore, actor,
		"api_playground_executed", "api_playground", canonicalPath, "success", nil,
		map[string]interface{}{
			"method":      method,
			"path":        canonicalPath,
			"status_code": rec.Code,
			"latency_ms":  latencyMs,
			"kb_id":       strings.TrimSpace(payload.KBID),
			"api_key":     payload.APIKey,
		},
		payload.APIKey,
	)

	WriteJSON(w, http.StatusOK, "调试执行完成", map[string]interface{}{
		"status_code": rec.Code,
		"latency_ms":  latencyMs,
		"headers":     respHeaders,
		"body":        parsedBody,
	})
}

func buildAdminEmbedWidgetsHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminAPIKeysAndEmbedStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "嵌入组件存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		path := strings.TrimRight(r.URL.Path, "/")
		if path == "/api/v1/admin/embed/widgets" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "embed_widget_read_rejected", ""); !ok {
					return
				}
				items, err := store.ListEmbedWidgetConfigs(r.Context())
				if err != nil {
					writeAPIKeyStoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取嵌入组件列表成功", map[string]interface{}{"items": items})
				return
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "embed_widget_write_rejected", "")
				if !ok {
					return
				}
				var payload createEmbedWidgetPayload
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				normOrigins, err := NormalizeOriginList(payload.AllowedOrigins)
				if err != nil {
					WriteJSON(w, http.StatusBadRequest, "允许的来源 Origin 格式不合法", map[string]string{"error_code": "INVALID_ORIGIN"})
					return
				}
				keyRec, err := store.GetScopedAPIKey(r.Context(), payload.APIKeyUID)
				if err != nil {
					if errors.Is(err, adminstore.ErrAPIKeyNotFound) {
						WriteJSON(w, http.StatusBadRequest, "绑定的 API Key 不存在", map[string]string{"error_code": "INVALID_WIDGET_CONFIG"})
						return
					}
					writeAPIKeyStoreError(w, err)
					return
				}
				if keyRec.RevokedAt != nil {
					WriteJSON(w, http.StatusBadRequest, "绑定的 API Key 已被吊销", map[string]string{"error_code": "API_KEY_REVOKED"})
					return
				}
				actorID := int(actor.UserID)
				rec, err := store.CreateEmbedWidgetConfig(r.Context(), adminstore.EmbedWidgetCreateInput{
					Name:           payload.Name,
					Slug:           payload.Slug,
					APIKeyUID:      keyRec.KeyUID,
					KBID:           payload.KBID,
					AgentUID:       payload.AgentUID,
					Title:          payload.Title,
					WelcomeMessage: payload.WelcomeMessage,
					ThemeMode:      payload.ThemeMode,
					PrimaryColor:   payload.PrimaryColor,
					AllowedOrigins: normOrigins,
					IsEnabled:      payload.IsEnabled,
					CreatedBy:      &actorID,
				})
				if err != nil {
					writeAPIKeyStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(
					r.Context(), r, rawStore, actor,
					"embed_widget_created", "embed_widget", rec.WidgetUID, "success", nil,
					map[string]interface{}{
						"widget_uid":      rec.WidgetUID,
						"slug":            rec.Slug,
						"kb_id":           rec.KBID,
						"allowed_origins": rec.AllowedOrigins,
					},
				)
				WriteJSON(w, http.StatusCreated, "创建嵌入组件成功", map[string]interface{}{"widget": rec})
				return
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
		}

		widgetUID := strings.TrimPrefix(path, "/api/v1/admin/embed/widgets/")
		if widgetUID == "" || strings.Contains(widgetUID, "/") {
			WriteJSON(w, http.StatusNotFound, "Not found", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "embed_widget_read_rejected", widgetUID); !ok {
				return
			}
			rec, err := store.GetEmbedWidgetConfig(r.Context(), widgetUID)
			if err != nil {
				writeAPIKeyStoreError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "获取嵌入组件成功", map[string]interface{}{"widget": rec})
			return
		case http.MethodPut:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "embed_widget_write_rejected", widgetUID)
			if !ok {
				return
			}
			var payload updateEmbedWidgetPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			var origins []string
			hasOrigins := false
			if payload.AllowedOrigins != nil {
				hasOrigins = true
				norm, err := NormalizeOriginList(*payload.AllowedOrigins)
				if err != nil {
					WriteJSON(w, http.StatusBadRequest, "允许的来源 Origin 格式不合法", map[string]string{"error_code": "INVALID_ORIGIN"})
					return
				}
				origins = norm
			}
			if payload.APIKeyUID != nil {
				keyRec, err := store.GetScopedAPIKey(r.Context(), *payload.APIKeyUID)
				if err != nil {
					if errors.Is(err, adminstore.ErrAPIKeyNotFound) {
						WriteJSON(w, http.StatusBadRequest, "绑定的 API Key 不存在", map[string]string{"error_code": "INVALID_WIDGET_CONFIG"})
						return
					}
					writeAPIKeyStoreError(w, err)
					return
				}
				if keyRec.RevokedAt != nil {
					WriteJSON(w, http.StatusBadRequest, "绑定的 API Key 已被吊销", map[string]string{"error_code": "API_KEY_REVOKED"})
					return
				}
			}
			actorID := int(actor.UserID)
			rec, err := store.UpdateEmbedWidgetConfig(r.Context(), widgetUID, adminstore.EmbedWidgetUpdateInput{
				Name:              payload.Name,
				Slug:              payload.Slug,
				APIKeyUID:         payload.APIKeyUID,
				KBID:              payload.KBID,
				AgentUID:          payload.AgentUID,
				ClearAgentUID:     payload.ClearAgentUID,
				Title:             payload.Title,
				WelcomeMessage:    payload.WelcomeMessage,
				ThemeMode:         payload.ThemeMode,
				PrimaryColor:      payload.PrimaryColor,
				AllowedOrigins:    origins,
				HasAllowedOrigins: hasOrigins,
				IsEnabled:         payload.IsEnabled,
				UpdatedBy:         &actorID,
			})
			if err != nil {
				writeAPIKeyStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"embed_widget_updated", "embed_widget", rec.WidgetUID, "success", nil,
				map[string]interface{}{"widget_uid": rec.WidgetUID, "allowed_origins": rec.AllowedOrigins, "is_enabled": rec.IsEnabled},
			)
			WriteJSON(w, http.StatusOK, "更新嵌入组件成功", map[string]interface{}{"widget": rec})
			return
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "embed_widget_write_rejected", widgetUID)
			if !ok {
				return
			}
			actorID := int(actor.UserID)
			if err := store.SoftDeleteEmbedWidgetConfig(r.Context(), widgetUID, &actorID); err != nil {
				writeAPIKeyStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(
				r.Context(), r, rawStore, actor,
				"embed_widget_deleted", "embed_widget", widgetUID, "success", nil,
				map[string]interface{}{"widget_uid": widgetUID},
			)
			WriteJSON(w, http.StatusOK, "删除嵌入组件成功", map[string]interface{}{"widget_uid": widgetUID})
			return
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
	})
}

type embedChatPayload struct {
	Question            string                   `json:"question"`
	ConversationHistory []publicConversationTurn `json:"conversation_history,omitempty"`
}

func publicEmbedWidgetConfigDTO(widget adminstore.EmbedWidgetConfigRecord) map[string]interface{} {
	return map[string]interface{}{
		"widget_uid":      widget.WidgetUID,
		"title":           widget.Title,
		"welcome_message": widget.WelcomeMessage,
		"theme_mode":      widget.ThemeMode,
		"primary_color":   widget.PrimaryColor,
		"is_enabled":      widget.IsEnabled,
	}
}

func applyPublicEmbedCORS(w http.ResponseWriter, origin string) {
	if w == nil || strings.TrimSpace(origin) == "" {
		return
	}
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Add("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Trace-ID")
}

func buildPublicEmbedAPIHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	store adminAPIKeysAndEmbedStore,
	client *orchestrator.Client,
	clientErr error,
	configStore adminConfigStore,
	safeRetry bool,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimRight(r.URL.Path, "/")
		rest := strings.TrimPrefix(path, "/api/v1/embed/widgets/")
		parts := strings.Split(rest, "/")
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusNotFound, "嵌入组件不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		widgetUID := parts[0]
		action := parts[1]
		if store == nil {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusServiceUnavailable, "嵌入服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		widget, err := store.GetEmbedWidgetConfig(r.Context(), widgetUID)
		if err != nil {
			ApplyEmbedSecurityHeaders(w, nil)
			if errors.Is(err, adminstore.ErrEmbedWidgetNotFound) {
				WriteJSON(w, http.StatusNotFound, "嵌入组件不存在", map[string]string{"error_code": "NOT_FOUND"})
				return
			}
			WriteJSON(w, http.StatusServiceUnavailable, "嵌入服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		ApplyEmbedSecurityHeaders(w, widget.AllowedOrigins)
		if !widget.IsEnabled {
			WriteJSON(w, http.StatusForbidden, "嵌入组件已停用", map[string]string{"error_code": "WIDGET_DISABLED"})
			return
		}

		matchedOrigin, originOK := MatchRequestOrigin(r, widget.AllowedOrigins)
		if !originOK {
			WriteJSON(w, http.StatusForbidden, "请求来源未在白名单中授权", map[string]string{"error_code": "EMBED_ORIGIN_DENIED"})
			return
		}
		applyPublicEmbedCORS(w, matchedOrigin)

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		switch action {
		case "config":
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			WriteJSON(w, http.StatusOK, "获取组件配置成功", publicEmbedWidgetConfigDTO(widget))
			return

		case "chat":
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			authKey, err := store.AuthenticateAPIKeyByUID(r.Context(), widget.APIKeyUID)
			if err != nil {
				switch {
				case errors.Is(err, adminstore.ErrAPIKeyRevoked):
					WriteJSON(w, http.StatusUnauthorized, "关联 API Key 已被吊销", map[string]string{"error_code": "API_KEY_REVOKED"})
				case errors.Is(err, adminstore.ErrAPIKeyExpired):
					WriteJSON(w, http.StatusUnauthorized, "关联 API Key 已过期", map[string]string{"error_code": "API_KEY_EXPIRED"})
				case errors.Is(err, authz.ErrTokenRevoked):
					WriteJSON(w, http.StatusUnauthorized, "关联账号凭证已失效", map[string]string{"error_code": "TOKEN_REVOKED"})
				default:
					WriteJSON(w, http.StatusUnauthorized, "关联 API Key 无效", map[string]string{"error_code": "INVALID_API_KEY"})
				}
				return
			}
			if !guard.rateLimiter().Allow(authKey.KeyUID, authKey.RateLimitRPM, time.Now().UTC()) {
				w.Header().Set("Retry-After", "60")
				WriteJSON(w, http.StatusTooManyRequests, "请求频率超出限制", map[string]string{"error_code": "RATE_LIMITED"})
				return
			}
			if !apiKeyHasPermission(authKey.Permissions, "qa:ask") {
				WriteJSON(w, http.StatusForbidden, "关联 API Key 缺少 qa:ask 权限", map[string]string{"error_code": "API_KEY_PERMISSION_DENIED"})
				return
			}
			kbAuthorized := false
			for _, id := range authKey.KBIDs {
				if strings.TrimSpace(id) == widget.KBID {
					kbAuthorized = true
					break
				}
			}
			if !kbAuthorized {
				WriteJSON(w, http.StatusForbidden, "关联 API Key 无权访问组件绑定的知识库", map[string]string{"error_code": "API_KEY_SCOPE_DENIED"})
				return
			}
			if vStore, ok := guard.adminStore.(adminPermissionAuthVersionStore); ok && vStore != nil {
				check := adminstore.AuthVersionCheck{
					Enforce:        true,
					HasUID:         authKey.OwnerUserID > 0,
					UID:            int64(authKey.OwnerUserID),
					HasAuthVersion: true,
					AuthVersion:    authKey.AuthVersion,
				}
				res, pErr := vStore.CheckPermissionWithAuthVersion(r.Context(), authKey.OwnerSubject, "qa:ask", map[string]string{"x-kb-id": widget.KBID}, check)
				if pErr != nil {
					if errors.Is(pErr, authz.ErrTokenRevoked) {
						WriteJSON(w, http.StatusUnauthorized, "关联账号凭证已失效", map[string]string{"error_code": "TOKEN_REVOKED"})
						return
					}
					WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
					return
				}
				if !res.Allowed {
					WriteJSON(w, http.StatusForbidden, "关联账号缺少问答权限", map[string]string{"error_code": "PERMISSION_DENIED"})
					return
				}
				*r = *r.WithContext(withAuthVersionCheckContext(r.Context(), check))
				guard.propagateAuthzResult(r, "qa:ask", res)
			}

			principal := APIKeyPrincipal{
				KeyUID:       authKey.KeyUID,
				Name:         authKey.Name,
				OwnerUserID:  authKey.OwnerUserID,
				OwnerSubject: authKey.OwnerSubject,
				OwnerEmail:   authKey.OwnerEmail,
				AuthVersion:  authKey.AuthVersion,
				KBIDs:        []string{widget.KBID},
				AgentUID:     authKey.AgentUID,
				Permissions:  authKey.Permissions,
				RateLimitRPM: authKey.RateLimitRPM,
			}
			*r = *r.WithContext(withAPIKeyPrincipalContext(r.Context(), principal))

			snap, snapStore, snapOK := openAPIKeyReadSnapshotIfConfigured(w, r, logger, guard, widget.KBID)
			if !snapOK {
				return
			}
			if snapStore != nil {
				defer closeGraphRouteReadSnapshot(logger, snapStore, snap)
			}

			var chatReq embedChatPayload
			if err := json.NewDecoder(r.Body).Decode(&chatReq); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求体 JSON 无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			question := strings.TrimSpace(chatReq.Question)
			if question == "" {
				WriteJSON(w, http.StatusBadRequest, "问题不能为空", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			if client == nil {
				if logger != nil {
					logger.Error("orchestrator unavailable for embed chat", "widget_uid", widget.WidgetUID, "init_error", clientErr)
				}
				WriteJSON(w, http.StatusServiceUnavailable, "上游问答服务不可用", map[string]interface{}{
					"error_code": "UPSTREAM_UNAVAILABLE",
					"upstream":   "python-backend",
				})
				return
			}

			profile := resolveScenarioReasoningProfile(r.Context(), configStore, "docqa", "balanced")
			forwardBodyMap := map[string]interface{}{
				"question":          question,
				"kb_id":             widget.KBID,
				"kb_ids":            []string{widget.KBID},
				"reasoning_profile": profile,
			}
			if len(chatReq.ConversationHistory) > 0 {
				forwardBodyMap["conversation_history"] = chatReq.ConversationHistory
			}
			if widget.AgentUID != nil && strings.TrimSpace(*widget.AgentUID) != "" {
				forwardBodyMap["agent_uid"] = strings.TrimSpace(*widget.AgentUID)
			}
			forwardBody, _ := json.Marshal(forwardBodyMap)

			headers := map[string]string{
				"X-KB-ID": widget.KBID,
			}
			if strings.TrimSpace(snap.SnapshotID) != "" {
				headers["X-Read-Snapshot-ID"] = snap.SnapshotID
			}
			if !attachSignedUserDelegationHeader(w, r, guard.cfg, headers, "qa:ask", "/api/internal/docqa", http.MethodPost, "", "", []string{widget.KBID}) {
				return
			}

			_, _ = forwardOrchestratorJSONWithQuery(w, r, logger, client, "/api/internal/docqa", "", forwardBody, headers, safeRetry)

			go func(uid string) {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = store.RecordAPIKeyUsage(ctx, uid)
			}(authKey.KeyUID)
			return

		default:
			WriteJSON(w, http.StatusNotFound, "Not found", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
	})
}

func buildPublicEmbedShellHandler(store adminAPIKeysAndEmbedStore) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		widgetUID := strings.Trim(strings.TrimPrefix(r.URL.Path, "/embed"), "/")
		if widgetUID == "" || strings.Contains(widgetUID, "/") || store == nil {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusNotFound, "嵌入组件不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		widget, err := store.GetEmbedWidgetConfig(r.Context(), widgetUID)
		if err != nil {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusNotFound, "嵌入组件不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		ApplyEmbedSecurityHeaders(w, widget.AllowedOrigins)
		if !widget.IsEnabled {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusForbidden, "嵌入组件已停用", map[string]string{"error_code": "WIDGET_DISABLED"})
			return
		}
		cleanAllowed, _ := NormalizeOriginList(widget.AllowedOrigins)
		if len(cleanAllowed) == 0 {
			ApplyEmbedSecurityHeaders(w, nil)
			WriteJSON(w, http.StatusForbidden, "嵌入组件未配置允许的来源", map[string]string{"error_code": "EMBED_ORIGIN_DENIED"})
			return
		}
		if _, present, _ := extractNormalizedRequestOrigin(r); present {
			if _, ok := MatchRequestOrigin(r, widget.AllowedOrigins); !ok {
				WriteJSON(w, http.StatusForbidden, "请求来源未在白名单中授权", map[string]string{"error_code": "EMBED_ORIGIN_DENIED"})
				return
			}
		}

		safeUID := html.EscapeString(widget.WidgetUID)
		safeTitle := html.EscapeString(widget.Title)
		safeWelcome := html.EscapeString(widget.WelcomeMessage)
		safeTheme := html.EscapeString(widget.ThemeMode)
		safeColor := html.EscapeString(widget.PrimaryColor)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_, _ = io.WriteString(w, "<!doctype html><html lang=\"zh-CN\"><head><meta charset=\"utf-8\" />"+
			"<meta name=\"viewport\" content=\"width=device-width,initial-scale=1\" />"+
			"<title>"+safeTitle+"</title>"+
			"<style>body{margin:0;font-family:system-ui,-apple-system,sans-serif;background:#f8fafc;color:#0f172a;}"+
			".gi-embed-shell{display:flex;flex-direction:column;height:100vh;border-top:4px solid "+safeColor+";}"+
			".gi-embed-hdr{padding:12px 16px;font-weight:600;border-bottom:1px solid #e2e8f0;background:#ffffff;}"+
			".gi-embed-body{flex:1;padding:16px;overflow:auto;}</style></head>"+
			"<body data-widget-uid=\""+safeUID+"\" data-theme=\""+safeTheme+"\">"+
			"<div class=\"gi-embed-shell\"><div class=\"gi-embed-hdr\">"+safeTitle+"</div>"+
			"<div class=\"gi-embed-body\" id=\"gi-embed-root\"><p>"+safeWelcome+"</p></div></div></body></html>")
	})
}
