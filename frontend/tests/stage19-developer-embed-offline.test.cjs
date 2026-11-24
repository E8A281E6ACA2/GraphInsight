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

test('developerPortalUtils has zero React/MUI/router imports', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/developerPortalUtils.ts'), 'utf8');
  assert.ok(
    !src.includes("from 'react'") &&
      !src.includes('@mui/material') &&
      !src.includes('react-router-dom'),
    'developerPortalUtils.ts must stay pure framework-free TS'
  );
});

test('B10 normalizeOriginClient and parseOriginClient match Go rules', () => {
  const utils = loadTranspiledModule('src/services/developerPortalUtils.ts');

  assert.equal(utils.normalizeOriginClient('https://Portal.Example.COM:443/'), 'https://portal.example.com');
  assert.equal(utils.normalizeOriginClient('http://localhost:80'), 'http://localhost');
  assert.equal(utils.normalizeOriginClient('https://[::1]:8443'), 'https://[::1]:8443');
  assert.equal(utils.normalizeOriginClient('https://[::1]/'), 'https://[::1]');

  const invalid = [
    '',
    '   ',
    '*',
    'https://*.example.com',
    'http://host:443',
    'https://host:80',
    'https://[::1',
    'https://::1',
    'https://example.com/app',
    'https://example.com//',
    'https://example.com?x=1',
    'https://example.com#frag',
    'https://user:pass@example.com',
    'javascript:alert(1)',
    'file:///etc/passwd',
    'example.com',
    'https://example.com:0',
    'https://example.com:65536',
  ];
  for (const raw of invalid) {
    assert.throws(() => utils.normalizeOriginClient(raw), `expected error for invalid origin: ${raw}`);
    assert.equal(utils.parseOriginClient(raw).valid, false);
  }
});

test('snippets, prefix masking, rate limit label, and playground path allowlist', () => {
  const utils = loadTranspiledModule('src/services/developerPortalUtils.ts');

  const iframe = utils.buildEmbedSnippet('ew-1', 'https://gi.example.com/', 'Test "Widget" <1>');
  assert.ok(iframe.includes('src="https://gi.example.com/embed/ew-1"'));
  assert.ok(!iframe.includes('<1>'), 'title attribute must escape HTML characters');

  const curl = utils.buildCurlSnippet({
    baseUrl: 'https://gi.example.com',
    method: 'POST',
    path: '/api/docqa',
    kbId: 'kb-alpha',
    body: { question: 'hi' },
    apiKeyPlaceholder: 'gi_live_secret_do_not_embed',
  });
  assert.ok(!curl.includes('gi_live_secret_do_not_embed'), 'curl snippet must never embed raw secret');
  assert.ok(curl.includes('${GRAPHINSIGHT_API_KEY}'));
  assert.ok(curl.includes('X-KB-ID: kb-alpha'));

  assert.equal(utils.maskKeyPrefix('gi_live_12345678'), 'gi_live_1234••••••••');
  assert.equal(utils.formatRateLimitLabel(120), '120 RPM');

  assert.equal(utils.validatePlaygroundPath('/api/docqa').valid, true);
  assert.equal(utils.validatePlaygroundPath('/api/health').valid, true);
  assert.equal(utils.validatePlaygroundPath('/api/v1/admin/users').valid, false);
  assert.equal(utils.validatePlaygroundPath('https://169.254.169.254/latest').valid, false);
});

test('DeveloperPortalPage enforces ADV-19A-02 copy-once warning and transient playground key', () => {
  const pageSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/DeveloperPortalPage.tsx'), 'utf8');
  assert.ok(pageSrc.includes('请立即复制此密钥，关闭后将无法再次查看'));
  assert.ok(!pageSrc.includes('localStorage') && !pageSrc.includes('sessionStorage'));

  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('/embed/:widgetUid'));
  assert.ok(appSrc.includes('path="developer"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes("nav.item.developer"));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes("'nav.item.developer': '开放平台'"));
  assert.ok(dictSrc.includes("'nav.item.developer': 'Developer Portal'"));
});
