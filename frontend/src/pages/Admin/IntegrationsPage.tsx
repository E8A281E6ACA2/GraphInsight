import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Switch,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  Autorenew as RotateIcon,
  ContentCopy as CopyIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Forum as ImIcon,
  Hub as McpIcon,
  Refresh as RefreshIcon,
  Terminal as CliIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { integrationsService } from '../../services/integrationsService';
import {
  IM_PROVIDER_META,
  OUTBOUND_MCP_TOOLS,
  buildCLICommandExamples,
  buildMCPClientConfigSnippet,
  getProviderDisplayMeta,
  getWebhookCallbackUrl,
  maskSecretPreview,
  validateChannelForm,
} from '../../services/integrationsUtils';
import type { IMProviderType, IMWebhookChannelItem } from '../../services/integrationsUtils';

export const IntegrationsPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState(0);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [noticeMsg, setNoticeMsg] = useState<string | null>(null);

  // IM channels state
  const [channels, setChannels] = useState<IMWebhookChannelItem[]>([]);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingChannel, setEditingChannel] = useState<IMWebhookChannelItem | null>(null);
  const [saving, setSaving] = useState(false);
  const [provider, setProvider] = useState<IMProviderType>('feishu');
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [kbIdsText, setKbIdsText] = useState('');
  const [agentUid, setAgentUid] = useState('');
  const [customSecret, setCustomSecret] = useState('');
  const [isEnabled, setIsEnabled] = useState(true);
  const [revealedSecret, setRevealedSecret] = useState<string | null>(null);
  const [revealedChannel, setRevealedChannel] = useState<IMWebhookChannelItem | null>(null);

  // MCP config selector
  const [mcpClientType, setMcpClientType] = useState<'claude_desktop' | 'cursor' | 'generic'>('claude_desktop');

  const baseUrl = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:8081';

  const loadChannels = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const items = await integrationsService.listChannels();
      setChannels(items);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载接入渠道失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadChannels();
  }, [loadChannels]);

  const mcpSnippet = useMemo(
    () => buildMCPClientConfigSnippet(mcpClientType, baseUrl),
    [baseUrl, mcpClientType]
  );

  const cliExamples = useMemo(() => buildCLICommandExamples(baseUrl), [baseUrl]);

  const handleCopy = async (text: string, label: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setNoticeMsg(`${label}已复制到剪贴板`);
    } catch {
      setErrorMsg('无法访问剪贴板，请手动复制');
    }
  };

  const openCreate = () => {
    setEditingChannel(null);
    setProvider('feishu');
    setName('');
    setDescription('');
    setKbIdsText('');
    setAgentUid('');
    setCustomSecret('');
    setIsEnabled(true);
    setDialogOpen(true);
  };

  const openEdit = (ch: IMWebhookChannelItem) => {
    setEditingChannel(ch);
    setProvider(ch.provider);
    setName(ch.name);
    setDescription(ch.description);
    setKbIdsText(ch.kb_ids.join(', '));
    setAgentUid(ch.agent_uid || '');
    setCustomSecret('');
    setIsEnabled(ch.is_enabled);
    setDialogOpen(true);
  };

  const handleSaveChannel = async () => {
    const kbIds = kbIdsText
      .split(/[\s,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const check = validateChannelForm({ provider, name, kbIds });
    if (!check.valid) {
      setErrorMsg(check.error || '渠道配置不合法');
      return;
    }
    setSaving(true);
    setErrorMsg(null);
    try {
      if (editingChannel) {
        await integrationsService.updateChannel(editingChannel.channel_uid, {
          name: name.trim(),
          description: description.trim(),
          kb_ids: kbIds,
          agent_uid: agentUid.trim() || null,
          clear_agent_uid: !agentUid.trim(),
          is_enabled: isEnabled,
        });
        setNoticeMsg('IM 渠道配置已更新');
      } else {
        const res = await integrationsService.createChannel({
          provider,
          name: name.trim(),
          description: description.trim(),
          signing_secret: customSecret.trim() || undefined,
          kb_ids: kbIds,
          agent_uid: agentUid.trim() || undefined,
          is_enabled: isEnabled,
        });
        setRevealedChannel(res.channel);
        setRevealedSecret(res.signing_secret);
      }
      setDialogOpen(false);
      await loadChannels();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '保存 IM 渠道失败');
    } finally {
      setSaving(false);
    }
  };

  const handleRotateSecret = async (channelUid: string) => {
    setErrorMsg(null);
    try {
      const res = await integrationsService.rotateSecret(channelUid);
      setRevealedChannel(res.channel);
      setRevealedSecret(res.signing_secret);
      await loadChannels();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '轮换签名密钥失败');
    }
  };

  const handleDeleteChannel = async (channelUid: string) => {
    setErrorMsg(null);
    try {
      await integrationsService.deleteChannel(channelUid);
      setNoticeMsg('IM 渠道已移除');
      await loadChannels();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '删除 IM 渠道失败');
    }
  };

  return (
    <AdminLayout
      title="外部接入"
      subtitle="配置 IM Webhook 签名回调、对外只读 MCP 协议端点与标准 CLI 工具"
    >
      <Container maxWidth="lg" sx={{ py: 2 }}>
        <Stack spacing={2.5}>
          {errorMsg && (
            <Alert severity="error" onClose={() => setErrorMsg(null)}>
              {errorMsg}
            </Alert>
          )}
          {noticeMsg && (
            <Alert severity="success" onClose={() => setNoticeMsg(null)}>
              {noticeMsg}
            </Alert>
          )}

          <Card sx={{ borderRadius: 2.5, border: '1px solid rgba(15, 81, 50, 0.14)' }}>
            <Box
              sx={{
                borderBottom: 1,
                borderColor: 'divider',
                px: 2,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
              }}
            >
              <Tabs value={activeTab} onChange={(_e, val) => setActiveTab(val)}>
                <Tab icon={<ImIcon fontSize="small" />} iconPosition="start" label="IM 渠道接入" />
                <Tab icon={<McpIcon fontSize="small" />} iconPosition="start" label="对外 MCP 服务" />
                <Tab icon={<CliIcon fontSize="small" />} iconPosition="start" label="命令行工具 (CLI)" />
              </Tabs>
              <Button size="small" startIcon={<RefreshIcon />} onClick={() => void loadChannels()} disabled={loading}>
                刷新
              </Button>
            </Box>

            <CardContent sx={{ p: 3 }}>
              {activeTab === 0 && (
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Box>
                      <Typography variant="h6" fontWeight={700} color="#0F5132">
                        企业 IM Webhook 渠道
                      </Typography>
                      <Typography variant="body2" color="text.secondary">
                        签名密钥采用服务端 AEAD 加密存储，回调校验严格执行时间戳窗与防重放 Nonce 拦截。
                      </Typography>
                    </Box>
                    <Button
                      variant="contained"
                      startIcon={<AddIcon />}
                      onClick={openCreate}
                      sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c3f27' } }}
                    >
                      新建接入渠道
                    </Button>
                  </Stack>

                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>渠道名称</TableCell>
                        <TableCell>平台</TableCell>
                        <TableCell>签名密钥摘要</TableCell>
                        <TableCell>绑定知识库</TableCell>
                        <TableCell>Webhook 回调地址</TableCell>
                        <TableCell>状态</TableCell>
                        <TableCell align="right">操作</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {channels.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={7} align="center" sx={{ py: 4, color: 'text.secondary' }}>
                            暂未配置 IM Webhook 接入渠道
                          </TableCell>
                        </TableRow>
                      ) : (
                        channels.map((ch) => {
                          const meta = getProviderDisplayMeta(ch.provider);
                          const callbackUrl = getWebhookCallbackUrl(baseUrl, ch.provider, ch.channel_uid);
                          return (
                            <TableRow key={ch.channel_uid} hover>
                              <TableCell>
                                <Typography variant="body2" fontWeight={600}>{ch.name}</Typography>
                                <Typography variant="caption" color="text.secondary">{ch.channel_uid}</Typography>
                              </TableCell>
                              <TableCell>
                                <Chip
                                  size="small"
                                  label={meta.label}
                                  sx={{ borderColor: meta.accentColor, color: meta.accentColor }}
                                  variant="outlined"
                                />
                              </TableCell>
                              <TableCell>
                                <Typography variant="body2" fontFamily="monospace">
                                  {maskSecretPreview(ch.signing_secret_masked)}
                                </Typography>
                              </TableCell>
                              <TableCell>
                                <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                                  {ch.kb_ids.map((kb) => (
                                    <Chip key={kb} size="small" label={kb} variant="outlined" />
                                  ))}
                                </Stack>
                              </TableCell>
                              <TableCell>
                                <Stack direction="row" spacing={0.5} alignItems="center">
                                  <Typography variant="caption" fontFamily="monospace" noWrap sx={{ maxWidth: 230 }}>
                                    {callbackUrl}
                                  </Typography>
                                  <Tooltip title="复制回调地址">
                                    <IconButton size="small" onClick={() => void handleCopy(callbackUrl, 'Webhook 回调地址')}>
                                      <CopyIcon fontSize="inherit" />
                                    </IconButton>
                                  </Tooltip>
                                </Stack>
                              </TableCell>
                              <TableCell>
                                <Chip
                                  size="small"
                                  label={ch.is_enabled ? '已启用' : '已停用'}
                                  color={ch.is_enabled ? 'success' : 'default'}
                                />
                              </TableCell>
                              <TableCell align="right">
                                <Tooltip title="轮换签名密钥">
                                  <IconButton size="small" onClick={() => void handleRotateSecret(ch.channel_uid)}>
                                    <RotateIcon fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                                <Tooltip title="编辑">
                                  <IconButton size="small" onClick={() => openEdit(ch)}>
                                    <EditIcon fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                                <Tooltip title="删除">
                                  <IconButton size="small" color="error" onClick={() => void handleDeleteChannel(ch.channel_uid)}>
                                    <DeleteIcon fontSize="small" />
                                  </IconButton>
                                </Tooltip>
                              </TableCell>
                            </TableRow>
                          );
                        })
                      )}
                    </TableBody>
                  </Table>
                </Stack>
              )}

              {activeTab === 1 && (
                <Stack spacing={2.5}>
                  <Box>
                    <Typography variant="h6" fontWeight={700} color="#0F5132">
                      对外 MCP Server 端点
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      兼容 JSON-RPC 2.0 (POST) 与 SSE 能力发现 (GET)，强制校验 API 密钥知识库边界与只读图谱参数化查询。
                    </Typography>
                  </Box>

                  <Alert severity="info">
                    MCP 端点地址：<code>{`${baseUrl}/api/v1/mcp`}</code>
                  </Alert>

                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>工具名称</TableCell>
                        <TableCell>安全权限与隔离</TableCell>
                        <TableCell>能力说明</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {OUTBOUND_MCP_TOOLS.map((tool) => (
                        <TableRow key={tool.name}>
                          <TableCell>
                            <Typography variant="body2" fontFamily="monospace" fontWeight={700}>
                              {tool.name}
                            </Typography>
                          </TableCell>
                          <TableCell>
                            <Chip size="small" label={tool.scope} sx={{ bgcolor: 'rgba(27, 127, 121, 0.1)' }} />
                          </TableCell>
                          <TableCell>{tool.description}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>

                  <Stack direction="row" spacing={1.5} alignItems="center">
                    <FormControl size="small" sx={{ minWidth: 220 }}>
                      <InputLabel>客户端配置模板</InputLabel>
                      <Select
                        label="客户端配置模板"
                        value={mcpClientType}
                        onChange={(e) => setMcpClientType(e.target.value as 'claude_desktop' | 'cursor' | 'generic')}
                      >
                        <MenuItem value="claude_desktop">Claude Desktop</MenuItem>
                        <MenuItem value="cursor">Cursor</MenuItem>
                        <MenuItem value="generic">通用 HTTP JSON-RPC</MenuItem>
                      </Select>
                    </FormControl>
                    <Button
                      variant="outlined"
                      startIcon={<CopyIcon />}
                      onClick={() => void handleCopy(mcpSnippet, 'MCP 客户端配置')}
                    >
                      复制配置片段
                    </Button>
                  </Stack>

                  <Box
                    component="pre"
                    sx={{
                      m: 0,
                      p: 2,
                      bgcolor: '#0f172a',
                      color: '#e2e8f0',
                      borderRadius: 2,
                      fontFamily: 'monospace',
                      fontSize: 12,
                      overflow: 'auto',
                    }}
                  >
                    {mcpSnippet}
                  </Box>
                </Stack>
              )}

              {activeTab === 2 && (
                <Stack spacing={2.5}>
                  <Box>
                    <Typography variant="h6" fontWeight={700} color="#0F5132">
                      命令行工具 (scripts/gi_cli.py)
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      基于 Python 标准库实现，零第三方依赖，支持环境变量 GI_BASE_URL / GI_API_KEY / GI_TOKEN。
                    </Typography>
                  </Box>

                  {cliExamples.map((ex) => (
                    <Card key={ex.title} variant="outlined" sx={{ borderRadius: 2 }}>
                      <CardContent sx={{ p: 2 }}>
                        <Stack direction="row" justifyContent="space-between" alignItems="center" mb={1}>
                          <Typography variant="subtitle2" fontWeight={700}>{ex.title}</Typography>
                          <Button
                            size="small"
                            startIcon={<CopyIcon fontSize="small" />}
                            onClick={() => void handleCopy(ex.command, ex.title)}
                          >
                            复制命令
                          </Button>
                        </Stack>
                        <Box
                          component="pre"
                          sx={{
                            m: 0,
                            p: 1.5,
                            bgcolor: '#0f172a',
                            color: '#e2e8f0',
                            borderRadius: 1.5,
                            fontFamily: 'monospace',
                            fontSize: 12,
                            overflow: 'auto',
                          }}
                        >
                          {ex.command}
                        </Box>
                      </CardContent>
                    </Card>
                  ))}
                </Stack>
              )}
            </CardContent>
          </Card>
        </Stack>

        {/* Create / Edit Channel Dialog */}
        <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
          <DialogTitle>{editingChannel ? '编辑 IM 接入渠道' : '新建 IM 接入渠道'}</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2} sx={{ pt: 0.5 }}>
              <FormControl fullWidth size="small" disabled={Boolean(editingChannel)}>
                <InputLabel>IM 平台</InputLabel>
                <Select label="IM 平台" value={provider} onChange={(e) => setProvider(e.target.value as IMProviderType)}>
                  {(Object.keys(IM_PROVIDER_META) as IMProviderType[]).map((key) => (
                    <MenuItem key={key} value={key}>
                      {IM_PROVIDER_META[key].label}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              <TextField label="渠道名称" value={name} onChange={(e) => setName(e.target.value)} required />
              <TextField label="说明" value={description} onChange={(e) => setDescription(e.target.value)} />
              <TextField
                label="绑定知识库 ID（逗号或换行分隔）"
                placeholder="kb-alpha, kb-beta"
                value={kbIdsText}
                onChange={(e) => setKbIdsText(e.target.value)}
                required
              />
              <TextField label="可选绑定智能体 UID" value={agentUid} onChange={(e) => setAgentUid(e.target.value)} />
              {!editingChannel && (
                <TextField
                  type="password"
                  label="签名密钥（留空则服务端自动安全生成）"
                  value={customSecret}
                  onChange={(e) => setCustomSecret(e.target.value)}
                  autoComplete="off"
                />
              )}
              <FormControlLabel
                control={<Switch checked={isEnabled} onChange={(e) => setIsEnabled(e.target.checked)} />}
                label="启用该接入渠道"
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setDialogOpen(false)}>取消</Button>
            <AdminLoadingButton
              loading={saving}
              variant="contained"
              label="保存渠道"
              loadingLabel="保存中..."
              onClick={() => void handleSaveChannel()}
            />
          </DialogActions>
        </Dialog>

        {/* One-Time Signing Secret Reveal Modal */}
        <Dialog
          open={Boolean(revealedSecret)}
          onClose={() => {
            setRevealedSecret(null);
            setRevealedChannel(null);
          }}
          maxWidth="sm"
          fullWidth
        >
          <DialogTitle>Webhook 签名密钥已就绪</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2}>
              <Alert severity="warning">
                请立即复制并妥善保存签名密钥，关闭后无法再次查看完整明文
              </Alert>
              {revealedChannel && (
                <Typography variant="body2" color="text.secondary">
                  渠道：{revealedChannel.name} ({revealedChannel.channel_uid})
                </Typography>
              )}
              <TextField
                fullWidth
                value={revealedSecret || ''}
                InputProps={{
                  readOnly: true,
                  sx: { fontFamily: 'monospace', fontWeight: 700 },
                  endAdornment: (
                    <IconButton onClick={() => revealedSecret && void handleCopy(revealedSecret, '签名密钥')}>
                      <CopyIcon />
                    </IconButton>
                  ),
                }}
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button
              variant="contained"
              onClick={() => {
                setRevealedSecret(null);
                setRevealedChannel(null);
              }}
            >
              我已保存，关闭
            </Button>
          </DialogActions>
        </Dialog>
      </Container>
    </AdminLayout>
  );
};

export default IntegrationsPage;
