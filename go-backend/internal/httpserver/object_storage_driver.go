package httpserver

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type objectStorageRuntimeConfig struct {
	ActiveProvider  string
	Enabled         bool
	Endpoint        string
	Bucket          string
	Region          string
	Prefix          string
	AccessKeyID     string
	SecretAccessKey string
	UseSSL          bool
	PathStyle       bool
}

func resolveObjectStorageRuntime(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
) (objectStorageRuntimeConfig, error) {
	snapshot, plainSecret, err := resolveStorageEngineSnapshot(ctx, cfg, configStore)
	if err != nil {
		return objectStorageRuntimeConfig{}, err
	}
	activeProvider, _ := snapshot["active_provider"].(string)
	activeProvider = strings.ToLower(strings.TrimSpace(activeProvider))
	if activeProvider == "" {
		activeProvider = "local"
	}

	objMap, _ := snapshot["object_storage"].(map[string]interface{})
	strVal := func(key string) string {
		if objMap == nil {
			return ""
		}
		v, _ := objMap[key].(string)
		return strings.TrimSpace(v)
	}
	boolVal := func(key string, fallback bool) bool {
		if objMap == nil {
			return fallback
		}
		if v, ok := objMap[key].(bool); ok {
			return v
		}
		return fallback
	}

	endpoint := strVal("endpoint")
	bucket := strVal("bucket")
	region := strVal("region")
	if region == "" {
		region = "us-east-1"
	}
	prefix := strVal("prefix")
	accessKeyID := strVal("access_key_id")
	useSSL := boolVal("use_ssl", strings.HasPrefix(strings.ToLower(endpoint), "https://"))
	pathStyle := boolVal("path_style", true)

	enabled := (activeProvider == "minio" || activeProvider == "s3" || activeProvider == "oss") &&
		endpoint != "" &&
		bucket != ""

	return objectStorageRuntimeConfig{
		ActiveProvider:  activeProvider,
		Enabled:         enabled,
		Endpoint:        endpoint,
		Bucket:          bucket,
		Region:          region,
		Prefix:          prefix,
		AccessKeyID:     accessKeyID,
		SecretAccessKey: plainSecret,
		UseSSL:          useSSL,
		PathStyle:       pathStyle,
	}, nil
}

func buildDocumentObjectKey(prefix, kbStoragePrefix, relativePath string) (string, error) {
	parts := make([]string, 0, 8)
	appendClean := func(raw string, required bool) error {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			if required {
				return fmt.Errorf("对象存储键缺少必要路径片段")
			}
			return nil
		}
		norm, err := normalizeObjectStoragePrefix(trimmed)
		if err != nil {
			return err
		}
		if norm == "" {
			if required {
				return fmt.Errorf("对象存储键不能为空")
			}
			return nil
		}
		parts = append(parts, norm)
		return nil
	}

	if err := appendClean(prefix, false); err != nil {
		return "", err
	}
	if err := appendClean(kbStoragePrefix, false); err != nil {
		return "", err
	}
	if err := appendClean(relativePath, true); err != nil {
		return "", err
	}
	return strings.Join(parts, "/"), nil
}

func buildObjectStorageURL(ctx context.Context, rtCfg objectStorageRuntimeConfig, objKey string) (*url.URL, error) {
	ep := strings.TrimSpace(rtCfg.Endpoint)
	if ep == "" {
		return nil, fmt.Errorf("对象存储 Endpoint 未配置")
	}
	if !strings.Contains(ep, "://") {
		if rtCfg.UseSSL {
			ep = "https://" + ep
		} else {
			ep = "http://" + ep
		}
	}
	parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(ctx, ep, true)
	if ssrfErr != nil {
		return nil, fmt.Errorf("对象存储 Endpoint 不合法 (%s): %w", ssrfCode, ssrfErr)
	}
	cleanBucket := strings.TrimSpace(rtCfg.Bucket)
	if cleanBucket == "" {
		return nil, fmt.Errorf("对象存储 Bucket 未配置")
	}
	cleanKey, keyErr := normalizeObjectStoragePrefix(objKey)
	if keyErr != nil || cleanKey == "" {
		return nil, fmt.Errorf("对象存储 ObjectKey 非法")
	}

	target := *parsedBase
	basePath := strings.TrimRight(target.Path, "/")
	if rtCfg.PathStyle || rtCfg.ActiveProvider == "minio" {
		target.Path = basePath + "/" + cleanBucket + "/" + cleanKey
	} else {
		target.Host = cleanBucket + "." + target.Host
		if basePath == "" {
			target.Path = "/" + cleanKey
		} else {
			target.Path = basePath + "/" + cleanKey
		}
	}
	target.RawPath = ""
	target.RawQuery = ""
	return &target, nil
}

func objectStorageClient() *http.Client {
	client := newSSRFGuardedProbeClient(true)
	client.Timeout = 60 * time.Second
	return client
}

func objectStoragePut(
	ctx context.Context,
	rtCfg objectStorageRuntimeConfig,
	objKey string,
	contentType string,
	payload []byte,
) error {
	targetURL, err := buildObjectStorageURL(ctx, rtCfg, objKey)
	if err != nil {
		return err
	}
	payloadHash := sha256Hex(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, targetURL.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.ContentLength = int64(len(payload))
	if strings.TrimSpace(contentType) != "" {
		req.Header.Set("Content-Type", contentType)
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if rtCfg.AccessKeyID != "" && rtCfg.SecretAccessKey != "" {
		signS3RequestV4WithPayloadHash(req, rtCfg.AccessKeyID, rtCfg.SecretAccessKey, rtCfg.Region, payloadHash, time.Now().UTC())
	}

	resp, err := objectStorageClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("对象存储上传失败 (HTTP %d)", resp.StatusCode)
	}
	return nil
}

func objectStorageGet(
	ctx context.Context,
	rtCfg objectStorageRuntimeConfig,
	objKey string,
	maxBytes int64,
) ([]byte, error) {
	targetURL, err := buildObjectStorageURL(ctx, rtCfg, objKey)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL.String(), nil)
	if err != nil {
		return nil, err
	}
	if rtCfg.AccessKeyID != "" && rtCfg.SecretAccessKey != "" {
		signS3RequestV4WithPayloadHash(req, rtCfg.AccessKeyID, rtCfg.SecretAccessKey, rtCfg.Region, sha256Hex(nil), time.Now().UTC())
	}

	resp, err := objectStorageClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("对象存储读取失败 (HTTP %d)", resp.StatusCode)
	}
	if maxBytes > 0 {
		limited := io.LimitReader(resp.Body, maxBytes+1)
		data, readErr := io.ReadAll(limited)
		if readErr != nil {
			return nil, readErr
		}
		if int64(len(data)) > maxBytes {
			return nil, fmt.Errorf("对象存储文件内容超过上限")
		}
		return data, nil
	}
	return io.ReadAll(resp.Body)
}

func objectStorageDelete(
	ctx context.Context,
	rtCfg objectStorageRuntimeConfig,
	objKey string,
) error {
	targetURL, err := buildObjectStorageURL(ctx, rtCfg, objKey)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, targetURL.String(), nil)
	if err != nil {
		return err
	}
	if rtCfg.AccessKeyID != "" && rtCfg.SecretAccessKey != "" {
		signS3RequestV4WithPayloadHash(req, rtCfg.AccessKeyID, rtCfg.SecretAccessKey, rtCfg.Region, sha256Hex(nil), time.Now().UTC())
	}

	resp, err := objectStorageClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusAccepted ||
		resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("对象存储删除失败 (HTTP %d)", resp.StatusCode)
}

func uploadDocumentFileToObjectStorageIfConfigured(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
	kb adminstore.KnowledgeBaseItem,
	relativePath string,
	localFilePath string,
	contentType string,
) (func(), error) {
	rtCfg, err := resolveObjectStorageRuntime(ctx, cfg, configStore)
	if err != nil {
		return nil, err
	}
	if !rtCfg.Enabled {
		return nil, nil
	}
	objKey, err := buildDocumentObjectKey(rtCfg.Prefix, kb.StoragePrefix, relativePath)
	if err != nil {
		return nil, err
	}
	payload, err := os.ReadFile(localFilePath)
	if err != nil {
		return nil, err
	}
	if err := objectStoragePut(ctx, rtCfg, objKey, contentType, payload); err != nil {
		return nil, err
	}
	cleanup := func() {
		_ = objectStorageDelete(context.Background(), rtCfg, objKey)
	}
	return cleanup, nil
}

func readDocumentBytesFromObjectStorageIfConfigured(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
	kb adminstore.KnowledgeBaseItem,
	row adminstore.DocumentRegistryItem,
) ([]byte, string, error) {
	if row.Size < 0 || row.Size > maxDocumentReadBytes {
		return nil, "", errDocumentIntegrityError
	}
	rtCfg, err := resolveObjectStorageRuntime(ctx, cfg, configStore)
	if err != nil {
		return nil, "", err
	}
	if !rtCfg.Enabled {
		return nil, "", os.ErrNotExist
	}
	objKey, err := buildDocumentObjectKey(rtCfg.Prefix, kb.StoragePrefix, row.RelativePath)
	if err != nil {
		return nil, "", errDocumentIntegrityError
	}
	payload, err := objectStorageGet(ctx, rtCfg, objKey, maxDocumentReadBytes)
	if err != nil {
		return nil, "", err
	}
	if int64(len(payload)) != row.Size {
		return nil, "", errDocumentIntegrityError
	}
	actualSHA := sha256Hex(payload)
	if expected := strings.TrimSpace(row.SHA256); expected != "" && !strings.EqualFold(actualSHA, expected) {
		return nil, "", errDocumentIntegrityError
	}
	return payload, actualSHA, nil
}

func deleteDocumentObjectBestEffort(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
	kb adminstore.KnowledgeBaseItem,
	relativePath string,
	logger *slog.Logger,
) {
	if strings.TrimSpace(relativePath) == "" {
		return
	}
	rtCfg, err := resolveObjectStorageRuntime(ctx, cfg, configStore)
	if err != nil || !rtCfg.Enabled {
		return
	}
	objKey, err := buildDocumentObjectKey(rtCfg.Prefix, kb.StoragePrefix, relativePath)
	if err != nil {
		if logger != nil {
			logger.Warn("build object storage key failed during delete", "relative_path", relativePath, "error", err.Error())
		}
		return
	}
	if delErr := objectStorageDelete(ctx, rtCfg, objKey); delErr != nil && logger != nil {
		logger.Warn("object storage delete failed", "object_key", objKey, "error", delErr.Error())
	}
}
