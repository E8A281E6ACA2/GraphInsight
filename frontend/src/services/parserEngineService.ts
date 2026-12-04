import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  ParserCompareResponse,
  ParserDeployGuideResponse,
  ParserEngineItem,
} from './parserEngineUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Strictly unscoped global admin client (Bearer only; never injects scope headers).
export const parserAdminApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 60000,
  headers: {
    'Content-Type': 'application/json',
  },
});

parserAdminApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

parserAdminApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    const status = error.response?.status;
    if (status === 401 && error.config) {
      const epoch = requestEpochs.get(error.config);
      const token = requestTokens.get(error.config);
      if (epoch === getAdminSessionEpoch() && token === getAdminToken()) {
        clearAdminSession();
      }
    }
    return Promise.reject(error);
  }
);

export async function listParserEngines(): Promise<ParserEngineItem[]> {
  const res = await parserAdminApiClient.get<ApiEnvelope<{ items: ParserEngineItem[] }>>('/api/v1/admin/parsers');
  return res.data.data?.items ?? [];
}

export async function createParserEngine(payload: {
  name: string;
  provider: string;
  deployment_mode: string;
  base_url: string;
  endpoint_path: string;
  api_key?: string;
  supported_extensions: string[];
  fallback_policy: string;
  timeout_seconds: number;
}): Promise<ParserEngineItem> {
  const res = await parserAdminApiClient.post<ApiEnvelope<{ engine: ParserEngineItem }>>('/api/v1/admin/parsers', payload);
  return res.data.data.engine;
}

export async function updateParserEngine(
  engineUid: string,
  payload: {
    name?: string;
    provider?: string;
    deployment_mode?: string;
    base_url?: string;
    endpoint_path?: string;
    api_key?: string;
    clear_api_key?: boolean;
    supported_extensions?: string[];
    fallback_policy?: string;
    timeout_seconds?: number;
    is_enabled?: boolean;
  }
): Promise<ParserEngineItem> {
  const res = await parserAdminApiClient.put<ApiEnvelope<{ engine: ParserEngineItem }>>(
    `/api/v1/admin/parsers/${encodeURIComponent(engineUid)}`,
    payload
  );
  return res.data.data.engine;
}

export async function deleteParserEngine(engineUid: string): Promise<void> {
  await parserAdminApiClient.delete(`/api/v1/admin/parsers/${encodeURIComponent(engineUid)}`);
}

export async function setDefaultParserEngine(engineUid: string): Promise<ParserEngineItem> {
  const res = await parserAdminApiClient.post<ApiEnvelope<{ engine: ParserEngineItem }>>(
    `/api/v1/admin/parsers/${encodeURIComponent(engineUid)}/set-default`,
    {}
  );
  return res.data.data.engine;
}

export async function probeParserEngine(engineUid: string): Promise<ParserEngineItem> {
  const res = await parserAdminApiClient.post<ApiEnvelope<{ engine: ParserEngineItem }>>(
    `/api/v1/admin/parsers/${encodeURIComponent(engineUid)}/probe`,
    {}
  );
  return res.data.data.engine;
}

export interface ProbeAllParsersResponse {
  items: ParserEngineItem[];
  summary: {
    total: number;
    available: number;
    unavailable: number;
    checked_at: string;
  };
}

export async function probeAllParserEngines(): Promise<ProbeAllParsersResponse> {
  const res = await parserAdminApiClient.post<ApiEnvelope<ProbeAllParsersResponse>>(
    '/api/v1/admin/parsers/probe-all',
    {}
  );
  return res.data.data;
}

export async function compareParserEngines(payload: {
  filename: string;
  sample_text: string;
  engine_uid: string;
}): Promise<ParserCompareResponse> {
  const res = await parserAdminApiClient.post<ApiEnvelope<ParserCompareResponse>>(
    '/api/v1/admin/parsers/compare',
    payload
  );
  return res.data.data;
}

export async function fetchParserDeployGuide(): Promise<ParserDeployGuideResponse> {
  const res = await parserAdminApiClient.get<ApiEnvelope<ParserDeployGuideResponse>>('/api/v1/admin/parsers/deploy-guide');
  return res.data.data;
}
