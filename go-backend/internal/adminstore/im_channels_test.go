package adminstore

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestIMWebhookChannelStoreEncryptionAndNonceReplay(t *testing.T) {
	secretKey := "stage20-admin-secret-key-for-aead"
	now := time.Now().UTC()
	rawSecret := "whsec_live_super_secret_token_9988"
	encSecret, err := EncryptModelAPIKey(secretKey, rawSecret)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(encSecret, "enc:v1:") || strings.Contains(encSecret, rawSecret) {
		t.Fatalf("expected encrypted AEAD ciphertext, got %q", encSecret)
	}

	cols := []string{
		"id", "channel_uid", "provider", "name", "description", "signing_secret_encrypted",
		"signing_secret_masked", "kb_ids_json", "agent_uid", "owner_user_id", "owner_subject",
		"auth_version", "is_enabled", "deleted_at", "last_event_at", "total_events",
		"created_by", "updated_by", "created_at", "updated_at",
	}

	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "insert into im_webhook_channels",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "imc-slack1", "slack", "Support Slack", "helpdesk", encSecret,
					MaskModelAPIKey(rawSecret), `["kb-alpha"]`, nil, int64(1), "admin",
					int64(2), true, nil, nil, int64(0),
					int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "from im_webhook_channels where deleted_at is null order by id desc",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "imc-slack1", "slack", "Support Slack", "helpdesk", encSecret,
					MaskModelAPIKey(rawSecret), `["kb-alpha"]`, nil, int64(1), "admin",
					int64(2), true, nil, nil, int64(0),
					int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "from im_webhook_channels",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "imc-slack1", "slack", "Support Slack", "helpdesk", encSecret,
					MaskModelAPIKey(rawSecret), `["kb-alpha"]`, nil, int64(1), "admin",
					int64(2), true, nil, nil, int64(0),
					int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "set signing_secret_encrypted",
				cols:     cols,
				rows: [][]driver.Value{{
					int64(1), "imc-slack1", "slack", "Support Slack", "helpdesk", encSecret,
					MaskModelAPIKey("rotated_secret_value_1122"), `["kb-alpha"]`, nil, int64(1), "admin",
					int64(2), true, nil, nil, int64(0),
					int64(1), int64(1), now, now,
				}},
			},
			{
				matchSQL: "delete from webhook_nonces",
			},
			{
				matchSQL: "insert into webhook_nonces",
			},
			{
				matchSQL: "delete from webhook_nonces",
			},
			{
				matchSQL: "insert into webhook_nonces",
				err:      errors.New("UNIQUE constraint failed: webhook_nonces"),
			},
		},
	}

	c := &Client{db: sql.OpenDB(mrConnector{s: script})}
	created, revealedOnce, err := c.CreateIMWebhookChannel(context.Background(), CreateIMWebhookChannelInput{
		ChannelUID:    "imc-slack1",
		Provider:      "slack",
		Name:          "Support Slack",
		Description:   "helpdesk",
		SigningSecret: rawSecret,
		KBIDs:         []string{"kb-alpha"},
		OwnerUserID:   1,
		OwnerSubject:  "admin",
		AuthVersion:   2,
	}, secretKey)
	if err != nil || revealedOnce != rawSecret || created.SigningSecretMasked == rawSecret {
		t.Fatalf("CreateIMWebhookChannel failed: err=%v rec=%+v", err, created)
	}

	listed, err := c.ListIMWebhookChannels(context.Background())
	if err != nil || len(listed) != 1 || strings.Contains(listed[0].SigningSecretMasked, "super_secret") {
		t.Fatalf("ListIMWebhookChannels failed or leaked secret: err=%v list=%+v", err, listed)
	}

	activeRec, decrypted, err := c.GetActiveIMWebhookChannelWithSecret(context.Background(), "slack", "imc-slack1", secretKey)
	if err != nil || decrypted != rawSecret || activeRec.ChannelUID != "imc-slack1" {
		t.Fatalf("GetActiveIMWebhookChannelWithSecret failed: err=%v dec=%q", err, decrypted)
	}

	actor := 1
	rotRec, rotPlain, err := c.RotateIMWebhookChannelSecret(context.Background(), "imc-slack1", "rotated_secret_value_1122", secretKey, &actor)
	if err != nil || rotPlain != "rotated_secret_value_1122" || !strings.Contains(rotRec.SigningSecretMasked, "1122") {
		t.Fatalf("RotateIMWebhookChannelSecret failed: err=%v rec=%+v", err, rotRec)
	}

	firstOK, err := c.RecordWebhookNonceOnce(context.Background(), "slack", "imc-slack1", strings.Repeat("a", 64), now.Add(10*time.Minute))
	if err != nil || !firstOK {
		t.Fatalf("expected first nonce accepted, got (%v, %v)", firstOK, err)
	}
	replayOK, err := c.RecordWebhookNonceOnce(context.Background(), "slack", "imc-slack1", strings.Repeat("a", 64), now.Add(10*time.Minute))
	if err != nil || replayOK {
		t.Fatalf("expected replay nonce (false, nil), got (%v, %v)", replayOK, err)
	}
}
