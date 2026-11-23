package graph

type QueryRequest struct {
	Cypher     string                 `json:"cypher"`
	Parameters map[string]interface{} `json:"parameters,omitempty"`
}

type ExpandRequest struct {
	NodeID            string   `json:"nodeId"`
	Direction         string   `json:"direction,omitempty"`
	RelationshipTypes []string `json:"relationshipTypes,omitempty"`
	Limit             int      `json:"limit,omitempty"`
	// KBID 是 M4-R1 FIX #3 的硬作用域：普通工作台图谱接口禁止无 KB 查询。
	// 由 handler 从 header/query/body 归一化后注入，服务层空值直接拒绝。
	KBID string `json:"kb_id,omitempty"`
}

type Node struct {
	ID         string                 `json:"id"`
	Labels     []string               `json:"labels"`
	Properties map[string]interface{} `json:"properties"`
}

type Edge struct {
	ID         string                 `json:"id"`
	Source     string                 `json:"source"`
	Target     string                 `json:"target"`
	Type       string                 `json:"type"`
	Properties map[string]interface{} `json:"properties"`
}

type MediaResource struct {
	Filename  string   `json:"filename"`
	URL       string   `json:"url"`
	Thumbnail string   `json:"thumbnail,omitempty"`
	Duration  *float64 `json:"duration,omitempty"`
}

type NodeDetail struct {
	ID         string                     `json:"id"`
	Labels     []string                   `json:"labels"`
	Properties map[string]interface{}     `json:"properties"`
	Media      map[string][]MediaResource `json:"media"`
}

type Stats struct {
	NodeCount     int     `json:"nodeCount"`
	EdgeCount     int     `json:"edgeCount"`
	ExecutionTime float64 `json:"executionTime"`
}

type QueryResponse struct {
	Nodes []Node `json:"nodes"`
	Edges []Edge `json:"edges"`
	Stats Stats  `json:"stats"`
}

type GraphSchemaResponse struct {
	Labels         []GraphLabelSummary        `json:"labels"`
	Relationships  []GraphRelationshipSummary `json:"relationships"`
	Patterns       []GraphPatternSummary      `json:"patterns"`
	NodeProperties []GraphPropertySummary     `json:"nodeProperties"`
	RelProperties  []GraphPropertySummary     `json:"relProperties"`
	SampleQuery    string                     `json:"sampleQuery"`
	Stats          GraphSchemaStats           `json:"stats"`
}

type GraphLabelSummary struct {
	Label string `json:"label"`
	Count int64  `json:"count"`
}

type GraphRelationshipSummary struct {
	Type  string `json:"type"`
	Count int64  `json:"count"`
}

type GraphPatternSummary struct {
	SourceLabels []string `json:"sourceLabels"`
	Relationship string   `json:"relationship"`
	TargetLabels []string `json:"targetLabels"`
	Count        int64    `json:"count"`
}

type GraphPropertySummary struct {
	Owner string `json:"owner"`
	Key   string `json:"key"`
	Count int64  `json:"count"`
}

type GraphSchemaStats struct {
	NodeCount     int64   `json:"nodeCount"`
	EdgeCount     int64   `json:"edgeCount"`
	ExecutionTime float64 `json:"executionTime"`
}

type GraphCounts struct {
	NodeCount         int64 `json:"node_count"`
	RelationshipCount int64 `json:"relationship_count"`
}

type RuntimeConnectionInfo struct {
	URI             string `json:"uri"`
	Database        string `json:"database"`
	ConfigMode      string `json:"config_mode"`
	ConfigSource    string `json:"config_source"`
	ResolutionError string `json:"resolution_error,omitempty"`
}

type DocumentGraphStats struct {
	Documents      int64 `json:"documents"`
	Chunks         int64 `json:"chunks"`
	Relations      int64 `json:"relations"`
	OrphanEntities int64 `json:"orphan_entities"`
	Entities       int64 `json:"entities,omitempty"`
}

// SnapshotSourceAllowance checks whether (kbID, docID, generation) is authorized by the active ReadSnapshot.
type SnapshotSourceAllowance interface {
	AllowsSource(kbID string, docID string, generation int64) bool
}

// SourceFact captures per-source attribution metadata for §P4 shared-entity projection.
type SourceFact struct {
	KBID         string                 `json:"kb_id"`
	DocumentID   string                 `json:"document_id"`
	Generation   int64                  `json:"generation"`
	SourceFactID string                 `json:"source_fact_id"`
	Name         string                 `json:"name,omitempty"`
	Type         string                 `json:"type,omitempty"`
	Summary      string                 `json:"summary,omitempty"`
	Description  string                 `json:"description,omitempty"`
	Labels       []string               `json:"labels,omitempty"`
	Tags         []string               `json:"tags,omitempty"`
	Aliases      []string               `json:"aliases,omitempty"`
	Properties   map[string]interface{} `json:"properties,omitempty"`
}

// ReadableSourceRef identifies a surviving source fact in deterministic order.
type ReadableSourceRef struct {
	KBID         string `json:"kb_id"`
	DocumentID   string `json:"document_id"`
	Generation   int64  `json:"generation"`
	SourceFactID string `json:"source_fact_id"`
}

// AttributedEntity is a raw graph entity with per-source facts plus untrusted global fields.
type AttributedEntity struct {
	ID            string                 `json:"id"`
	KBID          string                 `json:"kb_id"`
	GlobalName    string                 `json:"global_name,omitempty"`
	GlobalType    string                 `json:"global_type,omitempty"`
	GlobalSummary string                 `json:"global_summary,omitempty"`
	GlobalLabels  []string               `json:"global_labels,omitempty"`
	Properties    map[string]interface{} `json:"properties,omitempty"`
	SourceFacts   []SourceFact           `json:"source_facts"`
}

// AttributedRelation is a raw graph relation with per-source facts plus untrusted global fields.
type AttributedRelation struct {
	ID            string                 `json:"id"`
	Source        string                 `json:"source"`
	Target        string                 `json:"target"`
	KBID          string                 `json:"kb_id"`
	Type          string                 `json:"type,omitempty"`
	GlobalSummary string                 `json:"global_summary,omitempty"`
	Properties    map[string]interface{} `json:"properties,omitempty"`
	SourceFacts   []SourceFact           `json:"source_facts"`
}

// AttributedGraphSubgraph is the raw subgraph payload returned by attributedGraphReadService.
type AttributedGraphSubgraph struct {
	Entities    []AttributedEntity   `json:"entities"`
	Relations   []AttributedRelation `json:"relations"`
	SampleQuery string               `json:"sampleQuery,omitempty"`
}

// ProjectedEntity represents an entity strictly derived from snapshot-readable SourceFacts.
type ProjectedEntity struct {
	ID              string                 `json:"id"`
	KBID            string                 `json:"kb_id"`
	Name            string                 `json:"name"`
	Type            string                 `json:"type"`
	Summary         string                 `json:"summary"`
	Labels          []string               `json:"labels"`
	Tags            []string               `json:"tags"`
	Aliases         []string               `json:"aliases"`
	Properties      map[string]interface{} `json:"properties"`
	ReadableSources []ReadableSourceRef    `json:"readable_sources"`
	SourceCount     int                    `json:"source_count"`
}

// ProjectedRelation represents a relation strictly derived from snapshot-readable SourceFacts.
type ProjectedRelation struct {
	ID              string                 `json:"id"`
	Source          string                 `json:"source"`
	Target          string                 `json:"target"`
	KBID            string                 `json:"kb_id"`
	Type            string                 `json:"type"`
	Description     string                 `json:"description"`
	Properties      map[string]interface{} `json:"properties"`
	ReadableSources []ReadableSourceRef    `json:"readable_sources"`
	SourceCount     int                    `json:"source_count"`
}
