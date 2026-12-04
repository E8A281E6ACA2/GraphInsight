const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.resolve(__dirname, '..');

function loadTranspiledModule(relPath) {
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
  const fn = new Function('require', 'module', 'exports', '__filename', '__dirname', compiled);
  fn(require, mod, mod.exports, absPath, path.dirname(absPath));
  return mod.exports;
}

test('infraEngineUtils is pure TS & infraEngineService is unscoped Bearer-only', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/infraEngineUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'infraEngineUtils.ts must stay framework-free pure TS'
  );

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/infraEngineService.ts'), 'utf8');
  const forbiddenScopeHeader = 'X-' + 'KB-ID';
  assert.ok(!svcSrc.includes("from './api'") && !svcSrc.includes(forbiddenScopeHeader), 'infraEngineService must stay unscoped');
});

test('infraEngineUtils & Ollama helpers validate inputs cleanly', () => {
  const infra = loadTranspiledModule('src/services/infraEngineUtils.ts');
  assert.equal(infra.formatByteSize(0), '0 B');
  assert.equal(infra.formatByteSize(1024 * 1024), '1.00 MB');
  assert.equal(infra.getVectorHealthBadge('healthy').color, 'success');
  assert.equal(infra.getVectorHealthBadge('unreachable').color, 'error');
  assert.equal(infra.STORAGE_PROVIDER_CARDS.length, 4);

  assert.equal(
    infra.validateStorageEngineForm({ active_provider: 'minio', endpoint: 'http://127.0.0.1:9000', bucket: 'gi', prefix: '../bad' }) !== null,
    true
  );
  assert.equal(
    infra.validateStorageEngineForm({ active_provider: 's3', endpoint: 'https://s3.us-east-1.amazonaws.com', bucket: 'gi', prefix: 'docs/v1' }),
    null
  );

  const modelUtils = loadTranspiledModule('src/services/modelUtils.ts');
  assert.equal(modelUtils.inferOllamaModelCategory('nomic-embed-text:latest'), 'embedding');
  assert.equal(modelUtils.inferOllamaModelCategory('bge-reranker-v2-m3'), 'rerank');
  assert.equal(modelUtils.inferOllamaModelCategory('qwen2.5-vl:7b'), 'vlm');
  assert.equal(modelUtils.inferOllamaModelCategory('qwen2.5:7b'), 'llm');
  assert.equal(modelUtils.validateOllamaBaseUrl('http://127.0.0.1:11434'), null);
  assert.ok(modelUtils.validateOllamaBaseUrl('ftp://bad') !== null);
});

test('App routes, AdminLayout navigation, CommandPalette & i18n wired for Vector & Storage Engine', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="vector-engine"'));
  assert.ok(appSrc.includes('path="storage-engine"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/vector-engine'));
  assert.ok(layoutSrc.includes('/admin/storage-engine'));

  const navUtils = loadTranspiledModule('src/services/stage26UxRecallUtils.ts');
  assert.equal(navUtils.resolveNavModeForPath('/admin/vector-engine'), 'admin');
  assert.equal(navUtils.resolveNavModeForPath('/admin/storage-engine'), 'admin');

  const paletteUtils = loadTranspiledModule('src/components/Layout/commandPaletteUtils.ts');
  assert.ok(paletteUtils.COMMAND_PALETTE_ITEMS.some((i) => i.path === '/admin/vector-engine'));
  assert.ok(paletteUtils.COMMAND_PALETTE_ITEMS.some((i) => i.path === '/admin/storage-engine'));

  const dicts = loadTranspiledModule('src/i18n/dictionaries.ts');
  const zhKeys = Object.keys(dicts.I18N_DICTIONARIES['zh-CN']).sort();
  const enKeys = Object.keys(dicts.I18N_DICTIONARIES['en-US']).sort();
  assert.deepEqual(enKeys, zhKeys);
  assert.ok(dicts.I18N_DICTIONARIES['zh-CN']['nav.item.vectorEngine']);
  assert.ok(dicts.I18N_DICTIONARIES['zh-CN']['nav.item.storageEngine']);
});
