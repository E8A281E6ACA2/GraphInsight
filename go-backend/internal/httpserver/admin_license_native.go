package httpserver

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type adminLicenseStore interface {
	EvaluateEffectiveLicense(ctx context.Context, publicKeyB64 string, currentFingerprint string, now time.Time) (adminstore.EffectiveLicenseStatus, error)
	ActivateVerifiedLicense(ctx context.Context, token string, publicKeyB64 string, currentFingerprint string, actorID *int) (adminstore.EffectiveLicenseStatus, error)
	ResetLicenseState(ctx context.Context) error
	GetLicenseUsageCounters(ctx context.Context) (adminstore.LicenseUsageCounters, error)
}

var _ adminLicenseStore = (*adminstore.Client)(nil)

func asAdminLicenseStore(store interface{}) adminLicenseStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(adminLicenseStore)
	return typed
}

type licenseTokenPayload struct {
	Token string `json:"token"`
}

func writeLicenseVerificationError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, adminstore.ErrInvalidLicenseSignature):
		WriteJSON(w, http.StatusBadRequest, "许可签名校验失败", map[string]string{"error_code": "INVALID_LICENSE_SIGNATURE"})
	case errors.Is(err, adminstore.ErrLicenseFingerprintMismatch):
		WriteJSON(w, http.StatusBadRequest, "设备指纹不匹配", map[string]string{"error_code": "LICENSE_FINGERPRINT_MISMATCH"})
	case errors.Is(err, adminstore.ErrInvalidLicenseToken):
		WriteJSON(w, http.StatusBadRequest, "许可令牌格式或载荷无效", map[string]string{"error_code": "INVALID_LICENSE_TOKEN"})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写冻结状态", map[string]string{"error_code": "WRITE_FROZEN"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "许可处理失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

func buildPublicLicenseSummaryHandler(store adminLicenseStore, publicKeyB64 string) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			return
		}
		eff := adminstore.EffectiveLicenseStatus{
			Edition:       "community",
			Status:        "unlicensed",
			ReadonlyGrace: false,
			DaysRemaining: 0,
			Features:      adminstore.DefaultCommunityFeatures(),
		}
		if store != nil {
			res, err := store.EvaluateEffectiveLicense(r.Context(), adminstore.ResolveLicensePublicKey(publicKeyB64), adminstore.ComputeMachineFingerprint(), time.Now().UTC())
			if err == nil {
				eff = res
			}
		}
		// Public summary omits license_token, customer_name, and machine_fingerprint strictly (ADV-24A-03).
		WriteJSON(w, http.StatusOK, "ok", map[string]interface{}{
			"edition":        eff.Edition,
			"status":         eff.Status,
			"readonly_grace": eff.ReadonlyGrace,
			"days_remaining": eff.DaysRemaining,
			"features":       eff.Features,
		})
	})
}

func buildAdminLicenseHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminLicenseStore,
	rawStore interface{},
	publicKeyB64 string,
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "许可存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")
		effPubKey := adminstore.ResolveLicensePublicKey(publicKeyB64)
		fp := adminstore.ComputeMachineFingerprint()

		switch trimmed {
		case "/api/v1/admin/license":
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "license_read_rejected", ""); !ok {
					return
				}
				eff, err := store.EvaluateEffectiveLicense(r.Context(), effPubKey, fp, time.Now().UTC())
				if err != nil {
					writeLicenseVerificationError(w, err)
					return
				}
				usage, uErr := store.GetLicenseUsageCounters(r.Context())
				if uErr != nil {
					usage = adminstore.LicenseUsageCounters{}
				}
				WriteJSON(w, http.StatusOK, "获取授权信息成功", map[string]interface{}{
					"license": eff,
					"usage":   usage,
				})
			case http.MethodDelete:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "license_reset_rejected", "")
				if !ok {
					return
				}
				if err := store.ResetLicenseState(r.Context()); err != nil {
					writeLicenseVerificationError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "license_reset", "system_license", "active", "success", nil, map[string]interface{}{"edition": "community", "status": "unlicensed"})
				eff, _ := store.EvaluateEffectiveLicense(r.Context(), effPubKey, fp, time.Now().UTC())
				WriteJSON(w, http.StatusOK, "已重置为社区默认授权", map[string]interface{}{"license": eff})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return

		case "/api/v1/admin/license/verify-preview":
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "license_preview_rejected", ""); !ok {
				return
			}
			var payload licenseTokenPayload
			if err := decodeParserStrictJSON(r, parserJSONBodyLimit, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			_, eff, err := adminstore.VerifyLicenseTokenOffline(payload.Token, effPubKey, fp, time.Now().UTC())
			if err != nil {
				writeLicenseVerificationError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "离线许可验签通过", map[string]interface{}{"preview": eff})
			return

		case "/api/v1/admin/license/activate":
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "license_activate_rejected", "")
			if !ok {
				return
			}
			var payload licenseTokenPayload
			if err := decodeParserStrictJSON(r, parserJSONBodyLimit, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			actorID := actor.UserID
			eff, err := store.ActivateVerifiedLicense(r.Context(), payload.Token, effPubKey, fp, &actorID)
			if err != nil {
				errMsg := err.Error()
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "license_activation_rejected", "system_license", "active", "rejected", &errMsg, map[string]interface{}{"masked_token": adminstore.MaskLicenseToken(payload.Token)}, payload.Token)
				writeLicenseVerificationError(w, err)
				return
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "license_activated", "system_license", eff.LicenseID, "success", nil, map[string]interface{}{
				"edition":      eff.Edition,
				"status":       eff.Status,
				"expires_at":   eff.ExpiresAt,
				"masked_token": eff.MaskedToken,
			}, payload.Token)
			usage, _ := store.GetLicenseUsageCounters(r.Context())
			WriteJSON(w, http.StatusOK, "离线许可激活成功", map[string]interface{}{
				"license": eff,
				"usage":   usage,
			})
			return
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	})
}
