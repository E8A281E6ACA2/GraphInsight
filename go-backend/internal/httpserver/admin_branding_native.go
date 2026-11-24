package httpserver

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const brandingAssetJSONBodyLimit = 2 * 1024 * 1024

type adminBrandingStore interface {
	GetSystemBranding(ctx context.Context) (adminstore.SystemBrandingRecord, error)
	UpsertSystemBranding(ctx context.Context, input adminstore.UpsertBrandingInput, actorID *int) (adminstore.SystemBrandingRecord, error)
	UpdateBrandAsset(ctx context.Context, slot string, mimeType string, rawBytes []byte, actorID *int) (adminstore.SystemBrandingRecord, error)
	GetBrandAsset(ctx context.Context, slot string) (string, []byte, bool, error)
	ResetSystemBranding(ctx context.Context) error
}

var _ adminBrandingStore = (*adminstore.Client)(nil)

func asAdminBrandingStore(store interface{}) adminBrandingStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(adminBrandingStore)
	return typed
}

func checkWhiteLabelEntitlement(ctx context.Context, licStore adminLicenseStore) (adminstore.EffectiveLicenseStatus, bool, string, string) {
	if licStore == nil {
		return adminstore.EffectiveLicenseStatus{
			Edition: "community",
			Status:  "unlicensed",
		}, false, "LICENSE_FEATURE_DISABLED", "当前授权版本未启用白标 OEM 功能"
	}
	eff, err := licStore.EvaluateEffectiveLicense(
		ctx,
		adminstore.ResolveLicensePublicKey(""),
		adminstore.ComputeMachineFingerprint(),
		time.Now().UTC(),
	)
	if err != nil {
		return eff, false, "LICENSE_FEATURE_DISABLED", "授权状态不可用，无法变更白标配置"
	}
	if eff.ReadonlyGrace {
		return eff, false, "LICENSE_READONLY_GRACE", "授权处于只读宽限或过期状态，请先续期激活"
	}
	if ok, _ := adminstore.CheckFeatureEnabled(eff, "white_label"); !ok {
		return eff, false, "LICENSE_FEATURE_DISABLED", "当前授权版本尚未包含白标 OEM 功能"
	}
	return eff, true, "", ""
}

func writeBrandingStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, adminstore.ErrInvalidBrandColor):
		WriteJSON(w, http.StatusBadRequest, "品牌色必须为标准十六进制颜色（如 #1B7F79）", map[string]string{"error_code": "INVALID_BRAND_COLOR"})
	case errors.Is(err, adminstore.ErrInvalidBrandSlot):
		WriteJSON(w, http.StatusBadRequest, "不支持的品牌资源槽位", map[string]string{"error_code": "INVALID_BRAND_SLOT"})
	case errors.Is(err, adminstore.ErrBrandAssetTooLarge):
		WriteJSON(w, http.StatusBadRequest, "上传图片超出槽位大小限制", map[string]string{"error_code": "BRAND_ASSET_TOO_LARGE"})
	case errors.Is(err, adminstore.ErrUnsupportedAssetMIME):
		WriteJSON(w, http.StatusBadRequest, "不支持的图片格式", map[string]string{"error_code": "UNSUPPORTED_BRAND_ASSET_MIME"})
	case errors.Is(err, adminstore.ErrUnsafeBrandAsset):
		WriteJSON(w, http.StatusBadRequest, "上传资源未通过安全校验（拒绝含脚本或非法格式的 SVG/图片）", map[string]string{"error_code": "UNSAFE_BRAND_ASSET"})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写冻结状态", map[string]string{"error_code": "WRITE_FROZEN"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "品牌配置操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

func buildPublicBrandingHandler(store adminBrandingStore) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")
		if trimmed == "/api/v1/public/branding" {
			rec := adminstore.DefaultSystemBranding()
			if store != nil {
				if loaded, err := store.GetSystemBranding(r.Context()); err == nil {
					rec = loaded
				}
			}
			WriteJSON(w, http.StatusOK, "ok", map[string]interface{}{
				"brand_name":       rec.BrandName,
				"brand_subtitle":   rec.BrandSubtitle,
				"browser_title":    rec.BrowserTitle,
				"login_heading":    rec.LoginHeading,
				"login_subheading": rec.LoginSubheading,
				"footer_copyright": rec.FooterCopyright,
				"hide_powered_by":  rec.HidePoweredBy,
				"primary_color":    rec.PrimaryColor,
				"accent_color":     rec.AccentColor,
				"logo_url":         rec.LogoURL,
				"favicon_url":      rec.FaviconURL,
				"login_hero_url":   rec.LoginHeroURL,
				"updated_at_unix":  rec.UpdatedAtUnix,
			})
			return
		}

		const assetPrefix = "/api/v1/public/branding/assets/"
		if strings.HasPrefix(trimmed, assetPrefix) {
			slot := strings.TrimPrefix(trimmed, assetPrefix)
			if store == nil || slot == "" || strings.Contains(slot, "/") {
				WriteJSON(w, http.StatusNotFound, "品牌资源不存在", map[string]string{"error_code": "BRAND_ASSET_NOT_FOUND"})
				return
			}
			mimeType, rawBytes, found, err := store.GetBrandAsset(r.Context(), slot)
			if err != nil {
				writeBrandingStoreError(w, err)
				return
			}
			if !found || len(rawBytes) == 0 {
				WriteJSON(w, http.StatusNotFound, "品牌资源未配置", map[string]string{"error_code": "BRAND_ASSET_NOT_FOUND"})
				return
			}
			w.Header().Set("Content-Type", mimeType)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("Cache-Control", "public, max-age=300")
			if mimeType == "image/svg+xml" {
				w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(rawBytes)
			return
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	})
}

type brandingUpdatePayload struct {
	BrandName       string `json:"brand_name"`
	BrandSubtitle   string `json:"brand_subtitle"`
	BrowserTitle    string `json:"browser_title"`
	LoginHeading    string `json:"login_heading"`
	LoginSubheading string `json:"login_subheading"`
	FooterCopyright string `json:"footer_copyright"`
	HidePoweredBy   bool   `json:"hide_powered_by"`
	PrimaryColor    string `json:"primary_color"`
	AccentColor     string `json:"accent_color"`
}

type brandingAssetUploadPayload struct {
	MimeType      string `json:"mime_type"`
	ContentBase64 string `json:"content_base64"`
}

func buildAdminBrandingHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminBrandingStore,
	licStore adminLicenseStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "品牌配置存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")
		if trimmed == "/api/v1/admin/branding" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "branding_read_rejected", ""); !ok {
					return
				}
				rec, err := store.GetSystemBranding(r.Context())
				if err != nil {
					writeBrandingStoreError(w, err)
					return
				}
				eff, allowed, _, _ := checkWhiteLabelEntitlement(r.Context(), licStore)
				WriteJSON(w, http.StatusOK, "获取品牌配置成功", map[string]interface{}{
					"branding":             rec,
					"white_label_licensed": allowed,
					"license_edition":      eff.Edition,
					"license_status":       eff.Status,
				})
			case http.MethodPut:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "branding_write_rejected", "")
				if !ok {
					return
				}
				if _, allowed, code, msg := checkWhiteLabelEntitlement(r.Context(), licStore); !allowed {
					WriteJSON(w, http.StatusForbidden, msg, map[string]string{"error_code": code})
					return
				}
				var payload brandingUpdatePayload
				if err := decodeParserStrictJSON(r, parserJSONBodyLimit, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				actorID := actor.UserID
				rec, err := store.UpsertSystemBranding(r.Context(), adminstore.UpsertBrandingInput{
					BrandName:       payload.BrandName,
					BrandSubtitle:   payload.BrandSubtitle,
					BrowserTitle:    payload.BrowserTitle,
					LoginHeading:    payload.LoginHeading,
					LoginSubheading: payload.LoginSubheading,
					FooterCopyright: payload.FooterCopyright,
					HidePoweredBy:   payload.HidePoweredBy,
					PrimaryColor:    payload.PrimaryColor,
					AccentColor:     payload.AccentColor,
				}, &actorID)
				if err != nil {
					writeBrandingStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "branding_updated", "system_branding", "default", "success", nil, map[string]interface{}{"brand_name": rec.BrandName, "primary_color": rec.PrimaryColor})
				WriteJSON(w, http.StatusOK, "更新品牌配置成功", map[string]interface{}{"branding": rec})
			case http.MethodDelete:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "branding_reset_rejected", "")
				if !ok {
					return
				}
				if err := store.ResetSystemBranding(r.Context()); err != nil {
					writeBrandingStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "branding_reset", "system_branding", "default", "success", nil, nil)
				rec, _ := store.GetSystemBranding(r.Context())
				WriteJSON(w, http.StatusOK, "已重置为默认品牌外观", map[string]interface{}{"branding": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		const adminAssetPrefix = "/api/v1/admin/branding/assets/"
		if strings.HasPrefix(trimmed, adminAssetPrefix) && r.Method == http.MethodPost {
			slot := strings.TrimPrefix(trimmed, adminAssetPrefix)
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "branding_asset_rejected", slot)
			if !ok {
				return
			}
			if _, allowed, code, msg := checkWhiteLabelEntitlement(r.Context(), licStore); !allowed {
				WriteJSON(w, http.StatusForbidden, msg, map[string]string{"error_code": code})
				return
			}

			var mimeType string
			var rawBytes []byte
			ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
			if strings.HasPrefix(ct, "multipart/form-data") {
				if err := r.ParseMultipartForm(brandingAssetJSONBodyLimit); err != nil {
					WriteJSON(w, http.StatusBadRequest, "表单解析失败或文件过大", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				file, hdr, err := r.FormFile("file")
				if err != nil {
					WriteJSON(w, http.StatusBadRequest, "缺少 file 上传字段", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				defer file.Close()
				mimeType = hdr.Header.Get("Content-Type")
				if mimeType == "" {
					mimeType = r.FormValue("mime_type")
				}
				rawBytes, err = io.ReadAll(io.LimitReader(file, brandingAssetJSONBodyLimit+1))
				if err != nil || len(rawBytes) > brandingAssetJSONBodyLimit {
					WriteJSON(w, http.StatusBadRequest, "读取上传文件失败或超过限制", map[string]string{"error_code": "BRAND_ASSET_TOO_LARGE"})
					return
				}
			} else {
				var payload brandingAssetUploadPayload
				if err := decodeParserStrictJSON(r, brandingAssetJSONBodyLimit, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				decoded, bErr := base64.StdEncoding.DecodeString(strings.TrimSpace(payload.ContentBase64))
				if bErr != nil {
					WriteJSON(w, http.StatusBadRequest, "content_base64 解码失败", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				mimeType = payload.MimeType
				rawBytes = decoded
			}

			actorID := actor.UserID
			rec, err := store.UpdateBrandAsset(r.Context(), slot, mimeType, rawBytes, &actorID)
			if err != nil {
				writeBrandingStoreError(w, err)
				return
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "branding_asset_updated", "system_branding", slot, "success", nil, map[string]interface{}{"slot": slot, "mime_type": mimeType})
			WriteJSON(w, http.StatusOK, "品牌图标上传成功", map[string]interface{}{"branding": rec})
			return
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	})
}
