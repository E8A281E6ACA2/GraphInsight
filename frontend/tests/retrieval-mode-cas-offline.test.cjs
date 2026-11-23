const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.join(__dirname, '..');
const TRACE_A = '0123456789abcdef0123456789abcdef';
const TRACE_B = 'fedcba9876543210fedcba9876543210';

function createWindowEnv(initialToken = 'token-A') {
  const storage = new Map();
  if (initialToken !== null) {
    storage.set('admin_token', initialToken);
  }
  const listeners = new Map();
  const win = {
    location: { href: '/admin/config' },
    localStorage: {
      getItem: (k) => (storage.has(k) ? storage.get(k) : null),
      setItem: (k, v) => { storage.set(k, String(v)); },
      removeItem: (k) => { storage.delete(k); },
    },
    addEventListener: (type, fn) => {
      if (!listeners.has(type)) listeners.set(type, new Set());
      listeners.get(type).add(fn);
    },
    removeEventListener: (type, fn) => {
      listeners.get(type)?.delete(fn);
    },
    dispatchEvent: (evt) => {
      for (const fn of listeners.get(evt.type) || []) {
        fn(evt);
      }
      return true;
    },
    emitCrossTabStorageChange(nextToken) {
      if (nextToken === null) {
        storage.delete('admin_token');
      } else {
        storage.set('admin_token', nextToken);
      }
      win.dispatchEvent({ type: 'storage', key: 'admin_token' });
    },
  };
  return { win, storage };
}

function compileTs(relPath) {
  const src = fs.readFileSync(path.join(ROOT, relPath), 'utf8');
  return ts.transpileModule(src, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText;
}

function createHarness(initialToken = 'token-A') {
  const { win, storage } = createWindowEnv(initialToken);
  const prevWindow = globalThis.window;
  const prevCustomEvent = globalThis.CustomEvent;
  globalThis.window = win;
  if (typeof globalThis.CustomEvent !== 'function') {
    globalThis.CustomEvent = class CustomEvent {
      constructor(type, init = {}) {
        this.type = type;
        this.detail = init.detail;
      }
    };
  }

  const calls = [];
  const pending = [];
  const reqHandlers = [];
  const respFulfilled = [];
  const respRejected = [];

  const dispatchCall = (method, url, body, config = {}) => {
    let cfg = { method, url, data: body, ...config, headers: { ...(config.headers || {}) } };
    for (const h of reqHandlers) cfg = h(cfg);
    let resolveFn;
    let rejectFn;
    const rawPromise = new Promise((res, rej) => {
      resolveFn = res;
      rejectFn = rej;
    });
    const idx = calls.length;
    calls.push({ method, url, body, cfg });
    pending.push({
      cfg,
      resolveRaw: (response) => resolveFn(response),
      rejectRaw: (err) => rejectFn(err),
    });
    return rawPromise.then(
      (response) => {
        let cur = response;
        for (const h of respFulfilled) cur = h(cur);
        return cur;
      },
      (error) => {
        let cur = error;
        for (const h of respRejected) {
          try {
            cur = h(cur);
            if (cur && typeof cur.then === 'function') {
              return cur;
            }
          } catch (nextErr) {
            cur = nextErr;
          }
        }
        return Promise.reject(cur);
      }
    );
  };

  const axios = {
    create: () => ({
      interceptors: {
        request: { use: (fn) => reqHandlers.push(fn) },
        response: { use: (onOk, onErr) => { respFulfilled.push(onOk); respRejected.push(onErr); } },
      },
      get: (url, config) => dispatchCall('get', url, undefined, config),
      post: (url, data, config) => dispatchCall('post', url, data, config),
      put: (url, data, config) => dispatchCall('put', url, data, config),
    }),
    isAxiosError: (err) => Boolean(err && err.isAxiosError),
  };

  const loadModule = (relPath, deps) => {
    const mod = { exports: {} };
    new Function('require', 'exports', 'module', compileTs(relPath))(
      (id) => {
        if (deps[id]) return deps[id];
        throw new Error(`Unexpected dependency: ${id}`);
      },
      mod.exports,
      mod
    );
    return mod.exports;
  };

  const adminAuth = loadModule('src/utils/adminAuth.ts', {
    react: { useSyncExternalStore: () => 0 },
  });
  const adminService = loadModule('src/services/adminService.ts', {
    axios: { default: axios, __esModule: true },
    '../utils/adminAuth': adminAuth,
    '../utils/apiBase': { API_BASE_URL: '' },
  });
  const retrievalMode = loadModule('src/services/retrievalMode.ts', {
    './adminService': adminService,
  });

  const validDto = (value = 'keyword', version = 7, updatedBy = 7) => {
    const dto = {
      id: 101,
      category: 'retrieval',
      key: 'mode',
      value,
      is_sensitive: false,
      is_encrypted: false,
      updated_at: '2030-01-01T00:00:00Z',
      version,
    };
    if (updatedBy !== undefined) dto.updated_by = updatedBy;
    return dto;
  };

  const resolveSuccess = (index, data, message = '获取成功', trace = TRACE_A, headersOpt) => {
    pending[index].resolveRaw({
      status: 200,
      headers: headersOpt ?? { 'x-trace-id': trace },
      config: pending[index].cfg,
      data: {
        code: 200,
        message,
        data,
        timestamp: '2030-01-01T00:00:00Z',
        trace_id: trace,
      },
    });
  };

  const resolveHttpError = (index, status, errorCode, message = 'error', trace = TRACE_A, extraBody = {}) => {
    pending[index].rejectRaw({
      isAxiosError: true,
      config: pending[index].cfg,
      response: {
        status,
        headers: trace ? { 'x-trace-id': trace } : {},
        data: {
          code: status,
          message,
          data: { error_code: errorCode, secret: 'PRIVATE_LEAK_MUST_STRIP' },
          timestamp: '2030-01-01T00:00:00Z',
          ...(trace ? { trace_id: trace } : {}),
          ...extraBody,
        },
      },
    });
  };

  const resolveNetworkError = (index) => {
    pending[index].rejectRaw({
      isAxiosError: true,
      message: 'timeout of 30000ms exceeded',
      config: pending[index].cfg,
    });
  };

  const cleanup = () => {
    globalThis.window = prevWindow;
    globalThis.CustomEvent = prevCustomEvent;
  };

  return {
    win,
    storage,
    calls,
    pending,
    adminAuth,
    adminService,
    retrievalMode,
    validDto,
    resolveSuccess,
    resolveHttpError,
    resolveNetworkError,
    cleanup,
  };
}

test('H08 decoder validates strict DTO whitelist, timestamp, trace, and PUT correlations', () => {
  const h = createHarness();
  try {
    const { validateRetrievalModeResponse, classifyRetrievalModeFailure } = h.retrievalMode;
    const okDto = h.validDto('hybrid', 8, 7);
    const parsed = validateRetrievalModeResponse(
      200,
      { 'X-Trace-Id': TRACE_A },
      { code: 200, message: '更新成功', data: okDto, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A },
      { baselineId: 101, value: 'hybrid', expectedVersion: 7, actorId: 7 }
    );
    assert.equal(parsed.value, 'hybrid');
    assert.equal(parsed.version, 8);

    // Reject extra description field, bad flags, bad version, bad timestamp, trace mismatch, wrong PUT id/value/version
    const badInputs = [
      [200, { 'x-trace-id': TRACE_A }, { code: 503, message: '获取成功', data: h.validDto(), timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: { ...h.validDto(), description: 'leak' }, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: { ...h.validDto(), is_sensitive: true }, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: { ...h.validDto(), is_encrypted: true }, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: { ...h.validDto(), updated_by: null }, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: { ...h.validDto(), updated_at: '2030-02-30T00:00:00Z' }, timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A }],
      [200, { 'x-trace-id': TRACE_A }, { code: 200, message: '获取成功', data: h.validDto(), timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_B }],
      [200, {}, { code: 200, message: '获取成功', data: h.validDto(), timestamp: '2030-01-01T00:00:00Z' }],
    ];
    for (const [st, hdr, body] of badInputs) {
      assert.throws(() => validateRetrievalModeResponse(st, hdr, body));
    }
    assert.throws(() =>
      validateRetrievalModeResponse(
        200,
        { 'x-trace-id': TRACE_A },
        { code: 200, message: '更新成功', data: h.validDto('hybrid', 9, 7), timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A },
        { baselineId: 101, value: 'hybrid', expectedVersion: 7 }
      )
    );
    assert.throws(() =>
      validateRetrievalModeResponse(
        200,
        { 'x-trace-id': TRACE_A },
        { code: 200, message: '更新成功', data: h.validDto('vector', 8, 7), timestamp: '2030-01-01T00:00:00Z', trace_id: TRACE_A },
        { baselineId: 101, value: 'hybrid', expectedVersion: 7 }
      )
    );

    const putUnknown = classifyRetrievalModeFailure('put', new Error('RETRIEVAL_MODE_RESPONSE_INVALID'));
    assert.equal(putUnknown.kind, 'unknown_commit');
    assert.equal(putUnknown.message, '保存结果待核实');

    const getFail = classifyRetrievalModeFailure('get', new Error('RETRIEVAL_MODE_RESPONSE_INVALID'));
    assert.equal(getFail.kind, 'unavailable');
    assert.doesNotMatch(JSON.stringify(getFail), /PRIVATE_LEAK/);
  } finally {
    h.cleanup();
  }
});

test('configApi blocks generic update for retrieval/mode and bypasses cachedGetData on getRetrievalMode', async () => {
  const h = createHarness();
  try {
    const { configApi } = h.adminService;
    await assert.rejects(() => configApi.update('retrieval', 'mode', 'hybrid'), (err) => err.code === 409 && err.error_code === 'CONFIG_CAS_REQUIRED');
    assert.equal(h.calls.length, 0);

    const g1 = configApi.getRetrievalMode();
    const g2 = configApi.getRetrievalMode();
    assert.equal(h.calls.length, 2);
    assert.equal(h.calls[0].cfg.headers['Cache-Control'], 'no-store');
    h.resolveSuccess(0, h.validDto('keyword', 7), '获取成功');
    h.resolveSuccess(1, h.validDto('hybrid', 8), '获取成功');
    assert.equal((await g1).version, 7);
    assert.equal((await g2).version, 8);
  } finally {
    h.cleanup();
  }
});

test('C01-C10 controller guards in-flight PUT, 409 draft/confirm, UNKNOWN_COMMIT, and explicit discard', async () => {
  const h = createHarness();
  try {
    const { configApi } = h.adminService;
    const ctrl = h.retrievalMode.createRetrievalModeController({
      api: configApi,
      getSessionEpoch: h.adminAuth.getAdminSessionEpoch,
      getToken: h.adminAuth.getAdminToken,
    });

    // Cannot save before authoritative GET
    assert.equal(await ctrl.save(), false);
    assert.equal(h.calls.length, 0);

    // Load 404 empty -> stays write-disabled
    const load404 = ctrl.load();
    h.resolveHttpError(0, 404, 'NOT_FOUND', '配置不存在');
    await load404;
    assert.equal(ctrl.getState().loadStatus, 'empty');
    ctrl.selectDraft('hybrid');
    assert.equal(ctrl.getState().draftValue, null);
    assert.equal(await ctrl.save(), false);

    // Load valid v7
    const load1 = ctrl.load();
    h.resolveSuccess(1, h.validDto('keyword', 7), '获取成功');
    await load1;
    assert.equal(ctrl.getState().authoritative.value, 'keyword');
    assert.equal(ctrl.getState().editBaseline.version, 7);

    // Select draft and hold PUT in-flight
    ctrl.selectDraft('hybrid');
    const save1 = ctrl.save();
    assert.equal(ctrl.getState().saving, true);
    // Attempt concurrent edit, reload, discard, second save while in-flight
    ctrl.selectDraft('vector');
    await ctrl.load();
    await ctrl.discardDraft();
    assert.equal(await ctrl.save(), false);
    assert.equal(h.calls.length, 3);
    assert.deepEqual(h.calls[2].body, { value: 'hybrid', expected_version: 7 });

    // Release 409 VERSION_CONFLICT -> draft preserved, auto-GET triggered, explicit confirmation required
    h.resolveHttpError(2, 409, 'VERSION_CONFLICT', '配置版本已变更');
    assert.equal(await save1, false);
    assert.equal(ctrl.getState().draftValue, 'hybrid');
    assert.ok(ctrl.getState().conflict);
    assert.equal(h.calls.length, 4);
    h.resolveSuccess(3, h.validDto('vector', 8), '获取成功');
    await new Promise((r) => setTimeout(r, 0));
    assert.equal(ctrl.getState().conflict.persisted.version, 8);
    // Save still blocked until explicit confirmation
    assert.equal(await ctrl.save(), false);
    assert.equal(h.calls.length, 4);

    ctrl.confirmConflictResubmit();
    const save2 = ctrl.save();
    assert.equal(h.calls.length, 5);
    assert.deepEqual(h.calls[4].body, { value: 'hybrid', expected_version: 8 });

    // Release 503 UNKNOWN_COMMIT -> unknownCommit=true, priorUnknownCommit=true, no retry, draft preserved
    h.resolveHttpError(4, 503, 'UNKNOWN_COMMIT', '保存结果待核实');
    assert.equal(await save2, false);
    assert.equal(ctrl.getState().unknownCommit, true);
    assert.equal(ctrl.getState().priorUnknownCommit, true);
    assert.equal(ctrl.getState().statusMessage, '保存结果待核实');
    assert.equal(ctrl.getState().draftValue, 'hybrid');

    // Explicit discard keeps unknownCommit & priorUnknownCommit and only issues GET
    const discardP = ctrl.discardDraft();
    assert.equal(h.calls.length, 6);
    assert.equal(h.calls[5].method, 'get');
    h.resolveSuccess(5, h.validDto('hybrid', 9), '获取成功');
    await discardP;
    assert.equal(ctrl.getState().unknownCommit, true);
    assert.equal(ctrl.getState().priorUnknownCommit, true);
    assert.equal(ctrl.getState().dirty, false);

    // Explicit confirm + new PUT 200 clears active unknownCommit lock while retaining priorUnknownCommit notice
    ctrl.selectDraft('graph_hybrid');
    ctrl.confirmUnknownResubmit();
    const save3 = ctrl.save();
    assert.equal(h.calls.length, 7);
    h.resolveSuccess(6, h.validDto('graph_hybrid', 10), '更新成功');
    assert.equal(await save3, true);
    assert.equal(ctrl.getState().unknownCommit, false);
    assert.equal(ctrl.getState().priorUnknownCommit, true);
    assert.equal(ctrl.getState().editBaseline, null);
    assert.match(ctrl.getState().statusMessage, /上次保存结果仍未能核实/);
  } finally {
    h.cleanup();
  }
});

test('R3 session switch, A->B->A same-token, stale 401 guard, and unmount drop stale callbacks', async () => {
  const h = createHarness('token-A');
  try {
    const { configApi } = h.adminService;
    const ctrl = h.retrievalMode.createRetrievalModeController({
      api: configApi,
      getSessionEpoch: h.adminAuth.getAdminSessionEpoch,
      getToken: h.adminAuth.getAdminToken,
    });

    // Session A loads v7 and starts an in-flight PUT
    const loadA = ctrl.load();
    h.resolveSuccess(0, h.validDto('keyword', 7), '获取成功');
    await loadA;
    ctrl.selectDraft('hybrid');
    const putA = ctrl.save();

    // Switch to Session B while A's PUT is in-flight
    h.adminAuth.setAdminToken('token-B');
    ctrl.syncSession();
    assert.equal(ctrl.getState().authoritative, null);
    assert.equal(ctrl.getState().saving, false);
    assert.equal(await ctrl.save(), false);

    const loadB = ctrl.load();
    h.resolveSuccess(2, h.validDto('vector', 12), '获取成功', TRACE_B);
    await loadB;
    assert.equal(ctrl.getState().authoritative.value, 'vector');
    assert.equal(ctrl.getState().authoritative.version, 12);

    // Stale 401 from Session A must NOT clear Session B's token!
    h.resolveHttpError(1, 401, 'INVALID_TOKEN', 'Token 已过期或无效');
    assert.equal(await putA, false);
    assert.equal(h.adminAuth.getAdminToken(), 'token-B');
    assert.equal(ctrl.getState().authoritative.value, 'vector');
    assert.equal(ctrl.getState().authoritative.version, 12);
    assert.equal(ctrl.getState().error, null);

    // Cross-tab switch back to identical token-A still invalidates generation via sessionEpoch
    const loadB2 = ctrl.load();
    h.win.emitCrossTabStorageChange('token-A');
    ctrl.syncSession();
    h.resolveSuccess(3, h.validDto('graph_hybrid', 99), '获取成功');
    await loadB2;
    assert.equal(ctrl.getState().authoritative, null);

    // Dispose (unmount) drops late GET callback
    const loadUnmounted = ctrl.load();
    ctrl.dispose();
    h.resolveSuccess(4, h.validDto('hybrid', 5), '获取成功');
    await loadUnmounted;
    assert.equal(ctrl.getState().authoritative, null);
  } finally {
    h.cleanup();
  }
});

test('R1 getAll consumes /retrieval omitting mode and ConfigPage isolates retrieval/mode completely', async () => {
  const h = createHarness();
  try {
    const allPromise = h.adminService.configApi.getAll();
    assert.equal(h.calls.length, 7);
    const urls = h.calls.map((c) => c.url);
    assert.ok(urls.includes('/api/v1/admin/config/retrieval'));
    assert.equal(urls.some((u) => u.includes('/retrieval/all') || u.includes('/retrieval/mode')), false);
    for (let i = 0; i < 7; i++) {
      const payload = h.calls[i].url === '/api/v1/admin/config/retrieval'
        ? { rrf_k: { id: 102, category: 'retrieval', key: 'rrf_k', value: '60', is_sensitive: false, is_encrypted: false, updated_at: '2030-01-01T00:00:00Z', version: 1 } }
        : {};
      h.resolveSuccess(i, payload, '获取成功');
    }
    const allData = await allPromise;
    assert.equal(Object.hasOwn(allData.retrieval, 'mode'), false);
    assert.equal(allData.retrieval.rrf_k.value, '60');

    const configPageSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/ConfigPage.tsx'), 'utf8');
    assert.equal(configPageSrc.includes('retrieval_mode'), false);
    assert.equal(configPageSrc.includes("handleSaveField('retrieval', 'mode'"), false);
    assert.equal(configPageSrc.includes('已重置所有未保存的更改'), false);
    assert.equal(configPageSrc.includes('已重置其他配置的未保存更改；检索模式独立保存'), true);
    assert.equal(configPageSrc.includes('createRetrievalModeController'), true);
    assert.equal(configPageSrc.includes('useAdminSessionEpoch'), true);
  } finally {
    h.cleanup();
  }
});
