export type MCPTransport = 'sse' | 'streamable_http' | 'stdio';
export type MCPPermissionMode = 'read_only' | 'confirm_before_write' | 'auto';
export type MCPSyncStatus = 'success' | 'failed' | 'timeout' | 'unreachable';

export const ALLOWED_MCP_TRANSPORTS: readonly MCPTransport[] = [
  'sse',
  'streamable_http',
  'stdio',
] as const;

export const ALLOWED_MCP_PERMISSION_MODES: readonly MCPPermissionMode[] = [
  'read_only',
  'confirm_before_write',
  'auto',
] as const;

export interface MCPServer {
  id: number;
  server_uid: string;
  name: string;
  description: string;
  transport: MCPTransport;
  endpoint_url: string;
  command: string[];
  auth_headers_masked: Record<string, string>;
  has_auth_headers: boolean;
  is_enabled: boolean;
  timeout_seconds: number;
  allow_private_hosts: boolean;
  last_sync_status?: MCPSyncStatus | null;
  last_sync_error?: string | null;
  last_synced_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface MCPTool {
  id: number;
  tool_uid: string;
  server_id: number;
  server_uid: string;
  tool_name: string;
  description: string;
  input_schema: Record<string, unknown>;
  permission_mode: MCPPermissionMode;
  is_enabled: boolean;
  created_at: string;
  updated_at: string;
}

export interface MCPServerCreatePayload {
  server_uid?: string;
  name: string;
  description?: string;
  transport: MCPTransport;
  endpoint_url?: string;
  command?: string[];
  auth_headers?: Record<string, string>;
  is_enabled?: boolean;
  timeout_seconds?: number;
  allow_private_hosts?: boolean;
}

export interface MCPServerUpdatePayload {
  name?: string;
  description?: string;
  transport?: MCPTransport;
  endpoint_url?: string;
  command?: string[];
  auth_headers?: Record<string, string>;
  clear_auth_headers?: boolean;
  is_enabled?: boolean;
  timeout_seconds?: number;
  allow_private_hosts?: boolean;
}

export interface MCPToolUpdatePayload {
  permission_mode?: MCPPermissionMode;
  is_enabled?: boolean;
}

export interface MCPApprovalRequestPayload {
  server_uid: string;
  tool_name: string;
  arguments?: Record<string, unknown>;
  args_digest?: string;
  decision: 'approve' | 'reject';
  reason?: string;
  ttl_seconds?: number;
}

export interface MCPApprovalDecisionResponse {
  decision: 'approve' | 'reject';
  server_uid: string;
  tool_name: string;
  args_digest: string;
  approval_token?: string;
  expires_at?: number;
}

function classifyHostname(hostname: string): 'link_local' | 'private_local' | 'public' {
  const host = hostname.trim().toLowerCase().replace(/^\[|\]$/g, '');
  if (!host) return 'link_local';
  if (host.startsWith('fe80') || host.startsWith('::ffff:169.254.') || host === 'fd00:ec2::254') {
    return 'link_local';
  }
  const ipv4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (ipv4) {
    const a = Number(ipv4[1]);
    const b = Number(ipv4[2]);
    if (a === 169 && b === 254) return 'link_local';
    if (a === 0 || a === 127 || a === 10) return 'private_local';
    if (a === 172 && b >= 16 && b <= 31) return 'private_local';
    if (a === 192 && b === 168) return 'private_local';
    if (a === 100 && b >= 64 && b <= 127) return 'link_local';
    return 'public';
  }
  if (
    host === 'localhost' ||
    host.endsWith('.localhost') ||
    host.endsWith('.local') ||
    host.endsWith('.internal') ||
    host === '::1' ||
    host === '::' ||
    host.startsWith('fc') ||
    host.startsWith('fd')
  ) {
    return 'private_local';
  }
  return 'public';
}

export function validateMCPEndpointUrl(
  rawUrl: string,
  transport: MCPTransport,
  allowPrivateHosts = false
): { ok: boolean; error?: string } {
  if (transport === 'stdio') {
    return { ok: true };
  }
  const trimmed = (rawUrl || '').trim();
  if (!trimmed) {
    return { ok: false, error: 'HTTP/SSE MCP 服务必须提供 endpoint_url' };
  }
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    return { ok: false, error: 'endpoint_url 格式无效' };
  }
  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    return { ok: false, error: '仅允许 http 或 https 协议' };
  }
  if (parsed.username || parsed.password) {
    return { ok: false, error: 'endpoint_url 禁止内嵌认证凭据' };
  }
  const cls = classifyHostname(parsed.hostname);
  if (cls === 'link_local') {
    return { ok: false, error: '禁止访问链路本地或云元数据地址 (SSRF 硬阻断)' };
  }
  if (cls === 'private_local' && !allowPrivateHosts) {
    return { ok: false, error: '未开启 allow_private_hosts 时禁止内网或回环地址' };
  }
  return { ok: true };
}

export function getMCPPermissionBadge(mode: string): {
  label: string;
  color: 'success' | 'warning' | 'info' | 'default';
} {
  switch (mode) {
    case 'read_only':
      return { label: '只读放行', color: 'success' };
    case 'confirm_before_write':
      return { label: '写入前人工审批', color: 'warning' };
    case 'auto':
      return { label: '自动执行', color: 'info' };
    default:
      return { label: '未知策略', color: 'default' };
  }
}

export function maskHeaderValue(raw: string): string {
  const s = (raw || '').trim();
  if (!s) return '';
  if (s.length <= 8) return '****';
  return `${s.slice(0, 4)}****${s.slice(-4)}`;
}

export function maskMCPHeadersDraft(headers: Record<string, string>): Record<string, string> {
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(headers || {})) {
    const key = k.trim();
    const val = String(v || '').trim();
    if (!key || !val) continue;
    out[key] = maskHeaderValue(val);
  }
  return out;
}

export function buildMCPAuthHeadersUpdatePayload(
  draftHeaders: Record<string, string>,
  currentMasked: Record<string, string> = {},
  clearAll = false
): { auth_headers?: Record<string, string>; clear_auth_headers?: boolean } {
  if (clearAll) {
    return { clear_auth_headers: true };
  }
  const out: Record<string, string> = {};
  for (const [k, v] of Object.entries(draftHeaders || {})) {
    const key = k.trim();
    const val = String(v || '').trim();
    if (!key || !val) continue;
    if (currentMasked[key] && val === currentMasked[key]) {
      out[key] = val;
      continue;
    }
    if (!val.includes('****')) {
      out[key] = val;
    }
  }
  return Object.keys(out).length > 0 ? { auth_headers: out } : {};
}
