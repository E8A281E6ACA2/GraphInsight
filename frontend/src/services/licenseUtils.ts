export interface LicenseQuotas {
  max_users: number;
  max_kbs: number;
  max_documents: number;
  max_storage_gb: number;
}

export interface LicenseUsageCounters {
  users: number;
  knowledge_bases: number;
  documents: number;
}

export interface EffectiveLicenseInfo {
  license_id?: string;
  customer_name?: string;
  edition: 'community' | 'pro' | 'enterprise' | 'oem' | string;
  status: 'unlicensed' | 'active' | 'grace_readonly' | 'expired' | string;
  readonly_grace: boolean;
  days_remaining: number;
  grace_days: number;
  issued_at?: string;
  expires_at?: string;
  machine_fingerprint: string;
  bound_fingerprint?: string;
  masked_token?: string;
  quotas: LicenseQuotas;
  features: Record<string, boolean>;
  verification_error?: string;
}

export function parseLicenseStatusBadge(status: string): {
  label: string;
  color: 'default' | 'success' | 'warning' | 'error';
} {
  switch ((status || '').trim().toLowerCase()) {
    case 'active':
      return { label: '授权有效', color: 'success' };
    case 'grace_readonly':
      return { label: '只读宽限期', color: 'warning' };
    case 'expired':
      return { label: '已过期（只读）', color: 'error' };
    case 'unlicensed':
    default:
      return { label: '社区基础版', color: 'default' };
  }
}

export function computeQuotaUsagePercent(used: number, maxLimit: number): number {
  if (!maxLimit || maxLimit <= 0) {
    return 0;
  }
  const pct = Math.round((Math.max(0, used) / maxLimit) * 100);
  return Math.max(0, Math.min(100, pct));
}

export function formatLicenseDaysRemaining(status: string, daysRemaining: number, graceDays: number): string {
  const st = (status || '').trim().toLowerCase();
  if (st === 'unlicensed') return '长期有效（社区默认配额）';
  if (st === 'grace_readonly') return `已进入只读宽限期（总宽限 ${graceDays} 天）`;
  if (st === 'expired') return '许可及宽限期已届满，请激活续期';
  return `剩余 ${Math.max(0, daysRemaining)} 天`;
}

export function validateLicenseTokenFormat(rawToken: string): string | null {
  const clean = (rawToken || '').trim();
  if (!clean) {
    return '请粘贴离线授权令牌 (GI1.<...>)';
  }
  if (!/^GI1\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{16,}$/.test(clean)) {
    return '授权令牌格式无效，需满足 GI1.<payload>.<signature>';
  }
  return null;
}

export function getEditionFeaturesSummary(features: Record<string, boolean>): Array<{
  key: string;
  label: string;
  enabled: boolean;
}> {
  const labels: Record<string, string> = {
    wiki_mode: '知识库百科模式',
    graph_3d: '三维图谱交互',
    mcp_server: 'MCP 服务导出',
    shared_spaces: '邀请码协作空间',
    parser_cloud: '云端文档解析',
    im_webhooks: 'IM 渠道集成',
    ai_automations: '定时 AI 自动化',
    white_label: '企业白标定制',
  };
  return Object.entries(labels).map(([key, label]) => ({
    key,
    label,
    enabled: Boolean(features?.[key]),
  }));
}
