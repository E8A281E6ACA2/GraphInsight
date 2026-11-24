import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  FormControlLabel,
  FormGroup,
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
  Block as RevokeIcon,
  Code as CodeIcon,
  ContentCopy as CopyIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Key as KeyIcon,
  OpenInNew as OpenInNewIcon,
  PlayArrow as RunIcon,
  Refresh as RefreshIcon,
  Widgets as WidgetIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { developerPortalService } from '../../services/developerPortalService';
import {
  API_KEY_AVAILABLE_PERMISSIONS,
  PLAYGROUND_ALLOWED_PATHS,
  buildCurlSnippet,
  buildEmbedSnippet,
  formatRateLimitLabel,
  maskKeyPrefix,
  parseOriginClient,
  validatePlaygroundPath,
} from '../../services/developerPortalUtils';
import type {
  EmbedThemeMode,
  EmbedWidgetItem,
  PlaygroundResponse,
  ScopedAPIKeyItem,
} from '../../services/developerPortalUtils';

export const DeveloperPortalPage: React.FC = () => {
  const [activeTab, setActiveTab] = useState(0);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [noticeMsg, setNoticeMsg] = useState<string | null>(null);

  // API Keys state
  const [apiKeys, setApiKeys] = useState<ScopedAPIKeyItem[]>([]);
  const [createKeyOpen, setCreateKeyOpen] = useState(false);
  const [savingKey, setSavingKey] = useState(false);
  const [keyName, setKeyName] = useState('');
  const [keyDescription, setKeyDescription] = useState('');
  const [keyKbIdsText, setKeyKbIdsText] = useState('');
  const [keyPermissions, setKeyPermissions] = useState<string[]>(['qa:ask', 'graph:read']);
  const [keyRpm, setKeyRpm] = useState(60);
  const [revealedSecret, setRevealedSecret] = useState<string | null>(null);
  const [revealedKeyMeta, setRevealedKeyMeta] = useState<ScopedAPIKeyItem | null>(null);

  // Playground state (transient in-memory key ONLY - never persisted to web storage)
  const [playgroundApiKey, setPlaygroundApiKey] = useState('');
  const [playgroundMethod, setPlaygroundMethod] = useState<'GET' | 'POST'>('POST');
  const [playgroundPath, setPlaygroundPath] = useState<string>('/api/docqa');
  const [playgroundKbId, setPlaygroundKbId] = useState('');
  const [playgroundBodyText, setPlaygroundBodyText] = useState('{\n  "question": "请总结核心实体与关系",\n  "top_k": 5\n}');
  const [runningPlayground, setRunningPlayground] = useState(false);
  const [playgroundResp, setPlaygroundResp] = useState<PlaygroundResponse | null>(null);

  // Embed Widgets state
  const [widgets, setWidgets] = useState<EmbedWidgetItem[]>([]);
  const [widgetDialogOpen, setWidgetDialogOpen] = useState(false);
  const [editingWidget, setEditingWidget] = useState<EmbedWidgetItem | null>(null);
  const [savingWidget, setSavingWidget] = useState(false);
  const [wName, setWName] = useState('');
  const [wSlug, setWSlug] = useState('');
  const [wApiKeyUid, setWApiKeyUid] = useState('');
  const [wKbId, setWKbId] = useState('');
  const [wTitle, setWTitle] = useState('GraphInsight 智能问答');
  const [wWelcome, setWWelcome] = useState('你好，请问有什么可以帮您？');
  const [wThemeMode, setWThemeMode] = useState<EmbedThemeMode>('light');
  const [wPrimaryColor, setWPrimaryColor] = useState('#0F5132');
  const [wOriginsText, setWOriginsText] = useState('');
  const [wEnabled, setWEnabled] = useState(true);
  const [snippetWidget, setSnippetWidget] = useState<EmbedWidgetItem | null>(null);

  const originOriginBase = typeof window !== 'undefined' ? window.location.origin : 'https://graphinsight.local';

  const loadAll = useCallback(async () => {
    setLoading(true);
    setErrorMsg(null);
    try {
      const [keys, widgetList] = await Promise.all([
        developerPortalService.listApiKeys(),
        developerPortalService.listEmbedWidgets(),
      ]);
      setApiKeys(keys);
      setWidgets(widgetList);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : '加载开放平台数据失败';
      setErrorMsg(msg);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const activeKeys = useMemo(() => apiKeys.filter((k) => !k.revoked_at), [apiKeys]);

  const parsedOriginChecks = useMemo(() => {
    const lines = wOriginsText
      .split(/\r?\n|,/)
      .map((item) => item.trim())
      .filter(Boolean);
    return lines.map((raw) => ({ raw, ...parseOriginClient(raw) }));
  }, [wOriginsText]);

  const hasInvalidOrigin = parsedOriginChecks.some((entry) => !entry.valid);

  const playgroundPathValidation = useMemo(() => validatePlaygroundPath(playgroundPath), [playgroundPath]);

  const curlSnippet = useMemo(() => {
    let parsedBody: unknown = undefined;
    if (playgroundMethod === 'POST') {
      try {
        parsedBody = JSON.parse(playgroundBodyText || '{}');
      } catch {
        parsedBody = playgroundBodyText;
      }
    }
    return buildCurlSnippet({
      baseUrl: originOriginBase,
      method: playgroundMethod,
      path: playgroundPath,
      kbId: playgroundKbId,
      body: parsedBody,
      apiKeyPlaceholder: '${GRAPHINSIGHT_API_KEY}',
    });
  }, [originOriginBase, playgroundBodyText, playgroundKbId, playgroundMethod, playgroundPath]);

  const handleCopyText = async (value: string, label: string) => {
    try {
      await navigator.clipboard.writeText(value);
      setNoticeMsg(`${label}已复制到剪贴板`);
    } catch {
      setErrorMsg('无法访问剪贴板，请手动复制');
    }
  };

  const handleCreateKey = async () => {
    const kbIds = keyKbIdsText
      .split(/[\s,]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (!keyName.trim()) {
      setErrorMsg('请输入密钥名称');
      return;
    }
    if (kbIds.length === 0) {
      setErrorMsg('请至少绑定一个知识库 ID');
      return;
    }
    setSavingKey(true);
    setErrorMsg(null);
    try {
      const res = await developerPortalService.createApiKey({
        name: keyName.trim(),
        description: keyDescription.trim(),
        kb_ids: kbIds,
        permissions: keyPermissions,
        rate_limit_rpm: keyRpm,
      });
      setCreateKeyOpen(false);
      setKeyName('');
      setKeyDescription('');
      setKeyKbIdsText('');
      setRevealedKeyMeta(res.api_key);
      setRevealedSecret(res.plaintext_key);
      await loadAll();
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : '创建 API 密钥失败';
      setErrorMsg(msg);
    } finally {
      setSavingKey(false);
    }
  };

  const handleRevokeKey = async (keyUid: string) => {
    setErrorMsg(null);
    try {
      await developerPortalService.revokeApiKey(keyUid);
      setNoticeMsg(`密钥 ${keyUid} 已立即吊销`);
      await loadAll();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '吊销密钥失败');
    }
  };

  const handleRunPlayground = async () => {
    if (!playgroundPathValidation.valid) {
      setErrorMsg(playgroundPathValidation.error || '路径不合法');
      return;
    }
    if (!playgroundApiKey.trim()) {
      setErrorMsg('请输入用于调试的 API 密钥');
      return;
    }
    let bodyObj: Record<string, unknown> | undefined;
    if (playgroundMethod === 'POST') {
      try {
        bodyObj = JSON.parse(playgroundBodyText || '{}') as Record<string, unknown>;
      } catch {
        setErrorMsg('请求体必须是合法 JSON');
        return;
      }
    }
    setRunningPlayground(true);
    setErrorMsg(null);
    try {
      const res = await developerPortalService.executePlayground({
        method: playgroundMethod,
        path: playgroundPathValidation.normalizedPath,
        api_key: playgroundApiKey.trim(),
        kb_id: playgroundKbId.trim() || undefined,
        body: bodyObj,
      });
      setPlaygroundResp(res);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '接口调试执行失败');
    } finally {
      setRunningPlayground(false);
    }
  };

  const openCreateWidget = () => {
    setEditingWidget(null);
    setWName('');
    setWSlug('');
    setWApiKeyUid(activeKeys[0]?.key_uid || '');
    setWKbId(activeKeys[0]?.kb_ids[0] || '');
    setWTitle('GraphInsight 智能问答');
    setWWelcome('你好，请问有什么可以帮您？');
    setWThemeMode('light');
    setWPrimaryColor('#0F5132');
    setWOriginsText('');
    setWEnabled(true);
    setWidgetDialogOpen(true);
  };

  const openEditWidget = (widget: EmbedWidgetItem) => {
    setEditingWidget(widget);
    setWName(widget.name);
    setWSlug(widget.slug);
    setWApiKeyUid(widget.api_key_uid);
    setWKbId(widget.kb_id);
    setWTitle(widget.title);
    setWWelcome(widget.welcome_message);
    setWThemeMode(widget.theme_mode);
    setWPrimaryColor(widget.primary_color);
    setWOriginsText(widget.allowed_origins.join('\n'));
    setWEnabled(widget.is_enabled);
    setWidgetDialogOpen(true);
  };

  const handleSaveWidget = async () => {
    if (hasInvalidOrigin) {
      setErrorMsg('存在格式不正确的来源 Origin，请修正后保存');
      return;
    }
    const normalizedOrigins = parsedOriginChecks.filter((e) => e.valid).map((e) => e.origin);
    setSavingWidget(true);
    setErrorMsg(null);
    try {
      if (editingWidget) {
        await developerPortalService.updateEmbedWidget(editingWidget.widget_uid, {
          name: wName.trim(),
          slug: wSlug.trim(),
          api_key_uid: wApiKeyUid.trim(),
          kb_id: wKbId.trim(),
          title: wTitle.trim(),
          welcome_message: wWelcome.trim(),
          theme_mode: wThemeMode,
          primary_color: wPrimaryColor.trim(),
          allowed_origins: normalizedOrigins,
          is_enabled: wEnabled,
        });
        setNoticeMsg('嵌入组件配置已更新');
      } else {
        await developerPortalService.createEmbedWidget({
          name: wName.trim(),
          slug: wSlug.trim(),
          api_key_uid: wApiKeyUid.trim(),
          kb_id: wKbId.trim(),
          title: wTitle.trim(),
          welcome_message: wWelcome.trim(),
          theme_mode: wThemeMode,
          primary_color: wPrimaryColor.trim(),
          allowed_origins: normalizedOrigins,
          is_enabled: wEnabled,
        });
        setNoticeMsg('嵌入组件已创建');
      }
      setWidgetDialogOpen(false);
      await loadAll();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '保存嵌入组件失败');
    } finally {
      setSavingWidget(false);
    }
  };

  const handleDeleteWidget = async (widgetUid: string) => {
    setErrorMsg(null);
    try {
      await developerPortalService.deleteEmbedWidget(widgetUid);
      setNoticeMsg('嵌入组件已删除');
      await loadAll();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '删除嵌入组件失败');
    }
  };

  return (
    <AdminLayout
      title="开放平台"
      subtitle="管理作用域 API 密钥、在线接口调试台与网页嵌入式问答组件"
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
            <Box sx={{ borderBottom: 1, borderColor: 'divider', px: 2, display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
              <Tabs
                value={activeTab}
                onChange={(_e, val) => setActiveTab(val)}
                textColor="primary"
                indicatorColor="primary"
              >
                <Tab icon={<KeyIcon fontSize="small" />} iconPosition="start" label="API 密钥管理" />
                <Tab icon={<CodeIcon fontSize="small" />} iconPosition="start" label="REST 接口调试台" />
                <Tab icon={<WidgetIcon fontSize="small" />} iconPosition="start" label="嵌入式问答组件" />
              </Tabs>
              <Button
                size="small"
                startIcon={<RefreshIcon />}
                onClick={() => void loadAll()}
                disabled={loading}
              >
                刷新
              </Button>
            </Box>

            <CardContent sx={{ p: 3 }}>
              {activeTab === 0 && (
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Box>
                      <Typography variant="h6" fontWeight={700} color="#0F5132">
                        API 密钥列表
                      </Typography>
                      <Typography variant="body2" color="text.secondary">
                        每个密钥仅在创建瞬间展示一次明文，服务端仅保存不可逆 SHA-256 摘要与知识库访问边界。
                      </Typography>
                    </Box>
                    <Button
                      variant="contained"
                      startIcon={<AddIcon />}
                      onClick={() => setCreateKeyOpen(true)}
                      sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c3f27' } }}
                    >
                      新建密钥
                    </Button>
                  </Stack>

                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>名称</TableCell>
                        <TableCell>密钥前缀</TableCell>
                        <TableCell>绑定知识库</TableCell>
                        <TableCell>权限范围</TableCell>
                        <TableCell>速率限制</TableCell>
                        <TableCell>调用次数</TableCell>
                        <TableCell>状态</TableCell>
                        <TableCell align="right">操作</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {apiKeys.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={8} align="center" sx={{ py: 4, color: 'text.secondary' }}>
                            暂无作用域 API 密钥，点击右上角创建
                          </TableCell>
                        </TableRow>
                      ) : (
                        apiKeys.map((item) => {
                          const revoked = Boolean(item.revoked_at);
                          return (
                            <TableRow key={item.key_uid} hover>
                              <TableCell>
                                <Typography variant="body2" fontWeight={600}>{item.name}</Typography>
                                <Typography variant="caption" color="text.secondary">{item.key_uid}</Typography>
                              </TableCell>
                              <TableCell>
                                <Typography variant="body2" fontFamily="monospace">
                                  {maskKeyPrefix(item.key_prefix)}
                                </Typography>
                              </TableCell>
                              <TableCell>
                                <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                                  {item.kb_ids.map((kb) => (
                                    <Chip key={kb} size="small" label={kb} variant="outlined" />
                                  ))}
                                </Stack>
                              </TableCell>
                              <TableCell>
                                <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                                  {item.permissions.map((perm) => (
                                    <Chip key={perm} size="small" label={perm} sx={{ bgcolor: 'rgba(27, 127, 121, 0.1)' }} />
                                  ))}
                                </Stack>
                              </TableCell>
                              <TableCell>{formatRateLimitLabel(item.rate_limit_rpm)}</TableCell>
                              <TableCell>{item.total_requests}</TableCell>
                              <TableCell>
                                <Chip
                                  size="small"
                                  label={revoked ? '已吊销' : '启用中'}
                                  color={revoked ? 'default' : 'success'}
                                />
                              </TableCell>
                              <TableCell align="right">
                                {!revoked && (
                                  <Tooltip title="立即吊销此密钥">
                                    <IconButton size="small" color="error" onClick={() => void handleRevokeKey(item.key_uid)}>
                                      <RevokeIcon fontSize="small" />
                                    </IconButton>
                                  </Tooltip>
                                )}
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
                      REST 接口调试台
                    </Typography>
                    <Typography variant="body2" color="text.secondary">
                      仅限站内允许的接口路径执行沙箱调试。密钥仅保留在当前页面内存，刷新或关闭页面即清除。
                    </Typography>
                  </Box>

                  <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                    <FormControl size="small" sx={{ minWidth: 120 }}>
                      <InputLabel>方法</InputLabel>
                      <Select
                        label="方法"
                        value={playgroundMethod}
                        onChange={(e) => setPlaygroundMethod(e.target.value as 'GET' | 'POST')}
                      >
                        <MenuItem value="GET">GET</MenuItem>
                        <MenuItem value="POST">POST</MenuItem>
                      </Select>
                    </FormControl>

                    <FormControl size="small" sx={{ minWidth: 280, flex: 1 }}>
                      <InputLabel>接口预设</InputLabel>
                      <Select
                        label="接口预设"
                        value={PLAYGROUND_ALLOWED_PATHS.includes(playgroundPath as (typeof PLAYGROUND_ALLOWED_PATHS)[number]) ? playgroundPath : ''}
                        onChange={(e) => {
                          const p = e.target.value;
                          setPlaygroundPath(p);
                          if (p === '/api/health' || p === '/api/workspace/knowledge-bases') {
                            setPlaygroundMethod('GET');
                          } else {
                            setPlaygroundMethod('POST');
                          }
                        }}
                      >
                        {PLAYGROUND_ALLOWED_PATHS.map((p) => (
                          <MenuItem key={p} value={p}>{p}</MenuItem>
                        ))}
                      </Select>
                    </FormControl>

                    <TextField
                      size="small"
                      label="目标路径"
                      value={playgroundPath}
                      onChange={(e) => setPlaygroundPath(e.target.value)}
                      error={!playgroundPathValidation.valid}
                      helperText={playgroundPathValidation.valid ? '路径符合安全白名单' : playgroundPathValidation.error}
                      sx={{ flex: 1.4 }}
                    />
                  </Stack>

                  <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                    <TextField
                      size="small"
                      type="password"
                      label="API 密钥（仅内存暂存）"
                      placeholder="gi_live_..."
                      value={playgroundApiKey}
                      onChange={(e) => setPlaygroundApiKey(e.target.value)}
                      autoComplete="off"
                      sx={{ flex: 1.4 }}
                    />
                    <TextField
                      size="small"
                      label="知识库 ID (X-KB-ID)"
                      placeholder="例如 kb-alpha"
                      value={playgroundKbId}
                      onChange={(e) => setPlaygroundKbId(e.target.value)}
                      sx={{ flex: 1 }}
                    />
                    <AdminLoadingButton
                      variant="contained"
                      loading={runningPlayground}
                      startIcon={<RunIcon />}
                      label="发送请求"
                      loadingLabel="执行中..."
                      onClick={() => void handleRunPlayground()}
                      sx={{ bgcolor: '#1B7F79', '&:hover': { bgcolor: '#14615d' }, minWidth: 140 }}
                    />
                  </Stack>

                  {playgroundMethod === 'POST' && (
                    <TextField
                      multiline
                      minRows={4}
                      label="JSON 请求体"
                      value={playgroundBodyText}
                      onChange={(e) => setPlaygroundBodyText(e.target.value)}
                      InputProps={{ sx: { fontFamily: 'monospace', fontSize: 13 } }}
                    />
                  )}

                  <Box sx={{ bgcolor: '#0f172a', color: '#e2e8f0', p: 2, borderRadius: 2 }}>
                    <Stack direction="row" justifyContent="space-between" alignItems="center" mb={1}>
                      <Typography variant="caption" color="#94a3b8" fontWeight={600}>
                        cURL 调用示例
                      </Typography>
                      <Button
                        size="small"
                        sx={{ color: '#38bdf8' }}
                        startIcon={<CopyIcon fontSize="small" />}
                        onClick={() => void handleCopyText(curlSnippet, 'cURL 示例')}
                      >
                        复制命令
                      </Button>
                    </Stack>
                    <Box component="pre" sx={{ m: 0, whiteSpace: 'pre-wrap', fontFamily: 'monospace', fontSize: 12 }}>
                      {curlSnippet}
                    </Box>
                  </Box>

                  {playgroundResp && (
                    <Card variant="outlined" sx={{ borderRadius: 2 }}>
                      <CardContent>
                        <Stack direction="row" spacing={1.5} alignItems="center" mb={1.5}>
                          <Chip
                            size="small"
                            label={`HTTP ${playgroundResp.status_code}`}
                            color={playgroundResp.status_code < 400 ? 'success' : 'error'}
                          />
                          <Typography variant="caption" color="text.secondary">
                            耗时 {playgroundResp.latency_ms} ms
                          </Typography>
                        </Stack>
                        <Box
                          component="pre"
                          sx={{
                            m: 0,
                            p: 1.5,
                            bgcolor: '#f8fafc',
                            borderRadius: 1.5,
                            overflow: 'auto',
                            maxHeight: 320,
                            fontFamily: 'monospace',
                            fontSize: 12,
                          }}
                        >
                          {JSON.stringify(playgroundResp.body, null, 2)}
                        </Box>
                      </CardContent>
                    </Card>
                  )}
                </Stack>
              )}

              {activeTab === 2 && (
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Box>
                      <Typography variant="h6" fontWeight={700} color="#0F5132">
                        Web 嵌入式问答组件
                      </Typography>
                      <Typography variant="body2" color="text.secondary">
                        严格校验嵌入来源 Origin 与 CSP frame-ancestors，防止未授权站点盗链或点击劫持。
                      </Typography>
                    </Box>
                    <Button
                      variant="contained"
                      startIcon={<AddIcon />}
                      onClick={openCreateWidget}
                      sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c3f27' } }}
                    >
                      新建嵌入组件
                    </Button>
                  </Stack>

                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>组件名称 / Slug</TableCell>
                        <TableCell>绑定密钥 & 知识库</TableCell>
                        <TableCell>允许来源白名单 (B10 Origin)</TableCell>
                        <TableCell>外观</TableCell>
                        <TableCell>状态</TableCell>
                        <TableCell align="right">操作</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {widgets.length === 0 ? (
                        <TableRow>
                          <TableCell colSpan={6} align="center" sx={{ py: 4, color: 'text.secondary' }}>
                            暂未配置嵌入式组件
                          </TableCell>
                        </TableRow>
                      ) : (
                        widgets.map((widget) => (
                          <TableRow key={widget.widget_uid} hover>
                            <TableCell>
                              <Typography variant="body2" fontWeight={600}>{widget.name}</Typography>
                              <Typography variant="caption" color="text.secondary">{widget.slug} · {widget.widget_uid}</Typography>
                            </TableCell>
                            <TableCell>
                              <Typography variant="caption" display="block">Key: {widget.api_key_uid}</Typography>
                              <Chip size="small" label={widget.kb_id} variant="outlined" />
                            </TableCell>
                            <TableCell>
                              {widget.allowed_origins.length === 0 ? (
                                <Chip size="small" color="warning" label="未配置来源 (默认拒绝嵌入)" />
                              ) : (
                                <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                                  {widget.allowed_origins.map((orig) => (
                                    <Chip key={orig} size="small" label={orig} />
                                  ))}
                                </Stack>
                              )}
                            </TableCell>
                            <TableCell>
                              <Stack direction="row" spacing={1} alignItems="center">
                                <Box sx={{ width: 14, height: 14, borderRadius: '50%', bgcolor: widget.primary_color }} />
                                <Typography variant="caption">{widget.theme_mode}</Typography>
                              </Stack>
                            </TableCell>
                            <TableCell>
                              <Chip size="small" label={widget.is_enabled ? '已启用' : '已停用'} color={widget.is_enabled ? 'success' : 'default'} />
                            </TableCell>
                            <TableCell align="right">
                              <Tooltip title="获取嵌入代码">
                                <IconButton size="small" onClick={() => setSnippetWidget(widget)}>
                                  <CodeIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                              <Tooltip title="打开独立预览">
                                <IconButton
                                  size="small"
                                  component="a"
                                  href={`/embed/${encodeURIComponent(widget.widget_uid)}`}
                                  target="_blank"
                                  rel="noopener noreferrer"
                                >
                                  <OpenInNewIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                              <Tooltip title="编辑">
                                <IconButton size="small" onClick={() => openEditWidget(widget)}>
                                  <EditIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                              <Tooltip title="删除">
                                <IconButton size="small" color="error" onClick={() => void handleDeleteWidget(widget.widget_uid)}>
                                  <DeleteIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            </TableCell>
                          </TableRow>
                        ))
                      )}
                    </TableBody>
                  </Table>
                </Stack>
              )}
            </CardContent>
          </Card>
        </Stack>

        {/* Create API Key Dialog */}
        <Dialog open={createKeyOpen} onClose={() => setCreateKeyOpen(false)} maxWidth="sm" fullWidth>
          <DialogTitle>新建作用域 API 密钥</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2} sx={{ pt: 0.5 }}>
              <TextField
                label="密钥名称"
                placeholder="例如：客服门户只读密钥"
                value={keyName}
                onChange={(e) => setKeyName(e.target.value)}
                required
              />
              <TextField
                label="用途说明"
                value={keyDescription}
                onChange={(e) => setKeyDescription(e.target.value)}
              />
              <TextField
                label="绑定知识库 ID（逗号或换行分隔）"
                placeholder="kb-alpha, kb-beta"
                value={keyKbIdsText}
                onChange={(e) => setKeyKbIdsText(e.target.value)}
                required
              />
              <Box>
                <Typography variant="subtitle2" gutterBottom>允许权限</Typography>
                <FormGroup row>
                  {API_KEY_AVAILABLE_PERMISSIONS.map((perm) => (
                    <FormControlLabel
                      key={perm.code}
                      control={
                        <Checkbox
                          size="small"
                          checked={keyPermissions.includes(perm.code)}
                          onChange={(e) => {
                            if (e.target.checked) {
                              setKeyPermissions((prev) => [...prev, perm.code]);
                            } else {
                              setKeyPermissions((prev) => prev.filter((p) => p !== perm.code));
                            }
                          }}
                        />
                      }
                      label={perm.label}
                    />
                  ))}
                </FormGroup>
              </Box>
              <TextField
                type="number"
                label="每分钟请求上限 (1 - 6000 RPM)"
                value={keyRpm}
                onChange={(e) => setKeyRpm(Number(e.target.value) || 60)}
                inputProps={{ min: 1, max: 6000 }}
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setCreateKeyOpen(false)}>取消</Button>
            <AdminLoadingButton
              loading={savingKey}
              variant="contained"
              label="生成密钥"
              loadingLabel="生成中..."
              onClick={() => void handleCreateKey()}
            />
          </DialogActions>
        </Dialog>

        {/* Copy-Once Plaintext Reveal Dialog (ADV-19A-02) */}
        <Dialog
          open={Boolean(revealedSecret)}
          onClose={() => {
            setRevealedSecret(null);
            setRevealedKeyMeta(null);
          }}
          maxWidth="sm"
          fullWidth
        >
          <DialogTitle>API 密钥已生成</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2}>
              <Alert severity="warning">
                请立即复制此密钥，关闭后将无法再次查看
              </Alert>
              {revealedKeyMeta && (
                <Typography variant="body2" color="text.secondary">
                  名称：{revealedKeyMeta.name} ({revealedKeyMeta.key_uid})
                </Typography>
              )}
              <TextField
                fullWidth
                value={revealedSecret || ''}
                InputProps={{
                  readOnly: true,
                  sx: { fontFamily: 'monospace', fontWeight: 700 },
                  endAdornment: (
                    <IconButton onClick={() => revealedSecret && void handleCopyText(revealedSecret, 'API 密钥')}>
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
                setRevealedKeyMeta(null);
              }}
            >
              我已安全保存，关闭窗口
            </Button>
          </DialogActions>
        </Dialog>

        {/* Create / Edit Embed Widget Dialog */}
        <Dialog open={widgetDialogOpen} onClose={() => setWidgetDialogOpen(false)} maxWidth="sm" fullWidth>
          <DialogTitle>{editingWidget ? '编辑嵌入式问答组件' : '新建嵌入式问答组件'}</DialogTitle>
          <DialogContent dividers>
            <Stack spacing={2} sx={{ pt: 0.5 }}>
              <TextField label="组件名称" value={wName} onChange={(e) => setWName(e.target.value)} required />
              <TextField
                label="Slug 标识"
                placeholder="support-portal"
                value={wSlug}
                onChange={(e) => setWSlug(e.target.value)}
                required
              />
              <FormControl fullWidth size="small">
                <InputLabel>绑定 API 密钥</InputLabel>
                <Select label="绑定 API 密钥" value={wApiKeyUid} onChange={(e) => setWApiKeyUid(e.target.value)}>
                  {activeKeys.map((k) => (
                    <MenuItem key={k.key_uid} value={k.key_uid}>
                      {k.name} ({k.key_uid})
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              <TextField label="绑定知识库 ID" value={wKbId} onChange={(e) => setWKbId(e.target.value)} required />
              <Divider />
              <TextField label="窗口标题" value={wTitle} onChange={(e) => setWTitle(e.target.value)} />
              <TextField label="欢迎语" value={wWelcome} onChange={(e) => setWWelcome(e.target.value)} multiline minRows={2} />
              <Stack direction="row" spacing={2}>
                <FormControl size="small" sx={{ flex: 1 }}>
                  <InputLabel>主题模式</InputLabel>
                  <Select label="主题模式" value={wThemeMode} onChange={(e) => setWThemeMode(e.target.value as EmbedThemeMode)}>
                    <MenuItem value="light">浅色 (light)</MenuItem>
                    <MenuItem value="dark">深色 (dark)</MenuItem>
                    <MenuItem value="auto">跟随系统 (auto)</MenuItem>
                  </Select>
                </FormControl>
                <TextField
                  size="small"
                  label="主题色 (#RRGGBB)"
                  value={wPrimaryColor}
                  onChange={(e) => setWPrimaryColor(e.target.value)}
                  sx={{ flex: 1 }}
                />
              </Stack>
              <TextField
                label="允许嵌入的来源 Origin（每行一个，禁止通配符或路径）"
                placeholder="https://portal.example.com"
                multiline
                minRows={3}
                value={wOriginsText}
                onChange={(e) => setWOriginsText(e.target.value)}
                error={hasInvalidOrigin}
                helperText={
                  hasInvalidOrigin
                    ? parsedOriginChecks.find((c) => !c.valid)?.error || '存在不合法 Origin'
                    : '仅允许精确协议+域名+可选非默认端口，如 https://docs.example.com'
                }
              />
              <FormControlLabel
                control={<Switch checked={wEnabled} onChange={(e) => setWEnabled(e.target.checked)} />}
                label="启用此嵌入组件"
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setWidgetDialogOpen(false)}>取消</Button>
            <AdminLoadingButton
              loading={savingWidget}
              variant="contained"
              disabled={hasInvalidOrigin}
              label="保存配置"
              loadingLabel="保存中..."
              onClick={() => void handleSaveWidget()}
            />
          </DialogActions>
        </Dialog>

        {/* Embed Iframe Snippet Dialog */}
        <Dialog open={Boolean(snippetWidget)} onClose={() => setSnippetWidget(null)} maxWidth="sm" fullWidth>
          <DialogTitle>嵌入代码片段</DialogTitle>
          <DialogContent dividers>
            {snippetWidget && (
              <Stack spacing={2}>
                <Typography variant="body2" color="text.secondary">
                  将以下代码放入白名单站点的 HTML 中，浏览器的 CSP frame-ancestors 将同步保护该组件。
                </Typography>
                <TextField
                  multiline
                  minRows={4}
                  value={buildEmbedSnippet(snippetWidget.widget_uid, originOriginBase, snippetWidget.title)}
                  InputProps={{ readOnly: true, sx: { fontFamily: 'monospace', fontSize: 12 } }}
                />
              </Stack>
            )}
          </DialogContent>
          <DialogActions>
            {snippetWidget && (
              <Button
                startIcon={<CopyIcon />}
                onClick={() =>
                  void handleCopyText(
                    buildEmbedSnippet(snippetWidget.widget_uid, originOriginBase, snippetWidget.title),
                    '嵌入代码'
                  )
                }
              >
                复制 HTML
              </Button>
            )}
            <Button variant="contained" onClick={() => setSnippetWidget(null)}>关闭</Button>
          </DialogActions>
        </Dialog>
      </Container>
    </AdminLayout>
  );
};

export default DeveloperPortalPage;
