package httpserver

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildDocumentObjectKey(t *testing.T) {
	t.Parallel()

	key, err := buildDocumentObjectKey("/tenant-data/", "t-1/p-1/kb-a", "sub/doc.pdf")
	if err == nil {
		t.Fatalf("expected leading slash prefix to be rejected, got %q", key)
	}

	key, err = buildDocumentObjectKey("tenant-data", "t-1/p-1/kb-a", "sub/doc.pdf")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if key != "tenant-data/t-1/p-1/kb-a/sub/doc.pdf" {
		t.Fatalf("unexpected key: %q", key)
	}

	if _, err := buildDocumentObjectKey("tenant-data", "t-1/kb-a", "../escape.txt"); err == nil {
		t.Fatalf("expected path traversal segment '..' to be rejected")
	}
}

func TestSignS3RequestV4WithPayloadHash(t *testing.T) {
	t.Parallel()

	req, err := http.NewRequest(http.MethodPut, "http://127.0.0.1:9000/gi-bucket/tenant/kb/doc.txt", strings.NewReader("abc"))
	if err != nil {
		t.Fatalf("new request failed: %v", err)
	}
	payloadHash := sha256Hex([]byte("abc"))
	fixedTime := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	signS3RequestV4WithPayloadHash(req, "ak-1", "sk-secret", "us-east-1", payloadHash, fixedTime)

	if got := req.Header.Get("X-Amz-Content-Sha256"); got != payloadHash {
		t.Fatalf("unexpected payload sha256 header: %q", got)
	}
	if got := req.Header.Get("X-Amz-Date"); got != "20261206T120000Z" {
		t.Fatalf("unexpected x-amz-date: %q", got)
	}
	auth := req.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=ak-1/20261206/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
		t.Fatalf("unexpected authorization header: %q", auth)
	}
}

func TestObjectStorageSSRFBlocksIMDS(t *testing.T) {
	t.Parallel()

	rtCfg := objectStorageRuntimeConfig{
		ActiveProvider: "s3",
		Enabled:        true,
		Endpoint:       "http://169.254.169.254",
		Bucket:         "gi-bucket",
		Region:         "us-east-1",
	}
	if _, err := buildObjectStorageURL(context.Background(), rtCfg, "t-1/doc.txt"); err == nil {
		t.Fatalf("expected IMDS 169.254.169.254 URL to be rejected")
	}
}

func TestObjectStorageUploadReadFallbackAndDelete(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	objects := make(map[string][]byte)
	authSeen := make([]string, 0, 4)

	s3Srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		authSeen = append(authSeen, r.Header.Get("Authorization"))
		key := strings.TrimPrefix(r.URL.Path, "/")
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("X-Amz-Content-Sha256") != sha256Hex(body) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			data, ok := objects[key]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(data)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	defer s3Srv.Close()

	docDir := t.TempDir()
	mux, cfg, store, _ := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	kbA := store.kbRows["kb-a"]

	store.fakeAdminConfigStore.values = map[string]map[string]string{
		"storage": {
			"active_provider":   "minio",
			"endpoint":          s3Srv.URL,
			"bucket":            "gi-bucket",
			"region":            "us-east-1",
			"prefix":            "tenant-data",
			"access_key_id":     "minioadmin",
			"secret_access_key": encryptConfigSecret(cfg.AdminSecretKey, "miniosecret"),
			"use_ssl":           "false",
			"path_style":        "true",
		},
	}

	content := []byte("remote object storage verified content")
	upReq := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "remote-doc.txt", content, "idem-obj-1")
	upReq.Header.Set("Authorization", "Bearer "+aliceTok)
	upRec := httptest.NewRecorder()
	mux.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusOK {
		t.Fatalf("upload failed: code=%d body=%s", upRec.Code, upRec.Body.String())
	}

	var upPayload struct {
		Data struct {
			Uploaded []struct {
				DocID        string `json:"doc_id"`
				RelativePath string `json:"relative_path"`
			} `json:"uploaded"`
		} `json:"data"`
	}
	if err := json.Unmarshal(upRec.Body.Bytes(), &upPayload); err != nil || len(upPayload.Data.Uploaded) != 1 {
		t.Fatalf("unexpected upload response: err=%v body=%s", err, upRec.Body.String())
	}
	docID := upPayload.Data.Uploaded[0].DocID
	relPath := upPayload.Data.Uploaded[0].RelativePath
	expectedS3Path := "gi-bucket/tenant-data/" + kbA.StoragePrefix + "/" + relPath

	mu.Lock()
	storedBytes, existsInS3 := objects[expectedS3Path]
	mu.Unlock()
	if !existsInS3 || string(storedBytes) != string(content) {
		t.Fatalf("expected object uploaded at %s, got exists=%v len=%d", expectedS3Path, existsInS3, len(storedBytes))
	}

	// Simulate stateless worker / evicted local disk by removing local file and reading /content via S3 fallback.
	localFile := filepath.Join(docDir, filepath.FromSlash(kbA.StoragePrefix), relPath)
	if err := os.Remove(localFile); err != nil {
		t.Fatalf("remove local file failed: %v", err)
	}
	readReq := httptest.NewRequest(http.MethodGet, "/api/documents/"+docID+"/content?kb_id=kb-a", nil)
	readReq.Header.Set("Authorization", "Bearer "+aliceTok)
	readRec := httptest.NewRecorder()
	mux.ServeHTTP(readRec, readReq)
	if readRec.Code != http.StatusOK || readRec.Body.String() != string(content) {
		t.Fatalf("expected S3 read fallback 200 with matching payload, got code=%d body=%s", readRec.Code, readRec.Body.String())
	}
	sum := sha256.Sum256(content)
	if got := readRec.Header().Get("X-Document-SHA256"); got != hex.EncodeToString(sum[:]) {
		t.Fatalf("unexpected X-Document-SHA256 header: %q", got)
	}

	// Hard delete should remove remote S3 object too.
	delReq := httptest.NewRequest(http.MethodDelete, "/api/documents/"+docID+"?kb_id=kb-a&soft_delete=false", nil)
	delReq.Header.Set("Authorization", "Bearer "+aliceTok)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("hard delete failed: code=%d body=%s", delRec.Code, delRec.Body.String())
	}

	mu.Lock()
	_, stillExists := objects[expectedS3Path]
	signedCount := len(authSeen)
	mu.Unlock()
	if stillExists {
		t.Fatalf("expected remote object %s deleted after hard delete", expectedS3Path)
	}
	if signedCount < 3 {
		t.Fatalf("expected at least 3 signed S3 calls (PUT/GET/DELETE), got %d", signedCount)
	}
	for _, a := range authSeen {
		if !strings.HasPrefix(a, "AWS4-HMAC-SHA256 ") {
			t.Fatalf("expected SigV4 Authorization header, got %q", a)
		}
	}
}

func TestObjectStorageUploadFailClosedOnRemoteError(t *testing.T) {
	t.Parallel()

	s3Down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer s3Down.Close()

	docDir := t.TempDir()
	mux, cfg, store, _ := testLifecycleMux(t, docDir, true)
	aliceTok := issueVersionedTestJWT(t, "alice@example.com", 7, 1, cfg.AdminSecretKey)
	store.fakeAdminConfigStore.values = map[string]map[string]string{
		"storage": {
			"active_provider":   "s3",
			"endpoint":          s3Down.URL,
			"bucket":            "gi-bucket",
			"region":            "us-east-1",
			"access_key_id":     "ak",
			"secret_access_key": "sk",
			"path_style":        "true",
		},
	}

	// Legacy upload path (non-idempotent, without Idempotency-Key): remote PUT error returns skipped item, 0 DB rows.
	upReq := makeMultipartUploadReq(t, "/api/documents/upload?kb_id=kb-a", "fail.txt", []byte("fail-bytes"), "")
	upReq.Header.Set("Authorization", "Bearer "+aliceTok)
	upRec := httptest.NewRecorder()
	mux.ServeHTTP(upRec, upReq)
	if upRec.Code != http.StatusServiceUnavailable && upRec.Code != http.StatusOK {
		t.Fatalf("unexpected status code=%d body=%s", upRec.Code, upRec.Body.String())
	}
	if len(store.fakeLifecycleDocStore.docs) != 0 {
		t.Fatalf("expected 0 DB documents registered on remote S3 PUT error, got %d", len(store.fakeLifecycleDocStore.docs))
	}
}
