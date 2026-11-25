package adminstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrModelNotFound    = errors.New("admin model config not found")
	ErrModelConflict    = errors.New("admin model config conflict")
	ErrModelValidation  = errors.New("admin model config validation failed")
	reModelUIDCanonical = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,62}$`)
)

var validModelCategories = map[string]struct{}{
	"llm":       {},
	"embedding": {},
	"rerank":    {},
	"vlm":       {},
	"asr":       {},
}

var validModelTestStatuses = map[string]struct{}{
	"success":     {},
	"failed":      {},
	"timeout":     {},
	"unreachable": {},
}

var forbiddenExtraConfigKeys = map[string]struct{}{
	"api_key":           {},
	"apikey":            {},
	"api_key_encrypted": {},
	"secret":            {},
	"secret_key":        {},
	"password":          {},
	"token":             {},
	"access_token":      {},
	"client_secret":     {},
	"authorization":     {},
	"x-api-key":         {},
}

var forbiddenBaseURLQueryKeys = map[string]struct{}{
	"api_key":       {},
	"apikey":        {},
	"key":           {},
	"token":         {},
	"secret":        {},
	"access_token":  {},
	"client_secret": {},
	"x-api-key":     {},
	"password":      {},
	"auth":          {},
}

type ModelValidationError struct {
	Code    string
	Message string
}

func (e *ModelValidationError) Error() string {
	return e.Message
}

func (e *ModelValidationError) Unwrap() error {
	return ErrModelValidation
}

type ModelAuditContext struct {
	EventID          string
	TraceID          *string
	ActorID          *int
	Subject          *string
	AuthVersion      *int64
	AuthVersionCheck AuthVersionCheck
	IPAddress        *string
	UserAgent        *string
}

type ModelConfigItem struct {
	ID                int64                  `json:"id"`
	ModelUID          string                 `json:"model_uid"`
	Name              string                 `json:"name"`
	Category          string                 `json:"category"`
	Provider          string                 `json:"provider"`
	BaseURL           string                 `json:"base_url"`
	ModelName         string                 `json:"model_name"`
	APIKeyEncrypted   string                 `json:"-"`
	APIKeyMasked      string                 `json:"api_key_masked"`
	HasAPIKey         bool                   `json:"has_api_key"`
	IsDefault         bool                   `json:"is_default"`
	IsEnabled         bool                   `json:"is_enabled"`
	ExtraConfig       map[string]interface{} `json:"extra_config"`
	LastTestStatus    *string                `json:"last_test_status"`
	LastTestLatencyMS *int                   `json:"last_test_latency_ms"`
	LastTestedAt      *time.Time             `json:"last_tested_at"`
	CreatedBy         *int                   `json:"created_by"`
	UpdatedBy         *int                   `json:"updated_by"`
	CreatedAt         time.Time              `json:"created_at"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type ModelConfigProbeTarget struct {
	ModelUID    string
	Name        string
	Category    string
	Provider    string
	BaseURL     string
	ModelName   string
	PlainAPIKey string
}

type ModelConfigCreateRequest struct {
	ModelUID    string                 `json:"model_uid"`
	Name        string                 `json:"name"`
	Category    string                 `json:"category"`
	Provider    string                 `json:"provider"`
	BaseURL     string                 `json:"base_url"`
	ModelName   string                 `json:"model_name"`
	APIKey      string                 `json:"api_key"`
	IsDefault   bool                   `json:"is_default"`
	IsEnabled   *bool                  `json:"is_enabled"`
	ExtraConfig map[string]interface{} `json:"extra_config"`
}

type ModelConfigUpdateRequest struct {
	Name        *string                 `json:"name"`
	Category    *string                 `json:"category"`
	Provider    *string                 `json:"provider"`
	BaseURL     *string                 `json:"base_url"`
	ModelName   *string                 `json:"model_name"`
	APIKey      *string                 `json:"api_key"`
	ClearAPIKey bool                    `json:"clear_api_key"`
	IsDefault   *bool                   `json:"is_default"`
	IsEnabled   *bool                   `json:"is_enabled"`
	ExtraConfig *map[string]interface{} `json:"extra_config"`
}

type ModelTestResultUpdate struct {
	TestStatus string
	LatencyMS  int
	TestedAt   time.Time
	HTTPStatus *int
	Matched    bool
	Summary    string
}

func generateModelUID() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("mdl-%d", time.Now().UnixNano())
	}
	return "mdl-" + hex.EncodeToString(raw[:])
}

func NormalizeModelCategory(raw string) (string, error) {
	cat := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := validModelCategories[cat]; !ok {
		return "", &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "model category must be one of llm, embedding, rerank, vlm, asr"}
	}
	return cat, nil
}

func ValidateModelBaseURL(raw string, required bool) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		if required {
			return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url is required"}
		}
		return "", nil
	}
	if len(trimmed) > 512 {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url length exceeds 512 characters"}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "invalid base_url format"}
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	if scheme != "http" && scheme != "https" {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url must use http or https scheme"}
	}
	if strings.TrimSpace(parsed.Hostname()) == "" {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url host is required"}
	}
	if parsed.User != nil {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url must not contain embedded credentials"}
	}
	if parsed.RawQuery != "" {
		q := parsed.Query()
		for k := range q {
			kl := strings.ToLower(strings.TrimSpace(k))
			if _, banned := forbiddenBaseURLQueryKeys[kl]; banned || strings.Contains(kl, "secret") || strings.Contains(kl, "token") || strings.Contains(kl, "key") {
				return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url query must not carry credentials"}
			}
		}
	}
	if parsed.Fragment != "" {
		return "", &ModelValidationError{Code: "INVALID_MODEL_BASE_URL", Message: "base_url must not contain a URL fragment"}
	}
	parsed.User = nil
	parsed.Fragment = ""
	parsed.RawFragment = ""
	return strings.TrimRight(parsed.String(), "/"), nil
}

func ValidateModelExtraConfig(raw map[string]interface{}) (map[string]interface{}, string, error) {
	if len(raw) == 0 {
		return map[string]interface{}{}, "{}", nil
	}
	clean := make(map[string]interface{}, len(raw))
	for k, v := range raw {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			return nil, "", &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "extra_config keys must be non-empty"}
		}
		kl := strings.ToLower(trimmedKey)
		if _, banned := forbiddenExtraConfigKeys[kl]; banned || (strings.Contains(kl, "api") && strings.Contains(kl, "key")) || strings.Contains(kl, "secret") || strings.Contains(kl, "password") {
			return nil, "", &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "extra_config must not store credential fields"}
		}
		clean[trimmedKey] = v
	}
	encoded, err := json.Marshal(clean)
	if err != nil {
		return nil, "", &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "extra_config must be JSON serializable"}
	}
	if len(encoded) > 16384 {
		return nil, "", &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "extra_config exceeds 16KB limit"}
	}
	return clean, string(encoded), nil
}

func decodeExtraConfig(raw string) map[string]interface{} {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "{}" {
		return map[string]interface{}{}
	}
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &parsed); err != nil || parsed == nil {
		return map[string]interface{}{}
	}
	return parsed
}

func scanModelConfigRow(scanner interface{ Scan(dest ...interface{}) error }) (ModelConfigItem, error) {
	var item ModelConfigItem
	var extraRaw string
	var encKey string
	var lastStatus sql.NullString
	var lastLatency sql.NullInt64
	var lastTestedAt sql.NullTime
	var createdBy sql.NullInt64
	var updatedBy sql.NullInt64

	err := scanner.Scan(
		&item.ID,
		&item.ModelUID,
		&item.Name,
		&item.Category,
		&item.Provider,
		&item.BaseURL,
		&item.ModelName,
		&encKey,
		&item.APIKeyMasked,
		&item.IsDefault,
		&item.IsEnabled,
		&extraRaw,
		&lastStatus,
		&lastLatency,
		&lastTestedAt,
		&createdBy,
		&updatedBy,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return ModelConfigItem{}, err
	}
	item.APIKeyEncrypted = encKey
	item.HasAPIKey = strings.TrimSpace(encKey) != ""
	item.ExtraConfig = decodeExtraConfig(extraRaw)
	if lastStatus.Valid {
		v := lastStatus.String
		item.LastTestStatus = &v
	}
	if lastLatency.Valid {
		v := int(lastLatency.Int64)
		item.LastTestLatencyMS = &v
	}
	if lastTestedAt.Valid {
		v := lastTestedAt.Time.UTC()
		item.LastTestedAt = &v
	}
	if createdBy.Valid {
		v := int(createdBy.Int64)
		item.CreatedBy = &v
	}
	if updatedBy.Valid {
		v := int(updatedBy.Int64)
		item.UpdatedBy = &v
	}
	item.CreatedAt = item.CreatedAt.UTC()
	item.UpdatedAt = item.UpdatedAt.UTC()
	return item, nil
}

const modelConfigSelectColumns = `
	id, model_uid, name, category, provider, base_url, model_name,
	api_key_encrypted, api_key_masked, is_default, is_enabled, extra_config_json,
	last_test_status, last_test_latency_ms, last_tested_at,
	created_by, updated_by, created_at, updated_at
`

func isPGUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr != nil && pgErr.Code == "23505"
}

func (c *Client) ClassifyGlobalAuthzIdentityRejection(ctx context.Context, subject string, check AuthVersionCheck) string {
	if c == nil || c.db == nil || !check.Active() {
		return "INVALID_TOKEN"
	}
	trimmedSubj := strings.TrimSpace(subject)
	var uid int64
	if check.HasUID && check.UID > 0 {
		uid = check.UID
	}
	qCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var isActive bool
	var dbAV int64
	err := c.db.QueryRowContext(qCtx, `
		SELECT is_active, auth_version
		FROM public.admin_users
		WHERE ($1 > 0 AND id = $1) OR LOWER(email) = LOWER($2) OR LOWER(username) = LOWER($2)
		ORDER BY id ASC
		LIMIT 1
	`, uid, trimmedSubj).Scan(&isActive, &dbAV)
	if err != nil || !isActive {
		return "INVALID_TOKEN"
	}
	if !check.HasAuthVersion || dbAV != check.AuthVersion {
		return "TOKEN_REVOKED"
	}
	return "INVALID_TOKEN"
}

func (c *Client) verifyUserLiveAuthLockedTx(ctx context.Context, tx *sql.Tx, meta ModelAuditContext) error {
	if meta.ActorID == nil || *meta.ActorID < 1 {
		if meta.AuthVersionCheck.Active() {
			return ErrAuthVersionRevoked
		}
		return nil
	}
	var isActive bool
	var dbAV int64
	err := tx.QueryRowContext(ctx, `
		SELECT is_active, auth_version
		FROM admin_users
		WHERE id = $1
		ORDER BY id ASC
		FOR UPDATE
	`, *meta.ActorID).Scan(&isActive, &dbAV)
	if errors.Is(err, sql.ErrNoRows) || !isActive {
		return ErrAuthVersionRevoked
	}
	if err != nil {
		return fmt.Errorf("lock admin user auth status: %w", err)
	}
	if meta.AuthVersionCheck.Active() {
		if !meta.AuthVersionCheck.HasAuthVersion || dbAV != meta.AuthVersionCheck.AuthVersion {
			return ErrAuthVersionRevoked
		}
	}
	return nil
}

func insertModelRegistryLogTx(ctx context.Context, tx *sql.Tx, action string, modelUID string, meta ModelAuditContext, redactedDetails map[string]interface{}) error {
	encoded, err := json.Marshal(redactedDetails)
	if err != nil {
		return fmt.Errorf("encode model audit log details: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id, operator_id, trace_id, action, resource, resource_id,
			details, ip_address, user_agent, status
		) VALUES ($1, $1, $2, $3, 'model_config', $4, $5, $6, $7, 'success')
	`, meta.ActorID, meta.TraceID, action, modelUID, string(encoded), meta.IPAddress, meta.UserAgent)
	if err != nil {
		return fmt.Errorf("insert model audit log: %w", err)
	}
	return nil
}

func lockCategoriesOrderedTx(ctx context.Context, tx *sql.Tx, categories ...string) error {
	seen := make(map[string]struct{}, len(categories))
	ordered := make([]string, 0, len(categories))
	for _, cat := range categories {
		c := strings.TrimSpace(cat)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; !ok {
			seen[c] = struct{}{}
			ordered = append(ordered, c)
		}
	}
	if len(ordered) == 0 {
		return nil
	}
	sort.Strings(ordered)
	rows, err := tx.QueryContext(ctx, `
		SELECT id
		FROM admin_model_configs
		WHERE category = ANY($1)
		ORDER BY category ASC, id ASC
		FOR UPDATE
	`, ordered)
	if err != nil {
		return fmt.Errorf("lock category rows for update: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ignored int64
		if scanErr := rows.Scan(&ignored); scanErr != nil {
			return fmt.Errorf("scan locked model id: %w", scanErr)
		}
	}
	return rows.Err()
}

func (c *Client) ListModelConfigs(ctx context.Context, category string) ([]ModelConfigItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	trimmedCat := strings.TrimSpace(category)
	var rows *sql.Rows
	var err error
	if trimmedCat != "" {
		normCat, normErr := NormalizeModelCategory(trimmedCat)
		if normErr != nil {
			return nil, normErr
		}
		rows, err = c.db.QueryContext(ctx, `
			SELECT `+modelConfigSelectColumns+`
			FROM admin_model_configs
			WHERE category = $1
			ORDER BY category ASC, is_default DESC, id ASC
		`, normCat)
	} else {
		rows, err = c.db.QueryContext(ctx, `
			SELECT `+modelConfigSelectColumns+`
			FROM admin_model_configs
			ORDER BY category ASC, is_default DESC, id ASC
		`)
	}
	if err != nil {
		return nil, fmt.Errorf("list model configs failed: %w", err)
	}
	defer rows.Close()

	items := make([]ModelConfigItem, 0)
	for rows.Next() {
		item, scanErr := scanModelConfigRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan model config failed: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate model configs failed: %w", err)
	}
	return items, nil
}

func (c *Client) GetModelConfig(ctx context.Context, modelUID string) (ModelConfigItem, error) {
	if c == nil || c.db == nil {
		return ModelConfigItem{}, errors.New("admin store is not initialized")
	}
	uid := strings.TrimSpace(modelUID)
	if uid == "" {
		return ModelConfigItem{}, ErrModelNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+modelConfigSelectColumns+`
		FROM admin_model_configs
		WHERE model_uid = $1
		LIMIT 1
	`, uid)
	item, err := scanModelConfigRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ModelConfigItem{}, ErrModelNotFound
	}
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("get model config failed: %w", err)
	}
	return item, nil
}

// GetModelConfigProbeTarget performs a short non-locking read ONLY (zero FOR UPDATE lock)
// and decrypts the API key so Phase 2 HTTP probing can run outside any DB transaction.
func (c *Client) GetModelConfigProbeTarget(ctx context.Context, modelUID string) (ModelConfigProbeTarget, error) {
	item, err := c.GetModelConfig(ctx, modelUID)
	if err != nil {
		return ModelConfigProbeTarget{}, err
	}
	plainKey := ""
	if strings.TrimSpace(item.APIKeyEncrypted) != "" {
		plainKey, err = DecryptModelAPIKey(c.adminSecretKey, item.APIKeyEncrypted)
		if err != nil {
			return ModelConfigProbeTarget{}, err
		}
	}
	return ModelConfigProbeTarget{
		ModelUID:    item.ModelUID,
		Name:        item.Name,
		Category:    item.Category,
		Provider:    item.Provider,
		BaseURL:     item.BaseURL,
		ModelName:   item.ModelName,
		PlainAPIKey: plainKey,
	}, nil
}

func (c *Client) CreateModelConfigWithAudit(ctx context.Context, req ModelConfigCreateRequest, meta ModelAuditContext) (ModelConfigItem, error) {
	if c == nil || c.db == nil {
		return ModelConfigItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ModelConfigItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(req.ModelUID))
	if uid == "" {
		uid = generateModelUID()
	} else if strings.Contains(uid, "..") || !reModelUIDCanonical.MatchString(uid) {
		return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "model_uid must match ^[a-z0-9][a-z0-9._-]{1,62}$ and must not contain .."}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 128 {
		return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "name must be 1..128 characters"}
	}
	cat, err := NormalizeModelCategory(req.Category)
	if err != nil {
		return ModelConfigItem{}, err
	}
	provider := strings.ToLower(strings.TrimSpace(req.Provider))
	if provider == "" || len(provider) > 64 {
		return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "provider must be 1..64 characters"}
	}
	modelName := strings.TrimSpace(req.ModelName)
	if modelName == "" || len(modelName) > 256 {
		return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "model_name must be 1..256 characters"}
	}
	baseURL, err := ValidateModelBaseURL(req.BaseURL, false)
	if err != nil {
		return ModelConfigItem{}, err
	}
	_, extraJSON, err := ValidateModelExtraConfig(req.ExtraConfig)
	if err != nil {
		return ModelConfigItem{}, err
	}
	plainKey := strings.TrimSpace(req.APIKey)
	encKey := ""
	maskedKey := ""
	if plainKey != "" {
		encKey, err = EncryptModelAPIKey(c.adminSecretKey, plainKey)
		if err != nil {
			return ModelConfigItem{}, err
		}
		maskedKey = MaskModelAPIKey(plainKey)
	}
	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}

	ephemeralRedactor := c.NewRequestRedactor(plainKey)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("begin create model config tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return ModelConfigItem{}, err
	}
	if req.IsDefault {
		if err := lockCategoriesOrderedTx(ctx, tx, cat); err != nil {
			return ModelConfigItem{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE admin_model_configs SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
			WHERE category = $1 AND is_default = TRUE
		`, cat); err != nil {
			return ModelConfigItem{}, fmt.Errorf("clear previous category default: %w", err)
		}
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO admin_model_configs (
			model_uid, name, category, provider, base_url, model_name,
			api_key_encrypted, api_key_masked, is_default, is_enabled, extra_config_json,
			created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
		RETURNING `+modelConfigSelectColumns,
		uid, name, cat, provider, baseURL, modelName, encKey, maskedKey, req.IsDefault, isEnabled, extraJSON, meta.ActorID,
	)
	created, err := scanModelConfigRow(row)
	if err != nil {
		if isPGUniqueViolation(err) {
			return ModelConfigItem{}, ErrModelConflict
		}
		return ModelConfigItem{}, fmt.Errorf("insert admin_model_configs failed: %w", err)
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"model_uid":  created.ModelUID,
		"category":   created.Category,
		"provider":   created.Provider,
		"model_name": created.ModelName,
		"is_default": created.IsDefault,
		"is_enabled": created.IsEnabled,
		"has_key":    created.HasAPIKey,
	})
	if err := insertModelRegistryLogTx(ctx, tx, "model_config_created", created.ModelUID, meta, details); err != nil {
		return ModelConfigItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mdl-create-" + randomAuditHex16()
	}
	resID := created.ModelUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "model_config_created",
		Resource:         "model_config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ModelConfigItem{}, err
	}
	if err := tx.Commit(); err != nil {
		if isPGUniqueViolation(err) {
			return ModelConfigItem{}, ErrModelConflict
		}
		return ModelConfigItem{}, fmt.Errorf("commit create model config tx: %w", err)
	}
	return created, nil
}

func (c *Client) UpdateModelConfigWithAudit(ctx context.Context, modelUID string, req ModelConfigUpdateRequest, meta ModelAuditContext) (ModelConfigItem, error) {
	if c == nil || c.db == nil {
		return ModelConfigItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ModelConfigItem{}, err
	}
	uid := strings.TrimSpace(modelUID)
	if uid == "" {
		return ModelConfigItem{}, ErrModelNotFound
	}

	newPlainKey := ""
	if req.APIKey != nil {
		newPlainKey = strings.TrimSpace(*req.APIKey)
	}
	ephemeralRedactor := c.NewRequestRedactor(newPlainKey)

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("begin update model config tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return ModelConfigItem{}, err
	}

	var curCategory string
	err = tx.QueryRowContext(ctx, `
		SELECT category FROM admin_model_configs WHERE model_uid = $1 ORDER BY category ASC, id ASC FOR UPDATE
	`, uid).Scan(&curCategory)
	if errors.Is(err, sql.ErrNoRows) {
		return ModelConfigItem{}, ErrModelNotFound
	}
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("lock target model config: %w", err)
	}

	targetCat := curCategory
	if req.Category != nil {
		targetCat, err = NormalizeModelCategory(*req.Category)
		if err != nil {
			return ModelConfigItem{}, err
		}
	}
	if (req.IsDefault != nil && *req.IsDefault) || targetCat != curCategory {
		if err := lockCategoriesOrderedTx(ctx, tx, curCategory, targetCat); err != nil {
			return ModelConfigItem{}, err
		}
	}

	curRow := tx.QueryRowContext(ctx, `
		SELECT `+modelConfigSelectColumns+`
		FROM admin_model_configs
		WHERE model_uid = $1
		ORDER BY category ASC, id ASC
		FOR UPDATE
	`, uid)
	cur, err := scanModelConfigRow(curRow)
	if errors.Is(err, sql.ErrNoRows) {
		return ModelConfigItem{}, ErrModelNotFound
	}
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("read locked model config: %w", err)
	}

	name := cur.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 128 {
			return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "name must be 1..128 characters"}
		}
	}
	provider := cur.Provider
	if req.Provider != nil {
		provider = strings.ToLower(strings.TrimSpace(*req.Provider))
		if provider == "" || len(provider) > 64 {
			return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "provider must be 1..64 characters"}
		}
	}
	baseURL := cur.BaseURL
	if req.BaseURL != nil {
		baseURL, err = ValidateModelBaseURL(*req.BaseURL, false)
		if err != nil {
			return ModelConfigItem{}, err
		}
	}
	modelName := cur.ModelName
	if req.ModelName != nil {
		modelName = strings.TrimSpace(*req.ModelName)
		if modelName == "" || len(modelName) > 256 {
			return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "model_name must be 1..256 characters"}
		}
	}
	encKey := cur.APIKeyEncrypted
	maskedKey := cur.APIKeyMasked
	if req.ClearAPIKey {
		encKey = ""
		maskedKey = ""
	} else if newPlainKey != "" {
		encKey, err = EncryptModelAPIKey(c.adminSecretKey, newPlainKey)
		if err != nil {
			return ModelConfigItem{}, err
		}
		maskedKey = MaskModelAPIKey(newPlainKey)
	}
	isDefault := cur.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	isEnabled := cur.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	curExtra := cur.ExtraConfig
	if req.ExtraConfig != nil {
		curExtra = *req.ExtraConfig
	}
	_, extraJSON, err := ValidateModelExtraConfig(curExtra)
	if err != nil {
		return ModelConfigItem{}, err
	}

	if isDefault && ((req.IsDefault != nil && *req.IsDefault) || targetCat != curCategory) {
		if _, err := tx.ExecContext(ctx, `
			UPDATE admin_model_configs
			SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
			WHERE category = $1 AND model_uid <> $2 AND is_default = TRUE
		`, targetCat, cur.ModelUID); err != nil {
			return ModelConfigItem{}, fmt.Errorf("clear prior category default: %w", err)
		}
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE admin_model_configs
		SET name = $2,
			category = $3,
			provider = $4,
			base_url = $5,
			model_name = $6,
			api_key_encrypted = $7,
			api_key_masked = $8,
			is_default = $9,
			is_enabled = $10,
			extra_config_json = $11,
			updated_by = $12,
			updated_at = CURRENT_TIMESTAMP
		WHERE model_uid = $1
		RETURNING `+modelConfigSelectColumns,
		cur.ModelUID, name, targetCat, provider, baseURL, modelName,
		encKey, maskedKey, isDefault, isEnabled, extraJSON, meta.ActorID,
	)
	updated, err := scanModelConfigRow(updRow)
	if err != nil {
		if isPGUniqueViolation(err) {
			return ModelConfigItem{}, ErrModelConflict
		}
		return ModelConfigItem{}, fmt.Errorf("update admin_model_configs failed: %w", err)
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"model_uid":     updated.ModelUID,
		"category":      updated.Category,
		"provider":      updated.Provider,
		"model_name":    updated.ModelName,
		"is_default":    updated.IsDefault,
		"is_enabled":    updated.IsEnabled,
		"clear_api_key": req.ClearAPIKey,
		"has_key":       updated.HasAPIKey,
	})
	if err := insertModelRegistryLogTx(ctx, tx, "model_config_updated", updated.ModelUID, meta, details); err != nil {
		return ModelConfigItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mdl-update-" + randomAuditHex16()
	}
	resID := updated.ModelUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "model_config_updated",
		Resource:         "model_config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ModelConfigItem{}, err
	}
	if err := tx.Commit(); err != nil {
		if isPGUniqueViolation(err) {
			return ModelConfigItem{}, ErrModelConflict
		}
		return ModelConfigItem{}, fmt.Errorf("commit update model config tx: %w", err)
	}
	return updated, nil
}

func (c *Client) DeleteModelConfigWithAudit(ctx context.Context, modelUID string, meta ModelAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.TrimSpace(modelUID)
	if uid == "" {
		return ErrModelNotFound
	}
	ephemeralRedactor := c.NewRequestRedactor()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete model config tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return err
	}

	var targetID int64
	var category, provider, modelName string
	err = tx.QueryRowContext(ctx, `
		SELECT id, category, provider, model_name
		FROM admin_model_configs
		WHERE model_uid = $1
		ORDER BY category ASC, id ASC
		FOR UPDATE
	`, uid).Scan(&targetID, &category, &provider, &modelName)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrModelNotFound
	}
	if err != nil {
		return fmt.Errorf("lock delete target model config: %w", err)
	}

	res, err := tx.ExecContext(ctx, `DELETE FROM admin_model_configs WHERE id = $1`, targetID)
	if err != nil {
		return fmt.Errorf("delete admin_model_configs: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return ErrModelNotFound
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"model_uid":  uid,
		"category":   category,
		"provider":   provider,
		"model_name": modelName,
	})
	if err := insertModelRegistryLogTx(ctx, tx, "model_config_deleted", uid, meta, details); err != nil {
		return err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mdl-delete-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "model_config_deleted",
		Resource:         "model_config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete model config tx: %w", err)
	}
	return nil
}

func (c *Client) RecordModelConfigTestWithAudit(ctx context.Context, modelUID string, update ModelTestResultUpdate, meta ModelAuditContext) (ModelConfigItem, error) {
	if c == nil || c.db == nil {
		return ModelConfigItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ModelConfigItem{}, err
	}
	uid := strings.TrimSpace(modelUID)
	if uid == "" {
		return ModelConfigItem{}, ErrModelNotFound
	}
	statusNorm := strings.ToLower(strings.TrimSpace(update.TestStatus))
	if _, ok := validModelTestStatuses[statusNorm]; !ok {
		return ModelConfigItem{}, &ModelValidationError{Code: "INVALID_MODEL_CONFIG", Message: "invalid test_status"}
	}
	latency := update.LatencyMS
	if latency < 0 {
		latency = 0
	}
	testedAt := update.TestedAt.UTC()
	if testedAt.IsZero() {
		testedAt = time.Now().UTC()
	}

	ephemeralRedactor := c.NewRequestRedactor()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("begin model probe record tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return ModelConfigItem{}, err
	}

	var lockedID int64
	err = tx.QueryRowContext(ctx, `
		SELECT id
		FROM admin_model_configs
		WHERE model_uid = $1
		ORDER BY category ASC, id ASC
		FOR UPDATE
	`, uid).Scan(&lockedID)
	if errors.Is(err, sql.ErrNoRows) {
		return ModelConfigItem{}, ErrModelNotFound
	}
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("lock target model config for probe update: %w", err)
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE admin_model_configs
		SET last_test_status = $2,
			last_test_latency_ms = $3,
			last_tested_at = $4,
			updated_by = $5,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+modelConfigSelectColumns,
		lockedID, statusNorm, latency, testedAt, meta.ActorID,
	)
	updated, err := scanModelConfigRow(updRow)
	if errors.Is(err, sql.ErrNoRows) {
		return ModelConfigItem{}, ErrModelNotFound
	}
	if err != nil {
		return ModelConfigItem{}, fmt.Errorf("update model probe status failed: %w", err)
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"model_uid":   updated.ModelUID,
		"category":    updated.Category,
		"provider":    updated.Provider,
		"test_status": statusNorm,
		"latency_ms":  latency,
		"http_status": update.HTTPStatus,
		"matched":     update.Matched,
		"summary":     ephemeralRedactor.RedactText(update.Summary, false),
	})
	if err := insertModelRegistryLogTx(ctx, tx, "model_config_tested", updated.ModelUID, meta, details); err != nil {
		return ModelConfigItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mdl-test-" + randomAuditHex16()
	}
	resID := updated.ModelUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "model_config_tested",
		Resource:         "model_config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ModelConfigItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ModelConfigItem{}, fmt.Errorf("commit model probe record tx: %w", err)
	}
	return updated, nil
}

// IsValidModelUIDForTest reports whether a candidate model_uid passes canonical validation.
func IsValidModelUIDForTest(raw string) bool {
	uid := strings.ToLower(strings.TrimSpace(raw))
	return !strings.Contains(uid, "..") && reModelUIDCanonical.MatchString(uid)
}
