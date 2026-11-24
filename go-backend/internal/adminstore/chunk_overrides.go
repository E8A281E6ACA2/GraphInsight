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

const (
	MaxChunkOverrideBytes   = 64 * 1024
	MaxChunkOverrideQAHints = 20
)

var (
	ErrInvalidChunkOverride  = errors.New("invalid chunk override payload")
	ErrChunkOverrideTooLarge = errors.New("chunk override content exceeds 64 KiB limit")
)

type ChunkOverrideRecord struct {
	KBID            string    `json:"kb_id"`
	DocID           string    `json:"doc_id"`
	ChunkID         string    `json:"chunk_id"`
	OverrideContent *string   `json:"override_content,omitempty"`
	IsEnabled       bool      `json:"is_enabled"`
	QAHints         []string  `json:"qa_hints"`
	UpdatedBy       *int      `json:"updated_by,omitempty"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type UpsertChunkOverrideInput struct {
	KBID                string
	DocID               string
	ChunkID             string
	OverrideContent     *string
	IsEnabled           *bool
	QAHints             []string
	HasQAHints          bool
	OperatorID          *int
	ActorSubject        *string
	ExpectedAuthVersion *int64
	TraceID             *string
	TenantID            *string
	ProjectID           *string
}

type DeleteChunkOverrideInput struct {
	KBID                string
	DocID               string
	ChunkID             string
	OperatorID          *int
	ActorSubject        *string
	ExpectedAuthVersion *int64
	TraceID             *string
	TenantID            *string
	ProjectID           *string
}

func normalizeChunkQAHints(raw []string) ([]string, error) {
	if len(raw) > MaxChunkOverrideQAHints {
		return nil, fmt.Errorf("%w: qa_hints exceeds %d items", ErrInvalidChunkOverride, MaxChunkOverrideQAHints)
	}
	if len(raw) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		clean := strings.TrimSpace(item)
		if clean == "" {
			continue
		}
		if len(clean) > 256 {
			return nil, fmt.Errorf("%w: qa_hint item exceeds 256 bytes", ErrInvalidChunkOverride)
		}
		if _, exists := seen[clean]; exists {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out, nil
}

func validateChunkOverrideInput(input UpsertChunkOverrideInput) (*string, bool, []string, error) {
	kbID := strings.TrimSpace(input.KBID)
	docID := strings.TrimSpace(input.DocID)
	chunkID := strings.TrimSpace(input.ChunkID)
	if kbID == "" || docID == "" || chunkID == "" {
		return nil, true, nil, fmt.Errorf("%w: kb_id, doc_id, and chunk_id are required", ErrInvalidChunkOverride)
	}

	var contentPtr *string
	if input.OverrideContent != nil {
		if len(*input.OverrideContent) > MaxChunkOverrideBytes {
			return nil, true, nil, ErrChunkOverrideTooLarge
		}
		if strings.TrimSpace(*input.OverrideContent) != "" {
			val := *input.OverrideContent
			contentPtr = &val
		}
	}

	hints, err := normalizeChunkQAHints(input.QAHints)
	if err != nil {
		return nil, true, nil, err
	}

	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}

	hasContent := contentPtr != nil
	hasHints := len(hints) > 0
	hasDisable := input.IsEnabled != nil && !*input.IsEnabled
	if input.OverrideContent != nil && !hasContent && enabled && !hasHints {
		return nil, true, nil, fmt.Errorf("%w: override_content cannot be blank when enabled without qa_hints", ErrInvalidChunkOverride)
	}
	if !hasContent && !hasHints && !hasDisable && input.IsEnabled == nil && !input.HasQAHints {
		return nil, true, nil, fmt.Errorf("%w: at least one override field must be specified", ErrInvalidChunkOverride)
	}
	if !hasContent && !hasHints && input.IsEnabled != nil && *input.IsEnabled && !input.HasQAHints {
		return nil, true, nil, fmt.Errorf("%w: override_content, disable flag, or qa_hints required", ErrInvalidChunkOverride)
	}

	return contentPtr, enabled, hints, nil
}

func parseChunkQAHintsJSON(raw string) []string {
	clean := strings.TrimSpace(raw)
	if clean == "" || clean == "null" {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal([]byte(clean), &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func (c *Client) verifyChunkOverrideCallerTx(ctx context.Context, tx *sql.Tx, operatorID *int, expectedAV *int64) error {
	if operatorID == nil || expectedAV == nil {
		return nil
	}
	var isActive bool
	var dbAV int64
	err := tx.QueryRowContext(ctx, `SELECT is_active, auth_version FROM admin_users WHERE id = $1`, *operatorID).Scan(&isActive, &dbAV)
	if errors.Is(err, sql.ErrNoRows) || !isActive || dbAV != *expectedAV {
		return ErrAuthVersionRevoked
	}
	if err != nil {
		return fmt.Errorf("verify caller auth_version failed: %w", err)
	}
	return nil
}

func (c *Client) GetChunkOverridesForDoc(ctx context.Context, kbID string, docID string) (map[string]ChunkOverrideRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	cleanKB := strings.TrimSpace(kbID)
	cleanDoc := strings.TrimSpace(docID)
	if cleanKB == "" || cleanDoc == "" {
		return map[string]ChunkOverrideRecord{}, nil
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT kb_id, doc_id, chunk_id, override_content, is_enabled, qa_hints_json, updated_by, updated_at
		FROM chunk_overrides
		WHERE kb_id = $1 AND doc_id = $2
	`, cleanKB, cleanDoc)
	if err != nil {
		return nil, fmt.Errorf("query chunk_overrides failed: %w", err)
	}
	defer rows.Close()

	result := make(map[string]ChunkOverrideRecord)
	for rows.Next() {
		var (
			rec       ChunkOverrideRecord
			content   sql.NullString
			hintsJSON string
			updatedBy sql.NullInt64
		)
		if scanErr := rows.Scan(
			&rec.KBID,
			&rec.DocID,
			&rec.ChunkID,
			&content,
			&rec.IsEnabled,
			&hintsJSON,
			&updatedBy,
			&rec.UpdatedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		if content.Valid {
			v := content.String
			rec.OverrideContent = &v
		}
		if updatedBy.Valid {
			v := int(updatedBy.Int64)
			rec.UpdatedBy = &v
		}
		rec.QAHints = parseChunkQAHintsJSON(hintsJSON)
		result[rec.ChunkID] = rec
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) UpsertChunkOverride(ctx context.Context, input UpsertChunkOverrideInput) (ChunkOverrideRecord, error) {
	if c == nil || c.db == nil {
		return ChunkOverrideRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ChunkOverrideRecord{}, err
	}

	contentPtr, enabled, hints, err := validateChunkOverrideInput(input)
	if err != nil {
		return ChunkOverrideRecord{}, err
	}
	kbID := strings.TrimSpace(input.KBID)
	docID := strings.TrimSpace(input.DocID)
	chunkID := strings.TrimSpace(input.ChunkID)

	hintsBytes, err := json.Marshal(hints)
	if err != nil {
		return ChunkOverrideRecord{}, fmt.Errorf("marshal qa_hints failed: %w", err)
	}
	now := time.Now().UTC()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ChunkOverrideRecord{}, fmt.Errorf("begin chunk override tx failed: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.verifyChunkOverrideCallerTx(ctx, tx, input.OperatorID, input.ExpectedAuthVersion); err != nil {
		return ChunkOverrideRecord{}, err
	}

	var contentArg interface{}
	if contentPtr != nil {
		contentArg = *contentPtr
	}
	var actorArg interface{}
	if input.OperatorID != nil {
		actorArg = *input.OperatorID
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO chunk_overrides (
			kb_id, doc_id, chunk_id, override_content, is_enabled, qa_hints_json, updated_by, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (kb_id, doc_id, chunk_id) DO UPDATE SET
			override_content = EXCLUDED.override_content,
			is_enabled = EXCLUDED.is_enabled,
			qa_hints_json = EXCLUDED.qa_hints_json,
			updated_by = EXCLUDED.updated_by,
			updated_at = EXCLUDED.updated_at
	`, kbID, docID, chunkID, contentArg, enabled, string(hintsBytes), actorArg, now); err != nil {
		return ChunkOverrideRecord{}, fmt.Errorf("upsert chunk_overrides failed: %w", err)
	}

	resourceID := docID + "/" + chunkID
	eventID := fmt.Sprintf("chunk_override_updated:%s:%s:%s:%d", kbID, docID, chunkID, now.UnixNano())
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          eventID,
		TraceID:          input.TraceID,
		ActorID:          input.OperatorID,
		ActorSubject:     input.ActorSubject,
		ActorAuthVersion: input.ExpectedAuthVersion,
		ScopeType:        "kb",
		TenantID:         input.TenantID,
		ProjectID:        input.ProjectID,
		KBID:             &kbID,
		Action:           "chunk_override_updated",
		Resource:         "chunk_override",
		ResourceID:       &resourceID,
		Outcome:          "succeeded",
		SourcePlane:      "go-control-plane",
		DeliveryMode:     "same_tx",
		Details: map[string]interface{}{
			"kb_id":             kbID,
			"doc_id":            docID,
			"chunk_id":          chunkID,
			"is_enabled":        enabled,
			"has_content":       contentPtr != nil,
			"qa_hints_count":    len(hints),
		},
		OccurredAt: &now,
	}); err != nil {
		return ChunkOverrideRecord{}, err
	}

	if err := tx.Commit(); err != nil {
		return ChunkOverrideRecord{}, fmt.Errorf("commit chunk override tx failed: %w", err)
	}

	return ChunkOverrideRecord{
		KBID:            kbID,
		DocID:           docID,
		ChunkID:         chunkID,
		OverrideContent: contentPtr,
		IsEnabled:       enabled,
		QAHints:         hints,
		UpdatedBy:       input.OperatorID,
		UpdatedAt:       now,
	}, nil
}

func (c *Client) DeleteChunkOverride(ctx context.Context, req DeleteChunkOverrideInput) (bool, error) {
	if c == nil || c.db == nil {
		return false, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return false, err
	}
	kbID := strings.TrimSpace(req.KBID)
	docID := strings.TrimSpace(req.DocID)
	chunkID := strings.TrimSpace(req.ChunkID)
	if kbID == "" || docID == "" || chunkID == "" {
		return false, fmt.Errorf("%w: kb_id, doc_id, and chunk_id are required", ErrInvalidChunkOverride)
	}

	now := time.Now().UTC()
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin delete chunk override tx failed: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	if err := c.verifyChunkOverrideCallerTx(ctx, tx, req.OperatorID, req.ExpectedAuthVersion); err != nil {
		return false, err
	}

	res, err := tx.ExecContext(ctx, `
		DELETE FROM chunk_overrides
		WHERE kb_id = $1 AND doc_id = $2 AND chunk_id = $3
	`, kbID, docID, chunkID)
	if err != nil {
		return false, fmt.Errorf("delete chunk_overrides failed: %w", err)
	}
	affected, _ := res.RowsAffected()

	resourceID := docID + "/" + chunkID
	eventID := fmt.Sprintf("chunk_override_reset:%s:%s:%s:%d", kbID, docID, chunkID, now.UnixNano())
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          eventID,
		TraceID:          req.TraceID,
		ActorID:          req.OperatorID,
		ActorSubject:     req.ActorSubject,
		ActorAuthVersion: req.ExpectedAuthVersion,
		ScopeType:        "kb",
		TenantID:         req.TenantID,
		ProjectID:        req.ProjectID,
		KBID:             &kbID,
		Action:           "chunk_override_reset",
		Resource:         "chunk_override",
		ResourceID:       &resourceID,
		Outcome:          "succeeded",
		SourcePlane:      "go-control-plane",
		DeliveryMode:     "same_tx",
		Details: map[string]interface{}{
			"kb_id":    kbID,
			"doc_id":   docID,
			"chunk_id": chunkID,
			"deleted":  affected > 0,
		},
		OccurredAt: &now,
	}); err != nil {
		return false, err
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit delete chunk override tx failed: %w", err)
	}
	return affected > 0, nil
}
