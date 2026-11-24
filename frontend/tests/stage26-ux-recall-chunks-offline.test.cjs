const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.resolve(__dirname, '..');

function loadTsModule(relPath) {
  const fullPath = path.join(ROOT, relPath);
  const src = fs.readFileSync(fullPath, 'utf8');
  const transpiled = ts.transpileModule(src, {
    compilerOptions: {
      module: ts.ModuleKind.CommonJS,
      target: ts.ScriptTarget.ES2022,
      esModuleInterop: true,
    },
  });
  const mod = { exports: {} };
  const fn = new Function('require', 'module', 'exports', transpiled.outputText);
  fn(require, mod, mod.exports);
  return mod.exports;
}

test('stage26UxRecallUtils is pure TypeScript and resolves dual-mode navigation, onboarding, recall scores, and chunk validation', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/stage26UxRecallUtils.ts'), 'utf8');
  assert.doesNotMatch(src, /from\s+['"]react['"]/);
  assert.doesNotMatch(src, /from\s+['"]@mui\//);
  assert.doesNotMatch(src, /from\s+['"]react-router-dom['"]/);

  const utils = loadTsModule('src/services/stage26UxRecallUtils.ts');

  assert.equal(utils.resolveNavModeForPath('/workspace'), 'workspace');
  assert.equal(utils.resolveNavModeForPath('/chat'), 'workspace');
  assert.equal(utils.resolveNavModeForPath('/admin/knowledge-base'), 'workspace');
  assert.equal(utils.resolveNavModeForPath('/admin/wiki'), 'workspace');
  assert.equal(utils.resolveNavModeForPath('/admin/models'), 'admin');
  assert.equal(utils.resolveNavModeForPath('/admin/license'), 'admin');
  assert.equal(utils.resolveNavModeForPath('/admin/branding'), 'admin');
  assert.equal(utils.resolveNavModeForPath('/admin/rbac'), 'admin');

  const steps = utils.buildOnboardingSteps({
    hasModels: true,
    hasDocs: false,
    hasSessions: true,
    modelCount: 2,
    docCount: 0,
    sessionCount: 4,
  });
  assert.equal(steps.length, 3);
  assert.equal(steps[0].completed, true);
  assert.equal(steps[1].completed, false);
  assert.equal(steps[2].completed, true);

  assert.equal(utils.formatRecallScore(null), '-');
  assert.equal(utils.formatRecallScore(undefined), '-');
  assert.equal(utils.formatRecallScore(0.87654), '0.877');

  const hits = utils.normalizeRecallHits({
    runs: {
      vector: { items: [{ chunk_id: 'c-1', doc_id: 'd-1', doc_name: 'Arch.md', score: 0.91, content: 'Vector hit' }] },
      keyword: { items: [{ chunk_id: 'c-1', doc_id: 'd-1', score: 0.72, content: 'Vector hit' }] },
      graph: { items: [{ chunk_id: 'c-2', doc_id: 'd-2', title: 'RBAC.md', graph_score: 0.85, score: 0.85, text: 'Graph hit' }] },
    },
  });
  assert.equal(hits.length, 2);
  assert.equal(hits[0].chunkId, 'c-1');
  assert.equal(hits[0].vectorScore, 0.91);
  assert.equal(hits[0].bm25Score, 0.72);
  assert.equal(hits[1].graphScore, 0.85);

  assert.equal(utils.validateChunkOverrideInput({ overrideContent: '   ', isEnabled: true, qaHints: [] }).valid, false);
  assert.equal(utils.validateChunkOverrideInput({ overrideContent: '', isEnabled: false, qaHints: [] }).valid, true);
  assert.equal(utils.validateChunkOverrideInput({ overrideContent: 'a'.repeat(65 * 1024), isEnabled: true }).valid, false);
  const okCheck = utils.validateChunkOverrideInput({
    overrideContent: 'Clean text',
    isEnabled: true,
    qaHints: [' Q1 ', 'Q1', 'Q2'],
  });
  assert.equal(okCheck.valid, true);
  assert.deepEqual(okCheck.normalizedHints, ['Q1', 'Q2']);
});

test('AdminLayout preserves all routes and nav.item keys with dual-mode switcher, and Dashboard/KB wire Stage 26 features', () => {
  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.match(layoutSrc, /resolveNavModeForPath/);
  assert.match(layoutSrc, /nav\.mode\.workspace/);
  assert.match(layoutSrc, /nav\.mode\.admin/);
  for (const requiredPath of [
    '/admin/dashboard', '/workspace', '/chat', '/admin/knowledge-base', '/admin/models',
    '/admin/parsers', '/admin/agents', '/admin/toolbox', '/admin/jobs', '/admin/qa-traces',
    '/admin/config', '/admin/developer', '/admin/integrations', '/admin/wiki', '/admin/artifacts',
    '/admin/automations', '/admin/spaces', '/admin/memories', '/admin/license', '/admin/branding',
    '/admin/monitor', '/admin/logs', '/admin/audit', '/admin/ops', '/admin/analytics',
    '/admin/rbac', '/admin/users',
  ]) {
    assert.ok(layoutSrc.includes(requiredPath), `AdminLayout missing preserved route ${requiredPath}`);
  }

  const dashSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/DashboardPage.tsx'), 'utf8');
  assert.match(dashSrc, /buildOnboardingSteps/);
  assert.match(dashSrc, /gi_onboarding_dismissed_v1/);

  const govSvcSrc = fs.readFileSync(path.join(ROOT, 'src/services/kbGovernanceService.ts'), 'utf8');
  assert.match(govSvcSrc, /\/api\/v1\/admin\/qa\/retrieval-diagnostics/);
  assert.match(govSvcSrc, /\/api\/documents\/\$\{encodeURIComponent\(docId\)\}\/chunks\/\$\{encodeURIComponent\(chunkId\)\}/);

  const kbSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/KnowledgeBasePage.tsx'), 'utf8');
  assert.match(kbSrc, /kbGov\.tab\.recallTest/);
  assert.match(kbSrc, /kbGov\.chunk\.saveOverride/);
  assert.match(kbSrc, /kbGov\.chunk\.resetOverride/);

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.doesNotMatch(dictSrc, /运维与检索/);
  assert.doesNotMatch(dictSrc, /weknora/i);
});
