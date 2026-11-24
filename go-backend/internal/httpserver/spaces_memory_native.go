package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/config"
)

type stage22SpacesStore interface {
	CreateSharedSpace(ctx context.Context, input adminstore.CreateSharedSpaceInput) (adminstore.SharedSpaceRecord, error)
	ListUserSharedSpaces(ctx context.Context, userID int) ([]adminstore.SharedSpaceRecord, error)
	GetSharedSpaceDetail(ctx context.Context, spaceUID string, userID int) (adminstore.SharedSpaceDetail, error)
	CreateSpaceInvite(ctx context.Context, input adminstore.CreateSpaceInviteInput) (adminstore.SpaceInviteRecord, string, error)
	ListSpaceInvites(ctx context.Context, spaceUID string, actorUserID int) ([]adminstore.SpaceInviteRecord, error)
	RevokeSpaceInvite(ctx context.Context, spaceUID string, inviteUID string, actorUserID int) error
	RedeemSpaceInvite(ctx context.Context, userID int, userSubject string, rawInviteCode string) (adminstore.SharedSpaceRecord, error)
	RevokeSpaceMember(ctx context.Context, spaceUID string, targetUserID int, actorUserID int) error
	AddSpaceResource(ctx context.Context, input adminstore.AddSpaceResourceInput) (adminstore.SpaceResourceRecord, error)
	RemoveSpaceResource(ctx context.Context, spaceUID string, resourceUID string, actorUserID int) error
}

type stage22MemoryStore interface {
	CreateUserMemory(ctx context.Context, input adminstore.CreateUserMemoryInput) (adminstore.UserMemoryRecord, error)
	ListUserMemories(ctx context.Context, userID int, filter adminstore.UserMemoryFilter) ([]adminstore.UserMemoryRecord, error)
	GetUserMemory(ctx context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error)
	UpdateUserMemory(ctx context.Context, userID int, memoryUID string, input adminstore.UpdateUserMemoryInput) (adminstore.UserMemoryRecord, error)
	ApproveUserMemory(ctx context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error)
	ArchiveUserMemory(ctx context.Context, userID int, memoryUID string) (adminstore.UserMemoryRecord, error)
	SoftDeleteUserMemory(ctx context.Context, userID int, memoryUID string) error
	ExportUserMemories(ctx context.Context, userID int) ([]adminstore.UserMemoryRecord, error)
}

var (
	_ stage22SpacesStore = (*adminstore.Client)(nil)
	_ stage22MemoryStore = (*adminstore.Client)(nil)
)

func asStage22SpacesStore(store interface{}) stage22SpacesStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage22SpacesStore)
	return typed
}

func asStage22MemoryStore(store interface{}) stage22MemoryStore {
	if c, ok := store.(*adminstore.Client); ok && c == nil {
		return nil
	}
	typed, _ := store.(stage22MemoryStore)
	return typed
}

func writeStage22StoreError(w http.ResponseWriter, err error) {
	var valErr *adminstore.Stage22ValidationError
	switch {
	case errors.As(err, &valErr) && valErr != nil:
		WriteJSON(w, http.StatusBadRequest, valErr.Message, map[string]string{"error_code": valErr.Code})
	case errors.Is(err, adminstore.ErrOpsWriteFrozen):
		WriteJSON(w, http.StatusServiceUnavailable, "系统处于写冻结保护状态", map[string]string{"error_code": "WRITE_FROZEN"})
	case errors.Is(err, adminstore.ErrSpaceNotFound):
		WriteJSON(w, http.StatusNotFound, "协作空间不存在", map[string]string{"error_code": "SPACE_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrSpaceConflict):
		WriteJSON(w, http.StatusConflict, "同名协作空间已存在", map[string]string{"error_code": "SPACE_CONFLICT"})
	case errors.Is(err, adminstore.ErrSpaceAccessDenied), errors.Is(err, adminstore.ErrSpaceOwnerRequired):
		WriteJSON(w, http.StatusForbidden, "无权操作该协作空间", map[string]string{"error_code": "SPACE_ACCESS_DENIED"})
	case errors.Is(err, adminstore.ErrInviteNotFound):
		WriteJSON(w, http.StatusNotFound, "邀请码不存在或已撤销", map[string]string{"error_code": "INVITE_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrInviteInvalid):
		WriteJSON(w, http.StatusBadRequest, "邀请码无效", map[string]string{"error_code": "INVITE_INVALID"})
	case errors.Is(err, adminstore.ErrInviteExpired):
		WriteJSON(w, http.StatusGone, "邀请码已过期", map[string]string{"error_code": "INVITE_EXPIRED"})
	case errors.Is(err, adminstore.ErrInviteExhausted):
		WriteJSON(w, http.StatusConflict, "邀请码使用次数已达上限", map[string]string{"error_code": "INVITE_EXHAUSTED"})
	case errors.Is(err, adminstore.ErrInviteRevoked):
		WriteJSON(w, http.StatusGone, "邀请码已被撤销", map[string]string{"error_code": "INVITE_REVOKED"})
	case errors.Is(err, adminstore.ErrCannotRevokeOwner):
		WriteJSON(w, http.StatusConflict, "不能移除空间创建者", map[string]string{"error_code": "CANNOT_REVOKE_OWNER"})
	case errors.Is(err, adminstore.ErrSpaceMemberNotFound):
		WriteJSON(w, http.StatusNotFound, "空间成员不存在", map[string]string{"error_code": "SPACE_MEMBER_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrSpaceResourceNotFound):
		WriteJSON(w, http.StatusNotFound, "共享资源不存在", map[string]string{"error_code": "SPACE_RESOURCE_NOT_FOUND"})
	case errors.Is(err, adminstore.ErrSpaceResourceConflict):
		WriteJSON(w, http.StatusConflict, "该资源已共享到当前空间", map[string]string{"error_code": "SPACE_RESOURCE_CONFLICT"})
	case errors.Is(err, adminstore.ErrMemoryNotFound):
		WriteJSON(w, http.StatusNotFound, "记忆条目不存在", map[string]string{"error_code": "MEMORY_NOT_FOUND"})
	default:
		WriteJSON(w, http.StatusInternalServerError, "操作失败", map[string]string{"error_code": "INTERNAL_ERROR"})
	}
}

type createSpacePayload struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

type joinSpacePayload struct {
	Code string `json:"code"`
}

type createSpaceInvitePayload struct {
	Role           string `json:"role,omitempty"`
	MaxUses        int    `json:"max_uses,omitempty"`
	ExpiresInHours *int   `json:"expires_in_hours,omitempty"`
}

type addSpaceResourcePayload struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	AccessLevel  string `json:"access_level,omitempty"`
}

func buildStage22SpacesHandler(
	guard businessPermissionGuard,
	store stage22SpacesStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "协作空间服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		caller, okCaller := resolveStage21Caller(w, r, guard, rawStore, "space_access_rejected", "shared_space")
		if !okCaller {
			return
		}

		trimmed := strings.TrimRight(r.URL.Path, "/")
		if trimmed == "/api/v1/spaces" {
			switch r.Method {
			case http.MethodGet:
				items, err := store.ListUserSharedSpaces(r.Context(), caller.UserID)
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取协作空间列表成功", map[string]interface{}{"items": items})
			case http.MethodPost:
				var payload createSpacePayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rec, err := store.CreateSharedSpace(r.Context(), adminstore.CreateSharedSpaceInput{
					Name:         payload.Name,
					Description:  payload.Description,
					OwnerUserID:  caller.UserID,
					OwnerSubject: caller.Subject,
				})
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "shared_space_created", "shared_space", rec.SpaceUID, "success", nil, map[string]interface{}{"name": rec.Name})
				WriteJSON(w, http.StatusCreated, "创建协作空间成功", map[string]interface{}{"space": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		if trimmed == "/api/v1/spaces/join" {
			if r.Method != http.MethodPost {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			var payload joinSpacePayload
			if err := decodeStage21JSON(r, &payload); err != nil {
				WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
				return
			}
			sp, err := store.RedeemSpaceInvite(r.Context(), caller.UserID, caller.Subject, payload.Code)
			if err != nil {
				errStr := err.Error()
				emitStage21Audit(r, rawStore, caller, "space_invite_redeem_failed", "shared_space", "join", "rejected", &errStr, nil, payload.Code)
				writeStage22StoreError(w, err)
				return
			}
			emitStage21Audit(r, rawStore, caller, "space_invite_redeemed", "shared_space", sp.SpaceUID, "success", nil, map[string]interface{}{"role": sp.MemberRole, "grant_version": sp.GrantVersion}, payload.Code)
			WriteJSON(w, http.StatusOK, "加入协作空间成功", map[string]interface{}{"space": sp})
			return
		}

		rest := strings.TrimPrefix(trimmed, "/api/v1/spaces/")
		if rest == "" || strings.Contains(rest, "..") || strings.Contains(rest, `\`) {
			WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		parts := strings.Split(rest, "/")
		spaceUID := parts[0]

		if len(parts) == 1 {
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			detail, err := store.GetSharedSpaceDetail(r.Context(), spaceUID, caller.UserID)
			if err != nil {
				writeStage22StoreError(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, "获取协作空间详情成功", detail)
			return
		}

		switch parts[1] {
		case "invites":
			if len(parts) == 2 {
				switch r.Method {
				case http.MethodGet:
					items, err := store.ListSpaceInvites(r.Context(), spaceUID, caller.UserID)
					if err != nil {
						writeStage22StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取邀请码列表成功", map[string]interface{}{"items": items})
				case http.MethodPost:
					var payload createSpaceInvitePayload
					if err := decodeStage21OptionalJSON(r, &payload); err != nil {
						WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
						return
					}
					var expPtr *time.Time
					if payload.ExpiresInHours != nil && *payload.ExpiresInHours > 0 {
						t := time.Now().UTC().Add(time.Duration(*payload.ExpiresInHours) * time.Hour)
						expPtr = &t
					}
					inv, plainCode, err := store.CreateSpaceInvite(r.Context(), adminstore.CreateSpaceInviteInput{
						SpaceUID:  spaceUID,
						Role:      payload.Role,
						MaxUses:   payload.MaxUses,
						ExpiresAt: expPtr,
						ActorID:   caller.UserID,
					})
					if err != nil {
						writeStage22StoreError(w, err)
						return
					}
					emitStage21Audit(r, rawStore, caller, "space_invite_created", "space_invite", inv.InviteUID, "success", nil, map[string]interface{}{"space_uid": spaceUID, "code_prefix": inv.CodePrefix, "role": inv.Role}, plainCode)
					WriteJSON(w, http.StatusCreated, "已生成协作空间邀请码，请立即复制保存", map[string]interface{}{
						"invite":      inv,
						"invite_code": plainCode,
					})
				default:
					WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				}
				return
			}
			if len(parts) == 4 && parts[3] == "revoke" && r.Method == http.MethodPost {
				if err := store.RevokeSpaceInvite(r.Context(), spaceUID, parts[2], caller.UserID); err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "space_invite_revoked", "space_invite", parts[2], "success", nil, map[string]interface{}{"space_uid": spaceUID})
				WriteJSON(w, http.StatusOK, "邀请码已撤销", map[string]interface{}{"invite_uid": parts[2], "revoked": true})
				return
			}
		case "members":
			if len(parts) == 2 && r.Method == http.MethodGet {
				detail, err := store.GetSharedSpaceDetail(r.Context(), spaceUID, caller.UserID)
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取成员列表成功", map[string]interface{}{"items": detail.Members})
				return
			}
			if len(parts) == 4 && parts[3] == "revoke" && r.Method == http.MethodPost {
				targetUID, pErr := strconv.Atoi(parts[2])
				if pErr != nil || targetUID < 1 {
					WriteJSON(w, http.StatusBadRequest, "无效的成员 ID", map[string]string{"error_code": "INVALID_USER_ID"})
					return
				}
				if err := store.RevokeSpaceMember(r.Context(), spaceUID, targetUID, caller.UserID); err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "space_member_revoked", "space_member", parts[2], "success", nil, map[string]interface{}{"space_uid": spaceUID, "revoked_user_id": targetUID})
				WriteJSON(w, http.StatusOK, "成员访问权限已立即收回", map[string]interface{}{"space_uid": spaceUID, "user_id": targetUID, "revoked": true})
				return
			}
		case "resources":
			if len(parts) == 2 {
				switch r.Method {
				case http.MethodGet:
					detail, err := store.GetSharedSpaceDetail(r.Context(), spaceUID, caller.UserID)
					if err != nil {
						writeStage22StoreError(w, err)
						return
					}
					WriteJSON(w, http.StatusOK, "获取共享资源成功", map[string]interface{}{"items": detail.Resources})
				case http.MethodPost:
					var payload addSpaceResourcePayload
					if err := decodeStage21JSON(r, &payload); err != nil {
						WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
						return
					}
					rec, err := store.AddSpaceResource(r.Context(), adminstore.AddSpaceResourceInput{
						SpaceUID:     spaceUID,
						ResourceType: payload.ResourceType,
						ResourceID:   payload.ResourceID,
						AccessLevel:  payload.AccessLevel,
						ActorID:      caller.UserID,
					})
					if err != nil {
						writeStage22StoreError(w, err)
						return
					}
					emitStage21Audit(r, rawStore, caller, "space_resource_shared", "space_resource", rec.ResourceUID, "success", nil, map[string]interface{}{"space_uid": spaceUID, "resource_type": rec.ResourceType, "resource_id": rec.ResourceID})
					WriteJSON(w, http.StatusCreated, "已共享资源到协作空间", map[string]interface{}{"resource": rec})
				default:
					WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				}
				return
			}
			if len(parts) == 3 && r.Method == http.MethodDelete {
				if err := store.RemoveSpaceResource(r.Context(), spaceUID, parts[2], caller.UserID); err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "space_resource_removed", "space_resource", parts[2], "success", nil, map[string]interface{}{"space_uid": spaceUID})
				WriteJSON(w, http.StatusOK, "已取消共享资源", map[string]interface{}{"resource_uid": parts[2], "deleted": true})
				return
			}
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	}))
}

type createMemoryPayload struct {
	KBID        *string `json:"kb_id,omitempty"`
	SessionUID  *string `json:"session_uid,omitempty"`
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Confidence  *int    `json:"confidence,omitempty"`
	Source      string  `json:"source,omitempty"`
	AutoApprove bool    `json:"auto_approve,omitempty"`
}

type updateMemoryPayload struct {
	Category   *string `json:"category,omitempty"`
	Title      *string `json:"title,omitempty"`
	Content    *string `json:"content,omitempty"`
	Confidence *int    `json:"confidence,omitempty"`
}

func buildStage22MemoriesHandler(
	guard businessPermissionGuard,
	store stage22MemoryStore,
	rawStore interface{},
) http.HandlerFunc {
	return withRouteOwner("go-native", guard.wrap("qa:ask", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if store == nil {
			WriteJSON(w, http.StatusServiceUnavailable, "记忆存储不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
			return
		}
		caller, okCaller := resolveStage21Caller(w, r, guard, rawStore, "memory_access_rejected", "user_memory")
		if !okCaller {
			return
		}

		trimmed := strings.TrimRight(r.URL.Path, "/")
		if trimmed == "/api/v1/memories:export" {
			if r.Method != http.MethodGet {
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
				return
			}
			memories, err := store.ExportUserMemories(r.Context(), caller.UserID)
			if err != nil {
				writeStage22StoreError(w, err)
				return
			}
			bundle := map[string]interface{}{
				"schema_version": "graphinsight-memories/v1",
				"exported_at":    time.Now().UTC().Format(time.RFC3339),
				"user_id":        caller.UserID,
				"count":          len(memories),
				"memories":       memories,
			}
			rawJSON, err := json.MarshalIndent(bundle, "", "  ")
			if err != nil {
				WriteJSON(w, http.StatusInternalServerError, "导出失败", map[string]string{"error_code": "EXPORT_FAILED"})
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Content-Disposition", `attachment; filename="graphinsight-memories.json"`)
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(rawJSON)
			emitStage21Audit(r, rawStore, caller, "user_memories_exported", "user_memory", "export", "success", nil, map[string]interface{}{"count": len(memories)})
			return
		}

		if trimmed == "/api/v1/memories" {
			switch r.Method {
			case http.MethodGet:
				q := r.URL.Query()
				items, err := store.ListUserMemories(r.Context(), caller.UserID, adminstore.UserMemoryFilter{
					Category: strings.TrimSpace(q.Get("category")),
					Status:   strings.TrimSpace(q.Get("status")),
					KBID:     strings.TrimSpace(q.Get("kb_id")),
				})
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取个人记忆列表成功", map[string]interface{}{"items": items})
			case http.MethodPost:
				var payload createMemoryPayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rec, err := store.CreateUserMemory(r.Context(), adminstore.CreateUserMemoryInput{
					UserID:      caller.UserID,
					UserSubject: caller.Subject,
					KBID:        payload.KBID,
					SessionUID:  payload.SessionUID,
					Category:    payload.Category,
					Title:       payload.Title,
					Content:     payload.Content,
					Confidence:  payload.Confidence,
					Source:      payload.Source,
					AutoApprove: payload.AutoApprove,
				})
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "user_memory_created", "user_memory", rec.MemoryUID, "success", nil, map[string]interface{}{"category": rec.Category, "status": rec.Status})
				WriteJSON(w, http.StatusCreated, "创建个人记忆成功", map[string]interface{}{"memory": rec})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		rest := strings.TrimPrefix(trimmed, "/api/v1/memories/")
		if rest == "" || strings.Contains(rest, "..") || strings.Contains(rest, `\`) {
			WriteJSON(w, http.StatusNotFound, "记忆条目不存在", map[string]string{"error_code": "NOT_FOUND"})
			return
		}
		parts := strings.Split(rest, "/")
		memUID := parts[0]

		if len(parts) == 2 && r.Method == http.MethodPost {
			switch parts[1] {
			case "approve":
				rec, err := store.ApproveUserMemory(r.Context(), caller.UserID, memUID)
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "user_memory_approved", "user_memory", rec.MemoryUID, "success", nil, nil)
				WriteJSON(w, http.StatusOK, "已确认启用记忆条目", map[string]interface{}{"memory": rec})
				return
			case "archive":
				rec, err := store.ArchiveUserMemory(r.Context(), caller.UserID, memUID)
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "user_memory_archived", "user_memory", rec.MemoryUID, "success", nil, nil)
				WriteJSON(w, http.StatusOK, "已归档记忆条目", map[string]interface{}{"memory": rec})
				return
			}
		}

		if len(parts) == 1 {
			switch r.Method {
			case http.MethodGet:
				rec, err := store.GetUserMemory(r.Context(), caller.UserID, memUID)
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				WriteJSON(w, http.StatusOK, "获取记忆详情成功", map[string]interface{}{"memory": rec})
			case http.MethodPut:
				var payload updateMemoryPayload
				if err := decodeStage21JSON(r, &payload); err != nil {
					WriteJSON(w, http.StatusBadRequest, "请求参数无效", map[string]string{"error_code": "INVALID_BODY"})
					return
				}
				rec, err := store.UpdateUserMemory(r.Context(), caller.UserID, memUID, adminstore.UpdateUserMemoryInput{
					Category:   payload.Category,
					Title:      payload.Title,
					Content:    payload.Content,
					Confidence: payload.Confidence,
				})
				if err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "user_memory_updated", "user_memory", rec.MemoryUID, "success", nil, nil)
				WriteJSON(w, http.StatusOK, "更新记忆条目成功", map[string]interface{}{"memory": rec})
			case http.MethodDelete:
				if err := store.SoftDeleteUserMemory(r.Context(), caller.UserID, memUID); err != nil {
					writeStage22StoreError(w, err)
					return
				}
				emitStage21Audit(r, rawStore, caller, "user_memory_deleted", "user_memory", memUID, "success", nil, nil)
				WriteJSON(w, http.StatusOK, "删除记忆条目成功", map[string]interface{}{"memory_uid": memUID, "deleted": true})
			default:
				WriteJSON(w, http.StatusMethodNotAllowed, "不支持的请求方法", map[string]string{"error_code": "METHOD_NOT_ALLOWED"})
			}
			return
		}

		WriteJSON(w, http.StatusNotFound, "资源不存在", map[string]string{"error_code": "NOT_FOUND"})
	}))
}

func registerNativeStage22Routes(
	mux *http.ServeMux,
	cfg config.Config,
	logger *slog.Logger,
	guard businessPermissionGuard,
	rawStore interface{},
) {
	if mux == nil {
		return
	}
	stage22Mux := http.NewServeMux()
	spacesHandler := buildStage22SpacesHandler(guard, asStage22SpacesStore(rawStore), rawStore)
	memoriesHandler := buildStage22MemoriesHandler(guard, asStage22MemoryStore(rawStore), rawStore)

	stage22Mux.HandleFunc("/api/v1/spaces", spacesHandler)
	stage22Mux.HandleFunc("/api/v1/spaces/", spacesHandler)
	stage22Mux.HandleFunc("/api/v1/memories", memoriesHandler)
	stage22Mux.HandleFunc("/api/v1/memories/", memoriesHandler)
	stage22Mux.HandleFunc("/api/v1/memories:export", memoriesHandler)

	guarded := OpsWriteFreezeGuard(cfg, rawStore, logger, stage22Mux)
	mux.Handle("/api/v1/spaces", guarded)
	mux.Handle("/api/v1/spaces/", guarded)
	mux.Handle("/api/v1/memories", guarded)
	mux.Handle("/api/v1/memories/", guarded)
	mux.Handle("/api/v1/memories:export", guarded)
}
