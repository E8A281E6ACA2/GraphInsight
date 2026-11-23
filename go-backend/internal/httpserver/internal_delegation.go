package httpserver

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
	"graphinsight/go-backend/internal/orchestrator"
)

const (
	internalTokenHeader       = "X-Go-Internal-Token"
	internalIssGo             = "graphinsight-go"
	internalAudPython         = "graphinsight-python"
	internalIssPython         = "graphinsight-python"
	internalAudGo             = "graphinsight-go"
	internalTokTypeDelegation = "internal_delegation"
	internalTokTypeService    = "internal_service"
	internalTokTypeVerifier   = "internal_verifier"
	internalPlaneUser         = "user"
	internalPlaneSystem       = "system"
	internalSystemSubGo       = "system:go-control-plane"
)

var (
	errInternalAuthUnavailable = errors.New("internal service auth unavailable")
	errMissingInternalToken    = errors.New("missing internal token")
	errInvalidInternalToken    = errors.New("invalid internal token")
	errExpiredInternalToken    = errors.New("expired internal token")
	errForbiddenInternalToken  = errors.New("forbidden internal token")
	errScopeMismatchInternal   = errors.New("scope mismatch internal token")
)

type delegationPrincipalCtxKey struct{}

type DelegationPrincipal struct {
	UserID      int64
	AuthVersion int64
	Subject     string
	Permission  string
}

func withDelegationPrincipal(ctx context.Context, principal DelegationPrincipal) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, delegationPrincipalCtxKey{}, principal)
}

func delegationPrincipalFromContext(ctx context.Context) (DelegationPrincipal, bool) {
	if ctx == nil {
		return DelegationPrincipal{}, false
	}
	p, ok := ctx.Value(delegationPrincipalCtxKey{}).(DelegationPrincipal)
	if !ok || p.UserID < 1 {
		return DelegationPrincipal{}, false
	}
	return p, true
}

func resolveDelegationPrincipal(r *http.Request, fallbackPerm string) (DelegationPrincipal, bool) {
	if r == nil {
		return DelegationPrincipal{}, false
	}
	if p, ok := delegationPrincipalFromContext(r.Context()); ok && p.UserID >= 1 {
		if p.Permission == "" {
			p.Permission = fallbackPerm
		}
		if p.AuthVersion < 1 {
			if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.HasAuthVersion && check.AuthVersion >= 1 {
				p.AuthVersion = check.AuthVersion
			}
		}
		return p, true
	}
	if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.HasUID && check.UID >= 1 {
		sub := strings.TrimSpace(r.Header.Get("x-auth-user-email"))
		if sub == "" {
			sub = strings.TrimSpace(r.Header.Get("x-auth-user-name"))
		}
		return DelegationPrincipal{
			UserID:      check.UID,
			AuthVersion: check.AuthVersion,
			Subject:     sub,
			Permission:  fallbackPerm,
		}, true
	}
	return DelegationPrincipal{}, false
}

type DelegationScope struct {
	TenantID  string   `json:"tenant_id"`
	ProjectID string   `json:"project_id"`
	KBIDs     []string `json:"kb_ids"`
}

type InternalTokenClaims struct {
	Issuer    string
	Audience  string
	TokType   string
	Plane     string
	Subject   string
	UID       int64
	HasUID    bool
	AuthVer   int64
	HasAuthV  bool
	ActorUID  int64
	HasActor  bool
	Perm      string
	Route     string
	Method    string
	Scope     DelegationScope
	ScopeHash string
	TraceID   string
	JTI       string
	IssuedAt  int64
	NotBefore int64
	ExpiresAt int64
}

func validateInternalAuthSecret(cfg config.Config) error {
	secret := strings.TrimSpace(cfg.InternalServiceSecret)
	if secret == "" {
		return errInternalAuthUnavailable
	}
	adminSecret := strings.TrimSpace(cfg.AdminSecretKey)
	if adminSecret != "" && subtle.ConstantTimeCompare([]byte(secret), []byte(adminSecret)) == 1 {
		return errInternalAuthUnavailable
	}
	return nil
}

func normalizeScopeParts(tenantID string, projectID string, kbIDs []string) (string, string, []string) {
	normTenant := strings.ToLower(strings.TrimSpace(tenantID))
	normProject := strings.ToLower(strings.TrimSpace(projectID))
	seen := make(map[string]struct{}, len(kbIDs))
	cleanKBs := make([]string, 0, len(kbIDs))
	for _, raw := range kbIDs {
		clean := strings.ToLower(strings.TrimSpace(raw))
		if clean == "" {
			continue
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		cleanKBs = append(cleanKBs, clean)
	}
	sort.Strings(cleanKBs)
	return normTenant, normProject, cleanKBs
}

func InternalScopeHash(tenantID string, projectID string, kbIDs []string) string {
	t, p, kbs := normalizeScopeParts(tenantID, projectID, kbIDs)
	canonical := fmt.Sprintf("%s|%s|%s", t, p, strings.Join(kbs, ","))
	sum := sha256.Sum256([]byte(canonical))
	return hex.EncodeToString(sum[:])
}

func newInternalJTI() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		b[6] = (b[6] & 0x0f) | 0x40
		b[8] = (b[8] & 0x3f) | 0x80
		return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
	}
	return fmt.Sprintf("jti-%d", time.Now().UnixNano())
}

func effectiveMintTTL(cfg config.Config) int {
	maxTTL := cfg.InternalDelegationMaxTTLSeconds
	if maxTTL < 1 || maxTTL > 60 {
		maxTTL = 60
	}
	ttl := cfg.InternalDelegationTTLSeconds
	if ttl < 1 {
		ttl = 30
	}
	if ttl > maxTTL {
		ttl = maxTTL
	}
	return ttl
}

func signInternalTokenPayload(payload map[string]interface{}, secret string) (string, error) {
	headerBytes, err := json.Marshal(map[string]string{"alg": "HS256", "typ": "JWT"})
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	hPart := base64.RawURLEncoding.EncodeToString(headerBytes)
	pPart := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := hPart + "." + pPart
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signingInput))
	sigPart := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + sigPart, nil
}

func SignUserDelegationToken(
	cfg config.Config,
	principal DelegationPrincipal,
	perm string,
	route string,
	method string,
	tenantID string,
	projectID string,
	kbIDs []string,
	traceID string,
	nowFn ...func() time.Time,
) (string, error) {
	if err := validateInternalAuthSecret(cfg); err != nil {
		return "", err
	}
	if principal.UserID < 1 || principal.AuthVersion < 1 {
		return "", errInvalidInternalToken
	}
	sub := strings.TrimSpace(principal.Subject)
	if sub == "" {
		sub = fmt.Sprintf("user-%d", principal.UserID)
	}
	if strings.HasPrefix(strings.ToLower(sub), "system:") {
		return "", errForbiddenInternalToken
	}
	clock := time.Now
	if len(nowFn) > 0 && nowFn[0] != nil {
		clock = nowFn[0]
	}
	nowTs := clock().UTC().Unix()
	ttl := effectiveMintTTL(cfg)
	t, p, kbs := normalizeScopeParts(tenantID, projectID, kbIDs)
	scopeHash := InternalScopeHash(t, p, kbs)
	tid := strings.TrimSpace(traceID)
	if tid == "" {
		tid = newForwardTraceID()
	}
	return signInternalTokenPayload(map[string]interface{}{
		"iss":      internalIssGo,
		"aud":      internalAudPython,
		"tok_type": internalTokTypeDelegation,
		"plane":    internalPlaneUser,
		"sub":      sub,
		"uid":      principal.UserID,
		"av":       principal.AuthVersion,
		"perm":     strings.TrimSpace(perm),
		"route":    route,
		"method":   strings.ToUpper(strings.TrimSpace(method)),
		"scope": map[string]interface{}{
			"tenant_id":  t,
			"project_id": p,
			"kb_ids":     kbs,
		},
		"scope_hash": scopeHash,
		"tid":        tid,
		"jti":        newInternalJTI(),
		"iat":        nowTs,
		"nbf":        nowTs,
		"exp":        nowTs + int64(ttl),
	}, cfg.InternalServiceSecret)
}

func SignSystemServiceToken(
	cfg config.Config,
	perm string,
	route string,
	method string,
	traceID string,
	actorUID *int64,
	nowFn ...func() time.Time,
) (string, error) {
	if err := validateInternalAuthSecret(cfg); err != nil {
		return "", err
	}
	clock := time.Now
	if len(nowFn) > 0 && nowFn[0] != nil {
		clock = nowFn[0]
	}
	nowTs := clock().UTC().Unix()
	ttl := effectiveMintTTL(cfg)
	tid := strings.TrimSpace(traceID)
	if tid == "" {
		tid = newForwardTraceID()
	}
	payload := map[string]interface{}{
		"iss":      internalIssGo,
		"aud":      internalAudPython,
		"tok_type": internalTokTypeService,
		"plane":    internalPlaneSystem,
		"sub":      internalSystemSubGo,
		"perm":     strings.TrimSpace(perm),
		"route":    route,
		"method":   strings.ToUpper(strings.TrimSpace(method)),
		"scope": map[string]interface{}{
			"tenant_id":  "",
			"project_id": "",
			"kb_ids":     []string{},
		},
		"scope_hash": InternalScopeHash("", "", nil),
		"tid":        tid,
		"jti":        newInternalJTI(),
		"iat":        nowTs,
		"nbf":        nowTs,
		"exp":        nowTs + int64(ttl),
	}
	if actorUID != nil && *actorUID >= 1 {
		payload["actor_uid"] = *actorUID
	}
	return signInternalTokenPayload(payload, cfg.InternalServiceSecret)
}

type internalVerifyOptions struct {
	ExpectedIssuer    string
	ExpectedAudience  string
	ExpectedTokType   string
	ExpectedPlane     string
	ExpectedPerm      string
	ExpectedRoute     string
	ExpectedMethod    string
	ExpectedTraceID   string
	ExpectedScopeHash string
	Now               func() time.Time
}

func VerifyInternalToken(cfg config.Config, token string, opts internalVerifyOptions) (InternalTokenClaims, error) {
	if err := validateInternalAuthSecret(cfg); err != nil {
		return InternalTokenClaims{}, err
	}
	rawToken := strings.TrimSpace(token)
	if rawToken == "" {
		return InternalTokenClaims{}, errMissingInternalToken
	}
	parts := strings.Split(rawToken, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || base64.RawURLEncoding.EncodeToString(headerBytes) != parts[0] {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil || header.Alg != "HS256" || header.Typ != "JWT" {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || base64.RawURLEncoding.EncodeToString(sigBytes) != parts[2] {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	mac := hmac.New(sha256.New, []byte(cfg.InternalServiceSecret))
	_, _ = mac.Write([]byte(parts[0] + "." + parts[1]))
	if !hmac.Equal(sigBytes, mac.Sum(nil)) {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || base64.RawURLEncoding.EncodeToString(payloadBytes) != parts[1] {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	var rawClaims map[string]json.RawMessage
	if err := json.Unmarshal(payloadBytes, &rawClaims); err != nil {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	decodeStr := func(key string) (string, bool) {
		raw, ok := rawClaims[key]
		if !ok {
			return "", false
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", false
		}
		s = strings.TrimSpace(s)
		return s, s != ""
	}

	iss, okIss := decodeStr("iss")
	aud, okAud := decodeStr("aud")
	tokType, okTyp := decodeStr("tok_type")
	plane, okPlane := decodeStr("plane")
	sub, okSub := decodeStr("sub")
	perm, okPerm := decodeStr("perm")
	route, okRoute := decodeStr("route")
	method, okMethod := decodeStr("method")
	scopeHash, okSH := decodeStr("scope_hash")
	tid, okTid := decodeStr("tid")
	jti, okJti := decodeStr("jti")
	if !(okIss && okAud && okTyp && okPlane && okSub && okPerm && okRoute && okMethod && okSH && okTid && okJti) {
		return InternalTokenClaims{}, errInvalidInternalToken
	}

	iat, hasIat, err := parseStrictPositiveInt64Claim(rawClaims["iat"], "iat")
	if err != nil || !hasIat {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	nbf, hasNbf, err := parseStrictPositiveInt64Claim(rawClaims["nbf"], "nbf")
	if err != nil || !hasNbf {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	exp, hasExp, err := parseStrictPositiveInt64Claim(rawClaims["exp"], "exp")
	if err != nil || !hasExp {
		return InternalTokenClaims{}, errInvalidInternalToken
	}

	maxTTL := cfg.InternalDelegationMaxTTLSeconds
	if maxTTL < 1 || maxTTL > 60 {
		maxTTL = 60
	}
	if iat > exp || nbf > exp || (exp-iat) > int64(maxTTL) {
		return InternalTokenClaims{}, errInvalidInternalToken
	}

	clock := opts.Now
	if clock == nil {
		clock = time.Now
	}
	nowSec := clock().UTC().Unix()
	skew := int64(cfg.InternalClockSkewSeconds)
	if skew < 0 {
		skew = 0
	}
	if skew > 10 {
		skew = 10
	}
	if nowSec+skew < iat || nowSec+skew < nbf {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	// Strict boundary equality rejection: now >= exp expires; clock skew never extends exp.
	if nowSec >= exp {
		return InternalTokenClaims{}, errExpiredInternalToken
	}

	var uid, av, actorUID int64
	var hasUID, hasAV, hasActor bool
	switch plane {
	case internalPlaneUser:
		if strings.HasPrefix(strings.ToLower(sub), "system:") {
			return InternalTokenClaims{}, errForbiddenInternalToken
		}
		uid, hasUID, err = parseStrictPositiveInt64Claim(rawClaims["uid"], "uid")
		if err != nil || !hasUID {
			return InternalTokenClaims{}, errInvalidInternalToken
		}
		av, hasAV, err = parseStrictPositiveInt64Claim(rawClaims["av"], "av")
		if err != nil || !hasAV {
			return InternalTokenClaims{}, errInvalidInternalToken
		}
	case internalPlaneSystem:
		if !strings.HasPrefix(sub, "system:") {
			return InternalTokenClaims{}, errInvalidInternalToken
		}
		if rawActor, present := rawClaims["actor_uid"]; present && !bytes.Equal(bytes.TrimSpace(rawActor), []byte("null")) {
			actorUID, hasActor, err = parseStrictPositiveInt64Claim(rawActor, "actor_uid")
			if err != nil || !hasActor {
				return InternalTokenClaims{}, errInvalidInternalToken
			}
		}
	default:
		return InternalTokenClaims{}, errInvalidInternalToken
	}

	rawScope, okScope := rawClaims["scope"]
	if !okScope {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	var parsedScope DelegationScope
	if err := json.Unmarshal(rawScope, &parsedScope); err != nil {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	derivedHash := InternalScopeHash(parsedScope.TenantID, parsedScope.ProjectID, parsedScope.KBIDs)
	if subtle.ConstantTimeCompare([]byte(scopeHash), []byte(derivedHash)) != 1 {
		return InternalTokenClaims{}, errScopeMismatchInternal
	}

	if opts.ExpectedIssuer != "" && iss != opts.ExpectedIssuer {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	if opts.ExpectedAudience != "" && aud != opts.ExpectedAudience {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	if opts.ExpectedTokType != "" && tokType != opts.ExpectedTokType {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	if opts.ExpectedPlane != "" && plane != opts.ExpectedPlane {
		return InternalTokenClaims{}, errForbiddenInternalToken
	}
	if opts.ExpectedPerm != "" && perm != opts.ExpectedPerm {
		return InternalTokenClaims{}, errForbiddenInternalToken
	}
	if opts.ExpectedRoute != "" && route != opts.ExpectedRoute {
		return InternalTokenClaims{}, errForbiddenInternalToken
	}
	if opts.ExpectedMethod != "" && !strings.EqualFold(method, opts.ExpectedMethod) {
		return InternalTokenClaims{}, errForbiddenInternalToken
	}
	if opts.ExpectedTraceID != "" && subtle.ConstantTimeCompare([]byte(tid), []byte(strings.TrimSpace(opts.ExpectedTraceID))) != 1 {
		return InternalTokenClaims{}, errInvalidInternalToken
	}
	if opts.ExpectedScopeHash != "" && subtle.ConstantTimeCompare([]byte(scopeHash), []byte(opts.ExpectedScopeHash)) != 1 {
		return InternalTokenClaims{}, errScopeMismatchInternal
	}

	return InternalTokenClaims{
		Issuer:    iss,
		Audience:  aud,
		TokType:   tokType,
		Plane:     plane,
		Subject:   sub,
		UID:       uid,
		HasUID:    hasUID,
		AuthVer:   av,
		HasAuthV:  hasAV,
		ActorUID:  actorUID,
		HasActor:  hasActor,
		Perm:      perm,
		Route:     route,
		Method:    strings.ToUpper(method),
		Scope:     parsedScope,
		ScopeHash: scopeHash,
		TraceID:   tid,
		JTI:       jti,
		IssuedAt:  iat,
		NotBefore: nbf,
		ExpiresAt: exp,
	}, nil
}

func attachSignedUserDelegationHeader(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	headers map[string]string,
	perm string,
	route string,
	method string,
	tenantID string,
	projectID string,
	kbIDs []string,
) bool {
	if !cfg.InternalAuthEnforce {
		return true
	}
	if err := validateInternalAuthSecret(cfg); err != nil {
		WriteJSON(w, http.StatusServiceUnavailable, "内部认证服务不可用", map[string]interface{}{
			"error_code": "INTERNAL_AUTH_UNAVAILABLE",
		})
		return false
	}
	principal, ok := resolveDelegationPrincipal(r, perm)
	if !ok || principal.UserID < 1 {
		WriteJSON(w, http.StatusUnauthorized, "缺少用户上下文，拒绝签发内部委托令牌", map[string]interface{}{
			"error_code": "MISSING_USER_CONTEXT",
		})
		return false
	}
	if principal.AuthVersion < 1 {
		WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]interface{}{
			"error_code": "TOKEN_REVOKED",
		})
		return false
	}
	traceID := strings.TrimSpace(headers["X-Trace-Id"])
	if traceID == "" {
		traceID = strings.TrimSpace(r.Header.Get("X-Trace-Id"))
	}
	if traceID == "" {
		traceID = newForwardTraceID()
	}
	headers["X-Trace-Id"] = traceID
	tok, err := SignUserDelegationToken(cfg, principal, perm, route, method, tenantID, projectID, kbIDs, traceID)
	if err != nil {
		if errors.Is(err, errInternalAuthUnavailable) {
			WriteJSON(w, http.StatusServiceUnavailable, "内部认证服务不可用", map[string]interface{}{
				"error_code": "INTERNAL_AUTH_UNAVAILABLE",
			})
			return false
		}
		WriteJSON(w, http.StatusUnauthorized, "签发内部委托令牌失败", map[string]interface{}{
			"error_code": "TOKEN_REVOKED",
		})
		return false
	}
	headers[internalTokenHeader] = tok
	return true
}

func resolveJobOperatorAttribution(r *http.Request, enforce bool) (opID *int, opAV *int64, errCode string, ok bool) {
	if p, hasP := resolveDelegationPrincipal(r, ""); hasP && p.UserID >= 1 {
		uid := int(p.UserID)
		opID = &uid
		if p.AuthVersion >= 1 {
			av := p.AuthVersion
			opAV = &av
		}
	} else if headerUID := optionalIntHeader(r, "x-auth-user-id"); headerUID != nil && *headerUID >= 1 {
		opID = headerUID
		if check, hasCheck := authVersionCheckFromContext(r.Context()); hasCheck && check.HasAuthVersion && check.AuthVersion >= 1 {
			av := check.AuthVersion
			opAV = &av
		}
	}
	if enforce {
		if opID == nil || *opID < 1 || opAV == nil || *opAV < 1 {
			return nil, nil, "TOKEN_REVOKED", false
		}
	}
	return opID, opAV, "", true
}

type delegationVerifyStore interface {
	VerifyUserDelegation(ctx context.Context, req adminstore.DelegationVerifyRequest) (adminstore.DelegationVerifyResult, error)
}

var _ delegationVerifyStore = (*adminstore.Client)(nil)

type internalDelegationVerifyPayload struct {
	Plane          string   `json:"plane"`
	UID            int64    `json:"uid"`
	Sub            string   `json:"sub"`
	AuthVersion    int64    `json:"av"`
	Perm           string   `json:"perm"`
	KBIDs          []string `json:"kb_ids"`
	TenantID       string   `json:"tenant_id"`
	ProjectID      string   `json:"project_id"`
	ActorOriginUID *int64   `json:"actor_origin_uid"`
	JobID          *int64   `json:"job_id"`
	Checkpoint     string   `json:"checkpoint"`
	TraceID        string   `json:"trace_id"`
}

func buildInternalDelegationVerifyHandler(cfg config.Config, logger *slog.Logger, store interface{}) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		traceID := strings.TrimSpace(r.Header.Get(traceHeader))
		_, err := VerifyInternalToken(cfg, r.Header.Get(internalTokenHeader), internalVerifyOptions{
			ExpectedIssuer:    internalIssPython,
			ExpectedAudience:  internalAudGo,
			ExpectedTokType:   internalTokTypeVerifier,
			ExpectedPlane:     internalPlaneSystem,
			ExpectedPerm:      "system:delegation:verify",
			ExpectedRoute:     "/api/v1/internal/delegation/verify",
			ExpectedMethod:    http.MethodPost,
			ExpectedTraceID:   traceID,
			ExpectedScopeHash: InternalScopeHash("", "", nil),
		})
		if err != nil {
			switch {
			case errors.Is(err, errInternalAuthUnavailable):
				WriteJSON(w, http.StatusServiceUnavailable, "内部认证服务不可用", map[string]string{"error_code": "INTERNAL_AUTH_UNAVAILABLE"})
			case errors.Is(err, errMissingInternalToken):
				WriteJSON(w, http.StatusUnauthorized, "缺少内部认证令牌", map[string]string{"error_code": "MISSING_INTERNAL_TOKEN"})
			case errors.Is(err, errExpiredInternalToken):
				WriteJSON(w, http.StatusUnauthorized, "内部认证令牌已过期", map[string]string{"error_code": "INTERNAL_TOKEN_EXPIRED"})
			case errors.Is(err, errForbiddenInternalToken), errors.Is(err, errScopeMismatchInternal):
				WriteJSON(w, http.StatusForbidden, "内部认证令牌无权访问", map[string]string{"error_code": "INTERNAL_TOKEN_FORBIDDEN"})
			default:
				WriteJSON(w, http.StatusUnauthorized, "内部认证令牌无效", map[string]string{"error_code": "INVALID_INTERNAL_TOKEN"})
			}
			return
		}
		if traceID == "" {
			WriteJSON(w, http.StatusUnauthorized, "缺少 Trace-Id", map[string]string{"error_code": "INVALID_INTERNAL_TOKEN"})
			return
		}
		vStore, ok := store.(delegationVerifyStore)
		if !ok || vStore == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "授权验证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
			return
		}
		var payload internalDelegationVerifyPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体错误", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		result, err := vStore.VerifyUserDelegation(r.Context(), adminstore.DelegationVerifyRequest{
			Plane:                   payload.Plane,
			UID:                     payload.UID,
			Sub:                     payload.Sub,
			AuthVersion:             payload.AuthVersion,
			Perm:                    payload.Perm,
			KBIDs:                   payload.KBIDs,
			TenantID:                payload.TenantID,
			ProjectID:               payload.ProjectID,
			ActorOriginUID:          payload.ActorOriginUID,
			JobID:                   payload.JobID,
			Checkpoint:              payload.Checkpoint,
			TraceID:                 firstNonEmptyString(strings.TrimSpace(payload.TraceID), traceID),
			AuthVersionEnforce:      cfg.AuthVersionEnforce,
			SystemGovernanceEnabled: cfg.SystemGovernanceEnabled,
		})
		if err != nil {
			logger.Error("verify user delegation store failure", "error", err.Error())
			WriteJSON(w, http.StatusServiceUnavailable, "授权验证服务不可用", map[string]string{"error_code": "AUTHZ_UNAVAILABLE"})
			return
		}
		WriteJSON(w, http.StatusOK, "ok", result)
	})
}

func probePythonDocQAHealthInternal(
	ctx context.Context,
	cfg config.Config,
	client *orchestrator.Client,
	traceID string,
	probeLLM bool,
) (int, []byte, error) {
	if client == nil {
		return http.StatusServiceUnavailable, nil, errors.New("orchestrator client is nil")
	}
	if !cfg.SystemGovernanceEnabled {
		return http.StatusForbidden, nil, errors.New("SYSTEM_GOVERNANCE_REVOKED")
	}
	tid := strings.TrimSpace(traceID)
	if tid == "" {
		tid = newForwardTraceID()
	}
	headers := map[string]string{
		"X-Trace-Id": tid,
	}
	if cfg.InternalAuthEnforce {
		tok, err := SignSystemServiceToken(cfg, "system:docqa:health", "/api/internal/docqa/health", http.MethodGet, tid, nil)
		if err != nil {
			return http.StatusServiceUnavailable, nil, err
		}
		headers[internalTokenHeader] = tok
	}
	rawQuery := "probe_llm=false"
	if probeLLM {
		rawQuery = "probe_llm=true"
	}
	return client.DoJSONWithOptions(ctx, http.MethodGet, "/api/internal/docqa/health", rawQuery, nil, headers, orchestrator.RequestOptions{})
}
