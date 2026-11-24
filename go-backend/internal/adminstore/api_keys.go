package adminstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"graphinsight/go-backend/internal/authz"
)

var (
	ErrInvalidAPIKey       = errors.New("invalid api key")
	ErrAPIKeyRevoked       = errors.New("api key revoked")
	ErrAPIKeyExpired       = errors.New("api key expired")
	ErrAPIKeyNotFound      = errors.New("api key not found")
	ErrAPIKeyConflict      = errors.New("api key conflict")
	ErrEmbedWidgetNotFound = errors.New("embed widget not found")
	ErrEmbedWidgetConflict = errors.New("embed widget conflict")
)

type APIKeyValidationError struct {
	Code    string
	Message string
}

func (e *APIKeyValidationError) Error() string {
	return e.Message
}

var (
	reScopedUIDCanonical = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)
	reWidgetHexColor     = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	allowedAPIKeyPerms   = map[string]struct{}{
		"qa:ask":        {},
		"graph:read":    {},
		"kb:read":       {},
		"doc:read":      {},
		"nl2cypher:use": {},
		"monitor:read":  {},
	}
	allowedEmbedThemes = map[string]struct{}{
		"light": {},
		"dark":  {},
		"auto":  {},
	}
)

type ScopedAPIKeyRecord struct {
	ID            int64    `json:"id"`
	KeyUID        string   `json:"key_uid"`
	Name          string   `json:"name"`
	Description   string   `json:"description"`
	KeyPrefix     string   `json:"key_prefix"`
	OwnerUserID   int      `json:"owner_user_id"`
	OwnerSubject  string   `json:"owner_subject"`
	AuthVersion   int64    `json:"auth_version"`
	KBIDs         []string `json:"kb_ids"`
	AgentUID      *string  `json:"agent_uid,omitempty"`
	Permissions   []string `json:"permissions"`
	RateLimitRPM  int      `json:"rate_limit_rpm"`
	ExpiresAt     *string  `json:"expires_at,omitempty"`
	RevokedAt     *string  `json:"revoked_at,omitempty"`
	RevokedBy     *int     `json:"revoked_by,omitempty"`
	LastUsedAt    *string  `json:"last_used_at,omitempty"`
	TotalRequests int64    `json:"total_requests"`
	CreatedBy     *int     `json:"created_by,omitempty"`
	CreatedAt     string   `json:"created_at"`
	UpdatedAt     string   `json:"updated_at"`
}

type CreateScopedAPIKeyInput struct {
	KeyUID       string
	Name         string
	Description  string
	OwnerUserID  int
	OwnerSubject string
	AuthVersion  int64
	KBIDs        []string
	AgentUID     *string
	Permissions  []string
	RateLimitRPM int
	ExpiresAt    *time.Time
	CreatedBy    *int
}

type AuthenticatedAPIKey struct {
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

type EmbedWidgetConfigRecord struct {
	ID             int64    `json:"id"`
	WidgetUID      string   `json:"widget_uid"`
	Name           string   `json:"name"`
	Slug           string   `json:"slug"`
	APIKeyUID      string   `json:"api_key_uid"`
	KBID           string   `json:"kb_id"`
	AgentUID       *string  `json:"agent_uid,omitempty"`
	Title          string   `json:"title"`
	WelcomeMessage string   `json:"welcome_message"`
	ThemeMode      string   `json:"theme_mode"`
	PrimaryColor   string   `json:"primary_color"`
	AllowedOrigins []string `json:"allowed_origins"`
	IsEnabled      bool     `json:"is_enabled"`
	DeletedAt      *string  `json:"deleted_at,omitempty"`
	CreatedBy      *int     `json:"created_by,omitempty"`
	UpdatedBy      *int     `json:"updated_by,omitempty"`
	CreatedAt      string   `json:"created_at"`
	UpdatedAt      string   `json:"updated_at"`
}

type EmbedWidgetCreateInput struct {
	WidgetUID      string
	Name           string
	Slug           string
	APIKeyUID      string
	KBID           string
	AgentUID       *string
	Title          string
	WelcomeMessage string
	ThemeMode      string
	PrimaryColor   string
	AllowedOrigins []string
	IsEnabled      *bool
	CreatedBy      *int
}

type EmbedWidgetUpdateInput struct {
	Name              *string
	Slug              *string
	APIKeyUID         *string
	KBID              *string
	AgentUID          *string
	ClearAgentUID     bool
	Title             *string
	WelcomeMessage    *string
	ThemeMode         *string
	PrimaryColor      *string
	AllowedOrigins    []string
	HasAllowedOrigins bool
	IsEnabled         *bool
	UpdatedBy         *int
}

const apiKeySelectColumns = `
	id, key_uid, name, description, key_prefix, owner_user_id, owner_subject,
	auth_version, kb_ids_json, agent_uid, permissions_json, rate_limit_rpm,
	expires_at, revoked_at, revoked_by, last_used_at, total_requests,
	created_by, created_at, updated_at
`

const embedWidgetSelectColumns = `
	id, widget_uid, name, slug, api_key_uid, kb_id, agent_uid, title,
	welcome_message, theme_mode, primary_color, allowed_origins_json, is_enabled,
	deleted_at, created_by, updated_by, created_at, updated_at
`

// GenerateScopedAPIKeySecret returns a 40-character plaintext token ("gi_live_" + 32 hex chars),
// its 16-character prefix, and its lowercase SHA-256 hex digest.
func GenerateScopedAPIKeySecret() (string, string, string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", "", "", fmt.Errorf("generate api key secret: %w", err)
	}
	plaintext := "gi_live_" + hex.EncodeToString(raw[:])
	prefix := plaintext[:16]
	hash := HashAPIKeyToken(plaintext)
	return plaintext, prefix, hash, nil
}

func HashAPIKeyToken(plaintext string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(plaintext)))
	return hex.EncodeToString(sum[:])
}

func normalizeDistinctStrings(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, raw := range values {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return out
}

func validateAPIKeyPermissions(perms []string) ([]string, error) {
	if len(perms) == 0 {
		return []string{"qa:ask", "graph:read"}, nil
	}
	clean := normalizeDistinctStrings(perms)
	if len(clean) == 0 {
		return nil, &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "permissions must not be empty"}
	}
	for _, p := range clean {
		if _, ok := allowedAPIKeyPerms[p]; !ok {
			return nil, &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: fmt.Sprintf("unsupported api key permission: %s", p)}
		}
	}
	return clean, nil
}

func generateScopedUID(prefix string) string {
	return prefix + "-" + randomAuditHex16()
}

func decodeJSONList(raw string) []string {
	var list []string
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil || list == nil {
		return []string{}
	}
	return list
}

func scanScopedAPIKeyRow(scanner interface{ Scan(dest ...interface{}) error }) (ScopedAPIKeyRecord, error) {
	var (
		rec             ScopedAPIKeyRecord
		kbIDsJSON       string
		agentUID        sql.NullString
		permissionsJSON string
		expiresAt       sql.NullTime
		revokedAt       sql.NullTime
		revokedBy       sql.NullInt64
		lastUsedAt      sql.NullTime
		createdBy       sql.NullInt64
		createdAt       time.Time
		updatedAt       time.Time
	)
	err := scanner.Scan(
		&rec.ID,
		&rec.KeyUID,
		&rec.Name,
		&rec.Description,
		&rec.KeyPrefix,
		&rec.OwnerUserID,
		&rec.OwnerSubject,
		&rec.AuthVersion,
		&kbIDsJSON,
		&agentUID,
		&permissionsJSON,
		&rec.RateLimitRPM,
		&expiresAt,
		&revokedAt,
		&revokedBy,
		&lastUsedAt,
		&rec.TotalRequests,
		&createdBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return ScopedAPIKeyRecord{}, err
	}
	rec.KBIDs = decodeJSONList(kbIDsJSON)
	rec.Permissions = decodeJSONList(permissionsJSON)
	if agentUID.Valid {
		v := agentUID.String
		rec.AgentUID = &v
	}
	if expiresAt.Valid {
		v := expiresAt.Time.UTC().Format(time.RFC3339)
		rec.ExpiresAt = &v
	}
	if revokedAt.Valid {
		v := revokedAt.Time.UTC().Format(time.RFC3339)
		rec.RevokedAt = &v
	}
	if revokedBy.Valid {
		v := int(revokedBy.Int64)
		rec.RevokedBy = &v
	}
	if lastUsedAt.Valid {
		v := lastUsedAt.Time.UTC().Format(time.RFC3339)
		rec.LastUsedAt = &v
	}
	if createdBy.Valid {
		v := int(createdBy.Int64)
		rec.CreatedBy = &v
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanEmbedWidgetRow(scanner interface{ Scan(dest ...interface{}) error }) (EmbedWidgetConfigRecord, error) {
	var (
		rec         EmbedWidgetConfigRecord
		agentUID    sql.NullString
		originsJSON string
		deletedAt   sql.NullTime
		createdBy   sql.NullInt64
		updatedBy   sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&rec.ID,
		&rec.WidgetUID,
		&rec.Name,
		&rec.Slug,
		&rec.APIKeyUID,
		&rec.KBID,
		&agentUID,
		&rec.Title,
		&rec.WelcomeMessage,
		&rec.ThemeMode,
		&rec.PrimaryColor,
		&originsJSON,
		&rec.IsEnabled,
		&deletedAt,
		&createdBy,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	rec.AllowedOrigins = decodeJSONList(originsJSON)
	if agentUID.Valid {
		v := agentUID.String
		rec.AgentUID = &v
	}
	if deletedAt.Valid {
		v := deletedAt.Time.UTC().Format(time.RFC3339)
		rec.DeletedAt = &v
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
	return rec, nil
}

func (c *Client) CreateScopedAPIKey(ctx context.Context, input CreateScopedAPIKeyInput) (ScopedAPIKeyRecord, string, error) {
	if c == nil || c.db == nil {
		return ScopedAPIKeyRecord{}, "", errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ScopedAPIKeyRecord{}, "", err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 128 {
		return ScopedAPIKeyRecord{}, "", &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "name must be 1..128 characters"}
	}
	if input.OwnerUserID < 1 {
		return ScopedAPIKeyRecord{}, "", &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "owner_user_id must be positive"}
	}
	keyUID := strings.ToLower(strings.TrimSpace(input.KeyUID))
	if keyUID == "" {
		keyUID = generateScopedUID("ak")
	} else if !reScopedUIDCanonical.MatchString(keyUID) {
		return ScopedAPIKeyRecord{}, "", &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "invalid key_uid"}
	}
	kbIDs := normalizeDistinctStrings(input.KBIDs)
	if len(kbIDs) == 0 {
		return ScopedAPIKeyRecord{}, "", &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "at least one kb_id must be specified"}
	}
	perms, err := validateAPIKeyPermissions(input.Permissions)
	if err != nil {
		return ScopedAPIKeyRecord{}, "", err
	}
	rpm := input.RateLimitRPM
	if rpm == 0 {
		rpm = 60
	}
	if rpm < 1 || rpm > 6000 {
		return ScopedAPIKeyRecord{}, "", &APIKeyValidationError{Code: "INVALID_API_KEY_CONFIG", Message: "rate_limit_rpm must be 1..6000"}
	}
	authVer := input.AuthVersion
	if authVer < 1 {
		authVer = 1
	}

	plaintext, prefix, hash, err := GenerateScopedAPIKeySecret()
	if err != nil {
		return ScopedAPIKeyRecord{}, "", err
	}
	kbBytes, err := json.Marshal(kbIDs)
	if err != nil {
		return ScopedAPIKeyRecord{}, "", fmt.Errorf("marshal kb_ids: %w", err)
	}
	permBytes, err := json.Marshal(perms)
	if err != nil {
		return ScopedAPIKeyRecord{}, "", fmt.Errorf("marshal permissions: %w", err)
	}
	var agentArg interface{}
	if input.AgentUID != nil && strings.TrimSpace(*input.AgentUID) != "" {
		agentArg = strings.TrimSpace(*input.AgentUID)
	}
	var expArg interface{}
	if input.ExpiresAt != nil {
		expArg = input.ExpiresAt.UTC()
	}
	var createdByArg interface{}
	if input.CreatedBy != nil {
		createdByArg = *input.CreatedBy
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO api_keys (
			key_uid, name, description, key_prefix, key_hash,
			owner_user_id, owner_subject, auth_version, kb_ids_json, agent_uid,
			permissions_json, rate_limit_rpm, expires_at, created_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING `+apiKeySelectColumns,
		keyUID, name, strings.TrimSpace(input.Description), prefix, hash,
		input.OwnerUserID, strings.TrimSpace(input.OwnerSubject), authVer, string(kbBytes), agentArg,
		string(permBytes), rpm, expArg, createdByArg,
	)
	rec, err := scanScopedAPIKeyRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ScopedAPIKeyRecord{}, "", ErrAPIKeyConflict
		}
		return ScopedAPIKeyRecord{}, "", fmt.Errorf("insert api_keys: %w", err)
	}
	return rec, plaintext, nil
}

func (c *Client) ListScopedAPIKeys(ctx context.Context) ([]ScopedAPIKeyRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(ctx, `SELECT `+apiKeySelectColumns+` FROM api_keys ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("query api_keys: %w", err)
	}
	defer rows.Close()
	items := make([]ScopedAPIKeyRecord, 0)
	for rows.Next() {
		rec, err := scanScopedAPIKeyRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan api_keys: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate api_keys: %w", err)
	}
	return items, nil
}

func (c *Client) GetScopedAPIKey(ctx context.Context, keyUID string) (ScopedAPIKeyRecord, error) {
	if c == nil || c.db == nil {
		return ScopedAPIKeyRecord{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(keyUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return ScopedAPIKeyRecord{}, ErrAPIKeyNotFound
	}
	row := c.db.QueryRowContext(ctx, `SELECT `+apiKeySelectColumns+` FROM api_keys WHERE key_uid = $1`, uid)
	rec, err := scanScopedAPIKeyRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ScopedAPIKeyRecord{}, ErrAPIKeyNotFound
	}
	if err != nil {
		return ScopedAPIKeyRecord{}, fmt.Errorf("get api_key: %w", err)
	}
	return rec, nil
}

func (c *Client) RevokeScopedAPIKey(ctx context.Context, keyUID string, actorID *int) (ScopedAPIKeyRecord, error) {
	if c == nil || c.db == nil {
		return ScopedAPIKeyRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ScopedAPIKeyRecord{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(keyUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return ScopedAPIKeyRecord{}, ErrAPIKeyNotFound
	}
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE api_keys
		 SET revoked_at = COALESCE(revoked_at, $1),
		     revoked_by = COALESCE(revoked_by, $2),
		     updated_at = $1
		 WHERE key_uid = $3
		 RETURNING `+apiKeySelectColumns,
		now, actorArg, uid,
	)
	rec, err := scanScopedAPIKeyRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ScopedAPIKeyRecord{}, ErrAPIKeyNotFound
	}
	if err != nil {
		return ScopedAPIKeyRecord{}, fmt.Errorf("revoke api_key: %w", err)
	}
	return rec, nil
}

func (c *Client) authenticateAPIKeyQuery(ctx context.Context, query string, arg interface{}) (AuthenticatedAPIKey, error) {
	var (
		keyUID        string
		name          string
		ownerUserID   int
		ownerSubject  string
		keyAuthVer    int64
		kbIDsJSON     string
		agentUID      sql.NullString
		permsJSON     string
		rateLimitRPM  int
		expiresAt     sql.NullTime
		revokedAt     sql.NullTime
		ownerUsername sql.NullString
		ownerEmail    sql.NullString
		ownerActive   sql.NullBool
		ownerAuthVer  sql.NullInt64
	)
	err := c.db.QueryRowContext(ctx, query, arg).Scan(
		&keyUID,
		&name,
		&ownerUserID,
		&ownerSubject,
		&keyAuthVer,
		&kbIDsJSON,
		&agentUID,
		&permsJSON,
		&rateLimitRPM,
		&expiresAt,
		&revokedAt,
		&ownerUsername,
		&ownerEmail,
		&ownerActive,
		&ownerAuthVer,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return AuthenticatedAPIKey{}, ErrInvalidAPIKey
	}
	if err != nil {
		return AuthenticatedAPIKey{}, fmt.Errorf("authenticate api key: %w", err)
	}
	if revokedAt.Valid {
		return AuthenticatedAPIKey{}, ErrAPIKeyRevoked
	}
	if expiresAt.Valid && !expiresAt.Time.After(time.Now().UTC()) {
		return AuthenticatedAPIKey{}, ErrAPIKeyExpired
	}
	if !ownerActive.Valid || !ownerActive.Bool || !ownerAuthVer.Valid || ownerAuthVer.Int64 != keyAuthVer {
		return AuthenticatedAPIKey{}, authz.ErrTokenRevoked
	}
	subj := strings.TrimSpace(ownerUsername.String)
	if subj == "" {
		subj = strings.TrimSpace(ownerSubject)
	}
	if subj == "" {
		subj = strings.TrimSpace(ownerEmail.String)
	}
	out := AuthenticatedAPIKey{
		KeyUID:       keyUID,
		Name:         name,
		OwnerUserID:  ownerUserID,
		OwnerSubject: subj,
		OwnerEmail:   strings.TrimSpace(ownerEmail.String),
		AuthVersion:  keyAuthVer,
		KBIDs:        decodeJSONList(kbIDsJSON),
		Permissions:  decodeJSONList(permsJSON),
		RateLimitRPM: rateLimitRPM,
	}
	if agentUID.Valid {
		out.AgentUID = strings.TrimSpace(agentUID.String)
	}
	return out, nil
}

const authAPIKeyJoinSelect = `
	SELECT k.key_uid, k.name, k.owner_user_id, k.owner_subject, k.auth_version,
	       k.kb_ids_json, k.agent_uid, k.permissions_json, k.rate_limit_rpm,
	       k.expires_at, k.revoked_at,
	       u.username, u.email, u.is_active, u.auth_version
	FROM api_keys k
	LEFT JOIN admin_users u ON u.id = k.owner_user_id
`

func (c *Client) AuthenticateAPIKey(ctx context.Context, plaintextToken string) (AuthenticatedAPIKey, error) {
	if c == nil || c.db == nil {
		return AuthenticatedAPIKey{}, errors.New("admin store is not initialized")
	}
	tok := strings.TrimSpace(plaintextToken)
	if !strings.HasPrefix(tok, "gi_live_") || len(tok) < 16 {
		return AuthenticatedAPIKey{}, ErrInvalidAPIKey
	}
	hash := HashAPIKeyToken(tok)
	return c.authenticateAPIKeyQuery(ctx, authAPIKeyJoinSelect+` WHERE k.key_hash = $1`, hash)
}

func (c *Client) AuthenticateAPIKeyByUID(ctx context.Context, keyUID string) (AuthenticatedAPIKey, error) {
	if c == nil || c.db == nil {
		return AuthenticatedAPIKey{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(keyUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return AuthenticatedAPIKey{}, ErrInvalidAPIKey
	}
	return c.authenticateAPIKeyQuery(ctx, authAPIKeyJoinSelect+` WHERE k.key_uid = $1`, uid)
}

func (c *Client) RecordAPIKeyUsage(ctx context.Context, keyUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(keyUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return nil
	}
	now := time.Now().UTC()
	_, err := c.db.ExecContext(
		ctx,
		`UPDATE api_keys
		 SET last_used_at = $1,
		     total_requests = total_requests + 1,
		     updated_at = $1
		 WHERE key_uid = $2 AND revoked_at IS NULL`,
		now, uid,
	)
	return err
}

func validateWidgetSlug(raw string) (string, error) {
	slug := strings.ToLower(strings.TrimSpace(raw))
	if !reScopedUIDCanonical.MatchString(slug) {
		return "", &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "slug must match ^[a-z0-9][a-z0-9_-]{1,62}$"}
	}
	return slug, nil
}

func validateWidgetThemeAndColor(themeMode string, primaryColor string) (string, string, error) {
	theme := strings.ToLower(strings.TrimSpace(themeMode))
	if theme == "" {
		theme = "light"
	}
	if _, ok := allowedEmbedThemes[theme]; !ok {
		return "", "", &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "theme_mode must be light, dark, or auto"}
	}
	color := strings.TrimSpace(primaryColor)
	if color == "" {
		color = "#2563EB"
	}
	if !reWidgetHexColor.MatchString(color) {
		return "", "", &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "primary_color must be a #RRGGBB hex color"}
	}
	return theme, color, nil
}

func (c *Client) CreateEmbedWidgetConfig(ctx context.Context, input EmbedWidgetCreateInput) (EmbedWidgetConfigRecord, error) {
	if c == nil || c.db == nil {
		return EmbedWidgetConfigRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || len(name) > 128 {
		return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "name must be 1..128 characters"}
	}
	slug, err := validateWidgetSlug(input.Slug)
	if err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	widgetUID := strings.ToLower(strings.TrimSpace(input.WidgetUID))
	if widgetUID == "" {
		widgetUID = generateScopedUID("ew")
	} else if !reScopedUIDCanonical.MatchString(widgetUID) {
		return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "invalid widget_uid"}
	}
	apiKeyUID := strings.ToLower(strings.TrimSpace(input.APIKeyUID))
	if !reScopedUIDCanonical.MatchString(apiKeyUID) {
		return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "api_key_uid is required"}
	}
	kbID := strings.TrimSpace(input.KBID)
	if kbID == "" || len(kbID) > 64 {
		return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "kb_id is required"}
	}
	title := strings.TrimSpace(input.Title)
	if title == "" {
		title = "GraphInsight 问答助手"
	}
	theme, color, err := validateWidgetThemeAndColor(input.ThemeMode, input.PrimaryColor)
	if err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	origins := normalizeDistinctStrings(input.AllowedOrigins)
	originsBytes, err := json.Marshal(origins)
	if err != nil {
		return EmbedWidgetConfigRecord{}, fmt.Errorf("marshal allowed_origins: %w", err)
	}
	isEnabled := true
	if input.IsEnabled != nil {
		isEnabled = *input.IsEnabled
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
		`INSERT INTO embed_widget_configs (
			widget_uid, name, slug, api_key_uid, kb_id, agent_uid,
			title, welcome_message, theme_mode, primary_color,
			allowed_origins_json, is_enabled, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
		RETURNING `+embedWidgetSelectColumns,
		widgetUID, name, slug, apiKeyUID, kbID, agentArg,
		title, strings.TrimSpace(input.WelcomeMessage), theme, color,
		string(originsBytes), isEnabled, createdByArg,
	)
	rec, err := scanEmbedWidgetRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return EmbedWidgetConfigRecord{}, ErrEmbedWidgetConflict
		}
		return EmbedWidgetConfigRecord{}, fmt.Errorf("insert embed_widget_configs: %w", err)
	}
	return rec, nil
}

func (c *Client) ListEmbedWidgetConfigs(ctx context.Context) ([]EmbedWidgetConfigRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(ctx, `SELECT `+embedWidgetSelectColumns+` FROM embed_widget_configs WHERE deleted_at IS NULL ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("query embed_widget_configs: %w", err)
	}
	defer rows.Close()
	items := make([]EmbedWidgetConfigRecord, 0)
	for rows.Next() {
		rec, err := scanEmbedWidgetRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan embed_widget_configs: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate embed_widget_configs: %w", err)
	}
	return items, nil
}

func (c *Client) GetEmbedWidgetConfig(ctx context.Context, widgetUID string) (EmbedWidgetConfigRecord, error) {
	if c == nil || c.db == nil {
		return EmbedWidgetConfigRecord{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(widgetUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return EmbedWidgetConfigRecord{}, ErrEmbedWidgetNotFound
	}
	row := c.db.QueryRowContext(ctx, `SELECT `+embedWidgetSelectColumns+` FROM embed_widget_configs WHERE widget_uid = $1 AND deleted_at IS NULL`, uid)
	rec, err := scanEmbedWidgetRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return EmbedWidgetConfigRecord{}, ErrEmbedWidgetNotFound
	}
	if err != nil {
		return EmbedWidgetConfigRecord{}, fmt.Errorf("get embed_widget_config: %w", err)
	}
	return rec, nil
}

func (c *Client) UpdateEmbedWidgetConfig(ctx context.Context, widgetUID string, input EmbedWidgetUpdateInput) (EmbedWidgetConfigRecord, error) {
	if c == nil || c.db == nil {
		return EmbedWidgetConfigRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	existing, err := c.GetEmbedWidgetConfig(ctx, widgetUID)
	if err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	name := existing.Name
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
		if name == "" || len(name) > 128 {
			return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "name must be 1..128 characters"}
		}
	}
	slug := existing.Slug
	if input.Slug != nil {
		slug, err = validateWidgetSlug(*input.Slug)
		if err != nil {
			return EmbedWidgetConfigRecord{}, err
		}
	}
	apiKeyUID := existing.APIKeyUID
	if input.APIKeyUID != nil {
		apiKeyUID = strings.ToLower(strings.TrimSpace(*input.APIKeyUID))
		if !reScopedUIDCanonical.MatchString(apiKeyUID) {
			return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "api_key_uid is invalid"}
		}
	}
	kbID := existing.KBID
	if input.KBID != nil {
		kbID = strings.TrimSpace(*input.KBID)
		if kbID == "" || len(kbID) > 64 {
			return EmbedWidgetConfigRecord{}, &APIKeyValidationError{Code: "INVALID_WIDGET_CONFIG", Message: "kb_id is required"}
		}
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
	title := existing.Title
	if input.Title != nil {
		t := strings.TrimSpace(*input.Title)
		if t != "" {
			title = t
		}
	}
	welcome := existing.WelcomeMessage
	if input.WelcomeMessage != nil {
		welcome = strings.TrimSpace(*input.WelcomeMessage)
	}
	theme := existing.ThemeMode
	if input.ThemeMode != nil {
		theme = *input.ThemeMode
	}
	color := existing.PrimaryColor
	if input.PrimaryColor != nil {
		color = *input.PrimaryColor
	}
	theme, color, err = validateWidgetThemeAndColor(theme, color)
	if err != nil {
		return EmbedWidgetConfigRecord{}, err
	}
	origins := existing.AllowedOrigins
	if input.HasAllowedOrigins {
		origins = normalizeDistinctStrings(input.AllowedOrigins)
	}
	originsBytes, err := json.Marshal(origins)
	if err != nil {
		return EmbedWidgetConfigRecord{}, fmt.Errorf("marshal allowed_origins: %w", err)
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
		`UPDATE embed_widget_configs
		 SET name = $1,
		     slug = $2,
		     api_key_uid = $3,
		     kb_id = $4,
		     agent_uid = $5,
		     title = $6,
		     welcome_message = $7,
		     theme_mode = $8,
		     primary_color = $9,
		     allowed_origins_json = $10,
		     is_enabled = $11,
		     updated_by = $12,
		     updated_at = $13
		 WHERE widget_uid = $14 AND deleted_at IS NULL
		 RETURNING `+embedWidgetSelectColumns,
		name, slug, apiKeyUID, kbID, agentArg,
		title, welcome, theme, color,
		string(originsBytes), isEnabled, updatedByArg, now, existing.WidgetUID,
	)
	rec, err := scanEmbedWidgetRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return EmbedWidgetConfigRecord{}, ErrEmbedWidgetNotFound
	}
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return EmbedWidgetConfigRecord{}, ErrEmbedWidgetConflict
		}
		return EmbedWidgetConfigRecord{}, fmt.Errorf("update embed_widget_configs: %w", err)
	}
	return rec, nil
}

func (c *Client) SoftDeleteEmbedWidgetConfig(ctx context.Context, widgetUID string, actorID *int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.ToLower(strings.TrimSpace(widgetUID))
	if !reScopedUIDCanonical.MatchString(uid) {
		return ErrEmbedWidgetNotFound
	}
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE embed_widget_configs
		 SET deleted_at = $1,
		     is_enabled = FALSE,
		     updated_by = COALESCE($2, updated_by),
		     updated_at = $1
		 WHERE widget_uid = $3 AND deleted_at IS NULL`,
		now, actorArg, uid,
	)
	if err != nil {
		return fmt.Errorf("soft delete embed_widget_configs: %w", err)
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrEmbedWidgetNotFound
	}
	return nil
}
