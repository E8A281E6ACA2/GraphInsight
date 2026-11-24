import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  AgentProfileCreatePayload,
  AgentProfileItem,
  AgentProfileUpdatePayload,
} from './agentUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Unscoped Bearer-only client (strictly unscoped).
export const agentApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

agentApiClient.interceptors.request.use(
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

agentApiClient.interceptors.response.use(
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

export const agentService = {
  async listAgents(enabledOnly = false): Promise<AgentProfileItem[]> {
    const resp = await agentApiClient.get<ApiEnvelope<{ items: AgentProfileItem[]; total: number }>>(
      '/api/v1/agents',
      { params: enabledOnly ? { enabled_only: 'true' } : undefined }
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async getAgent(agentUid: string): Promise<AgentProfileItem> {
    const resp = await agentApiClient.get<ApiEnvelope<AgentProfileItem>>(
      `/api/v1/agents/${encodeURIComponent(agentUid)}`
    );
    return resp.data.data;
  },

  async createAgent(payload: AgentProfileCreatePayload): Promise<AgentProfileItem> {
    const resp = await agentApiClient.post<ApiEnvelope<AgentProfileItem>>('/api/v1/agents', payload);
    return resp.data.data;
  },

  async updateAgent(agentUid: string, payload: AgentProfileUpdatePayload): Promise<AgentProfileItem> {
    const resp = await agentApiClient.patch<ApiEnvelope<AgentProfileItem>>(
      `/api/v1/agents/${encodeURIComponent(agentUid)}`,
      payload
    );
    return resp.data.data;
  },

  async deleteAgent(agentUid: string): Promise<void> {
    await agentApiClient.delete(`/api/v1/agents/${encodeURIComponent(agentUid)}`);
  },
};
