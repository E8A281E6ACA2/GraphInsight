package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
)

type auditRejectionLedgerWriter interface {
	RecordRejectionAudit(ctx context.Context, req adminstore.AuditEventRequest) adminstore.RejectionAuditOutcome
}

type adminAuditLedgerStore interface {
	AuthorizeGlobalAuditWithAuthVersion(ctx context.Context, subject string, perm string, check adminstore.AuthVersionCheck) (adminstore.GlobalAuditAuthzResult, error)
	ResolveAuditReadScopesWithAuthVersion(ctx context.Context, subject string, perm string, check adminstore.AuthVersionCheck) (adminstore.AuditReadScopes, error)
	ListAuditEvents(ctx context.Context, query adminstore.AuditEventListQuery, scopes *adminstore.AuditReadScopes) (adminstore.AuditEventListResult, error)
	AuditObservabilitySnapshot() adminstore.AuditObservabilitySnapshot
	ReplayDurableSpill(ctx context.Context) (adminstore.ReplayResult, error)
}

var _ auditRejectionLedgerWriter = (*adminstore.Client)(nil)
var _ auditRejectionLedgerWriter = (*adminstore.StandaloneRejectionSink)(nil)
var _ adminAuditLedgerStore = (*adminstore.Client)(nil)

func requestTraceID(w http.ResponseWriter, r *http.Request) *string {
	if r != nil {
		if v := strings.TrimSpace(r.Header.Get(traceHeader)); v != "" {
			return &v
		}
	}
	if w != nil {
		if v := strings.TrimSpace(w.Header().Get(traceHeader)); v != "" {
			return &v
		}
	}
	return nil
}

func asAdminAuditLedgerStore(store interface{}) adminAuditLedgerStore {
	if store == nil {
		return nil
	}
	if s, ok := store.(adminAuditLedgerStore); ok {
		return s
	}
	return nil
}

func emitAuditRejection(
	ctx context.Context,
	writer auditRejectionLedgerWriter,
	fallbackSink *adminstore.StandaloneRejectionSink,
	req adminstore.AuditEventRequest,
) {
	if writer != nil {
		_ = writer.RecordRejectionAudit(ctx, req)
		return
	}
	if fallbackSink != nil {
		_ = fallbackSink.RecordRejectionAudit(ctx, req)
	}
}

func buildAdminAuditEventsHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	auditStore adminAuditLedgerStore,
	kbStore adminKBStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		path := r.URL.Path
		switch path {
		case "/api/v1/admin/audit/events":
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			handleAdminAuditEventsList(w, r, logger, guard, auditStore, kbStore)
		case "/api/v1/admin/audit/events/status":
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			handleAdminAuditEventsGlobalAction(w, r, logger, guard, auditStore, "logs:read", false)
		case "/api/v1/admin/audit/events/replay":
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			handleAdminAuditEventsGlobalAction(w, r, logger, guard, auditStore, "logs:clean", true)
		default:
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
		}
	})
}

func resolveAuditLedgerWriter(guard businessPermissionGuard, auditStore adminAuditLedgerStore) auditRejectionLedgerWriter {
	if auditStore != nil {
		if w, ok := auditStore.(auditRejectionLedgerWriter); ok {
			return w
		}
	}
	if guard.adminStore != nil {
		if w, ok := guard.adminStore.(auditRejectionLedgerWriter); ok {
			return w
		}
	}
	return nil
}

func parseAuditBearerClaims(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	auditStore adminAuditLedgerStore,
	resource string,
) (adminJWTClaims, adminstore.AuthVersionCheck, bool) {
	writer := resolveAuditLedgerWriter(guard, auditStore)
	traceID := requestTraceID(w, r)
	scopeHdrs := resolveScopeHeaders(r)

	authValues := r.Header.Values("Authorization")
	if len(authValues) == 0 || (len(authValues) == 1 && strings.TrimSpace(authValues[0]) == "") {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			TenantID:     scopeStringPtr(scopeHdrs["x-tenant-id"]),
			ProjectID:    scopeStringPtr(scopeHdrs["x-project-id"]),
			KBID:         scopeStringPtr(scopeHdrs["x-kb-id"]),
			Action:       "audit_read_rejected",
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("UNAUTHORIZED"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "missing_bearer_token"},
		})
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "缺少认证凭证", map[string]string{"error_code": "UNAUTHORIZED"})
		return adminJWTClaims{}, adminstore.AuthVersionCheck{}, false
	}
	if len(authValues) >= 2 || strings.Contains(authValues[0], ",") {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			TenantID:     scopeStringPtr(scopeHdrs["x-tenant-id"]),
			ProjectID:    scopeStringPtr(scopeHdrs["x-project-id"]),
			KBID:         scopeStringPtr(scopeHdrs["x-kb-id"]),
			Action:       "audit_read_rejected",
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("INVALID_TOKEN"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "malformed_authorization_header"},
		})
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]string{"error_code": "INVALID_TOKEN"})
		return adminJWTClaims{}, adminstore.AuthVersionCheck{}, false
	}
	token, ok := extractBearerToken(authValues[0])
	if !ok {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			TenantID:     scopeStringPtr(scopeHdrs["x-tenant-id"]),
			ProjectID:    scopeStringPtr(scopeHdrs["x-project-id"]),
			KBID:         scopeStringPtr(scopeHdrs["x-kb-id"]),
			Action:       "audit_read_rejected",
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("UNAUTHORIZED"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "non_bearer_authorization"},
		})
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "缺少认证凭证", map[string]string{"error_code": "UNAUTHORIZED"})
		return adminJWTClaims{}, adminstore.AuthVersionCheck{}, false
	}
	claims, err := newAdminJWTVerifier(guard.cfg.AdminSecretKey).verify(token)
	if err != nil {
		errCode := "INVALID_TOKEN"
		if errors.Is(err, errAdminJWTExpired) {
			errCode = "TOKEN_EXPIRED"
		}
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			TenantID:     scopeStringPtr(scopeHdrs["x-tenant-id"]),
			ProjectID:    scopeStringPtr(scopeHdrs["x-project-id"]),
			KBID:         scopeStringPtr(scopeHdrs["x-kb-id"]),
			Action:       "audit_read_rejected",
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr(errCode),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "jwt_verification_failed"},
		})
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]string{"error_code": errCode})
		return adminJWTClaims{}, adminstore.AuthVersionCheck{}, false
	}
	if guard.cfg.AuthVersionEnforce && !claims.HasAuthVersion {
		var uidPtr *int
		if claims.HasUID && claims.UID > 0 {
			u := int(claims.UID)
			uidPtr = &u
		}
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorID:      uidPtr,
			ActorSubject: scopeStringPtr(claims.Subject),
			TenantID:     scopeStringPtr(scopeHdrs["x-tenant-id"]),
			ProjectID:    scopeStringPtr(scopeHdrs["x-project-id"]),
			KBID:         scopeStringPtr(scopeHdrs["x-kb-id"]),
			Action:       "audit_read_rejected",
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("TOKEN_REVOKED"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "missing_auth_version"},
		})
		w.Header().Set("WWW-Authenticate", "Bearer")
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]string{"error_code": "TOKEN_REVOKED"})
		return adminJWTClaims{}, adminstore.AuthVersionCheck{}, false
	}
	return claims, claims.authVersionCheck(guard.cfg.AuthVersionEnforce), true
}

func handleAdminAuditEventsGlobalAction(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	auditStore adminAuditLedgerStore,
	perm string,
	isReplay bool,
) {
	writer := resolveAuditLedgerWriter(guard, auditStore)
	traceID := requestTraceID(w, r)
	resource := "audit_ledger"
	action := "audit_status_rejected"
	if isReplay {
		action = "audit_replay_rejected"
	}

	claims, check, ok := parseAuditBearerClaims(w, r, guard, auditStore, resource)
	if !ok {
		return
	}
	if hasGlobalConfigScopeParams(r) {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorSubject: scopeStringPtr(claims.Subject),
			Action:       action,
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("SCOPE_INVALID"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "permission": perm, "reason": "global_endpoint_rejects_scope"},
		})
		WriteJSON(w, http.StatusBadRequest, "全局审计接口不支持作用域参数", map[string]string{"error_code": "SCOPE_INVALID"})
		return
	}
	if auditStore == nil {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorSubject: scopeStringPtr(claims.Subject),
			Action:       action,
			Resource:     resource,
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "permission": perm, "reason": "admin_store_nil"},
		})
		WriteJSON(w, http.StatusServiceUnavailable, "审计存储服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}

	authRes, err := auditStore.AuthorizeGlobalAuditWithAuthVersion(r.Context(), claims.Subject, perm, check)
	if err != nil || !authRes.Allowed {
		status := http.StatusForbidden
		errCode := authRes.ErrorCode
		msg := "权限不足"
		switch errCode {
		case "TOKEN_REVOKED":
			status = http.StatusUnauthorized
			msg = "Token 已失效，请重新登录"
			w.Header().Set("WWW-Authenticate", "Bearer")
		case "INVALID_TOKEN":
			status = http.StatusUnauthorized
			msg = "Token 已过期或无效"
			w.Header().Set("WWW-Authenticate", "Bearer")
		case "AUTHZ_POLICY_UNAVAILABLE":
			status = http.StatusServiceUnavailable
			msg = "授权策略不可用"
		default:
			if err != nil && errCode == "" {
				status = http.StatusServiceUnavailable
				errCode = "AUTHZ_POLICY_UNAVAILABLE"
				msg = "授权策略不可用"
			} else if errCode == "" {
				errCode = "PERMISSION_DENIED"
			}
		}
		var uidPtr *int
		if authRes.UserID > 0 {
			u := authRes.UserID
			uidPtr = &u
		}
		var avPtr *int64
		if authRes.AuthVersion > 0 {
			av := authRes.AuthVersion
			avPtr = &av
		}
		sub := strings.TrimSpace(authRes.Subject)
		if sub == "" {
			sub = claims.Subject
		}
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:          traceID,
			ActorID:          uidPtr,
			ActorSubject:     scopeStringPtr(sub),
			ActorAuthVersion: avPtr,
			Action:           action,
			Resource:         resource,
			Outcome:          "rejected",
			ErrorCode:        scopeStringPtr(errCode),
			SourcePlane:      "go_control",
			DeliveryMode:     "independent_tx",
			Details:          map[string]interface{}{"path": r.URL.Path, "permission": perm},
		})
		WriteJSON(w, status, msg, map[string]string{"error_code": errCode})
		return
	}

	if !isReplay {
		snap := auditStore.AuditObservabilitySnapshot()
		WriteJSON(w, http.StatusOK, "获取成功", snap)
		return
	}

	res, err := auditStore.ReplayDurableSpill(r.Context())
	if err != nil {
		if logger != nil {
			logger.Error("replay durable audit spill failed", "error", err.Error())
		}
		uid := authRes.UserID
		av := authRes.AuthVersion
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:          traceID,
			ActorID:          &uid,
			ActorSubject:     scopeStringPtr(authRes.Subject),
			ActorAuthVersion: &av,
			Action:           "audit_replay_failed",
			Resource:         resource,
			Outcome:          "rejected",
			ErrorCode:        scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
			SourcePlane:      "go_control",
			DeliveryMode:     "independent_tx",
			Details:          map[string]interface{}{"path": r.URL.Path, "permission": perm},
		})
		WriteJSON(w, http.StatusServiceUnavailable, "审计回放失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}
	WriteJSON(w, http.StatusOK, "回放完成", res)
}

func coalesceAuditScopeParam(headerVal string, queryVal string) (string, bool) {
	h := strings.TrimSpace(headerVal)
	q := strings.TrimSpace(queryVal)
	if h != "" && q != "" && h != q {
		return "", false
	}
	if h != "" {
		return h, true
	}
	return q, true
}

func auditScopesAllowKB(scopes adminstore.AuditReadScopes, kb adminstore.KnowledgeBaseItem) bool {
	if scopes.HasGlobal {
		return true
	}
	if _, ok := scopes.Tenants[kb.TenantID]; ok {
		return true
	}
	for _, p := range scopes.Projects {
		if p.TenantID == kb.TenantID && p.ProjectID == kb.ProjectID {
			return true
		}
	}
	for _, k := range scopes.KBs {
		if k.TenantID == kb.TenantID && k.ProjectID == kb.ProjectID && k.KBID == kb.ID {
			return true
		}
	}
	return false
}

func mapAuditScopesAuthError(errCode string, err error) (int, string, string) {
	switch errCode {
	case "TOKEN_REVOKED":
		return http.StatusUnauthorized, "TOKEN_REVOKED", "Token 已失效，请重新登录"
	case "INVALID_TOKEN":
		return http.StatusUnauthorized, "INVALID_TOKEN", "Token 已过期或无效"
	case "AUTHZ_POLICY_UNAVAILABLE":
		return http.StatusServiceUnavailable, "AUTHZ_POLICY_UNAVAILABLE", "授权策略不可用"
	}
	if err != nil {
		return http.StatusServiceUnavailable, "AUTHZ_POLICY_UNAVAILABLE", "授权策略不可用"
	}
	return http.StatusForbidden, "PERMISSION_DENIED", "权限不足"
}

func handleAdminAuditEventsList(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	auditStore adminAuditLedgerStore,
	kbStore adminKBStore,
) {
	writer := resolveAuditLedgerWriter(guard, auditStore)
	traceID := requestTraceID(w, r)
	claims, check, ok := parseAuditBearerClaims(w, r, guard, auditStore, "audit_ledger")
	if !ok {
		return
	}

	effTenant, okT := coalesceAuditScopeParam(r.Header.Get("x-tenant-id"), r.URL.Query().Get("tenant_id"))
	effProject, okP := coalesceAuditScopeParam(r.Header.Get("x-project-id"), r.URL.Query().Get("project_id"))
	effKB, okK := coalesceAuditScopeParam(r.Header.Get("x-kb-id"), r.URL.Query().Get("kb_id"))
	if !okT || !okP || !okK {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorSubject: scopeStringPtr(claims.Subject),
			TenantID:     scopeStringPtr(effTenant),
			ProjectID:    scopeStringPtr(effProject),
			KBID:         scopeStringPtr(effKB),
			Action:       "audit_read_rejected",
			Resource:     "audit_ledger",
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("KB_CROSS_SCOPE"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "conflicting_header_and_query_scope"},
		})
		WriteJSON(w, http.StatusBadRequest, "作用域请求头与查询参数冲突", map[string]string{"error_code": "KB_CROSS_SCOPE"})
		return
	}

	var actorIDFilter *int
	if rawActor := strings.TrimSpace(r.URL.Query().Get("actor_id")); rawActor != "" {
		v, pErr := strconv.Atoi(rawActor)
		if pErr != nil || v <= 0 {
			WriteJSON(w, http.StatusBadRequest, "actor_id 参数无效", map[string]string{"error_code": "INVALID_QUERY"})
			return
		}
		actorIDFilter = &v
	}
	page := 1
	if rawPage := strings.TrimSpace(r.URL.Query().Get("page")); rawPage != "" {
		v, pErr := strconv.Atoi(rawPage)
		if pErr != nil || v < 1 {
			WriteJSON(w, http.StatusBadRequest, "page 参数无效", map[string]string{"error_code": "INVALID_QUERY"})
			return
		}
		page = v
	}
	pageSize := 20
	if rawSize := strings.TrimSpace(r.URL.Query().Get("page_size")); rawSize != "" {
		v, pErr := strconv.Atoi(rawSize)
		if pErr != nil || v < 1 {
			WriteJSON(w, http.StatusBadRequest, "page_size 参数无效", map[string]string{"error_code": "INVALID_QUERY"})
			return
		}
		if v > 100 {
			v = 100
		}
		pageSize = v
	}

	if auditStore == nil {
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorSubject: scopeStringPtr(claims.Subject),
			TenantID:     scopeStringPtr(effTenant),
			ProjectID:    scopeStringPtr(effProject),
			KBID:         scopeStringPtr(effKB),
			Action:       "audit_read_rejected",
			Resource:     "audit_ledger",
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path, "reason": "audit_store_nil"},
		})
		WriteJSON(w, http.StatusServiceUnavailable, "审计存储服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}

	scopes, authErr := auditStore.ResolveAuditReadScopesWithAuthVersion(r.Context(), claims.Subject, "logs:read", check)
	if authErr != nil || scopes.ErrorCode != "" {
		status, errCode, msg := mapAuditScopesAuthError(scopes.ErrorCode, authErr)
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		var uidPtr *int
		if scopes.UserID > 0 {
			u := scopes.UserID
			uidPtr = &u
		}
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:      traceID,
			ActorID:      uidPtr,
			ActorSubject: scopeStringPtr(claims.Subject),
			TenantID:     scopeStringPtr(effTenant),
			ProjectID:    scopeStringPtr(effProject),
			KBID:         scopeStringPtr(effKB),
			Action:       "audit_read_rejected",
			Resource:     "audit_ledger",
			Outcome:      "rejected",
			ErrorCode:    scopeStringPtr(errCode),
			SourcePlane:  "go_control",
			DeliveryMode: "independent_tx",
			Details:      map[string]interface{}{"path": r.URL.Path},
		})
		WriteJSON(w, status, msg, map[string]string{"error_code": errCode})
		return
	}

	var uidPtr *int
	if scopes.UserID > 0 {
		u := scopes.UserID
		uidPtr = &u
	}
	var avPtr *int64
	if scopes.AuthVersion > 0 {
		av := scopes.AuthVersion
		avPtr = &av
	}
	sub := strings.TrimSpace(scopes.Subject)
	if sub == "" {
		sub = claims.Subject
	}

	query := adminstore.AuditEventListQuery{
		TraceID:   strings.TrimSpace(r.URL.Query().Get("trace_id")),
		EventID:   strings.TrimSpace(r.URL.Query().Get("event_id")),
		Action:    strings.TrimSpace(r.URL.Query().Get("action")),
		Outcome:   strings.TrimSpace(r.URL.Query().Get("outcome")),
		Resource:  strings.TrimSpace(r.URL.Query().Get("resource")),
		TenantID:  effTenant,
		ProjectID: effProject,
		KBID:      effKB,
		ActorID:   actorIDFilter,
		Page:      page,
		PageSize:  pageSize,
	}

	if effKB != "" {
		if kbStore == nil {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         scopeStringPtr(effTenant),
				ProjectID:        scopeStringPtr(effProject),
				KBID:             scopeStringPtr(effKB),
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path, "reason": "kb_store_nil"},
			})
			WriteJSON(w, http.StatusServiceUnavailable, "知识库数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		kbItem, kbErr := kbStore.GetKnowledgeBase(r.Context(), effKB)
		if errors.Is(kbErr, adminstore.ErrKBNotFound) {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         scopeStringPtr(effTenant),
				ProjectID:        scopeStringPtr(effProject),
				KBID:             scopeStringPtr(effKB),
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("KB_NOT_FOUND"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path, "kb_id": effKB},
			})
			WriteJSON(w, http.StatusNotFound, "知识库不存在", map[string]string{"error_code": "KB_NOT_FOUND"})
			return
		}
		if kbErr != nil {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         scopeStringPtr(effTenant),
				ProjectID:        scopeStringPtr(effProject),
				KBID:             scopeStringPtr(effKB),
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path, "kb_id": effKB},
			})
			WriteJSON(w, http.StatusServiceUnavailable, "查询知识库失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		if (effTenant != "" && effTenant != kbItem.TenantID) || (effProject != "" && effProject != kbItem.ProjectID) {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         scopeStringPtr(effTenant),
				ProjectID:        scopeStringPtr(effProject),
				KBID:             scopeStringPtr(effKB),
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("KB_CROSS_SCOPE"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path, "kb_id": effKB},
			})
			WriteJSON(w, http.StatusBadRequest, "知识库与请求作用域冲突", map[string]string{"error_code": "KB_CROSS_SCOPE"})
			return
		}
		scopedAllowed := auditScopesAllowKB(scopes, kbItem)
		if scopedAllowed && guard.adminStore != nil {
			scopedReq := r.Clone(r.Context())
			if check.Active() {
				scopedReq = scopedReq.WithContext(withAuthVersionCheckContext(scopedReq.Context(), check))
			}
			scopedReq.Header.Set("x-auth-user-name", claims.Subject)
			if scopes.UserID > 0 {
				scopedReq.Header.Set("x-auth-user-id", strconv.Itoa(scopes.UserID))
			}
			scopedAllowed = guard.checkPermissionWithScope(scopedReq, "logs:read", kbScopeMap(kbItem))
		}
		if !scopedAllowed {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         &kbItem.TenantID,
				ProjectID:        &kbItem.ProjectID,
				KBID:             &kbItem.ID,
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("PERMISSION_DENIED"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path, "kb_id": kbItem.ID},
			})
			WriteJSON(w, http.StatusForbidden, "权限不足", map[string]string{"error_code": "PERMISSION_DENIED"})
			return
		}
		query.TenantID = kbItem.TenantID
		query.ProjectID = kbItem.ProjectID
		query.KBID = kbItem.ID
	} else {
		if !scopes.HasAnyAuthorizedScope() || !scopes.AllowsExplicitFilter(effTenant, effProject) {
			emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
				TraceID:          traceID,
				ActorID:          uidPtr,
				ActorSubject:     scopeStringPtr(sub),
				ActorAuthVersion: avPtr,
				TenantID:         scopeStringPtr(effTenant),
				ProjectID:        scopeStringPtr(effProject),
				Action:           "audit_read_rejected",
				Resource:         "audit_ledger",
				Outcome:          "rejected",
				ErrorCode:        scopeStringPtr("PERMISSION_DENIED"),
				SourcePlane:      "go_control",
				DeliveryMode:     "independent_tx",
				Details:          map[string]interface{}{"path": r.URL.Path},
			})
			WriteJSON(w, http.StatusForbidden, "权限不足", map[string]string{"error_code": "PERMISSION_DENIED"})
			return
		}
	}

	res, err := auditStore.ListAuditEvents(r.Context(), query, &scopes)
	if err != nil {
		if logger != nil {
			logger.Error("list admin audit events failed", "error", err.Error())
		}
		emitAuditRejection(r.Context(), writer, guard.rejectionSink, adminstore.AuditEventRequest{
			TraceID:          traceID,
			ActorID:          uidPtr,
			ActorSubject:     scopeStringPtr(sub),
			ActorAuthVersion: avPtr,
			TenantID:         scopeStringPtr(effTenant),
			ProjectID:        scopeStringPtr(effProject),
			KBID:             scopeStringPtr(effKB),
			Action:           "audit_read_failed",
			Resource:         "audit_ledger",
			Outcome:          "rejected",
			ErrorCode:        scopeStringPtr("ADMIN_STORE_UNAVAILABLE"),
			SourcePlane:      "go_control",
			DeliveryMode:     "independent_tx",
			Details:          map[string]interface{}{"path": r.URL.Path},
		})
		WriteJSON(w, http.StatusServiceUnavailable, "查询审计事件失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
		return
	}
	WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
		"items":     res.Items,
		"total":     res.Total,
		"page":      page,
		"page_size": pageSize,
	})
}
