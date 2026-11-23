const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const Module = require('node:module');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.join(__dirname, '..');

function loadTranspiledModule(relPath, customLoad = null) {
  const absPath = path.join(ROOT, relPath);
  const src = fs.readFileSync(absPath, 'utf8');
  const js = ts.transpileModule(src, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  }).outputText;

  const mod = { exports: {} };
  const origLoad = Module._load;
  Module._load = function patchedLoad(request, parent, isMain) {
    if (customLoad) {
      const override = customLoad(request, parent);
      if (override !== undefined) {
        return override;
      }
    }
    if (request.startsWith('.')) {
      const resolvedBase = path.resolve(path.dirname(absPath), request);
      const tsCandidate = resolvedBase.endsWith('.ts') ? resolvedBase : `${resolvedBase}.ts`;
      if (fs.existsSync(tsCandidate)) {
        return loadTranspiledModule(path.relative(ROOT, tsCandidate), customLoad);
      }
    }
    return origLoad.call(this, request, parent, isMain);
  };
  try {
    const fn = new Function('exports', 'require', 'module', '__filename', '__dirname', js);
    fn(mod.exports, (req) => Module._load(req, mod, false), mod, absPath, path.dirname(absPath));
  } finally {
    Module._load = origLoad;
  }
  return mod.exports;
}

function walkFiles(dirPath) {
  const out = [];
  for (const entry of fs.readdirSync(dirPath, { withFileTypes: true })) {
    const full = path.join(dirPath, entry.name);
    if (entry.isDirectory()) {
      out.push(...walkFiles(full));
    } else if (entry.isFile()) {
      out.push(full);
    }
  }
  return out;
}

test('ADV-13A-01: pure i18n localeUtils and bilingual dictionaries resolve cleanly without UI dependencies', () => {
  const localeSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/localeUtils.ts'), 'utf8');
  assert.ok(!localeSrc.includes('@mui/material') && !localeSrc.includes("'react'"), 'localeUtils.ts must stay UI-free');

  const localeUtils = loadTranspiledModule('src/i18n/localeUtils.ts');
  assert.equal(localeUtils.resolveInitialLocale(null), 'zh-CN');
  assert.equal(localeUtils.resolveInitialLocale(''), 'zh-CN');
  assert.equal(localeUtils.resolveInitialLocale('unknown'), 'zh-CN');
  assert.equal(localeUtils.resolveInitialLocale('zh'), 'zh-CN');
  assert.equal(localeUtils.resolveInitialLocale('en'), 'en-US');
  assert.equal(localeUtils.resolveInitialLocale('EN-US'), 'en-US');
  assert.equal(localeUtils.toggleLocaleCode('zh-CN'), 'en-US');
  assert.equal(localeUtils.toggleLocaleCode('en-US'), 'zh-CN');

  const dicts = loadTranspiledModule('src/i18n/dictionaries.ts');
  const zhKeys = Object.keys(dicts.I18N_DICTIONARIES['zh-CN']).sort();
  const enKeys = Object.keys(dicts.I18N_DICTIONARIES['en-US']).sort();
  assert.deepEqual(enKeys, zhKeys, 'zh-CN and en-US dictionaries must have identical key sets');
  assert.equal(dicts.translateMessage('en-US', 'models.pageTitle'), 'Model Hub');
  assert.equal(dicts.translateMessage('zh-CN', 'models.pageTitle'), '模型中心');
});

test('ADV-13A-01 & ADV-P2-02: CommandPalette pure filtering covers /admin/models and contains zero dead /chat targets', () => {
  const paletteUtilsSrc = fs.readFileSync(path.join(ROOT, 'src/components/Layout/commandPaletteUtils.ts'), 'utf8');
  assert.ok(
    !paletteUtilsSrc.includes('@mui/material') &&
      !paletteUtilsSrc.includes('react-router-dom') &&
      !paletteUtilsSrc.includes("'react'"),
    'commandPaletteUtils.ts must stay UI/router dependency-free'
  );

  const utils = loadTranspiledModule('src/components/Layout/commandPaletteUtils.ts');
  const all = utils.filterCommandItems(utils.COMMAND_PALETTE_ITEMS, '');
  assert.ok(all.length >= 12);
  assert.ok(all.some((item) => item.path === '/admin/models'));
  assert.ok(all.some((item) => item.path === '/workspace'));
  assert.ok(all.some((item) => item.path === '/chat'), 'Stage 14 activated live /chat route in CommandPalette');

  const byZh = utils.filterCommandItems(utils.COMMAND_PALETTE_ITEMS, '模型中心');
  assert.equal(byZh.length, 1);
  assert.equal(byZh[0].path, '/admin/models');

  const byEn = utils.filterCommandItems(utils.COMMAND_PALETTE_ITEMS, 'embedding rerank');
  assert.equal(byEn[0].path, '/admin/models');
});

test('GI-WO-110.03: modelUtils enforces blank-key preservation, clear_api_key, and safe extra_config JSON', () => {
  const modelUtils = loadTranspiledModule('src/services/modelUtils.ts');

  const preserved = modelUtils.buildModelUpdatePayload({
    name: 'Qwen Flash',
    category: 'llm',
    provider: 'DashScope',
    base_url: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    model_name: 'qwen-flash',
    api_key: '   ',
    clear_api_key: false,
    is_default: true,
    is_enabled: true,
    extra_config: { temperature: 0.2 },
  });
  assert.equal(Object.hasOwn(preserved, 'api_key'), false, 'blank api_key must omit api_key to preserve existing secret');
  assert.equal(preserved.clear_api_key, undefined);
  assert.equal(preserved.provider, 'dashscope');

  const cleared = modelUtils.buildModelUpdatePayload({
    name: 'Local Ollama',
    category: 'llm',
    provider: 'ollama',
    base_url: 'http://127.0.0.1:11434',
    model_name: 'qwen2.5:7b',
    api_key: 'sk-ignored-when-clear',
    clear_api_key: true,
    is_default: false,
    is_enabled: true,
    extra_config: {},
  });
  assert.equal(cleared.clear_api_key, true);
  assert.equal(Object.hasOwn(cleared, 'api_key'), false);

  const badExtra = modelUtils.sanitizeExtraConfigObject('{"api_key":"sk-leak"}');
  assert.equal(badExtra.ok, false);

  const goodExtra = modelUtils.sanitizeExtraConfigObject('{"temperature":0.2,"dimension":1024}');
  assert.equal(goodExtra.ok, true);
  assert.equal(goodExtra.value.dimension, 1024);

  const freezeErrMsg = modelUtils.formatModelErrorMessage(
    { response: { status: 503, data: { data: { error_code: 'WRITE_FROZEN' } } } },
    'fallback'
  );
  assert.ok(freezeErrMsg.includes('WRITE_FROZEN'));
});

test('BLOCKER-13A-02 client safety: modelService sends Bearer auth only and never imports api.ts or injects X-KB-ID', async () => {
  const serviceSrc = fs.readFileSync(path.join(ROOT, 'src/services/modelService.ts'), 'utf8');
  assert.ok(!serviceSrc.includes("from './api'"), 'modelService must NEVER import scoped api.ts client');
  assert.ok(!serviceSrc.includes('useGraphStore'), 'modelService must NEVER depend on workspace KB store');

  const requests = [];
  let reqHook = null;
  const fakeInstance = {
    interceptors: {
      request: {
        use: (onFulfilled) => { reqHook = onFulfilled; },
      },
      response: {
        use: () => {},
      },
    },
    get: async (url, config = {}) => {
      const finalCfg = reqHook ? reqHook({ url, method: 'get', headers: {}, ...config }) : { headers: {} };
      requests.push(finalCfg);
      return { data: { code: 200, message: 'ok', data: { items: [], total: 0 } } };
    },
    post: async (url, body, config = {}) => {
      const finalCfg = reqHook ? reqHook({ url, method: 'post', data: body, headers: {}, ...config }) : { headers: {} };
      requests.push(finalCfg);
      return { data: { code: 200, message: 'ok', data: { model_uid: 'mdl-1', test_status: 'success', latency_ms: 12 } } };
    },
    put: async () => ({ data: { code: 200, message: 'ok', data: {} } }),
    delete: async () => ({ data: { code: 200, message: 'ok', data: {} } }),
  };

  const svcMod = loadTranspiledModule('src/services/modelService.ts', (req) => {
    if (req === 'axios') {
      return {
        __esModule: true,
        default: { create: () => fakeInstance },
        AxiosError: Error,
      };
    }
    if (req.endsWith('apiBase')) {
      return { API_BASE_URL: 'http://127.0.0.1:8081' };
    }
    if (req.endsWith('adminAuth')) {
      return {
        getAdminToken: () => 'tok-global-admin',
        getAdminSessionEpoch: () => 5,
        clearAdminSession: () => {},
      };
    }
    return undefined;
  });

  await svcMod.modelService.listModels('llm');
  await svcMod.modelService.testModelConnection('mdl-1');
  assert.equal(requests.length, 2);
  for (const r of requests) {
    assert.equal(r.headers.Authorization, 'Bearer tok-global-admin');
    assert.equal(r.headers['X-KB-ID'], undefined);
    assert.equal(r.headers['X-Tenant-ID'], undefined);
    assert.equal(r.headers['X-Project-ID'], undefined);
  }
});

test('ADV-13A-03 & Zero-CDN Hygiene: local icons present and zero Google Fonts / vite.svg across frontend assets', () => {
  const html = fs.readFileSync(path.join(ROOT, 'index.html'), 'utf8');
  assert.ok(html.includes('href="/favicon.svg"'));
  assert.ok(html.includes('href="/icon.png"'));
  assert.ok(!html.includes('/vite.svg'));
  assert.ok(!html.includes('fonts.googleapis.com'));
  assert.ok(!html.includes('<title>frontend</title>'));

  assert.ok(fs.existsSync(path.join(ROOT, 'public/favicon.svg')));
  assert.ok(fs.existsSync(path.join(ROOT, 'public/icon.png')));

  const srcFiles = walkFiles(path.join(ROOT, 'src'));
  for (const file of srcFiles) {
    const content = fs.readFileSync(file, 'utf8');
    const rel = path.relative(ROOT, file);
    assert.ok(!content.includes('fonts.googleapis.com'), `${rel} contains fonts.googleapis.com`);
    assert.ok(!content.includes('fonts.gstatic.com'), `${rel} contains fonts.gstatic.com`);
    assert.ok(!content.includes('Work Sans'), `${rel} contains Work Sans`);
    assert.ok(!content.includes('Space Grotesk'), `${rel} contains Space Grotesk`);
  }
});
