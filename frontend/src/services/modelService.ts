import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  ModelCategory,
  ModelConfigCreatePayload,
  ModelConfigItem,
  ModelConfigUpdatePayload,
  ModelDraftProbePayload,
  ModelTestResult,
  OllamaDiscoverResponse,
  OllamaSyncModelItem,
  OllamaSyncResponse,
} from './modelUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Dedicated unscoped admin client matching adminService.ts (NEVER injects X-KB-ID / X-Tenant-ID / X-Project-ID).
export const modelAdminApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

modelAdminApiClient.interceptors.request.use(
  (config) => {
    requestEpochs.set(config, getAdminSessionEpoch());
    const token = getAdminToken();
    requestTokens.set(config, token);
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => Promise.reject(error)
);

modelAdminApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    if (
      error.response?.status === 401 &&
      error.config &&
      requestEpochs.get(error.config) === getAdminSessionEpoch() &&
      requestTokens.get(error.config) === getAdminToken()
    ) {
      clearAdminSession();
      if (typeof window !== 'undefined' && window.location) {
        window.location.href = '/admin/login';
      }
    }
    return Promise.reject(error);
  }
);

export const modelService = {
  async listModels(category?: ModelCategory): Promise<ModelConfigItem[]> {
    const resp = await modelAdminApiClient.get<ApiEnvelope<{ items: ModelConfigItem[]; total: number }>>(
      '/api/v1/admin/models',
      {
        params: category ? { category } : undefined,
      }
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async getModel(modelUid: string): Promise<ModelConfigItem> {
    const resp = await modelAdminApiClient.get<ApiEnvelope<ModelConfigItem>>(
      `/api/v1/admin/models/${encodeURIComponent(modelUid)}`
    );
    return resp.data.data;
  },

  async createModel(payload: ModelConfigCreatePayload): Promise<ModelConfigItem> {
    const resp = await modelAdminApiClient.post<ApiEnvelope<ModelConfigItem>>(
      '/api/v1/admin/models',
      payload
    );
    return resp.data.data;
  },

  async updateModel(modelUid: string, payload: ModelConfigUpdatePayload): Promise<ModelConfigItem> {
    const resp = await modelAdminApiClient.patch<ApiEnvelope<ModelConfigItem>>(
      `/api/v1/admin/models/${encodeURIComponent(modelUid)}`,
      payload
    );
    return resp.data.data;
  },

  async deleteModel(modelUid: string): Promise<void> {
    await modelAdminApiClient.delete(`/api/v1/admin/models/${encodeURIComponent(modelUid)}`);
  },

  async testModelConnection(modelUid: string): Promise<ModelTestResult> {
    const resp = await modelAdminApiClient.post<ApiEnvelope<ModelTestResult>>(
      `/api/v1/admin/models/${encodeURIComponent(modelUid)}/test`
    );
    return resp.data.data;
  },

  async testDraftModelConnection(payload: ModelDraftProbePayload): Promise<ModelTestResult> {
    const resp = await modelAdminApiClient.post<ApiEnvelope<ModelTestResult>>(
      '/api/v1/admin/models/test-draft',
      payload
    );
    return resp.data.data;
  },

  async discoverOllamaModels(baseUrl: string): Promise<OllamaDiscoverResponse> {
    const resp = await modelAdminApiClient.post<ApiEnvelope<OllamaDiscoverResponse>>(
      '/api/v1/admin/models/ollama/discover',
      { base_url: baseUrl }
    );
    return resp.data.data;
  },

  async syncOllamaModels(payload: { base_url: string; models: OllamaSyncModelItem[] }): Promise<OllamaSyncResponse> {
    const resp = await modelAdminApiClient.post<ApiEnvelope<OllamaSyncResponse>>(
      '/api/v1/admin/models/ollama/sync',
      payload
    );
    return resp.data.data;
  },
};
