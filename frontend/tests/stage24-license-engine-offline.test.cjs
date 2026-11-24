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

test('licenseUtils is pure TS & licenseService is unscoped Bearer-only', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/licenseUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'licenseUtils.ts must stay framework-free pure TS'
  );

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/licenseService.ts'), 'utf8');
  const forbiddenScopeHeader = 'X-' + 'KB-ID';
  assert.ok(!svcSrc.includes("from './api'") && !svcSrc.includes(forbiddenScopeHeader), 'licenseService must stay unscoped');
});

test('license badge, quota percent, token validation & features summary', () => {
  const utils = loadTranspiledModule('src/services/licenseUtils.ts');

  assert.equal(utils.parseLicenseStatusBadge('active').color, 'success');
  assert.equal(utils.parseLicenseStatusBadge('grace_readonly').color, 'warning');
  assert.equal(utils.parseLicenseStatusBadge('expired').color, 'error');
  assert.equal(utils.computeQuotaUsagePercent(25, 50), 50);
  assert.equal(utils.computeQuotaUsagePercent(10, 0), 0);

  assert.equal(utils.validateLicenseTokenFormat('GI1.eyJsaWNlbnNlX2lkIjoiMSJ9.abcdef1234567890abcdef'), null);
  assert.ok(utils.validateLicenseTokenFormat('bad_token') !== null);

  const summary = utils.getEditionFeaturesSummary({ white_label: true, mcp_server: true });
  assert.ok(summary.some((item) => item.key === 'white_label' && item.enabled === true));
});

test('App route, AdminLayout navigation & i18n keys wired for Stage 24', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="license"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/license'));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes('nav.item.license'));
});
