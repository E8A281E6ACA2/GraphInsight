package graph

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

func dedupSortedUTF8(items []string) []string {
	if len(items) == 0 {
		return []string{}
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
	sort.Strings(out)
	return out
}

func filterAndSortFacts(rawFacts []SourceFact, allow SnapshotSourceAllowance, defaultKB string) []SourceFact {
	if allow == nil || len(rawFacts) == 0 {
		return nil
	}
	type factKey struct {
		kb, doc, sf string
		gen         int64
	}
	dedup := make(map[factKey]SourceFact, len(rawFacts))
	for _, f := range rawFacts {
		kb := strings.TrimSpace(f.KBID)
		if kb == "" {
			kb = strings.TrimSpace(defaultKB)
		}
		doc := strings.TrimSpace(f.DocumentID)
		sfID := strings.TrimSpace(f.SourceFactID)
		if kb == "" || doc == "" || f.Generation < 1 || sfID == "" {
			continue
		}
		if !allow.AllowsSource(kb, doc, f.Generation) {
			continue
		}
		norm := f
		norm.KBID = kb
		norm.DocumentID = doc
		norm.SourceFactID = sfID
		norm.Labels = dedupSortedUTF8(f.Labels)
		norm.Tags = dedupSortedUTF8(f.Tags)
		norm.Aliases = dedupSortedUTF8(f.Aliases)
		dedup[factKey{kb: kb, doc: doc, gen: f.Generation, sf: sfID}] = norm
	}
	if len(dedup) == 0 {
		return nil
	}
	out := make([]SourceFact, 0, len(dedup))
	for _, f := range dedup {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].DocumentID != out[j].DocumentID {
			return out[i].DocumentID < out[j].DocumentID
		}
		if out[i].Generation != out[j].Generation {
			return out[i].Generation < out[j].Generation
		}
		if out[i].SourceFactID != out[j].SourceFactID {
			return out[i].SourceFactID < out[j].SourceFactID
		}
		return out[i].KBID < out[j].KBID
	})
	return out
}

func mergeFactProperties(facts []SourceFact) map[string]interface{} {
	winner := facts[0]
	merged := make(map[string]interface{})
	multiBuckets := make(map[string]map[string]struct{})
	scalarChosen := make(map[string]interface{})

	for _, f := range facts {
		if len(f.Properties) == 0 {
			continue
		}
		keys := make([]string, 0, len(f.Properties))
		for k := range f.Properties {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			val := f.Properties[k]
			switch typed := val.(type) {
			case []string:
				bucket := multiBuckets[k]
				if bucket == nil {
					bucket = make(map[string]struct{})
					multiBuckets[k] = bucket
				}
				for _, elem := range typed {
					if s := strings.TrimSpace(elem); s != "" {
						bucket[s] = struct{}{}
					}
				}
			case []interface{}:
				bucket := multiBuckets[k]
				if bucket == nil {
					bucket = make(map[string]struct{})
					multiBuckets[k] = bucket
				}
				for _, elem := range typed {
					if s := strings.TrimSpace(fmt.Sprint(elem)); s != "" {
						bucket[s] = struct{}{}
					}
				}
			default:
				if _, exists := scalarChosen[k]; !exists {
					scalarChosen[k] = val
				}
			}
		}
	}
	for k, v := range scalarChosen {
		merged[k] = v
	}
	for k, bucket := range multiBuckets {
		items := make([]string, 0, len(bucket))
		for s := range bucket {
			items = append(items, s)
		}
		sort.Strings(items)
		merged[k] = items
	}
	if winner.Name != "" {
		merged["name"] = winner.Name
	}
	if winner.Type != "" {
		merged["type"] = winner.Type
	}
	if winner.Summary != "" {
		merged["summary"] = winner.Summary
	}
	if winner.Description != "" {
		merged["description"] = winner.Description
	}
	return merged
}

func readableRefs(facts []SourceFact) []ReadableSourceRef {
	refs := make([]ReadableSourceRef, len(facts))
	for i, f := range facts {
		refs[i] = ReadableSourceRef{
			KBID:         f.KBID,
			DocumentID:   f.DocumentID,
			Generation:   f.Generation,
			SourceFactID: f.SourceFactID,
		}
	}
	return refs
}

func projectSingleEntity(id, defaultKB string, rawFacts []SourceFact, allow SnapshotSourceAllowance) (ProjectedEntity, bool) {
	facts := filterAndSortFacts(rawFacts, allow, defaultKB)
	if len(facts) == 0 {
		return ProjectedEntity{}, false
	}
	winner := facts[0]
	labelSet := make([]string, 0)
	tagSet := make([]string, 0)
	aliasSet := make([]string, 0)
	for _, f := range facts {
		labelSet = append(labelSet, f.Labels...)
		tagSet = append(tagSet, f.Tags...)
		aliasSet = append(aliasSet, f.Aliases...)
	}
	labels := dedupSortedUTF8(labelSet)
	tags := dedupSortedUTF8(tagSet)
	aliases := dedupSortedUTF8(aliasSet)
	props := mergeFactProperties(facts)
	if len(labels) > 0 {
		props["labels"] = append([]string(nil), labels...)
	}
	if len(tags) > 0 {
		props["tags"] = append([]string(nil), tags...)
	}
	if len(aliases) > 0 {
		props["aliases"] = append([]string(nil), aliases...)
	}
	return ProjectedEntity{
		ID:              strings.TrimSpace(id),
		KBID:            winner.KBID,
		Name:            winner.Name,
		Type:            winner.Type,
		Summary:         winner.Summary,
		Labels:          labels,
		Tags:            tags,
		Aliases:         aliases,
		Properties:      props,
		ReadableSources: readableRefs(facts),
		SourceCount:     len(facts),
	}, true
}

// ProjectEntities projects attributed entities against allow, hiding entities with 0 readable facts.
func ProjectEntities(entities []AttributedEntity, allow SnapshotSourceAllowance) []ProjectedEntity {
	out := make([]ProjectedEntity, 0, len(entities))
	for _, ent := range entities {
		if proj, ok := projectSingleEntity(ent.ID, ent.KBID, ent.SourceFacts, allow); ok {
			out = append(out, proj)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].ID < out[j].ID
	})
	return out
}

// ProjectRelations projects attributed relations against allow and optionally surviving entity IDs.
func ProjectRelations(relations []AttributedRelation, allow SnapshotSourceAllowance, survivingEntityIDs map[string]struct{}) []ProjectedRelation {
	out := make([]ProjectedRelation, 0, len(relations))
	for _, rel := range relations {
		src := strings.TrimSpace(rel.Source)
		tgt := strings.TrimSpace(rel.Target)
		if survivingEntityIDs != nil {
			if _, ok := survivingEntityIDs[src]; !ok {
				continue
			}
			if _, ok := survivingEntityIDs[tgt]; !ok {
				continue
			}
		}
		facts := filterAndSortFacts(rel.SourceFacts, allow, rel.KBID)
		if len(facts) == 0 {
			continue
		}
		winner := facts[0]
		relType := winner.Type
		if relType == "" {
			relType = strings.TrimSpace(rel.Type)
		}
		desc := winner.Description
		if desc == "" {
			desc = winner.Summary
		}
		props := mergeFactProperties(facts)
		if relType != "" {
			props["type"] = relType
		}
		if desc != "" {
			props["description"] = desc
		}
		out = append(out, ProjectedRelation{
			ID:              strings.TrimSpace(rel.ID),
			Source:          src,
			Target:          tgt,
			KBID:            winner.KBID,
			Type:            relType,
			Description:     desc,
			Properties:      props,
			ReadableSources: readableRefs(facts),
			SourceCount:     len(facts),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID != out[j].ID {
			return out[i].ID < out[j].ID
		}
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		if out[i].Target != out[j].Target {
			return out[i].Target < out[j].Target
		}
		return out[i].Type < out[j].Type
	})
	return out
}

// ProjectGraphSchema recomputes GraphSchemaResponse purely from snapshot-projected entities & relations.
func ProjectGraphSchema(sub AttributedGraphSubgraph, allow SnapshotSourceAllowance) GraphSchemaResponse {
	entities := ProjectEntities(sub.Entities, allow)
	entMap := make(map[string]ProjectedEntity, len(entities))
	entIDs := make(map[string]struct{}, len(entities))
	for _, e := range entities {
		entMap[e.ID] = e
		entIDs[e.ID] = struct{}{}
	}
	relations := ProjectRelations(sub.Relations, allow, entIDs)

	labelCounts := make(map[string]int64)
	type propKey struct{ owner, key string }
	nodePropCounts := make(map[propKey]int64)
	for _, e := range entities {
		lbls := e.Labels
		if len(lbls) == 0 && e.Type != "" {
			lbls = []string{e.Type}
		}
		for _, lbl := range lbls {
			labelCounts[lbl]++
		}
		owners := lbls
		if len(owners) == 0 {
			owners = []string{"Node"}
		}
		for _, owner := range owners {
			for k := range e.Properties {
				nodePropCounts[propKey{owner: owner, key: k}]++
			}
		}
	}

	relCounts := make(map[string]int64)
	relPropCounts := make(map[propKey]int64)
	type patKey struct {
		src, rel, tgt string
		srcLbls       []string
		tgtLbls       []string
	}
	patCounts := make(map[string]*GraphPatternSummary)
	for _, r := range relations {
		if r.Type != "" {
			relCounts[r.Type]++
		}
		owner := r.Type
		if owner == "" {
			owner = "RELATED"
		}
		for k := range r.Properties {
			relPropCounts[propKey{owner: owner, key: k}]++
		}
		srcEnt, hasSrc := entMap[r.Source]
		tgtEnt, hasTgt := entMap[r.Target]
		if hasSrc && hasTgt {
			k := strings.Join(srcEnt.Labels, "\x00") + "|" + r.Type + "|" + strings.Join(tgtEnt.Labels, "\x00")
			if existing, ok := patCounts[k]; ok {
				existing.Count++
			} else {
				patCounts[k] = &GraphPatternSummary{
					SourceLabels: append([]string{}, srcEnt.Labels...),
					Relationship: r.Type,
					TargetLabels: append([]string{}, tgtEnt.Labels...),
					Count:        1,
				}
			}
		}
	}

	labelsOut := make([]GraphLabelSummary, 0, len(labelCounts))
	for lbl, cnt := range labelCounts {
		labelsOut = append(labelsOut, GraphLabelSummary{Label: lbl, Count: cnt})
	}
	sort.Slice(labelsOut, func(i, j int) bool { return labelsOut[i].Label < labelsOut[j].Label })

	relsOut := make([]GraphRelationshipSummary, 0, len(relCounts))
	for rt, cnt := range relCounts {
		relsOut = append(relsOut, GraphRelationshipSummary{Type: rt, Count: cnt})
	}
	sort.Slice(relsOut, func(i, j int) bool { return relsOut[i].Type < relsOut[j].Type })

	nodePropsOut := make([]GraphPropertySummary, 0, len(nodePropCounts))
	for pk, cnt := range nodePropCounts {
		nodePropsOut = append(nodePropsOut, GraphPropertySummary{Owner: pk.owner, Key: pk.key, Count: cnt})
	}
	sort.Slice(nodePropsOut, func(i, j int) bool {
		if nodePropsOut[i].Owner != nodePropsOut[j].Owner {
			return nodePropsOut[i].Owner < nodePropsOut[j].Owner
		}
		return nodePropsOut[i].Key < nodePropsOut[j].Key
	})

	relPropsOut := make([]GraphPropertySummary, 0, len(relPropCounts))
	for pk, cnt := range relPropCounts {
		relPropsOut = append(relPropsOut, GraphPropertySummary{Owner: pk.owner, Key: pk.key, Count: cnt})
	}
	sort.Slice(relPropsOut, func(i, j int) bool {
		if relPropsOut[i].Owner != relPropsOut[j].Owner {
			return relPropsOut[i].Owner < relPropsOut[j].Owner
		}
		return relPropsOut[i].Key < relPropsOut[j].Key
	})

	patKeys := make([]string, 0, len(patCounts))
	for k := range patCounts {
		patKeys = append(patKeys, k)
	}
	sort.Strings(patKeys)
	patsOut := make([]GraphPatternSummary, 0, len(patKeys))
	for _, k := range patKeys {
		patsOut = append(patsOut, *patCounts[k])
	}

	return GraphSchemaResponse{
		Labels:         labelsOut,
		Relationships:  relsOut,
		Patterns:       patsOut,
		NodeProperties: nodePropsOut,
		RelProperties:  relPropsOut,
		SampleQuery:    sub.SampleQuery,
		Stats: GraphSchemaStats{
			NodeCount:     int64(len(entities)),
			EdgeCount:     int64(len(relations)),
			ExecutionTime: 0,
		},
	}
}

func extractFactsFromProperties(props map[string]interface{}, defaultKB string, fallbackLabels []string) []SourceFact {
	if len(props) == 0 {
		return nil
	}
	if raw, ok := props["source_facts"]; ok {
		switch typed := raw.(type) {
		case []SourceFact:
			return typed
		case []interface{}:
			out := make([]SourceFact, 0, len(typed))
			for _, elem := range typed {
				m, ok := elem.(map[string]interface{})
				if !ok {
					continue
				}
				sf := SourceFact{
					KBID:         strings.TrimSpace(fmt.Sprint(m["kb_id"])),
					DocumentID:   strings.TrimSpace(firstNonEmptyStr(m["document_id"], m["doc_id"])),
					SourceFactID: strings.TrimSpace(firstNonEmptyStr(m["source_fact_id"], m["fact_id"])),
					Name:         asString(m["name"]),
					Type:         asString(m["type"]),
					Summary:      asString(m["summary"]),
					Description:  asString(m["description"]),
					Labels:       asStringSlice(m["labels"]),
					Tags:         asStringSlice(m["tags"]),
					Aliases:      asStringSlice(m["aliases"]),
				}
				if sf.KBID == "<nil>" || sf.KBID == "" {
					sf.KBID = defaultKB
				}
				sf.Generation = asInt64(m["generation"])
				if subProps, ok := m["properties"].(map[string]interface{}); ok {
					sf.Properties = subProps
				}
				out = append(out, sf)
			}
			return out
		}
	}
	// Fallback single-document attribution metadata when source_facts slice wasn't embedded.
	docID := strings.TrimSpace(firstNonEmptyStr(props["doc_id"], props["document_id"]))
	gen := asInt64(props["generation"])
	kbID := strings.TrimSpace(asString(props["kb_id"]))
	if kbID == "" {
		kbID = defaultKB
	}
	if kbID == "" || docID == "" || gen < 1 {
		return nil
	}
	sfID := strings.TrimSpace(firstNonEmptyStr(props["source_fact_id"], props["fact_id"]))
	if sfID == "" {
		sfID = docID + ":fact"
	}
	return []SourceFact{{
		KBID:         kbID,
		DocumentID:   docID,
		Generation:   gen,
		SourceFactID: sfID,
		Name:         asString(props["name"]),
		Type:         asString(props["type"]),
		Summary:      asString(props["summary"]),
		Description:  asString(props["description"]),
		Labels:       append([]string{}, fallbackLabels...),
		Tags:         asStringSlice(props["tags"]),
		Aliases:      asStringSlice(props["aliases"]),
	}}
}

func firstNonEmptyStr(vals ...interface{}) string {
	for _, v := range vals {
		if s := asString(v); s != "" {
			return s
		}
	}
	return ""
}

func asString(v interface{}) string {
	if v == nil {
		return ""
	}
	s, ok := v.(string)
	if ok {
		return s
	}
	return ""
}

func asInt64(v interface{}) int64 {
	switch n := v.(type) {
	case int:
		return int64(n)
	case int64:
		return n
	case float64:
		return int64(n)
	case string:
		parsed, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return parsed
	default:
		return 0
	}
}

func asStringSlice(v interface{}) []string {
	switch typed := v.(type) {
	case []string:
		return typed
	case []interface{}:
		out := make([]string, 0, len(typed))
		for _, elem := range typed {
			if s := asString(elem); s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

// ProjectNodeDetail filters and derives NodeDetail strictly from snapshot-readable attribution; returns false if hidden.
func ProjectNodeDetail(detail NodeDetail, kbID string, allow SnapshotSourceAllowance) (NodeDetail, bool) {
	facts := extractFactsFromProperties(detail.Properties, kbID, detail.Labels)
	proj, ok := projectSingleEntity(detail.ID, kbID, facts, allow)
	if !ok {
		return NodeDetail{}, false
	}
	proj.Properties["readable_sources"] = proj.ReadableSources
	proj.Properties["source_count"] = proj.SourceCount
	return NodeDetail{
		ID:         detail.ID,
		Labels:     proj.Labels,
		Properties: proj.Properties,
		Media:      detail.Media,
	}, true
}

// ProjectExpandResponse filters Nodes and Edges against allow, pruning unattributed/dangling items and recomputing Stats.
func ProjectExpandResponse(resp QueryResponse, kbID string, allow SnapshotSourceAllowance) QueryResponse {
	survivingNodes := make([]Node, 0, len(resp.Nodes))
	survivingIDs := make(map[string]struct{}, len(resp.Nodes))
	for _, n := range resp.Nodes {
		facts := extractFactsFromProperties(n.Properties, kbID, n.Labels)
		proj, ok := projectSingleEntity(n.ID, kbID, facts, allow)
		if !ok {
			continue
		}
		proj.Properties["readable_sources"] = proj.ReadableSources
		proj.Properties["source_count"] = proj.SourceCount
		survivingIDs[n.ID] = struct{}{}
		survivingNodes = append(survivingNodes, Node{
			ID:         n.ID,
			Labels:     proj.Labels,
			Properties: proj.Properties,
		})
	}

	rawRels := make([]AttributedRelation, 0, len(resp.Edges))
	for _, e := range resp.Edges {
		rawRels = append(rawRels, AttributedRelation{
			ID:          e.ID,
			Source:      e.Source,
			Target:      e.Target,
			KBID:        kbID,
			Type:        e.Type,
			SourceFacts: extractFactsFromProperties(e.Properties, kbID, nil),
		})
	}
	projRels := ProjectRelations(rawRels, allow, survivingIDs)
	survivingEdges := make([]Edge, 0, len(projRels))
	for _, r := range projRels {
		r.Properties["readable_sources"] = r.ReadableSources
		r.Properties["source_count"] = r.SourceCount
		survivingEdges = append(survivingEdges, Edge{
			ID:         r.ID,
			Source:     r.Source,
			Target:     r.Target,
			Type:       r.Type,
			Properties: r.Properties,
		})
	}

	return QueryResponse{
		Nodes: survivingNodes,
		Edges: survivingEdges,
		Stats: Stats{
			NodeCount:     len(survivingNodes),
			EdgeCount:     len(survivingEdges),
			ExecutionTime: resp.Stats.ExecutionTime,
		},
	}
}
