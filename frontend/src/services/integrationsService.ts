import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  CreateIMChannelPayload,
  IMChannelSecretResult,
  IMWebhookChannelItem,
  UpdateIMChannelPayload,
} from './integrationsUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Dedicated unscoped Bearer-only admin client. Never injects X-KB-ID.
export const integrationsApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

integrationsApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

integrationsApiClient.interceptors.response.use(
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

export const integrationsService = {
  async listChannels(): Promise<IMWebhookChannelItem[]> {
    const resp = await integrationsApiClient.get<ApiEnvelope<{ items: IMWebhookChannelItem[] }>>(
      '/api/v1/admin/im/channels'
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async createChannel(payload: CreateIMChannelPayload): Promise<IMChannelSecretResult> {
    const resp = await integrationsApiClient.post<ApiEnvelope<IMChannelSecretResult>>(
      '/api/v1/admin/im/channels',
      payload
    );
    return resp.data.data;
  },

  async updateChannel(channelUid: string, payload: UpdateIMChannelPayload): Promise<IMWebhookChannelItem> {
    const resp = await integrationsApiClient.put<ApiEnvelope<{ channel: IMWebhookChannelItem }>>(
      `/api/v1/admin/im/channels/${encodeURIComponent(channelUid)}`,
      payload
    );
    return resp.data.data.channel;
  },

  async rotateSecret(channelUid: string, signingSecret?: string): Promise<IMChannelSecretResult> {
    const resp = await integrationsApiClient.post<ApiEnvelope<IMChannelSecretResult>>(
      `/api/v1/admin/im/channels/${encodeURIComponent(channelUid)}/rotate-secret`,
      signingSecret ? { signing_secret: signingSecret } : {}
    );
    return resp.data.data;
  },

  async deleteChannel(channelUid: string): Promise<void> {
    await integrationsApiClient.delete(`/api/v1/admin/im/channels/${encodeURIComponent(channelUid)}`);
  },
};
