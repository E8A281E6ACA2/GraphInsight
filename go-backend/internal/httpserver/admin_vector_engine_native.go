package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	vectorEngineBasePath   = "/api/v1/admin/vector-engine"
	vectorEngineBodyLimit  = 64 * 1024
	milvusRestBodyLimit    = 1 << 20
	milvusMaxCollectionsUI = 20
)

type vectorEngineConfigPayload struct {
	Enabled          *bool   `json:"enabled,omitempty"`
	Provider         *string `json:"provider,omitempty"`
	URI              *string `json:"uri,omitempty"`
	DBName           *string `json:"db_name,omitempty"`
	Collection       *string `json:"collection,omitempty"`
	ShadowCollection *string `json:"shadow_collection,omitempty"`
	DualWrite        *bool   `json:"dual_write,omitempty"`
	Token            *string `json:"token,omitempty"`
	ClearToken       bool    `json:"clear_token,omitempty"`
}

type vectorEngineProbePayload struct {
	URI        string `json:"uri,omitempty"`
	DBName     string `json:"db_name,omitempty"`
	Collection string `json:"collection,omitempty"`
	Token      string `json:"token,omitempty"`
	ClearToken bool   `json:"clear_token,omitempty"`
}

type milvusCollectionHealth struct {
	Name                   string   `json:"name"`
	CollectionID           int64    `json:"collection_id,omitempty"`
	IsActive               bool     `json:"is_active"`
	IsShadow               bool     `json:"is_shadow"`
	LoadState              string   `json:"load_state"`
	LoadProgress           int64    `json:"load_progress"`
	RowCount               int64    `json:"row_count"`
	VectorDim              int      `json:"vector_dim,omitempty"`
	MetricType             string   `json:"metric_type,omitempty"`
	FieldCount             int      `json:"field_count"`
	HasContentRevisionInt6 bool     `json:"has_content_revision_int64"`
	ShardsNum              int      `json:"shards_num,omitempty"`
	PartitionsNum          int      `json:"partitions_num,omitempty"`
	Fields                 []string `json:"fields,omitempty"`
}

type vectorEngineProbeCheck struct {
	Name      string  `json:"name"`
	Success   bool    `json:"success"`
	Message   string  `json:"message"`
	LatencyMS float64 `json:"latency_ms,omitempty"`
}

func encryptConfigSecret(adminSecretKey string, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.TrimSpace(adminSecretKey) == "" {
		return trimmed
	}
	enc, err := adminstore.EncryptModelAPIKey(adminSecretKey, trimmed)
	if err != nil {
		return trimmed
	}
	return "enc:" + enc
}

func decryptConfigSecret(adminSecretKey string, stored string) string {
	trimmed := strings.TrimSpace(stored)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, "enc:") {
		if strings.TrimSpace(adminSecretKey) == "" {
			return ""
		}
		plain, err := adminstore.DecryptModelAPIKey(adminSecretKey, strings.TrimPrefix(trimmed, "enc:"))
		if err != nil {
			return ""
		}
		return plain
	}
	return trimmed
}

func upsertAdminConfigMap(
	ctx context.Context,
	r *http.Request,
	configStore adminConfigStore,
	actor modelAuthContext,
	category string,
	entries []struct {
		Key         string
		Value       string
		Description string
		IsSensitive bool
	},
) error {
	auditCtx := buildConfigAuditContext(r)
	if auditCtx.Subject == nil && actor.AuditMeta.Subject != nil {
		auditCtx.Subject = actor.AuditMeta.Subject
	}
	if auditCtx.AuthVersion == nil && actor.AuditMeta.AuthVersion != nil {
		auditCtx.AuthVersion = actor.AuditMeta.AuthVersion
	}
	traceID := actor.AuditMeta.TraceID
	opID := actor.UserID
	ipAddr := actor.AuditMeta.IPAddress
	ua := actor.AuditMeta.UserAgent

	audited, isAudited := configStore.(adminConfigAuditedStore)
	for _, entry := range entries {
		desc := entry.Description
		sens := entry.IsSensitive
		req := adminstore.ConfigMutationRequest{
			Category:    category,
			Key:         entry.Key,
			Value:       entry.Value,
			Description: &desc,
			IsSensitive: &sens,
			OperatorID:  &opID,
			TraceID:     traceID,
			IPAddress:   ipAddr,
			UserAgent:   ua,
		}
		if isAudited {
			if _, err := audited.UpdateConfigWithAudit(ctx, req, auditCtx); err != nil {
				return err
			}
		} else {
			if _, err := configStore.UpdateConfig(ctx, req); err != nil {
				return err
			}
		}
	}
	return nil
}

func resolveVectorEngineSnapshot(
	ctx context.Context,
	cfg config.Config,
	configStore adminConfigStore,
) (map[string]interface{}, string, error) {
	values := map[string]string{}
	if configStore != nil {
		resolved, err := safeConfigValues(ctx, configStore, "vector_store")
		if err != nil {
			return nil, "", err
		}
		values = resolved
	}
	rawToken := firstNonEmptyString(values["token"], os.Getenv("MILVUS_TOKEN"))
	plainToken := decryptConfigSecret(cfg.AdminSecretKey, rawToken)

	enabled := configBool(values, "enabled", envBool("VECTOR_STORE_ENABLED", false))
	provider := firstNonEmptyString(values["provider"], os.Getenv("VECTOR_STORE_PROVIDER"), "milvus")
	uri := firstNonEmptyString(values["uri"], os.Getenv("MILVUS_URI"), "http://127.0.0.1:19530")
	dbName := firstNonEmptyString(values["db_name"], os.Getenv("MILVUS_DB_NAME"), "default")
	collection := firstNonEmptyString(values["collection"], os.Getenv("MILVUS_COLLECTION"), "graphinsight_chunks_v3")
	shadowCollection := firstNonEmptyString(values["shadow_collection"], os.Getenv("MILVUS_SHADOW_COLLECTION"))
	dualWrite := configBool(values, "dual_write", envBool("VECTOR_STORE_DUAL_WRITE", false))

	snapshot := map[string]interface{}{
		"enabled":           enabled,
		"provider":          provider,
		"uri":               uri,
		"db_name":           dbName,
		"collection":        collection,
		"shadow_collection": shadowCollection,
		"dual_write":        dualWrite,
		"token_configured":  plainToken != "",
		"token_preview":     maskSecretPreview(plainToken),
	}
	return snapshot, plainToken, nil
}

func normalizeMilvusHTTPBase(rawURI string) (*url.URL, string, error) {
	trimmed := strings.TrimSpace(rawURI)
	if trimmed == "" {
		return nil, "", fmt.Errorf("Milvus URI 不能为空")
	}
	if !strings.Contains(trimmed, "://") {
		trimmed = "http://" + trimmed
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || strings.TrimSpace(parsed.Hostname()) == "" {
		return nil, "", fmt.Errorf("Milvus URI 格式无效")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		parsed.Scheme = "http"
	}
	if parsed.Port() == "" {
		parsed.Host = net.JoinHostPort(parsed.Hostname(), "19530")
	}
	tcpTarget := milvusProbeTarget(parsed.String())
	return parsed, tcpTarget, nil
}

func callMilvusV2JSON(
	ctx context.Context,
	client *http.Client,
	httpBase string,
	endpoint string,
	token string,
	reqBody map[string]interface{},
	dst interface{},
) error {
	rawReq, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(httpBase, "/")+endpoint, bytes.NewReader(rawReq))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if strings.TrimSpace(token) != "" {
		req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(token))
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, milvusRestBodyLimit))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Milvus HTTP %d", resp.StatusCode)
	}
	if err := json.Unmarshal(body, dst); err != nil {
		return fmt.Errorf("Milvus 响应解析失败: %w", err)
	}
	return nil
}

func parseJSONIntField(raw interface{}) int {
	switch v := raw.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	default:
		return 0
	}
}

func probeMilvusVectorEngine(
	ctx context.Context,
	rawURI string,
	dbName string,
	activeCollection string,
	shadowCollection string,
	token string,
	redactor *adminstore.AuditRedactor,
) map[string]interface{} {
	started := time.Now()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	checks := make([]vectorEngineProbeCheck, 0, 4)

	parsedBase, tcpTarget, parseErr := normalizeMilvusHTTPBase(rawURI)
	if parseErr != nil || tcpTarget == "" {
		msg := "Milvus URI 格式无效"
		if parseErr != nil {
			msg = parseErr.Error()
		}
		checks = append(checks, vectorEngineProbeCheck{Name: "uri", Success: false, Message: msg})
		return map[string]interface{}{
			"status":                   "unreachable",
			"reachable":                false,
			"latency_ms":               float64(time.Since(started).Microseconds()) / 1000,
			"checked_at":               checkedAt,
			"message":                  msg,
			"active_collection":        activeCollection,
			"active_collection_exists": false,
			"total_collections":        0,
			"total_rows":               int64(0),
			"checks":                   checks,
			"collections":              []milvusCollectionHealth{},
		}
	}

	if _, ssrfCode, ssrfErr := validateModelProbeURL(ctx, parsedBase.String(), true); ssrfErr != nil {
		msg := sanitizeProbeErrorMessage(ssrfErr, redactor, "Milvus 地址被安全策略拦截")
		checks = append(checks, vectorEngineProbeCheck{Name: "ssrf", Success: false, Message: msg})
		return map[string]interface{}{
			"status":                   "unreachable",
			"reachable":                false,
			"error_code":               ssrfCode,
			"latency_ms":               float64(time.Since(started).Microseconds()) / 1000,
			"checked_at":               checkedAt,
			"message":                  msg,
			"active_collection":        activeCollection,
			"active_collection_exists": false,
			"total_collections":        0,
			"total_rows":               int64(0),
			"checks":                   checks,
			"collections":              []milvusCollectionHealth{},
		}
	}
	checks = append(checks, vectorEngineProbeCheck{Name: "uri", Success: true, Message: "Milvus 目标地址: " + tcpTarget})

	dialStart := time.Now()
	dialer := net.Dialer{Timeout: 3 * time.Second}
	conn, dialErr := dialer.DialContext(ctx, "tcp", tcpTarget)
	dialMS := float64(time.Since(dialStart).Microseconds()) / 1000
	if dialErr != nil {
		msg := sanitizeProbeErrorMessage(dialErr, redactor, "Milvus TCP 连接失败")
		checks = append(checks, vectorEngineProbeCheck{Name: "tcp", Success: false, Message: msg, LatencyMS: dialMS})
		return map[string]interface{}{
			"status":                   "unreachable",
			"reachable":                false,
			"latency_ms":               float64(time.Since(started).Microseconds()) / 1000,
			"checked_at":               checkedAt,
			"message":                  "Milvus TCP 不可达: " + msg,
			"active_collection":        activeCollection,
			"active_collection_exists": false,
			"total_collections":        0,
			"total_rows":               int64(0),
			"checks":                   checks,
			"collections":              []milvusCollectionHealth{},
		}
	}
	_ = conn.Close()
	checks = append(checks, vectorEngineProbeCheck{Name: "tcp", Success: true, Message: "Milvus TCP 端口可达", LatencyMS: dialMS})

	httpBase := sanitizedTargetURLString(parsedBase)
	client := newSSRFGuardedProbeClient(true)
	client.Timeout = 6 * time.Second

	listStart := time.Now()
	var listResp struct {
		Code    int      `json:"code"`
		Message string   `json:"message"`
		Data    []string `json:"data"`
	}
	listReq := map[string]interface{}{}
	if strings.TrimSpace(dbName) != "" {
		listReq["dbName"] = strings.TrimSpace(dbName)
	}
	listErr := callMilvusV2JSON(ctx, client, httpBase, "/v2/vectordb/collections/list", token, listReq, &listResp)
	listMS := float64(time.Since(listStart).Microseconds()) / 1000
	if listErr != nil || listResp.Code != 0 {
		errMsg := ""
		if listErr != nil {
			errMsg = sanitizeProbeErrorMessage(listErr, redactor, "Milvus REST 查询失败")
		} else {
			errMsg = fmt.Sprintf("Milvus 返回错误码 %d: %s", listResp.Code, redactor.RedactText(listResp.Message, false))
		}
		checks = append(checks, vectorEngineProbeCheck{Name: "collections_api", Success: false, Message: errMsg, LatencyMS: listMS})
		return map[string]interface{}{
			"status":                   "degraded",
			"reachable":                true,
			"latency_ms":               float64(time.Since(started).Microseconds()) / 1000,
			"checked_at":               checkedAt,
			"message":                  "Milvus TCP 可达但集合 API 探测失败: " + errMsg,
			"active_collection":        activeCollection,
			"active_collection_exists": false,
			"total_collections":        0,
			"total_rows":               int64(0),
			"checks":                   checks,
			"collections":              []milvusCollectionHealth{},
		}
	}
	checks = append(checks, vectorEngineProbeCheck{
		Name:      "collections_api",
		Success:   true,
		Message:   fmt.Sprintf("已列出 %d 个集合", len(listResp.Data)),
		LatencyMS: listMS,
	})

	collections := make([]milvusCollectionHealth, 0, len(listResp.Data))
	activeExists := false
	var totalRows int64

	limit := len(listResp.Data)
	if limit > milvusMaxCollectionsUI {
		limit = milvusMaxCollectionsUI
	}
	for _, colName := range listResp.Data[:limit] {
		colHealth := milvusCollectionHealth{
			Name:      colName,
			IsActive:  strings.EqualFold(colName, strings.TrimSpace(activeCollection)),
			IsShadow:  shadowCollection != "" && strings.EqualFold(colName, strings.TrimSpace(shadowCollection)),
			LoadState: "Unknown",
		}
		if colHealth.IsActive {
			activeExists = true
		}

		// Describe collection
		var descResp struct {
			Code int `json:"code"`
			Data struct {
				CollectionID  int64  `json:"collectionID"`
				Load          string `json:"load"`
				ShardsNum     int    `json:"shardsNum"`
				PartitionsNum int    `json:"partitionsNum"`
				Fields        []struct {
					Name   string `json:"name"`
					Type   string `json:"type"`
					Params []struct {
						Key   string      `json:"key"`
						Value interface{} `json:"value"`
					} `json:"params"`
				} `json:"fields"`
				Indexes []struct {
					FieldName  string `json:"fieldName"`
					MetricType string `json:"metricType"`
				} `json:"indexes"`
			} `json:"data"`
		}
		descReq := map[string]interface{}{"collectionName": colName}
		if strings.TrimSpace(dbName) != "" {
			descReq["dbName"] = strings.TrimSpace(dbName)
		}
		if err := callMilvusV2JSON(ctx, client, httpBase, "/v2/vectordb/collections/describe", token, descReq, &descResp); err == nil && descResp.Code == 0 {
			colHealth.CollectionID = descResp.Data.CollectionID
			if strings.TrimSpace(descResp.Data.Load) != "" {
				colHealth.LoadState = descResp.Data.Load
			}
			colHealth.ShardsNum = descResp.Data.ShardsNum
			colHealth.PartitionsNum = descResp.Data.PartitionsNum
			colHealth.FieldCount = len(descResp.Data.Fields)
			fieldsList := make([]string, 0, len(descResp.Data.Fields))
			for _, f := range descResp.Data.Fields {
				fieldsList = append(fieldsList, f.Name)
				if f.Name == "content_revision" && strings.EqualFold(f.Type, "Int64") {
					colHealth.HasContentRevisionInt6 = true
				}
				if strings.Contains(strings.ToLower(f.Type), "vector") {
					for _, p := range f.Params {
						if p.Key == "dim" {
							colHealth.VectorDim = parseJSONIntField(p.Value)
						}
					}
				}
			}
			colHealth.Fields = fieldsList
			for _, idx := range descResp.Data.Indexes {
				if idx.MetricType != "" {
					colHealth.MetricType = idx.MetricType
					break
				}
			}
		}

		// Get stats
		var statsResp struct {
			Code int `json:"code"`
			Data struct {
				RowCount int64 `json:"rowCount"`
			} `json:"data"`
		}
		if err := callMilvusV2JSON(ctx, client, httpBase, "/v2/vectordb/collections/get_stats", token, descReq, &statsResp); err == nil && statsResp.Code == 0 {
			colHealth.RowCount = statsResp.Data.RowCount
			totalRows += statsResp.Data.RowCount
		}

		// Get load state
		var loadResp struct {
			Code int `json:"code"`
			Data struct {
				LoadState    string `json:"loadState"`
				LoadProgress int64  `json:"loadProgress"`
			} `json:"data"`
		}
		if err := callMilvusV2JSON(ctx, client, httpBase, "/v2/vectordb/collections/get_load_state", token, descReq, &loadResp); err == nil && loadResp.Code == 0 {
			if strings.TrimSpace(loadResp.Data.LoadState) != "" {
				colHealth.LoadState = loadResp.Data.LoadState
			}
			colHealth.LoadProgress = loadResp.Data.LoadProgress
		}

		collections = append(collections, colHealth)
	}

	status := "healthy"
	msg := fmt.Sprintf("Milvus 正常在线，发现 %d 个集合（共 %d 条向量）", len(listResp.Data), totalRows)
	if strings.TrimSpace(activeCollection) != "" && !activeExists {
		status = "degraded"
		msg = fmt.Sprintf("Milvus 在线（%d 个集合），但当前配置集合「%s」尚未创建", len(listResp.Data), activeCollection)
	}
	checks = append(checks, vectorEngineProbeCheck{
		Name:    "active_collection",
		Success: activeExists || strings.TrimSpace(activeCollection) == "",
		Message: msg,
	})

	return map[string]interface{}{
		"status":                   status,
		"reachable":                true,
		"latency_ms":               float64(time.Since(started).Microseconds()) / 1000,
		"checked_at":               checkedAt,
		"message":                  msg,
		"active_collection":        activeCollection,
		"active_collection_exists": activeExists,
		"total_collections":        len(listResp.Data),
		"total_rows":               totalRows,
		"checks":                   checks,
		"collections":              collections,
	}
}

func buildAdminVectorEngineHandler(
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
		case trimmed == vectorEngineBasePath && r.Method == http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "vector_engine_read_rejected", ""); !ok {
				return
			}
			snapshot, plainToken, err := resolveVectorEngineSnapshot(r.Context(), cfg, configStore)
			if err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "读取向量引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			redactor := makeParserRedactor(rawStore, plainToken)
			var health interface{}
			if r.URL.Query().Get("probe") != "0" {
				uri, _ := snapshot["uri"].(string)
				dbName, _ := snapshot["db_name"].(string)
				collection, _ := snapshot["collection"].(string)
				shadowCollection, _ := snapshot["shadow_collection"].(string)
				health = probeMilvusVectorEngine(r.Context(), uri, dbName, collection, shadowCollection, plainToken, redactor)
			}
			WriteJSON(w, http.StatusOK, "获取向量引擎状态成功", map[string]interface{}{
				"config": snapshot,
				"health": health,
			})

		case trimmed == vectorEngineBasePath+"/config" && r.Method == http.MethodPut:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "vector_engine_write_rejected", "config")
			if !ok {
				return
			}
			if !checkModelWriteFreezeHTTP(w, r, cfg, logger, authzStore, modelStore, rawStore, actor, "vector-engine") {
				return
			}
			var payload vectorEngineConfigPayload
			if err := decodeParserStrictJSON(r, vectorEngineBodyLimit, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			if payload.URI != nil && strings.TrimSpace(*payload.URI) != "" {
				parsed, _, parseErr := normalizeMilvusHTTPBase(*payload.URI)
				if parseErr != nil {
					WriteJSON(w, http.StatusBadRequest, parseErr.Error(), map[string]string{"error_code": "INVALID_VECTOR_URI"})
					return
				}
				if _, ssrfCode, ssrfErr := validateModelProbeURL(r.Context(), parsed.String(), true); ssrfErr != nil {
					WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, makeParserRedactor(rawStore), "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
					return
				}
			}

			entries := make([]struct {
				Key         string
				Value       string
				Description string
				IsSensitive bool
			}, 0, 8)
			addEntry := func(key, val, desc string, sens bool) {
				entries = append(entries, struct {
					Key         string
					Value       string
					Description string
					IsSensitive bool
				}{Key: key, Value: val, Description: desc, IsSensitive: sens})
			}
			if payload.Enabled != nil {
				addEntry("enabled", strconv.FormatBool(*payload.Enabled), "是否启用向量检索", false)
			}
			if payload.Provider != nil && strings.TrimSpace(*payload.Provider) != "" {
				prov := strings.ToLower(strings.TrimSpace(*payload.Provider))
				if prov != "milvus" {
					WriteJSON(w, http.StatusBadRequest, "当前仅支持 milvus 向量引擎", map[string]string{"error_code": "INVALID_VECTOR_PROVIDER"})
					return
				}
				addEntry("provider", prov, "向量引擎类型", false)
			}
			if payload.URI != nil && strings.TrimSpace(*payload.URI) != "" {
				addEntry("uri", strings.TrimSpace(*payload.URI), "Milvus 服务地址", false)
			}
			if payload.DBName != nil && strings.TrimSpace(*payload.DBName) != "" {
				addEntry("db_name", strings.TrimSpace(*payload.DBName), "Milvus 数据库名称", false)
			}
			if payload.Collection != nil && strings.TrimSpace(*payload.Collection) != "" {
				addEntry("collection", strings.TrimSpace(*payload.Collection), "默认向量集合名称", false)
			}
			if payload.ShadowCollection != nil {
				addEntry("shadow_collection", strings.TrimSpace(*payload.ShadowCollection), "双写影子集合名称", false)
			}
			if payload.DualWrite != nil {
				addEntry("dual_write", strconv.FormatBool(*payload.DualWrite), "是否开启双写", false)
			}
			var tokenSecret string
			if payload.ClearToken {
				addEntry("token", "", "Milvus 访问凭据", true)
			} else if payload.Token != nil && strings.TrimSpace(*payload.Token) != "" {
				tokenSecret = strings.TrimSpace(*payload.Token)
				addEntry("token", encryptConfigSecret(cfg.AdminSecretKey, tokenSecret), "Milvus 访问凭据", true)
			}

			if err := upsertAdminConfigMap(r.Context(), r, configStore, actor, "vector_store", entries); err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "保存向量引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			snapshot, _, _ := resolveVectorEngineSnapshot(r.Context(), cfg, configStore)
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "vector_engine_updated", "vector_engine", "vector_store", "success", nil, map[string]interface{}{"updated_keys": len(entries)}, tokenSecret)
			WriteJSON(w, http.StatusOK, "向量引擎配置已保存", map[string]interface{}{"config": snapshot})

		case trimmed == vectorEngineBasePath+"/probe" && r.Method == http.MethodPost:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "vector_engine_probe_rejected", "probe")
			if !ok {
				return
			}
			var payload vectorEngineProbePayload
			if r.Body != nil {
				if err := decodeParserStrictJSON(r, vectorEngineBodyLimit, &payload); err != nil && err.Error() != "request body is empty" {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
			}
			snapshot, savedToken, err := resolveVectorEngineSnapshot(r.Context(), cfg, configStore)
			if err != nil {
				WriteJSON(w, http.StatusServiceUnavailable, "读取向量引擎配置失败", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
				return
			}
			uri := firstNonEmptyString(payload.URI, snapshot["uri"].(string))
			dbName := firstNonEmptyString(payload.DBName, snapshot["db_name"].(string))
			collection := firstNonEmptyString(payload.Collection, snapshot["collection"].(string))
			shadowCollection, _ := snapshot["shadow_collection"].(string)
			effToken := savedToken
			if payload.ClearToken {
				effToken = ""
			} else if strings.TrimSpace(payload.Token) != "" {
				effToken = strings.TrimSpace(payload.Token)
			}
			redactor := makeParserRedactor(rawStore, effToken)
			health := probeMilvusVectorEngine(r.Context(), uri, dbName, collection, shadowCollection, effToken, redactor)
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "vector_engine_probed", "vector_engine", collection, "success", nil, map[string]interface{}{"status": health["status"]}, effToken)
			WriteJSON(w, http.StatusOK, "向量引擎探测完成", health)

		default:
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
		}
	})
}
