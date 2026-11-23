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

function loadFrontendModules(opts = {}) {
  let token = opts.initialToken ?? 'tok-A';
  let adminEpoch = opts.initialAdminEpoch ?? 1;
  let storeState = {
    activeKbId: opts.initialKbId ?? 'kb-a',
    selectedCitation: { id: 'cit-old' },
    setActiveKbId(kb) {
      storeState.activeKbId = kb;
      storeState.selectedCitation = null;
    },
    setSelectedCitation(c) {
      storeState.selectedCitation = c;
    },
  };

  const apiCalls = [];
  const apiStub = {
    post: async (url, body, config) => {
      apiCalls.push({ method: 'POST', url, body, config });
      if (opts.onApiPost) {
        return opts.onApiPost(url, body, config);
      }
      return { data: { data: {} } };
    },
    get: async (url, config) => {
      apiCalls.push({ method: 'GET', url, config });
      return { data: { data: {} } };
    },
  };

  const mocks = new Map([
    [path.resolve(ROOT, 'src/services/api.ts'), { api: apiStub }],
    [path.resolve(ROOT, 'src/utils/apiBase.ts'), { API_BASE_URL: 'http://localhost:8080' }],
    [
      path.resolve(ROOT, 'src/store/graphStore.ts'),
      {
        useGraphStore: {
          getState: () => storeState,
        },
      },
    ],
    [
      path.resolve(ROOT, 'src/utils/adminAuth.ts'),
      {
        getAdminToken: () => token,
        getAdminSessionEpoch: () => adminEpoch,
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
        const candidates = [resolvedBase, `${resolvedBase}.ts`, `${resolvedBase}.tsx`];
        for (const c of candidates) {
          if (mocks.has(c)) return mocks.get(c);
          if (fs.existsSync(c)) {
            return loadTsRel(path.relative(ROOT, c));
          }
        }
      }
      return origLoad.call(Module, spec, module, false);
    };
    fn(localRequire, mod, mod.exports, abs, path.dirname(abs));
    return mod.exports;
  }

  const generationSession = loadTsRel('src/services/generationSession.ts');
  const docQa = loadTsRel('src/services/docQa.ts');

  return {
    generationSession,
    docQa,
    apiCalls,
    getStoreState: () => storeState,
    setToken: (t) => {
      token = t;
    },
    setAdminEpoch: (e) => {
      adminEpoch = e;
    },
  };
}

function makeSseResponse(chunks, status = 200, jsonBody = null) {
  if (status >= 400) {
    return {
      ok: false,
      status,
      json: async () => jsonBody,
      body: null,
    };
  }
  const encoder = new TextEncoder();
  let idx = 0;
  return {
    ok: true,
    status,
    body: {
      getReader() {
        return {
          async read() {
            if (idx >= chunks.length) {
              return { done: true, value: undefined };
            }
            const chunk = chunks[idx++];
            return { done: false, value: encoder.encode(chunk) };
          },
          releaseLock() {},
        };
      },
    },
  };
}

test('E1 paused KB A -> switch KB B drops all delayed A responses, errors, and finally callbacks', () => {
  const { generationSession, getStoreState } = loadFrontendModules({ initialKbId: 'kb-a' });
  const eventsLog = [];
  const coord = generationSession.createGenerationSessionCoordinator({
    ...generationSession.createGraphStoreGenerationDeps(),
    initialPrincipalId: 'alice',
    onClearScopedUI: (t) => eventsLog.push(`clear:${t.kbId}:${t.requestEpoch}`),
  });

  const handleA = coord.beginRequest({ principalId: 'alice', kbId: 'kb-a', cacheKey: 'hist-a' });
  assert.ok(handleA);
  assert.equal(coord.applyGenerationMetadata(handleA, { generationId: 'gen-A', streamId: 'str-A' }), true);
  assert.equal(
    coord.applyStreamEvent(handleA, { seq: 1, kind: 'started', payload: {} }),
    true
  );
  assert.equal(
    coord.applyStreamEvent(handleA, { seq: 2, kind: 'text_delta', payload: { delta: 'Alpha-' } }),
    true
  );
  assert.equal(coord.getState().answerText, 'Alpha-');
  assert.equal(coord.getState().loading, true);

  // Switch KB while A is mid-stream
  const beforeSwitchEpoch = handleA.tuple.requestEpoch;
  const tupleB = coord.switchKb('kb-b');
  assert.ok(tupleB.requestEpoch > beforeSwitchEpoch);
  assert.equal(handleA.signal.aborted, true);
  assert.equal(getStoreState().activeKbId, 'kb-b');
  assert.equal(getStoreState().selectedCitation, null);
  assert.equal(coord.getState().answerText, '');
  assert.equal(coord.getState().loading, false);
  assert.deepEqual(coord.getState().historyCacheKeys, []);

  // Start request in B
  const handleB = coord.beginRequest({ principalId: 'alice', kbId: 'kb-b', cacheKey: 'hist-b' });
  assert.ok(handleB);
  assert.equal(coord.getState().loading, true);

  // Delayed A delta, A error, A finally MUST ALL BE DROPPED (0 bytes to B!)
  assert.equal(
    coord.applyStreamEvent(handleA, { seq: 3, kind: 'text_delta', payload: { delta: 'SECRET_A' } }),
    false
  );
  assert.equal(coord.applyRequestError(handleA, 'STREAM_EXPIRED', 'old error'), false);
  assert.equal(coord.finishRequest(handleA), false);

  assert.equal(coord.getState().answerText, '');
  assert.equal(coord.getState().loading, true);
  assert.equal(coord.getState().errorCode, null);

  // Deliver B cleanly
  coord.applyStreamEvent(handleB, { seq: 1, kind: 'text_delta', payload: { delta: 'Beta' } });
  coord.applyStreamEvent(handleB, { seq: 2, kind: 'completed', payload: { answer: 'Beta-final' } });
  assert.equal(coord.getState().answerText, 'Beta-final');
  assert.equal(coord.getState().loading, false);
  assert.equal(coord.getState().tuple.kbId, 'kb-b');
  assert.ok(eventsLog.some((e) => e.startsWith('clear:kb-b:')));
});

test('E2 logout and switchPrincipal increment principalEpoch + requestEpoch and isolate delayed A callbacks', () => {
  const { generationSession, setAdminEpoch } = loadFrontendModules({ initialAdminEpoch: 1, initialKbId: 'kb-a' });
  const coord = generationSession.createGenerationSessionCoordinator({
    ...generationSession.createGraphStoreGenerationDeps(),
    initialPrincipalId: 'alice',
  });

  const handleA = coord.beginRequest({ principalId: 'alice', kbId: 'kb-a' });
  coord.applyStreamEvent(handleA, { seq: 1, kind: 'text_delta', payload: { delta: 'part1' } });

  setAdminEpoch(2);
  const loggedOutTuple = coord.logout();
  assert.equal(handleA.signal.aborted, true);
  assert.equal(loggedOutTuple.principalEpoch, 2);
  assert.equal(loggedOutTuple.kbId, null);
  assert.equal(loggedOutTuple.principalId, null);
  assert.equal(coord.beginRequest(), null);

  // Delayed A arrival after logout dropped cleanly
  assert.equal(coord.applyStreamEvent(handleA, { seq: 2, kind: 'text_delta', payload: { delta: 'leak' } }), false);
  assert.equal(coord.applyRequestError(handleA, 'AUTHORIZATION_REVOKED', 'revoked'), false);
  assert.equal(coord.getState().answerText, '');

  // Switch principal to bob on kb-b
  coord.switchPrincipal('bob', 3);
  setAdminEpoch(3);
  coord.switchKb('kb-b');
  const handleBob = coord.beginRequest({ principalId: 'bob', kbId: 'kb-b' });
  assert.ok(handleBob);
  assert.equal(coord.applyStreamEvent(handleA, { seq: 3, kind: 'text_delta', payload: { delta: 'alice-leak' } }), false);
  assert.equal(coord.applyStreamEvent(handleBob, { seq: 1, kind: 'text_delta', payload: { delta: 'bob-ok' } }), true);
  assert.equal(coord.getState().answerText, 'bob-ok');
});

test('E3 monotonic seq deduplication, gap-free last_seq reconnect, and preserved legacy docQa exports', async () => {
  const { generationSession, docQa, apiCalls } = loadFrontendModules({ initialKbId: 'kb-a', initialToken: 'jwt-1' });
  const coord = generationSession.createGenerationSessionCoordinator({
    ...generationSession.createGraphStoreGenerationDeps(),
    initialPrincipalId: 'alice',
  });

  // Legacy askDocQa export preserved cleanly
  await docQa.askDocQa('legacy q');
  assert.equal(apiCalls[0].url, '/api/docqa');
  assert.equal(apiCalls[0].body.kb_id, 'kb-a');

  const handle = coord.beginRequest({ principalId: 'alice', kbId: 'kb-a' });
  coord.applyGenerationMetadata(handle, { generationId: 'gen-r1', streamId: 'str-r1' });

  const fetchCalls = [];
  let attempt = 0;
  const fakeFetch = async (url, init) => {
    fetchCalls.push({ url, headers: init.headers });
    attempt += 1;
    if (attempt === 1) {
      // First connection delivers seq 1, 2, duplicate seq 2, then drops cleanly before terminal
      return makeSseResponse([
        'id: 1\nevent: started\ndata: {}\n\n',
        'id: 2\nevent: text_delta\ndata: {"delta":"Hello "}\n\n',
        'id: 2\nevent: text_delta\ndata: {"delta":"DUPLICATE_SHOULD_DROP"}\n\n',
      ]);
    }
    // Second connection must request ?last_seq=2 and deliver seq 3 + completed
    return makeSseResponse([
      'id: 3\nevent: text_delta\ndata: {"delta":"World"}\n\n',
      'id: 4\nevent: completed\ndata: {"answer":""}\n\n',
    ]);
  };

  await docQa.streamDocQaGenerationEvents({
    generationId: 'gen-r1',
    kbId: 'kb-a',
    handle,
    fetchImpl: fakeFetch,
    onEvent: (ev) => coord.applyStreamEvent(handle, ev),
  });

  assert.equal(fetchCalls.length, 2);
  assert.match(fetchCalls[0].url, /\?last_seq=0$/);
  assert.match(fetchCalls[1].url, /\?last_seq=2$/);
  assert.equal(fetchCalls[1].headers['X-KB-ID'], 'kb-a');
  assert.equal(fetchCalls[1].headers.Authorization, 'Bearer jwt-1');
  assert.equal(coord.getState().answerText, 'Hello World');
  assert.equal(coord.getState().lastSeq, 4);
  assert.equal(coord.getState().state, 'completed');
  assert.equal(coord.getState().loading, false);
});

test('E4 terminal failure states map explicitly for HTTP and SSE error frames', async () => {
  const terminalCodes = [
    ['STREAM_EXPIRED', 410],
    ['AUTHORIZATION_REVOKED', 401],
    ['GENERATION_LOST', 200],
    ['NO_PROGRESS_TIMEOUT', 200],
    ['DEADLINE_EXCEEDED', 200],
  ];

  for (const [code, status] of terminalCodes) {
    const { generationSession, docQa } = loadFrontendModules({ initialKbId: 'kb-a' });
    const coord = generationSession.createGenerationSessionCoordinator({
      ...generationSession.createGraphStoreGenerationDeps(),
      initialPrincipalId: 'alice',
    });
    const handle = coord.beginRequest({ principalId: 'alice', kbId: 'kb-a' });
    const fakeFetch = async () => {
      if (status >= 400) {
        return makeSseResponse([], status, { message: code, data: { error_code: code } });
      }
      return makeSseResponse([`id: 1\nevent: failed\ndata: {"error_code":"${code}","message":"${code}"}\n\n`]);
    };

    if (status >= 400) {
      await assert.rejects(
        () =>
          docQa.streamDocQaGenerationEvents({
            generationId: 'gen-t',
            kbId: 'kb-a',
            handle,
            fetchImpl: fakeFetch,
            onEvent: (ev) => coord.applyStreamEvent(handle, ev),
            onTerminalError: (c, m) => coord.applyRequestError(handle, c, m),
          }),
        (err) => err && err.code === code
      );
    } else {
      await docQa.streamDocQaGenerationEvents({
        generationId: 'gen-t',
        kbId: 'kb-a',
        handle,
        fetchImpl: fakeFetch,
        onEvent: (ev) => coord.applyStreamEvent(handle, ev),
        onTerminalError: (c, m) => coord.applyRequestError(handle, c, m),
      });
    }
    assert.equal(coord.getState().state, code);
    assert.equal(coord.getState().errorCode, code);
    assert.equal(coord.getState().loading, false);
  }
});
