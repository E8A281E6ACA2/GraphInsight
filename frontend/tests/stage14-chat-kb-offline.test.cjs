const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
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

test('GI-WO-110.02 pure utils: zero React/MUI deps, @mention parsing, entity extraction & message dedup', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/chatSessionUtils.ts'), 'utf8');
  assert.ok(!src.includes('@mui/material') && !src.includes("from 'react'"));

  const utils = loadTranspiledModule('src/services/chatSessionUtils.ts');

  // @mention parsing
  const m1 = utils.parseMentionQuery('Explain @kb:finance', 19);
  assert.equal(m1.active, true);
  assert.equal(m1.mode, 'kb');
  assert.equal(m1.query, 'finance');

  const m2 = utils.parseMentionQuery('Summarize @doc:rep', 18);
  assert.equal(m2.active, true);
  assert.equal(m2.mode, 'doc');
  assert.equal(m2.query, 'rep');

  const mEmail = utils.parseMentionQuery('Contact alice@example.com for details', 25);
  assert.equal(mEmail.active, false, 'email @ must not trigger mention picker');

  const replaced = utils.applyMentionReplacement('Explain @kb:fin', utils.parseMentionQuery('Explain @kb:fin', 15), '@kb:kb-fin-01');
  assert.equal(replaced, 'Explain @kb:kb-fin-01 ');

  // Entity extraction deduplication across citations, manifest & [[Wiki]]
  const extracted = utils.extractCitationEntities(
    'See [[Neo4j]] and [[Milvus]] architecture.',
    [{ id: 'c-1', title: 'arch.md', snippet: 'text', entity_names: ['neo4j', 'GraphRAG'] }],
    { graph_entities: ['GRAPHRAG', 'Cypher'], chunk_ids: ['c-2'] }
  );
  assert.deepEqual(extracted.entityNames, ['neo4j', 'GraphRAG', 'Cypher', 'Milvus']);
  assert.deepEqual(extracted.chunkIds, ['c-1', 'c-2']);

  // Optimistic message replacement by generation_id & seq
  const opt = {
    message_uid: 'opt-1',
    seq: 2,
    role: 'assistant',
    content: 'draft',
    generation_id: 'gen-1',
    citations: [],
    graph_entities: [],
    mention_doc_ids: [],
    created_at: '2026-11-24T00:00:00Z',
    optimistic: true,
  };
  const persisted = {
    message_uid: 'cm-real-1',
    seq: 2,
    role: 'assistant',
    content: 'final answer',
    generation_id: 'gen-1',
    citations: [],
    graph_entities: ['Neo4j'],
    mention_doc_ids: [],
    created_at: '2026-11-24T00:00:01Z',
  };
  const merged = utils.deduplicateChatMessages([opt], [persisted]);
  assert.equal(merged.length, 1);
  assert.equal(merged[0].message_uid, 'cm-real-1');
  assert.equal(merged[0].content, 'final answer');

  assert.equal(utils.formatChatSessionTitleFromPrompt('   '), '新对话');
  assert.ok(utils.formatChatSessionTitleFromPrompt('A'.repeat(60)).endsWith('…'));
});

test('GI-WO-110.04 pure utils: chunking strategy validation, parser_profile roundtrip & badge mapping', () => {
  const src = fs.readFileSync(path.join(ROOT, 'src/services/kbGovernanceUtils.ts'), 'utf8');
  assert.ok(!src.includes('@mui/material') && !src.includes("from 'react'"));

  const gov = loadTranspiledModule('src/services/kbGovernanceUtils.ts');

  assert.equal(gov.validateChunkingConfig({ strategy: 'fixed', chunkSize: 512, chunkOverlap: 64 }).ok, true);
  assert.equal(gov.validateChunkingConfig({ strategy: 'fixed', chunkSize: 32, chunkOverlap: 0 }).ok, false);
  assert.equal(gov.validateChunkingConfig({ strategy: 'fixed', chunkSize: 128, chunkOverlap: 128 }).ok, false);
  assert.equal(gov.validateChunkingConfig({ strategy: 'regex', chunkSize: 256, chunkOverlap: 32, regexPattern: '[' }).ok, false);
  assert.equal(gov.validateChunkingConfig({ strategy: 'regex', chunkSize: 256, chunkOverlap: 32, regexPattern: '.*' }).ok, false);
  assert.equal(gov.validateChunkingConfig({ strategy: 'regex', chunkSize: 256, chunkOverlap: 32, regexPattern: '---+' }).ok, true);

  const oversized = 'x'.repeat(256 * 1024 + 10);
  assert.equal(gov.validatePreviewInput(oversized, { strategy: 'fixed', chunkSize: 512, chunkOverlap: 64 }).ok, false);

  const profile = gov.buildParserProfilePayload({ strategy: 'markdown', chunkSize: 1024, chunkOverlap: 128 });
  const parsed = gov.parseParserProfileConfig(profile);
  assert.deepEqual(parsed, { strategy: 'markdown', chunkSize: 1024, chunkOverlap: 128, regexPattern: '' });

  assert.equal(gov.mapProjectionStatusBadge('indexed').color, 'success');
  assert.equal(gov.mapProjectionStatusBadge('pending').color, 'warning');
  assert.equal(gov.mapProjectionStatusBadge('stale').color, 'error');
});

test('ADV-14A-01 & i18n: /chat route active in CommandPalette, App.tsx, TopBar, AdminLayout, and zh-CN/en-US complete', () => {
  const paletteUtils = loadTranspiledModule('src/components/Layout/commandPaletteUtils.ts');
  const all = paletteUtils.filterCommandItems(paletteUtils.COMMAND_PALETTE_ITEMS, '');
  const chatItem = all.find((item) => item.id === 'chat');
  assert.ok(chatItem, 'CommandPalette must contain live chat item');
  assert.equal(chatItem.path, '/chat');

  const appSrc = fs.readFileSync(path.join(ROOT, 'src/App.tsx'), 'utf8');
  assert.ok(appSrc.includes('path="/chat"') && appSrc.includes('ChatWorkbenchPage'));

  const svcSrc = fs.readFileSync(path.join(ROOT, 'src/services/chatSessionService.ts'), 'utf8');
  assert.ok(svcSrc.includes('createGenerationSessionCoordinator'));

  const dictMod = loadTranspiledModule('src/i18n/dictionaries.ts');
  const zhKeys = Object.keys(dictMod.I18N_DICTIONARIES['zh-CN']).sort();
  const enKeys = Object.keys(dictMod.I18N_DICTIONARIES['en-US']).sort();
  assert.deepEqual(zhKeys, enKeys);
  assert.ok(zhKeys.includes('nav.item.chat'));
  assert.ok(zhKeys.includes('chat.citationDrawerTitle'));
  assert.ok(zhKeys.includes('kbGov.tab.chunkingStrategy'));
});
