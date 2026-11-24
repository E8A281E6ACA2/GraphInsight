package adminstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrIMChannelNotFound   = errors.New("im webhook channel not found")
	ErrIMChannelConflict   = errors.New("im webhook channel already exists")
	ErrIMChannelDisabled   = errors.New("im webhook channel is disabled")
	ErrUnsupportedProvider = errors.New("unsupported im webhook provider")
)

type IMChannelValidationError struct {
	Code    string
	Message string
}

func (e *IMChannelValidationError) Error() string {
	return e.Message
}

var allowedIMProviders = map[string]struct{}{
	"wecom":    {},
	"feishu":   {},
	"dingtalk": {},
	"slack":    {},
}

func NormalizeIMProvider(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := allowedIMProviders[p]; !ok {
		return "", &IMChannelValidationError{
			Code:    "INVALID_IM_PROVIDER",
			Message: "provider must be one of wecom, feishu, dingtalk, slack",
		}
	}
	return p, nil
}

type IMWebhookChannelRecord struct {
	ID                  int64    `json:"id"`
	ChannelUID          string   `json:"channel_uid"`
	Provider            string   `json:"provider"`
	Name                string   `json:"name"`
	Description         string   `json:"description"`
	SigningSecretMasked string   `json:"signing_secret_masked"`
	KBIDs               []string `json:"kb_ids"`
	AgentUID            *string  `json:"agent_uid,omitempty"`
	OwnerUserID         int      `json:"owner_user_id"`
	OwnerSubject        string   `json:"owner_subject"`
	AuthVersion         int64    `json:"auth_version"`
	IsEnabled           bool     `json:"is_enabled"`
	DeletedAt           *string  `json:"deleted_at,omitempty"`
	LastEventAt         *string  `json:"last_event_at,omitempty"`
	TotalEvents         int64    `json:"total_events"`
	CreatedBy           *int     `json:"created_by,omitempty"`
	UpdatedBy           *int     `json:"updated_by,omitempty"`
	CreatedAt           string   `json:"created_at"`
	UpdatedAt           string   `json:"updated_at"`
}

type CreateIMWebhookChannelInput struct {
	ChannelUID    string
	Provider      string
	Name          string
	Description   string
	SigningSecret string
	KBIDs         []string
	AgentUID      *string
	OwnerUserID   int
	OwnerSubject  string
	AuthVersion   int64
	IsEnabled     *bool
	CreatedBy     *int
}

type UpdateIMWebhookChannelInput struct {
	Name          *string
	Description   *string
	KBIDs         []string
	HasKBIDs      bool
	AgentUID      *string
	ClearAgentUID bool
	IsEnabled     *bool
	UpdatedBy     *int
}

const imChannelSelectColumns = `
	id, channel_uid, provider, name, description, signing_secret_encrypted,
	signing_secret_masked, kb_ids_json, agent_uid, owner_user_id, owner_subject,
	auth_version, is_enabled, deleted_at, last_event_at, total_events,
	created_by, updated_by, created_at, updated_at
`

func generateWebhookSigningSecret() (string, error) {
	var raw [24]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("generate webhook signing secret: %w", err)
	}
	return "gi_whsec_" + hex.EncodeToString(raw[:]), nil
}

func scanIMChannelRow(scanner interface{ Scan(dest ...interface{}) error }) (IMWebhookChannelRecord, string, error) {
	var (
		rec         IMWebhookChannelRecord
		encSecret   string
		kbIDsJSON   string
		agentUID    sql.NullString
		deletedAt   sql.NullTime
		lastEventAt sql.NullTime
		createdBy   sql.NullInt64
		updatedBy   sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&rec.ID,
		&rec.ChannelUID,
		&rec.Provider,
		&rec.Name,
		&rec.Description,
		&encSecret,
		&rec.SigningSecretMasked,
		&kbIDsJSON,
		&agentUID,
		&rec.OwnerUserID,
		&rec.OwnerSubject,
		&rec.AuthVersion,
		&rec.IsEnabled,
		&deletedAt,
		&lastEventAt,
		&rec.TotalEvents,
		&createdBy,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return IMWebhookChannelRecord{}, "", err
	}
	rec.KBIDs = decodeJSONList(kbIDsJSON)
	if agentUID.Valid {
		v := agentUID.String
		rec.AgentUID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time.UTC().Format(time.RFC3339)
		rec.DeletedAt = &v
	}
	if lastEventAt.Valid {
		v := lastEventAt.Time.UTC().Format(time.RFC3339)
		rec.LastEventAt = &v
	}
	if createdBy.Valid {
		v := int(createdBy.Int64)
		rec.CreatedBy = &v
	}
	if updatedBy.Valid {
		v := int(updatedBy.Int64)
		rec.UpdatedBy = &v
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, encSecret, nil
}

func (c *Client) CreateIMWebhookChannel(
	ctx context.Context,
	input CreateIMWebhookChannelInput,
	adminSecretKey string,
) (IMWebhookChannelRecord, string, error) {
	if c == nil || c.db == nil {
		return IMWebhookChannelRecord{}, "", errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return IMWebhookChannelRecord{}, "", err
	}
	provider, err := NormalizeIMProvider(input.Provider)
	if err != nil {
		return IMWebhookChannelRecord{}, "", err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 128 {
		return IMWebhookChannelRecord{}, "", &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "name must be 1..128 characters"}
	}
	if input.OwnerUserID < 1 {
		return IMWebhookChannelRecord{}, "", &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "owner_user_id must be positive"}
	}
	channelUID := strings.ToLower(strings.TrimSpace(input.ChannelUID))
	if channelUID == "" {
		channelUID = generateScopedUID("imc")
	} else if !reScopedUIDCanonical.MatchString(channelUID) {
		return IMWebhookChannelRecord{}, "", &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "invalid channel_uid"}
	}
	kbIDs := normalizeDistinctStrings(input.KBIDs)
	if len(kbIDs) == 0 {
		return IMWebhookChannelRecord{}, "", &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "at least one kb_id is required"}
	}
	kbBytes, err := json.Marshal(kbIDs)
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("marshal kb_ids: %w", err)
	}

	rawSecret := strings.TrimSpace(input.SigningSecret)
	if rawSecret == "" {
		rawSecret, err = generateWebhookSigningSecret()
		if err != nil {
			return IMWebhookChannelRecord{}, "", err
		}
	}
	encSecret, err := EncryptModelAPIKey(adminSecretKey, rawSecret)
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("encrypt signing secret: %w", err)
	}
	maskedSecret := MaskModelAPIKey(rawSecret)

	isEnabled := true
	if input.IsEnabled != nil {
		isEnabled = *input.IsEnabled
	}
	authVer := input.AuthVersion
	if authVer < 1 {
		authVer = 1
	}
	var agentArg interface{}
	if input.AgentUID != nil && strings.TrimSpace(*input.AgentUID) != "" {
		agentArg = strings.TrimSpace(*input.AgentUID)
	}
	var createdByArg interface{}
	if input.CreatedBy != nil {
		createdByArg = *input.CreatedBy
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO im_webhook_channels (
			channel_uid, provider, name, description, signing_secret_encrypted,
			signing_secret_masked, kb_ids_json, agent_uid, owner_user_id, owner_subject,
			auth_version, is_enabled, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
		RETURNING `+imChannelSelectColumns,
		channelUID, provider, name, strings.TrimSpace(input.Description), encSecret,
		maskedSecret, string(kbBytes), agentArg, input.OwnerUserID, strings.TrimSpace(input.OwnerSubject),
		authVer, isEnabled, createdByArg,
	)
	rec, _, err := scanIMChannelRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return IMWebhookChannelRecord{}, "", ErrIMChannelConflict
		}
		return IMWebhookChannelRecord{}, "", fmt.Errorf("insert im_webhook_channels: %w", err)
	}
	return rec, rawSecret, nil
}

func (c *Client) ListIMWebhookChannels(ctx context.Context) ([]IMWebhookChannelRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT `+imChannelSelectColumns+` FROM im_webhook_channels WHERE deleted_at IS NULL ORDER BY id DESC`,
	)
	if err != nil {
		return nil, fmt.Errorf("query im_webhook_channels: %w", err)
	}
	defer rows.Close()
	items := make([]IMWebhookChannelRecord, 0)
	for rows.Next() {
		rec, _, err := scanIMChannelRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan im_webhook_channels: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate im_webhook_channels: %w", err)
	}
	return items, nil
}

func (c *Client) GetIMWebhookChannel(ctx context.Context, channelUID string) (IMWebhookChannelRecord, error) {
	if c == nil || c.db == nil {
		return IMWebhookChannelRecord{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return IMWebhookChannelRecord{}, ErrIMChannelNotFound
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+imChannelSelectColumns+` FROM im_webhook_channels WHERE channel_uid = $1 AND deleted_at IS NULL`,
		uid,
	)
	rec, _, err := scanIMChannelRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return IMWebhookChannelRecord{}, ErrIMChannelNotFound
	}
	if err != nil {
		return IMWebhookChannelRecord{}, fmt.Errorf("get im_webhook_channel: %w", err)
	}
	return rec, nil
}

func (c *Client) GetActiveIMWebhookChannelWithSecret(
	ctx context.Context,
	provider string,
	channelUID string,
	adminSecretKey string,
) (IMWebhookChannelRecord, string, error) {
	if c == nil || c.db == nil {
		return IMWebhookChannelRecord{}, "", errors.New("admin store is not initialized")
	}
	normProv, err := NormalizeIMProvider(provider)
	if err != nil {
		return IMWebhookChannelRecord{}, "", ErrUnsupportedProvider
	}
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return IMWebhookChannelRecord{}, "", ErrIMChannelNotFound
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+imChannelSelectColumns+`
		 FROM im_webhook_channels
		 WHERE provider = $1 AND channel_uid = $2 AND deleted_at IS NULL`,
		normProv, uid,
	)
	rec, encSecret, err := scanIMChannelRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return IMWebhookChannelRecord{}, "", ErrIMChannelNotFound
	}
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("get active im_webhook_channel: %w", err)
	}
	if !rec.IsEnabled {
		return IMWebhookChannelRecord{}, "", ErrIMChannelDisabled
	}
	secret, err := DecryptModelAPIKey(adminSecretKey, encSecret)
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("decrypt signing secret: %w", err)
	}
	return rec, secret, nil
}

func (c *Client) UpdateIMWebhookChannel(
	ctx context.Context,
	channelUID string,
	input UpdateIMWebhookChannelInput,
) (IMWebhookChannelRecord, error) {
	if c == nil || c.db == nil {
		return IMWebhookChannelRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return IMWebhookChannelRecord{}, err
	}
	existing, err := c.GetIMWebhookChannel(ctx, channelUID)
	if err != nil {
		return IMWebhookChannelRecord{}, err
	}
	name := existing.Name
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 128 {
			return IMWebhookChannelRecord{}, &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "name must be 1..128 characters"}
		}
	}
	desc := existing.Description
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}
	kbIDs := existing.KBIDs
	if input.HasKBIDs {
		kbIDs = normalizeDistinctStrings(input.KBIDs)
		if len(kbIDs) == 0 {
			return IMWebhookChannelRecord{}, &IMChannelValidationError{Code: "INVALID_IM_CHANNEL", Message: "at least one kb_id is required"}
		}
	}
	kbBytes, err := json.Marshal(kbIDs)
	if err != nil {
		return IMWebhookChannelRecord{}, fmt.Errorf("marshal kb_ids: %w", err)
	}
	var agentArg interface{}
	if existing.AgentUID != nil && strings.TrimSpace(*existing.AgentUID) != "" {
		agentArg = *existing.AgentUID
	}
	if input.ClearAgentUID {
		agentArg = nil
	} else if input.AgentUID != nil {
		if strings.TrimSpace(*input.AgentUID) == "" {
			agentArg = nil
		} else {
			agentArg = strings.TrimSpace(*input.AgentUID)
		}
	}
	isEnabled := existing.IsEnabled
	if input.IsEnabled != nil {
		isEnabled = *input.IsEnabled
	}
	var updatedByArg interface{}
	if input.UpdatedBy != nil {
		updatedByArg = *input.UpdatedBy
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE im_webhook_channels
		 SET name = $1,
		     description = $2,
		     kb_ids_json = $3,
		     agent_uid = $4,
		     is_enabled = $5,
		     updated_by = $6,
		     updated_at = $7
		 WHERE channel_uid = $8 AND deleted_at IS NULL
		 RETURNING `+imChannelSelectColumns,
		name, desc, string(kbBytes), agentArg, isEnabled, updatedByArg, now, existing.ChannelUID,
	)
	rec, _, err := scanIMChannelRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return IMWebhookChannelRecord{}, ErrIMChannelNotFound
	}
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return IMWebhookChannelRecord{}, ErrIMChannelConflict
		}
		return IMWebhookChannelRecord{}, fmt.Errorf("update im_webhook_channels: %w", err)
	}
	return rec, nil
}

func (c *Client) RotateIMWebhookChannelSecret(
	ctx context.Context,
	channelUID string,
	newSecretOpt string,
	adminSecretKey string,
	actorID *int,
) (IMWebhookChannelRecord, string, error) {
	if c == nil || c.db == nil {
		return IMWebhookChannelRecord{}, "", errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return IMWebhookChannelRecord{}, "", err
	}
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return IMWebhookChannelRecord{}, "", ErrIMChannelNotFound
	}
	rawSecret := strings.TrimSpace(newSecretOpt)
	var err error
	if rawSecret == "" {
		rawSecret, err = generateWebhookSigningSecret()
		if err != nil {
			return IMWebhookChannelRecord{}, "", err
		}
	}
	encSecret, err := EncryptModelAPIKey(adminSecretKey, rawSecret)
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("encrypt rotated secret: %w", err)
	}
	maskedSecret := MaskModelAPIKey(rawSecret)
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE im_webhook_channels
		 SET signing_secret_encrypted = $1,
		     signing_secret_masked = $2,
		     updated_by = COALESCE($3, updated_by),
		     updated_at = $4
		 WHERE channel_uid = $5 AND deleted_at IS NULL
		 RETURNING `+imChannelSelectColumns,
		encSecret, maskedSecret, actorArg, now, uid,
	)
	rec, _, err := scanIMChannelRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return IMWebhookChannelRecord{}, "", ErrIMChannelNotFound
	}
	if err != nil {
		return IMWebhookChannelRecord{}, "", fmt.Errorf("rotate im channel secret: %w", err)
	}
	return rec, rawSecret, nil
}

func (c *Client) SoftDeleteIMWebhookChannel(ctx context.Context, channelUID string, actorID *int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return ErrIMChannelNotFound
	}
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE im_webhook_channels
		 SET deleted_at = $1,
		     is_enabled = FALSE,
		     updated_by = COALESCE($2, updated_by),
		     updated_at = $1
		 WHERE channel_uid = $3 AND deleted_at IS NULL`,
		now, actorArg, uid,
	)
	if err != nil {
		return fmt.Errorf("soft delete im_webhook_channels: %w", err)
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrIMChannelNotFound
	}
	return nil
}

// RecordWebhookNonceOnce atomically records a nonce hash if unseen, returning (false, nil) on replay.
func (c *Client) RecordWebhookNonceOnce(
	ctx context.Context,
	provider string,
	channelUID string,
	nonceHash string,
	expiresAt time.Time,
) (bool, error) {
	if c == nil || c.db == nil {
		return false, errors.New("admin store is not initialized")
	}
	normProv := strings.ToLower(strings.TrimSpace(provider))
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	hash := strings.ToLower(strings.TrimSpace(nonceHash))
	if normProv == "" || uid == "" || hash == "" {
		return false, errors.New("provider, channelUID, and nonceHash are required")
	}
	now := time.Now().UTC()
	_, _ = c.db.ExecContext(ctx, `DELETE FROM webhook_nonces WHERE expires_at <= $1`, now)

	res, err := c.db.ExecContext(
		ctx,
		`INSERT INTO webhook_nonces (provider, channel_uid, nonce_hash, expires_at)
		 VALUES ($1, $2, $3, $4)
		 ON CONFLICT (provider, channel_uid, nonce_hash) DO NOTHING`,
		normProv, uid, hash, expiresAt.UTC(),
	)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return false, nil
		}
		return false, fmt.Errorf("insert webhook_nonces: %w", err)
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("webhook_nonces rows affected: %w", err)
	}
	return affected > 0, nil
}

func (c *Client) RecordIMChannelEventStats(ctx context.Context, channelUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(channelUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return nil
	}
	now := time.Now().UTC()
	_, err := c.db.ExecContext(
		ctx,
		`UPDATE im_webhook_channels
		 SET last_event_at = $1,
		     total_events = total_events + 1,
		     updated_at = $1
		 WHERE channel_uid = $2 AND deleted_at IS NULL`,
		now, uid,
	)
	return err
}
