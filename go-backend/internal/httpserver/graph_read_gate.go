package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
	"graphinsight/go-backend/internal/authz"
	"graphinsight/go-backend/internal/graph"
	"graphinsight/go-backend/internal/scope"
)

type adminReadSnapshotStore interface {
	OpenReadSnapshot(ctx context.Context, req adminstore.ReadSnapshotRequest) (adminstore.ReadSnapshot, error)
	VerifyReadSnapshotActive(ctx context.Context, snap adminstore.ReadSnapshot) error
	CloseReadSnapshot(ctx context.Context, snap adminstore.ReadSnapshot) error
}

func asAdminReadSnapshotStore(store interface{}) adminReadSnapshotStore {
	typed, _ := store.(adminReadSnapshotStore)
	return typed
}

var _ adminReadSnapshotStore = (*adminstore.Client)(nil)

type attributedGraphReadService interface {
	DiscoverAttributedSubgraph(ctx context.Context, kbID string) (graph.AttributedGraphSubgraph, error)
}

func writeReadSnapshotError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, adminstore.ErrAuthVersionRevoked), errors.Is(err, authz.ErrTokenRevoked):
		WriteJSON(w, http.StatusUnauthorized, "认证凭证已失效", map[string]string{"error_code": "TOKEN_REVOKED"})
	case errors.Is(err, adminstore.ErrDocumentTombstoned):
		WriteJSON(w, http.StatusNotFound, "知识库文档不存在", map[string]string{"error_code": scope.CodeKBNotFound})
	case errors.Is(err, adminstore.ErrSnapshotExpired), errors.Is(err, adminstore.ErrSnapshotPinLost):
		WriteJSON(w, http.StatusServiceUnavailable, "读取快照已过期或失效", map[string]string{"error_code": "SNAPSHOT_EXPIRED"})
	default:
		if logger != nil {
			logger.Error("read snapshot gate failed", "error", err.Error())
		}
		WriteJSON(w, http.StatusServiceUnavailable, "读取快照服务不可用", map[string]string{"error_code": "ADMIN_STORE_UNAVAILABLE"})
	}
}

func openGraphRouteReadSnapshot(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	guard businessPermissionGuard,
	snapshotStore adminReadSnapshotStore,
	kbID string,
) (adminstore.ReadSnapshot, bool) {
	opID, opAV, attrErr, attrOK := resolveJobOperatorAttribution(r, guard.cfg.AuthVersionEnforce)
	if !attrOK {
		WriteJSON(w, http.StatusUnauthorized, "认证凭证已失效", map[string]string{"error_code": attrErr})
		return adminstore.ReadSnapshot{}, false
	}
	readerID := fmt.Sprintf("go-graph:%s:%d", kbID, time.Now().UTC().UnixNano())
	if traceID := strings.TrimSpace(r.Header.Get(traceHeader)); traceID != "" {
		readerID = "go-graph:" + traceID
	}
	snap, err := snapshotStore.OpenReadSnapshot(r.Context(), adminstore.ReadSnapshotRequest{
		KBIDs:               []string{kbID},
		ReaderID:            readerID,
		TTL:                 30 * time.Second,
		OperatorID:          opID,
		ExpectedAuthVersion: opAV,
		RequireAuthVersion:  guard.cfg.AuthVersionEnforce,
	})
	if err != nil {
		writeReadSnapshotError(w, logger, err)
		return adminstore.ReadSnapshot{}, false
	}
	return snap, true
}

func closeGraphRouteReadSnapshot(logger *slog.Logger, snapshotStore adminReadSnapshotStore, snap adminstore.ReadSnapshot) {
	if snapshotStore == nil || len(snap.PinIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := snapshotStore.CloseReadSnapshot(ctx, snap); err != nil && logger != nil {
		logger.Warn("close graph read snapshot pins failed", "snapshot_id", snap.SnapshotID, "error", err.Error())
	}
}
