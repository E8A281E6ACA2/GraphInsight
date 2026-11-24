import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  WebSearchCreatePayload,
  WebSearchProbeResponse,
  WebSearchProviderItem,
  WebSearchUpdatePayload,
} from './webSearchUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Dedicated unscoped admin client: Bearer token ONLY, strictly unscoped.
export const webSearchApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

webSearchApiClient.interceptors.request.use(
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

webSearchApiClient.interceptors.response.use(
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

export const webSearchService = {
  async listProviders(): Promise<WebSearchProviderItem[]> {
    const resp = await webSearchApiClient.get<ApiEnvelope<{ items: WebSearchProviderItem[]; total: number }>>(
      '/api/v1/admin/web-search/providers'
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async getProvider(providerUid: string): Promise<WebSearchProviderItem> {
    const resp = await webSearchApiClient.get<ApiEnvelope<WebSearchProviderItem>>(
      `/api/v1/admin/web-search/providers/${encodeURIComponent(providerUid)}`
    );
    return resp.data.data;
  },

  async createProvider(payload: WebSearchCreatePayload): Promise<WebSearchProviderItem> {
    const resp = await webSearchApiClient.post<ApiEnvelope<WebSearchProviderItem>>(
      '/api/v1/admin/web-search/providers',
      payload
    );
    return resp.data.data;
  },

  async updateProvider(providerUid: string, payload: WebSearchUpdatePayload): Promise<WebSearchProviderItem> {
    const resp = await webSearchApiClient.patch<ApiEnvelope<WebSearchProviderItem>>(
      `/api/v1/admin/web-search/providers/${encodeURIComponent(providerUid)}`,
      payload
    );
    return resp.data.data;
  },

  async deleteProvider(providerUid: string): Promise<void> {
    await webSearchApiClient.delete(
      `/api/v1/admin/web-search/providers/${encodeURIComponent(providerUid)}`
    );
  },

  async testProvider(providerUid: string): Promise<WebSearchProbeResponse> {
    const resp = await webSearchApiClient.post<ApiEnvelope<WebSearchProbeResponse>>(
      `/api/v1/admin/web-search/providers/${encodeURIComponent(providerUid)}/test`
    );
    return resp.data.data;
  },
};
