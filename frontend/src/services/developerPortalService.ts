import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  CreateAPIKeyPayload,
  CreateAPIKeyResult,
  EmbedChatResponse,
  EmbedChatTurn,
  EmbedWidgetCreatePayload,
  EmbedWidgetItem,
  EmbedWidgetUpdatePayload,
  PlaygroundRequestPayload,
  PlaygroundResponse,
  PublicEmbedConfig,
  ScopedAPIKeyItem,
} from './developerPortalUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

export const developerApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

developerApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

developerApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    const status = error.response?.status;
    if (status === 401 && error.config) {
      const reqEpoch = requestEpochs.get(error.config);
      const reqToken = requestTokens.get(error.config) ?? null;
      if (reqEpoch === getAdminSessionEpoch() && reqToken && getAdminToken() === reqToken) {
        clearAdminSession();
        if (window.location.pathname !== '/admin/login' && window.location.pathname !== '/login') {
          window.location.replace('/admin/login');
        }
      }
    }
    return Promise.reject(error);
  }
);

const publicEmbedClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

export const developerPortalService = {
  async listApiKeys(): Promise<ScopedAPIKeyItem[]> {
    const resp = await developerApiClient.get<ApiEnvelope<{ items: ScopedAPIKeyItem[] }>>('/api/v1/admin/api-keys');
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async createApiKey(payload: CreateAPIKeyPayload): Promise<CreateAPIKeyResult> {
    const resp = await developerApiClient.post<ApiEnvelope<CreateAPIKeyResult>>('/api/v1/admin/api-keys', payload);
    return resp.data.data;
  },

  async revokeApiKey(keyUid: string): Promise<ScopedAPIKeyItem> {
    const resp = await developerApiClient.post<ApiEnvelope<{ api_key: ScopedAPIKeyItem }>>(
      `/api/v1/admin/api-keys/${encodeURIComponent(keyUid)}/revoke`
    );
    return resp.data.data.api_key;
  },

  async deleteApiKey(keyUid: string): Promise<void> {
    await developerApiClient.delete(`/api/v1/admin/api-keys/${encodeURIComponent(keyUid)}`);
  },

  async executePlayground(payload: PlaygroundRequestPayload): Promise<PlaygroundResponse> {
    const resp = await developerApiClient.post<ApiEnvelope<PlaygroundResponse>>(
      '/api/v1/admin/api-keys/playground',
      payload
    );
    return resp.data.data;
  },

  async listEmbedWidgets(): Promise<EmbedWidgetItem[]> {
    const resp = await developerApiClient.get<ApiEnvelope<{ items: EmbedWidgetItem[] }>>(
      '/api/v1/admin/embed/widgets'
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async createEmbedWidget(payload: EmbedWidgetCreatePayload): Promise<EmbedWidgetItem> {
    const resp = await developerApiClient.post<ApiEnvelope<{ widget: EmbedWidgetItem }>>(
      '/api/v1/admin/embed/widgets',
      payload
    );
    return resp.data.data.widget;
  },

  async updateEmbedWidget(widgetUid: string, payload: EmbedWidgetUpdatePayload): Promise<EmbedWidgetItem> {
    const resp = await developerApiClient.put<ApiEnvelope<{ widget: EmbedWidgetItem }>>(
      `/api/v1/admin/embed/widgets/${encodeURIComponent(widgetUid)}`,
      payload
    );
    return resp.data.data.widget;
  },

  async deleteEmbedWidget(widgetUid: string): Promise<void> {
    await developerApiClient.delete(`/api/v1/admin/embed/widgets/${encodeURIComponent(widgetUid)}`);
  },

  async getPublicWidgetConfig(widgetUid: string): Promise<PublicEmbedConfig> {
    const resp = await publicEmbedClient.get<ApiEnvelope<PublicEmbedConfig>>(
      `/api/v1/embed/widgets/${encodeURIComponent(widgetUid)}/config`
    );
    return resp.data.data;
  },

  async postPublicWidgetChat(
    widgetUid: string,
    payload: { question: string; conversation_history?: EmbedChatTurn[] }
  ): Promise<EmbedChatResponse> {
    const resp = await publicEmbedClient.post<ApiEnvelope<EmbedChatResponse>>(
      `/api/v1/embed/widgets/${encodeURIComponent(widgetUid)}/chat`,
      payload
    );
    return resp.data.data;
  },
};
