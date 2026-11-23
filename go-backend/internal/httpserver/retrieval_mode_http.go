package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"path"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const retrievalModeCanonicalPath = "/api/v1/admin/config/retrieval/mode"

type retrievalModeTraceCtxKey struct{}

type retrievalModeAuthzStore interface {
	AuthorizeGlobalConfig(ctx context.Context, subject string, perm string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult
}

type retrievalModeAuthzVersionStore interface {
	AuthorizeGlobalConfigWithAuthVersion(ctx context.Context, subject string, perm string, scopeValid func() bool, check adminstore.AuthVersionCheck) adminstore.ConfigGlobalAuthzResult
}

var _ retrievalModeAuthzVersionStore = (*adminstore.Client)(nil)

type opsWriteFreezeChecker interface {
	CheckOpsWriteAllowed(ctx context.Context) error
}

type retrievalModeCASStore interface {
	GetRetrievalMode(ctx context.Context) (adminstore.RetrievalModeDTO, error)
	CompareAndSwapRetrievalMode(ctx context.Context, in adminstore.RetrievalModeInput, actor adminstore.RetrievalModeActor) (adminstore.RetrievalModeDTO, error)
}

type retrievalModeHandlerOptions struct {
	readGateOpen  bool
	writeGateOpen bool
	authzStore    retrievalModeAuthzStore
	casStore      retrievalModeCASStore
	cfg           config.Config
	logger        *slog.Logger
}

func asRetrievalModeAuthzStore(store interface{}) retrievalModeAuthzStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(retrievalModeAuthzStore)
	return typed
}

func asRetrievalModeCASStore(store interface{}) retrievalModeCASStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(retrievalModeCASStore)
	return typed
}

func retrievalModeTraceFromContext(ctx context.Context) (string, bool) {
	if ctx == nil {
		return "", false
	}
	traceID, ok := ctx.Value(retrievalModeTraceCtxKey{}).(string)
	if !ok || !validRetrievalTraceHex(traceID) {
		return "", false
	}
	return traceID, true
}

func validRetrievalTraceHex(s string) bool {
	if len(s) != 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isRetrievalModeTraceTarget(u *url.URL) bool {
	if u == nil {
		return false
	}
	if matchesRetrievalModeSubpath(u.Path) {
		return true
	}
	if u.RawPath != "" && matchesRetrievalModeSubpath(u.RawPath) {
		return true
	}
	return false
}

func matchesRetrievalModeSubpath(raw string) bool {
	if raw == "" {
		return false
	}
	rawCandidates := []string{raw}
	if unescaped, err := url.PathUnescape(raw); err == nil && unescaped != raw {
		rawCandidates = append(rawCandidates, unescaped)
	}
	const prefix = "/api/v1/admin/config/"
	for _, rawCandidate := range rawCandidates {
		cleaned := path.Clean(rawCandidate)
		if !strings.HasPrefix(cleaned, prefix) {
			continue
		}
		rest := cleaned[len(prefix):]
		rawSegs := strings.Split(rest, "/")
		segs := make([]string, 0, len(rawSegs))
		for _, seg := range rawSegs {
			if seg != "" {
				segs = append(segs, seg)
			}
		}
		if len(segs) == 2 && isRetrievalModeCategoryKey(segs[0], segs[1]) {
			return true
		}
	}
	return false
}

func isRetrievalModeCategoryKey(category string, key string) bool {
	normCat := strings.TrimSpace(category)
	normCat = normalizeAdminConfigCategory(normCat)
	return strings.EqualFold(normCat, "retrieval") && strings.EqualFold(strings.TrimSpace(key), "mode")
}

// RetrievalModeTraceGuard strips any inbound client trace/propagation headers on
// retrieval/mode routes, generates one opaque 32-hex crypto/rand trace ID into
// private request context, and fails closed with 503 if RNG fails.
func RetrievalModeTraceGuard(next http.Handler, randRead func([]byte) (int, error)) http.Handler {
	if randRead == nil {
		randRead = rand.Read
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r == nil || !isRetrievalModeTraceTarget(r.URL) {
			next.ServeHTTP(w, r)
			return
		}
		for k := range r.Header {
			if strings.EqualFold(k, traceHeader) {
				delete(r.Header, k)
			}
		}
		for _, h := range []string{
			"x-auth-user-id",
			"x-auth-user-name",
			"x-auth-user-email",
			"x-authz-permission",
			"x-authz-reason",
			"x-scope-tenant-id",
		} {
			r.Header.Del(h)
		}

		var buf [16]byte
		n, err := randRead(buf[:])
		if err != nil || n != len(buf) {
			w.Header().Del(traceHeader)
			w.Header().Set("Cache-Control", "no-store")
			markRouteOwner(w, "go-native")
			WriteJSON(w, http.StatusServiceUnavailable, "配置数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		traceID := hex.EncodeToString(buf[:])
		ctx := context.WithValue(r.Context(), retrievalModeTraceCtxKey{}, traceID)
		r = r.WithContext(ctx)
		r.Header.Set(traceHeader, traceID)
		w.Header().Set(traceHeader, traceID)
		next.ServeHTTP(w, r)
	})
}

func buildRetrievalModeNativeHandler(opts retrievalModeHandlerOptions) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")

		perm := "config:write"
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			perm = "config:read"
		}

		if !strings.EqualFold(strings.TrimSpace(opts.cfg.RBACAuthzMode), "go_db") ||
			!opts.cfg.RBACEnforceBusinessAPI ||
			strings.TrimSpace(opts.cfg.AdminSecretKey) == "" ||
			opts.authzStore == nil {
			writeRetrievalModeAuthError(w, r, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
			return
		}

		authValues := r.Header.Values("Authorization")
		if len(authValues) == 0 {
			emitRetrievalModeRejection(r, w, opts, perm, "UNAUTHORIZED", "missing_or_invalid_auth", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
			return
		}
		if len(authValues) >= 2 {
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_TOKEN", "invalid_token", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
			return
		}
		rawAuth := authValues[0]
		if strings.TrimSpace(rawAuth) == "" {
			emitRetrievalModeRejection(r, w, opts, perm, "UNAUTHORIZED", "missing_or_invalid_auth", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
			return
		}
		if strings.Contains(rawAuth, ",") {
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_TOKEN", "invalid_token", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
			return
		}
		token, ok := extractBearerToken(rawAuth)
		if !ok {
			emitRetrievalModeRejection(r, w, opts, perm, "UNAUTHORIZED", "missing_or_invalid_auth", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
			return
		}
		claims, err := newAdminJWTVerifier(opts.cfg.AdminSecretKey).verify(token)
		if err != nil {
			if errors.Is(err, errAdminJWTExpired) {
				emitRetrievalModeRejection(r, w, opts, perm, "TOKEN_EXPIRED", "token_expired", nil, "")
				writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "TOKEN_EXPIRED", true)
				return
			}
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_TOKEN", "invalid_token", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
			return
		}

		if opts.cfg.AuthVersionEnforce && !claims.HasAuthVersion {
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_TOKEN", "invalid_token", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
			return
		}
		check := claims.authVersionCheck(opts.cfg.AuthVersionEnforce)
		var authRes adminstore.ConfigGlobalAuthzResult
		if check.Active() {
			vStore, ok := opts.authzStore.(retrievalModeAuthzVersionStore)
			if !ok {
				writeRetrievalModeAuthError(w, r, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
				return
			}
			authRes = vStore.AuthorizeGlobalConfigWithAuthVersion(r.Context(), claims.Subject, perm, func() bool {
				return !hasGlobalConfigScopeParams(r)
			}, check)
		} else {
			authRes = opts.authzStore.AuthorizeGlobalConfig(r.Context(), claims.Subject, perm, func() bool {
				return !hasGlobalConfigScopeParams(r)
			})
		}
		switch authRes.Outcome {
		case adminstore.ConfigGlobalAuthzIdentityRejected:
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_TOKEN", "invalid_token", nil, "")
			writeRetrievalModeAuthError(w, r, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
			return
		case adminstore.ConfigGlobalAuthzInvalidScope:
			emitRetrievalModeRejection(r, w, opts, perm, "INVALID_SCOPE", "invalid_scope", nil, claims.Subject)
			writeRetrievalModeAuthError(w, r, http.StatusBadRequest, "全局配置接口不支持作用域参数", "INVALID_SCOPE", false)
			return
		case adminstore.ConfigGlobalAuthzDenied:
			emitRetrievalModeRejection(r, w, opts, perm, "PERMISSION_DENIED", "permission_denied", nil, claims.Subject)
			writeRetrievalModeAuthError(w, r, http.StatusForbidden, "权限不足", "PERMISSION_DENIED", false)
			return
		case adminstore.ConfigGlobalAuthzAllowed:
			if authRes.UserID < 1 {
				writeRetrievalModeAuthError(w, r, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
				return
			}
		default:
			writeRetrievalModeAuthError(w, r, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
			return
		}

		if r.URL.Path != retrievalModeCanonicalPath || r.URL.RawPath != "" {
			writeRetrievalModeJSON(w, r, http.StatusNotFound, "配置不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		switch r.Method {
		case http.MethodDelete:
			uid := int(authRes.UserID)
			emitRetrievalModeRejection(r, w, opts, perm, "CONFIG_CAS_REQUIRED", "delete_requires_cas", &uid, claims.Subject)
			writeRetrievalModeJSON(w, r, http.StatusConflict, "此配置仅支持带版本的单项更新", map[string]string{"error_code": "CONFIG_CAS_REQUIRED"})
			return
		case http.MethodGet:
			if !opts.readGateOpen || opts.casStore == nil {
				writeRetrievalModeJSON(w, r, http.StatusServiceUnavailable, "配置数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			dto, err := opts.casStore.GetRetrievalMode(r.Context())
			if err != nil {
				var rmErr *adminstore.RetrievalModeError
				rmCode := "ADMIN_STORE_UNAVAILABLE"
				if errors.As(err, &rmErr) && rmErr != nil {
					rmCode = rmErr.Code
				}
				uid := int(authRes.UserID)
				emitRetrievalModeRejection(r, w, opts, perm, rmCode, "retrieval_mode_error", &uid, claims.Subject)
				writeRetrievalModeMappedError(w, r, err)
				return
			}
			writeRetrievalModeJSON(w, r, http.StatusOK, "获取成功", dto)
		case http.MethodPut:
			if opts.cfg.OpsWriteFreezeCheckEnabled {
				var checker opsWriteFreezeChecker
				if c, ok := opts.casStore.(opsWriteFreezeChecker); ok && c != nil {
					checker = c
				} else if c, ok := opts.authzStore.(opsWriteFreezeChecker); ok && c != nil {
					checker = c
				}
				var freezeErr error
				if checker == nil {
					freezeErr = adminstore.ErrOpsWriteFreezeUnavailable
				} else {
					freezeErr = checker.CheckOpsWriteAllowed(r.Context())
				}
				if freezeErr != nil {
					uid := int(authRes.UserID)
					if errors.Is(freezeErr, adminstore.ErrOpsWriteFrozen) {
						emitRetrievalModeRejection(r, w, opts, perm, "WRITE_FROZEN", "ops_write_freeze_rejected", &uid, claims.Subject)
						writeRetrievalModeJSON(w, r, http.StatusServiceUnavailable, "系统写冻结中，暂不支持写入", map[string]string{"error_code": "WRITE_FROZEN"})
						return
					}
					emitRetrievalModeRejection(r, w, opts, perm, "WRITE_FREEZE_UNAVAILABLE", "ops_write_freeze_rejected", &uid, claims.Subject)
					writeRetrievalModeJSON(w, r, http.StatusServiceUnavailable, "写冻结状态不可用", map[string]string{"error_code": "WRITE_FREEZE_UNAVAILABLE"})
					return
				}
			}
			in, err := ParseRetrievalModeRequest(opts.writeGateOpen && opts.casStore != nil, r.Header.Values("Content-Type"), r.Body)
			if err != nil {
				var rmErr *adminstore.RetrievalModeError
				rmCode := "ADMIN_STORE_UNAVAILABLE"
				if errors.As(err, &rmErr) && rmErr != nil {
					rmCode = rmErr.Code
				}
				uid := int(authRes.UserID)
				emitRetrievalModeRejection(r, w, opts, perm, rmCode, "retrieval_mode_error", &uid, claims.Subject)
				writeRetrievalModeMappedError(w, r, err)
				return
			}
			traceID, ok := retrievalModeTraceFromContext(r.Context())
			if !ok || !validRetrievalTraceHex(traceID) {
				writeRetrievalModeJSON(w, r, http.StatusServiceUnavailable, "配置数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			dto, err := opts.casStore.CompareAndSwapRetrievalMode(r.Context(), in, adminstore.RetrievalModeActor{
				ID:      authRes.UserID,
				TraceID: traceID,
			})
			if err != nil {
				var rmErr *adminstore.RetrievalModeError
				rmCode := "ADMIN_STORE_UNAVAILABLE"
				if errors.As(err, &rmErr) && rmErr != nil {
					rmCode = rmErr.Code
				}
				uid := int(authRes.UserID)
				emitRetrievalModeRejection(r, w, opts, perm, rmCode, "retrieval_mode_error", &uid, claims.Subject)
				writeRetrievalModeMappedError(w, r, err)
				return
			}
			writeRetrievalModeJSON(w, r, http.StatusOK, "更新成功", dto)
		default:
			writeRetrievalModeJSON(w, r, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}

func hasGlobalConfigScopeParams(r *http.Request) bool {
	if r == nil {
		return false
	}
	for _, headerName := range []string{"x-tenant-id", "x-project-id", "x-kb-id"} {
		for _, value := range r.Header.Values(headerName) {
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	query := r.URL.Query()
	for _, paramName := range []string{"tenant_id", "project_id", "kb_id"} {
		for _, value := range query[paramName] {
			if strings.TrimSpace(value) != "" {
				return true
			}
		}
	}
	return false
}

func writeRetrievalModeJSON(w http.ResponseWriter, r *http.Request, status int, message string, data interface{}) {
	w.Header().Set("Cache-Control", "no-store")
	markRouteOwner(w, "go-native")
	if r != nil {
		if traceID, ok := retrievalModeTraceFromContext(r.Context()); ok {
			w.Header().Set(traceHeader, traceID)
		} else {
			w.Header().Del(traceHeader)
		}
	} else {
		w.Header().Del(traceHeader)
	}
	WriteJSON(w, status, message, data)
}

func resolveRetrievalModeRejectionWriter(opts retrievalModeHandlerOptions) (auditRejectionLedgerWriter, *adminstore.StandaloneRejectionSink) {
	if opts.authzStore != nil {
		if rw, ok := opts.authzStore.(auditRejectionLedgerWriter); ok {
			return rw, nil
		}
	}
	if opts.casStore != nil {
		if rw, ok := opts.casStore.(auditRejectionLedgerWriter); ok {
			return rw, nil
		}
	}
	if strings.TrimSpace(opts.cfg.AuditRejectionSpillPath) != "" {
		return nil, adminstore.NewStandaloneRejectionSink(opts.cfg, nil)
	}
	return nil, nil
}

func emitRetrievalModeRejection(r *http.Request, w http.ResponseWriter, opts retrievalModeHandlerOptions, perm string, errorCode string, reason string, actorID *int, actorSub string) {
	writer, sink := resolveRetrievalModeRejectionWriter(opts)
	if writer == nil && sink == nil {
		return
	}
	ec := errorCode
	var tracePtr *string
	if r != nil {
		if tid, ok := retrievalModeTraceFromContext(r.Context()); ok {
			tracePtr = &tid
		} else {
			tracePtr = scopeStringPtr(r.Header.Get(traceHeader))
		}
	}
	if tracePtr == nil && w != nil {
		tracePtr = scopeStringPtr(w.Header().Get(traceHeader))
	}
	ctx := context.Background()
	if r != nil {
		ctx = r.Context()
	}
	emitAuditRejection(ctx, writer, sink, adminstore.AuditEventRequest{
		TraceID:      tracePtr,
		ActorID:      actorID,
		ActorSubject: scopeStringPtr(actorSub),
		Action:       "retrieval_mode_rejected",
		Resource:     "admin_config",
		Outcome:      "rejected",
		ErrorCode:    &ec,
		SourcePlane:  "go_control",
		DeliveryMode: "independent_tx",
		Details:      map[string]interface{}{"permission": perm, "reason": reason, "path": retrievalModeCanonicalPath},
	})
}

func writeRetrievalModeAuthError(w http.ResponseWriter, r *http.Request, status int, message string, errorCode string, challenge bool) {
	if challenge {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeRetrievalModeJSON(w, r, status, message, map[string]string{"error_code": errorCode})
}

func writeRetrievalModeMappedError(w http.ResponseWriter, r *http.Request, err error) {
	var rmErr *adminstore.RetrievalModeError
	if errors.As(err, &rmErr) && rmErr != nil {
		writeRetrievalModeJSON(w, r, rmErr.Status, rmErr.Message, map[string]string{"error_code": rmErr.Code})
		return
	}
	writeRetrievalModeJSON(w, r, http.StatusServiceUnavailable, "配置数据服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
}
