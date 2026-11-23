package adminstore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
)

const (
	modelCiphertextPrefix = "enc:v1:"
	modelKeyKDFPrefix     = "graphinsight:model-registry:aead:v1:"
)

var (
	ErrModelCryptoUnavailable = errors.New("model registry encryption secret is unavailable")
	ErrModelDecryptFailed     = errors.New("model registry ciphertext decryption failed")
)

func DeriveModelRegistryAEADKey(adminSecretKey string) ([]byte, error) {
	trimmed := strings.TrimSpace(adminSecretKey)
	if trimmed == "" {
		return nil, ErrModelCryptoUnavailable
	}
	sum := sha256.Sum256([]byte(modelKeyKDFPrefix + trimmed))
	key := make([]byte, len(sum))
	copy(key, sum[:])
	return key, nil
}

func EncryptModelAPIKey(adminSecretKey, plaintext string) (string, error) {
	trimmedPlain := strings.TrimSpace(plaintext)
	if trimmedPlain == "" {
		return "", nil
	}
	key, err := DeriveModelRegistryAEADKey(adminSecretKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("create AES cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create GCM cipher: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	sealed := gcm.Seal(nonce, nonce, []byte(trimmedPlain), nil)
	return modelCiphertextPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

func DecryptModelAPIKey(adminSecretKey, encoded string) (string, error) {
	trimmedEnc := strings.TrimSpace(encoded)
	if trimmedEnc == "" {
		return "", nil
	}
	if !strings.HasPrefix(trimmedEnc, modelCiphertextPrefix) {
		return "", fmt.Errorf("%w: invalid ciphertext prefix", ErrModelDecryptFailed)
	}
	key, err := DeriveModelRegistryAEADKey(adminSecretKey)
	if err != nil {
		return "", err
	}
	rawPayload, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(trimmedEnc, modelCiphertextPrefix))
	if err != nil {
		return "", fmt.Errorf("%w: invalid base64 payload", ErrModelDecryptFailed)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", fmt.Errorf("%w: aes init failed", ErrModelDecryptFailed)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("%w: gcm init failed", ErrModelDecryptFailed)
	}
	nonceSize := gcm.NonceSize()
	if len(rawPayload) <= nonceSize {
		return "", fmt.Errorf("%w: truncated ciphertext", ErrModelDecryptFailed)
	}
	plainBytes, err := gcm.Open(nil, rawPayload[:nonceSize], rawPayload[nonceSize:], nil)
	if err != nil {
		return "", fmt.Errorf("%w: authentication tag mismatch", ErrModelDecryptFailed)
	}
	return string(plainBytes), nil
}

func MaskModelAPIKey(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if len(trimmed) <= 8 {
		return "****"
	}
	return trimmed[:4] + "****" + trimmed[len(trimmed)-4:]
}
