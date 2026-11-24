import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  MCPApprovalDecisionResponse,
  MCPApprovalRequestPayload,
  MCPServer,
  MCPServerCreatePayload,
  MCPServerUpdatePayload,
  MCPSyncStatus,
  MCPTool,
  MCPToolUpdatePayload,
} from './mcpUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

// Dedicated unscoped Bearer-only admin client.
export const mcpApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

mcpApiClient.interceptors.request.use(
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

mcpApiClient.interceptors.response.use(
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

export const mcpService = {
  async listServers(): Promise<MCPServer[]> {
    const resp = await mcpApiClient.get<ApiEnvelope<{ items: MCPServer[]; total: number }>>(
      '/api/v1/admin/mcp/servers'
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async getServer(serverUid: string): Promise<MCPServer> {
    const resp = await mcpApiClient.get<ApiEnvelope<MCPServer>>(
      `/api/v1/admin/mcp/servers/${encodeURIComponent(serverUid)}`
    );
    return resp.data.data;
  },

  async createServer(payload: MCPServerCreatePayload): Promise<MCPServer> {
    const resp = await mcpApiClient.post<ApiEnvelope<MCPServer>>('/api/v1/admin/mcp/servers', payload);
    return resp.data.data;
  },

  async updateServer(serverUid: string, payload: MCPServerUpdatePayload): Promise<MCPServer> {
    const resp = await mcpApiClient.patch<ApiEnvelope<MCPServer>>(
      `/api/v1/admin/mcp/servers/${encodeURIComponent(serverUid)}`,
      payload
    );
    return resp.data.data;
  },

  async deleteServer(serverUid: string): Promise<void> {
    await mcpApiClient.delete(`/api/v1/admin/mcp/servers/${encodeURIComponent(serverUid)}`);
  },

  async discoverTools(serverUid: string): Promise<{
    server: MCPServer;
    tools: MCPTool[];
    sync_status: MCPSyncStatus;
    sync_error?: string;
  }> {
    const resp = await mcpApiClient.post<
      ApiEnvelope<{ server: MCPServer; tools: MCPTool[]; sync_status: MCPSyncStatus; sync_error?: string }>
    >(`/api/v1/admin/mcp/servers/${encodeURIComponent(serverUid)}/discover-tools`);
    return resp.data.data;
  },

  async listServerTools(serverUid: string): Promise<MCPTool[]> {
    const resp = await mcpApiClient.get<ApiEnvelope<{ items: MCPTool[]; total: number }>>(
      `/api/v1/admin/mcp/servers/${encodeURIComponent(serverUid)}/tools`
    );
    return Array.isArray(resp.data?.data?.items) ? resp.data.data.items : [];
  },

  async updateTool(toolUid: string, payload: MCPToolUpdatePayload): Promise<MCPTool> {
    const resp = await mcpApiClient.patch<ApiEnvelope<MCPTool>>(
      `/api/v1/admin/mcp/tools/${encodeURIComponent(toolUid)}`,
      payload
    );
    return resp.data.data;
  },

  async approveToolCall(payload: MCPApprovalRequestPayload): Promise<MCPApprovalDecisionResponse> {
    const resp = await mcpApiClient.post<ApiEnvelope<MCPApprovalDecisionResponse>>(
      '/api/v1/admin/mcp/tool-calls/approve',
      payload
    );
    return resp.data.data;
  },
};
