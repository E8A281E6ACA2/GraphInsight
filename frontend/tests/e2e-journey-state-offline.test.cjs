const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const Module = require('node:module');
const ts = require('typescript');

const ROOT = path.join(__dirname, '..');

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

function loadStage12FrontendHarness(opts = {}) {
  let token = opts.initialToken ?? 'tok-user-A';
  let adminEpoch = opts.initialAdminEpoch ?? 1;
  let currentKb = opts.initialKbId ?? 'kb-A';
  const storeState = {
    activeKbId: currentKb,
    selectedCitation: null,
    setActiveKbId(kb) {
      storeState.activeKbId = kb;
      currentKb = kb;
      storeState.selectedCitation = null;
    },
    setSelectedCitation(c) {
      storeState.selectedCitation = c;
    },
  };

  const apiCalls = [];
  const apiStub = {
    get: async (url, config) => {
      apiCalls.push({ method: 'GET', url, config });
      return { data: { data: {} } };
    },
    post: async (url, body, config) => {
      apiCalls.push({ method: 'POST', url, body, config });
      return { data: { data: {} } };
    },
    put: async (url, body, config) => {
      apiCalls.push({ method: 'PUT', url, body, config });
      return { data: { data: {} } };
    },
  };

  const mocks = new Map([
    [path.resolve(ROOT, 'src/services/api.ts'), { api: apiStub }],
    [path.resolve(ROOT, 'src/utils/apiBase.ts'), { API_BASE_URL: 'http://127.0.0.1:18081' }],
    [
      path.resolve(ROOT, 'src/store/graphStore.ts'),
      { useGraphStore: { getState: () => storeState } },
    ],
    [
      path.resolve(ROOT, 'src/utils/adminAuth.ts'),
      {
        getAdminToken: () => token,
        getAdminSessionEpoch: () => adminEpoch,
        clearAdminSession: () => {
          token = null;
          adminEpoch += 1;
        },
        setAdminToken: (nextTok) => {
          token = nextTok;
          adminEpoch += 1;
        },
      },
    ],
  ]);

  const origLoad = Module._load;
  const cache = new Map();

  function loadTsRel(relPath) {
    const abs = path.resolve(ROOT, relPath);
    if (cache.has(abs)) return cache.get(abs).exports;
    if (mocks.has(abs)) return mocks.get(abs);
    const mod = { exports: {} };
    cache.set(abs, mod);
    const js = compileTs(relPath);
    const fn = new Function('require', 'module', 'exports', '__filename', '__dirname', js);
    const localRequire = (spec) => {
      if (spec.startsWith('.')) {
        const resolvedBase = path.resolve(path.dirname(abs), spec);
        for (const cand of [resolvedBase, `${resolvedBase}.ts`, `${resolvedBase}.tsx`]) {
          if (mocks.has(cand)) return mocks.get(cand);
          if (fs.existsSync(cand)) return loadTsRel(path.relative(ROOT, cand));
        }
      }
      return origLoad.call(Module, spec, module, false);
    };
    fn(localRequire, mod, mod.exports, abs, path.dirname(abs));
    return mod.exports;
  }

  return {
    generationSession: loadTsRel('src/services/generationSession.ts'),
    docQa: loadTsRel('src/services/docQa.ts'),
    adminSession: loadTsRel('src/services/adminSession.ts'),
    retrievalMode: loadTsRel('src/services/retrievalMode.ts'),
    storeState,
    apiCalls,
    setToken: (t) => { token = t; },
    bumpAdminEpoch: () => { adminEpoch += 1; return adminEpoch; },
  };
}

test('GI-WO-100.01 F-UI01-01 KB-A -> switchKb(KB-B) drops delayed KB-A deltas/completions/errors/finally cleanly', () => {
  const h = loadStage12FrontendHarness({ initialKbId: 'KB-A', initialToken: 'tok-A', initialAdminEpoch: 1 });
  const observedStates = [];
  const coord = h.generationSession.createGenerationSessionCoordinator({
    initialPrincipalEpoch: 1,
    initialPrincipalId: 'user-1',
    initialKbId: 'KB-A',
    syncActiveKb: (kb) => h.storeState.setActiveKbId(kb),
    clearSelectedCitation: () => h.storeState.setSelectedCitation(null),
    onStateChange: (snap) => observedStates.push(snap.state),
  });

  assert.equal(coord.getState().state, 'idle');
  const reqA = coord.beginRequest({ principalId: 'user-1', kbId: 'KB-A', cacheKey: 'cache-KB-A' });
  assert.ok(reqA);
  assert.equal(coord.applyGenerationMetadata(reqA, { generationId: 'gen-A', streamId: 'stream-A', state: 'accepted' }), true);
  assert.equal(coord.applyStreamEvent(reqA, { seq: 2, kind: 'text_delta', payload: { text: 'A_ONLY_LEAK ' } }), true);
  assert.equal(coord.getState().state, 'running');

  // Switch to KB-B while KB-A is active; paused KB-A callbacks arrive later
  coord.switchKb('KB-B');
  assert.equal(coord.getState().state, 'idle');
  assert.equal(coord.getState().answerText, '');
  assert.equal(coord.getState().historyCacheKeys.length, 0);

  // Delayed KB-A callbacks MUST all be dropped
  assert.equal(coord.applyStreamEvent(reqA, { seq: 3, kind: 'text_delta', payload: { text: 'A_ONLY_DELAYED' } }), false);
  assert.equal(coord.applyStreamEvent(reqA, { seq: 4, kind: 'citation', payload: { doc_id: 'doc-A_ONLY' } }), false);
  assert.equal(coord.applyStreamEvent(reqA, { seq: 5, kind: 'completed', payload: { answer: 'A_ONLY_FINAL' } }), false);
  assert.equal(coord.applyRequestError(reqA, 'STREAM_EXPIRED', 'delayed A err'), false);
  assert.equal(coord.finishRequest(reqA), false);

  const reqB = coord.beginRequest({ principalId: 'user-1', kbId: 'KB-B', cacheKey: 'cache-KB-B' });
  assert.ok(reqB);
  assert.equal(coord.applyGenerationMetadata(reqB, { generationId: 'gen-B', streamId: 'stream-B', state: 'accepted' }), true);
  assert.equal(coord.applyStreamEvent(reqB, { seq: 2, kind: 'text_delta', payload: { text: 'B_CLEAN_ANSWER' } }), true);
  assert.equal(coord.applyStreamEvent(reqB, { seq: 3, kind: 'completed', payload: { answer: 'B_CLEAN_ANSWER', citations: [{ doc_id: 'doc-B' }] } }), true);

  const snapB = coord.getState();
  assert.equal(snapB.state, 'completed');
  assert.equal(snapB.answerText, 'B_CLEAN_ANSWER');
  assert.equal(snapB.answerText.includes('A_ONLY'), false);
  assert.equal(JSON.stringify(snapB.citations).includes('A_ONLY'), false);
  assert.deepEqual(snapB.historyCacheKeys, ['cache-KB-B']);
  assert.ok(observedStates.includes('idle'));
  assert.ok(observedStates.includes('accepted'));
  assert.ok(observedStates.includes('running'));
  assert.ok(observedStates.includes('completed'));
});

test('GI-WO-100.01 F-UI01-01/03 principal switch, logout, terminal errors & reconnect cursor zero stale concatenation', () => {
  const h = loadStage12FrontendHarness({ initialKbId: 'KB-X', initialToken: 'tok-1', initialAdminEpoch: 1 });
  const coord = h.generationSession.createGenerationSessionCoordinator({
    initialPrincipalEpoch: 1,
    initialPrincipalId: 'p1',
    initialKbId: 'KB-X',
  });

  const req1 = coord.beginRequest({ principalId: 'p1', kbId: 'KB-X' });
  coord.applyGenerationMetadata(req1, { generationId: 'g1', streamId: 's1', state: 'accepted' });
  coord.applyStreamEvent(req1, { seq: 2, kind: 'text_delta', payload: { text: 'chunk1-' } });
  coord.applyStreamEvent(req1, { seq: 3, kind: 'text_delta', payload: { text: 'chunk2' } });

  // Reconnect cursor before terminal error must carry lastSeq=3 and ignore duplicate seq<=3
  const cursor = coord.buildReconnectCursor(req1);
  assert.deepEqual(cursor, { generationId: 'g1', lastSeq: 3, kbId: 'KB-X' });
  assert.equal(coord.applyStreamEvent(req1, { seq: 3, kind: 'text_delta', payload: { text: 'DUP!' } }), false);
  assert.equal(coord.getState().answerText, 'chunk1-chunk2');

  // Terminal STREAM_EXPIRED & AUTHORIZATION_REVOKED transitions
  assert.equal(coord.applyStreamEvent(req1, { seq: 4, kind: 'failed', payload: { error_code: 'STREAM_EXPIRED', message: 'expired' } }), true);
  assert.equal(coord.getState().state, 'STREAM_EXPIRED');

  // Fresh retry clears previous text (no stale concatenation across retries)
  const req2 = coord.beginRequest({ principalId: 'p1', kbId: 'KB-X' });
  coord.applyGenerationMetadata(req2, { generationId: 'g2', streamId: 's2', state: 'accepted' });
  coord.applyStreamEvent(req2, { seq: 2, kind: 'text_delta', payload: { text: 'fresh-answer' } });
  assert.equal(coord.getState().answerText, 'fresh-answer');

  // Principal switch drops in-flight callbacks & logout resets cleanly
  coord.switchPrincipal('p2', h.bumpAdminEpoch());
  assert.equal(coord.applyStreamEvent(req2, { seq: 3, kind: 'text_delta', payload: { text: '-STALE' } }), false);
  assert.equal(coord.applyRequestError(req2, 'AUTHORIZATION_REVOKED', 'revoked'), false);

  const reqP2 = coord.beginRequest({ principalId: 'p2', kbId: 'KB-X' });
  coord.applyRequestError(reqP2, 'AUTHORIZATION_REVOKED', 'token revoked');
  assert.equal(coord.getState().state, 'AUTHORIZATION_REVOKED');

  coord.logout();
  assert.equal(coord.getState().state, 'idle');
  assert.equal(coord.getTuple().principalId, null);
  assert.equal(coord.getTuple().kbId, null);
});
