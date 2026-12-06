package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/proxy"
	"graphinsight/go-backend/internal/scope"
)

type subgraphMetadataStore interface {
	GetKBFederationMeta(ctx context.Context, kbID string) (adminstore.KBFederationMeta, error)
	QuerySubgraphEnrichment(ctx context.Context, kbIDs []string, entityKeys []string, chunkIDs []string) (adminstore.SubgraphEnrichment, error)
	QueryChunkProvenanceByIDs(ctx context.Context, kbIDs []string, chunkIDs []string) ([]adminstore.ChunkProvenanceRecord, error)
}

var _ subgraphMetadataStore = (*adminstore.Client)(nil)

func asSubgraphMetadataStore(store interface{}) subgraphMetadataStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(subgraphMetadataStore)
	return typed
}

type boundedSubgraphGraphService interface {
	QueryBoundedSubgraph(ctx context.Context, req graph.BoundedSubgraphRequest) (graph.BoundedSubgraphResponse, error)
	ExpandSubgraphNeighborhood(ctx context.Context, req graph.SubgraphExpandRequest) (graph.BoundedSubgraphResponse, error)
}

var _ boundedSubgraphGraphService = (*graph.Service)(nil)

func asBoundedSubgraphGraphService(svc interface{}) boundedSubgraphGraphService {
	if g, ok := svc.(*graph.Service); ok && g == nil {
		return nil
	}
	typed, _ := svc.(boundedSubgraphGraphService)
	return typed
}

type subgraphRequestPayload struct {
	KBID              *string  `json:"kb_id,omitempty"`
	KBIDs             []string `json:"kb_ids,omitempty"`
	Query             string   `json:"query,omitempty"`
	EntityTypes       []string `json:"entity_types,omitempty"`
	SeedEntityKeys    []string `json:"seed_entity_keys,omitempty"`
	ExcludeEntityKeys []string `json:"exclude_entity_keys,omitempty"`
	WorkIDs           []string `json:"work_ids,omitempty"`
	DocTypes          []string `json:"doc_types,omitempty"`
	EraLabels         []string `json:"era_labels,omitempty"`
	YearFrom          *int     `json:"year_from,omitempty"`
	YearTo            *int     `json:"year_to,omitempty"`
	DomainTags        []string `json:"domain_tags,omitempty"`
	MaxNodes          int      `json:"max_nodes,omitempty"`
	MaxEdges          int      `json:"max_edges,omitempty"`
	IncludeEvents     *bool    `json:"include_events,omitempty"`
	IncludeMedia      *bool    `json:"include_media,omitempty"`
}

type subgraphExpandPayload struct {
	KBID              *string  `json:"kb_id,omitempty"`
	KBIDs             []string `json:"kb_ids,omitempty"`
	EntityKey         string   `json:"entity_key"`
	ExcludeEntityKeys []string `json:"exclude_entity_keys,omitempty"`
	Direction         string   `json:"direction,omitempty"`
	MaxNewNodes       int      `json:"max_new_nodes,omitempty"`
}

type evidencePackPayload struct {
	Question   string   `json:"question"`
	KBID       *string  `json:"kb_id,omitempty"`
	KBIDs      []string `json:"kb_ids,omitempty"`
	TopK       int      `json:"top_k,omitempty"`
	Modes      []string `json:"modes,omitempty"`
	WorkIDs    []string `json:"work_ids,omitempty"`
	DocTypes   []string `json:"doc_types,omitempty"`
	EraLabels  []string `json:"era_labels,omitempty"`
	YearFrom   *int     `json:"year_from,omitempty"`
	YearTo     *int     `json:"year_to,omitempty"`
	DomainTags []string `json:"domain_tags,omitempty"`
}

func resolveAuthorizedEffectiveScopeWithFederation(
	w http.ResponseWriter,
	r *http.Request,
	guard businessPermissionGuard,
	logStore adminLogStore,
	kbStore adminKBStore,
	metaStore subgraphMetadataStore,
	permission string,
	bodyKBID string,
	bodyKBIDs []string,
) (*scope.SearchTarget, []string, string, bool) {
	target, effectiveKBIDs, ok := guard.authorizeQAKBScopedRequest(
		w, r, logStore, kbStore, permission, bodyKBID, bodyKBIDs,
	)
	if !ok {
		return nil, nil, "", false
	}
	// Strictly bound Scoped API Keys to principal.KBIDs even if owner holds global grants.
	keyBounded, keyOK := EnforceAPIKeyKBScope(r, effectiveKBIDs)
	if !keyOK {
		WriteJSON(w, http.StatusForbidden, "API Key 无权访问请求的知识库", map[string]interface{}{
			"error_code": "API_KEY_SCOPE_DENIED",
		})
		return nil, nil, "", false
	}

	kbKind := "standard"
	if metaStore != nil && len(keyBounded) == 1 {
		meta, err := metaStore.GetKBFederationMeta(r.Context(), keyBounded[0])
		if err == nil {
			kbKind = strings.TrimSpace(strings.ToLower(meta.KBKind))
			if kbKind == "federation_bridge" && len(meta.SourceKBIDs) > 0 {
				// Expand bridge scope ONLY if caller (JWT user + Scoped API Key) is authorized on every source KB.
				expanded := append([]string{meta.KBID}, meta.SourceKBIDs...)
				for _, srcKB := range meta.SourceKBIDs {
					_, _, srcOK := guard.authorizeQAKBScopedRequest(
						w, r, logStore, kbStore, permission, srcKB, nil,
					)
					if !srcOK {
						return nil, nil, "", false
					}
					if _, kOK := EnforceAPIKeyKBScope(r, []string{srcKB}); !kOK {
						WriteJSON(w, http.StatusForbidden, "API Key 缺少联邦源库读取授权", map[string]interface{}{
							"error_code":         "API_KEY_SCOPE_DENIED",
							"missing_source_kb": srcKB,
						})
						return nil, nil, "", false
					}
				}
				fedScope, fedErr := scope.ResolveFederatedKBScope(kbKind, meta.KBID, meta.SourceKBIDs, expanded)
				if fedErr != nil {
					writeScopeError(w, fedErr)
					return nil, nil, "", false
				}
				return target, fedScope, kbKind, true
			}
		} else if !errors.Is(err, adminstore.ErrKBNotFound) {
			// Fall back cleanly if metadata query skipped on mock stores
		}
	}
	return target, keyBounded, kbKind, true
}

func filterEnrichmentEvidence(
	enrichment adminstore.SubgraphEnrichment,
	workIDs, docTypes, eraLabels, domainTags []string,
	yearFrom, yearTo *int,
) adminstore.SubgraphEnrichment {
	if len(workIDs) == 0 && len(docTypes) == 0 && len(eraLabels) == 0 && len(domainTags) == 0 && yearFrom == nil && yearTo == nil {
		return enrichment
	}
	toSet := func(vals []string) map[string]bool {
		m := make(map[string]bool, len(vals))
		for _, v := range vals {
			if s := strings.TrimSpace(strings.ToLower(v)); s != "" {
				m[s] = true
			}
		}
		return m
	}
	wSet := toSet(workIDs)
	dtSet := toSet(docTypes)
	eraSet := toSet(eraLabels)
	tagSet := toSet(domainTags)

	// Optional temporal domain matching map per target_id
	tempMatch := make(map[string]bool)
	for _, tn := range enrichment.TemporalNorms {
		matched := true
		if yearFrom != nil && tn.YearEnd != nil && *tn.YearEnd < *yearFrom {
			matched = false
		}
		if yearTo != nil && tn.YearStart != nil && *tn.YearStart > *yearTo {
			matched = false
		}
		if len(tagSet) > 0 {
			low := strings.ToLower(tn.DomainTagsJSON + " " + tn.PeriodLabel + " " + tn.RawText)
			foundTag := false
			for tag := range tagSet {
				if strings.Contains(low, tag) {
					foundTag = true
					break
				}
			}
			if !foundTag {
				matched = false
			}
		}
		if matched {
			tempMatch[tn.TargetID] = true
		}
	}

	filteredEv := make([]adminstore.ChunkProvenanceRecord, 0, len(enrichment.Evidences))
	for _, ev := range enrichment.Evidences {
		if len(wSet) > 0 && !wSet[strings.ToLower(ev.WorkID)] {
			continue
		}
		if len(dtSet) > 0 && !dtSet[strings.ToLower(ev.DocType)] {
			continue
		}
		if len(eraSet) > 0 && !eraSet[strings.ToLower(ev.EraLabel)] {
			continue
		}
		if yearFrom != nil && ev.PubYear != nil && *ev.PubYear < *yearFrom {
			continue
		}
		if yearTo != nil && ev.PubYear != nil && *ev.PubYear > *yearTo {
			continue
		}
		if len(tagSet) > 0 && len(tempMatch) > 0 && !tempMatch[ev.ChunkID] {
			lowContent := strings.ToLower(ev.Content + " " + ev.SectionPath)
			found := false
			for tag := range tagSet {
				if strings.Contains(lowContent, tag) {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		filteredEv = append(filteredEv, ev)
	}
	enrichment.Evidences = filteredEv
	return enrichment
}

func buildBoundedSubgraphHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	graphSvc boundedSubgraphGraphService,
	kbStore adminKBStore,
	logStore adminLogStore,
	metaStore subgraphMetadataStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("graph:read", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if graphSvc == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "图数据库服务不可用", map[string]string{"error_code": "GRAPH_UNAVAILABLE"})
			return
		}
		var payload subgraphRequestPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体错误", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		_, effectiveKBIDs, kbKind, ok := resolveAuthorizedEffectiveScopeWithFederation(
			w, r, guard, logStore, kbStore, metaStore,
			"graph:read", optionalStringValue(payload.KBID), payload.KBIDs,
		)
		if !ok {
			return
		}

		subResp, err := graphSvc.QueryBoundedSubgraph(r.Context(), graph.BoundedSubgraphRequest{
			KBIDs:             effectiveKBIDs,
			Query:             payload.Query,
			EntityTypes:       payload.EntityTypes,
			SeedEntityKeys:    payload.SeedEntityKeys,
			ExcludeEntityKeys: payload.ExcludeEntityKeys,
			MaxNodes:          payload.MaxNodes,
			MaxEdges:          payload.MaxEdges,
		})
		if err != nil {
			logger.Error("bounded subgraph query failed", "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "图谱子图查询失败", map[string]string{"error_code": "SUBGRAPH_QUERY_FAILED"})
			return
		}

		entityKeys := make([]string, 0, len(subResp.Nodes))
		for _, n := range subResp.Nodes {
			if n.EntityKey != "" {
				entityKeys = append(entityKeys, n.EntityKey)
			}
		}

		enrichment := adminstore.SubgraphEnrichment{}
		if metaStore != nil && len(entityKeys) > 0 {
			if enr, eErr := metaStore.QuerySubgraphEnrichment(r.Context(), effectiveKBIDs, entityKeys, nil); eErr == nil {
				enrichment = filterEnrichmentEvidence(
					enr, payload.WorkIDs, payload.DocTypes, payload.EraLabels,
					payload.DomainTags, payload.YearFrom, payload.YearTo,
				)
			}
		}

		// Attach primary_thumbnail_url from PG media links if missing from Neo4j
		if len(enrichment.MediaLinks) > 0 && len(enrichment.MediaAssets) > 0 {
			assetByID := make(map[string]adminstore.MediaAssetSummaryRecord, len(enrichment.MediaAssets))
			for _, a := range enrichment.MediaAssets {
				assetByID[a.MediaID] = a
			}
			for i, n := range subResp.Nodes {
				if n.PrimaryThumbnailURL != "" {
					continue
				}
				for _, ml := range enrichment.MediaLinks {
					if ml.EntityKey == n.EntityKey {
						if asset, found := assetByID[ml.MediaID]; found {
							subResp.Nodes[i].PrimaryMediaID = asset.MediaID
							subResp.Nodes[i].PrimaryThumbnailURL = asset.ThumbnailURL
							break
						}
					}
				}
			}
		}

		includeEvents := payload.IncludeEvents == nil || *payload.IncludeEvents
		includeMedia := payload.IncludeMedia == nil || *payload.IncludeMedia
		data := map[string]interface{}{
			"kb_kind":          kbKind,
			"scoped_kb_ids":    effectiveKBIDs,
			"nodes":            subResp.Nodes,
			"edges":            subResp.Edges,
			"truncated":        subResp.Truncated,
			"total_candidates": subResp.TotalCandidates,
			"limits": map[string]int{
				"applied_max_nodes": subResp.AppliedMaxNodes,
				"applied_max_edges": subResp.AppliedMaxEdges,
				"hard_max_nodes":    graph.MaxSubgraphNodesHardCap,
				"hard_max_edges":    graph.MaxSubgraphEdgesHardCap,
			},
			"attributes":     enrichment.Attributes,
			"measurements":   enrichment.Measurements,
			"temporal_norms": enrichment.TemporalNorms,
			"spatial_norms":  enrichment.SpatialNorms,
			"cross_links":    enrichment.CrossLinks,
			"evidences":      enrichment.Evidences,
		}
		if includeEvents {
			data["events"] = enrichment.Events
		}
		if includeMedia {
			data["media"] = enrichment.MediaAssets
			data["media_links"] = enrichment.MediaLinks
		}
		WriteJSON(w, http.StatusOK, "获取有界子图成功", data)
	}))
}

func buildSubgraphExpandHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	graphSvc boundedSubgraphGraphService,
	kbStore adminKBStore,
	logStore adminLogStore,
	metaStore subgraphMetadataStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("graph:read", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if graphSvc == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "图数据库服务不可用", map[string]string{"error_code": "GRAPH_UNAVAILABLE"})
			return
		}
		var payload subgraphExpandPayload
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体错误", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		if strings.TrimSpace(payload.EntityKey) == "" {
			WriteJSON(w, http.StatusBadRequest, "缺少 entity_key", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		_, effectiveKBIDs, _, ok := resolveAuthorizedEffectiveScopeWithFederation(
			w, r, guard, logStore, kbStore, metaStore,
			"graph:read", optionalStringValue(payload.KBID), payload.KBIDs,
		)
		if !ok {
			return
		}

		expResp, err := graphSvc.ExpandSubgraphNeighborhood(r.Context(), graph.SubgraphExpandRequest{
			KBIDs:             effectiveKBIDs,
			EntityKey:         payload.EntityKey,
			ExcludeEntityKeys: payload.ExcludeEntityKeys,
			Direction:         payload.Direction,
			MaxNewNodes:       payload.MaxNewNodes,
		})
		if err != nil {
			logger.Error("subgraph neighborhood expand failed", "error", err.Error())
			WriteJSON(w, http.StatusInternalServerError, "邻域扩展失败", map[string]string{"error_code": "EXPAND_QUERY_FAILED"})
			return
		}

		entityKeys := make([]string, 0, len(expResp.Nodes))
		for _, n := range expResp.Nodes {
			if n.EntityKey != "" {
				entityKeys = append(entityKeys, n.EntityKey)
			}
		}
		enrichment := adminstore.SubgraphEnrichment{}
		if metaStore != nil && len(entityKeys) > 0 {
			if enr, eErr := metaStore.QuerySubgraphEnrichment(r.Context(), effectiveKBIDs, entityKeys, nil); eErr == nil {
				enrichment = enr
			}
		}
		WriteJSON(w, http.StatusOK, "邻域扩展成功", map[string]interface{}{
			"scoped_kb_ids":    effectiveKBIDs,
			"nodes":            expResp.Nodes,
			"edges":            expResp.Edges,
			"truncated":        expResp.Truncated,
			"total_candidates": expResp.TotalCandidates,
			"applied_max_new":  expResp.AppliedMaxNodes,
			"events":           enrichment.Events,
			"media":            enrichment.MediaAssets,
			"evidences":        enrichment.Evidences,
		})
	}))
}

func buildRetrievalEvidencePackHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	pythonClient *proxy.Client,
	kbStore adminKBStore,
	logStore adminLogStore,
	metaStore subgraphMetadataStore,
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		if pythonClient == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "检索后端服务不可用", map[string]string{"error_code": "UPSTREAM_UNAVAILABLE"})
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			WriteJSON(w, http.StatusBadRequest, "无效请求体", map[string]string{"error_code": "INVALID_REQUEST"})
			return
		}
		var payload evidencePackPayload
		if err := json.NewDecoder(bytes.NewReader(body)).Decode(&payload); err != nil {
			WriteJSON(w, http.StatusBadRequest, "请求体错误", map[string]string{"error_code": "INVALID_BODY"})
			return
		}
		payload.Question = strings.TrimSpace(payload.Question)
		if payload.Question == "" {
			WriteJSON(w, http.StatusBadRequest, "question 不能为空", map[string]string{"error_code": "INVALID_BODY"})
			return
		}

		target, effectiveKBIDs, kbKind, ok := resolveAuthorizedEffectiveScopeWithFederation(
			w, r, guard, logStore, kbStore, metaStore,
			"qa:ask", optionalStringValue(payload.KBID), payload.KBIDs,
		)
		if !ok {
			return
		}

		topK := payload.TopK
		if topK <= 0 {
			topK = 8
		}
		if topK > 20 {
			topK = 20
		}
		diagPayload := adminRetrievalDiagnosticsPayload{
			Question: payload.Question,
			KBIDs:    effectiveKBIDs,
			TopK:     topK,
			Modes:    normalizeRetrievalDiagnosticModes(payload.Modes),
		}
		forwardBytes, _ := json.Marshal(diagPayload)

		upReq, err := http.NewRequestWithContext(
			r.Context(),
			http.MethodPost,
			"/api/internal/docqa/retrieval-diagnostics",
			bytes.NewReader(forwardBytes),
		)
		if err != nil {
			WriteJSON(w, http.StatusInternalServerError, "构造检索请求失败", map[string]string{"error_code": "INTERNAL_ERROR"})
			return
		}
		headers := buildScopedForwardHeaders(r, target, effectiveKBIDs)
		if !attachSignedUserDelegationHeader(w, r, guard.cfg, headers, "qa:ask", "/api/internal/docqa/retrieval-diagnostics", http.MethodPost, target.TenantID, target.ProjectID, effectiveKBIDs) {
			return
		}
		for k, v := range headers {
			if strings.TrimSpace(v) != "" {
				upReq.Header.Set(k, v)
			}
		}
		if tok := strings.TrimSpace(headers[internalTokenHeader]); tok != "" {
			upReq = upReq.WithContext(proxy.WithInternalSignedToken(upReq.Context(), tok))
		}
		upReq.Header.Set("Content-Type", "application/json; charset=utf-8")
		upReq.Header.Set("Accept", "application/json")

		upResp, err := pythonClient.Capture(upReq)
		if err != nil {
			logger.Error("evidence pack retrieval upstream failed", "error", err.Error())
			WriteJSON(w, http.StatusBadGateway, "检索上游调用失败", map[string]string{"error_code": "UPSTREAM_REQUEST_FAILED"})
			return
		}

		var upParsed map[string]interface{}
		_ = json.Unmarshal(upResp.Body, &upParsed)
		chunkIDs := extractChunkIDsFromRetrievalPayload(upParsed)

		enrichment := adminstore.SubgraphEnrichment{}
		if metaStore != nil && len(chunkIDs) > 0 {
			if enr, eErr := metaStore.QuerySubgraphEnrichment(r.Context(), effectiveKBIDs, nil, chunkIDs); eErr == nil {
				enrichment = filterEnrichmentEvidence(
					enr, payload.WorkIDs, payload.DocTypes, payload.EraLabels,
					payload.DomainTags, payload.YearFrom, payload.YearTo,
				)
			}
		}

		WriteJSON(w, http.StatusOK, "获取完整证据包成功", map[string]interface{}{
			"question":         payload.Question,
			"kb_kind":          kbKind,
			"scoped_kb_ids":    effectiveKBIDs,
			"retrieval":        upParsed,
			"provenances":      enrichment.Evidences,
			"events":           enrichment.Events,
			"measurements":     enrichment.Measurements,
			"media":            enrichment.MediaAssets,
			"temporal_norms":   enrichment.TemporalNorms,
			"spatial_norms":    enrichment.SpatialNorms,
		})
	}))
}

func extractChunkIDsFromRetrievalPayload(raw map[string]interface{}) []string {
	if raw == nil {
		return nil
	}
	seen := make(map[string]bool)
	out := make([]string, 0)
	addID := func(v interface{}) {
		if s, ok := v.(string); ok {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" && !seen[trimmed] {
				seen[trimmed] = true
				out = append(out, trimmed)
			}
		}
	}
	var walk func(node interface{})
	walk = func(node interface{}) {
		switch typed := node.(type) {
		case map[string]interface{}:
			if cid, ok := typed["chunk_id"]; ok {
				addID(cid)
			}
			for _, v := range typed {
				walk(v)
			}
		case []interface{}:
			for _, item := range typed {
				walk(item)
			}
		}
	}
	walk(raw)
	return out
}
