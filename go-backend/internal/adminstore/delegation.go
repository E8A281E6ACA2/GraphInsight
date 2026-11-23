package adminstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

)

type DelegationVerifyRequest struct {
	Plane                   string
	UID                     int64
	Sub                     string
	AuthVersion             int64
	Perm                    string
	KBIDs                   []string
	TenantID                string
	ProjectID               string
	ActorOriginUID          *int64
	JobID                   *int64
	Checkpoint              string
	TraceID                 string
	AuthVersionEnforce      bool
	SystemGovernanceEnabled bool
}

type DelegationVerifyResult struct {
	Valid          bool     `json:"valid"`
	ErrorCode      string   `json:"error_code"`
	Reason         string   `json:"reason"`
	Plane          string   `json:"plane"`
	UID            int64    `json:"uid,omitempty"`
	AuthVersion    int64    `json:"auth_version,omitempty"`
	EffectiveKBIDs []string `json:"effective_kb_ids"`
	ActorOriginUID *int64   `json:"actor_origin_uid,omitempty"`
	Checkpoint     string   `json:"checkpoint,omitempty"`
}

var allowlistedSystemPrincipals = map[string]struct{}{
	"system:go-control-plane": {},
	"system:python-capability": {},
	"system:python-worker": {},
	"system:maintenance": {},
}

var allowlistedSystemPermissions = map[string]struct{}{
	"system:cleanup:execute": {},
	"system:jobs:wake":       {},
	"system:docqa:health":    {},
}

func (c *Client) VerifyUserDelegation(ctx context.Context, req DelegationVerifyRequest) (DelegationVerifyResult, error) {
	if c == nil || c.db == nil {
		return DelegationVerifyResult{}, errors.New("admin store is not initialized")
	}

	plane := strings.ToLower(strings.TrimSpace(req.Plane))
	perm := strings.TrimSpace(req.Perm)
	sub := strings.TrimSpace(req.Sub)
	kbIDs := normalizedKBIDSet(req.KBIDs)
	if kbIDs == nil {
		kbIDs = []string{}
	}
	tenantFilter := strings.TrimSpace(req.TenantID)
	projectFilter := strings.TrimSpace(req.ProjectID)

	res := DelegationVerifyResult{
		Plane:          plane,
		EffectiveKBIDs: kbIDs,
		ActorOriginUID: req.ActorOriginUID,
		Checkpoint:     strings.TrimSpace(req.Checkpoint),
	}

	if perm == "" {
		res.ErrorCode = "PERMISSION_DENIED"
		res.Reason = "permission is required"
		return res, nil
	}

	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return DelegationVerifyResult{}, fmt.Errorf("begin delegation verify transaction failed: %w", err)
	}
	defer rollbackUnlessCommitted(tx)

	switch plane {
	case JobPlaneSystem:
		if !strings.HasPrefix(sub, "system:") {
			res.ErrorCode = "SUBJECT_MISMATCH"
			res.Reason = "system plane requires system: subject"
			return res, nil
		}
		if _, ok := allowlistedSystemPrincipals[sub]; !ok {
			res.ErrorCode = "SUBJECT_MISMATCH"
			res.Reason = "system principal not allowlisted"
			return res, nil
		}
		if _, ok := allowlistedSystemPermissions[perm]; !ok {
			res.ErrorCode = "PERMISSION_DENIED"
			res.Reason = "system permission not allowlisted"
			return res, nil
		}
		if !req.SystemGovernanceEnabled {
			res.ErrorCode = "SYSTEM_GOVERNANCE_REVOKED"
			res.Reason = "system governance execution disabled"
			return res, nil
		}
		for _, kbID := range kbIDs {
			_, kbErrCode, kbErr := inspectKnowledgeBaseScopeTx(ctx, tx, kbID, tenantFilter, projectFilter)
			if kbErr != nil {
				return DelegationVerifyResult{}, kbErr
			}
			if kbErrCode != "" {
				res.ErrorCode = kbErrCode
				res.Reason = "knowledge base check failed"
				return res, nil
			}
		}
		if err := tx.Commit(); err != nil {
			return DelegationVerifyResult{}, fmt.Errorf("commit system delegation verify transaction failed: %w", err)
		}
		res.Valid = true
		res.Reason = "ok"
		return res, nil

	case JobPlaneUser:
		if req.UID < 1 {
			res.ErrorCode = "USER_NOT_FOUND"
			res.Reason = "uid must be >= 1"
			return res, nil
		}
		if strings.HasPrefix(strings.ToLower(sub), "system:") {
			res.ErrorCode = "SUBJECT_MISMATCH"
			res.Reason = "user plane forbids system: subject"
			return res, nil
		}
		var dbUserID int
		var username, email string
		var isActive bool
		var dbAuthVersion sql.NullInt64
		err := tx.QueryRowContext(ctx, `
			SELECT id, username, email, is_active, auth_version
			FROM admin_users
			WHERE id = $1
		`, req.UID).Scan(&dbUserID, &username, &email, &isActive, &dbAuthVersion)
		if errors.Is(err, sql.ErrNoRows) {
			res.ErrorCode = "USER_NOT_FOUND"
			res.Reason = "user not found"
			return res, nil
		}
		if err != nil {
			return DelegationVerifyResult{}, fmt.Errorf("query delegation user failed: %w", err)
		}
		res.UID = int64(dbUserID)
		if dbAuthVersion.Valid {
			res.AuthVersion = dbAuthVersion.Int64
		}
		if !isActive {
			res.ErrorCode = "USER_INACTIVE"
			res.Reason = "user account is inactive"
			return res, nil
		}
		if sub != "" && !strings.EqualFold(sub, strings.TrimSpace(username)) && !strings.EqualFold(sub, strings.TrimSpace(email)) {
			res.ErrorCode = "SUBJECT_MISMATCH"
			res.Reason = "subject does not match active user"
			return res, nil
		}
		if !dbAuthVersion.Valid || dbAuthVersion.Int64 < 1 {
			return DelegationVerifyResult{}, fmt.Errorf("user %d has invalid auth_version in database", dbUserID)
		}
		if req.AuthVersionEnforce && req.AuthVersion < 1 {
			res.ErrorCode = "MISSING_AUTH_VERSION"
			res.Reason = "missing auth_version for delegation check"
			return res, nil
		}
		if (req.AuthVersionEnforce || req.AuthVersion >= 1) && dbAuthVersion.Int64 != req.AuthVersion {
			res.ErrorCode = "TOKEN_REVOKED"
			res.Reason = "auth_version revoked"
			return res, nil
		}

		if c.rbacEnabled {
			bindings, err := c.userPermissionBindingsTx(ctx, tx, dbUserID)
			if err != nil {
				return DelegationVerifyResult{}, err
			}
			if len(kbIDs) == 0 {
				check := evaluatePermissionBindings(bindings, perm, normalizeScope(map[string]string{
					"tenant_id":  tenantFilter,
					"project_id": projectFilter,
				}), c.failOpenWhenUnbound)
				if !check.Allowed {
					res.ErrorCode = "PERMISSION_DENIED"
					res.Reason = check.Reason
					return res, nil
				}
			} else {
				for _, kbID := range kbIDs {
					kbScope, kbErrCode, kbErr := inspectKnowledgeBaseScopeTx(ctx, tx, kbID, tenantFilter, projectFilter)
					if kbErr != nil {
						return DelegationVerifyResult{}, kbErr
					}
					if kbErrCode != "" {
						res.ErrorCode = kbErrCode
						res.Reason = "knowledge base check failed"
						return res, nil
					}
					check := evaluatePermissionBindings(bindings, perm, kbScope, c.failOpenWhenUnbound)
					if !check.Allowed {
						res.ErrorCode = "KB_ACCESS_DENIED"
						res.Reason = check.Reason
						return res, nil
					}
				}
			}
		} else if len(kbIDs) > 0 {
			for _, kbID := range kbIDs {
				_, kbErrCode, kbErr := inspectKnowledgeBaseScopeTx(ctx, tx, kbID, tenantFilter, projectFilter)
				if kbErr != nil {
					return DelegationVerifyResult{}, kbErr
				}
				if kbErrCode != "" {
					res.ErrorCode = kbErrCode
					res.Reason = "knowledge base check failed"
					return res, nil
				}
			}
		}

		if err := tx.Commit(); err != nil {
			return DelegationVerifyResult{}, fmt.Errorf("commit user delegation verify transaction failed: %w", err)
		}
		res.Valid = true
		res.Reason = "ok"
		return res, nil

	default:
		res.ErrorCode = "PERMISSION_DENIED"
		res.Reason = "unsupported execution plane"
		return res, nil
	}
}

func inspectKnowledgeBaseScopeTx(ctx context.Context, tx *sql.Tx, kbID string, expectedTenant string, expectedProject string) (map[string]string, string, error) {
	var dbKBID, tenantID, projectID, status string
	err := tx.QueryRowContext(ctx, `
		SELECT id, COALESCE(tenant_id, ''), COALESCE(project_id, ''), COALESCE(status, 'active')
		FROM knowledge_bases
		WHERE LOWER(id) = LOWER($1)
		LIMIT 1
	`, kbID).Scan(&dbKBID, &tenantID, &projectID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "KB_NOT_FOUND", nil
	}
	if err != nil {
		return nil, "", fmt.Errorf("query knowledge base scope failed: %w", err)
	}
	if strings.ToLower(strings.TrimSpace(status)) != "active" {
		return nil, "KB_ARCHIVED", nil
	}
	cleanTenant := strings.TrimSpace(tenantID)
	cleanProject := strings.TrimSpace(projectID)
	if expectedTenant != "" && !strings.EqualFold(expectedTenant, cleanTenant) {
		return nil, "KB_CROSS_SCOPE", nil
	}
	if expectedProject != "" && !strings.EqualFold(expectedProject, cleanProject) {
		return nil, "KB_CROSS_SCOPE", nil
	}
	return map[string]string{
		"kb_id":      strings.TrimSpace(dbKBID),
		"tenant_id":  cleanTenant,
		"project_id": cleanProject,
	}, "", nil
}
