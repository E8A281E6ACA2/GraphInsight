export type ChunkStrategy = 'fixed' | 'paragraph' | 'markdown' | 'regex';

export interface ChunkingConfig {
  strategy: ChunkStrategy;
  chunkSize: number;
  chunkOverlap: number;
  regexPattern?: string;
}

export interface PreviewChunkItem {
  index: number;
  start_rune: number;
  end_rune: number;
  char_count: number;
  overlap_chars: number;
  text: string;
}

export interface ChunkPreviewResult {
  strategy: ChunkStrategy;
  chunk_size: number;
  chunk_overlap: number;
  total_chunks: number;
  chunks: PreviewChunkItem[];
}

export interface ProjectionStatusBadge {
  label: string;
  color: 'success' | 'warning' | 'error' | 'default';
}

export const CHUNK_STRATEGIES: readonly ChunkStrategy[] = [
  'fixed',
  'paragraph',
  'markdown',
  'regex',
];

export const CHUNK_SIZE_MIN = 64;
export const CHUNK_SIZE_MAX = 4096;
export const CHUNK_PREVIEW_MAX_BYTES = 256 * 1024;
export const CHUNK_REGEX_MAX_CHARS = 256;

export function validateChunkingConfig(cfg: ChunkingConfig): { ok: boolean; error?: string } {
  if (!CHUNK_STRATEGIES.includes(cfg.strategy)) {
    return { ok: false, error: 'Unsupported chunking strategy' };
  }
  if (
    !Number.isInteger(cfg.chunkSize) ||
    cfg.chunkSize < CHUNK_SIZE_MIN ||
    cfg.chunkSize > CHUNK_SIZE_MAX
  ) {
    return {
      ok: false,
      error: `Chunk size must be an integer between ${CHUNK_SIZE_MIN} and ${CHUNK_SIZE_MAX}`,
    };
  }
  if (
    !Number.isInteger(cfg.chunkOverlap) ||
    cfg.chunkOverlap < 0 ||
    cfg.chunkOverlap >= cfg.chunkSize
  ) {
    return {
      ok: false,
      error: 'Chunk overlap must satisfy 0 <= chunkOverlap < chunkSize',
    };
  }
  if (cfg.strategy === 'regex') {
    const pattern = (cfg.regexPattern || '').trim();
    if (!pattern) {
      return { ok: false, error: 'Regex pattern is required for regex strategy' };
    }
    if (pattern.length > CHUNK_REGEX_MAX_CHARS) {
      return {
        ok: false,
        error: `Regex pattern must be <= ${CHUNK_REGEX_MAX_CHARS} characters`,
      };
    }
    try {
      const re = new RegExp(pattern);
      if (re.test('')) {
        return { ok: false, error: 'Regex pattern must not match empty string' };
      }
    } catch {
      return { ok: false, error: 'Invalid regular expression syntax' };
    }
  }
  return { ok: true };
}

export function validatePreviewInput(
  text: string,
  cfg: ChunkingConfig
): { ok: boolean; error?: string } {
  const cfgCheck = validateChunkingConfig(cfg);
  if (!cfgCheck.ok) {
    return cfgCheck;
  }
  if (!text || !text.trim()) {
    return { ok: false, error: 'Sample text is required for chunk preview' };
  }
  const byteLen = new TextEncoder().encode(text).length;
  if (byteLen > CHUNK_PREVIEW_MAX_BYTES) {
    return { ok: false, error: 'Sample text exceeds 256 KB limit' };
  }
  return { ok: true };
}

export function buildParserProfilePayload(cfg: ChunkingConfig): Record<string, unknown> {
  const payload: Record<string, unknown> = {
    chunk_strategy: cfg.strategy,
    chunk_size: cfg.chunkSize,
    chunk_overlap: cfg.chunkOverlap,
  };
  if (cfg.strategy === 'regex' && cfg.regexPattern?.trim()) {
    payload.regex_pattern = cfg.regexPattern.trim();
  }
  return payload;
}

export function parseParserProfileConfig(
  profile?: Record<string, unknown> | null
): ChunkingConfig {
  const rawStrat = String(profile?.chunk_strategy || 'fixed').toLowerCase();
  const strategy: ChunkStrategy = (CHUNK_STRATEGIES as readonly string[]).includes(rawStrat)
    ? (rawStrat as ChunkStrategy)
    : 'fixed';
  const rawSize = Number(profile?.chunk_size);
  const chunkSize =
    Number.isInteger(rawSize) && rawSize >= CHUNK_SIZE_MIN && rawSize <= CHUNK_SIZE_MAX
      ? rawSize
      : 512;
  const rawOverlap = Number(profile?.chunk_overlap);
  const chunkOverlap =
    Number.isInteger(rawOverlap) && rawOverlap >= 0 && rawOverlap < chunkSize
      ? rawOverlap
      : Math.min(64, chunkSize - 1);
  const regexPattern =
    typeof profile?.regex_pattern === 'string' ? profile.regex_pattern : '';
  return {
    strategy,
    chunkSize,
    chunkOverlap,
    regexPattern,
  };
}

export function mapProjectionStatusBadge(
  status: string | null | undefined
): ProjectionStatusBadge {
  const normalized = (status || '').trim().toLowerCase();
  switch (normalized) {
    case 'indexed':
    case 'ready':
    case 'published':
      return { label: normalized, color: 'success' };
    case 'pending':
    case 'staging':
    case 'parsing':
    case 'cleaning':
      return { label: normalized, color: 'warning' };
    case 'stale':
    case 'failed':
    case 'retired':
    case 'deleted':
      return { label: normalized, color: 'error' };
    default:
      return { label: normalized || 'unknown', color: 'default' };
  }
}

export function computeRecycleRemainingLabel(remainingMs?: number | null): string {
  if (!remainingMs || remainingMs <= 0) return '< 1m';
  const totalMinutes = Math.max(1, Math.floor(remainingMs / 60000));
  const days = Math.floor(totalMinutes / (24 * 60));
  const hours = Math.floor((totalMinutes % (24 * 60)) / 60);
  const minutes = totalMinutes % 60;
  if (days > 0) return `${days}d ${hours}h`;
  if (hours > 0) return `${hours}h ${minutes}m`;
  return `${minutes}m`;
}
