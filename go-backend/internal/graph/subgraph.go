package graph

import (
	"context"
	"fmt"
	"strings"

	"github.com/neo4j/neo4j-go-driver/v5/neo4j/dbtype"
)

const (
	MaxSubgraphNodesHardCap = 200
	DefaultSubgraphNodes    = 120
	MaxSubgraphEdgesHardCap = 400
	DefaultSubgraphEdges    = 240
	MaxExpandNewNodesCap    = 20
	DefaultExpandNewNodes   = 20
)

type BoundedSubgraphRequest struct {
	KBIDs             []string `json:"kb_ids"`
	Query             string   `json:"query,omitempty"`
	EntityTypes       []string `json:"entity_types,omitempty"`
	SeedEntityKeys    []string `json:"seed_entity_keys,omitempty"`
	ExcludeEntityKeys []string `json:"exclude_entity_keys,omitempty"`
	MaxNodes          int      `json:"max_nodes,omitempty"`
	MaxEdges          int      `json:"max_edges,omitempty"`
}

type SubgraphExpandRequest struct {
	KBIDs             []string `json:"kb_ids"`
	EntityKey         string   `json:"entity_key"`
	ExcludeEntityKeys []string `json:"exclude_entity_keys,omitempty"`
	Direction         string   `json:"direction,omitempty"`
	MaxNewNodes       int      `json:"max_new_nodes,omitempty"`
}

type SubgraphNodeDTO struct {
	ID                  string                 `json:"id"`
	EntityKey           string                 `json:"entity_key"`
	Name                string                 `json:"name"`
	EntityType          string                 `json:"entity_type"`
	SubType             string                 `json:"sub_type,omitempty"`
	KBID                string                 `json:"kb_id"`
	PrimaryMediaID      string                 `json:"primary_media_id,omitempty"`
	PrimaryThumbnailURL string                 `json:"primary_thumbnail_url,omitempty"`
	Properties          map[string]interface{} `json:"properties,omitempty"`
}

type SubgraphEdgeDTO struct {
	ID         string                 `json:"id"`
	Source     string                 `json:"source"`
	Target     string                 `json:"target"`
	Predicate  string                 `json:"predicate"`
	KBID       string                 `json:"kb_id"`
	Evidence   string                 `json:"evidence,omitempty"`
	Origin     string                 `json:"origin,omitempty"`
	Properties map[string]interface{} `json:"properties,omitempty"`
}

type BoundedSubgraphResponse struct {
	Nodes           []SubgraphNodeDTO `json:"nodes"`
	Edges           []SubgraphEdgeDTO `json:"edges"`
	Truncated       bool              `json:"truncated"`
	TotalCandidates int               `json:"total_candidates"`
	AppliedMaxNodes int               `json:"applied_max_nodes"`
	AppliedMaxEdges int               `json:"applied_max_edges"`
}

// ClampSubgraphLimits enforces hard payload protection bounds (nodes <= 200, edges <= 400).
func ClampSubgraphLimits(maxNodes, maxEdges int) (int, int) {
	n := maxNodes
	if n <= 0 {
		n = DefaultSubgraphNodes
	}
	if n > MaxSubgraphNodesHardCap {
		n = MaxSubgraphNodesHardCap
	}
	e := maxEdges
	if e <= 0 {
		e = DefaultSubgraphEdges
	}
	if e > MaxSubgraphEdgesHardCap {
		e = MaxSubgraphEdgesHardCap
	}
	return n, e
}

// ClampExpandLimit enforces neighborhood expand growth cap (<= 20 new nodes per call).
func ClampExpandLimit(maxNewNodes int) int {
	if maxNewNodes <= 0 {
		return DefaultExpandNewNodes
	}
	if maxNewNodes > MaxExpandNewNodesCap {
		return MaxExpandNewNodesCap
	}
	return maxNewNodes
}

func nodeDTOFromNeo4j(node dbtype.Node) SubgraphNodeDTO {
	props := make(map[string]interface{}, len(node.Props))
	for k, v := range node.Props {
		props[k] = v
	}
	eKey := strings.TrimSpace(fmt.Sprint(props["entity_key"]))
	if eKey == "" || eKey == "<nil>" {
		eKey = node.ElementId
	}
	name := strings.TrimSpace(fmt.Sprint(props["name"]))
	if name == "<nil>" {
		name = ""
	}
	eType := strings.TrimSpace(fmt.Sprint(props["entity_type"]))
	if eType == "" || eType == "<nil>" {
		if len(node.Labels) > 0 {
			eType = node.Labels[0]
		}
	}
	subType := strings.TrimSpace(fmt.Sprint(props["sub_type"]))
	if subType == "<nil>" {
		subType = ""
	}
	kbID := strings.TrimSpace(fmt.Sprint(props["kb_id"]))
	if kbID == "<nil>" {
		kbID = ""
	}
	pmID := strings.TrimSpace(fmt.Sprint(props["primary_media_id"]))
	if pmID == "<nil>" {
		pmID = ""
	}
	pmURL := strings.TrimSpace(fmt.Sprint(props["primary_thumbnail_url"]))
	if pmURL == "<nil>" {
		pmURL = ""
	}
	return SubgraphNodeDTO{
		ID:                  eKey,
		EntityKey:           eKey,
		Name:                name,
		EntityType:          eType,
		SubType:             subType,
		KBID:                kbID,
		PrimaryMediaID:      pmID,
		PrimaryThumbnailURL: pmURL,
		Properties:          props,
	}
}

func edgeDTOFromNeo4j(rel dbtype.Relationship, keyByElementID map[string]string) SubgraphEdgeDTO {
	props := make(map[string]interface{}, len(rel.Props))
	for k, v := range rel.Props {
		props[k] = v
	}
	pred := strings.TrimSpace(fmt.Sprint(props["predicate"]))
	if pred == "" || pred == "<nil>" {
		pred = rel.Type
	}
	kbID := strings.TrimSpace(fmt.Sprint(props["kb_id"]))
	if kbID == "<nil>" || kbID == "" {
		if b := strings.TrimSpace(fmt.Sprint(props["bridge_kb_id"])); b != "" && b != "<nil>" {
			kbID = b
		}
	}
	ev := strings.TrimSpace(fmt.Sprint(props["evidence"]))
	if ev == "<nil>" {
		ev = ""
	}
	orig := strings.TrimSpace(fmt.Sprint(props["origin"]))
	if orig == "<nil>" {
		orig = ""
	}
	src := keyByElementID[rel.StartElementId]
	if src == "" {
		src = rel.StartElementId
	}
	tgt := keyByElementID[rel.EndElementId]
	if tgt == "" {
		tgt = rel.EndElementId
	}
	return SubgraphEdgeDTO{
		ID:         rel.ElementId,
		Source:     src,
		Target:     tgt,
		Predicate:  pred,
		KBID:       kbID,
		Evidence:   ev,
		Origin:     orig,
		Properties: props,
	}
}

func (s *Service) QueryBoundedSubgraph(ctx context.Context, req BoundedSubgraphRequest) (BoundedSubgraphResponse, error) {
	if len(req.KBIDs) == 0 {
		return BoundedSubgraphResponse{}, ErrKBScopeRequired
	}
	maxNodes, maxEdges := ClampSubgraphLimits(req.MaxNodes, req.MaxEdges)
	resp := BoundedSubgraphResponse{
		Nodes:           make([]SubgraphNodeDTO, 0),
		Edges:           make([]SubgraphEdgeDTO, 0),
		AppliedMaxNodes: maxNodes,
		AppliedMaxEdges: maxEdges,
	}

	session, err := s.newSession(ctx)
	if err != nil {
		return resp, err
	}
	defer session.Close(ctx)

	qCtx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	// Fetch maxNodes+1 to detect truncation accurately without counting the entire DB
	cypherNodes := `
		MATCH (n)
		WHERE (n:Entity OR n:Event)
		  AND n.kb_id IN $kb_ids
		  AND ($query = '' OR toLower(coalesce(n.name, '')) CONTAINS toLower($query) OR toLower(coalesce(n.normalized_name, '')) CONTAINS toLower($query))
		  AND (size($entity_types) = 0 OR coalesce(n.entity_type, '') IN $entity_types)
		  AND (size($seed_keys) = 0 OR n.entity_key IN $seed_keys)
		  AND (size($exclude_keys) = 0 OR NOT (n.entity_key IN $exclude_keys))
		RETURN n
		LIMIT $node_limit_plus_one
	`
	params := map[string]interface{}{
		"kb_ids":              req.KBIDs,
		"query":               strings.TrimSpace(req.Query),
		"entity_types":        req.EntityTypes,
		"seed_keys":           req.SeedEntityKeys,
		"exclude_keys":        req.ExcludeEntityKeys,
		"node_limit_plus_one": maxNodes + 1,
	}
	resNodes, err := session.Run(qCtx, cypherNodes, params)
	if err != nil {
		return resp, err
	}

	keyByElementID := make(map[string]string)
	seenKeys := make(map[string]bool)
	elemIDs := make([]string, 0)
	for resNodes.Next(qCtx) {
		val, ok := resNodes.Record().Get("n")
		if !ok {
			continue
		}
		node, ok := val.(dbtype.Node)
		if !ok {
			continue
		}
		if len(resp.Nodes) >= maxNodes {
			resp.Truncated = true
			continue
		}
		dto := nodeDTOFromNeo4j(node)
		if !seenKeys[dto.EntityKey] {
			seenKeys[dto.EntityKey] = true
			resp.Nodes = append(resp.Nodes, dto)
			keyByElementID[node.ElementId] = dto.EntityKey
			elemIDs = append(elemIDs, node.ElementId)
		}
	}
	if err := resNodes.Err(); err != nil {
		return resp, err
	}
	resp.TotalCandidates = len(resp.Nodes)
	if resp.Truncated {
		resp.TotalCandidates = len(resp.Nodes) + 1
	}

	if len(elemIDs) == 0 {
		return resp, nil
	}

	cypherEdges := `
		MATCH (a)-[r]->(b)
		WHERE elementId(a) IN $elem_ids
		  AND elementId(b) IN $elem_ids
		  AND (coalesce(r.kb_id, '') IN $kb_ids OR coalesce(r.bridge_kb_id, '') IN $kb_ids)
		  AND coalesce(r.origin, '') <> 'model_candidate'
		RETURN r
		LIMIT $edge_limit_plus_one
	`
	resEdges, err := session.Run(qCtx, cypherEdges, map[string]interface{}{
		"elem_ids":            elemIDs,
		"kb_ids":              req.KBIDs,
		"edge_limit_plus_one": maxEdges + 1,
	})
	if err != nil {
		return resp, err
	}
	for resEdges.Next(qCtx) {
		val, ok := resEdges.Record().Get("r")
		if !ok {
			continue
		}
		rel, ok := val.(dbtype.Relationship)
		if !ok {
			continue
		}
		if len(resp.Edges) >= maxEdges {
			resp.Truncated = true
			break
		}
		resp.Edges = append(resp.Edges, edgeDTOFromNeo4j(rel, keyByElementID))
	}
	return resp, resEdges.Err()
}

func (s *Service) ExpandSubgraphNeighborhood(ctx context.Context, req SubgraphExpandRequest) (BoundedSubgraphResponse, error) {
	if len(req.KBIDs) == 0 {
		return BoundedSubgraphResponse{}, ErrKBScopeRequired
	}
	targetKey := strings.TrimSpace(req.EntityKey)
	if targetKey == "" {
		return BoundedSubgraphResponse{}, fmt.Errorf("entity_key is required")
	}
	capNodes := ClampExpandLimit(req.MaxNewNodes)
	resp := BoundedSubgraphResponse{
		Nodes:           make([]SubgraphNodeDTO, 0),
		Edges:           make([]SubgraphEdgeDTO, 0),
		AppliedMaxNodes: capNodes,
		AppliedMaxEdges: MaxSubgraphEdgesHardCap,
	}

	session, err := s.newSession(ctx)
	if err != nil {
		return resp, err
	}
	defer session.Close(ctx)

	qCtx, cancel := context.WithTimeout(ctx, defaultQueryTimeout)
	defer cancel()

	dir := strings.ToLower(strings.TrimSpace(req.Direction))
	pattern := "(n)-[r]-(m)"
	if dir == "in" {
		pattern = "(n)<-[r]-(m)"
	} else if dir == "out" {
		pattern = "(n)-[r]->(m)"
	}
	cypher := fmt.Sprintf(`
		MATCH %s
		WHERE (n.entity_key = $target_key OR elementId(n) = $target_key)
		  AND n.kb_id IN $kb_ids
		  AND m.kb_id IN $kb_ids
		  AND (m:Entity OR m:Event)
		  AND (size($exclude_keys) = 0 OR NOT (m.entity_key IN $exclude_keys))
		  AND coalesce(r.origin, '') <> 'model_candidate'
		RETURN n, r, m
		LIMIT $limit_plus_one
	`, pattern)
	records, err := session.Run(qCtx, cypher, map[string]interface{}{
		"target_key":     targetKey,
		"kb_ids":         req.KBIDs,
		"exclude_keys":   req.ExcludeEntityKeys,
		"limit_plus_one": capNodes + 1,
	})
	if err != nil {
		return resp, err
	}

	keyByElementID := make(map[string]string)
	seenNodes := make(map[string]bool)
	seenEdges := make(map[string]bool)
	newNeighborCount := 0

	for records.Next(qCtx) {
		rec := records.Record()
		nVal, _ := rec.Get("n")
		mVal, _ := rec.Get("m")
		rVal, _ := rec.Get("r")
		nNode, okN := nVal.(dbtype.Node)
		mNode, okM := mVal.(dbtype.Node)
		rel, okR := rVal.(dbtype.Relationship)
		if !okN || !okM || !okR {
			continue
		}
		nDTO := nodeDTOFromNeo4j(nNode)
		mDTO := nodeDTOFromNeo4j(mNode)
		if !seenNodes[mDTO.EntityKey] {
			if newNeighborCount >= capNodes {
				resp.Truncated = true
				continue
			}
			newNeighborCount++
			seenNodes[mDTO.EntityKey] = true
			resp.Nodes = append(resp.Nodes, mDTO)
			keyByElementID[mNode.ElementId] = mDTO.EntityKey
		}
		if !seenNodes[nDTO.EntityKey] {
			seenNodes[nDTO.EntityKey] = true
			resp.Nodes = append(resp.Nodes, nDTO)
			keyByElementID[nNode.ElementId] = nDTO.EntityKey
		}
		if !seenEdges[rel.ElementId] {
			seenEdges[rel.ElementId] = true
			resp.Edges = append(resp.Edges, edgeDTOFromNeo4j(rel, keyByElementID))
		}
	}
	resp.TotalCandidates = len(resp.Nodes)
	if resp.Truncated {
		resp.TotalCandidates++
	}
	return resp, records.Err()
}
