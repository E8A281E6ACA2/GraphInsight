import { useCallback, useEffect, useState } from 'react';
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
  Divider,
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
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  CompareArrows as CompareIcon,
  ContentCopy as CopyIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  NetworkCheck as ProbeIcon,
  Refresh as RefreshIcon,
  Star as DefaultIcon,
  Terminal as DeployIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  compareParserEngines,
  createParserEngine,
  deleteParserEngine,
  fetchParserDeployGuide,
  listParserEngines,
  probeParserEngine,
  setDefaultParserEngine,
  updateParserEngine,
} from '../../services/parserEngineService';
import {
  formatParserExtensions,
  getDeploymentModeMeta,
  getProviderDefaults,
  sanitizeCompareMarkdown,
  validateParserEngineForm,
  type ParserCompareResponse,
  type ParserDeployGuideResponse,
  type ParserEngineItem,
} from '../../services/parserEngineUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const PROVIDERS = ['native', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'markitdown', 'asr'] as const;

export default function ParserEnginesPage() {
  const [tab, setTab] = useState<'engines' | 'compare' | 'deploy'>('engines');
  const [engines, setEngines] = useState<ParserEngineItem[]>([]);
  const [guide, setGuide] = useState<ParserDeployGuideResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [comparing, setComparing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  // Add/Edit dialog
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingUid, setEditingUid] = useState<string | undefined>(undefined);
  const [nameInput, setNameInput] = useState('');
  const [providerInput, setProviderInput] = useState('mineru');
  const [modeInput, setModeInput] = useState('local_self_hosted');
  const [baseUrlInput, setBaseUrlInput] = useState('http://127.0.0.1:8009');
  const [endpointInput, setEndpointInput] = useState('/file_parse');
  const [apiKeyInput, setApiKeyInput] = useState('');
  const [clearKeyInput, setClearKeyInput] = useState(false);
  const [fallbackInput, setFallbackInput] = useState('fallback_native');
  const [timeoutInput, setTimeoutInput] = useState(120);
  const [extsInput, setExtsInput] = useState('pdf, docx, md, txt');

  // Compare tab
  const [compareEngineUid, setCompareEngineUid] = useState('');
  const [compareFilename, setCompareFilename] = useState('architecture-sample.pdf');
  const [compareText, setCompareText] = useState('# 文档解析测试\n\n测试表格、公式与段落结构提取对比。');
  const [compareResult, setCompareResult] = useState<ParserCompareResponse | null>(null);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [engList, deployGuide] = await Promise.all([listParserEngines(), fetchParserDeployGuide()]);
      setEngines(engList);
      setGuide(deployGuide);
      if (engList.length > 0 && !compareEngineUid) {
        const nonBuiltin = engList.find((e) => !e.is_builtin) || engList[0];
        setCompareEngineUid(nonBuiltin.engine_uid);
      }
    } catch (err) {
      setError(getErrorMessage(err, '加载解析引擎配置失败'));
    } finally {
      setLoading(false);
    }
  }, [compareEngineUid]);

  useEffect(() => {
    void loadData();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const openCreate = () => {
    setEditingUid(undefined);
    setNameInput('');
    setProviderInput('mineru');
    setModeInput('local_self_hosted');
    setBaseUrlInput('http://127.0.0.1:8009');
    setEndpointInput('/file_parse');
    setApiKeyInput('');
    setClearKeyInput(false);
    setFallbackInput('fallback_native');
    setTimeoutInput(120);
    setExtsInput('pdf, png, jpg');
    setDialogOpen(true);
  };

  const openEdit = (item: ParserEngineItem) => {
    setEditingUid(item.engine_uid);
    setNameInput(item.name);
    setProviderInput(item.provider);
    setModeInput(item.deployment_mode);
    setBaseUrlInput(item.base_url);
    setEndpointInput(item.endpoint_path);
    setApiKeyInput('');
    setClearKeyInput(false);
    setFallbackInput(item.fallback_policy);
    setTimeoutInput(item.timeout_seconds);
    setExtsInput(formatParserExtensions(item.supported_extensions));
    setDialogOpen(true);
  };

  const handleProviderOrModeChange = (nextProvider: string, nextMode: string) => {
    setProviderInput(nextProvider);
    setModeInput(nextMode);
    if (!editingUid) {
      const defaults = getProviderDefaults(nextProvider, nextMode);
      setEndpointInput(defaults.endpoint_path);
      if (nextMode !== 'builtin') {
        setBaseUrlInput(defaults.base_url_placeholder);
      } else {
        setBaseUrlInput('');
      }
      setExtsInput(defaults.supported_extensions.join(', '));
    }
  };

  const handleSave = async () => {
    const valErr = validateParserEngineForm({
      name: nameInput,
      provider: providerInput,
      deployment_mode: modeInput,
      base_url: baseUrlInput,
      timeout_seconds: timeoutInput,
    });
    if (valErr) {
      setError(valErr);
      return;
    }
    const extList = extsInput
      .split(',')
      .map((s) => s.trim().toLowerCase())
      .filter(Boolean);

    setSaving(true);
    setError(null);
    try {
      if (editingUid) {
        await updateParserEngine(editingUid, {
          name: nameInput.trim(),
          provider: providerInput,
          deployment_mode: modeInput,
          base_url: baseUrlInput.trim(),
          endpoint_path: endpointInput.trim(),
          api_key: apiKeyInput.trim() || undefined,
          clear_api_key: clearKeyInput,
          supported_extensions: extList,
          fallback_policy: fallbackInput,
          timeout_seconds: timeoutInput,
        });
        setNotice('解析引擎已更新');
      } else {
        await createParserEngine({
          name: nameInput.trim(),
          provider: providerInput,
          deployment_mode: modeInput,
          base_url: baseUrlInput.trim(),
          endpoint_path: endpointInput.trim(),
          api_key: apiKeyInput.trim() || undefined,
          supported_extensions: extList,
          fallback_policy: fallbackInput,
          timeout_seconds: timeoutInput,
        });
        setNotice('已新增解析引擎');
      }
      setDialogOpen(false);
      await loadData();
    } catch (err) {
      setError(getErrorMessage(err, '保存解析引擎失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleProbe = async (uid: string) => {
    setError(null);
    try {
      const updated = await probeParserEngine(uid);
      setNotice(`探测完成: ${updated.name} (${updated.last_health_status || 'unknown'})`);
      await loadData();
    } catch (err) {
      setError(getErrorMessage(err, '连通性探测失败'));
    }
  };

  const handleSetDefault = async (uid: string) => {
    setError(null);
    try {
      const updated = await setDefaultParserEngine(uid);
      setNotice(`已将「${updated.name}」设为默认解析引擎`);
      await loadData();
    } catch (err) {
      setError(getErrorMessage(err, '设置默认引擎失败'));
    }
  };

  const handleDelete = async (item: ParserEngineItem) => {
    setError(null);
    try {
      await deleteParserEngine(item.engine_uid);
      setNotice(`已移除引擎「${item.name}」`);
      await loadData();
    } catch (err) {
      setError(getErrorMessage(err, '删除引擎失败'));
    }
  };

  const handleCompare = async () => {
    if (!compareEngineUid) {
      setError('请选择对比的目标引擎');
      return;
    }
    setComparing(true);
    setError(null);
    try {
      const res = await compareParserEngines({
        filename: compareFilename.trim() || 'sample.txt',
        sample_text: compareText,
        engine_uid: compareEngineUid,
      });
      setCompareResult(res);
    } catch (err) {
      setError(getErrorMessage(err, '对比解析失败'));
    } finally {
      setComparing(false);
    }
  };

  const handleCopyCompose = async () => {
    if (guide?.compose_yaml && navigator.clipboard) {
      await navigator.clipboard.writeText(guide.compose_yaml);
      setNotice('Docker Compose 模板已复制到剪贴板');
    }
  };

  return (
    <AdminLayout
      title="解析引擎"
      subtitle="统一管理内置文档解析、本地私有 MinerU 服务与云端 API 引擎，支持降级策略与单文件对比"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadData()} disabled={loading}>
            刷新
          </Button>
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={openCreate}
            sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
          >
            接入新引擎
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          <Tabs value={tab} onChange={(_, val) => setTab(val)}>
            <Tab value="engines" label="解析引擎配置" />
            <Tab value="compare" icon={<CompareIcon fontSize="small" />} iconPosition="start" label="单文件效果对比" />
            <Tab value="deploy" icon={<DeployIcon fontSize="small" />} iconPosition="start" label="本地私有部署指南" />
          </Tabs>

          {tab === 'engines' && (
            <Card variant="outlined">
              <CardContent>
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>引擎名称</TableCell>
                      <TableCell>提供商 / 模式</TableCell>
                      <TableCell>端点 / 密钥</TableCell>
                      <TableCell>降级策略</TableCell>
                      <TableCell>健康状态</TableCell>
                      <TableCell align="right">操作</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {engines.map((item) => {
                      const modeMeta = getDeploymentModeMeta(item.deployment_mode);
                      return (
                        <TableRow key={item.engine_uid}>
                          <TableCell>
                            <Stack direction="row" spacing={1} alignItems="center">
                              <Typography variant="body2" fontWeight={600}>{item.name}</Typography>
                              {item.is_default && <Chip size="small" color="success" icon={<DefaultIcon />} label="默认" />}
                              {item.is_builtin && <Chip size="small" variant="outlined" label="内置" />}
                            </Stack>
                            <Typography variant="caption" color="text.secondary">
                              支持格式: {formatParserExtensions(item.supported_extensions)}
                            </Typography>
                          </TableCell>
                          <TableCell>
                            <Stack spacing={0.5}>
                              <Typography variant="body2">{item.provider}</Typography>
                              <Chip size="small" color={modeMeta.color} label={modeMeta.label} sx={{ width: 'fit-content' }} />
                            </Stack>
                          </TableCell>
                          <TableCell>
                            <Typography variant="caption" display="block">
                              {item.base_url ? `${item.base_url}${item.endpoint_path}` : '本地进程内'}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              {item.has_api_key ? `密钥: ${item.api_key_masked}` : '无密钥'}
                            </Typography>
                          </TableCell>
                          <TableCell>
                            <Chip
                              size="small"
                              color={item.fallback_policy === 'strict_fail' ? 'warning' : 'default'}
                              label={item.fallback_policy === 'strict_fail' ? '严格失败' : '回退内置'}
                            />
                          </TableCell>
                          <TableCell>
                            <Chip
                              size="small"
                              color={
                                item.last_health_status === 'healthy'
                                  ? 'success'
                                  : item.last_health_status === 'degraded'
                                  ? 'warning'
                                  : item.last_health_status
                                  ? 'error'
                                  : 'default'
                              }
                              label={item.last_health_status || '未探测'}
                            />
                          </TableCell>
                          <TableCell align="right">
                            <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                              <Button size="small" startIcon={<ProbeIcon />} onClick={() => void handleProbe(item.engine_uid)}>
                                探测
                              </Button>
                              {!item.is_default && (
                                <Button size="small" onClick={() => void handleSetDefault(item.engine_uid)} sx={{ color: '#0F5132' }}>
                                  设为默认
                                </Button>
                              )}
                              <IconButton size="small" onClick={() => openEdit(item)}>
                                <EditIcon fontSize="small" />
                              </IconButton>
                              {!item.is_builtin && (
                                <IconButton size="small" color="error" onClick={() => void handleDelete(item)}>
                                  <DeleteIcon fontSize="small" />
                                </IconButton>
                              )}
                            </Stack>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>
          )}

          {tab === 'compare' && (
            <Stack spacing={2}>
              <Card variant="outlined">
                <CardContent>
                  <Stack spacing={2}>
                    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                      <TextField
                        label="样本文档名"
                        value={compareFilename}
                        onChange={(e) => setCompareFilename(e.target.value)}
                        size="small"
                        sx={{ minWidth: 220 }}
                      />
                      <FormControl size="small" sx={{ minWidth: 260 }}>
                        <InputLabel>对比候选引擎</InputLabel>
                        <Select label="对比候选引擎" value={compareEngineUid} onChange={(e) => setCompareEngineUid(String(e.target.value))}>
                          {engines.map((e) => (
                            <MenuItem key={e.engine_uid} value={e.engine_uid}>
                              {e.name} ({e.provider})
                            </MenuItem>
                          ))}
                        </Select>
                      </FormControl>
                      <AdminLoadingButton
                        variant="contained"
                        loading={comparing}
                        label="开始双路对比"
                        loadingLabel="解析对比中..."
                        startIcon={<CompareIcon />}
                        onClick={() => void handleCompare()}
                        sx={{ bgcolor: '#0F5132' }}
                      />
                    </Stack>
                    <TextField
                      label="文档文本样本 (<= 2 MiB)"
                      value={compareText}
                      onChange={(e) => setCompareText(e.target.value)}
                      multiline
                      minRows={4}
                      fullWidth
                    />
                  </Stack>
                </CardContent>
              </Card>

              {compareResult && (
                <Stack spacing={2}>
                  {compareResult.fallback_applied && (
                    <Alert severity="warning">
                      目标引擎不可用，已按降级策略自动回退至内置解析：{compareResult.fallback_reason}
                    </Alert>
                  )}
                  <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 2 }}>
                    <Card variant="outlined">
                      <CardContent>
                        <Typography variant="subtitle2" sx={{ mb: 1 }}>
                          内置基线 ({compareResult.baseline.char_count} 字符 · {compareResult.baseline.latency_ms} ms)
                        </Typography>
                        <Divider sx={{ mb: 1 }} />
                        <Box component="pre" sx={{ whiteSpace: 'pre-wrap', fontSize: '0.88rem', m: 0 }}>
                          {sanitizeCompareMarkdown(compareResult.baseline.markdown)}
                        </Box>
                      </CardContent>
                    </Card>
                    <Card variant="outlined">
                      <CardContent>
                        <Typography variant="subtitle2" sx={{ mb: 1 }}>
                          {compareResult.engine_name} ({compareResult.candidate.char_count} 字符 · {compareResult.candidate.latency_ms} ms)
                        </Typography>
                        <Divider sx={{ mb: 1 }} />
                        <Box component="pre" sx={{ whiteSpace: 'pre-wrap', fontSize: '0.88rem', m: 0 }}>
                          {sanitizeCompareMarkdown(compareResult.candidate.markdown)}
                        </Box>
                      </CardContent>
                    </Card>
                  </Box>
                </Stack>
              )}
            </Stack>
          )}

          {tab === 'deploy' && guide && (
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Alert severity="info">{guide.security_note}</Alert>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Typography variant="subtitle1" fontWeight={600}>
                      MinerU 私有部署 Compose 模板 (端口 {guide.service_port})
                    </Typography>
                    <Button size="small" startIcon={<CopyIcon />} onClick={() => void handleCopyCompose()}>
                      复制 YAML
                    </Button>
                  </Stack>
                  <Box component="pre" sx={{ p: 2, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e0e7e4', overflowX: 'auto', m: 0 }}>
                    {guide.compose_yaml}
                  </Box>
                  <Typography variant="body2">
                    启动命令：<code>{guide.cli_start_command}</code> （无 GPU 时可设置 <code>{guide.cpu_fallback_env}</code>）
                  </Typography>
                  <Typography variant="body2" color="text.secondary">
                    部署完成后，在「解析引擎配置」中新增引擎并选择「本地私有服务」，填写地址 <code>{guide.recommended_url}</code> 与路径 <code>{guide.endpoint_path}</code>，点击「探测」确认状态为 healthy 即可启用。
                  </Typography>
                </Stack>
              </CardContent>
            </Card>
          )}
        </Stack>
      </Container>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingUid ? '编辑解析引擎' : '接入新解析引擎'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField label="引擎名称" value={nameInput} onChange={(e) => setNameInput(e.target.value)} size="small" fullWidth />
            <FormControl size="small" fullWidth>
              <InputLabel>引擎类型</InputLabel>
              <Select label="引擎类型" value={providerInput} onChange={(e) => handleProviderOrModeChange(String(e.target.value), modeInput)}>
                {PROVIDERS.map((p) => <MenuItem key={p} value={p}>{p}</MenuItem>)}
              </Select>
            </FormControl>
            <FormControl size="small" fullWidth>
              <InputLabel>部署模式</InputLabel>
              <Select label="部署模式" value={modeInput} onChange={(e) => handleProviderOrModeChange(providerInput, String(e.target.value))}>
                <MenuItem value="local_self_hosted">本地私有服务</MenuItem>
                <MenuItem value="cloud_api">云端 API</MenuItem>
                <MenuItem value="builtin">系统内置</MenuItem>
              </Select>
            </FormControl>
            {modeInput !== 'builtin' && (
              <>
                <TextField label="服务地址 Base URL" value={baseUrlInput} onChange={(e) => setBaseUrlInput(e.target.value)} size="small" fullWidth />
                <TextField label="解析路径 Endpoint Path" value={endpointInput} onChange={(e) => setEndpointInput(e.target.value)} size="small" fullWidth />
                <TextField
                  label={editingUid ? '更新 API Key (留空保留原密钥)' : 'API Key (可选)'}
                  type="password"
                  value={apiKeyInput}
                  onChange={(e) => setApiKeyInput(e.target.value)}
                  size="small"
                  fullWidth
                />
                {editingUid && (
                  <FormControlLabel
                    control={<Switch checked={clearKeyInput} onChange={(e) => setClearKeyInput(e.target.checked)} />}
                    label="清除已存 API Key"
                  />
                )}
              </>
            )}
            <FormControl size="small" fullWidth>
              <InputLabel>失败降级策略</InputLabel>
              <Select label="失败降级策略" value={fallbackInput} onChange={(e) => setFallbackInput(String(e.target.value))}>
                <MenuItem value="fallback_native">失败时自动回退内置解析</MenuItem>
                <MenuItem value="strict_fail">严格失败并报错</MenuItem>
              </Select>
            </FormControl>
            <TextField
              label="超时时间 (秒, 5-600)"
              type="number"
              value={timeoutInput}
              onChange={(e) => setTimeoutInput(Number(e.target.value) || 120)}
              size="small"
              fullWidth
            />
            <TextField label="支持扩展名 (逗号分隔)" value={extsInput} onChange={(e) => setExtsInput(e.target.value)} size="small" fullWidth />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>取消</Button>
          <AdminLoadingButton variant="contained" loading={saving} label="保存" loadingLabel="保存中..." onClick={() => void handleSave()} sx={{ bgcolor: '#0F5132' }} />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
