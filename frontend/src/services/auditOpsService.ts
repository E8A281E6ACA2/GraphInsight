import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import {
  buildAuditEventQueryString,
  type AuditEventFilters,
  type AuditEventListResponse,
  type AuditSpillReplayResult,
  type AuditSpillStatus,
  type OpsControlStatusResponse,
} from './auditOpsUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
  timestamp?: string;
  trace_id?: string;
}

const requestEpochs = new WeakMap<object, number>();

// Unscoped global admin Axios client: sends Bearer token ONLY and never auto-injects tenant/project/KB scope headers.
export const auditOpsApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 15000,
  headers: {
    'Content-Type': 'application/json',
  },
});

auditOpsApiClient.interceptors.request.use((config) => {
  requestEpochs.set(config, getAdminSessionEpoch());
  const token = getAdminToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

auditOpsApiClient.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    const status = error.response?.status;
    const reqEpoch = error.config ? requestEpochs.get(error.config) : undefined;
    if (status === 401 && reqEpoch !== undefined && reqEpoch === getAdminSessionEpoch()) {
      clearAdminSession();
    }
    return Promise.reject(error);
  }
);

export const auditOpsService = {
  async listAuditEvents(filters: AuditEventFilters = {}): Promise<AuditEventListResponse> {
    const qs = buildAuditEventQueryString(filters);
    const url = qs ? `/api/v1/admin/audit/events?${qs}` : '/api/v1/admin/audit/events';
    const resp = await auditOpsApiClient.get<ApiEnvelope<AuditEventListResponse>>(url);
    return (
      resp.data?.data ?? {
        items: [],
        total: 0,
        page: filters.page ?? 1,
        page_size: filters.page_size ?? 20,
      }
    );
  },

  async getAuditSpillStatus(): Promise<AuditSpillStatus> {
    const resp = await auditOpsApiClient.get<ApiEnvelope<AuditSpillStatus>>(
      '/api/v1/admin/audit/events/status'
    );
    return resp.data.data;
  },

  async replayAuditSpill(): Promise<AuditSpillReplayResult> {
    const resp = await auditOpsApiClient.post<ApiEnvelope<AuditSpillReplayResult>>(
      '/api/v1/admin/audit/events/replay',
      {}
    );
    return resp.data.data;
  },

  async getOpsStatus(): Promise<OpsControlStatusResponse> {
    const resp = await auditOpsApiClient.get<ApiEnvelope<OpsControlStatusResponse>>(
      '/api/v1/admin/ops/status'
    );
    return resp.data.data;
  },

  async setOpsWriteFreeze(payload: {
    write_freeze: boolean;
    reason: string;
  }): Promise<OpsControlStatusResponse> {
    const resp = await auditOpsApiClient.post<ApiEnvelope<OpsControlStatusResponse>>(
      '/api/v1/admin/ops/write-freeze',
      payload
    );
    return resp.data.data;
  },
};
