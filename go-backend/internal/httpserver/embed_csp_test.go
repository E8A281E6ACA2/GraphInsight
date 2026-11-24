package httpserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNormalizeOriginStrictB10(t *testing.T) {
	validCases := []struct {
		in   string
		want string
	}{
		{"https://Portal.Example.COM", "https://portal.example.com"},
		{"https://example.com/", "https://example.com"},
		{"http://localhost:80", "http://localhost"},
		{"https://app.example.com:443/", "https://app.example.com"},
		{"https://[::1]:8443", "https://[::1]:8443"},
		{"https://[::1]/", "https://[::1]"},
		{"http://127.0.0.1:5173", "http://127.0.0.1:5173"},
	}
	for _, tc := range validCases {
		got, err := NormalizeOrigin(tc.in)
		if err != nil || got != tc.want {
			t.Fatalf("NormalizeOrigin(%q) = (%q, %v), want (%q, nil)", tc.in, got, err, tc.want)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"*",
		"https://*.example.com",
		"https://example.com/*",
		"http://host:443",
		"https://host:80",
		"https://[::1",
		"https://::1",
		"https://example.com/app",
		"https://example.com/embed/",
		"https://example.com//",
		"https://example.com?x=1",
		"https://example.com#frag",
		"https://user:pass@example.com",
		"javascript:alert(1)",
		"ws://example.com",
		"file:///etc/passwd",
		"example.com",
		"https://example.com:0",
		"https://example.com:65536",
		"https://example.com:abc",
	}
	for _, raw := range invalidCases {
		if got, err := NormalizeOrigin(raw); err == nil {
			t.Fatalf("expected ErrInvalidOrigin for %q, got %q", raw, got)
		}
	}
}

func TestBuildFrameAncestorsCSPAndMatchRequestOrigin(t *testing.T) {
	if got := BuildFrameAncestorsCSP(nil); got != "frame-ancestors 'none'" {
		t.Fatalf("expected fail-closed CSP for empty origins, got %q", got)
	}
	if got := BuildFrameAncestorsCSP([]string{"https://portal.example.com/", "https://docs.example.com"}); got != "frame-ancestors 'self' https://portal.example.com https://docs.example.com" {
		t.Fatalf("unexpected CSP: %q", got)
	}

	// Empty allowlist always fails closed
	req := httptest.NewRequest(http.MethodPost, "https://api.example.com/api/v1/embed/widgets/ew-1/chat", nil)
	req.Header.Set("Origin", "https://portal.example.com")
	if _, ok := MatchRequestOrigin(req, nil); ok {
		t.Fatal("expected empty allowlist to fail closed")
	}

	// Allowed origin passes
	if origin, ok := MatchRequestOrigin(req, []string{"https://portal.example.com"}); !ok || origin != "https://portal.example.com" {
		t.Fatalf("expected allowed origin to match, got (%q, %v)", origin, ok)
	}

	// Evil origin fails closed
	evilReq := httptest.NewRequest(http.MethodPost, "https://api.example.com/api/v1/embed/widgets/ew-1/chat", nil)
	evilReq.Header.Set("Origin", "https://evil.example.com")
	if _, ok := MatchRequestOrigin(evilReq, []string{"https://portal.example.com"}); ok {
		t.Fatal("expected disallowed origin to be rejected")
	}

	// Missing Origin and Referer fails closed
	noHdrReq := httptest.NewRequest(http.MethodPost, "https://api.example.com/api/v1/embed/widgets/ew-1/chat", nil)
	if _, ok := MatchRequestOrigin(noHdrReq, []string{"https://portal.example.com"}); ok {
		t.Fatal("expected missing Origin/Referer to fail closed")
	}
}
