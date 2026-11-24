export type AgentMode = 'fast_qa' | 'react' | 'graph_analyst' | 'wiki_qa' | 'custom';

export const ALLOWED_AGENT_TOOLS = [
  'search_kb',
  'read_doc',
  'list_docs',
  'query_graph',
  'nl2cypher',
  'web_search',
  'think',
  'plan',
  'ask_user',
  'review_history',
] as const;

export type AgentToolName = (typeof ALLOWED_AGENT_TOOLS)[number];

export interface AgentToolDescriptor {
  name: AgentToolName;
  label: string;
  category: 'retrieval' | 'graph' | 'web' | 'reasoning';
  description: string;
  snapshotProtected: boolean;
}

export const AGENT_TOOL_DESCRIPTORS: Record<AgentToolName, AgentToolDescriptor> = {
  search_kb: {
    name: 'search_kb',
    label: '知识库检索',
    category: 'retrieval',
    description: '在 ReadSnapshot 保护下执行混合/向量/关键词知识库检索。',
    snapshotProtected: true,
  },
  read_doc: {
    name: 'read_doc',
    label: '文档精读',
    category: 'retrieval',
    description: '在 ReadSnapshot 保护下读取指定已发布文档的正文切片。',
    snapshotProtected: true,
  },
  list_docs: {
    name: 'list_docs',
    label: '文档目录',
    category: 'retrieval',
    description: '列出当前 ReadSnapshot 授权范围内未删除的文档清单。',
    snapshotProtected: true,
  },
  query_graph: {
    name: 'query_graph',
    label: '图谱查询',
    category: 'graph',
    description: '在 KB 命名空间隔离下执行只读知识图谱查询。',
    snapshotProtected: true,
  },
  nl2cypher: {
    name: 'nl2cypher',
    label: '自然语言转 Cypher',
    category: 'graph',
    description: '将自然语言问题转换为受控只读 Cypher 图查询。',
    snapshotProtected: true,
  },
  web_search: {
    name: 'web_search',
    label: '受控联网搜索',
    category: 'web',
    description: '调用经 SSRF 防护的公网搜索提供商补充最新信息。',
    snapshotProtected: false,
  },
  think: {
    name: 'think',
    label: '内部推演',
    category: 'reasoning',
    description: '记录结构化中间推理步骤，不产生外部副作用。',
    snapshotProtected: false,
  },
  plan: {
    name: 'plan',
    label: '任务分解',
    category: 'reasoning',
    description: '将复杂问题拆解为有序子目标列表。',
    snapshotProtected: false,
  },
  ask_user: {
    name: 'ask_user',
    label: '向用户澄清',
    category: 'reasoning',
    description: '请求用户补充关键限定条件并安全暂停推理循环。',
    snapshotProtected: false,
  },
  review_history: {
    name: 'review_history',
    label: '回顾历史对话',
    category: 'reasoning',
    description: '生成有界历史会话摘要以保持上下文一致性。',
    snapshotProtected: false,
  },
};

export interface AgentProfileItem {
  id: number;
  agent_uid: string;
  name: string;
  description: string;
  mode: AgentMode;
  is_builtin: boolean;
  is_enabled: boolean;
  model_uid?: string | null;
  system_prompt: string;
  prompt_template: string;
  max_iterations: number;
  temperature: number;
  enabled_tools: AgentToolName[];
  kb_scope_ids: string[];
  extra_config: Record<string, unknown>;
  created_at: string;
  updated_at: string;
}

export interface AgentProfileCreatePayload {
  agent_uid?: string;
  name: string;
  description?: string;
  mode: AgentMode;
  is_enabled?: boolean;
  model_uid?: string | null;
  system_prompt?: string;
  prompt_template?: string;
  max_iterations: number;
  temperature: number;
  enabled_tools: string[];
  kb_scope_ids?: string[];
  extra_config?: Record<string, unknown>;
}

export interface AgentProfileUpdatePayload {
  name?: string;
  description?: string;
  mode?: AgentMode;
  is_enabled?: boolean;
  model_uid?: string | null;
  system_prompt?: string;
  prompt_template?: string;
  max_iterations?: number;
  temperature?: number;
  enabled_tools?: string[];
  kb_scope_ids?: string[];
  extra_config?: Record<string, unknown>;
}

export function getAgentModeBadge(mode: string): { label: string; color: 'default' | 'primary' | 'secondary' | 'info' | 'success' } {
  switch (mode) {
    case 'fast_qa':
      return { label: '快速问答', color: 'info' };
    case 'react':
      return { label: 'ReAct 推理', color: 'primary' };
    case 'graph_analyst':
      return { label: '图谱分析', color: 'secondary' };
    case 'wiki_qa':
      return { label: '文档精读', color: 'success' };
    default:
      return { label: '自定义', color: 'default' };
  }
}

export function validateAgentProfileInput(input: {
  name: string;
  mode: string;
  max_iterations: number;
  temperature: number;
  enabled_tools: string[];
}): { ok: boolean; error?: string } {
  const name = (input.name || '').trim();
  if (!name || name.length > 128) {
    return { ok: false, error: '智能体名称长度需为 1~128 个字符' };
  }
  const validModes: readonly string[] = ['fast_qa', 'react', 'graph_analyst', 'wiki_qa', 'custom'];
  if (!validModes.includes((input.mode || '').trim())) {
    return { ok: false, error: '不支持的智能体推理模式' };
  }
  const maxIter = Number(input.max_iterations);
  if (!Number.isInteger(maxIter) || maxIter < 1 || maxIter > 12) {
    return { ok: false, error: 'max_iterations 必须为 1 到 12 的整数' };
  }
  const temp = Number(input.temperature);
  if (!Number.isFinite(temp) || temp < 0 || temp > 2) {
    return { ok: false, error: 'temperature 必须在 0.0 到 2.0 之间' };
  }
  if (!Array.isArray(input.enabled_tools) || input.enabled_tools.length === 0) {
    return { ok: false, error: '至少需要启用一个工具' };
  }
  const allowedSet = new Set<string>(ALLOWED_AGENT_TOOLS);
  for (const t of input.enabled_tools) {
    if (!allowedSet.has(String(t || '').trim())) {
      return { ok: false, error: `不支持的工具: ${t}` };
    }
  }
  return { ok: true };
}
