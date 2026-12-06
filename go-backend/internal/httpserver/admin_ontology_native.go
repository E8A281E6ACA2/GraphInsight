package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type adminOntologyStore interface {
	ListOntologyProfiles(ctx context.Context) ([]adminstore.OntologyProfileRecord, error)
	GetOntologyProfile(ctx context.Context, profileID string) (adminstore.OntologyProfileRecord, error)
	CreateOntologyProfile(ctx context.Context, input adminstore.CreateOntologyProfileInput) (adminstore.OntologyProfileRecord, error)
	UpdateOntologyProfile(ctx context.Context, profileID string, input adminstore.UpdateOntologyProfileInput) (adminstore.OntologyProfileRecord, error)
	SoftDeleteOntologyProfile(ctx context.Context, profileID string) error
	BindOntologyProfileToKB(ctx context.Context, input adminstore.BindOntologyProfileInput) (adminstore.KnowledgeBaseItem, error)
}

var _ adminOntologyStore = (*adminstore.Client)(nil)

func asAdminOntologyStore(store interface{}) adminOntologyStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(adminOntologyStore)
	return typed
}

type ontologyCreatePayload struct {
	ProfileID   string          `json:"profile_id"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	SchemaJSON  string          `json:"schema_json"`
}

type ontologyUpdatePayload struct {
	Name        *string         `json:"name"`
	Version     *string         `json:"version"`
	Description *string         `json:"description"`
	Schema      json.RawMessage `json:"schema"`
	SchemaJSON  *string         `json:"schema_json"`
}

type ontologyBindPayload struct {
	KBID               string          `json:"kb_id"`
	KBKind             string          `json:"kb_kind"`
	SourceKBIDs        []string        `json:"source_kb_ids"`
	ExtractionPolicy   json.RawMessage `json:"extraction_policy"`
	ChunkingProfile    json.RawMessage `json:"chunking_profile"`
	ExtractionPolicyJS string          `json:"extraction_policy_json"`
	ChunkingProfileJS  string          `json:"chunking_profile_json"`
}

func resolveSchemaJSONString(raw json.RawMessage, strVal string) string {
	if len(raw) > 0 && strings.TrimSpace(string(raw)) != "" && strings.TrimSpace(string(raw)) != "null" {
		return string(raw)
	}
	return strVal
}

func writeOntologyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, adminstore.ErrInvalidOntologyProfile):
		WriteJSON(w, http.StatusBadRequest, err.Error(), map[string]string{"error_code": "INVALID_ONTOLOGY"})
	case errors.Is(err, adminstore.ErrOntologyProfileNotFound):
		WriteJSON(w, http.StatusNotFound, "本体配置不存在", map[string]string{"error_code": "ONTOLOGY_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrOntologyProfileConflict):
		WriteJSON(w, http.StatusConflict, "本体名称或 ID 已存在", map[string]string{"error_code": "ONTOLOGY_CONFLICT"})
	case errors.Is(err, adminstore.ErrKBNotFound):
		WriteJSON(w, http.StatusNotFound, "知识库不存在", map[string]string{"error_code": "KB_NOT_FOUND"})
	default:
		WriteJSON(w, http.StatusServiceUnavailable, "本体存储服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
	}
}

func buildAdminOntologiesHandler(
	cfg config.Config,
	logger *slog.Logger,
	authzStore modelConfigAuthzStore,
	modelStore modelRegistryStore,
	store adminOntologyStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "本体存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		trimmed := strings.TrimRight(r.URL.Path, "/")

		if trimmed == "/api/v1/admin/ontologies" {
			switch r.Method {
			case http.MethodGet:
				if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "ontology_read_rejected", ""); !ok {
					return
				}
				items, err := store.ListOntologyProfiles(r.Context())
				if err != nil {
					writeOntologyError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取本体配置列表成功", map[string]interface{}{"items": items})
			case http.MethodPost:
				actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ontology_write_rejected", "")
				if !ok {
					return
				}
				var payload ontologyCreatePayload
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				schemaStr := resolveSchemaJSONString(payload.Schema, payload.SchemaJSON)
				rec, err := store.CreateOntologyProfile(r.Context(), adminstore.CreateOntologyProfileInput{
					ProfileID:   payload.ProfileID,
					Name:        payload.Name,
					Version:     payload.Version,
					Description: payload.Description,
					SchemaJSON:  schemaStr,
					ActorID:     &actor.UserID,
				})
				if err != nil {
					writeOntologyError(w, err)
					return
				}
				emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "ontology_profile_created", "ontology_profile", rec.ProfileID, "success", nil, map[string]interface{}{"name": rec.Name, "version": rec.Version, "sha256": rec.SchemaSHA256})
				WriteJSON(w, http.StatusCreated, "创建本体配置成功", map[string]interface{}{"profile": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		if trimmed == "/api/v1/admin/ontologies/validate" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "ontology_validate_rejected", ""); !ok {
				return
			}
			var payload ontologyCreatePayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			schemaStr := resolveSchemaJSONString(payload.Schema, payload.SchemaJSON)
			canonical, sha, err := adminstore.ValidateAtomicOntologySchema(schemaStr)
			if err != nil {
				writeOntologyError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "本体校验通过", map[string]interface{}{
				"valid":         true,
				"schema_sha256": sha,
				"canonical":     json.RawMessage(canonical),
			})
			return
		}

		rest := strings.TrimPrefix(trimmed, "/api/v1/admin/ontologies/")
		if rest == "" || strings.HasPrefix(rest, "/") {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		if strings.HasSuffix(rest, "/bind") {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			profileID := strings.TrimSuffix(rest, "/bind")
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ontology_bind_rejected", profileID)
			if !ok {
				return
			}
			var payload ontologyBindPayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			kbItem, err := store.BindOntologyProfileToKB(r.Context(), adminstore.BindOntologyProfileInput{
				KBID:                 payload.KBID,
				ProfileID:            profileID,
				KBKind:               payload.KBKind,
				SourceKBIDs:          payload.SourceKBIDs,
				ExtractionPolicyJSON: resolveSchemaJSONString(payload.ExtractionPolicy, payload.ExtractionPolicyJS),
				ChunkingProfileJSON:  resolveSchemaJSONString(payload.ChunkingProfile, payload.ChunkingProfileJS),
				ActorID:              &actor.UserID,
			})
			if err != nil {
				writeOntologyError(w, err)
				return
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "ontology_profile_bound", "knowledge_base", kbItem.ID, "success", nil, map[string]interface{}{"profile_id": profileID, "kb_kind": payload.KBKind})
			WriteJSON(w, http.StatusOK, "本体绑定成功", map[string]interface{}{"knowledge_base": kbItem, "profile_id": profileID})
			return
		}

		profileID := rest
		switch r.Method {
		case http.MethodGet:
			if _, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:read", "ontology_read_rejected", profileID); !ok {
				return
			}
			rec, err := store.GetOntologyProfile(r.Context(), profileID)
			if err != nil {
				writeOntologyError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "获取本体配置成功", map[string]interface{}{"profile": rec})
		case http.MethodPut:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ontology_write_rejected", profileID)
			if !ok {
				return
			}
			var payload ontologyUpdatePayload
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			var schemaPtr *string
			if len(payload.Schema) > 0 && strings.TrimSpace(string(payload.Schema)) != "null" {
				s := string(payload.Schema)
				schemaPtr = &s
			} else if payload.SchemaJSON != nil {
				schemaPtr = payload.SchemaJSON
			}
			rec, err := store.UpdateOntologyProfile(r.Context(), profileID, adminstore.UpdateOntologyProfileInput{
				Name:        payload.Name,
				Version:     payload.Version,
				Description: payload.Description,
				SchemaJSON:  schemaPtr,
				ActorID:     &actor.UserID,
			})
			if err != nil {
				writeOntologyError(w, err)
				return
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "ontology_profile_updated", "ontology_profile", rec.ProfileID, "success", nil, map[string]interface{}{"name": rec.Name, "version": rec.Version, "sha256": rec.SchemaSHA256})
			WriteJSON(w, http.StatusOK, "更新本体配置成功", map[string]interface{}{"profile": rec})
		case http.MethodDelete:
			actor, ok := authorizeModelConfigRequest(w, r, cfg, logger, authzStore, modelStore, rawStore, "config:write", "ontology_delete_rejected", profileID)
			if !ok {
				return
			}
			if err := store.SoftDeleteOntologyProfile(r.Context(), profileID); err != nil {
				writeOntologyError(w, err)
				return
			}
			emitDeveloperPortalAudit(r.Context(), r, rawStore, actor, "ontology_profile_deleted", "ontology_profile", profileID, "success", nil, map[string]interface{}{})
			WriteJSON(w, http.StatusOK, "删除本体配置成功", map[string]interface{}{"profile_id": profileID})
		default:
			WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
		}
	})
}
