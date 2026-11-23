export type ChatMessageRole = 'user' | 'assistant' | 'system';

export interface ChatCitationItem {
  id: string;
  title: string;
  snippet: string;
  location?: string;
  doc_id?: string;
  entity_names?: string[];
  retrieval_score?: number;
  confidence?: number;
  confidence_level?: string;
}

export interface ChatSessionItem {
  id?: number;
  session_uid: string;
  owner_user_id: number;
  title: string;
  kb_id?: string | null;
  kb_ids: string[];
  model_uid?: string | null;
  pinned: boolean;
  archived: boolean;
  message_count: number;
  last_generation_id?: string | null;
  created_at: string;
  updated_at: string;
}

export interface ChatMessageItem {
  id?: number;
  message_uid: string;
  session_id?: number;
  session_uid?: string;
  owner_user_id?: number;
  seq: number;
  role: ChatMessageRole;
  content: string;
  generation_id?: string | null;
  citations: ChatCitationItem[];
  graph_entities: string[];
  mention_doc_ids: string[];
  created_at: string;
  optimistic?: boolean;
}

export interface ParsedMentionTrigger {
  active: boolean;
  mode: 'all' | 'kb' | 'doc';
  query: string;
  replaceStart: number;
  replaceEnd: number;
}

export interface ExtractedCitationEntities {
  entityNames: string[];
  chunkIds: string[];
  citations: ChatCitationItem[];
}

export function parseMentionQuery(input: string, cursorPos?: number): ParsedMentionTrigger {
  const safeInput = typeof input === 'string' ? input : '';
  const end =
    typeof cursorPos === 'number' && Number.isFinite(cursorPos)
      ? Math.max(0, Math.min(safeInput.length, cursorPos))
      : safeInput.length;
  const beforeCursor = safeInput.slice(0, end);
  const match = /(^|[\s\u3000(（\[【])@(kb:|doc:)?([^\s@]*)$/i.exec(beforeCursor);
  if (!match) {
    return { active: false, mode: 'all', query: '', replaceStart: end, replaceEnd: end };
  }
  const leadingLen = match[1] ? match[1].length : 0;
  const replaceStart = match.index + leadingLen;
  const prefix = (match[2] || '').toLowerCase();
  const mode: 'all' | 'kb' | 'doc' =
    prefix === 'kb:' ? 'kb' : prefix === 'doc:' ? 'doc' : 'all';
  return {
    active: true,
    mode,
    query: (match[3] || '').trim(),
    replaceStart,
    replaceEnd: end,
  };
}

export function applyMentionReplacement(
  input: string,
  trigger: ParsedMentionTrigger,
  tokenLabel: string
): string {
  const safeInput = typeof input === 'string' ? input : '';
  const cleanToken = tokenLabel.trim();
  if (!trigger.active || !cleanToken) {
    return safeInput;
  }
  const before = safeInput.slice(0, trigger.replaceStart);
  const after = safeInput.slice(trigger.replaceEnd);
  const spacer = after.startsWith(' ') || after.length === 0 ? '' : ' ';
  const trailingSpace = after.length === 0 ? ' ' : '';
  return `${before}${cleanToken}${spacer}${trailingSpace}${after}`;
}

export function normalizeChatCitation(raw: Record<string, unknown>, fallbackIdx = 0): ChatCitationItem {
  const idRaw = raw.id ?? raw.chunk_id ?? `cit-${fallbackIdx + 1}`;
  const titleRaw = raw.title ?? raw.doc_name ?? raw.source ?? `Evidence ${fallbackIdx + 1}`;
  const snippetRaw = raw.snippet ?? raw.content ?? raw.text ?? '';
  const locationRaw = raw.location ?? raw.doc_path ?? undefined;
  const docIdRaw = raw.doc_id ?? raw.document_id ?? undefined;
  const entitiesRaw = Array.isArray(raw.entity_names)
    ? raw.entity_names
    : Array.isArray(raw.entities)
      ? raw.entities
      : [];
  const entityNames = Array.from(
    new Set(
      entitiesRaw
        .map((item) => (typeof item === 'string' ? item.trim() : ''))
        .filter(Boolean)
    )
  );
  return {
    id: String(idRaw),
    title: String(titleRaw),
    snippet: String(snippetRaw),
    location: typeof locationRaw === 'string' && locationRaw.trim() ? locationRaw.trim() : undefined,
    doc_id: typeof docIdRaw === 'string' && docIdRaw.trim() ? docIdRaw.trim() : undefined,
    entity_names: entityNames,
    retrieval_score: typeof raw.retrieval_score === 'number' ? raw.retrieval_score : undefined,
    confidence: typeof raw.confidence === 'number' ? raw.confidence : undefined,
    confidence_level: typeof raw.confidence_level === 'string' ? raw.confidence_level : undefined,
  };
}

export function extractCitationEntities(
  markdownOrText: string,
  rawCitations: readonly Record<string, unknown>[] = [],
  evidenceManifest?: Record<string, unknown> | null
): ExtractedCitationEntities {
  const entityMap = new Map<string, string>();
  const addEntity = (raw: unknown) => {
    if (typeof raw !== 'string') return;
    const clean = raw.trim();
    if (!clean || clean.length > 120) return;
    const key = clean.toLowerCase();
    if (!entityMap.has(key)) {
      entityMap.set(key, clean);
    }
  };

  const citations = rawCitations.map((item, idx) => normalizeChatCitation(item, idx));
  const chunkIdSet = new Set<string>();
  for (const cit of citations) {
    if (cit.id.trim()) chunkIdSet.add(cit.id.trim());
    for (const ent of cit.entity_names || []) {
      addEntity(ent);
    }
  }

  if (evidenceManifest && typeof evidenceManifest === 'object') {
    const manifestEntities =
      (Array.isArray(evidenceManifest.graph_entities) && evidenceManifest.graph_entities) ||
      (Array.isArray(evidenceManifest.entity_names) && evidenceManifest.entity_names) ||
      (Array.isArray(evidenceManifest.entities) && evidenceManifest.entities) ||
      [];
    for (const ent of manifestEntities) {
      if (typeof ent === 'string') {
        addEntity(ent);
      } else if (ent && typeof ent === 'object' && typeof (ent as Record<string, unknown>).name === 'string') {
        addEntity((ent as Record<string, unknown>).name);
      }
    }
    if (Array.isArray(evidenceManifest.chunk_ids)) {
      for (const cid of evidenceManifest.chunk_ids) {
        if (typeof cid === 'string' && cid.trim()) {
          chunkIdSet.add(cid.trim());
        }
      }
    }
  }

  // Extract explicit [[Entity]] wiki-style tags if emitted in markdown
  const wikiEntityRegex = /\[\[([^\[\]\n]{2,80})\]\]/g;
  let match: RegExpExecArray | null;
  while ((match = wikiEntityRegex.exec(markdownOrText || '')) !== null) {
    addEntity(match[1]);
  }

  return {
    entityNames: Array.from(entityMap.values()),
    chunkIds: Array.from(chunkIdSet),
    citations,
  };
}

export function normalizeChatMessage(raw: Record<string, unknown>): ChatMessageItem {
  const roleStr = String(raw.role || 'assistant').toLowerCase();
  const role: ChatMessageRole =
    roleStr === 'user' || roleStr === 'system' ? roleStr : 'assistant';
  const rawCitations = Array.isArray(raw.citations) ? raw.citations : [];
  const citations = rawCitations
    .filter((c): c is Record<string, unknown> => Boolean(c) && typeof c === 'object')
    .map((c, idx) => normalizeChatCitation(c, idx));

  const rawEntities = Array.isArray(raw.graph_entities) ? raw.graph_entities : [];
  const graphEntities = Array.from(
    new Set(
      rawEntities
        .map((e) =>
          typeof e === 'string'
            ? e.trim()
            : e && typeof e === 'object' && typeof (e as Record<string, unknown>).name === 'string'
              ? String((e as Record<string, unknown>).name).trim()
              : ''
        )
        .filter(Boolean)
    )
  );

  const rawMentions = Array.isArray(raw.mention_doc_ids) ? raw.mention_doc_ids : [];
  const mentionDocIds = Array.from(
    new Set(
      rawMentions
        .map((d) => (typeof d === 'string' ? d.trim() : ''))
        .filter(Boolean)
    )
  );

  return {
    id: typeof raw.id === 'number' ? raw.id : undefined,
    message_uid: String(raw.message_uid || ''),
    session_id: typeof raw.session_id === 'number' ? raw.session_id : undefined,
    session_uid: typeof raw.session_uid === 'string' ? raw.session_uid : undefined,
    owner_user_id: typeof raw.owner_user_id === 'number' ? raw.owner_user_id : undefined,
    seq: typeof raw.seq === 'number' ? raw.seq : 1,
    role,
    content: typeof raw.content === 'string' ? raw.content : '',
    generation_id: typeof raw.generation_id === 'string' ? raw.generation_id : null,
    citations,
    graph_entities: graphEntities,
    mention_doc_ids: mentionDocIds,
    created_at: typeof raw.created_at === 'string' ? raw.created_at : new Date().toISOString(),
    optimistic: Boolean(raw.optimistic),
  };
}

export function deduplicateChatMessages(
  existing: readonly ChatMessageItem[],
  incoming: readonly ChatMessageItem[]
): ChatMessageItem[] {
  const byKey = new Map<string, ChatMessageItem>();
  const genToKey = new Map<string, string>();
  const seqToKey = new Map<number, string>();

  const insert = (item: ChatMessageItem) => {
    const uid = item.message_uid.trim();
    const gen = item.generation_id?.trim() || '';
    const isPersisted = !item.optimistic && Boolean(uid) && !uid.startsWith('opt-');

    if (gen && genToKey.has(gen)) {
      const prevKey = genToKey.get(gen)!;
      const prev = byKey.get(prevKey);
      if (prev && (isPersisted || prev.optimistic)) {
        byKey.delete(prevKey);
        if (seqToKey.get(prev.seq) === prevKey) {
          seqToKey.delete(prev.seq);
        }
      }
    }

    if (isPersisted && seqToKey.has(item.seq)) {
      const prevKey = seqToKey.get(item.seq)!;
      const prev = byKey.get(prevKey);
      if (prev && prev.optimistic) {
        byKey.delete(prevKey);
      }
    }

    const key = uid || `seq:${item.seq}:${item.role}`;
    byKey.set(key, item);
    if (gen) genToKey.set(gen, key);
    if (isPersisted) seqToKey.set(item.seq, key);
  };

  for (const m of existing) insert(m);
  for (const m of incoming) insert(m);

  return Array.from(byKey.values()).sort((a, b) => {
    if (a.seq !== b.seq) return a.seq - b.seq;
    return a.created_at.localeCompare(b.created_at);
  });
}

export function formatChatSessionTitleFromPrompt(prompt: string): string {
  const compact = (prompt || '').replace(/\s+/g, ' ').trim();
  if (!compact) return '新对话';
  if (compact.length <= 36) return compact;
  return `${compact.slice(0, 35)}…`;
}
