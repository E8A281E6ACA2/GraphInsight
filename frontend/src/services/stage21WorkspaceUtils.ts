export interface WikiCitationItem {
  doc_id: string;
  title?: string;
  snippet?: string;
}

export interface WikiPageItem {
  id: number;
  page_uid: string;
  kb_id: string;
  slug: string;
  title: string;
  summary: string;
  content_md: string;
  parent_page_uid?: string | null;
  source_doc_ids: string[];
  source_epochs: Record<string, number>;
  graph_entities: string[];
  citations: WikiCitationItem[];
  read_snapshot_id?: string | null;
  version: number;
  is_stale: boolean;
  stale_reason?: string | null;
  created_at: string;
  updated_at: string;
}

export interface GeneratedArtifactItem {
  id: number;
  artifact_uid: string;
  kb_id?: string | null;
  session_uid?: string | null;
  title: string;
  artifact_type: 'html' | 'svg' | 'mermaid' | 'markdown' | 'json' | string;
  mime_type: string;
  content_text: string;
  metadata: Record<string, unknown>;
  version: number;
  owner_user_id?: number | null;
  created_at: string;
  updated_at: string;
}

export interface AIAutomationItem {
  id: number;
  automation_uid: string;
  name: string;
  description: string;
  kb_id: string;
  agent_uid?: string | null;
  prompt_template: string;
  schedule_type: 'cron' | 'interval' | 'manual' | string;
  schedule_expr: string;
  is_enabled: boolean;
  has_write_actions: boolean;
  requires_hitl_approval: boolean;
  lease_owner?: string | null;
  lease_epoch: number;
  lease_expires_at?: string | null;
  last_run_at?: string | null;
  next_run_at?: string | null;
  owner_user_id?: number | null;
  created_at: string;
  updated_at: string;
}

export interface AutomationRunItem {
  id: number;
  run_uid: string;
  automation_uid: string;
  kb_id: string;
  status: string;
  fencing_epoch: number;
  read_snapshot_id?: string | null;
  trigger_source: string;
  action_payload: Record<string, unknown>;
  output_artifact_uid?: string | null;
  output_summary: string;
  error_message?: string | null;
  approved_by?: number | null;
  approved_at?: string | null;
  started_at: string;
  finished_at?: string | null;
  created_at: string;
}

/**
 * Strictly locks down preview iframe attributes: empty sandbox isolates origin,
 * scripts, forms, popups, and top-navigation unconditionally (ADV-21A-03).
 */
export function buildArtifactSandboxAttrs(artifact?: Pick<GeneratedArtifactItem, 'artifact_type' | 'title'> | null): {
  sandbox: '';
  referrerPolicy: 'no-referrer';
  title: string;
} {
  return {
    sandbox: '',
    referrerPolicy: 'no-referrer',
    title: (artifact?.title || 'Artifact Sandbox Preview').trim(),
  };
}

export function sanitizeArtifactPreviewSummary(contentText: string, maxLength = 160): string {
  const withoutScripts = (contentText || '')
    .replace(/<script[\s\S]*?>[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style[\s\S]*?>[\s\S]*?<\/style>/gi, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();
  if (withoutScripts.length <= maxLength) {
    return withoutScripts;
  }
  return `${withoutScripts.slice(0, Math.max(1, maxLength - 1))}…`;
}

export function detectWikiStaleStatus(page: Pick<WikiPageItem, 'is_stale' | 'stale_reason'>): {
  isStale: boolean;
  badgeLabel: string;
  badgeTone: 'warning' | 'success';
  reason: string;
} {
  if (page.is_stale) {
    return {
      isStale: true,
      badgeLabel: '待刷新',
      badgeTone: 'warning',
      reason: (page.stale_reason || '源文档已变更，建议重新编译百科快照').trim(),
    };
  }
  return {
    isStale: false,
    badgeLabel: '已同步',
    badgeTone: 'success',
    reason: '',
  };
}

export function buildWikiCrossLinks(contentMd: string): string[] {
  const text = contentMd || '';
  const regex = /\[\[([A-Za-z0-9_\-\u4e00-\u9fff\s]{1,80})\]\]/g;
  const seen = new Set<string>();
  const out: string[] = [];
  let match: RegExpExecArray | null = regex.exec(text);
  while (match) {
    const label = match[1].trim().replace(/\s+/g, ' ');
    if (label && !seen.has(label)) {
      seen.add(label);
      out.push(label);
    }
    match = regex.exec(text);
  }
  return out;
}

export function formatAutomationStatusMeta(status: string): {
  label: string;
  color: 'default' | 'success' | 'warning' | 'error' | 'info';
} {
  const key = (status || '').trim().toLowerCase();
  switch (key) {
    case 'pending_approval':
      return { label: '待人工审批', color: 'warning' };
    case 'approved':
      return { label: '已批准', color: 'success' };
    case 'rejected':
      return { label: '已驳回', color: 'error' };
    case 'completed':
      return { label: '已完成', color: 'success' };
    case 'running':
      return { label: '执行中', color: 'info' };
    case 'skipped_write_freeze':
      return { label: '写冻结已跳过', color: 'warning' };
    case 'failed':
      return { label: '执行失败', color: 'error' };
    case 'queued':
    case 'pending':
      return { label: '排队中', color: 'default' };
    default:
      return { label: status || '未知状态', color: 'default' };
  }
}

export function validateAutomationForm(input: {
  name: string;
  kb_id: string;
  prompt_template: string;
  schedule_type: string;
  schedule_expr: string;
}): string | null {
  if (!input.name.trim()) {
    return '请输入自动化任务名称';
  }
  if (!input.kb_id.trim()) {
    return '请选择关联知识库';
  }
  if (!input.prompt_template.trim()) {
    return '请输入提示词模板';
  }
  const stype = input.schedule_type.trim().toLowerCase();
  if (!['cron', 'interval', 'manual'].includes(stype)) {
    return '调度类型仅支持 cron、interval 或 manual';
  }
  if (stype !== 'manual' && !input.schedule_expr.trim()) {
    return stype === 'cron' ? '请输入 Cron 表达式（例如 0 9 * * *）' : '请输入执行间隔（例如 30m 或 6h）';
  }
  return null;
}
