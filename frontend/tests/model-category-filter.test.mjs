import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import ts from 'typescript';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const modelUtilsPath = path.resolve(import.meta.dirname, '../src/services/modelUtils.ts');
const source = fs.readFileSync(modelUtilsPath, 'utf8');
const transpiled = ts.transpileModule(source, {
  compilerOptions: {
    module: ts.ModuleKind.CommonJS,
    target: ts.ScriptTarget.ES2020,
    esModuleInterop: true,
  },
}).outputText;

const mod = { exports: {} };
const fn = new Function('exports', 'module', 'require', transpiled);
fn(mod.exports, mod, require);

const {
  inferModelCategory,
  doesModelMatchCategory,
  filterAvailableModelsByCategory,
  formatModelCategoryTag,
} = mod.exports;

const mixedDashScopeCatalog = [
  'qwen-flash-2025-07-28',
  'kimi/kimi-k3.1-pro',
  'kimi/kimi-k3.1-pro-highspeed',
  'MiniMax/MiniMax-M3.1-Flash',
  'xiaomi/mimo-v2.6-pro-ultraspeed',
  'cmaas-glm-5.3',
  'qwen-audio-3.1-realtime-flash',
  'paraformer-v2',
  'text-embedding-v4',
  'text-embedding-v3',
  'BAAI/bge-m3',
  'nomic-embed-text:latest',
  'gte-rerank-v2',
  'BAAI/bge-reranker-v2-m3',
  'qwen-vl-max',
  'qwen2.5-vl-72b-instruct',
  'qwen3-omni-flash',
  'wanx-v1',
];

// 1. Verify category inference on real provider catalog IDs
assert.equal(inferModelCategory('qwen-flash-2025-07-28'), 'llm');
assert.equal(inferModelCategory('kimi/kimi-k3.1-pro'), 'llm');
assert.equal(inferModelCategory('MiniMax/MiniMax-M3.1-Flash'), 'llm');
assert.equal(inferModelCategory('text-embedding-v4'), 'embedding');
assert.equal(inferModelCategory('BAAI/bge-m3'), 'embedding');
assert.equal(inferModelCategory('gte-rerank-v2'), 'rerank');
assert.equal(inferModelCategory('BAAI/bge-reranker-v2-m3'), 'rerank');
assert.equal(inferModelCategory('qwen-vl-max'), 'vlm');
assert.equal(inferModelCategory('qwen3-omni-flash'), 'vlm');
assert.equal(inferModelCategory('qwen-audio-3.1-realtime-flash'), 'asr');
assert.equal(inferModelCategory('paraformer-v2'), 'asr');
assert.equal(inferModelCategory('wanx-v1'), 'other');

assert.equal(formatModelCategoryTag('embedding'), 'Embedding');
assert.equal(doesModelMatchCategory('text-embedding-v4', 'embedding'), true);
assert.equal(doesModelMatchCategory('qwen-audio-3.1-realtime-flash', 'embedding'), false);

// 2. Filtering embedding models keeps only embedding models when onlyMatched=true
const embRes = filterAvailableModelsByCategory(mixedDashScopeCatalog, 'embedding', {
  onlyMatched: true,
});
assert.deepEqual(embRes.filtered, [
  'text-embedding-v4',
  'text-embedding-v3',
  'BAAI/bge-m3',
  'nomic-embed-text:latest',
]);
assert.equal(embRes.matchedCount, 4);
assert.equal(embRes.totalCount, mixedDashScopeCatalog.length);

// 3. Filtering LLM models excludes embedding, rerank, vlm, asr, and image-gen ('other')
const llmRes = filterAvailableModelsByCategory(mixedDashScopeCatalog, 'llm', {
  onlyMatched: true,
});
assert.deepEqual(llmRes.filtered, [
  'qwen-flash-2025-07-28',
  'kimi/kimi-k3.1-pro',
  'kimi/kimi-k3.1-pro-highspeed',
  'MiniMax/MiniMax-M3.1-Flash',
  'xiaomi/mimo-v2.6-pro-ultraspeed',
  'cmaas-glm-5.3',
]);
assert.equal(llmRes.matchedCount, 6);

// 4. Toggling onlyMatched=false returns all unique models while preserving matchedCount & search
const allWithSearch = filterAvailableModelsByCategory(
  [...mixedDashScopeCatalog, 'qwen-vl-max'],
  'llm',
  { onlyMatched: false, search: 'vl' }
);
assert.deepEqual(allWithSearch.filtered, ['qwen-vl-max', 'qwen2.5-vl-72b-instruct']);
assert.equal(allWithSearch.matchedCount, 6);
assert.equal(allWithSearch.totalCount, mixedDashScopeCatalog.length);

console.log('model-category-filter tests passed:', {
  totalCatalog: mixedDashScopeCatalog.length,
  llmMatched: llmRes.matchedCount,
  embeddingMatched: embRes.matchedCount,
});
