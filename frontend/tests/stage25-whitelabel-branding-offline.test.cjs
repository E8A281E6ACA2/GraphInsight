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

test('brandingUtils is pure TypeScript without React or MUI imports', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/brandingUtils.ts'), 'utf8');
  assert.doesNotMatch(src, /from\s+['"]react['"]/);
  assert.doesNotMatch(src, /from\s+['"]@mui\//);

  const utils = loadTsModule('src/services/brandingUtils.ts');
  assert.equal(utils.normalizeHexColor('#1b7f79'), '#1B7F79');
  assert.equal(utils.normalizeHexColor('javascript:alert(1)', '#0F5132'), '#0F5132');

  const vars = utils.buildBrandingCssVars({ primary_color: '#112233', accent_color: 'bad' });
  assert.equal(vars['--gi-brand-primary'], '#112233');
  assert.equal(vars['--gi-brand-accent'], '#2563EB');

  assert.equal(utils.validateBrandUploadFile('favicon', { type: 'image/png', size: 200 * 1024 }) !== null, true);
  assert.equal(utils.validateBrandUploadFile('logo', { type: 'text/html', size: 1024 }) !== null, true);
  assert.equal(utils.validateBrandUploadFile('logo', { type: 'image/svg+xml', size: 4096 }), null);
  assert.equal(utils.resolveBrandAssetUrl('', '/icon.png'), '/icon.png');
  assert.equal(utils.resolveBrandAssetUrl('/api/v1/public/branding/assets/logo', '/icon.png'), '/api/v1/public/branding/assets/logo');
});

test('brandingService is strictly unscoped and does not import api.ts or X-KB-ID', () => {
  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/brandingService.ts'), 'utf8');
  assert.doesNotMatch(svcSrc, /from\s+['"]\.\/api['"]/);
  assert.doesNotMatch(svcSrc, /X-KB-ID/i);
  assert.match(svcSrc, /\/api\/v1\/public\/branding/);
  assert.match(svcSrc, /\/api\/v1\/admin\/branding/);
});

test('Stage 25 dynamic branding inheritance and navigation are wired across App, layouts, TopBar, and EmbedChatWidget', () => {
  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.match(appSrc, /BrandingProvider/);
  assert.match(appSrc, /path="branding"/);

  const adminLayoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.match(adminLayoutSrc, /useBranding/);
  assert.match(adminLayoutSrc, /nav\.item\.branding/);
  assert.match(adminLayoutSrc, /\/admin\/branding/);

  const authLayoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminAuthLayout.tsx'), 'utf8');
  assert.match(authLayoutSrc, /useBranding/);
  assert.match(authLayoutSrc, /branding\.login_heading/);
  assert.match(authLayoutSrc, /branding\.login_hero_url/);

  const topBarSrc = fs.readFileSync(path.join(ROOT, 'src/components/Layout/TopBar.tsx'), 'utf8');
  assert.match(topBarSrc, /useBranding/);
  assert.match(topBarSrc, /branding\.brand_name/);

  const embedSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Embed/EmbedChatWidget.tsx'), 'utf8');
  assert.match(embedSrc, /useBranding/);
  assert.match(embedSrc, /branding\.hide_powered_by/);
  assert.match(embedSrc, /branding\.primary_color/);

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.match(dictSrc, /'nav\.item\.branding':\s*'品牌外观'/);
  assert.match(dictSrc, /'nav\.item\.branding':\s*'Branding'/);
  assert.doesNotMatch(dictSrc, /weknora/i);
});
