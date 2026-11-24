export type WebSearchProviderType = 'duckduckgo' | 'searxng' | 'tavily' | 'bing';

export const ALLOWED_WEB_SEARCH_PROVIDERS: readonly WebSearchProviderType[] = [
  'duckduckgo',
  'searxng',
  'tavily',
  'bing',
] as const;

export interface WebSearchProviderItem {
  id: number;
  provider_uid: string;
  name: string;
  provider_type: WebSearchProviderType;
  base_url: string;
  api_key_masked: string;
  has_api_key: boolean;
  is_default: boolean;
  is_enabled: boolean;
  extra_config: Record<string, unknown>;
  last_test_status?: 'success' | 'failed' | 'timeout' | 'unreachable' | null;
  last_test_latency_ms?: number | null;
  last_tested_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface WebSearchCreatePayload {
  provider_uid?: string;
  name: string;
  provider_type: WebSearchProviderType;
  base_url?: string;
  api_key?: string;
  is_default?: boolean;
  is_enabled?: boolean;
  extra_config?: Record<string, unknown>;
}

export interface WebSearchUpdatePayload {
  name?: string;
  provider_type?: WebSearchProviderType;
  base_url?: string;
  api_key?: string;
  clear_api_key?: boolean;
  is_default?: boolean;
  is_enabled?: boolean;
  extra_config?: Record<string, unknown>;
}

export interface WebSearchProbeResponse {
  provider: WebSearchProviderItem;
  test_status: 'success' | 'failed' | 'timeout' | 'unreachable';
  latency_ms: number;
  http_status?: number | null;
  message: string;
}

export function isMaskedApiKeyPlaceholder(raw: string, currentMasked?: string): boolean {
  const trimmed = (raw || '').trim();
  if (!trimmed) return true;
  if (currentMasked && trimmed === currentMasked.trim()) return true;
  return trimmed.includes('****');
}

function isPrivateOrLocalHostname(hostname: string): boolean {
  const host = hostname.trim().toLowerCase().replace(/^\[|\]$/g, '');
  if (!host) return true;
  if (
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host.endsWith('.local') ||
    host.endsWith('.internal') ||
    host === '::1' ||
    host === '::' ||
    host.startsWith('fc') ||
    host.startsWith('fd') ||
    host.startsWith('fe80')
  ) {
    return true;
  }
  const ipv4Match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (ipv4Match) {
    const a = Number(ipv4Match[1]);
    const b = Number(ipv4Match[2]);
    if (a === 127 || a === 10 || a === 0) return true;
    if (a === 169 && b === 254) return true;
    if (a === 172 && b >= 16 && b <= 31) return true;
    if (a === 192 && b === 168) return true;
    if (a === 100 && b >= 64 && b <= 127) return true;
  }
  return false;
}

export function validateWebSearchBaseUrl(
  rawUrl: string,
  providerType: string
): { ok: boolean; error?: string } {
  const trimmed = (rawUrl || '').trim();
  if (!trimmed) {
    if (providerType === 'searxng') {
      return { ok: false, error: 'SearXNG 提供商必须填写合法的公网 Base URL' };
    }
    return { ok: true };
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return { ok: false, error: 'Base URL 格式无效' };
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return { ok: false, error: '仅允许 http 或 https 协议' };
  }
  if (isPrivateOrLocalHostname(parsed.hostname)) {
    return { ok: false, error: '禁止使用内网、回环或元数据地址 (SSRF 防护)' };
  }
  return { ok: true };
}

export function validateWebSearchProviderInput(input: {
  name: string;
  provider_type: string;
  base_url?: string;
}): { ok: boolean; error?: string } {
  const name = (input.name || '').trim();
  if (!name || name.length > 128) {
    return { ok: false, error: '搜索提供商名称长度需为 1~128 个字符' };
  }
  if (!ALLOWED_WEB_SEARCH_PROVIDERS.includes(input.provider_type as WebSearchProviderType)) {
    return { ok: false, error: '不支持的搜索提供商类型' };
  }
  return validateWebSearchBaseUrl(input.base_url || '', input.provider_type);
}

export function buildWebSearchUpdatePayload(
  draft: {
    name?: string;
    provider_type?: WebSearchProviderType;
    base_url?: string;
    api_key?: string;
    clear_api_key?: boolean;
    is_default?: boolean;
    is_enabled?: boolean;
    extra_config?: Record<string, unknown>;
  },
  currentMasked?: string
): WebSearchUpdatePayload {
  const payload: WebSearchUpdatePayload = {
    name: draft.name,
    provider_type: draft.provider_type,
    base_url: draft.base_url,
    is_default: draft.is_default,
    is_enabled: draft.is_enabled,
    extra_config: draft.extra_config,
  };
  if (draft.clear_api_key) {
    payload.clear_api_key = true;
  } else if (draft.api_key !== undefined && !isMaskedApiKeyPlaceholder(draft.api_key, currentMasked)) {
    payload.api_key = draft.api_key.trim();
  }
  return payload;
}
