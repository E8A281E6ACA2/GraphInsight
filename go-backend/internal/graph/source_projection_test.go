package graph

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

type fakeAllowance map[string]int64

func (f fakeAllowance) AllowsSource(kbID string, docID string, generation int64) bool {
	gen, ok := f[kbID+"\x00"+docID]
	return ok && gen == generation
}

func TestSourceProjectionFP06SixBranchMatrix(t *testing.T) {
	t.Parallel()

	factA := SourceFact{
		KBID: "kb-1", DocumentID: "doc-20", Generation: 1, SourceFactID: "sf-a",
		Name: "NameFromA", Type: "Protein", Summary: "SummaryA",
		Labels: []string{"Entity", "A_LABEL"}, Tags: []string{"tag-a", "shared"}, Aliases: []string{"AliasA"},
	}
	factB := SourceFact{
		KBID: "kb-1", DocumentID: "doc-10", Generation: 2, SourceFactID: "sf-b",
		Name: "B_ONLY_NAME", Type: "Gene", Summary: "B_ONLY_SUMMARY",
		Labels: []string{"Entity", "B_ONLY"}, Tags: []string{"tag-b", "shared"}, Aliases: []string{"B_ONLY_ALIAS"},
	}

	sharedEnt := AttributedEntity{
		ID: "e-shared", KBID: "kb-1",
		GlobalName: "POLLUTED_GLOBAL_NAME", GlobalType: "POLLUTED_TYPE",
		GlobalSummary: "B_ONLY_POLLUTED_SUMMARY", GlobalLabels: []string{"B_ONLY_GLOBAL"},
		Properties:  map[string]interface{}{"name": "POLLUTED_PROP"},
		SourceFacts: []SourceFact{factA, factB},
	}
	bOnlyEnt := AttributedEntity{
		ID: "e-bonly", KBID: "kb-1",
		GlobalName: "B_ONLY_NODE", GlobalLabels: []string{"B_ONLY"},
		SourceFacts: []SourceFact{factB},
	}
	relShared := AttributedRelation{
		ID: "r-1", Source: "e-shared", Target: "e-bonly", KBID: "kb-1", Type: "POLLUTED_REL",
		SourceFacts: []SourceFact{
			{KBID: "kb-1", DocumentID: "doc-10", Generation: 2, SourceFactID: "rf-b", Type: "REGULATES_B", Description: "DescB"},
		},
	}

	// Branch 1-4: B not in snapshot (unpublished / revoked / deleted / failed) -> A only, 0 B_ONLY, rel hidden
	onlyA := fakeAllowance{"kb-1\x00doc-20": 1}
	schemaA := ProjectGraphSchema(AttributedGraphSubgraph{
		Entities:  []AttributedEntity{sharedEnt, bOnlyEnt},
		Relations: []AttributedRelation{relShared},
	}, onlyA)
	if schemaA.Stats.NodeCount != 1 || schemaA.Stats.EdgeCount != 0 {
		t.Fatalf("expected 1 node 0 edges when only A readable, got %+v", schemaA.Stats)
	}
	for _, lbl := range schemaA.Labels {
		if lbl.Label == "B_ONLY" || lbl.Label == "B_ONLY_GLOBAL" {
			t.Fatalf("leaked forbidden label: %+v", lbl)
		}
	}
	projA := ProjectEntities([]AttributedEntity{sharedEnt, bOnlyEnt}, onlyA)
	if len(projA) != 1 || projA[0].Name != "NameFromA" || projA[0].SourceCount != 1 {
		t.Fatalf("unexpected projected entity when only A readable: %+v", projA)
	}

	// Branch 5: A + B both readable across reversed orderings -> doc-10 < doc-20 tie-break selects B single-value + canonical union
	both := fakeAllowance{"kb-1\x00doc-20": 1, "kb-1\x00doc-10": 2}
	entAB := sharedEnt
	entBA := sharedEnt
	entBA.SourceFacts = []SourceFact{factB, factA}
	projAB := ProjectEntities([]AttributedEntity{entAB}, both)
	projBA := ProjectEntities([]AttributedEntity{entBA}, both)
	if !reflect.DeepEqual(projAB, projBA) {
		t.Fatalf("order invariance failed: %+v vs %+v", projAB, projBA)
	}
	if projAB[0].Name != "B_ONLY_NAME" || projAB[0].SourceCount != 2 {
		t.Fatalf("expected doc-10 < doc-20 tie-break winner B_ONLY_NAME, got %+v", projAB[0])
	}
	wantLabels := []string{"A_LABEL", "B_ONLY", "Entity"}
	if !reflect.DeepEqual(projAB[0].Labels, wantLabels) {
		t.Fatalf("expected sorted union labels %v, got %v", wantLabels, projAB[0].Labels)
	}

	// Branch 6: no readable sources -> 0 entities, 0 relations, 0 counts
	empty := fakeAllowance{}
	schemaEmpty := ProjectGraphSchema(AttributedGraphSubgraph{
		Entities:  []AttributedEntity{sharedEnt, bOnlyEnt},
		Relations: []AttributedRelation{relShared},
	}, empty)
	if schemaEmpty.Stats.NodeCount != 0 || schemaEmpty.Stats.EdgeCount != 0 || len(schemaEmpty.Labels) != 0 {
		t.Fatalf("expected completely empty schema for 0 readable sources, got %+v", schemaEmpty)
	}
}

func TestProjectExpandDropsDanglingEdgesAndPollutedProps(t *testing.T) {
	t.Parallel()
	allow := fakeAllowance{"kb-1\x00doc-a": 1}
	raw := QueryResponse{
		Nodes: []Node{
			{
				ID: "n1", Labels: []string{"POLLUTED"},
				Properties: map[string]interface{}{
					"name": "POLLUTED",
					"source_facts": []SourceFact{
						{KBID: "kb-1", DocumentID: "doc-a", Generation: 1, SourceFactID: "sf1", Name: "CleanN1", Labels: []string{"CleanLabel"}},
					},
				},
			},
			{
				ID: "n2", Labels: []string{"SECRET"},
				Properties: map[string]interface{}{
					"source_facts": []SourceFact{
						{KBID: "kb-1", DocumentID: "doc-b", Generation: 2, SourceFactID: "sf2", Name: "SecretN2"},
					},
				},
			},
		},
		Edges: []Edge{
			{
				ID: "e1", Source: "n1", Target: "n2", Type: "LINKS",
				Properties: map[string]interface{}{
					"source_facts": []SourceFact{
						{KBID: "kb-1", DocumentID: "doc-a", Generation: 1, SourceFactID: "ef1", Type: "LINKS"},
					},
				},
			},
		},
		Stats: Stats{NodeCount: 2, EdgeCount: 1},
	}
	got := ProjectExpandResponse(raw, "kb-1", allow)
	if len(got.Nodes) != 1 || got.Nodes[0].Properties["name"] != "CleanN1" {
		t.Fatalf("expected only CleanN1 surviving, got %+v", got.Nodes)
	}
	if len(got.Edges) != 0 || got.Stats.NodeCount != 1 || got.Stats.EdgeCount != 0 {
		t.Fatalf("expected dangling edge to hidden n2 stripped & stats recomputed, got %+v", got)
	}
}


func TestSourceProjectionSixBranchParityJSON(t *testing.T) {
	rawEnv := os.Getenv("GI_PARITY_INPUT_JSON")
	type parityInput struct {
		Allowed []struct {
			KBID       string `json:"kb_id"`
			DocID      string `json:"doc_id"`
			Generation int64  `json:"generation"`
		} `json:"allowed"`
		Entities    []AttributedEntity   `json:"entities"`
		Relations   []AttributedRelation `json:"relations"`
		SampleQuery string               `json:"sample_query"`
	}
	var inp parityInput
	if rawEnv != "" {
		if err := json.Unmarshal([]byte(rawEnv), &inp); err != nil {
			t.Fatalf("unmarshal GI_PARITY_INPUT_JSON: %v", err)
		}
	} else {
		inp = parityInput{
			Allowed: []struct {
				KBID       string `json:"kb_id"`
				DocID      string `json:"doc_id"`
				Generation int64  `json:"generation"`
			}{
				{KBID: "kb-1", DocID: "doc-20", Generation: 1},
				{KBID: "kb-1", DocID: "doc-10", Generation: 2},
			},
			Entities: []AttributedEntity{
				{
					ID: "e-shared", KBID: "kb-1", GlobalName: "GLOBAL_STALE",
					SourceFacts: []SourceFact{
						{KBID: "kb-1", DocumentID: "doc-20", Generation: 1, SourceFactID: "sf-a", Name: "AlphaFrom20", Type: "Protein", Labels: []string{"L_A"}},
						{KBID: "kb-1", DocumentID: "doc-10", Generation: 2, SourceFactID: "sf-b", Name: "BetaFrom10", Type: "Gene", Labels: []string{"L_B"}},
					},
				},
			},
			SampleQuery: "MATCH (n) RETURN n LIMIT 5",
		}
	}

	allow := fakeAllowance{}
	for _, a := range inp.Allowed {
		allow[a.KBID+"\x00"+a.DocID] = a.Generation
	}
	ents := ProjectEntities(inp.Entities, allow)
	surviving := make(map[string]struct{}, len(ents))
	for _, e := range ents {
		surviving[e.ID] = struct{}{}
	}
	rels := ProjectRelations(inp.Relations, allow, surviving)
	schema := ProjectGraphSchema(AttributedGraphSubgraph{Entities: inp.Entities, Relations: inp.Relations, SampleQuery: inp.SampleQuery}, allow)

	outBytes, err := json.Marshal(map[string]interface{}{
		"entities":  ents,
		"relations": rels,
		"schema":    schema,
	})
	if err != nil {
		t.Fatalf("marshal parity result: %v", err)
	}
	if len(ents) > 0 && ents[0].Name == "GLOBAL_STALE" {
		t.Fatalf("untrusted global field leaked: %+v", ents[0])
	}
	t.Logf("PARITY_RESULT_JSON=%s", string(outBytes))
}
