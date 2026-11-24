export type IMProviderType = 'wecom' | 'feishu' | 'dingtalk' | 'slack';

export interface IMWebhookChannelItem {
  id: number;
  channel_uid: string;
  provider: IMProviderType;
  name: string;
  description: string;
  signing_secret_masked: string;
  kb_ids: string[];
  agent_uid?: string;
  owner_user_id: number;
  owner_subject: string;
  auth_version: number;
  is_enabled: boolean;
  last_event_at?: string;
  total_events: number;
  created_at: string;
  updated_at: string;
}

export interface CreateIMChannelPayload {
  provider: IMProviderType;
  name: string;
  description?: string;
  signing_secret?: string;
  kb_ids: string[];
  agent_uid?: string;
  is_enabled?: boolean;
}

export interface UpdateIMChannelPayload {
  name?: string;
  description?: string;
  kb_ids?: string[];
  agent_uid?: string | null;
  clear_agent_uid?: boolean;
  is_enabled?: boolean;
}

export interface IMChannelSecretResult {
  channel: IMWebhookChannelItem;
  signing_secret: string;
}

export interface ProviderDisplayMeta {
  id: IMProviderType;
  label: string;
  signatureHeader: string;
  timestampHeader: string;
  accentColor: string;
}

export const IM_PROVIDER_META: Record<IMProviderType, ProviderDisplayMeta> = {
  wecom: {
    id: 'wecom',
    label: '企业微信 (WeCom)',
    signatureHeader: 'X-WeCom-Signature / msg_signature',
    timestampHeader: 'X-WeCom-Timestamp / timestamp',
    accentColor: '#07C160',
  },
  feishu: {
    id: 'feishu',
    label: '飞书 (Feishu / Lark)',
    signatureHeader: 'X-Lark-Signature',
    timestampHeader: 'X-Lark-Request-Timestamp',
    accentColor: '#3370FF',
  },
  dingtalk: {
    id: 'dingtalk',
    label: '钉钉 (DingTalk)',
    signatureHeader: 'sign (HMAC-SHA256 Base64)',
    timestampHeader: 'timestamp (ms)',
    accentColor: '#0089FF',
  },
  slack: {
    id: 'slack',
    label: 'Slack',
    signatureHeader: 'X-Slack-Signature (v0=...)',
    timestampHeader: 'X-Slack-Request-Timestamp',
    accentColor: '#4A154B',
  },
};

export const OUTBOUND_MCP_TOOLS = [
  {
    name: 'list_knowledge_bases',
    scope: 'graph:read',
    description: '列出当前凭证与知识库白名单交集内已启用的知识库目录',
  },
  {
    name: 'search_kb',
    scope: 'qa:ask + ReadSnapshot',
    description: '在授权知识库范围内执行受控语义检索与问答，禁止越权跨库查询',
  },
  {
    name: 'query_graph',
    scope: 'graph:read + ReadSnapshot',
    description: '结构化只读图谱查询（search / neighbors / schema），禁止传入任意 Cypher',
  },
] as const;

export function getProviderDisplayMeta(provider: IMProviderType): ProviderDisplayMeta {
  return IM_PROVIDER_META[provider] || IM_PROVIDER_META.slack;
}

export function getWebhookCallbackUrl(baseUrl: string, provider: IMProviderType, channelUid: string): string {
  const cleanBase = String(baseUrl || '').trim().replace(/\/+$/, '');
  const cleanProv = encodeURIComponent(String(provider || '').trim().toLowerCase());
  const cleanUid = encodeURIComponent(String(channelUid || '').trim());
  return `${cleanBase}/api/v1/webhooks/im/${cleanProv}/${cleanUid}`;
}

export function buildMCPClientConfigSnippet(
  clientType: 'claude_desktop' | 'cursor' | 'generic',
  baseUrl: string
): string {
  const cleanBase = String(baseUrl || '').trim().replace(/\/+$/, '');
  const endpoint = `${cleanBase}/api/v1/mcp`;
  if (clientType === 'claude_desktop' || clientType === 'cursor') {
    return JSON.stringify(
      {
        mcpServers: {
          graphinsight: {
            url: endpoint,
            headers: {
              'X-API-Key': 'gi_live_<your_key>',
            },
          },
        },
      },
      null,
      2
    );
  }
  return JSON.stringify(
    {
      endpoint,
      transport: 'streamable_http',
      authHeader: 'X-API-Key: gi_live_<your_key>',
      methods: ['initialize', 'tools/list', 'tools/call'],
    },
    null,
    2
  );
}

export function buildCLICommandExamples(baseUrl: string): Array<{ title: string; command: string }> {
  const cleanBase = String(baseUrl || 'http://127.0.0.1:8081').trim().replace(/\/+$/, '');
  return [
    {
      title: '1. 配置环境变量并检查认证状态',
      command: `export GI_BASE_URL="${cleanBase}"\nexport GI_API_KEY="$GI_API_KEY"\npython3 scripts/gi_cli.py auth status`,
    },
    {
      title: '2. 列出可访问的知识库并执行提问',
      command: `python3 scripts/gi_cli.py kb list\npython3 scripts/gi_cli.py ask --kb-id kb-alpha --question "请梳理核心实体关系"`,
    },
    {
      title: '3. 上传文档并等待图谱构建完成',
      command: `python3 scripts/gi_cli.py kb upload kb-alpha ./docs/overview.md\npython3 scripts/gi_cli.py kb build-graph kb-alpha --wait`,
    },
    {
      title: '4. 验证对外 MCP 服务连通性',
      command: `python3 scripts/gi_cli.py mcp ping\npython3 scripts/gi_cli.py mcp tools`,
    },
  ];
}

export function validateChannelForm(input: {
  provider: string;
  name: string;
  kbIds: string[];
}): { valid: boolean; error?: string } {
  const prov = String(input.provider || '').trim().toLowerCase();
  if (!['wecom', 'feishu', 'dingtalk', 'slack'].includes(prov)) {
    return { valid: false, error: '请选择有效的 IM 平台类型' };
  }
  const name = String(input.name || '').trim();
  if (!name || name.length > 128) {
    return { valid: false, error: '渠道名称须为 1-128 个字符' };
  }
  const kbs = (input.kbIds || []).map((k) => String(k || '').trim()).filter(Boolean);
  if (kbs.length === 0) {
    return { valid: false, error: '请至少绑定一个知识库 ID' };
  }
  return { valid: true };
}

export function maskSecretPreview(masked: string): string {
  const s = String(masked || '').trim();
  return s || 'gi_w••••';
}
