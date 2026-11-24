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

type licenseMockStore struct {
	*stage19SnapStore
	writeFreeze bool
	pubKeyB64   string
	fingerprint string
	activeToken string
	usage       adminstore.LicenseUsageCounters
}

func newLicenseMockStore(pubB64, fp string) *licenseMockStore {
	return &licenseMockStore{
		stage19SnapStore: &stage19SnapStore{stage19MockStore: newStage19MockStore(true)},
		pubKeyB64:        pubB64,
		fingerprint:      fp,
		usage: adminstore.LicenseUsageCounters{
			Users:          3,
			KnowledgeBases: 2,
			Documents:      42,
		},
	}
}

func (m *licenseMockStore) CheckOpsWriteAllowed(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	return nil
}

func (m *licenseMockStore) EvaluateEffectiveLicense(_ context.Context, _ string, _ string, now time.Time) (adminstore.EffectiveLicenseStatus, error) {
	m.mu.Lock()
	tok := m.activeToken
	m.mu.Unlock()
	if tok == "" {
		return adminstore.EffectiveLicenseStatus{
			Edition:            "community",
			Status:             "unlicensed",
			ReadonlyGrace:      false,
			DaysRemaining:      0,
			MachineFingerprint: m.fingerprint,
			Quotas:             adminstore.DefaultCommunityQuotas(),
			Features:           adminstore.DefaultCommunityFeatures(),
		}, nil
	}
	_, eff, err := adminstore.VerifyLicenseTokenOffline(tok, m.pubKeyB64, m.fingerprint, now)
	if err != nil {
		return adminstore.EffectiveLicenseStatus{
			Edition:            "enterprise",
			Status:             "expired",
			ReadonlyGrace:      true,
			MachineFingerprint: m.fingerprint,
			Features:           adminstore.DefaultCommunityFeatures(),
		}, nil
	}
	return eff, nil
}

func (m *licenseMockStore) ActivateVerifiedLicense(_ context.Context, token string, _ string, _ string, _ *int) (adminstore.EffectiveLicenseStatus, error) {
	_, eff, err := adminstore.VerifyLicenseTokenOffline(token, m.pubKeyB64, m.fingerprint, time.Now().UTC())
	if err != nil {
		return adminstore.EffectiveLicenseStatus{}, err
	}
	m.mu.Lock()
	m.activeToken = token
	m.mu.Unlock()
	return eff, nil
}

func (m *licenseMockStore) ResetLicenseState(_ context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.writeFreeze {
		return adminstore.ErrOpsWriteFrozen
	}
	m.activeToken = ""
	return nil
}

func (m *licenseMockStore) GetLicenseUsageCounters(_ context.Context) (adminstore.LicenseUsageCounters, error) {
	return m.usage, nil
}

func makeSignedLicenseForHTTPTest(t *testing.T, priv ed25519.PrivateKey, payload adminstore.LicensePayload) string {
	t.Helper()
	raw, _ := json.Marshal(payload)
	sig := ed25519.Sign(priv, raw)
	return adminstore.LicenseTokenPrefix + base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestStage24LicenseHTTPPublicSummaryActivationAndNonDeadlock(t *testing.T) {
	const jwtSecret = "stage24-license-http-secret"
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	t.Setenv("GRAPHINSIGHT_LICENSE_PUBLIC_KEY", pubB64)
	t.Setenv("GRAPHINSIGHT_MACHINE_FINGERPRINT_OVERRIDE", "fp-http-node-1")

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newLicenseMockStore(pubB64, "fp-http-node-1")
	cfg := config.Config{
		RBACAuthzMode:              "go_db",
		RBACEnforceBusinessAPI:     true,
		AuthVersionEnforce:         true,
		AdminSecretKey:             jwtSecret,
		OpsWriteFreezeCheckEnabled: true,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/system/license", buildPublicLicenseSummaryHandler(store, pubB64))
	admH := buildAdminLicenseHandler(cfg, logger, store, store, store, store, pubB64)
	mux.HandleFunc("/api/v1/admin/license", admH)
	mux.HandleFunc("/api/v1/admin/license/", admH)
	guarded := OpsWriteFreezeGuard(cfg, store, logger, mux)
	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Public summary returns strictly non-sensitive fields + nosniff
	reqPub := httptest.NewRequest(http.MethodGet, "/api/v1/system/license", nil)
	recPub := httptest.NewRecorder()
	guarded.ServeHTTP(recPub, reqPub)
	if recPub.Code != http.StatusOK || recPub.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("unexpected public license response: %d headers=%v", recPub.Code, recPub.Header())
	}
	if strings.Contains(recPub.Body.String(), "customer_name") || strings.Contains(recPub.Body.String(), "machine_fingerprint") || strings.Contains(recPub.Body.String(), "license_token") {
		t.Fatalf("public endpoint leaked sensitive license fields: %s", recPub.Body.String())
	}

	// 2. Admin scoped request rejected with 400 INVALID_SCOPE
	reqScope := httptest.NewRequest(http.MethodGet, "/api/v1/admin/license", nil)
	reqScope.Header.Set("Authorization", "Bearer "+adminJWT)
	reqScope.Header.Set("X-KB-ID", "kb-1")
	recScope := httptest.NewRecorder()
	guarded.ServeHTTP(recScope, reqScope)
	if recScope.Code != http.StatusBadRequest || !strings.Contains(recScope.Body.String(), "INVALID_SCOPE") {
		t.Fatalf("expected 400 INVALID_SCOPE, got %d body=%s", recScope.Code, recScope.Body.String())
	}

	// 3. Activate expired-in-grace token first, then verify renewal activation succeeds EVEN under grace + write_freeze!
	now := time.Now().UTC()
	graceTok := makeSignedLicenseForHTTPTest(t, priv, adminstore.LicensePayload{
		LicenseID:          "lic-grace-1",
		CustomerName:       "Secret Customer Name",
		Edition:            "pro",
		IssuedAt:           now.Add(-40 * 24 * time.Hour).Format(time.RFC3339),
		ExpiresAt:          now.Add(-5 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:          14,
		MachineFingerprint: "fp-http-node-1",
		Quotas:             adminstore.LicenseQuotas{MaxUsers: 20, MaxKBs: 10, MaxDocuments: 1000},
		Features:           map[string]bool{"mcp_server": true},
	})
	store.activeToken = graceTok

	// Public endpoint now reflects grace_readonly without leaking customer_name or fingerprint
	recPubGrace := httptest.NewRecorder()
	guarded.ServeHTTP(recPubGrace, httptest.NewRequest(http.MethodGet, "/api/v1/system/license", nil))
	if !strings.Contains(recPubGrace.Body.String(), `"grace_readonly"`) || strings.Contains(recPubGrace.Body.String(), "Secret Customer Name") || strings.Contains(recPubGrace.Body.String(), "fp-http-node-1") {
		t.Fatalf("unexpected grace public payload: %s", recPubGrace.Body.String())
	}

	// Enable write_freeze AND verify renewal activation STILL succeeds (never deadlocks!)
	store.writeFreeze = true
	renewTok := makeSignedLicenseForHTTPTest(t, priv, adminstore.LicensePayload{
		LicenseID:          "lic-ent-renew",
		CustomerName:       "Acme Enterprise",
		Edition:            "enterprise",
		IssuedAt:           now.Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt:          now.Add(365 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:          14,
		MachineFingerprint: "fp-http-node-1",
		Quotas:             adminstore.LicenseQuotas{MaxUsers: 500, MaxKBs: 100, MaxDocuments: 50000},
		Features:           map[string]bool{"white_label": true, "mcp_server": true},
	})
	reqAct := httptest.NewRequest(http.MethodPost, "/api/v1/admin/license/activate", strings.NewReader(`{"token":"`+renewTok+`"}`))
	reqAct.Header.Set("Authorization", "Bearer "+adminJWT)
	recAct := httptest.NewRecorder()
	guarded.ServeHTTP(recAct, reqAct)
	if recAct.Code != http.StatusOK || !strings.Contains(recAct.Body.String(), `"enterprise"`) || !strings.Contains(recAct.Body.String(), `"active"`) {
		t.Fatalf("expected non-deadlocking 200 activation under write_freeze+grace, got %d body=%s", recAct.Code, recAct.Body.String())
	}

	// Verify audit ledger scrubbed raw token
	store.mu.Lock()
	for _, ev := range store.auditEvents {
		b, _ := json.Marshal(ev)
		if strings.Contains(string(b), renewTok) {
			t.Fatalf("raw license token leaked to audit ledger: %s", string(b))
		}
	}
	store.mu.Unlock()

	// DELETE reset is blocked while write_freeze=true
	reqDelFrozen := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/license", nil)
	reqDelFrozen.Header.Set("Authorization", "Bearer "+adminJWT)
	recDelFrozen := httptest.NewRecorder()
	guarded.ServeHTTP(recDelFrozen, reqDelFrozen)
	if recDelFrozen.Code != http.StatusServiceUnavailable || !strings.Contains(recDelFrozen.Body.String(), "WRITE_FROZEN") {
		t.Fatalf("expected 503 WRITE_FROZEN on DELETE under write_freeze, got %d body=%s", recDelFrozen.Code, recDelFrozen.Body.String())
	}
}
