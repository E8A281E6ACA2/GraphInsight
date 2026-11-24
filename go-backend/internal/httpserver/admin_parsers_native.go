package httpserver

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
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

func extractNativeBaselineMarkdown(filename string, rawBytes []byte) string {
	txt := strings.TrimSpace(string(rawBytes))
	if txt == "" {
		txt = "(empty document)"
	}
	return fmt.Sprintf("# %s (Native Baseline)\n\n%s", filename, txt)
}

func buildParserDeployGuidePayload() map[string]interface{} {
	composeYAML := strings.TrimSpace(`services:
  mineru-parser:
    image: opendatalab/mineru:latest
    container_name: graphinsight-mineru-parser
    ports:
      - "127.0.0.1:8009:8009"
    environment:
      - MINERU_DEVICE_MODE=cuda
      - MINERU_MODEL_SOURCE=modelscope
    volumes:
      - ./mineru-models:/root/.cache/modelscope
    healthcheck:
      test: ["CMD", "curl", "-fsS", "http://127.0.0.1:8009/health"]
      interval: 20s
      timeout: 5s
      retries: 5
    restart: unless-stopped`)
	return map[string]interface{}{
		"service_port":        8009,
		"recommended_mode":    "local_self_hosted",
		"recommended_url":     "http://127.0.0.1:8009",
		"endpoint_path":       "/file_parse",
		"health_path":         "/health",
		"compose_yaml":        composeYAML,
		"cli_start_command":   "docker compose -f docker/docker-compose.parser-mineru.yml up -d",
		"cpu_fallback_env":    "MINERU_DEVICE_MODE=cpu",
		"security_note":       "Web server connects strictly over HTTP with SSRF protection and never mounts docker.sock or invokes host shell commands.",
		"recommended_env_vars": []string{"MINERU_DEVICE_MODE=cuda", "MINERU_MODEL_SOURCE=modelscope"},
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
				candidateMD = baselineMD
			} else {
				parsedBase, allowPrivate, ssrfCode, ssrfErr := validateParserEndpointURL(r.Context(), engine.DeploymentMode, engine.BaseURL)
				if ssrfErr != nil {
					emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", engine.EngineUID, ssrfCode, "ssrf_compare_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
					WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
					return
				}
				targetPath := strings.TrimSpace(engine.EndpointPath)
				if targetPath == "" {
					targetPath = "/file_parse"
				}
				if !strings.HasPrefix(targetPath, "/") {
					targetPath = "/" + targetPath
				}
				targetURL := sanitizedTargetURLString(parsedBase) + targetPath
				reqBody, _ := json.Marshal(map[string]interface{}{
					"filename":       filename,
					"sample_text":    string(rawContent),
					"base64_content": payload.Base64Content,
				})
				reqOut, _ := http.NewRequestWithContext(r.Context(), http.MethodPost, targetURL, bytes.NewReader(reqBody))
				reqOut.Header.Set("Content-Type", "application/json")
				if plainKey != "" {
					reqOut.Header.Set("Authorization", "Bearer "+plainKey)
				}
				client := newSSRFGuardedProbeClient(allowPrivate)
				client.Timeout = time.Duration(engine.TimeoutSeconds) * time.Second
				resp, rErr := client.Do(reqOut)
				if rErr != nil {
					fallbackReason = sanitizeProbeErrorMessage(rErr, redactor, "远端解析服务不可达")
				} else {
					defer resp.Body.Close()
					respBytes, _ := io.ReadAll(io.LimitReader(resp.Body, parserCompareBodyLimit))
					if resp.StatusCode >= 200 && resp.StatusCode < 300 {
						var parsedResp map[string]interface{}
						if json.Unmarshal(respBytes, &parsedResp) == nil {
							if md, ok := parsedResp["markdown"].(string); ok && strings.TrimSpace(md) != "" {
								candidateMD = md
							} else if txt, ok := parsedResp["content"].(string); ok && strings.TrimSpace(txt) != "" {
								candidateMD = txt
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
				engine, plainKey, err := store.GetParserEngineWithSecret(r.Context(), engineUID, cfg.AdminSecretKey)
				if err != nil {
					writeParserStoreError(w, err)
					return
				}
				redactor := makeParserRedactor(rawStore, plainKey)
				if engine.DeploymentMode == "builtin" {
					updated, hErr := store.UpdateParserEngineHealth(r.Context(), engineUID, "healthy", "native-v1", "")
					if hErr != nil {
						writeParserStoreError(w, hErr)
						return
					}
					WriteJSON(w, http.StatusOK, "内置引擎状态正常", map[string]interface{}{"engine": updated, "status": "healthy"})
					return
				}
				parsedBase, allowPrivate, ssrfCode, ssrfErr := validateParserEndpointURL(r.Context(), engine.DeploymentMode, engine.BaseURL)
				if ssrfErr != nil {
					emitModelRejectionAudit(r, w, cfg, logger, rawStore, authzStore, modelStore, "parser_ssrf_rejected", engineUID, ssrfCode, "ssrf_probe_blocked", actor.AuditMeta.ActorID, actor.Claims.Subject, actor.AuditMeta.AuthVersion)
					WriteJSON(w, http.StatusBadRequest, sanitizeProbeErrorMessage(ssrfErr, redactor, "目标地址不被允许"), map[string]string{"error_code": ssrfCode})
					return
				}
				probeURL := sanitizedTargetURLString(parsedBase) + "/health"
				reqOut, _ := http.NewRequestWithContext(r.Context(), http.MethodGet, probeURL, nil)
				if plainKey != "" {
					reqOut.Header.Set("Authorization", "Bearer "+plainKey)
				}
				client := newSSRFGuardedProbeClient(allowPrivate)
				client.Timeout = 10 * time.Second
				status := "healthy"
				ver := ""
				errText := ""
				resp, pErr := client.Do(reqOut)
				if pErr != nil {
					status = "unreachable"
					errText = sanitizeProbeErrorMessage(pErr, redactor, "连接解析服务失败")
				} else {
					defer resp.Body.Close()
					if resp.StatusCode >= 200 && resp.StatusCode < 400 {
						ver = strings.TrimSpace(resp.Header.Get("X-Parser-Version"))
						if ver == "" {
							ver = engine.Provider
						}
					} else {
						status = "degraded"
						errText = fmt.Sprintf("HTTP %d", resp.StatusCode)
					}
				}
				updated, uErr := store.UpdateParserEngineHealth(r.Context(), engineUID, status, ver, errText)
				if uErr != nil {
					writeParserStoreError(w, uErr)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "parser_engine_probed", "parser_engine", engineUID, "success", nil, map[string]interface{}{"health_status": status}, plainKey)
				WriteJSON(w, http.StatusOK, "解析引擎连通性探测完成", map[string]interface{}{"engine": updated, "status": status})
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
