import { api } from './api';
import { KbScopeError, requireActiveKbId } from './kbScope';
import { getAdminToken } from '../utils/adminAuth';
import { API_BASE_URL } from '../utils/apiBase';
import {
  isTerminalGenerationErrorCode,
  type ActiveGenerationRequestHandle,
  type GenerationLifecycleState,
  type GenerationStreamEventInput,
} from './generationSession';

export interface DocQaCitation {
  id: string;
  title: string;
  snippet: string;
  location?: string;
  entity_names?: string[];
  retrieval_score?: number;
  confidence?: number;
  confidence_level?: 'high' | 'medium' | 'low' | string;
}

export interface DocQaResponse {
  answer: string;
  citations: DocQaCitation[];
}

export type ReasoningProfile = 'fast' | 'balanced' | 'deep';

export interface DocQaConversationTurn {
  role: 'user' | 'assistant';
  content: string;
}

export interface DocDeepResearchResponse {
  question: string;
  summary: string;
  final_conclusion: string;
  report: string;
  sub_questions: string[];
  citations: DocQaCitation[];
  confidence: {
    score: number;
    level: 'high' | 'medium' | 'low' | string;
    reason?: string;
  };
  evidence_stats: {
    sub_questions: number;
    answered_sub_questions?: number;
    coverage_ratio?: number;
    retrieved_chunks: number;
    unique_citations: number;
    avg_citation_confidence?: number;
  };
}

export async function askDocQa(
  question: string,
  topK = 2,
  reasoningProfile: ReasoningProfile = 'balanced',
  conversationHistory: DocQaConversationTurn[] = []
) {
  // 问答必须显式携带 kb_id（与 X-KB-ID 头一致）；未选择知识库时本地拦截，不发请求。
  const kbId = requireActiveKbId();
  const response = await api.post('/api/docqa', {
    question,
    kb_id: kbId,
    top_k: topK,
    require_citation: true,
    reasoning_profile: reasoningProfile,
    conversation_history: conversationHistory,
  });
  return response.data?.data as DocQaResponse;
}

export async function askDocDeepResearch(
  question: string,
  options?: { topK?: number; maxSubQuestions?: number; reasoningProfile?: ReasoningProfile }
) {
  // 深度研究同样必须显式携带 kb_id；未选择知识库时本地拦截。
  const kbId = requireActiveKbId();
  const response = await api.post('/api/docqa/deep-research', {
    question,
    kb_id: kbId,
    top_k: options?.topK ?? 8,
    max_sub_questions: options?.maxSubQuestions ?? 4,
    reasoning_profile: options?.reasoningProfile ?? 'deep',
  });
  return response.data?.data as DocDeepResearchResponse;
}

export interface CreateDocQaGenerationRequest {
  question: string;
  kbId?: string;
  topK?: number;
  reasoningProfile?: ReasoningProfile;
  conversationHistory?: DocQaConversationTurn[];
  idempotencyKey?: string;
  regenerate?: boolean;
  parentGenerationId?: string;
  signal?: AbortSignal;
}

export interface DocQaGenerationRecord {
  generation_id: string;
  stream_id: string;
  parent_generation_id?: string | null;
  attempt: number;
  is_regenerate: boolean;
  principal_id: number;
  auth_version: number;
  kb_id: string;
  state: GenerationLifecycleState;
  error_code?: string | null;
  error_message?: string | null;
  min_available_seq: number;
}

export interface DocQaGenerationCreateResult {
  generation: DocQaGenerationRecord;
  generation_id: string;
  stream_id: string;
  attempt: number;
  is_regenerate: boolean;
  state: GenerationLifecycleState;
  replayed: boolean;
}

export class TerminalDocQaGenerationError extends Error {
  public code: string;
  public status?: number;

  constructor(message: string, code: string, status?: number) {
    super(message);
    this.name = 'TerminalDocQaGenerationError';
    this.code = code;
    this.status = status;
  }
}

export async function createDocQaGeneration(
  request: CreateDocQaGenerationRequest
): Promise<DocQaGenerationCreateResult> {
  const activeKbId = requireActiveKbId();
  if (request.kbId && request.kbId !== activeKbId) {
    throw new KbScopeError('请求知识库与当前激活知识库不一致', 'KB_CROSS_SCOPE');
  }
  const response = await api.post(
    '/api/v1/docqa/generations',
    {
      question: request.question,
      kb_id: activeKbId,
      top_k: request.topK ?? 5,
      reasoning_profile: request.reasoningProfile ?? 'balanced',
      conversation_history: request.conversationHistory ?? [],
      idempotency_key: request.idempotencyKey,
      regenerate: request.regenerate ?? false,
      parent_generation_id: request.parentGenerationId,
    },
    { signal: request.signal }
  );
  return response.data?.data as DocQaGenerationCreateResult;
}

export async function getDocQaGeneration(
  generationId: string,
  signal?: AbortSignal
): Promise<DocQaGenerationRecord> {
  requireActiveKbId();
  const response = await api.get(`/api/v1/docqa/generations/${encodeURIComponent(generationId)}`, {
    signal,
  });
  return response.data?.data?.generation as DocQaGenerationRecord;
}

export async function cancelDocQaGeneration(
  generationId: string,
  signal?: AbortSignal
): Promise<DocQaGenerationRecord> {
  requireActiveKbId();
  const response = await api.post(
    `/api/v1/docqa/generations/${encodeURIComponent(generationId)}:cancel`,
    {},
    { signal }
  );
  return response.data?.data?.generation as DocQaGenerationRecord;
}

export interface ParsedSseState {
  carry: string;
  events: GenerationStreamEventInput[];
}

export function parseSseChunk(chunk: string, prevCarry = ''): ParsedSseState {
  const combined = prevCarry + chunk;
  const blocks = combined.split(/\r?\n\r?\n/);
  const carry = blocks.pop() ?? '';
  const events: GenerationStreamEventInput[] = [];

  for (const block of blocks) {
    if (!block.trim()) {
      continue;
    }
    let idVal: number | undefined;
    let evName = 'message';
    const dataLines: string[] = [];
    for (const line of block.split(/\r?\n/)) {
      if (line.startsWith('id:')) {
        const parsed = Number.parseInt(line.slice(3).trim(), 10);
        if (Number.isFinite(parsed) && parsed > 0) {
          idVal = parsed;
        }
      } else if (line.startsWith('event:')) {
        evName = line.slice(6).trim();
      } else if (line.startsWith('data:')) {
        dataLines.push(line.slice(5).trimStart());
      }
    }
    const rawData = dataLines.join('\n');
    let payload: Record<string, unknown> = {};
    if (rawData) {
      try {
        const decoded = JSON.parse(rawData);
        if (decoded && typeof decoded === 'object') {
          payload = decoded as Record<string, unknown>;
        }
      } catch {
        payload = { raw: rawData };
      }
    }
    events.push({ seq: idVal, kind: evName, payload });
  }

  return { carry, events };
}

export interface StreamDocQaGenerationOptions {
  generationId: string;
  kbId: string;
  initialLastSeq?: number;
  maxReconnects?: number;
  fetchImpl?: typeof fetch;
  handle: ActiveGenerationRequestHandle;
  onEvent: (ev: GenerationStreamEventInput) => void;
  onTerminalError?: (code: string, message: string) => void;
}

export async function streamDocQaGenerationEvents(
  options: StreamDocQaGenerationOptions
): Promise<void> {
  const fetchFn = options.fetchImpl ?? fetch;
  const maxReconnects = options.maxReconnects ?? 3;
  let cursor = options.initialLastSeq ?? 0;
  let attempts = 0;

  while (options.handle.isCurrent()) {
    const token = getAdminToken();
    const url = `${API_BASE_URL}/api/v1/docqa/generations/${encodeURIComponent(options.generationId)}/events?last_seq=${cursor}`;
    const headers: Record<string, string> = {
      Accept: 'text/event-stream',
      'X-KB-ID': options.kbId,
    };
    if (token) {
      headers.Authorization = `Bearer ${token}`;
    }

    const resp = await fetchFn(url, {
      method: 'GET',
      headers,
      signal: options.handle.signal,
    });

    if (!options.handle.isCurrent()) {
      return;
    }

    if (!resp.ok) {
      let errCode = `HTTP_${resp.status}`;
      let errMsg = `Stream error (${resp.status})`;
      try {
        const body = (await resp.json()) as {
          message?: string;
          data?: { error_code?: string };
        };
        if (body?.data?.error_code) {
          errCode = body.data.error_code;
        }
        if (body?.message) {
          errMsg = body.message;
        }
      } catch {
        // Ignore JSON parse fallback
      }
      if (!options.handle.isCurrent()) {
        return;
      }
      if (isTerminalGenerationErrorCode(errCode) || resp.status === 401 || resp.status === 410 || resp.status === 403 || resp.status === 404) {
        options.onTerminalError?.(errCode, errMsg);
        throw new TerminalDocQaGenerationError(errMsg, errCode, resp.status);
      }
      throw new TerminalDocQaGenerationError(errMsg, errCode, resp.status);
    }

    if (!resp.body) {
      return;
    }

    const reader = resp.body.getReader();
    const decoder = new TextDecoder();
    let carry = '';
    let reachedTerminal = false;

    try {
      while (options.handle.isCurrent()) {
        const { done, value } = await reader.read();
        if (done) {
          break;
        }
        const chunkText = decoder.decode(value, { stream: true });
        const parsed = parseSseChunk(chunkText, carry);
        carry = parsed.carry;
        for (const ev of parsed.events) {
          if (!options.handle.isCurrent()) {
            return;
          }
          if (typeof ev.seq === 'number') {
            if (ev.seq <= cursor) {
              continue;
            }
            cursor = ev.seq;
          }
          options.onEvent(ev);
          if (ev.kind === 'completed' || ev.kind === 'cancelled' || ev.kind === 'failed' || ev.kind === 'error') {
            reachedTerminal = true;
            if (ev.kind === 'failed' || ev.kind === 'error') {
              const code = typeof ev.payload?.error_code === 'string' ? ev.payload.error_code : 'STREAM_FAILED';
              const msg = typeof ev.payload?.message === 'string' ? ev.payload.message : code;
              options.onTerminalError?.(code, msg);
            }
            return;
          }
        }
      }
    } finally {
      reader.releaseLock();
    }

    if (!options.handle.isCurrent() || reachedTerminal) {
      return;
    }
    attempts += 1;
    if (attempts > maxReconnects) {
      options.onTerminalError?.('GENERATION_LOST', 'Stream disconnected before terminal event');
      throw new TerminalDocQaGenerationError('Stream disconnected before terminal event', 'GENERATION_LOST');
    }
  }
}
