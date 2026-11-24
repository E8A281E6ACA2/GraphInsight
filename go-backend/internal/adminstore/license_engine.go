package adminstore

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"
)

const (
	// DefaultVendoredLicensePublicKey is an Ed25519 verification-only public key (32 bytes, base64).
	// Runtime server packages intentionally contain ZERO private signing keys (ADV-24A-02).
	DefaultVendoredLicensePublicKey = "xH8w2P5nB0kL9mQ3vR7sT1yW4zX6cV2bN8mK5jH3gF0="
	LicenseTokenPrefix              = "GI1."
)

var (
	ErrInvalidLicenseToken        = errors.New("invalid license token format or payload")
	ErrInvalidLicenseSignature    = errors.New("invalid license ed25519 signature")
	ErrLicenseFingerprintMismatch = errors.New("license machine fingerprint mismatch")
)

var allowedLicenseEditions = map[string]struct{}{
	"community":  {},
	"pro":        {},
	"enterprise": {},
	"oem":        {},
}

type LicenseQuotas struct {
	MaxUsers     int `json:"max_users"`
	MaxKBs       int `json:"max_kbs"`
	MaxDocuments int `json:"max_documents"`
	MaxStorageGB int `json:"max_storage_gb"`
}

type LicensePayload struct {
	LicenseID          string          `json:"license_id"`
	CustomerName       string          `json:"customer_name"`
	Edition            string          `json:"edition"`
	IssuedAt           string          `json:"issued_at"`
	ExpiresAt          string          `json:"expires_at"`
	GraceDays          int             `json:"grace_days"`
	MachineFingerprint string          `json:"machine_fingerprint"`
	Quotas             LicenseQuotas   `json:"quotas"`
	Features           map[string]bool `json:"features"`
}

type LicenseUsageCounters struct {
	Users          int `json:"users"`
	KnowledgeBases int `json:"knowledge_bases"`
	Documents      int `json:"documents"`
}

type LicenseStateRecord struct {
	ID                 int64           `json:"id"`
	StateKey           string          `json:"state_key"`
	LicenseToken       string          `json:"-"`
	MaskedToken        string          `json:"masked_token"`
	LicenseID          string          `json:"license_id"`
	CustomerName       string          `json:"customer_name"`
	Edition            string          `json:"edition"`
	IssuedAt           string          `json:"issued_at"`
	ExpiresAt          string          `json:"expires_at"`
	GraceDays          int             `json:"grace_days"`
	MachineFingerprint string          `json:"machine_fingerprint"`
	Quotas             LicenseQuotas   `json:"quotas"`
	Features           map[string]bool `json:"features"`
	ActivatedBy        *int            `json:"activated_by,omitempty"`
	ActivatedAt        string          `json:"activated_at"`
	UpdatedAt          string          `json:"updated_at"`
}

type EffectiveLicenseStatus struct {
	LicenseID          string          `json:"license_id,omitempty"`
	CustomerName       string          `json:"customer_name,omitempty"`
	Edition            string          `json:"edition"`
	Status             string          `json:"status"` // unlicensed | active | grace_readonly | expired
	ReadonlyGrace      bool            `json:"readonly_grace"`
	DaysRemaining      int             `json:"days_remaining"`
	GraceDays          int             `json:"grace_days"`
	IssuedAt           string          `json:"issued_at,omitempty"`
	ExpiresAt          string          `json:"expires_at,omitempty"`
	MachineFingerprint string          `json:"machine_fingerprint"`
	BoundFingerprint   string          `json:"bound_fingerprint,omitempty"`
	MaskedToken        string          `json:"masked_token,omitempty"`
	Quotas             LicenseQuotas   `json:"quotas"`
	Features           map[string]bool `json:"features"`
	VerificationError  string          `json:"verification_error,omitempty"`
}

func ResolveLicensePublicKey(explicit string) string {
	if strings.TrimSpace(explicit) != "" {
		return strings.TrimSpace(explicit)
	}
	if env := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_LICENSE_PUBLIC_KEY")); env != "" {
		return env
	}
	return DefaultVendoredLicensePublicKey
}

func decodeEd25519PublicKey(b64 string) (ed25519.PublicKey, error) {
	rawKey := strings.TrimSpace(b64)
	if rawKey == "" {
		rawKey = ResolveLicensePublicKey("")
	}
	var pub []byte
	var err error
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.RawURLEncoding, base64.URLEncoding} {
		pub, err = enc.DecodeString(rawKey)
		if err == nil && len(pub) == ed25519.PublicKeySize {
			return ed25519.PublicKey(pub), nil
		}
	}
	return nil, ErrInvalidLicenseSignature
}

func ComputeMachineFingerprint() string {
	if override := strings.TrimSpace(os.Getenv("GRAPHINSIGHT_MACHINE_FINGERPRINT_OVERRIDE")); override != "" {
		return override
	}
	host, err := os.Hostname()
	if err != nil || strings.TrimSpace(host) == "" {
		host = "unknown-host"
	}
	raw := fmt.Sprintf("%s:%s:%s", strings.TrimSpace(host), runtime.GOOS, runtime.GOARCH)
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func MaskLicenseToken(token string) string {
	clean := strings.TrimSpace(token)
	if len(clean) <= 16 {
		if clean == "" {
			return ""
		}
		return "GI1.***"
	}
	return clean[:10] + "..." + clean[len(clean)-6:]
}

func DefaultCommunityFeatures() map[string]bool {
	return map[string]bool{
		"wiki_mode":      true,
		"mcp_server":     false,
		"shared_spaces":  false,
		"graph_3d":       true,
		"parser_cloud":   false,
		"im_webhooks":    false,
		"ai_automations": false,
		"white_label":    false,
	}
}

func DefaultCommunityQuotas() LicenseQuotas {
	return LicenseQuotas{
		MaxUsers:     5,
		MaxKBs:       3,
		MaxDocuments: 500,
		MaxStorageGB: 5,
	}
}

func VerifyLicenseTokenOffline(token string, publicKeyB64 string, currentFingerprint string, now time.Time) (LicensePayload, EffectiveLicenseStatus, error) {
	cleanToken := strings.TrimSpace(token)
	if !strings.HasPrefix(cleanToken, LicenseTokenPrefix) {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	parts := strings.Split(cleanToken, ".")
	if len(parts) != 3 || parts[0] != "GI1" || parts[1] == "" || parts[2] == "" {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sigBytes) != ed25519.SignatureSize {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseSignature
	}

	pubKey, err := decodeEd25519PublicKey(publicKeyB64)
	if err != nil {
		return LicensePayload{}, EffectiveLicenseStatus{}, err
	}
	if !ed25519.Verify(pubKey, payloadBytes, sigBytes) {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseSignature
	}

	var payload LicensePayload
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	payload.LicenseID = strings.TrimSpace(payload.LicenseID)
	payload.CustomerName = strings.TrimSpace(payload.CustomerName)
	payload.Edition = strings.ToLower(strings.TrimSpace(payload.Edition))
	payload.MachineFingerprint = strings.TrimSpace(payload.MachineFingerprint)
	if payload.LicenseID == "" || payload.CustomerName == "" {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	if _, ok := allowedLicenseEditions[payload.Edition]; !ok {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	if payload.GraceDays < 0 || payload.GraceDays > 90 {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	issuedAt, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.IssuedAt))
	if err != nil {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}
	expiresAt, err := time.Parse(time.RFC3339, strings.TrimSpace(payload.ExpiresAt))
	if err != nil || expiresAt.Before(issuedAt) {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrInvalidLicenseToken
	}

	fp := strings.TrimSpace(currentFingerprint)
	if fp == "" {
		fp = ComputeMachineFingerprint()
	}
	if payload.MachineFingerprint != "" && payload.MachineFingerprint != fp {
		return LicensePayload{}, EffectiveLicenseStatus{}, ErrLicenseFingerprintMismatch
	}

	if payload.Features == nil {
		payload.Features = map[string]bool{}
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	graceDeadline := expiresAt.Add(time.Duration(payload.GraceDays) * 24 * time.Hour)
	status := "active"
	readonlyGrace := false
	daysRemaining := 0

	if !now.After(expiresAt) {
		status = "active"
		readonlyGrace = false
		daysRemaining = int(math.Ceil(expiresAt.Sub(now).Hours() / 24.0))
		if daysRemaining < 0 {
			daysRemaining = 0
		}
	} else if !now.After(graceDeadline) {
		status = "grace_readonly"
		readonlyGrace = true
		daysRemaining = 0
	} else {
		status = "expired"
		readonlyGrace = true
		daysRemaining = 0
	}

	eff := EffectiveLicenseStatus{
		LicenseID:          payload.LicenseID,
		CustomerName:       payload.CustomerName,
		Edition:            payload.Edition,
		Status:             status,
		ReadonlyGrace:      readonlyGrace,
		DaysRemaining:      daysRemaining,
		GraceDays:          payload.GraceDays,
		IssuedAt:           issuedAt.UTC().Format(time.RFC3339),
		ExpiresAt:          expiresAt.UTC().Format(time.RFC3339),
		MachineFingerprint: fp,
		BoundFingerprint:   payload.MachineFingerprint,
		MaskedToken:        MaskLicenseToken(cleanToken),
		Quotas:             payload.Quotas,
		Features:           payload.Features,
	}
	return payload, eff, nil
}

func (c *Client) GetActiveLicenseState(ctx context.Context) (LicenseStateRecord, bool, error) {
	if c == nil || c.db == nil {
		return LicenseStateRecord{}, false, errors.New("admin store is not initialized")
	}
	var (
		rec         LicenseStateRecord
		issuedAt    time.Time
		expiresAt   time.Time
		quotasJSON  string
		featuresJSON string
		activatedBy sql.NullInt64
		activatedAt time.Time
		updatedAt   time.Time
	)
	err := c.db.QueryRowContext(
		ctx,
		`SELECT id, state_key, license_token, license_id, customer_name, edition,
		        issued_at, expires_at, grace_days, machine_fingerprint, quotas_json,
		        features_json, activated_by, activated_at, updated_at
		 FROM system_license_state WHERE state_key = 'active' LIMIT 1`,
	).Scan(
		&rec.ID, &rec.StateKey, &rec.LicenseToken, &rec.LicenseID, &rec.CustomerName,
		&rec.Edition, &issuedAt, &expiresAt, &rec.GraceDays, &rec.MachineFingerprint,
		&quotasJSON, &featuresJSON, &activatedBy, &activatedAt, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return LicenseStateRecord{}, false, nil
	}
	if err != nil {
		return LicenseStateRecord{}, false, err
	}
	rec.MaskedToken = MaskLicenseToken(rec.LicenseToken)
	rec.IssuedAt = issuedAt.UTC().Format(time.RFC3339)
	rec.ExpiresAt = expiresAt.UTC().Format(time.RFC3339)
	_ = json.Unmarshal([]byte(quotasJSON), &rec.Quotas)
	if err := json.Unmarshal([]byte(featuresJSON), &rec.Features); err != nil || rec.Features == nil {
		rec.Features = map[string]bool{}
	}
	if activatedBy.Valid {
		v := int(activatedBy.Int64)
		rec.ActivatedBy = &v
	}
	rec.ActivatedAt = activatedAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, true, nil
}

func (c *Client) EvaluateEffectiveLicense(ctx context.Context, publicKeyB64 string, currentFingerprint string, now time.Time) (EffectiveLicenseStatus, error) {
	fp := strings.TrimSpace(currentFingerprint)
	if fp == "" {
		fp = ComputeMachineFingerprint()
	}
	state, found, err := c.GetActiveLicenseState(ctx)
	if err != nil {
		return EffectiveLicenseStatus{}, err
	}
	if !found {
		return EffectiveLicenseStatus{
			Edition:            "community",
			Status:             "unlicensed",
			ReadonlyGrace:      false,
			DaysRemaining:      0,
			GraceDays:          0,
			MachineFingerprint: fp,
			Quotas:             DefaultCommunityQuotas(),
			Features:           DefaultCommunityFeatures(),
		}, nil
	}

	_, eff, vErr := VerifyLicenseTokenOffline(state.LicenseToken, publicKeyB64, fp, now)
	if vErr != nil {
		return EffectiveLicenseStatus{
			LicenseID:          state.LicenseID,
			CustomerName:       state.CustomerName,
			Edition:            state.Edition,
			Status:             "expired",
			ReadonlyGrace:      true,
			DaysRemaining:      0,
			GraceDays:          state.GraceDays,
			IssuedAt:           state.IssuedAt,
			ExpiresAt:          state.ExpiresAt,
			MachineFingerprint: fp,
			BoundFingerprint:   state.MachineFingerprint,
			MaskedToken:        state.MaskedToken,
			Quotas:             state.Quotas,
			Features:           DefaultCommunityFeatures(),
			VerificationError:  vErr.Error(),
		}, nil
	}
	return eff, nil
}

// ActivateVerifiedLicense verifies the Ed25519 token and machine fingerprint BEFORE writing DB.
// Intentionally does NOT call checkOpsWriteAllowed so license renewal never deadlocks (ADV-24A-03).
func (c *Client) ActivateVerifiedLicense(ctx context.Context, token string, publicKeyB64 string, currentFingerprint string, actorID *int) (EffectiveLicenseStatus, error) {
	if c == nil || c.db == nil {
		return EffectiveLicenseStatus{}, errors.New("admin store is not initialized")
	}
	now := time.Now().UTC()
	payload, eff, err := VerifyLicenseTokenOffline(token, publicKeyB64, currentFingerprint, now)
	if err != nil {
		return EffectiveLicenseStatus{}, err
	}

	issuedAt, _ := time.Parse(time.RFC3339, eff.IssuedAt)
	expiresAt, _ := time.Parse(time.RFC3339, eff.ExpiresAt)
	quotasBytes, _ := json.Marshal(payload.Quotas)
	featuresBytes, _ := json.Marshal(payload.Features)
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}

	_, dbErr := c.db.ExecContext(
		ctx,
		`INSERT INTO system_license_state (
			state_key, license_token, license_id, customer_name, edition,
			issued_at, expires_at, grace_days, machine_fingerprint,
			quotas_json, features_json, activated_by, activated_at, updated_at
		) VALUES ('active', $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		ON CONFLICT (state_key) DO UPDATE SET
			license_token = EXCLUDED.license_token,
			license_id = EXCLUDED.license_id,
			customer_name = EXCLUDED.customer_name,
			edition = EXCLUDED.edition,
			issued_at = EXCLUDED.issued_at,
			expires_at = EXCLUDED.expires_at,
			grace_days = EXCLUDED.grace_days,
			machine_fingerprint = EXCLUDED.machine_fingerprint,
			quotas_json = EXCLUDED.quotas_json,
			features_json = EXCLUDED.features_json,
			activated_by = EXCLUDED.activated_by,
			activated_at = EXCLUDED.activated_at,
			updated_at = EXCLUDED.updated_at`,
		strings.TrimSpace(token), payload.LicenseID, payload.CustomerName, payload.Edition,
		issuedAt.UTC(), expiresAt.UTC(), payload.GraceDays, payload.MachineFingerprint,
		string(quotasBytes), string(featuresBytes), actorArg, now,
	)
	if dbErr != nil {
		return EffectiveLicenseStatus{}, fmt.Errorf("upsert system_license_state: %w", dbErr)
	}
	return eff, nil
}

func (c *Client) ResetLicenseState(ctx context.Context) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	_, err := c.db.ExecContext(ctx, `DELETE FROM system_license_state WHERE state_key = 'active'`)
	return err
}

func (c *Client) GetLicenseUsageCounters(ctx context.Context) (LicenseUsageCounters, error) {
	if c == nil || c.db == nil {
		return LicenseUsageCounters{}, errors.New("admin store is not initialized")
	}
	var out LicenseUsageCounters
	_ = c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_users`).Scan(&out.Users)
	_ = c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM knowledge_bases WHERE deleted_at IS NULL`).Scan(&out.KnowledgeBases)
	_ = c.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM knowledge_base_documents WHERE deleted_at IS NULL`).Scan(&out.Documents)
	return out, nil
}

func CheckFeatureEnabled(effective EffectiveLicenseStatus, featureKey string) (bool, string) {
	key := strings.TrimSpace(featureKey)
	if effective.ReadonlyGrace {
		return false, fmt.Sprintf("license status is %s (read-only grace mode)", effective.Status)
	}
	if enabled, ok := effective.Features[key]; ok {
		if !enabled {
			return false, fmt.Sprintf("feature %s is disabled on %s edition", key, effective.Edition)
		}
		return true, ""
	}
	if effective.Status == "unlicensed" {
		if defVal, ok := DefaultCommunityFeatures()[key]; ok && defVal {
			return true, ""
		}
	}
	return false, fmt.Sprintf("feature %s is not entitled on %s edition", key, effective.Edition)
}

func CheckQuotaAllowed(effective EffectiveLicenseStatus, resource string, currentCount int) (bool, string) {
	if effective.ReadonlyGrace {
		return false, fmt.Sprintf("write quota blocked in %s mode", effective.Status)
	}
	var limit int
	switch strings.ToLower(strings.TrimSpace(resource)) {
	case "users":
		limit = effective.Quotas.MaxUsers
	case "kbs", "knowledge_bases":
		limit = effective.Quotas.MaxKBs
	case "documents":
		limit = effective.Quotas.MaxDocuments
	case "storage_gb":
		limit = effective.Quotas.MaxStorageGB
	default:
		return true, ""
	}
	if limit <= 0 {
		return true, ""
	}
	if currentCount >= limit {
		return false, fmt.Sprintf("%s quota reached (%d / %d)", resource, currentCount, limit)
	}
	return true, ""
}
