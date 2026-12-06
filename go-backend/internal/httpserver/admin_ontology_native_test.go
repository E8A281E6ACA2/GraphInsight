package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type ontologyMockStore struct {
	*stage19SnapStore
	profiles map[string]adminstore.OntologyProfileRecord
	kbs      map[string]adminstore.KnowledgeBaseItem
}

func newOntologyMockStore() *ontologyMockStore {
	return &ontologyMockStore{
		stage19SnapStore: &stage19SnapStore{stage19MockStore: newStage19MockStore(true)},
		profiles:         make(map[string]adminstore.OntologyProfileRecord),
		kbs: map[string]adminstore.KnowledgeBaseItem{
			"kb_industrial": {ID: "kb_industrial", Name: "Industrial KB"},
		},
	}
}

func (m *ontologyMockStore) ListOntologyProfiles(_ context.Context) ([]adminstore.OntologyProfileRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]adminstore.OntologyProfileRecord, 0, len(m.profiles))
	for _, p := range m.profiles {
		out = append(out, p)
	}
	return out, nil
}

func (m *ontologyMockStore) GetOntologyProfile(_ context.Context, profileID string) (adminstore.OntologyProfileRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.profiles[profileID]
	if !ok {
		return adminstore.OntologyProfileRecord{}, adminstore.ErrOntologyProfileNotFound
	}
	return p, nil
}

func (m *ontologyMockStore) CreateOntologyProfile(_ context.Context, in adminstore.CreateOntologyProfileInput) (adminstore.OntologyProfileRecord, error) {
	canonical, sha, err := adminstore.ValidateAtomicOntologySchema(in.SchemaJSON)
	if err != nil {
		return adminstore.OntologyProfileRecord{}, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	pid := strings.TrimSpace(in.ProfileID)
	if pid == "" {
		pid = "onto-test-1"
	}
	if _, exists := m.profiles[pid]; exists {
		return adminstore.OntologyProfileRecord{}, adminstore.ErrOntologyProfileConflict
	}
	now := time.Now().UTC()
	rec := adminstore.OntologyProfileRecord{
		ProfileID:    pid,
		Name:         strings.TrimSpace(in.Name),
		Version:      in.Version,
		Description:  in.Description,
		SchemaJSON:   canonical,
		SchemaSHA256: sha,
		CreatedBy:    in.ActorID,
		UpdatedBy:    in.ActorID,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	m.profiles[pid] = rec
	return rec, nil
}

func (m *ontologyMockStore) UpdateOntologyProfile(_ context.Context, profileID string, in adminstore.UpdateOntologyProfileInput) (adminstore.OntologyProfileRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.profiles[profileID]
	if !ok {
		return adminstore.OntologyProfileRecord{}, adminstore.ErrOntologyProfileNotFound
	}
	if in.SchemaJSON != nil {
		canonical, sha, err := adminstore.ValidateAtomicOntologySchema(*in.SchemaJSON)
		if err != nil {
			return adminstore.OntologyProfileRecord{}, err
		}
		rec.SchemaJSON = canonical
		rec.SchemaSHA256 = sha
	}
	if in.Name != nil {
		rec.Name = strings.TrimSpace(*in.Name)
	}
	if in.Version != nil {
		rec.Version = strings.TrimSpace(*in.Version)
	}
	if in.Description != nil {
		rec.Description = *in.Description
	}
	rec.UpdatedAt = time.Now().UTC()
	m.profiles[profileID] = rec
	return rec, nil
}

func (m *ontologyMockStore) SoftDeleteOntologyProfile(_ context.Context, profileID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.profiles[profileID]; !ok {
		return adminstore.ErrOntologyProfileNotFound
	}
	delete(m.profiles, profileID)
	return nil
}

func (m *ontologyMockStore) BindOntologyProfileToKB(_ context.Context, in adminstore.BindOntologyProfileInput) (adminstore.KnowledgeBaseItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.profiles[in.ProfileID]; !ok {
		return adminstore.KnowledgeBaseItem{}, adminstore.ErrOntologyProfileNotFound
	}
	kb, ok := m.kbs[in.KBID]
	if !ok {
		return adminstore.KnowledgeBaseItem{}, adminstore.ErrKBNotFound
	}
	return kb, nil
}

func TestValidateAtomicOntologySchemaGenericAndAntiFlattening(t *testing.T) {
	t.Parallel()

	validSchema := `{
		"entity_types": ["Device", "Component", "Material", "ProcessStep"],
		"predicate_specs": [
			{"predicate": "CONTAINS", "source_types": ["Device"], "target_types": ["Component"]},
			{"predicate": "USES_MATERIAL", "source_types": ["ProcessStep"], "target_types": ["Material"]}
		]
	}`
	canonical, sha, err := adminstore.ValidateAtomicOntologySchema(validSchema)
	if err != nil || canonical == "" || len(sha) != 64 {
		t.Fatalf("expected valid generic ontology, got canonical=%q sha=%q err=%v", canonical, sha, err)
	}

	compoundSchema := `{
		"entity_types": ["设备与耗材", "Component"],
		"predicate_specs": []
	}`
	if _, _, err := adminstore.ValidateAtomicOntologySchema(compoundSchema); err == nil {
		t.Fatalf("expected compound class name to be rejected")
	}

	untypedSchema := `{
		"entity_types": ["entity", "Device"],
		"predicate_specs": []
	}`
	if _, _, err := adminstore.ValidateAtomicOntologySchema(untypedSchema); err == nil {
		t.Fatalf("expected untyped 'entity' class name to be rejected")
	}

	danglingEndpointSchema := `{
		"entity_types": ["Device", "Component"],
		"predicate_specs": [
			{"predicate": "USES", "source_types": ["Device"], "target_types": ["MissingType"]}
		]
	}`
	if _, _, err := adminstore.ValidateAtomicOntologySchema(danglingEndpointSchema); err == nil {
		t.Fatalf("expected dangling predicate endpoint type to be rejected")
	}
}

func TestAdminOntologiesHTTPCRUDValidateBindAndAuthz(t *testing.T) {
	const jwtSecret = "wp1-ontology-test-secret"
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newOntologyMockStore()
	cfg := config.Config{
		RBACAuthzMode:          "go_db",
		RBACEnforceBusinessAPI: true,
		AuthVersionEnforce:     true,
		AdminSecretKey:         jwtSecret,
	}

	mux := http.NewServeMux()
	h := buildAdminOntologiesHandler(cfg, logger, store, store, store, store)
	mux.HandleFunc("/api/v1/admin/ontologies", h)
	mux.HandleFunc("/api/v1/admin/ontologies/", h)
	adminJWT := makeStage19TestJWT(jwtSecret, 1, "admin", 1)

	// 1. Unauthenticated rejected
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ontologies", nil)
	recUnauth := httptest.NewRecorder()
	mux.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", recUnauth.Code)
	}

	// 2. Validate endpoint rejects compound class
	reqBadVal := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ontologies/validate", strings.NewReader(`{
		"schema":{"entity_types":["Sensor/Actuator"],"predicate_specs":[]}
	}`))
	reqBadVal.Header.Set("Authorization", "Bearer "+adminJWT)
	recBadVal := httptest.NewRecorder()
	mux.ServeHTTP(recBadVal, reqBadVal)
	if recBadVal.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for compound ontology validate, got %d body=%s", recBadVal.Code, recBadVal.Body.String())
	}

	// 3. Create generic industrial ontology profile
	reqCreate := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ontologies", strings.NewReader(`{
		"profile_id":"onto-industrial-v1",
		"name":"Industrial Generic Ontology",
		"version":"1.0.0",
		"schema":{
			"entity_types":["Device","Component","Material"],
			"predicate_specs":[{"predicate":"MADE_OF","source_types":["Component"],"target_types":["Material"]}]
		}
	}`))
	reqCreate.Header.Set("Authorization", "Bearer "+adminJWT)
	recCreate := httptest.NewRecorder()
	mux.ServeHTTP(recCreate, reqCreate)
	if recCreate.Code != http.StatusCreated {
		t.Fatalf("expected 201 create ontology, got %d body=%s", recCreate.Code, recCreate.Body.String())
	}

	// 4. Bind to KB with kb_kind & chunking_profile
	reqBind := httptest.NewRequest(http.MethodPost, "/api/v1/admin/ontologies/onto-industrial-v1/bind", strings.NewReader(`{
		"kb_id":"kb_industrial",
		"kb_kind":"domain",
		"chunking_profile":{"mode":"block_aware","max_chunk_chars":220,"section_strategy":"heading_stack"}
	}`))
	reqBind.Header.Set("Authorization", "Bearer "+adminJWT)
	recBind := httptest.NewRecorder()
	mux.ServeHTTP(recBind, reqBind)
	if recBind.Code != http.StatusOK {
		t.Fatalf("expected 200 bind ontology, got %d body=%s", recBind.Code, recBind.Body.String())
	}

	// 5. Update + List + Delete
	reqPut := httptest.NewRequest(http.MethodPut, "/api/v1/admin/ontologies/onto-industrial-v1", strings.NewReader(`{"version":"1.0.1"}`))
	reqPut.Header.Set("Authorization", "Bearer "+adminJWT)
	recPut := httptest.NewRecorder()
	mux.ServeHTTP(recPut, reqPut)
	if recPut.Code != http.StatusOK || !strings.Contains(recPut.Body.String(), "1.0.1") {
		t.Fatalf("expected 200 update ontology, got %d body=%s", recPut.Code, recPut.Body.String())
	}

	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/admin/ontologies", nil)
	reqList.Header.Set("Authorization", "Bearer "+adminJWT)
	recList := httptest.NewRecorder()
	mux.ServeHTTP(recList, reqList)
	var listResp APIResponse
	if err := json.NewDecoder(recList.Body).Decode(&listResp); err != nil || recList.Code != http.StatusOK {
		t.Fatalf("expected 200 list ontologies, got %d err=%v", recList.Code, err)
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/ontologies/onto-industrial-v1", nil)
	reqDel.Header.Set("Authorization", "Bearer "+adminJWT)
	recDel := httptest.NewRecorder()
	mux.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusOK {
		t.Fatalf("expected 200 delete ontology, got %d body=%s", recDel.Code, recDel.Body.String())
	}
}

func TestValidateMineruBundleImportPayloadGuards(t *testing.T) {
	t.Setenv("MINERU_ALLOWED_ROOTS", "/data/mineru,/mnt/readonly/bundles")

	if err := validateMineruBundleImportPayload(map[string]interface{}{}); err == nil {
		t.Fatalf("expected empty payload to fail")
	}
	if err := validateMineruBundleImportPayload(map[string]interface{}{"bundle_dir": "/data/mineru/../secret"}); err == nil {
		t.Fatalf("expected traversal path to fail")
	}
	if err := validateMineruBundleImportPayload(map[string]interface{}{"bundle_dir": "/etc/passwd"}); err == nil {
		t.Fatalf("expected non-whitelisted root to fail")
	}
	if err := validateMineruBundleImportPayload(map[string]interface{}{"bundle_dir": "/data/mineru/work-001"}); err != nil {
		t.Fatalf("expected whitelisted subpath to pass, got %v", err)
	}
}
