const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const ts = require('typescript');

const ROOT = path.resolve(__dirname, '..');

function loadTranspiledModule(relPath, customRequire) {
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
  const localRequire = (req) => {
    if (customRequire) {
      const overridden = customRequire(req);
      if (overridden !== undefined) return overridden;
    }
    if (req.startsWith('.')) {
      const resolvedTs = path.resolve(path.dirname(absPath), `${req}.ts`);
      if (fs.existsSync(resolvedTs)) {
        return loadTranspiledModule(path.relative(ROOT, resolvedTs), customRequire);
      }
    }
    return require(req);
  };

  const fn = new Function('require', 'module', 'exports', '__filename', '__dirname', compiled);
  fn(localRequire, mod, mod.exports, absPath, path.dirname(absPath));
  return mod.exports;
}

test('ADV-18A-01: stage18StudioUtils has zero React/MUI/router imports & covers 11 sections', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/stage18StudioUtils.ts'), 'utf8');
  assert.ok(
    !src.includes("from 'react'") &&
      !src.includes('react-dom') &&
      !src.includes('@mui/') &&
      !src.includes('react-router-dom'),
    'stage18StudioUtils.ts must stay pure TS'
  );

  const utils = loadTranspiledModule('src/services/stage18StudioUtils.ts');
  assert.equal(utils.AGENT_EDITOR_SECTIONS.length, 11);
  assert.deepEqual(
    utils.AGENT_EDITOR_SECTIONS.map((s) => s.id),
    [
      'identity',
      'model',
      'prompts',
      'mode',
      'tools',
      'knowledge_bases',
      'web_search',
      'mcp_servers',
      'guardrails',
      'output',
      'preview',
    ]
  );

  // Clone preserves fields + unknown extra_config keys, clears builtin/uid
  const cloned = utils.buildClonedAgentDraft({
    id: 1,
    agent_uid: 'builtin-smart-react',
    name: '智能推理助手',
    description: 'desc',
    mode: 'react',
    is_builtin: true,
    is_enabled: true,
    model_uid: 'llm-1',
    system_prompt: 'sys',
    prompt_template: 'Q={{question}}',
    max_iterations: 6,
    temperature: 0.2,
    enabled_tools: ['search_kb', 'think'],
    kb_scope_ids: ['kb-1'],
    extra_config: { custom_flag: 'keep-me', web_search_enabled: true },
    created_at: '',
    updated_at: '',
  });
  assert.equal(cloned.agent_uid, undefined);
  assert.equal(cloned.is_builtin, undefined);
  assert.ok(cloned.name.includes('(副本)'));
  assert.equal(cloned.extra_config.custom_flag, 'keep-me');

  // mergeAgentExtraSections preserves unknown keys
  const merged = utils.mergeAgentExtraSections(
    { custom_flag: 'keep-me', legacy_num: 42 },
    { web_search_enabled: true, mcp_server_uids: ['srv-1', 'srv-1'], output_format: 'structured_json' }
  );
  assert.equal(merged.custom_flag, 'keep-me');
  assert.equal(merged.legacy_num, 42);
  assert.deepEqual(merged.mcp_server_uids, ['srv-1']);
  assert.equal(merged.output_format, 'structured_json');
});

test('ADV-18A-02: resolveScopeClearedApprovals resets pendingApproval immediately on session/KB/epoch switch', () => {
  const utils = loadTranspiledModule('src/services/stage18StudioUtils.ts');
  const pending = {
    server_uid: 'srv-1',
    tool_name: 'write_doc',
    arguments: { doc_id: 'd-1' },
    args_sha256: 'a'.repeat(64),
    session_uid: 'sess-a',
    principal_epoch: 3,
    kb_id: 'kb-a',
  };

  assert.deepEqual(
    utils.resolveScopeClearedApprovals(3, 3, 'sess-a', 'sess-a', pending, 'kb-a', 'kb-a'),
    pending
  );
  assert.equal(
    utils.resolveScopeClearedApprovals(3, 4, 'sess-a', 'sess-a', pending, 'kb-a', 'kb-a'),
    null
  );
  assert.equal(
    utils.resolveScopeClearedApprovals(3, 3, 'sess-a', 'sess-b', pending, 'kb-a', 'kb-a'),
    null
  );
  assert.equal(
    utils.resolveScopeClearedApprovals(3, 3, 'sess-a', 'sess-a', pending, 'kb-a', 'kb-b'),
    null
  );

  const steps = utils.parseReActFramesFromEvents([
    { step: 3, kind: 'answer', content: 'done' },
    { step: 1, kind: 'thought', content: 'first' },
    { step: 2, kind: 'approval_required', tool: 'mcp:srv-1:write_doc', content: 'wait' },
  ]);
  assert.deepEqual(
    steps.map((s) => s.step),
    [1, 2, 3]
  );
});

test('ADV-18A-05: validateParentChildAndParserConfig bounds & parser_profile preservation', () => {
  const utils = loadTranspiledModule('src/services/stage18StudioUtils.ts');
  assert.equal(
    utils.validateParentChildAndParserConfig({
      parentChildEnabled: true,
      parentChunkSize: 1200,
      childChunkSize: 320,
      childOverlap: 64,
      defaultParser: 'mineru',
      extensionParsers: { '.pdf': 'mineru', '.md': 'markitdown' },
    }).ok,
    true
  );
  // Invalid bounds
  assert.equal(
    utils.validateParentChildAndParserConfig({
      parentChildEnabled: true,
      parentChunkSize: 200,
      childChunkSize: 100,
      childOverlap: 10,
      extensionParsers: {},
    }).ok,
    false
  );
  assert.equal(
    utils.validateParentChildAndParserConfig({
      parentChildEnabled: true,
      parentChunkSize: 1000,
      childChunkSize: 1000,
      childOverlap: 10,
      extensionParsers: {},
    }).ok,
    false
  );
  assert.equal(
    utils.validateParentChildAndParserConfig({
      parentChildEnabled: false,
      parentChunkSize: 1200,
      childChunkSize: 320,
      childOverlap: 64,
      extensionParsers: { '.pdf': 'bad_exec' },
    }).ok,
    false
  );

  const merged = utils.buildMergedParserProfilePayload(
    { chunk_strategy: 'markdown', chunk_size: 512, chunk_overlap: 64 },
    {
      parentChildEnabled: true,
      parentChunkSize: 1200,
      childChunkSize: 320,
      childOverlap: 64,
      defaultParser: 'native',
      extensionParsers: { '.pdf': 'mineru' },
    },
    { custom_existing_key: 'keep' }
  );
  assert.equal(merged.chunk_strategy, 'markdown');
  assert.equal(merged.custom_existing_key, 'keep');
  assert.equal(merged.parent_child_enabled, true);
});

test('Stage 18 wiring, i18n completeness, ADV-18A-03/04 UI guards, and zero legacy CDN leaks', () => {
  const paletteUtils = loadTranspiledModule('src/components/Layout/commandPaletteUtils.ts');
  const all = paletteUtils.filterCommandItems(paletteUtils.COMMAND_PALETTE_ITEMS, '');
  assert.ok(all.some((item) => item.id === 'agents' && item.path === '/admin/agents'));
  assert.ok(all.some((item) => item.id === 'toolbox' && item.path === '/admin/toolbox'));

  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="agents"') && appSrc.includes('AgentStudioPage'));
  assert.ok(appSrc.includes('path="toolbox"') && appSrc.includes('ToolboxPage'));

  const layoutSrc = fs.readFileSync(path.join(ROOT, 'src/components/Admin/AdminLayout.tsx'), 'utf8');
  assert.ok(layoutSrc.includes('/admin/agents') && layoutSrc.includes('/admin/toolbox'));

  const agentStudioSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Agents/AgentStudioPage.tsx'), 'utf8');
  assert.ok(agentStudioSrc.includes('系统内置智能体不可删除') && agentStudioSrc.includes('buildClonedAgentDraft'));

  const toolboxSrc = fs.readFileSync(path.join(ROOT, 'src/pages/Admin/ToolboxPage.tsx'), 'utf8');
  assert.ok(toolboxSrc.includes('buildMCPAuthHeadersUpdatePayload') && toolboxSrc.includes('buildWebSearchUpdatePayload'));
  assert.ok(toolboxSrc.includes('webSearchService.testProvider'));

  const dictMod = loadTranspiledModule('src/i18n/dictionaries.ts');
  const zhKeys = Object.keys(dictMod.I18N_DICTIONARIES['zh-CN']).sort();
  const enKeys = Object.keys(dictMod.I18N_DICTIONARIES['en-US']).sort();
  assert.deepEqual(zhKeys, enKeys);

  // Zero Google Fonts / Work Sans / Space Grotesk / /vite.svg
  const indexHtml = fs.readFileSync(path.join(ROOT, 'index.html'), 'utf8');
  for (const forbidden of ['fonts.googleapis.com', 'Work Sans', 'Space Grotesk', '/vite.svg']) {
    assert.ok(!indexHtml.includes(forbidden), `index.html contains forbidden string ${forbidden}`);
  }
});
