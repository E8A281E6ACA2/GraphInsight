package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrParserEngineNotFound    = errors.New("parser engine not found")
	ErrParserEngineConflict    = errors.New("parser engine name conflict")
	ErrBuiltinEngineProtected  = errors.New("builtin default parser engine cannot be deleted")
)

type Stage23ValidationError struct {
	Code    string
	Message string
}

func (e *Stage23ValidationError) Error() string {
	return e.Message
}

var (
	allowedParserProviders = map[string]struct{}{
		"native": {}, "mineru": {}, "doc2x": {}, "docreader": {},
		"vlm_ocr": {}, "paddleocr_vl": {}, "markitdown": {}, "asr": {},
	}
	allowedParserModes = map[string]struct{}{
		"builtin": {}, "local_self_hosted": {}, "cloud_api": {},
	}
	allowedFallbackPolicies = map[string]struct{}{
		"fallback_native": {}, "strict_fail": {},
	}
	allowedHealthStatuses = map[string]struct{}{
		"healthy": {}, "degraded": {}, "unreachable": {}, "error": {},
	}
)

type ParserEngineRecord struct {
	ID                  int64                  `json:"id"`
	EngineUID           string                 `json:"engine_uid"`
	Name                string                 `json:"name"`
	Provider            string                 `json:"provider"`
	DeploymentMode      string                 `json:"deployment_mode"`
	BaseURL             string                 `json:"base_url"`
	EndpointPath        string                 `json:"endpoint_path"`
	HasAPIKey           bool                   `json:"has_api_key"`
	APIKeyMasked        string                 `json:"api_key_masked"`
	SupportedExtensions []string               `json:"supported_extensions"`
	FallbackPolicy      string                 `json:"fallback_policy"`
	TimeoutSeconds      int                    `json:"timeout_seconds"`
	ExtraConfig         map[string]interface{} `json:"extra_config"`
	IsBuiltin           bool                   `json:"is_builtin"`
	IsDefault           bool                   `json:"is_default"`
	IsEnabled           bool                   `json:"is_enabled"`
	LastHealthStatus    *string                `json:"last_health_status,omitempty"`
	LastHealthVersion   *string                `json:"last_health_version,omitempty"`
	LastHealthCheckedAt *string                `json:"last_health_checked_at,omitempty"`
	LastHealthError     *string                `json:"last_health_error,omitempty"`
	CreatedBy           *int                   `json:"created_by,omitempty"`
	UpdatedBy           *int                   `json:"updated_by,omitempty"`
	CreatedAt           string                 `json:"created_at"`
	UpdatedAt           string                 `json:"updated_at"`
}

type CreateParserEngineInput struct {
	EngineUID           string
	Name                string
	Provider            string
	DeploymentMode      string
	BaseURL             string
	EndpointPath        string
	APIKey              string
	SupportedExtensions []string
	FallbackPolicy      string
	TimeoutSeconds      int
	ExtraConfig         map[string]interface{}
	IsEnabled           *bool
	ActorID             *int
}

type UpdateParserEngineInput struct {
	Name                *string
	Provider            *string
	DeploymentMode      *string
	BaseURL             *string
	EndpointPath        *string
	APIKey              *string
	ClearAPIKey         bool
	SupportedExtensions []string
	HasExtensions       bool
	FallbackPolicy      *string
	TimeoutSeconds      *int
	ExtraConfig         map[string]interface{}
	HasExtraConfig      bool
	IsEnabled           *bool
	ActorID             *int
}

const parserEngineSelectColumns = `
	id, engine_uid, name, provider, deployment_mode, base_url, endpoint_path,
	api_key_encrypted, api_key_masked, supported_extensions_json, fallback_policy,
	timeout_seconds, extra_config_json, is_builtin, is_default, is_enabled,
	last_health_status, last_health_version, last_health_checked_at, last_health_error,
	created_by, updated_by, created_at, updated_at
`

func peNullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func peNullIntPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

func peNullTimeStrPtr(v sql.NullTime) *string {
	if !v.Valid {
		return nil
	}
	s := v.Time.UTC().Format(time.RFC3339)
	return &s
}

func normalizeParserExtensionsList(raw []string) []string {
	if len(raw) == 0 {
		return []string{"pdf", "docx", "md", "txt"}
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		ext := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(item)), ".")
		if ext == "" {
			continue
		}
		if _, ok := seen[ext]; ok {
			continue
		}
		seen[ext] = struct{}{}
		out = append(out, ext)
	}
	if len(out) == 0 {
		return []string{"pdf", "docx", "md", "txt"}
	}
	return out
}

func scanParserEngineRow(scanner interface{ Scan(dest ...interface{}) error }) (ParserEngineRecord, string, error) {
	var (
		rec         ParserEngineRecord
		encKey      sql.NullString
		extsJSON    string
		extraJSON   string
		hStatus     sql.NullString
		hVersion    sql.NullString
		hCheckedAt  sql.NullTime
		hErr        sql.NullString
		createdBy   sql.NullInt64
		updatedBy   sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.EngineUID, &rec.Name, &rec.Provider, &rec.DeploymentMode,
		&rec.BaseURL, &rec.EndpointPath, &encKey, &rec.APIKeyMasked, &extsJSON,
		&rec.FallbackPolicy, &rec.TimeoutSeconds, &extraJSON, &rec.IsBuiltin,
		&rec.IsDefault, &rec.IsEnabled, &hStatus, &hVersion, &hCheckedAt, &hErr,
		&createdBy, &updatedBy, &createdAt, &updatedAt,
	)
	if err != nil {
		return ParserEngineRecord{}, "", err
	}
	encStr := ""
	if encKey.Valid && strings.TrimSpace(encKey.String) != "" {
		encStr = encKey.String
		rec.HasAPIKey = true
	}
	var exts []string
	if err := json.Unmarshal([]byte(extsJSON), &exts); err != nil || exts == nil {
		exts = []string{}
	}
	rec.SupportedExtensions = exts
	var extra map[string]interface{}
	if err := json.Unmarshal([]byte(extraJSON), &extra); err != nil || extra == nil {
		extra = map[string]interface{}{}
	}
	rec.ExtraConfig = extra
	rec.LastHealthStatus = peNullStringPtr(hStatus)
	rec.LastHealthVersion = peNullStringPtr(hVersion)
	rec.LastHealthCheckedAt = peNullTimeStrPtr(hCheckedAt)
	rec.LastHealthError = peNullStringPtr(hErr)
	rec.CreatedBy = peNullIntPtr(createdBy)
	rec.UpdatedBy = peNullIntPtr(updatedBy)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, encStr, nil
}

func validateParserEngineFields(provider, mode, baseURL, fallback string, timeout int) error {
	if _, ok := allowedParserProviders[provider]; !ok {
		return &Stage23ValidationError{Code: "INVALID_PARSER_ENGINE", Message: "unsupported parser provider"}
	}
	if _, ok := allowedParserModes[mode]; !ok {
		return &Stage23ValidationError{Code: "INVALID_PARSER_ENGINE", Message: "deployment_mode must be builtin, local_self_hosted, or cloud_api"}
	}
	if _, ok := allowedFallbackPolicies[fallback]; !ok {
		return &Stage23ValidationError{Code: "INVALID_PARSER_ENGINE", Message: "fallback_policy must be fallback_native or strict_fail"}
	}
	if timeout < 5 || timeout > 600 {
		return &Stage23ValidationError{Code: "INVALID_PARSER_ENGINE", Message: "timeout_seconds must be between 5 and 600"}
	}
	if (mode == "cloud_api" || mode == "local_self_hosted") && strings.TrimSpace(baseURL) == "" {
		return &Stage23ValidationError{Code: "INVALID_PARSER_URL", Message: "base_url is required for cloud_api and local_self_hosted modes"}
	}
	return nil
}

func (c *Client) ListParserEngines(ctx context.Context) ([]ParserEngineRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT `+parserEngineSelectColumns+` FROM admin_parser_engines WHERE deleted_at IS NULL ORDER BY is_default DESC, is_builtin DESC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]ParserEngineRecord, 0)
	for rows.Next() {
		rec, _, sErr := scanParserEngineRow(rows)
		if sErr != nil {
			return nil, sErr
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetParserEngine(ctx context.Context, engineUID string) (ParserEngineRecord, error) {
	rec, _, err := c.getParserEngineInternal(ctx, engineUID)
	return rec, err
}

func (c *Client) GetParserEngineWithSecret(ctx context.Context, engineUID string, adminSecretKey string) (ParserEngineRecord, string, error) {
	rec, encKey, err := c.getParserEngineInternal(ctx, engineUID)
	if err != nil {
		return ParserEngineRecord{}, "", err
	}
	if strings.TrimSpace(encKey) == "" {
		return rec, "", nil
	}
	plain, dErr := DecryptModelAPIKey(adminSecretKey, encKey)
	if dErr != nil {
		return ParserEngineRecord{}, "", fmt.Errorf("decrypt parser api_key: %w", dErr)
	}
	return rec, plain, nil
}

func (c *Client) getParserEngineInternal(ctx context.Context, engineUID string) (ParserEngineRecord, string, error) {
	if c == nil || c.db == nil {
		return ParserEngineRecord{}, "", errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+parserEngineSelectColumns+` FROM admin_parser_engines WHERE engine_uid = $1 AND deleted_at IS NULL`,
		strings.TrimSpace(engineUID),
	)
	rec, enc, err := scanParserEngineRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ParserEngineRecord{}, "", ErrParserEngineNotFound
	}
	return rec, enc, err
}

func (c *Client) CreateParserEngine(ctx context.Context, input CreateParserEngineInput, adminSecretKey string) (ParserEngineRecord, error) {
	if c == nil || c.db == nil {
		return ParserEngineRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ParserEngineRecord{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return ParserEngineRecord{}, &Stage23ValidationError{Code: "INVALID_PARSER_ENGINE", Message: "name is required"}
	}
	provider := strings.ToLower(strings.TrimSpace(input.Provider))
	if provider == "" {
		provider = "mineru"
	}
	mode := strings.ToLower(strings.TrimSpace(input.DeploymentMode))
	if mode == "" {
		mode = "local_self_hosted"
	}
	baseURL := strings.TrimRight(strings.TrimSpace(input.BaseURL), "/")
	endpointPath := strings.TrimSpace(input.EndpointPath)
	if endpointPath == "" && mode != "builtin" {
		if provider == "paddleocr_vl" {
			endpointPath = "/layout-parsing"
		} else {
			endpointPath = "/file_parse"
		}
	}
	fallback := strings.ToLower(strings.TrimSpace(input.FallbackPolicy))
	if fallback == "" {
		fallback = "fallback_native"
	}
	timeout := input.TimeoutSeconds
	if timeout == 0 {
		timeout = 120
	}
	if err := validateParserEngineFields(provider, mode, baseURL, fallback, timeout); err != nil {
		return ParserEngineRecord{}, err
	}

	var encArg interface{}
	masked := ""
	rawKey := strings.TrimSpace(input.APIKey)
	if rawKey != "" {
		enc, eErr := EncryptModelAPIKey(adminSecretKey, rawKey)
		if eErr != nil {
			return ParserEngineRecord{}, fmt.Errorf("encrypt parser api_key: %w", eErr)
		}
		encArg = enc
		masked = MaskModelAPIKey(rawKey)
	}

	uid := strings.ToLower(strings.TrimSpace(input.EngineUID))
	if uid == "" {
		uid = generateScopedUID("pe")
	}
	extsBytes, _ := json.Marshal(normalizeParserExtensionsList(input.SupportedExtensions))
	extra := input.ExtraConfig
	if extra == nil {
		extra = map[string]interface{}{}
	}
	extraBytes, _ := json.Marshal(extra)
	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	var actorArg interface{}
	if input.ActorID != nil {
		actorArg = *input.ActorID
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO admin_parser_engines (
			engine_uid, name, provider, deployment_mode, base_url, endpoint_path,
			api_key_encrypted, api_key_masked, supported_extensions_json, fallback_policy,
			timeout_seconds, extra_config_json, is_builtin, is_default, is_enabled, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, FALSE, FALSE, $13, $14, $14)
		RETURNING `+parserEngineSelectColumns,
		uid, name, provider, mode, baseURL, endpointPath,
		encArg, masked, string(extsBytes), fallback, timeout, string(extraBytes), enabled, actorArg,
	)
	rec, _, err := scanParserEngineRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ParserEngineRecord{}, ErrParserEngineConflict
		}
		return ParserEngineRecord{}, fmt.Errorf("insert admin_parser_engines: %w", err)
	}
	return rec, nil
}

func (c *Client) UpdateParserEngine(ctx context.Context, engineUID string, input UpdateParserEngineInput, adminSecretKey string) (ParserEngineRecord, error) {
	if c == nil || c.db == nil {
		return ParserEngineRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ParserEngineRecord{}, err
	}
	existing, prevEnc, err := c.getParserEngineInternal(ctx, engineUID)
	if err != nil {
		return ParserEngineRecord{}, err
	}

	name := existing.Name
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		name = strings.TrimSpace(*input.Name)
	}
	provider := existing.Provider
	if input.Provider != nil && strings.TrimSpace(*input.Provider) != "" {
		provider = strings.ToLower(strings.TrimSpace(*input.Provider))
	}
	mode := existing.DeploymentMode
	if input.DeploymentMode != nil && strings.TrimSpace(*input.DeploymentMode) != "" {
		mode = strings.ToLower(strings.TrimSpace(*input.DeploymentMode))
	}
	baseURL := existing.BaseURL
	if input.BaseURL != nil {
		baseURL = strings.TrimRight(strings.TrimSpace(*input.BaseURL), "/")
	}
	endpointPath := existing.EndpointPath
	if input.EndpointPath != nil {
		endpointPath = strings.TrimSpace(*input.EndpointPath)
	}
	fallback := existing.FallbackPolicy
	if input.FallbackPolicy != nil && strings.TrimSpace(*input.FallbackPolicy) != "" {
		fallback = strings.ToLower(strings.TrimSpace(*input.FallbackPolicy))
	}
	timeout := existing.TimeoutSeconds
	if input.TimeoutSeconds != nil {
		timeout = *input.TimeoutSeconds
	}
	if err := validateParserEngineFields(provider, mode, baseURL, fallback, timeout); err != nil {
		return ParserEngineRecord{}, err
	}

	var encArg interface{}
	if prevEnc != "" {
		encArg = prevEnc
	}
	masked := existing.APIKeyMasked
	if input.ClearAPIKey {
		encArg = nil
		masked = ""
	} else if input.APIKey != nil && strings.TrimSpace(*input.APIKey) != "" {
		rawKey := strings.TrimSpace(*input.APIKey)
		enc, eErr := EncryptModelAPIKey(adminSecretKey, rawKey)
		if eErr != nil {
			return ParserEngineRecord{}, fmt.Errorf("encrypt parser api_key: %w", eErr)
		}
		encArg = enc
		masked = MaskModelAPIKey(rawKey)
	}

	exts := existing.SupportedExtensions
	if input.HasExtensions {
		exts = normalizeParserExtensionsList(input.SupportedExtensions)
	}
	extsBytes, _ := json.Marshal(exts)
	extra := existing.ExtraConfig
	if input.HasExtraConfig && input.ExtraConfig != nil {
		extra = input.ExtraConfig
	}
	extraBytes, _ := json.Marshal(extra)
	enabled := existing.IsEnabled
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	var actorArg interface{}
	if input.ActorID != nil {
		actorArg = *input.ActorID
	}

	row := c.db.QueryRowContext(
		ctx,
		`UPDATE admin_parser_engines
		 SET name = $1, provider = $2, deployment_mode = $3, base_url = $4, endpoint_path = $5,
		     api_key_encrypted = $6, api_key_masked = $7, supported_extensions_json = $8,
		     fallback_policy = $9, timeout_seconds = $10, extra_config_json = $11,
		     is_enabled = $12, updated_by = $13, updated_at = $14
		 WHERE engine_uid = $15 AND deleted_at IS NULL
		 RETURNING `+parserEngineSelectColumns,
		name, provider, mode, baseURL, endpointPath, encArg, masked, string(extsBytes),
		fallback, timeout, string(extraBytes), enabled, actorArg, time.Now().UTC(), existing.EngineUID,
	)
	rec, _, err := scanParserEngineRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return ParserEngineRecord{}, ErrParserEngineConflict
		}
		return ParserEngineRecord{}, err
	}
	return rec, nil
}

func (c *Client) SetDefaultParserEngine(ctx context.Context, engineUID string) (ParserEngineRecord, error) {
	if c == nil || c.db == nil {
		return ParserEngineRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ParserEngineRecord{}, err
	}
	uid := strings.TrimSpace(engineUID)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ParserEngineRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM admin_parser_engines WHERE engine_uid = $1 AND deleted_at IS NULL`, uid).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return ParserEngineRecord{}, ErrParserEngineNotFound
	} else if err != nil {
		return ParserEngineRecord{}, err
	}

	now := time.Now().UTC()
	if _, err := tx.ExecContext(ctx, `UPDATE admin_parser_engines SET is_default = FALSE, updated_at = $1 WHERE is_default = TRUE AND deleted_at IS NULL`, now); err != nil {
		return ParserEngineRecord{}, err
	}
	row := tx.QueryRowContext(
		ctx,
		`UPDATE admin_parser_engines SET is_default = TRUE, is_enabled = TRUE, updated_at = $1 WHERE engine_uid = $2 AND deleted_at IS NULL RETURNING `+parserEngineSelectColumns,
		now, uid,
	)
	rec, _, err := scanParserEngineRow(row)
	if err != nil {
		return ParserEngineRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return ParserEngineRecord{}, err
	}
	return rec, nil
}

func (c *Client) SoftDeleteParserEngine(ctx context.Context, engineUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	rec, _, err := c.getParserEngineInternal(ctx, engineUID)
	if err != nil {
		return err
	}
	if rec.IsBuiltin {
		return ErrBuiltinEngineProtected
	}
	now := time.Now().UTC()
	_, err = c.db.ExecContext(
		ctx,
		`UPDATE admin_parser_engines SET deleted_at = $1, is_default = FALSE, updated_at = $1 WHERE engine_uid = $2 AND deleted_at IS NULL`,
		now, rec.EngineUID,
	)
	return err
}

func (c *Client) UpdateParserEngineHealth(ctx context.Context, engineUID string, status string, version string, healthErr string) (ParserEngineRecord, error) {
	if c == nil || c.db == nil {
		return ParserEngineRecord{}, errors.New("admin store is not initialized")
	}
	st := strings.ToLower(strings.TrimSpace(status))
	if _, ok := allowedHealthStatuses[st]; !ok {
		st = "error"
	}
	var verArg, errArg interface{}
	if strings.TrimSpace(version) != "" {
		verArg = strings.TrimSpace(version)
	}
	if strings.TrimSpace(healthErr) != "" {
		errArg = strings.TrimSpace(healthErr)
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE admin_parser_engines
		 SET last_health_status = $1, last_health_version = $2, last_health_checked_at = $3,
		     last_health_error = $4, updated_at = $3
		 WHERE engine_uid = $5 AND deleted_at IS NULL
		 RETURNING `+parserEngineSelectColumns,
		st, verArg, now, errArg, strings.TrimSpace(engineUID),
	)
	rec, _, err := scanParserEngineRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ParserEngineRecord{}, ErrParserEngineNotFound
	}
	return rec, err
}
