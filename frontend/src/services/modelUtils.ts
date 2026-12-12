export type ModelCategory = 'llm' | 'embedding' | 'rerank' | 'vlm' | 'asr';

export type ModelTestStatus = 'success' | 'failed' | 'timeout' | 'unreachable';

export interface ModelConfigItem {
  id: number;
  model_uid: string;
  name: string;
  category: ModelCategory;
  provider: string;
  base_url: string;
  model_name: string;
  api_key_masked: string;
  has_api_key: boolean;
  is_default: boolean;
  is_enabled: boolean;
  extra_config: Record<string, unknown>;
  last_test_status: ModelTestStatus | null;
  last_test_latency_ms: number | null;
  last_tested_at: string | null;
  created_by: number | null;
  updated_by: number | null;
  created_at: string;
  updated_at: string;
}

export interface ModelConfigCreatePayload {
  model_uid?: string;
  name: string;
  category: ModelCategory;
  provider: string;
  base_url: string;
  model_name: string;
  api_key?: string;
  is_default: boolean;
  is_enabled: boolean;
  extra_config: Record<string, unknown>;
}

export interface ModelConfigUpdatePayload {
  name?: string;
  category?: ModelCategory;
  provider?: string;
  base_url?: string;
  model_name?: string;
  api_key?: string;
  clear_api_key?: boolean;
  is_default?: boolean;
  is_enabled?: boolean;
  extra_config?: Record<string, unknown>;
}

export interface ModelTestResult {
  model_uid: string;
  test_status: ModelTestStatus;
  latency_ms: number;
  http_status: number | null;
  model_matched: boolean;
  message: string;
  tested_at: string;
  available_models?: string[];
}

export interface ModelDraftProbePayload {
  model_uid?: string;
  category: ModelCategory;
  provider: string;
  base_url: string;
  model_name: string;
  api_key?: string;
  clear_api_key?: boolean;
}

export function validateModelUidInput(rawUid: string): string | null {
  const uid = rawUid.trim().toLowerCase();
  if (!uid) {
    return null;
  }
  if (uid.includes('..')) {
    return '模型标识 model_uid 不能包含连续小数点 (..)';
  }
  if (!/^[a-z0-9][a-z0-9._-]{1,62}$/.test(uid)) {
    return '模型标识 model_uid 需为 2-63 位，以小写字母或数字开头，仅允许小写字母、数字、点(.)、中划线(-)和下划线(_)';
  }
  return null;
}

export interface ModelEditFormInput {
  name: string;
  category: ModelCategory;
  provider: string;
  base_url: string;
  model_name: string;
  api_key: string;
  clear_api_key: boolean;
  is_default: boolean;
  is_enabled: boolean;
  extra_config: Record<string, unknown>;
}

export const MODEL_CATEGORIES: readonly { value: ModelCategory; labelZh: string; labelEn: string }[] = [
  { value: 'llm', labelZh: '对话 LLM', labelEn: 'LLM Chat' },
  { value: 'embedding', labelZh: '向量 Embedding', labelEn: 'Embedding' },
  { value: 'rerank', labelZh: '重排 Rerank', labelEn: 'Rerank' },
  { value: 'vlm', labelZh: '视觉 VLM', labelEn: 'Vision VLM' },
  { value: 'asr', labelZh: '语音 ASR', labelEn: 'Speech ASR' },
];

export const MODEL_PROVIDER_PRESETS: readonly { value: string; label: string; suggestedBaseUrl: string }[] = [
  { value: 'openai', label: 'OpenAI', suggestedBaseUrl: 'https://api.openai.com/v1' },
  { value: 'openai_compatible', label: 'OpenAI Compatible', suggestedBaseUrl: 'https://api.example.com/v1' },
  { value: 'anthropic', label: 'Anthropic Claude', suggestedBaseUrl: 'https://api.anthropic.com' },
  { value: 'dashscope', label: 'Alibaba DashScope', suggestedBaseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1' },
  { value: 'ollama', label: 'Ollama (Local / Cluster)', suggestedBaseUrl: 'http://127.0.0.1:11434' },
  { value: 'custom', label: 'Custom Endpoint', suggestedBaseUrl: '' },
];

const FORBIDDEN_EXTRA_KEYS = new Set([
  'api_key',
  'apikey',
  'api_key_encrypted',
  'secret',
  'secret_key',
  'password',
  'token',
  'access_token',
  'client_secret',
  'authorization',
  'x-api-key',
]);

export function buildModelUpdatePayload(input: ModelEditFormInput): ModelConfigUpdatePayload {
  const payload: ModelConfigUpdatePayload = {
    name: input.name.trim(),
    category: input.category,
    provider: input.provider.trim().toLowerCase(),
    base_url: input.base_url.trim(),
    model_name: input.model_name.trim(),
    is_default: input.is_default,
    is_enabled: input.is_enabled,
    extra_config: input.extra_config,
  };
  if (input.clear_api_key) {
    payload.clear_api_key = true;
    return payload;
  }
  const trimmedKey = input.api_key.trim();
  if (trimmedKey.length > 0) {
    payload.api_key = trimmedKey;
  }
  return payload;
}

export function sanitizeExtraConfigObject(
  rawJson: string
): { ok: true; value: Record<string, unknown> } | { ok: false; error: string } {
  const trimmed = rawJson.trim();
  if (!trimmed) {
    return { ok: true, value: {} };
  }
  let parsed: unknown;
  try {
    parsed = JSON.parse(trimmed);
  } catch {
    return { ok: false, error: 'extra_config 必须是合法的 JSON 对象' };
  }
  if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) {
    return { ok: false, error: 'extra_config 必须是 JSON 对象（例如 {"temperature": 0.2}）' };
  }
  const obj = parsed as Record<string, unknown>;
  for (const key of Object.keys(obj)) {
    const kl = key.trim().toLowerCase();
    if (!kl) {
      return { ok: false, error: 'extra_config 包含空键名' };
    }
    if (
      FORBIDDEN_EXTRA_KEYS.has(kl) ||
      (kl.includes('api') && kl.includes('key')) ||
      kl.includes('secret') ||
      kl.includes('password')
    ) {
      return { ok: false, error: `extra_config 不允许包含敏感字段 "${key}"` };
    }
  }
  return { ok: true, value: obj };
}

export function hasStoredKeyBadge(item: Pick<ModelConfigItem, 'has_api_key' | 'api_key_masked'>): boolean {
  return Boolean(item.has_api_key || (item.api_key_masked && item.api_key_masked.trim().length > 0));
}

const MODEL_ERROR_CODE_MESSAGES: Record<string, string> = {
  UNAUTHORIZED: '登录凭证缺失，请先登录',
  INVALID_TOKEN: '登录凭证无效，请重新登录',
  TOKEN_EXPIRED: '登录已过期，请重新登录',
  TOKEN_REVOKED: '会话已被撤销，请重新登录',
  INVALID_SCOPE: '模型中心为全局管理接口，不能携带作用域上下文',
  PERMISSION_DENIED: '当前账号缺少全局系统配置权限',
  WRITE_FROZEN: '系统当前处于写冻结维护窗口，暂不支持修改或探针写入',
  WRITE_FREEZE_UNAVAILABLE: '写冻结状态不可用，写入已安全拦截',
  SSRF_BLOCKED: '目标地址触发 SSRF 安全策略拦截（禁止内网/元数据地址）',
  INVALID_MODEL_BASE_URL: '模型 Base URL 不合法或包含不安全凭据片段',
  INVALID_MODEL_CONFIG: '模型配置参数不合法，请检查必填项与附加 JSON 参数',
  MODEL_CONFLICT: '模型唯一标识或同类默认模型约束冲突',
  MODEL_NOT_FOUND: '未找到指定模型配置，可能已被删除',
  AUTHZ_POLICY_UNAVAILABLE: '授权策略服务不可用，请稍后重试',
  ADMIN_STORE_UNAVAILABLE: '模型配置存储服务不可用，请稍后重试',
};

export function extractModelErrorCode(reason: unknown): string | undefined {
  if (!reason || typeof reason !== 'object') {
    return undefined;
  }
  const errObj = reason as {
    response?: { data?: { data?: { error_code?: unknown } } };
    data?: { error_code?: unknown };
    error_code?: unknown;
  };
  const nested = errObj.response?.data?.data?.error_code ?? errObj.data?.error_code ?? errObj.error_code;
  return typeof nested === 'string' && nested.trim() ? nested.trim() : undefined;
}

export function formatModelErrorMessage(reason: unknown, fallback: string): string {
  const code = extractModelErrorCode(reason);
  const resp =
    reason && typeof reason === 'object' && 'response' in reason
      ? (reason as { response?: { status?: number; data?: { message?: unknown } } }).response
      : undefined;
  const serverMsg = typeof resp?.data?.message === 'string' ? resp.data.message.trim() : '';
  if (code && Object.hasOwn(MODEL_ERROR_CODE_MESSAGES, code)) {
    if (
      serverMsg &&
      (code === 'INVALID_MODEL_CONFIG' || code === 'INVALID_MODEL_BASE_URL' || code === 'SSRF_BLOCKED')
    ) {
      return `${MODEL_ERROR_CODE_MESSAGES[code]}：${serverMsg} (${code})`;
    }
    return `${MODEL_ERROR_CODE_MESSAGES[code]} (${code})`;
  }
  if (serverMsg) {
    return serverMsg;
  }
  if (typeof resp?.status === 'number') {
    return `${fallback} (HTTP ${resp.status})`;
  }
  return fallback;
}

export interface OllamaDiscoveredModel {
  model_name: string;
  display_name: string;
  suggested_category: ModelCategory;
  suggested_uid: string;
  size: number;
  family?: string;
  parameter_size?: string;
  quantization_level?: string;
  modified_at?: string;
  already_registered: boolean;
  existing_model_uid?: string;
}

export interface OllamaDiscoverResponse {
  base_url: string;
  latency_ms: number;
  models: OllamaDiscoveredModel[];
  total: number;
}

export interface OllamaSyncModelItem {
  model_name: string;
  name?: string;
  category: ModelCategory;
  model_uid?: string;
}

export interface OllamaSyncResponse {
  base_url: string;
  created: ModelConfigItem[];
  skipped: { model_name: string; model_uid: string; reason: string }[];
  failed: { model_name: string; reason: string }[];
  created_count: number;
  skipped_count: number;
  failed_count: number;
}

export function inferOllamaModelCategory(modelName: string, family = ''): ModelCategory {
  const combined = `${modelName} ${family}`.toLowerCase();
  if (combined.includes('rerank')) {
    return 'rerank';
  }
  if (
    combined.includes('embed') ||
    combined.includes('bge-') ||
    combined.includes('m3e') ||
    combined.includes('nomic-embed') ||
    combined.includes('mxbai-embed') ||
    combined.includes('snowflake-arctic-embed') ||
    combined.includes('text-embedding')
  ) {
    return 'embedding';
  }
  if (
    combined.includes('llava') ||
    combined.includes('minicpm-v') ||
    combined.includes('moondream') ||
    combined.includes('bakllava') ||
    combined.includes('vision') ||
    combined.includes('-vl') ||
    combined.includes('vl:')
  ) {
    return 'vlm';
  }
  return 'llm';
}

export type InferredModelCategory = ModelCategory | 'other';

export function inferModelCategory(modelId: string): InferredModelCategory {
  const id = modelId.trim().toLowerCase();
  if (!id) {
    return 'llm';
  }
  if (/(rerank|bge-reranker|gte-rerank|jina-reranker|cohere-rerank)/.test(id)) {
    return 'rerank';
  }
  if (
    /(embed|embedding|text-embedding|bge[-_]|e5[-_]|gte[-_]|text2vec|m3e|nomic-embed|mxbai-embed|snowflake-arctic-embed|jina-embeddings|multimodal-embedding)/.test(
      id
    )
  ) {
    return 'embedding';
  }
  if (
    /(^|[-_/])asr($|[-_/:0-9])|whisper|paraformer|sensevoice|fun-asr|speech|audio|realtime|cosyvoice|(^|[-_/])tts($|[-_/:0-9])|sambert|voice/.test(
      id
    )
  ) {
    return 'asr';
  }
  if (
    /(^|[-_/])vl($|[-_/:0-9])|vision|omni|(^|[-_/])qvq($|[-_/:0-9])|pixtral|llava|internvl|minicpm-v|moondream|bakllava|glm-4(\.[0-9]+)?v|qwen[0-9.]*-vl|step-1v|yi-vision/.test(
      id
    )
  ) {
    return 'vlm';
  }
  if (
    /(wanx|flux|stable-diffusion|dall-e|cogview|midjourney|imagen|kolors|sdxl|(^|[-_/])(t2i|i2i|t2v|i2v)($|[-_/])|video|image-gen|text-to-image|animate|wordart|facechain|portrait|emo[-_]|liveportrait|suno|music)/.test(
      id
    )
  ) {
    return 'other';
  }
  return 'llm';
}

export function doesModelMatchCategory(modelId: string, category: ModelCategory): boolean {
  return inferModelCategory(modelId) === category;
}

export function formatModelCategoryTag(category: InferredModelCategory): string {
  switch (category) {
    case 'llm':
      return 'LLM';
    case 'embedding':
      return 'Embedding';
    case 'rerank':
      return 'Rerank';
    case 'vlm':
      return 'VLM';
    case 'asr':
      return 'ASR';
    default:
      return '其他';
  }
}

export function filterAvailableModelsByCategory(
  models: string[],
  category: ModelCategory,
  options?: { onlyMatched?: boolean; search?: string }
): { filtered: string[]; matchedCount: number; totalCount: number } {
  const seen = new Set<string>();
  const unique: string[] = [];
  for (const raw of models || []) {
    const trimmed = String(raw || '').trim();
    if (!trimmed || seen.has(trimmed)) {
      continue;
    }
    seen.add(trimmed);
    unique.push(trimmed);
  }

  const matchedModels = unique.filter((id) => doesModelMatchCategory(id, category));
  const onlyMatched = options?.onlyMatched !== false;
  const baseList = onlyMatched ? matchedModels : unique;
  const searchKey = (options?.search || '').trim().toLowerCase();
  const filtered = searchKey
    ? baseList.filter((id) => id.toLowerCase().includes(searchKey))
    : baseList;

  return {
    filtered,
    matchedCount: matchedModels.length,
    totalCount: unique.length,
  };
}

export function formatModelSizeBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) {
    return '-';
  }
  const gb = bytes / (1024 * 1024 * 1024);
  if (gb >= 1) {
    return `${gb.toFixed(2)} GB`;
  }
  const mb = bytes / (1024 * 1024);
  return `${Math.max(1, Math.round(mb))} MB`;
}

export function validateOllamaBaseUrl(rawUrl: string): string | null {
  const trimmed = rawUrl.trim();
  if (!trimmed) {
    return '请输入 Ollama 服务地址（例如 http://127.0.0.1:11434）';
  }
  try {
    const parsed = new URL(trimmed);
    if (!['http:', 'https:'].includes(parsed.protocol)) {
      return 'Ollama 地址必须以 http:// 或 https:// 开头';
    }
    if (!parsed.hostname) {
      return 'Ollama 地址缺少主机名';
    }
  } catch {
    return 'Ollama 地址格式无效';
  }
  return null;
}
