package httpserver

// 业务面 KB 目录（M4-R1 步骤 3，前端调用方迁移）：
//
//	GET /api/knowledge-bases — 返回"当前用户可访问的 active 知识库"，供 workspace
//	KB 选择器填充可选集合。
//
// 门控设计（与 kb-scoped 资源路由的两阶段鉴权不同）：目录本身没有单一 kb 作用域，
// 不能走 guard.wrap（空 scope 下 tenant/project 绑定会在第一阶段 CheckPermission 被
// scope_mismatch 拒绝，项目级授权用户永远进不来）。语义上"有任一作用域的 graph:read
// 绑定即可看到该作用域下的 KB"，因此门控收敛为：
//  1. 必须携带合法 JWT（401 INVALID_TOKEN / TOKEN_EXPIRED 与 guard 口径一致）；
//  2. 授权集合由 AuthorizedKBIDs(subject, "graph:read") 解析（global→全量哨兵、
//     tenant/project→目录反查、kb→显式集合、无任何 graph:read 绑定→空集合）；
//  3. 按已解析集合取 active KB 行；集合为空则 items 为空——不放大授权。
// 本端点绝不返回未授权 KB，也不接受调用方传入的 tenant/project/kb 过滤参数。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"strings"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
)

const workspaceKnowledgeBasesRoute = "/api/knowledge-bases"

// workspaceKBStore 是 KB 业务目录所需的最小存储接口；由 adminstore.Client 实现。
// 独立定义避免扩大 adminKBStore（控制面 CRUD）既有测试 fake 的契约面。
type workspaceKBStore interface {
	AuthorizedKBIDs(ctx context.Context, subject string, permissions ...string) ([]string, bool, error)
	ListAuthorizedKnowledgeBases(ctx context.Context, kbIDs []string, allKBs bool) ([]adminstore.KnowledgeBaseItem, error)
}

type workspaceKBAuthVersionStore interface {
	AuthorizedKBIDsWithAuthVersion(ctx context.Context, subject string, check adminstore.AuthVersionCheck, permissions ...string) ([]string, bool, error)
	ListAuthorizedKnowledgeBases(ctx context.Context, kbIDs []string, allKBs bool) ([]adminstore.KnowledgeBaseItem, error)
}

func asWorkspaceKBStore(store interface{}) workspaceKBStore {
	typed, _ := store.(workspaceKBStore)
	return typed
}

// 编译期保证 adminstore.Client 满足业务目录存储接口。
var _ workspaceKBStore = (*adminstore.Client)(nil)
var _ workspaceKBAuthVersionStore = (*adminstore.Client)(nil)

type workspaceKnowledgeBaseItem struct {
	KBID      string `json:"kb_id"`
	Name      string `json:"name"`
	TenantID  string `json:"tenant_id"`
	ProjectID string `json:"project_id"`
	Status    string `json:"status"`
}

type workspaceKnowledgeBasesData struct {
	Items []workspaceKnowledgeBaseItem `json:"items"`
}

// buildWorkspaceKnowledgeBasesHandler GET /api/knowledge-bases（业务面，graph:read 集合）。
// graphReadPermission 与 guard 第一阶段使用的权限码一致，便于审计与后续口径调整。
func buildWorkspaceKnowledgeBasesHandler(
	logger *slog.Logger,
	guard businessPermissionGuard,
	kbStore workspaceKBStore,
) http.HandlerFunc {
	const graphReadPermission = "graph:read"
	return withRouteOwner("go-native", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			WriteJSON(w, http.StatusMethodNotAllowed, "Method not allowed", nil)
			return
		}
		token, hasToken := extractBearerToken(r.Header.Get("Authorization"))
		if !hasToken {
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "缺少认证凭证", map[string]interface{}{
				"error_code": "UNAUTHORIZED",
			})
			return
		}
		claims, err := newAdminJWTVerifier(guard.cfg.AdminSecretKey).verify(token)
		if err != nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			errorCode := "INVALID_TOKEN"
			if errors.Is(err, errAdminJWTExpired) {
				errorCode = "TOKEN_EXPIRED"
			}
			WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]interface{}{
				"error_code": errorCode,
			})
			return
		}
		if guard.cfg.AuthVersionEnforce && !claims.HasAuthVersion {
			w.Header().Set("WWW-Authenticate", "Bearer")
			WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]interface{}{
				"error_code": "TOKEN_REVOKED",
			})
			return
		}
		if kbStore == nil {
			logger.Error("workspace kb catalog store unavailable", "route", workspaceKnowledgeBasesRoute)
			WriteJSON(w, http.StatusServiceUnavailable, "知识库目录服务不可用", map[string]interface{}{
				"error_code": "KB_CATALOG_UNAVAILABLE",
			})
			return
		}
		check := claims.authVersionCheck(guard.cfg.AuthVersionEnforce)
		var kbIDs []string
		var allKBs bool
		if check.Active() {
			vStore, ok := kbStore.(workspaceKBAuthVersionStore)
			if !ok {
				WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
					"error_code": "AUTHZ_UNAVAILABLE",
				})
				return
			}
			kbIDs, allKBs, err = vStore.AuthorizedKBIDsWithAuthVersion(r.Context(), claims.Subject, check, graphReadPermission)
		} else {
			kbIDs, allKBs, err = kbStore.AuthorizedKBIDs(r.Context(), claims.Subject, graphReadPermission)
		}
		if err != nil {
			if errors.Is(err, authz.ErrTokenRevoked) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				WriteJSON(w, http.StatusUnauthorized, "Token 已失效，请重新登录", map[string]interface{}{
					"error_code": "TOKEN_REVOKED",
				})
				return
			}
			if errors.Is(err, authz.ErrUnauthorized) {
				w.Header().Set("WWW-Authenticate", "Bearer")
				WriteJSON(w, http.StatusUnauthorized, "Token 已过期或无效", map[string]interface{}{
					"error_code": "INVALID_TOKEN",
				})
				return
			}
			logger.Error("workspace kb catalog authorization failed",
				"route", workspaceKnowledgeBasesRoute,
				"permission", graphReadPermission,
				"error", err.Error(),
			)
			WriteJSON(w, http.StatusServiceUnavailable, "授权服务不可用", map[string]interface{}{
				"error_code": "AUTHZ_UNAVAILABLE",
			})
			return
		}
		items, err := kbStore.ListAuthorizedKnowledgeBases(r.Context(), kbIDs, allKBs)
		if err != nil {
			logger.Error("workspace kb catalog list failed",
				"route", workspaceKnowledgeBasesRoute,
				"all_kbs", allKBs,
				"error", err.Error(),
			)
			WriteJSON(w, http.StatusServiceUnavailable, "知识库目录不可用", map[string]interface{}{
				"error_code": "KB_CATALOG_UNAVAILABLE",
			})
			return
		}
		data := workspaceKnowledgeBasesData{Items: make([]workspaceKnowledgeBaseItem, 0, len(items))}
		for _, item := range items {
			data.Items = append(data.Items, workspaceKnowledgeBaseItem{
				KBID:      item.ID,
				Name:      item.Name,
				TenantID:  item.TenantID,
				ProjectID: item.ProjectID,
				Status:    item.Status,
			})
		}
		WriteJSON(w, http.StatusOK, "ok", data)
	})
}


var allowedKBParserAdapters = map[string]struct{}{
	"native":       {},
	"docreader":    {},
	"mineru":       {},
	"markitdown":   {},
	"paddleocr_vl": {},
	"simple":       {},
	"vlm_ocr":      {},
	"asr":          {},
}

func parseProfileInt(raw interface{}) (int, bool, error) {
	if raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case int:
		return v, true, nil
	case int64:
		return int(v), true, nil
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || math.Trunc(v) != v {
			return 0, true, errors.New("chunk size must be an integer")
		}
		return int(v), true, nil
	default:
		return 0, true, errors.New("chunk size must be an integer")
	}
}

// ValidateKBParserRoutingConfig validates optional KB parser_profile routing adapters and parent-child chunk sizes.
func ValidateKBParserRoutingConfig(profile map[string]interface{}) error {
	if len(profile) == 0 {
		return nil
	}
	for _, key := range []string{"parser", "default_parser"} {
		if raw, exists := profile[key]; exists && raw != nil {
			s, ok := raw.(string)
			if !ok {
				return fmt.Errorf("%s must be a string", key)
			}
			adapter := strings.ToLower(strings.TrimSpace(s))
			if adapter == "" {
				return fmt.Errorf("%s cannot be empty", key)
			}
			if _, valid := allowedKBParserAdapters[adapter]; !valid {
				return fmt.Errorf("unsupported parser adapter %q in %s", adapter, key)
			}
		}
	}
	if rawExt, exists := profile["extension_parsers"]; exists && rawExt != nil {
		extMap, ok := rawExt.(map[string]interface{})
		if !ok {
			if strMap, ok2 := rawExt.(map[string]string); ok2 {
				extMap = make(map[string]interface{}, len(strMap))
				for k, v := range strMap {
					extMap[k] = v
				}
			} else {
				return errors.New("extension_parsers must be an object")
			}
		}
		for ext, val := range extMap {
			s, ok := val.(string)
			if !ok {
				return fmt.Errorf("extension_parsers[%q] must be a string", ext)
			}
			adapter := strings.ToLower(strings.TrimSpace(s))
			if _, valid := allowedKBParserAdapters[adapter]; !valid {
				return fmt.Errorf("unsupported parser adapter %q for extension %q", adapter, ext)
			}
		}
	}

	parentSize, hasParent, err := parseProfileInt(profile["parent_chunk_size"])
	if err != nil {
		return err
	}
	childSize, hasChild, err := parseProfileInt(profile["child_chunk_size"])
	if err != nil {
		return err
	}
	overlap, hasOverlap, err := parseProfileInt(profile["chunk_overlap"])
	if err != nil {
		return err
	}
	if hasParent && parentSize <= 0 {
		return errors.New("parent_chunk_size must be positive")
	}
	if hasChild && childSize <= 0 {
		return errors.New("child_chunk_size must be positive")
	}
	if hasParent && !hasChild {
		childSize = 320
	}
	if hasChild && !hasParent {
		parentSize = 1200
	}
	if (hasParent || hasChild) && parentSize <= childSize {
		return errors.New("parent_chunk_size must be greater than child_chunk_size")
	}
	if hasOverlap {
		effectiveChild := childSize
		if !hasChild && !hasParent {
			effectiveChild = 320
		}
		if overlap < 0 || overlap >= effectiveChild {
			return errors.New("chunk_overlap must satisfy 0 <= chunk_overlap < child_chunk_size")
		}
	}
	return nil
}
