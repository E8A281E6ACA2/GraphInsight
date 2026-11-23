package httpserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"graphinsight/go-backend/internal/adminstore"
)

var errAdminJWTInvalid = errors.New("invalid admin jwt")
var errAdminJWTExpired = errors.New("expired admin jwt")

type adminJWTClaims struct {
	Subject        string
	ExpiresAt      time.Time
	UID            int64
	HasUID         bool
	AuthVersion    int64
	HasAuthVersion bool
}

func (c adminJWTClaims) authVersionCheck(enforce bool) adminstore.AuthVersionCheck {
	return adminstore.AuthVersionCheck{
		Enforce:        enforce,
		HasUID:         c.HasUID,
		UID:            c.UID,
		HasAuthVersion: c.HasAuthVersion,
		AuthVersion:    c.AuthVersion,
	}
}

type adminJWTVerifier struct {
	secret []byte
	now    func() time.Time
}

func newAdminJWTVerifier(secret string) adminJWTVerifier {
	return adminJWTVerifier{
		secret: []byte(secret),
		now:    time.Now,
	}
}

func signAdminJWTPayload(payload map[string]interface{}, secret string) (string, error) {
	header := map[string]string{"alg": "HS256", "typ": "JWT"}
	headerBytes, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	headerPart := base64.RawURLEncoding.EncodeToString(headerBytes)
	payloadPart := base64.RawURLEncoding.EncodeToString(payloadBytes)
	signingInput := headerPart + "." + payloadPart
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(signingInput))
	signaturePart := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return signingInput + "." + signaturePart, nil
}

func issueAdminJWT(subject string, secret string, expiresAt time.Time) (string, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return "", errAdminJWTInvalid
	}
	return signAdminJWTPayload(map[string]interface{}{
		"sub": subject,
		"exp": expiresAt.Unix(),
	}, secret)
}

func issueAdminJWTWithAuthVersion(subject string, userID int64, authVersion int64, secret string, expiresAt time.Time) (string, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" || userID < 1 || authVersion < 1 {
		return "", errAdminJWTInvalid
	}
	return signAdminJWTPayload(map[string]interface{}{
		"sub": subject,
		"uid": userID,
		"av":  authVersion,
		"exp": expiresAt.Unix(),
	}, secret)
}

func parseStrictPositiveInt64Claim(raw json.RawMessage, field string) (int64, bool, error) {
	if len(raw) == 0 {
		return 0, false, nil
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, false, fmt.Errorf("%w: empty %s", errAdminJWTInvalid, field)
	}
	for _, ch := range trimmed {
		if ch < '0' || ch > '9' {
			return 0, false, fmt.Errorf("%w: non-integer %s", errAdminJWTInvalid, field)
		}
	}
	val, err := strconv.ParseInt(string(trimmed), 10, 64)
	if err != nil || val < 1 {
		return 0, false, fmt.Errorf("%w: invalid %s", errAdminJWTInvalid, field)
	}
	return val, true, nil
}

func (v adminJWTVerifier) verify(token string) (adminJWTClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return adminJWTClaims{}, errAdminJWTInvalid
	}

	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return adminJWTClaims{}, fmt.Errorf("%w: decode header", errAdminJWTInvalid)
	}
	var header struct {
		Algorithm string `json:"alg"`
		Type      string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return adminJWTClaims{}, fmt.Errorf("%w: parse header", errAdminJWTInvalid)
	}
	if !strings.EqualFold(header.Algorithm, "HS256") {
		return adminJWTClaims{}, fmt.Errorf("%w: unsupported alg", errAdminJWTInvalid)
	}

	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, v.secret)
	_, _ = mac.Write([]byte(signingInput))
	expectedSignature := mac.Sum(nil)
	actualSignature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return adminJWTClaims{}, fmt.Errorf("%w: decode signature", errAdminJWTInvalid)
	}
	if !hmac.Equal(actualSignature, expectedSignature) {
		return adminJWTClaims{}, fmt.Errorf("%w: signature", errAdminJWTInvalid)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return adminJWTClaims{}, fmt.Errorf("%w: decode payload", errAdminJWTInvalid)
	}
	var payload struct {
		Subject     string          `json:"sub"`
		Exp         interface{}     `json:"exp"`
		UID         json.RawMessage `json:"uid"`
		AuthVersion json.RawMessage `json:"av"`
	}
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.UseNumber()
	if err := dec.Decode(&payload); err != nil {
		return adminJWTClaims{}, fmt.Errorf("%w: parse payload", errAdminJWTInvalid)
	}
	subject := strings.TrimSpace(payload.Subject)
	if subject == "" {
		return adminJWTClaims{}, fmt.Errorf("%w: missing sub", errAdminJWTInvalid)
	}
	uid, hasUID, err := parseStrictPositiveInt64Claim(payload.UID, "uid")
	if err != nil {
		return adminJWTClaims{}, err
	}
	authVersion, hasAuthVersion, err := parseStrictPositiveInt64Claim(payload.AuthVersion, "av")
	if err != nil {
		return adminJWTClaims{}, err
	}
	expiresAt, err := parseJWTNumericDate(payload.Exp)
	if err != nil {
		return adminJWTClaims{}, err
	}
	now := time.Now
	if v.now != nil {
		now = v.now
	}
	if !expiresAt.After(now()) {
		return adminJWTClaims{}, errAdminJWTExpired
	}

	return adminJWTClaims{
		Subject:        subject,
		ExpiresAt:      expiresAt,
		UID:            uid,
		HasUID:         hasUID,
		AuthVersion:    authVersion,
		HasAuthVersion: hasAuthVersion,
	}, nil
}

func parseJWTNumericDate(value interface{}) (time.Time, error) {
	switch typed := value.(type) {
	case float64:
		if typed <= 0 {
			return time.Time{}, fmt.Errorf("%w: invalid exp", errAdminJWTInvalid)
		}
		return time.Unix(int64(typed), 0).UTC(), nil
	case json.Number:
		unixSeconds, err := typed.Int64()
		if err != nil || unixSeconds <= 0 {
			return time.Time{}, fmt.Errorf("%w: invalid exp", errAdminJWTInvalid)
		}
		return time.Unix(unixSeconds, 0).UTC(), nil
	default:
		return time.Time{}, fmt.Errorf("%w: missing exp", errAdminJWTInvalid)
	}
}
