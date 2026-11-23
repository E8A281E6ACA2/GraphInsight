import { useGraphStore } from '../store/graphStore';
import { getAdminSessionEpoch } from '../utils/adminAuth';

export type GenerationScopeTuple = Readonly<{
  principalEpoch: number;
  principalId: string | null;
  kbId: string | null;
  requestEpoch: number;
}>;

export const TERMINAL_GENERATION_ERROR_CODES = [
  'STREAM_EXPIRED',
  'AUTHORIZATION_REVOKED',
  'GENERATION_LOST',
  'NO_PROGRESS_TIMEOUT',
  'DEADLINE_EXCEEDED',
] as const;

export type GenerationTerminalErrorCode = (typeof TERMINAL_GENERATION_ERROR_CODES)[number];

export type GenerationLifecycleState =
  | 'idle'
  | 'accepted'
  | 'running'
  | 'completed'
  | 'failed'
  | 'cancelled'
  | GenerationTerminalErrorCode;

export interface GenerationStreamEventInput {
  seq?: number;
  kind: string;
  payload?: Record<string, unknown>;
}

export interface ScopedGenerationSnapshot {
  tuple: GenerationScopeTuple;
  generationId: string | null;
  streamId: string | null;
  state: GenerationLifecycleState;
  answerText: string;
  citations: readonly Record<string, unknown>[];
  lastSeq: number;
  loading: boolean;
  errorCode: string | null;
  errorMessage: string | null;
  historyCacheKeys: readonly string[];
}

export interface GenerationSessionCoordinatorDeps {
  initialPrincipalEpoch?: number;
  initialPrincipalId?: string | null;
  initialKbId?: string | null;
  getExternalPrincipalEpoch?: () => number;
  syncActiveKb?: (kbId: string | null) => void;
  clearSelectedCitation?: () => void;
  onAbortActive?: (reason: string) => void;
  onClearScopedUI?: (nextTuple: GenerationScopeTuple) => void;
  onStateChange?: (snapshot: ScopedGenerationSnapshot) => void;
}

export interface ActiveGenerationRequestHandle {
  tuple: GenerationScopeTuple;
  signal: AbortSignal;
  isCurrent: () => boolean;
}

export function isTerminalGenerationErrorCode(code: string | null | undefined): code is GenerationTerminalErrorCode {
  if (!code) {
    return false;
  }
  return (TERMINAL_GENERATION_ERROR_CODES as readonly string[]).includes(code);
}

function freezeTuple(
  principalEpoch: number,
  principalId: string | null,
  kbId: string | null,
  requestEpoch: number
): GenerationScopeTuple {
  return Object.freeze({
    principalEpoch,
    principalId,
    kbId,
    requestEpoch,
  });
}

function sameTuple(a: GenerationScopeTuple, b: GenerationScopeTuple): boolean {
  return (
    a.principalEpoch === b.principalEpoch &&
    a.principalId === b.principalId &&
    a.kbId === b.kbId &&
    a.requestEpoch === b.requestEpoch
  );
}

export function createGraphStoreGenerationDeps(): GenerationSessionCoordinatorDeps {
  return {
    initialPrincipalEpoch: getAdminSessionEpoch(),
    initialKbId: useGraphStore.getState().activeKbId,
    getExternalPrincipalEpoch: getAdminSessionEpoch,
    syncActiveKb: (kbId: string | null) => {
      if (useGraphStore.getState().activeKbId !== kbId) {
        useGraphStore.getState().setActiveKbId(kbId);
      }
    },
    clearSelectedCitation: () => {
      useGraphStore.getState().setSelectedCitation(null);
    },
  };
}

export function createGenerationSessionCoordinator(deps: GenerationSessionCoordinatorDeps = {}) {
  let principalEpoch = deps.initialPrincipalEpoch ?? 0;
  let principalId: string | null = deps.initialPrincipalId ?? null;
  let kbId: string | null = deps.initialKbId ?? null;
  let requestEpoch = 0;

  let currentSnapshot: ScopedGenerationSnapshot = {
    tuple: freezeTuple(principalEpoch, principalId, kbId, requestEpoch),
    generationId: null,
    streamId: null,
    state: 'idle',
    answerText: '',
    citations: [],
    lastSeq: 0,
    loading: false,
    errorCode: null,
    errorMessage: null,
    historyCacheKeys: [],
  };

  const activeControllers = new Set<AbortController>();
  let disposed = false;

  const abortAllActive = (reason: string) => {
    const snapshot = Array.from(activeControllers);
    activeControllers.clear();
    for (const ctrl of snapshot) {
      if (!ctrl.signal.aborted) {
        ctrl.abort(reason);
      }
    }
    deps.onAbortActive?.(reason);
  };

  const emit = () => {
    deps.onStateChange?.(currentSnapshot);
  };

  const resetScopedState = (nextTuple: GenerationScopeTuple) => {
    currentSnapshot = {
      tuple: nextTuple,
      generationId: null,
      streamId: null,
      state: 'idle',
      answerText: '',
      citations: [],
      lastSeq: 0,
      loading: false,
      errorCode: null,
      errorMessage: null,
      historyCacheKeys: [],
    };
    deps.clearSelectedCitation?.();
    deps.onClearScopedUI?.(nextTuple);
    emit();
  };

  const checkCurrent = (handle: ActiveGenerationRequestHandle): boolean => {
    if (disposed || handle.signal.aborted) {
      return false;
    }
    if (deps.getExternalPrincipalEpoch && deps.getExternalPrincipalEpoch() !== handle.tuple.principalEpoch) {
      return false;
    }
    return sameTuple(currentSnapshot.tuple, handle.tuple);
  };

  return {
    getTuple(): GenerationScopeTuple {
      return currentSnapshot.tuple;
    },

    getState(): ScopedGenerationSnapshot {
      return currentSnapshot;
    },

    switchPrincipal(nextPrincipalId: string | null, nextExternalEpoch?: number): GenerationScopeTuple {
      const candidateEpoch =
        typeof nextExternalEpoch === 'number' && nextExternalEpoch > principalEpoch
          ? nextExternalEpoch
          : principalEpoch + 1;
      principalEpoch = candidateEpoch;
      principalId = nextPrincipalId;
      requestEpoch += 1;
      const nextTuple = freezeTuple(principalEpoch, principalId, kbId, requestEpoch);
      abortAllActive('PRINCIPAL_SWITCHED');
      resetScopedState(nextTuple);
      return nextTuple;
    },

    switchKb(nextKbId: string | null): GenerationScopeTuple {
      kbId = nextKbId;
      requestEpoch += 1;
      const nextTuple = freezeTuple(principalEpoch, principalId, kbId, requestEpoch);
      abortAllActive('KB_SWITCHED');
      deps.syncActiveKb?.(nextKbId);
      resetScopedState(nextTuple);
      return nextTuple;
    },

    logout(): GenerationScopeTuple {
      principalEpoch = Math.max(principalEpoch + 1, deps.getExternalPrincipalEpoch?.() ?? principalEpoch + 1);
      principalId = null;
      kbId = null;
      requestEpoch += 1;
      const nextTuple = freezeTuple(principalEpoch, principalId, kbId, requestEpoch);
      abortAllActive('LOGOUT');
      deps.syncActiveKb?.(null);
      resetScopedState(nextTuple);
      return nextTuple;
    },

    beginRequest(expected?: { principalId?: string | null; kbId?: string | null; cacheKey?: string }): ActiveGenerationRequestHandle | null {
      if (disposed) {
        return null;
      }
      if (deps.getExternalPrincipalEpoch) {
        const ext = deps.getExternalPrincipalEpoch();
        if (ext !== principalEpoch) {
          principalEpoch = ext;
          requestEpoch += 1;
        }
      }
      if (expected?.principalId !== undefined && expected.principalId !== principalId) {
        return null;
      }
      if (expected?.kbId !== undefined && expected.kbId !== kbId) {
        return null;
      }
      if (!kbId) {
        return null;
      }

      abortAllActive('SUPERSEDED_BY_NEW_REQUEST');
      requestEpoch += 1;
      const capturedTuple = freezeTuple(principalEpoch, principalId, kbId, requestEpoch);
      const controller = new AbortController();
      activeControllers.add(controller);

      const cacheKeys = expected?.cacheKey
        ? [expected.cacheKey]
        : currentSnapshot.historyCacheKeys;

      currentSnapshot = {
        tuple: capturedTuple,
        generationId: null,
        streamId: null,
        state: 'accepted',
        answerText: '',
        citations: [],
        lastSeq: 0,
        loading: true,
        errorCode: null,
        errorMessage: null,
        historyCacheKeys: cacheKeys,
      };
      emit();

      const handle: ActiveGenerationRequestHandle = {
        tuple: capturedTuple,
        signal: controller.signal,
        isCurrent: () => checkCurrent(handle),
      };
      return handle;
    },

    applyGenerationMetadata(
      handle: ActiveGenerationRequestHandle,
      meta: { generationId: string; streamId: string; state?: GenerationLifecycleState }
    ): boolean {
      if (!checkCurrent(handle)) {
        return false;
      }
      currentSnapshot = {
        ...currentSnapshot,
        generationId: meta.generationId,
        streamId: meta.streamId,
        state: meta.state ?? currentSnapshot.state,
      };
      emit();
      return true;
    },

    applyStreamEvent(handle: ActiveGenerationRequestHandle, ev: GenerationStreamEventInput): boolean {
      if (!checkCurrent(handle)) {
        return false;
      }
      if (typeof ev.seq === 'number') {
        if (ev.seq <= currentSnapshot.lastSeq) {
          return false;
        }
      }
      const nextSeq = typeof ev.seq === 'number' ? ev.seq : currentSnapshot.lastSeq;
      const payload = ev.payload ?? {};

      if (ev.kind === 'started') {
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: 'running',
        };
        emit();
        return true;
      }

      if (ev.kind === 'text_delta') {
        const deltaRaw = payload.delta ?? payload.text ?? '';
        const delta = typeof deltaRaw === 'string' ? deltaRaw : String(deltaRaw);
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: 'running',
          answerText: currentSnapshot.answerText + delta,
        };
        emit();
        return true;
      }

      if (ev.kind === 'citation') {
        const nextCitations = [...currentSnapshot.citations, payload];
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: 'running',
          citations: nextCitations,
        };
        emit();
        return true;
      }

      if (ev.kind === 'completed') {
        const finalAnswerRaw = payload.answer;
        const nextAnswer =
          typeof finalAnswerRaw === 'string' && finalAnswerRaw.length > 0
            ? finalAnswerRaw
            : currentSnapshot.answerText;
        const nextCitations = Array.isArray(payload.citations)
          ? (payload.citations as Record<string, unknown>[])
          : currentSnapshot.citations;
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: 'completed',
          answerText: nextAnswer,
          citations: nextCitations,
          loading: false,
        };
        emit();
        return true;
      }

      if (ev.kind === 'cancelled') {
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: 'cancelled',
          loading: false,
        };
        emit();
        return true;
      }

      if (ev.kind === 'failed' || ev.kind === 'error') {
        const rawCode = typeof payload.error_code === 'string' ? payload.error_code : 'STREAM_FAILED';
        const rawMsg =
          typeof payload.error_message === 'string'
            ? payload.error_message
            : typeof payload.message === 'string'
              ? payload.message
              : rawCode;
        const nextState: GenerationLifecycleState = isTerminalGenerationErrorCode(rawCode) ? rawCode : 'failed';
        currentSnapshot = {
          ...currentSnapshot,
          lastSeq: nextSeq,
          state: nextState,
          loading: false,
          errorCode: rawCode,
          errorMessage: rawMsg,
        };
        emit();
        return true;
      }

      currentSnapshot = {
        ...currentSnapshot,
        lastSeq: nextSeq,
      };
      emit();
      return true;
    },

    applyRequestError(handle: ActiveGenerationRequestHandle, errorCode: string, errorMessage: string): boolean {
      if (!checkCurrent(handle)) {
        return false;
      }
      const nextState: GenerationLifecycleState = isTerminalGenerationErrorCode(errorCode) ? errorCode : 'failed';
      currentSnapshot = {
        ...currentSnapshot,
        state: nextState,
        loading: false,
        errorCode,
        errorMessage,
      };
      emit();
      return true;
    },

    finishRequest(handle: ActiveGenerationRequestHandle): boolean {
      if (!checkCurrent(handle)) {
        return false;
      }
      if (currentSnapshot.loading) {
        currentSnapshot = {
          ...currentSnapshot,
          loading: false,
        };
        emit();
      }
      return true;
    },

    buildReconnectCursor(handle: ActiveGenerationRequestHandle): { generationId: string; lastSeq: number; kbId: string } | null {
      if (!checkCurrent(handle) || !currentSnapshot.generationId || !handle.tuple.kbId) {
        return null;
      }
      return {
        generationId: currentSnapshot.generationId,
        lastSeq: currentSnapshot.lastSeq,
        kbId: handle.tuple.kbId,
      };
    },

    dispose(): void {
      disposed = true;
      requestEpoch += 1;
      abortAllActive('DISPOSED');
    },
  };
}
