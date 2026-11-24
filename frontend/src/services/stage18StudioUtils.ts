import type { AgentProfileCreatePayload, AgentProfileItem } from './agentUtils';

export type AgentEditorSectionId =
  | 'identity'
  | 'model'
  | 'prompts'
  | 'mode'
  | 'tools'
  | 'knowledge_bases'
  | 'web_search'
  | 'mcp_servers'
  | 'guardrails'
  | 'output'
  | 'preview';

export interface AgentEditorSectionMeta {
  id: AgentEditorSectionId;
  order: number;
  labelKey: string;
}

export const AGENT_EDITOR_SECTIONS: readonly AgentEditorSectionMeta[] = [
  { id: 'identity', order: 1, labelKey: 'agents.section.identity' },
  { id: 'model', order: 2, labelKey: 'agents.section.model' },
  { id: 'prompts', order: 3, labelKey: 'agents.section.prompts' },
  { id: 'mode', order: 4, labelKey: 'agents.section.mode' },
  { id: 'tools', order: 5, labelKey: 'agents.section.tools' },
  { id: 'knowledge_bases', order: 6, labelKey: 'agents.section.knowledgeBases' },
  { id: 'web_search', order: 7, labelKey: 'agents.section.webSearch' },
  { id: 'mcp_servers', order: 8, labelKey: 'agents.section.mcpServers' },
  { id: 'guardrails', order: 9, labelKey: 'agents.section.guardrails' },
  { id: 'output', order: 10, labelKey: 'agents.section.output' },
  { id: 'preview', order: 11, labelKey: 'agents.section.preview' },
] as const;

export const AGENT_PROMPT_TEMPLATE_VARS: readonly string[] = [
  '{{question}}',
  '{{kb_ids}}',
  '{{current_date}}',
] as const;

export type AgentOutputFormat = 'markdown' | 'structured_json';
export type AgentCitationStyle = 'inline' | 'footnote' | 'none';

export interface AgentExtraSections {
  web_search_enabled: boolean;
  web_search_provider_uid: string;
  mcp_server_uids: string[];
  output_format: AgentOutputFormat;
  citation_style: AgentCitationStyle;
}

export function extractAgentExtraSections(
  extraConfig?: Record<string, unknown> | null
): AgentExtraSections {
  const cfg = extraConfig && typeof extraConfig === 'object' ? extraConfig : {};
  const rawMcp = Array.isArray(cfg.mcp_server_uids)
    ? cfg.mcp_server_uids.map((v) => String(v || '').trim()).filter(Boolean)
    : [];
  const rawFmt = String(cfg.output_format || 'markdown').trim();
  const output_format: AgentOutputFormat =
    rawFmt === 'structured_json' ? 'structured_json' : 'markdown';
  const rawCite = String(cfg.citation_style || 'inline').trim();
  const citation_style: AgentCitationStyle =
    rawCite === 'footnote' || rawCite === 'none' ? rawCite : 'inline';

  return {
    web_search_enabled: Boolean(cfg.web_search_enabled),
    web_search_provider_uid:
      typeof cfg.web_search_provider_uid === 'string' ? cfg.web_search_provider_uid.trim() : '',
    mcp_server_uids: Array.from(new Set(rawMcp)),
    output_format,
    citation_style,
  };
}

export function mergeAgentExtraSections(
  base: Record<string, unknown> | null | undefined,
  updates: Partial<AgentExtraSections>
): Record<string, unknown> {
  const merged: Record<string, unknown> =
    base && typeof base === 'object' ? { ...base } : {};

  if (updates.web_search_enabled !== undefined) {
    merged.web_search_enabled = Boolean(updates.web_search_enabled);
  }
  if (updates.web_search_provider_uid !== undefined) {
    const cleanUid = updates.web_search_provider_uid.trim();
    if (cleanUid) {
      merged.web_search_provider_uid = cleanUid;
    } else {
      delete merged.web_search_provider_uid;
    }
  }
  if (updates.mcp_server_uids !== undefined) {
    merged.mcp_server_uids = Array.from(
      new Set(updates.mcp_server_uids.map((v) => String(v || '').trim()).filter(Boolean))
    );
  }
  if (updates.output_format !== undefined) {
    merged.output_format =
      updates.output_format === 'structured_json' ? 'structured_json' : 'markdown';
  }
  if (updates.citation_style !== undefined) {
    merged.citation_style =
      updates.citation_style === 'footnote' || updates.citation_style === 'none'
        ? updates.citation_style
        : 'inline';
  }
  return merged;
}

export function buildClonedAgentDraft(source: AgentProfileItem): AgentProfileCreatePayload {
  const baseName = (source.name || '智能体').trim();
  const suffix = ' (副本)';
  const maxBase = Math.max(1, 128 - suffix.length);
  const clonedName = `${baseName.slice(0, maxBase)}${suffix}`;

  return {
    name: clonedName,
    description: source.description || '',
    mode: source.mode,
    is_enabled: true,
    model_uid: source.model_uid ?? null,
    system_prompt: source.system_prompt || '',
    prompt_template: source.prompt_template || '{{question}}',
    max_iterations: source.max_iterations,
    temperature: source.temperature,
    enabled_tools: [...(source.enabled_tools || [])],
    kb_scope_ids: [...(source.kb_scope_ids || [])],
    extra_config:
      source.extra_config && typeof source.extra_config === 'object'
        ? { ...source.extra_config }
        : {},
  };
}

export function renderAgentPromptPreview(
  template: string,
  params: { question: string; kbIds: string[]; currentDate?: string }
): string {
  const dateStr = params.currentDate || new Date().toISOString().slice(0, 10);
  const kbList = params.kbIds.length > 0 ? params.kbIds.join(', ') : 'kb-default';
  const replacements: Record<string, string> = {
    question: params.question || '请总结核心研究结论',
    kb_ids: kbList,
    current_date: dateStr,
  };
  return (template || '{{question}}').replace(/\{\{\s*(question|kb_ids|current_date)\s*\}\}/g, (_m, k) => {
    return replacements[String(k)] ?? '';
  });
}

export type AgentReActStepKind =
  | 'thought'
  | 'action'
  | 'observation'
  | 'tool_error'
  | 'citation'
  | 'approval_required'
  | 'answer';

export interface AgentReActStep {
  step: number;
  kind: AgentReActStepKind;
  content: string;
  tool?: string | null;
  metadata?: Record<string, unknown>;
  timestamp?: string;
}

const VALID_REACT_KINDS = new Set<string>([
  'thought',
  'action',
  'observation',
  'tool_error',
  'citation',
  'approval_required',
  'answer',
]);

export function parseReActFramesFromEvents(events: unknown): AgentReActStep[] {
  if (!Array.isArray(events)) {
    return [];
  }
  const seen = new Set<string>();
  const parsed: AgentReActStep[] = [];
  for (let i = 0; i < events.length; i += 1) {
    const raw = events[i];
    if (!raw || typeof raw !== 'object') continue;
    const rec = raw as Record<string, unknown>;
    const rawKind = String(rec.kind || '').trim();
    if (!VALID_REACT_KINDS.has(rawKind)) continue;
    const stepNum =
      typeof rec.step === 'number' && Number.isFinite(rec.step) && rec.step >= 1
        ? Math.trunc(rec.step)
        : i + 1;
    const dedupKey = `${stepNum}:${rawKind}`;
    if (seen.has(dedupKey)) continue;
    seen.add(dedupKey);
    parsed.push({
      step: stepNum,
      kind: rawKind as AgentReActStepKind,
      content: typeof rec.content === 'string' ? rec.content : JSON.stringify(rec.content ?? ''),
      tool: typeof rec.tool === 'string' && rec.tool.trim() ? rec.tool.trim() : null,
      metadata:
        rec.metadata && typeof rec.metadata === 'object' && !Array.isArray(rec.metadata)
          ? (rec.metadata as Record<string, unknown>)
          : undefined,
      timestamp: typeof rec.timestamp === 'string' ? rec.timestamp : undefined,
    });
  }
  parsed.sort((a, b) => a.step - b.step);
  return parsed;
}

export interface PendingMCPApprovalState {
  server_uid: string;
  tool_name: string;
  arguments: Record<string, unknown>;
  args_sha256: string;
  session_uid: string | null;
  principal_epoch: number;
  kb_id?: string | null;
}

export function resolveScopeClearedApprovals(
  currentPrincipalEpoch: number,
  nextPrincipalEpoch: number,
  currentSessionUid: string | null,
  nextSessionUid: string | null,
  current: PendingMCPApprovalState | null,
  currentKbId?: string | null,
  nextKbId?: string | null
): PendingMCPApprovalState | null {
  if (!current) {
    return null;
  }
  if (currentPrincipalEpoch !== nextPrincipalEpoch || current.principal_epoch !== nextPrincipalEpoch) {
    return null;
  }
  if (currentSessionUid !== nextSessionUid || current.session_uid !== nextSessionUid) {
    return null;
  }
  if (
    currentKbId !== undefined &&
    nextKbId !== undefined &&
    (currentKbId !== nextKbId || (current.kb_id !== undefined && current.kb_id !== nextKbId))
  ) {
    return null;
  }
  return current;
}

export type ParserAdapterName =
  | 'native'
  | 'docreader'
  | 'mineru'
  | 'markitdown'
  | 'simple'
  | 'vlm_ocr'
  | 'asr';

export const ALLOWED_PARSER_ADAPTERS: readonly ParserAdapterName[] = [
  'native',
  'docreader',
  'mineru',
  'markitdown',
  'simple',
  'vlm_ocr',
  'asr',
] as const;

export const EXTENSION_PARSER_DEFAULTS: Readonly<Record<string, ParserAdapterName>> = {
  '.pdf': 'mineru',
  '.docx': 'docreader',
  '.pptx': 'docreader',
  '.xlsx': 'docreader',
  '.md': 'markitdown',
  '.txt': 'simple',
  '.png': 'vlm_ocr',
  '.mp3': 'asr',
};

export interface ParentChildAndParserConfig {
  parentChildEnabled: boolean;
  parentChunkSize: number;
  childChunkSize: number;
  childOverlap: number;
  defaultParser: ParserAdapterName;
  extensionParsers: Record<string, ParserAdapterName>;
}

export function validateParentChildAndParserConfig(input: {
  parentChildEnabled: boolean;
  parentChunkSize: number;
  childChunkSize: number;
  childOverlap: number;
  defaultParser?: string;
  extensionParsers: Record<string, string>;
}): { ok: boolean; error?: string } {
  const allowedSet = new Set<string>(ALLOWED_PARSER_ADAPTERS);
  if (input.defaultParser !== undefined && !allowedSet.has(input.defaultParser)) {
    return { ok: false, error: `不支持的默认解析器: ${input.defaultParser}` };
  }
  for (const [ext, adapter] of Object.entries(input.extensionParsers || {})) {
    if (!allowedSet.has(String(adapter || '').trim())) {
      return { ok: false, error: `扩展名 ${ext} 配置了不支持的解析器: ${adapter}` };
    }
  }
  if (input.parentChildEnabled) {
    const pSize = Number(input.parentChunkSize);
    const cSize = Number(input.childChunkSize);
    const cOv = Number(input.childOverlap);
    if (!Number.isInteger(pSize) || pSize < 256 || pSize > 8192) {
      return { ok: false, error: '父分段长度必须为 256 到 8192 的整数' };
    }
    if (!Number.isInteger(cSize) || cSize < 64 || cSize >= pSize) {
      return { ok: false, error: '子分段长度必须为 >= 64 且严格小于父分段长度' };
    }
    if (!Number.isInteger(cOv) || cOv < 0 || cOv >= cSize) {
      return { ok: false, error: '子分段重叠必须满足 0 <= childOverlap < childChunkSize' };
    }
  }
  return { ok: true };
}

export function parseParentChildAndParserConfig(
  profile?: Record<string, unknown> | null
): ParentChildAndParserConfig {
  const allowedSet = new Set<string>(ALLOWED_PARSER_ADAPTERS);
  const rawDefault = String(profile?.default_parser || 'native').toLowerCase();
  const defaultParser: ParserAdapterName = allowedSet.has(rawDefault)
    ? (rawDefault as ParserAdapterName)
    : 'native';

  const extParsers: Record<string, ParserAdapterName> = { ...EXTENSION_PARSER_DEFAULTS };
  if (profile?.extension_parsers && typeof profile.extension_parsers === 'object') {
    for (const [ext, rawAdapter] of Object.entries(
      profile.extension_parsers as Record<string, unknown>
    )) {
      const clean = String(rawAdapter || '').trim().toLowerCase();
      if (allowedSet.has(clean)) {
        extParsers[ext] = clean as ParserAdapterName;
      }
    }
  }

  const rawParent = Number(profile?.parent_chunk_size);
  const parentChunkSize =
    Number.isInteger(rawParent) && rawParent >= 256 && rawParent <= 8192 ? rawParent : 1200;
  const rawChild = Number(profile?.child_chunk_size);
  const childChunkSize =
    Number.isInteger(rawChild) && rawChild >= 64 && rawChild < parentChunkSize ? rawChild : 320;
  const rawOverlap = Number(profile?.child_overlap ?? profile?.chunk_overlap_child);
  const childOverlap =
    Number.isInteger(rawOverlap) && rawOverlap >= 0 && rawOverlap < childChunkSize
      ? rawOverlap
      : Math.min(64, childChunkSize - 1);

  return {
    parentChildEnabled: Boolean(profile?.parent_child_enabled),
    parentChunkSize,
    childChunkSize,
    childOverlap,
    defaultParser,
    extensionParsers: extParsers,
  };
}

export function buildMergedParserProfilePayload(
  chunkingPayload: Record<string, unknown>,
  pcConfig: ParentChildAndParserConfig,
  existingProfile?: Record<string, unknown> | null
): Record<string, unknown> {
  const base: Record<string, unknown> =
    existingProfile && typeof existingProfile === 'object' ? { ...existingProfile } : {};
  return {
    ...base,
    ...chunkingPayload,
    parent_child_enabled: pcConfig.parentChildEnabled,
    parent_chunk_size: pcConfig.parentChunkSize,
    child_chunk_size: pcConfig.childChunkSize,
    child_overlap: pcConfig.childOverlap,
    default_parser: pcConfig.defaultParser,
    extension_parsers: { ...pcConfig.extensionParsers },
  };
}
