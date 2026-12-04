export type NavMode = 'workspace' | 'admin';

export const WORKSPACE_NAV_PATHS = [
  '/admin/dashboard',
  '/workspace',
  '/chat',
  '/admin/knowledge-base',
  '/admin/wiki',
  '/admin/artifacts',
  '/admin/automations',
  '/admin/spaces',
  '/admin/memories',
] as const;

export const ADMIN_NAV_PATHS = [
  '/admin/models',
  '/admin/parsers',
  '/admin/vector-engine',
  '/admin/storage-engine',
  '/admin/agents',
  '/admin/toolbox',
  '/admin/jobs',
  '/admin/qa-traces',
  '/admin/config',
  '/admin/developer',
  '/admin/integrations',
  '/admin/monitor',
  '/admin/logs',
  '/admin/audit',
  '/admin/ops',
  '/admin/analytics',
  '/admin/license',
  '/admin/branding',
  '/admin/rbac',
  '/admin/users',
] as const;

const WORKSPACE_PATH_SET = new Set<string>(WORKSPACE_NAV_PATHS);
const ADMIN_PATH_SET = new Set<string>(ADMIN_NAV_PATHS);

export function resolveNavModeForPath(pathname: string): NavMode {
  const normalized = (pathname || '').trim().replace(/\/+$/, '') || '/admin/dashboard';
  for (const adminPath of ADMIN_PATH_SET) {
    if (normalized === adminPath || normalized.startsWith(`${adminPath}/`)) {
      return 'admin';
    }
  }
  for (const wsPath of WORKSPACE_PATH_SET) {
    if (normalized === wsPath || normalized.startsWith(`${wsPath}/`)) {
      return 'workspace';
    }
  }
  return 'workspace';
}

export interface OnboardingStats {
  hasModels: boolean;
  hasDocs: boolean;
  hasSessions: boolean;
  modelCount?: number;
  docCount?: number;
  sessionCount?: number;
}

export interface OnboardingStepItem {
  id: 'models' | 'knowledge' | 'qa';
  stepNumber: 1 | 2 | 3;
  title: string;
  description: string;
  completed: boolean;
  metricLabel: string;
  primaryPath: string;
  primaryLabel: string;
  secondaryPath?: string;
  secondaryLabel?: string;
}

export function buildOnboardingSteps(stats: OnboardingStats): OnboardingStepItem[] {
  const modelCount = Math.max(0, Number(stats.modelCount ?? (stats.hasModels ? 1 : 0)));
  const docCount = Math.max(0, Number(stats.docCount ?? (stats.hasDocs ? 1 : 0)));
  const sessionCount = Math.max(0, Number(stats.sessionCount ?? (stats.hasSessions ? 1 : 0)));

  return [
    {
      id: 'models',
      stepNumber: 1,
      title: '模型与解析准备',
      description: '配置至少一个对话/向量模型，并核验 MinerU 或原生文档解析适配器。',
      completed: Boolean(stats.hasModels || modelCount > 0),
      metricLabel: `已接入 ${modelCount} 个模型`,
      primaryPath: '/admin/models',
      primaryLabel: '配置模型',
      secondaryPath: '/admin/parsers',
      secondaryLabel: '解析引擎',
    },
    {
      id: 'knowledge',
      stepNumber: 2,
      title: '知识库文档入库',
      description: '上传文档并校验分块切片策略，建立受 RBAC 隔离的知识库索引。',
      completed: Boolean(stats.hasDocs || docCount > 0),
      metricLabel: `当前 ${docCount} 篇文档`,
      primaryPath: '/admin/knowledge-base',
      primaryLabel: '管理知识库',
    },
    {
      id: 'qa',
      stepNumber: 3,
      title: '可信问答与维基',
      description: '发起带引用溯源的对话提问，或进入百科维基模式阅读结构化知识。',
      completed: Boolean(stats.hasSessions || sessionCount > 0),
      metricLabel: `已产生 ${sessionCount} 次会话`,
      primaryPath: '/chat',
      primaryLabel: '开始问答',
      secondaryPath: '/admin/wiki',
      secondaryLabel: '维基阅读',
    },
  ];
}

export function formatRecallScore(score: number | null | undefined): string {
  if (score === null || score === undefined || !Number.isFinite(score)) {
    return '-';
  }
  return Number(score).toFixed(3);
}

export interface RecallHitItem {
  key: string;
  chunkId: string;
  docId: string;
  docName: string;
  content: string;
  vectorScore: number | null;
  bm25Score: number | null;
  graphScore: number | null;
  rerankScore: number | null;
  finalScore: number;
  modes: string[];
  metadata: Record<string, unknown>;
}

function readNum(obj: Record<string, unknown>, ...keys: string[]): number | null {
  for (const key of keys) {
    const raw = obj[key];
    if (typeof raw === 'number' && Number.isFinite(raw)) {
      return raw;
    }
    if (typeof raw === 'string' && raw.trim() !== '') {
      const parsed = Number(raw);
      if (Number.isFinite(parsed)) {
        return parsed;
      }
    }
  }
  return null;
}

function readStr(obj: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const raw = obj[key];
    if (typeof raw === 'string' && raw.trim() !== '') {
      return raw.trim();
    }
  }
  return '';
}

export function normalizeRecallHits(rawResponse: unknown): RecallHitItem[] {
  if (!rawResponse || typeof rawResponse !== 'object') {
    return [];
  }
  const resp = rawResponse as Record<string, unknown>;
  const map = new Map<string, RecallHitItem>();

  const ingestItem = (modeName: string, rawItem: Record<string, unknown>, idx: number) => {
    const meta =
      rawItem.metadata && typeof rawItem.metadata === 'object'
        ? (rawItem.metadata as Record<string, unknown>)
        : {};
    const chunkId = readStr(rawItem, 'chunk_id', 'chunkId') || readStr(meta, 'chunk_id', 'chunkId');
    const docId = readStr(rawItem, 'doc_id', 'docId') || readStr(meta, 'doc_id', 'docId');
    const docName =
      readStr(rawItem, 'doc_name', 'docName', 'title', 'source') ||
      readStr(meta, 'doc_name', 'docName', 'title', 'file_name') ||
      docId ||
      '未命名文档';
    const content = readStr(rawItem, 'content', 'text', 'snippet', 'chunk_text');
    const key = chunkId
      ? `chunk:${chunkId}`
      : docId
        ? `doc:${docId}:${content.slice(0, 48)}`
        : `${modeName}:${idx}:${content.slice(0, 48)}`;

    const baseScore = readNum(rawItem, 'final_score', 'rerank_score', 'score', 'similarity', 'relevance') ?? 0;
    let vectorScore = readNum(rawItem, 'vector_score', 'dense_score', 'vec_score');
    let bm25Score = readNum(rawItem, 'bm25_score', 'keyword_score', 'sparse_score', 'lexical_score');
    let graphScore = readNum(rawItem, 'graph_score', 'kg_score');
    let rerankScore = readNum(rawItem, 'rerank_score', 'cross_score');

    const modeLower = modeName.toLowerCase();
    if (modeLower === 'vector' && vectorScore === null) {
      vectorScore = baseScore;
    } else if ((modeLower === 'keyword' || modeLower === 'bm25') && bm25Score === null) {
      bm25Score = baseScore;
    } else if (modeLower === 'graph' && graphScore === null) {
      graphScore = baseScore;
    } else if ((modeLower === 'rerank' || modeLower === 'hybrid') && rerankScore === null) {
      rerankScore = baseScore;
    }

    const existing = map.get(key);
    if (existing) {
      if (vectorScore !== null) existing.vectorScore = Math.max(existing.vectorScore ?? -Infinity, vectorScore);
      if (bm25Score !== null) existing.bm25Score = Math.max(existing.bm25Score ?? -Infinity, bm25Score);
      if (graphScore !== null) existing.graphScore = Math.max(existing.graphScore ?? -Infinity, graphScore);
      if (rerankScore !== null) existing.rerankScore = Math.max(existing.rerankScore ?? -Infinity, rerankScore);
      existing.finalScore = Math.max(existing.finalScore, baseScore);
      if (modeName && !existing.modes.includes(modeName)) {
        existing.modes.push(modeName);
      }
      return;
    }

    map.set(key, {
      key,
      chunkId: chunkId || `hit-${idx + 1}`,
      docId,
      docName,
      content,
      vectorScore,
      bm25Score,
      graphScore,
      rerankScore,
      finalScore: baseScore,
      modes: modeName ? [modeName] : [],
      metadata: meta,
    });
  };

  if (resp.runs && typeof resp.runs === 'object' && !Array.isArray(resp.runs)) {
    for (const [modeName, runBody] of Object.entries(resp.runs as Record<string, unknown>)) {
      if (!runBody || typeof runBody !== 'object') continue;
      const items = (runBody as Record<string, unknown>).items;
      if (Array.isArray(items)) {
        items.forEach((item, idx) => {
          if (item && typeof item === 'object') {
            ingestItem(modeName, item as Record<string, unknown>, idx);
          }
        });
      }
    }
  }

  for (const listKey of ['hits', 'items', 'results']) {
    const arr = resp[listKey];
    if (Array.isArray(arr)) {
      arr.forEach((item, idx) => {
        if (item && typeof item === 'object') {
          ingestItem(readStr(item as Record<string, unknown>, 'mode', 'channel') || 'hybrid', item as Record<string, unknown>, idx);
        }
      });
    }
  }

  return Array.from(map.values()).sort((a, b) => b.finalScore - a.finalScore);
}

export interface ChunkOverrideInput {
  overrideContent?: string | null;
  isEnabled?: boolean;
  qaHints?: string[];
}

export const MAX_CHUNK_OVERRIDE_BYTES = 64 * 1024;
export const MAX_CHUNK_OVERRIDE_HINTS = 20;

export function validateChunkOverrideInput(input: ChunkOverrideInput): {
  valid: boolean;
  error?: string;
  normalizedHints: string[];
} {
  const hintsRaw = Array.isArray(input.qaHints) ? input.qaHints : [];
  if (hintsRaw.length > MAX_CHUNK_OVERRIDE_HINTS) {
    return {
      valid: false,
      error: `QA 提示词数量不能超过 ${MAX_CHUNK_OVERRIDE_HINTS} 条`,
      normalizedHints: [],
    };
  }
  const seen = new Set<string>();
  const normalizedHints: string[] = [];
  for (const raw of hintsRaw) {
    const clean = String(raw || '').trim();
    if (!clean) continue;
    if (clean.length > 256) {
      return {
        valid: false,
        error: '单条 QA 提示词长度不能超过 256 字符',
        normalizedHints: [],
      };
    }
    if (!seen.has(clean)) {
      seen.add(clean);
      normalizedHints.push(clean);
    }
  }

  const enabled = input.isEnabled !== false;
  const content = input.overrideContent ?? '';
  const byteLen = new TextEncoder().encode(content).length;
  if (byteLen > MAX_CHUNK_OVERRIDE_BYTES) {
    return {
      valid: false,
      error: '分块覆盖文本不能超过 64 KiB',
      normalizedHints,
    };
  }

  const hasText = content.trim().length > 0;
  if (enabled && !hasText && normalizedHints.length === 0) {
    return {
      valid: false,
      error: '启用状态下请提供覆盖正文或 QA 提示词',
      normalizedHints,
    };
  }

  return {
    valid: true,
    normalizedHints,
  };
}
