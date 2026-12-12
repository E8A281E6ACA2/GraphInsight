package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	modelsCanonicalPath = "/api/v1/admin/models"
	modelsRoutePrefix   = "/api/v1/admin/models/"
	modelProbeTimeout         = 10 * time.Second
	modelProbeBodyLimit       = 1 << 20 // 1 MiB
	modelProbeCatalogMaxItems = 1000
	modelJSONBodyLimit        = 64 * 1024
)

type modelConfigAuthzStore interface {
	AuthorizeGlobalConfig(ctx context.Context, subject string, perm string, scopeValid func() bool) adminstore.ConfigGlobalAuthzResult
	AuthorizeGlobalConfigWithAuthVersion(ctx context.Context, subject string, perm string, scopeValid func() bool, check adminstore.AuthVersionCheck) adminstore.ConfigGlobalAuthzResult
}

type modelPrincipalAuthClassifier interface {
	ClassifyGlobalAuthzIdentityRejection(ctx context.Context, subject string, check adminstore.AuthVersionCheck) string
}

type modelRegistryStore interface {
	ListModelConfigs(ctx context.Context, category string) ([]adminstore.ModelConfigItem, error)
	GetModelConfig(ctx context.Context, modelUID string) (adminstore.ModelConfigItem, error)
	GetModelConfigProbeTarget(ctx context.Context, modelUID string) (adminstore.ModelConfigProbeTarget, error)
	CreateModelConfigWithAudit(ctx context.Context, req adminstore.ModelConfigCreateRequest, meta adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error)
	UpdateModelConfigWithAudit(ctx context.Context, modelUID string, req adminstore.ModelConfigUpdateRequest, meta adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error)
	DeleteModelConfigWithAudit(ctx context.Context, modelUID string, meta adminstore.ModelAuditContext) error
	RecordModelConfigTestWithAudit(ctx context.Context, modelUID string, update adminstore.ModelTestResultUpdate, meta adminstore.ModelAuditContext) (adminstore.ModelConfigItem, error)
}

type modelRequestRedactorProvider interface {
	NewRequestRedactor(secrets ...string) *adminstore.AuditRedactor
}

var _ modelConfigAuthzStore = (*adminstore.Client)(nil)
var _ modelPrincipalAuthClassifier = (*adminstore.Client)(nil)
var _ modelRegistryStore = (*adminstore.Client)(nil)
var _ modelRequestRedactorProvider = (*adminstore.Client)(nil)

type ModelProbeResultDTO struct {
	ModelUID        string    `json:"model_uid"`
	TestStatus      string    `json:"test_status"`
	LatencyMS       int       `json:"latency_ms"`
	HTTPStatus      *int      `json:"http_status"`
	ModelMatched    bool      `json:"model_matched"`
	Message         string    `json:"message"`
	TestedAt        time.Time `json:"tested_at"`
	AvailableModels []string  `json:"available_models,omitempty"`
}

type modelDraftProbeRequest struct {
	ModelUID    string `json:"model_uid"`
	Category    string `json:"category"`
	Provider    string `json:"provider"`
	BaseURL     string `json:"base_url"`
	ModelName   string `json:"model_name"`
	APIKey      string `json:"api_key"`
	ClearAPIKey bool   `json:"clear_api_key"`
}

type ollamaDiscoverRequest struct {
	BaseURL string `json:"base_url"`
}

type ollamaSyncModelInput struct {
	ModelName string `json:"model_name"`
	Name      string `json:"name,omitempty"`
	Category  string `json:"category,omitempty"`
	ModelUID  string `json:"model_uid,omitempty"`
}

type ollamaSyncRequest struct {
	BaseURL string                 `json:"base_url"`
	Models  []ollamaSyncModelInput `json:"models,omitempty"`
}

type ollamaTagDetails struct {
	Family            string `json:"family"`
	ParameterSize     string `json:"parameter_size"`
	QuantizationLevel string `json:"quantization_level"`
}

type ollamaTagEntry struct {
	Name       string           `json:"name"`
	Model      string           `json:"model"`
	Size       int64            `json:"size"`
	ModifiedAt string           `json:"modified_at"`
	Details    ollamaTagDetails `json:"details"`
}

type ollamaDiscoveredModelDTO struct {
	ModelName         string `json:"model_name"`
	DisplayName       string `json:"display_name"`
	SuggestedCategory string `json:"suggested_category"`
	SuggestedUID      string `json:"suggested_uid"`
	Size              int64  `json:"size"`
	Family            string `json:"family,omitempty"`
	ParameterSize     string `json:"parameter_size,omitempty"`
	QuantizationLevel string `json:"quantization_level,omitempty"`
	ModifiedAt        string `json:"modified_at,omitempty"`
	AlreadyRegistered bool   `json:"already_registered"`
	ExistingModelUID  string `json:"existing_model_uid,omitempty"`
}

type modelAuthContext struct {
	Claims      adminJWTClaims
	Check       adminstore.AuthVersionCheck
	UserID      int
	AuditMeta   adminstore.ModelAuditContext
	ScopeParams bool
}

var (
	cidrAlwaysBlockedCGNAT = netip.MustParsePrefix("100.64.0.0/10")
	cidrAlwaysBlockedIMDS6 = netip.MustParsePrefix("fd00:ec2::254/128")
	cidrAlwaysBlockedZero4 = netip.MustParsePrefix("0.0.0.0/8")
)

func asModelConfigAuthzStore(store interface{}) modelConfigAuthzStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(modelConfigAuthzStore)
	return typed
}

func asModelRegistryStore(store interface{}) modelRegistryStore {
	if store == nil {
		return nil
	}
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(modelRegistryStore)
	return typed
}

func resolveModelsRejectionSink(cfg config.Config, logger *slog.Logger, rawStore interface{}, stores ...interface{}) (auditRejectionLedgerWriter, *adminstore.StandaloneRejectionSink) {
	if w, ok := rawStore.(auditRejectionLedgerWriter); ok && w != nil {
		if c, isClient := rawStore.(*adminstore.Client); !isClient || c != nil {
			return w, nil
		}
	}
	for _, st := range stores {
		if st == nil {
			continue
		}
		if w, ok := st.(auditRejectionLedgerWriter); ok && w != nil {
			if c, isClient := st.(*adminstore.Client); !isClient || c != nil {
				return w, nil
			}
		}
	}
	return nil, adminstore.NewStandaloneRejectionSink(cfg, logger)
}

func emitModelRejectionAudit(
	r *http.Request,
	w http.ResponseWriter,
	cfg config.Config,
	logger *slog.Logger,
	rawStore interface{},
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	action string,
	resourceID string,
	errorCode string,
	reason string,
	actorID *int,
	actorSubject string,
	actorAV *int64,
) {
	writer, sink := resolveModelsRejectionSink(cfg, logger, rawStore, authzStore, modelStore)
	if writer == nil && sink == nil {
		return
	}
	var resPtr *string
	if strings.TrimSpace(resourceID) != "" {
		rv := strings.TrimSpace(resourceID)
		resPtr = &rv
	} else if r != nil && r.URL != nil && strings.TrimSpace(r.URL.Path) != "" {
		pv := r.URL.Path
		resPtr = &pv
	}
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
		Resource:         "model_config",
		ResourceID:       resPtr,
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

func writeModelErrorJSON(w http.ResponseWriter, status int, message string, errCode string, bearerChallenge bool) {
	w.Header().Set("Cache-Control", "no-store")
	markRouteOwner(w, "go-native")
	if bearerChallenge {
		w.Header().Set("WWW-Authenticate", "Bearer")
	}
	WriteJSON(w, status, message, map[string]string{"error_code": errCode})
}

func authorizeModelConfigRequest(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	rawStore interface{},
	perm string,
	actionOnReject string,
	resourceID string,
) (modelAuthContext, bool) {
	if !strings.EqualFold(strings.TrimSpace(cfg.RBACAuthzMode), "go_db") ||
		!cfg.RBACEnforceBusinessAPI ||
		strings.TrimSpace(cfg.AdminSecretKey) == "" ||
		authzStore == nil {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "AUTHZ_POLICY_UNAVAILABLE", "authz_policy_unavailable", nil, "", nil)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
		return modelAuthContext{}, false
	}

	authValues := r.Header.Values("Authorization")
	if len(authValues) == 0 {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "UNAUTHORIZED", "missing_or_invalid_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}
	if len(authValues) >= 2 {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "INVALID_TOKEN", "multiple_auth_headers", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
		return modelAuthContext{}, false
	}
	rawAuth := authValues[0]
	if strings.TrimSpace(rawAuth) == "" {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "UNAUTHORIZED", "blank_auth_header", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}
	if strings.Contains(rawAuth, ",") {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "INVALID_TOKEN", "comma_separated_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "INVALID_TOKEN", true)
		return modelAuthContext{}, false
	}
	token, ok := extractBearerToken(rawAuth)
	if !ok {
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "UNAUTHORIZED", "non_bearer_auth", nil, "", nil)
		writeModelErrorJSON(w, http.StatusUnauthorized, "缺少认证凭证", "UNAUTHORIZED", true)
		return modelAuthContext{}, false
	}

	claims, err := newAdminJWTVerifier(cfg.AdminSecretKey).verify(token)
	if err != nil {
		if errors.Is(err, errAdminJWTExpired) {
			emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "TOKEN_EXPIRED", "token_expired", nil, "", nil)
			writeModelErrorJSON(w, http.StatusUnauthorized, "Token 已过期或无效", "TOKEN_EXPIRED", true)
			return modelAuthContext{}, false
		}
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "INVALID_TOKEN", "jwt_invalid", nil, "", nil)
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
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "TOKEN_REVOKED", "missing_auth_version", claimUID, claims.Subject, nil)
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
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, errCode, reason, claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusUnauthorized, errMsg, errCode, true)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzInvalidScope:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "INVALID_SCOPE", "global_endpoint_rejects_scope", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusBadRequest, "全局模型管理接口不支持作用域参数", "INVALID_SCOPE", false)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzDenied:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "PERMISSION_DENIED", "permission_denied", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusForbidden, "权限不足", "PERMISSION_DENIED", false)
		return modelAuthContext{}, false
	case adminstore.ConfigGlobalAuthzAllowed:
		if authRes.UserID < 1 {
			emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "AUTHZ_POLICY_UNAVAILABLE", "authz_user_id_missing", claimUID, claims.Subject, claimAV)
			writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
			return modelAuthContext{}, false
		}
	default:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "AUTHZ_POLICY_UNAVAILABLE", "authz_unavailable", claimUID, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "授权策略不可用", "AUTHZ_POLICY_UNAVAILABLE", false)
		return modelAuthContext{}, false
	}

	if modelStore == nil {
		uid := int(authRes.UserID)
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, actionOnReject, resourceID, "ADMIN_STORE_UNAVAILABLE", "model_store_nil", &uid, claims.Subject, claimAV)
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型数据服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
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

func checkModelWriteFreezeHTTP(
	w http.ResponseWriter,
	r *http.Request,
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	rawStore interface{},
	actor modelAuthContext,
	resourceID string,
) bool {
	if !cfg.OpsWriteFreezeCheckEnabled {
		return true
	}
	checker := asOpsWriteFreezeStore(rawStore)
	if checker == nil {
		checker = asOpsWriteFreezeStore(modelStore)
	}
	if checker == nil {
		checker = asOpsWriteFreezeStore(authzStore)
	}
	var freezeErr error
	if checker == nil {
		freezeErr = adminstore.ErrOpsWriteFreezeUnavailable
	} else {
		freezeErr = checker.CheckOpsWriteAllowed(r.Context())
	}
	if freezeErr == nil {
		return true
	}
	errCode := "WRITE_FREEZE_UNAVAILABLE"
	errMsg := "写冻结状态不可用"
	if errors.Is(freezeErr, adminstore.ErrOpsWriteFrozen) {
		errCode = "WRITE_FROZEN"
		errMsg = "系统写冻结中，暂不支持写入"
	}
	emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "ops_write_freeze_rejected", resourceID, errCode, "ops_write_freeze_active", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
	writeModelErrorJSON(w, http.StatusServiceUnavailable, errMsg, errCode, false)
	return false
}

func decodeModelJSONBody(r *http.Request, dst interface{}) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("content-type must be application/json")
	}
	limited := io.LimitReader(r.Body, modelJSONBodyLimit+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return fmt.Errorf("read request body: %w", err)
	}
	if len(raw) > modelJSONBodyLimit {
		return errors.New("request body exceeds 64KB limit")
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return errors.New("request body is empty")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	if dec.More() {
		return errors.New("trailing data after JSON body")
	}
	return nil
}

func writeModelStoreMutationError(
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
	var valErr *adminstore.ModelValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, action, resourceID, valErr.Code, "validation_error", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
		writeModelErrorJSON(w, http.StatusBadRequest, valErr.Message, valErr.Code, false)
	case errors.Is(err, adminstore.ErrModelNotFound):
		writeModelErrorJSON(w, http.StatusNotFound, "模型配置不存在", "MODEL_NOT_FOUND", false)
	case errors.Is(err, adminstore.ErrModelConflict):
		writeModelErrorJSON(w, http.StatusConflict, "模型标识或默认配置冲突", "MODEL_CONFLICT", false)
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
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型凭据加密服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
	default:
		writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型数据服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
	}
}

func isBlockedSSRFIP(ip net.IP, allowPrivate bool) (bool, string) {
	if ip == nil {
		return true, "empty_ip"
	}
	if ip4 := ip.To4(); ip4 != nil {
		ip = ip4
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true, "invalid_ip"
	}
	addr = addr.Unmap()
	if addr.IsUnspecified() || (addr.Is4() && cidrAlwaysBlockedZero4.Contains(addr)) {
		return true, "unspecified_ip"
	}
	if addr.IsMulticast() {
		return true, "multicast_ip"
	}
	if addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() {
		return true, "link_local_metadata_ip"
	}
	if cidrAlwaysBlockedIMDS6.Contains(addr) {
		return true, "imds_ipv6_blocked"
	}
	if cidrAlwaysBlockedCGNAT.Contains(addr) {
		return true, "cgnat_ip"
	}
	if !allowPrivate && (addr.IsLoopback() || addr.IsPrivate()) {
		return true, "private_or_loopback_ip"
	}
	return false, ""
}

func sanitizedTargetURLString(u *url.URL) string {
	if u == nil {
		return ""
	}
	cloned := *u
	cloned.User = nil
	cloned.RawQuery = ""
	cloned.ForceQuery = false
	cloned.Fragment = ""
	cloned.RawFragment = ""
	return strings.TrimRight(cloned.String(), "/")
}

func sanitizeProbeErrorMessage(err error, redactor *adminstore.AuditRedactor, fallback string) string {
	if err == nil {
		return fallback
	}
	var urlErr *url.Error
	msg := err.Error()
	if errors.As(err, &urlErr) && urlErr != nil {
		safeURL := ""
		if parsed, pErr := url.Parse(urlErr.URL); pErr == nil {
			safeURL = sanitizedTargetURLString(parsed)
		}
		inner := ""
		if urlErr.Err != nil {
			inner = urlErr.Err.Error()
		}
		if safeURL != "" {
			msg = fmt.Sprintf("%s %s: %s", urlErr.Op, safeURL, inner)
		} else {
			msg = fmt.Sprintf("%s: %s", urlErr.Op, inner)
		}
	}
	if redactor != nil {
		msg = redactor.RedactText(msg, false)
	}
	if len(msg) > 200 {
		msg = msg[:200]
	}
	return msg
}

func validateModelProbeURL(ctx context.Context, rawBaseURL string, allowPrivate bool) (*url.URL, string, error) {
	cleaned, err := adminstore.ValidateModelBaseURL(rawBaseURL, true)
	if err != nil {
		return nil, "INVALID_MODEL_BASE_URL", err
	}
	parsed, err := url.Parse(cleaned)
	if err != nil {
		return nil, "INVALID_MODEL_BASE_URL", errors.New("invalid probe base_url")
	}
	if parsed.RawQuery != "" {
		return nil, "INVALID_MODEL_BASE_URL", errors.New("probe base_url must not contain query parameters")
	}
	host := parsed.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if blocked, reason := isBlockedSSRFIP(ip, allowPrivate); blocked {
			return nil, "SSRF_BLOCKED", fmt.Errorf("probe target rejected by SSRF policy (%s)", reason)
		}
		return parsed, "", nil
	}

	resolveCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupIPAddr(resolveCtx, host)
	if err != nil || len(addrs) == 0 {
		return nil, "SSRF_BLOCKED", errors.New("failed to resolve probe target host")
	}
	for _, a := range addrs {
		if blocked, reason := isBlockedSSRFIP(a.IP, allowPrivate); blocked {
			return nil, "SSRF_BLOCKED", fmt.Errorf("probe host resolved to blocked IP (%s)", reason)
		}
	}
	return parsed, "", nil
}

func newSSRFGuardedProbeClient(allowPrivate bool) *http.Client {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 0,
		Control: func(network, address string, c syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return errors.New("ssrf dial guard rejected invalid address")
			}
			ip := net.ParseIP(host)
			if blocked, reason := isBlockedSSRFIP(ip, allowPrivate); blocked {
				return fmt.Errorf("ssrf dial guard blocked %s", reason)
			}
			return nil
		},
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: modelProbeTimeout,
		DisableKeepAlives:     true,
		Proxy:                 nil, // Never bypass SSRF checks via ambient HTTP_PROXY env.
	}
	return &http.Client{
		Transport: transport,
		Timeout:   modelProbeTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

type probeOutcome struct {
	TestStatus      string
	LatencyMS       int
	HTTPStatus      *int
	Matched         bool
	Message         string
	TestedAt        time.Time
	AvailableModels []string
}

func buildProbeEndpoints(parsedBase *url.URL, target adminstore.ModelConfigProbeTarget) []struct {
	Method string
	URL    string
	Body   string
} {
	base := sanitizedTargetURLString(parsedBase)
	trimmedPath := strings.TrimRight(parsedBase.Path, "/")
	modelsPath := base + "/v1/models"
	if strings.HasSuffix(trimmedPath, "/v1") || strings.HasSuffix(trimmedPath, "/models") {
		if strings.HasSuffix(trimmedPath, "/models") {
			modelsPath = base
		} else {
			modelsPath = base + "/models"
		}
	}

	candidates := []struct {
		Method string
		URL    string
		Body   string
	}{
		{Method: http.MethodGet, URL: modelsPath},
	}
	if strings.EqualFold(target.Provider, "ollama") {
		candidates = append(candidates, struct {
			Method string
			URL    string
			Body   string
		}{Method: http.MethodGet, URL: base + "/api/tags"})
	}
	switch target.Category {
	case "embedding":
		embURL := base + "/v1/embeddings"
		if strings.HasSuffix(trimmedPath, "/v1") {
			embURL = base + "/embeddings"
		}
		candidates = append(candidates, struct {
			Method string
			URL    string
			Body   string
		}{Method: http.MethodPost, URL: embURL, Body: fmt.Sprintf(`{"model":%q,"input":"ping"}`, target.ModelName)})
	case "rerank":
		rrURL := base + "/v1/rerank"
		if strings.HasSuffix(trimmedPath, "/v1") {
			rrURL = base + "/rerank"
		}
		candidates = append(candidates, struct {
			Method string
			URL    string
			Body   string
		}{Method: http.MethodPost, URL: rrURL, Body: fmt.Sprintf(`{"model":%q,"query":"ping","documents":["ping"]}`, target.ModelName)})
	}
	return candidates
}

func parseProbeCatalogIDs(body []byte) []string {
	if len(body) == 0 {
		return nil
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			Name  string `json:"name"`
			Model string `json:"model"`
			ID    string `json:"id"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil
	}
	seen := make(map[string]struct{}, 16)
	out := make([]string, 0, 16)
	add := func(raw string) {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return
		}
		if _, exists := seen[trimmed]; exists {
			return
		}
		seen[trimmed] = struct{}{}
		if len(out) < modelProbeCatalogMaxItems {
			out = append(out, trimmed)
		}
	}
	for _, d := range payload.Data {
		add(d.ID)
	}
	for _, m := range payload.Models {
		add(m.ID)
		add(m.Model)
		add(m.Name)
	}
	return out
}

func catalogContainsModelID(body []byte, modelName string) bool {
	target := strings.TrimSpace(modelName)
	if len(body) == 0 || target == "" {
		return false
	}
	for _, id := range parseProbeCatalogIDs(body) {
		if strings.EqualFold(id, target) {
			return true
		}
	}
	return false
}

func allowPrivateHostForProvider(cfg config.Config, provider string) bool {
	return cfg.ModelProbeAllowPrivateHosts || strings.EqualFold(strings.TrimSpace(provider), "ollama")
}

func inferOllamaModelCategory(modelName string, family string) string {
	combined := strings.ToLower(strings.TrimSpace(modelName + " " + family))
	switch {
	case strings.Contains(combined, "rerank"):
		return "rerank"
	case strings.Contains(combined, "embed"),
		strings.Contains(combined, "bge-"),
		strings.Contains(combined, "m3e"),
		strings.Contains(combined, "nomic-embed"),
		strings.Contains(combined, "mxbai-embed"),
		strings.Contains(combined, "snowflake-arctic-embed"),
		strings.Contains(combined, "text-embedding"):
		return "embedding"
	case strings.Contains(combined, "llava"),
		strings.Contains(combined, "minicpm-v"),
		strings.Contains(combined, "moondream"),
		strings.Contains(combined, "bakllava"),
		strings.Contains(combined, "vision"),
		strings.Contains(combined, "-vl"),
		strings.Contains(combined, "vl:"):
		return "vlm"
	default:
		return "llm"
	}
}

func buildOllamaModelUID(modelName string) string {
	lower := strings.ToLower(strings.TrimSpace(modelName))
	var b strings.Builder
	b.WriteString("ollama-")
	lastHyphen := true
	for _, r := range lower {
		isValid := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !isValid {
			if !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
			continue
		}
		if r == '.' && strings.HasSuffix(b.String(), ".") {
			continue
		}
		b.WriteRune(r)
		lastHyphen = r == '-'
	}
	uid := strings.TrimRight(b.String(), ".-_")
	if len(uid) > 63 {
		uid = strings.TrimRight(uid[:63], ".-_")
	}
	if len(uid) < 2 {
		return generateOllamaFallbackUID()
	}
	return uid
}

func generateOllamaFallbackUID() string {
	return fmt.Sprintf("ollama-%d", time.Now().UnixNano()%1_000_000_000)
}

func fetchOllamaTags(
	ctx context.Context,
	client *http.Client,
	parsedBase *url.URL,
	redactor *adminstore.AuditRedactor,
) ([]ollamaTagEntry, int, error) {
	probeCtx, cancel := context.WithTimeout(ctx, modelProbeTimeout)
	defer cancel()

	targetURL := sanitizedTargetURLString(parsedBase) + "/api/tags"
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, errors.New("invalid Ollama request target")
	}
	req.Header.Set("Accept", "application/json")
	started := time.Now()
	resp, err := client.Do(req)
	latencyMS := int(time.Since(started).Milliseconds())
	if err != nil {
		return nil, latencyMS, fmt.Errorf("无法连接 Ollama 服务: %s", sanitizeProbeErrorMessage(err, redactor, "connection failed"))
	}
	defer resp.Body.Close()
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 2*modelProbeBodyLimit))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, latencyMS, fmt.Errorf("Ollama /api/tags 返回 HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Models []ollamaTagEntry `json:"models"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err != nil {
		return nil, latencyMS, errors.New("Ollama /api/tags 返回格式无效")
	}
	return payload.Models, latencyMS, nil
}

// executeModelProbePhase2 runs strictly with ZERO open DB connections/transactions.
func executeModelProbePhase2(
	ctx context.Context,
	client *http.Client,
	parsedBase *url.URL,
	target adminstore.ModelConfigProbeTarget,
	redactor *adminstore.AuditRedactor,
) probeOutcome {
	probeCtx, cancel := context.WithTimeout(ctx, modelProbeTimeout)
	defer cancel()

	candidates := buildProbeEndpoints(parsedBase, target)
	started := time.Now()
	var lastOutcome probeOutcome

	for idx, cand := range candidates {
		var bodyReader io.Reader
		if cand.Body != "" {
			bodyReader = strings.NewReader(cand.Body)
		}
		req, err := http.NewRequestWithContext(probeCtx, cand.Method, cand.URL, bodyReader)
		if err != nil {
			return probeOutcome{
				TestStatus: "failed",
				LatencyMS:  int(time.Since(started).Milliseconds()),
				Message:    redactor.RedactText("invalid probe request target", false),
				TestedAt:   time.Now().UTC(),
			}
		}
		req.Header.Set("Accept", "application/json")
		if cand.Body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if target.PlainAPIKey != "" {
			if strings.EqualFold(target.Provider, "anthropic") && target.Category == "llm" {
				req.Header.Set("x-api-key", target.PlainAPIKey)
				req.Header.Set("anthropic-version", "2023-06-01")
			} else {
				req.Header.Set("Authorization", "Bearer "+target.PlainAPIKey)
			}
		}

		resp, err := client.Do(req)
		latencyMS := int(time.Since(started).Milliseconds())
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(probeCtx.Err(), context.DeadlineExceeded) {
				return probeOutcome{
					TestStatus: "timeout",
					LatencyMS:  latencyMS,
					Message:    "probe timed out after 10s",
					TestedAt:   time.Now().UTC(),
				}
			}
			sanitized := sanitizeProbeErrorMessage(err, redactor, "upstream probe unreachable")
			return probeOutcome{
				TestStatus: "unreachable",
				LatencyMS:  latencyMS,
				Message:    fmt.Sprintf("upstream unreachable: %s", sanitized),
				TestedAt:   time.Now().UTC(),
			}
		}

		limitedBody, _ := io.ReadAll(io.LimitReader(resp.Body, modelProbeBodyLimit))
		_ = resp.Body.Close()

		statusCode := resp.StatusCode
		availableIDs := parseProbeCatalogIDs(limitedBody)
		matched := catalogContainsModelID(limitedBody, target.ModelName)
		if statusCode >= 200 && statusCode < 300 {
			msg := fmt.Sprintf("probe succeeded (HTTP %d)", statusCode)
			if matched {
				msg = fmt.Sprintf("probe succeeded and matched model %s (HTTP %d)", redactor.RedactText(target.ModelName, true), statusCode)
			}
			return probeOutcome{
				TestStatus:      "success",
				LatencyMS:       latencyMS,
				HTTPStatus:      &statusCode,
				Matched:         matched,
				Message:         msg,
				TestedAt:        time.Now().UTC(),
				AvailableModels: availableIDs,
			}
		}

		// Canonical normalized failure message — NEVER echo raw upstream HTTP body or headers.
		lastOutcome = probeOutcome{
			TestStatus: "failed",
			LatencyMS:  latencyMS,
			HTTPStatus: &statusCode,
			Matched:    false,
			Message:    fmt.Sprintf("upstream returned HTTP %d", statusCode),
			TestedAt:   time.Now().UTC(),
		}
		if (statusCode == http.StatusNotFound || statusCode == http.StatusMethodNotAllowed) && idx+1 < len(candidates) {
			continue
		}
		return lastOutcome
	}

	return lastOutcome
}

func buildAdminModelsHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		reqPath := r.URL.Path
		if r.URL.RawPath != "" || strings.Contains(reqPath, "..") {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		// Exact root /api/v1/admin/models
		if reqPath == modelsCanonicalPath {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "model_config_read_rejected", ""); !ok {
					return
				}
				cat := strings.TrimSpace(r.URL.Query().Get("category"))
				items, err := modelStore.ListModelConfigs(r.Context(), cat)
				if err != nil {
					var valErr *adminstore.ModelValidationError
					if errors.As(err, &valErr) && valErr != nil {
						writeModelErrorJSON(w, http.StatusBadRequest, valErr.Message, valErr.Code, false)
						return
					}
					writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型数据服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
					return
				}
				WriteJSON(w, http.StatusOK, "获取成功", map[string]interface{}{
					"items": items,
					"total": len(items),
				})
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "model_config_write_rejected", "")
				if !ok {
					return
				}
				if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "") {
					return
				}
				var req adminstore.ModelConfigCreateRequest
				if err := decodeModelJSONBody(r, &req); err != nil {
					writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
					return
				}
				item, err := modelStore.CreateModelConfigWithAudit(r.Context(), req, actor.AuditMeta)
				if err != nil {
					writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ModelUID, "model_config_create_rejected", err)
					return
				}
				WriteJSON(w, http.StatusCreated, "创建成功", item)
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			}
			return
		}

		// POST /api/v1/admin/models/test-draft (Non-Persistent Draft Connectivity Probe)
		if reqPath == modelsRoutePrefix+"test-draft" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "model_config_probe_rejected", "test-draft")
			if !ok {
				return
			}
			var req modelDraftProbeRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			cat, catErr := adminstore.NormalizeModelCategory(req.Category)
			if catErr != nil {
				writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, req.ModelUID, "model_config_probe_rejected", catErr)
				return
			}
			provider := strings.ToLower(strings.TrimSpace(req.Provider))
			if provider == "" {
				writeModelErrorJSON(w, http.StatusBadRequest, "provider must not be empty", "INVALID_MODEL_CONFIG", false)
				return
			}
			modelName := strings.TrimSpace(req.ModelName)
			if modelName == "" {
				modelName = "ping"
			}
			plainKey := strings.TrimSpace(req.APIKey)
			if plainKey == "" && !req.ClearAPIKey && strings.TrimSpace(req.ModelUID) != "" {
				if existingTarget, targetErr := modelStore.GetModelConfigProbeTarget(r.Context(), strings.TrimSpace(req.ModelUID)); targetErr == nil {
					plainKey = existingTarget.PlainAPIKey
				}
			}
			var redactor *adminstore.AuditRedactor
			if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor(plainKey)
			} else {
				redactor = (&adminstore.AuditRedactor{}).CloneWithSecrets(plainKey)
			}
			allowPrivate := allowPrivateHostForProvider(cfg, provider)
			parsedBase, ssrfErrCode, ssrfErr := validateModelProbeURL(r.Context(), req.BaseURL, allowPrivate)
			if ssrfErr != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, redactor.RedactText(ssrfErr.Error(), false), ssrfErrCode, false)
				return
			}
			probeTarget := adminstore.ModelConfigProbeTarget{
				ModelUID:    strings.TrimSpace(req.ModelUID),
				Category:    cat,
				Provider:    provider,
				BaseURL:     parsedBase.String(),
				ModelName:   modelName,
				PlainAPIKey: plainKey,
			}
			probeClient := newSSRFGuardedProbeClient(allowPrivate)
			outcome := executeModelProbePhase2(r.Context(), probeClient, parsedBase, probeTarget, redactor)
			WriteJSON(w, http.StatusOK, "连通性探测完成", ModelProbeResultDTO{
				ModelUID:        probeTarget.ModelUID,
				TestStatus:      outcome.TestStatus,
				LatencyMS:       outcome.LatencyMS,
				HTTPStatus:      outcome.HTTPStatus,
				ModelMatched:    outcome.Matched,
				Message:         redactor.RedactText(outcome.Message, false),
				TestedAt:        outcome.TestedAt,
				AvailableModels: outcome.AvailableModels,
			})
			return
		}

		// POST /api/v1/admin/models/ollama/discover (Discover local/cluster Ollama models via /api/tags)
		if reqPath == modelsRoutePrefix+"ollama/discover" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ollama_discover_rejected", "ollama/discover")
			if !ok {
				return
			}
			var req ollamaDiscoverRequest
			if r.Body != nil {
				_ = decodeModelJSONBody(r, &req)
			}
			rawBase := strings.TrimSpace(req.BaseURL)
			if rawBase == "" {
				rawBase = "http://127.0.0.1:11434"
			}
			redactor := (&adminstore.AuditRedactor{})
			if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor()
			}
			parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), rawBase, true)
			if ssrfErr != nil {
				emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "ollama_ssrf_rejected", "ollama/discover", ssrfCode, "ssrf_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
				writeModelErrorJSON(w, http.StatusBadRequest, redactor.RedactText(ssrfErr.Error(), false), ssrfCode, false)
				return
			}
			cleanBase := sanitizedTargetURLString(parsedBase)
			probeClient := newSSRFGuardedProbeClient(true)
			tags, latencyMS, tagErr := fetchOllamaTags(r.Context(), probeClient, parsedBase, redactor)
			if tagErr != nil {
				WriteJSON(w, http.StatusBadGateway, redactor.RedactText(tagErr.Error(), false), map[string]interface{}{
					"error_code": "OLLAMA_UNREACHABLE",
					"base_url":   cleanBase,
					"latency_ms": latencyMS,
				})
				return
			}
			existingItems, listErr := modelStore.ListModelConfigs(r.Context(), "")
			if listErr != nil {
				existingItems = nil
			}
			existingByKey := make(map[string]string, len(existingItems))
			for _, item := range existingItems {
				if strings.EqualFold(item.Provider, "ollama") {
					key := strings.TrimRight(strings.TrimSpace(item.BaseURL), "/") + "|" + strings.ToLower(strings.TrimSpace(item.ModelName))
					existingByKey[key] = item.ModelUID
				}
			}
			discovered := make([]ollamaDiscoveredModelDTO, 0, len(tags))
			for _, tag := range tags {
				mName := strings.TrimSpace(tag.Name)
				if mName == "" {
					mName = strings.TrimSpace(tag.Model)
				}
				if mName == "" {
					continue
				}
				lookupKey := cleanBase + "|" + strings.ToLower(mName)
				existingUID, exists := existingByKey[lookupKey]
				discovered = append(discovered, ollamaDiscoveredModelDTO{
					ModelName:         mName,
					DisplayName:       "Ollama " + mName,
					SuggestedCategory: inferOllamaModelCategory(mName, tag.Details.Family),
					SuggestedUID:      buildOllamaModelUID(mName),
					Size:              tag.Size,
					Family:            strings.TrimSpace(tag.Details.Family),
					ParameterSize:     strings.TrimSpace(tag.Details.ParameterSize),
					QuantizationLevel: strings.TrimSpace(tag.Details.QuantizationLevel),
					ModifiedAt:        strings.TrimSpace(tag.ModifiedAt),
					AlreadyRegistered: exists,
					ExistingModelUID:  existingUID,
				})
			}
			WriteJSON(w, http.StatusOK, "Ollama 模型列表拉取成功", map[string]interface{}{
				"base_url":   cleanBase,
				"latency_ms": latencyMS,
				"models":     discovered,
				"total":      len(discovered),
			})
			return
		}

		// POST /api/v1/admin/models/ollama/sync (One-click sync Ollama models into Model Registry)
		if reqPath == modelsRoutePrefix+"ollama/sync" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ollama_sync_rejected", "ollama/sync")
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "ollama/sync") {
				return
			}
			var req ollamaSyncRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			rawBase := strings.TrimSpace(req.BaseURL)
			if rawBase == "" {
				rawBase = "http://127.0.0.1:11434"
			}
			redactor := (&adminstore.AuditRedactor{})
			if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor()
			}
			parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), rawBase, true)
			if ssrfErr != nil {
				emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "ollama_ssrf_rejected", "ollama/sync", ssrfCode, "ssrf_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
				writeModelErrorJSON(w, http.StatusBadRequest, redactor.RedactText(ssrfErr.Error(), false), ssrfCode, false)
				return
			}
			cleanBase := sanitizedTargetURLString(parsedBase)

			targets := req.Models
			if len(targets) == 0 {
				probeClient := newSSRFGuardedProbeClient(true)
				tags, _, tagErr := fetchOllamaTags(r.Context(), probeClient, parsedBase, redactor)
				if tagErr != nil {
					WriteJSON(w, http.StatusBadGateway, redactor.RedactText(tagErr.Error(), false), map[string]interface{}{
						"error_code": "OLLAMA_UNREACHABLE",
						"base_url":   cleanBase,
					})
					return
				}
				for _, tag := range tags {
					mName := strings.TrimSpace(tag.Name)
					if mName == "" {
						mName = strings.TrimSpace(tag.Model)
					}
					if mName == "" {
						continue
					}
					targets = append(targets, ollamaSyncModelInput{
						ModelName: mName,
						Name:      "Ollama " + mName,
						Category:  inferOllamaModelCategory(mName, tag.Details.Family),
						ModelUID:  buildOllamaModelUID(mName),
					})
				}
			}

			existingItems, listErr := modelStore.ListModelConfigs(r.Context(), "")
			if listErr != nil {
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型数据服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			existingByKey := make(map[string]string, len(existingItems))
			usedUIDs := make(map[string]struct{}, len(existingItems))
			for _, item := range existingItems {
				usedUIDs[strings.ToLower(item.ModelUID)] = struct{}{}
				if strings.EqualFold(item.Provider, "ollama") {
					key := strings.TrimRight(strings.TrimSpace(item.BaseURL), "/") + "|" + strings.ToLower(strings.TrimSpace(item.ModelName))
					existingByKey[key] = item.ModelUID
				}
			}

			created := make([]adminstore.ModelConfigItem, 0, len(targets))
			skipped := make([]map[string]string, 0)
			failed := make([]map[string]string, 0)
			enabledTrue := true

			for _, item := range targets {
				mName := strings.TrimSpace(item.ModelName)
				if mName == "" {
					continue
				}
				lookupKey := cleanBase + "|" + strings.ToLower(mName)
				if existingUID, exists := existingByKey[lookupKey]; exists {
					skipped = append(skipped, map[string]string{
						"model_name": mName,
						"model_uid":  existingUID,
						"reason":     "already_registered",
					})
					continue
				}
				cat := strings.ToLower(strings.TrimSpace(item.Category))
				if cat == "" {
					cat = inferOllamaModelCategory(mName, "")
				}
				if _, err := adminstore.NormalizeModelCategory(cat); err != nil {
					failed = append(failed, map[string]string{
						"model_name": mName,
						"reason":     err.Error(),
					})
					continue
				}
				displayName := strings.TrimSpace(item.Name)
				if displayName == "" {
					displayName = "Ollama " + mName
				}
				baseUID := strings.TrimSpace(item.ModelUID)
				if baseUID == "" {
					baseUID = buildOllamaModelUID(mName)
				}
				candidateUID := strings.ToLower(baseUID)
				if _, taken := usedUIDs[candidateUID]; taken {
					for suffix := 2; suffix <= 99; suffix++ {
						tryUID := fmt.Sprintf("%s-%d", candidateUID, suffix)
						if len(tryUID) > 63 {
							tryUID = fmt.Sprintf("%s-%d", strings.TrimRight(candidateUID[:59], ".-_"), suffix)
						}
						if _, busy := usedUIDs[tryUID]; !busy {
							candidateUID = tryUID
							break
						}
					}
				}
				rec, cErr := modelStore.CreateModelConfigWithAudit(r.Context(), adminstore.ModelConfigCreateRequest{
					ModelUID:    candidateUID,
					Name:        displayName,
					Category:    cat,
					Provider:    "ollama",
					BaseURL:     cleanBase,
					ModelName:   mName,
					IsDefault:   false,
					IsEnabled:   &enabledTrue,
					ExtraConfig: map[string]interface{}{"source": "ollama_sync"},
				}, actor.AuditMeta)
				if cErr != nil {
					failed = append(failed, map[string]string{
						"model_name": mName,
						"reason":     cErr.Error(),
					})
					continue
				}
				usedUIDs[strings.ToLower(rec.ModelUID)] = struct{}{}
				existingByKey[lookupKey] = rec.ModelUID
				created = append(created, rec)
			}

			WriteJSON(w, http.StatusOK, "Ollama 模型同步完成", map[string]interface{}{
				"base_url":      cleanBase,
				"created":       created,
				"skipped":       skipped,
				"failed":        failed,
				"created_count": len(created),
				"skipped_count": len(skipped),
				"failed_count":  len(failed),
			})
			return
		}

		// Subroutes under /api/v1/admin/models/{model_uid}[/test]
		if !strings.HasPrefix(reqPath, modelsRoutePrefix) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		rest := strings.TrimPrefix(reqPath, modelsRoutePrefix)
		parts := strings.Split(rest, "/")
		if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		modelUID := strings.TrimSpace(parts[0])

		// POST /api/v1/admin/models/{model_uid}/test (3-Phase Non-Blocking Probe)
		if len(parts) == 2 && parts[1] == "test" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
				return
			}
			// Phase 1: Auth + Freeze Precheck + Short Non-Locking Read + Decrypt + SSRF Pre-Validation
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "model_config_probe_rejected", modelUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID) {
				return
			}
			target, err := modelStore.GetModelConfigProbeTarget(r.Context(), modelUID)
			if err != nil {
				writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID, "model_config_probe_rejected", err)
				return
			}
			var redactor *adminstore.AuditRedactor
			if rp, ok := modelStore.(modelRequestRedactorProvider); ok && rp != nil {
				redactor = rp.NewRequestRedactor(target.PlainAPIKey)
			} else {
				redactor = (&adminstore.AuditRedactor{}).CloneWithSecrets(target.PlainAPIKey)
			}
			allowPrivate := allowPrivateHostForProvider(cfg, target.Provider)
			parsedBase, ssrfErrCode, ssrfErr := validateModelProbeURL(r.Context(), target.BaseURL, allowPrivate)
			if ssrfErr != nil {
				if ssrfErrCode == "" {
					ssrfErrCode = "INVALID_MODEL_BASE_URL"
				}
				emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "model_config_probe_rejected", modelUID, ssrfErrCode, "ssrf_or_url_validation_failed", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
				writeModelErrorJSON(w, http.StatusBadRequest, redactor.RedactText(ssrfErr.Error(), false), ssrfErrCode, false)
				return
			}

			// Phase 2: Bounded Outbound HTTP Probe (ZERO Open DB Transactions / ZERO Row Locks)
			probeClient := newSSRFGuardedProbeClient(allowPrivate)
			outcome := executeModelProbePhase2(r.Context(), probeClient, parsedBase, target, redactor)

			// Phase 3: Re-Check Write Freeze + Short Write TX (admin_users -> admin_model_configs FOR UPDATE -> admin_logs -> same_tx ledger)
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID) {
				return
			}
			if _, err := modelStore.RecordModelConfigTestWithAudit(r.Context(), modelUID, adminstore.ModelTestResultUpdate{
				TestStatus: outcome.TestStatus,
				LatencyMS:  outcome.LatencyMS,
				TestedAt:   outcome.TestedAt,
				HTTPStatus: outcome.HTTPStatus,
				Matched:    outcome.Matched,
				Summary:    outcome.Message,
			}, actor.AuditMeta); err != nil {
				writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID, "model_config_probe_rejected", err)
				return
			}

			WriteJSON(w, http.StatusOK, "连通性探测完成", ModelProbeResultDTO{
				ModelUID:     target.ModelUID,
				TestStatus:   outcome.TestStatus,
				LatencyMS:    outcome.LatencyMS,
				HTTPStatus:   outcome.HTTPStatus,
				ModelMatched: outcome.Matched,
				Message:      redactor.RedactText(outcome.Message, false),
				TestedAt:     outcome.TestedAt,
			})
			return
		}

		if len(parts) != 1 {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}

		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "model_config_read_rejected", modelUID); !ok {
				return
			}
			item, err := modelStore.GetModelConfig(r.Context(), modelUID)
			if err != nil {
				if errors.Is(err, adminstore.ErrModelNotFound) {
					writeModelErrorJSON(w, http.StatusNotFound, "模型配置不存在", "MODEL_NOT_FOUND", false)
					return
				}
				writeModelErrorJSON(w, http.StatusServiceUnavailable, "模型数据服务不可用", "ADMIN_STORE_UNAVAILABLE", false)
				return
			}
			WriteJSON(w, http.StatusOK, "获取成功", item)
		case http.MethodPut, http.MethodPatch:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "model_config_write_rejected", modelUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID) {
				return
			}
			var req adminstore.ModelConfigUpdateRequest
			if err := decodeModelJSONBody(r, &req); err != nil {
				writeModelErrorJSON(w, http.StatusBadRequest, "请求参数不合法", "INVALID_BODY", false)
				return
			}
			item, err := modelStore.UpdateModelConfigWithAudit(r.Context(), modelUID, req, actor.AuditMeta)
			if err != nil {
				writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID, "model_config_update_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "更新成功", item)
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "model_config_write_rejected", modelUID)
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID) {
				return
			}
			if err := modelStore.DeleteModelConfigWithAudit(r.Context(), modelUID, actor.AuditMeta); err != nil {
				writeModelStoreMutationError(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, modelUID, "model_config_delete_rejected", err)
				return
			}
			WriteJSON(w, http.StatusOK, "删除成功", map[string]interface{}{
				"model_uid": modelUID,
				"deleted":   true,
			})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
		}
	})
}
