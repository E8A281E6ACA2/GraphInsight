const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.resolve(__dirname, '..');

function loadTranspiledModule(relPath, customRequire) {
  const absPath = path.join(ROOT, relPath);
  const source = fs.readFileSync(absPath, 'utf8');
  const compiled = ts.transpileModule(source, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
    fileName: absPath,
  }).outputText;

  const mod = { exports: {} };
  const localRequire = (req) => {
    if (customRequire) {
      const overridden = customRequire(req);
      if (overridden !== undefined) return overridden;
    }
    if (req.startsWith('.')) {
      const resolvedTs = path.resolve(path.dirname(absPath), `${req}.ts`);
      if (fs.existsSync(resolvedTs)) {
        return loadTranspiledModule(path.relative(ROOT, resolvedTs), customRequire);
      }
    }
    return require(req);
  };

  const fn = new Function('require', 'module', 'exports', '__filename', '__dirname', compiled);
  fn(localRequire, mod, mod.exports, absPath, path.dirname(absPath));
  return mod.exports;
}

test('Stage 16 pure TS helpers: agentUtils & webSearchUtils have 0 React/MUI imports', () => {
  for (const rel of ['src/services/agentUtils.ts', 'src/services/webSearchUtils.ts']) {
    const src = fs.readFileSync(path.join(ROOT, rel), 'utf8');
    assert.ok(!src.includes('@mui/') && !src.includes("from 'react'"), `${rel} must stay pure TS`);
  }

  const agentUtils = loadTranspiledModule('src/services/agentUtils.ts');
  assert.equal(agentUtils.ALLOWED_AGENT_TOOLS.length, 10);
  assert.equal(agentUtils.getAgentModeBadge('react').color, 'primary');

  assert.equal(
    agentUtils.validateAgentProfileInput({
      name: 'Valid Agent',
      mode: 'react',
      max_iterations: 6,
      temperature: 0.2,
      enabled_tools: ['search_kb', 'think'],
    }).ok,
    true
  );
  assert.equal(
    agentUtils.validateAgentProfileInput({
      name: 'Bad Iter',
      mode: 'react',
      max_iterations: 13,
      temperature: 0.2,
      enabled_tools: ['search_kb'],
    }).ok,
    false
  );
  assert.equal(
    agentUtils.validateAgentProfileInput({
      name: 'Bad Temp',
      mode: 'react',
      max_iterations: 4,
      temperature: 2.5,
      enabled_tools: ['search_kb'],
    }).ok,
    false
  );
  assert.equal(
    agentUtils.validateAgentProfileInput({
      name: 'Bad Tool',
      mode: 'react',
      max_iterations: 4,
      temperature: 0.5,
      enabled_tools: ['rm_rf'],
    }).ok,
    false
  );

  const wsUtils = loadTranspiledModule('src/services/webSearchUtils.ts');
  assert.equal(wsUtils.validateWebSearchBaseUrl('http://127.0.0.1:8080/search', 'searxng').ok, false);
  assert.equal(wsUtils.validateWebSearchBaseUrl('http://169.254.169.254/latest', 'searxng').ok, false);
  assert.equal(wsUtils.validateWebSearchBaseUrl('http://localhost:3000', 'searxng').ok, false);
  assert.equal(wsUtils.validateWebSearchBaseUrl('', 'searxng').ok, false);
  assert.equal(wsUtils.validateWebSearchBaseUrl('https://searx.example.org/search', 'searxng').ok, true);

  const preserved = wsUtils.buildWebSearchUpdatePayload(
    { name: 'Updated', api_key: 'tvly****9999' },
    'tvly****9999'
  );
  assert.equal(preserved.api_key, undefined);
  const replaced = wsUtils.buildWebSearchUpdatePayload(
    { name: 'Updated', api_key: 'tvly-new-real-secret' },
    'tvly****9999'
  );
  assert.equal(replaced.api_key, 'tvly-new-real-secret');
});

test('Stage 16 webSearchService & agentService are strictly unscoped (never import api.ts or inject X-KB-ID)', async () => {
  for (const rel of ['src/services/webSearchService.ts', 'src/services/agentService.ts']) {
    const src = fs.readFileSync(path.join(ROOT, rel), 'utf8');
    assert.ok(!src.includes("from './api'"), `${rel} must NEVER import api.ts`);
    assert.ok(!src.includes('useGraphStore'), `${rel} must NEVER import useGraphStore`);
    assert.ok(!src.includes('X-KB-ID'), `${rel} must NEVER inject X-KB-ID`);
  }

  const captured = [];
  let reqHook = null;
  const fakeInstance = {
    interceptors: {
      request: { use: (fn) => { reqHook = fn; } },
      response: { use: () => {} },
    },
    get: async (url, config = {}) => {
      const cfg = reqHook ? reqHook({ url, method: 'get', headers: {}, ...config }) : { headers: {} };
      captured.push(cfg);
      return { data: { code: 200, message: 'ok', data: { items: [], total: 0 } } };
    },
    post: async (url, body, config = {}) => {
      const cfg = reqHook ? reqHook({ url, method: 'post', data: body, headers: {}, ...config }) : { headers: {} };
      captured.push(cfg);
      return { data: { code: 200, message: 'ok', data: { test_status: 'success', latency_ms: 12, message: 'ok' } } };
    },
    patch: async () => ({ data: { code: 200, message: 'ok', data: {} } }),
    delete: async () => ({ data: { code: 200, message: 'ok', data: {} } }),
  };

  const stubs = (req) => {
    if (req === 'axios') {
      return { create: () => fakeInstance, __esModule: true, default: { create: () => fakeInstance } };
    }
    if (req === '../utils/apiBase') return { API_BASE_URL: 'http://localhost:8000' };
    if (req === '../utils/adminAuth') {
      return {
        getAdminToken: () => 'jwt-stage16-admin-token',
        getAdminSessionEpoch: () => 1,
        clearAdminSession: () => {},
      };
    }
    return undefined;
  };

  const { webSearchService } = loadTranspiledModule('src/services/webSearchService.ts', stubs);
  const { agentService } = loadTranspiledModule('src/services/agentService.ts', stubs);

  await webSearchService.listProviders();
  await webSearchService.testProvider('ws-1');
  await agentService.listAgents();

  assert.equal(captured.length, 3);
  for (const cfg of captured) {
    assert.equal(cfg.headers.Authorization, 'Bearer jwt-stage16-admin-token');
    assert.equal(cfg.headers['X-KB-ID'], undefined);
    assert.equal(cfg.headers['X-Tenant-ID'], undefined);
    assert.equal(cfg.headers['X-Project-ID'], undefined);
  }
});
