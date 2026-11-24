export interface PublicBrandingConfig {
  brand_name: string;
  brand_subtitle: string;
  browser_title: string;
  login_heading: string;
  login_subheading: string;
  footer_copyright: string;
  hide_powered_by: boolean;
  primary_color: string;
  accent_color: string;
  logo_url?: string;
  favicon_url?: string;
  login_hero_url?: string;
  updated_at_unix: number;
}

export interface AdminBrandingRecord extends PublicBrandingConfig {
  brand_key: string;
  has_logo: boolean;
  has_favicon: boolean;
  has_login_hero: boolean;
  updated_at?: string;
}

export const DEFAULT_BRANDING: PublicBrandingConfig = {
  brand_name: 'GraphInsight',
  brand_subtitle: '知识库工作台',
  browser_title: 'GraphInsight · 知识图谱智能工作台',
  login_heading: '沉淀团队知识，洞察深层关联',
  login_subheading: '将零散文档转化为结构化知识网络，提供有据可查的精准问答体验。',
  footer_copyright: '企业级数据隔离保护 · 全链路操作可追溯',
  hide_powered_by: false,
  primary_color: '#1B7F79',
  accent_color: '#2563EB',
  logo_url: '',
  favicon_url: '',
  login_hero_url: '',
  updated_at_unix: 0,
};

export function normalizeHexColor(raw: string, fallback = '#1B7F79'): string {
  const clean = (raw || '').trim();
  if (/^#[0-9A-Fa-f]{6}$/.test(clean)) {
    return clean.toUpperCase();
  }
  return fallback;
}

const SLOT_LIMITS: Record<string, number> = {
  logo: 512 * 1024,
  favicon: 128 * 1024,
  login_hero: 1024 * 1024,
};

const ALLOWED_BRAND_MIMES = new Set([
  'image/png',
  'image/jpeg',
  'image/webp',
  'image/svg+xml',
  'image/x-icon',
  'image/vnd.microsoft.icon',
]);

export function validateBrandUploadFile(
  slot: 'logo' | 'favicon' | 'login_hero',
  file: { type?: string; size: number; name?: string }
): string | null {
  const limit = SLOT_LIMITS[slot];
  if (!limit) {
    return '不支持的资源槽位';
  }
  if (!file || file.size <= 0) {
    return '文件不能为空';
  }
  if (file.size > limit) {
    return `文件过大，${slot} 上限为 ${Math.round(limit / 1024)} KiB`;
  }
  const mime = (file.type || '').toLowerCase().trim();
  if (mime && !ALLOWED_BRAND_MIMES.has(mime)) {
    return '仅支持 PNG、JPEG、WEBP、SVG 或 ICO 格式图片';
  }
  return null;
}

export function buildBrandingCssVars(branding: Pick<PublicBrandingConfig, 'primary_color' | 'accent_color'>): Record<string, string> {
  return {
    '--gi-brand-primary': normalizeHexColor(branding.primary_color, DEFAULT_BRANDING.primary_color),
    '--gi-brand-accent': normalizeHexColor(branding.accent_color, DEFAULT_BRANDING.accent_color),
  };
}

export function resolveBrandAssetUrl(rawUrl: string | undefined, fallbackUrl: string): string {
  const clean = (rawUrl || '').trim();
  if (!clean) return fallbackUrl;
  return clean;
}

export function mergePublicBranding(partial?: Partial<PublicBrandingConfig> | null): PublicBrandingConfig {
  if (!partial) {
    return { ...DEFAULT_BRANDING };
  }
  return {
    brand_name: (partial.brand_name || '').trim() || DEFAULT_BRANDING.brand_name,
    brand_subtitle: (partial.brand_subtitle || '').trim() || DEFAULT_BRANDING.brand_subtitle,
    browser_title: (partial.browser_title || '').trim() || DEFAULT_BRANDING.browser_title,
    login_heading: (partial.login_heading || '').trim() || DEFAULT_BRANDING.login_heading,
    login_subheading: (partial.login_subheading || '').trim() || DEFAULT_BRANDING.login_subheading,
    footer_copyright: (partial.footer_copyright || '').trim() || DEFAULT_BRANDING.footer_copyright,
    hide_powered_by: Boolean(partial.hide_powered_by),
    primary_color: normalizeHexColor(partial.primary_color || '', DEFAULT_BRANDING.primary_color),
    accent_color: normalizeHexColor(partial.accent_color || '', DEFAULT_BRANDING.accent_color),
    logo_url: (partial.logo_url || '').trim(),
    favicon_url: (partial.favicon_url || '').trim(),
    login_hero_url: (partial.login_hero_url || '').trim(),
    updated_at_unix: Number(partial.updated_at_unix || 0),
  };
}
