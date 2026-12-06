package httpserver

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	storageEngineBasePath  = "/api/v1/admin/storage-engine"
	storageEngineBodyLimit = 64 * 1024
	storageMaxWalkFiles    = 5000
)

var allowedStorageProviders = map[string]struct{}{
	"local": {},
	"minio": {},
	"s3":    {},
	"oss":   {},
}

type storageEngineConfigPayload struct {
	ActiveProvider  *string `json:"active_provider,omitempty"`
	Endpoint        *string `json:"endpoint,omitempty"`
	Bucket          *string `json:"bucket,omitempty"`
	Region          *string `json:"region,omitempty"`
	Prefix          *string `json:"prefix,omitempty"`
	AccessKeyID     *string `json:"access_key_id,omitempty"`
	SecretAccessKey *string `json:"secret_access_key,omitempty"`
	ClearSecret     bool    `json:"clear_secret,omitempty"`
	UseSSL          *bool   `json:"use_ssl,omitempty"`
	PathStyle       *bool   `json:"path_style,omitempty"`
}

type storageEngineProbePayload struct {
	Provider        string `json:"provider,omitempty"`
	Endpoint        string `json:"endpoint,omitempty"`
	Bucket          string `json:"bucket,omitempty"`
	Region          string `json:"region,omitempty"`
	Prefix          string `json:"prefix,omitempty"`
	AccessKeyID     string `json:"access_key_id,omitempty"`
	SecretAccessKey string `json:"secret_access_key,omitempty"`
	ClearSecret     bool   `json:"clear_secret,omitempty"`
	UseSSL          *bool  `json:"use_ssl,omitempty"`
	PathStyle       *bool  `json:"path_style,omitempty"`
}

type localStorageDiskStats struct {
	DocumentPath     string `json:"document_path"`
	MediaPath        string `json:"media_path"`
	ParsedPath       string `json:"parsed_path"`
	DocumentDirReady bool   `json:"document_dir_ready"`
	MediaDirReady    bool   `json:"media_dir_ready"`
	ParsedDirReady   bool   `json:"parsed_dir_ready"`
	Writable         bool   `json:"writable"`
	WriteTestError   string `json:"write_test_error,omitempty"`
	TotalBytes       uint64 `json:"total_bytes"`
	FreeBytes        uint64 `json:"free_bytes"`
	UsedBytes        uint64 `json:"used_bytes"`
	DocumentFiles    int    `json:"document_files"`
	DocumentBytes    int64  `json:"document_bytes"`
	WalkTruncated    bool   `json:"walk_truncated"`
}

func normalizeStorageProvider(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return "local", nil
	}
	if _, ok := allowedStorageProviders[p]; !ok {
		return "", fmt.Errorf("不支持的存储引擎类型: %s（仅支持 local/minio/s3/oss）", raw)
	}
	return p, nil
}

func normalizeObjectStoragePrefix(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, `\`) || strings.Contains(trimmed, ":") {
		return "", fmt.Errorf("对象存储前缀不能包含绝对路径或盘符")
	}
	parts := make([]string, 0, 4)
	for _, seg := range strings.Split(strings.ReplaceAll(trimmed, `\`, "/"), "/") {
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("对象存储前缀不允许包含路径穿越片段 ..")
		}
		parts = append(parts, seg)
	}
	return strings.Join(parts, "/"), nil
}

func resolveLocalStoragePaths(cfg config.Config) (string, string, string) {
	docPath := strings.TrimSpace(cfg.DocumentStoragePath)
	if docPath == "" {
		docPath = resolvePath("../backend/documents")
	}
	mediaPath := strings.TrimSpace(cfg.MediaStoragePath)
	if mediaPath == "" {
		mediaPath = resolvePath("../backend/media")
	}
	parsedPath := strings.TrimSpace(os.Getenv("PARSED_DOCUMENT_STORAGE_PATH"))
	if parsedPath == "" {
		parsedPath = filepath.Join(filepath.Dir(docPath), "parsed_documents")
	}
	return docPath, mediaPath, resolvePath(parsedPath)
}

func resolvePath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return trimmed
	}
	if filepath.IsAbs(trimmed) {
		return filepath.Clean(trimmed)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return filepath.Clean(trimmed)
	}
	return abs
}

func inspectLocalStorage(cfg config.Config, doWriteTest bool) localStorageDiskStats {
	docPath, mediaPath, parsedPath := resolveLocalStoragePaths(cfg)
	stats := localStorageDiskStats{
		DocumentPath: docPath,
		MediaPath:    mediaPath,
		ParsedPath:   parsedPath,
	}

	checkDir := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && info.IsDir()
	}
	stats.DocumentDirReady = checkDir(docPath)
	stats.MediaDirReady = checkDir(mediaPath)
	stats.ParsedDirReady = checkDir(parsedPath)

	statTarget := docPath
	if !stats.DocumentDirReady {
		statTarget = filepath.Dir(docPath)
	}
	var fsStat syscall.Statfs_t
	if err := syscall.Statfs(statTarget, &fsStat); err == nil && fsStat.Bsize > 0 {
		bsize := uint64(fsStat.Bsize)
		stats.TotalBytes = fsStat.Blocks * bsize
		stats.FreeBytes = fsStat.Bavail * bsize
		if stats.TotalBytes >= stats.FreeBytes {
			stats.UsedBytes = stats.TotalBytes - stats.FreeBytes
		}
	}

	if stats.DocumentDirReady {
		count := 0
		var totalSize int64
		truncated := false
		_ = filepath.WalkDir(docPath, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d == nil || d.IsDir() {
				return nil
			}
			count++
			if info, iErr := d.Info(); iErr == nil {
				totalSize += info.Size()
			}
			if count >= storageMaxWalkFiles {
				truncated = true
				return fs.SkipAll
			}
			return nil
		})
		stats.DocumentFiles = count
		stats.DocumentBytes = totalSize
		stats.WalkTruncated = truncated

		if doWriteTest {
			tmpFile, err := os.CreateTemp(docPath, ".gi-storage-probe-*.tmp")
			if err != nil {
				stats.Writable = false
				stats.WriteTestError = err.Error()
			} else {
				name := tmpFile.Name()
				_, wErr := tmpFile.WriteString("ok")
				cErr := tmpFile.Close()
				rErr := os.Remove(name)
				if wErr != nil || cErr != nil || rErr != nil {
					stats.Writable = false
					stats.WriteTestError = "临时探测文件读写清理失败"
				} else {
					stats.Writable = true
				}
			}
		} else {
			stats.Writable = true
		}
	} else if doWriteTest {
		stats.WriteTestError = "文档存储目录不存在"
	}

	return stats
}

func resolveStorageEngineSnapshot(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
) (map[string]interface{}, string, error) {
	values := map[string]string{}
	if configStore != nil {
		resolved, err := safeConfigValues(ctx, configStore, "storage")
		if err != nil {
			return nil, "", err
		}
		values = resolved
	}
	activeProvider := firstNonEmptyString(values["active_provider"], os.Getenv("STORAGE_PROVIDER"), "local")
	endpoint := firstNonEmptyString(values["endpoint"], os.Getenv("S3_ENDPOINT"), os.Getenv("MINIO_ENDPOINT"))
	bucket := firstNonEmptyString(values["bucket"], os.Getenv("S3_BUCKET"), os.Getenv("MINIO_BUCKET"), "graphinsight")
	region := firstNonEmptyString(values["region"], os.Getenv("S3_REGION"), "us-east-1")
	prefix := firstNonEmptyString(values["prefix"], os.Getenv("S3_PREFIX"))
	accessKeyID := firstNonEmptyString(values["access_key_id"], os.Getenv("S3_ACCESS_KEY_ID"), os.Getenv("MINIO_ACCESS_KEY"))
	rawSecret := firstNonEmptyString(values["secret_access_key"], os.Getenv("S3_SECRET_ACCESS_KEY"), os.Getenv("MINIO_SECRET_KEY"))
	plainSecret := decryptConfigSecret(cfg.AdminSecretKey, rawSecret)
	useSSL := configBool(values, "use_ssl", strings.HasPrefix(strings.ToLower(endpoint), "https://"))
	pathStyle := configBool(values, "path_style", true)

	docPath, mediaPath, parsedPath := resolveLocalStoragePaths(cfg)

	snapshot := map[string]interface{}{
		"active_provider":      activeProvider,
		"local": map[string]interface{}{
			"document_path": docPath,
			"media_path":    mediaPath,
			"parsed_path":   parsedPath,
		},
		"object_storage": map[string]interface{}{
			"provider":          activeProvider,
			"endpoint":          endpoint,
			"bucket":            bucket,
			"region":            region,
			"prefix":            prefix,
			"access_key_id":     accessKeyID,
			"secret_configured": plainSecret != "",
			"secret_preview":    maskSecretPreview(plainSecret),
			"use_ssl":           useSSL,
			"path_style":        pathStyle,
		},
	}
	return snapshot, plainSecret, nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(data))
	return mac.Sum(nil)
}

func signS3RequestV4(req *http.Request, accessKeyID, secretAccessKey, region string, now time.Time) {
	signS3RequestV4WithPayloadHash(req, accessKeyID, secretAccessKey, region, sha256Hex(nil), now)
}

func signS3RequestV4WithPayloadHash(req *http.Request, accessKeyID, secretAccessKey, region, payloadHash string, now time.Time) {
	if req == nil || strings.TrimSpace(accessKeyID) == "" || strings.TrimSpace(secretAccessKey) == "" {
		return
	}
	if strings.TrimSpace(region) == "" {
		region = "us-east-1"
	}
	cleanPayloadHash := strings.TrimSpace(payloadHash)
	if cleanPayloadHash == "" {
		cleanPayloadHash = sha256Hex(nil)
	}
	amzDate := now.UTC().Format("20060102T150405Z")
	dateStamp := now.UTC().Format("20060102")

	req.Header.Set("Host", req.URL.Host)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", cleanPayloadHash)

	canonicalURI := req.URL.EscapedPath()
	if canonicalURI == "" {
		canonicalURI = "/"
	}
	qVals := req.URL.Query()
	qKeys := make([]string, 0, len(qVals))
	for k := range qVals {
		qKeys = append(qKeys, k)
	}
	sort.Strings(qKeys)
	qParts := make([]string, 0, len(qKeys))
	for _, k := range qKeys {
		vals := qVals[k]
		sort.Strings(vals)
		for _, v := range vals {
			qParts = append(qParts, url.QueryEscape(k)+"="+url.QueryEscape(v))
		}
	}
	canonicalQuery := strings.Join(qParts, "&")

	canonicalHeaders := fmt.Sprintf("host:%s\nx-amz-content-sha256:%s\nx-amz-date:%s\n", req.URL.Host, cleanPayloadHash, amzDate)
	signedHeaders := "host;x-amz-content-sha256;x-amz-date"
	canonicalRequest := strings.Join([]string{
		req.Method,
		canonicalURI,
		canonicalQuery,
		canonicalHeaders,
		signedHeaders,
		cleanPayloadHash,
	}, "\n")

	scope := fmt.Sprintf("%s/%s/s3/aws4_request", dateStamp, region)
	stringToSign := strings.Join([]string{
		"AWS4-HMAC-SHA256",
		amzDate,
		scope,
		sha256Hex([]byte(canonicalRequest)),
	}, "\n")

	kDate := hmacSHA256([]byte("AWS4"+secretAccessKey), dateStamp)
	kRegion := hmacSHA256(kDate, region)
	kService := hmacSHA256(kRegion, "s3")
	kSigning := hmacSHA256(kService, "aws4_request")
	signature := hex.EncodeToString(hmacSHA256(kSigning, stringToSign))

	authHeader := fmt.Sprintf(
		"AWS4-HMAC-SHA256 Credential=%s/%s, SignedHeaders=%s, Signature=%s",
		accessKeyID, scope, signedHeaders, signature,
	)
	req.Header.Set("Authorization", authHeader)
}

func probeObjectStorage(
	ctx context.Context,
	provider string,
	endpoint string,
	bucket string,
	region string,
	prefix string,
	accessKeyID string,
	secretAccessKey string,
	useSSL bool,
	pathStyle bool,
	redactor *adminstore.AuditRedactor,
) map[string]interface{} {
	started := time.Now()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	checks := make([]vectorEngineProbeCheck, 0, 4)

	ep := strings.TrimSpace(endpoint)
	if ep == "" {
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"message":    "请填写对象存储 Endpoint 地址",
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     []vectorEngineProbeCheck{{Name: "endpoint", Success: false, Message: "Endpoint 未配置"}},
		}
	}
	if !strings.Contains(ep, "://") {
		if useSSL {
			ep = "https://" + ep
		} else {
			ep = "http://" + ep
		}
	}
	parsedBase, ssrfCode, ssrfErr := validateModelProbeURL(ctx, ep, true)
	if ssrfErr != nil {
		msg := sanitizeProbeErrorMessage(ssrfErr, redactor, "对象存储地址不被允许")
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"error_code": ssrfCode,
			"message":    msg,
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     []vectorEngineProbeCheck{{Name: "ssrf", Success: false, Message: msg}},
		}
	}
	checks = append(checks, vectorEngineProbeCheck{Name: "endpoint", Success: true, Message: "Endpoint 合法: " + sanitizedTargetURLString(parsedBase)})

	cleanBucket := strings.TrimSpace(bucket)
	if cleanBucket == "" {
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"message":    "请填写 Bucket 名称",
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     append(checks, vectorEngineProbeCheck{Name: "bucket", Success: false, Message: "Bucket 不能为空"}),
		}
	}
	cleanPrefix, pErr := normalizeObjectStoragePrefix(prefix)
	if pErr != nil {
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"message":    pErr.Error(),
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     append(checks, vectorEngineProbeCheck{Name: "prefix", Success: false, Message: pErr.Error()}),
		}
	}

	probeURL := *parsedBase
	if pathStyle || provider == "minio" {
		basePath := strings.TrimRight(probeURL.Path, "/")
		probeURL.Path = basePath + "/" + url.PathEscape(cleanBucket)
	} else {
		probeURL.Host = cleanBucket + "." + probeURL.Host
		if probeURL.Path == "" {
			probeURL.Path = "/"
		}
	}
	q := probeURL.Query()
	q.Set("list-type", "2")
	q.Set("max-keys", "1")
	if cleanPrefix != "" {
		q.Set("prefix", cleanPrefix+"/")
	}
	probeURL.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeURL.String(), nil)
	if err != nil {
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"message":    "构造对象存储探测请求失败",
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     checks,
		}
	}
	hasCreds := strings.TrimSpace(accessKeyID) != "" && strings.TrimSpace(secretAccessKey) != ""
	if hasCreds {
		signS3RequestV4(req, strings.TrimSpace(accessKeyID), strings.TrimSpace(secretAccessKey), region, time.Now().UTC())
		checks = append(checks, vectorEngineProbeCheck{Name: "auth_sigv4", Success: true, Message: "已应用 AWS SigV4 请求签名"})
	} else {
		checks = append(checks, vectorEngineProbeCheck{Name: "auth_sigv4", Success: false, Message: "未提供完整 AccessKey/SecretKey，仅执行匿名 HTTP 探测"})
	}

	client := newSSRFGuardedProbeClient(true)
	client.Timeout = 8 * time.Second
	reqStart := time.Now()
	resp, rErr := client.Do(req)
	reqMS := float64(time.Since(reqStart).Microseconds()) / 1000
	if rErr != nil {
		msg := sanitizeProbeErrorMessage(rErr, redactor, "对象存储服务连接失败")
		checks = append(checks, vectorEngineProbeCheck{Name: "connectivity", Success: false, Message: msg, LatencyMS: reqMS})
		return map[string]interface{}{
			"success":    false,
			"provider":   provider,
			"message":    "对象存储连通性失败: " + msg,
			"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
			"checked_at": checkedAt,
			"checks":     checks,
		}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 8192))
	_ = resp.Body.Close()

	statusCode := resp.StatusCode
	ok := statusCode >= 200 && statusCode < 300
	msg := fmt.Sprintf("Bucket「%s」连通性探测成功 (HTTP %d)", cleanBucket, statusCode)
	if !ok {
		switch statusCode {
		case http.StatusForbidden, http.StatusUnauthorized:
			msg = fmt.Sprintf("对象存储鉴权失败 (HTTP %d)，请核对 AccessKey / SecretKey / Region", statusCode)
		case http.StatusNotFound:
			msg = fmt.Sprintf("目标 Bucket「%s」不存在 (HTTP 404)", cleanBucket)
		default:
			msg = fmt.Sprintf("对象存储返回 HTTP %d", statusCode)
		}
	}
	checks = append(checks, vectorEngineProbeCheck{Name: "bucket_probe", Success: ok, Message: msg, LatencyMS: reqMS})
	return map[string]interface{}{
		"success":     ok,
		"provider":    provider,
		"bucket":      cleanBucket,
		"http_status": statusCode,
		"message":     msg,
		"latency_ms":  float64(time.Since(started).Microseconds()) / 1000,
		"checked_at":  checkedAt,
		"checks":      checks,
	}
}

func buildAdminStorageEngineHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	configStore adminConfigStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		trimmed := strings.TrimRight(r.URL.Path, "/")
		if configStore == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "配置存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}

		switch {
		case trimmed == storageEngineBasePath && r.Method == http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "storage_engine_read_rejected", ""); !ok {
				return
			}
			snapshot, _, err := resolveStorageEngineSnapshot(r.Context(), cfg, configStore)
			if err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "读取存储引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			diskStats := inspectLocalStorage(cfg, false)
			WriteJSON(w, http.StatusOK, "获取存储引擎配置成功", map[string]interface{}{
				"config":     snapshot,
				"disk_stats": diskStats,
			})

		case trimmed == storageEngineBasePath+"/config" && r.Method == http.MethodPut:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "storage_engine_write_rejected", "config")
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "storage-engine") {
				return
			}
			var payload storageEngineConfigPayload
			if err := decodeParserStrictJSON(r, storageEngineBodyLimit, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}

			entries := make([]struct {
				Key         string
				Value       string
				Description string
				IsSensitive bool
			}, 0, 10)
			addEntry := func(key, val, desc string, sens bool) {
				entries = append(entries, struct {
					Key         string
					Value       string
					Description string
					IsSensitive bool
				}{Key: key, Value: val, Description: desc, IsSensitive: sens})
			}

			effProvider := "local"
			if snapshot, _, sErr := resolveStorageEngineSnapshot(r.Context(), cfg, configStore); sErr == nil {
				if p, ok := snapshot["active_provider"].(string); ok && p != "" {
					effProvider = p
				}
			}
			if payload.ActiveProvider != nil {
				normProv, pErr := normalizeStorageProvider(*payload.ActiveProvider)
				if pErr != nil {
					WriteJSON(w, http.StatusBadRequest, pErr.Error(), map[string]string{"error_code": "INVALID_STORAGE_PROVIDER"})
					return
				}
				effProvider = normProv
				addEntry("active_provider", normProv, "当前激活的存储引擎", false)
			}
			if payload.Endpoint != nil {
				ep := strings.TrimSpace(*payload.Endpoint)
				if ep != "" {
					if !strings.Contains(ep, "://") {
						ep = "http://" + ep
					}
					if _, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), ep, true); ssrfErr != nil {
						WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, makeParserRedactor(rawStore), "存储地址不被允许"), map[string]string{"error_code": ssrfCode})
						return
					}
				} else if effProvider != "local" {
					WriteJSON(w, http.StatusBadRequest, "对象存储模式必须填写 Endpoint 地址", map[string]string{"error_code": "INVALID_STORAGE_CONFIG"})
					return
				}
				addEntry("endpoint", strings.TrimSpace(*payload.Endpoint), "对象存储 Endpoint", false)
			}
			if payload.Bucket != nil {
				addEntry("bucket", strings.TrimSpace(*payload.Bucket), "对象存储 Bucket", false)
			}
			if payload.Region != nil {
				addEntry("region", strings.TrimSpace(*payload.Region), "对象存储 Region", false)
			}
			if payload.Prefix != nil {
				cleanPrefix, pErr := normalizeObjectStoragePrefix(*payload.Prefix)
				if pErr != nil {
					WriteJSON(w, http.StatusBadRequest, pErr.Error(), map[string]string{"error_code": "INVALID_STORAGE_PREFIX"})
					return
				}
				addEntry("prefix", cleanPrefix, "对象存储目录前缀", false)
			}
			if payload.AccessKeyID != nil {
				addEntry("access_key_id", strings.TrimSpace(*payload.AccessKeyID), "对象存储 AccessKey ID", false)
			}
			var secretVal string
			if payload.ClearSecret {
				addEntry("secret_access_key", "", "对象存储 SecretAccessKey", true)
			} else if payload.SecretAccessKey != nil && strings.TrimSpace(*payload.SecretAccessKey) != "" {
				secretVal = strings.TrimSpace(*payload.SecretAccessKey)
				addEntry("secret_access_key", encryptConfigSecret(cfg.AdminSecretKey, secretVal), "对象存储 SecretAccessKey", true)
			}
			if payload.UseSSL != nil {
				addEntry("use_ssl", strconv.FormatBool(*payload.UseSSL), "是否启用 HTTPS", false)
			}
			if payload.PathStyle != nil {
				addEntry("path_style", strconv.FormatBool(*payload.PathStyle), "是否使用 Path-Style URL", false)
			}

			if err := upsertAdminConfigMap(r.Context(), r, configStore, actor, "storage", entries); err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "保存存储引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			snapshot, _, _ := resolveStorageEngineSnapshot(r.Context(), cfg, configStore)
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "storage_engine_updated", "storage_engine", effProvider, "success", nil, map[string]interface{}{"updated_keys": len(entries)}, secretVal)
			WriteJSON(w, http.StatusOK, "存储引擎配置已保存", map[string]interface{}{"config": snapshot})

		case trimmed == storageEngineBasePath+"/probe" && r.Method == http.MethodPost:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "storage_engine_probe_rejected", "probe")
			if !ok {
				return
			}
			var payload storageEngineProbePayload
			if r.Body != nil {
				if err := decodeParserStrictJSON(r, storageEngineBodyLimit, &payload); err != nil && err.Error() != "request body is empty" {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
			}
			snapshot, savedSecret, err := resolveStorageEngineSnapshot(r.Context(), cfg, configStore)
			if err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "读取存储引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			objMap, _ := snapshot["object_storage"].(map[string]interface{})
			provRaw := firstNonEmptyString(payload.Provider, snapshot["active_provider"].(string), "local")
			provider, pErr := normalizeStorageProvider(provRaw)
			if pErr != nil {
				WriteJSON(w, http.StatusBadRequest, pErr.Error(), map[string]string{"error_code": "INVALID_STORAGE_PROVIDER"})
				return
			}

			if provider == "local" {
				started := time.Now()
				disk := inspectLocalStorage(cfg, true)
				checks := []vectorEngineProbeCheck{
					{Name: "document_dir", Success: disk.DocumentDirReady, Message: "文档目录: " + disk.DocumentPath},
					{Name: "write_test", Success: disk.Writable, Message: func() string {
						if disk.Writable {
							return "本地磁盘读写探测成功"
						}
						return "本地磁盘写入失败: " + disk.WriteTestError
					}()},
				}
				msg := "本地磁盘存储健康且可写"
				if !disk.Writable {
					msg = "本地磁盘存储异常: " + disk.WriteTestError
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "storage_engine_probed", "storage_engine", "local", "success", nil, map[string]interface{}{"writable": disk.Writable})
				WriteJSON(w, http.StatusOK, "存储引擎探测完成", map[string]interface{}{
					"success":    disk.Writable,
					"provider":   "local",
					"message":    msg,
					"latency_ms": float64(time.Since(started).Microseconds()) / 1000,
					"checked_at": time.Now().UTC().Format(time.RFC3339),
					"checks":     checks,
					"disk_stats": disk,
				})
				return
			}

			endpoint := firstNonEmptyString(payload.Endpoint, fmt.Sprintf("%v", objMap["endpoint"]))
			bucket := firstNonEmptyString(payload.Bucket, fmt.Sprintf("%v", objMap["bucket"]))
			region := firstNonEmptyString(payload.Region, fmt.Sprintf("%v", objMap["region"]), "us-east-1")
			prefix := payload.Prefix
			if strings.TrimSpace(prefix) == "" && objMap["prefix"] != nil {
				prefix = fmt.Sprintf("%v", objMap["prefix"])
			}
			accessKeyID := firstNonEmptyString(payload.AccessKeyID, fmt.Sprintf("%v", objMap["access_key_id"]))
			secret := savedSecret
			if payload.ClearSecret {
				secret = ""
			} else if strings.TrimSpace(payload.SecretAccessKey) != "" {
				secret = strings.TrimSpace(payload.SecretAccessKey)
			}
			useSSL, _ := objMap["use_ssl"].(bool)
			if payload.UseSSL != nil {
				useSSL = *payload.UseSSL
			}
			pathStyle, _ := objMap["path_style"].(bool)
			if payload.PathStyle != nil {
				pathStyle = *payload.PathStyle
			}
			redactor := makeParserRedactor(rawStore, secret)
			res := probeObjectStorage(r.Context(), provider, endpoint, bucket, region, prefix, accessKeyID, secret, useSSL, pathStyle, redactor)
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "storage_engine_probed", "storage_engine", provider, "success", nil, map[string]interface{}{"success": res["success"]}, secret)
			WriteJSON(w, http.StatusOK, "存储引擎探测完成", res)

		default:
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
		}
	})
}
