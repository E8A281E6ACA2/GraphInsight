package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

const (
	StagingStateStaged      = "staged"
	StagingStateBound       = "bound"
	StagingStateAbandoned   = "abandoned"
	StagingStateCollectible = "collectible"
	StagingStateCollected   = "collected"
)

const documentStagingColumns = `
	id,
	staging_id,
	kb_id,
	tenant_id,
	project_id,
	principal_id,
	idempotency_key,
	request_fingerprint,
	original_name,
	staged_rel_path,
	size,
	sha256,
	state,
	state_epoch,
	bound_doc_id,
	cleaner_owner,
	created_at,
	updated_at
`

var (
	ErrStagingNotFound     = errors.New("document upload staging row not found")
	ErrStagingNotBindable  = errors.New("document upload staging is not bindable")
	ErrIdempotencyConflict = errors.New("document upload idempotency key conflict")
	ErrDocumentNotDeleted  = errors.New("document is not tombstoned")
)

type DocumentStagingItem struct {
	ID                 int64     `json:"id"`
	StagingID          string    `json:"staging_id"`
	KBID               string    `json:"kb_id"`
	TenantID           string    `json:"tenant_id"`
	ProjectID          string    `json:"project_id"`
	PrincipalID        *int      `json:"principal_id,omitempty"`
	IdempotencyKey     *string   `json:"idempotency_key,omitempty"`
	RequestFingerprint string    `json:"request_fingerprint"`
	OriginalName       string    `json:"original_name"`
	StagedRelPath      string    `json:"staged_rel_path"`
	Size               int64     `json:"size"`
	SHA256             string    `json:"sha256"`
	State              string    `json:"state"`
	StateEpoch         int64     `json:"state_epoch"`
	BoundDocID         *string   `json:"bound_doc_id,omitempty"`
	CleanerOwner       *string   `json:"cleaner_owner,omitempty"`
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

type DocumentStagingCreateRequest struct {
	StagingID          string
	KBID               string
	TenantID           string
	ProjectID          string
	PrincipalID        *int
	IdempotencyKey     string
	RequestFingerprint string
	OriginalName       string
	StagedRelPath      string
	Size               int64
	SHA256             string
}

type DocumentBindRequest struct {
	StagingID          string
	DocID              string
	KBID               string
	TenantID           string
	ProjectID          string
	Name               string
	RelativePath       string
	SourceType         string
	MimeType           *string
	Size               int64
	SHA256             string
	IdempotencyKey     string
	RequestFingerprint string
	PrincipalID        *int
	TraceID            *string
	// MaterializeTarget runs inside the PG bind transaction after idempotency/duplicate
	// checks pass; it must exclusively allocate the target path, return the allocated
	// basename/relative path and a rollback cleanup callback that removes ONLY the path
	// exclusively created by this invocation.
	MaterializeTarget func(ctx context.Context) (allocatedRelative string, rollbackArtifact func(), err error)
}

type DocumentBindResult struct {
	Document DocumentRegistryItem
	Staging  DocumentStagingItem
	Replay   bool
}

type DocumentTombstoneRequest struct {
	DocID      string
	KBID       string
	OperatorID *int
	TraceID    *string
	SoftDelete bool
}

type DocumentRestoreRequest struct {
	DocID        string
	KBID         string
	Name         string
	RelativePath string
	MimeType     *string
	Size         int64
	SHA256       string
	OperatorID   *int
	TraceID      *string
}

func (c *Client) CreateDocumentStaging(ctx context.Context, req DocumentStagingCreateRequest) (DocumentStagingItem, error) {
	if c == nil || c.db == nil {
		return DocumentStagingItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocumentStagingItem{}, err
	}
	if err := validateStagingCreateRequest(req); err != nil {
		return DocumentStagingItem{}, err
	}
	var idemPtr *string
	if trimmed := strings.TrimSpace(req.IdempotencyKey); trimmed != "" {
		idemPtr = &trimmed
	}
	row := c.db.QueryRowContext(ctx, `
		INSERT INTO document_upload_stagings (
			staging_id,
			kb_id,
			tenant_id,
			project_id,
			principal_id,
			idempotency_key,
			request_fingerprint,
			original_name,
			staged_rel_path,
			size,
			sha256,
			state,
			state_epoch
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1)
		RETURNING `+documentStagingColumns,
		strings.TrimSpace(req.StagingID),
		strings.TrimSpace(req.KBID),
		strings.TrimSpace(req.TenantID),
		strings.TrimSpace(req.ProjectID),
		req.PrincipalID,
		idemPtr,
		strings.ToLower(strings.TrimSpace(req.RequestFingerprint)),
		strings.TrimSpace(req.OriginalName),
		strings.TrimSpace(req.StagedRelPath),
		req.Size,
		strings.ToLower(strings.TrimSpace(req.SHA256)),
		StagingStateStaged,
	)
	item, err := scanDocumentStagingItem(row)
	if err != nil {
		return DocumentStagingItem{}, mapDocumentConstraintError("create document staging failed", err)
	}
	return item, nil
}

func (c *Client) GetDocumentStaging(ctx context.Context, stagingID string) (DocumentStagingItem, error) {
	if c == nil || c.db == nil {
		return DocumentStagingItem{}, errors.New("admin store is not initialized")
	}
	stagingID = strings.TrimSpace(stagingID)
	if stagingID == "" {
		return DocumentStagingItem{}, ErrStagingNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+documentStagingColumns+`
		FROM document_upload_stagings
		WHERE staging_id = $1
		LIMIT 1
	`, stagingID)
	item, err := scanDocumentStagingItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentStagingItem{}, ErrStagingNotFound
	}
	if err != nil {
		return DocumentStagingItem{}, fmt.Errorf("get document staging failed: %w", err)
	}
	return item, nil
}

func (c *Client) GetBoundStagingByIdempotencyKey(ctx context.Context, kbID string, idempotencyKey string) (DocumentStagingItem, error) {
	if c == nil || c.db == nil {
		return DocumentStagingItem{}, errors.New("admin store is not initialized")
	}
	kbID = strings.TrimSpace(kbID)
	idemKey := strings.TrimSpace(idempotencyKey)
	if kbID == "" || idemKey == "" {
		return DocumentStagingItem{}, ErrStagingNotFound
	}
	row := c.db.QueryRowContext(ctx, `
		SELECT `+documentStagingColumns+`
		FROM document_upload_stagings
		WHERE kb_id = $1
		  AND idempotency_key = $2
		  AND state = 'bound'
		LIMIT 1
	`, kbID, idemKey)
	item, err := scanDocumentStagingItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentStagingItem{}, ErrStagingNotFound
	}
	if err != nil {
		return DocumentStagingItem{}, fmt.Errorf("get bound staging by idempotency key failed: %w", err)
	}
	return item, nil
}

func (c *Client) MarkDocumentStagingAbandoned(ctx context.Context, stagingID string, kbID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	stagingID = strings.TrimSpace(stagingID)
	kbID = strings.TrimSpace(kbID)
	if stagingID == "" || kbID == "" {
		return ErrStagingNotFound
	}
	_, err := c.db.ExecContext(ctx, `
		UPDATE document_upload_stagings
		SET state = 'abandoned',
		    state_epoch = state_epoch + 1,
		    updated_at = NOW()
		WHERE staging_id = $1
		  AND kb_id = $2
		  AND state = 'staged'
	`, stagingID, kbID)
	if err != nil {
		return fmt.Errorf("mark document staging abandoned failed: %w", err)
	}
	return nil
}

func (c *Client) ClaimStagingForCollection(ctx context.Context, stagingID string, kbID string, cleanerOwner string, stagedCutoff time.Time) (DocumentStagingItem, bool, error) {
	if c == nil || c.db == nil {
		return DocumentStagingItem{}, false, errors.New("admin store is not initialized")
	}
	stagingID = strings.TrimSpace(stagingID)
	kbID = strings.TrimSpace(kbID)
	cleanerOwner = strings.TrimSpace(cleanerOwner)
	if stagingID == "" || kbID == "" || cleanerOwner == "" {
		return DocumentStagingItem{}, false, ErrDocumentValidation
	}
	row := c.db.QueryRowContext(ctx, `
		UPDATE document_upload_stagings
		SET state = 'collectible',
		    state_epoch = state_epoch + 1,
		    cleaner_owner = $2,
		    updated_at = NOW()
		WHERE staging_id = $1
		  AND kb_id = $3
		  AND (
		    state = 'abandoned'
		    OR (state = 'staged' AND created_at <= $4)
		  )
		RETURNING `+documentStagingColumns,
		stagingID, cleanerOwner, kbID, stagedCutoff)
	item, err := scanDocumentStagingItem(row)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentStagingItem{}, false, nil
	}
	if err != nil {
		return DocumentStagingItem{}, false, fmt.Errorf("claim staging for collection failed: %w", err)
	}
	return item, true, nil
}

func (c *Client) CompleteStagingCollection(ctx context.Context, stagingID string, expectedEpoch int64) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	stagingID = strings.TrimSpace(stagingID)
	if stagingID == "" || expectedEpoch < 1 {
		return ErrDocumentValidation
	}
	res, err := c.db.ExecContext(ctx, `
		UPDATE document_upload_stagings
		SET state = 'collected',
		    state_epoch = state_epoch + 1,
		    updated_at = NOW()
		WHERE staging_id = $1
		  AND state = 'collectible'
		  AND state_epoch = $2
	`, stagingID, expectedEpoch)
	if err != nil {
		return fmt.Errorf("complete staging collection failed: %w", err)
	}
	if affected, affErr := res.RowsAffected(); affErr == nil && affected == 0 {
		return ErrStagingNotBindable
	}
	return nil
}

// BindStagedDocument binds a staged upload into knowledge_base_documents inside a single PG transaction.
// Lock order invariant (BLOCKER-6A-01): candidate S (FOR UPDATE) -> (kb_id, idempotency_key) -> (kb_id, sha256).
func (c *Client) BindStagedDocument(ctx context.Context, req DocumentBindRequest) (DocumentBindResult, error) {
	if c == nil || c.db == nil {
		return DocumentBindResult{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocumentBindResult{}, err
	}
	if err := validateDocumentBindRequest(req); err != nil {
		return DocumentBindResult{}, err
	}

	stagingID := strings.TrimSpace(req.StagingID)
	docID := strings.TrimSpace(req.DocID)
	kbID := strings.TrimSpace(req.KBID)
	shaHex := strings.ToLower(strings.TrimSpace(req.SHA256))
	idemKey := strings.TrimSpace(req.IdempotencyKey)
	fpHex := strings.ToLower(strings.TrimSpace(req.RequestFingerprint))

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocumentBindResult{}, fmt.Errorf("begin bind transaction failed: %w", err)
	}

	var rollbackArtifact func()
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
			if rollbackArtifact != nil {
				rollbackArtifact()
			}
		}
	}()

	// Step 4.1: Lock candidate staging row FOR UPDATE.
	candidateRow := tx.QueryRowContext(ctx, `
		SELECT `+documentStagingColumns+`
		FROM document_upload_stagings
		WHERE staging_id = $1 AND kb_id = $2
		FOR UPDATE
	`, stagingID, kbID)
	candidate, err := scanDocumentStagingItem(candidateRow)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && candidate.State != StagingStateStaged) {
		return DocumentBindResult{}, ErrStagingNotBindable
	}
	if err != nil {
		return DocumentBindResult{}, fmt.Errorf("lock candidate staging row failed: %w", err)
	}

	// Step 4.2: Serialize on (kb_id, idempotency_key) BEFORE (kb_id, sha256) duplicate check.
	if idemKey != "" {
		if _, lockErr := tx.ExecContext(ctx,
			"SELECT pg_advisory_xact_lock(hashtext('doc_idem'::text), hashtext($1::text))",
			kbID+"|"+idemKey,
		); lockErr != nil {
			return DocumentBindResult{}, fmt.Errorf("acquire idempotency advisory lock failed: %w", lockErr)
		}

		winnerRow := tx.QueryRowContext(ctx, `
			SELECT `+documentStagingColumns+`
			FROM document_upload_stagings
			WHERE kb_id = $1 AND idempotency_key = $2 AND state = 'bound'
			LIMIT 1
		`, kbID, idemKey)
		winner, winErr := scanDocumentStagingItem(winnerRow)
		if winErr == nil {
			if _, updErr := tx.ExecContext(ctx, `
				UPDATE document_upload_stagings
				SET state = 'abandoned',
				    state_epoch = state_epoch + 1,
				    updated_at = NOW()
				WHERE staging_id = $1 AND kb_id = $2 AND state = 'staged' AND state_epoch = $3
			`, candidate.StagingID, kbID, candidate.StateEpoch); updErr != nil {
				return DocumentBindResult{}, fmt.Errorf("abandon losing idempotent staging failed: %w", updErr)
			}
			if commitErr := tx.Commit(); commitErr != nil {
				return DocumentBindResult{}, fmt.Errorf("commit idempotent replay abandonment failed: %w", commitErr)
			}
			committed = true

			if winner.RequestFingerprint != fpHex {
				return DocumentBindResult{}, ErrIdempotencyConflict
			}
			if winner.BoundDocID == nil || strings.TrimSpace(*winner.BoundDocID) == "" {
				return DocumentBindResult{}, ErrStagingNotBindable
			}
			winningDoc, docErr := c.GetDocument(ctx, *winner.BoundDocID)
			if docErr != nil {
				return DocumentBindResult{}, docErr
			}
			return DocumentBindResult{Document: winningDoc, Staging: winner, Replay: true}, nil
		}
		if !errors.Is(winErr, sql.ErrNoRows) {
			return DocumentBindResult{}, fmt.Errorf("query bound idempotency winner failed: %w", winErr)
		}
	}

	// Step 4.3: Serialize on (kb_id, sha256) and reconcile active duplicate vs version = MAX(version)+1.
	if _, lockErr := tx.ExecContext(ctx,
		"SELECT pg_advisory_xact_lock(hashtext('doc_sha'::text), hashtext($1::text))",
		kbID+"|"+shaHex,
	); lockErr != nil {
		return DocumentBindResult{}, fmt.Errorf("acquire content advisory lock failed: %w", lockErr)
	}

	dupRows, dupErr := tx.QueryContext(ctx, `
		SELECT version, status, deleted_at
		FROM knowledge_base_documents
		WHERE kb_id = $1 AND sha256 = $2
	`, kbID, shaHex)
	if dupErr != nil {
		return DocumentBindResult{}, fmt.Errorf("query existing content versions failed: %w", dupErr)
	}
	maxVersion := 0
	hasActiveDup := false
	for dupRows.Next() {
		var ver int
		var st string
		var delAt sql.NullTime
		if scanErr := dupRows.Scan(&ver, &st, &delAt); scanErr != nil {
			_ = dupRows.Close()
			return DocumentBindResult{}, fmt.Errorf("scan content version row failed: %w", scanErr)
		}
		if ver > maxVersion {
			maxVersion = ver
		}
		if !delAt.Valid && !strings.EqualFold(strings.TrimSpace(st), DocumentStatusDeleted) {
			hasActiveDup = true
		}
	}
	if rowErr := dupRows.Err(); rowErr != nil {
		_ = dupRows.Close()
		return DocumentBindResult{}, fmt.Errorf("iterate content version rows failed: %w", rowErr)
	}
	_ = dupRows.Close()

	if hasActiveDup {
		if _, updErr := tx.ExecContext(ctx, `
			UPDATE document_upload_stagings
			SET state = 'abandoned',
			    state_epoch = state_epoch + 1,
			    updated_at = NOW()
			WHERE staging_id = $1 AND kb_id = $2 AND state = 'staged' AND state_epoch = $3
		`, candidate.StagingID, kbID, candidate.StateEpoch); updErr != nil {
			return DocumentBindResult{}, fmt.Errorf("abandon duplicate upload staging failed: %w", updErr)
		}
		if commitErr := tx.Commit(); commitErr != nil {
			return DocumentBindResult{}, fmt.Errorf("commit duplicate staging abandonment failed: %w", commitErr)
		}
		committed = true
		return DocumentBindResult{}, ErrDocumentDuplicate
	}
	nextVersion := maxVersion + 1

	// Step 4.4: Exclusive target materialization (BLOCKER-6A-02).
	finalName := strings.TrimSpace(req.Name)
	finalRelative := strings.TrimSpace(req.RelativePath)
	if req.MaterializeTarget != nil {
		allocatedRel, cleanupFn, matErr := req.MaterializeTarget(ctx)
		rollbackArtifact = cleanupFn
		if matErr != nil {
			return DocumentBindResult{}, matErr
		}
		finalRelative = strings.TrimSpace(allocatedRel)
		finalName = finalRelative
	}
	if err := ValidateDocumentRelativePath(finalRelative); err != nil {
		return DocumentBindResult{}, err
	}
	if finalName == "" {
		finalName = finalRelative
	}

	sourceType := strings.TrimSpace(req.SourceType)
	if sourceType == "" {
		sourceType = DocumentSourceTypeUpload
	}

	// Step 4.5: Insert document registry row and atomically transition staging row to 'bound'.
	docRow := tx.QueryRowContext(ctx, `
		INSERT INTO knowledge_base_documents (
			doc_id,
			kb_id,
			tenant_id,
			project_id,
			name,
			relative_path,
			source_type,
			source_uri,
			mime_type,
			size,
			sha256,
			version,
			status,
			parser_provider,
			parser_version,
			graph_status,
			vector_status,
			error_summary,
			created_by,
			updated_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, NULL, $8, $9, $10, $11, $12, NULL, NULL, $13, $14, NULL, $15, $15)
		RETURNING `+documentRegistryColumns,
		docID, kbID, strings.TrimSpace(req.TenantID), strings.TrimSpace(req.ProjectID),
		finalName, finalRelative, sourceType, req.MimeType, req.Size, shaHex,
		nextVersion, DocumentStatusUploaded, DocumentGraphStatusPending, DocumentVectorStatusPending, req.PrincipalID,
	)
	docItem, err := scanDocumentRegistryItem(docRow)
	if err != nil {
		return DocumentBindResult{}, mapDocumentConstraintError("insert bound document registry row failed", err)
	}

	boundRow := tx.QueryRowContext(ctx, `
		UPDATE document_upload_stagings
		SET state = 'bound',
		    state_epoch = state_epoch + 1,
		    bound_doc_id = $1,
		    updated_at = NOW()
		WHERE staging_id = $2
		  AND kb_id = $3
		  AND state = 'staged'
		  AND state_epoch = $4
		RETURNING `+documentStagingColumns,
		docItem.DocID, candidate.StagingID, kbID, candidate.StateEpoch,
	)
	boundStaging, bindErr := scanDocumentStagingItem(boundRow)
	if bindErr != nil {
		var pgErr *pgconn.PgError
		if errors.As(bindErr, &pgErr) && pgErr.Code == "23505" && idemKey != "" {
			_ = tx.Rollback()
			if rollbackArtifact != nil {
				rollbackArtifact()
				rollbackArtifact = nil
			}
			committed = true
			return c.recoverIdempotentConflictOrReplay(ctx, candidate.StagingID, kbID, idemKey, fpHex)
		}
		if errors.Is(bindErr, sql.ErrNoRows) {
			return DocumentBindResult{}, ErrStagingNotBindable
		}
		return DocumentBindResult{}, fmt.Errorf("transition staging to bound failed: %w", bindErr)
	}

	bindDetails := map[string]interface{}{
		"kb_id":         docItem.KBID,
		"doc_id":        docItem.DocID,
		"staging_id":    boundStaging.StagingID,
		"version":       docItem.Version,
		"relative_path": docItem.RelativePath,
	}
	if err := insertDocumentAuditTx(ctx, tx, documentAuditParams{
		OperatorID: req.PrincipalID,
		TenantID:   docItem.TenantID,
		ProjectID:  docItem.ProjectID,
		KBID:       docItem.KBID,
		TraceID:    req.TraceID,
		Action:     "document_bound",
		ResourceID: docItem.DocID,
		Details:    bindDetails,
	}); err != nil {
		return DocumentBindResult{}, err
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:      "doc_bind:" + docItem.DocID,
		TraceID:      req.TraceID,
		ActorID:      req.PrincipalID,
		ScopeType:    "kb",
		TenantID:     &docItem.TenantID,
		ProjectID:    &docItem.ProjectID,
		KBID:         &docItem.KBID,
		Action:       "document_bound",
		Resource:     "kb_document",
		ResourceID:   &docItem.DocID,
		Outcome:      "success",
		SourcePlane:  "go_control",
		DeliveryMode: "same_tx",
		Details:      bindDetails,
	}); err != nil {
		return DocumentBindResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return DocumentBindResult{}, fmt.Errorf("commit bind staged document failed: %w", err)
	}
	committed = true
	return DocumentBindResult{Document: docItem, Staging: boundStaging, Replay: false}, nil
}

func (c *Client) recoverIdempotentConflictOrReplay(ctx context.Context, candidateStagingID, kbID, idemKey, fpHex string) (DocumentBindResult, error) {
	_ = c.MarkDocumentStagingAbandoned(ctx, candidateStagingID, kbID)
	winner, err := c.GetBoundStagingByIdempotencyKey(ctx, kbID, idemKey)
	if err != nil {
		return DocumentBindResult{}, err
	}
	if winner.RequestFingerprint != fpHex {
		return DocumentBindResult{}, ErrIdempotencyConflict
	}
	if winner.BoundDocID == nil || strings.TrimSpace(*winner.BoundDocID) == "" {
		return DocumentBindResult{}, ErrStagingNotBindable
	}
	winningDoc, err := c.GetDocument(ctx, *winner.BoundDocID)
	if err != nil {
		return DocumentBindResult{}, err
	}
	return DocumentBindResult{Document: winningDoc, Staging: winner, Replay: true}, nil
}

// TombstoneDocument marks an active document as tombstoned and records document_deleted audit
// in the exact same PostgreSQL transaction (F-L03-01..02). Repeated calls are idempotent.
func (c *Client) TombstoneDocument(ctx context.Context, req DocumentTombstoneRequest) (DocumentRegistryItem, error) {
	if c == nil || c.db == nil {
		return DocumentRegistryItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocumentRegistryItem{}, err
	}
	docID := strings.TrimSpace(req.DocID)
	kbID := strings.TrimSpace(req.KBID)
	if docID == "" || kbID == "" {
		return DocumentRegistryItem{}, ErrDocumentNotFound
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("begin tombstone transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	lockRow := tx.QueryRowContext(ctx, `
		SELECT `+documentRegistryColumns+`
		FROM knowledge_base_documents
		WHERE doc_id = $1 AND kb_id = $2
		FOR UPDATE
	`, docID, kbID)
	existing, err := scanDocumentRegistryItem(lockRow)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentRegistryItem{}, ErrDocumentNotFound
	}
	if err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("lock document for tombstone failed: %w", err)
	}

	if existing.DeletedAt != nil || strings.EqualFold(existing.Status, DocumentStatusDeleted) {
		if err := tx.Commit(); err != nil {
			return DocumentRegistryItem{}, fmt.Errorf("commit idempotent tombstone failed: %w", err)
		}
		return existing, nil
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE knowledge_base_documents
		SET status = $3,
		    deleted_at = NOW(),
		    delete_epoch = delete_epoch + 1,
		    updated_by = COALESCE($4, updated_by),
		    updated_at = NOW()
		WHERE doc_id = $1 AND kb_id = $2
		RETURNING `+documentRegistryColumns,
		docID, kbID, DocumentStatusDeleted, req.OperatorID)
	tombstoned, err := scanDocumentRegistryItem(updRow)
	if err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("update document tombstone failed: %w", err)
	}

	if err := insertDocumentAuditTx(ctx, tx, documentAuditParams{
		OperatorID: req.OperatorID,
		TenantID:   tombstoned.TenantID,
		ProjectID:  tombstoned.ProjectID,
		KBID:       tombstoned.KBID,
		TraceID:    req.TraceID,
		Action:     "document_deleted",
		ResourceID: tombstoned.DocID,
		Details: map[string]interface{}{
			"kb_id":        tombstoned.KBID,
			"doc_id":       tombstoned.DocID,
			"delete_epoch": tombstoned.DeleteEpoch,
			"soft_delete":  req.SoftDelete,
		},
	}); err != nil {
		return DocumentRegistryItem{}, err
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:      fmt.Sprintf("doc_tombstone:%s:%d", tombstoned.DocID, tombstoned.DeleteEpoch),
		TraceID:      req.TraceID,
		ActorID:      req.OperatorID,
		ScopeType:    "kb",
		TenantID:     &tombstoned.TenantID,
		ProjectID:    &tombstoned.ProjectID,
		KBID:         &tombstoned.KBID,
		Action:       "document_deleted",
		Resource:     "kb_document",
		ResourceID:   &tombstoned.DocID,
		Outcome:      "success",
		SourcePlane:  "go_control",
		DeliveryMode: "same_tx",
		Details: map[string]interface{}{
			"kb_id":        tombstoned.KBID,
			"doc_id":       tombstoned.DocID,
			"delete_epoch": tombstoned.DeleteEpoch,
			"soft_delete":  req.SoftDelete,
		},
	}); err != nil {
		return DocumentRegistryItem{}, err
	}

	if err := tx.Commit(); err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("commit document tombstone failed: %w", err)
	}
	return tombstoned, nil
}

// RestoreTombstonedDocument un-tombstones a deleted document row in-place, preserving version
// and monotonic delete_epoch while recording document_restored audit in the same PG transaction.
func (c *Client) RestoreTombstonedDocument(ctx context.Context, req DocumentRestoreRequest) (DocumentRegistryItem, error) {
	if c == nil || c.db == nil {
		return DocumentRegistryItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return DocumentRegistryItem{}, err
	}
	docID := strings.TrimSpace(req.DocID)
	kbID := strings.TrimSpace(req.KBID)
	name := strings.TrimSpace(req.Name)
	relPath := strings.TrimSpace(req.RelativePath)
	shaHex := strings.ToLower(strings.TrimSpace(req.SHA256))
	if docID == "" || kbID == "" {
		return DocumentRegistryItem{}, ErrDocumentNotFound
	}
	if name == "" || len(name) > 255 || req.Size < 0 || !isHex64(shaHex) {
		return DocumentRegistryItem{}, ErrDocumentValidation
	}
	if err := ValidateDocumentRelativePath(relPath); err != nil {
		return DocumentRegistryItem{}, err
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("begin restore transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	lockRow := tx.QueryRowContext(ctx, `
		SELECT `+documentRegistryColumns+`
		FROM knowledge_base_documents
		WHERE doc_id = $1 AND kb_id = $2
		FOR UPDATE
	`, docID, kbID)
	existing, err := scanDocumentRegistryItem(lockRow)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentRegistryItem{}, ErrDocumentNotFound
	}
	if err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("lock document for restore failed: %w", err)
	}
	if existing.DeletedAt == nil && !strings.EqualFold(existing.Status, DocumentStatusDeleted) {
		return DocumentRegistryItem{}, ErrDocumentNotDeleted
	}

	updRow := tx.QueryRowContext(ctx, `
		UPDATE knowledge_base_documents
		SET status = $3,
		    deleted_at = NULL,
		    name = $4,
		    relative_path = $5,
		    mime_type = COALESCE($6, mime_type),
		    size = $7,
		    sha256 = $8,
		    graph_status = $9,
		    vector_status = $10,
		    updated_by = COALESCE($11, updated_by),
		    updated_at = NOW()
		WHERE doc_id = $1
		  AND kb_id = $2
		  AND (deleted_at IS NOT NULL OR LOWER(status) = 'deleted')
		RETURNING `+documentRegistryColumns,
		docID, kbID, DocumentStatusUploaded, name, relPath, req.MimeType, req.Size, shaHex,
		DocumentGraphStatusPending, DocumentVectorStatusPending, req.OperatorID)
	restored, err := scanDocumentRegistryItem(updRow)
	if errors.Is(err, sql.ErrNoRows) {
		return DocumentRegistryItem{}, ErrDocumentNotDeleted
	}
	if err != nil {
		return DocumentRegistryItem{}, mapDocumentConstraintError("restore tombstoned document failed", err)
	}

	if err := insertDocumentAuditTx(ctx, tx, documentAuditParams{
		OperatorID: req.OperatorID,
		TenantID:   restored.TenantID,
		ProjectID:  restored.ProjectID,
		KBID:       restored.KBID,
		TraceID:    req.TraceID,
		Action:     "document_restored",
		ResourceID: restored.DocID,
		Details: map[string]interface{}{
			"kb_id":         restored.KBID,
			"doc_id":        restored.DocID,
			"delete_epoch":  restored.DeleteEpoch,
			"version":       restored.Version,
			"relative_path": restored.RelativePath,
		},
	}); err != nil {
		return DocumentRegistryItem{}, err
	}
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:      fmt.Sprintf("doc_restore:%s:%d", restored.DocID, restored.DeleteEpoch),
		TraceID:      req.TraceID,
		ActorID:      req.OperatorID,
		ScopeType:    "kb",
		TenantID:     &restored.TenantID,
		ProjectID:    &restored.ProjectID,
		KBID:         &restored.KBID,
		Action:       "document_restored",
		Resource:     "kb_document",
		ResourceID:   &restored.DocID,
		Outcome:      "success",
		SourcePlane:  "go_control",
		DeliveryMode: "same_tx",
		Details: map[string]interface{}{
			"kb_id":         restored.KBID,
			"doc_id":        restored.DocID,
			"delete_epoch":  restored.DeleteEpoch,
			"version":       restored.Version,
			"relative_path": restored.RelativePath,
		},
	}); err != nil {
		return DocumentRegistryItem{}, err
	}

	if err := tx.Commit(); err != nil {
		return DocumentRegistryItem{}, fmt.Errorf("commit document restore failed: %w", err)
	}
	return restored, nil
}

type documentAuditParams struct {
	OperatorID *int
	TenantID   string
	ProjectID  string
	KBID       string
	TraceID    *string
	Action     string
	ResourceID string
	Details    map[string]interface{}
}

func insertDocumentAuditTx(ctx context.Context, tx *sql.Tx, params documentAuditParams) error {
	encodedDetails, err := json.Marshal(params.Details)
	if err != nil {
		return fmt.Errorf("encode document audit details failed: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO admin_logs (
			user_id,
			operator_id,
			tenant_id,
			project_id,
			kb_id,
			trace_id,
			action,
			resource,
			resource_id,
			details,
			status
		)
		VALUES ($1, $1, $2, $3, $4, $5, $6, 'kb_document', $7, $8, 'success')
	`, params.OperatorID, params.TenantID, params.ProjectID, params.KBID, params.TraceID, params.Action, params.ResourceID, string(encodedDetails)); err != nil {
		return fmt.Errorf("insert document audit log failed: %w", err)
	}
	return nil
}

func scanDocumentStagingItem(scanner kbRowScanner) (DocumentStagingItem, error) {
	var item DocumentStagingItem
	var principalID sql.NullInt64
	var idemKey sql.NullString
	var boundDocID sql.NullString
	var cleanerOwner sql.NullString
	if err := scanner.Scan(
		&item.ID,
		&item.StagingID,
		&item.KBID,
		&item.TenantID,
		&item.ProjectID,
		&principalID,
		&idemKey,
		&item.RequestFingerprint,
		&item.OriginalName,
		&item.StagedRelPath,
		&item.Size,
		&item.SHA256,
		&item.State,
		&item.StateEpoch,
		&boundDocID,
		&cleanerOwner,
		&item.CreatedAt,
		&item.UpdatedAt,
	); err != nil {
		return DocumentStagingItem{}, err
	}
	item.PrincipalID = intPtrFromNull(principalID)
	item.IdempotencyKey = stringPtrFromNull(idemKey)
	item.BoundDocID = stringPtrFromNull(boundDocID)
	item.CleanerOwner = stringPtrFromNull(cleanerOwner)
	return item, nil
}

func validateStagingCreateRequest(req DocumentStagingCreateRequest) error {
	if strings.TrimSpace(req.StagingID) == "" || len(req.StagingID) > 64 {
		return ErrDocumentValidation
	}
	if strings.TrimSpace(req.KBID) == "" || len(req.KBID) > 100 ||
		strings.TrimSpace(req.TenantID) == "" || len(req.TenantID) > 100 ||
		strings.TrimSpace(req.ProjectID) == "" || len(req.ProjectID) > 100 {
		return ErrDocumentValidation
	}
	if len(strings.TrimSpace(req.IdempotencyKey)) > 128 {
		return ErrDocumentValidation
	}
	if strings.TrimSpace(req.OriginalName) == "" || len(req.OriginalName) > 255 {
		return ErrDocumentValidation
	}
	if req.Size < 0 || !isHex64(strings.ToLower(strings.TrimSpace(req.SHA256))) || !isHex64(strings.ToLower(strings.TrimSpace(req.RequestFingerprint))) {
		return ErrDocumentValidation
	}
	if err := ValidateDocumentRelativePath(req.StagedRelPath); err != nil {
		return err
	}
	return nil
}

func validateDocumentBindRequest(req DocumentBindRequest) error {
	if strings.TrimSpace(req.StagingID) == "" || len(req.StagingID) > 64 ||
		strings.TrimSpace(req.DocID) == "" || len(req.DocID) > 64 {
		return ErrDocumentValidation
	}
	if strings.TrimSpace(req.KBID) == "" || len(req.KBID) > 100 ||
		strings.TrimSpace(req.TenantID) == "" || len(req.TenantID) > 100 ||
		strings.TrimSpace(req.ProjectID) == "" || len(req.ProjectID) > 100 {
		return ErrDocumentValidation
	}
	if req.Size < 0 || !isHex64(strings.ToLower(strings.TrimSpace(req.SHA256))) {
		return ErrDocumentValidation
	}
	idem := strings.TrimSpace(req.IdempotencyKey)
	if len(idem) > 128 {
		return ErrDocumentValidation
	}
	if idem != "" && !isHex64(strings.ToLower(strings.TrimSpace(req.RequestFingerprint))) {
		return ErrDocumentValidation
	}
	if req.MaterializeTarget == nil {
		if strings.TrimSpace(req.Name) == "" || len(req.Name) > 255 {
			return ErrDocumentValidation
		}
		if err := ValidateDocumentRelativePath(req.RelativePath); err != nil {
			return err
		}
	}
	return nil
}
