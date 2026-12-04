package httpserver

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"graphinsight/go-backend/internal/adminstore"
)

type infraMockStore struct {
	*fakeModelAuthzAndStore
	cfgMu   sync.Mutex
	configs map[string]map[string]string
}

func newInfraMockStore() *infraMockStore {
	return &infraMockStore{
		fakeModelAuthzAndStore: newFakeModelAuthzAndStore(),
		configs:                map[string]map[string]string{},
	}
}

func (s *infraMockStore) ListConfigs(_ context.Context, q adminstore.ConfigListQuery) (adminstore.ConfigListResult, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	items := make([]adminstore.ConfigItem, 0)
	for cat, kv := range s.configs {
		if q.Category != "" && q.Category != cat {
			continue
		}
		for k, v := range kv {
			items = append(items, adminstore.ConfigItem{Category: cat, Key: k, Value: v})
		}
	}
	return adminstore.ConfigListResult{Items: items, Total: len(items)}, nil
}

func (s *infraMockStore) ListConfigCategory(_ context.Context, cat string) (map[string]adminstore.ConfigItem, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	out := map[string]adminstore.ConfigItem{}
	for k, v := range s.configs[cat] {
		out[k] = adminstore.ConfigItem{Category: cat, Key: k, Value: v}
	}
	return out, nil
}

func (s *infraMockStore) GetConfigItem(_ context.Context, cat, key string) (adminstore.ConfigItem, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if kv, ok := s.configs[cat]; ok {
		if v, exists := kv[key]; exists {
			return adminstore.ConfigItem{Category: cat, Key: key, Value: v}, nil
		}
	}
	return adminstore.ConfigItem{}, adminstore.ErrConfigNotFound
}

func (s *infraMockStore) GetConfigValueMap(_ context.Context, cat string) (map[string]string, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	out := map[string]string{}
	for k, v := range s.configs[cat] {
		out[k] = v
	}
	return out, nil
}

func (s *infraMockStore) CreateConfig(ctx context.Context, req adminstore.ConfigMutationRequest) (adminstore.ConfigItem, error) {
	return s.UpdateConfig(ctx, req)
}

func (s *infraMockStore) UpdateConfig(_ context.Context, req adminstore.ConfigMutationRequest) (adminstore.ConfigItem, error) {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if s.configs[req.Category] == nil {
		s.configs[req.Category] = map[string]string{}
	}
	s.configs[req.Category][req.Key] = req.Value
	return adminstore.ConfigItem{Category: req.Category, Key: req.Key, Value: req.Value}, nil
}

func (s *infraMockStore) DeleteConfig(_ context.Context, req adminstore.ConfigMutationRequest) error {
	s.cfgMu.Lock()
	defer s.cfgMu.Unlock()
	if kv := s.configs[req.Category]; kv != nil {
		delete(kv, req.Key)
	}
	return nil
}

func (s *infraMockStore) BatchUpdateConfigs(ctx context.Context, req adminstore.ConfigBatchUpdateRequest) (int, error) {
	for _, it := range req.Items {
		_, _ = s.UpdateConfig(ctx, adminstore.ConfigMutationRequest{Category: it.Category, Key: it.Key, Value: it.Value})
	}
	return len(req.Items), nil
}

func TestPhase2VectorEngineProbeAndConfig(t *testing.T) {
	milvusSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v2/vectordb/collections/list":
			_, _ = w.Write([]byte(`{"code":0,"data":["graphinsight_chunks_v3"]}`))
		case "/v2/vectordb/collections/describe":
			_, _ = w.Write([]byte(`{
				"code":0,
				"data":{
					"collectionID":101,"load":"LoadStateLoaded","shardsNum":1,"partitionsNum":1,
					"fields":[
						{"name":"chunk_id","type":"VarChar"},
						{"name":"content_revision","type":"Int64"},
						{"name":"vector","type":"FloatVector","params":[{"key":"dim","value":"1024"}]}
					],
					"indexes":[{"fieldName":"vector","metricType":"COSINE"}]
				}
			}`))
		case "/v2/vectordb/collections/get_stats":
			_, _ = w.Write([]byte(`{"code":0,"data":{"rowCount":42}}`))
		case "/v2/vectordb/collections/get_load_state":
			_, _ = w.Write([]byte(`{"code":0,"data":{"loadState":"LoadStateLoaded","loadProgress":100}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer milvusSrv.Close()

	cfg := modelTestConfig("phase2-vector-secret")
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newInfraMockStore()
	tok := issueVersionedTestJWT(t, "admin@example.invalid", store.authUserID, 1, cfg.AdminSecretKey)
	handler := buildAdminVectorEngineHandler(cfg, logger, store, store, store, store)

	// 1. Save vector engine config with encrypted token
	saveBody := `{"enabled":true,"provider":"milvus","uri":"` + milvusSrv.URL + `","db_name":"default","collection":"graphinsight_chunks_v3","token":"milvus-secret-999"}`
	reqSave := httptest.NewRequest(http.MethodPut, vectorEngineBasePath+"/config", strings.NewReader(saveBody))
	reqSave.Header.Set("Authorization", "Bearer "+tok)
	recSave := httptest.NewRecorder()
	handler(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("expected 200 saving vector config, got %d body=%s", recSave.Code, recSave.Body.String())
	}
	if strings.Contains(recSave.Body.String(), "milvus-secret-999") {
		t.Fatalf("vector config response leaked plaintext token")
	}

	// 2. GET overview probes Milvus and returns healthy collection details
	reqGet := httptest.NewRequest(http.MethodGet, vectorEngineBasePath, nil)
	reqGet.Header.Set("Authorization", "Bearer "+tok)
	recGet := httptest.NewRecorder()
	handler(recGet, reqGet)
	if recGet.Code != http.StatusOK {
		t.Fatalf("expected 200 GET vector-engine, got %d body=%s", recGet.Code, recGet.Body.String())
	}
	var getResp struct {
		Data struct {
			Health struct {
				Status                 string                   `json:"status"`
				ActiveCollectionExists bool                     `json:"active_collection_exists"`
				TotalRows              int64                    `json:"total_rows"`
				Collections            []milvusCollectionHealth `json:"collections"`
			} `json:"health"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recGet.Body.Bytes(), &getResp); err != nil {
		t.Fatalf("decode vector overview: %v", err)
	}
	if getResp.Data.Health.Status != "healthy" || !getResp.Data.Health.ActiveCollectionExists || getResp.Data.Health.TotalRows != 42 {
		t.Fatalf("unexpected vector health: %+v", getResp.Data.Health)
	}
	if len(getResp.Data.Health.Collections) != 1 || !getResp.Data.Health.Collections[0].HasContentRevisionInt6 || getResp.Data.Health.Collections[0].VectorDim != 1024 {
		t.Fatalf("unexpected collection health metadata: %+v", getResp.Data.Health.Collections)
	}
}

func TestPhase2StorageEngineLocalAndS3SigV4Probe(t *testing.T) {
	tmpDoc := t.TempDir()
	tmpMedia := t.TempDir()
	if err := os.WriteFile(tmpDoc+"/sample.txt", []byte("hello"), 0o644); err != nil {
		t.Fatalf("write sample doc: %v", err)
	}

	var sawSigV4 bool
	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256") &&
			r.URL.Path == "/my-bucket" &&
			r.URL.Query().Get("list-type") == "2" {
			sawSigV4 = true
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`<ListBucketResult/>`))
			return
		}
		w.WriteHeader(http.StatusForbidden)
	}))
	defer s3Srv.Close()

	cfg := modelTestConfig("phase2-storage-secret")
	cfg.DocumentStoragePath = tmpDoc
	cfg.MediaStoragePath = tmpMedia
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := newInfraMockStore()
	tok := issueVersionedTestJWT(t, "admin@example.invalid", store.authUserID, 1, cfg.AdminSecretKey)
	handler := buildAdminStorageEngineHandler(cfg, logger, store, store, store, store)

	// 1. Local disk probe passes and reports document file count
	reqLocal := httptest.NewRequest(http.MethodPost, storageEngineBasePath+"/probe", strings.NewReader(`{"provider":"local"}`))
	reqLocal.Header.Set("Authorization", "Bearer "+tok)
	recLocal := httptest.NewRecorder()
	handler(recLocal, reqLocal)
	if recLocal.Code != http.StatusOK || !strings.Contains(recLocal.Body.String(), `"writable":true`) || !strings.Contains(recLocal.Body.String(), `"document_files":1`) {
		t.Fatalf("expected local disk probe ok, got %d body=%s", recLocal.Code, recLocal.Body.String())
	}

	// 2. Path traversal in prefix rejected
	reqBadPrefix := httptest.NewRequest(http.MethodPut, storageEngineBasePath+"/config", strings.NewReader(`{"active_provider":"minio","endpoint":"`+s3Srv.URL+`","bucket":"my-bucket","prefix":"../escape"}`))
	reqBadPrefix.Header.Set("Authorization", "Bearer "+tok)
	recBadPrefix := httptest.NewRecorder()
	handler(recBadPrefix, reqBadPrefix)
	if recBadPrefix.Code != http.StatusBadRequest || !strings.Contains(recBadPrefix.Body.String(), "INVALID_STORAGE_PREFIX") {
		t.Fatalf("expected 400 INVALID_STORAGE_PREFIX, got %d body=%s", recBadPrefix.Code, recBadPrefix.Body.String())
	}

	// 3. Save MinIO config (secret encrypted & never leaked) and probe with SigV4
	reqSave := httptest.NewRequest(http.MethodPut, storageEngineBasePath+"/config", strings.NewReader(`{
		"active_provider":"minio","endpoint":"`+s3Srv.URL+`","bucket":"my-bucket","region":"us-east-1",
		"prefix":"tenant-docs","access_key_id":"minioadmin","secret_access_key":"super-secret-minio-key","path_style":true
	}`))
	reqSave.Header.Set("Authorization", "Bearer "+tok)
	recSave := httptest.NewRecorder()
	handler(recSave, reqSave)
	if recSave.Code != http.StatusOK {
		t.Fatalf("expected 200 save storage config, got %d body=%s", recSave.Code, recSave.Body.String())
	}
	if strings.Contains(recSave.Body.String(), "super-secret-minio-key") {
		t.Fatalf("storage config response leaked plaintext secret")
	}

	reqS3Probe := httptest.NewRequest(http.MethodPost, storageEngineBasePath+"/probe", strings.NewReader(`{"provider":"minio"}`))
	reqS3Probe.Header.Set("Authorization", "Bearer "+tok)
	recS3Probe := httptest.NewRecorder()
	handler(recS3Probe, reqS3Probe)
	if recS3Probe.Code != http.StatusOK || !strings.Contains(recS3Probe.Body.String(), `"success":true`) || !sawSigV4 {
		t.Fatalf("expected MinIO SigV4 probe success, got %d sawSigV4=%v body=%s", recS3Probe.Code, sawSigV4, recS3Probe.Body.String())
	}
}
