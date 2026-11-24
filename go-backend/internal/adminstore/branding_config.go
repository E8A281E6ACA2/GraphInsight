package adminstore

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
)

var (
	ErrInvalidBrandColor   = errors.New("invalid brand hex color (expected #RRGGBB)")
	ErrInvalidBrandSlot    = errors.New("invalid brand asset slot")
	ErrBrandAssetTooLarge  = errors.New("brand asset exceeds maximum slot size")
	ErrUnsupportedAssetMIME = errors.New("unsupported brand asset mime type")
	ErrUnsafeBrandAsset    = errors.New("brand asset rejected by security sanitizer")
)

var (
	reBrandHexColor   = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)
	reSVGEventHandler = regexp.MustCompile(`(?i)\bon[a-z]+\s*=`)
	reSVGExternalHref = regexp.MustCompile(`(?i)(?:xlink:)?href\s*=\s*['"]?\s*https?://`)
)

var slotMaxBytes = map[string]int{
	"logo":       512 * 1024,
	"favicon":    128 * 1024,
	"login_hero": 1024 * 1024,
}

type SystemBrandingRecord struct {
	BrandKey        string `json:"brand_key"`
	BrandName       string `json:"brand_name"`
	BrandSubtitle   string `json:"brand_subtitle"`
	BrowserTitle    string `json:"browser_title"`
	LoginHeading    string `json:"login_heading"`
	LoginSubheading string `json:"login_subheading"`
	FooterCopyright string `json:"footer_copyright"`
	HidePoweredBy   bool   `json:"hide_powered_by"`
	PrimaryColor    string `json:"primary_color"`
	AccentColor     string `json:"accent_color"`
	HasLogo         bool   `json:"has_logo"`
	HasFavicon      bool   `json:"has_favicon"`
	HasLoginHero    bool   `json:"has_login_hero"`
	LogoURL         string `json:"logo_url,omitempty"`
	FaviconURL      string `json:"favicon_url,omitempty"`
	LoginHeroURL    string `json:"login_hero_url,omitempty"`
	UpdatedAtUnix   int64  `json:"updated_at_unix"`
	UpdatedAt       string `json:"updated_at"`
}

type UpsertBrandingInput struct {
	BrandName       string
	BrandSubtitle   string
	BrowserTitle    string
	LoginHeading    string
	LoginSubheading string
	FooterCopyright string
	HidePoweredBy   bool
	PrimaryColor    string
	AccentColor     string
}

func DefaultSystemBranding() SystemBrandingRecord {
	return SystemBrandingRecord{
		BrandKey:        "default",
		BrandName:       "GraphInsight",
		BrandSubtitle:   "知识库工作台",
		BrowserTitle:    "GraphInsight · 知识图谱智能工作台",
		LoginHeading:    "沉淀团队知识，洞察深层关联",
		LoginSubheading: "将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。",
		FooterCopyright: "企业级数据隔离保护 · 全链路操作可追溯",
		HidePoweredBy:   false,
		PrimaryColor:    "#1B7F79",
		AccentColor:     "#2563EB",
		UpdatedAtUnix:   0,
	}
}

func ValidateBrandHexColor(raw string) error {
	if !reBrandHexColor.MatchString(strings.TrimSpace(raw)) {
		return ErrInvalidBrandColor
	}
	return nil
}

func normalizeBrandMIME(raw string) string {
	clean := strings.ToLower(strings.TrimSpace(strings.Split(raw, ";")[0]))
	if clean == "image/vnd.microsoft.icon" {
		return "image/x-icon"
	}
	return clean
}

func sanitizeSVGPayload(rawBytes []byte) ([]byte, error) {
	trimmed := bytes.TrimSpace(rawBytes)
	if len(trimmed) == 0 {
		return nil, ErrUnsafeBrandAsset
	}
	lower := strings.ToLower(string(trimmed))
	for _, banned := range []string{"<script", "<foreignobject", "<iframe", "<embed", "<object", "javascript:", "vbscript:", "data:text/html"} {
		if strings.Contains(lower, banned) {
			return nil, fmt.Errorf("%w: forbidden SVG construct %s", ErrUnsafeBrandAsset, banned)
		}
	}
	if reSVGEventHandler.Match(trimmed) {
		return nil, fmt.Errorf("%w: inline event handler attribute disallowed", ErrUnsafeBrandAsset)
	}
	if reSVGExternalHref.Match(trimmed) {
		return nil, fmt.Errorf("%w: external http/https href disallowed in SVG", ErrUnsafeBrandAsset)
	}

	decoder := xml.NewDecoder(bytes.NewReader(trimmed))
	sawRoot := false
	for {
		tok, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%w: malformed SVG XML", ErrUnsafeBrandAsset)
		}
		switch t := tok.(type) {
		case xml.StartElement:
			nameLow := strings.ToLower(strings.TrimSpace(t.Name.Local))
			if !sawRoot {
				if nameLow != "svg" {
					return nil, fmt.Errorf("%w: SVG root element must be <svg>", ErrUnsafeBrandAsset)
				}
				sawRoot = true
			}
			if nameLow == "script" || nameLow == "foreignobject" || nameLow == "iframe" || nameLow == "embed" || nameLow == "object" {
				return nil, fmt.Errorf("%w: forbidden SVG element <%s>", ErrUnsafeBrandAsset, nameLow)
			}
			for _, attr := range t.Attr {
				aName := strings.ToLower(strings.TrimSpace(attr.Name.Local))
				aVal := strings.ToLower(strings.TrimSpace(attr.Value))
				if strings.HasPrefix(aName, "on") {
					return nil, fmt.Errorf("%w: event handler attribute %s disallowed", ErrUnsafeBrandAsset, aName)
				}
				if (aName == "href" || strings.HasSuffix(aName, ":href")) && (strings.HasPrefix(aVal, "http://") || strings.HasPrefix(aVal, "https://") || strings.HasPrefix(aVal, "javascript:") || strings.HasPrefix(aVal, "vbscript:") || strings.HasPrefix(aVal, "data:text/html")) {
					return nil, fmt.Errorf("%w: unsafe SVG href attribute", ErrUnsafeBrandAsset)
				}
				if strings.Contains(aVal, "javascript:") || strings.Contains(aVal, "vbscript:") {
					return nil, fmt.Errorf("%w: unsafe script URI in SVG attribute", ErrUnsafeBrandAsset)
				}
			}
		}
	}
	if !sawRoot {
		return nil, fmt.Errorf("%w: missing <svg> root", ErrUnsafeBrandAsset)
	}
	return trimmed, nil
}

func ValidateAndSanitizeBrandAsset(slot string, mimeType string, rawBytes []byte) ([]byte, string, error) {
	cleanSlot := strings.ToLower(strings.TrimSpace(slot))
	maxCap, ok := slotMaxBytes[cleanSlot]
	if !ok {
		return nil, "", ErrInvalidBrandSlot
	}
	if len(rawBytes) == 0 {
		return nil, "", fmt.Errorf("%w: empty asset payload", ErrUnsafeBrandAsset)
	}
	if len(rawBytes) > maxCap {
		return nil, "", ErrBrandAssetTooLarge
	}

	normMIME := normalizeBrandMIME(mimeType)
	switch normMIME {
	case "image/png":
		if len(rawBytes) < 8 || !bytes.HasPrefix(rawBytes, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}) {
			return nil, "", fmt.Errorf("%w: invalid PNG magic bytes", ErrUnsafeBrandAsset)
		}
		return rawBytes, normMIME, nil
	case "image/jpeg":
		if len(rawBytes) < 3 || rawBytes[0] != 0xff || rawBytes[1] != 0xd8 || rawBytes[2] != 0xff {
			return nil, "", fmt.Errorf("%w: invalid JPEG magic bytes", ErrUnsafeBrandAsset)
		}
		return rawBytes, normMIME, nil
	case "image/webp":
		if len(rawBytes) < 12 || !bytes.HasPrefix(rawBytes, []byte("RIFF")) || string(rawBytes[8:12]) != "WEBP" {
			return nil, "", fmt.Errorf("%w: invalid WEBP magic bytes", ErrUnsafeBrandAsset)
		}
		return rawBytes, normMIME, nil
	case "image/x-icon":
		if len(rawBytes) < 4 || rawBytes[0] != 0x00 || rawBytes[1] != 0x00 || rawBytes[2] != 0x01 || rawBytes[3] != 0x00 {
			return nil, "", fmt.Errorf("%w: invalid ICO magic bytes", ErrUnsafeBrandAsset)
		}
		return rawBytes, normMIME, nil
	case "image/svg+xml":
		cleanSVG, err := sanitizeSVGPayload(rawBytes)
		if err != nil {
			return nil, "", err
		}
		return cleanSVG, normMIME, nil
	default:
		return nil, "", ErrUnsupportedAssetMIME
	}
}

func (c *Client) GetSystemBranding(ctx context.Context) (SystemBrandingRecord, error) {
	if c == nil || c.db == nil {
		return DefaultSystemBranding(), errors.New("admin store is not initialized")
	}
	var (
		rec         SystemBrandingRecord
		logoMime    sql.NullString
		logoData    sql.NullString
		favMime     sql.NullString
		favData     sql.NullString
		heroMime    sql.NullString
		heroData    sql.NullString
		updatedAt   time.Time
	)
	err := c.db.QueryRowContext(
		ctx,
		`SELECT brand_key, brand_name, brand_subtitle, browser_title, login_heading,
		        login_subheading, footer_copyright, hide_powered_by, primary_color, accent_color,
		        logo_mime, logo_data_b64, favicon_mime, favicon_data_b64,
		        login_hero_mime, login_hero_data_b64, updated_at
		 FROM system_branding_configs WHERE brand_key = 'default' LIMIT 1`,
	).Scan(
		&rec.BrandKey, &rec.BrandName, &rec.BrandSubtitle, &rec.BrowserTitle, &rec.LoginHeading,
		&rec.LoginSubheading, &rec.FooterCopyright, &rec.HidePoweredBy, &rec.PrimaryColor, &rec.AccentColor,
		&logoMime, &logoData, &favMime, &favData, &heroMime, &heroData, &updatedAt,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return DefaultSystemBranding(), nil
	}
	if err != nil {
		return DefaultSystemBranding(), err
	}
	rec.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	rec.UpdatedAtUnix = updatedAt.UTC().Unix()
	if logoMime.Valid && strings.TrimSpace(logoData.String) != "" {
		rec.HasLogo = true
		rec.LogoURL = fmt.Sprintf("/api/v1/public/branding/assets/logo?v=%d", rec.UpdatedAtUnix)
	}
	if favMime.Valid && strings.TrimSpace(favData.String) != "" {
		rec.HasFavicon = true
		rec.FaviconURL = fmt.Sprintf("/api/v1/public/branding/assets/favicon?v=%d", rec.UpdatedAtUnix)
	}
	if heroMime.Valid && strings.TrimSpace(heroData.String) != "" {
		rec.HasLoginHero = true
		rec.LoginHeroURL = fmt.Sprintf("/api/v1/public/branding/assets/login_hero?v=%d", rec.UpdatedAtUnix)
	}
	return rec, nil
}

func (c *Client) UpsertSystemBranding(ctx context.Context, input UpsertBrandingInput, actorID *int) (SystemBrandingRecord, error) {
	if c == nil || c.db == nil {
		return SystemBrandingRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SystemBrandingRecord{}, err
	}
	def := DefaultSystemBranding()
	name := strings.TrimSpace(input.BrandName)
	if name == "" {
		name = def.BrandName
	}
	subtitle := strings.TrimSpace(input.BrandSubtitle)
	if subtitle == "" {
		subtitle = def.BrandSubtitle
	}
	title := strings.TrimSpace(input.BrowserTitle)
	if title == "" {
		title = name
	}
	heading := strings.TrimSpace(input.LoginHeading)
	if heading == "" {
		heading = def.LoginHeading
	}
	subheading := strings.TrimSpace(input.LoginSubheading)
	if subheading == "" {
		subheading = def.LoginSubheading
	}
	footer := strings.TrimSpace(input.FooterCopyright)
	if footer == "" {
		footer = def.FooterCopyright
	}
	primary := strings.TrimSpace(input.PrimaryColor)
	if primary == "" {
		primary = def.PrimaryColor
	}
	if err := ValidateBrandHexColor(primary); err != nil {
		return SystemBrandingRecord{}, err
	}
	accent := strings.TrimSpace(input.AccentColor)
	if accent == "" {
		accent = def.AccentColor
	}
	if err := ValidateBrandHexColor(accent); err != nil {
		return SystemBrandingRecord{}, err
	}

	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	_, err := c.db.ExecContext(
		ctx,
		`INSERT INTO system_branding_configs (
			brand_key, brand_name, brand_subtitle, browser_title, login_heading,
			login_subheading, footer_copyright, hide_powered_by, primary_color, accent_color,
			updated_by, updated_at
		) VALUES ('default', $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		ON CONFLICT (brand_key) DO UPDATE SET
			brand_name = EXCLUDED.brand_name,
			brand_subtitle = EXCLUDED.brand_subtitle,
			browser_title = EXCLUDED.browser_title,
			login_heading = EXCLUDED.login_heading,
			login_subheading = EXCLUDED.login_subheading,
			footer_copyright = EXCLUDED.footer_copyright,
			hide_powered_by = EXCLUDED.hide_powered_by,
			primary_color = EXCLUDED.primary_color,
			accent_color = EXCLUDED.accent_color,
			updated_by = EXCLUDED.updated_by,
			updated_at = EXCLUDED.updated_at`,
		name, subtitle, title, heading, subheading, footer, input.HidePoweredBy, primary, accent, actorArg, now,
	)
	if err != nil {
		return SystemBrandingRecord{}, fmt.Errorf("upsert system_branding_configs: %w", err)
	}
	return c.GetSystemBranding(ctx)
}

func (c *Client) UpdateBrandAsset(ctx context.Context, slot string, mimeType string, rawBytes []byte, actorID *int) (SystemBrandingRecord, error) {
	if c == nil || c.db == nil {
		return SystemBrandingRecord{}, errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return SystemBrandingRecord{}, err
	}
	cleanSlot := strings.ToLower(strings.TrimSpace(slot))
	cleanBytes, normMIME, err := ValidateAndSanitizeBrandAsset(cleanSlot, mimeType, rawBytes)
	if err != nil {
		return SystemBrandingRecord{}, err
	}
	b64 := base64.StdEncoding.EncodeToString(cleanBytes)

	var mimeCol, dataCol string
	switch cleanSlot {
	case "logo":
		mimeCol, dataCol = "logo_mime", "logo_data_b64"
	case "favicon":
		mimeCol, dataCol = "favicon_mime", "favicon_data_b64"
	case "login_hero":
		mimeCol, dataCol = "login_hero_mime", "login_hero_data_b64"
	default:
		return SystemBrandingRecord{}, ErrInvalidBrandSlot
	}

	var actorArg interface{}
	if actorID != nil {
		actorArg = *actorID
	}
	now := time.Now().UTC()
	q := fmt.Sprintf(
		`INSERT INTO system_branding_configs (brand_key, %s, %s, updated_by, updated_at)
		 VALUES ('default', $1, $2, $3, $4)
		 ON CONFLICT (brand_key) DO UPDATE SET %s = EXCLUDED.%s, %s = EXCLUDED.%s, updated_by = EXCLUDED.updated_by, updated_at = EXCLUDED.updated_at`,
		mimeCol, dataCol, mimeCol, mimeCol, dataCol, dataCol,
	)
	if _, err := c.db.ExecContext(ctx, q, normMIME, b64, actorArg, now); err != nil {
		return SystemBrandingRecord{}, fmt.Errorf("update brand asset %s: %w", cleanSlot, err)
	}
	return c.GetSystemBranding(ctx)
}

func (c *Client) GetBrandAsset(ctx context.Context, slot string) (string, []byte, bool, error) {
	if c == nil || c.db == nil {
		return "", nil, false, errors.New("admin store is not initialized")
	}
	cleanSlot := strings.ToLower(strings.TrimSpace(slot))
	var mimeCol, dataCol string
	switch cleanSlot {
	case "logo":
		mimeCol, dataCol = "logo_mime", "logo_data_b64"
	case "favicon":
		mimeCol, dataCol = "favicon_mime", "favicon_data_b64"
	case "login_hero":
		mimeCol, dataCol = "login_hero_mime", "login_hero_data_b64"
	default:
		return "", nil, false, ErrInvalidBrandSlot
	}
	var mimeVal, dataVal sql.NullString
	q := fmt.Sprintf(`SELECT %s, %s FROM system_branding_configs WHERE brand_key = 'default' LIMIT 1`, mimeCol, dataCol)
	err := c.db.QueryRowContext(ctx, q).Scan(&mimeVal, &dataVal)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, false, nil
	}
	if err != nil {
		return "", nil, false, err
	}
	if !mimeVal.Valid || !dataVal.Valid || strings.TrimSpace(dataVal.String) == "" {
		return "", nil, false, nil
	}
	decoded, dErr := base64.StdEncoding.DecodeString(strings.TrimSpace(dataVal.String))
	if dErr != nil {
		return "", nil, false, dErr
	}
	return normalizeBrandMIME(mimeVal.String), decoded, true, nil
}

func (c *Client) ResetSystemBranding(ctx context.Context) error {
	if c == nil || c.db == nil {
		return errors.New("admin store is not initialized")
	}
	if err := c.checkOpsWriteAllowed(ctx); err != nil {
		return err
	}
	_, err := c.db.ExecContext(ctx, `DELETE FROM system_branding_configs WHERE brand_key = 'default'`)
	return err
}
