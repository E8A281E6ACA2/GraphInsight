package httpserver

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

var ErrInvalidOrigin = errors.New("invalid origin")

func isValidHostnameLabelChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-'
}

func isValidOriginHostname(host string) bool {
	if host == "" || len(host) > 253 {
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasSuffix(host, ".") {
		return false
	}
	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 {
			return false
		}
		if strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return false
		}
		for _, ch := range label {
			if !isValidHostnameLabelChar(ch) {
				return false
			}
		}
	}
	return true
}

// NormalizeOrigin enforces strict B10 RFC 6454 origin canonicalization.
func NormalizeOrigin(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrInvalidOrigin
	}
	if strings.ContainsAny(s, "*?#@ \t\r\n\\") {
		return "", ErrInvalidOrigin
	}

	schemeIdx := strings.Index(s, "://")
	if schemeIdx <= 0 {
		return "", ErrInvalidOrigin
	}
	scheme := strings.ToLower(s[:schemeIdx])
	if scheme != "http" && scheme != "https" {
		return "", ErrInvalidOrigin
	}

	rest := s[schemeIdx+3:]
	if rest == "" {
		return "", ErrInvalidOrigin
	}
	if strings.HasSuffix(rest, "/") {
		rest = strings.TrimSuffix(rest, "/")
	}
	if rest == "" || strings.Contains(rest, "/") {
		return "", ErrInvalidOrigin
	}

	var hostOut string
	var portStr string

	if strings.HasPrefix(rest, "[") {
		closeIdx := strings.Index(rest, "]")
		if closeIdx <= 1 {
			return "", ErrInvalidOrigin
		}
		ipLiteral := rest[1:closeIdx]
		ip := net.ParseIP(ipLiteral)
		if ip == nil || !strings.Contains(ipLiteral, ":") {
			return "", ErrInvalidOrigin
		}
		hostOut = "[" + strings.ToLower(ipLiteral) + "]"
		tail := rest[closeIdx+1:]
		if tail != "" {
			if !strings.HasPrefix(tail, ":") || len(tail) == 1 {
				return "", ErrInvalidOrigin
			}
			portStr = tail[1:]
		}
	} else {
		if strings.Contains(rest, "]") {
			return "", ErrInvalidOrigin
		}
		colonCount := strings.Count(rest, ":")
		if colonCount > 1 {
			return "", ErrInvalidOrigin
		}
		hostPart := rest
		if colonCount == 1 {
			parts := strings.SplitN(rest, ":", 2)
			hostPart = parts[0]
			portStr = parts[1]
			if portStr == "" {
				return "", ErrInvalidOrigin
			}
		}
		lowerHost := strings.ToLower(hostPart)
		if !isValidOriginHostname(lowerHost) {
			return "", ErrInvalidOrigin
		}
		hostOut = lowerHost
	}

	portSuffix := ""
	if portStr != "" {
		for _, ch := range portStr {
			if ch < '0' || ch > '9' {
				return "", ErrInvalidOrigin
			}
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return "", ErrInvalidOrigin
		}
		if (scheme == "http" && port == 443) || (scheme == "https" && port == 80) {
			return "", ErrInvalidOrigin
		}
		if !((scheme == "http" && port == 80) || (scheme == "https" && port == 443)) {
			portSuffix = ":" + strconv.Itoa(port)
		}
	}

	return scheme + "://" + hostOut + portSuffix, nil
}

func NormalizeOriginList(rawOrigins []string) ([]string, error) {
	if len(rawOrigins) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(rawOrigins))
	out := make([]string, 0, len(rawOrigins))
	for _, raw := range rawOrigins {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		norm, err := NormalizeOrigin(raw)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

// BuildFrameAncestorsCSP returns a fail-closed Content-Security-Policy frame-ancestors directive.
func BuildFrameAncestorsCSP(origins []string) string {
	clean := make([]string, 0, len(origins))
	seen := make(map[string]struct{}, len(origins))
	for _, raw := range origins {
		norm, err := NormalizeOrigin(raw)
		if err != nil {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		clean = append(clean, norm)
	}
	if len(clean) == 0 {
		return "frame-ancestors 'none'"
	}
	return "frame-ancestors 'self' " + strings.Join(clean, " ")
}

func ApplyEmbedSecurityHeaders(w http.ResponseWriter, origins []string) {
	if w == nil {
		return
	}
	w.Header().Set("Content-Security-Policy", BuildFrameAncestorsCSP(origins))
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func extractNormalizedRequestOrigin(r *http.Request) (string, bool, error) {
	if r == nil {
		return "", false, nil
	}
	if rawOrigin := strings.TrimSpace(r.Header.Get("Origin")); rawOrigin != "" {
		norm, err := NormalizeOrigin(rawOrigin)
		return norm, true, err
	}
	if rawRef := strings.TrimSpace(r.Header.Get("Referer")); rawRef != "" {
		parsed, err := url.Parse(rawRef)
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return "", true, ErrInvalidOrigin
		}
		norm, err := NormalizeOrigin(parsed.Scheme + "://" + parsed.Host)
		return norm, true, err
	}
	return "", false, nil
}

func matchesSelfHostOrigin(r *http.Request, normalizedOrigin string) bool {
	if r == nil || strings.TrimSpace(r.Host) == "" {
		return false
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https") {
		scheme = "https"
	}
	selfOrigin, err := NormalizeOrigin(scheme + "://" + strings.TrimSpace(r.Host))
	if err != nil {
		return false
	}
	return normalizedOrigin == selfOrigin
}

// MatchRequestOrigin verifies the request Origin (or Referer origin) against the widget allowlist.
// Empty allowlist always fails closed.
func MatchRequestOrigin(r *http.Request, allowedOrigins []string) (string, bool) {
	cleanAllowed, err := NormalizeOriginList(allowedOrigins)
	if err != nil || len(cleanAllowed) == 0 {
		return "", false
	}
	origin, present, err := extractNormalizedRequestOrigin(r)
	if err != nil || !present {
		return "", false
	}
	for _, allowed := range cleanAllowed {
		if origin == allowed {
			return origin, true
		}
	}
	if matchesSelfHostOrigin(r, origin) {
		return origin, true
	}
	return "", false
}
