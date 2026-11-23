import { API_BASE_URL } from '../utils/apiBase';
import { getAdminSessionEpoch, getAdminToken } from '../utils/adminAuth';
import {
  createGenerationSessionCoordinator,
  type ActiveGenerationRequestHandle,
  type ScopedGenerationSnapshot,
} from './generationSession';
import {
  extractCitationEntities,
  normalizeChatMessage,
  type ChatMessageItem,
  type ChatSessionItem,
} from './chatSessionUtils';
import { modelService } from './modelService';
import type { ModelConfigItem } from './modelUtils';

interface Envelope<T> {
  code?: number;
  message?: string;
  data?: T;
}

function authHeaders(extra?: Record<string, string>): Record<string, string> {
  const token = getAdminToken();
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
    ...extra,
  };
  if (token) {
    headers.Authorization = `Bearer ${token}`;
  }
  return headers;
}

async function requestJSON<T>(
  path: string,
  init: RequestInit = {},
  kbId?: string | null
): Promise<T> {
  const extra: Record<string, string> = {};
  if (kbId && kbId.trim()) {
    extra['X-KB-ID'] = kbId.trim();
  }
  const resp = await fetch(`${API_BASE_URL}${path}`, {
    ...init,
    headers: {
      ...authHeaders(extra),
      ...(init.headers as Record<string, string> | undefined),
    },
  });
  const payload = (await resp.json().catch(() => ({}))) as Envelope<T> & {
    data?: { error_code?: string } & T;
  };
  if (!resp.ok) {
    const code =
      (payload?.data && typeof payload.data === 'object' && 'error_code' in payload.data
        ? (payload.data as { error_code?: string }).error_code
        : undefined) || `HTTP_${resp.status}`;
    const msg = payload?.message || `Request failed (${resp.status})`;
    const err = new Error(`${msg} [${code}]`) as Error & { status?: number; errorCode?: string };
    err.status = resp.status;
    err.errorCode = code;
    throw err;
  }
  return (payload.data ?? payload) as T;
}

export interface CreateChatSessionInput {
  title?: string;
  kb_id?: string | null;
  kb_ids?: string[];
  model_uid?: string | null;
}

export interface UpdateChatSessionInput {
  title?: string;
  kb_id?: string | null;
  clear_kb_id?: boolean;
  kb_ids?: string[];
  model_uid?: string | null;
  clear_model_uid?: boolean;
  pinned?: boolean;
  archived?: boolean;
}

export interface AppendChatMessageInput {
  role: 'user' | 'assistant' | 'system';
  content: string;
  generation_id?: string | null;
  citations?: Record<string, unknown>[];
  graph_entities?: string[];
  mention_doc_ids?: string[];
}

export interface StreamGenerationParams {
  sessionUid: string;
  kbId: string;
  question: string;
  conversationHistory: Array<{ role: 'user' | 'assistant'; content: string }>;
  modelUid?: string | null;
  mentionDocIds?: string[];
  regenerate?: boolean;
  parentGenerationId?: string;
  onSnapshot?: (snapshot: ScopedGenerationSnapshot) => void;
}

export interface StreamGenerationResult {
  generationId: string;
  finalSnapshot: ScopedGenerationSnapshot;
  persistedMessage?: ChatMessageItem;
  updatedSession?: ChatSessionItem;
}

export async function listChatSessions(includeArchived = false): Promise<ChatSessionItem[]> {
  const qs = includeArchived ? '?include_archived=1' : '';
  const data = await requestJSON<{ items?: ChatSessionItem[] }>(`/api/v1/chat/sessions${qs}`);
  return Array.isArray(data.items) ? data.items : [];
}

export async function createChatSession(input: CreateChatSessionInput): Promise<ChatSessionItem> {
  return requestJSON<ChatSessionItem>(
    '/api/v1/chat/sessions',
    {
      method: 'POST',
      body: JSON.stringify(input),
    },
    input.kb_id || input.kb_ids?.[0] || null
  );
}

export async function getChatSessionDetail(
  sessionUid: string,
  opts: { limit?: number; afterSeq?: number } = {}
): Promise<{ session: ChatSessionItem; messages: ChatMessageItem[] }> {
  const params = new URLSearchParams();
  if (opts.limit) params.set('limit', String(opts.limit));
  if (typeof opts.afterSeq === 'number' && opts.afterSeq > 0) {
    params.set('after_seq', String(opts.afterSeq));
  }
  const qs = params.toString() ? `?${params.toString()}` : '';
  const data = await requestJSON<{ session: ChatSessionItem; messages?: Record<string, unknown>[] }>(
    `/api/v1/chat/sessions/${encodeURIComponent(sessionUid)}${qs}`
  );
  return {
    session: data.session,
    messages: Array.isArray(data.messages) ? data.messages.map(normalizeChatMessage) : [],
  };
}

export async function updateChatSession(
  sessionUid: string,
  input: UpdateChatSessionInput
): Promise<ChatSessionItem> {
  return requestJSON<ChatSessionItem>(
    `/api/v1/chat/sessions/${encodeURIComponent(sessionUid)}`,
    {
      method: 'PATCH',
      body: JSON.stringify(input),
    },
    input.kb_id || input.kb_ids?.[0] || null
  );
}

export async function deleteChatSession(sessionUid: string): Promise<void> {
  await requestJSON(`/api/v1/chat/sessions/${encodeURIComponent(sessionUid)}`, {
    method: 'DELETE',
  });
}

export async function appendChatMessage(
  sessionUid: string,
  input: AppendChatMessageInput
): Promise<{ message: ChatMessageItem; session: ChatSessionItem }> {
  const data = await requestJSON<{
    message: Record<string, unknown>;
    session: ChatSessionItem;
  }>(`/api/v1/chat/sessions/${encodeURIComponent(sessionUid)}/messages`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
  return {
    message: normalizeChatMessage(data.message),
    session: data.session,
  };
}

export async function cancelGeneration(generationId: string, kbId?: string | null): Promise<void> {
  await requestJSON(
    `/api/v1/docqa/generations/${encodeURIComponent(generationId)}:cancel`,
    { method: 'POST', body: JSON.stringify({}) },
    kbId
  );
}

export async function listEnabledChatModels(): Promise<ModelConfigItem[]> {
  try {
    const items = await modelService.listModels('llm');
    return (items || []).filter((item) => item.is_enabled);
  } catch {
    return [];
  }
}

export class ChatGenerationStreamer {
  private coordinator = createGenerationSessionCoordinator({
    initialPrincipalEpoch: getAdminSessionEpoch(),
    getExternalPrincipalEpoch: getAdminSessionEpoch,
  });

  private activeHandle: ActiveGenerationRequestHandle | null = null;
  private activeGenerationId: string | null = null;
  private activeKbId: string | null = null;

  public async runTurn(params: StreamGenerationParams): Promise<StreamGenerationResult> {
    this.coordinator.switchKb(params.kbId);
    const handle = this.coordinator.beginRequest({ kbId: params.kbId, cacheKey: params.sessionUid });
    if (!handle) {
      throw new Error('Generation session coordinator could not start request');
    }
    this.activeHandle = handle;
    this.activeKbId = params.kbId;

    let latestSnapshot = this.coordinator.getState();
    const notify = () => {
      latestSnapshot = this.coordinator.getState();
      params.onSnapshot?.(latestSnapshot);
    };
    notify();

    try {
      const created = await requestJSON<{
        generation_id: string;
        stream_id: string;
        state: 'accepted' | 'running' | 'completed' | 'failed' | 'cancelled';
      }>(
        '/api/v1/docqa/generations',
        {
          method: 'POST',
          signal: handle.signal,
          body: JSON.stringify({
            question: params.question,
            kb_id: params.kbId,
            top_k: 5,
            reasoning_profile: 'balanced',
            conversation_history: params.conversationHistory.slice(-6),
            regenerate: Boolean(params.regenerate),
            parent_generation_id: params.parentGenerationId || undefined,
            model_uid: params.modelUid || undefined,
          }),
        },
        params.kbId
      );

      this.activeGenerationId = created.generation_id;
      this.coordinator.applyGenerationMetadata(handle, {
        generationId: created.generation_id,
        streamId: created.stream_id,
        state: created.state,
      });
      notify();

      await this.consumeSSE(created.generation_id, params.kbId, handle, notify);
      this.coordinator.finishRequest(handle);
      notify();

      const extracted = extractCitationEntities(
        latestSnapshot.answerText,
        latestSnapshot.citations as Record<string, unknown>[]
      );

      let persistedMessage: ChatMessageItem | undefined;
      let updatedSession: ChatSessionItem | undefined;
      if (latestSnapshot.answerText.trim() || latestSnapshot.state === 'completed') {
        const saved = await appendChatMessage(params.sessionUid, {
          role: 'assistant',
          content: latestSnapshot.answerText || '(已停止生成)',
          generation_id: created.generation_id,
          citations: extracted.citations as unknown as Record<string, unknown>[],
          graph_entities: extracted.entityNames,
          mention_doc_ids: params.mentionDocIds || [],
        });
        persistedMessage = saved.message;
        updatedSession = saved.session;
      }

      return {
        generationId: created.generation_id,
        finalSnapshot: latestSnapshot,
        persistedMessage,
        updatedSession,
      };
    } catch (err: unknown) {
      const message = err instanceof Error ? err.message : '生成请求失败';
      const code =
        err && typeof err === 'object' && 'errorCode' in err
          ? String((err as { errorCode?: string }).errorCode || 'REQUEST_FAILED')
          : 'REQUEST_FAILED';
      this.coordinator.applyRequestError(handle, code, message);
      notify();
      throw err;
    } finally {
      if (this.activeHandle === handle) {
        this.activeHandle = null;
      }
    }
  }

  public async stop(): Promise<void> {
    const genId = this.activeGenerationId;
    const kbId = this.activeKbId;
    if (genId) {
      try {
        await cancelGeneration(genId, kbId);
      } catch {
        // Ignore cancel race if generation already reached terminal state.
      }
    }
    this.coordinator.switchKb(kbId);
  }

  public dispose(): void {
    this.coordinator.dispose();
  }

  private async consumeSSE(
    generationId: string,
    kbId: string,
    handle: ActiveGenerationRequestHandle,
    onUpdate: () => void
  ): Promise<void> {
    const cursor = this.coordinator.buildReconnectCursor(handle);
    const lastSeq = cursor ? cursor.lastSeq : 0;
    const resp = await fetch(
      `${API_BASE_URL}/api/v1/docqa/generations/${encodeURIComponent(generationId)}/events?last_seq=${lastSeq}`,
      {
        method: 'GET',
        signal: handle.signal,
        headers: authHeaders({
          Accept: 'text/event-stream',
          'X-KB-ID': kbId,
        }),
      }
    );
    if (!resp.ok || !resp.body) {
      throw new Error(`SSE stream failed (${resp.status})`);
    }

    const reader = resp.body.getReader();
    const decoder = new TextDecoder('utf-8');
    let buffer = '';
    let currentId: number | undefined;
    let currentEvent = 'message';
    let currentData: string[] = [];

    const flushFrame = () => {
      if (currentData.length === 0) {
        currentId = undefined;
        currentEvent = 'message';
        return;
      }
      const rawData = currentData.join('\n');
      let parsed: Record<string, unknown> = {};
      try {
        parsed = JSON.parse(rawData) as Record<string, unknown>;
      } catch {
        parsed = { text: rawData };
      }
      this.coordinator.applyStreamEvent(handle, {
        seq: currentId,
        kind: currentEvent,
        payload: parsed,
      });
      onUpdate();
      currentId = undefined;
      currentEvent = 'message';
      currentData = [];
    };

    while (handle.isCurrent()) {
      const { value, done } = await reader.read();
      if (done) break;
      buffer += decoder.decode(value, { stream: true });
      const lines = buffer.split(/\r?\n/);
      buffer = lines.pop() ?? '';

      for (const line of lines) {
        if (line === '') {
          flushFrame();
          continue;
        }
        if (line.startsWith(':')) continue;
        const colonIdx = line.indexOf(':');
        const field = colonIdx >= 0 ? line.slice(0, colonIdx) : line;
        const val = colonIdx >= 0 ? line.slice(colonIdx + 1).replace(/^ /, '') : '';
        if (field === 'id') {
          const parsedSeq = Number(val);
          if (Number.isFinite(parsedSeq)) currentId = parsedSeq;
        } else if (field === 'event') {
          currentEvent = val || 'message';
        } else if (field === 'data') {
          currentData.push(val);
        }
      }
    }
    flushFrame();
  }
}
