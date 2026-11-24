package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/authz"
)

var (
	ErrAuthVersionRevoked      = fmt.Errorf("%w: snapshot auth_version revoked", authz.ErrTokenRevoked)
	ErrDocumentTombstoned      = errors.New("document deleted or tombstoned")
	ErrSnapshotExpired         = errors.New("read snapshot pin expired")
	ErrSnapshotPinLost         = fmt.Errorf("%w: pin missing or released", ErrSnapshotExpired)
	ErrSnapshotManifestInvalid = errors.New("read snapshot manifest invalid")
	ErrSpaceGrantRevoked       = fmt.Errorf("%w: space membership revoked or grant_version drifted", ErrSnapshotPinLost)
)

type ReadSnapshotRequest struct {
	KBIDs               []string
	DocIDs              []string
	ManifestIDs         []string
	ReaderID            string
	TTL                 time.Duration
	OperatorID          *int
	ExpectedAuthVersion *int64
	RequireAuthVersion  bool
	SpaceUID            string
	SpaceGrantVersion   int64
	UserID              int64
}

type AllowedDocumentSnapshot struct {
	KBID            string
	DocID           string
	Generation      int64
	ManifestID      string
	ManifestState   string
	DeleteEpoch     int64
	SourceVersion   *int64
	RevisionDigest  string
	GraphNamespace  string
	VectorNamespace *string
	GraphStatus     string
	VectorStatus    string
	ChunkRevisions  map[string]int64
}

type ReadSnapshot struct {
	SnapshotID          string
	ReaderID            string
	OperatorID          *int
	ExpectedAuthVersion *int64
	RequireAuthVersion  bool
	SpaceUID            string
	SpaceGrantVersion   int64
	UserID              int64
	KBIDs               []string
	AllowedDocs         map[string]AllowedDocumentSnapshot
	PinIDs              []string
	ManifestPinMap      map[string]string
	HistoricalReplay    bool
}

func SnapshotDocKey(kbID string, docID string) string {
	return strings.TrimSpace(kbID) + "\x00" + strings.TrimSpace(docID)
}

func (s ReadSnapshot) GetAllowed(kbID string, docID string) (AllowedDocumentSnapshot, bool) {
	if len(s.AllowedDocs) == 0 {
		return AllowedDocumentSnapshot{}, false
	}
	v, ok := s.AllowedDocs[SnapshotDocKey(kbID, docID)]
	return v, ok
}

func (s ReadSnapshot) AllowsSource(kbID string, docID string, generation int64) bool {
	allowed, ok := s.GetAllowed(kbID, docID)
	if !ok {
		return false
	}
	return allowed.Generation == generation
}

func cleanUniqueSlice(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		v := strings.TrimSpace(raw)
		if v == "" {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func parseChunkRevisionSetJSON(raw string) map[string]int64 {
	var parsed map[string]interface{}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil || parsed == nil {
		return map[string]int64{}
	}
	out := make(map[string]int64, len(parsed))
	for k, v := range parsed {
		cid := strings.TrimSpace(k)
		if cid == "" {
			continue
		}
		switch num := v.(type) {
		case float64:
			out[cid] = int64(num)
		case int64:
			out[cid] = num
		case string:
			if parsedInt, err := strconv.ParseInt(strings.TrimSpace(num), 10, 64); err == nil {
				out[cid] = parsedInt
			}
		}
	}
	return out
}

// OpenReadSnapshot resolves published (or explicitly requested retired) manifests and pins them under §P1a lock order.
func (c *Client) OpenReadSnapshot(ctx context.Context, req ReadSnapshotRequest) (ReadSnapshot, error) {
	if c == nil || c.db == nil {
		return ReadSnapshot{}, errors.New("admin store is not initialized")
	}
	cleanKBs := cleanUniqueSlice(req.KBIDs)
	cleanReader := strings.TrimSpace(req.ReaderID)
	if len(cleanKBs) == 0 || cleanReader == "" || req.TTL <= 0 {
		return ReadSnapshot{}, ErrPublicationValidation
	}
	if req.RequireAuthVersion {
		if req.OperatorID == nil || *req.OperatorID < 1 || req.ExpectedAuthVersion == nil || *req.ExpectedAuthVersion < 1 {
			return ReadSnapshot{}, ErrAuthVersionRevoked
		}
	}

	cleanDocs := cleanUniqueSlice(req.DocIDs)
	cleanManifests := cleanUniqueSlice(req.ManifestIDs)

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ReadSnapshot{}, fmt.Errorf("begin tx for read snapshot failed: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if req.OperatorID != nil {
		var isActive bool
		var dbAV int64
		err = tx.QueryRowContext(ctx, `
			SELECT is_active, COALESCE(auth_version, 1)
			FROM admin_users
			WHERE id = $1
			ORDER BY id ASC
			FOR UPDATE
		`, *req.OperatorID).Scan(&isActive, &dbAV)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !isActive) {
			return ReadSnapshot{}, ErrAuthVersionRevoked
		}
		if err != nil {
			return ReadSnapshot{}, fmt.Errorf("lock admin_users for read snapshot failed: %w", err)
		}
		if req.RequireAuthVersion || req.ExpectedAuthVersion != nil {
			if req.ExpectedAuthVersion == nil || dbAV != *req.ExpectedAuthVersion {
				return ReadSnapshot{}, ErrAuthVersionRevoked
			}
		}
	}

	type docMeta struct {
		KBID        string
		DocID       string
		DeleteEpoch int64
		Active      bool
	}
	var docRows *sql.Rows
	if req.DocIDs != nil {
		if len(cleanDocs) == 0 {
			docRows, err = tx.QueryContext(ctx, `
				SELECT kb_id, doc_id, delete_epoch, FALSE
				FROM knowledge_base_documents WHERE 1 = 0
			`)
		} else {
			docRows, err = tx.QueryContext(ctx, `
				SELECT kb_id, doc_id, delete_epoch,
				       (deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted') AS active
				FROM knowledge_base_documents
				WHERE kb_id = ANY($1) AND doc_id = ANY($2)
				ORDER BY kb_id ASC, doc_id ASC
				FOR UPDATE
			`, cleanKBs, cleanDocs)
		}
	} else {
		docRows, err = tx.QueryContext(ctx, `
			SELECT kb_id, doc_id, delete_epoch,
			       (deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted') AS active
			FROM knowledge_base_documents
			WHERE kb_id = ANY($1)
			ORDER BY kb_id ASC, doc_id ASC
			FOR UPDATE
		`, cleanKBs)
	}
	if err != nil {
		return ReadSnapshot{}, fmt.Errorf("lock documents for read snapshot failed: %w", err)
	}
	allDocs := make(map[string]docMeta)
	activeDocs := make(map[string]docMeta)
	for docRows.Next() {
		var item docMeta
		if err := docRows.Scan(&item.KBID, &item.DocID, &item.DeleteEpoch, &item.Active); err != nil {
			_ = docRows.Close()
			return ReadSnapshot{}, err
		}
		key := SnapshotDocKey(item.KBID, item.DocID)
		allDocs[key] = item
		if item.Active {
			activeDocs[key] = item
		}
	}
	_ = docRows.Close()

	type manifestRow struct {
		ManifestID    string
		KBID          string
		DocID         string
		Generation    int64
		SourceVersion *int64
		Digest        string
		GraphNS       string
		VectorNS      *string
		GraphStatus   string
		VectorStatus  string
		State         string
		ChunkSetJSON  string
		DeleteEpoch   int64
	}
	var resolved []manifestRow

	loadManifestByIDs := func(ids []string) (map[string]manifestRow, error) {
		sortedIDs := make([]string, len(ids))
		copy(sortedIDs, ids)
		sort.Strings(sortedIDs)
		rows, qerr := tx.QueryContext(ctx, `
			SELECT manifest_id, kb_id, doc_id, generation, source_version, revision_digest,
			       graph_namespace, vector_namespace, graph_status, vector_status, state,
			       COALESCE(chunk_revision_set_json, '{}'), COALESCE(delete_epoch, 0)
			FROM publication_manifests
			WHERE manifest_id = ANY($1)
			ORDER BY manifest_id ASC
			FOR UPDATE
		`, sortedIDs)
		if qerr != nil {
			return nil, qerr
		}
		defer rows.Close()
		out := make(map[string]manifestRow, len(sortedIDs))
		for rows.Next() {
			var mr manifestRow
			var sv sql.NullInt64
			var vns sql.NullString
			if err := rows.Scan(&mr.ManifestID, &mr.KBID, &mr.DocID, &mr.Generation, &sv, &mr.Digest, &mr.GraphNS, &vns, &mr.GraphStatus, &mr.VectorStatus, &mr.State, &mr.ChunkSetJSON, &mr.DeleteEpoch); err != nil {
				return nil, err
			}
			if sv.Valid {
				v := sv.Int64
				mr.SourceVersion = &v
			}
			if vns.Valid {
				v := vns.String
				mr.VectorNS = &v
			}
			out[mr.ManifestID] = mr
		}
		return out, rows.Err()
	}

	if len(cleanManifests) == 0 {
		var pubRows *sql.Rows
		if req.DocIDs != nil {
			if len(cleanDocs) == 0 {
				pubRows, err = tx.QueryContext(ctx, `SELECT kb_id, doc_id, current_manifest_id FROM document_publications WHERE 1 = 0`)
			} else {
				pubRows, err = tx.QueryContext(ctx, `
					SELECT kb_id, doc_id, current_manifest_id
					FROM document_publications
					WHERE kb_id = ANY($1) AND doc_id = ANY($2)
					ORDER BY kb_id ASC, doc_id ASC
					FOR UPDATE
				`, cleanKBs, cleanDocs)
			}
		} else {
			pubRows, err = tx.QueryContext(ctx, `
				SELECT kb_id, doc_id, current_manifest_id
				FROM document_publications
				WHERE kb_id = ANY($1)
				ORDER BY kb_id ASC, doc_id ASC
				FOR UPDATE
			`, cleanKBs)
		}
		if err != nil {
			return ReadSnapshot{}, fmt.Errorf("lock document_publications failed: %w", err)
		}
		type pubPair struct {
			kbID, docID, manifestID string
		}
		var pubs []pubPair
		midSet := make(map[string]struct{})
		for pubRows.Next() {
			var p pubPair
			if err := pubRows.Scan(&p.kbID, &p.docID, &p.manifestID); err != nil {
				_ = pubRows.Close()
				return ReadSnapshot{}, err
			}
			pubs = append(pubs, p)
			if strings.TrimSpace(p.manifestID) != "" {
				midSet[p.manifestID] = struct{}{}
			}
		}
		_ = pubRows.Close()

		if len(midSet) > 0 {
			mids := make([]string, 0, len(midSet))
			for id := range midSet {
				mids = append(mids, id)
			}
			byID, merr := loadManifestByIDs(mids)
			if merr != nil {
				return ReadSnapshot{}, merr
			}
			for _, p := range pubs {
				dm, ok := activeDocs[SnapshotDocKey(p.kbID, p.docID)]
				if !ok {
					continue
				}
				mr, mok := byID[p.manifestID]
				if !mok || mr.State != "published" || mr.KBID != p.kbID || mr.DocID != p.docID || mr.DeleteEpoch != dm.DeleteEpoch {
					continue
				}
				resolved = append(resolved, mr)
			}
		}
	} else {
		byID, merr := loadManifestByIDs(cleanManifests)
		if merr != nil {
			return ReadSnapshot{}, merr
		}
		kbSet := make(map[string]struct{}, len(cleanKBs))
		for _, k := range cleanKBs {
			kbSet[k] = struct{}{}
		}
		var docSet map[string]struct{}
		if req.DocIDs != nil {
			docSet = make(map[string]struct{}, len(cleanDocs))
			for _, d := range cleanDocs {
				docSet[d] = struct{}{}
			}
		}
		seenDocs := make(map[string]struct{})
		sortedReq := make([]string, len(cleanManifests))
		copy(sortedReq, cleanManifests)
		sort.Strings(sortedReq)
		for _, mid := range sortedReq {
			mr, ok := byID[mid]
			if !ok {
				return ReadSnapshot{}, ErrSnapshotManifestInvalid
			}
			if _, ok := kbSet[mr.KBID]; !ok {
				return ReadSnapshot{}, ErrSnapshotManifestInvalid
			}
			if docSet != nil {
				if _, ok := docSet[mr.DocID]; !ok {
					return ReadSnapshot{}, ErrSnapshotManifestInvalid
				}
			}
			dk := SnapshotDocKey(mr.KBID, mr.DocID)
			if _, dup := seenDocs[dk]; dup {
				return ReadSnapshot{}, ErrSnapshotManifestInvalid
			}
			seenDocs[dk] = struct{}{}
			dm, ok := activeDocs[dk]
			if !ok {
				if _, existed := allDocs[dk]; existed {
					return ReadSnapshot{}, ErrDocumentTombstoned
				}
				return ReadSnapshot{}, ErrSnapshotManifestInvalid
			}
			if (mr.State != "published" && mr.State != "retired") || mr.DeleteEpoch != dm.DeleteEpoch {
				return ReadSnapshot{}, ErrSnapshotManifestInvalid
			}
			resolved = append(resolved, mr)
		}
	}

	snap := ReadSnapshot{
		SnapshotID:          "rs-" + randomHex16(),
		ReaderID:            cleanReader,
		OperatorID:          req.OperatorID,
		ExpectedAuthVersion: req.ExpectedAuthVersion,
		RequireAuthVersion:  req.RequireAuthVersion,
		SpaceUID:            strings.TrimSpace(req.SpaceUID),
		SpaceGrantVersion:   req.SpaceGrantVersion,
		UserID:              req.UserID,
		KBIDs:               cleanKBs,
		AllowedDocs:         make(map[string]AllowedDocumentSnapshot, len(resolved)),
		PinIDs:              make([]string, 0, len(resolved)),
		ManifestPinMap:      make(map[string]string, len(resolved)),
		HistoricalReplay:    len(cleanManifests) > 0,
	}

	if len(resolved) == 0 {
		_ = tx.Rollback()
		return snap, nil
	}

	sort.Slice(resolved, func(i, j int) bool {
		return resolved[i].ManifestID < resolved[j].ManifestID
	})

	ttlMicros := req.TTL.Microseconds()
	for _, mr := range resolved {
		chunkRevs := parseChunkRevisionSetJSON(mr.ChunkSetJSON)
		if len(chunkRevs) == 0 && mr.State == "published" {
			crRows, crErr := tx.QueryContext(ctx, `
				SELECT chunk_id, content_revision
				FROM chunk_revisions
				WHERE kb_id = $1 AND doc_id = $2 AND revision_status = 'current'
				ORDER BY chunk_id ASC
			`, mr.KBID, mr.DocID)
			if crErr != nil {
				return ReadSnapshot{}, crErr
			}
			for crRows.Next() {
				var cid string
				var rev int64
				if err := crRows.Scan(&cid, &rev); err != nil {
					_ = crRows.Close()
					return ReadSnapshot{}, err
				}
				chunkRevs[cid] = rev
			}
			_ = crRows.Close()
		}

		pinID := "pin-" + randomHex16()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO publication_reader_pins (
				pin_id, manifest_id, kb_id, doc_id, generation, reader_id, expires_at, created_at
			) VALUES (
				$1, $2, $3, $4, $5, $6, clock_timestamp() + ($7 * interval '1 microsecond'), clock_timestamp()
			)
		`, pinID, mr.ManifestID, mr.KBID, mr.DocID, mr.Generation, cleanReader, ttlMicros); err != nil {
			return ReadSnapshot{}, fmt.Errorf("insert snapshot pin failed: %w", err)
		}

		snap.PinIDs = append(snap.PinIDs, pinID)
		snap.ManifestPinMap[mr.ManifestID] = pinID
		snap.AllowedDocs[SnapshotDocKey(mr.KBID, mr.DocID)] = AllowedDocumentSnapshot{
			KBID:            mr.KBID,
			DocID:           mr.DocID,
			Generation:      mr.Generation,
			ManifestID:      mr.ManifestID,
			ManifestState:   mr.State,
			DeleteEpoch:     mr.DeleteEpoch,
			SourceVersion:   mr.SourceVersion,
			RevisionDigest:  mr.Digest,
			GraphNamespace:  mr.GraphNS,
			VectorNamespace: mr.VectorNS,
			GraphStatus:     mr.GraphStatus,
			VectorStatus:    mr.VectorStatus,
			ChunkRevisions:  chunkRevs,
		}
	}

	if err := tx.Commit(); err != nil {
		return ReadSnapshot{}, fmt.Errorf("commit read snapshot failed: %w", err)
	}
	return snap, nil
}

// VerifyReadSnapshotActive re-checks operator auth_version, non-tombstoned docs, and active unreleased pins.
func (c *Client) VerifyReadSnapshotActive(ctx context.Context, snap ReadSnapshot) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if snap.OperatorID != nil || snap.RequireAuthVersion {
		if snap.OperatorID == nil || *snap.OperatorID < 1 {
			return ErrAuthVersionRevoked
		}
		if snap.RequireAuthVersion && (snap.ExpectedAuthVersion == nil || *snap.ExpectedAuthVersion < 1) {
			return ErrAuthVersionRevoked
		}
		var isActive bool
		var dbAV int64
		err := c.db.QueryRowContext(ctx, `
			SELECT is_active, COALESCE(auth_version, 1)
			FROM admin_users
			WHERE id = $1
		`, *snap.OperatorID).Scan(&isActive, &dbAV)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && !isActive) {
			return ErrAuthVersionRevoked
		}
		if err != nil {
			return fmt.Errorf("verify snapshot admin_user failed: %w", err)
		}
		if snap.RequireAuthVersion || snap.ExpectedAuthVersion != nil {
			if snap.ExpectedAuthVersion == nil || dbAV != *snap.ExpectedAuthVersion {
				return ErrAuthVersionRevoked
			}
		}
	}

	if strings.TrimSpace(snap.SpaceUID) != "" && snap.UserID > 0 {
		var mStatus string
		var grantVer int64
		sErr := c.db.QueryRowContext(ctx, `
			SELECT sm.status, sm.grant_version
			FROM space_members sm
			JOIN shared_spaces sp ON sp.space_uid = sm.space_uid
			WHERE sm.space_uid = $1 AND sm.user_id = $2
			  AND sp.deleted_at IS NULL AND sp.is_enabled = TRUE
		`, strings.TrimSpace(snap.SpaceUID), snap.UserID).Scan(&mStatus, &grantVer)
		if errors.Is(sErr, sql.ErrNoRows) || (sErr == nil && (mStatus != "active" || grantVer != snap.SpaceGrantVersion)) {
			return ErrSpaceGrantRevoked
		}
		if sErr != nil {
			return fmt.Errorf("verify snapshot space grant failed: %w", sErr)
		}
	}

	if len(snap.AllowedDocs) > 0 {
		kbMap := make(map[string]struct{}, len(snap.AllowedDocs))
		docMap := make(map[string]struct{}, len(snap.AllowedDocs))
		keys := make([]string, 0, len(snap.AllowedDocs))
		for k, item := range snap.AllowedDocs {
			keys = append(keys, k)
			kbMap[item.KBID] = struct{}{}
			docMap[item.DocID] = struct{}{}
		}
		sort.Strings(keys)
		kbs := make([]string, 0, len(kbMap))
		for k := range kbMap {
			kbs = append(kbs, k)
		}
		docs := make([]string, 0, len(docMap))
		for d := range docMap {
			docs = append(docs, d)
		}
		rows, err := c.db.QueryContext(ctx, `
			SELECT kb_id, doc_id, delete_epoch,
			       (deleted_at IS NULL AND LOWER(COALESCE(status, 'active')) <> 'deleted') AS active
			FROM knowledge_base_documents
			WHERE kb_id = ANY($1) AND doc_id = ANY($2)
			ORDER BY kb_id ASC, doc_id ASC
		`, kbs, docs)
		if err != nil {
			return fmt.Errorf("verify snapshot documents failed: %w", err)
		}
		found := make(map[string]struct {
			deleteEpoch int64
			active      bool
		}, len(snap.AllowedDocs))
		for rows.Next() {
			var kb, did string
			var de int64
			var act bool
			if err := rows.Scan(&kb, &did, &de, &act); err != nil {
				_ = rows.Close()
				return err
			}
			found[SnapshotDocKey(kb, did)] = struct {
				deleteEpoch int64
				active      bool
			}{deleteEpoch: de, active: act}
		}
		_ = rows.Close()

		for _, key := range keys {
			allowed := snap.AllowedDocs[key]
			cur, ok := found[key]
			if !ok || !cur.active || cur.deleteEpoch != allowed.DeleteEpoch {
				return ErrDocumentTombstoned
			}
		}
	}

	if len(snap.PinIDs) > 0 {
		pins := make([]string, len(snap.PinIDs))
		copy(pins, snap.PinIDs)
		sort.Strings(pins)
		rows, err := c.db.QueryContext(ctx, `
			SELECT pin_id, (released_at IS NOT NULL) AS is_released, (expires_at > clock_timestamp()) AS unexpired
			FROM publication_reader_pins
			WHERE pin_id = ANY($1)
			ORDER BY pin_id ASC
		`, pins)
		if err != nil {
			return fmt.Errorf("verify snapshot pins failed: %w", err)
		}
		found := make(map[string]struct {
			released  bool
			unexpired bool
		}, len(pins))
		for rows.Next() {
			var pid string
			var rel, unexp bool
			if err := rows.Scan(&pid, &rel, &unexp); err != nil {
				_ = rows.Close()
				return err
			}
			found[pid] = struct {
				released  bool
				unexpired bool
			}{released: rel, unexpired: unexp}
		}
		_ = rows.Close()
		for _, pid := range pins {
			st, ok := found[pid]
			if !ok || st.released {
				return ErrSnapshotPinLost
			}
			if !st.unexpired {
				return ErrSnapshotExpired
			}
		}
	}
	return nil
}

// CloseReadSnapshot idempotently releases all reader pins acquired by snap.
func (c *Client) CloseReadSnapshot(ctx context.Context, snap ReadSnapshot) error {
	if c == nil || c.db == nil || len(snap.PinIDs) == 0 {
		return nil
	}
	pins := cleanUniqueSlice(snap.PinIDs)
	if len(pins) == 0 {
		return nil
	}
	sort.Strings(pins)
	_, err := c.db.ExecContext(ctx, `
		UPDATE publication_reader_pins
		SET released_at = COALESCE(released_at, clock_timestamp())
		WHERE pin_id = ANY($1)
	`, pins)
	if err != nil {
		return fmt.Errorf("close read snapshot pins failed: %w", err)
	}
	return nil
}
