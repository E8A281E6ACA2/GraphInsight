import axios, { AxiosError } from 'axios';
import { API_BASE_URL } from '../utils/apiBase';
import { clearAdminSession, getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import type {
  AIAutomationItem,
  AutomationRunItem,
  GeneratedArtifactItem,
  WikiCitationItem,
  WikiPageItem,
} from './stage21WorkspaceUtils';

interface ApiEnvelope<T> {
  code: number;
  message: string;
  data: T;
}

const requestEpochs = new WeakMap<object, number>();
const requestTokens = new WeakMap<object, string | null>();

export const stage21ApiClient = axios.create({
  baseURL: API_BASE_URL,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

stage21ApiClient.interceptors.request.use((config) => {
  const token = getAdminToken();
  requestEpochs.set(config, getAdminSessionEpoch());
  requestTokens.set(config, token);
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  }
  return config;
});

stage21ApiClient.interceptors.response.use(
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

function kbHeaders(kbId?: string): Record<string, string> | undefined {
  const trimmed = (kbId || '').trim();
  return trimmed ? { 'X-KB-ID': trimmed } : undefined;
}

// --- Wiki KB ---
export async function listWikiPages(kbId: string): Promise<{ items: WikiPageItem[]; read_snapshot_id?: string }> {
  const res = await stage21ApiClient.get<ApiEnvelope<{ items: WikiPageItem[]; read_snapshot_id?: string }>>(
    `/api/v1/kbs/${encodeURIComponent(kbId)}/wiki`,
    { headers: kbHeaders(kbId) }
  );
  return {
    items: res.data.data?.items ?? [],
    read_snapshot_id: res.data.data?.read_snapshot_id,
  };
}

export async function upsertWikiPage(
  kbId: string,
  payload: {
    page_uid?: string;
    slug: string;
    title: string;
    summary?: string;
    content_md: string;
    source_doc_ids?: string[];
    graph_entities?: string[];
    citations?: WikiCitationItem[];
  }
): Promise<WikiPageItem> {
  const url = payload.page_uid
    ? `/api/v1/kbs/${encodeURIComponent(kbId)}/wiki/${encodeURIComponent(payload.page_uid)}`
    : `/api/v1/kbs/${encodeURIComponent(kbId)}/wiki`;
  const res = payload.page_uid
    ? await stage21ApiClient.put<ApiEnvelope<{ page: WikiPageItem }>>(url, {
        slug: payload.slug,
        title: payload.title,
        summary: payload.summary,
        content_md: payload.content_md,
        source_doc_ids: payload.source_doc_ids,
        graph_entities: payload.graph_entities,
        citations: payload.citations,
      }, { headers: kbHeaders(kbId) })
    : await stage21ApiClient.post<ApiEnvelope<{ page: WikiPageItem }>>(url, payload, { headers: kbHeaders(kbId) });
  return res.data.data.page;
}

export async function deleteWikiPage(kbId: string, pageUid: string): Promise<void> {
  await stage21ApiClient.delete(
    `/api/v1/kbs/${encodeURIComponent(kbId)}/wiki/${encodeURIComponent(pageUid)}`,
    { headers: kbHeaders(kbId) }
  );
}

export async function compileWikiSnapshot(kbId: string): Promise<{ items: WikiPageItem[]; read_snapshot_id?: string }> {
  const res = await stage21ApiClient.post<ApiEnvelope<{ items: WikiPageItem[]; read_snapshot_id?: string }>>(
    `/api/v1/kbs/${encodeURIComponent(kbId)}/wiki/compile`,
    {},
    { headers: kbHeaders(kbId) }
  );
  return {
    items: res.data.data?.items ?? [],
    read_snapshot_id: res.data.data?.read_snapshot_id,
  };
}

// --- Artifacts Center ---
export async function listArtifacts(params?: { artifact_type?: string; kb_id?: string }): Promise<GeneratedArtifactItem[]> {
  const res = await stage21ApiClient.get<ApiEnvelope<{ items: GeneratedArtifactItem[] }>>('/api/v1/artifacts', {
    params,
    headers: kbHeaders(params?.kb_id),
  });
  return res.data.data?.items ?? [];
}

export async function createArtifact(payload: {
  kb_id?: string | null;
  title: string;
  artifact_type: string;
  mime_type?: string;
  content_text: string;
}): Promise<GeneratedArtifactItem> {
  const res = await stage21ApiClient.post<ApiEnvelope<{ artifact: GeneratedArtifactItem }>>('/api/v1/artifacts', payload, {
    headers: kbHeaders(payload.kb_id || undefined),
  });
  return res.data.data.artifact;
}

export async function updateArtifact(
  artifactUid: string,
  payload: { title?: string; content_text?: string }
): Promise<GeneratedArtifactItem> {
  const res = await stage21ApiClient.put<ApiEnvelope<{ artifact: GeneratedArtifactItem }>>(
    `/api/v1/artifacts/${encodeURIComponent(artifactUid)}`,
    payload
  );
  return res.data.data.artifact;
}

export async function deleteArtifact(artifactUid: string): Promise<void> {
  await stage21ApiClient.delete(`/api/v1/artifacts/${encodeURIComponent(artifactUid)}`);
}

// --- AI Automations ---
export async function listAutomations(kbId?: string): Promise<AIAutomationItem[]> {
  const res = await stage21ApiClient.get<ApiEnvelope<{ items: AIAutomationItem[] }>>('/api/v1/automations', {
    params: kbId ? { kb_id: kbId } : undefined,
    headers: kbHeaders(kbId),
  });
  return res.data.data?.items ?? [];
}

export async function createAutomation(payload: {
  name: string;
  description?: string;
  kb_id: string;
  prompt_template: string;
  schedule_type: string;
  schedule_expr?: string;
  has_write_actions: boolean;
  requires_hitl_approval: boolean;
}): Promise<AIAutomationItem> {
  const res = await stage21ApiClient.post<ApiEnvelope<{ automation: AIAutomationItem }>>('/api/v1/automations', payload, {
    headers: kbHeaders(payload.kb_id),
  });
  return res.data.data.automation;
}

export async function deleteAutomation(automationUid: string, kbId?: string): Promise<void> {
  await stage21ApiClient.delete(`/api/v1/automations/${encodeURIComponent(automationUid)}`, {
    headers: kbHeaders(kbId),
  });
}

export async function triggerAutomation(automationUid: string, kbId?: string): Promise<{ run: AutomationRunItem; approval_token?: string }> {
  const res = await stage21ApiClient.post<ApiEnvelope<{ run: AutomationRunItem; approval_token?: string }>>(
    `/api/v1/automations/${encodeURIComponent(automationUid)}/trigger`,
    { trigger_source: 'manual' },
    { headers: kbHeaders(kbId) }
  );
  return res.data.data;
}

export async function listAutomationRuns(automationUid: string, kbId?: string): Promise<AutomationRunItem[]> {
  const res = await stage21ApiClient.get<ApiEnvelope<{ items: AutomationRunItem[] }>>(
    `/api/v1/automations/${encodeURIComponent(automationUid)}/runs`,
    { headers: kbHeaders(kbId) }
  );
  return res.data.data?.items ?? [];
}

export async function listPendingApprovalRuns(kbId?: string): Promise<AutomationRunItem[]> {
  const res = await stage21ApiClient.get<ApiEnvelope<{ items: AutomationRunItem[] }>>('/api/v1/automations/runs/pending', {
    params: kbId ? { kb_id: kbId } : undefined,
    headers: kbHeaders(kbId),
  });
  return res.data.data?.items ?? [];
}

export async function resolveAutomationRunApproval(
  runUid: string,
  approve: boolean,
  kbId?: string,
  reason?: string
): Promise<AutomationRunItem> {
  const action = approve ? 'approve' : 'reject';
  const res = await stage21ApiClient.post<ApiEnvelope<{ run: AutomationRunItem }>>(
    `/api/v1/automations/runs/${encodeURIComponent(runUid)}/${action}`,
    reason ? { reason } : {},
    { headers: kbHeaders(kbId) }
  );
  return res.data.data.run;
}
