import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  StorageEngineConfig,
  StorageEngineOverview,
  StorageProbeResult,
  StorageProviderId,
  VectorEngineConfig,
  VectorEngineHealth,
  VectorEngineOverview,
} from './infraEngineUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Strictly unscoped global admin client (Bearer only; never injects scope headers).
export const infraAdminApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

infraAdminApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

infraAdminApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    if (
      error.response?.status === 401 &&
      error.config &&
      requestEpochs.get(error.config) === getAdminSessionEpoch() &&
      requestTokens.get(error.config) === getAdminToken()
    ) {
      clearAdminSession();
    }
    return Promise.reject(error);
  }
);

export async function fetchVectorEngineOverview(probe = true): Promise<VectorEngineOverview> {
  const res = await infraAdminApiClient.get<ApiEnvelope<VectorEngineOverview>>(
    '/api/v1/admin/vector-engine',
    { params: probe ? undefined : { probe: '0' } }
  );
  return res.data.data;
}

export async function updateVectorEngineConfig(payload: {
  enabled?: boolean;
  provider?: string;
  uri?: string;
  db_name?: string;
  collection?: string;
  shadow_collection?: string;
  dual_write?: boolean;
  token?: string;
  clear_token?: boolean;
}): Promise<VectorEngineConfig> {
  const res = await infraAdminApiClient.put<ApiEnvelope<{ config: VectorEngineConfig }>>(
    '/api/v1/admin/vector-engine/config',
    payload
  );
  return res.data.data.config;
}

export async function probeVectorEngine(payload?: {
  uri?: string;
  db_name?: string;
  collection?: string;
  token?: string;
  clear_token?: boolean;
}): Promise<VectorEngineHealth> {
  const res = await infraAdminApiClient.post<ApiEnvelope<VectorEngineHealth>>(
    '/api/v1/admin/vector-engine/probe',
    payload || {}
  );
  return res.data.data;
}

export async function fetchStorageEngineOverview(): Promise<StorageEngineOverview> {
  const res = await infraAdminApiClient.get<ApiEnvelope<StorageEngineOverview>>('/api/v1/admin/storage-engine');
  return res.data.data;
}

export async function updateStorageEngineConfig(payload: {
  active_provider?: StorageProviderId | string;
  endpoint?: string;
  bucket?: string;
  region?: string;
  prefix?: string;
  access_key_id?: string;
  secret_access_key?: string;
  clear_secret?: boolean;
  use_ssl?: boolean;
  path_style?: boolean;
}): Promise<StorageEngineConfig> {
  const res = await infraAdminApiClient.put<ApiEnvelope<{ config: StorageEngineConfig }>>(
    '/api/v1/admin/storage-engine/config',
    payload
  );
  return res.data.data.config;
}

export async function probeStorageEngine(payload?: {
  provider?: StorageProviderId | string;
  endpoint?: string;
  bucket?: string;
  region?: string;
  prefix?: string;
  access_key_id?: string;
  secret_access_key?: string;
  clear_secret?: boolean;
  use_ssl?: boolean;
  path_style?: boolean;
}): Promise<StorageProbeResult> {
  const res = await infraAdminApiClient.post<ApiEnvelope<StorageProbeResult>>(
    '/api/v1/admin/storage-engine/probe',
    payload || {}
  );
  return res.data.data;
}
