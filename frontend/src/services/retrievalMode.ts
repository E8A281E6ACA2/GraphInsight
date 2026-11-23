import type {
  RetrievalModeItem,
  RetrievalModeOperationError,
  RetrievalModeValue,
} from '../types/admin';
import {
  classifyRetrievalModeFailure,
  isRetrievalModeValue,
  validateRetrievalModeResponse,
} from './adminService';

export {
  classifyRetrievalModeFailure,
  isRetrievalModeValue,
  validateRetrievalModeResponse,
};

export interface RetrievalModeConflict {
  draftValue: RetrievalModeValue;
  persisted: RetrievalModeItem | null;
  confirmedResubmit: boolean;
}

export interface RetrievalModeState {
  loading: boolean;
  saving: boolean;
  authoritative: RetrievalModeItem | null;
  editBaseline: RetrievalModeItem | null;
  draftValue: RetrievalModeValue | null;
  dirty: boolean;
  loadStatus: 'idle' | 'loading' | 'loaded' | 'empty' | 'error';
  error: RetrievalModeOperationError | null;
  conflict: RetrievalModeConflict | null;
  unknownCommit: boolean;
  unknownConfirmedResubmit: boolean;
  priorUnknownCommit: boolean;
  statusMessage: string;
}

export interface RetrievalModeControllerDeps {
  api: {
    getRetrievalMode: () => Promise<RetrievalModeItem>;
    updateRetrievalMode: (params: {
      value: RetrievalModeValue;
      expected_version: number;
      baseline_id: number;
      actor_id?: number;
    }) => Promise<RetrievalModeItem>;
  };
  getSessionEpoch: () => number;
  getToken: () => string | null;
  getActorId?: () => number | undefined;
  onChange?: (state: RetrievalModeState) => void;
}

export function initialRetrievalModeState(): RetrievalModeState {
  return {
    loading: false,
    saving: false,
    authoritative: null,
    editBaseline: null,
    draftValue: null,
    dirty: false,
    loadStatus: 'idle',
    error: null,
    conflict: null,
    unknownCommit: false,
    unknownConfirmedResubmit: false,
    priorUnknownCommit: false,
    statusMessage: '',
  };
}

export function createRetrievalModeController(deps: RetrievalModeControllerDeps) {
  let state: RetrievalModeState = initialRetrievalModeState();
  let sessionEpoch = deps.getSessionEpoch();
  let tokenSnapshot = deps.getToken();
  let mountGen = 0;
  let readSeq = 0;
  let disposed = false;

  const publish = (next: RetrievalModeState) => {
    state = next;
    deps.onChange?.(state);
  };

  const syncSession = (): boolean => {
    const nextEpoch = deps.getSessionEpoch();
    const nextToken = deps.getToken();
    if (nextEpoch === sessionEpoch && nextToken === tokenSnapshot) {
      return false;
    }
    sessionEpoch = nextEpoch;
    tokenSnapshot = nextToken;
    readSeq += 1;
    publish(initialRetrievalModeState());
    return true;
  };

  const isCallCurrent = (
    callMount: number,
    callEpoch: number,
    callToken: string | null,
    callReadSeq: number
  ): boolean => {
    if (disposed || callMount !== mountGen) return false;
    if (callReadSeq !== readSeq) return false;
    if (callEpoch !== sessionEpoch || callToken !== tokenSnapshot) return false;
    if (deps.getSessionEpoch() !== callEpoch || deps.getToken() !== callToken) return false;
    return true;
  };

  const load = async (): Promise<void> => {
    syncSession();
    if (disposed || state.saving) {
      return;
    }
    readSeq += 1;
    const callReadSeq = readSeq;
    const callEpoch = sessionEpoch;
    const callToken = tokenSnapshot;
    const callMount = mountGen;

    // Starting an authoritative GET immediately invalidates any prior edit baseline.
    publish({
      ...state,
      loading: true,
      editBaseline: null,
      loadStatus: state.authoritative ? state.loadStatus : 'loading',
      error: null,
      unknownConfirmedResubmit: false,
    });

    try {
      const item = await deps.api.getRetrievalMode();
      if (!isCallCurrent(callMount, callEpoch, callToken, callReadSeq) || state.saving) {
        return;
      }
      const nextDraft = state.dirty && state.draftValue ? state.draftValue : item.value;
      const nextDirty = state.dirty ? nextDraft !== item.value || Boolean(state.conflict) || state.unknownCommit : false;
      const nextConflict = state.conflict
        ? {
            draftValue: state.conflict.draftValue,
            persisted: item,
            confirmedResubmit: false,
          }
        : null;
      publish({
        ...state,
        loading: false,
        authoritative: item,
        editBaseline: item,
        draftValue: nextDraft,
        dirty: nextDirty,
        loadStatus: 'loaded',
        error: null,
        conflict: nextConflict,
        unknownConfirmedResubmit: false,
      });
    } catch (rawErr) {
      if (!isCallCurrent(callMount, callEpoch, callToken, callReadSeq) || state.saving) {
        return;
      }
      const err = classifyRetrievalModeFailure('get', rawErr);
      publish({
        ...state,
        loading: false,
        authoritative: err.kind === 'not_found' ? null : state.authoritative,
        editBaseline: null,
        draftValue: err.kind === 'not_found' && !state.dirty ? null : state.draftValue,
        loadStatus: err.kind === 'not_found' ? 'empty' : 'error',
        error: err,
        conflict: state.conflict
          ? { ...state.conflict, persisted: null, confirmedResubmit: false }
          : null,
        unknownConfirmedResubmit: false,
      });
    }
  };

  const selectDraft = (value: RetrievalModeValue): void => {
    syncSession();
    if (disposed || state.saving || !isRetrievalModeValue(value)) {
      return;
    }
    if (!state.authoritative && !state.editBaseline) {
      return;
    }
    const dirty = state.authoritative ? value !== state.authoritative.value : true;
    const conflict = state.conflict
      ? { ...state.conflict, draftValue: value, confirmedResubmit: false }
      : null;
    const shouldFetchFreshBaseline =
      !state.editBaseline && !state.loading && !state.error && !state.unknownCommit && !state.conflict;
    publish({
      ...state,
      draftValue: value,
      dirty,
      conflict,
      unknownConfirmedResubmit: false,
      statusMessage: '',
    });
    if (shouldFetchFreshBaseline) {
      void load();
    }
  };

  const confirmConflictResubmit = (): void => {
    syncSession();
    if (disposed || state.saving || !state.conflict) {
      return;
    }
    publish({
      ...state,
      conflict: { ...state.conflict, confirmedResubmit: true },
    });
  };

  const confirmUnknownResubmit = (): void => {
    syncSession();
    if (disposed || state.saving || !state.unknownCommit || !state.editBaseline) {
      return;
    }
    publish({
      ...state,
      unknownConfirmedResubmit: true,
    });
  };

  const save = async (): Promise<boolean> => {
    syncSession();
    if (disposed || state.saving) {
      return false;
    }
    const baseline = state.editBaseline;
    if (!baseline) {
      return false;
    }
    if (state.conflict && !state.conflict.confirmedResubmit) {
      return false;
    }
    if (state.unknownCommit && !state.unknownConfirmedResubmit) {
      return false;
    }
    const targetValue = state.draftValue ?? baseline.value;
    if (!isRetrievalModeValue(targetValue)) {
      return false;
    }

    const callReadSeq = readSeq;
    const callEpoch = sessionEpoch;
    const callToken = tokenSnapshot;
    const callMount = mountGen;

    publish({
      ...state,
      saving: true,
      error: null,
      statusMessage: '',
    });

    try {
      const updated = await deps.api.updateRetrievalMode({
        value: targetValue,
        expected_version: baseline.version,
        baseline_id: baseline.id,
        actor_id: deps.getActorId?.(),
      });
      if (!isCallCurrent(callMount, callEpoch, callToken, callReadSeq)) {
        return false;
      }
      const hadPriorUnknown = state.priorUnknownCommit || state.unknownCommit;
      // Next edit cycle must issue a fresh authoritative GET before writing.
      publish({
        loading: false,
        saving: false,
        authoritative: updated,
        editBaseline: null,
        draftValue: updated.value,
        dirty: false,
        loadStatus: 'loaded',
        error: null,
        conflict: null,
        unknownCommit: false,
        unknownConfirmedResubmit: false,
        priorUnknownCommit: hadPriorUnknown,
        statusMessage: hadPriorUnknown ? '本次新保存已确认（上次保存结果仍未能核实）' : '配置已保存',
      });
      return true;
    } catch (rawErr) {
      if (!isCallCurrent(callMount, callEpoch, callToken, callReadSeq)) {
        return false;
      }
      const err = classifyRetrievalModeFailure('put', rawErr);
      if (err.kind === 'unknown_commit') {
        publish({
          ...state,
          saving: false,
          editBaseline: null,
          draftValue: targetValue,
          dirty: true,
          error: err,
          unknownCommit: true,
          unknownConfirmedResubmit: false,
          priorUnknownCommit: true,
          statusMessage: '保存结果待核实',
        });
        return false;
      }
      if (err.kind === 'conflict' && err.error_code === 'VERSION_CONFLICT') {
        publish({
          ...state,
          saving: false,
          editBaseline: null,
          draftValue: targetValue,
          dirty: true,
          error: err,
          conflict: {
            draftValue: targetValue,
            persisted: state.authoritative,
            confirmedResubmit: false,
          },
          unknownConfirmedResubmit: false,
          statusMessage: '',
        });
        void load();
        return false;
      }
      publish({
        ...state,
        saving: false,
        editBaseline: null,
        draftValue: targetValue,
        dirty: true,
        error: err,
        unknownConfirmedResubmit: false,
        statusMessage: '',
      });
      return false;
    }
  };

  const discardDraft = async (): Promise<void> => {
    syncSession();
    if (disposed || state.saving) {
      return;
    }
    publish({
      ...state,
      editBaseline: null,
      draftValue: null,
      dirty: false,
      conflict: null,
      error: null,
      unknownConfirmedResubmit: false,
      statusMessage: '',
      // unknownCommit & priorUnknownCommit intentionally preserved per V2 §4.2
    });
    await load();
  };

  const dispose = (): void => {
    disposed = true;
    mountGen += 1;
    readSeq += 1;
  };

  return {
    getState: () => state,
    syncSession,
    load,
    selectDraft,
    confirmConflictResubmit,
    confirmUnknownResubmit,
    save,
    discardDraft,
    dispose,
  };
}
