import { API_BASE_URL } from '../utils/apiBase';
import { getAdminToken } from '../utils/adminAuth';
import type { ChunkPreviewResult, ChunkStrategy } from './kbGovernanceUtils';
import type { RetrievalDiagnosticsResult } from '../types/admin';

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
  is_enabled?: boolean;
  has_override?: boolean;
  original_content?: string;
  qa_hints?: string[];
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

export type KBIndexMode = 'hybrid' | 'graph_only' | 'vector_only';

export interface AdminKBRecord {
  id: string;
  tenant_id: string;
  project_id: string;
  name: string;
  slug?: string | null;
  description?: string | null;
  status: string;
  parser_profile?: Record<string, unknown>;
  retrieval_profile?: Record<string, unknown>;
}

export interface CreateAdminKBInput {
  tenant_id: string;
  project_id: string;
  name: string;
  slug?: string;
  description?: string;
  retrieval_profile?: Record<string, unknown>;
}

export interface UpdateAdminKBInput {
  name?: string;
  slug?: string;
  description?: string;
  retrieval_profile?: Record<string, unknown>;
}

export function buildRetrievalProfileForIndexMode(mode: KBIndexMode): Record<string, unknown> {
  return {
    index_mode: mode,
    enable_graph: mode !== 'vector_only',
    enable_vector: mode !== 'graph_only',
  };
}

export function resolveKBIndexMode(retrievalProfile?: Record<string, unknown> | null): KBIndexMode {
  const raw = typeof retrievalProfile?.index_mode === 'string' ? retrievalProfile.index_mode : '';
  if (raw === 'graph_only' || raw === 'vector_only' || raw === 'hybrid') {
    return raw;
  }
  const graphOn = retrievalProfile?.enable_graph !== false;
  const vectorOn = retrievalProfile?.enable_vector !== false;
  if (graphOn && !vectorOn) return 'graph_only';
  if (!graphOn && vectorOn) return 'vector_only';
  return 'hybrid';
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

export interface ChunkOverridePayload {
  override_content?: string;
  is_enabled?: boolean;
  qa_hints?: string[];
}

export interface ChunkOverrideResponse {
  kb_id: string;
  doc_id: string;
  chunk_id: string;
  override_content?: string;
  is_enabled: boolean;
  qa_hints: string[];
  updated_at: string;
}

export async function runKbRecallTest(
  kbId: string,
  question: string,
  topK = 5,
  modes: string[] = ['vector', 'keyword', 'graph']
): Promise<RetrievalDiagnosticsResult> {
  return govFetch<RetrievalDiagnosticsResult>(
    '/api/v1/admin/qa/retrieval-diagnostics',
    {
      method: 'POST',
      body: JSON.stringify({
        kb_id: kbId,
        question: question.trim(),
        top_k: topK,
        modes,
      }),
    },
    kbId
  );
}

export async function updateDocumentChunkOverride(
  kbId: string,
  docId: string,
  chunkId: string,
  payload: ChunkOverridePayload
): Promise<ChunkOverrideResponse> {
  return govFetch<ChunkOverrideResponse>(
    `/api/documents/${encodeURIComponent(docId)}/chunks/${encodeURIComponent(chunkId)}`,
    {
      method: 'PUT',
      body: JSON.stringify(payload),
    },
    kbId
  );
}

export async function resetDocumentChunkOverride(
  kbId: string,
  docId: string,
  chunkId: string
): Promise<{ kb_id: string; doc_id: string; chunk_id: string; reset: boolean; deleted: boolean }> {
  return govFetch<{ kb_id: string; doc_id: string; chunk_id: string; reset: boolean; deleted: boolean }>(
    `/api/documents/${encodeURIComponent(docId)}/chunks/${encodeURIComponent(chunkId)}`,
    { method: 'DELETE' },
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

export async function createAdminKnowledgeBase(
  input: CreateAdminKBInput
): Promise<AdminKBRecord> {
  const tenantId = input.tenant_id.trim() || 'default';
  const projectId = input.project_id.trim() || 'default';
  return govFetch<AdminKBRecord>('/api/v1/admin/knowledge-bases', {
    method: 'POST',
    headers: {
      'X-Tenant-ID': tenantId,
      'X-Project-ID': projectId,
    },
    body: JSON.stringify({
      tenant_id: tenantId,
      project_id: projectId,
      name: input.name.trim(),
      slug: input.slug?.trim() || undefined,
      description: input.description?.trim() || undefined,
      retrieval_profile: input.retrieval_profile,
    }),
  });
}

export async function updateAdminKnowledgeBase(
  kbId: string,
  input: UpdateAdminKBInput
): Promise<AdminKBRecord> {
  return govFetch<AdminKBRecord>(
    `/api/v1/admin/knowledge-bases/${encodeURIComponent(kbId)}`,
    {
      method: 'PATCH',
      body: JSON.stringify({
        ...(input.name !== undefined ? { name: input.name.trim() } : {}),
        ...(input.slug !== undefined ? { slug: input.slug.trim() } : {}),
        ...(input.description !== undefined ? { description: input.description.trim() } : {}),
        ...(input.retrieval_profile !== undefined ? { retrieval_profile: input.retrieval_profile } : {}),
      }),
    },
    kbId
  );
}
