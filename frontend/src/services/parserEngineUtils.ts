export type ParserProvider = 'native' | 'mineru' | 'doc2x' | 'docreader' | 'vlm_ocr' | 'markitdown' | 'asr';
export type ParserDeploymentMode = 'builtin' | 'local_self_hosted' | 'cloud_api';
export type ParserFallbackPolicy = 'fallback_native' | 'strict_fail';

export interface ParserEngineItem {
  id: number;
  engine_uid: string;
  name: string;
  provider: ParserProvider | string;
  deployment_mode: ParserDeploymentMode | string;
  base_url: string;
  endpoint_path: string;
  has_api_key: boolean;
  api_key_masked: string;
  supported_extensions: string[];
  fallback_policy: ParserFallbackPolicy | string;
  timeout_seconds: number;
  extra_config: Record<string, unknown>;
  is_builtin: boolean;
  is_default: boolean;
  is_enabled: boolean;
  last_health_status?: string | null;
  last_health_version?: string | null;
  last_health_checked_at?: string | null;
  last_health_error?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ParserCompareResponse {
  filename: string;
  engine_uid: string;
  engine_name: string;
  fallback_policy: string;
  fallback_applied: boolean;
  fallback_reason: string;
  baseline: {
    engine: string;
    markdown: string;
    char_count: number;
    latency_ms: number;
  };
  candidate: {
    engine: string;
    markdown: string;
    char_count: number;
    latency_ms: number;
  };
}

export interface ParserDeployGuideResponse {
  service_port: number;
  recommended_mode: string;
  recommended_url: string;
  endpoint_path: string;
  health_path: string;
  compose_yaml: string;
  cli_start_command: string;
  cpu_fallback_env: string;
  security_note: string;
  recommended_env_vars: string[];
}

export function getDeploymentModeMeta(mode: string): {
  label: string;
  color: 'default' | 'primary' | 'info';
} {
  switch ((mode || '').trim().toLowerCase()) {
    case 'builtin':
      return { label: '系统内置', color: 'default' };
    case 'local_self_hosted':
      return { label: '本地私有服务', color: 'primary' };
    case 'cloud_api':
      return { label: '云端 API', color: 'info' };
    default:
      return { label: mode || '未知模式', color: 'default' };
  }
}

export function getProviderDefaults(provider: string, mode: string): {
  endpoint_path: string;
  base_url_placeholder: string;
  supported_extensions: string[];
} {
  const p = (provider || '').trim().toLowerCase();
  const m = (mode || '').trim().toLowerCase();
  if (p === 'mineru') {
    return {
      endpoint_path: '/file_parse',
      base_url_placeholder: m === 'cloud_api' ? 'https://mineru.net/api/v4' : 'http://127.0.0.1:8009',
      supported_extensions: ['pdf', 'png', 'jpg'],
    };
  }
  if (p === 'doc2x') {
    return {
      endpoint_path: '/api/v2/parse/pdf',
      base_url_placeholder: 'https://v2.doc2x.noedgeai.com',
      supported_extensions: ['pdf', 'png', 'jpg'],
    };
  }
  if (p === 'vlm_ocr') {
    return {
      endpoint_path: '/v1/ocr/parse',
      base_url_placeholder: m === 'cloud_api' ? 'https://api.example.com' : 'http://127.0.0.1:8088',
      supported_extensions: ['pdf', 'png', 'jpg'],
    };
  }
  return {
    endpoint_path: '/file_parse',
    base_url_placeholder: m === 'cloud_api' ? 'https://parser.example.com' : 'http://127.0.0.1:8009',
    supported_extensions: ['pdf', 'docx', 'md', 'txt'],
  };
}

export function formatParserExtensions(extensions: string[]): string {
  const clean = (extensions || []).map((e) => e.trim().toLowerCase()).filter(Boolean);
  return clean.length > 0 ? clean.join(', ') : 'pdf, docx, md, txt';
}

export function sanitizeCompareMarkdown(markdown: string, maxChars = 12000): string {
  const clean = (markdown || '')
    .replace(/<script[\s\S]*?>[\s\S]*?<\/script>/gi, '')
    .replace(/<iframe[\s\S]*?>[\s\S]*?<\/iframe>/gi, '');
  if (clean.length <= maxChars) return clean;
  return `${clean.slice(0, maxChars)}\n\n... (已截断，总长 ${clean.length} 字符)`;
}

export function validateParserEngineForm(input: {
  name: string;
  provider: string;
  deployment_mode: string;
  base_url: string;
  timeout_seconds: number;
}): string | null {
  if (!input.name.trim()) {
    return '请输入解析引擎名称';
  }
  const mode = input.deployment_mode.trim().toLowerCase();
  if (!['builtin', 'local_self_hosted', 'cloud_api'].includes(mode)) {
    return '请选择有效的部署模式';
  }
  if (mode !== 'builtin' && !input.base_url.trim()) {
    return '非内置引擎必须填写服务地址 Base URL';
  }
  if (mode === 'cloud_api' && /^https?:\/\/(127\.0\.0\.1|localhost|10\.|192\.168\.|169\.254\.)/i.test(input.base_url.trim())) {
    return '云端 API 模式不允许指向内网或回环地址';
  }
  if (mode === 'local_self_hosted' && /^https?:\/\/(169\.254\.|\[?fe80:|\[?fd00:ec2::254)/i.test(input.base_url.trim())) {
    return '不允许访问链路本地或云元数据保留地址';
  }
  if (input.timeout_seconds < 5 || input.timeout_seconds > 600) {
    return '超时时间需在 5 至 600 秒之间';
  }
  return null;
}
