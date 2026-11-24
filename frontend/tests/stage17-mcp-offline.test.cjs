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

test('Stage 17 mcpUtils: zero React/MUI deps, ADV-17A-06 link-local SSRF hard block, permission badges & masking', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/mcpUtils.ts'), 'utf8');
  assert.ok(!src.includes('@mui/') && !src.includes("from 'react'") && !src.includes('react-router-dom'));

  const mcpUtils = loadTranspiledModule('src/services/mcpUtils.ts');
  assert.deepEqual([...mcpUtils.ALLOWED_MCP_TRANSPORTS], ['sse', 'streamable_http', 'stdio']);
  assert.deepEqual([...mcpUtils.ALLOWED_MCP_PERMISSION_MODES], ['read_only', 'confirm_before_write', 'auto']);

  // Link-local MUST fail even when allowPrivateHosts=true
  assert.equal(mcpUtils.validateMCPEndpointUrl('http://169.254.169.254/latest', 'streamable_http', true).ok, false);
  assert.equal(mcpUtils.validateMCPEndpointUrl('http://[fe80::1]/mcp', 'sse', true).ok, false);
  // Private host fails when allowPrivateHosts=false, passes when true
  assert.equal(mcpUtils.validateMCPEndpointUrl('http://10.0.0.5:8080/mcp', 'streamable_http', false).ok, false);
  assert.equal(mcpUtils.validateMCPEndpointUrl('http://10.0.0.5:8080/mcp', 'streamable_http', true).ok, true);
  assert.equal(mcpUtils.validateMCPEndpointUrl('https://mcp.example.org/sse', 'sse', false).ok, true);

  assert.equal(mcpUtils.getMCPPermissionBadge('read_only').color, 'success');
  assert.equal(mcpUtils.getMCPPermissionBadge('confirm_before_write').color, 'warning');
  assert.equal(mcpUtils.getMCPPermissionBadge('auto').color, 'info');

  const masked = mcpUtils.maskMCPHeadersDraft({ Authorization: 'Bearer super-secret-9988' });
  assert.ok(!masked.Authorization.includes('super-secret') && masked.Authorization.includes('****'));
});

test('Stage 17 mcpService is strictly unscoped (Bearer only, never imports api.ts or injects X-KB-ID)', async () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/mcpService.ts'), 'utf8');
  assert.ok(!src.includes("from './api'"), 'mcpService must NEVER import api.ts');
  assert.ok(!src.includes('useGraphStore'), 'mcpService must NEVER import useGraphStore');
  assert.ok(!src.includes('X-KB-ID'), 'mcpService must NEVER inject X-KB-ID');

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
      return { data: { code: 200, message: 'ok', data: { decision: 'approve', approval_token: 'mcpapp.v1.x.y' } } };
    },
    patch: async (url, body, config = {}) => {
      const cfg = reqHook ? reqHook({ url, method: 'patch', data: body, headers: {}, ...config }) : { headers: {} };
      captured.push(cfg);
      return { data: { code: 200, message: 'ok', data: {} } };
    },
    delete: async () => ({ data: { code: 200, message: 'ok', data: {} } }),
  };

  const stubs = (req) => {
    if (req === 'axios') {
      return { create: () => fakeInstance, __esModule: true, default: { create: () => fakeInstance } };
    }
    if (req === '../utils/apiBase') return { API_BASE_URL: 'http://localhost:8000' };
    if (req === '../utils/adminAuth') {
      return {
        getAdminToken: () => 'jwt-stage17-admin-token',
        getAdminSessionEpoch: () => 1,
        clearAdminSession: () => {},
      };
    }
    return undefined;
  };

  const { mcpService } = loadTranspiledModule('src/services/mcpService.ts', stubs);
  await mcpService.listServers();
  await mcpService.discoverTools('srv-1');
  await mcpService.approveToolCall({ server_uid: 'srv-1', tool_name: 'write_doc', decision: 'approve' });

  assert.equal(captured.length, 3);
  for (const cfg of captured) {
    assert.equal(cfg.headers.Authorization, 'Bearer jwt-stage17-admin-token');
    assert.equal(cfg.headers['X-KB-ID'], undefined);
    assert.equal(cfg.headers['X-Tenant-ID'], undefined);
    assert.equal(cfg.headers['X-Project-ID'], undefined);
  }
});
