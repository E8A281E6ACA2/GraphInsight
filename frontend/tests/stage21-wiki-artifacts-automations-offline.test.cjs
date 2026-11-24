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

test('stage21WorkspaceUtils is pure TS & artifact sandbox strictly forbids script/origin flags', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/stage21WorkspaceUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'stage21WorkspaceUtils.ts must remain framework-free pure TS'
  );

  const pageSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Artifacts/ArtifactsCenterPage.tsx'), 'utf8');
  assert.ok(pageSrc.includes('sandbox=""'), 'ArtifactsCenterPage must render iframe with sandbox=""');
  const forbiddenFlagA = 'allow-' + 'scripts';
  const forbiddenFlagB = 'allow-' + 'same-origin';
  assert.ok(!pageSrc.includes(forbiddenFlagA) && !pageSrc.includes(forbiddenFlagB), 'ArtifactsCenterPage must never include allow-scripts or allow-same-origin');
  assert.ok(!utilsSrc.includes(forbiddenFlagA) && !utilsSrc.includes(forbiddenFlagB), 'stage21WorkspaceUtils must never include allow-scripts or allow-same-origin');
});

test('sandbox attrs, wiki stale status, cross-links & automation validation', () => {
  const utils = loadTranspiledModule('src/services/stage21WorkspaceUtils.ts');

  const attrs = utils.buildArtifactSandboxAttrs({ artifact_type: 'html', title: 'Report' });
  assert.equal(attrs.sandbox, '');
  assert.equal(attrs.referrerPolicy, 'no-referrer');
  assert.equal(attrs.title, 'Report');

  const cleanSummary = utils.sanitizeArtifactPreviewSummary('<div><script>alert(1)</script>Hello <b>World</b></div>');
  assert.equal(cleanSummary, 'Hello World');

  const stale = utils.detectWikiStaleStatus({ is_stale: true, stale_reason: 'doc deleted' });
  assert.equal(stale.isStale, true);
  assert.equal(stale.badgeTone, 'warning');
  assert.equal(stale.reason, 'doc deleted');

  const links = utils.buildWikiCrossLinks('See [[GraphInsight]] and [[RBAC]] plus [[GraphInsight]].');
  assert.deepEqual(links, ['GraphInsight', 'RBAC']);

  const freezeMeta = utils.formatAutomationStatusMeta('skipped_write_freeze');
  assert.equal(freezeMeta.color, 'warning');

  const errMsg = utils.validateAutomationForm({
    name: 'Job',
    kb_id: 'kb-1',
    prompt_template: 'Run',
    schedule_type: 'cron',
    schedule_expr: '',
  });
  assert.ok(errMsg && errMsg.includes('Cron'));
});

test('App routes, AdminLayout navigation & i18n keys wired for Stage 21', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="wiki"'));
  assert.ok(appSrc.includes('path="artifacts"'));
  assert.ok(appSrc.includes('path="automations"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/wiki'));
  assert.ok(layoutSrc.includes('/admin/artifacts'));
  assert.ok(layoutSrc.includes('/admin/automations'));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes('nav.item.wiki'));
  assert.ok(dictSrc.includes('nav.item.artifacts'));
  assert.ok(dictSrc.includes('nav.item.automations'));
});
