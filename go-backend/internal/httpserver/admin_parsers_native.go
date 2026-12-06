package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

const (
	parserJSONBodyLimit    = 256 * 1024
	parserCompareBodyLimit = 2 * 1024 * 1024 // 2 MiB max for single-file comparison
)

type adminParserEngineStore interface {
	ListParserEngines(ctx context.Context) ([]adminstore.ParserEngineRecord, error)
	GetParserEngine(ctx context.Context, engineUID string) (adminstore.ParserEngineRecord, error)
	GetParserEngineWithSecret(ctx context.Context, engineUID string, adminSecretKey string) (adminstore.ParserEngineRecord, string, error)
	CreateParserEngine(ctx context.Context, input adminstore.CreateParserEngineInput, adminSecretKey string) (adminstore.ParserEngineRecord, error)
	UpdateParserEngine(ctx context.Context, engineUID string, input adminstore.UpdateParserEngineInput, adminSecretKey string) (adminstore.ParserEngineRecord, error)
	SetDefaultParserEngine(ctx context.Context, engineUID string) (adminstore.ParserEngineRecord, error)
	SoftDeleteParserEngine(ctx context.Context, engineUID string) error
	UpdateParserEngineHealth(ctx context.Context, engineUID string, status string, version string, healthErr string) (adminstore.ParserEngineRecord, error)
}

var _ adminParserEngineStore = (*adminstore.Client)(nil)

func asAdminParserEngineStore(store interface{}) adminParserEngineStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(adminParserEngineStore)
	return typed
}

func decodeParserStrictJSON(r *http.Request, maxBytes int64, dst interface{}) error {
	if r == nil || r.Body == nil {
		return errors.New("request body is required")
	}
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if ct != "" && !strings.HasPrefix(ct, "application/json") {
		return errors.New("content-type must be application/json")
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxBytes {
		return fmt.Errorf("request body exceeds %d bytes limit", maxBytes)
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return errors.New("request body is empty")
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data after JSON body")
	}
	return nil
}

func makeParserRedactor(rawStore interface{}, secrets ...string) *adminstore.AuditRedactor {
	if rp, ok := rawStore.(interface {
		NewRequestRedactor(secrets ...string) *adminstore.AuditRedactor
	}); ok && rp != nil {
		return rp.NewRequestRedactor(secrets...)
	}
	return adminstore.NewAuditRedactor().CloneWithSecrets(secrets...)
}

func validateParserEndpointURL(ctx context.Context, deploymentMode string, rawBaseURL string) (*url.URL, bool, string, error) {
	mode := strings.ToLower(strings.TrimSpace(deploymentMode))
	if mode == "builtin" {
		return nil, false, "", nil
	}
	allowPrivate := mode == "local_self_hosted"
	parsed, code, err := validateModelProbeURL(ctx, rawBaseURL, allowPrivate)
	if err != nil {
		return nil, allowPrivate, code, err
	}
	return parsed, allowPrivate, "", nil
}

func writeParserStoreError(w http.ResponseWriter, err error) {
	var valErr *adminstore.Stage23ValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		WriteJSON(w, http.StatusBadRequest, valErr.Message, map[string]string{"error_code": valErr.Code})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写冻结状态", map[string]string{"error_code": "WRITE_FROZEN"})
	case errors.Is(err, adminstore.ErrParserEngineNotFound):
		WriteJSON(w, http.StatusNotFound, "解析引擎不存在", map[string]string{"error_code": "PARSER_ENGINE_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrParserEngineConflict):
		WriteJSON(w, http.StatusConflict, "同名解析引擎已存在", map[string]string{"error_code": "PARSER_ENGINE_CONFLICT"})
	case errors.Is(err, adminstore.ErrBuiltinEngineProtected):
		WriteJSON(w, http.StatusConflict, "内置默认解析引擎不可删除", map[string]string{"error_code": "CANNOT_DELETE_BUILTIN_ENGINE"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

type parserCreatePayload struct {
	EngineUID           string                 `json:"engine_uid,omitempty"`
	Name                string                 `json:"name"`
	Provider            string                 `json:"provider"`
	DeploymentMode      string                 `json:"deployment_mode"`
	BaseURL             string                 `json:"base_url,omitempty"`
	EndpointPath        string                 `json:"endpoint_path,omitempty"`
	APIKey              string                 `json:"api_key,omitempty"`
	SupportedExtensions []string               `json:"supported_extensions,omitempty"`
	FallbackPolicy      string                 `json:"fallback_policy,omitempty"`
	TimeoutSeconds      int                    `json:"timeout_seconds,omitempty"`
	ExtraConfig         map[string]interface{} `json:"extra_config,omitempty"`
	IsEnabled           *bool                  `json:"is_enabled,omitempty"`
}

type parserUpdatePayload struct {
	Name                *string                `json:"name,omitempty"`
	Provider            *string                `json:"provider,omitempty"`
	DeploymentMode      *string                `json:"deployment_mode,omitempty"`
	BaseURL             *string                `json:"base_url,omitempty"`
	EndpointPath        *string                `json:"endpoint_path,omitempty"`
	APIKey              *string                `json:"api_key,omitempty"`
	ClearAPIKey         bool                   `json:"clear_api_key,omitempty"`
	SupportedExtensions []string               `json:"supported_extensions,omitempty"`
	FallbackPolicy      *string                `json:"fallback_policy,omitempty"`
	TimeoutSeconds      *int                   `json:"timeout_seconds,omitempty"`
	ExtraConfig         map[string]interface{} `json:"extra_config,omitempty"`
	IsEnabled           *bool                  `json:"is_enabled,omitempty"`
}

type parserComparePayload struct {
	Filename      string `json:"filename"`
	SampleText    string `json:"sample_text,omitempty"`
	Base64Content string `json:"base64_content,omitempty"`
	EngineUID     string `json:"engine_uid"`
}

var reHTMLTag = regexp.MustCompile(`<[^>]+>`)

func extractNativeBaselineMarkdown(filename string, rawBytes []byte) string {
	txt := strings.TrimSpace(string(rawBytes))
	if txt == "" {
		txt = "(empty document)"
	}
	return fmt.Sprintf("# %s (Native Baseline)\n\n%s", filename, txt)
}

func extractMarkItDownBaselineMarkdown(filename string, rawBytes []byte) string {
	ext := strings.ToLower(strings.TrimSpace(filepath.Ext(filename)))
	raw := strings.TrimSpace(string(rawBytes))
	if raw == "" {
		return fmt.Sprintf("# %s (MarkItDown Builtin)\n\n(empty document)", filename)
	}
	switch ext {
	case ".html", ".htm":
		stripped := reHTMLTag.ReplaceAllString(raw, "\n")
		lines := make([]string, 0, 16)
		for _, ln := range strings.Split(stripped, "\n") {
			trimmed := strings.TrimSpace(ln)
			if trimmed != "" {
				lines = append(lines, trimmed)
			}
		}
		if len(lines) == 0 {
			lines = append(lines, raw)
		}
		return fmt.Sprintf("# %s (MarkItDown Builtin)\n\n%s", filename, strings.Join(lines, "\n\n"))
	case ".csv":
		reader := csv.NewReader(strings.NewReader(raw))
		records, err := reader.ReadAll()
		if err == nil && len(records) > 0 {
			var b strings.Builder
			b.WriteString(fmt.Sprintf("# %s (MarkItDown Builtin)\n\n", filename))
			header := records[0]
			b.WriteString("| " + strings.Join(header, " | ") + " |\n")
			sep := make([]string, len(header))
			for i := range sep {
				sep[i] = "---"
			}
			b.WriteString("| " + strings.Join(sep, " | ") + " |\n")
			for _, row := range records[1:] {
				b.WriteString("| " + strings.Join(row, " | ") + " |\n")
			}
			return strings.TrimSpace(b.String())
		}
	}
	return fmt.Sprintf("# %s (MarkItDown Builtin)\n\n%s", filename, raw)
}

func applyParserAuthHeader(req *http.Request, provider string, mode string, plainKey string) {
	key := strings.TrimSpace(plainKey)
	if req == nil || key == "" {
		return
	}
	lowerKey := strings.ToLower(key)
	if strings.HasPrefix(lowerKey, "bearer ") || strings.HasPrefix(lowerKey, "token ") {
		req.Header.Set("Authorization", key)
		return
	}
	if strings.EqualFold(strings.TrimSpace(provider), "paddleocr_vl") && strings.EqualFold(strings.TrimSpace(mode), "cloud_api") {
		req.Header.Set("Authorization", "token "+key)
		return
	}
	req.Header.Set("Authorization", "Bearer "+key)
}

func extractPaddleOCRVLMarkdown(respBytes []byte) string {
	var parsed map[string]interface{}
	if json.Unmarshal(respBytes, &parsed) != nil {
		return ""
	}
	resObj, _ := parsed["result"].(map[string]interface{})
	if resObj == nil {
		return ""
	}
	items, _ := resObj["layoutParsingResults"].([]interface{})
	if len(items) == 0 {
		return ""
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		itemMap, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		if mdObj, ok := itemMap["markdown"].(map[string]interface{}); ok {
			if txt, ok := mdObj["text"].(string); ok && strings.TrimSpace(txt) != "" {
				parts = append(parts, strings.TrimSpace(txt))
			}
		}
	}
	return strings.Join(parts, "\n\n")
}

type parserProbeOutcome struct {
	Engine    adminstore.ParserEngineRecord
	Status    string
	Available bool
	LatencyMS int64
	SSRFCode  string
	SSRFErr   error
}

func probeSingleParserEngine(
	ctx context.Context,
	cfg config.Config,
	store adminParserEngineStore,
	rawStore interface{},
	engineUID string,
) (parserProbeOutcome, error) {
	engine, plainKey, err := store.GetParserEngineWithSecret(ctx, engineUID, cfg.AdminSecretKey)
	if err != nil {
		return parserProbeOutcome{}, err
	}
	redactor := makeParserRedactor(rawStore, plainKey)
	started := time.Now()
	if strings.EqualFold(engine.DeploymentMode, "builtin") {
		ver := "native-v1"
		if strings.EqualFold(engine.Provider, "markitdown") {
			ver = "markitdown-builtin-v1"
		}
		updated, hErr := store.UpdateParserEngineHealth(ctx, engineUID, "healthy", ver, "")
		if hErr != nil {
			return parserProbeOutcome{}, hErr
		}
		return parserProbeOutcome{
			Engine:    updated,
			Status:    "healthy",
			Available: true,
			LatencyMS: time.Since(started).Milliseconds(),
		}, nil
	}

	parsedBase, allowPrivate, ssrfCode, ssrfErr := validateParserEndpointURL(ctx, engine.DeploymentMode, engine.BaseURL)
	if ssrfErr != nil {
		return parserProbeOutcome{
			Engine:    engine,
			Status:    "unreachable",
			Available: false,
			LatencyMS: time.Since(started).Milliseconds(),
			SSRFCode:  ssrfCode,
			SSRFErr:   ssrfErr,
		}, nil
	}

	client := newSSRFGuardedProbeClient(allowPrivate)
	client.Timeout = 8 * time.Second
	probeURL := sanitizedTargetURLString(parsedBase) + "/health"
	reqOut, _ := http.NewRequestWithContext(ctx, http.MethodGet, probeURL, nil)
	applyParserAuthHeader(reqOut, engine.Provider, engine.DeploymentMode, plainKey)

	status := "healthy"
	ver := ""
	errText := ""
	resp, pErr := client.Do(reqOut)
	if pErr != nil {
		status = "unreachable"
		errText = sanitizeProbeErrorMessage(pErr, redactor, "连接解析服务失败")
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if resp.StatusCode >= 200 && resp.StatusCode < 400 {
			ver = strings.TrimSpace(resp.Header.Get("X-Parser-Version"))
			if ver == "" {
				ver = engine.Provider
			}
		} else if (resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusMethodNotAllowed) &&
			strings.EqualFold(engine.Provider, "paddleocr_vl") {
			epPath := strings.TrimSpace(engine.EndpointPath)
			if epPath == "" {
				epPath = "/layout-parsing"
			}
			if !strings.HasPrefix(epPath, "/") {
				epPath = "/" + epPath
			}
			epReq, _ := http.NewRequestWithContext(ctx, http.MethodHead, sanitizedTargetURLString(parsedBase)+epPath, nil)
			applyParserAuthHeader(epReq, engine.Provider, engine.DeploymentMode, plainKey)
			epResp, epErr := client.Do(epReq)
			if epErr != nil {
				status = "unreachable"
				errText = sanitizeProbeErrorMessage(epErr, redactor, "连接 PaddleOCR-VL 服务失败")
			} else {
				_, _ = io.Copy(io.Discard, io.LimitReader(epResp.Body, 4096))
				_ = epResp.Body.Close()
				if (epResp.StatusCode >= 200 && epResp.StatusCode < 400) || epResp.StatusCode == http.StatusMethodNotAllowed {
					status = "healthy"
					ver = "paddleocr-vl"
				} else if epResp.StatusCode == http.StatusUnauthorized || epResp.StatusCode == http.StatusForbidden {
					status = "degraded"
					errText = fmt.Sprintf("鉴权失败 (HTTP %d)，请检查 Token / API Key", epResp.StatusCode)
				} else {
					status = "degraded"
					errText = fmt.Sprintf("HTTP %d", epResp.StatusCode)
				}
			}
		} else if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			status = "degraded"
			errText = fmt.Sprintf("鉴权失败 (HTTP %d)", resp.StatusCode)
		} else {
			status = "degraded"
			errText = fmt.Sprintf("HTTP %d", resp.StatusCode)
		}
	}
	latencyMS := time.Since(started).Milliseconds()
	updated, uErr := store.UpdateParserEngineHealth(ctx, engineUID, status, ver, errText)
	if uErr != nil {
		return parserProbeOutcome{}, uErr
	}
	return parserProbeOutcome{
		Engine:    updated,
		Status:    status,
		Available: status == "healthy",
		LatencyMS: latencyMS,
	}, nil
}

func buildParserDeployGuidePayload() map[string]interface{} {
	composeYAML := strings.TrimSpace(`services:
  mineru-parser:
    image: ${MINERU_IMAGE:-opendatalab/mineru:latest}
    container_name: graphinsight-mineru-parser
    ports:
      - "127.0.0.1:${MINERU_PORT:-8031}:8009"
    environment:
      - MINERU_DEVICE_MODE=${MINERU_DEVICE_MODE:-cuda}
      - MINERU_MODEL_SOURCE=${MINERU_MODEL_SOURCE:-modelscope}
    volumes:
      - ./mineru-models:/root/.cache/modelscope
    healthcheck:
      test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8009/health"]
      interval: 20s
      timeout: 5s
      retries: 5
    restart: unless-stopped`)
	paddleComposeYAML := strings.TrimSpace(`services:
  paddleocr-vl-parser:
    image: ${PADDLEOCR_VL_IMAGE:-ccr-2vdh3abv-pub.cnc.bj.baidubce.com/paddlepaddle/paddleocr-vl:latest}
    container_name: graphinsight-paddleocr-vl
    ports:
      - "127.0.0.1:${PADDLEOCR_VL_PORT:-8080}:8080"
    environment:
      - PADDLE_PDX_MODEL_SOURCE=${PADDLE_PDX_MODEL_SOURCE:-BOS}
    volumes:
      - ./paddleocr-vl-models:/root/.paddlex
    healthcheck:
      test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8080/health"]
      interval: 20s
      timeout: 5s
      retries: 5
    restart: unless-stopped`)
	return map[string]interface{}{
		"service_port":           8031,
		"recommended_mode":       "local_self_hosted",
		"recommended_url":        "http://127.0.0.1:8031",
		"endpoint_path":          "/file_parse",
		"health_path":            "/health",
		"compose_yaml":           composeYAML,
		"cli_start_command":      "docker compose -f docker/docker-compose.parser-mineru.yml up -d",
		"profiles_start_command": "docker compose -f docker/docker-compose.parsers.yml --profile mineru up -d",
		"cpu_fallback_env":       "MINERU_DEVICE_MODE=cpu",
		"security_note":          "Web server connects strictly over HTTP with SSRF protection and never mounts docker.sock or invokes host shell commands.",
		"recommended_env_vars":   []string{"MINERU_DEVICE_MODE=cuda", "MINERU_MODEL_SOURCE=modelscope", "MINERU_PORT=8031"},
		"markitdown": map[string]interface{}{
			"deployment_mode":      "builtin",
			"supported_extensions": []string{"md", "html", "htm", "csv", "json", "docx", "pdf", "txt"},
			"optional_pip_command": "backend/.venv/bin/pip install markitdown",
			"description":          "轻量内置文档转 Markdown 引擎，开箱支持 HTML/CSV/JSON/TXT/MD/DOCX/PDF，无需额外容器即可启用。",
		},
		"paddleocr_vl": map[string]interface{}{
			"cloud_api": map[string]interface{}{
				"recommended_mode":     "cloud_api",
				"recommended_url":      "https://paddleocr.aistudio-app.com",
				"endpoint_path":        "/layout-parsing",
				"auth_header":          "Authorization: token <YOUR_AISTUDIO_TOKEN>",
				"supported_extensions": []string{"pdf", "png", "jpg", "jpeg", "webp"},
				"notes":                "在飞桨 AI Studio 控制台申请 PaddleOCR-VL API Token 后，选择云端 API 模式并填入 Token 即可直接调用。",
			},
			"local_self_hosted": map[string]interface{}{
				"service_port":           8080,
				"recommended_mode":       "local_self_hosted",
				"recommended_url":        "http://127.0.0.1:8080",
				"endpoint_path":          "/layout-parsing",
				"health_path":            "/health",
				"compose_file":           "docker/docker-compose.parser-paddleocr-vl.yml",
				"profiles_start_command": "docker compose -f docker/docker-compose.parsers.yml --profile paddleocr-vl up -d",
				"docker_run_command":     "docker run -d --name graphinsight-paddleocr-vl --gpus all -p 127.0.0.1:8080:8080 ccr-2vdh3abv-pub.cnc.bj.baidubce.com/paddlepaddle/paddleocr-vl:latest",
				"cli_start_command":      "paddlex --serve --pipeline PaddleOCR-VL --port 8080 --device gpu:0",
				"cpu_fallback_command":   "paddlex --serve --pipeline PaddleOCR-VL --port 8080 --device cpu",
				"compose_yaml":           paddleComposeYAML,
			},
		},
	}
}

func buildAdminParsersHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminParserEngineStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "解析引擎存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")

		if trimmed == "/api/v1/admin/parsers" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "parser_engine_read_rejected", ""); !ok {
					return
				}
				items, err := store.ListParserEngines(r.Context())
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取解析引擎列表成功", map[string]interface{}{"items": items})
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_write_rejected", "")
				if !ok {
					return
				}
				var payload parserCreatePayload
				if err := decodeParserStrictJSON(r, parserJSONBodyLimit, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				if strings.ToLower(strings.TrimSpace(payload.DeploymentMode)) != "builtin" && strings.TrimSpace(payload.BaseURL) != "" {
					if _, _, ssrfCode, ssrfErr := validateParserEndpointURL(r.Context(), payload.DeploymentMode, payload.BaseURL); ssrfErr != nil {
						redactor := makeParserRedactor(rawStore, payload.APIKey)
						emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", payload.EngineUID, ssrfCode, "ssrf_endpoint_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
						WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
						return
					}
				}
				actorID := actor.UserID
				rec, err := store.CreateParserEngine(r.Context(), adminstore.CreateParserEngineInput{
					EngineUID:           payload.EngineUID,
					Name:                payload.Name,
					Provider:            payload.Provider,
					DeploymentMode:      payload.DeploymentMode,
					BaseURL:             payload.BaseURL,
					EndpointPath:        payload.EndpointPath,
					APIKey:              payload.APIKey,
					SupportedExtensions: payload.SupportedExtensions,
					FallbackPolicy:      payload.FallbackPolicy,
					TimeoutSeconds:      payload.TimeoutSeconds,
					ExtraConfig:         payload.ExtraConfig,
					IsEnabled:           payload.IsEnabled,
					ActorID:             &actorID,
				}, cfg.AdminSecretKey)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_created", "parser_engine", rec.EngineUID, "success", nil, map[string]interface{}{"provider": rec.Provider, "deployment_mode": rec.DeploymentMode, "api_key_masked": rec.APIKeyMasked}, payload.APIKey)
				WriteJSON(w, http.StatusCreated, "创建解析引擎成功", map[string]interface{}{"engine": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		if trimmed == "/api/v1/admin/parsers/deploy-guide" {
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "parser_deploy_guide_rejected", ""); !ok {
				return
			}
			WriteJSON(w, http.StatusOK, "获取私有部署指南成功", buildParserDeployGuidePayload())
			return
		}

		if trimmed == "/api/v1/admin/parsers/probe-all" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_probe_rejected", "probe-all")
			if !ok {
				return
			}
			items, err := store.ListParserEngines(r.Context())
			if err != nil {
				writeParserStoreError(w, err)
				return
			}
			results := make([]adminstore.ParserEngineRecord, len(items))
			sem := make(chan struct{}, 4)
			var wg sync.WaitGroup
			for i, item := range items {
				wg.Add(1)
				go func(idx int, eng adminstore.ParserEngineRecord) {
					defer wg.Done()
					sem <- struct{}{}
					defer func() { <-sem }()
					out, pErr := probeSingleParserEngine(r.Context(), cfg, store, rawStore, eng.EngineUID)
					if pErr != nil {
						results[idx] = eng
						return
					}
					if out.SSRFErr != nil {
						status := "unreachable"
						msg := "目标地址不被允许"
						updated, uErr := store.UpdateParserEngineHealth(r.Context(), eng.EngineUID, status, "", msg)
						if uErr == nil {
							results[idx] = updated
							return
						}
					}
					results[idx] = out.Engine
				}(i, item)
			}
			wg.Wait()
			availableCount := 0
			for _, eng := range results {
				if eng.LastHealthStatus != nil && strings.EqualFold(*eng.LastHealthStatus, "healthy") {
					availableCount++
				}
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engines_probed_all", "parser_engine", "all", "success", nil, map[string]interface{}{
				"total":       len(results),
				"available":   availableCount,
				"unavailable": len(results) - availableCount,
			})
			WriteJSON(w, http.StatusOK, "全部解析引擎探测完成", map[string]interface{}{
				"items": results,
				"summary": map[string]interface{}{
					"total":       len(results),
					"available":   availableCount,
					"unavailable": len(results) - availableCount,
					"checked_at":  time.Now().UTC().Format(time.RFC3339),
				},
			})
			return
		}

		if trimmed == "/api/v1/admin/parsers/compare" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_compare_rejected", "")
			if !ok {
				return
			}
			var payload parserComparePayload
			if err := decodeParserStrictJSON(r, parserCompareBodyLimit, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效或超过 2 MiB 限制", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			filename := strings.TrimSpace(payload.Filename)
			if filename == "" {
				filename = "sample.txt"
			}
			var rawContent []byte
			if strings.TrimSpace(payload.Base64Content) != "" {
				decoded, bErr := base64.StdEncoding.DecodeString(strings.TrimSpace(payload.Base64Content))
				if bErr != nil || len(decoded) > parserCompareBodyLimit {
					WriteJSON(w, http.StatusBadRequest, "base64_content 无效或超过 2 MiB", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rawContent = decoded
			} else {
				rawContent = []byte(payload.SampleText)
			}

			baseStart := time.Now()
			baselineMD := extractNativeBaselineMarkdown(filename, rawContent)
			baselineLatencyMs := time.Since(baseStart).Milliseconds()

			engine, plainKey, err := store.GetParserEngineWithSecret(r.Context(), payload.EngineUID, cfg.AdminSecretKey)
			if err != nil {
				writeParserStoreError(w, err)
				return
			}

			redactor := makeParserRedactor(rawStore, plainKey)
			candStart := time.Now()
			candidateMD := ""
			fallbackApplied := false
			fallbackReason := ""

			if engine.DeploymentMode == "builtin" {
				if strings.EqualFold(engine.Provider, "markitdown") {
					candidateMD = extractMarkItDownBaselineMarkdown(filename, rawContent)
				} else {
					candidateMD = baselineMD
				}
			} else {
				parsedBase, allowPrivate, ssrfCode, ssrfErr := validateParserEndpointURL(r.Context(), engine.DeploymentMode, engine.BaseURL)
				if ssrfErr != nil {
					emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", engine.EngineUID, ssrfCode, "ssrf_compare_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
					WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
					return
				}
				targetPath := strings.TrimSpace(engine.EndpointPath)
				if targetPath == "" {
					if strings.EqualFold(engine.Provider, "paddleocr_vl") {
						targetPath = "/layout-parsing"
					} else {
						targetPath = "/file_parse"
					}
				}
				if !strings.HasPrefix(targetPath, "/") {
					targetPath = "/" + targetPath
				}
				targetURL := sanitizedTargetURLString(parsedBase) + targetPath
				var reqPayload map[string]interface{}
				if strings.EqualFold(engine.Provider, "paddleocr_vl") {
					fileType := 1
					if strings.EqualFold(filepath.Ext(filename), ".pdf") {
						fileType = 0
					}
					encoded := payload.Base64Content
					if strings.TrimSpace(encoded) == "" {
						encoded = base64.StdEncoding.EncodeToString(rawContent)
					}
					reqPayload = map[string]interface{}{
						"file":     encoded,
						"fileType": fileType,
					}
				} else {
					reqPayload = map[string]interface{}{
						"filename":       filename,
						"sample_text":    string(rawContent),
						"base64_content": payload.Base64Content,
					}
				}
				reqBody, _ := json.Marshal(reqPayload)
				reqOut, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(reqBody))
				reqOut.Header.Set("Content-Type", "application/json")
				applyParserAuthHeader(reqOut, engine.Provider, engine.DeploymentMode, plainKey)
				client := newSSRFGuardedProbeClient(allowPrivate)
				client.Timeout = time.Duration(engine.TimeoutSeconds) * time.Second
				resp, rErr := client.Do(reqOut)
				if rErr != nil {
					fallbackReason = sanitizeProbeErrorMessage(rErr, redactor, "远端解析服务不可达")
				} else {
					defer resp.Body.Close()
					respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, parserCompareBodyLimit))
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						if strings.EqualFold(engine.Provider, "paddleocr_vl") {
							candidateMD = extractPaddleOCRVLMarkdown(respBytes)
						}
						if candidateMD == "" {
							var parsedResp map[string]interface{}
							if json.Unmarshal(respBytes, &parsedResp) == nil {
								if md, ok := parsedResp["markdown"].(string); ok && strings.TrimSpace(md) != "" {
									candidateMD = md
								} else if txt, ok := parsedResp["content"].(string); ok && strings.TrimSpace(txt) != "" {
									candidateMD = txt
								}
							}
						}
						if candidateMD == "" {
							candidateMD = strings.TrimSpace(string(respBytes))
						}
					} else {
						fallbackReason = fmt.Sprintf("远端解析返回 HTTP %d", resp.StatusCode)
					}
				}

				if candidateMD == "" {
					if engine.FallbackPolicy == "strict_fail" {
						WriteJSON(w, http.StatusBadGateway, "严格模式下解析失败: "+fallbackReason, map[string]string{"error_code": "PARSER_COMPARE_FAILED"})
						return
					}
					fallbackApplied = true
					if fallbackReason == "" {
						fallbackReason = "remote parser returned empty output, fell back to native baseline"
					}
					candidateMD = baselineMD
				}
			}

			candLatencyMs := time.Since(candStart).Milliseconds()
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_compared", "parser_engine", engine.EngineUID, "success", nil, map[string]interface{}{"filename": filename, "fallback_applied": fallbackApplied}, plainKey)
			WriteJSON(w, http.StatusOK, "对比解析完成", map[string]interface{}{
				"filename":         filename,
				"engine_uid":       engine.EngineUID,
				"engine_name":      engine.Name,
				"fallback_policy":  engine.FallbackPolicy,
				"fallback_applied": fallbackApplied,
				"fallback_reason":  fallbackReason,
				"baseline": map[string]interface{}{
					"engine":     "builtin-native-default",
					"markdown":   baselineMD,
					"char_count": len(baselineMD),
					"latency_ms": baselineLatencyMs,
				},
				"candidate": map[string]interface{}{
					"engine":     engine.EngineUID,
					"markdown":   candidateMD,
					"char_count": len(candidateMD),
					"latency_ms": candLatencyMs,
				},
			})
			return
		}

		rest := strings.TrimPrefix(trimmed, "/api/v1/admin/parsers/")
		if rest == "" || strings.Contains(rest, "..") || strings.Contains(rest, `\`) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		parts := strings.Split(rest, "/")
		engineUID := parts[0]

		if len(parts) == 2 && r.Method == http.MethodPost {
			switch parts[1] {
			case "set-default":
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_default_rejected", engineUID)
				if !ok {
					return
				}
				rec, err := store.SetDefaultParserEngine(r.Context(), engineUID)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_default_set", "parser_engine", rec.EngineUID, "success", nil, map[string]interface{}{"name": rec.Name})
				WriteJSON(w, http.StatusOK, "已切换默认解析引擎", map[string]interface{}{"engine": rec})
				return
			case "probe":
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_probe_rejected", engineUID)
				if !ok {
					return
				}
				out, pErr := probeSingleParserEngine(r.Context(), cfg, store, rawStore, engineUID)
				if pErr != nil {
					writeParserStoreError(w, pErr)
					return
				}
				if out.SSRFErr != nil {
					redactor := makeParserRedactor(rawStore)
					emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", engineUID, out.SSRFCode, "ssrf_probe_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
					WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(out.SSRFErr, redactor, "目标地址不被允许"), map[string]string{"error_code": out.SSRFCode})
					return
				}
				if strings.EqualFold(out.Engine.DeploymentMode, "builtin") {
					WriteJSON(w, http.StatusOK, "内置引擎状态正常", map[string]interface{}{
						"engine":     out.Engine,
						"status":     out.Status,
						"available":  out.Available,
						"latency_ms": out.LatencyMS,
					})
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_probed", "parser_engine", engineUID, "success", nil, map[string]interface{}{"health_status": out.Status})
				WriteJSON(w, http.StatusOK, "解析引擎连通性探测完成", map[string]interface{}{
					"engine":     out.Engine,
					"status":     out.Status,
					"available":  out.Available,
					"latency_ms": out.LatencyMS,
				})
				return
			}
		}

		if len(parts) == 1 {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "parser_engine_read_rejected", engineUID); !ok {
					return
				}
				rec, err := store.GetParserEngine(r.Context(), engineUID)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取解析引擎详情成功", map[string]interface{}{"engine": rec})
			case http.MethodPut:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_write_rejected", engineUID)
				if !ok {
					return
				}
				var payload parserUpdatePayload
				if err := decodeParserStrictJSON(r, parserJSONBodyLimit, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				existing, err := store.GetParserEngine(r.Context(), engineUID)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				effMode := existing.DeploymentMode
				if payload.DeploymentMode != nil && strings.TrimSpace(*payload.DeploymentMode) != "" {
					effMode = *payload.DeploymentMode
				}
				effURL := existing.BaseURL
				if payload.BaseURL != nil {
					effURL = *payload.BaseURL
				}
				if strings.ToLower(strings.TrimSpace(effMode)) != "builtin" && strings.TrimSpace(effURL) != "" {
					if _, _, ssrfCode, ssrfErr := validateParserEndpointURL(r.Context(), effMode, effURL); ssrfErr != nil {
						keyVal := ""
						if payload.APIKey != nil {
							keyVal = *payload.APIKey
						}
						redactor := makeParserRedactor(rawStore, keyVal)
						emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", engineUID, ssrfCode, "ssrf_endpoint_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
						WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
						return
					}
				}
				actorID := actor.UserID
				rec, err := store.UpdateParserEngine(r.Context(), engineUID, adminstore.UpdateParserEngineInput{
					Name:                payload.Name,
					Provider:            payload.Provider,
					DeploymentMode:      payload.DeploymentMode,
					BaseURL:             payload.BaseURL,
					EndpointPath:        payload.EndpointPath,
					APIKey:              payload.APIKey,
					ClearAPIKey:         payload.ClearAPIKey,
					SupportedExtensions: payload.SupportedExtensions,
					HasExtensions:       payload.SupportedExtensions != nil,
					FallbackPolicy:      payload.FallbackPolicy,
					TimeoutSeconds:      payload.TimeoutSeconds,
					ExtraConfig:         payload.ExtraConfig,
					HasExtraConfig:      payload.ExtraConfig != nil,
					IsEnabled:           payload.IsEnabled,
					ActorID:             &actorID,
				}, cfg.AdminSecretKey)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				keySecret := ""
				if payload.APIKey != nil {
					keySecret = *payload.APIKey
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_updated", "parser_engine", rec.EngineUID, "success", nil, map[string]interface{}{"api_key_masked": rec.APIKeyMasked}, keySecret)
				WriteJSON(w, http.StatusOK, "更新解析引擎成功", map[string]interface{}{"engine": rec})
			case http.MethodDelete:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "parser_engine_delete_rejected", engineUID)
				if !ok {
					return
				}
				if err := store.SoftDeleteParserEngine(r.Context(), engineUID); err != nil {
					writeParserStoreError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_deleted", "parser_engine", engineUID, "success", nil, nil)
				WriteJSON(w, http.StatusOK, "删除解析引擎成功", map[string]interface{}{"engine_uid": engineUID, "deleted": true})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	})
}
