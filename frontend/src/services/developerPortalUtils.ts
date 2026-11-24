export type EmbedThemeMode = 'light' | 'dark' | 'auto';

export interface ScopedAPIKeyItem {
  id: number;
  key_uid: string;
  name: string;
  description: string;
  key_prefix: string;
  owner_user_id: number;
  owner_subject: string;
  auth_version: number;
  kb_ids: string[];
  agent_uid?: string;
  permissions: string[];
  rate_limit_rpm: number;
  expires_at?: string;
  revoked_at?: string;
  revoked_by?: number;
  last_used_at?: string;
  total_requests: number;
  created_at: string;
  updated_at: string;
}

export interface CreateAPIKeyPayload {
  name: string;
  description?: string;
  kb_ids: string[];
  agent_uid?: string;
  permissions: string[];
  rate_limit_rpm: number;
  expires_at?: string;
}

export interface CreateAPIKeyResult {
  api_key: ScopedAPIKeyItem;
  plaintext_key: string;
}

export interface PlaygroundRequestPayload {
  method: 'GET' | 'POST';
  path: string;
  api_key: string;
  kb_id?: string;
  body?: Record<string, unknown>;
}

export interface PlaygroundResponse {
  status_code: number;
  latency_ms: number;
  headers: Record<string, string>;
  body: unknown;
}

export interface EmbedWidgetItem {
  id: number;
  widget_uid: string;
  name: string;
  slug: string;
  api_key_uid: string;
  kb_id: string;
  agent_uid?: string;
  title: string;
  welcome_message: string;
  theme_mode: EmbedThemeMode;
  primary_color: string;
  allowed_origins: string[];
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface EmbedWidgetCreatePayload {
  name: string;
  slug: string;
  api_key_uid: string;
  kb_id: string;
  agent_uid?: string;
  title: string;
  welcome_message: string;
  theme_mode: EmbedThemeMode;
  primary_color: string;
  allowed_origins: string[];
  is_enabled: boolean;
}

export interface EmbedWidgetUpdatePayload {
  name?: string;
  slug?: string;
  api_key_uid?: string;
  kb_id?: string;
  agent_uid?: string | null;
  clear_agent_uid?: boolean;
  title?: string;
  welcome_message?: string;
  theme_mode?: EmbedThemeMode;
  primary_color?: string;
  allowed_origins?: string[];
  is_enabled?: boolean;
}

export interface PublicEmbedConfig {
  widget_uid: string;
  title: string;
  welcome_message: string;
  theme_mode: EmbedThemeMode;
  primary_color: string;
  is_enabled: boolean;
}

export interface EmbedChatTurn {
  role: 'user' | 'assistant';
  content: string;
}

export interface EmbedChatCitation {
  title?: string;
  source?: string;
  snippet?: string;
}

export interface EmbedChatResponse {
  answer?: string;
  final_answer?: string;
  sources?: EmbedChatCitation[];
  citations?: EmbedChatCitation[];
}

export const PLAYGROUND_ALLOWED_PATHS = [
  '/api/health',
  '/api/docqa',
  '/api/v1/docqa/generations',
  '/api/workspace/knowledge-bases',
  '/api/graph/search',
] as const;

export const API_KEY_AVAILABLE_PERMISSIONS = [
  { code: 'qa:ask', label: 'qa:ask (问答检索)' },
  { code: 'graph:read', label: 'graph:read (图谱读取)' },
  { code: 'kb:read', label: 'kb:read (知识库目录)' },
  { code: 'doc:read', label: 'doc:read (文档只读)' },
  { code: 'nl2cypher:use', label: 'nl2cypher:use (自然语言查图)' },
  { code: 'monitor:read', label: 'monitor:read (运行状态)' },
] as const;

function isValidHostname(host: string): boolean {
  if (!host || host.length > 253) return false;
  if (host.startsWith('.') || host.endsWith('.')) return false;
  const labels = host.split('.');
  for (const label of labels) {
    if (!label || label.length > 63) return false;
    if (label.startsWith('-') || label.endsWith('-')) return false;
    if (!/^[a-z0-9-]+$/.test(label)) return false;
  }
  return true;
}

function isValidBracketedIPv6(ipLiteral: string): boolean {
  if (!ipLiteral || !ipLiteral.includes(':')) return false;
  if (!/^[0-9a-fA-F:]+$/.test(ipLiteral)) return false;
  try {
    const parsed = new URL(`http://[${ipLiteral}]`);
    return parsed.hostname.startsWith('[') && parsed.hostname.endsWith(']');
  } catch {
    return false;
  }
}

export function parseOriginClient(raw: string): { valid: boolean; origin: string; error?: string } {
  const s = String(raw ?? '').trim();
  if (!s) {
    return { valid: false, origin: '', error: 'Origin 不能为空' };
  }
  if (/[*?#@\s\\]/.test(s)) {
    return { valid: false, origin: '', error: '禁止通配符、参数、凭据或空白字符' };
  }

  const schemeSep = s.indexOf('://');
  if (schemeSep <= 0) {
    return { valid: false, origin: '', error: '缺少 http:// 或 https:// 协议' };
  }
  const scheme = s.slice(0, schemeSep).toLowerCase();
  if (scheme !== 'http' && scheme !== 'https') {
    return { valid: false, origin: '', error: '仅支持 http 或 https 协议' };
  }

  let rest = s.slice(schemeSep + 3);
  if (!rest) {
    return { valid: false, origin: '', error: '缺少主机名' };
  }
  if (rest.endsWith('/')) {
    rest = rest.slice(0, -1);
  }
  if (!rest || rest.includes('/')) {
    return { valid: false, origin: '', error: 'Origin 不能包含路径' };
  }

  let hostOut = '';
  let portStr = '';

  if (rest.startsWith('[')) {
    const closeIdx = rest.indexOf(']');
    if (closeIdx <= 1) {
      return { valid: false, origin: '', error: 'IPv6 地址括号格式无效' };
    }
    const ipLiteral = rest.slice(1, closeIdx);
    if (!isValidBracketedIPv6(ipLiteral)) {
      return { valid: false, origin: '', error: 'IPv6 地址无效' };
    }
    hostOut = `[${ipLiteral.toLowerCase()}]`;
    const tail = rest.slice(closeIdx + 1);
    if (tail) {
      if (!tail.startsWith(':') || tail.length === 1) {
        return { valid: false, origin: '', error: '端口格式无效' };
      }
      portStr = tail.slice(1);
    }
  } else {
    if (rest.includes(']')) {
      return { valid: false, origin: '', error: '主机名包含非法括号' };
    }
    const colonCount = (rest.match(/:/g) || []).length;
    if (colonCount > 1) {
      return { valid: false, origin: '', error: 'IPv6 地址必须使用方括号包裹' };
    }
    let hostPart = rest;
    if (colonCount === 1) {
      const idx = rest.indexOf(':');
      hostPart = rest.slice(0, idx);
      portStr = rest.slice(idx + 1);
      if (!portStr) {
        return { valid: false, origin: '', error: '端口号不能为空' };
      }
    }
    const lowerHost = hostPart.toLowerCase();
    if (!isValidHostname(lowerHost)) {
      return { valid: false, origin: '', error: '主机名格式无效' };
    }
    hostOut = lowerHost;
  }

  let portSuffix = '';
  if (portStr) {
    if (!/^\d+$/.test(portStr)) {
      return { valid: false, origin: '', error: '端口必须为数字' };
    }
    const port = Number.parseInt(portStr, 10);
    if (!Number.isInteger(port) || port < 1 || port > 65535) {
      return { valid: false, origin: '', error: '端口范围须为 1-65535' };
    }
    if ((scheme === 'http' && port === 443) || (scheme === 'https' && port === 80)) {
      return { valid: false, origin: '', error: '标准端口与协议不匹配' };
    }
    if (!((scheme === 'http' && port === 80) || (scheme === 'https' && port === 443))) {
      portSuffix = `:${port}`;
    }
  }

  return { valid: true, origin: `${scheme}://${hostOut}${portSuffix}` };
}

export function normalizeOriginClient(raw: string): string {
  const parsed = parseOriginClient(raw);
  if (!parsed.valid) {
    throw new Error(parsed.error || 'INVALID_ORIGIN');
  }
  return parsed.origin;
}

function escapeHtmlAttr(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/"/g, '&quot;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

export function buildEmbedSnippet(widgetUid: string, baseUrl: string, title = 'GraphInsight 问答助手'): string {
  const cleanBase = String(baseUrl || '').trim().replace(/\/+$/, '');
  const safeUid = encodeURIComponent(String(widgetUid || '').trim());
  const src = `${cleanBase}/embed/${safeUid}`;
  const safeTitle = escapeHtmlAttr(String(title || 'GraphInsight 问答助手'));
  return `<iframe src="${escapeHtmlAttr(src)}" title="${safeTitle}" style="width:100%;height:600px;border:1px solid #e2e8f0;border-radius:12px;" allow="clipboard-write"></iframe>`;
}

export function buildCurlSnippet(params: {
  baseUrl: string;
  method: 'GET' | 'POST';
  path: string;
  kbId?: string;
  body?: unknown;
  apiKeyPlaceholder?: string;
}): string {
  const cleanBase = String(params.baseUrl || '').trim().replace(/\/+$/, '');
  const cleanPath = String(params.path || '/api/health').trim();
  const keyHolder = params.apiKeyPlaceholder && params.apiKeyPlaceholder.startsWith('${')
    ? params.apiKeyPlaceholder
    : '${GRAPHINSIGHT_API_KEY}';
  const lines = [
    `curl -X ${params.method} "${cleanBase}${cleanPath}"`,
    `  -H "X-API-Key: ${keyHolder}"`,
  ];
  if (params.kbId && params.kbId.trim()) {
    lines.push(`  -H "X-KB-ID: ${params.kbId.trim()}"`);
  }
  if (params.method === 'POST') {
    lines.push(`  -H "Content-Type: application/json"`);
    const bodyText = typeof params.body === 'string' ? params.body : JSON.stringify(params.body ?? {});
    lines.push(`  -d '${bodyText}'`);
  }
  return lines.join(' \\\n');
}

export function maskKeyPrefix(prefix: string): string {
  const trimmed = String(prefix || '').trim();
  if (!trimmed) return 'gi_live_••••';
  const visible = trimmed.slice(0, 12);
  return `${visible}••••••••`;
}

export function validatePlaygroundPath(rawPath: string): { valid: boolean; normalizedPath: string; error?: string } {
  const trimmed = String(rawPath || '').trim();
  if (!trimmed || !trimmed.startsWith('/') || trimmed.includes('..') || trimmed.includes('\\')) {
    return { valid: false, normalizedPath: '', error: '调试路径必须为允许清单内的站内相对路径' };
  }
  const qIdx = trimmed.indexOf('?');
  const pathOnly = (qIdx >= 0 ? trimmed.slice(0, qIdx) : trimmed).replace(/\/+$/, '') || '/';
  if (!(PLAYGROUND_ALLOWED_PATHS as readonly string[]).includes(pathOnly)) {
    return { valid: false, normalizedPath: '', error: `路径 ${pathOnly} 不在调试台安全白名单内` };
  }
  return { valid: true, normalizedPath: trimmed };
}

export function formatRateLimitLabel(rpm: number): string {
  const n = Number.isFinite(rpm) && rpm > 0 ? Math.floor(rpm) : 60;
  return `${n} RPM`;
}
