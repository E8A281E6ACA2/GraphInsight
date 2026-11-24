package adminstore

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func signTestLicenseToken(t *testing.T, priv ed25519.PrivateKey, payload LicensePayload) string {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	sig := ed25519.Sign(priv, raw)
	return LicenseTokenPrefix + base64.RawURLEncoding.EncodeToString(raw) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestStage24Ed25519LifecycleGraceFingerprintAndQuotas(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)

	payload := LicensePayload{
		LicenseID:          "lic-ent-001",
		CustomerName:       "Acme Corp",
		Edition:            "enterprise",
		IssuedAt:           now.Add(-10 * 24 * time.Hour).Format(time.RFC3339),
		ExpiresAt:          now.Add(20 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:          14,
		MachineFingerprint: "fp-node-1",
		Quotas:             LicenseQuotas{MaxUsers: 50, MaxKBs: 10, MaxDocuments: 1000},
		Features:           map[string]bool{"white_label": true, "mcp_server": true, "shared_spaces": false},
	}
	tok := signTestLicenseToken(t, priv, payload)

	// 1. Active verification on matching fingerprint
	_, eff, err := VerifyLicenseTokenOffline(tok, pubB64, "fp-node-1", now)
	if err != nil {
		t.Fatalf("expected valid active license, got %v", err)
	}
	if eff.Status != "active" || eff.ReadonlyGrace || eff.DaysRemaining != 20 {
		t.Fatalf("unexpected active state: %+v", eff)
	}
	if ok, _ := CheckFeatureEnabled(eff, "white_label"); !ok {
		t.Fatalf("expected white_label enabled")
	}
	if ok, _ := CheckFeatureEnabled(eff, "shared_spaces"); ok {
		t.Fatalf("expected shared_spaces disabled")
	}
	if ok, _ := CheckQuotaAllowed(eff, "users", 49); !ok {
		t.Fatalf("expected 49 < 50 users allowed")
	}
	if ok, _ := CheckQuotaAllowed(eff, "users", 50); ok {
		t.Fatalf("expected 50 >= 50 users blocked")
	}

	// 2. Grace readonly window (after expiresAt, within +14 graceDays)
	graceTime := now.Add(25 * 24 * time.Hour)
	_, effGrace, err := VerifyLicenseTokenOffline(tok, pubB64, "fp-node-1", graceTime)
	if err != nil || effGrace.Status != "grace_readonly" || !effGrace.ReadonlyGrace {
		t.Fatalf("expected grace_readonly, got %+v err=%v", effGrace, err)
	}
	if ok, _ := CheckFeatureEnabled(effGrace, "white_label"); ok {
		t.Fatalf("expected feature blocked in grace_readonly")
	}

	// 3. Expired after grace window
	expiredTime := now.Add(40 * 24 * time.Hour)
	_, effExp, err := VerifyLicenseTokenOffline(tok, pubB64, "fp-node-1", expiredTime)
	if err != nil || effExp.Status != "expired" || !effExp.ReadonlyGrace {
		t.Fatalf("expected expired, got %+v err=%v", effExp, err)
	}

	// 4. Tampered signature -> ErrInvalidLicenseSignature
	tampered := tok[:len(tok)-4] + "AAAA"
	if _, _, err := VerifyLicenseTokenOffline(tampered, pubB64, "fp-node-1", now); !errors.Is(err, ErrInvalidLicenseSignature) {
		t.Fatalf("expected ErrInvalidLicenseSignature, got %v", err)
	}

	// 5. Fingerprint mismatch -> ErrLicenseFingerprintMismatch
	if _, _, err := VerifyLicenseTokenOffline(tok, pubB64, "fp-wrong-host", now); !errors.Is(err, ErrLicenseFingerprintMismatch) {
		t.Fatalf("expected ErrLicenseFingerprintMismatch, got %v", err)
	}
}

func TestStage24LicenseStoreActivationNeverClobbersValidOnReject(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	pubB64 := base64.StdEncoding.EncodeToString(pub)
	now := time.Now().UTC()
	validTok := signTestLicenseToken(t, priv, LicensePayload{
		LicenseID:    "lic-pro-1",
		CustomerName: "Beta Co",
		Edition:      "pro",
		IssuedAt:     now.Add(-time.Hour).Format(time.RFC3339),
		ExpiresAt:    now.Add(30 * 24 * time.Hour).Format(time.RFC3339),
		GraceDays:    7,
		Quotas:       LicenseQuotas{MaxUsers: 25},
		Features:     map[string]bool{"mcp_server": true},
	})

	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			// 1. EvaluateEffectiveLicense with no row -> unlicensed community
			{
				matchSQL: "FROM system_license_state",
				cols: []string{
					"id", "state_key", "license_token", "license_id", "customer_name", "edition",
					"issued_at", "expires_at", "grace_days", "machine_fingerprint", "quotas_json",
					"features_json", "activated_by", "activated_at", "updated_at",
				},
				rows: nil,
			},
			// 2. ActivateVerifiedLicense upserts DB ONLY on valid token
			{
				matchSQL: "INSERT INTO system_license_state",
			},
		},
	}
	db := sql.OpenDB(mrConnector{s: script})
	defer db.Close()
	client := &Client{db: db}

	eff, err := client.EvaluateEffectiveLicense(context.Background(), pubB64, "fp-1", now)
	if err != nil || eff.Status != "unlicensed" || eff.Edition != "community" {
		t.Fatalf("expected community unlicensed fallback, got %+v err=%v", eff, err)
	}

	// Bad signature rejected BEFORE touching DB (if it hit DB, mock script would fail with unexpected SQL)
	if _, err := client.ActivateVerifiedLicense(context.Background(), "GI1.invalid.sig", pubB64, "fp-1", nil); err == nil {
		t.Fatalf("expected invalid token rejected before DB write")
	}

	// Valid token upserts cleanly
	uid := 1
	effAct, err := client.ActivateVerifiedLicense(context.Background(), validTok, pubB64, "fp-1", &uid)
	if err != nil || effAct.Edition != "pro" || effAct.Status != "active" {
		t.Fatalf("expected pro active license, got %+v err=%v", effAct, err)
	}
	if !strings.HasPrefix(effAct.MaskedToken, "GI1.") {
		t.Fatalf("expected masked token, got %q", effAct.MaskedToken)
	}
	_ = driver.Value(nil)
}
