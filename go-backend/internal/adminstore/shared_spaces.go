package adminstore

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrSpaceNotFound        = errors.New("shared space not found")
	ErrSpaceConflict        = errors.New("shared space name conflict")
	ErrSpaceAccessDenied    = errors.New("shared space access denied")
	ErrSpaceOwnerRequired   = errors.New("shared space owner permission required")
	ErrInviteNotFound       = errors.New("space invite not found")
	ErrInviteInvalid        = errors.New("space invite code is invalid")
	ErrInviteExpired        = errors.New("space invite has expired")
	ErrInviteExhausted      = errors.New("space invite usage limit reached")
	ErrInviteRevoked        = errors.New("space invite has been revoked")
	ErrCannotRevokeOwner    = errors.New("cannot revoke shared space owner")
	ErrSpaceMemberNotFound  = errors.New("shared space member not found")
	ErrSpaceResourceNotFound = errors.New("shared space resource not found")
	ErrSpaceResourceConflict = errors.New("shared space resource already shared")
	ErrMemoryNotFound       = errors.New("user memory not found")
)

type Stage22ValidationError struct {
	Code    string
	Message string
}

func (e *Stage22ValidationError) Error() string {
	return e.Message
}

var (
	allowedInviteRoles      = map[string]struct{}{"contributor": {}, "viewer": {}}
	allowedResourceTypes    = map[string]struct{}{"kb": {}, "agent": {}}
	allowedAccessLevels     = map[string]struct{}{"read": {}, "contribute": {}}
	allowedMemoryCategories = map[string]struct{}{"preference": {}, "fact": {}, "project_context": {}, "workflow": {}}
	allowedMemorySources    = map[string]struct{}{"manual": {}, "extracted": {}}
)

type SharedSpaceRecord struct {
	ID           int64  `json:"id"`
	SpaceUID     string `json:"space_uid"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	OwnerUserID  int    `json:"owner_user_id"`
	OwnerSubject string `json:"owner_subject"`
	IsEnabled    bool   `json:"is_enabled"`
	MemberRole   string `json:"member_role,omitempty"`
	GrantVersion int64  `json:"grant_version,omitempty"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

type SpaceMemberRecord struct {
	ID           int64   `json:"id"`
	MemberUID    string  `json:"member_uid"`
	SpaceUID     string  `json:"space_uid"`
	UserID       int     `json:"user_id"`
	UserSubject  string  `json:"user_subject"`
	Role         string  `json:"role"`
	Status       string  `json:"status"`
	GrantVersion int64   `json:"grant_version"`
	InvitedBy    *int    `json:"invited_by,omitempty"`
	RevokedBy    *int    `json:"revoked_by,omitempty"`
	RevokedAt    *string `json:"revoked_at,omitempty"`
	JoinedAt     string  `json:"joined_at"`
	UpdatedAt    string  `json:"updated_at"`
}

type SpaceInviteRecord struct {
	ID         int64   `json:"id"`
	InviteUID  string  `json:"invite_uid"`
	SpaceUID   string  `json:"space_uid"`
	CodePrefix string  `json:"code_prefix"`
	Role       string  `json:"role"`
	MaxUses    int     `json:"max_uses"`
	UsedCount  int     `json:"used_count"`
	ExpiresAt  *string `json:"expires_at,omitempty"`
	RevokedAt  *string `json:"revoked_at,omitempty"`
	CreatedBy  *int    `json:"created_by,omitempty"`
	CreatedAt  string  `json:"created_at"`
}

type SpaceResourceRecord struct {
	ID           int64  `json:"id"`
	ResourceUID  string `json:"resource_uid"`
	SpaceUID     string `json:"space_uid"`
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	AccessLevel  string `json:"access_level"`
	SharedBy     *int   `json:"shared_by,omitempty"`
	CreatedAt    string `json:"created_at"`
}

type SharedSpaceDetail struct {
	Space     SharedSpaceRecord     `json:"space"`
	Members   []SpaceMemberRecord   `json:"members"`
	Resources []SpaceResourceRecord `json:"resources"`
}

type CreateSharedSpaceInput struct {
	SpaceUID     string
	Name         string
	Description  string
	OwnerUserID  int
	OwnerSubject string
}

type CreateSpaceInviteInput struct {
	SpaceUID  string
	Role      string
	MaxUses   int
	ExpiresAt *time.Time
	ActorID   int
}

type AddSpaceResourceInput struct {
	SpaceUID     string
	ResourceType string
	ResourceID   string
	AccessLevel  string
	ActorID      int
}

type UserMemoryRecord struct {
	ID          int64   `json:"id"`
	MemoryUID   string  `json:"memory_uid"`
	UserID      int     `json:"user_id"`
	UserSubject string  `json:"user_subject"`
	KBID        *string `json:"kb_id,omitempty"`
	SessionUID  *string `json:"session_uid,omitempty"`
	Category    string  `json:"category"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Confidence  int     `json:"confidence"`
	Status      string  `json:"status"`
	Source      string  `json:"source"`
	ApprovedAt  *string `json:"approved_at,omitempty"`
	ArchivedAt  *string `json:"archived_at,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

type CreateUserMemoryInput struct {
	MemoryUID   string
	UserID      int
	UserSubject string
	KBID        *string
	SessionUID  *string
	Category    string
	Title       string
	Content     string
	Confidence  *int
	Source      string
	AutoApprove bool
}

type UpdateUserMemoryInput struct {
	Category   *string
	Title      *string
	Content    *string
	Confidence *int
}

type UserMemoryFilter struct {
	Category string
	Status   string
	KBID     string
}

func hashInviteCode(rawCode string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(rawCode)))
	return hex.EncodeToString(sum[:])
}

func generateInviteCode() (plain string, prefix string, digest string) {
	var b [12]byte
	_, _ = rand.Read(b[:])
	plain = "gi_inv_" + hex.EncodeToString(b[:])
	prefix = plain[:14]
	digest = hashInviteCode(plain)
	return plain, prefix, digest
}

func spaceNullIntPtr(v sql.NullInt64) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int64)
	return &n
}

func spaceNullStringPtr(v sql.NullString) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func spaceNullTimeStrPtr(v sql.NullTime) *string {
	if !v.Valid {
		return nil
	}
	s := v.Time.UTC().Format(time.RFC3339)
	return &s
}

func scanSharedSpaceRow(scanner interface{ Scan(dest ...interface{}) error }, withMemberCols bool) (SharedSpaceRecord, error) {
	var (
		rec       SharedSpaceRecord
		createdAt time.Time
		updatedAt time.Time
	)
	var err error
	if withMemberCols {
		err = scanner.Scan(
			&rec.ID, &rec.SpaceUID, &rec.Name, &rec.Description,
			&rec.OwnerUserID, &rec.OwnerSubject, &rec.IsEnabled,
			&rec.MemberRole, &rec.GrantVersion, &createdAt, &updatedAt,
		)
	} else {
		err = scanner.Scan(
			&rec.ID, &rec.SpaceUID, &rec.Name, &rec.Description,
			&rec.OwnerUserID, &rec.OwnerSubject, &rec.IsEnabled,
			&createdAt, &updatedAt,
		)
	}
	if err != nil {
		return SharedSpaceRecord{}, err
	}
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanSpaceMemberRow(scanner interface{ Scan(dest ...interface{}) error }) (SpaceMemberRecord, error) {
	var (
		rec       SpaceMemberRecord
		invitedBy sql.NullInt64
		revokedBy sql.NullInt64
		revokedAt sql.NullTime
		joinedAt  time.Time
		updatedAt time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.MemberUID, &rec.SpaceUID, &rec.UserID, &rec.UserSubject,
		&rec.Role, &rec.Status, &rec.GrantVersion, &invitedBy, &revokedBy, &revokedAt,
		&joinedAt, &updatedAt,
	)
	if err != nil {
		return SpaceMemberRecord{}, err
	}
	rec.InvitedBy = spaceNullIntPtr(invitedBy)
	rec.RevokedBy = spaceNullIntPtr(revokedBy)
	rec.RevokedAt = spaceNullTimeStrPtr(revokedAt)
	rec.JoinedAt = joinedAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanSpaceInviteRow(scanner interface{ Scan(dest ...interface{}) error }) (SpaceInviteRecord, error) {
	var (
		rec       SpaceInviteRecord
		expiresAt sql.NullTime
		revokedAt sql.NullTime
		createdBy sql.NullInt64
		createdAt time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.InviteUID, &rec.SpaceUID, &rec.CodePrefix, &rec.Role,
		&rec.MaxUses, &rec.UsedCount, &expiresAt, &revokedAt, &createdBy, &createdAt,
	)
	if err != nil {
		return SpaceInviteRecord{}, err
	}
	rec.ExpiresAt = spaceNullTimeStrPtr(expiresAt)
	rec.RevokedAt = spaceNullTimeStrPtr(revokedAt)
	rec.CreatedBy = spaceNullIntPtr(createdBy)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanSpaceResourceRow(scanner interface{ Scan(dest ...interface{}) error }) (SpaceResourceRecord, error) {
	var (
		rec       SpaceResourceRecord
		sharedBy  sql.NullInt64
		createdAt time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.ResourceUID, &rec.SpaceUID, &rec.ResourceType,
		&rec.ResourceID, &rec.AccessLevel, &sharedBy, &createdAt,
	)
	if err != nil {
		return SpaceResourceRecord{}, err
	}
	rec.SharedBy = spaceNullIntPtr(sharedBy)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func scanUserMemoryRow(scanner interface{ Scan(dest ...interface{}) error }) (UserMemoryRecord, error) {
	var (
		rec        UserMemoryRecord
		kbID       sql.NullString
		sessionUID sql.NullString
		approvedAt sql.NullTime
		archivedAt sql.NullTime
		createdAt  time.Time
		updatedAt  time.Time
	)
	err := scanner.Scan(
		&rec.ID, &rec.MemoryUID, &rec.UserID, &rec.UserSubject, &kbID, &sessionUID,
		&rec.Category, &rec.Title, &rec.Content, &rec.Confidence, &rec.Status, &rec.Source,
		&approvedAt, &archivedAt, &createdAt, &updatedAt,
	)
	if err != nil {
		return UserMemoryRecord{}, err
	}
	rec.KBID = spaceNullStringPtr(kbID)
	rec.SessionUID = spaceNullStringPtr(sessionUID)
	rec.ApprovedAt = spaceNullTimeStrPtr(approvedAt)
	rec.ArchivedAt = spaceNullTimeStrPtr(archivedAt)
	rec.CreatedAt = createdAt.UTC().Format(time.RFC3339)
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return rec, nil
}

func (c *Client) ensureActiveSpaceMember(ctx context.Context, spaceUID string, userID int) (string, int64, error) {
	var role string
	var grantVer int64
	err := c.db.QueryRowContext(
		ctx,
		`SELECT sm.role, sm.grant_version
		 FROM space_members sm
		 JOIN shared_spaces sp ON sp.space_uid = sm.space_uid
		 WHERE sm.space_uid = $1 AND sm.user_id = $2
		   AND sm.status = 'active' AND sp.deleted_at IS NULL AND sp.is_enabled = TRUE`,
		strings.TrimSpace(spaceUID), userID,
	).Scan(&role, &grantVer)
	if errors.Is(err, sql.ErrNoRows) {
		var exists int
		if sErr := c.db.QueryRowContext(ctx, `SELECT 1 FROM shared_spaces WHERE space_uid = $1 AND deleted_at IS NULL`, strings.TrimSpace(spaceUID)).Scan(&exists); errors.Is(sErr, sql.ErrNoRows) {
			return "", 0, ErrSpaceNotFound
		}
		return "", 0, ErrSpaceAccessDenied
	}
	if err != nil {
		return "", 0, err
	}
	return role, grantVer, nil
}

func (c *Client) CreateSharedSpace(ctx context.Context, input CreateSharedSpaceInput) (SharedSpaceRecord, error) {
	if c == nil || c.db == nil {
		return SharedSpaceRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SharedSpaceRecord{}, err
	}
	name := strings.TrimSpace(input.Name)
	if name == "" || input.OwnerUserID < 1 {
		return SharedSpaceRecord{}, &Stage22ValidationError{Code: "INVALID_SPACE", Message: "name and valid owner_user_id are required"}
	}
	spaceUID := strings.ToLower(strings.TrimSpace(input.SpaceUID))
	if spaceUID == "" {
		spaceUID = generateScopedUID("sp")
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return SharedSpaceRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(
		ctx,
		`INSERT INTO shared_spaces (space_uid, name, description, owner_user_id, owner_subject, is_enabled)
		 VALUES ($1, $2, $3, $4, $5, TRUE)
		 RETURNING id, space_uid, name, description, owner_user_id, owner_subject, is_enabled, created_at, updated_at`,
		spaceUID, name, strings.TrimSpace(input.Description), input.OwnerUserID, strings.TrimSpace(input.OwnerSubject),
	)
	rec, err := scanSharedSpaceRow(row, false)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return SharedSpaceRecord{}, ErrSpaceConflict
		}
		return SharedSpaceRecord{}, fmt.Errorf("insert shared_spaces: %w", err)
	}

	memberUID := generateScopedUID("sm")
	if _, err := tx.ExecContext(
		ctx,
		`INSERT INTO space_members (member_uid, space_uid, user_id, user_subject, role, status, grant_version, invited_by)
		 VALUES ($1, $2, $3, $4, 'owner', 'active', 1, $3)`,
		memberUID, rec.SpaceUID, input.OwnerUserID, strings.TrimSpace(input.OwnerSubject),
	); err != nil {
		return SharedSpaceRecord{}, fmt.Errorf("insert owner member: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return SharedSpaceRecord{}, err
	}
	rec.MemberRole = "owner"
	rec.GrantVersion = 1
	return rec, nil
}

func (c *Client) ListUserSharedSpaces(ctx context.Context, userID int) ([]SharedSpaceRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT sp.id, sp.space_uid, sp.name, sp.description, sp.owner_user_id, sp.owner_subject,
		        sp.is_enabled, sm.role, sm.grant_version, sp.created_at, sp.updated_at
		 FROM shared_spaces sp
		 JOIN space_members sm ON sm.space_uid = sp.space_uid
		 WHERE sm.user_id = $1 AND sm.status = 'active' AND sp.deleted_at IS NULL AND sp.is_enabled = TRUE
		 ORDER BY sp.id DESC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]SharedSpaceRecord, 0)
	for rows.Next() {
		rec, err := scanSharedSpaceRow(rows, true)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetSharedSpaceDetail(ctx context.Context, spaceUID string, userID int) (SharedSpaceDetail, error) {
	if c == nil || c.db == nil {
		return SharedSpaceDetail{}, errors.New("admin store is not initialized")
	}
	uid := strings.TrimSpace(spaceUID)
	role, grantVer, err := c.ensureActiveSpaceMember(ctx, uid, userID)
	if err != nil {
		return SharedSpaceDetail{}, err
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT id, space_uid, name, description, owner_user_id, owner_subject, is_enabled, created_at, updated_at
		 FROM shared_spaces WHERE space_uid = $1 AND deleted_at IS NULL`,
		uid,
	)
	sp, err := scanSharedSpaceRow(row, false)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return SharedSpaceDetail{}, ErrSpaceNotFound
		}
		return SharedSpaceDetail{}, err
	}
	sp.MemberRole = role
	sp.GrantVersion = grantVer

	mRows, err := c.db.QueryContext(
		ctx,
		`SELECT id, member_uid, space_uid, user_id, user_subject, role, status, grant_version,
		        invited_by, revoked_by, revoked_at, joined_at, updated_at
		 FROM space_members WHERE space_uid = $1 ORDER BY id ASC`,
		uid,
	)
	if err != nil {
		return SharedSpaceDetail{}, err
	}
	members := make([]SpaceMemberRecord, 0)
	for mRows.Next() {
		m, mErr := scanSpaceMemberRow(mRows)
		if mErr != nil {
			_ = mRows.Close()
			return SharedSpaceDetail{}, mErr
		}
		members = append(members, m)
	}
	_ = mRows.Close()

	rRows, err := c.db.QueryContext(
		ctx,
		`SELECT id, resource_uid, space_uid, resource_type, resource_id, access_level, shared_by, created_at
		 FROM space_resources WHERE space_uid = $1 AND deleted_at IS NULL ORDER BY id ASC`,
		uid,
	)
	if err != nil {
		return SharedSpaceDetail{}, err
	}
	resources := make([]SpaceResourceRecord, 0)
	for rRows.Next() {
		res, rErr := scanSpaceResourceRow(rRows)
		if rErr != nil {
			_ = rRows.Close()
			return SharedSpaceDetail{}, rErr
		}
		resources = append(resources, res)
	}
	_ = rRows.Close()

	return SharedSpaceDetail{Space: sp, Members: members, Resources: resources}, nil
}

func (c *Client) CreateSpaceInvite(ctx context.Context, input CreateSpaceInviteInput) (SpaceInviteRecord, string, error) {
	if c == nil || c.db == nil {
		return SpaceInviteRecord{}, "", errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SpaceInviteRecord{}, "", err
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, input.SpaceUID, input.ActorID)
	if err != nil {
		return SpaceInviteRecord{}, "", err
	}
	if role != "owner" {
		return SpaceInviteRecord{}, "", ErrSpaceOwnerRequired
	}
	invRole := strings.ToLower(strings.TrimSpace(input.Role))
	if invRole == "" {
		invRole = "viewer"
	}
	if _, ok := allowedInviteRoles[invRole]; !ok {
		return SpaceInviteRecord{}, "", &Stage22ValidationError{Code: "INVALID_INVITE", Message: "invite role must be contributor or viewer"}
	}
	maxUses := input.MaxUses
	if maxUses == 0 {
		maxUses = 10
	}
	if maxUses < 1 || maxUses > 1000 {
		return SpaceInviteRecord{}, "", &Stage22ValidationError{Code: "INVALID_INVITE", Message: "max_uses must be between 1 and 1000"}
	}

	plainCode, prefix, digest := generateInviteCode()
	invUID := generateScopedUID("inv")
	var expArg interface{}
	if input.ExpiresAt != nil {
		expArg = input.ExpiresAt.UTC()
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO space_invites (invite_uid, space_uid, code_prefix, code_hash, role, max_uses, used_count, expires_at, created_by)
		 VALUES ($1, $2, $3, $4, $5, $6, 0, $7, $8)
		 RETURNING id, invite_uid, space_uid, code_prefix, role, max_uses, used_count, expires_at, revoked_at, created_by, created_at`,
		invUID, strings.TrimSpace(input.SpaceUID), prefix, digest, invRole, maxUses, expArg, input.ActorID,
	)
	rec, err := scanSpaceInviteRow(row)
	if err != nil {
		return SpaceInviteRecord{}, "", fmt.Errorf("insert space_invites: %w", err)
	}
	return rec, plainCode, nil
}

func (c *Client) ListSpaceInvites(ctx context.Context, spaceUID string, actorUserID int) ([]SpaceInviteRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, spaceUID, actorUserID)
	if err != nil {
		return nil, err
	}
	if role != "owner" {
		return nil, ErrSpaceOwnerRequired
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT id, invite_uid, space_uid, code_prefix, role, max_uses, used_count, expires_at, revoked_at, created_by, created_at
		 FROM space_invites WHERE space_uid = $1 ORDER BY id DESC`,
		strings.TrimSpace(spaceUID),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]SpaceInviteRecord, 0)
	for rows.Next() {
		rec, err := scanSpaceInviteRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) RevokeSpaceInvite(ctx context.Context, spaceUID string, inviteUID string, actorUserID int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, spaceUID, actorUserID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrSpaceOwnerRequired
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE space_invites SET revoked_at = $1 WHERE space_uid = $2 AND invite_uid = $3 AND revoked_at IS NULL`,
		now, strings.TrimSpace(spaceUID), strings.TrimSpace(inviteUID),
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrInviteNotFound
	}
	return nil
}

// RedeemSpaceInvite hashes the raw invite code with SHA-256, checks expiry/revocation,
// atomically consumes used_count < max_uses, and activates or bumps SpaceMember grant_version.
func (c *Client) RedeemSpaceInvite(ctx context.Context, userID int, userSubject string, rawInviteCode string) (SharedSpaceRecord, error) {
	if c == nil || c.db == nil {
		return SharedSpaceRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SharedSpaceRecord{}, err
	}
	code := strings.TrimSpace(rawInviteCode)
	if code == "" || userID < 1 {
		return SharedSpaceRecord{}, ErrInviteInvalid
	}
	digest := hashInviteCode(code)
	now := time.Now().UTC()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return SharedSpaceRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()

	var (
		invUID    string
		spaceUID  string
		role      string
		maxUses   int
		usedCount int
		expiresAt sql.NullTime
		revokedAt sql.NullTime
		createdBy sql.NullInt64
	)
	err = tx.QueryRowContext(
		ctx,
		`SELECT i.invite_uid, i.space_uid, i.role, i.max_uses, i.used_count, i.expires_at, i.revoked_at, i.created_by
		 FROM space_invites i
		 JOIN shared_spaces sp ON sp.space_uid = i.space_uid
		 WHERE i.code_hash = $1 AND sp.deleted_at IS NULL AND sp.is_enabled = TRUE`,
		digest,
	).Scan(&invUID, &spaceUID, &role, &maxUses, &usedCount, &expiresAt, &revokedAt, &createdBy)
	if errors.Is(err, sql.ErrNoRows) {
		return SharedSpaceRecord{}, ErrInviteInvalid
	}
	if err != nil {
		return SharedSpaceRecord{}, err
	}
	if revokedAt.Valid {
		return SharedSpaceRecord{}, ErrInviteRevoked
	}
	if expiresAt.Valid && !expiresAt.Time.After(now) {
		return SharedSpaceRecord{}, ErrInviteExpired
	}
	if usedCount >= maxUses {
		return SharedSpaceRecord{}, ErrInviteExhausted
	}

	var updatedUsed int
	err = tx.QueryRowContext(
		ctx,
		`UPDATE space_invites
		 SET used_count = used_count + 1
		 WHERE invite_uid = $1 AND revoked_at IS NULL AND used_count < max_uses
		 RETURNING used_count`,
		invUID,
	).Scan(&updatedUsed)
	if errors.Is(err, sql.ErrNoRows) {
		return SharedSpaceRecord{}, ErrInviteExhausted
	}
	if err != nil {
		return SharedSpaceRecord{}, err
	}

	var existingMemberUID string
	var existingRole string
	var existingStatus string
	var existingGrant int64
	mErr := tx.QueryRowContext(
		ctx,
		`SELECT member_uid, role, status, grant_version FROM space_members WHERE space_uid = $1 AND user_id = $2`,
		spaceUID, userID,
	).Scan(&existingMemberUID, &existingRole, &existingStatus, &existingGrant)

	finalRole := role
	finalGrant := int64(1)
	if errors.Is(mErr, sql.ErrNoRows) {
		var invByArg interface{}
		if createdBy.Valid {
			invByArg = createdBy.Int64
		}
		if _, err := tx.ExecContext(
			ctx,
			`INSERT INTO space_members (member_uid, space_uid, user_id, user_subject, role, status, grant_version, invited_by)
			 VALUES ($1, $2, $3, $4, $5, 'active', 1, $6)`,
			generateScopedUID("sm"), spaceUID, userID, strings.TrimSpace(userSubject), role, invByArg,
		); err != nil {
			return SharedSpaceRecord{}, err
		}
	} else if mErr == nil {
		if existingRole == "owner" {
			finalRole = "owner"
		}
		finalGrant = existingGrant + 1
		if _, err := tx.ExecContext(
			ctx,
			`UPDATE space_members
			 SET role = $1, status = 'active', grant_version = $2, revoked_by = NULL, revoked_at = NULL,
			     user_subject = $3, updated_at = $4
			 WHERE member_uid = $5`,
			finalRole, finalGrant, strings.TrimSpace(userSubject), now, existingMemberUID,
		); err != nil {
			return SharedSpaceRecord{}, err
		}
	} else {
		return SharedSpaceRecord{}, mErr
	}

	row := tx.QueryRowContext(
		ctx,
		`SELECT id, space_uid, name, description, owner_user_id, owner_subject, is_enabled, created_at, updated_at
		 FROM shared_spaces WHERE space_uid = $1`,
		spaceUID,
	)
	sp, err := scanSharedSpaceRow(row, false)
	if err != nil {
		return SharedSpaceRecord{}, err
	}
	if err := tx.Commit(); err != nil {
		return SharedSpaceRecord{}, err
	}
	sp.MemberRole = finalRole
	sp.GrantVersion = finalGrant
	return sp, nil
}

func (c *Client) RevokeSpaceMember(ctx context.Context, spaceUID string, targetUserID int, actorUserID int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, spaceUID, actorUserID)
	if err != nil {
		return err
	}
	if role != "owner" {
		return ErrSpaceOwnerRequired
	}
	var targetRole string
	var ownerID int
	err = c.db.QueryRowContext(
		ctx,
		`SELECT sm.role, sp.owner_user_id
		 FROM space_members sm
		 JOIN shared_spaces sp ON sp.space_uid = sm.space_uid
		 WHERE sm.space_uid = $1 AND sm.user_id = $2 AND sp.deleted_at IS NULL`,
		strings.TrimSpace(spaceUID), targetUserID,
	).Scan(&targetRole, &ownerID)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrSpaceMemberNotFound
	}
	if err != nil {
		return err
	}
	if targetUserID == ownerID || targetRole == "owner" {
		return ErrCannotRevokeOwner
	}
	now := time.Now().UTC()
	_, err = c.db.ExecContext(
		ctx,
		`UPDATE space_members
		 SET status = 'revoked', revoked_by = $1, revoked_at = $2, grant_version = grant_version + 1, updated_at = $2
		 WHERE space_uid = $3 AND user_id = $4`,
		actorUserID, now, strings.TrimSpace(spaceUID), targetUserID,
	)
	return err
}

func (c *Client) AddSpaceResource(ctx context.Context, input AddSpaceResourceInput) (SpaceResourceRecord, error) {
	if c == nil || c.db == nil {
		return SpaceResourceRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SpaceResourceRecord{}, err
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, input.SpaceUID, input.ActorID)
	if err != nil {
		return SpaceResourceRecord{}, err
	}
	if role != "owner" && role != "contributor" {
		return SpaceResourceRecord{}, ErrSpaceAccessDenied
	}
	rtype := strings.ToLower(strings.TrimSpace(input.ResourceType))
	rid := strings.TrimSpace(input.ResourceID)
	acc := strings.ToLower(strings.TrimSpace(input.AccessLevel))
	if acc == "" {
		acc = "read"
	}
	if _, ok := allowedResourceTypes[rtype]; !ok || rid == "" {
		return SpaceResourceRecord{}, &Stage22ValidationError{Code: "INVALID_SPACE_RESOURCE", Message: "resource_type (kb|agent) and resource_id are required"}
	}
	if _, ok := allowedAccessLevels[acc]; !ok {
		return SpaceResourceRecord{}, &Stage22ValidationError{Code: "INVALID_SPACE_RESOURCE", Message: "access_level must be read or contribute"}
	}
	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO space_resources (resource_uid, space_uid, resource_type, resource_id, access_level, shared_by)
		 VALUES ($1, $2, $3, $4, $5, $6)
		 RETURNING id, resource_uid, space_uid, resource_type, resource_id, access_level, shared_by, created_at`,
		generateScopedUID("sr"), strings.TrimSpace(input.SpaceUID), rtype, rid, acc, input.ActorID,
	)
	rec, err := scanSpaceResourceRow(row)
	if err != nil {
		if isPGUniqueViolation(err) || strings.Contains(strings.ToLower(err.Error()), "unique") {
			return SpaceResourceRecord{}, ErrSpaceResourceConflict
		}
		return SpaceResourceRecord{}, err
	}
	return rec, nil
}

func (c *Client) RemoveSpaceResource(ctx context.Context, spaceUID string, resourceUID string, actorUserID int) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	role, _, err := c.ensureActiveSpaceMember(ctx, spaceUID, actorUserID)
	if err != nil {
		return err
	}
	if role != "owner" && role != "contributor" {
		return ErrSpaceAccessDenied
	}
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE space_resources SET deleted_at = $1 WHERE space_uid = $2 AND resource_uid = $3 AND deleted_at IS NULL`,
		time.Now().UTC(), strings.TrimSpace(spaceUID), strings.TrimSpace(resourceUID),
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrSpaceResourceNotFound
	}
	return nil
}

func (c *Client) ResolveSpaceAuthorizedKBIDs(ctx context.Context, userID int64) ([]string, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	if userID < 1 {
		return nil, nil
	}
	rows, err := c.db.QueryContext(
		ctx,
		`SELECT DISTINCT sr.resource_id
		 FROM space_resources sr
		 JOIN shared_spaces sp ON sp.space_uid = sr.space_uid
		 JOIN space_members sm ON sm.space_uid = sr.space_uid
		 WHERE sm.user_id = $1
		   AND sm.status = 'active'
		   AND sp.deleted_at IS NULL
		   AND sp.is_enabled = TRUE
		   AND sr.deleted_at IS NULL
		   AND sr.resource_type = 'kb'
		 ORDER BY sr.resource_id ASC`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	kbs := make([]string, 0)
	for rows.Next() {
		var kbID string
		if err := rows.Scan(&kbID); err != nil {
			return nil, err
		}
		if strings.TrimSpace(kbID) != "" {
			kbs = append(kbs, strings.TrimSpace(kbID))
		}
	}
	return kbs, rows.Err()
}

func (c *Client) VerifySpaceKBGrantActive(ctx context.Context, userID int64, kbID string) (string, int64, bool, error) {
	if c == nil || c.db == nil {
		return "", 0, false, errors.New("admin store is not initialized")
	}
	if userID < 1 || strings.TrimSpace(kbID) == "" {
		return "", 0, false, nil
	}
	var spaceUID string
	var grantVer int64
	err := c.db.QueryRowContext(
		ctx,
		`SELECT sm.space_uid, sm.grant_version
		 FROM space_members sm
		 JOIN shared_spaces sp ON sp.space_uid = sm.space_uid
		 JOIN space_resources sr ON sr.space_uid = sm.space_uid
		 WHERE sm.user_id = $1
		   AND sm.status = 'active'
		   AND sp.deleted_at IS NULL
		   AND sp.is_enabled = TRUE
		   AND sr.deleted_at IS NULL
		   AND sr.resource_type = 'kb'
		   AND sr.resource_id = $2
		 ORDER BY sm.id ASC
		 LIMIT 1`,
		userID, strings.TrimSpace(kbID),
	).Scan(&spaceUID, &grantVer)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, false, nil
	}
	if err != nil {
		return "", 0, false, err
	}
	return spaceUID, grantVer, true, nil
}

const userMemorySelectColumns = `
	id, memory_uid, user_id, user_subject, kb_id, session_uid,
	category, title, content, confidence, status, source,
	approved_at, archived_at, created_at, updated_at
`

func (c *Client) CreateUserMemory(ctx context.Context, input CreateUserMemoryInput) (UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return UserMemoryRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return UserMemoryRecord{}, err
	}
	if input.UserID < 1 {
		return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "valid user_id is required"}
	}
	title := strings.TrimSpace(input.Title)
	content := strings.TrimSpace(input.Content)
	if title == "" || content == "" {
		return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "title and content are required"}
	}
	cat := strings.ToLower(strings.TrimSpace(input.Category))
	if cat == "" {
		cat = "fact"
	}
	if _, ok := allowedMemoryCategories[cat]; !ok {
		return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "invalid memory category"}
	}
	src := strings.ToLower(strings.TrimSpace(input.Source))
	if src == "" {
		src = "manual"
	}
	if _, ok := allowedMemorySources[src]; !ok {
		return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "invalid memory source"}
	}
	conf := 80
	if input.Confidence != nil {
		conf = *input.Confidence
	}
	if conf < 0 || conf > 100 {
		return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "confidence must be between 0 and 100"}
	}
	status := "pending_review"
	var approvedArg interface{}
	if input.AutoApprove {
		status = "active"
		approvedArg = time.Now().UTC()
	}
	uid := strings.ToLower(strings.TrimSpace(input.MemoryUID))
	if uid == "" {
		uid = generateScopedUID("mem")
	}
	var kbArg, sessArg interface{}
	if input.KBID != nil && strings.TrimSpace(*input.KBID) != "" {
		kbArg = strings.TrimSpace(*input.KBID)
	}
	if input.SessionUID != nil && strings.TrimSpace(*input.SessionUID) != "" {
		sessArg = strings.TrimSpace(*input.SessionUID)
	}

	row := c.db.QueryRowContext(
		ctx,
		`INSERT INTO user_memories (
			memory_uid, user_id, user_subject, kb_id, session_uid,
			category, title, content, confidence, status, source, approved_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING `+userMemorySelectColumns,
		uid, input.UserID, strings.TrimSpace(input.UserSubject), kbArg, sessArg,
		cat, title, content, conf, status, src, approvedArg,
	)
	rec, err := scanUserMemoryRow(row)
	if err != nil {
		return UserMemoryRecord{}, fmt.Errorf("insert user_memories: %w", err)
	}
	return rec, nil
}

func (c *Client) ListUserMemories(ctx context.Context, userID int, filter UserMemoryFilter) ([]UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return nil, errors.New("admin store is not initialized")
	}
	if userID < 1 {
		return nil, &Stage22ValidationError{Code: "INVALID_USER", Message: "valid user_id is required"}
	}
	q := `SELECT ` + userMemorySelectColumns + ` FROM user_memories WHERE user_id = $1 AND deleted_at IS NULL`
	args := []interface{}{userID}
	idx := 2
	if cat := strings.ToLower(strings.TrimSpace(filter.Category)); cat != "" {
		q += fmt.Sprintf(" AND category = $%d", idx)
		args = append(args, cat)
		idx++
	}
	if st := strings.ToLower(strings.TrimSpace(filter.Status)); st != "" {
		q += fmt.Sprintf(" AND status = $%d", idx)
		args = append(args, st)
		idx++
	}
	if kb := strings.TrimSpace(filter.KBID); kb != "" {
		q += fmt.Sprintf(" AND kb_id = $%d", idx)
		args = append(args, kb)
		idx++
	}
	q += ` ORDER BY id DESC`
	rows, err := c.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]UserMemoryRecord, 0)
	for rows.Next() {
		rec, err := scanUserMemoryRow(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}

func (c *Client) GetUserMemory(ctx context.Context, userID int, memoryUID string) (UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return UserMemoryRecord{}, errors.New("admin store is not initialized")
	}
	row := c.db.QueryRowContext(
		ctx,
		`SELECT `+userMemorySelectColumns+` FROM user_memories WHERE user_id = $1 AND memory_uid = $2 AND deleted_at IS NULL`,
		userID, strings.TrimSpace(memoryUID),
	)
	rec, err := scanUserMemoryRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMemoryRecord{}, ErrMemoryNotFound
	}
	return rec, err
}

func (c *Client) UpdateUserMemory(ctx context.Context, userID int, memoryUID string, input UpdateUserMemoryInput) (UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return UserMemoryRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return UserMemoryRecord{}, err
	}
	existing, err := c.GetUserMemory(ctx, userID, memoryUID)
	if err != nil {
		return UserMemoryRecord{}, err
	}
	cat := existing.Category
	if input.Category != nil && strings.TrimSpace(*input.Category) != "" {
		cat = strings.ToLower(strings.TrimSpace(*input.Category))
		if _, ok := allowedMemoryCategories[cat]; !ok {
			return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "invalid memory category"}
		}
	}
	title := existing.Title
	if input.Title != nil {
		if strings.TrimSpace(*input.Title) == "" {
			return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "title cannot be empty"}
		}
		title = strings.TrimSpace(*input.Title)
	}
	content := existing.Content
	if input.Content != nil {
		if strings.TrimSpace(*input.Content) == "" {
			return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "content cannot be empty"}
		}
		content = strings.TrimSpace(*input.Content)
	}
	conf := existing.Confidence
	if input.Confidence != nil {
		if *input.Confidence < 0 || *input.Confidence > 100 {
			return UserMemoryRecord{}, &Stage22ValidationError{Code: "INVALID_MEMORY", Message: "confidence must be between 0 and 100"}
		}
		conf = *input.Confidence
	}

	row := c.db.QueryRowContext(
		ctx,
		`UPDATE user_memories
		 SET category = $1, title = $2, content = $3, confidence = $4, updated_at = $5
		 WHERE user_id = $6 AND memory_uid = $7 AND deleted_at IS NULL
		 RETURNING `+userMemorySelectColumns,
		cat, title, content, conf, time.Now().UTC(), userID, existing.MemoryUID,
	)
	rec, err := scanUserMemoryRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMemoryRecord{}, ErrMemoryNotFound
	}
	return rec, err
}

func (c *Client) ApproveUserMemory(ctx context.Context, userID int, memoryUID string) (UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return UserMemoryRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return UserMemoryRecord{}, err
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE user_memories
		 SET status = 'active', approved_at = $1, archived_at = NULL, updated_at = $1
		 WHERE user_id = $2 AND memory_uid = $3 AND deleted_at IS NULL
		 RETURNING `+userMemorySelectColumns,
		now, userID, strings.TrimSpace(memoryUID),
	)
	rec, err := scanUserMemoryRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMemoryRecord{}, ErrMemoryNotFound
	}
	return rec, err
}

func (c *Client) ArchiveUserMemory(ctx context.Context, userID int, memoryUID string) (UserMemoryRecord, error) {
	if c == nil || c.db == nil {
		return UserMemoryRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return UserMemoryRecord{}, err
	}
	now := time.Now().UTC()
	row := c.db.QueryRowContext(
		ctx,
		`UPDATE user_memories
		 SET status = 'archived', archived_at = $1, updated_at = $1
		 WHERE user_id = $2 AND memory_uid = $3 AND deleted_at IS NULL
		 RETURNING `+userMemorySelectColumns,
		now, userID, strings.TrimSpace(memoryUID),
	)
	rec, err := scanUserMemoryRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return UserMemoryRecord{}, ErrMemoryNotFound
	}
	return rec, err
}

func (c *Client) SoftDeleteUserMemory(ctx context.Context, userID int, memoryUID string) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	now := time.Now().UTC()
	res, err := c.db.ExecContext(
		ctx,
		`UPDATE user_memories SET deleted_at = $1, updated_at = $1 WHERE user_id = $2 AND memory_uid = $3 AND deleted_at IS NULL`,
		now, userID, strings.TrimSpace(memoryUID),
	)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrMemoryNotFound
	}
	return nil
}

func (c *Client) ExportUserMemories(ctx context.Context, userID int) ([]UserMemoryRecord, error) {
	return c.ListUserMemories(ctx, userID, UserMemoryFilter{})
}
