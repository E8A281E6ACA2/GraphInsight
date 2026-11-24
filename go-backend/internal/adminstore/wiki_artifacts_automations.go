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
	"strings"
	"time"
)

var (
	ErrWikiPageNotFound   = errors.New("wiki page not found")
	ErrWikiPageConflict   = errors.New("wiki page conflict")
	ErrArtifactNotFound   = errors.New("artifact not found")
	ErrAutomationNotFound = errors.New("automation not found")
	ErrAutomationConflict = errors.New("automation conflict")
	ErrAutomationRunNotFound = errors.New("automation run not found")
	ErrLeaseHeld          = errors.New("automation lease currently held")
	ErrApprovalConflict   = errors.New("automation run not pending approval")
)

type Stage21ValidationError struct {
	Code    string
	Message string
}

func (e *Stage21ValidationError) Error() string {
	return e.Message
}

var (
	allowedArtifactTypes = map[string]struct{}{
		"markdown": {},
		"table":    {},
		"chart":    {},
		"html":     {},
		"svg":      {},
		"json":     {},
	}
	allowedScheduleTypes = map[string]struct{}{
		"cron":     {},
		"interval": {},
		"manual":   {},
	}
	allowedRunStatuses = map[string]struct{}{
		"queued":               {},
		"pending":              {},
		"running":              {},
		"pending_approval":     {},
		"approved":             {},
		"rejected":             {},
		"completed":            {},
		"skipped_write_freeze": {},
		"failed":               {},
	}
)

type WikiCitation struct {
	DocID   string `json:"doc_id"`
	Title   string `json:"title,omitempty"`
	Snippet string `json:"snippet,omitempty"`
}

type WikiPageRecord struct {
	ID            int64            `json:"id"`
	PageUID       string           `json:"page_uid"`
	KBID          string           `json:"kb_id"`
	Slug          string           `json:"slug"`
	Title         string           `json:"title"`
	Summary       string           `json:"summary"`
	ContentMD     string           `json:"content_md"`
	ParentPageUID *string          `json:"parent_page_uid,omitempty"`
	SourceDocIDs  []string         `json:"source_doc_ids"`
	SourceEpochs  map[string]int64 `json:"source_epochs"`
	GraphEntities []string         `json:"graph_entities"`
	Citations     []WikiCitation   `json:"citations"`
	ReadSnapshotID *string         `json:"read_snapshot_id,omitempty"`
	Version       int              `json:"version"`
	IsStale       bool             `json:"is_stale"`
	StaleReason   *string          `json:"stale_reason,omitempty"`
	CreatedBy     *int             `json:"created_by,omitempty"`
	UpdatedBy     *int             `json:"updated_by,omitempty"`
	CreatedAt     string           `json:"created_at"`
	UpdatedAt     string           `json:"updated_at"`
}

type UpsertWikiPageInput struct {
	PageUID       string
	KBID          string
	Slug          string
	Title         string
	Summary       string
	ContentMD     string
	ParentPageUID *string
	SourceDocIDs  []string
	SourceEpochs  map[string]int64
	GraphEntities []string
	Citations     []WikiCitation
	ReadSnapshotID *string
	ActorID       *int
}

type CompileWikiPageDraft struct {
	Slug          string         `json:"slug"`
	Title         string         `json:"title"`
	Summary       string         `json:"summary,omitempty"`
	ContentMD     string         `json:"content_md"`
	ParentPageUID *string        `json:"parent_page_uid,omitempty"`
	SourceDocIDs  []string       `json:"source_doc_ids,omitempty"`
	GraphEntities []string       `json:"graph_entities,omitempty"`
	Citations     []WikiCitation `json:"citations,omitempty"`
}

type CompileWikiInput struct {
	KBID           string
	ReadSnapshotID string
	Pages          []CompileWikiPageDraft
	ActorID        *int
}

type GeneratedArtifactRecord struct {
	ID           int64                  `json:"id"`
	ArtifactUID  string                 `json:"artifact_uid"`
	KBID         *string                `json:"kb_id,omitempty"`
	SessionUID   *string                `json:"session_uid,omitempty"`
	Title        string                 `json:"title"`
	ArtifactType string                 `json:"artifact_type"`
	MimeType     string                 `json:"mime_type"`
	ContentText  string                 `json:"content_text"`
	Metadata     map[string]interface{} `json:"metadata"`
	Version      int                    `json:"version"`
	OwnerUserID  *int                   `json:"owner_user_id,omitempty"`
	CreatedAt    string                 `json:"created_at"`
	UpdatedAt    string                 `json:"updated_at"`
}

type ArtifactFilter struct {
	ArtifactType string
	KBID         string
	OwnerUserID  *int
}

type CreateArtifactInput struct {
	ArtifactUID  string
	KBID         *string
	SessionUID   *string
	Title        string
	ArtifactType string
	MimeType     string
	ContentText  string
	Metadata     map[string]interface{}
	OwnerUserID  *int
}

type UpdateArtifactInput struct {
	Title       *string
	ContentText *string
	Metadata    map[string]interface{}
	HasMetadata bool
}

type AIAutomationRecord struct {
	ID                   int64   `json:"id"`
	AutomationUID        string  `json:"automation_uid"`
	Name                 string  `json:"name"`
	Description          string  `json:"description"`
	KBID                 string  `json:"kb_id"`
	AgentUID             *string `json:"agent_uid,omitempty"`
	PromptTemplate       string  `json:"prompt_template"`
	ScheduleType         string  `json:"schedule_type"`
	ScheduleExpr         string  `json:"schedule_expr"`
	IsEnabled            bool    `json:"is_enabled"`
	HasWriteActions      bool    `json:"has_write_actions"`
	RequiresHITLApproval bool    `json:"requires_hitl_approval"`
	LeaseOwner           *string `json:"lease_owner,omitempty"`
	LeaseEpoch           int64   `json:"lease_epoch"`
	LeaseExpiresAt       *string `json:"lease_expires_at,omitempty"`
	LastRunAt            *string `json:"last_run_at,omitempty"`
	NextRunAt            *string `json:"next_run_at,omitempty"`
	OwnerUserID          *int    `json:"owner_user_id,omitempty"`
	CreatedAt            string  `json:"created_at"`
	UpdatedAt            string  `json:"updated_at"`
}

type CreateAutomationInput struct {
	AutomationUID        string
	Name                 string
	Description          string
	KBID                 string
	AgentUID             *string
	PromptTemplate       string
	ScheduleType         string
	ScheduleExpr         string
	IsEnabled            *bool
	HasWriteActions      bool
	RequiresHITLApproval *bool
	OwnerUserID          *int
}

type UpdateAutomationInput struct {
	Name                 *string
	Description          *string
	AgentUID             *string
	ClearAgentUID        bool
	PromptTemplate       *string
	ScheduleType         *string
	ScheduleExpr         *string
	IsEnabled            *bool
	HasWriteActions      *bool
	RequiresHITLApproval *bool
}

type AutomationRunRecord struct {
	ID                int64                  `json:"id"`
	RunUID            string                 `json:"run_uid"`
	AutomationUID     string                 `json:"automation_uid"`
	KBID              string                 `json:"kb_id"`
	Status            string                 `json:"status"`
	FencingEpoch      int64                  `json:"fencing_epoch"`
	ReadSnapshotID    *string                `json:"read_snapshot_id,omitempty"`
	TriggerSource     string                 `json:"trigger_source"`
	ActionPayload     map[string]interface{} `json:"action_payload"`
	OutputArtifactUID *string                `json:"output_artifact_uid,omitempty"`
	OutputSummary     string                 `json:"output_summary"`
	ErrorMessage      *string                `json:"error_message,omitempty"`
	ApprovedBy        *int                   `json:"approved_by,omitempty"`
	ApprovedAt        *string                `json:"approved_at,omitempty"`
	StartedAt         string                 `json:"started_at"`
	FinishedAt        *string                `json:"finished_at,omitempty"`
	CreatedAt         string                 `json:"created_at"`
}

type CreateAutomationRunInput struct {
	RunUID            string
	AutomationUID     string
	KBID              string
	Status            string
	FencingEpoch      int64
	ReadSnapshotID    *string
	TriggerSource     string
	ActionPayload     map[string]interface{}
	OutputArtifactUID *string
	OutputSummary     string
	ErrorMessage      *string
	FinishedAt        *time.Time
}

const wikiPageSelectColumns = `
	id, page_uid, kb_id, slug, title, summary, content_md, parent_page_uid,
	source_doc_ids_json, source_epochs_json, graph_entities_json, citations_json,
	read_snapshot_id, version, is_stale, stale_reason, created_by, updated_by,
	created_at, updated_at
`

const artifactSelectColumns = `
	id, artifact_uid, kb_id, session_uid, title, artifact_type, mime_type,
	content_text, metadata_json, version, owner_user_id, created_at, updated_at
`

const automationSelectColumns = `
	id, automation_uid, name, description, kb_id, agent_uid, prompt_template,
	schedule_type, schedule_expr, is_enabled, has_write_actions, requires_hitl_approval,
	lease_owner, lease_epoch, lease_expires_at, last_run_at, next_run_at,
	owner_user_id, created_at, updated_at
`

const automationRunSelectColumns = `
	id, run_uid, automation_uid, kb_id, status, fencing_epoch, read_snapshot_id,
	trigger_source, action_payload_json, output_artifact_uid, output_summary,
	error_message, approved_by, approved_at, started_at, finished_at, created_at
`

func decodeEpochsMap(raw string) map[string]int64 {
	out := make(map[string]int64)
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return make(map[string]int64)
	}
	return out
}

func decodeCitationsList(raw string) []WikiCitation {
	var list []WikiCitation
	if strings.TrimSpace(raw) == "" {
		return []WikiCitation{}
	}
	if err := json.Unmarshal([]byte(raw), &list); err != nil || list == nil {
		return []WikiCitation{}
	}
	return list
}

func decodeJSONObject(raw string) map[string]interface{} {
	out := make(map[string]interface{})
	if strings.TrimSpace(raw) == "" {
		return out
	}
	_ = json.Unmarshal([]byte(raw), &out)
	if out == nil {
		return make(map[string]interface{})
	}
	return out
}

func scanWikiPageRow(scanner interface{ Scan(dest ...interface{}) error }) (WikiPageRecord, error) {
	var (
		rec         WikiPageRecord
		parentUID   sql.NullString
		srcDocsJSON string
		epochsJSON  string
		entitiesJSON string
		citesJSON   string
		snapID      sql.NullString
		staleReason sql.NullString
		createdBy   sql.NullInt64
		updatedBy   sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.PageUID, &rec.KBID, &rec.Slug, &rec.Title, &rec.Summary, &rec.ContentMD,
		&parentUID, &srcDocsJSON, &epochsJSON, &entitiesJSON, &citesJSON,
		&snapID, &rec.Version, &rec.IsStale, &staleReason, &createdBy, &updatedBy,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return WikiPageRecord{}, err
	}
	rec.SourceDocIDs = decodeJSONList(srcDocsJSON)
	rec.SourceEpochs = decodeEpochsMap(epochsJSON)
	rec.GraphEntities = decodeJSONList(entitiesJSON)
	rec.Citations = decodeCitationsList(citesJSON)
	if parentUID.Valid {
		v := parentUID.String
		rec.ParentPageUID = &v
	}
	if snapID.Valid {
		v := snapID.String
		rec.ReadSnapshotID = &v
	}
	if staleReason.Valid {
		v := staleReason.String
		rec.StaleReason = &v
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

func scanArtifactRow(scanner interface{ Scan(dest ...interface{}) error }) (GeneratedArtifactRecord, error) {
	var (
		rec         GeneratedArtifactRecord
		kbID        sql.NullString
		sessionUID  sql.NullString
		metaJSON    string
		ownerUserID sql.NullInt64
		createdAt   time.Time
		updatedAt   time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.ArtifactUID, &kbID, &sessionUID, &rec.Title, &rec.ArtifactType,
		&rec.MimeType, &rec.ContentText, &metaJSON, &rec.Version, &ownerUserID,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return GeneratedArtifactRecord{}, err
	}
	rec.Metadata = decodeJSONObject(metaJSON)
	if kbID.Valid {
		v := kbID.String
		rec.KBID = &v
	}
	if sessionUID.Valid {
		v := sessionUID.String
		rec.SessionUID = &v
	}
	if ownerUserID.Valid {
		v := int(ownerUserID.Int64)
		rec.OwnerUserID = &v
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanAutomationRow(scanner interface{ Scan(dest ...interface{}) error }) (AIAutomationRecord, error) {
	var (
		rec          AIAutomationRecord
		agentUID     sql.NullString
		leaseOwner   sql.NullString
		leaseExpires sql.NullTime
		lastRunAt    sql.NullTime
		nextRunAt    sql.NullTime
		ownerUserID  sql.NullInt64
		createdAt    time.Time
		updatedAt    time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.AutomationUID, &rec.Name, &rec.Description, &rec.KBID, &agentUID,
		&rec.PromptTemplate, &rec.ScheduleType, &rec.ScheduleExpr, &rec.IsEnabled,
		&rec.HasWriteActions, &rec.RequiresHITLApproval, &leaseOwner, &rec.LeaseEpoch,
		&leaseExpires, &lastRunAt, &nextRunAt, &ownerUserID, &createdAt, &updatedAt,
	)
	if err != nil {
		return AIAutomationRecord{}, err
	}
	if agentUID.Valid {
		v := agentUID.String
		rec.AgentUID = &v
	}
	if leaseOwner.Valid {
		v := leaseOwner.String
		rec.LeaseOwner = &v
	}
	if leaseExpires.Valid {
		v := leaseExpires.Time.UTC().Format(time.RFC3339)
		rec.LeaseExpiresAt = &v
	}
	if lastRunAt.Valid {
		v := lastRunAt.Time.UTC().Format(time.RFC3339)
		rec.LastRunAt = &v
	}
	if nextRunAt.Valid {
		v := nextRunAt.Time.UTC().Format(time.RFC3339)
		rec.NextRunAt = &v
	}
	if ownerUserID.Valid {
		v := int(ownerUserID.Int64)
		rec.OwnerUserID = &v
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanAutomationRunRow(scanner interface{ Scan(dest ...interface{}) error }) (AutomationRunRecord, error) {
	var (
		rec          AutomationRunRecord
		snapID       sql.NullString
		payloadJSON  string
		outArtUID    sql.NullString
		errMsg       sql.NullString
		approvedBy   sql.NullInt64
		approvedAt   sql.NullTime
		startedAt    time.Time
		finishedAt   sql.NullTime
		createdAt    time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.RunUID, &rec.AutomationUID, &rec.KBID, &rec.Status, &rec.FencingEpoch,
		&snapID, &rec.TriggerSource, &payloadJSON, &outArtUID, &rec.OutputSummary,
		&errMsg, &approvedBy, &approvedAt, &startedAt, &finishedAt, &createdAt,
	)
	if err != nil {
		return AutomationRunRecord{}, err
	}
	rec.ActionPayload = decodeJSONObject(payloadJSON)
	if snapID.Valid {
		v := snapID.String
		rec.ReadSnapshotID = &v
	}
	if outArtUID.Valid {
		v := outArtUID.String
		rec.OutputArtifactUID = &v
	}
	if errMsg.Valid {
		v := errMsg.String
		rec.ErrorMessage = &v
	}
	if approvedBy.Valid {
		v := int(approvedBy.Int64)
		rec.ApprovedBy = &v
	}
	if approvedAt.Valid {
		v := approvedAt.Time.UTC().Format(time.RFC3339)
		rec.ApprovedAt = &v
	}
	if finishedAt.Valid {
		v := finishedAt.Time.UTC().Format(time.RFC3339)
		rec.FinishedAt = &v
	}
	rec.StartedAt = startedAt.UTC().Format(time.RFC3339)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return rec, nil
}

type docEpochState struct {
	DeleteEpoch int64
	Deleted     bool
}

func (c *Client) loadKBDocEpochStates(ctx context.Context, kbID string) (map[string]docEpochState, error) {
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT doc_id, delete_epoch, deleted_at FROM knowledge_base_documents WHERE kb_id = $1`,
		kbID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[string]docEpochState)
	for rows.Next() {
		var (
			docID     string
			epoch     int64
			deletedAt sql.NullTime
		)
		if sErr := rows.Scan(&docID, &epoch, &deletedAt); sErr != nil {
			return nil, sErr
		}
		states[docID] = docEpochState{
			DeleteEpoch: epoch,
			Deleted:     deletedAt.Valid,
		}
	}
	return states, rows.Err()
}

func applyDocEpochStaleness(rec *WikiPageRecord, liveDocs map[string]docEpochState) bool {
	if rec == nil || len(liveDocs) == 0 {
		return false
	}
	stale := rec.IsStale
	reason := ""
	if rec.StaleReason != nil {
		reason = *rec.StaleReason
	}
	deletedSet := make(map[string]struct{})
	for docID, st := range liveDocs {
		if st.Deleted {
			deletedSet[docID] = struct{}{}
		}
	}
	for docID, compiledEpoch := range rec.SourceEpochs {
		st, exists := liveDocs[docID]
		if !exists || st.Deleted {
			stale = true
			if reason == "" {
				reason = fmt.Sprintf("source document %s was deleted", docID)
			}
			deletedSet[docID] = struct{}{}
		} else if st.DeleteEpoch > compiledEpoch {
			stale = true
			if reason == "" {
				reason = fmt.Sprintf("source document %s delete_epoch changed (%d -> %d)", docID, compiledEpoch, st.DeleteEpoch)
			}
		}
	}
	// Filter out deleted documents from citations so tombstoned claims never resurface (ADV-21A-02).
	if len(deletedSet) > 0 && len(rec.Citations) > 0 {
		filtered := make([]WikiCitation, 0, len(rec.Citations))
		for _, c := range rec.Citations {
			if _, isDel := deletedSet[c.DocID]; !isDel {
				filtered = append(filtered, c)
			}
		}
		rec.Citations = filtered
	}
	changed := stale != rec.IsStale
	rec.IsStale = stale
	if reason != "" {
		rec.StaleReason = &reason
	}
	return changed
}

func (c *Client) ListWikiPages(ctx context.Context, kbID string) ([]WikiPageRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	kb := strings.TrimSpace(kbID)
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT `+wikiPageSelectColumns+` FROM wiki_pages WHERE kb_id = $1 AND deleted_at IS NULL ORDER BY id ASC`,
		kb,
	)
	if err != nil {
		return nil, fmt.Errorf("query wiki_pages: %w", err)
	}
	defer rows.Close()
	items := make([]WikiPageRecord, 0)
	for rows.Next() {
		rec, err := scanWikiPageRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan wiki_pages: %w", err)
		}
		items = append(items, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate wiki_pages: %w", err)
	}
	if len(items) > 0 {
		if liveDocs, dErr := c.loadKBDocEpochStates(ctx, kb); dErr == nil && len(liveDocs) > 0 {
			for i := range items {
				if applyDocEpochStaleness(&items[i], liveDocs) {
					_, _ = c.db.ExecContext(
						ctx,
						`UPDATE wiki_pages SET is_stale = TRUE, stale_reason = $1, updated_at = $2 WHERE page_uid = $3`,
						items[i].StaleReason, time.Now().UTC(), items[i].PageUID,
					)
				}
			}
		}
	}
	return items, nil
}

func (c *Client) GetWikiPage(ctx context.Context, kbID string, pageUID string) (WikiPageRecord, error) {
	if c == nil || c.db == nil {
		return WikiPageRecord{}, errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+wikiPageSelectColumns+` FROM wiki_pages WHERE kb_id = $1 AND page_uid = $2 AND deleted_at IS NULL`,
		strings.TrimSpace(kbID), strings.TrimSpace(pageUID),
	)
	rec, err := scanWikiPageRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return WikiPageRecord{}, ErrWikiPageNotFound
	}
	if err != nil {
		return WikiPageRecord{}, fmt.Errorf("get wiki_page: %w", err)
	}
	if liveDocs, dErr := c.loadKBDocEpochStates(ctx, rec.KBID); dErr == nil && len(liveDocs) > 0 {
		if applyDocEpochStaleness(&rec, liveDocs) {
			_, _ = c.db.ExecContext(
				ctx,
				`UPDATE wiki_pages SET is_stale = TRUE, stale_reason = $1, updated_at = $2 WHERE page_uid = $3`,
				rec.StaleReason, time.Now().UTC(), rec.PageUID,
			)
		}
	}
	return rec, nil
}

func (c *Client) UpsertWikiPage(ctx context.Context, input UpsertWikiPageInput) (WikiPageRecord, error) {
	if c == nil || c.db == nil {
		return WikiPageRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return WikiPageRecord{}, err
	}
	kb := strings.TrimSpace(input.KBID)
	slug := strings.ToLower(strings.TrimSpace(input.Slug))
	title := strings.TrimSpace(input.Title)
	if kb == "" || slug == "" || title == "" {
		return WikiPageRecord{}, &Stage21ValidationError{Code: "INVALID_WIKI_PAGE", Message: "kb_id, slug, and title are required"}
	}
	pageUID := strings.ToLower(strings.TrimSpace(input.PageUID))
	if pageUID == "" {
		pageUID = generateScopedUID("wp")
	}
	srcDocsBytes, _ := json.Marshal(normalizeDistinctStrings(input.SourceDocIDs))
	epochs := input.SourceEpochs
	if epochs == nil {
		epochs = map[string]int64{}
	}
	epochsBytes, _ := json.Marshal(epochs)
	entBytes, _ := json.Marshal(normalizeDistinctStrings(input.GraphEntities))
	cites := input.Citations
	if cites == nil {
		cites = []WikiCitation{}
	}
	citesBytes, _ := json.Marshal(cites)

	var parentArg interface{}
	if input.ParentPageUID != nil && strings.TrimSpace(*input.ParentPageUID) != "" {
		parentArg = strings.TrimSpace(*input.ParentPageUID)
	}
	var snapArg interface{}
	if input.ReadSnapshotID != nil && strings.TrimSpace(*input.ReadSnapshotID) != "" {
		snapArg = strings.TrimSpace(*input.ReadSnapshotID)
	}
	var actorArg interface{}
	if input.ActorID != nil {
		actorArg = *input.ActorID
	}
	now := time.Now().UTC()

	// Check if active page exists for (kb_id, slug) or page_uid
	var existingUID string
	err := c.db.QueryRowContext(
		ctx,
		`SELECT page_uid FROM wiki_pages WHERE kb_id = $1 AND (page_uid = $2 OR slug = $3) AND deleted_at IS NULL LIMIT 1`,
		kb, pageUID, slug,
	).Scan(&existingUID)
	if err == nil && existingUID != "" {
		row := c.db.QueryRowContext(
			ctx,
			`UPDATE wiki_pages
			 SET title = $1, summary = $2, content_md = $3, parent_page_uid = $4,
			     source_doc_ids_json = $5, source_epochs_json = $6, graph_entities_json = $7,
			     citations_json = $8, read_snapshot_id = $9, version = version + 1,
			     is_stale = FALSE, stale_reason = NULL, updated_by = $10, updated_at = $11
			 WHERE kb_id = $12 AND page_uid = $13 AND deleted_at IS NULL
			 RETURNING `+wikiPageSelectColumns,
			title, strings.TrimSpace(input.Summary), input.ContentMD, parentArg,
			string(srcDocsBytes), string(epochsBytes), string(entBytes),
			string(citesBytes), snapArg, actorArg, now, kb, existingUID,
		)
		rec, sErr := scanWikiPageRow(row)
		if sErr != nil {
			return WikiPageRecord{}, fmt.Errorf("update wiki_pages: %w", sErr)
		}
		return rec, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return WikiPageRecord{}, fmt.Errorf("check existing wiki_pages: %w", err)
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO wiki_pages (
			page_uid, kb_id, slug, title, summary, content_md, parent_page_uid,
			source_doc_ids_json, source_epochs_json, graph_entities_json, citations_json,
			read_snapshot_id, version, is_stale, created_by, updated_by
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, FALSE, $13, $13)
		RETURNING `+wikiPageSelectColumns,
		pageUID, kb, slug, title, strings.TrimSpace(input.Summary), input.ContentMD, parentArg,
		string(srcDocsBytes), string(epochsBytes), string(entBytes), string(citesBytes),
		snapArg, actorArg,
	)
	rec, err := scanWikiPageRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return WikiPageRecord{}, ErrWikiPageConflict
		}
		return WikiPageRecord{}, fmt.Errorf("insert wiki_pages: %w", err)
	}
	return rec, nil
}

func (c *Client) SoftDeleteWikiPage(ctx context.Context, kbID string, pageUID string, actorID *int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE wiki_pages SET deleted_at = $1, updated_by = COALESCE($2, updated_by), updated_at = $1
		 WHERE kb_id = $3 AND page_uid = $4 AND deleted_at IS NULL`,
		now, actorArg, strings.TrimSpace(kbID), strings.TrimSpace(pageUID),
	)
	if err != nil {
		return fmt.Errorf("soft delete wiki_pages: %w", err)
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrWikiPageNotFound
	}
	return nil
}

func (c *Client) CompileWikiSnapshot(ctx context.Context, input CompileWikiInput) ([]WikiPageRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return nil, err
	}
	kb := strings.TrimSpace(input.KBID)
	liveDocs, dErr := c.loadKBDocEpochStates(ctx, kb)
	activeEpochs := make(map[string]int64)
	deletedDocs := make(map[string]struct{})
	if dErr == nil {
		for docID, st := range liveDocs {
			if st.Deleted {
				deletedDocs[docID] = struct{}{}
			} else {
				activeEpochs[docID] = st.DeleteEpoch
			}
		}
	}

	compiled := make([]WikiPageRecord, 0, len(input.Pages))
	for _, draft := range input.Pages {
		filteredDocIDs := make([]string, 0, len(draft.SourceDocIDs))
		pageEpochs := make(map[string]int64)
		for _, docID := range normalizeDistinctStrings(draft.SourceDocIDs) {
			if _, isDel := deletedDocs[docID]; isDel {
				continue
			}
			filteredDocIDs = append(filteredDocIDs, docID)
			if ep, ok := activeEpochs[docID]; ok {
				pageEpochs[docID] = ep
			} else {
				pageEpochs[docID] = 0
			}
		}
		filteredCites := make([]WikiCitation, 0, len(draft.Citations))
		for _, cite := range draft.Citations {
			if _, isDel := deletedDocs[cite.DocID]; isDel {
				continue
			}
			filteredCites = append(filteredCites, cite)
		}
		var snapPtr *string
		if strings.TrimSpace(input.ReadSnapshotID) != "" {
			v := strings.TrimSpace(input.ReadSnapshotID)
			snapPtr = &v
		}
		rec, err := c.UpsertWikiPage(ctx, UpsertWikiPageInput{
			KBID:           kb,
			Slug:           draft.Slug,
			Title:          draft.Title,
			Summary:        draft.Summary,
			ContentMD:      draft.ContentMD,
			ParentPageUID:  draft.ParentPageUID,
			SourceDocIDs:   filteredDocIDs,
			SourceEpochs:   pageEpochs,
			GraphEntities:  draft.GraphEntities,
			Citations:      filteredCites,
			ReadSnapshotID: snapPtr,
			ActorID:        input.ActorID,
		})
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, rec)
	}
	return compiled, nil
}

func (c *Client) MarkWikiPagesStaleForDoc(ctx context.Context, kbID string, docID string, reason string) (int, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return 0, err
	}
	kb := strings.TrimSpace(kbID)
	targetDoc := strings.TrimSpace(docID)
	msg := strings.TrimSpace(reason)
	if msg == "" {
		msg = fmt.Sprintf("source document %s modified or deleted", targetDoc)
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT `+wikiPageSelectColumns+` FROM wiki_pages WHERE kb_id = $1 AND deleted_at IS NULL`,
		kb,
	)
	if err != nil {
		return 0, fmt.Errorf("query wiki_pages for stale check: %w", err)
	}
	defer rows.Close()
	toMark := make([]string, 0)
	for rows.Next() {
		rec, err := scanWikiPageRow(rows)
		if err != nil {
			return 0, err
		}
		matched := targetDoc == ""
		if !matched {
			for _, id := range rec.SourceDocIDs {
				if id == targetDoc {
					matched = true
					break
				}
			}
			if _, ok := rec.SourceEpochs[targetDoc]; ok {
				matched = true
			}
		}
		if matched {
			toMark = append(toMark, rec.PageUID)
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	for _, uid := range toMark {
		if _, err := c.db.ExecContext(
			ctx,
			`UPDATE wiki_pages SET is_stale = TRUE, stale_reason = $1, updated_at = $2 WHERE kb_id = $3 AND page_uid = $4`,
			msg, now, kb, uid,
		); err != nil {
			return 0, err
		}
	}
	return len(toMark), nil
}

func (c *Client) CreateArtifact(ctx context.Context, input CreateArtifactInput) (GeneratedArtifactRecord, error) {
	if c == nil || c.db == nil {
		return GeneratedArtifactRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return GeneratedArtifactRecord{}, err
	}
	title := strings.TrimSpace(input.Title)
	artType := strings.ToLower(strings.TrimSpace(input.ArtifactType))
	if title == "" {
		return GeneratedArtifactRecord{}, &Stage21ValidationError{Code: "INVALID_ARTIFACT", Message: "title is required"}
	}
	if _, ok := allowedArtifactTypes[artType]; !ok {
		return GeneratedArtifactRecord{}, &Stage21ValidationError{Code: "INVALID_ARTIFACT", Message: "unsupported artifact_type"}
	}
	uid := strings.ToLower(strings.TrimSpace(input.ArtifactUID))
	if uid == "" {
		uid = generateScopedUID("art")
	}
	mime := strings.TrimSpace(input.MimeType)
	if mime == "" {
		switch artType {
		case "html":
			mime = "text/html"
		case "svg":
			mime = "image/svg+xml"
		case "json", "chart", "table":
			mime = "application/json"
		default:
			mime = "text/markdown"
		}
	}
	meta := input.Metadata
	if meta == nil {
		meta = map[string]interface{}{}
	}
	metaBytes, _ := json.Marshal(meta)
	var kbArg, sessArg, ownerArg interface{}
	if input.KBID != nil && strings.TrimSpace(*input.KBID) != "" {
		kbArg = strings.TrimSpace(*input.KBID)
	}
	if input.SessionUID != nil && strings.TrimSpace(*input.SessionUID) != "" {
		sessArg = strings.TrimSpace(*input.SessionUID)
	}
	if input.OwnerUserID != nil {
		ownerArg = *input.OwnerUserID
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO generated_artifacts (
			artifact_uid, kb_id, session_uid, title, artifact_type, mime_type,
			content_text, metadata_json, version, owner_user_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 1, $9)
		RETURNING `+artifactSelectColumns,
		uid, kbArg, sessArg, title, artType, mime, input.ContentText, string(metaBytes), ownerArg,
	)
	rec, err := scanArtifactRow(row)
	if err != nil {
		return GeneratedArtifactRecord{}, fmt.Errorf("insert generated_artifacts: %w", err)
	}
	return rec, nil
}

func (c *Client) ListArtifacts(ctx context.Context, filter ArtifactFilter) ([]GeneratedArtifactRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	clauses := []string{"deleted_at IS NULL"}
	args := make([]interface{}, 0, 3)
	if t := strings.ToLower(strings.TrimSpace(filter.ArtifactType)); t != "" {
		args = append(args, t)
		clauses = append(clauses, fmt.Sprintf("artifact_type = $%d", len(args)))
	}
	if kb := strings.TrimSpace(filter.KBID); kb != "" {
		args = append(args, kb)
		clauses = append(clauses, fmt.Sprintf("kb_id = $%d", len(args)))
	}
	if filter.OwnerUserID != nil {
		args = append(args, *filter.OwnerUserID)
		clauses = append(clauses, fmt.Sprintf("owner_user_id = $%d", len(args)))
	}
	q := `SELECT ` + artifactSelectColumns + ` FROM generated_artifacts WHERE ` + strings.Join(clauses, " AND ") + ` ORDER BY id DESC`
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query generated_artifacts: %w", err)
	}
	defer rows.Close()
	items := make([]GeneratedArtifactRecord, 0)
	for rows.Next() {
		rec, err := scanArtifactRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetArtifact(ctx context.Context, artifactUID string) (GeneratedArtifactRecord, error) {
	if c == nil || c.db == nil {
		return GeneratedArtifactRecord{}, errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+artifactSelectColumns+` FROM generated_artifacts WHERE artifact_uid = $1 AND deleted_at IS NULL`,
		strings.TrimSpace(artifactUID),
	)
	rec, err := scanArtifactRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return GeneratedArtifactRecord{}, ErrArtifactNotFound
	}
	return rec, err
}

func (c *Client) UpdateArtifact(ctx context.Context, artifactUID string, input UpdateArtifactInput) (GeneratedArtifactRecord, error) {
	if c == nil || c.db == nil {
		return GeneratedArtifactRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return GeneratedArtifactRecord{}, err
	}
	existing, err := c.GetArtifact(ctx, artifactUID)
	if err != nil {
		return GeneratedArtifactRecord{}, err
	}
	title := existing.Title
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		title = strings.TrimSpace(*input.Title)
	}
	content := existing.ContentText
	if input.ContentText != nil {
		content = *input.ContentText
	}
	meta := existing.Metadata
	if input.HasMetadata && input.Metadata != nil {
		meta = input.Metadata
	}
	metaBytes, _ := json.Marshal(meta)
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE generated_artifacts
		 SET title = $1, content_text = $2, metadata_json = $3, version = version + 1, updated_at = $4
		 WHERE artifact_uid = $5 AND deleted_at IS NULL
		 RETURNING `+artifactSelectColumns,
		title, content, string(metaBytes), now, existing.ArtifactUID,
	)
	rec, err := scanArtifactRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return GeneratedArtifactRecord{}, ErrArtifactNotFound
	}
	return rec, err
}

func (c *Client) SoftDeleteArtifact(ctx context.Context, artifactUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE generated_artifacts SET deleted_at = $1, updated_at = $1 WHERE artifact_uid = $2 AND deleted_at IS NULL`,
		now, strings.TrimSpace(artifactUID),
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrArtifactNotFound
	}
	return nil
}

func (c *Client) CreateAutomation(ctx context.Context, input CreateAutomationInput) (AIAutomationRecord, error) {
	if c == nil || c.db == nil {
		return AIAutomationRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return AIAutomationRecord{}, err
	}
	name := strings.TrimSpace(input.Name)
	kb := strings.TrimSpace(input.KBID)
	sched := strings.ToLower(strings.TrimSpace(input.ScheduleType))
	if sched == "" {
		sched = "manual"
	}
	if name == "" || kb == "" || strings.TrimSpace(input.PromptTemplate) == "" {
		return AIAutomationRecord{}, &Stage21ValidationError{Code: "INVALID_AUTOMATION", Message: "name, kb_id, and prompt_template are required"}
	}
	if _, ok := allowedScheduleTypes[sched]; !ok {
		return AIAutomationRecord{}, &Stage21ValidationError{Code: "INVALID_AUTOMATION", Message: "schedule_type must be cron, interval, or manual"}
	}
	uid := strings.ToLower(strings.TrimSpace(input.AutomationUID))
	if uid == "" {
		uid = generateScopedUID("auto")
	}
	enabled := true
	if input.IsEnabled != nil {
		enabled = *input.IsEnabled
	}
	hitl := true
	if input.RequiresHITLApproval != nil {
		hitl = *input.RequiresHITLApproval
	}
	var agentArg, ownerArg interface{}
	if input.AgentUID != nil && strings.TrimSpace(*input.AgentUID) != "" {
		agentArg = strings.TrimSpace(*input.AgentUID)
	}
	if input.OwnerUserID != nil {
		ownerArg = *input.OwnerUserID
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO ai_automations (
			automation_uid, name, description, kb_id, agent_uid, prompt_template,
			schedule_type, schedule_expr, is_enabled, has_write_actions,
			requires_hitl_approval, lease_epoch, owner_user_id
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, 0, $12)
		RETURNING `+automationSelectColumns,
		uid, name, strings.TrimSpace(input.Description), kb, agentArg, strings.TrimSpace(input.PromptTemplate),
		sched, strings.TrimSpace(input.ScheduleExpr), enabled, input.HasWriteActions, hitl, ownerArg,
	)
	rec, err := scanAutomationRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return AIAutomationRecord{}, ErrAutomationConflict
		}
		return AIAutomationRecord{}, fmt.Errorf("insert ai_automations: %w", err)
	}
	return rec, nil
}

func (c *Client) ListAutomations(ctx context.Context, kbID string) ([]AIAutomationRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	kb := strings.TrimSpace(kbID)
	q := `SELECT ` + automationSelectColumns + ` FROM ai_automations WHERE deleted_at IS NULL`
	var args []interface{}
	if kb != "" {
		q += ` AND kb_id = $1`
		args = append(args, kb)
	}
	q += ` ORDER BY id DESC`
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("query ai_automations: %w", err)
	}
	defer rows.Close()
	items := make([]AIAutomationRecord, 0)
	for rows.Next() {
		rec, err := scanAutomationRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetAutomation(ctx context.Context, automationUID string) (AIAutomationRecord, error) {
	if c == nil || c.db == nil {
		return AIAutomationRecord{}, errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+automationSelectColumns+` FROM ai_automations WHERE automation_uid = $1 AND deleted_at IS NULL`,
		strings.TrimSpace(automationUID),
	)
	rec, err := scanAutomationRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return AIAutomationRecord{}, ErrAutomationNotFound
	}
	return rec, err
}

func (c *Client) UpdateAutomation(ctx context.Context, automationUID string, input UpdateAutomationInput) (AIAutomationRecord, error) {
	if c == nil || c.db == nil {
		return AIAutomationRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return AIAutomationRecord{}, err
	}
	existing, err := c.GetAutomation(ctx, automationUID)
	if err != nil {
		return AIAutomationRecord{}, err
	}
	name := existing.Name
	if input.Name != nil && strings.TrimSpace(*input.Name) != "" {
		name = strings.TrimSpace(*input.Name)
	}
	desc := existing.Description
	if input.Description != nil {
		desc = strings.TrimSpace(*input.Description)
	}
	var agentArg interface{}
	if existing.AgentUID != nil && strings.TrimSpace(*existing.AgentUID) != "" {
		agentArg = *existing.AgentUID
	}
	if input.ClearAgentUID {
		agentArg = nil
	} else if input.AgentUID != nil {
		agentArg = strings.TrimSpace(*input.AgentUID)
	}
	prompt := existing.PromptTemplate
	if input.PromptTemplate != nil {
		prompt = strings.TrimSpace(*input.PromptTemplate)
	}
	schedType := existing.ScheduleType
	if input.ScheduleType != nil {
		schedType = strings.ToLower(strings.TrimSpace(*input.ScheduleType))
		if _, ok := allowedScheduleTypes[schedType]; !ok {
			return AIAutomationRecord{}, &Stage21ValidationError{Code: "INVALID_AUTOMATION", Message: "invalid schedule_type"}
		}
	}
	schedExpr := existing.ScheduleExpr
	if input.ScheduleExpr != nil {
		schedExpr = strings.TrimSpace(*input.ScheduleExpr)
	}
	isEnabled := existing.IsEnabled
	if input.IsEnabled != nil {
		isEnabled = *input.IsEnabled
	}
	hasWrite := existing.HasWriteActions
	if input.HasWriteActions != nil {
		hasWrite = *input.HasWriteActions
	}
	hitl := existing.RequiresHITLApproval
	if input.RequiresHITLApproval != nil {
		hitl = *input.RequiresHITLApproval
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE ai_automations
		 SET name = $1, description = $2, agent_uid = $3, prompt_template = $4,
		     schedule_type = $5, schedule_expr = $6, is_enabled = $7,
		     has_write_actions = $8, requires_hitl_approval = $9, updated_at = $10
		 WHERE automation_uid = $11 AND deleted_at IS NULL
		 RETURNING `+automationSelectColumns,
		name, desc, agentArg, prompt, schedType, schedExpr, isEnabled, hasWrite, hitl, now, existing.AutomationUID,
	)
	rec, err := scanAutomationRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return AIAutomationRecord{}, ErrAutomationNotFound
	}
	return rec, err
}

func (c *Client) SoftDeleteAutomation(ctx context.Context, automationUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE ai_automations SET deleted_at = $1, is_enabled = FALSE, updated_at = $1
		 WHERE automation_uid = $2 AND deleted_at IS NULL`,
		now, strings.TrimSpace(automationUID),
	)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err == nil && affected == 0 {
		return ErrAutomationNotFound
	}
	return nil
}

// AcquireAutomationLease atomically increments lease_epoch only when the lease is vacant or expired.
func (c *Client) AcquireAutomationLease(ctx context.Context, automationUID string, workerID string, ttl time.Duration) (int64, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("admin store is not initialized")
	}
	uid := strings.TrimSpace(automationUID)
	owner := strings.TrimSpace(workerID)
	if uid == "" || owner == "" {
		return 0, &Stage21ValidationError{Code: "INVALID_AUTOMATION", Message: "automation_uid and worker_id are required"}
	}
	if ttl <= 0 {
		ttl = 60 * time.Second
	}
	now := time.Now().UTC()
	exp := now.Add(ttl)

	var newEpoch int64
	err := c.db.QueryRowContext(
		ctx,
		`UPDATE ai_automations
		 SET lease_owner = $1,
		     lease_epoch = lease_epoch + 1,
		     lease_expires_at = $2,
		     last_run_at = $3,
		     updated_at = $3
		 WHERE automation_uid = $4
		   AND deleted_at IS NULL
		   AND (lease_expires_at IS NULL OR lease_expires_at <= $3)
		 RETURNING lease_epoch`,
		owner, exp, now, uid,
	).Scan(&newEpoch)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if checkErr := c.db.QueryRowContext(
			ctx,
			`SELECT 1 FROM ai_automations WHERE automation_uid = $1 AND deleted_at IS NULL`,
			uid,
		).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return 0, ErrAutomationNotFound
		}
		return 0, ErrLeaseHeld
	}
	if err != nil {
		return 0, fmt.Errorf("acquire automation lease: %w", err)
	}
	return newEpoch, nil
}

func (c *Client) ReleaseAutomationLease(ctx context.Context, automationUID string, workerID string, epoch int64) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	now := time.Now().UTC()
	_, err := c.db.ExecContext(
		ctx,
		`UPDATE ai_automations
		 SET lease_owner = NULL, lease_expires_at = NULL, updated_at = $1
		 WHERE automation_uid = $2 AND lease_owner = $3 AND lease_epoch = $4`,
		now, strings.TrimSpace(automationUID), strings.TrimSpace(workerID), epoch,
	)
	return err
}

func (c *Client) CreateAutomationRun(ctx context.Context, input CreateAutomationRunInput) (AutomationRunRecord, string, error) {
	if c == nil || c.db == nil {
		return AutomationRunRecord{}, "", errors.New("admin store is not initialized")
	}
	status := strings.ToLower(strings.TrimSpace(input.Status))
	if _, ok := allowedRunStatuses[status]; !ok {
		return AutomationRunRecord{}, "", &Stage21ValidationError{Code: "INVALID_AUTOMATION_RUN", Message: "invalid run status"}
	}
	runUID := strings.ToLower(strings.TrimSpace(input.RunUID))
	if runUID == "" {
		runUID = generateScopedUID("run")
	}
	trig := strings.ToLower(strings.TrimSpace(input.TriggerSource))
	if trig == "" {
		trig = "manual"
	}
	payload := input.ActionPayload
	if payload == nil {
		payload = map[string]interface{}{}
	}
	payloadBytes, _ := json.Marshal(payload)

	var (
		approvalTokenOnce string
		tokenHashArg      interface{}
	)
	if status == "pending_approval" {
		var b [16]byte
		_, _ = rand.Read(b[:])
		approvalTokenOnce = "gi_hitl_" + hex.EncodeToString(b[:])
		sum := sha256.Sum256([]byte(approvalTokenOnce))
		tokenHashArg = hex.EncodeToString(sum[:])
	}
	var snapArg, artArg, errArg, finArg interface{}
	if input.ReadSnapshotID != nil && strings.TrimSpace(*input.ReadSnapshotID) != "" {
		snapArg = strings.TrimSpace(*input.ReadSnapshotID)
	}
	if input.OutputArtifactUID != nil && strings.TrimSpace(*input.OutputArtifactUID) != "" {
		artArg = strings.TrimSpace(*input.OutputArtifactUID)
	}
	if input.ErrorMessage != nil && strings.TrimSpace(*input.ErrorMessage) != "" {
		errArg = strings.TrimSpace(*input.ErrorMessage)
	}
	if input.FinishedAt != nil {
		finArg = input.FinishedAt.UTC()
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO automation_runs (
			run_uid, automation_uid, kb_id, status, fencing_epoch, read_snapshot_id,
			trigger_source, action_payload_json, output_artifact_uid, output_summary,
			error_message, approval_token_hash, finished_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING `+automationRunSelectColumns,
		runUID, strings.TrimSpace(input.AutomationUID), strings.TrimSpace(input.KBID), status,
		input.FencingEpoch, snapArg, trig, string(payloadBytes), artArg,
		input.OutputSummary, errArg, tokenHashArg, finArg,
	)
	rec, err := scanAutomationRunRow(row)
	if err != nil {
		return AutomationRunRecord{}, "", fmt.Errorf("insert automation_runs: %w", err)
	}
	return rec, approvalTokenOnce, nil
}

func (c *Client) ListAutomationRuns(ctx context.Context, automationUID string) ([]AutomationRunRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT `+automationRunSelectColumns+` FROM automation_runs WHERE automation_uid = $1 ORDER BY id DESC`,
		strings.TrimSpace(automationUID),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AutomationRunRecord, 0)
	for rows.Next() {
		rec, err := scanAutomationRunRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetAutomationRun(ctx context.Context, runUID string) (AutomationRunRecord, error) {
	if c == nil || c.db == nil {
		return AutomationRunRecord{}, errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+automationRunSelectColumns+` FROM automation_runs WHERE run_uid = $1`,
		strings.TrimSpace(runUID),
	)
	rec, err := scanAutomationRunRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return AutomationRunRecord{}, ErrAutomationRunNotFound
	}
	return rec, err
}

func (c *Client) ListPendingApprovalRuns(ctx context.Context, kbID string) ([]AutomationRunRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	q := `SELECT ` + automationRunSelectColumns + ` FROM automation_runs WHERE status = 'pending_approval'`
	var args []interface{}
	if kb := strings.TrimSpace(kbID); kb != "" {
		q += ` AND kb_id = $1`
		args = append(args, kb)
	}
	q += ` ORDER BY id DESC`
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]AutomationRunRecord, 0)
	for rows.Next() {
		rec, err := scanAutomationRunRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) ResolveAutomationRunApproval(ctx context.Context, runUID string, approve bool, actorID int, reason string) (AutomationRunRecord, error) {
	if c == nil || c.db == nil {
		return AutomationRunRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return AutomationRunRecord{}, err
	}
	uid := strings.TrimSpace(runUID)
	targetStatus := "rejected"
	if approve {
		targetStatus = "approved"
	}
	var reasonArg interface{}
	if !approve && strings.TrimSpace(reason) != "" {
		reasonArg = strings.TrimSpace(reason)
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE automation_runs
		 SET status = $1,
		     approved_by = $2,
		     approved_at = $3,
		     finished_at = COALESCE(finished_at, $3),
		     error_message = COALESCE($4, error_message)
		 WHERE run_uid = $5 AND status = 'pending_approval'
		 RETURNING `+automationRunSelectColumns,
		targetStatus, actorID, now, reasonArg, uid,
	)
	rec, err := scanAutomationRunRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if checkErr := c.db.QueryRowContext(ctx, `SELECT 1 FROM automation_runs WHERE run_uid = $1`, uid).Scan(&exists); errors.Is(checkErr, sql.ErrNoRows) {
			return AutomationRunRecord{}, ErrAutomationRunNotFound
		}
		return AutomationRunRecord{}, ErrApprovalConflict
	}
	if err != nil {
		return AutomationRunRecord{}, fmt.Errorf("resolve automation run approval: %w", err)
	}
	return rec, nil
}
