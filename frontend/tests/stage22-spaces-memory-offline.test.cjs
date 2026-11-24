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

test('stage22CollaborationUtils is pure TS & service is Bearer-only unscoped', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/stage22CollaborationUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'stage22CollaborationUtils.ts must stay framework-free pure TS'
  );

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/stage22CollaborationService.ts'), 'utf8');
  assert.ok(!svcSrc.includes("from './api'") && !svcSrc.includes('X-KB-ID'), 'stage22CollaborationService must remain unscoped');
});

test('invite masking/validation, memory grouping, privacy copy & copy-once warning', () => {
  const utils = loadTranspiledModule('src/services/stage22CollaborationUtils.ts');

  assert.equal(utils.maskInvitePrefix('gi_inv_1234567890abcdef'), 'gi_inv_1234567••••');
  assert.equal(utils.validateInviteRedeemCode('gi_inv_abcdef123456'), null);
  assert.ok(utils.validateInviteRedeemCode('bad_code') !== null);
  assert.equal(utils.buildMemoryExportFilename(), 'graphinsight-memories.json');

  const grouped = utils.groupMemoriesByCategory([
    { category: 'preference', title: 'A' },
    { category: 'workflow', title: 'B' },
  ]);
  assert.equal(grouped.preference.length, 1);
  assert.equal(grouped.workflow.length, 1);

  const spacesSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Spaces/SharedSpacesPage.tsx'), 'utf8');
  assert.ok(spacesSrc.includes('请立即复制邀请码，关闭后将无法再次查看'));

  const memSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Profile/MemoryCenterPage.tsx'), 'utf8');
  assert.ok(memSrc.includes('个人长期记忆仅归属于当前登录账号'));
});

test('App routes, AdminLayout navigation & i18n keys wired for Stage 22', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="spaces"'));
  assert.ok(appSrc.includes('path="memories"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/spaces'));
  assert.ok(layoutSrc.includes('/admin/memories'));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes('nav.item.spaces'));
  assert.ok(dictSrc.includes('nav.item.memories'));
});
