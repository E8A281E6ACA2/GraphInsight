package adminstore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
)

func TestModelCryptoAEADRoundTripAndTamper(t *testing.T) {
	secret := "  stage13-test-admin-secret-key  "
	key, err := DeriveModelRegistryAEADKey(secret)
	if err != nil {
		t.Fatalf("DeriveModelRegistryAEADKey: %v", err)
	}
	expected := sha256.Sum256([]byte("graphinsight:model-registry:aead:v1:stage13-test-admin-secret-key"))
	if hex.EncodeToString(key) != hex.EncodeToString(expected[:]) {
		t.Fatalf("KDF mismatch: got %x want %x", key, expected)
	}

	if _, err := DeriveModelRegistryAEADKey("   "); !errors.Is(err, ErrModelCryptoUnavailable) {
		t.Fatalf("expected ErrModelCryptoUnavailable, got %v", err)
	}
	if _, err := EncryptModelAPIKey("", "sk-1234567890"); !errors.Is(err, ErrModelCryptoUnavailable) {
		t.Fatalf("expected ErrModelCryptoUnavailable on encrypt, got %v", err)
	}

	emptyEnc, err := EncryptModelAPIKey(secret, "   ")
	if err != nil || emptyEnc != "" {
		t.Fatalf("expected empty ciphertext for blank key, got %q err=%v", emptyEnc, err)
	}
	emptyDec, err := DecryptModelAPIKey(secret, "")
	if err != nil || emptyDec != "" {
		t.Fatalf("expected empty plaintext for empty ciphertext, got %q err=%v", emptyDec, err)
	}

	plain := "sk-proj-alpha-9876543210-zyxw"
	c1, err := EncryptModelAPIKey(secret, plain)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey #1: %v", err)
	}
	c2, err := EncryptModelAPIKey(secret, plain)
	if err != nil {
		t.Fatalf("EncryptModelAPIKey #2: %v", err)
	}
	if !strings.HasPrefix(c1, "enc:v1:") || !strings.HasPrefix(c2, "enc:v1:") {
		t.Fatalf("missing enc:v1: prefix: %q / %q", c1, c2)
	}
	if c1 == c2 {
		t.Fatalf("random 12-byte GCM nonce must differ across encryptions")
	}
	dec1, err := DecryptModelAPIKey(secret, c1)
	if err != nil || dec1 != plain {
		t.Fatalf("DecryptModelAPIKey mismatch: got %q err=%v", dec1, err)
	}

	// Wrong key -> fail closed
	if _, err := DecryptModelAPIKey("wrong-secret-key", c1); !errors.Is(err, ErrModelDecryptFailed) {
		t.Fatalf("expected ErrModelDecryptFailed with wrong key, got %v", err)
	}
	// Tampered ciphertext -> fail closed
	b := []byte(c1)
	if b[len(b)-1] == 'A' {
		b[len(b)-1] = 'B'
	} else {
		b[len(b)-1] = 'A'
	}
	if _, err := DecryptModelAPIKey(secret, string(b)); !errors.Is(err, ErrModelDecryptFailed) {
		t.Fatalf("expected ErrModelDecryptFailed on tampered payload, got %v", err)
	}
	// Invalid prefix / truncated -> fail closed
	for _, bad := range []string{"raw-plaintext-key", "enc:v1:", "enc:v1:abc", "enc:v1:!!!notb64!!!"} {
		if _, err := DecryptModelAPIKey(secret, bad); !errors.Is(err, ErrModelDecryptFailed) {
			t.Fatalf("expected ErrModelDecryptFailed for %q, got %v", bad, err)
		}
	}
}

func TestMaskModelAPIKey(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"short", "****"},
		{"12345678", "****"},
		{"sk-abcd1234wxyz", "sk-a****wxyz"},
	}
	for _, tc := range cases {
		if got := MaskModelAPIKey(tc.in); got != tc.want {
			t.Fatalf("MaskModelAPIKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
