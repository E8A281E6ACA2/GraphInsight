package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"unicode/utf8"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const opsControlJSONBodyLimit = 16 * 1024

type adminOpsControlStore interface {
	GetOpsProtocolStatus(ctx context.Context) (adminstore.OpsProtocolStatus, error)
	SetOpsWriteFreezeWithAudit(ctx context.Context, req adminstore.SetOpsWriteFreezeRequest) (adminstore.OpsProtocolStatus, error)
}

var _ adminOpsControlStore = (*adminstore.Client)(nil)

func asAdminOpsControlStore(store interface{}) adminOpsControlStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(adminOpsControlStore)
	return typed
}

type opsWriteFreezePayload struct {
	WriteFreeze *bool  `json:"write_freeze"`
	Reason      string `json:"reason"`
}

func emitOpsRejectionAudit(
	r *http.Request,
	w http.ResponseWriter,
	cfg config.Config,
	logger *slog.Logger,
	rawStore interface{},
	authzStore modelConfigAuthzStore,
	opsStore adminOpsControlStore,
	action string,
	errorCode string,
	reason string,
	actorID *int,
	actorSubject string,
	actorAV *int64,
) {
	writer, sink := resolveModelsRejectionSink(cfg, logger, rawStore, authzStore, opsStore)
	if writer == nil && sink == nil {
		return
	}
	resID := "default"
	ec := errorCode
	emitAuditRejection(r.Context(), writer, sink, adminstore.AuditEventRequest{
		TraceID:          requestTraceID(w, r),
		ActorID:          actorID,
		ActorSubject:     scopeStringPtr(actorSubject),
		ActorAuthVersion: actorAV,
		ScopeType:        "global",
		TenantID:         scopeStringPtr(r.Header.Get("x-tenant-id")),
		ProjectID:        scopeStringPtr(r.Header.Get("x-project-id")),
		KBID:             scopeStringPtr(r.Header.Get("x-kb-id")),
		Action:           action,
		Resource:         "ops_protocol_state",
		ResourceID:       &resID,
		Outcome:          "rejected",
		ErrorCode:        &ec,
		SourcePlane:      "go_control",
		DeliveryMode:     "independent_tx",
		Details: map[string]interface{}{
			"method": r.Method,
			"path":   r.URL.Path,
			"reason": reason,
		},
	})
}

func authorizeOpsControlRequest(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	opsStore adminOpsControlStore,
	rawStore interface{},
	perm string,
	actionOnReject string,
) (modelAuthContext, bool) {
	if !strings.EqualFold(strings.TrimSpace(cfg.RBACAuthzMode), "go_db") ||
		!cfg.RBACEnforceBusinessAPI ||
		strings.TrimSpace(cfg.AdminSecretKey) == "" ||
		authzStore == nil {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "AUTHZ_POLICY_UNAVAILABLE", "authz_policy_unavailable", nil, "", nil)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
		return modelAuthContext{}, false
	}

	authValues := r.Header.Values("Authorization")
	if len(authValues) == 0 {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "UNAUTHORIZED", "missing_or_invalid_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}
	if len(authValues) >= 2 {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "INVALID_TOKEN", "multiple_auth_headers", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
		return modelAuthContext{}, false
	}
	rawAuth := authValues[0]
	if strings.TrimSpace(rawAuth) == "" {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "UNAUTHORIZED", "blank_auth_header", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}
	if strings.Contains(rawAuth, ",") {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "INVALID_TOKEN", "comma_separated_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
		return modelAuthContext{}, false
	}
	token, ok := extractBearerToken(rawAuth)
	if !ok {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "UNAUTHORIZED", "non_bearer_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}

	claims, err := newAdminJWTVerifier(cfg.AdminSecretKey).verify(token)
	if err != nil {
		if errors.Is(err, errAdminJWTExpired) {
			emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "TOKEN_EXPIRED", "token_expired", nil, "", nil)
			writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "TOKEN_EXPIRED", true)
			return modelAuthContext{}, false
		}
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "INVALID_TOKEN", "invalid_token", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
		return modelAuthContext{}, false
	}

	var claimUID *int
	if claims.HasUID && claims.UID > 0 {
		u := int(claims.UID)
		claimUID = &u
	}
	var claimAV *int64
	if claims.HasAuthVersion {
		av := claims.AuthVersion
		claimAV = &av
	}
	if cfg.AuthVersionEnforce && !claims.HasAuthVersion {
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "TOKEN_REVOKED", "missing_auth_version", claimUID, claims.Subject, nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", "TOKEN_REVOKED", true)
		return modelAuthContext{}, false
	}

	check := claims.authVersionCheck(cfg.AuthVersionEnforce)
	var authRes adminstore.ConfigGlobalAuthzResult
	scopeValid := func() bool { return !hasGlobalConfigScopeParams(r) }
	if check.Active() {
		authRes = authzStore.AuthorizeGlobalConfigWithAuthVersion(r.Context(), claims.Subject, perm, scopeValid, check)
	} else {
		authRes = authzStore.AuthorizeGlobalConfig(r.Context(), claims.Subject, perm, scopeValid)
	}

	switch authRes.Outcome {
	case adminstore.ConfigGlobalAuthzIdentityRejected:
		errCode := "INVALID_TOKEN"
		reason := "identity_rejected"
		errMsg := "Token 已过期或无效"
		if check.Active() {
			if classifier, ok := authzStore.(modelPrincipalAuthClassifier); ok {
				errCode = classifier.ClassifyGlobalAuthzIdentityRejection(r.Context(), claims.Subject, check)
			} else {
				errCode = "TOKEN_REVOKED"
			}
			if errCode == "TOKEN_REVOKED" {
				reason = "auth_version_revoked"
				errMsg = "Token 已失效，请重新登录"
			}
		}
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, errCode, reason, claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusUnauthorized, errMsg, errCode, true)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzInvalidScope:
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "INVALID_SCOPE", "global_endpoint_rejects_scope", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusBadRequest, "全局运维控制接口不支持作用域参数", "INVALID_SCOPE", false)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzDenied:
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "PERMISSION_DENIED", "permission_denied", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusForbidden, "权限不足", "PERMISSION_DENIED", false)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzAllowed:
		if authRes.UserID < 1 {
			emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "AUTHZ_POLICY_UNAVAILABLE", "authz_user_id_missing", claimUID, claims.Subject, claimAV)
			writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
			return modelAuthContext{}, false
		}
	default:
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "AUTHZ_POLICY_UNAVAILABLE", "authz_unavailable", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
		return modelAuthContext{}, false
	}

	if opsStore == nil {
		uid := int(authRes.UserID)
		emitOpsRejectionAudit(r, w, cfg, logger, rawStore, authzStore, opsStore, actionOnReject, "ADMIN_STORE_UNAVAILABLE", "ops_store_nil", &uid, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "运维状态存储服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
		return modelAuthContext{}, false
	}

	uid := int(authRes.UserID)
	subj := claims.Subject
	return modelAuthContext{
		Claims: claims,
		Check:  check,
		UserID: uid,
		AuditMeta: adminstore.ModelAuditContext{
			TraceID:          requestTraceID(w, r),
			ActorID:          &uid,
			Subject:          &subj,
			AuthVersion:      claimAV,
			AuthVersionCheck: check,
			IPAddress:        optionalString(firstRemoteAddr(r)),
			UserAgent:        optionalString(r.UserAgent()),
		},
	}, true
}

func buildAdminOpsStatusHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	opsStore adminOpsControlStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if _, ok := authorizeOpsControlRequest(w, r, cfg, logger, authzStore, opsStore, rawStore, "config:read", "ops_status_rejected"); !ok {
			return
		}
		status, err := opsStore.GetOpsProtocolStatus(r.Context())
		if err != nil {
			if logger != nil {
				logger.Error("get ops protocol status failed", "error", err.Error())
			}
			writeModelErrorJSON(w, http.StatusServiceUnavailable, "写冻结状态不可用", "WRITE_FREEZE_UNAVAILABLE", false)
			return
		}
		WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
			"protocol":                       status,
			"ops_write_freeze_check_enabled": cfg.OpsWriteFreezeCheckEnabled,
		})
	})
}

func buildAdminOpsWriteFreezeHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	opsStore adminOpsControlStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		authCtx, ok := authorizeOpsControlRequest(w, r, cfg, logger, authzStore, opsStore, rawStore, "config:write", "ops_write_freeze_rejected")
		if !ok {
			return
		}
		if r.Body == nil {
			writeModelErrorJSON(w, http.StatusBadRequest, "请求体不能为空", "INVALID_BODY", false)
			return
		}
		rawBody, err := io.ReadAll(io.LimitReader(r.Body, opsControlJSONBodyLimit+1))
		if err != nil || len(rawBody) > opsControlJSONBodyLimit {
			writeModelErrorJSON(w, http.StatusBadRequest, "请求体大小无效", "INVALID_BODY", false)
			return
		}
		dec := json.NewDecoder(bytes.NewReader(rawBody))
		dec.DisallowUnknownFields()
		var payload opsWriteFreezePayload
		if err := dec.Decode(&payload); err != nil {
			writeModelErrorJSON(w, http.StatusBadRequest, "请求体 JSON 无效或包含未定义字段", "INVALID_BODY", false)
			return
		}
		var trailing interface{}
		if err := dec.Decode(&trailing); err != io.EOF {
			writeModelErrorJSON(w, http.StatusBadRequest, "请求体包含多余 JSON 内容", "INVALID_BODY", false)
			return
		}
		if payload.WriteFreeze == nil {
			writeModelErrorJSON(w, http.StatusBadRequest, "write_freeze 字段必填", "INVALID_BODY", false)
			return
		}
		reason := strings.TrimSpace(payload.Reason)
		if *payload.WriteFreeze && reason == "" {
			writeModelErrorJSON(w, http.StatusBadRequest, "启用写冻结时必须填写操作原因", "INVALID_BODY", false)
			return
		}
		if utf8.RuneCountInString(reason) > 256 {
			writeModelErrorJSON(w, http.StatusBadRequest, "操作原因长度不能超过 256 个字符", "INVALID_BODY", false)
			return
		}

		updated, err := opsStore.SetOpsWriteFreezeWithAudit(r.Context(), adminstore.SetOpsWriteFreezeRequest{
			WriteFreeze:      *payload.WriteFreeze,
			Reason:           reason,
			ActorID:          authCtx.UserID,
			ActorSubject:     authCtx.Claims.Subject,
			ActorAuthVersion: authCtx.AuditMeta.AuthVersion,
			TraceID:          authCtx.AuditMeta.TraceID,
		})
		if err != nil {
			switch {
			case errors.Is(err, adminstore.ErrAuthVersionRevoked):
				writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", "TOKEN_REVOKED", true)
			case errors.Is(err, adminstore.ErrOpsControlValidation):
				writeModelErrorJSON(w, http.StatusBadRequest, err.Error(), "INVALID_BODY", false)
			default:
				if logger != nil {
					logger.Error("toggle ops write freeze failed", "error", err.Error())
				}
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "更新写冻结状态失败", "WRITE_FREEZE_UNAVAILABLE", false)
			}
			return
		}
		WriteJSON(w, http.StatusOK, "更新成功", map[string]interface{}{
			"protocol":                       updated,
			"ops_write_freeze_check_enabled": cfg.OpsWriteFreezeCheckEnabled,
		})
	})
}
