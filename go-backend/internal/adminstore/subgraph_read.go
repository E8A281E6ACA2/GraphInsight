package adminstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// KBFederationMeta holds typed ontology, federation bridge, and plugin metadata for a KB.
type KBFederationMeta struct {
	KBID                string   `json:"kb_id"`
	KBKind              string   `json:"kb_kind"`
	SourceKBIDs         []string `json:"source_kb_ids"`
	OntologyProfileID   string   `json:"ontology_profile_id,omitempty"`
	ChunkingProfileJSON string   `json:"chunking_profile_json,omitempty"`
	NormalizerPluginJS  string   `json:"normalizer_plugin_json,omitempty"`
}

type EventSummaryRecord struct {
	EventID         string `json:"event_id"`
	KBID            string `json:"kb_id"`
	DocID           string `json:"doc_id"`
	ChunkID         string `json:"chunk_id"`
	EventType       string `json:"event_type"`
	AnchorEntityKey string `json:"anchor_entity_key"`
	ParticipantsJS  string `json:"participants_json"`
	TemporalKeysJS  string `json:"temporal_keys_json"`
	SpatialKeysJS   string `json:"spatial_keys_json"`
	Modality        string `json:"modality"`
	Polarity        string `json:"polarity"`
	ConditionText   string `json:"condition_text,omitempty"`
	TimeOffsetText  string `json:"time_offset_text,omitempty"`
	Evidence        string `json:"evidence"`
	ReviewStatus    string `json:"review_status"`
}

type AttributeSummaryRecord struct {
	AttrID    string `json:"attr_id"`
	KBID      string `json:"kb_id"`
	DocID     string `json:"doc_id"`
	ChunkID   string `json:"chunk_id"`
	EntityKey string `json:"entity_key"`
	AttrName  string `json:"attr_name"`
	RawValue  string `json:"raw_value"`
	Evidence  string `json:"evidence"`
}

type MeasurementSummaryRecord struct {
	MeasureID  string   `json:"measure_id"`
	KBID       string   `json:"kb_id"`
	DocID      string   `json:"doc_id"`
	ChunkID    string   `json:"chunk_id"`
	TargetType string   `json:"target_type"`
	TargetID   string   `json:"target_id"`
	AttrName   string   `json:"attr_name"`
	RawValue   string   `json:"raw_value"`
	NumMin     *float64 `json:"num_min,omitempty"`
	NumMax     *float64 `json:"num_max,omitempty"`
	Unit       string   `json:"unit,omitempty"`
	ChangeDir  string   `json:"change_dir"`
	Evidence   string   `json:"evidence"`
}

type MediaAssetSummaryRecord struct {
	MediaID       string `json:"media_id"`
	KBID          string `json:"kb_id"`
	DocID         string `json:"doc_id"`
	WorkID        string `json:"work_id,omitempty"`
	MediaKind     string `json:"media_kind"`
	StorageKey    string `json:"storage_key"`
	ThumbnailKey  string `json:"thumbnail_key,omitempty"`
	ThumbnailURL  string `json:"thumbnail_url,omitempty"`
	OriginalURL   string `json:"original_url,omitempty"`
	PageIdx       *int   `json:"page_idx,omitempty"`
	PDFPageNumber *int   `json:"pdf_page_number,omitempty"`
	BBoxJSON      string `json:"bbox_json,omitempty"`
	Caption       string `json:"caption,omitempty"`
}

type EntityMediaLinkRecord struct {
	LinkID     string   `json:"link_id"`
	KBID       string   `json:"kb_id"`
	EntityKey  string   `json:"entity_key"`
	MediaID    string   `json:"media_id"`
	Role       string   `json:"role"`
	BBoxJSON   string   `json:"bbox_json,omitempty"`
	Basis      string   `json:"basis"`
	Confidence *float64 `json:"confidence,omitempty"`
}

type TemporalNormSummaryRecord struct {
	NormID         string `json:"norm_id"`
	KBID           string `json:"kb_id"`
	TargetType     string `json:"target_type"`
	TargetID       string `json:"target_id"`
	RawText        string `json:"raw_text"`
	CalendarSystem string `json:"calendar_system"`
	YearStart      *int   `json:"year_start,omitempty"`
	YearEnd        *int   `json:"year_end,omitempty"`
	PrecisionLevel string `json:"precision_level"`
	PeriodLabel    string `json:"period_label,omitempty"`
	DomainTagsJSON string `json:"domain_tags_json"`
}

type SpatialNormSummaryRecord struct {
	NormID         string   `json:"norm_id"`
	KBID           string   `json:"kb_id"`
	TargetType     string   `json:"target_type"`
	TargetID       string   `json:"target_id"`
	RawText        string   `json:"raw_text"`
	CanonicalName  string   `json:"canonical_name"`
	ParentRegion   string   `json:"parent_region,omitempty"`
	AdminLevel     string   `json:"admin_level,omitempty"`
	CoordLat       *float64 `json:"coord_lat,omitempty"`
	CoordLon       *float64 `json:"coord_lon,omitempty"`
	CoordSource    string   `json:"coord_source,omitempty"`
	DomainTagsJSON string   `json:"domain_tags_json"`
}

type ChunkProvenanceRecord struct {
	ChunkID           string `json:"chunk_id"`
	KBID              string `json:"kb_id"`
	DocID             string `json:"doc_id"`
	WorkID            string `json:"work_id,omitempty"`
	DocName           string `json:"doc_name,omitempty"`
	DocType           string `json:"doc_type,omitempty"`
	EraLabel          string `json:"era_label,omitempty"`
	PubYear           *int   `json:"pub_year,omitempty"`
	Content           string `json:"content"`
	SectionPath       string `json:"section_path,omitempty"`
	SectionConfidence string `json:"section_confidence,omitempty"`
	PageIdx           *int   `json:"page_idx,omitempty"`
	PDFPageNumber     *int   `json:"pdf_page_number,omitempty"`
	PrintedPageLabel  string `json:"printed_page_label,omitempty"`
	BlockIndices      string `json:"block_indices,omitempty"`
	BBoxJSON          string `json:"bbox_json,omitempty"`
	TextLayer         string `json:"text_layer,omitempty"`
	ImageSources      string `json:"image_sources,omitempty"`
}

type CrossLinkRecord struct {
	LinkID          string  `json:"link_id"`
	BridgeKBID      string  `json:"bridge_kb_id"`
	SourceKBID      string  `json:"source_kb_id"`
	SourceEntityKey string  `json:"source_entity_key"`
	Predicate       string  `json:"predicate"`
	TargetKBID      string  `json:"target_kb_id"`
	TargetEntityKey string  `json:"target_entity_key"`
	QualifiersJSON  string  `json:"qualifiers_json"`
	Confidence      float64 `json:"confidence"`
	Origin          string  `json:"origin"`
	ReviewStatus    string  `json:"review_status"`
	Evidence        string  `json:"evidence"`
}

type SubgraphEnrichment struct {
	Events        []EventSummaryRecord        `json:"events"`
	Attributes    []AttributeSummaryRecord    `json:"attributes"`
	Measurements  []MeasurementSummaryRecord  `json:"measurements"`
	MediaAssets   []MediaAssetSummaryRecord   `json:"media_assets"`
	MediaLinks    []EntityMediaLinkRecord     `json:"media_links"`
	TemporalNorms []TemporalNormSummaryRecord `json:"temporal_norms"`
	SpatialNorms  []SpatialNormSummaryRecord  `json:"spatial_norms"`
	CrossLinks    []CrossLinkRecord           `json:"cross_links"`
	Evidences     []ChunkProvenanceRecord     `json:"evidences"`
}

func (c *Client) GetKBFederationMeta(ctx context.Context, kbID string) (KBFederationMeta, error) {
	if c == nil || c.db == nil {
		return KBFederationMeta{}, errors.New("admin store is not initialized")
	}
	cleanKB := strings.TrimSpace(kbID)
	var meta KBFederationMeta
	var srcJSON string
	var ontoID, chunkProf, normProf sql.NullString
	err := c.db.QueryRowContext(ctx, `
		SELECT id,
		       COALESCE(kb_kind, 'standard'),
		       COALESCE(source_kb_ids, '[]'),
		       ontology_profile_id,
		       chunking_profile_json,
		       normalizer_plugin_json
		FROM knowledge_bases
		WHERE id = $1 AND LOWER(COALESCE(status, 'active')) <> 'deleted'
	`, cleanKB).Scan(&meta.KBID, &meta.KBKind, &srcJSON, &ontoID, &chunkProf, &normProf)
	if errors.Is(err, sql.ErrNoRows) {
		return KBFederationMeta{}, ErrKBNotFound
	}
	if err != nil {
		return KBFederationMeta{}, fmt.Errorf("query kb federation meta failed: %w", err)
	}
	if ontoID.Valid {
		meta.OntologyProfileID = ontoID.String
	}
	if chunkProf.Valid {
		meta.ChunkingProfileJSON = chunkProf.String
	}
	if normProf.Valid {
		meta.NormalizerPluginJS = normProf.String
	}
	if strings.TrimSpace(srcJSON) != "" {
		_ = json.Unmarshal([]byte(srcJSON), &meta.SourceKBIDs)
	}
	return meta, nil
}

func buildMediaURLs(storageKey, thumbnailKey string) (string, string) {
	orig := ""
	if s := strings.TrimLeft(strings.TrimSpace(storageKey), "/"); s != "" {
		orig = "/api/media/" + s
	}
	thumb := orig
	if t := strings.TrimLeft(strings.TrimSpace(thumbnailKey), "/"); t != "" {
		thumb = "/api/media/" + t
	} else if orig != "" {
		thumb = orig + "?w=160&h=160"
	}
	return orig, thumb
}

func (c *Client) QuerySubgraphEnrichment(
	ctx context.Context,
	kbIDs []string,
	entityKeys []string,
	chunkIDs []string,
) (SubgraphEnrichment, error) {
	res := SubgraphEnrichment{
		Events:        make([]EventSummaryRecord, 0),
		Attributes:    make([]AttributeSummaryRecord, 0),
		Measurements:  make([]MeasurementSummaryRecord, 0),
		MediaAssets:   make([]MediaAssetSummaryRecord, 0),
		MediaLinks:    make([]EntityMediaLinkRecord, 0),
		TemporalNorms: make([]TemporalNormSummaryRecord, 0),
		SpatialNorms:  make([]SpatialNormSummaryRecord, 0),
		CrossLinks:    make([]CrossLinkRecord, 0),
		Evidences:     make([]ChunkProvenanceRecord, 0),
	}
	if c == nil || c.db == nil || len(kbIDs) == 0 {
		return res, nil
	}

	collectedChunkIDs := make([]string, 0, len(chunkIDs)+32)
	seenChunks := make(map[string]bool)
	for _, cid := range chunkIDs {
		if trimmed := strings.TrimSpace(cid); trimmed != "" && !seenChunks[trimmed] {
			seenChunks[trimmed] = true
			collectedChunkIDs = append(collectedChunkIDs, trimmed)
		}
	}

	eventIDs := make([]string, 0)
	if len(entityKeys) > 0 {
		// 1. Events anchored on returned entities
		evRows, err := c.db.QueryContext(ctx, `
			SELECT event_id, kb_id, doc_id, chunk_id, event_type, anchor_entity_key,
			       participants_json, temporal_keys_json, spatial_keys_json,
			       modality, polarity, COALESCE(condition_text, ''), COALESCE(time_offset_text, ''),
			       evidence, review_status
			FROM kb_knowledge_events
			WHERE kb_id = ANY($1) AND anchor_entity_key = ANY($2)
			LIMIT 200
		`, kbIDs, entityKeys)
		if err == nil {
			defer evRows.Close()
			for evRows.Next() {
				var item EventSummaryRecord
				if sErr := evRows.Scan(
					&item.EventID, &item.KBID, &item.DocID, &item.ChunkID, &item.EventType, &item.AnchorEntityKey,
					&item.ParticipantsJS, &item.TemporalKeysJS, &item.SpatialKeysJS,
					&item.Modality, &item.Polarity, &item.ConditionText, &item.TimeOffsetText,
					&item.Evidence, &item.ReviewStatus,
				); sErr == nil {
					res.Events = append(res.Events, item)
					eventIDs = append(eventIDs, item.EventID)
					if item.ChunkID != "" && !seenChunks[item.ChunkID] {
						seenChunks[item.ChunkID] = true
						collectedChunkIDs = append(collectedChunkIDs, item.ChunkID)
					}
				}
			}
		}

		// 2. Attributes
		attrRows, err := c.db.QueryContext(ctx, `
			SELECT attr_id, kb_id, doc_id, chunk_id, entity_key, attr_name, raw_value, evidence
			FROM kb_entity_attributes
			WHERE kb_id = ANY($1) AND entity_key = ANY($2)
			LIMIT 300
		`, kbIDs, entityKeys)
		if err == nil {
			defer attrRows.Close()
			for attrRows.Next() {
				var item AttributeSummaryRecord
				if sErr := attrRows.Scan(
					&item.AttrID, &item.KBID, &item.DocID, &item.ChunkID,
					&item.EntityKey, &item.AttrName, &item.RawValue, &item.Evidence,
				); sErr == nil {
					res.Attributes = append(res.Attributes, item)
					if item.ChunkID != "" && !seenChunks[item.ChunkID] {
						seenChunks[item.ChunkID] = true
						collectedChunkIDs = append(collectedChunkIDs, item.ChunkID)
					}
				}
			}
		}

		// 3. Entity media links + assets
		mlRows, err := c.db.QueryContext(ctx, `
			SELECT link_id, kb_id, entity_key, media_id, role, COALESCE(bbox_json, '[]'), basis, confidence
			FROM kb_entity_media_links
			WHERE kb_id = ANY($1) AND entity_key = ANY($2)
			LIMIT 200
		`, kbIDs, entityKeys)
		mediaIDs := make([]string, 0)
		seenMedia := make(map[string]bool)
		if err == nil {
			defer mlRows.Close()
			for mlRows.Next() {
				var lnk EntityMediaLinkRecord
				var conf sql.NullFloat64
				if sErr := mlRows.Scan(&lnk.LinkID, &lnk.KBID, &lnk.EntityKey, &lnk.MediaID, &lnk.Role, &lnk.BBoxJSON, &lnk.Basis, &conf); sErr == nil {
					if conf.Valid {
						v := conf.Float64
						lnk.Confidence = &v
					}
					res.MediaLinks = append(res.MediaLinks, lnk)
					if !seenMedia[lnk.MediaID] {
						seenMedia[lnk.MediaID] = true
						mediaIDs = append(mediaIDs, lnk.MediaID)
					}
				}
			}
		}
		if len(mediaIDs) > 0 {
			mRows, mErr := c.db.QueryContext(ctx, `
				SELECT media_id, kb_id, COALESCE(doc_id, ''), COALESCE(work_id, ''), media_kind,
				       storage_key, COALESCE(thumbnail_key, ''), page_idx, pdf_page_number,
				       COALESCE(bbox_json, '[]'), COALESCE(caption, '')
				FROM kb_media_assets
				WHERE kb_id = ANY($1) AND media_id = ANY($2)
				LIMIT 200
			`, kbIDs, mediaIDs)
			if mErr == nil {
				defer mRows.Close()
				for mRows.Next() {
					var a MediaAssetSummaryRecord
					var pIdx, pdfP sql.NullInt64
					if sErr := mRows.Scan(
						&a.MediaID, &a.KBID, &a.DocID, &a.WorkID, &a.MediaKind,
						&a.StorageKey, &a.ThumbnailKey, &pIdx, &pdfP, &a.BBoxJSON, &a.Caption,
					); sErr == nil {
						if pIdx.Valid {
							v := int(pIdx.Int64)
							a.PageIdx = &v
						}
						if pdfP.Valid {
							v := int(pdfP.Int64)
							a.PDFPageNumber = &v
						}
						a.OriginalURL, a.ThumbnailURL = buildMediaURLs(a.StorageKey, a.ThumbnailKey)
						res.MediaAssets = append(res.MediaAssets, a)
					}
				}
			}
		}

		// 4. Verified federation cross-links ONLY (never model_candidate)
		clRows, err := c.db.QueryContext(ctx, `
			SELECT link_id, bridge_kb_id, source_kb_id, source_entity_key, predicate,
			       target_kb_id, target_entity_key, qualifiers_json, confidence, origin, review_status, evidence
			FROM kb_cross_links
			WHERE (bridge_kb_id = ANY($1) OR source_kb_id = ANY($1) OR target_kb_id = ANY($1))
			  AND (source_entity_key = ANY($2) OR target_entity_key = ANY($2))
			  AND origin <> 'model_candidate'
			  AND review_status <> 'rejected'
			LIMIT 200
		`, kbIDs, entityKeys)
		if err == nil {
			defer clRows.Close()
			for clRows.Next() {
				var cl CrossLinkRecord
				if sErr := clRows.Scan(
					&cl.LinkID, &cl.BridgeKBID, &cl.SourceKBID, &cl.SourceEntityKey, &cl.Predicate,
					&cl.TargetKBID, &cl.TargetEntityKey, &cl.QualifiersJSON, &cl.Confidence,
					&cl.Origin, &cl.ReviewStatus, &cl.Evidence,
				); sErr == nil {
					res.CrossLinks = append(res.CrossLinks, cl)
				}
			}
		}
	}

	// 5. Measurements bound to returned entities or events
	targetIDs := make([]string, 0, len(entityKeys)+len(eventIDs))
	targetIDs = append(targetIDs, entityKeys...)
	targetIDs = append(targetIDs, eventIDs...)
	if len(targetIDs) > 0 {
		msRows, err := c.db.QueryContext(ctx, `
			SELECT measure_id, kb_id, doc_id, chunk_id, target_type, target_id,
			       attr_name, raw_value, num_min, num_max, COALESCE(unit, ''), change_dir, evidence
			FROM kb_fact_measurements
			WHERE kb_id = ANY($1) AND target_id = ANY($2)
			LIMIT 250
		`, kbIDs, targetIDs)
		if err == nil {
			defer msRows.Close()
			for msRows.Next() {
				var m MeasurementSummaryRecord
				var nMin, nMax sql.NullFloat64
				if sErr := msRows.Scan(
					&m.MeasureID, &m.KBID, &m.DocID, &m.ChunkID, &m.TargetType, &m.TargetID,
					&m.AttrName, &m.RawValue, &nMin, &nMax, &m.Unit, &m.ChangeDir, &m.Evidence,
				); sErr == nil {
					if nMin.Valid {
						v := nMin.Float64
						m.NumMin = &v
					}
					if nMax.Valid {
						v := nMax.Float64
						m.NumMax = &v
					}
					res.Measurements = append(res.Measurements, m)
					if m.ChunkID != "" && !seenChunks[m.ChunkID] {
						seenChunks[m.ChunkID] = true
						collectedChunkIDs = append(collectedChunkIDs, m.ChunkID)
					}
				}
			}
		}
	}

	// 6. Spatiotemporal norms attached to returned targets/chunks
	stIDs := make([]string, 0, len(targetIDs)+len(collectedChunkIDs))
	stIDs = append(stIDs, targetIDs...)
	stIDs = append(stIDs, collectedChunkIDs...)
	if len(stIDs) > 0 {
		tRows, err := c.db.QueryContext(ctx, `
			SELECT norm_id, kb_id, target_type, target_id, raw_text, calendar_system,
			       year_start, year_end, precision_level, COALESCE(period_label, ''), domain_tags_json
			FROM kb_temporal_norms
			WHERE kb_id = ANY($1) AND target_id = ANY($2)
			LIMIT 200
		`, kbIDs, stIDs)
		if err == nil {
			defer tRows.Close()
			for tRows.Next() {
				var tr TemporalNormSummaryRecord
				var ys, ye sql.NullInt64
				if sErr := tRows.Scan(
					&tr.NormID, &tr.KBID, &tr.TargetType, &tr.TargetID, &tr.RawText, &tr.CalendarSystem,
					&ys, &ye, &tr.PrecisionLevel, &tr.PeriodLabel, &tr.DomainTagsJSON,
				); sErr == nil {
					if ys.Valid {
						v := int(ys.Int64)
						tr.YearStart = &v
					}
					if ye.Valid {
						v := int(ye.Int64)
						tr.YearEnd = &v
					}
					res.TemporalNorms = append(res.TemporalNorms, tr)
				}
			}
		}

		sRows, err := c.db.QueryContext(ctx, `
			SELECT norm_id, kb_id, target_type, target_id, raw_text, canonical_name,
			       COALESCE(parent_region, ''), COALESCE(admin_level, ''),
			       coord_lat, coord_lon, COALESCE(coord_source, ''), domain_tags_json
			FROM kb_spatial_norms
			WHERE kb_id = ANY($1) AND target_id = ANY($2)
			LIMIT 200
		`, kbIDs, stIDs)
		if err == nil {
			defer sRows.Close()
			for sRows.Next() {
				var sr SpatialNormSummaryRecord
				var lat, lon sql.NullFloat64
				if sErr := sRows.Scan(
					&sr.NormID, &sr.KBID, &sr.TargetType, &sr.TargetID, &sr.RawText, &sr.CanonicalName,
					&sr.ParentRegion, &sr.AdminLevel, &lat, &lon, &sr.CoordSource, &sr.DomainTagsJSON,
				); sErr == nil {
					if lat.Valid {
						v := lat.Float64
						sr.CoordLat = &v
					}
					if lon.Valid {
						v := lon.Float64
						sr.CoordLon = &v
					}
					res.SpatialNorms = append(res.SpatialNorms, sr)
				}
			}
		}
	}

	// 7. Chunk provenance records
	if len(collectedChunkIDs) > 0 {
		evidences, err := c.QueryChunkProvenanceByIDs(ctx, kbIDs, collectedChunkIDs)
		if err == nil {
			res.Evidences = evidences
		}
	}
	return res, nil
}

func (c *Client) QueryChunkProvenanceByIDs(ctx context.Context, kbIDs []string, chunkIDs []string) ([]ChunkProvenanceRecord, error) {
	if c == nil || c.db == nil || len(kbIDs) == 0 || len(chunkIDs) == 0 {
		return []ChunkProvenanceRecord{}, nil
	}
	rows, err := c.db.QueryContext(ctx, `
		SELECT c.chunk_id, c.kb_id, c.doc_id,
		       COALESCE(d.work_id, ''), COALESCE(d.name, ''), COALESCE(d.doc_type, ''),
		       COALESCE(d.era_label, ''), d.pub_year,
		       c.content, COALESCE(c.section_path, ''), COALESCE(c.section_confidence, ''),
		       c.page_idx, c.pdf_page_number, COALESCE(c.printed_page_label, ''),
		       COALESCE(c.block_indices, '[]'), COALESCE(c.bbox_json, '[]'),
		       COALESCE(c.text_layer, 'body'), COALESCE(c.image_sources, '[]')
		FROM chunk_revisions c
		LEFT JOIN knowledge_base_documents d
		  ON d.kb_id = c.kb_id AND d.doc_id = c.doc_id
		WHERE c.kb_id = ANY($1)
		  AND c.chunk_id = ANY($2)
		  AND c.revision_status = 'current'
		LIMIT 200
	`, kbIDs, chunkIDs)
	if err != nil {
		return nil, fmt.Errorf("query chunk provenance failed: %w", err)
	}
	defer rows.Close()

	out := make([]ChunkProvenanceRecord, 0)
	for rows.Next() {
		var rec ChunkProvenanceRecord
		var pubYr, pIdx, pdfP sql.NullInt64
		if sErr := rows.Scan(
			&rec.ChunkID, &rec.KBID, &rec.DocID,
			&rec.WorkID, &rec.DocName, &rec.DocType,
			&rec.EraLabel, &pubYr,
			&rec.Content, &rec.SectionPath, &rec.SectionConfidence,
			&pIdx, &pdfP, &rec.PrintedPageLabel,
			&rec.BlockIndices, &rec.BBoxJSON, &rec.TextLayer, &rec.ImageSources,
		); sErr == nil {
			if pubYr.Valid {
				v := int(pubYr.Int64)
				rec.PubYear = &v
			}
			if pIdx.Valid {
				v := int(pIdx.Int64)
				rec.PageIdx = &v
			}
			if pdfP.Valid {
				v := int(pdfP.Int64)
				rec.PDFPageNumber = &v
			}
			out = append(out, rec)
		}
	}
	return out, nil
}
