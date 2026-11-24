package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	webSearchCanonicalPath = "/api/v1/admin/web-search/providers"
	webSearchRoutePrefix   = "/api/v1/admin/web-search/providers/"
)

type webSearchConfigStore interface {
	ListWebSearchProviders(ctx context.Context) ([]adminstore.WebSearchProviderItem, error)
	GetWebSearchProvider(ctx context.Context, providerUID string) (adminstore.WebSearchProviderItem, error)
	GetWebSearchProbeTarget(ctx context.Context, providerUID string) (adminstore.WebSearchProbeTarget, error)
	CreateWebSearchProviderWithAudit(ctx context.Context, req adminstore.WebSearchCreateRequest, meta adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error)
	UpdateWebSearchProviderWithAudit(ctx context.Context, providerUID string, req adminstore.WebSearchUpdateRequest, meta adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error)
	DeleteWebSearchProviderWithAudit(ctx context.Context, providerUID string, meta adminstore.ModelAuditContext) error
	RecordWebSearchTestWithAudit(ctx context.Context, providerUID string, update adminstore.WebSearchTestResultUpdate, meta adminstore.ModelAuditContext) (adminstore.WebSearchProviderItem, error)
}

func asWebSearchConfigStore(store interface{}) webSearchConfigStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(webSearchConfigStore)
	return typed
}

func writeWebSearchStoreMutationError(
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
	var valErr *adminstore.WebSearchValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, action, resourceID, valErr.Code, "validation_error", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusBadRequest, valErr.Message, valErr.Code, false)
	case errors.Is(err, adminstore.ErrWebSearchNotFound):
		writeModelErrorJSON(w, http.StatusNotFound, "网络搜索服务配置不存在", "WEB_SEARCH_NOT_FOUND", false)
	case errors.Is(err, adminstore.ErrWebSearchConflict):
		writeModelErrorJSON(w, http.StatusConflict, "网络搜索服务标识或默认配置冲突", "WEB_SEARCH_CONFLICT", false)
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
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索凭据加密服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
	default:
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
	}
}

func executeWebSearchProbePhase2(
	ctx context.Context,
	client *http.Client,
	parsedBase *url.URL,
	target adminstore.WebSearchProbeTarget,
	redactor *adminstore.AuditRedactor,
) adminstore.WebSearchTestResultUpdate {
	if client == nil {
		client = newSSRFGuardedProbeClient(false)
	}
	reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	probeURL := parsedBase.String()
	method := http.MethodGet
	if target.ProviderType == "duckduckgo" || target.ProviderType == "searxng" {
		u := *parsedBase
		q := u.Query()
		q.Set("q", "graphinsight")
		q.Set("format", "json")
		u.RawQuery = q.Encode()
		probeURL = u.String()
	}
	req, err := http.NewRequestWithContext(reqCtx, method, probeURL, nil)
	if err != nil {
		return adminstore.WebSearchTestResultUpdate{
			TestStatus: "failed",
			Message:    sanitizeProbeErrorMessage(err, redactor, "invalid web search probe request"),
			TestedAt:   time.Now().UTC(),
		}
	}
	req.Header.Set("Accept", "application/json")
	if target.PlainAPIKey != "" {
		switch target.ProviderType {
		case "bing":
			req.Header.Set("Ocp-Apim-Subscription-Key", target.PlainAPIKey)
		default:
			req.Header.Set("Authorization", "Bearer "+target.PlainAPIKey)
		}
	}

	started := time.Now()
	resp, err := client.Do(req)
	latencyMS := int(time.Since(started).Milliseconds())
	if err != nil {
		status := "unreachable"
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			status = "timeout"
		}
		return adminstore.WebSearchTestResultUpdate{
			TestStatus: status,
			LatencyMS:  latencyMS,
			Message:    sanitizeProbeErrorMessage(err, redactor, "web search probe failed"),
			TestedAt:   time.Now().UTC(),
		}
	}
	defer resp.Body.Close()

	code := resp.StatusCode
	if code >= 200 && code < 400 {
		return adminstore.WebSearchTestResultUpdate{
			TestStatus: "success",
			LatencyMS:  latencyMS,
			HTTPStatus: &code,
			Message:    fmt.Sprintf("web search probe succeeded (HTTP %d)", code),
			TestedAt:   time.Now().UTC(),
		}
	}
	return adminstore.WebSearchTestResultUpdate{
		TestStatus: "failed",
		LatencyMS:  latencyMS,
		HTTPStatus: &code,
		Message:    fmt.Sprintf("upstream returned HTTP %d", code),
		TestedAt:   time.Now().UTC(),
	}
}

func buildAdminWebSearchHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	wsStore webSearchConfigStore,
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

		if reqPath == webSearchCanonicalPath {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "web_search_read_rejected", ""); !ok {
					return
				}
				if wsStore == nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				items, err := wsStore.ListWebSearchProviders(r.Context())
				if err != nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
					"items": items,
					"total": len(items),
				})
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "web_search_write_rejected", "")
				if !ok {
					return
				}
				if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "") {
					return
				}
				if wsStore == nil {
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				var req adminstore.WebSearchCreateRequest
				if err := decodeModelJSONBody(r, &req); err != nil {
					writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
					return
				}
				created, err := wsStore.CreateWebSearchProviderWithAudit(r.Context(), req, actor.AuditMeta)
				if err != nil {
					writeWebSearchStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ProviderUID, "web_search_create_rejected", err)
					return
				}
				WriteJSON(w, http.StatusCreated, "创建成功", created)
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			}
			return
		}

		if !strings.HasPrefix(reqPath, webSearchRoutePrefix) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		rest := strings.TrimPrefix(reqPath, webSearchRoutePrefix)
		parts := strings.Split(rest, "/")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		providerUID := strings.TrimSpace(parts[0])

		// POST /api/v1/admin/web-search/providers/{provider_uid}/test (3-Phase Non-Blocking Probe)
		if len(parts) == 2 && parts[1] == "test" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			// Phase 1: Auth + Freeze Precheck + Short Non-Locking Read + Decrypt + SSRF Pre-Validation
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "web_search_probe_rejected", providerUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID) {
				return
			}
			if wsStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			target, err := wsStore.GetWebSearchProbeTarget(r.Context(), providerUID)
			if err != nil {
				writeWebSearchStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID, "web_search_probe_rejected", err)
				return
			}
			var redactor *adminstore.AuditRedactor
			if rp, ok := rawStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor(target.PlainAPIKey)
			} else if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor(target.PlainAPIKey)
			} else {
				redactor = (&adminstore.Client{}).NewRequestRedactor(target.PlainAPIKey)
			}

			allowPrivate := false
			parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), target.BaseURL, allowPrivate)
			if ssrfErr != nil {
				emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "web_search_probe_rejected", providerUID, ssrfCode, "ssrf_probe_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
				writeModelErrorJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), ssrfCode, false)
				return
			}

			// Phase 2: Bounded 10s IP-pinned HTTP probe with ZERO open DB TX/row lock
			probeClient := customProbeClient
			if probeClient == nil {
				probeClient = newSSRFGuardedProbeClient(allowPrivate)
			}
			outcome := executeWebSearchProbePhase2(r.Context(), probeClient, parsedBase, target, redactor)

			// Phase 3: Short Write TX updating last_test_* + same_tx audit
			updated, err := wsStore.RecordWebSearchTestWithAudit(r.Context(), providerUID, outcome, actor.AuditMeta)
			if err != nil {
				writeWebSearchStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID, "web_search_probe_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "探测完成", map[string]interface{}{
				"provider":    updated,
				"test_status": outcome.TestStatus,
				"latency_ms":  outcome.LatencyMS,
				"http_status": outcome.HTTPStatus,
				"message":     outcome.Message,
			})
			return
		}

		if len(parts) != 1 {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "web_search_read_rejected", providerUID); !ok {
				return
			}
			if wsStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			item, err := wsStore.GetWebSearchProvider(r.Context(), providerUID)
			if err != nil {
				if errors.Is(err, adminstore.ErrWebSearchNotFound) {
					writeModelErrorJSON(w, http.StatusNotFound, "网络搜索服务配置不存在", "WEB_SEARCH_NOT_FOUND", false)
					return
				}
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", item)
		case http.MethodPatch:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "web_search_write_rejected", providerUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID) {
				return
			}
			if wsStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			var req adminstore.WebSearchUpdateRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			updated, err := wsStore.UpdateWebSearchProviderWithAudit(r.Context(), providerUID, req, actor.AuditMeta)
			if err != nil {
				writeWebSearchStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID, "web_search_update_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", updated)
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "web_search_write_rejected", providerUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID) {
				return
			}
			if wsStore == nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "网络搜索服务配置不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			if err := wsStore.DeleteWebSearchProviderWithAudit(r.Context(), providerUID, actor.AuditMeta); err != nil {
				writeWebSearchStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, providerUID, "web_search_delete_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "删除成功", map[string]interface{}{"provider_uid": providerUID, "deleted": true})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}
