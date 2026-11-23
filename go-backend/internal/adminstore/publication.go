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
	"sort"
	"strings"
	"time"
)

var (
	ErrPublicationNotFound   = errors.New("publication not found")
	ErrPublicationValidation = errors.New("publication validation failed")
)

// ChunkRevisionPair represents a single current chunk revision used in canonical digest computation.
type ChunkRevisionPair struct {
	ChunkID         string
	ContentRevision int64
}

// PublicationInfo represents the current published pointer and staleness probe for one document.
type PublicationInfo struct {
	KBID                 string    `json:"kb_id"`
	DocID                string    `json:"doc_id"`
	CurrentGeneration    int64     `json:"current_generation"`
	CurrentManifestID    string    `json:"current_manifest_id"`
	CurrentSourceVersion *int64    `json:"current_source_version,omitempty"`
	CurrentDeleteEpoch   int64     `json:"current_delete_epoch"`
	RevisionDigest       string    `json:"revision_digest"`
	GraphNamespace       string    `json:"graph_namespace"`
	VectorNamespace      *string   `json:"vector_namespace,omitempty"`
	GraphStatus          string    `json:"graph_status"`
	VectorStatus         string    `json:"vector_status"`
	Stale                bool      `json:"stale"`
	Version              int       `json:"version"`
	UpdatedAt            time.Time `json:"updated_at"`
}

// PublicationPinItem describes a finite reader lease pin on a published or retired manifest.
type PublicationPinItem struct {
	PinID      string     `json:"pin_id"`
	ManifestID string     `json:"manifest_id"`
	KBID       string     `json:"kb_id"`
	DocID      string     `json:"doc_id"`
	Generation int64      `json:"generation"`
	ReaderID   string     `json:"reader_id"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
}

// GCClaimResult describes the result of ClaimManifestForGC.
type GCClaimResult struct {
	Claimed           bool   `json:"claimed"`
	ManifestID        string `json:"manifest_id"`
	CleaningEpoch     int64  `json:"cleaning_epoch"`
	CleaningClaimedBy string `json:"cleaning_claimed_by,omitempty"`
	Reason            string `json:"reason,omitempty"`
}

// ComputeRevisionDigest computes the cross-runtime canonical §3.3 SHA-256 digest in UTF-8 byte order.
// Returns "" when pairs is empty (sentinel never matching a published digest).
func ComputeRevisionDigest(pairs []ChunkRevisionPair) string {
	if len(pairs) == 0 {
		return ""
	}
	sorted := make([]ChunkRevisionPair, len(pairs))
	copy(sorted, pairs)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].ChunkID < sorted[j].ChunkID
	})
	var sb strings.Builder
	for i, p := range sorted {
		if i > 0 {
			sb.WriteByte('\n')
		}
		fmt.Fprintf(&sb, "%s:%d", p.ChunkID, p.ContentRevision)
	}
	sum := sha256.Sum256([]byte(sb.String()))
	return hex.EncodeToString(sum[:])
}

func randomHex16() string {
	var buf [16]byte
	_, _ = rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

// GetCurrentPublication loads the active published pointer for (kbID, docID) and computes live staleness.
func (c *Client) GetCurrentPublication(ctx context.Context, kbID string, docID string) (PublicationInfo, error) {
	if c == nil || c.db == nil {
		return PublicationInfo{}, errors.New("admin store is not initialized")
	}
	kbID = strings.TrimSpace(kbID)
	docID = strings.TrimSpace(docID)
	if kbID == "" || docID == "" {
		return PublicationInfo{}, ErrPublicationNotFound
	}

	var info PublicationInfo
	var srcVer sql.NullInt64
	var vecNS sql.NullString
	err := c.db.QueryRowContext(ctx, `
		SELECT dp.kb_id, dp.doc_id, dp.current_generation, dp.current_manifest_id,
		       dp.current_source_version, dp.current_delete_epoch, dp.current_revision_digest,
		       pm.graph_namespace, pm.vector_namespace, pm.graph_status, pm.vector_status,
		       dp.version, dp.updated_at
		FROM document_publications dp
		JOIN publication_manifests pm
		  ON pm.manifest_id = dp.current_manifest_id
		 AND pm.kb_id = dp.kb_id
		 AND pm.doc_id = dp.doc_id
		JOIN knowledge_base_documents d
		  ON d.kb_id = dp.kb_id
		 AND d.doc_id = dp.doc_id
		WHERE dp.kb_id = $1
		  AND dp.doc_id = $2
		  AND pm.state = 'published'
		  AND d.deleted_at IS NULL
		  AND LOWER(d.status) <> 'deleted'
	`, kbID, docID).Scan(
		&info.KBID,
		&info.DocID,
		&info.CurrentGeneration,
		&info.CurrentManifestID,
		&srcVer,
		&info.CurrentDeleteEpoch,
		&info.RevisionDigest,
		&info.GraphNamespace,
		&vecNS,
		&info.GraphStatus,
		&info.VectorStatus,
		&info.Version,
		&info.UpdatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicationInfo{}, ErrPublicationNotFound
	}
	if err != nil {
		return PublicationInfo{}, fmt.Errorf("query current publication failed: %w", err)
	}
	if srcVer.Valid {
		v := srcVer.Int64
		info.CurrentSourceVersion = &v
	}
	if vecNS.Valid {
		v := vecNS.String
		info.VectorNamespace = &v
	}

	rows, err := c.db.QueryContext(ctx, `
		SELECT chunk_id, content_revision
		FROM chunk_revisions
		WHERE kb_id = $1 AND doc_id = $2 AND revision_status = 'current'
		ORDER BY chunk_id ASC
	`, kbID, docID)
	if err != nil {
		return PublicationInfo{}, fmt.Errorf("query live chunk revisions failed: %w", err)
	}
	defer rows.Close()

	var pairs []ChunkRevisionPair
	for rows.Next() {
		var pair ChunkRevisionPair
		if err := rows.Scan(&pair.ChunkID, &pair.ContentRevision); err != nil {
			return PublicationInfo{}, fmt.Errorf("scan chunk revision pair failed: %w", err)
		}
		pairs = append(pairs, pair)
	}
	if err := rows.Err(); err != nil {
		return PublicationInfo{}, fmt.Errorf("iterate chunk revisions failed: %w", err)
	}

	liveDigest := ComputeRevisionDigest(pairs)
	info.Stale = liveDigest == "" || liveDigest != info.RevisionDigest
	return info, nil
}

// AcquireReaderPin acquires a finite reader pin protecting a published or retired manifest.
func (c *Client) AcquireReaderPin(ctx context.Context, manifestID string, readerID string, ttl time.Duration) (PublicationPinItem, error) {
	if c == nil || c.db == nil {
		return PublicationPinItem{}, errors.New("admin store is not initialized")
	}
	manifestID = strings.TrimSpace(manifestID)
	readerID = strings.TrimSpace(readerID)
	if manifestID == "" || readerID == "" || ttl <= 0 {
		return PublicationPinItem{}, ErrPublicationValidation
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return PublicationPinItem{}, fmt.Errorf("begin tx for reader pin failed: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var kbID, docID, state string
	var generation int64
	err = tx.QueryRowContext(ctx, `
		SELECT kb_id, doc_id, generation, state
		FROM publication_manifests
		WHERE manifest_id = $1
		FOR UPDATE
	`, manifestID).Scan(&kbID, &docID, &generation, &state)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicationPinItem{}, ErrPublicationNotFound
	}
	if err != nil {
		return PublicationPinItem{}, fmt.Errorf("lock manifest for reader pin failed: %w", err)
	}
	if state != "published" && state != "retired" {
		return PublicationPinItem{}, ErrPublicationValidation
	}

	pinID := "pin-" + randomHex16()
	ttlMicros := ttl.Microseconds()
	var item PublicationPinItem
	item.PinID = pinID
	item.ManifestID = manifestID
	item.KBID = kbID
	item.DocID = docID
	item.Generation = generation
	item.ReaderID = readerID
	err = tx.QueryRowContext(ctx, `
		INSERT INTO publication_reader_pins (
			pin_id, manifest_id, kb_id, doc_id, generation, reader_id, expires_at, created_at
		) VALUES (
			$1, $2, $3, $4, $5, $6, clock_timestamp() + ($7 * interval '1 microsecond'), clock_timestamp()
		)
		RETURNING expires_at, created_at
	`, pinID, manifestID, kbID, docID, generation, readerID, ttlMicros).Scan(&item.ExpiresAt, &item.CreatedAt)
	if err != nil {
		return PublicationPinItem{}, fmt.Errorf("insert publication reader pin failed: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return PublicationPinItem{}, fmt.Errorf("commit reader pin failed: %w", err)
	}
	return item, nil
}

// ReleaseReaderPin marks an active reader pin as released.
func (c *Client) ReleaseReaderPin(ctx context.Context, pinID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	pinID = strings.TrimSpace(pinID)
	if pinID == "" {
		return ErrPublicationNotFound
	}
	var out string
	err := c.db.QueryRowContext(ctx, `
		UPDATE publication_reader_pins
		SET released_at = COALESCE(released_at, clock_timestamp())
		WHERE pin_id = $1
		RETURNING pin_id
	`, pinID).Scan(&out)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPublicationNotFound
	}
	if err != nil {
		return fmt.Errorf("release reader pin failed: %w", err)
	}
	return nil
}

// ClaimManifestForGC attempts a §P1a lock-ordered exclusive GC claim on a retired manifest.
func (c *Client) ClaimManifestForGC(ctx context.Context, manifestID string, cleanerID string) (GCClaimResult, error) {
	if c == nil || c.db == nil {
		return GCClaimResult{}, errors.New("admin store is not initialized")
	}
	manifestID = strings.TrimSpace(manifestID)
	cleanerID = strings.TrimSpace(cleanerID)
	if manifestID == "" || cleanerID == "" {
		return GCClaimResult{}, ErrPublicationValidation
	}

	var kbID, docID string
	err := c.db.QueryRowContext(ctx, `
		SELECT kb_id, doc_id FROM publication_manifests WHERE manifest_id = $1
	`, manifestID).Scan(&kbID, &docID)
	if errors.Is(err, sql.ErrNoRows) {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "MANIFEST_NOT_FOUND"}, nil
	}
	if err != nil {
		return GCClaimResult{}, fmt.Errorf("lookup manifest meta for GC failed: %w", err)
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return GCClaimResult{}, fmt.Errorf("begin tx for GC claim failed: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// §P1a: document_publications -> publication_manifests -> publication_reader_pins -> admin_job_targets -> document_upload_stagings
	var currentManifestID string
	hasPub := true
	err = tx.QueryRowContext(ctx, `
		SELECT current_manifest_id
		FROM document_publications
		WHERE kb_id = $1 AND doc_id = $2
		ORDER BY kb_id ASC, doc_id ASC
		FOR UPDATE
	`, kbID, docID).Scan(&currentManifestID)
	if errors.Is(err, sql.ErrNoRows) {
		hasPub = false
	} else if err != nil {
		return GCClaimResult{}, fmt.Errorf("lock document_publications for GC failed: %w", err)
	}

	var state, vecStatus, fileKey, gcLegsRaw string
	var vecNS, stagingID sql.NullString
	var vecReq, legalHold, historyHold, retSet, retExpired bool
	var cleaningEpoch int64
	err = tx.QueryRowContext(ctx, `
		SELECT state, vector_required, vector_status, vector_namespace, file_key, staging_id,
		       legal_hold, history_hold, (retention_until IS NOT NULL),
		       COALESCE(retention_until <= clock_timestamp(), FALSE),
		       cleaning_epoch, COALESCE(gc_legs_json, '')
		FROM publication_manifests
		WHERE manifest_id = $1
		ORDER BY manifest_id ASC
		FOR UPDATE
	`, manifestID).Scan(
		&state, &vecReq, &vecStatus, &vecNS, &fileKey, &stagingID,
		&legalHold, &historyHold, &retSet, &retExpired, &cleaningEpoch, &gcLegsRaw,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "MANIFEST_NOT_FOUND"}, nil
	}
	if err != nil {
		return GCClaimResult{}, fmt.Errorf("lock manifest for GC failed: %w", err)
	}

	pinRows, err := tx.QueryContext(ctx, `
		SELECT (released_at IS NULL AND expires_at > clock_timestamp()) AS active
		FROM publication_reader_pins
		WHERE manifest_id = $1
		ORDER BY pin_id ASC
		FOR UPDATE
	`, manifestID)
	if err != nil {
		return GCClaimResult{}, fmt.Errorf("lock reader pins for GC failed: %w", err)
	}
	activePins := 0
	for pinRows.Next() {
		var active bool
		if err := pinRows.Scan(&active); err != nil {
			_ = pinRows.Close()
			return GCClaimResult{}, err
		}
		if active {
			activePins++
		}
	}
	_ = pinRows.Close()

	var legsMap map[string]string
	if err := json.Unmarshal([]byte(gcLegsRaw), &legsMap); err != nil {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "INVALID_GC_LEGS"}, nil
	}
	legFile := strings.TrimSpace(legsMap["file"])
	legGraph := strings.TrimSpace(legsMap["graph"])
	legVec, hasVecKey := legsMap["vector"]
	legVec = strings.TrimSpace(legVec)
	if !hasVecKey || legFile == "" || legGraph == "" {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "MISSING_GC_LEG_KEY"}, nil
	}
	vecUnconfigured := (vecStatus == "skipped" || vecStatus == "unavailable") && !vecReq && strings.TrimSpace(vecNS.String) == ""
	if legVec == "" && !vecUnconfigured {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "MISSING_VECTOR_LEG_KEY"}, nil
	}
	if state != "retired" || (hasPub && currentManifestID == manifestID) {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "NOT_RETIRED_OR_CURRENT"}, nil
	}
	if legalHold || historyHold {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "HOLD_ACTIVE"}, nil
	}
	if !retSet || !retExpired {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "RETENTION_NOT_EXPIRED"}, nil
	}
	if activePins > 0 {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "ACTIVE_READER_PIN"}, nil
	}

	var liveTarget int
	err = tx.QueryRowContext(ctx, `
		SELECT 1
		FROM admin_job_targets
		WHERE kb_id = $1 AND doc_id = $2 AND state IN ('pending', 'running')
		ORDER BY kb_id ASC, doc_id ASC
		LIMIT 1
		FOR UPDATE
	`, kbID, docID).Scan(&liveTarget)
	if err == nil {
		return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "LIVE_JOB_TARGET"}, nil
	} else if !errors.Is(err, sql.ErrNoRows) {
		return GCClaimResult{}, fmt.Errorf("check live job targets for GC failed: %w", err)
	}

	stRows, err := tx.QueryContext(ctx, `
		SELECT staging_id, state, staged_rel_path, COALESCE(bound_doc_id, '')
		FROM document_upload_stagings
		WHERE kb_id = $1 AND state IN ('staged', 'bound')
		ORDER BY staging_id ASC
		FOR UPDATE
	`, kbID)
	if err != nil {
		return GCClaimResult{}, fmt.Errorf("check live upload stagings for GC failed: %w", err)
	}
	mSid := strings.TrimSpace(stagingID.String)
	mFileKey := strings.TrimSpace(fileKey)
	for stRows.Next() {
		var sid, stState, stPath, boundDoc string
		if err := stRows.Scan(&sid, &stState, &stPath, &boundDoc); err != nil {
			_ = stRows.Close()
			return GCClaimResult{}, err
		}
		match := (mSid != "" && sid == mSid) || stPath == legFile || stPath == mFileKey
		if !match {
			continue
		}
		if stState == "staged" || (stState == "bound" && boundDoc == docID) {
			_ = stRows.Close()
			return GCClaimResult{Claimed: false, ManifestID: manifestID, Reason: "LIVE_STAGING_BINDING"}, nil
		}
	}
	_ = stRows.Close()

	newEpoch := cleaningEpoch + 1
	if _, err := tx.ExecContext(ctx, `
		UPDATE publication_manifests
		SET state = 'cleaning',
		    cleaning_claimed_by = $2,
		    cleaning_epoch = $3,
		    full_purged = FALSE,
		    updated_at = clock_timestamp()
		WHERE manifest_id = $1
	`, manifestID, cleanerID, newEpoch); err != nil {
		return GCClaimResult{}, fmt.Errorf("update manifest to cleaning failed: %w", err)
	}

	vecInitStatus := "pending"
	if legVec == "" && vecUnconfigured {
		vecInitStatus = "skipped"
	}
	for _, leg := range []struct {
		name   string
		key    string
		status string
	}{
		{"file", legFile, "pending"},
		{"graph", legGraph, "pending"},
		{"vector", legVec, vecInitStatus},
	} {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO publication_gc_ledger (manifest_id, leg, artifact_key, status, attempts, last_error, updated_at)
			VALUES ($1, $2, $3, $4, 0, NULL, clock_timestamp())
			ON CONFLICT (manifest_id, leg) DO UPDATE
			SET artifact_key = CASE WHEN publication_gc_ledger.status IN ('done', 'skipped') THEN publication_gc_ledger.artifact_key ELSE EXCLUDED.artifact_key END,
			    status = CASE WHEN publication_gc_ledger.status IN ('done', 'skipped') THEN publication_gc_ledger.status ELSE EXCLUDED.status END,
			    updated_at = clock_timestamp()
		`, manifestID, leg.name, leg.key, leg.status); err != nil {
			return GCClaimResult{}, fmt.Errorf("seed gc ledger leg %s failed: %w", leg.name, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return GCClaimResult{}, fmt.Errorf("commit GC claim failed: %w", err)
	}
	return GCClaimResult{
		Claimed:           true,
		ManifestID:        manifestID,
		CleaningEpoch:     newEpoch,
		CleaningClaimedBy: cleanerID,
	}, nil
}
