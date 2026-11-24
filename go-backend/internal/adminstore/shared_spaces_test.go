package adminstore

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func spaceCols() []string {
	return []string{"id", "space_uid", "name", "description", "owner_user_id", "owner_subject", "is_enabled", "created_at", "updated_at"}
}

func inviteCols() []string {
	return []string{"id", "invite_uid", "space_uid", "code_prefix", "role", "max_uses", "used_count", "expires_at", "revoked_at", "created_by", "created_at"}
}

func memoryCols() []string {
	return []string{
		"id", "memory_uid", "user_id", "user_subject", "kb_id", "session_uid",
		"category", "title", "content", "confidence", "status", "source",
		"approved_at", "archived_at", "created_at", "updated_at",
	}
}

func TestStage22InviteCodeHashRedeemAndAuditScrub(t *testing.T) {
	now := time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC)
	var captured [][]driver.NamedValue
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "FROM space_members sm",
				cols:     []string{"role", "grant_version"},
				rows:     [][]driver.Value{{"owner", int64(1)}},
			},
			{
				matchSQL: "INSERT INTO space_invites",
				cols:     inviteCols(),
				rows: [][]driver.Value{{
					int64(1), "inv_1", "sp_1", "gi_inv_1234567", "contributor",
					int64(2), int64(0), nil, nil, int64(1), now,
				}},
			},
			// Redeem step 1: select invite by code_hash
			{
				matchSQL: "FROM space_invites i",
				cols:     []string{"invite_uid", "space_uid", "role", "max_uses", "used_count", "expires_at", "revoked_at", "created_by"},
				rows:     [][]driver.Value{{"inv_1", "sp_1", "contributor", int64(2), int64(0), nil, nil, int64(1)}},
			},
			// Redeem step 2: atomic used_count < max_uses update
			{
				matchSQL: "UPDATE space_invites",
				cols:     []string{"used_count"},
				rows:     [][]driver.Value{{int64(1)}},
			},
			// Redeem step 3: check existing space_members
			{
				matchSQL: "SELECT member_uid, role, status, grant_version FROM space_members",
				cols:     []string{"member_uid", "role", "status", "grant_version"},
				rows:     nil,
			},
			// Redeem step 4: insert space_members
			{
				matchSQL: "INSERT INTO space_members",
			},
			// Redeem step 5: select shared_spaces
			{
				matchSQL: "FROM shared_spaces WHERE space_uid",
				cols:     spaceCols(),
				rows:     [][]driver.Value{{int64(1), "sp_1", "Team Alpha", "desc", int64(1), "alice", true, now, now}},
			},
			// Exhausted invite test
			{
				matchSQL: "FROM space_invites i",
				cols:     []string{"invite_uid", "space_uid", "role", "max_uses", "used_count", "expires_at", "revoked_at", "created_by"},
				rows:     [][]driver.Value{{"inv_1", "sp_1", "contributor", int64(2), int64(2), nil, nil, int64(1)}},
			},
		},
	}

	db := sql.OpenDB(paramCaptureConnector{s: script, params: &captured})
	defer db.Close()
	client := &Client{db: db}

	inv, plainCode, err := client.CreateSpaceInvite(context.Background(), CreateSpaceInviteInput{
		SpaceUID: "sp_1",
		Role:     "contributor",
		MaxUses:  2,
		ActorID:  1,
	})
	if err != nil {
		t.Fatalf("CreateSpaceInvite failed: %v", err)
	}
	if !strings.HasPrefix(plainCode, "gi_inv_") || len(plainCode) != 31 {
		t.Fatalf("unexpected invite code format: %q", plainCode)
	}
	// Verify DB received SHA-256 hex digest, not plaintext
	expectedSum := sha256.Sum256([]byte(plainCode))
	expectedHash := hex.EncodeToString(expectedSum[:])
	storedHash, _ := captured[1][3].Value.(string)
	if storedHash != expectedHash || storedHash == plainCode {
		t.Fatalf("expected SHA-256 hash %s, got %v", expectedHash, storedHash)
	}
	if inv.CodePrefix == "" {
		t.Fatalf("expected non-empty code_prefix")
	}

	// Verify audit_redact scrubs gi_inv_*
	redactor := client.NewRequestRedactor(plainCode)
	scrubbed := redactor.RedactText("invite redeemed code="+plainCode, false)
	prefixScrubbed := NewAuditRedactor().RedactText("code=" + plainCode, false)
	if strings.Contains(prefixScrubbed, plainCode) || !strings.Contains(prefixScrubbed, "[REDACTED") {
		t.Fatalf("expected reKeyPrefix to scrub gi_inv_* even unregistered, got %q", prefixScrubbed)
	}
	if strings.Contains(scrubbed, plainCode) || !strings.Contains(scrubbed, "[REDACTED") {
		t.Fatalf("expected gi_inv_* scrubbed, got %q", scrubbed)
	}

	sp, err := client.RedeemSpaceInvite(context.Background(), 2, "bob", plainCode)
	if err != nil {
		t.Fatalf("RedeemSpaceInvite failed: %v", err)
	}
	if sp.SpaceUID != "sp_1" || sp.MemberRole != "contributor" || sp.GrantVersion != 1 {
		t.Fatalf("unexpected redeemed space: %+v", sp)
	}

	_, err = client.RedeemSpaceInvite(context.Background(), 3, "carol", plainCode)
	if !errors.Is(err, ErrInviteExhausted) {
		t.Fatalf("expected ErrInviteExhausted, got %v", err)
	}
}

func TestStage22VerifyReadSnapshotSpaceGrantRevoked(t *testing.T) {
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "FROM space_members sm",
				cols:     []string{"status", "grant_version"},
				rows:     [][]driver.Value{{"revoked", int64(2)}},
			},
		},
	}
	db := sql.OpenDB(mrConnector{s: script})
	defer db.Close()
	client := &Client{db: db}

	err := client.VerifyReadSnapshotActive(context.Background(), ReadSnapshot{
		SnapshotID:        "rs-1",
		SpaceUID:          "sp_1",
		SpaceGrantVersion: 1,
		UserID:            2,
	})
	if !errors.Is(err, ErrSpaceGrantRevoked) || !errors.Is(err, ErrSnapshotPinLost) {
		t.Fatalf("expected ErrSpaceGrantRevoked / ErrSnapshotPinLost, got %v", err)
	}
}

func TestStage22UserMemoryStrictPartitioning(t *testing.T) {
	now := time.Date(2026, 11, 24, 15, 0, 0, 0, time.UTC)
	var captured [][]driver.NamedValue
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "INSERT INTO user_memories",
				cols:     memoryCols(),
				rows: [][]driver.Value{{
					int64(1), "mem_1", int64(10), "alice", nil, nil,
					"preference", "Concise", "Prefer concise answers", int64(90), "pending_review", "manual",
					nil, nil, now, now,
				}},
			},
			{
				matchSQL: "WHERE user_id = $1 AND memory_uid = $2",
				cols:     memoryCols(),
				rows:     nil,
			},
		},
	}
	db := sql.OpenDB(paramCaptureConnector{s: script, params: &captured})
	defer db.Close()
	client := &Client{db: db}

	mem, err := client.CreateUserMemory(context.Background(), CreateUserMemoryInput{
		UserID:      10,
		UserSubject: "alice",
		Category:    "preference",
		Title:       "Concise",
		Content:     "Prefer concise answers",
	})
	if err != nil {
		t.Fatalf("CreateUserMemory failed: %v", err)
	}
	if mem.Status != "pending_review" || mem.UserID != 10 {
		t.Fatalf("unexpected memory record: %+v", mem)
	}

	// Cross-user read returns ErrMemoryNotFound and queries with user_id=20
	_, err = client.GetUserMemory(context.Background(), 20, "mem_1")
	if !errors.Is(err, ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound for cross-user read, got %v", err)
	}
	if uidArg, _ := captured[1][0].Value.(int64); uidArg != 20 {
		t.Fatalf("expected user_id=20 filter arg, got %v", captured[1][0].Value)
	}
}
