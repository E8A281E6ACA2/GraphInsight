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

test('integrationsUtils has zero React/MUI/router imports & service is unscoped', () => {
  const utilsSrc = fs.readFileSync(path.join(ROOT, 'src/services/integrationsUtils.ts'), 'utf8');
  assert.ok(
    !utilsSrc.includes("from 'react'") &&
      !utilsSrc.includes('@mui/material') &&
      !utilsSrc.includes('react-router-dom'),
    'integrationsUtils.ts must stay framework-free pure TS'
  );

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/integrationsService.ts'), 'utf8');
  assert.ok(!svcSrc.includes("from './api'") && !svcSrc.includes("'X-KB-ID'") && !svcSrc.includes('"X-KB-ID"'), 'integrationsService must remain unscoped');
});

test('webhook URLs, MCP client snippets, CLI examples & channel form validation', () => {
  const utils = loadTranspiledModule('src/services/integrationsUtils.ts');

  assert.equal(
    utils.getWebhookCallbackUrl('https://gi.example.com/', 'feishu', 'imc-1'),
    'https://gi.example.com/api/v1/webhooks/im/feishu/imc-1'
  );

  const claudeCfg = utils.buildMCPClientConfigSnippet('claude_desktop', 'https://gi.example.com/');
  assert.ok(claudeCfg.includes('https://gi.example.com/api/v1/mcp'));
  assert.ok(claudeCfg.includes('gi_live_<your_key>'));

  const cliExamples = utils.buildCLICommandExamples('https://gi.example.com');
  assert.ok(Array.isArray(cliExamples) && cliExamples.length >= 4);
  assert.ok(cliExamples.every((ex) => !ex.command.includes('gi_live_111')));
  assert.ok(cliExamples.some((ex) => ex.command.includes('scripts/gi_cli.py') && ex.command.includes('$GI_API_KEY')));

  assert.equal(utils.validateChannelForm({ provider: 'slack', name: 'Support', kbIds: ['kb-1'] }).valid, true);
  assert.equal(utils.validateChannelForm({ provider: 'unknown', name: 'Support', kbIds: ['kb-1'] }).valid, false);
  assert.equal(utils.validateChannelForm({ provider: 'wecom', name: 'Support', kbIds: [] }).valid, false);

  assert.equal(utils.getProviderDisplayMeta('dingtalk').id, 'dingtalk');
  assert.equal(utils.maskSecretPreview('gi_whsec****1234'), 'gi_whsec****1234');
});

test('IntegrationsPage, App.tsx, AdminLayout.tsx & dictionaries.ts follow clean-room & wiring rules', () => {
  const pageSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/IntegrationsPage.tsx'), 'utf8');
  assert.ok(!pageSrc.includes('WeKnora') && !pageSrc.includes('localStorage') && !pageSrc.includes('sessionStorage'));

  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="integrations"'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('nav.item.integrations'));

  const dictSrc = fs.readFileSync(path.join(ROOT, 'src/i18n/dictionaries.ts'), 'utf8');
  assert.ok(dictSrc.includes("'nav.item.integrations': '外部接入'"));
  assert.ok(dictSrc.includes("'nav.item.integrations': 'Integrations'"));
});
