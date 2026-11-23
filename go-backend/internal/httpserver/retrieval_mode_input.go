package httpserver

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"strconv"
	"strings"
	"unicode/utf8"

	"graphinsight/go-backend/internal/adminstore"
)

// ParseRetrievalModeRequest is not mounted on any route. The gate is synthetic
// at L0; this function neither authorizes callers nor constructs a proof.
func ParseRetrievalModeRequest(writeGateOpen bool, contentTypes []string, body io.Reader) (adminstore.RetrievalModeInput, error) {
	if !writeGateOpen {
		return adminstore.RetrievalModeInput{}, adminstore.RetrievalModeUnavailable()
	}
	if !validRetrievalModeMedia(contentTypes) || body == nil {
		return adminstore.RetrievalModeInput{}, adminstore.InvalidRetrievalModeBody()
	}
	raw, err := io.ReadAll(body)
	if err != nil {
		return adminstore.RetrievalModeInput{}, adminstore.InvalidRetrievalModeBody()
	}
	return ParseRetrievalModeInput(contentTypes, raw)
}
func validRetrievalModeMedia(fields []string) bool {
	if len(fields) != 1 {
		return false
	}
	raw := fields[0]
	// Count parameter delimiters outside quoted strings before ParseMediaType
	// folds duplicate parameter names into a map (including identical values).
	quoted, escaped := false, false
	parameters := 0
	for _, c := range raw {
		if escaped {
			escaped = false
			continue
		}
		if quoted && c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			quoted = !quoted
			continue
		}
		if !quoted && c == ';' {
			parameters++
		}
	}
	if parameters > 1 {
		return false
	}
	media, params, err := mime.ParseMediaType(raw)
	if err != nil || !strings.EqualFold(media, "application/json") {
		return false
	}
	if len(params) == 0 {
		return parameters == 0
	}
	charset, ok := params["charset"]
	return parameters == 1 && len(params) == 1 && ok && strings.EqualFold(charset, "utf-8")
}
func ParseRetrievalModeInput(contentTypes []string, body []byte) (adminstore.RetrievalModeInput, error) {
	bad := func() (adminstore.RetrievalModeInput, error) {
		return adminstore.RetrievalModeInput{}, adminstore.InvalidRetrievalModeBody()
	}
	if !validRetrievalModeMedia(contentTypes) || !utf8.Valid(body) {
		return bad()
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return bad()
	}
	seen := map[string]bool{}
	var in adminstore.RetrievalModeInput
	for dec.More() {
		tok, err = dec.Token()
		if err != nil {
			return bad()
		}
		key, ok := tok.(string)
		if !ok || seen[key] {
			return bad()
		}
		seen[key] = true
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			return bad()
		}
		switch key {
		case "value":
			if json.Unmarshal(raw, &in.Value) != nil || !adminstore.ValidRetrievalModeValue(in.Value) {
				return bad()
			}
		case "expected_version":
			if len(raw) == 0 || raw[0] < '1' || raw[0] > '9' {
				return bad()
			}
			for _, c := range raw {
				if c < '0' || c > '9' {
					return bad()
				}
			}
			n, err := strconv.ParseInt(string(raw), 10, 64)
			if err != nil || n < 1 || n > adminstore.RetrievalModeMaxVersion {
				return bad()
			}
			in.ExpectedVersion = n
		default:
			return bad()
		}
	}
	tok, err = dec.Token()
	if err != nil || tok != json.Delim('}') || !seen["value"] || !seen["expected_version"] {
		return bad()
	}
	var extra any
	if dec.Decode(&extra) != io.EOF {
		return bad()
	}
	return in, nil
}
