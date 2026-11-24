package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/scope"
)

type apiKeyPrincipalCtxKey struct{}

type APIKeyPrincipal struct {
	KeyUID       string
	Name         string
	OwnerUserID  int
	OwnerSubject string
	OwnerEmail   string
	AuthVersion  int64
	KBIDs        []string
	AgentUID     string
	Permissions  []string
	RateLimitRPM int
}

func withAPIKeyPrincipalContext(ctx context.Context, principal APIKeyPrincipal) context.Context {
	return context.WithValue(ctx, apiKeyPrincipalCtxKey{}, principal)
}

func apiKeyPrincipalFromContext(ctx context.Context) (APIKeyPrincipal, bool) {
	if ctx == nil {
		return APIKeyPrincipal{}, false
	}
	principal, ok := ctx.Value(apiKeyPrincipalCtxKey{}).(APIKeyPrincipal)
	return principal, ok
}

type adminAPIKeyStore interface {
	AuthenticateAPIKey(ctx context.Context, plaintextToken string) (adminstore.AuthenticatedAPIKey, error)
	AuthenticateAPIKeyByUID(ctx context.Context, keyUID string) (adminstore.AuthenticatedAPIKey, error)
	RecordAPIKeyUsage(ctx context.Context, keyUID string) error
}

var _ adminAPIKeyStore = (*adminstore.Client)(nil)

// APIKeyRateLimiter enforces per-key sliding-window requests-per-minute limits.
type APIKeyRateLimiter struct {
	mu      sync.Mutex
	windows map[string][]time.Time
}

func newAPIKeyRateLimiter() *APIKeyRateLimiter {
	return &APIKeyRateLimiter{
		windows: make(map[string][]time.Time),
	}
}

var fallbackAPIKeyRateLimiter = newAPIKeyRateLimiter()

func (l *APIKeyRateLimiter) Allow(keyUID string, rpm int, now time.Time) bool {
	if l == nil {
		return true
	}
	if rpm <= 0 {
		rpm = 60
	}
	cutoff := now.Add(-time.Minute)
	l.mu.Lock()
	defer l.mu.Unlock()
	prev := l.windows[keyUID]
	kept := prev[:0]
	for _, ts := range prev {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	if len(kept) >= rpm {
		l.windows[keyUID] = kept
		return false
	}
	kept = append(kept, now)
	l.windows[keyUID] = kept
	return true
}

func (g businessPermissionGuard) rateLimiter() *APIKeyRateLimiter {
	if g.apiKeyLimiter != nil {
		return g.apiKeyLimiter
	}
	return fallbackAPIKeyRateLimiter
}

func extractAPIKeyCredential(r *http.Request) (string, bool) {
	if r == nil {
		return "", false
	}
	if rawKey := strings.TrimSpace(r.Header.Get("X-API-Key")); rawKey != "" {
		return rawKey, true
	}
	if tok, ok := extractBearerToken(r.Header.Get("Authorization")); ok && strings.HasPrefix(tok, "gi_live_") {
		return tok, true
	}
	return "", false
}

func apiKeyHasPermission(permissions []string, required string) bool {
	req := strings.TrimSpace(required)
	if req == "" {
		return true
	}
	for _, p := range permissions {
		if strings.TrimSpace(p) == req {
			return true
		}
	}
	return false
}

func (g businessPermissionGuard) allowAPIKeyRequest(
	w http.ResponseWriter,
	r *http.Request,
	token string,
	permission string,
	scopeMap map[string]string,
) bool {
	keyStore, hasStore := g.adminStore.(adminAPIKeyStore)
	if g.adminStore == nil || !hasStore {
		g.logger.Error("admin store unavailable for api key auth, fail closed", "permission", permission)
		g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", "AUTHZ_UNAVAILABLE", "api_key_store_unavailable", nil, "", nil, scopeMap)
		WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
			"error_code": "AUTHZ_UNAVAILABLE",
		})
		return false
	}

	authKey, err := keyStore.AuthenticateAPIKey(r.Context(), token)
	if err != nil {
		errCode := "AUTHZ_UNAVAILABLE"
		status := http.StatusServiceUnavailable
		msg := "授权服务不可用"
		reason := "api_key_auth_error"
		switch {
		case errors.Is(err, adminstore.ErrInvalidAPIKey):
			errCode = "INVALID_API_KEY"
			status = http.StatusUnauthorized
			msg = "API Key 无效"
			reason = "invalid_api_key"
		case errors.Is(err, adminstore.ErrAPIKeyRevoked):
			errCode = "API_KEY_REVOKED"
			status = http.StatusUnauthorized
			msg = "API Key 已被吊销"
			reason = "api_key_revoked"
		case errors.Is(err, adminstore.ErrAPIKeyExpired):
			errCode = "API_KEY_EXPIRED"
			status = http.StatusUnauthorized
			msg = "API Key 已过期"
			reason = "api_key_expired"
		case errors.Is(err, authz.ErrTokenRevoked):
			errCode = "TOKEN_REVOKED"
			status = http.StatusUnauthorized
			msg = "关联账号凭证已失效"
			reason = "owner_auth_version_revoked"
		}
		g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", errCode, reason, nil, "", nil, scopeMap)
		if status == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", "Bearer")
		}
		WriteJSON(w, status, msg, map[string]interface{}{
			"error_code": errCode,
		})
		return false
	}

	ownerID := authKey.OwnerUserID
	ownerAV := authKey.AuthVersion
	if !g.rateLimiter().Allow(authKey.KeyUID, authKey.RateLimitRPM, time.Now().UTC()) {
		g.emitRejectionAudit(r, permission, "rate_limit_rejected", "api_key", "rejected", "RATE_LIMITED", "api_key_rpm_exceeded", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
		w.Header().Set("Retry-After", "60")
		WriteJSON(w, http.StatusTooManyRequests, "请求频率超出 API Key 限制", map[string]interface{}{
			"error_code": "RATE_LIMITED",
		})
		return false
	}

	if !apiKeyHasPermission(authKey.Permissions, permission) {
		g.emitRejectionAudit(r, permission, "authz_denied", "api_key", "denied", "API_KEY_PERMISSION_DENIED", "api_key_missing_permission", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
		WriteJSON(w, http.StatusForbidden, "API Key 缺少所需权限", map[string]interface{}{
			"error_code": "API_KEY_PERMISSION_DENIED",
			"permission": permission,
		})
		return false
	}

	vStore, ok := g.adminStore.(adminPermissionAuthVersionStore)
	if !ok {
		g.logger.Error("admin store does not support auth_version check for api key owner, fail closed", "permission", permission)
		g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", "AUTHZ_UNAVAILABLE", "auth_version_store_unsupported", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
		WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
			"error_code": "AUTHZ_UNAVAILABLE",
		})
		return false
	}

	check := adminstore.AuthVersionCheck{
		Enforce:        true,
		HasUID:         authKey.OwnerUserID > 0,
		UID:            int64(authKey.OwnerUserID),
		HasAuthVersion: true,
		AuthVersion:    authKey.AuthVersion,
	}
	result, err := vStore.CheckPermissionWithAuthVersion(r.Context(), authKey.OwnerSubject, permission, scopeMap, check)
	if err != nil {
		if errors.Is(err, authz.ErrTokenRevoked) {
			g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", "TOKEN_REVOKED", "owner_token_revoked", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "关联账号凭证已失效", map[string]interface{}{"error_code": "TOKEN_REVOKED"})
			return false
		}
		if errors.Is(err, authz.ErrUnauthorized) {
			g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", "INVALID_TOKEN", "owner_unauthorized", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "关联账号凭证无效", map[string]interface{}{"error_code": "INVALID_TOKEN"})
			return false
		}
		g.emitRejectionAudit(r, permission, "authz_rejected", "api_key", "rejected", "AUTHZ_UNAVAILABLE", "owner_authz_error", &ownerID, authKey.OwnerSubject, &ownerAV, scopeMap)
		WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{"error_code": "AUTHZ_UNAVAILABLE"})
		return false
	}
	if !result.Allowed {
		g.auditDeniedWithScope(r, permission, result, false, scopeMap)
		WriteJSON(w, http.StatusForbidden, "API Key 所属账号权限不足", map[string]interface{}{
			"error_code": "PERMISSION_DENIED",
			"reason":     result.Reason,
		})
		return false
	}

	if result.UserID <= 0 {
		result.UserID = authKey.OwnerUserID
	}
	if result.AuthVersion <= 0 {
		result.AuthVersion = authKey.AuthVersion
	}
	if strings.TrimSpace(result.User) == "" {
		result.User = authKey.OwnerSubject
	}
	if strings.TrimSpace(result.Email) == "" {
		result.Email = authKey.OwnerEmail
	}
	*r = *r.WithContext(withAuthVersionCheckContext(r.Context(), check))
	g.propagateAuthzResult(r, permission, result)
	principal := APIKeyPrincipal{
		KeyUID:       authKey.KeyUID,
		Name:         authKey.Name,
		OwnerUserID:  authKey.OwnerUserID,
		OwnerSubject: authKey.OwnerSubject,
		OwnerEmail:   authKey.OwnerEmail,
		AuthVersion:  authKey.AuthVersion,
		KBIDs:        append([]string(nil), authKey.KBIDs...),
		AgentUID:     authKey.AgentUID,
		Permissions:  append([]string(nil), authKey.Permissions...),
		RateLimitRPM: authKey.RateLimitRPM,
	}
	*r = *r.WithContext(withAPIKeyPrincipalContext(r.Context(), principal))

	go func(uid string) {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = keyStore.RecordAPIKeyUsage(ctx, uid)
	}(authKey.KeyUID)

	return true
}

// EnforceAPIKeyKBScope constrains requestedKBIDs against the active APIKeyPrincipal.
// When no APIKeyPrincipal is present, requestedKBIDs passes through untouched.
func EnforceAPIKeyKBScope(r *http.Request, requestedKBIDs []string) ([]string, bool) {
	if r == nil {
		return requestedKBIDs, true
	}
	principal, hasKey := apiKeyPrincipalFromContext(r.Context())
	if !hasKey {
		return requestedKBIDs, true
	}
	if len(principal.KBIDs) == 0 {
		return nil, false
	}
	allowed := make(map[string]struct{}, len(principal.KBIDs))
	cleanAllowed := make([]string, 0, len(principal.KBIDs))
	for _, kb := range principal.KBIDs {
		trimmed := strings.TrimSpace(kb)
		if trimmed == "" {
			continue
		}
		if _, exists := allowed[trimmed]; !exists {
			allowed[trimmed] = struct{}{}
			cleanAllowed = append(cleanAllowed, trimmed)
		}
	}
	if len(cleanAllowed) == 0 {
		return nil, false
	}
	if len(requestedKBIDs) == 0 {
		return cleanAllowed, true
	}
	out := make([]string, 0, len(requestedKBIDs))
	seen := make(map[string]struct{}, len(requestedKBIDs))
	for _, raw := range requestedKBIDs {
		kb := strings.TrimSpace(raw)
		if kb == "" {
			continue
		}
		if _, ok := allowed[kb]; !ok {
			return nil, false
		}
		if _, dup := seen[kb]; !dup {
			seen[kb] = struct{}{}
			out = append(out, kb)
		}
	}
	if len(out) == 0 {
		return nil, false
	}
	return out, true
}

func enforceAPIKeyQARequestScope(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	permission string,
	target *scope.SearchTarget,
	scopeErr *scope.Error,
) (*scope.SearchTarget, *scope.Error, bool) {
	if r == nil {
		return target, scopeErr, true
	}
	principal, hasKey := apiKeyPrincipalFromContext(r.Context())
	if !hasKey {
		return target, scopeErr, true
	}
	if scopeErr != nil {
		if scopeErr.Code == scope.CodeScopeRequired {
			scopedIDs, ok := EnforceAPIKeyKBScope(r, nil)
			if !ok {
				guard.emitRejectionAudit(r, permission, "api_key_scope_denied", "kb_scope", "denied", "API_KEY_SCOPE_DENIED", "api_key_empty_kb_scope", optionalIntHeader(r, "x-auth-user-id"), principal.OwnerSubject, &principal.AuthVersion, nil)
				WriteJSON(w, http.StatusForbidden, "API Key 未绑定可访问的知识库", map[string]string{"error_code": "API_KEY_SCOPE_DENIED"})
				return nil, nil, false
			}
			return &scope.SearchTarget{KBIDs: scopedIDs}, nil, true
		}
		return target, scopeErr, true
	}
	if target == nil {
		return target, scopeErr, true
	}
	scopedIDs, ok := EnforceAPIKeyKBScope(r, target.KBIDs)
	if !ok {
		scopeMap := map[string]string{
			"x-tenant-id":  target.TenantID,
			"x-project-id": target.ProjectID,
			"x-kb-id":      strings.Join(target.KBIDs, ","),
		}
		guard.emitRejectionAudit(r, permission, "api_key_scope_denied", "kb_scope", "denied", "API_KEY_SCOPE_DENIED", "api_key_out_of_scope_kb", optionalIntHeader(r, "x-auth-user-id"), principal.OwnerSubject, &principal.AuthVersion, scopeMap)
		WriteJSON(w, http.StatusForbidden, "API Key 无权访问指定的知识库", map[string]string{"error_code": "API_KEY_SCOPE_DENIED"})
		return nil, nil, false
	}
	cloned := *target
	cloned.KBIDs = scopedIDs
	return &cloned, nil, true
}

func openAPIKeyReadSnapshotIfConfigured(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	primaryKBID string,
) (adminstore.ReadSnapshot, adminReadSnapshotStore, bool) {
	if r == nil {
		return adminstore.ReadSnapshot{}, nil, true
	}
	if _, hasKey := apiKeyPrincipalFromContext(r.Context()); !hasKey {
		return adminstore.ReadSnapshot{}, nil, true
	}
	snapshotStore := asAdminReadSnapshotStore(guard.adminStore)
	if snapshotStore == nil || strings.TrimSpace(primaryKBID) == "" {
		return adminstore.ReadSnapshot{}, nil, true
	}
	snap, ok := openGraphRouteReadSnapshot(w, r, logger, guard, snapshotStore, primaryKBID)
	if !ok {
		return adminstore.ReadSnapshot{}, nil, false
	}
	if err := snapshotStore.VerifyReadSnapshotActive(r.Context(), snap); err != nil {
		closeGraphRouteReadSnapshot(logger, snapshotStore, snap)
		writeReadSnapshotError(w, logger, err)
		return adminstore.ReadSnapshot{}, nil, false
	}
	if strings.TrimSpace(snap.SnapshotID) != "" {
		w.Header().Set("X-Read-Snapshot-ID", snap.SnapshotID)
	}
	return snap, snapshotStore, true
}
