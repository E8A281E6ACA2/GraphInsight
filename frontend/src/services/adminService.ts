/**
 * 管理系统 API 服务 v2.0
 * 使用标准化 API
 */
import axios, { AxiosError } from 'axios';
import type { AxiosRequestConfig } from 'axios';
import type {
  ApiResponse,
  LoginRequest,
  LoginResponseData,
  UserInfo,
  ChangePasswordRequest,
  ConfigItem,
  ConnectionTestResult,
  ModelCatalogResponse,
  SystemStats,
  HealthStatus,
  PerformanceMetricsData,
  QAQualityMetrics,
  SloSnapshot,
  AlertCheckResult,
  LogItem,
  LogQueryParams,
  LogStats,
  ProfileInfo,
  ProfileUpdateRequest,
  PasswordChangeRequest,
  RoleItem,
  PermissionItem,
  BindingItem,
  BindingCreateRequest,
  AdminUserItem,
  PaginatedData,
  AdminUserCreateRequest,
  AdminUserUpdateRequest,
  AdminUserResetPasswordRequest,
  AdminUserBatchStatusRequest,
  AdminUserBatchDeleteRequest,
  AdminUserBatchResetPasswordRequest,
  AdminUserBatchStatusResult,
  AdminUserBatchDeleteResult,
  AdminUserBatchResetPasswordResult,
  JobCreateRequest,
  JobItem,
  JobLogItem,
  JobQueryParams,
  QACostSummary,
  QATraceDetail,
  QATraceItem,
  QATraceQueryParams,
  QATraceStatus,
  QATraceType,
  RetrievalDiagnosticsResult,
  RetrievalModeValue,
  RetrievalModeItem,
  RetrievalModeOperationError,
} from '../types/admin';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken, setAdminToken, syncPreferredAdminHome } from '../utils/adminAuth';

// ============================================================
// Axios 实例配置
// ============================================================

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();
let loginGeneration =0;

const apiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// 请求拦截器 - 添加 token
apiClient.interceptors.request.use(
  (config) => {
    requestEpochs.set(config, getAdminSessionEpoch());
 // Logout carries only its captured identity, never a newer session token.
 const token = config.url === '/api/v1/admin/auth/logout' ? null : getAdminToken();
 requestTokens.set(config, token);
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => Promise.reject(error)
);

// 响应拦截器 - 处理错误
apiClient.interceptors.response.use(
  (response) => {
    const method = String(response.config?.method || 'get').toLowerCase();
    if (method !== 'get') {
      clearAdminReadCache();
    }
    return response;
  },
  (error: AxiosError) => {
    const requestUrl = error.config?.url || '';
    const isLoginRequest = requestUrl.includes('/api/v1/admin/auth/login');
 const isLogoutRequest = requestUrl === '/api/v1/admin/auth/logout';
    if (error.response?.status ===401 && !isLoginRequest && !isLogoutRequest && error.config && requestEpochs.get(error.config) === getAdminSessionEpoch() && requestTokens.get(error.config) === getAdminToken()) {
      // Token 过期或无效，清除并跳转到登录页
      clearAdminSession();
      window.location.href = '/admin/login';
    }
    return Promise.reject(error);
  }
);

// ============================================================
// 错误处理
// ============================================================

interface ApiError {
 message: string;
 code?: number;
 error_code?: string;
 trace_id?: string;
}

type ApiErrorEnvelope = ApiResponse<{ error_code?: string }>;

// Never reflect arbitrary response messages, request bodies or Axios objects.
const errorMessages: Record<string, string> = {
 INVALID_BODY: '请求参数不合法',
 INVALID_CREDENTIALS: '邮箱或密码错误',
 USER_DISABLED: '账号已停用',
 UNAUTHORIZED: '请先登录后再操作',
 INVALID_TOKEN: '登录状态无效，请重新登录',
 TOKEN_EXPIRED: '登录已过期，请重新登录',
 INVALID_PASSWORD: '当前密码不正确',
 PERMISSION_DENIED: '当前账号权限不足',
 USER_CONFLICT: '用户信息冲突',
 ADMIN_STORE_UNAVAILABLE: '身份数据服务暂不可用，请稍后重试',
 AUTHZ_UNAVAILABLE: '权限服务暂不可用，请稍后重试',
 AUTHZ_POLICY_UNAVAILABLE: '授权策略暂不可用，请稍后重试',
 TOKEN_ISSUE_FAILED: '登录凭证签发失败，请稍后重试',
 VERSION_CONFLICT: '配置版本已变更，请核对最新设置后再确认保存',
 UNKNOWN_COMMIT: '保存结果待核实',
 CONFIG_CAS_REQUIRED: '此配置仅支持带版本的单项更新',
 INVALID_SCOPE: '全局配置接口不支持作用域参数',
 NOT_FOUND: '配置不存在',
};

function safeApiError(code?: number, category?: unknown, trace?: unknown): ApiError {
 const error_code = typeof category === 'string' && Object.hasOwn(errorMessages, category) ? category : undefined;
 const trace_id = typeof trace === 'string' && /^[a-zA-Z0-9_.:-]{1,128}$/.test(trace) ? trace : undefined;
 const message = error_code ? errorMessages[error_code] : '请求失败，请重试';
 return { code, error_code, trace_id, message: trace_id ? `${message} [trace_id: ${trace_id}]` : message };
}

type ConfigValueMap = Record<string, unknown>;

type ConnectionTestPayload = Record<string, string | undefined>;

type ReadCacheEntry<T = unknown> = {
  expiresAt: number;
  hasValue?: boolean;
  value?: T;
  promise?: Promise<T>;
};

function isSensitiveConfigResponseKey(key: string): boolean {
  const normalized = key.toLowerCase();
  if (normalized.endsWith('_configured') || normalized.endsWith('_preview')) {
    return false;
  }
  if (['max_tokens', 'max_output_tokens', 'context_tokens', 'context_window'].includes(normalized)) {
    return false;
  }
  return normalized.includes('password') || normalized.includes('secret') || normalized.includes('token') || normalized.includes('key');
}

const DEFAULT_READ_CACHE_TTL_MS = 1200;
const readCache = new Map<string, ReadCacheEntry>();

function stableStringify(value: unknown): string {
  if (value === null || typeof value !== 'object') {
    return JSON.stringify(value);
  }
  if (Array.isArray(value)) {
    return `[${value.map((item) => stableStringify(item)).join(',')}]`;
  }
  const objectValue = value as Record<string, unknown>;
  return `{${Object.keys(objectValue)
    .sort()
    .map((key) => `${JSON.stringify(key)}:${stableStringify(objectValue[key])}`)
    .join(',')}}`;
}

function readCacheKey(url: string, config?: AxiosRequestConfig): string {
  return `${getAdminSessionEpoch()}|${url}|${stableStringify(config?.params || {})}`;
}

function clearAdminReadCache() {
  readCache.clear();
}

async function cachedGetData<T>(
  url: string,
  config?: AxiosRequestConfig,
  options?: { ttlMs?: number }
): Promise<T> {
  const ttlMs = options?.ttlMs ?? DEFAULT_READ_CACHE_TTL_MS;
  const key = readCacheKey(url, config);
  const now = Date.now();
  const cached = readCache.get(key) as ReadCacheEntry<T> | undefined;

  if (cached?.promise) {
    return cached.promise;
  }
  if (cached?.hasValue && cached.expiresAt > now) {
    return cached.value as T;
  }

  const promise = apiClient
    .get<ApiResponse<T>>(url, config)
    .then((response) => {
      const data = extractApiData(response);
      readCache.set(key, {
        expiresAt: Date.now() + ttlMs,
        hasValue: true,
        value: data,
      });
      return data;
    })
    .catch((error) => {
      readCache.delete(key);
      throw error;
    });

  readCache.set(key, {
    expiresAt: now + ttlMs,
    promise,
  });

  return promise;
}

function extractApiData<T>(response: { data: ApiResponse<T> }): T {
 const payload = response.data;
 if (!payload || typeof payload.data === 'undefined') throw safeApiError();
 if (typeof payload.code === 'number' && payload.code >=400) {
 throw safeApiError(payload.code, (payload.data as { error_code?: unknown } | null)?.error_code, payload.trace_id);
 }
 return payload.data;
}

function handleApiError(error: unknown): never {
 if (axios.isAxiosError<ApiErrorEnvelope>(error)) {
 throw safeApiError(error.response?.status, error.response?.data?.data?.error_code,
 error.response?.data?.trace_id || error.response?.headers?.['x-trace-id']);
 }
 const value = error as Partial<ApiError> | null;
 throw safeApiError(value?.code, value?.error_code, value?.trace_id);
}

async function identityGet<T>(url: string, config?: AxiosRequestConfig): Promise<T> {
 return extractApiData(await apiClient.get<ApiResponse<T>>(url, config));
}

function requireProfile(data: ProfileInfo): ProfileInfo {
 if (!data || !Number.isInteger(data.id) || data.id <=0 || typeof data.username !== 'string'
 || !data.username || typeof data.email !== 'string' || typeof data.is_active !== 'boolean'
 || typeof data.created_at !== 'string' || typeof data.login_count !== 'number') throw safeApiError();
 for (const value of [data.full_name, data.phone, data.avatar, data.last_login, data.last_login_ip]) {
 if (value != null && typeof value !== 'string') throw safeApiError();
 }
 if (data.preferred_home_path != null && typeof data.preferred_home_path !== 'string') throw safeApiError();
 return data;
}

export function bindingScopeError(payload: Pick<BindingCreateRequest, 'scope_type' | 'tenant_id' | 'project_id' | 'kb_id'>): string {
 if (payload.scope_type === 'tenant' && !payload.tenant_id?.trim()) return '请输入 Tenant ID';
 if (payload.scope_type === 'project' && !payload.project_id?.trim()) return '请输入 Project ID';
 if (payload.scope_type === 'kb' && !payload.kb_id?.trim()) return '请输入 Knowledge Base ID';
 return '';
}

function requireBindings(data: unknown, userId?: number): BindingItem[] {
 if (!Array.isArray(data)) throw safeApiError();
 for (const binding of data) {
 if (!binding || !Number.isInteger(binding.id) || binding.id <=0
 || !Number.isInteger(binding.user_id) || binding.user_id <=0
 || (userId !== undefined && binding.user_id !== userId)
 || !Number.isInteger(binding.role_id) || binding.role_id <=0
 || typeof binding.role_name !== 'string' || !binding.role_name
 || !['global', 'tenant', 'project', 'kb'].includes(binding.scope_type)
 || typeof binding.created_at !== 'string') throw safeApiError();
 for (const field of ['username', 'email', 'tenant_id', 'project_id', 'kb_id', 'expires_at']) {
 if (!Object.hasOwn(binding, field) || (binding[field] !== null && typeof binding[field] !== 'string')) throw safeApiError();
 }
 if (!Object.hasOwn(binding, 'created_by') || (binding.created_by !== null && !Number.isInteger(binding.created_by))) throw safeApiError();
 }
 return data;
}

export const authApi = {
 async login(data: LoginRequest, isCurrent: () => boolean = () => true): Promise<LoginResponseData> {
 const generation = ++loginGeneration;
 const epoch = getAdminSessionEpoch();
 try {
 const result = extractApiData(await apiClient.post<ApiResponse<LoginResponseData>>('/api/v1/admin/auth/login', data));
 if (!result || typeof result.token !== 'string' || !result.token || !result.user
 || !Number.isInteger(result.user.id) || result.user.id <=0
 || typeof result.user.username !== 'string' || typeof result.expires_in !== 'number') throw safeApiError();
 if (generation !== loginGeneration || epoch !== getAdminSessionEpoch() || !isCurrent()) throw safeApiError();
 clearAdminReadCache();
 setAdminToken(result.token);
 syncPreferredAdminHome(result.user.preferred_home_path);
 return result;
 } catch (error) {
 handleApiError(error);
 }
 },
  /**
   * 注册 - 使用邮箱注册
   */
  async register(data: { email: string; password: string }): Promise<{ user: UserInfo; message: string }> {
    try {
      const response = await apiClient.post<ApiResponse<{ user: UserInfo; message: string }>>(
        '/api/v1/admin/auth/register',
        data
      );

      const result = extractApiData(response);
 if (!result || !result.user) throw safeApiError();
 return result;
 } catch (error) {
 handleApiError(error);
 }
 },

 /**
   * 登出
   */
  async logout(): Promise<void> {
 // Capture before clearing; the audit request must retain only the old identity.
 const token = getAdminToken();
 clearAdminReadCache();
 clearAdminSession();
 try {
 await apiClient.post('/api/v1/admin/auth/logout', undefined, {
 headers: token ? { Authorization: `Bearer ${token}` } : {},
 });
 } catch {
 // Local logout is final even if the audit request fails or times out.
 // No finally cleanup: a late result must not erase a newer identity.
 }
 },

 /** 获取当前用户信息 */
 async getCurrentUser(): Promise<UserInfo> {
    try {
      const epoch = getAdminSessionEpoch();
 const data = await identityGet<UserInfo>('/api/v1/admin/auth/me');
 // me and Profile share the signed UserItem projection; a success shell alone
 // cannot establish a verified identity. Validate without changing null fields.
 requireProfile(data as ProfileInfo);
 if (epoch !== getAdminSessionEpoch()) throw safeApiError();
      syncPreferredAdminHome(data?.preferred_home_path);
      return data;
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 修改密码
   */
  async changePassword(data: ChangePasswordRequest): Promise<void> {
    try {
      await apiClient.post('/api/v1/admin/auth/change-password', data);
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 配置 API
// ============================================================

// 配置分类类型
export type ConfigCategory = 'neo4j' | 'ai_service' | 'nl2cypher' | 'retrieval' | 'embedding' | 'vector_store' | 'document_parser';

const RETRIEVAL_MODE_VALUES = new Set<RetrievalModeValue>(['keyword', 'vector', 'hybrid', 'graph_hybrid']);
const RETRIEVAL_MODE_ALLOWED_KEYS = new Set([
  'id',
  'category',
  'key',
  'value',
  'is_sensitive',
  'is_encrypted',
  'updated_by',
  'updated_at',
  'version',
]);
const RETRIEVAL_MODE_MAX_VERSION = 2147483647;
const TRACE_HEX_32_RE = /^[0-9a-f]{32}$/;
const RFC3339_RE = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})(?:\.(\d+))?(Z|([+-])(\d{2}):(\d{2}))$/;

function isPlainRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function isPositiveSafeInt(value: unknown): value is number {
  return typeof value === 'number' && Number.isSafeInteger(value) && value >= 1;
}

function isValidRFC3339Timestamp(raw: unknown, requireUTC: boolean): raw is string {
  if (typeof raw !== 'string') return false;
  const m = RFC3339_RE.exec(raw);
  if (!m) return false;
  const year = Number(m[1]);
  const month = Number(m[2]);
  const day = Number(m[3]);
  const hour = Number(m[4]);
  const minute = Number(m[5]);
  const second = Number(m[6]);
  const offset = m[8];
  if (month < 1 || month > 12 || hour > 23 || minute > 59 || second > 59) return false;
  const maxDay = new Date(Date.UTC(year, month, 0)).getUTCDate();
  if (day < 1 || day > maxDay) return false;
  if (m[9]) {
    const offH = Number(m[10]);
    const offM = Number(m[11]);
    if (offH > 23 || offM > 59) return false;
  }
  if (requireUTC && offset !== 'Z' && offset !== '+00:00' && offset !== '-00:00') {
    return false;
  }
  return Number.isFinite(Date.parse(raw));
}

function readHeaderCaseInsensitive(headers: unknown, targetName: string): string | undefined {
  if (!headers || typeof headers !== 'object') return undefined;
  const maybeGetter = (headers as { get?: (name: string) => unknown }).get;
  if (typeof maybeGetter === 'function') {
    const val = maybeGetter.call(headers, targetName);
    if (typeof val === 'string') return val;
  }
  const lowerTarget = targetName.toLowerCase();
  for (const [k, v] of Object.entries(headers as Record<string, unknown>)) {
    if (k.toLowerCase() === lowerTarget && typeof v === 'string') {
      return v;
    }
  }
  return undefined;
}

class RetrievalModeValidationSentinel extends Error {
  constructor() {
    super('RETRIEVAL_MODE_RESPONSE_INVALID');
    this.name = 'RetrievalModeValidationSentinel';
  }
}

export function isRetrievalModeValue(value: unknown): value is RetrievalModeValue {
  return typeof value === 'string' && RETRIEVAL_MODE_VALUES.has(value as RetrievalModeValue);
}

export function validateRetrievalModeResponse(
  httpStatus: number,
  headers: Record<string, unknown> | unknown,
  body: unknown,
  expectedPut?: {
    baselineId: number;
    value: RetrievalModeValue;
    expectedVersion: number;
    actorId?: number;
  }
): RetrievalModeItem {
  if (httpStatus !== 200 || !isPlainRecord(body)) {
    throw new RetrievalModeValidationSentinel();
  }
  if (body.code !== 200) {
    throw new RetrievalModeValidationSentinel();
  }
  const expectedMsg = expectedPut ? '更新成功' : '获取成功';
  if (body.message !== expectedMsg) {
    throw new RetrievalModeValidationSentinel();
  }
  if (!isValidRFC3339Timestamp(body.timestamp, true)) {
    throw new RetrievalModeValidationSentinel();
  }
  const rawHeaderTrace = readHeaderCaseInsensitive(headers, 'x-trace-id');
  const headerTrace = typeof rawHeaderTrace === 'string' ? rawHeaderTrace.trim() : '';
  if (!TRACE_HEX_32_RE.test(headerTrace) || body.trace_id !== headerTrace) {
    throw new RetrievalModeValidationSentinel();
  }

  const data = body.data;
  if (!isPlainRecord(data)) {
    throw new RetrievalModeValidationSentinel();
  }
  for (const key of Object.keys(data)) {
    if (!RETRIEVAL_MODE_ALLOWED_KEYS.has(key)) {
      throw new RetrievalModeValidationSentinel();
    }
  }
  for (const reqKey of ['id', 'category', 'key', 'value', 'is_sensitive', 'is_encrypted', 'updated_at', 'version']) {
    if (!Object.hasOwn(data, reqKey)) {
      throw new RetrievalModeValidationSentinel();
    }
  }
  if (
    !isPositiveSafeInt(data.id) ||
    data.category !== 'retrieval' ||
    data.key !== 'mode' ||
    !isRetrievalModeValue(data.value) ||
    data.is_sensitive !== false ||
    data.is_encrypted !== false ||
    !isPositiveSafeInt(data.version) ||
    data.version > RETRIEVAL_MODE_MAX_VERSION
  ) {
    throw new RetrievalModeValidationSentinel();
  }
  if (Object.hasOwn(data, 'updated_by') && !isPositiveSafeInt(data.updated_by)) {
    throw new RetrievalModeValidationSentinel();
  }
  if (data.updated_at !== null && !isValidRFC3339Timestamp(data.updated_at, false)) {
    throw new RetrievalModeValidationSentinel();
  }

  if (expectedPut) {
    if (
      data.id !== expectedPut.baselineId ||
      data.value !== expectedPut.value ||
      data.version !== expectedPut.expectedVersion + 1
    ) {
      throw new RetrievalModeValidationSentinel();
    }
    if (expectedPut.actorId !== undefined && data.updated_by !== expectedPut.actorId) {
      throw new RetrievalModeValidationSentinel();
    }
  }

  const item: RetrievalModeItem = {
    id: data.id,
    category: 'retrieval',
    key: 'mode',
    value: data.value,
    is_sensitive: false,
    is_encrypted: false,
    updated_at: data.updated_at,
    version: data.version,
  };
  if (Object.hasOwn(data, 'updated_by')) {
    item.updated_by = data.updated_by as number;
  }
  return item;
}

const RETRIEVAL_MODE_STATUS_CODES: Record<number, Set<string>> = {
  400: new Set(['INVALID_BODY', 'INVALID_SCOPE']),
  401: new Set(['UNAUTHORIZED', 'INVALID_TOKEN', 'TOKEN_EXPIRED']),
  403: new Set(['PERMISSION_DENIED']),
  404: new Set(['NOT_FOUND']),
  409: new Set(['VERSION_CONFLICT', 'CONFIG_CAS_REQUIRED']),
  503: new Set(['ADMIN_STORE_UNAVAILABLE', 'AUTHZ_POLICY_UNAVAILABLE', 'UNKNOWN_COMMIT']),
};

export function classifyRetrievalModeFailure(
  op: 'get' | 'put',
  err: unknown
): RetrievalModeOperationError {
  if (
    isPlainRecord(err) &&
    typeof err.kind === 'string' &&
    typeof err.message === 'string' &&
    ['unknown_commit', 'conflict', 'not_found', 'invalid_body', 'unauthorized', 'forbidden', 'invalid_scope', 'unavailable'].includes(err.kind)
  ) {
    const safeTrace = typeof err.trace_id === 'string' && TRACE_HEX_32_RE.test(err.trace_id) ? err.trace_id : undefined;
    const safeCode = typeof err.code === 'number' && Number.isSafeInteger(err.code) ? err.code : undefined;
    const safeErrCode = typeof err.error_code === 'string' && Object.hasOwn(errorMessages, err.error_code) ? err.error_code : undefined;
    if (op === 'get' && err.kind === 'unknown_commit') {
      return { kind: 'unavailable', message: '配置数据服务不可用', code: safeCode, error_code: 'ADMIN_STORE_UNAVAILABLE', trace_id: safeTrace };
    }
    return {
      kind: err.kind as RetrievalModeOperationError['kind'],
      message: err.message,
      code: safeCode,
      error_code: safeErrCode,
      trace_id: safeTrace,
    };
  }

  if (axios.isAxiosError(err) && err.response) {
    const status = err.response.status;
    const rawHeaderTrace = readHeaderCaseInsensitive(err.response.headers, 'x-trace-id');
    const headerTrace = typeof rawHeaderTrace === 'string' ? rawHeaderTrace.trim() : '';
    const env = err.response.data;
    const envObj = isPlainRecord(env) ? env : null;
    const envData = envObj && isPlainRecord(envObj.data) ? envObj.data : null;
    const envErrorCode = envData && typeof envData.error_code === 'string' ? envData.error_code : undefined;
    const envTrace = envObj ? envObj.trace_id : undefined;

    let safeTrace: string | undefined;
    let traceConsistent = true;
    if (headerTrace !== '') {
      if (TRACE_HEX_32_RE.test(headerTrace) && envTrace === headerTrace) {
        safeTrace = headerTrace;
      } else {
        traceConsistent = false;
      }
    } else if (envTrace !== undefined) {
      traceConsistent = false;
    }

    const allowedForStatus = RETRIEVAL_MODE_STATUS_CODES[status];
    const shellConsistent =
      envObj !== null &&
      envObj.code === status &&
      envErrorCode !== undefined &&
      Boolean(allowedForStatus && allowedForStatus.has(envErrorCode)) &&
      traceConsistent;

    if (!shellConsistent) {
      if (op === 'put') {
        return { kind: 'unknown_commit', message: '保存结果待核实', code: status, trace_id: safeTrace };
      }
      return {
        kind: 'unavailable',
        message: '配置数据服务不可用',
        code: status,
        error_code: 'ADMIN_STORE_UNAVAILABLE',
        trace_id: safeTrace,
      };
    }

    if (status === 409) {
      return {
        kind: 'conflict',
        code: 409,
        error_code: envErrorCode,
        message: errorMessages[envErrorCode!] || '配置版本已变更',
        trace_id: safeTrace,
      };
    }
    if (status === 404) {
      return {
        kind: 'not_found',
        code: 404,
        error_code: 'NOT_FOUND',
        message: errorMessages.NOT_FOUND,
        trace_id: safeTrace,
      };
    }
    if (status === 400 && envErrorCode === 'INVALID_BODY') {
      return {
        kind: 'invalid_body',
        code: 400,
        error_code: 'INVALID_BODY',
        message: errorMessages.INVALID_BODY,
        trace_id: safeTrace,
      };
    }
    if (status === 400 && envErrorCode === 'INVALID_SCOPE') {
      return {
        kind: 'invalid_scope',
        code: 400,
        error_code: 'INVALID_SCOPE',
        message: errorMessages.INVALID_SCOPE,
        trace_id: safeTrace,
      };
    }
    if (status === 401) {
      return {
        kind: 'unauthorized',
        code: 401,
        error_code: envErrorCode,
        message: errorMessages[envErrorCode!] || errorMessages.UNAUTHORIZED,
        trace_id: safeTrace,
      };
    }
    if (status === 403) {
      return {
        kind: 'forbidden',
        code: 403,
        error_code: 'PERMISSION_DENIED',
        message: errorMessages.PERMISSION_DENIED,
        trace_id: safeTrace,
      };
    }
    if (status === 503 && envErrorCode === 'UNKNOWN_COMMIT') {
      if (op === 'put') {
        return {
          kind: 'unknown_commit',
          code: 503,
          error_code: 'UNKNOWN_COMMIT',
          message: '保存结果待核实',
          trace_id: safeTrace,
        };
      }
      return {
        kind: 'unavailable',
        code: 503,
        error_code: 'ADMIN_STORE_UNAVAILABLE',
        message: '配置数据服务不可用',
        trace_id: safeTrace,
      };
    }
    if (status === 503) {
      return {
        kind: 'unavailable',
        code: 503,
        error_code: envErrorCode,
        message: errorMessages[envErrorCode!] || '配置数据服务不可用',
        trace_id: safeTrace,
      };
    }
  }

  if (op === 'put') {
    return { kind: 'unknown_commit', message: '保存结果待核实' };
  }
  return {
    kind: 'unavailable',
    message: '配置数据服务不可用',
    error_code: 'ADMIN_STORE_UNAVAILABLE',
  };
}

export const configApi = {
  /**
   * 获取所有配置
   */
  async getAll(): Promise<Record<ConfigCategory, Record<string, ConfigItem>>> {
    try {
      // 并行获取各个分类的配置
      const [neo4j, aiService, nl2cypher, retrieval, embedding, vectorStore, documentParser] = await Promise.all([
        cachedGetData<ConfigValueMap>('/api/v1/admin/config/neo4j/all', undefined, { ttlMs: 3000 }),
        cachedGetData<ConfigValueMap>('/api/v1/admin/config/ai-service/all', undefined, { ttlMs: 3000 }),
        cachedGetData<ConfigValueMap>('/api/v1/admin/config/nl2cypher/all', undefined, { ttlMs: 3000 }),
        cachedGetData<Record<string, ConfigItem>>('/api/v1/admin/config/retrieval', undefined, { ttlMs: 3000 }),
        cachedGetData<ConfigValueMap>('/api/v1/admin/config/embedding/all', undefined, { ttlMs: 3000 }),
        cachedGetData<ConfigValueMap>('/api/v1/admin/config/vector-store/all', undefined, { ttlMs: 3000 }),
        cachedGetData<Record<string, ConfigItem>>('/api/v1/admin/config/document_parser', undefined, { ttlMs: 3000 }),
      ]);

      // 转换为 ConfigItem 格式
      const convertToConfigItems = (data: ConfigValueMap, category: string): Record<string, ConfigItem> => {
        const result: Record<string, ConfigItem> = {};
        for (const [key, value] of Object.entries(data)) {
          const isSensitive = isSensitiveConfigResponseKey(key);
          result[key] = {
            id: 0, // 从 /all 端点获取的数据没有 id
            key,
            value: isSensitive ? '' : String(value ?? ''),
            category,
            description: '',
            is_sensitive: isSensitive,
            is_encrypted: false,
            updated_at: new Date().toISOString(),
            version: 1,
          };
        }
        return result;
      };

      return {
        neo4j: convertToConfigItems(neo4j || {}, 'neo4j'),
        ai_service: convertToConfigItems(aiService || {}, 'ai_service'),
        nl2cypher: convertToConfigItems(nl2cypher || {}, 'nl2cypher'),
        retrieval: retrieval || {},
        embedding: convertToConfigItems(embedding || {}, 'embedding'),
        vector_store: convertToConfigItems(vectorStore || {}, 'vector_store'),
        document_parser: documentParser || {},
      };
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 获取指定分类的配置
   */
  async getByCategory(category: ConfigCategory): Promise<Record<string, ConfigItem>> {
    try {
      return await cachedGetData<Record<string, ConfigItem>>(`/api/v1/admin/config/${category}`, undefined, {
        ttlMs: 3000,
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 批量更新配置（走 POST /api/v1/admin/config/batch，避免部分网关拦截 PUT 导致 ERR_EMPTY_RESPONSE）
   */
  async batchUpdate(
    configs: Array<{ category: ConfigCategory; key: string; value: string }>
  ): Promise<{ updated_count: number; total: number }> {
    for (const item of configs) {
      const normCat = String(item.category ?? '').trim().toLowerCase();
      const normKey = String(item.key ?? '').trim().toLowerCase();
      if (normCat === 'retrieval' && normKey === 'mode') {
        throw safeApiError(409, 'CONFIG_CAS_REQUIRED');
      }
    }
    try {
      const response = await apiClient.post<ApiResponse<{ updated_count: number; total: number }>>(
        '/api/v1/admin/config/batch',
        { configs }
      );
      clearAdminReadCache();
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 更新配置（优先 PUT，若无响应/被中间网关阻断 PUT 则自动降级 POST /batch）
   */
  async update(category: ConfigCategory, key: string, value: string): Promise<ConfigItem> {
    const normCat = String(category ?? '').trim().toLowerCase();
    const normKey = String(key ?? '').trim().toLowerCase();
    if (normCat === 'retrieval' && normKey === 'mode') {
      throw safeApiError(409, 'CONFIG_CAS_REQUIRED');
    }
    try {
      const response = await apiClient.put<ApiResponse<ConfigItem>>(
        `/api/v1/admin/config/${category}/${key}`,
        { value }
      );
      return extractApiData(response);
    } catch (error) {
      if (axios.isAxiosError(error) && !error.response) {
        try {
          const response = await apiClient.post<ApiResponse<{ updated_count: number; total: number }>>(
            '/api/v1/admin/config/batch',
            { configs: [{ category, key, value }] }
          );
          extractApiData(response);
          clearAdminReadCache();
          const sensitive = isSensitiveConfigResponseKey(String(key));
          return {
            id: 0,
            category: String(category),
            key: String(key),
            value,
            is_sensitive: sensitive,
            is_encrypted: sensitive,
            updated_at: new Date().toISOString(),
            version: 1,
          };
        } catch (fallbackError) {
          handleApiError(fallbackError);
        }
      }
      handleApiError(error);
    }
  },

  async getRetrievalMode(): Promise<RetrievalModeItem> {
    try {
      const response = await apiClient.get<ApiResponse<RetrievalModeItem>>(
        '/api/v1/admin/config/retrieval/mode',
        { headers: { 'Cache-Control': 'no-store' } }
      );
      return validateRetrievalModeResponse(
        typeof response?.status === 'number' ? response.status : 0,
        response?.headers,
        response?.data
      );
    } catch (error) {
      throw classifyRetrievalModeFailure('get', error);
    }
  },

  async updateRetrievalMode(params: {
    value: RetrievalModeValue;
    expected_version: number;
    baseline_id: number;
    actor_id?: number;
  }): Promise<RetrievalModeItem> {
    if (
      !isRetrievalModeValue(params?.value) ||
      !isPositiveSafeInt(params?.expected_version) ||
      params.expected_version > RETRIEVAL_MODE_MAX_VERSION ||
      !isPositiveSafeInt(params?.baseline_id)
    ) {
      throw {
        kind: 'invalid_body',
        code: 400,
        error_code: 'INVALID_BODY',
        message: errorMessages.INVALID_BODY,
      } satisfies RetrievalModeOperationError;
    }
    try {
      const response = await apiClient.put<ApiResponse<RetrievalModeItem>>(
        '/api/v1/admin/config/retrieval/mode',
        {
          value: params.value,
          expected_version: params.expected_version,
        },
        { headers: { 'Content-Type': 'application/json' } }
      );
      return validateRetrievalModeResponse(
        typeof response?.status === 'number' ? response.status : 0,
        response?.headers,
        response?.data,
        {
          baselineId: params.baseline_id,
          value: params.value,
          expectedVersion: params.expected_version,
          actorId: params.actor_id,
        }
      );
    } catch (error) {
      throw classifyRetrievalModeFailure('put', error);
    }
  },

  /**
   * 测试连接
   */
  async testConnection(
    type: 'neo4j' | 'openai' | 'ai_service' | 'model' | 'embedding' | 'vector_store' | 'document_parser',
    payload?: ConnectionTestPayload
  ): Promise<ConnectionTestResult> {
    try {
      const response = await apiClient.post<ApiResponse<ConnectionTestResult>>(
        `/api/v1/admin/config/test/${type}`,
        payload || {}
      );
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async getLatestModelConnectionTest(): Promise<ConnectionTestResult | null> {
    try {
      return await cachedGetData<ConnectionTestResult | null>('/api/v1/admin/config/test/model/latest', undefined, {
        ttlMs: 3000,
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 获取可用的 AI 服务模型列表
   */
  async getAvailableModels(params?: {
    provider?: string;
    base_url?: string;
    model?: string;
    purpose?: 'chat' | 'embedding';
  }): Promise<ModelCatalogResponse> {
    try {
      const data = await cachedGetData<ModelCatalogResponse | { models: string[] }>(
        '/api/v1/admin/config/ai-service/models',
        { params },
        { ttlMs: 5000 }
      );
      const fallbackModels = Array.isArray(data)
        ? data.filter((item): item is string => typeof item === 'string')
        : [];
      if (data && typeof data === 'object' && 'models' in data && Array.isArray(data.models)) {
        return {
          models: data.models.filter((item): item is string => typeof item === 'string'),
          catalog: Array.isArray((data as ModelCatalogResponse).catalog)
            ? (data as ModelCatalogResponse).catalog
            : [],
          source: typeof (data as ModelCatalogResponse).source === 'string'
            ? (data as ModelCatalogResponse).source
            : undefined,
          source_message: typeof (data as ModelCatalogResponse).source_message === 'string'
            ? (data as ModelCatalogResponse).source_message
            : undefined,
          scenario_profiles:
            typeof (data as ModelCatalogResponse).scenario_profiles === 'object'
              ? (data as ModelCatalogResponse).scenario_profiles
              : undefined,
        };
      }
      return { models: fallbackModels, catalog: [] };
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 监控 API
// ============================================================

export const monitorApi = {
  /**
   * 获取系统统计信息
   */
  async getStats(): Promise<SystemStats> {
    try {
      return await cachedGetData<SystemStats>('/api/v1/admin/monitor/stats');
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 获取健康状态
   */
  async getHealth(): Promise<HealthStatus> {
    try {
      return await cachedGetData<HealthStatus>('/api/v1/admin/monitor/health');
    } catch (error) {
      handleApiError(error);
    }
  },

  async getPerformance(params?: { window_seconds?: number }): Promise<PerformanceMetricsData> {
    try {
      return await cachedGetData<PerformanceMetricsData>('/api/v1/admin/monitor/performance', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getQAQuality(params?: { window_seconds?: number }): Promise<QAQualityMetrics> {
    try {
      return await cachedGetData<QAQualityMetrics>('/api/v1/admin/monitor/qa', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getSloSnapshot(params?: { api_window_seconds?: number; job_window_minutes?: number }): Promise<SloSnapshot> {
    try {
      return await cachedGetData<SloSnapshot>('/api/v1/admin/monitor/slo', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async checkAlerts(params?: {
    send_webhook?: boolean;
    api_window_seconds?: number;
    job_window_minutes?: number;
  }): Promise<AlertCheckResult> {
    try {
      const response = await apiClient.post<ApiResponse<AlertCheckResult>>(
        '/api/v1/admin/monitor/alerts/check',
        null,
        { params }
      );
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 日志 API
// ============================================================

export const logApi = {
  /**
   * 获取日志列表
   */
  async getLogs(params: LogQueryParams): Promise<{ logs: LogItem[]; total: number }> {
    try {
      const data = await cachedGetData<PaginatedData<LogItem>>('/api/v1/admin/logs', { params });
      return {
        logs: Array.isArray(data.items) ? data.items : [],
        total: Number(data.total || 0),
      };
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 获取日志详情
   */
  async getLogDetail(id: number): Promise<LogItem> {
    try {
      return await cachedGetData<LogItem>(`/api/v1/admin/logs/${id}`);
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 获取日志统计
   */
  async getStats(): Promise<LogStats> {
    try {
      return await cachedGetData<LogStats>('/api/v1/admin/logs/stats/summary');
    } catch (error) {
      handleApiError(error);
    }
  },

  async exportLogsCsv(params: LogQueryParams): Promise<Blob> {
    try {
      const response = await apiClient.get<Blob>('/api/v1/admin/logs', {
        params: {
          ...params,
          export: true,
        },
        responseType: 'blob',
      });
      return response.data;
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 清理旧日志
   */
  async cleanup(days: number, dryRun = false): Promise<{ deleted_count: number; days?: number; dry_run?: boolean; cutoff_at?: string }> {
    try {
      const response = await apiClient.delete<ApiResponse<{ deleted_count: number; days?: number; dry_run?: boolean; cutoff_at?: string }>>(
        '/api/v1/admin/logs/clean',
        { params: { days, dry_run: dryRun } }
      );
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },
};


// ============================================================
// 个人设置 API
// ============================================================

export const profileApi = {
  /**
   * 获取个人资料
   */
  async getProfile(): Promise<ProfileInfo> {
    try {
      const epoch = getAdminSessionEpoch();
 const data = requireProfile(await identityGet<ProfileInfo>('/api/v1/admin/profile'));
 if (epoch !== getAdminSessionEpoch()) throw safeApiError();
           return data;
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 更新个人资料
   */
  async updateProfile(data: ProfileUpdateRequest): Promise<ProfileInfo> {
 const epoch = getAdminSessionEpoch();
    try {
      const response = await apiClient.put<ApiResponse<ProfileInfo>>(
        '/api/v1/admin/profile',
        data
      );
      const updated = requireProfile(extractApiData(response));
 if (epoch !== getAdminSessionEpoch()) throw safeApiError();
 syncPreferredAdminHome(updated.preferred_home_path);
 return updated;
    } catch (error) {
      handleApiError(error);
    }
  },

  /**
   * 修改密码
   */
  async changePassword(data: PasswordChangeRequest): Promise<void> {
    try {
      extractApiData(await apiClient.put('/api/v1/admin/profile/password', {
        old_password: data.old_password,
        new_password: data.new_password,
 }));
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// RBAC API
// ============================================================

export const rbacApi = {
  async getRoles(): Promise<RoleItem[]> {
    try {
      return await identityGet<RoleItem[]>('/api/v1/admin/rbac/roles');
    } catch (error) {
      handleApiError(error);
    }
  },

  async getPermissions(): Promise<PermissionItem[]> {
    try {
      return await cachedGetData<PermissionItem[]>('/api/v1/admin/rbac/permissions', undefined, { ttlMs: 5000 });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getBindings(params?: { user_id?: number }): Promise<BindingItem[]> {
    try {
      return requireBindings(await identityGet<unknown>('/api/v1/admin/rbac/bindings', { params }), params?.user_id);
    } catch (error) {
      handleApiError(error);
    }
  },

  async createBinding(payload: BindingCreateRequest): Promise<BindingItem> {
 if (bindingScopeError(payload)) throw safeApiError(400, 'INVALID_BODY');
    try {
      const response = await apiClient.post<ApiResponse<BindingItem>>(
        '/api/v1/admin/rbac/bindings',
        payload
      );
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async deleteBinding(bindingId: number): Promise<void> {
    try {
      extractApiData(await apiClient.delete(`/api/v1/admin/rbac/bindings/${bindingId}`));
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 用户 API
// ============================================================

export const usersApi = {
  async getUsers(params?: {
    page?: number;
    page_size?: number;
    search?: string;
    is_active?: boolean;
    department?: string;
  }): Promise<PaginatedData<AdminUserItem>> {
    try {
      return await identityGet<PaginatedData<AdminUserItem>>('/api/v1/admin/users', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async createUser(payload: AdminUserCreateRequest): Promise<AdminUserItem> {
    try {
      const response = await apiClient.post<ApiResponse<AdminUserItem>>('/api/v1/admin/users', payload);
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async updateUser(userId: number, payload: AdminUserUpdateRequest): Promise<AdminUserItem> {
    try {
      const response = await apiClient.put<ApiResponse<AdminUserItem>>(`/api/v1/admin/users/${userId}`, payload);
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async toggleUserStatus(userId: number): Promise<AdminUserItem> {
    try {
      const response = await apiClient.post<ApiResponse<AdminUserItem>>(`/api/v1/admin/users/${userId}/toggle-status`);
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async resetUserPassword(userId: number, payload: AdminUserResetPasswordRequest): Promise<void> {
    try {
      await apiClient.post(`/api/v1/admin/users/${userId}/reset-password`, payload);
    } catch (error) {
      handleApiError(error);
    }
  },

  async deleteUser(userId: number, softDelete = true): Promise<void> {
    try {
      await apiClient.delete(`/api/v1/admin/users/${userId}`, {
        params: { soft_delete: softDelete },
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  async batchUpdateStatus(payload: AdminUserBatchStatusRequest): Promise<AdminUserBatchStatusResult> {
    try {
      const response = await apiClient.post<ApiResponse<AdminUserBatchStatusResult>>(
        '/api/v1/admin/users/batch-status',
        payload
      );
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async batchDeleteUsers(payload: AdminUserBatchDeleteRequest): Promise<AdminUserBatchDeleteResult> {
    try {
      const response = await apiClient.post<ApiResponse<AdminUserBatchDeleteResult>>(
        '/api/v1/admin/users/batch-delete',
        payload
      );
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async batchResetPassword(payload: AdminUserBatchResetPasswordRequest): Promise<AdminUserBatchResetPasswordResult> {
    try {
      const response = await apiClient.post<ApiResponse<AdminUserBatchResetPasswordResult>>(
        '/api/v1/admin/users/batch-reset-password',
        payload
      );
      return response.data.data!;
    } catch (error) {
      handleApiError(error);
    }
  },

  async exportUsersCsv(params?: {
    search?: string;
    is_active?: boolean;
    department?: string;
    order_by?: string;
    order_desc?: boolean;
  }): Promise<Blob> {
    try {
      const response = await apiClient.get<Blob>('/api/v1/admin/users/export-csv', {
        params,
        responseType: 'blob',
      });
      return response.data;
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 任务中心 API
// ============================================================

export const jobsApi = {
  async createBuildGraph(payload: JobCreateRequest): Promise<JobItem> {
    try {
      const response = await apiClient.post<ApiResponse<JobItem>>('/api/v1/admin/jobs/build-graph', payload);
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async createClearKb(payload: JobCreateRequest): Promise<JobItem> {
    try {
      const response = await apiClient.post<ApiResponse<JobItem>>('/api/v1/admin/jobs/clear-kb', payload);
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async createReindex(payload: JobCreateRequest): Promise<JobItem> {
    try {
      const response = await apiClient.post<ApiResponse<JobItem>>('/api/v1/admin/jobs/reindex', payload);
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async getJobs(params?: JobQueryParams): Promise<PaginatedData<JobItem>> {
    try {
      return await cachedGetData<PaginatedData<JobItem>>('/api/v1/admin/jobs', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  // M4-R1 审计：job detail/logs 后端按 KB 作用域强制（requireAdminJobKBScope），
  // 必须携带 kb_id，否则返回 KB_SCOPE_REQUIRED。
  async getJobById(jobId: number, kbId: string): Promise<JobItem> {
    try {
      return await cachedGetData<JobItem>(`/api/v1/admin/jobs/${jobId}`, {
        params: { kb_id: kbId },
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getJobLogs(
    jobId: number,
    kbId: string,
    params?: { page?: number; page_size?: number },
  ): Promise<PaginatedData<JobLogItem>> {
    try {
      return await cachedGetData<PaginatedData<JobLogItem>>(`/api/v1/admin/jobs/${jobId}/logs`, {
        params: { ...params, kb_id: kbId },
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  async retryJob(jobId: number): Promise<JobItem> {
    try {
      const response = await apiClient.post<ApiResponse<JobItem>>(`/api/v1/admin/jobs/${jobId}:retry`);
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },

  async cancelJob(jobId: number): Promise<JobItem> {
    try {
      const response = await apiClient.post<ApiResponse<JobItem>>(`/api/v1/admin/jobs/${jobId}:cancel`);
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },
};

// ============================================================
// 问答链路追踪 API
// ============================================================

export const qaTracesApi = {
  async getTraces(params?: QATraceQueryParams): Promise<PaginatedData<QATraceItem>> {
    try {
      return await cachedGetData<PaginatedData<QATraceItem>>('/api/v1/admin/qa-traces', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getTrace(traceIdOrPk: string | number, kbId: string): Promise<QATraceDetail> {
    try {
      return await cachedGetData<QATraceDetail>(`/api/v1/admin/qa-traces/${traceIdOrPk}`, {
        params: { kb_id: kbId },
      });
    } catch (error) {
      handleApiError(error);
    }
  },

  async getCostSummary(params?: {
    qa_type?: QATraceType;
    status?: QATraceStatus;
    kb_id?: string;
    window_hours?: number;
  }): Promise<QACostSummary> {
    try {
      return await cachedGetData<QACostSummary>('/api/v1/admin/qa-traces/cost-summary', { params });
    } catch (error) {
      handleApiError(error);
    }
  },

  async runRetrievalDiagnostics(payload: {
    question: string;
    kb_id: string;
    top_k?: number;
    modes?: string[];
  }): Promise<RetrievalDiagnosticsResult> {
    try {
      const response = await apiClient.post<ApiResponse<RetrievalDiagnosticsResult>>(
        '/api/v1/admin/qa/retrieval-diagnostics',
        payload
      );
      return extractApiData(response);
    } catch (error) {
      handleApiError(error);
    }
  },
};

// 默认导出
export default {
  auth: authApi,
  config: configApi,
  monitor: monitorApi,
  log: logApi,
  profile: profileApi,
  rbac: rbacApi,
  users: usersApi,
  jobs: jobsApi,
  qaTraces: qaTracesApi,
};
