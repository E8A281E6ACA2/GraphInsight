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

test('parserEngineUtils is pure TS & parserEngineService is unscoped Bearer-only', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/parserEngineUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'parserEngineUtils.ts must stay framework-free pure TS'
  );

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/parserEngineService.ts'), 'utf8');
  const forbiddenScopeHeader = 'X-' + 'KB-ID';
  assert.ok(!svcSrc.includes("from './api'") && !svcSrc.includes(forbiddenScopeHeader), 'parserEngineService must stay unscoped');
});

test('parser validation, mode metadata, defaults & markdown sanitization', () => {
  const utils = loadTranspiledModule('src/services/parserEngineUtils.ts');

  assert.equal(utils.getDeploymentModeMeta('local_self_hosted').label, '本地私有服务');
  assert.equal(utils.getProviderDefaults('mineru', 'local_self_hosted').endpoint_path, '/file_parse');
  assert.equal(utils.formatParserExtensions(['PDF', 'md']), 'pdf, md');
  assert.ok(!utils.sanitizeCompareMarkdown('<script>alert(1)</script># Heading').includes('<script>'));

  // Cloud API rejects loopback & link-local; local allows 127.0.0.1 but blocks 169.254
  assert.ok(utils.validateParserEngineForm({
    name: 'Cloud', provider: 'mineru', deployment_mode: 'cloud_api', base_url: 'http://127.0.0.1:8009', timeout_seconds: 60,
  }) !== null);
  assert.equal(utils.validateParserEngineForm({
    name: 'Local', provider: 'mineru', deployment_mode: 'local_self_hosted', base_url: 'http://127.0.0.1:8009', timeout_seconds: 60,
  }), null);
  assert.ok(utils.validateParserEngineForm({
    name: 'IMDS', provider: 'mineru', deployment_mode: 'local_self_hosted', base_url: 'http://169.254.169.254', timeout_seconds: 60,
  }) !== null);
});

test('App route, AdminLayout navigation & i18n keys wired for Stage 23', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="parsers"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/parsers'));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes('nav.item.parsers'));

  // Phase 2 Batch B: MarkItDown + PaddleOCR-VL defaults and availability helper
  const utils = loadTranspiledModule('src/services/parserEngineUtils.ts');
  assert.equal(utils.getProviderDefaults('paddleocr_vl', 'cloud_api').endpoint_path, '/layout-parsing');
  assert.equal(utils.getProviderDefaults('markitdown', 'builtin').endpoint_path, '');
  assert.equal(
    utils.getParserAvailability({ deployment_mode: 'local_self_hosted', is_enabled: true, last_health_status: 'healthy' }).available,
    true
  );
  assert.equal(
    utils.getParserAvailability({ deployment_mode: 'local_self_hosted', is_enabled: true, last_health_status: 'unreachable' }).label,
    '不可用'
  );
  assert.ok(utils.PARSER_MATRIX_PRESETS.some((p) => p.provider === 'markitdown'));
  assert.ok(utils.PARSER_MATRIX_PRESETS.some((p) => p.provider === 'paddleocr_vl' && p.deployment_mode === 'cloud_api'));
  assert.ok(utils.PARSER_MATRIX_PRESETS.some((p) => p.provider === 'paddleocr_vl' && p.deployment_mode === 'local_self_hosted'));
});
