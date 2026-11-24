package httpserver

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type brandingMockStore struct {
	*licenseMockStore
	branding *adminstore.SystemBrandingRecord
	assets   map[string]struct {
		mime string
		data []byte
	}
}

func newBrandingMockStore(pubB64, fp string) *brandingMockStore {
	return &brandingMockStore{
		licenseMockStore: newLicenseMockStore(pubB64, fp),
		assets: make(map[string]struct {
			mime string
			data []byte
		}),
	}
}

func (m *brandingMockStore) GetSystemBranding(_ context.Context) (adminstore.SystemBrandingRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.branding == nil {
		return adminstore.DefaultSystemBranding(), nil
	}
	return *m.branding, nil
}

func (m *brandingMockStore) UpsertSystemBranding(_ context.Context, in adminstore.UpsertBrandingInput, _ *int) (adminstore.SystemBrandingRecord, error) {
	if err := adminstore.ValidateBrandHexColor(in.PrimaryColor); err != nil {
		return adminstore.SystemBrandingRecord{}, err
	}
	if err := adminstore.ValidateBrandHexColor(in.AccentColor); err != nil {
		return adminstore.SystemBrandingRecord{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := adminstore.DefaultSystemBranding()
	if m.branding != nil {
		rec = *m.branding
	}
	rec.BrandName = in.BrandName
	rec.BrandSubtitle = in.BrandSubtitle
	rec.BrowserTitle = in.BrowserTitle
	rec.HidePoweredBy = in.HidePoweredBy
	rec.PrimaryColor = in.PrimaryColor
	rec.AccentColor = in.AccentColor
	rec.UpdatedAtUnix = time.Now().UTC().Unix()
	m.branding = &rec
	return rec, nil
}

func (m *brandingMockStore) UpdateBrandAsset(_ context.Context, slot, mimeType string, rawBytes []byte, _ *int) (adminstore.SystemBrandingRecord, error) {
	cleanBytes, normMIME, err := adminstore.ValidateAndSanitizeBrandAsset(slot, mimeType, rawBytes)
	if err != nil {
		return adminstore.SystemBrandingRecord{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.assets[slot] = struct {
		mime string
		data []byte
	}{mime: normMIME, data: cleanBytes}
	rec := adminstore.DefaultSystemBranding()
	if m.branding != nil {
		rec = *m.branding
	}
	rec.UpdatedAtUnix = time.Now().UTC().Unix()
	if slot == "logo" {
		rec.HasLogo = true
		rec.LogoURL = "/api/v1/public/branding/assets/logo?v=1"
	}
	m.branding = &rec
	return rec, nil
}

func (m *brandingMockStore) GetBrandAsset(_ context.Context, slot string) (string, []byte, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.assets[slot]
	if !ok {
		return "", nil, false, nil
	}
	return a.mime, a.data, true, nil
}

func (m *brandingMockStore) ResetSystemBranding(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	m.branding = nil
	m.assets = make(map[string]struct {
		mime string
		data []byte
	})
	return nil
}

func TestStage25BrandingEntitlementSVGCSPAndUnscopedGuards(t *testing.T) {
	const jwtSecret = "stage25-branding-http-secret"
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	t.Setenv("GRAPHINSIGHT_LICENSE_PUBLIC_KEY", pubB64)
	t.Setenv("GRAPHINSIGHT_MACHINE_FINGERPRINT_OVERRIDE", "fp-brand-1")

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newBrandingMockStore(pubB64, "fp-brand-1")
	cfg := config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		AdminSecretKey:             jwtSecret,
		OpsWriteFreezeCheckEnabled: true,
	}

	mux := http.NewServeMux()
	pubH := buildPublicBrandingHandler(store)
	mux.HandleFunc("/api/v1/public/branding", pubH)
	mux.HandleFunc("/api/v1/public/branding/", pubH)
	admH := buildAdminBrandingHandler(cfg, logger, store, store, store, store, store)
	mux.HandleFunc("/api/v1/admin/branding", admH)
	mux.HandleFunc("/api/v1/admin/branding/", admH)
	guarded := OpsWriteFreezeGuard(cfg, store, logger, mux)
	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Unlicensed (Community) -> PUT /api/v1/admin/branding returns 403 LICENSE_FEATURE_DISABLED
	reqPutDenied := httptest.NewRequest(http.MethodPut, "/api/v1/admin/branding", strings.NewReader(`{
		"brand_name":"Acme OEM","primary_color":"#112233","accent_color":"#445566"
	}`))
	reqPutDenied.Header.Set("Authorization", "Bearer "+adminJWT)
	recPutDenied := httptest.NewRecorder()
	guarded.ServeHTTP(recPutDenied, reqPutDenied)
	if recPutDenied.Code != http.StatusForbidden || !strings.Contains(recPutDenied.Body.String(), "LICENSE_FEATURE_DISABLED") {
		t.Fatalf("expected 403 LICENSE_FEATURE_DISABLED, got %d body=%s", recPutDenied.Code, recPutDenied.Body.String())
	}

	// 2. Grace readonly license -> returns 403 LICENSE_READONLY_GRACE
	now := time.Now().UTC()
	store.activeToken = makeSignedLicenseForHTTPTest(t, priv, adminstore.LicensePayload{
		LicenseID:          "lic-grace",
		CustomerName:       "Acme",
		Edition:            "enterprise",
		IssuedAt:           now.Add(-40 * 24 * time.Hour).Format(time.RFC3339),
		ExpiresAt:          now.Add(-2 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:          14,
		MachineFingerprint: "fp-brand-1",
		Features:           map[string]bool{"white_label": true},
	})
	reqPutGrace := httptest.NewRequest(http.MethodPut, "/api/v1/admin/branding", strings.NewReader(`{
		"brand_name":"Acme OEM","primary_color":"#112233","accent_color":"#445566"
	}`))
	reqPutGrace.Header.Set("Authorization", "Bearer "+adminJWT)
	recPutGrace := httptest.NewRecorder()
	guarded.ServeHTTP(recPutGrace, reqPutGrace)
	if recPutGrace.Code != http.StatusForbidden || !strings.Contains(recPutGrace.Body.String(), "LICENSE_READONLY_GRACE") {
		t.Fatalf("expected 403 LICENSE_READONLY_GRACE, got %d body=%s", recPutGrace.Code, recPutGrace.Body.String())
	}

	// 3. Active Enterprise white_label license -> PUT succeeds & scoped header rejected (400 INVALID_SCOPE)
	store.activeToken = makeSignedLicenseForHTTPTest(t, priv, adminstore.LicensePayload{
		LicenseID:          "lic-active",
		CustomerName:       "Acme",
		Edition:            "enterprise",
		IssuedAt:           now.Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt:          now.Add(30 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:          14,
		MachineFingerprint: "fp-brand-1",
		Features:           map[string]bool{"white_label": true},
	})
	reqScope := httptest.NewRequest(http.MethodGet, "/api/v1/admin/branding", nil)
	reqScope.Header.Set("Authorization", "Bearer "+adminJWT)
	reqScope.Header.Set("X-KB-ID", "kb-1")
	recScope := httptest.NewRecorder()
	guarded.ServeHTTP(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest || !strings.Contains(recScope.Body.String(), "INVALID_SCOPE") {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d body=%s", recScope.Code, recScope.Body.String())
	}

	reqPutOK := httptest.NewRequest(http.MethodPut, "/api/v1/admin/branding", strings.NewReader(`{
		"brand_name":"Acme AI Studio","brand_subtitle":"OEM Platform","browser_title":"Acme AI",
		"login_heading":"Welcome","login_subheading":"Sub","footer_copyright":"Copyright Acme",
		"hide_powered_by":true,"primary_color":"#112233","accent_color":"#445566"
	}`))
	reqPutOK.Header.Set("Authorization", "Bearer "+adminJWT)
	recPutOK := httptest.NewRecorder()
	guarded.ServeHTTP(recPutOK, reqPutOK)
	if recPutOK.Code != http.StatusOK || !strings.Contains(recPutOK.Body.String(), "Acme AI Studio") {
		t.Fatalf("expected 200 PUT branding, got %d body=%s", recPutOK.Code, recPutOK.Body.String())
	}

	// 4. Malicious SVG rejected (400 UNSAFE_BRAND_ASSET), clean SVG saved & served with sandbox CSP
	evilSVG := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	reqEvil := httptest.NewRequest(http.MethodPost, "/api/v1/admin/branding/assets/logo", strings.NewReader(`{"mime_type":"image/svg+xml","content_base64":"`+evilSVG+`"}`))
	reqEvil.Header.Set("Authorization", "Bearer "+adminJWT)
	recEvil := httptest.NewRecorder()
	guarded.ServeHTTP(recEvil, reqEvil)
	if recEvil.Code != http.StatusBadRequest || !strings.Contains(recEvil.Body.String(), "UNSAFE_BRAND_ASSET") {
		t.Fatalf("expected 400 UNSAFE_BRAND_ASSET, got %d body=%s", recEvil.Code, recEvil.Body.String())
	}

	cleanSVG := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="6"/></svg>`))
	reqClean := httptest.NewRequest(http.MethodPost, "/api/v1/admin/branding/assets/logo", strings.NewReader(`{"mime_type":"image/svg+xml","content_base64":"`+cleanSVG+`"}`))
	reqClean.Header.Set("Authorization", "Bearer "+adminJWT)
	recClean := httptest.NewRecorder()
	guarded.ServeHTTP(recClean, reqClean)
	if recClean.Code != http.StatusOK {
		t.Fatalf("expected 200 clean SVG upload, got %d body=%s", recClean.Code, recClean.Body.String())
	}

	// Public SVG stream has strict CSP + nosniff
	recAsset := httptest.NewRecorder()
	guarded.ServeHTTP(recAsset, httptest.NewRequest(http.MethodGet, "/api/v1/public/branding/assets/logo", nil))
	if recAsset.Code != http.StatusOK {
		t.Fatalf("expected 200 public logo asset, got %d", recAsset.Code)
	}
	if recAsset.Header().Get("Content-Type") != "image/svg+xml" ||
		recAsset.Header().Get("X-Content-Type-Options") != "nosniff" ||
		recAsset.Header().Get("Content-Security-Policy") != "default-src 'none'; style-src 'unsafe-inline'; sandbox" {
		t.Fatalf("missing strict SVG headers: %+v", recAsset.Header())
	}

	// Write freeze blocks branding PUT with 503 WRITE_FROZEN
	store.writeFreeze = true
	recFrozen := httptest.NewRecorder()
	reqFrozen := httptest.NewRequest(http.MethodPut, "/api/v1/admin/branding", strings.NewReader(`{"brand_name":"Blocked","primary_color":"#112233","accent_color":"#445566"}`))
	reqFrozen.Header.Set("Authorization", "Bearer "+adminJWT)
	guarded.ServeHTTP(recFrozen, reqFrozen)
	if recFrozen.Code != http.StatusServiceUnavailable || !strings.Contains(recFrozen.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN, got %d body=%s", recFrozen.Code, recFrozen.Body.String())
	}
	_ = json.Marshal
}
