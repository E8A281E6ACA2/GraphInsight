package adminstore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrWebSearchNotFound = errors.New("web search provider not found")
	ErrWebSearchConflict = errors.New("web search provider already exists")
)

var reWebSearchUIDCanonical = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

var allowedWebSearchProviderTypes = map[string]struct{}{
	"duckduckgo": {},
	"searxng":    {},
	"tavily":     {},
	"bing":       {},
}

type WebSearchValidationError struct {
	Code    string
	Message string
}

func (e *WebSearchValidationError) Error() string {
	return e.Message
}

type WebSearchProviderItem struct {
	ID                int64                  `json:"id"`
	ProviderUID       string                 `json:"provider_uid"`
	Name              string                 `json:"name"`
	ProviderType      string                 `json:"provider_type"`
	BaseURL           string                 `json:"base_url"`
	APIKeyMasked      string                 `json:"api_key_masked"`
	HasAPIKey         bool                   `json:"has_api_key"`
	IsDefault         bool                   `json:"is_default"`
	IsEnabled         bool                   `json:"is_enabled"`
	ExtraConfig       map[string]interface{} `json:"extra_config"`
	LastTestStatus    *string                `json:"last_test_status,omitempty"`
	LastTestLatencyMS *int                   `json:"last_test_latency_ms,omitempty"`
	LastTestedAt      *string                `json:"last_tested_at,omitempty"`
	CreatedBy         *int64                 `json:"created_by,omitempty"`
	UpdatedBy         *int64                 `json:"updated_by,omitempty"`
	CreatedAt         string                 `json:"created_at"`
	UpdatedAt         string                 `json:"updated_at"`
}

type WebSearchProbeTarget struct {
	ProviderUID  string
	Name         string
	ProviderType string
	BaseURL      string
	PlainAPIKey  string
	IsEnabled    bool
	ExtraConfig  map[string]interface{}
}

type WebSearchCreateRequest struct {
	ProviderUID  string                 `json:"provider_uid"`
	Name         string                 `json:"name"`
	ProviderType string                 `json:"provider_type"`
	BaseURL      string                 `json:"base_url"`
	APIKey       string                 `json:"api_key"`
	IsDefault    bool                   `json:"is_default"`
	IsEnabled    *bool                  `json:"is_enabled"`
	ExtraConfig  map[string]interface{} `json:"extra_config"`
}

type WebSearchUpdateRequest struct {
	Name         *string                `json:"name"`
	ProviderType *string                `json:"provider_type"`
	BaseURL      *string                `json:"base_url"`
	APIKey       *string                `json:"api_key"`
	ClearAPIKey  bool                   `json:"clear_api_key"`
	IsDefault    *bool                  `json:"is_default"`
	IsEnabled    *bool                  `json:"is_enabled"`
	ExtraConfig  map[string]interface{} `json:"extra_config"`
}

type WebSearchTestResultUpdate struct {
	TestStatus string
	LatencyMS  int
	TestedAt   time.Time
	HTTPStatus *int
	Message    string
}

const webSearchSelectColumns = `
	id, provider_uid, name, provider_type, base_url,
	api_key_encrypted, api_key_masked, is_default, is_enabled, extra_config_json,
	last_test_status, last_test_latency_ms, last_tested_at,
	created_by, updated_by, created_at, updated_at
`

func generateWebSearchUID() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("ws-%d", time.Now().UTC().UnixNano())
	}
	return "ws-" + hex.EncodeToString(raw[:])
}

func NormalizeWebSearchProviderType(raw string) (string, error) {
	ptype := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := allowedWebSearchProviderTypes[ptype]; !ok {
		return "", &WebSearchValidationError{
			Code:    "INVALID_WEB_SEARCH_CONFIG",
			Message: "provider_type must be one of duckduckgo, searxng, tavily, bing",
		}
	}
	return ptype, nil
}

func defaultWebSearchBaseURL(ptype string) string {
	switch ptype {
	case "duckduckgo":
		return "https://api.duckduckgo.com"
	case "tavily":
		return "https://api.tavily.com/search"
	case "bing":
		return "https://api.bing.microsoft.com/v7.0/search"
	default:
		return ""
	}
}

func scanWebSearchProviderRow(scanner interface{ Scan(dest ...interface{}) error }) (WebSearchProviderItem, string, error) {
	var (
		item       WebSearchProviderItem
		encKey     string
		extraJSON  string
		testStatus sql.NullString
		latency    sql.NullInt64
		testedAt   sql.NullTime
		createdBy  sql.NullInt64
		updatedBy  sql.NullInt64
		createdAt  time.Time
		updatedAt  time.Time
	)
	err := scanner.Scan(
		&item.ID,
		&item.ProviderUID,
		&item.Name,
		&item.ProviderType,
		&item.BaseURL,
		&encKey,
		&item.APIKeyMasked,
		&item.IsDefault,
		&item.IsEnabled,
		&extraJSON,
		&testStatus,
		&latency,
		&testedAt,
		&createdBy,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return WebSearchProviderItem{}, "", err
	}
	item.HasAPIKey = strings.TrimSpace(encKey) != ""
	item.ExtraConfig = decodeExtraConfig(extraJSON)
	if testStatus.Valid {
		v := testStatus.String
		item.LastTestStatus = &v
	}
	if latency.Valid {
		v := int(latency.Int64)
		item.LastTestLatencyMS = &v
	}
	if testedAt.Valid {
		v := testedAt.Time.UTC().Format(time.RFC3339)
		item.LastTestedAt = &v
	}
	if createdBy.Valid {
		v := createdBy.Int64
		item.CreatedBy = &v
	}
	if updatedBy.Valid {
		v := updatedBy.Int64
		item.UpdatedBy = &v
	}
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, encKey, nil
}

func insertWebSearchLogTx(ctx context.Context, tx *sql.Tx, action string, providerUID string, meta ModelAuditContext, redactedDetails map[string]interface{}) error {
	encoded, err := json.Marshal(redactedDetails)
	if err != nil {
		return fmt.Errorf("encode web search audit log details: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id, operator_id, trace_id, action, resource, resource_id,
			details, ip_address, user_agent, status
		) VALUES ($1, $1, $2, $3, 'web_search_provider', $4, $5, $6, $7, 'success')
	`, meta.ActorID, meta.TraceID, action, providerUID, string(encoded), meta.IPAddress, meta.UserAgent)
	if err != nil {
		return fmt.Errorf("insert web search audit log: %w", err)
	}
	return nil
}

func lockWebSearchDefaultsTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT id FROM admin_web_search_providers ORDER BY id ASC FOR UPDATE
	`)
	if err != nil {
		return fmt.Errorf("lock web search providers: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var ignored int64
		if scanErr := rows.Scan(&ignored); scanErr != nil {
			return fmt.Errorf("scan locked web search provider id: %w", scanErr)
		}
	}
	return rows.Err()
}

func (c *Client) ListWebSearchProviders(ctx context.Context) ([]WebSearchProviderItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT `+webSearchSelectColumns+`
		FROM admin_web_search_providers
		ORDER BY is_default DESC, id ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("query admin_web_search_providers: %w", err)
	}
	defer rows.Close()

	items := make([]WebSearchProviderItem, 0)
	for rows.Next() {
		item, _, scanErr := scanWebSearchProviderRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan admin_web_search_providers: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate admin_web_search_providers: %w", err)
	}
	return items, nil
}

func (c *Client) GetWebSearchProvider(ctx context.Context, providerUID string) (WebSearchProviderItem, error) {
	if c == nil || c.db == nil {
		return WebSearchProviderItem{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(providerUID))
	if !reWebSearchUIDCanonical.MatchString(uid) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+webSearchSelectColumns+`
		FROM admin_web_search_providers
		WHERE provider_uid = $1
	`, uid)
	item, _, err := scanWebSearchProviderRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("get web search provider: %w", err)
	}
	return item, nil
}

func (c *Client) GetWebSearchProbeTarget(ctx context.Context, providerUID string) (WebSearchProbeTarget, error) {
	if c == nil || c.db == nil {
		return WebSearchProbeTarget{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(providerUID))
	if !reWebSearchUIDCanonical.MatchString(uid) {
		return WebSearchProbeTarget{}, ErrWebSearchNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+webSearchSelectColumns+`
		FROM admin_web_search_providers
		WHERE provider_uid = $1
	`, uid)
	item, encKey, err := scanWebSearchProviderRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSearchProbeTarget{}, ErrWebSearchNotFound
	}
	if err != nil {
		return WebSearchProbeTarget{}, fmt.Errorf("get web search probe target: %w", err)
	}
	plainKey := ""
	if strings.TrimSpace(encKey) != "" {
		plainKey, err = DecryptModelAPIKey(c.adminSecretKey, encKey)
		if err != nil {
			return WebSearchProbeTarget{}, err
		}
	}
	baseURL := strings.TrimSpace(item.BaseURL)
	if baseURL == "" {
		baseURL = defaultWebSearchBaseURL(item.ProviderType)
	}
	return WebSearchProbeTarget{
		ProviderUID:  item.ProviderUID,
		Name:         item.Name,
		ProviderType: item.ProviderType,
		BaseURL:      baseURL,
		PlainAPIKey:  plainKey,
		IsEnabled:    item.IsEnabled,
		ExtraConfig:  item.ExtraConfig,
	}, nil
}

func (c *Client) CreateWebSearchProviderWithAudit(ctx context.Context, req WebSearchCreateRequest, meta ModelAuditContext) (WebSearchProviderItem, error) {
	if c == nil || c.db == nil {
		return WebSearchProviderItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return WebSearchProviderItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(req.ProviderUID))
	if uid == "" {
		uid = generateWebSearchUID()
	} else if !reWebSearchUIDCanonical.MatchString(uid) {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: "provider_uid must match ^[a-z0-9][a-z0-9_-]{1,62}$"}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 128 {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: "name must be 1..128 characters"}
	}
	ptype, err := NormalizeWebSearchProviderType(req.ProviderType)
	if err != nil {
		return WebSearchProviderItem{}, err
	}
	baseURL, err := ValidateModelBaseURL(req.BaseURL, ptype == "searxng")
	if err != nil {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: err.Error()}
	}
	_, extraJSON, err := ValidateModelExtraConfig(req.ExtraConfig)
	if err != nil {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: err.Error()}
	}
	plainKey := strings.TrimSpace(req.APIKey)
	encKey := ""
	maskedKey := ""
	if plainKey != "" {
		encKey, err = EncryptModelAPIKey(c.adminSecretKey, plainKey)
		if err != nil {
			return WebSearchProviderItem{}, err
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
		return WebSearchProviderItem{}, fmt.Errorf("begin create web search tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return WebSearchProviderItem{}, err
	}
	if req.IsDefault {
		if err := lockWebSearchDefaultsTx(ctx, tx); err != nil {
			return WebSearchProviderItem{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE admin_web_search_providers SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
			WHERE is_default = TRUE
		`); err != nil {
			return WebSearchProviderItem{}, fmt.Errorf("clear previous default web search provider: %w", err)
		}
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO admin_web_search_providers (
			provider_uid, name, provider_type, base_url, api_key_encrypted, api_key_masked,
			is_default, is_enabled, extra_config_json, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $10)
		RETURNING `+webSearchSelectColumns,
		uid, name, ptype, baseURL, encKey, maskedKey, req.IsDefault, isEnabled, extraJSON, meta.ActorID,
	)
	created, _, err := scanWebSearchProviderRow(row)
	if err != nil {
		if isPGUniqueViolation(err) {
			return WebSearchProviderItem{}, ErrWebSearchConflict
		}
		return WebSearchProviderItem{}, fmt.Errorf("insert admin_web_search_providers: %w", err)
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"provider_uid":  created.ProviderUID,
		"provider_type": created.ProviderType,
		"is_default":    created.IsDefault,
		"is_enabled":    created.IsEnabled,
		"has_key":       created.HasAPIKey,
	})
	if err := insertWebSearchLogTx(ctx, tx, "web_search_provider_created", created.ProviderUID, meta, details); err != nil {
		return WebSearchProviderItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "ws-create-" + randomAuditHex16()
	}
	resID := created.ProviderUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "web_search_provider_created",
		Resource:         "web_search_provider",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return WebSearchProviderItem{}, err
	}
	if err := tx.Commit(); err != nil {
		if isPGUniqueViolation(err) {
			return WebSearchProviderItem{}, ErrWebSearchConflict
		}
		return WebSearchProviderItem{}, fmt.Errorf("commit create web search tx: %w", err)
	}
	return created, nil
}

func (c *Client) UpdateWebSearchProviderWithAudit(ctx context.Context, providerUID string, req WebSearchUpdateRequest, meta ModelAuditContext) (WebSearchProviderItem, error) {
	if c == nil || c.db == nil {
		return WebSearchProviderItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return WebSearchProviderItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(providerUID))
	if !reWebSearchUIDCanonical.MatchString(uid) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}

	newPlainKey := ""
	if req.APIKey != nil {
		newPlainKey = strings.TrimSpace(*req.APIKey)
	}
	ephemeralRedactor := c.NewRequestRedactor(newPlainKey)

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("begin update web search tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return WebSearchProviderItem{}, err
	}

	curRow := tx.QueryRowContext(ctx, `
		SELECT `+webSearchSelectColumns+`
		FROM admin_web_search_providers
		WHERE provider_uid = $1
		ORDER BY id ASC
		FOR UPDATE
	`, uid)
	cur, encKey, err := scanWebSearchProviderRow(curRow)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("lock web search provider: %w", err)
	}

	name := cur.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 128 {
			return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: "name must be 1..128 characters"}
		}
	}
	ptype := cur.ProviderType
	if req.ProviderType != nil {
		ptype, err = NormalizeWebSearchProviderType(*req.ProviderType)
		if err != nil {
			return WebSearchProviderItem{}, err
		}
	}
	baseURL := cur.BaseURL
	if req.BaseURL != nil {
		baseURL, err = ValidateModelBaseURL(*req.BaseURL, ptype == "searxng")
		if err != nil {
			return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: err.Error()}
		}
	} else if ptype == "searxng" && strings.TrimSpace(baseURL) == "" {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: "searxng requires base_url"}
	}
	isEnabled := cur.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	isDefault := cur.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	extraMap := cur.ExtraConfig
	if req.ExtraConfig != nil {
		extraMap = req.ExtraConfig
	}
	_, extraJSON, err := ValidateModelExtraConfig(extraMap)
	if err != nil {
		return WebSearchProviderItem{}, &WebSearchValidationError{Code: "INVALID_WEB_SEARCH_CONFIG", Message: err.Error()}
	}

	maskedKey := cur.APIKeyMasked
	if req.ClearAPIKey {
		encKey = ""
		maskedKey = ""
	} else if newPlainKey != "" && newPlainKey != cur.APIKeyMasked {
		encKey, err = EncryptModelAPIKey(c.adminSecretKey, newPlainKey)
		if err != nil {
			return WebSearchProviderItem{}, err
		}
		maskedKey = MaskModelAPIKey(newPlainKey)
	}

	if isDefault && !cur.IsDefault {
		if err := lockWebSearchDefaultsTx(ctx, tx); err != nil {
			return WebSearchProviderItem{}, err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE admin_web_search_providers SET is_default = FALSE, updated_at = CURRENT_TIMESTAMP
			WHERE is_default = TRUE AND id <> $1
		`, cur.ID); err != nil {
			return WebSearchProviderItem{}, fmt.Errorf("clear previous default web search provider: %w", err)
		}
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE admin_web_search_providers
		SET name = $2,
			provider_type = $3,
			base_url = $4,
			api_key_encrypted = $5,
			api_key_masked = $6,
			is_default = $7,
			is_enabled = $8,
			extra_config_json = $9,
			updated_by = $10,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+webSearchSelectColumns,
		cur.ID, name, ptype, baseURL, encKey, maskedKey, isDefault, isEnabled, extraJSON, meta.ActorID,
	)
	updated, _, err := scanWebSearchProviderRow(updRow)
	if err != nil {
		if isPGUniqueViolation(err) {
			return WebSearchProviderItem{}, ErrWebSearchConflict
		}
		return WebSearchProviderItem{}, fmt.Errorf("update admin_web_search_providers: %w", err)
	}

	details := ephemeralRedactor.RedactDetails(map[string]interface{}{
		"provider_uid":  updated.ProviderUID,
		"provider_type": updated.ProviderType,
		"is_default":    updated.IsDefault,
		"is_enabled":    updated.IsEnabled,
		"has_key":       updated.HasAPIKey,
	})
	if err := insertWebSearchLogTx(ctx, tx, "web_search_provider_updated", updated.ProviderUID, meta, details); err != nil {
		return WebSearchProviderItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "ws-upd-" + randomAuditHex16()
	}
	resID := updated.ProviderUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "web_search_provider_updated",
		Resource:         "web_search_provider",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return WebSearchProviderItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("commit update web search tx: %w", err)
	}
	return updated, nil
}

func (c *Client) DeleteWebSearchProviderWithAudit(ctx context.Context, providerUID string, meta ModelAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.ToLower(strings.TrimSpace(providerUID))
	if !reWebSearchUIDCanonical.MatchString(uid) {
		return ErrWebSearchNotFound
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete web search tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM admin_web_search_providers WHERE provider_uid = $1 ORDER BY id ASC FOR UPDATE
	`, uid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrWebSearchNotFound
	}
	if err != nil {
		return fmt.Errorf("lock web search provider for delete: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM admin_web_search_providers WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete web search provider: %w", err)
	}
	details := map[string]interface{}{"provider_uid": uid}
	if err := insertWebSearchLogTx(ctx, tx, "web_search_provider_deleted", uid, meta, details); err != nil {
		return err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "ws-del-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "web_search_provider_deleted",
		Resource:         "web_search_provider",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete web search tx: %w", err)
	}
	return nil
}

func (c *Client) RecordWebSearchTestWithAudit(ctx context.Context, providerUID string, update WebSearchTestResultUpdate, meta ModelAuditContext) (WebSearchProviderItem, error) {
	if c == nil || c.db == nil {
		return WebSearchProviderItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return WebSearchProviderItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(providerUID))
	if !reWebSearchUIDCanonical.MatchString(uid) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}
	status := strings.ToLower(strings.TrimSpace(update.TestStatus))
	switch status {
	case "success", "failed", "timeout", "unreachable":
	default:
		status = "failed"
	}
	latency := update.LatencyMS
	if latency < 0 {
		latency = 0
	}
	testedAt := update.TestedAt.UTC()
	if testedAt.IsZero() {
		testedAt = time.Now().UTC()
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("begin web search test tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return WebSearchProviderItem{}, err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `
		SELECT id FROM admin_web_search_providers WHERE provider_uid = $1 ORDER BY id ASC FOR UPDATE
	`, uid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return WebSearchProviderItem{}, ErrWebSearchNotFound
	}
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("lock web search provider for test result: %w", err)
	}

	row := tx.QueryRowContext(ctx, `
		UPDATE admin_web_search_providers
		SET last_test_status = $2,
			last_test_latency_ms = $3,
			last_tested_at = $4,
			updated_by = $5,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+webSearchSelectColumns,
		id, status, latency, testedAt, meta.ActorID,
	)
	updated, _, err := scanWebSearchProviderRow(row)
	if err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("update web search test result: %w", err)
	}

	details := c.NewRequestRedactor().RedactDetails(map[string]interface{}{
		"provider_uid": uid,
		"test_status":  status,
		"latency_ms":   latency,
		"http_status":  update.HTTPStatus,
		"message":      update.Message,
	})
	if err := insertWebSearchLogTx(ctx, tx, "web_search_provider_tested", uid, meta, details); err != nil {
		return WebSearchProviderItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "ws-test-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "web_search_provider_tested",
		Resource:         "web_search_provider",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return WebSearchProviderItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return WebSearchProviderItem{}, fmt.Errorf("commit web search test tx: %w", err)
	}
	return updated, nil
}
