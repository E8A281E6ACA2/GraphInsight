export type CommandPaletteCategory = 'workspace' | 'governance' | 'operations' | 'security';

export interface CommandPaletteItem {
  id: string;
  path: string;
  titleZh: string;
  titleEn: string;
  subtitleZh: string;
  subtitleEn: string;
  category: CommandPaletteCategory;
  keywords: readonly string[];
}

export const OPEN_COMMAND_PALETTE_EVENT = 'gi:open-command-palette';

// Stage 14 live routes (including /chat Multi-Session AI Workbench).
export const COMMAND_PALETTE_ITEMS: readonly CommandPaletteItem[] = [
  {
    id: 'workspace',
    path: '/workspace',
    titleZh: '图谱工作台',
    titleEn: 'Graph Workspace',
    subtitleZh: '2D/3D 知识图谱探索与问答工作台',
    subtitleEn: '2D/3D Knowledge Graph & Hybrid QA Workspace',
    category: 'workspace',
    keywords: ['workspace', 'graph', 'neo4j', 'qa', '图谱', '工作台', '问答'],
  },
  {
    id: 'chat',
    path: '/chat',
    titleZh: '智能对话工作台',
    titleEn: 'AI Chat Workbench',
    subtitleZh: '多会话持久问答、@知识库/文档引用与 2D/3D 图谱联动',
    subtitleEn: 'Multi-session AI chat, @scope mentions & 2D/3D graph citations',
    category: 'workspace',
    keywords: ['chat', 'ai', 'session', 'sse', '对话', '会话', '问答'],
  },
  {
    id: 'dashboard',
    path: '/admin/dashboard',
    titleZh: '仪表盘',
    titleEn: 'Admin Dashboard',
    subtitleZh: '系统健康度、统计概览与控制平面对齐状态',
    subtitleEn: 'System Health & Operational Overview',
    category: 'governance',
    keywords: ['dashboard', 'overview', 'stats', '仪表盘', '概览'],
  },
  {
    id: 'models',
    path: '/admin/models',
    titleZh: '模型中心',
    titleEn: 'Model Hub',
    subtitleZh: '管理 LLM / Embedding / Rerank / VLM / ASR 接入与探针',
    subtitleEn: 'Manage LLM, Embedding, Rerank, VLM & ASR Models',
    category: 'governance',
    keywords: ['models', 'model', 'llm', 'embedding', 'rerank', 'vlm', 'asr', 'api key', '模型', '模型中心'],
  },
  {
    id: 'knowledge-base',
    path: '/admin/knowledge-base',
    titleZh: '知识库治理',
    titleEn: 'Knowledge Bases',
    subtitleZh: '文档生命周期、发布快照与 GC 治理',
    subtitleEn: 'Document Lifecycle, Publications & GC',
    category: 'governance',
    keywords: ['kb', 'knowledge', 'documents', 'publication', '知识库', '文档'],
  },
  {
    id: 'jobs',
    path: '/admin/jobs',
    titleZh: '任务中心',
    titleEn: 'Job Center',
    subtitleZh: '建图、重建索引与异步队列任务监控',
    subtitleEn: 'Build-Graph, Reindex & Worker Leases',
    category: 'operations',
    keywords: ['jobs', 'reindex', 'build-graph', 'worker', '任务', '队列'],
  },
  {
    id: 'qa-traces',
    path: '/admin/qa-traces',
    titleZh: '问答追踪',
    titleEn: 'QA Traces',
    subtitleZh: '混合检索链路与引用溯源记录审计',
    subtitleEn: 'Retrieval & Generation Traceability',
    category: 'operations',
    keywords: ['qa', 'traces', 'rag', 'retrieval', '追踪', '问答'],
  },
  {
    id: 'config',
    path: '/admin/config',
    titleZh: '系统配置',
    titleEn: 'System Config',
    subtitleZh: '检索模式 CAS 与运行参数管理',
    subtitleEn: 'Retrieval Mode CAS & Runtime Settings',
    category: 'operations',
    keywords: ['config', 'retrieval', 'settings', '配置', '系统配置'],
  },
  {
    id: 'vector-engine',
    path: '/admin/vector-engine',
    titleZh: '向量引擎',
    titleEn: 'Vector Engine',
    subtitleZh: 'Milvus 集合健康度、加载状态与连通性探测',
    subtitleEn: 'Milvus Collection Health, Load State & Connectivity',
    category: 'governance',
    keywords: ['vector', 'milvus', 'collection', '向量引擎', '向量集合'],
  },
  {
    id: 'storage-engine',
    path: '/admin/storage-engine',
    titleZh: '存储引擎',
    titleEn: 'Storage Engine',
    subtitleZh: '本地磁盘容量检查与 S3 / MinIO / OSS 连通性测试',
    subtitleEn: 'Local Disk & S3 / MinIO / OSS Storage Connectivity',
    category: 'governance',
    keywords: ['storage', 'minio', 's3', 'oss', 'disk', '存储引擎', '对象存储'],
  },
  {
    id: 'monitor',
    path: '/admin/monitor',
    titleZh: '系统监控',
    titleEn: 'System Monitor',
    subtitleZh: 'SLO 指标、健康状态与依赖探针',
    subtitleEn: 'SLO Metrics & Dependency Health',
    category: 'operations',
    keywords: ['monitor', 'health', 'slo', '监控', '健康'],
  },
  {
    id: 'agents',
    path: '/admin/agents',
    titleZh: '智能体工坊',
    titleEn: 'Agent Studio',
    subtitleZh: '配置内置与自定义 推理 智能体、提示词模板及工具权限',
    subtitleEn: 'Configure builtin and custom 推理 agents, prompts, and tools',
    category: 'governance',
    keywords: ['agents', 'studio', 'prompt', '智能体', '助手'],
  },
  {
    id: 'toolbox',
    path: '/admin/toolbox',
    titleZh: '外部工具箱',
    titleEn: 'External Toolbox',
    subtitleZh: '管理 MCP 外部工具服务与联网搜索引擎',
    subtitleEn: 'Manage MCP servers, tool policies, and web search providers',
    category: 'governance',
    keywords: ['toolbox', 'mcp', 'web search', 'searxng', 'tavily', '工具箱', '联网搜索'],
  },
  {
    id: 'audit',
    path: '/admin/audit',
    titleZh: '可信审计账本',
    titleEn: 'Audit Ledger',
    subtitleZh: '全局与作用域审计事件账本及 Spill 回放状态',
    subtitleEn: 'Enterprise Audit Event Ledger & Durable Spill Replay',
    category: 'security',
    keywords: ['audit', 'ledger', 'spill', 'replay', 'trace', '审计', '账本', '回放'],
  },
  {
    id: 'ops',
    path: '/admin/ops',
    titleZh: '运维写冻结控制',
    titleEn: 'Ops Write Freeze Control',
    subtitleZh: 'ops_protocol_state 协议状态与无死锁写冻结开关',
    subtitleEn: 'Protocol State & Deadlock-Free Write Freeze Control',
    category: 'operations',
    keywords: ['ops', 'freeze', 'unfreeze', 'protocol', 'switchover', '运维', '冻结', '解冻'],
  },
  {
    id: 'logs',
    path: '/admin/logs',
    titleZh: '日志审计',
    titleEn: 'Audit Logs',
    subtitleZh: '操作审计账本、事件回放与脱敏追踪',
    subtitleEn: 'Audit Event Ledger & Replay',
    category: 'security',
    keywords: ['logs', 'audit', 'ledger', '日志', '审计'],
  },
  {
    id: 'analytics',
    path: '/admin/analytics',
    titleZh: '数据分析',
    titleEn: 'Analytics',
    subtitleZh: '问答质量趋势与调用成本分析',
    subtitleEn: 'QA Quality & Usage Analytics',
    category: 'operations',
    keywords: ['analytics', 'cost', 'metrics', '分析', '数据'],
  },
  {
    id: 'rbac',
    path: '/admin/rbac',
    titleZh: '权限管理',
    titleEn: 'RBAC Policies',
    subtitleZh: '全局与作用域角色权限绑定管理',
    subtitleEn: 'Role & Scoped Permission Bindings',
    category: 'security',
    keywords: ['rbac', 'permissions', 'roles', 'bindings', '权限', '角色'],
  },
  {
    id: 'users',
    path: '/admin/users',
    titleZh: '用户管理',
    titleEn: 'User Management',
    subtitleZh: '管理员账号、状态控制与凭据轮换',
    subtitleEn: 'User Accounts & Credential Controls',
    category: 'security',
    keywords: ['users', 'accounts', 'auth', '用户', '账号'],
  },
  {
    id: 'profile',
    path: '/admin/profile',
    titleZh: '个人设置',
    titleEn: 'Profile & Security',
    subtitleZh: '修改密码与登录后默认跳转首页偏好',
    subtitleEn: 'Password & Preferred Landing Home',
    category: 'security',
    keywords: ['profile', 'password', 'home', '个人设置', '密码'],
  },
];

export function filterCommandItems(
  items: readonly CommandPaletteItem[],
  rawQuery: string
): CommandPaletteItem[] {
  const q = rawQuery.trim().toLowerCase();
  if (!q) {
    return [...items];
  }
  const tokens = q.split(/\s+/).filter(Boolean);
  return items.filter((item) => {
    const haystack = [
      item.id,
      item.path,
      item.titleZh,
      item.titleEn,
      item.subtitleZh,
      item.subtitleEn,
      ...item.keywords,
    ]
      .join(' ')
      .toLowerCase();
    return tokens.every((tok) => haystack.includes(tok));
  });
}
