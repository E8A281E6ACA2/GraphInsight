import { API_BASE_URL } from '../utils/apiBase';
import { getAdminToken } from '../utils/adminAuth';
import type { ChunkPreviewResult, ChunkStrategy } from './kbGovernanceUtils';

interface Envelope<T> {
  code?: number;
  message?: string;
  data?: T;
}

export interface DocumentChunkItem {
  chunk_id: string;
  content: string;
  content_revision: number;
  graph_status: string;
  vector_status: string;
  parser_version?: string;
  edited_at: string;
}

export interface DocumentPublicationMeta {
  published: boolean;
  generation?: number;
  manifest_id?: string;
  manifest_state?: string;
  graph_status?: string;
  vector_status?: string;
  vector_namespace?: string | null;
  graph_namespace?: string;
}

export interface DocumentChunksResponse {
  kb_id: string;
  doc_id: string;
  total: number;
  offset: number;
  limit: number;
  publication?: DocumentPublicationMeta | null;
  chunks: DocumentChunkItem[];
}

export interface KBPublicationSummaryItem {
  doc_id: string;
  doc_name?: string;
  current_generation: number;
  current_manifest_id: string;
  manifest_state: string;
  graph_namespace: string;
  vector_namespace?: string | null;
  graph_status: string;
  vector_status: string;
  updated_at: string;
}

export interface KBPublicationsSummary {
  kb_id: string;
  published_count: number;
  pending_gc_count: number;
  deleted_docs_count: number;
  publications: KBPublicationSummaryItem[];
}

export interface AdminKBRecord {
  id: string;
  tenant_id: string;
  project_id: string;
  name: string;
  status: string;
  parser_profile?: Record<string, unknown>;
}

async function govFetch<T>(
  path: string,
  init: RequestInit = {},
  kbId?: string | null
): Promise<T> {
  const token = getAdminToken();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...(init.headers as Record<string, string> | undefined),
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  if (kbId && kbId.trim()) {
    headers['X-KB-ID'] = kbId.trim();
  }
  const resp = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers,
  });
  const payload = (await resp.json().catch(() => ({}))) as Envelope<T>;
  if (!resp.ok) {
    const errCode =
      payload?.data && typeof payload.data === 'object' && 'error_code' in payload.data
        ? String((payload.data as { error_code?: string }).error_code)
        : `HTTP_${resp.status}`;
    throw new Error(`${payload?.message || 'Request failed'} [${errCode}]`);
  }
  return (payload.data ?? payload) as T;
}

export async function getDocumentChunks(
  docId: string,
  kbId: string,
  offset = 0,
  limit = 50
): Promise<DocumentChunksResponse> {
  const qs = new URLSearchParams({
    offset: String(Math.max(0, offset)),
    limit: String(Math.min(200, Math.max(1, limit))),
  });
  return govFetch<DocumentChunksResponse>(
    `/api/documents/${encodeURIComponent(docId)}/chunks?${qs.toString()}`,
    { method: 'GET' },
    kbId
  );
}

export async function previewChunksLive(params: {
  text: string;
  strategy: ChunkStrategy;
  chunk_size: number;
  chunk_overlap: number;
  regex_pattern?: string;
}): Promise<ChunkPreviewResult> {
  return govFetch<ChunkPreviewResult>('/api/v1/admin/knowledge-bases/preview-chunks', {
    method: 'POST',
    body: JSON.stringify(params),
  });
}

export async function getKBPublications(kbId: string): Promise<KBPublicationsSummary> {
  return govFetch<KBPublicationsSummary>(
    `/api/v1/admin/knowledge-bases/${encodeURIComponent(kbId)}/publications`,
    { method: 'GET' },
    kbId
  );
}

export async function getAdminKnowledgeBaseDetail(kbId: string): Promise<AdminKBRecord> {
  return govFetch<AdminKBRecord>(
    `/api/v1/admin/knowledge-bases/${encodeURIComponent(kbId)}`,
    { method: 'GET' },
    kbId
  );
}

export async function updateKBParserProfile(
  kbId: string,
  parserProfile: Record<string, unknown>
): Promise<AdminKBRecord> {
  return govFetch<AdminKBRecord>(
    `/api/v1/admin/knowledge-bases/${encodeURIComponent(kbId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify({ parser_profile: parserProfile }),
    },
    kbId
  );
}
