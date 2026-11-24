package adminstore

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
)

func TestStage25BrandColorAndAssetSanitization(t *testing.T) {
	if err := ValidateBrandHexColor("#1B7F79"); err != nil {
		t.Fatalf("expected valid hex color, got %v", err)
	}
	for _, bad := range []string{"red", "#123", "#GGGGGG", "1B7F79"} {
		if !errors.Is(ValidateBrandHexColor(bad), ErrInvalidBrandColor) {
			t.Fatalf("expected ErrInvalidBrandColor for %q", bad)
		}
	}

	// Valid PNG magic bytes accepted
	validPNG := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0x00}
	outBytes, normMIME, err := ValidateAndSanitizeBrandAsset("logo", "image/png", validPNG)
	if err != nil || normMIME != "image/png" || !bytes.Equal(outBytes, validPNG) {
		t.Fatalf("expected valid PNG accepted, got err=%v mime=%s", err, normMIME)
	}

	// Fake PNG bytes rejected
	if _, _, err := ValidateAndSanitizeBrandAsset("logo", "image/png", []byte("not-a-png")); !errors.Is(err, ErrUnsafeBrandAsset) {
		t.Fatalf("expected ErrUnsafeBrandAsset for fake PNG, got %v", err)
	}

	// Oversized favicon (>128 KiB) rejected
	oversized := append([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, make([]byte, 130*1024)...)
	if _, _, err := ValidateAndSanitizeBrandAsset("favicon", "image/png", oversized); !errors.Is(err, ErrBrandAssetTooLarge) {
		t.Fatalf("expected ErrBrandAssetTooLarge for oversized favicon, got %v", err)
	}

	// SVG XSS vectors MUST ALL be rejected fail-closed
	maliciousSVGs := []string{
		`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><rect onload="alert(1)" width="10" height="10"/></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><foreignObject><div>xss</div></foreignObject></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><a href="javascript:alert(1)"><rect width="10" height="10"/></a></svg>`,
		`<svg xmlns="http://www.w3.org/2000/svg"><image href="https://evil.example/leak.png"/></svg>`,
		`<html><body>not svg</body></html>`,
	}
	for _, svg := range maliciousSVGs {
		if _, _, err := ValidateAndSanitizeBrandAsset("logo", "image/svg+xml", []byte(svg)); !errors.Is(err, ErrUnsafeBrandAsset) {
			t.Fatalf("expected ErrUnsafeBrandAsset for malicious SVG %s, got %v", svg, err)
		}
	}

	// Clean SVG passes
	cleanSVG := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#1B7F79"/></svg>`)
	if _, mime, err := ValidateAndSanitizeBrandAsset("logo", "image/svg+xml", cleanSVG); err != nil || mime != "image/svg+xml" {
		t.Fatalf("expected clean SVG accepted, got err=%v mime=%s", err, mime)
	}
}

func TestStage25BrandingStoreDefaultsFallback(t *testing.T) {
	script := &modelRegistryOfflineScript{
		steps: []modelRegistryOfflineStep{
			{
				matchSQL: "FROM system_branding_configs",
				cols: []string{
					"brand_key", "brand_name", "brand_subtitle", "browser_title", "login_heading",
					"login_subheading", "footer_copyright", "hide_powered_by", "primary_color", "accent_color",
					"logo_mime", "logo_data_b64", "favicon_mime", "favicon_data_b64",
					"login_hero_mime", "login_hero_data_b64", "updated_at",
				},
				rows: nil,
			},
		},
	}
	db := sql.OpenDB(mrConnector{s: script})
	defer db.Close()
	client := &Client{db: db}

	rec, err := client.GetSystemBranding(context.Background())
	if err != nil {
		t.Fatalf("GetSystemBranding failed: %v", err)
	}
	if rec.BrandName != "GraphInsight" || rec.PrimaryColor != "#1B7F79" || rec.HasLogo {
		t.Fatalf("unexpected default branding: %+v", rec)
	}
	_ = driver.Value(nil)
}
