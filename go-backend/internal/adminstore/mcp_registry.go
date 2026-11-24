package adminstore

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	ErrMCPServerNotFound = errors.New("mcp server not found")
	ErrMCPServerConflict = errors.New("mcp server already exists")
	ErrMCPToolNotFound   = errors.New("mcp tool not found")
	ErrMCPStdioDisabled  = errors.New("stdio transport is disabled")
)

var reMCPUIDCanonical = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

const (
	mcpApprovalKDFPrefix   = "graphinsight:mcp-approval:hmac:v1:"
	mcpApprovalTokenPrefix = "mcpapp.v1."
)

var allowedMCPTransports = map[string]struct{}{
	"sse":             {},
	"streamable_http": {},
	"stdio":           {},
}

var allowedMCPPermissionModes = map[string]struct{}{
	"read_only":            {},
	"confirm_before_write": {},
	"auto":                 {},
}

type MCPValidationError struct {
	Code    string
	Message string
}

func (e *MCPValidationError) Error() string {
	return e.Message
}

type MCPServerItem struct {
	ID                int64             `json:"id"`
	ServerUID         string            `json:"server_uid"`
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	Transport         string            `json:"transport"`
	EndpointURL       string            `json:"endpoint_url"`
	Command           []string          `json:"command"`
	AuthHeadersMasked map[string]string `json:"auth_headers_masked"`
	HasAuthHeaders    bool              `json:"has_auth_headers"`
	IsEnabled         bool              `json:"is_enabled"`
	TimeoutSeconds    int               `json:"timeout_seconds"`
	AllowPrivateHosts bool              `json:"allow_private_hosts"`
	LastSyncStatus    *string           `json:"last_sync_status,omitempty"`
	LastSyncError     *string           `json:"last_sync_error,omitempty"`
	LastSyncedAt      *string           `json:"last_synced_at,omitempty"`
	CreatedBy         *int64            `json:"created_by,omitempty"`
	UpdatedBy         *int64            `json:"updated_by,omitempty"`
	CreatedAt         string            `json:"created_at"`
	UpdatedAt         string            `json:"updated_at"`
}

type MCPToolItem struct {
	ID             int64                  `json:"id"`
	ToolUID        string                 `json:"tool_uid"`
	ServerID       int64                  `json:"server_id"`
	ServerUID      string                 `json:"server_uid"`
	ToolName       string                 `json:"tool_name"`
	Description    string                 `json:"description"`
	InputSchema    map[string]interface{} `json:"input_schema"`
	PermissionMode string                 `json:"permission_mode"`
	IsEnabled      bool                   `json:"is_enabled"`
	CreatedAt      string                 `json:"created_at"`
	UpdatedAt      string                 `json:"updated_at"`
}

type MCPServerProbeTarget struct {
	ServerUID         string
	Name              string
	Transport         string
	EndpointURL       string
	AuthHeaders       map[string]string
	TimeoutSeconds    int
	AllowPrivateHosts bool
	IsEnabled         bool
}

type MCPServerCreateRequest struct {
	ServerUID         string            `json:"server_uid"`
	Name              string            `json:"name"`
	Description       string            `json:"description"`
	Transport         string            `json:"transport"`
	EndpointURL       string            `json:"endpoint_url"`
	Command           []string          `json:"command"`
	AuthHeaders       map[string]string `json:"auth_headers"`
	IsEnabled         *bool             `json:"is_enabled"`
	TimeoutSeconds    *int              `json:"timeout_seconds"`
	AllowPrivateHosts *bool             `json:"allow_private_hosts"`
}

type MCPServerUpdateRequest struct {
	Name              *string           `json:"name"`
	Description       *string           `json:"description"`
	Transport         *string           `json:"transport"`
	EndpointURL       *string           `json:"endpoint_url"`
	Command           []string          `json:"command"`
	HasCommand        bool              `json:"-"`
	AuthHeaders       map[string]string `json:"auth_headers"`
	ClearAuthHeaders  bool              `json:"clear_auth_headers"`
	IsEnabled         *bool             `json:"is_enabled"`
	TimeoutSeconds    *int              `json:"timeout_seconds"`
	AllowPrivateHosts *bool             `json:"allow_private_hosts"`
}

type MCPDiscoveredToolInput struct {
	ToolName    string                 `json:"name"`
	Description string                 `json:"description"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

type MCPDiscoveryRecordUpdate struct {
	SyncStatus string
	SyncError  string
	Tools      []MCPDiscoveredToolInput
	SyncedAt   time.Time
}

type MCPToolUpdateRequest struct {
	PermissionMode *string `json:"permission_mode"`
	IsEnabled      *bool   `json:"is_enabled"`
}

type MCPApprovalRequest struct {
	ServerUID  string                 `json:"server_uid"`
	ToolName   string                 `json:"tool_name"`
	Arguments  map[string]interface{} `json:"arguments"`
	ArgsDigest string                 `json:"args_digest"`
	Decision   string                 `json:"decision"`
	Reason     string                 `json:"reason"`
	TTLSeconds int                    `json:"ttl_seconds"`
}

type MCPApprovalResponse struct {
	Decision      string `json:"decision"`
	ServerUID     string `json:"server_uid"`
	ToolName      string `json:"tool_name"`
	ArgsDigest    string `json:"args_digest"`
	ApprovalToken string `json:"approval_token,omitempty"`
	ExpiresAt     int64  `json:"expires_at,omitempty"`
}

const mcpServerSelectColumns = `
	id, server_uid, name, description, transport, endpoint_url, command_json,
	auth_headers_encrypted, auth_headers_masked_json, has_auth_headers, is_enabled,
	timeout_seconds, allow_private_hosts, last_sync_status, last_sync_error, last_synced_at,
	created_by, updated_by, created_at, updated_at
`

const mcpToolSelectColumns = `
	id, tool_uid, server_id, server_uid, tool_name, description, input_schema_json,
	permission_mode, is_enabled, created_at, updated_at
`

func generateMCPUID(prefix string) string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UTC().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(raw[:])
}

func NormalizeMCPTransport(raw string) (string, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := allowedMCPTransports[t]; !ok {
		return "", &MCPValidationError{
			Code:    "INVALID_MCP_CONFIG",
			Message: "transport must be one of sse, streamable_http, stdio",
		}
	}
	return t, nil
}

func NormalizeMCPPermissionMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if _, ok := allowedMCPPermissionModes[m]; !ok {
		return "", &MCPValidationError{
			Code:    "INVALID_MCP_TOOL_CONFIG",
			Message: "permission_mode must be one of read_only, confirm_before_write, auto",
		}
	}
	return m, nil
}

func sanitizeAuthHeadersMap(raw map[string]string) (map[string]string, []string) {
	clean := make(map[string]string)
	secrets := make([]string, 0)
	for k, v := range raw {
		hk := strings.TrimSpace(k)
		hv := strings.TrimSpace(v)
		if hk == "" || hv == "" {
			continue
		}
		clean[hk] = hv
		secrets = append(secrets, hv)
	}
	return clean, secrets
}

func maskHeadersMap(headers map[string]string) map[string]string {
	masked := make(map[string]string, len(headers))
	for k, v := range headers {
		masked[k] = MaskModelAPIKey(v)
	}
	return masked
}

func decodeMaskedHeadersMap(raw string) map[string]string {
	out := make(map[string]string)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return map[string]string{}
	}
	return out
}

func canonicalJSONNoEscape(v interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func ComputeMCPArgsSHA256(args map[string]interface{}) (string, error) {
	if args == nil {
		args = map[string]interface{}{}
	}
	raw, err := canonicalJSONNoEscape(args)
	if err != nil {
		return "", fmt.Errorf("canonicalize mcp args: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func IssueMCPApprovalToken(adminSecretKey string, principalID int64, serverUID string, toolName string, argsDigest string, ttlSeconds int) (string, int64, error) {
	trimmedSecret := strings.TrimSpace(adminSecretKey)
	if trimmedSecret == "" {
		return "", 0, ErrModelCryptoUnavailable
	}
	if ttlSeconds <= 0 {
		ttlSeconds = 300
	}
	if ttlSeconds > 3600 {
		ttlSeconds = 3600
	}
	exp := time.Now().UTC().Unix() + int64(ttlSeconds)
	var jtiBytes [8]byte
	if _, err := rand.Read(jtiBytes[:]); err != nil {
		return "", 0, fmt.Errorf("generate jti: %w", err)
	}
	payload := map[string]interface{}{
		"args_sha256":  strings.ToLower(strings.TrimSpace(argsDigest)),
		"exp":          exp,
		"jti":          hex.EncodeToString(jtiBytes[:]),
		"principal_id": principalID,
		"server_uid":   strings.TrimSpace(serverUID),
		"tool_name":    strings.TrimSpace(toolName),
	}
	payloadJSON, err := canonicalJSONNoEscape(payload)
	if err != nil {
		return "", 0, fmt.Errorf("encode approval payload: %w", err)
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)
	keySum := sha256.Sum256([]byte(mcpApprovalKDFPrefix + trimmedSecret))
	mac := hmac.New(sha256.New, keySum[:])
	_, _ = mac.Write([]byte(payloadB64))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return mcpApprovalTokenPrefix + payloadB64 + "." + sigB64, exp, nil
}

func scanMCPServerRow(scanner interface{ Scan(dest ...interface{}) error }) (MCPServerItem, string, error) {
	var (
		item       MCPServerItem
		cmdJSON    string
		encHeaders string
		maskedJSON string
		syncStatus sql.NullString
		syncError  sql.NullString
		syncedAt   sql.NullTime
		createdBy  sql.NullInt64
		updatedBy  sql.NullInt64
		createdAt  time.Time
		updatedAt  time.Time
	)
	err := scanner.Scan(
		&item.ID,
		&item.ServerUID,
		&item.Name,
		&item.Description,
		&item.Transport,
		&item.EndpointURL,
		&cmdJSON,
		&encHeaders,
		&maskedJSON,
		&item.HasAuthHeaders,
		&item.IsEnabled,
		&item.TimeoutSeconds,
		&item.AllowPrivateHosts,
		&syncStatus,
		&syncError,
		&syncedAt,
		&createdBy,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return MCPServerItem{}, "", err
	}
	item.Command = decodeStringListJSON(cmdJSON)
	item.AuthHeadersMasked = decodeMaskedHeadersMap(maskedJSON)
	if syncStatus.Valid {
		v := syncStatus.String
		item.LastSyncStatus = &v
	}
	if syncError.Valid {
		v := syncError.String
		item.LastSyncError = &v
	}
	if syncedAt.Valid {
		v := syncedAt.Time.UTC().Format(time.RFC3339)
		item.LastSyncedAt = &v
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
	return item, encHeaders, nil
}

func scanMCPToolRow(scanner interface{ Scan(dest ...interface{}) error }) (MCPToolItem, error) {
	var (
		item       MCPToolItem
		schemaJSON string
		createdAt  time.Time
		updatedAt  time.Time
	)
	err := scanner.Scan(
		&item.ID,
		&item.ToolUID,
		&item.ServerID,
		&item.ServerUID,
		&item.ToolName,
		&item.Description,
		&schemaJSON,
		&item.PermissionMode,
		&item.IsEnabled,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return MCPToolItem{}, err
	}
	item.InputSchema = decodeExtraConfig(schemaJSON)
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, nil
}

func insertMCPAuditLogTx(ctx context.Context, tx *sql.Tx, action string, resource string, resourceID string, meta ModelAuditContext, redactedDetails map[string]interface{}) error {
	encoded, err := json.Marshal(redactedDetails)
	if err != nil {
		return fmt.Errorf("encode mcp audit log details: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id, operator_id, trace_id, action, resource, resource_id,
			details, ip_address, user_agent, status
		) VALUES ($1, $1, $2, $3, $4, $5, $6, $7, $8, 'success')
	`, meta.ActorID, meta.TraceID, action, resource, resourceID, string(encoded), meta.IPAddress, meta.UserAgent)
	if err != nil {
		return fmt.Errorf("insert mcp audit log: %w", err)
	}
	return nil
}

func (c *Client) ListMCPServers(ctx context.Context) ([]MCPServerItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(ctx, `SELECT `+mcpServerSelectColumns+` FROM mcp_servers ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query mcp_servers: %w", err)
	}
	defer rows.Close()
	items := make([]MCPServerItem, 0)
	for rows.Next() {
		item, _, scanErr := scanMCPServerRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan mcp_servers: %w", scanErr)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (c *Client) GetMCPServer(ctx context.Context, serverUID string) (MCPServerItem, error) {
	if c == nil || c.db == nil {
		return MCPServerItem{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return MCPServerItem{}, ErrMCPServerNotFound
	}
	row := c.db.QueryRowContext(ctx, `SELECT `+mcpServerSelectColumns+` FROM mcp_servers WHERE server_uid = $1`, uid)
	item, _, err := scanMCPServerRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPServerItem{}, ErrMCPServerNotFound
	}
	if err != nil {
		return MCPServerItem{}, fmt.Errorf("get mcp server: %w", err)
	}
	return item, nil
}

func (c *Client) GetMCPServerProbeTarget(ctx context.Context, serverUID string) (MCPServerProbeTarget, error) {
	if c == nil || c.db == nil {
		return MCPServerProbeTarget{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return MCPServerProbeTarget{}, ErrMCPServerNotFound
	}
	row := c.db.QueryRowContext(ctx, `SELECT `+mcpServerSelectColumns+` FROM mcp_servers WHERE server_uid = $1`, uid)
	item, encHeaders, err := scanMCPServerRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPServerProbeTarget{}, ErrMCPServerNotFound
	}
	if err != nil {
		return MCPServerProbeTarget{}, fmt.Errorf("get mcp probe target: %w", err)
	}
	headers := make(map[string]string)
	if strings.TrimSpace(encHeaders) != "" {
		plainJSON, decErr := DecryptModelAPIKey(c.adminSecretKey, encHeaders)
		if decErr != nil {
			return MCPServerProbeTarget{}, decErr
		}
		if err := json.Unmarshal([]byte(plainJSON), &headers); err != nil {
			return MCPServerProbeTarget{}, fmt.Errorf("decode mcp auth headers: %w", err)
		}
	}
	return MCPServerProbeTarget{
		ServerUID:         item.ServerUID,
		Name:              item.Name,
		Transport:         item.Transport,
		EndpointURL:       item.EndpointURL,
		AuthHeaders:       headers,
		TimeoutSeconds:    item.TimeoutSeconds,
		AllowPrivateHosts: item.AllowPrivateHosts,
		IsEnabled:         item.IsEnabled,
	}, nil
}

func (c *Client) ListMCPToolsByServer(ctx context.Context, serverUID string) ([]MCPToolItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return nil, ErrMCPServerNotFound
	}
	var exists bool
	if err := c.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM mcp_servers WHERE server_uid = $1)`, uid).Scan(&exists); err != nil {
		return nil, fmt.Errorf("check mcp server exists: %w", err)
	}
	if !exists {
		return nil, ErrMCPServerNotFound
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT `+mcpToolSelectColumns+` FROM mcp_tools WHERE server_uid = $1 ORDER BY tool_name ASC
	`, uid)
	if err != nil {
		return nil, fmt.Errorf("query mcp_tools: %w", err)
	}
	defer rows.Close()
	items := make([]MCPToolItem, 0)
	for rows.Next() {
		item, scanErr := scanMCPToolRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan mcp_tools: %w", scanErr)
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (c *Client) CreateMCPServerWithAudit(ctx context.Context, req MCPServerCreateRequest, meta ModelAuditContext, allowStdio bool) (MCPServerItem, error) {
	if c == nil || c.db == nil {
		return MCPServerItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return MCPServerItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(req.ServerUID))
	if uid == "" {
		uid = generateMCPUID("mcp")
	} else if !reMCPUIDCanonical.MatchString(uid) {
		return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "server_uid must match ^[a-z0-9][a-z0-9_-]{1,62}$"}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 128 {
		return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "name must be 1..128 characters"}
	}
	transport, err := NormalizeMCPTransport(req.Transport)
	if err != nil {
		return MCPServerItem{}, err
	}
	if transport == "stdio" && !allowStdio {
		return MCPServerItem{}, ErrMCPStdioDisabled
	}
	endpointURL := strings.TrimSpace(req.EndpointURL)
	if transport != "stdio" {
		endpointURL, err = ValidateModelBaseURL(endpointURL, true)
		if err != nil {
			return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: err.Error()}
		}
	}
	_, cmdJSON, err := normalizeAgentStringList(req.Command)
	if err != nil {
		return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "invalid command array"}
	}
	timeoutSec := 15
	if req.TimeoutSeconds != nil {
		timeoutSec = *req.TimeoutSeconds
	}
	if timeoutSec < 1 || timeoutSec > 60 {
		return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "timeout_seconds must be 1..60"}
	}
	allowPrivate := false
	if req.AllowPrivateHosts != nil {
		allowPrivate = *req.AllowPrivateHosts
	}
	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}

	cleanHeaders, headerSecrets := sanitizeAuthHeadersMap(req.AuthHeaders)
	encHeaders := ""
	maskedJSON := "{}"
	hasHeaders := len(cleanHeaders) > 0
	if hasHeaders {
		rawHdr, _ := json.Marshal(cleanHeaders)
		encHeaders, err = EncryptModelAPIKey(c.adminSecretKey, string(rawHdr))
		if err != nil {
			return MCPServerItem{}, err
		}
		rawMasked, _ := json.Marshal(maskHeadersMap(cleanHeaders))
		maskedJSON = string(rawMasked)
	}

	redactor := c.NewRequestRedactor(headerSecrets...)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPServerItem{}, fmt.Errorf("begin create mcp server tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return MCPServerItem{}, err
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO mcp_servers (
			server_uid, name, description, transport, endpoint_url, command_json,
			auth_headers_encrypted, auth_headers_masked_json, has_auth_headers,
			is_enabled, timeout_seconds, allow_private_hosts, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $13)
		RETURNING `+mcpServerSelectColumns,
		uid, name, strings.TrimSpace(req.Description), transport, endpointURL, cmdJSON,
		encHeaders, maskedJSON, hasHeaders, isEnabled, timeoutSec, allowPrivate, meta.ActorID,
	)
	created, _, err := scanMCPServerRow(row)
	if err != nil {
		if isPGUniqueViolation(err) {
			return MCPServerItem{}, ErrMCPServerConflict
		}
		return MCPServerItem{}, fmt.Errorf("insert mcp_servers: %w", err)
	}

	details := redactor.RedactDetails(map[string]interface{}{
		"server_uid":          created.ServerUID,
		"transport":           created.Transport,
		"is_enabled":          created.IsEnabled,
		"timeout_seconds":     created.TimeoutSeconds,
		"allow_private_hosts": created.AllowPrivateHosts,
		"has_auth_headers":    created.HasAuthHeaders,
	})
	if err := insertMCPAuditLogTx(ctx, tx, "mcp_server_created", "mcp_server", created.ServerUID, meta, details); err != nil {
		return MCPServerItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-srv-c-" + randomAuditHex16()
	}
	resID := created.ServerUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "mcp_server_created",
		Resource:         "mcp_server",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return MCPServerItem{}, err
	}
	if err := tx.Commit(); err != nil {
		if isPGUniqueViolation(err) {
			return MCPServerItem{}, ErrMCPServerConflict
		}
		return MCPServerItem{}, fmt.Errorf("commit create mcp server tx: %w", err)
	}
	return created, nil
}

func (c *Client) UpdateMCPServerWithAudit(ctx context.Context, serverUID string, req MCPServerUpdateRequest, meta ModelAuditContext, allowStdio bool) (MCPServerItem, error) {
	if c == nil || c.db == nil {
		return MCPServerItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return MCPServerItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return MCPServerItem{}, ErrMCPServerNotFound
	}

	_, newSecrets := sanitizeAuthHeadersMap(req.AuthHeaders)
	redactor := c.NewRequestRedactor(newSecrets...)

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPServerItem{}, fmt.Errorf("begin update mcp server tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return MCPServerItem{}, err
	}
	curRow := tx.QueryRowContext(ctx, `
		SELECT `+mcpServerSelectColumns+` FROM mcp_servers WHERE server_uid = $1 ORDER BY id ASC FOR UPDATE
	`, uid)
	cur, encHeaders, err := scanMCPServerRow(curRow)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPServerItem{}, ErrMCPServerNotFound
	}
	if err != nil {
		return MCPServerItem{}, fmt.Errorf("lock mcp server: %w", err)
	}

	name := cur.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 128 {
			return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "name must be 1..128 characters"}
		}
	}
	desc := cur.Description
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	transport := cur.Transport
	if req.Transport != nil {
		transport, err = NormalizeMCPTransport(*req.Transport)
		if err != nil {
			return MCPServerItem{}, err
		}
		if transport == "stdio" && !allowStdio {
			return MCPServerItem{}, ErrMCPStdioDisabled
		}
	}
	endpointURL := cur.EndpointURL
	if req.EndpointURL != nil {
		endpointURL = strings.TrimSpace(*req.EndpointURL)
	}
	if transport != "stdio" {
		endpointURL, err = ValidateModelBaseURL(endpointURL, true)
		if err != nil {
			return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: err.Error()}
		}
	}
	cmdList := cur.Command
	if req.HasCommand {
		cmdList = req.Command
	}
	_, cmdJSON, err := normalizeAgentStringList(cmdList)
	if err != nil {
		return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "invalid command array"}
	}
	isEnabled := cur.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	timeoutSec := cur.TimeoutSeconds
	if req.TimeoutSeconds != nil {
		timeoutSec = *req.TimeoutSeconds
		if timeoutSec < 1 || timeoutSec > 60 {
			return MCPServerItem{}, &MCPValidationError{Code: "INVALID_MCP_CONFIG", Message: "timeout_seconds must be 1..60"}
		}
	}
	allowPrivate := cur.AllowPrivateHosts
	if req.AllowPrivateHosts != nil {
		allowPrivate = *req.AllowPrivateHosts
	}

	hasHeaders := cur.HasAuthHeaders
	maskedJSONBytes, _ := json.Marshal(cur.AuthHeadersMasked)
	maskedJSON := string(maskedJSONBytes)

	if req.ClearAuthHeaders {
		encHeaders = ""
		maskedJSON = "{}"
		hasHeaders = false
	} else if req.AuthHeaders != nil {
		existingPlain := make(map[string]string)
		if strings.TrimSpace(encHeaders) != "" {
			if plainJSON, decErr := DecryptModelAPIKey(c.adminSecretKey, encHeaders); decErr == nil {
				_ = json.Unmarshal([]byte(plainJSON), &existingPlain)
			}
		}
		merged := make(map[string]string)
		for k, v := range req.AuthHeaders {
			hk := strings.TrimSpace(k)
			hv := strings.TrimSpace(v)
			if hk == "" || hv == "" {
				continue
			}
			if curMasked, ok := cur.AuthHeadersMasked[hk]; ok && hv == curMasked {
				if prevVal, exists := existingPlain[hk]; exists {
					merged[hk] = prevVal
					continue
				}
			}
			merged[hk] = hv
		}
		if len(merged) == 0 {
			encHeaders = ""
			maskedJSON = "{}"
			hasHeaders = false
		} else {
			rawHdr, _ := json.Marshal(merged)
			encHeaders, err = EncryptModelAPIKey(c.adminSecretKey, string(rawHdr))
			if err != nil {
				return MCPServerItem{}, err
			}
			rawMasked, _ := json.Marshal(maskHeadersMap(merged))
			maskedJSON = string(rawMasked)
			hasHeaders = true
		}
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE mcp_servers
		SET name = $2,
			description = $3,
			transport = $4,
			endpoint_url = $5,
			command_json = $6,
			auth_headers_encrypted = $7,
			auth_headers_masked_json = $8,
			has_auth_headers = $9,
			is_enabled = $10,
			timeout_seconds = $11,
			allow_private_hosts = $12,
			updated_by = $13,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+mcpServerSelectColumns,
		cur.ID, name, desc, transport, endpointURL, cmdJSON,
		encHeaders, maskedJSON, hasHeaders, isEnabled, timeoutSec, allowPrivate, meta.ActorID,
	)
	updated, _, err := scanMCPServerRow(updRow)
	if err != nil {
		return MCPServerItem{}, fmt.Errorf("update mcp_servers: %w", err)
	}

	details := redactor.RedactDetails(map[string]interface{}{
		"server_uid":          updated.ServerUID,
		"transport":           updated.Transport,
		"is_enabled":          updated.IsEnabled,
		"allow_private_hosts": updated.AllowPrivateHosts,
		"has_auth_headers":    updated.HasAuthHeaders,
	})
	if err := insertMCPAuditLogTx(ctx, tx, "mcp_server_updated", "mcp_server", updated.ServerUID, meta, details); err != nil {
		return MCPServerItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-srv-u-" + randomAuditHex16()
	}
	resID := updated.ServerUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "mcp_server_updated",
		Resource:         "mcp_server",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return MCPServerItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return MCPServerItem{}, fmt.Errorf("commit update mcp server tx: %w", err)
	}
	return updated, nil
}

func (c *Client) DeleteMCPServerWithAudit(ctx context.Context, serverUID string, meta ModelAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return ErrMCPServerNotFound
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete mcp server tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)
	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return err
	}
	var id int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM mcp_servers WHERE server_uid = $1 ORDER BY id ASC FOR UPDATE`, uid).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMCPServerNotFound
	}
	if err != nil {
		return fmt.Errorf("lock mcp server for delete: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM mcp_servers WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete mcp server: %w", err)
	}
	details := map[string]interface{}{"server_uid": uid}
	if err := insertMCPAuditLogTx(ctx, tx, "mcp_server_deleted", "mcp_server", uid, meta, details); err != nil {
		return err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-srv-d-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "mcp_server_deleted",
		Resource:         "mcp_server",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	return tx.Commit()
}

func (c *Client) RecordMCPDiscoveryWithAudit(ctx context.Context, serverUID string, upd MCPDiscoveryRecordUpdate, meta ModelAuditContext) (MCPServerItem, []MCPToolItem, error) {
	if c == nil || c.db == nil {
		return MCPServerItem{}, nil, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return MCPServerItem{}, nil, err
	}
	uid := strings.ToLower(strings.TrimSpace(serverUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return MCPServerItem{}, nil, ErrMCPServerNotFound
	}
	syncStatus := strings.ToLower(strings.TrimSpace(upd.SyncStatus))
	switch syncStatus {
	case "success", "failed", "timeout", "unreachable":
	default:
		syncStatus = "failed"
	}
	syncedAt := upd.SyncedAt.UTC()
	if syncedAt.IsZero() {
		syncedAt = time.Now().UTC()
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPServerItem{}, nil, fmt.Errorf("begin mcp discovery tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)
	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return MCPServerItem{}, nil, err
	}

	var serverID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM mcp_servers WHERE server_uid = $1 ORDER BY id ASC FOR UPDATE`, uid).Scan(&serverID)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPServerItem{}, nil, ErrMCPServerNotFound
	}
	if err != nil {
		return MCPServerItem{}, nil, fmt.Errorf("lock mcp server for discovery: %w", err)
	}

	var syncErrArg interface{}
	if strings.TrimSpace(upd.SyncError) != "" {
		syncErrArg = strings.TrimSpace(upd.SyncError)
	}
	srvRow := tx.QueryRowContext(ctx, `
		UPDATE mcp_servers
		SET last_sync_status = $2,
			last_sync_error = $3,
			last_synced_at = $4,
			updated_by = $5,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+mcpServerSelectColumns,
		serverID, syncStatus, syncErrArg, syncedAt, meta.ActorID,
	)
	updatedServer, _, err := scanMCPServerRow(srvRow)
	if err != nil {
		return MCPServerItem{}, nil, fmt.Errorf("update mcp_servers sync status: %w", err)
	}

	upsertedTools := make([]MCPToolItem, 0, len(upd.Tools))
	if syncStatus == "success" {
		for _, t := range upd.Tools {
			tname := strings.TrimSpace(t.ToolName)
			if tname == "" || len(tname) > 128 {
				continue
			}
			_, schemaJSON, _ := ValidateModelExtraConfig(t.InputSchema)
			tuid := generateMCPUID("mcpt")
			tRow := tx.QueryRowContext(ctx, `
				INSERT INTO mcp_tools (
					tool_uid, server_id, server_uid, tool_name, description, input_schema_json, permission_mode, is_enabled
				) VALUES ($1, $2, $3, $4, $5, $6, 'read_only', TRUE)
				ON CONFLICT (server_id, tool_name) DO UPDATE SET
					description = EXCLUDED.description,
					input_schema_json = EXCLUDED.input_schema_json,
					updated_at = CURRENT_TIMESTAMP
				RETURNING `+mcpToolSelectColumns,
				tuid, serverID, uid, tname, strings.TrimSpace(t.Description), schemaJSON,
			)
			tItem, scanErr := scanMCPToolRow(tRow)
			if scanErr != nil {
				return MCPServerItem{}, nil, fmt.Errorf("upsert mcp_tool %s: %w", tname, scanErr)
			}
			upsertedTools = append(upsertedTools, tItem)
		}
	}

	details := c.NewRequestRedactor().RedactDetails(map[string]interface{}{
		"server_uid":       uid,
		"sync_status":      syncStatus,
		"discovered_count": len(upsertedTools),
		"sync_error":       upd.SyncError,
	})
	if err := insertMCPAuditLogTx(ctx, tx, "mcp_tools_discovered", "mcp_server", uid, meta, details); err != nil {
		return MCPServerItem{}, nil, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-disc-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "mcp_tools_discovered",
		Resource:         "mcp_server",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return MCPServerItem{}, nil, err
	}
	if err := tx.Commit(); err != nil {
		return MCPServerItem{}, nil, fmt.Errorf("commit mcp discovery tx: %w", err)
	}
	return updatedServer, upsertedTools, nil
}

func (c *Client) UpdateMCPToolWithAudit(ctx context.Context, toolUID string, req MCPToolUpdateRequest, meta ModelAuditContext) (MCPToolItem, error) {
	if c == nil || c.db == nil {
		return MCPToolItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return MCPToolItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(toolUID))
	if !reMCPUIDCanonical.MatchString(uid) {
		return MCPToolItem{}, ErrMCPToolNotFound
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPToolItem{}, fmt.Errorf("begin update mcp tool tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)
	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return MCPToolItem{}, err
	}

	curRow := tx.QueryRowContext(ctx, `SELECT `+mcpToolSelectColumns+` FROM mcp_tools WHERE tool_uid = $1 ORDER BY id ASC FOR UPDATE`, uid)
	cur, err := scanMCPToolRow(curRow)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPToolItem{}, ErrMCPToolNotFound
	}
	if err != nil {
		return MCPToolItem{}, fmt.Errorf("lock mcp tool: %w", err)
	}

	permMode := cur.PermissionMode
	if req.PermissionMode != nil {
		permMode, err = NormalizeMCPPermissionMode(*req.PermissionMode)
		if err != nil {
			return MCPToolItem{}, err
		}
	}
	isEnabled := cur.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE mcp_tools
		SET permission_mode = $2,
			is_enabled = $3,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+mcpToolSelectColumns,
		cur.ID, permMode, isEnabled,
	)
	updated, err := scanMCPToolRow(updRow)
	if err != nil {
		return MCPToolItem{}, fmt.Errorf("update mcp_tools: %w", err)
	}

	details := map[string]interface{}{
		"tool_uid":        updated.ToolUID,
		"server_uid":      updated.ServerUID,
		"tool_name":       updated.ToolName,
		"permission_mode": updated.PermissionMode,
		"is_enabled":      updated.IsEnabled,
	}
	if err := insertMCPAuditLogTx(ctx, tx, "mcp_tool_updated", "mcp_tool", updated.ToolUID, meta, details); err != nil {
		return MCPToolItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-tool-u-" + randomAuditHex16()
	}
	resID := updated.ToolUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "mcp_tool_updated",
		Resource:         "mcp_tool",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return MCPToolItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return MCPToolItem{}, fmt.Errorf("commit update mcp tool tx: %w", err)
	}
	return updated, nil
}

func (c *Client) ApproveMCPToolCallWithAudit(ctx context.Context, req MCPApprovalRequest, meta ModelAuditContext) (MCPApprovalResponse, error) {
	if c == nil || c.db == nil {
		return MCPApprovalResponse{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return MCPApprovalResponse{}, err
	}
	serverUID := strings.ToLower(strings.TrimSpace(req.ServerUID))
	toolName := strings.TrimSpace(req.ToolName)
	if !reMCPUIDCanonical.MatchString(serverUID) || toolName == "" {
		return MCPApprovalResponse{}, &MCPValidationError{Code: "INVALID_MCP_APPROVAL", Message: "valid server_uid and tool_name are required"}
	}
	decision := strings.ToLower(strings.TrimSpace(req.Decision))
	if decision != "approve" && decision != "reject" {
		return MCPApprovalResponse{}, &MCPValidationError{Code: "INVALID_MCP_APPROVAL", Message: "decision must be approve or reject"}
	}
	argsDigest := strings.ToLower(strings.TrimSpace(req.ArgsDigest))
	if argsDigest == "" {
		var err error
		argsDigest, err = ComputeMCPArgsSHA256(req.Arguments)
		if err != nil {
			return MCPApprovalResponse{}, &MCPValidationError{Code: "INVALID_MCP_APPROVAL", Message: "failed to hash arguments"}
		}
	} else if len(argsDigest) != 64 {
		return MCPApprovalResponse{}, &MCPValidationError{Code: "INVALID_MCP_APPROVAL", Message: "args_digest must be a 64-char sha256 hex"}
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return MCPApprovalResponse{}, fmt.Errorf("begin approve mcp tool call tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)
	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return MCPApprovalResponse{}, err
	}

	var toolUID string
	var permMode string
	var toolEnabled bool
	var srvEnabled bool
	err = tx.QueryRowContext(ctx, `
		SELECT t.tool_uid, t.permission_mode, t.is_enabled, s.is_enabled
		FROM mcp_tools t
		JOIN mcp_servers s ON t.server_id = s.id
		WHERE s.server_uid = $1 AND t.tool_name = $2
		ORDER BY t.id ASC
		FOR UPDATE
	`, serverUID, toolName).Scan(&toolUID, &permMode, &toolEnabled, &srvEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return MCPApprovalResponse{}, ErrMCPToolNotFound
	}
	if err != nil {
		return MCPApprovalResponse{}, fmt.Errorf("lock mcp tool for approval: %w", err)
	}
	if !toolEnabled || !srvEnabled {
		return MCPApprovalResponse{}, &MCPValidationError{Code: "MCP_TOOL_DISABLED", Message: "mcp server or tool is disabled"}
	}

	var principalID int64
	if meta.ActorID != nil {
		principalID = int64(*meta.ActorID)
	}

	resp := MCPApprovalResponse{
		Decision:   decision,
		ServerUID:  serverUID,
		ToolName:   toolName,
		ArgsDigest: argsDigest,
	}
	if decision == "approve" {
		tok, exp, tokErr := IssueMCPApprovalToken(c.adminSecretKey, principalID, serverUID, toolName, argsDigest, req.TTLSeconds)
		if tokErr != nil {
			return MCPApprovalResponse{}, tokErr
		}
		resp.ApprovalToken = tok
		resp.ExpiresAt = exp
	}

	action := "mcp_tool_call_approved"
	outcome := "success"
	if decision == "reject" {
		action = "mcp_tool_call_rejected"
		outcome = "rejected"
	}
	details := c.NewRequestRedactor(resp.ApprovalToken).RedactDetails(map[string]interface{}{
		"server_uid":      serverUID,
		"tool_uid":        toolUID,
		"tool_name":       toolName,
		"permission_mode": permMode,
		"args_digest":     argsDigest,
		"decision":        decision,
		"reason":          strings.TrimSpace(req.Reason),
	})
	if err := insertMCPAuditLogTx(ctx, tx, action, "mcp_tool", toolUID, meta, details); err != nil {
		return MCPApprovalResponse{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "mcp-appr-" + randomAuditHex16()
	}
	resID := toolUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           action,
		Resource:         "mcp_tool",
		ResourceID:       &resID,
		Outcome:          outcome,
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return MCPApprovalResponse{}, err
	}
	if err := tx.Commit(); err != nil {
		return MCPApprovalResponse{}, fmt.Errorf("commit mcp approval tx: %w", err)
	}
	return resp, nil
}
