package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrChatSessionNotFound   = errors.New("chat session not found")
	ErrChatSessionForbidden  = errors.New("chat session owned by another principal")
	ErrChatSessionValidation = errors.New("chat session validation failed")
)

const (
	chatSessionSelectCols = `
		id, session_uid, owner_user_id, title, kb_id, kb_ids_json, model_uid,
		pinned, archived, message_count, last_generation_id, created_at, updated_at
	`
	chatMessageSelectCols = `
		id, message_uid, session_id, owner_user_id, seq, role, content,
		generation_id, citations_json, graph_entities_json, mention_doc_ids_json, created_at
	`
)

type ChatAuditContext struct {
	EventID          string
	TraceID          *string
	ActorID          *int
	Subject          *string
	AuthVersion      *int64
	AuthVersionCheck AuthVersionCheck
	IPAddress        *string
	UserAgent        *string
}

type ChatSessionItem struct {
	ID               int64     `json:"id"`
	SessionUID       string    `json:"session_uid"`
	OwnerUserID      int       `json:"owner_user_id"`
	Title            string    `json:"title"`
	KBID             *string   `json:"kb_id,omitempty"`
	KBIDs            []string  `json:"kb_ids"`
	ModelUID         *string   `json:"model_uid,omitempty"`
	Pinned           bool      `json:"pinned"`
	Archived         bool      `json:"archived"`
	MessageCount     int       `json:"message_count"`
	LastGenerationID *string   `json:"last_generation_id,omitempty"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type ChatMessageItem struct {
	ID            int64         `json:"id"`
	MessageUID    string        `json:"message_uid"`
	SessionID     int64         `json:"session_id"`
	SessionUID    string        `json:"session_uid,omitempty"`
	OwnerUserID   int           `json:"owner_user_id"`
	Seq           int           `json:"seq"`
	Role          string        `json:"role"`
	Content       string        `json:"content"`
	GenerationID  *string       `json:"generation_id,omitempty"`
	Citations     []interface{} `json:"citations"`
	GraphEntities []interface{} `json:"graph_entities"`
	MentionDocIDs []string      `json:"mention_doc_ids"`
	CreatedAt     time.Time     `json:"created_at"`
}

type CreateChatSessionRequest struct {
	OwnerUserID int
	Title       string
	KBID        *string
	KBIDs       []string
	ModelUID    *string
}

type UpdateChatSessionRequest struct {
	Title       *string
	KBID        *string
	ClearKBID   bool
	KBIDs       *[]string
	ModelUID    *string
	ClearModel  bool
	Pinned      *bool
	Archived    *bool
}

type AppendChatMessageRequest struct {
	Role          string
	Content       string
	GenerationID  *string
	Citations     []interface{}
	GraphEntities []interface{}
	MentionDocIDs []string
}

func scanChatSessionRow(scanner interface {
	Scan(dest ...interface{}) error
}) (ChatSessionItem, error) {
	var item ChatSessionItem
	var kbID sql.NullString
	var kbIDsRaw string
	var modelUID sql.NullString
	var lastGenID sql.NullString
	if err := scanner.Scan(
		&item.ID,
		&item.SessionUID,
		&item.OwnerUserID,
		&item.Title,
		&kbID,
		&kbIDsRaw,
		&modelUID,
		&item.Pinned,
		&item.Archived,
		&item.MessageCount,
		&lastGenID,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return ChatSessionItem{}, err
	}
	if kbID.Valid && strings.TrimSpace(kbID.String) != "" {
		v := strings.TrimSpace(kbID.String)
		item.KBID = &v
	}
	if modelUID.Valid && strings.TrimSpace(modelUID.String) != "" {
		v := strings.TrimSpace(modelUID.String)
		item.ModelUID = &v
	}
	if lastGenID.Valid && strings.TrimSpace(lastGenID.String) != "" {
		v := strings.TrimSpace(lastGenID.String)
		item.LastGenerationID = &v
	}
	var kbIDs []string
	if err := json.Unmarshal([]byte(kbIDsRaw), &kbIDs); err != nil || kbIDs == nil {
		kbIDs = []string{}
	}
	item.KBIDs = cleanUniqueSlice(kbIDs)
	if item.KBIDs == nil {
		item.KBIDs = []string{}
	}
	return item, nil
}

func scanChatMessageRow(scanner interface {
	Scan(dest ...interface{}) error
}, sessionUID string) (ChatMessageItem, error) {
	var item ChatMessageItem
	var genID sql.NullString
	var citationsRaw, entitiesRaw, mentionDocsRaw string
	if err := scanner.Scan(
		&item.ID,
		&item.MessageUID,
		&item.SessionID,
		&item.OwnerUserID,
		&item.Seq,
		&item.Role,
		&item.Content,
		&genID,
		&citationsRaw,
		&entitiesRaw,
		&mentionDocsRaw,
		&item.CreatedAt,
	); err != nil {
		return ChatMessageItem{}, err
	}
	item.SessionUID = sessionUID
	if genID.Valid && strings.TrimSpace(genID.String) != "" {
		v := strings.TrimSpace(genID.String)
		item.GenerationID = &v
	}
	if err := json.Unmarshal([]byte(citationsRaw), &item.Citations); err != nil || item.Citations == nil {
		item.Citations = []interface{}{}
	}
	if err := json.Unmarshal([]byte(entitiesRaw), &item.GraphEntities); err != nil || item.GraphEntities == nil {
		item.GraphEntities = []interface{}{}
	}
	var mentionDocs []string
	if err := json.Unmarshal([]byte(mentionDocsRaw), &mentionDocs); err != nil || mentionDocs == nil {
		mentionDocs = []string{}
	}
	item.MentionDocIDs = cleanUniqueSlice(mentionDocs)
	if item.MentionDocIDs == nil {
		item.MentionDocIDs = []string{}
	}
	return item, nil
}

func (c *Client) verifyChatPrincipalLockedTx(ctx context.Context, tx *sql.Tx, actorID int, check AuthVersionCheck) error {
	if actorID < 1 {
		return ErrAuthVersionRevoked
	}
	var isActive bool
	var dbAV int64
	err := tx.QueryRowContext(ctx, `
		SELECT is_active, COALESCE(auth_version, 1)
		FROM admin_users
		WHERE id = $1
		ORDER BY id ASC
		FOR UPDATE
	`, actorID).Scan(&isActive, &dbAV)
	if errors.Is(err, sql.ErrNoRows) || !isActive {
		return ErrAuthVersionRevoked
	}
	if err != nil {
		return fmt.Errorf("lock admin user auth status: %w", err)
	}
	if check.Active() {
		if !check.HasAuthVersion || dbAV != check.AuthVersion {
			return ErrAuthVersionRevoked
		}
	}
	return nil
}

func insertChatAuditLogTx(ctx context.Context, tx *sql.Tx, action string, resource string, resourceID string, kbID *string, meta ChatAuditContext, details map[string]interface{}) error {
	encoded, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("encode chat audit log details: %w", err)
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id, operator_id, kb_id, trace_id, action, resource, resource_id,
			details, ip_address, user_agent, status
		) VALUES ($1, $1, $2, $3, $4, $5, $6, $7, $8, $9, 'success')
	`, meta.ActorID, kbID, meta.TraceID, action, resource, resourceID, string(encoded), meta.IPAddress, meta.UserAgent)
	if err != nil {
		return fmt.Errorf("insert chat audit log: %w", err)
	}
	return nil
}

func normalizeChatTitle(raw string, fallback string) (string, error) {
	t := strings.TrimSpace(raw)
	if t == "" {
		t = fallback
	}
	if utf8.RuneCountInString(t) > 200 {
		return "", fmt.Errorf("%w: title exceeds 200 characters", ErrChatSessionValidation)
	}
	return t, nil
}

func normalizeOptionalShortString(raw *string, maxRunes int, field string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	v := strings.TrimSpace(*raw)
	if v == "" {
		return nil, nil
	}
	if utf8.RuneCountInString(v) > maxRunes {
		return nil, fmt.Errorf("%w: %s exceeds %d characters", ErrChatSessionValidation, field, maxRunes)
	}
	return &v, nil
}

func encodeJSONStringSlice(items []string) string {
	clean := cleanUniqueSlice(items)
	if clean == nil {
		clean = []string{}
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func encodeJSONAnySlice(items []interface{}) string {
	if items == nil {
		items = []interface{}{}
	}
	raw, err := json.Marshal(items)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func (c *Client) ListChatSessions(ctx context.Context, ownerUserID int, includeArchived bool, limit int) ([]ChatSessionItem, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	if ownerUserID < 1 {
		return nil, ErrAuthVersionRevoked
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	query := `
		SELECT ` + chatSessionSelectCols + `
		FROM chat_sessions
		WHERE owner_user_id = $1
	`
	if !includeArchived {
		query += ` AND archived = FALSE `
	}
	query += ` ORDER BY pinned DESC, updated_at DESC, id DESC LIMIT $2 `

	rows, err := c.db.QueryContext(ctx, query, ownerUserID, limit)
	if err != nil {
		return nil, fmt.Errorf("list chat sessions failed: %w", err)
	}
	defer rows.Close()
	out := make([]ChatSessionItem, 0)
	for rows.Next() {
		item, err := scanChatSessionRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) CreateChatSessionWithAudit(ctx context.Context, req CreateChatSessionRequest, meta ChatAuditContext) (ChatSessionItem, error) {
	if c == nil || c.db == nil {
		return ChatSessionItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ChatSessionItem{}, err
	}
	if req.OwnerUserID < 1 {
		return ChatSessionItem{}, ErrAuthVersionRevoked
	}
	title, err := normalizeChatTitle(req.Title, "新对话")
	if err != nil {
		return ChatSessionItem{}, err
	}
	kbID, err := normalizeOptionalShortString(req.KBID, 100, "kb_id")
	if err != nil {
		return ChatSessionItem{}, err
	}
	modelUID, err := normalizeOptionalShortString(req.ModelUID, 64, "model_uid")
	if err != nil {
		return ChatSessionItem{}, err
	}
	kbIDs := cleanUniqueSlice(req.KBIDs)
	if kbID != nil {
		kbIDs = cleanUniqueSlice(append([]string{*kbID}, kbIDs...))
	} else if len(kbIDs) > 0 {
		first := kbIDs[0]
		kbID = &first
	}
	if kbIDs == nil {
		kbIDs = []string{}
	}
	kbIDsJSON := encodeJSONStringSlice(kbIDs)
	sessionUID := "cs-" + randomAuditHex16()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatSessionItem{}, fmt.Errorf("begin create chat session tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyChatPrincipalLockedTx(ctx, tx, req.OwnerUserID, meta.AuthVersionCheck); err != nil {
		return ChatSessionItem{}, err
	}

	row := tx.QueryRowContext(ctx, `
		INSERT INTO chat_sessions (
			session_uid, owner_user_id, title, kb_id, kb_ids_json, model_uid
		) VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+chatSessionSelectCols,
		sessionUID, req.OwnerUserID, title, kbID, kbIDsJSON, modelUID,
	)
	created, err := scanChatSessionRow(row)
	if err != nil {
		return ChatSessionItem{}, fmt.Errorf("insert chat_sessions failed: %w", err)
	}

	details := map[string]interface{}{
		"session_uid": created.SessionUID,
		"title":       created.Title,
		"kb_id":       created.KBID,
		"kb_ids":      created.KBIDs,
		"model_uid":   created.ModelUID,
	}
	if err := insertChatAuditLogTx(ctx, tx, "chat_session_created", "chat_session", created.SessionUID, created.KBID, meta, details); err != nil {
		return ChatSessionItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "chat-create-" + randomAuditHex16()
	}
	resID := created.SessionUID
	scopeType := "global"
	if created.KBID != nil {
		scopeType = "kb"
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        scopeType,
		KBID:             created.KBID,
		Action:           "chat_session_created",
		Resource:         "chat_session",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ChatSessionItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ChatSessionItem{}, fmt.Errorf("commit create chat session tx: %w", err)
	}
	return created, nil
}

func (c *Client) GetChatSession(ctx context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) (ChatSessionItem, []ChatMessageItem, error) {
	if c == nil || c.db == nil {
		return ChatSessionItem{}, nil, errors.New("admin store is not initialized")
	}
	uid := strings.TrimSpace(sessionUID)
	if uid == "" {
		return ChatSessionItem{}, nil, ErrChatSessionNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+chatSessionSelectCols+`
		FROM chat_sessions
		WHERE session_uid = $1
	`, uid)
	session, err := scanChatSessionRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatSessionItem{}, nil, ErrChatSessionNotFound
	}
	if err != nil {
		return ChatSessionItem{}, nil, fmt.Errorf("query chat_sessions failed: %w", err)
	}
	if session.OwnerUserID != callerUserID {
		return ChatSessionItem{}, nil, ErrChatSessionForbidden
	}

	messages, err := c.queryChatMessagesBySessionID(ctx, session.ID, session.SessionUID, limit, afterSeq)
	if err != nil {
		return ChatSessionItem{}, nil, err
	}
	return session, messages, nil
}

func (c *Client) ListChatMessages(ctx context.Context, sessionUID string, callerUserID int, limit int, afterSeq int) ([]ChatMessageItem, error) {
	_, messages, err := c.GetChatSession(ctx, sessionUID, callerUserID, limit, afterSeq)
	return messages, err
}

func (c *Client) queryChatMessagesBySessionID(ctx context.Context, sessionID int64, sessionUID string, limit int, afterSeq int) ([]ChatMessageItem, error) {
	if limit <= 0 {
		limit = 200
	}
	if limit > 500 {
		limit = 500
	}
	if afterSeq < 0 {
		afterSeq = 0
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT `+chatMessageSelectCols+`
		FROM chat_messages
		WHERE session_id = $1 AND seq > $2
		ORDER BY seq ASC
		LIMIT $3
	`, sessionID, afterSeq, limit)
	if err != nil {
		return nil, fmt.Errorf("query chat_messages failed: %w", err)
	}
	defer rows.Close()
	out := make([]ChatMessageItem, 0)
	for rows.Next() {
		msg, err := scanChatMessageRow(rows, sessionUID)
		if err != nil {
			return nil, err
		}
		out = append(out, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) UpdateChatSessionWithAudit(ctx context.Context, sessionUID string, callerUserID int, req UpdateChatSessionRequest, meta ChatAuditContext) (ChatSessionItem, error) {
	if c == nil || c.db == nil {
		return ChatSessionItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ChatSessionItem{}, err
	}
	uid := strings.TrimSpace(sessionUID)
	if uid == "" {
		return ChatSessionItem{}, ErrChatSessionNotFound
	}
	if callerUserID < 1 {
		return ChatSessionItem{}, ErrAuthVersionRevoked
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatSessionItem{}, fmt.Errorf("begin update chat session tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyChatPrincipalLockedTx(ctx, tx, callerUserID, meta.AuthVersionCheck); err != nil {
		return ChatSessionItem{}, err
	}

	row := tx.QueryRowContext(ctx, `
		SELECT `+chatSessionSelectCols+`
		FROM chat_sessions
		WHERE session_uid = $1
		FOR UPDATE
	`, uid)
	current, err := scanChatSessionRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatSessionItem{}, ErrChatSessionNotFound
	}
	if err != nil {
		return ChatSessionItem{}, fmt.Errorf("lock chat_sessions failed: %w", err)
	}
	if current.OwnerUserID != callerUserID {
		return ChatSessionItem{}, ErrChatSessionForbidden
	}

	nextTitle := current.Title
	if req.Title != nil {
		t, err := normalizeChatTitle(*req.Title, "")
		if err != nil {
			return ChatSessionItem{}, err
		}
		if t == "" {
			return ChatSessionItem{}, fmt.Errorf("%w: title cannot be empty", ErrChatSessionValidation)
		}
		nextTitle = t
	}

	nextKBID := current.KBID
	if req.ClearKBID {
		nextKBID = nil
	} else if req.KBID != nil {
		v, err := normalizeOptionalShortString(req.KBID, 100, "kb_id")
		if err != nil {
			return ChatSessionItem{}, err
		}
		nextKBID = v
	}

	nextKBIDs := current.KBIDs
	if req.KBIDs != nil {
		nextKBIDs = cleanUniqueSlice(*req.KBIDs)
		if nextKBIDs == nil {
			nextKBIDs = []string{}
		}
	}
	if nextKBID != nil {
		nextKBIDs = cleanUniqueSlice(append([]string{*nextKBID}, nextKBIDs...))
	} else if req.KBIDs != nil && len(nextKBIDs) > 0 {
		first := nextKBIDs[0]
		nextKBID = &first
	}

	nextModelUID := current.ModelUID
	if req.ClearModel {
		nextModelUID = nil
	} else if req.ModelUID != nil {
		v, err := normalizeOptionalShortString(req.ModelUID, 64, "model_uid")
		if err != nil {
			return ChatSessionItem{}, err
		}
		nextModelUID = v
	}

	nextPinned := current.Pinned
	if req.Pinned != nil {
		nextPinned = *req.Pinned
	}
	nextArchived := current.Archived
	if req.Archived != nil {
		nextArchived = *req.Archived
	}

	updatedRow := tx.QueryRowContext(ctx, `
		UPDATE chat_sessions
		SET title = $2,
		    kb_id = $3,
		    kb_ids_json = $4,
		    model_uid = $5,
		    pinned = $6,
		    archived = $7,
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+chatSessionSelectCols,
		current.ID, nextTitle, nextKBID, encodeJSONStringSlice(nextKBIDs), nextModelUID, nextPinned, nextArchived,
	)
	updated, err := scanChatSessionRow(updatedRow)
	if err != nil {
		return ChatSessionItem{}, fmt.Errorf("update chat_sessions failed: %w", err)
	}

	details := map[string]interface{}{
		"session_uid": updated.SessionUID,
		"title":       updated.Title,
		"kb_id":       updated.KBID,
		"kb_ids":      updated.KBIDs,
		"model_uid":   updated.ModelUID,
		"pinned":      updated.Pinned,
		"archived":    updated.Archived,
	}
	if err := insertChatAuditLogTx(ctx, tx, "chat_session_updated", "chat_session", updated.SessionUID, updated.KBID, meta, details); err != nil {
		return ChatSessionItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "chat-upd-" + randomAuditHex16()
	}
	resID := updated.SessionUID
	scopeType := "global"
	if updated.KBID != nil {
		scopeType = "kb"
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        scopeType,
		KBID:             updated.KBID,
		Action:           "chat_session_updated",
		Resource:         "chat_session",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ChatSessionItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ChatSessionItem{}, fmt.Errorf("commit update chat session tx: %w", err)
	}
	return updated, nil
}

func (c *Client) DeleteChatSessionWithAudit(ctx context.Context, sessionUID string, callerUserID int, meta ChatAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	uid := strings.TrimSpace(sessionUID)
	if uid == "" {
		return ErrChatSessionNotFound
	}
	if callerUserID < 1 {
		return ErrAuthVersionRevoked
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete chat session tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	if err := c.verifyChatPrincipalLockedTx(ctx, tx, callerUserID, meta.AuthVersionCheck); err != nil {
		return err
	}

	row := tx.QueryRowContext(ctx, `
		SELECT `+chatSessionSelectCols+`
		FROM chat_sessions
		WHERE session_uid = $1
		FOR UPDATE
	`, uid)
	current, err := scanChatSessionRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrChatSessionNotFound
	}
	if err != nil {
		return fmt.Errorf("lock chat_sessions for delete failed: %w", err)
	}
	if current.OwnerUserID != callerUserID {
		return ErrChatSessionForbidden
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM chat_sessions WHERE id = $1`, current.ID); err != nil {
		return fmt.Errorf("delete chat_sessions failed: %w", err)
	}

	details := map[string]interface{}{
		"session_uid":   current.SessionUID,
		"message_count": current.MessageCount,
	}
	if err := insertChatAuditLogTx(ctx, tx, "chat_session_deleted", "chat_session", current.SessionUID, current.KBID, meta, details); err != nil {
		return err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "chat-del-" + randomAuditHex16()
	}
	resID := current.SessionUID
	scopeType := "global"
	if current.KBID != nil {
		scopeType = "kb"
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        scopeType,
		KBID:             current.KBID,
		Action:           "chat_session_deleted",
		Resource:         "chat_session",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete chat session tx: %w", err)
	}
	return nil
}

func (c *Client) AppendChatMessageWithAudit(ctx context.Context, sessionUID string, callerUserID int, req AppendChatMessageRequest, meta ChatAuditContext) (ChatMessageItem, ChatSessionItem, error) {
	if c == nil || c.db == nil {
		return ChatMessageItem{}, ChatSessionItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, err
	}
	uid := strings.TrimSpace(sessionUID)
	if uid == "" {
		return ChatMessageItem{}, ChatSessionItem{}, ErrChatSessionNotFound
	}
	if callerUserID < 1 {
		return ChatMessageItem{}, ChatSessionItem{}, ErrAuthVersionRevoked
	}
	role := strings.ToLower(strings.TrimSpace(req.Role))
	if role != "user" && role != "assistant" && role != "system" {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("%w: role must be user, assistant, or system", ErrChatSessionValidation)
	}
	genID, err := normalizeOptionalShortString(req.GenerationID, 128, "generation_id")
	if err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, err
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("begin append chat message tx: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	// Lock order §3.1: admin_users -> chat_sessions FOR UPDATE -> chat_messages -> admin_logs / audit_event_ledger
	if err := c.verifyChatPrincipalLockedTx(ctx, tx, callerUserID, meta.AuthVersionCheck); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, err
	}

	row := tx.QueryRowContext(ctx, `
		SELECT `+chatSessionSelectCols+`
		FROM chat_sessions
		WHERE session_uid = $1
		FOR UPDATE
	`, uid)
	session, err := scanChatSessionRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return ChatMessageItem{}, ChatSessionItem{}, ErrChatSessionNotFound
	}
	if err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("lock chat_sessions for append failed: %w", err)
	}
	if session.OwnerUserID != callerUserID {
		return ChatMessageItem{}, ChatSessionItem{}, ErrChatSessionForbidden
	}

	// ADV-14A-04: Validate generation ownership within TX when generation_id is supplied.
	if genID != nil {
		var genPrincipalID int
		gErr := tx.QueryRowContext(ctx, `
			SELECT principal_id
			FROM docqa_generations
			WHERE generation_id = $1
		`, *genID).Scan(&genPrincipalID)
		if errors.Is(gErr, sql.ErrNoRows) {
			return ChatMessageItem{}, ChatSessionItem{}, ErrGenerationNotFound
		}
		if gErr != nil {
			return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("verify docqa_generations owner failed: %w", gErr)
		}
		if genPrincipalID != callerUserID {
			return ChatMessageItem{}, ChatSessionItem{}, ErrGenerationForbidden
		}
	}

	var nextSeq int
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(MAX(seq), 0) + 1
		FROM chat_messages
		WHERE session_id = $1
	`, session.ID).Scan(&nextSeq); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("allocate message seq failed: %w", err)
	}

	msgUID := "cm-" + randomAuditHex16()
	citationsJSON := encodeJSONAnySlice(req.Citations)
	entitiesJSON := encodeJSONAnySlice(req.GraphEntities)
	mentionDocsJSON := encodeJSONStringSlice(req.MentionDocIDs)

	msgRow := tx.QueryRowContext(ctx, `
		INSERT INTO chat_messages (
			message_uid, session_id, owner_user_id, seq, role, content,
			generation_id, citations_json, graph_entities_json, mention_doc_ids_json
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING `+chatMessageSelectCols,
		msgUID, session.ID, callerUserID, nextSeq, role, req.Content,
		genID, citationsJSON, entitiesJSON, mentionDocsJSON,
	)
	createdMsg, err := scanChatMessageRow(msgRow, session.SessionUID)
	if err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("insert chat_messages failed: %w", err)
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE chat_sessions
		SET message_count = message_count + 1,
		    last_generation_id = COALESCE($2, last_generation_id),
		    updated_at = CURRENT_TIMESTAMP
		WHERE id = $1
		RETURNING `+chatSessionSelectCols,
		session.ID, genID,
	)
	updatedSession, err := scanChatSessionRow(updRow)
	if err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("update chat_sessions counter failed: %w", err)
	}

	details := map[string]interface{}{
		"session_uid":   updatedSession.SessionUID,
		"message_uid":   createdMsg.MessageUID,
		"seq":           createdMsg.Seq,
		"role":          createdMsg.Role,
		"generation_id": createdMsg.GenerationID,
	}
	if err := insertChatAuditLogTx(ctx, tx, "chat_message_appended", "chat_message", createdMsg.MessageUID, updatedSession.KBID, meta, details); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, err
	}
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = "chat-msg-" + randomAuditHex16()
	}
	resID := createdMsg.MessageUID
	scopeType := "global"
	if updatedSession.KBID != nil {
		scopeType = "kb"
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          meta.TraceID,
		ActorID:          meta.ActorID,
		ActorSubject:     meta.Subject,
		ActorAuthVersion: meta.AuthVersion,
		ScopeType:        scopeType,
		KBID:             updatedSession.KBID,
		Action:           "chat_message_appended",
		Resource:         "chat_message",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ChatMessageItem{}, ChatSessionItem{}, fmt.Errorf("commit append chat message tx: %w", err)
	}
	return createdMsg, updatedSession, nil
}
