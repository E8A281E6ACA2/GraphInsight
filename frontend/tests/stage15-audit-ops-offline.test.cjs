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

test('ADV-15A-03: auditOpsUtils pure helpers have 0 React/MUI deps & enforce confirmation/query rules', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/auditOpsUtils.ts'), 'utf8');
  assert.ok(!src.includes('@mui/') && !src.includes("from 'react'"));

  const utils = loadTranspiledModule('src/services/auditOpsUtils.ts');

  const qs = utils.buildAuditEventQueryString({
    trace_id: ' tr-1 ',
    action: '',
    outcome: 'rejected',
    kb_id: null,
    page: 2,
    page_size: 20,
  });
  assert.equal(qs, 'trace_id=tr-1&outcome=rejected&page=2&page_size=20');
  assert.equal(utils.buildAuditEventQueryString({ trace_id: '  ', action: '' }), '');

  assert.equal(utils.getAuditOutcomeChipColor('success'), 'success');
  assert.equal(utils.getAuditOutcomeChipColor('rejected'), 'warning');
  assert.equal(utils.getAuditOutcomeChipColor('error'), 'error');

  assert.equal(utils.getSwitchoverStateTone('active', false).color, 'success');
  assert.equal(utils.getSwitchoverStateTone('active', true).color, 'error');
  assert.equal(utils.getSwitchoverStateTone('write_frozen', false).color, 'error');

  assert.equal(utils.validateWriteFreezeConfirmation(true, 'freeze', 'maintenance').ok, false);
  assert.equal(utils.validateWriteFreezeConfirmation(true, 'FREEZE', '   ').ok, false);
  assert.equal(utils.validateWriteFreezeConfirmation(true, 'FREEZE', 'DB maintenance').ok, true);
  assert.equal(utils.validateWriteFreezeConfirmation(false, 'unfreeze', '').ok, false);
  assert.equal(utils.validateWriteFreezeConfirmation(false, 'UNFREEZE', '').ok, true);
});

test('ADV-15A-01: auditOpsService is strictly unscoped (never imports api.ts or injects X-KB-ID)', async () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/auditOpsService.ts'), 'utf8');
  assert.ok(!src.includes("from './api'"), 'auditOpsService must NEVER import api.ts');
  assert.ok(!src.includes('useGraphStore'), 'auditOpsService must NEVER import useGraphStore');
  assert.ok(!src.includes('X-KB-ID'), 'auditOpsService must NEVER inject X-KB-ID');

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
      return { data: { code: 200, message: 'ok', data: { items: [], total: 0, page: 1, page_size: 20 } } };
    },
    post: async (url, body, config = {}) => {
      const cfg = reqHook ? reqHook({ url, method: 'post', data: body, headers: {}, ...config }) : { headers: {} };
      captured.push(cfg);
      return { data: { code: 200, message: 'ok', data: {} } };
    },
  };

  const svcMod = loadTranspiledModule('src/services/auditOpsService.ts', (req) => {
    if (req === 'axios') {
      return { __esModule: true, default: { create: () => fakeInstance }, AxiosError: Error };
    }
    if (req.endsWith('apiBase')) return { API_BASE_URL: 'http://127.0.0.1:8081' };
    if (req.endsWith('adminAuth')) {
      return {
        getAdminToken: () => 'tok-global-ops',
        getAdminSessionEpoch: () => 9,
        clearAdminSession: () => {},
      };
    }
    return undefined;
  });

  await svcMod.auditOpsService.listAuditEvents({ outcome: 'rejected', page: 1, page_size: 20 });
  await svcMod.auditOpsService.getAuditSpillStatus();
  await svcMod.auditOpsService.replayAuditSpill();
  await svcMod.auditOpsService.getOpsStatus();
  await svcMod.auditOpsService.setOpsWriteFreeze({ write_freeze: true, reason: 'check' });

  assert.equal(captured.length, 5);
  for (const r of captured) {
    assert.equal(r.headers.Authorization, 'Bearer tok-global-ops');
    assert.equal(r.headers['X-KB-ID'], undefined);
    assert.equal(r.headers['X-Tenant-ID'], undefined);
    assert.equal(r.headers['X-Project-ID'], undefined);
  }
});

test('Wiring & i18n: CommandPalette, App.tsx, AdminLayout, and zh-CN/en-US include /admin/audit & /admin/ops', () => {
  const paletteUtils = loadTranspiledModule('src/components/Layout/commandPaletteUtils.ts');
  const all = paletteUtils.filterCommandItems(paletteUtils.COMMAND_PALETTE_ITEMS, '');
  assert.ok(all.some((item) => item.id === 'audit' && item.path === '/admin/audit'));
  assert.ok(all.some((item) => item.id === 'ops' && item.path === '/admin/ops'));

  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="audit"') && appSrc.includes('AuditLedgerPage'));
  assert.ok(appSrc.includes('path="ops"') && appSrc.includes('OpsControlPage'));

  const dictMod = loadTranspiledModule('src/i18n/dictionaries.ts');
  const zhKeys = Object.keys(dictMod.I18N_DICTIONARIES['zh-CN']).sort();
  const enKeys = Object.keys(dictMod.I18N_DICTIONARIES['en-US']).sort();
  assert.deepEqual(zhKeys, enKeys);
  assert.ok(zhKeys.includes('auditLedger.pageTitle'));
  assert.ok(zhKeys.includes('opsControl.pageTitle'));
});
