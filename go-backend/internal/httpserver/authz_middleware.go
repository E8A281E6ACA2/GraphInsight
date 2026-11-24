package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/config"
)

type businessPermissionGuard struct {
	cfg           config.Config
	logger        *slog.Logger
	adminStore    adminPermissionStore
	rejectionSink *adminstore.StandaloneRejectionSink
	apiKeyLimiter *APIKeyRateLimiter
}

type authVersionCtxKey struct{}

func withAuthVersionCheckContext(ctx context.Context, check adminstore.AuthVersionCheck) context.Context {
	return context.WithValue(ctx, authVersionCtxKey{}, check)
}

func authVersionCheckFromContext(ctx context.Context) (adminstore.AuthVersionCheck, bool) {
	if ctx == nil {
		return adminstore.AuthVersionCheck{}, false
	}
	check, ok := ctx.Value(authVersionCtxKey{}).(adminstore.AuthVersionCheck)
	return check, ok
}

type adminPermissionStore interface {
	CheckPermission(ctx context.Context, subject string, permission string, scope map[string]string) (authz.CheckResult, error)
}

type adminPermissionAuthVersionStore interface {
	CheckPermissionWithAuthVersion(ctx context.Context, subject string, permission string, scope map[string]string, check adminstore.AuthVersionCheck) (authz.CheckResult, error)
}

var _ adminPermissionAuthVersionStore = (*adminstore.Client)(nil)

// businessAuditWriter 由 adminstore.Client 实现；拒绝路径审计（契约 §2.10）走这里。
type businessAuditWriter interface {
	RecordBusinessAudit(ctx context.Context, req adminstore.BusinessAuditRequest) error
}

type adminNativeStore interface {
	adminPermissionStore
	adminConfigStore
	adminRbacBindingStore
	adminUserStore
	adminProfileStore
	adminProfileStatsStore
}

func newBusinessPermissionGuard(cfg config.Config, logger *slog.Logger, adminStoreOpt ...adminPermissionStore) businessPermissionGuard {
	var adminStore adminPermissionStore
	if len(adminStoreOpt) > 0 {
		adminStore = adminStoreOpt[0]
	}
	return businessPermissionGuard{
		cfg:           cfg,
		logger:        logger,
		adminStore:    adminStore,
		rejectionSink: adminstore.NewStandaloneRejectionSink(cfg, logger),
		apiKeyLimiter: newAPIKeyRateLimiter(),
	}
}

func (g businessPermissionGuard) emitRejectionAudit(
	r *http.Request,
	permission string,
	action string,
	resource string,
	outcome string,
	errorCode string,
	reason string,
	actorID *int,
	actorSubject string,
	actorAV *int64,
	scopeHeaders map[string]string,
) {
	var writer auditRejectionLedgerWriter
	if g.adminStore != nil {
		if w, ok := g.adminStore.(auditRejectionLedgerWriter); ok {
			writer = w
		}
	}
	if writer == nil && g.rejectionSink == nil {
		return
	}
	if scopeHeaders == nil && r != nil {
		scopeHeaders = resolveScopeHeaders(r)
	}
	var tracePtr *string
	pathStr := ""
	if r != nil {
		tracePtr = scopeStringPtr(r.Header.Get(traceHeader))
		pathStr = r.URL.Path
	}
	var ecPtr *string
	if strings.TrimSpace(errorCode) != "" {
		ec := strings.TrimSpace(errorCode)
		ecPtr = &ec
	}
	kbID := scopeStringPtr(scopeHeaders["x-kb-id"])
	if strings.TrimSpace(outcome) == "" {
		outcome = "rejected"
	}
	req := adminstore.AuditEventRequest{
		TraceID:          tracePtr,
		ActorID:          actorID,
		ActorSubject:     scopeStringPtr(actorSubject),
		ActorAuthVersion: actorAV,
		TenantID:         scopeStringPtr(scopeHeaders["x-tenant-id"]),
		ProjectID:        scopeStringPtr(scopeHeaders["x-project-id"]),
		KBID:             kbID,
		Action:           action,
		Resource:         resource,
		ResourceID:       kbID,
		Outcome:          outcome,
		ErrorCode:        ecPtr,
		SourcePlane:      "go_control",
		DeliveryMode:     "independent_tx",
		Details: map[string]interface{}{
			"permission": permission,
			"reason":     reason,
			"path":       pathStr,
		},
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	emitAuditRejection(ctx, writer, g.rejectionSink, req)
}

func (g businessPermissionGuard) wrap(permission string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.allowRequest(w, r, permission) {
			return
		}
		next.ServeHTTP(w, r)
	}
}

// checkPermissionWithScope 是 kb-scoped 资源路由的第二阶段授权（契约 §14.2、§3.2）：
// handler 加载资源后，携带资源实际作用域 {tenant, project, kb} 重新求交，
// 防止仅有父作用域绑定的调用方通过 URL 触达未授权 KB。
//
// KB 作用域是安全边界，第二阶段授权无条件 fail-closed（M4-R1 审计 P0 + 复审整改）：
//   - 无法归因主体（未认证）→ 拒绝，不再随第一阶段 soft 放行获得 KB 读取；
//   - 授权服务未接入（adminStore 为 nil）→ 拒绝，纯本地无库开发应接入
//     enforce 或 mock store，而不是让 KB 边界降级；
//   - 授权判定失败（err）或明确拒绝 → 一律拒绝，
//     不受 RBACEnforceBusinessAPI=false 或 local_jwt_soft 的 soft allow 影响。
func (g businessPermissionGuard) checkPermissionWithScope(r *http.Request, permission string, scopeMap map[string]string) bool {
	if principal, hasKey := apiKeyPrincipalFromContext(r.Context()); hasKey {
		var requested []string
		if kb := strings.TrimSpace(scopeMap["x-kb-id"]); kb != "" {
			requested = []string{kb}
		}
		if _, ok := EnforceAPIKeyKBScope(r, requested); !ok {
			g.emitRejectionAudit(r, permission, "api_key_scope_denied", "kb_scope", "denied", "API_KEY_SCOPE_DENIED", "api_key_kb_scope_denied", optionalIntHeader(r, "x-auth-user-id"), principal.OwnerSubject, &principal.AuthVersion, scopeMap)
			return false
		}
	}
	subject := strings.TrimSpace(r.Header.Get("x-auth-user-name"))
	if subject == "" {
		g.logger.Warn("missing authenticated subject for scoped permission check, fail closed", "permission", permission)
		g.emitRejectionAudit(r, permission, "authz_rejected", "kb_scope", "rejected", "UNAUTHORIZED", "missing_authenticated_subject", nil, "", nil, scopeMap)
		return false
	}
	if g.adminStore == nil {
		g.logger.Error("admin store unavailable for scoped permission check, fail closed", "permission", permission)
		g.emitRejectionAudit(r, permission, "authz_rejected", "kb_scope", "rejected", "AUTHZ_UNAVAILABLE", "admin_store_nil", optionalIntHeader(r, "x-auth-user-id"), subject, nil, scopeMap)
		return false
	}
	var result authz.CheckResult
	var err error
	if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.Active() {
		vStore, ok := g.adminStore.(adminPermissionAuthVersionStore)
		if !ok {
			g.logger.Error("admin store does not support auth_version scoped permission check, fail closed", "permission", permission)
			g.emitRejectionAudit(r, permission, "authz_rejected", "kb_scope", "rejected", "AUTHZ_UNAVAILABLE", "auth_version_store_unsupported", optionalIntHeader(r, "x-auth-user-id"), subject, nil, scopeMap)
			return false
		}
		result, err = vStore.CheckPermissionWithAuthVersion(r.Context(), subject, permission, scopeMap, check)
	} else {
		result, err = g.adminStore.CheckPermission(r.Context(), subject, permission, scopeMap)
	}
	if err != nil {
		// 无法确证授权：KB 边界 fail-closed，避免降级放行跨 KB 读取。
		g.logger.Error("scoped permission check failed, fail closed", "permission", permission, "error", err.Error())
		code := "AUTHZ_UNAVAILABLE"
		if errors.Is(err, authz.ErrTokenRevoked) {
			code = "TOKEN_REVOKED"
		} else if errors.Is(err, authz.ErrUnauthorized) {
			code = "INVALID_TOKEN"
		}
		g.emitRejectionAudit(r, permission, "authz_rejected", "kb_scope", "rejected", code, "scoped_permission_error", optionalIntHeader(r, "x-auth-user-id"), subject, nil, scopeMap)
		return false
	}
	if !result.Allowed {
		// 明确拒绝：无论 enforce/soft 一律生效（KB 独立 fail-closed）。
		g.logger.Warn("scoped permission denied", "permission", permission, "reason", result.Reason)
		uid := optionalIntHeader(r, "x-auth-user-id")
		if result.UserID > 0 {
			id := result.UserID
			uid = &id
		}
		var av *int64
		if result.AuthVersion > 0 {
			v := result.AuthVersion
			av = &v
		}
		g.emitRejectionAudit(r, permission, "authz_denied", "kb_scope", "denied", "KB_ACCESS_DENIED", result.Reason, uid, subject, av, scopeMap)
		return false
	}
	return true
}

func (g businessPermissionGuard) allowRequest(w http.ResponseWriter, r *http.Request, permission string) bool {
	return g.allowRequestWithScope(w, r, permission, resolveScopeHeaders(r))
}

// allowRequestWithScope 是 allowRequest 的显式作用域版本（契约 §3.2：
// "authorize 必须作用在请求实际目标作用域上"）。KB 目录 create/list 的父作用域
// 需要合并 body 来源后才能确定，handler 先解析作用域再调用本方法，保证
// CheckPermission 收到的是写入/查询真正指向的 tenant/project。
// scopeMap 使用 CheckPermission 的 scope 键（x-tenant-id/x-project-id/x-kb-id）。
func (g businessPermissionGuard) allowRequestWithScope(w http.ResponseWriter, r *http.Request, permission string, scopeMap map[string]string) bool {
	clearPropagatedAuthContext(r)
	if apiKey, hasAPIKey := extractAPIKeyCredential(r); hasAPIKey {
		return g.allowAPIKeyRequest(w, r, apiKey, permission, scopeMap)
	}
	token, hasToken := extractBearerToken(r.Header.Get("Authorization"))
	if !hasToken {
		if g.cfg.RBACEnforceBusinessAPI {
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "UNAUTHORIZED", "missing_bearer_token", nil, "", nil, scopeMap)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "缺少认证凭证", map[string]interface{}{
				"error_code": "UNAUTHORIZED",
			})
			return false
		}
		return true
	}

	if isLocalJWTSoftMode(g.cfg.RBACAuthzMode) {
		return g.allowLocalJWTSoftRequest(w, r, token, permission)
	}
	if strings.EqualFold(strings.TrimSpace(g.cfg.RBACAuthzMode), "go_db") {
		return g.allowGoDBRequest(w, r, token, permission, scopeMap)
	}
	return g.allowGoDBRequest(w, r, token, permission, scopeMap)
}

func clearPropagatedAuthContext(r *http.Request) {
	for _, key := range []string{
		"x-authz-permission",
		"x-authz-reason",
		"x-auth-user-id",
		"x-auth-user-name",
		"x-auth-user-email",
		"X-Go-Internal-Token",
		"X-Go-Orchestrator",
		"X-Go-Proxy",
	} {
		r.Header.Del(key)
	}
}

func (g businessPermissionGuard) propagateAuthzResult(r *http.Request, permission string, result authz.CheckResult) {
	r.Header.Set("x-authz-permission", permission)
	r.Header.Set("x-authz-reason", result.Reason)
	if result.UserID > 0 {
		r.Header.Set("x-auth-user-id", strconv.Itoa(result.UserID))
		authVer := result.AuthVersion
		if authVer < 1 {
			if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.HasAuthVersion {
				authVer = check.AuthVersion
			}
		}
		sub := firstNonEmptyString(strings.TrimSpace(result.Email), strings.TrimSpace(result.User))
		*r = *r.WithContext(withDelegationPrincipal(r.Context(), DelegationPrincipal{
			UserID:      int64(result.UserID),
			AuthVersion: authVer,
			Subject:     sub,
			Permission:  permission,
		}))
	}
	if result.User != "" {
		r.Header.Set("x-auth-user-name", result.User)
	}
	if result.Email != "" {
		r.Header.Set("x-auth-user-email", result.Email)
	}
}

func isLocalJWTSoftMode(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "local_jwt_soft", "local_jwt":
		return true
	default:
		return false
	}
}

func (g businessPermissionGuard) allowGoDBRequest(w http.ResponseWriter, r *http.Request, token string, permission string, scopeMap map[string]string) bool {
	claims, err := newAdminJWTVerifier(g.cfg.AdminSecretKey).verify(token)
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		errorCode := "INVALID_TOKEN"
		if errors.Is(err, errAdminJWTExpired) {
			errorCode = "TOKEN_EXPIRED"
		}
		g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", errorCode, "jwt_verification_failed", nil, "", nil, scopeMap)
		WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]interface{}{
			"error_code": errorCode,
		})
		return false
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
	if g.cfg.AuthVersionEnforce && !claims.HasAuthVersion {
		g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "TOKEN_REVOKED", "missing_auth_version", claimUID, claims.Subject, nil, scopeMap)
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]interface{}{
			"error_code": "TOKEN_REVOKED",
		})
		return false
	}
	check := claims.authVersionCheck(g.cfg.AuthVersionEnforce)
	if g.adminStore == nil {
		if g.cfg.RBACEnforceBusinessAPI || check.Active() {
			g.logger.Error("admin store unavailable in go_db authz mode", "permission", permission)
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "AUTHZ_UNAVAILABLE", "admin_store_nil", claimUID, claims.Subject, claimAV, scopeMap)
			WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
				"error_code": "AUTHZ_UNAVAILABLE",
			})
			return false
		}
		g.logger.Warn("admin store unavailable, soft allow", "permission", permission)
		g.propagateLocalJWTContext(r, claims, permission, "go_db_store_unavailable_soft_allow")
		return true
	}

	var result authz.CheckResult
	if check.Active() {
		vStore, ok := g.adminStore.(adminPermissionAuthVersionStore)
		if !ok {
			g.logger.Error("admin store does not support auth_version check, fail closed", "permission", permission)
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "AUTHZ_UNAVAILABLE", "auth_version_store_unsupported", claimUID, claims.Subject, claimAV, scopeMap)
			WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
				"error_code": "AUTHZ_UNAVAILABLE",
			})
			return false
		}
		result, err = vStore.CheckPermissionWithAuthVersion(r.Context(), claims.Subject, permission, scopeMap, check)
	} else {
		result, err = g.adminStore.CheckPermission(r.Context(), claims.Subject, permission, scopeMap)
	}
	if err != nil {
		if errors.Is(err, authz.ErrTokenRevoked) {
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "TOKEN_REVOKED", "token_revoked", claimUID, claims.Subject, claimAV, scopeMap)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]interface{}{
				"error_code": "TOKEN_REVOKED",
			})
			return false
		}
		if errors.Is(err, authz.ErrUnauthorized) {
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "INVALID_TOKEN", "principal_unauthorized", claimUID, claims.Subject, claimAV, scopeMap)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]interface{}{
				"error_code": "INVALID_TOKEN",
			})
			return false
		}
		if g.cfg.RBACEnforceBusinessAPI || check.Active() {
			g.logger.Error("go_db authz check failed", "permission", permission, "error", err.Error())
			g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", "AUTHZ_UNAVAILABLE", "authz_check_error", claimUID, claims.Subject, claimAV, scopeMap)
			WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
				"error_code": "AUTHZ_UNAVAILABLE",
			})
			return false
		}
		g.logger.Warn("go_db authz check failed, soft allow", "permission", permission, "error", err.Error())
		g.propagateLocalJWTContext(r, claims, permission, "go_db_error_soft_allow")
		return true
	}
	if !result.Allowed {
		if g.cfg.RBACEnforceBusinessAPI {
			g.auditDeniedWithScope(r, permission, result, false, scopeMap)
			WriteJSON(w, http.StatusForbidden, "权限不足", map[string]interface{}{
				"error_code": "PERMISSION_DENIED",
				"reason":     result.Reason,
			})
			return false
		}
		g.logger.Warn("go_db authz denied, soft allow", "permission", permission, "reason", result.Reason)
		g.auditDeniedWithScope(r, permission, result, true, scopeMap)
	}

	if check.Active() {
		*r = *r.WithContext(withAuthVersionCheckContext(r.Context(), check))
	}
	g.propagateAuthzResult(r, permission, result)
	return true
}

func (g businessPermissionGuard) allowLocalJWTSoftRequest(w http.ResponseWriter, r *http.Request, token string, permission string) bool {
	claims, err := newAdminJWTVerifier(g.cfg.AdminSecretKey).verify(token)
	if err != nil {
		w.Header().Set("WWW-Authenticate", "Bearer")
		message := "Token 已过期或无效"
		errorCode := "INVALID_TOKEN"
		if errors.Is(err, errAdminJWTExpired) {
			errorCode = "TOKEN_EXPIRED"
		}
		g.emitRejectionAudit(r, permission, "authz_rejected", "http_route", "rejected", errorCode, "jwt_verification_failed", nil, "", nil, nil)
		WriteJSON(w, http.StatusUnauthorized, message, map[string]interface{}{
			"error_code": errorCode,
		})
		return false
	}

	g.propagateLocalJWTContext(r, claims, permission, "local_jwt_soft_allow")
	return true
}

func (g businessPermissionGuard) propagateLocalJWTContext(r *http.Request, claims adminJWTClaims, permission string, reason string) {
	r.Header.Set("x-authz-permission", permission)
	r.Header.Set("x-authz-reason", reason)
	r.Header.Set("x-auth-user-name", claims.Subject)
	if strings.Contains(claims.Subject, "@") {
		r.Header.Set("x-auth-user-email", claims.Subject)
	}
}

func extractBearerToken(value string) (string, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	parts := strings.SplitN(trimmed, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	if token == "" {
		return "", false
	}
	return token, true
}

func resolveScopeHeaders(r *http.Request) map[string]string {
	tenantID := strings.TrimSpace(r.Header.Get("x-tenant-id"))
	if tenantID == "" {
		tenantID = strings.TrimSpace(r.URL.Query().Get("tenant_id"))
	}
	projectID := strings.TrimSpace(r.Header.Get("x-project-id"))
	if projectID == "" {
		projectID = strings.TrimSpace(r.URL.Query().Get("project_id"))
	}
	kbID := strings.TrimSpace(r.Header.Get("x-kb-id"))
	if kbID == "" {
		kbID = strings.TrimSpace(r.URL.Query().Get("kb_id"))
	}
	return map[string]string{
		"x-tenant-id":  tenantID,
		"x-project-id": projectID,
		"x-kb-id":      kbID,
	}
}

func scopeStringPtr(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

// auditDenied 在权限拒绝（含 soft allow）路径写审计（契约 §2.10：拒绝路径同样写审计）。
// 审计失败只记日志，不改变原有拒绝响应。
func (g businessPermissionGuard) auditDenied(r *http.Request, permission string, result authz.CheckResult, softAllow bool) {
	g.auditDeniedWithScope(r, permission, result, softAllow, resolveScopeHeaders(r))
}

// auditDeniedWithScope 允许调用方显式指定审计作用域（KB 目录 create/list 的
// 父作用域来自 body 合并结果，不能只看 header/query）。
func (g businessPermissionGuard) auditDeniedWithScope(r *http.Request, permission string, result authz.CheckResult, softAllow bool, scopeHeaders map[string]string) {
	if scopeHeaders == nil {
		scopeHeaders = resolveScopeHeaders(r)
	}
	var operatorID *int
	if result.UserID > 0 {
		id := result.UserID
		operatorID = &id
	}
	status := "denied"
	if softAllow {
		status = "denied_soft_allow"
	}
	var av *int64
	if result.AuthVersion > 0 {
		v := result.AuthVersion
		av = &v
	}
	sub := firstNonEmptyString(strings.TrimSpace(result.Email), strings.TrimSpace(result.User))
	g.emitRejectionAudit(r, permission, "authz_denied", "kb_scope", status, "PERMISSION_DENIED", result.Reason, operatorID, sub, av, scopeHeaders)
	writer, ok := g.adminStore.(businessAuditWriter)
	if !ok {
		return
	}
	err := writer.RecordBusinessAudit(r.Context(), adminstore.BusinessAuditRequest{
		OperatorID: operatorID,
		TenantID:   scopeStringPtr(scopeHeaders["x-tenant-id"]),
		ProjectID:  scopeStringPtr(scopeHeaders["x-project-id"]),
		KBID:       scopeStringPtr(scopeHeaders["x-kb-id"]),
		TraceID:    scopeStringPtr(r.Header.Get("X-Trace-Id")),
		Action:     "authz_denied",
		Resource:   "kb_scope",
		ResourceID: scopeStringPtr(scopeHeaders["x-kb-id"]),
		Details: map[string]interface{}{
			"permission": permission,
			"reason":     result.Reason,
		},
		Status: status,
	})
	if err != nil {
		g.logger.Warn("write authz denial audit failed", "permission", permission, "error", err.Error())
	}
}
