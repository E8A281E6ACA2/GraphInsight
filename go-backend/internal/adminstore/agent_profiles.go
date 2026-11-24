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
)

var (
	ErrAgentNotFound         = errors.New("agent profile not found")
	ErrAgentConflict         = errors.New("agent profile already exists")
	ErrBuiltinAgentProtected = errors.New("builtin agent profile cannot be deleted")
)

var reAgentUIDCanonical = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

var AllowedAgentTools = []string{
	"search_kb",
	"read_doc",
	"list_docs",
	"query_graph",
	"nl2cypher",
	"web_search",
	"think",
	"plan",
	"ask_user",
	"review_history",
}

var allowedAgentToolSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(AllowedAgentTools))
	for _, t := range AllowedAgentTools {
		m[t] = struct{}{}
	}
	return m
}()

var allowedAgentModes = map[string]struct{}{
	"fast_qa":       {},
	"react":         {},
	"graph_analyst": {},
	"wiki_qa":       {},
	"custom":        {},
}

type AgentValidationError struct {
	Code    string
	Message string
}

func (e *AgentValidationError) Error() string {
	return e.Message
}

type AgentProfileItem struct {
	ID             int64                  `json:"id"`
	AgentUID       string                 `json:"agent_uid"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	Mode           string                 `json:"mode"`
	IsBuiltin      bool                   `json:"is_builtin"`
	IsEnabled      bool                   `json:"is_enabled"`
	ModelUID       *string                `json:"model_uid,omitempty"`
	SystemPrompt   string                 `json:"system_prompt"`
	PromptTemplate string                 `json:"prompt_template"`
	MaxIterations  int                    `json:"max_iterations"`
	Temperature    float64                `json:"temperature"`
	EnabledTools   []string               `json:"enabled_tools"`
	KBScopeIDs     []string               `json:"kb_scope_ids"`
	ExtraConfig    map[string]interface{} `json:"extra_config"`
	CreatedBy      *int64                 `json:"created_by,omitempty"`
	UpdatedBy      *int64                 `json:"updated_by,omitempty"`
	CreatedAt      string                 `json:"created_at"`
	UpdatedAt      string                 `json:"updated_at"`
}

type AgentProfileCreateRequest struct {
	AgentUID       string                 `json:"agent_uid"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description"`
	Mode           string                 `json:"mode"`
	IsEnabled      *bool                  `json:"is_enabled"`
	ModelUID       *string                `json:"model_uid"`
	SystemPrompt   string                 `json:"system_prompt"`
	PromptTemplate string                 `json:"prompt_template"`
	MaxIterations  *int                   `json:"max_iterations"`
	Temperature    *float64               `json:"temperature"`
	EnabledTools   []string               `json:"enabled_tools"`
	KBScopeIDs     []string               `json:"kb_scope_ids"`
	ExtraConfig    map[string]interface{} `json:"extra_config"`
}

type AgentProfileUpdateRequest struct {
	Name           *string                `json:"name"`
	Description    *string                `json:"description"`
	Mode           *string                `json:"mode"`
	IsEnabled      *bool                  `json:"is_enabled"`
	ModelUID       *string                `json:"model_uid"`
	SystemPrompt   *string                `json:"system_prompt"`
	PromptTemplate *string                `json:"prompt_template"`
	MaxIterations  *int                   `json:"max_iterations"`
	Temperature    *float64               `json:"temperature"`
	EnabledTools   []string               `json:"enabled_tools"`
	HasTools       bool                   `json:"-"`
	KBScopeIDs     []string               `json:"kb_scope_ids"`
	HasKBScopeIDs  bool                   `json:"-"`
	ExtraConfig    map[string]interface{} `json:"extra_config"`
}

const agentProfileSelectColumns = `
	id, agent_uid, name, description, mode, is_builtin, is_enabled,
	model_uid, system_prompt, prompt_template, max_iterations, temperature,
	enabled_tools_json, kb_scope_ids_json, extra_config_json,
	created_by, updated_by, created_at, updated_at
`

func generateAgentUID() string {
	var raw [6]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("agt-%d", time.Now().UTC().UnixNano())
	}
	return "agt-" + hex.EncodeToString(raw[:])
}

func NormalizeAgentMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return "custom", nil
	}
	if _, ok := allowedAgentModes[mode]; !ok {
		return "", &AgentValidationError{
			Code:    "INVALID_AGENT_CONFIG",
			Message: "mode must be one of fast_qa, react, graph_analyst, wiki_qa, custom",
		}
	}
	return mode, nil
}

func ValidateAgentEnabledTools(tools []string) ([]string, string, error) {
	if len(tools) == 0 {
		return nil, "", &AgentValidationError{
			Code:    "INVALID_AGENT_CONFIG",
			Message: "enabled_tools must contain at least one allowed tool",
		}
	}
	seen := make(map[string]struct{}, len(tools))
	out := make([]string, 0, len(tools))
	for _, raw := range tools {
		t := strings.TrimSpace(raw)
		if _, ok := allowedAgentToolSet[t]; !ok {
			return nil, "", &AgentValidationError{
				Code:    "INVALID_AGENT_CONFIG",
				Message: fmt.Sprintf("unsupported agent tool: %s", t),
			}
		}
		if _, dup := seen[t]; !dup {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, "", &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "invalid enabled_tools"}
	}
	return out, string(encoded), nil
}

func normalizeAgentStringList(items []string) ([]string, string, error) {
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if len(s) > 128 {
			return nil, "", &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "kb_scope_ids item too long"}
		}
		if _, dup := seen[s]; !dup {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return nil, "", &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "invalid kb_scope_ids"}
	}
	return out, string(encoded), nil
}

func promptDigest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

func decodeStringListJSON(raw string) []string {
	var out []string
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func scanAgentProfileRow(scanner interface{ Scan(dest ...interface{}) error }) (AgentProfileItem, error) {
	var (
		item        AgentProfileItem
		modelUID    sql.NullString
		toolsJSON   string
		kbScopeJSON string
		extraJSON   string
		createdBy   sql.NullInt64
		updatedBy   sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&item.ID,
		&item.AgentUID,
		&item.Name,
		&item.Description,
		&item.Mode,
		&item.IsBuiltin,
		&item.IsEnabled,
		&modelUID,
		&item.SystemPrompt,
		&item.PromptTemplate,
		&item.MaxIterations,
		&item.Temperature,
		&toolsJSON,
		&kbScopeJSON,
		&extraJSON,
		&createdBy,
		&updatedBy,
		&createdAt,
		&updatedAt,
	)
	if err != nil {
		return AgentProfileItem{}, err
	}
	if modelUID.Valid && strings.TrimSpace(modelUID.String) != "" {
		v := strings.TrimSpace(modelUID.String)
		item.ModelUID = &v
	}
	if createdBy.Valid {
		v := createdBy.Int64
		item.CreatedBy = &v
	}
	if updatedBy.Valid {
		v := updatedBy.Int64
		item.UpdatedBy = &v
	}
	item.EnabledTools = decodeStringListJSON(toolsJSON)
	item.KBScopeIDs = decodeStringListJSON(kbScopeJSON)
	item.ExtraConfig = decodeExtraConfig(extraJSON)
	item.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	item.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return item, nil
}

func insertAgentProfileLogTx(ctx context.Context, tx *sql.Tx, action string, agentUID string, meta ModelAuditContext, redactedDetails map[string]interface{}) error {
	encoded, err := json.Marshal(redactedDetails)
	if err != nil {
		return fmt.Errorf("encode agent audit log details: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id, operator_id, trace_id, action, resource, resource_id,
			details, ip_address, user_agent, status
		) VALUES ($1, $1, $2, $3, 'agent_profile', $4, $5, $6, $7, 'success')
	`, meta.ActorID, meta.TraceID, action, agentUID, string(encoded), meta.IPAddress, meta.UserAgent)
	if err != nil {
		return fmt.Errorf("insert agent audit log: %w", err)
	}
	return nil
}

func (c *Client) ListAgentProfiles(ctx context.Context, enabledOnly bool) ([]AgentProfileItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	query := `SELECT ` + agentProfileSelectColumns + ` FROM agent_profiles`
	if enabledOnly {
		query += ` WHERE is_enabled = TRUE`
	}
	query += ` ORDER BY is_builtin DESC, id ASC`

	rows, err := c.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query agent_profiles: %w", err)
	}
	defer rows.Close()

	items := make([]AgentProfileItem, 0)
	for rows.Next() {
		item, scanErr := scanAgentProfileRow(rows)
		if scanErr != nil {
			return nil, fmt.Errorf("scan agent_profiles row: %w", scanErr)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate agent_profiles rows: %w", err)
	}
	return items, nil
}

func (c *Client) GetAgentProfile(ctx context.Context, agentUID string) (AgentProfileItem, error) {
	if c == nil || c.db == nil {
		return AgentProfileItem{}, errors.New("admin store is not initialized")
	}
	uid := strings.ToLower(strings.TrimSpace(agentUID))
	if !reAgentUIDCanonical.MatchString(uid) {
		return AgentProfileItem{}, ErrAgentNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+agentProfileSelectColumns+`
		FROM agent_profiles
		WHERE agent_uid = $1
	`, uid)
	item, err := scanAgentProfileRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentProfileItem{}, ErrAgentNotFound
	}
	if err != nil {
		return AgentProfileItem{}, fmt.Errorf("get agent profile: %w", err)
	}
	return item, nil
}

func (c *Client) CreateAgentProfileWithAudit(ctx context.Context, req AgentProfileCreateRequest, meta ModelAuditContext) (AgentProfileItem, error) {
	if c == nil || c.db == nil {
		return AgentProfileItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return AgentProfileItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(req.AgentUID))
	if uid == "" {
		uid = generateAgentUID()
	} else if !reAgentUIDCanonical.MatchString(uid) {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "agent_uid must match ^[a-z0-9][a-z0-9_-]{1,62}$"}
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 128 {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "name must be 1..128 characters"}
	}
	mode, err := NormalizeAgentMode(req.Mode)
	if err != nil {
		return AgentProfileItem{}, err
	}
	maxIter := 6
	if req.MaxIterations != nil {
		maxIter = *req.MaxIterations
	}
	if maxIter < 1 || maxIter > 12 {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "max_iterations must be 1..12"}
	}
	temp := 0.2
	if req.Temperature != nil {
		temp = *req.Temperature
	}
	if temp < 0.0 || temp > 2.0 {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "temperature must be 0.0..2.0"}
	}
	toolsInput := req.EnabledTools
	if len(toolsInput) == 0 {
		toolsInput = []string{"search_kb", "read_doc", "list_docs"}
	}
	_, toolsJSON, err := ValidateAgentEnabledTools(toolsInput)
	if err != nil {
		return AgentProfileItem{}, err
	}
	_, kbScopeJSON, err := normalizeAgentStringList(req.KBScopeIDs)
	if err != nil {
		return AgentProfileItem{}, err
	}
	_, extraJSON, err := ValidateModelExtraConfig(req.ExtraConfig)
	if err != nil {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: err.Error()}
	}
	isEnabled := true
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	var modelUIDArg interface{}
	if req.ModelUID != nil && strings.TrimSpace(*req.ModelUID) != "" {
		modelUIDArg = strings.TrimSpace(*req.ModelUID)
	}
	sysPrompt := req.SystemPrompt
	promptTpl := req.PromptTemplate
	if strings.TrimSpace(promptTpl) == "" {
		promptTpl = "{{question}}"
	}

	redactor := c.NewRequestRedactor(sysPrompt, promptTpl)
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentProfileItem{}, fmt.Errorf("begin create agent tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return AgentProfileItem{}, err
	}
	row := tx.QueryRowContext(ctx, `
		INSERT INTO agent_profiles (
			agent_uid, name, description, mode, is_builtin, is_enabled,
			model_uid, system_prompt, prompt_template, max_iterations, temperature,
			enabled_tools_json, kb_scope_ids_json, extra_config_json,
			created_by, updated_by
		) VALUES ($1, $2, $3, $4, FALSE, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14)
		RETURNING `+agentProfileSelectColumns,
		uid, name, strings.TrimSpace(req.Description), mode, isEnabled,
		modelUIDArg, sysPrompt, promptTpl, maxIter, temp,
		toolsJSON, kbScopeJSON, extraJSON, meta.ActorID,
	)
	created, err := scanAgentProfileRow(row)
	if err != nil {
		if isPGUniqueViolation(err) {
			return AgentProfileItem{}, ErrAgentConflict
		}
		return AgentProfileItem{}, fmt.Errorf("insert agent_profiles: %w", err)
	}

	details := redactor.RedactDetails(map[string]interface{}{
		"agent_uid":             created.AgentUID,
		"mode":                  created.Mode,
		"is_enabled":            created.IsEnabled,
		"max_iterations":        created.MaxIterations,
		"enabled_tools":         created.EnabledTools,
		"system_prompt_len":     len(sysPrompt),
		"system_prompt_digest":  promptDigest(sysPrompt),
		"prompt_template_len":   len(promptTpl),
		"prompt_template_hash":  promptDigest(promptTpl),
	})
	if err := insertAgentProfileLogTx(ctx, tx, "agent_profile_created", created.AgentUID, meta, details); err != nil {
		return AgentProfileItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "agt-create-" + randomAuditHex16()
	}
	resID := created.AgentUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "agent_profile_created",
		Resource:         "agent_profile",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return AgentProfileItem{}, err
	}
	if err := tx.Commit(); err != nil {
		if isPGUniqueViolation(err) {
			return AgentProfileItem{}, ErrAgentConflict
		}
		return AgentProfileItem{}, fmt.Errorf("commit create agent tx: %w", err)
	}
	return created, nil
}

func (c *Client) UpdateAgentProfileWithAudit(ctx context.Context, agentUID string, req AgentProfileUpdateRequest, meta ModelAuditContext) (AgentProfileItem, error) {
	if c == nil || c.db == nil {
		return AgentProfileItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return AgentProfileItem{}, err
	}
	uid := strings.ToLower(strings.TrimSpace(agentUID))
	if !reAgentUIDCanonical.MatchString(uid) {
		return AgentProfileItem{}, ErrAgentNotFound
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return AgentProfileItem{}, fmt.Errorf("begin update agent tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return AgentProfileItem{}, err
	}

	curRow := tx.QueryRowContext(ctx, `
		SELECT `+agentProfileSelectColumns+`
		FROM agent_profiles
		WHERE agent_uid = $1
		ORDER BY id ASC
		FOR UPDATE
	`, uid)
	cur, err := scanAgentProfileRow(curRow)
	if errors.Is(err, sql.ErrNoRows) {
		return AgentProfileItem{}, ErrAgentNotFound
	}
	if err != nil {
		return AgentProfileItem{}, fmt.Errorf("lock agent profile: %w", err)
	}

	name := cur.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 128 {
			return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "name must be 1..128 characters"}
		}
	}
	desc := cur.Description
	if req.Description != nil {
		desc = strings.TrimSpace(*req.Description)
	}
	mode := cur.Mode
	if req.Mode != nil {
		mode, err = NormalizeAgentMode(*req.Mode)
		if err != nil {
			return AgentProfileItem{}, err
		}
	}
	isEnabled := cur.IsEnabled
	if req.IsEnabled != nil {
		isEnabled = *req.IsEnabled
	}
	var modelUIDArg interface{}
	if cur.ModelUID != nil {
		modelUIDArg = *cur.ModelUID
	}
	if req.ModelUID != nil {
		trimmed := strings.TrimSpace(*req.ModelUID)
		if trimmed == "" {
			modelUIDArg = nil
		} else {
			modelUIDArg = trimmed
		}
	}
	sysPrompt := cur.SystemPrompt
	if req.SystemPrompt != nil {
		sysPrompt = *req.SystemPrompt
	}
	promptTpl := cur.PromptTemplate
	if req.PromptTemplate != nil {
		promptTpl = *req.PromptTemplate
		if strings.TrimSpace(promptTpl) == "" {
			promptTpl = "{{question}}"
		}
	}
	maxIter := cur.MaxIterations
	if req.MaxIterations != nil {
		maxIter = *req.MaxIterations
		if maxIter < 1 || maxIter > 12 {
			return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "max_iterations must be 1..12"}
		}
	}
	temp := cur.Temperature
	if req.Temperature != nil {
		temp = *req.Temperature
		if temp < 0.0 || temp > 2.0 {
			return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: "temperature must be 0.0..2.0"}
		}
	}

	toolsInput := cur.EnabledTools
	if req.HasTools || len(req.EnabledTools) > 0 {
		toolsInput = req.EnabledTools
	}
	_, toolsJSON, err := ValidateAgentEnabledTools(toolsInput)
	if err != nil {
		return AgentProfileItem{}, err
	}
	kbScopeInput := cur.KBScopeIDs
	if req.HasKBScopeIDs || req.KBScopeIDs != nil {
		kbScopeInput = req.KBScopeIDs
	}
	_, kbScopeJSON, err := normalizeAgentStringList(kbScopeInput)
	if err != nil {
		return AgentProfileItem{}, err
	}
	extraMap := cur.ExtraConfig
	if req.ExtraConfig != nil {
		extraMap = req.ExtraConfig
	}
	_, extraJSON, err := ValidateModelExtraConfig(extraMap)
	if err != nil {
		return AgentProfileItem{}, &AgentValidationError{Code: "INVALID_AGENT_CONFIG", Message: err.Error()}
	}

	redactor := c.NewRequestRedactor(sysPrompt, promptTpl)
	updRow := tx.QueryRowContext(ctx, `
		UPDATE agent_profiles
		SET name = $2,
			description = $3,
			mode = $4,
			is_enabled = $5,
			model_uid = $6,
			system_prompt = $7,
			prompt_template = $8,
			max_iterations = $9,
			temperature = $10,
			enabled_tools_json = $11,
			kb_scope_ids_json = $12,
			extra_config_json = $13,
			updated_by = $14,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+agentProfileSelectColumns,
		cur.ID, name, desc, mode, isEnabled, modelUIDArg,
		sysPrompt, promptTpl, maxIter, temp, toolsJSON, kbScopeJSON, extraJSON, meta.ActorID,
	)
	updated, err := scanAgentProfileRow(updRow)
	if err != nil {
		return AgentProfileItem{}, fmt.Errorf("update agent_profiles: %w", err)
	}

	details := redactor.RedactDetails(map[string]interface{}{
		"agent_uid":            updated.AgentUID,
		"mode":                 updated.Mode,
		"is_builtin":           updated.IsBuiltin,
		"is_enabled":           updated.IsEnabled,
		"max_iterations":       updated.MaxIterations,
		"enabled_tools":        updated.EnabledTools,
		"system_prompt_len":    len(sysPrompt),
		"system_prompt_digest": promptDigest(sysPrompt),
		"prompt_template_len":  len(promptTpl),
		"prompt_template_hash": promptDigest(promptTpl),
	})
	if err := insertAgentProfileLogTx(ctx, tx, "agent_profile_updated", updated.AgentUID, meta, details); err != nil {
		return AgentProfileItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "agt-upd-" + randomAuditHex16()
	}
	resID := updated.AgentUID
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "agent_profile_updated",
		Resource:         "agent_profile",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return AgentProfileItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return AgentProfileItem{}, fmt.Errorf("commit update agent tx: %w", err)
	}
	return updated, nil
}

func (c *Client) DeleteAgentProfileWithAudit(ctx context.Context, agentUID string, meta ModelAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.ToLower(strings.TrimSpace(agentUID))
	if !reAgentUIDCanonical.MatchString(uid) {
		return ErrAgentNotFound
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete agent tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyUserLiveAuthLockedTx(ctx, tx, meta); err != nil {
		return err
	}
	var id int64
	var isBuiltin bool
	err = tx.QueryRowContext(ctx, `
		SELECT id, is_builtin
		FROM agent_profiles
		WHERE agent_uid = $1
		ORDER BY id ASC
		FOR UPDATE
	`, uid).Scan(&id, &isBuiltin)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrAgentNotFound
	}
	if err != nil {
		return fmt.Errorf("lock agent profile for delete: %w", err)
	}
	if isBuiltin {
		return ErrBuiltinAgentProtected
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_profiles WHERE id = $1`, id); err != nil {
		return fmt.Errorf("delete agent profile: %w", err)
	}
	details := map[string]interface{}{
		"agent_uid": uid,
	}
	if err := insertAgentProfileLogTx(ctx, tx, "agent_profile_deleted", uid, meta, details); err != nil {
		return err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "agt-del-" + randomAuditHex16()
	}
	resID := uid
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        "global",
		Action:           "agent_profile_deleted",
		Resource:         "agent_profile",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete agent tx: %w", err)
	}
	return nil
}
