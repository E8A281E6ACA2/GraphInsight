import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  SharedSpaceDetailResponse,
  SharedSpaceItem,
  SpaceInviteItem,
  SpaceResourceItem,
  UserMemoryItem,
} from './stage22CollaborationUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

export const stage22ApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

stage22ApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

stage22ApiClient.interceptors.response.use(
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

// --- Shared Spaces ---
export async function listSharedSpaces(): Promise<SharedSpaceItem[]> {
  const res = await stage22ApiClient.get<ApiEnvelope<{ items: SharedSpaceItem[] }>>('/api/v1/spaces');
  return res.data.data?.items ?? [];
}

export async function createSharedSpace(payload: { name: string; description?: string }): Promise<SharedSpaceItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ space: SharedSpaceItem }>>('/api/v1/spaces', payload);
  return res.data.data.space;
}

export async function getSharedSpaceDetail(spaceUid: string): Promise<SharedSpaceDetailResponse> {
  const res = await stage22ApiClient.get<ApiEnvelope<SharedSpaceDetailResponse>>(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}`
  );
  return res.data.data;
}

export async function joinSpaceByInvite(code: string): Promise<SharedSpaceItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ space: SharedSpaceItem }>>('/api/v1/spaces/join', { code });
  return res.data.data.space;
}

export async function listSpaceInvites(spaceUid: string): Promise<SpaceInviteItem[]> {
  const res = await stage22ApiClient.get<ApiEnvelope<{ items: SpaceInviteItem[] }>>(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/invites`
  );
  return res.data.data?.items ?? [];
}

export async function createSpaceInvite(
  spaceUid: string,
  payload: { role: 'contributor' | 'viewer'; max_uses: number; expires_in_hours?: number }
): Promise<{ invite: SpaceInviteItem; invite_code: string }> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ invite: SpaceInviteItem; invite_code: string }>>(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/invites`,
    payload
  );
  return res.data.data;
}

export async function revokeSpaceInvite(spaceUid: string, inviteUid: string): Promise<void> {
  await stage22ApiClient.post(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/invites/${encodeURIComponent(inviteUid)}/revoke`,
    {}
  );
}

export async function revokeSpaceMember(spaceUid: string, userId: number): Promise<void> {
  await stage22ApiClient.post(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/members/${userId}/revoke`,
    {}
  );
}

export async function addSpaceResource(
  spaceUid: string,
  payload: { resource_type: 'kb' | 'agent'; resource_id: string; access_level: 'read' | 'contribute' }
): Promise<SpaceResourceItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ resource: SpaceResourceItem }>>(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/resources`,
    payload
  );
  return res.data.data.resource;
}

export async function removeSpaceResource(spaceUid: string, resourceUid: string): Promise<void> {
  await stage22ApiClient.delete(
    `/api/v1/spaces/${encodeURIComponent(spaceUid)}/resources/${encodeURIComponent(resourceUid)}`
  );
}

// --- User Long-Term Memory Center ---
export async function listUserMemories(params?: { category?: string; status?: string }): Promise<UserMemoryItem[]> {
  const res = await stage22ApiClient.get<ApiEnvelope<{ items: UserMemoryItem[] }>>('/api/v1/memories', { params });
  return res.data.data?.items ?? [];
}

export async function createUserMemory(payload: {
  category: string;
  title: string;
  content: string;
  confidence?: number;
  auto_approve?: boolean;
}): Promise<UserMemoryItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ memory: UserMemoryItem }>>('/api/v1/memories', payload);
  return res.data.data.memory;
}

export async function updateUserMemory(
  memoryUid: string,
  payload: { category?: string; title?: string; content?: string; confidence?: number }
): Promise<UserMemoryItem> {
  const res = await stage22ApiClient.put<ApiEnvelope<{ memory: UserMemoryItem }>>(
    `/api/v1/memories/${encodeURIComponent(memoryUid)}`,
    payload
  );
  return res.data.data.memory;
}

export async function approveUserMemory(memoryUid: string): Promise<UserMemoryItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ memory: UserMemoryItem }>>(
    `/api/v1/memories/${encodeURIComponent(memoryUid)}/approve`,
    {}
  );
  return res.data.data.memory;
}

export async function archiveUserMemory(memoryUid: string): Promise<UserMemoryItem> {
  const res = await stage22ApiClient.post<ApiEnvelope<{ memory: UserMemoryItem }>>(
    `/api/v1/memories/${encodeURIComponent(memoryUid)}/archive`,
    {}
  );
  return res.data.data.memory;
}

export async function deleteUserMemory(memoryUid: string): Promise<void> {
  await stage22ApiClient.delete(`/api/v1/memories/${encodeURIComponent(memoryUid)}`);
}

export async function exportUserMemoriesBundle(): Promise<Blob> {
  const res = await stage22ApiClient.get<Blob>('/api/v1/memories:export', { responseType: 'blob' });
  return res.data;
}
