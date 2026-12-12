package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type ConfigAuditContext struct {
	EventID     string
	TraceID     *string
	Subject     *string
	AuthVersion *int64
}

func configAuditMetadata(meta ConfigAuditContext, reqTrace *string, defaultPrefix string) (string, *string, *string, *int64) {
	evID := strings.TrimSpace(meta.EventID)
	if evID == "" {
		evID = defaultPrefix + randomAuditHex16()
	}
	tr := meta.TraceID
	if tr == nil || strings.TrimSpace(*tr) == "" {
		tr = reqTrace
	}
	return evID, tr, meta.Subject, meta.AuthVersion
}

func (c *Client) CreateConfigWithAudit(ctx context.Context, req ConfigMutationRequest, meta ConfigAuditContext) (ConfigItem, error) {
	if c == nil || c.db == nil {
		return ConfigItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ConfigItem{}, err
	}
	req.Category = strings.TrimSpace(req.Category)
	req.Key = strings.TrimSpace(req.Key)
	if req.Category == "" || req.Key == "" {
		return ConfigItem{}, fmt.Errorf("config category and key are required")
	}
	if isRetrievalModeTarget(req.Category, req.Key) {
		return ConfigItem{}, ErrRetrievalModeCASRequired
	}
	isSensitive := isSensitiveConfigKeyName(req.Key)
	if req.IsSensitive != nil {
		isSensitive = *req.IsSensitive
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ConfigItem{}, fmt.Errorf("begin audited config create tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	var existingID int
	if err := tx.QueryRowContext(ctx, `
		SELECT id FROM admin_configs WHERE category = $1 AND key = $2 LIMIT 1
	`, req.Category, req.Key).Scan(&existingID); err == nil {
		return ConfigItem{}, ErrConfigAlreadyExists
	} else if !errors.Is(err, sql.ErrNoRows) {
		return ConfigItem{}, fmt.Errorf("check existing admin config failed: %w", err)
	}

	item, err := createConfigInTransaction(ctx, tx, req)
	if err != nil {
		return ConfigItem{}, err
	}
	details := map[string]interface{}{
		"category":     req.Category,
		"key":          req.Key,
		"is_sensitive": isSensitive,
	}
	if err := insertConfigAuditLog(ctx, tx, "create", item.ID, req, c.Redactor().RedactDetails(details)); err != nil {
		return ConfigItem{}, err
	}

	evID, traceID, sub, av := configAuditMetadata(meta, req.TraceID, "cfg-create-")
	resID := fmt.Sprintf("%s/%s", req.Category, req.Key)
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          traceID,
		ActorID:          req.OperatorID,
		ActorSubject:     sub,
		ActorAuthVersion: av,
		ScopeType:        "global",
		TenantID:         req.TenantID,
		Action:           "config_created",
		Resource:         "config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ConfigItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConfigItem{}, fmt.Errorf("commit audited config create tx failed: %w", err)
	}
	return item, nil
}

func (c *Client) UpdateConfigWithAudit(ctx context.Context, req ConfigMutationRequest, meta ConfigAuditContext) (ConfigItem, error) {
	if c == nil || c.db == nil {
		return ConfigItem{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return ConfigItem{}, err
	}
	req.Category = strings.TrimSpace(req.Category)
	req.Key = strings.TrimSpace(req.Key)
	if req.Category == "" || req.Key == "" {
		return ConfigItem{}, ErrConfigNotFound
	}
	if isRetrievalModeTarget(req.Category, req.Key) {
		return ConfigItem{}, ErrRetrievalModeCASRequired
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return ConfigItem{}, fmt.Errorf("begin audited config update tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	row := tx.QueryRowContext(ctx, `
		UPDATE admin_configs
		SET
			value = $3,
			description = COALESCE($4, description),
			updated_by = $5,
			updated_at = NOW(),
			version = COALESCE(version, 1) + 1
		WHERE category = $1 AND key = $2
		RETURNING
			id, category, key, value, description, is_sensitive, is_encrypted, updated_by, updated_at, COALESCE(version, 1)
	`, req.Category, req.Key, req.Value, req.Description, req.OperatorID)
	item, err := scanConfigItem(row)
	action := "config_updated"
	logAction := "update"
	details := map[string]interface{}{
		"category": req.Category,
		"key":      req.Key,
	}
	if errors.Is(err, sql.ErrNoRows) {
		isSensitive := isSensitiveConfigKeyName(req.Key)
		req.IsSensitive = &isSensitive
		item, err = createConfigInTransaction(ctx, tx, req)
		if err != nil {
			return ConfigItem{}, err
		}
		action = "config_created"
		logAction = "create"
		details["is_sensitive"] = isSensitive
		details["auto_created"] = true
	} else if err != nil {
		return ConfigItem{}, fmt.Errorf("audited config update failed: %w", err)
	}

	if err := insertConfigAuditLog(ctx, tx, logAction, item.ID, req, c.Redactor().RedactDetails(details)); err != nil {
		return ConfigItem{}, err
	}
	evID, traceID, sub, av := configAuditMetadata(meta, req.TraceID, "cfg-upd-")
	resID := fmt.Sprintf("%s/%s", req.Category, req.Key)
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          traceID,
		ActorID:          req.OperatorID,
		ActorSubject:     sub,
		ActorAuthVersion: av,
		ScopeType:        "global",
		TenantID:         req.TenantID,
		Action:           action,
		Resource:         "config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return ConfigItem{}, err
	}
	if err := tx.Commit(); err != nil {
		return ConfigItem{}, fmt.Errorf("commit audited config update tx failed: %w", err)
	}
	return item, nil
}

func (c *Client) DeleteConfigWithAudit(ctx context.Context, req ConfigMutationRequest, meta ConfigAuditContext) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	req.Category = strings.TrimSpace(req.Category)
	req.Key = strings.TrimSpace(req.Key)
	if req.Category == "" || req.Key == "" {
		return ErrConfigNotFound
	}
	if isRetrievalModeTarget(req.Category, req.Key) {
		return ErrRetrievalModeCASRequired
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin audited config delete tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	var configID int
	if err := tx.QueryRowContext(ctx, `
		DELETE FROM admin_configs WHERE category = $1 AND key = $2 RETURNING id
	`, req.Category, req.Key).Scan(&configID); errors.Is(err, sql.ErrNoRows) {
		return ErrConfigNotFound
	} else if err != nil {
		return fmt.Errorf("audited config delete failed: %w", err)
	}
	details := map[string]interface{}{
		"category": req.Category,
		"key":      req.Key,
	}
	if err := insertConfigAuditLog(ctx, tx, "delete", configID, req, c.Redactor().RedactDetails(details)); err != nil {
		return err
	}
	evID, traceID, sub, av := configAuditMetadata(meta, req.TraceID, "cfg-del-")
	resID := fmt.Sprintf("%s/%s", req.Category, req.Key)
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          traceID,
		ActorID:          req.OperatorID,
		ActorSubject:     sub,
		ActorAuthVersion: av,
		ScopeType:        "global",
		TenantID:         req.TenantID,
		Action:           "config_deleted",
		Resource:         "config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit audited config delete tx failed: %w", err)
	}
	return nil
}

func (c *Client) BatchUpdateConfigsWithAudit(ctx context.Context, req ConfigBatchUpdateRequest, meta ConfigAuditContext) (int, error) {
	if c == nil || c.db == nil {
		return 0, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return 0, err
	}
	for _, item := range req.Items {
		if isRetrievalModeTarget(item.Category, item.Key) {
			return 0, ErrRetrievalModeCASRequired
		}
	}
	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("begin audited config batch tx failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	updatedCount := 0
	for _, item := range req.Items {
		category := strings.TrimSpace(item.Category)
		key := strings.TrimSpace(item.Key)
		if category == "" || key == "" {
			continue
		}
		result, err := tx.ExecContext(ctx, `
			UPDATE admin_configs
			SET value = $3, updated_by = $4, updated_at = NOW(), version = COALESCE(version, 1) + 1
			WHERE category = $1 AND key = $2
		`, category, key, item.Value, req.OperatorID)
		if err != nil {
			return 0, fmt.Errorf("audited batch update admin config failed: %w", err)
		}
		affected, err := result.RowsAffected()
		if err != nil {
			return 0, fmt.Errorf("read audited batch config rows affected failed: %w", err)
		}
		if affected > 0 {
			updatedCount++
			continue
		}
		isSensitive := isSensitiveConfigKeyName(key)
		if _, err := createConfigInTransaction(ctx, tx, ConfigMutationRequest{
			Category:    category,
			Key:         key,
			Value:       item.Value,
			IsSensitive: &isSensitive,
			OperatorID:  req.OperatorID,
		}); err != nil {
			return 0, err
		}
		updatedCount++
	}
	details := map[string]interface{}{
		"count": updatedCount,
		"total": len(req.Items),
	}
	if err := insertConfigAuditLog(ctx, tx, "batch_update", 0, ConfigMutationRequest{
		OperatorID: req.OperatorID,
		TenantID:   req.TenantID,
		TraceID:    req.TraceID,
		IPAddress:  req.IPAddress,
		UserAgent:  req.UserAgent,
	}, details); err != nil {
		return 0, err
	}
	evID, traceID, sub, av := configAuditMetadata(meta, req.TraceID, "cfg-batch-")
	resID := "batch"
	if _, err := c.RecordAuditEventTx(ctx, tx, AuditEventRequest{
		EventID:          evID,
		TraceID:          traceID,
		ActorID:          req.OperatorID,
		ActorSubject:     sub,
		ActorAuthVersion: av,
		ScopeType:        "global",
		TenantID:         req.TenantID,
		Action:           "config_batch_updated",
		Resource:         "config",
		ResourceID:       &resID,
		Outcome:          "success",
		SourcePlane:      "go_control",
		DeliveryMode:     "same_tx",
		Details:          details,
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit audited config batch tx failed: %w", err)
	}
	return updatedCount, nil
}
