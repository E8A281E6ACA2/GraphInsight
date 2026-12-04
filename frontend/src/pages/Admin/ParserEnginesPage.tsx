import { useCallback, useEffect, useMemo, useState } from 'react';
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
  Tabs,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  CheckCircleOutline as AvailableIcon,
  CompareArrows as CompareIcon,
  ContentCopy as CopyIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  ErrorOutline as UnavailableIcon,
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
  probeAllParserEngines,
  probeParserEngine,
  setDefaultParserEngine,
  updateParserEngine,
} from '../../services/parserEngineService';
import {
  PARSER_MATRIX_PRESETS,
  formatParserExtensions,
  getDeploymentModeMeta,
  getParserAvailability,
  getProviderDefaults,
  sanitizeCompareMarkdown,
  validateParserEngineForm,
  type ParserCompareResponse,
  type ParserDeployGuideResponse,
  type ParserEngineItem,
  type ParserMatrixPreset,
} from '../../services/parserEngineUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const PROVIDERS = ['native', 'markitdown', 'paddleocr_vl', 'mineru', 'doc2x', 'docreader', 'vlm_ocr', 'asr'] as const;

export default function ParserEnginesPage() {
  const [tab, setTab] = useState<'engines' | 'compare' | 'deploy'>('engines');
  const [engines, setEngines] = useState<ParserEngineItem[]>([]);
  const [guide, setGuide] = useState<ParserDeployGuideResponse | null>(null);
  const [loading, setLoading] = useState(false);
  const [probingAll, setProbingAll] = useState(false);
  const [probingUid, setProbingUid] = useState<string | null>(null);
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

  const matrixSummary = useMemo(() => {
    let available = 0;
    let unavailable = 0;
    let unprobed = 0;
    for (const eng of engines) {
      const st = getParserAvailability(eng);
      if (st.status === 'available') {
        available++;
      } else if (st.status === 'unavailable') {
        unavailable++;
      } else {
        unprobed++;
      }
    }
    return { total: engines.length, available, unavailable, unprobed };
  }, [engines]);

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

  const handleApplyPreset = async (preset: ParserMatrixPreset) => {
    setError(null);
    if (preset.deployment_mode === 'builtin') {
      const existing = engines.find(
        (e) => e.provider === preset.provider && e.deployment_mode === 'builtin'
      );
      if (existing) {
        setNotice(`「${existing.name}」已在解析矩阵中就绪`);
        return;
      }
      setSaving(true);
      try {
        await createParserEngine({
          name: preset.name,
          provider: preset.provider,
          deployment_mode: preset.deployment_mode,
          base_url: '',
          endpoint_path: '',
          supported_extensions: preset.supported_extensions,
          fallback_policy: 'fallback_native',
          timeout_seconds: 60,
        });
        setNotice(`已启用轻量内置引擎「${preset.name}」`);
        await loadData();
      } catch (err) {
        setError(getErrorMessage(err, '启用内置解析引擎失败'));
      } finally {
        setSaving(false);
      }
      return;
    }

    setEditingUid(undefined);
    setNameInput(preset.name);
    setProviderInput(preset.provider);
    setModeInput(preset.deployment_mode);
    setBaseUrlInput(preset.base_url);
    setEndpointInput(preset.endpoint_path);
    setApiKeyInput('');
    setClearKeyInput(false);
    setFallbackInput('fallback_native');
    setTimeoutInput(120);
    setExtsInput(preset.supported_extensions.join(', '));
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
    setProbingUid(uid);
    setError(null);
    try {
      const updated = await probeParserEngine(uid);
      const avail = getParserAvailability(updated);
      setNotice(`探测完成: ${updated.name} -> ${avail.label}`);
      await loadData();
    } catch (err) {
      setError(getErrorMessage(err, '连通性探测失败'));
    } finally {
      setProbingUid(null);
    }
  };

  const handleProbeAll = async () => {
    setProbingAll(true);
    setError(null);
    try {
      const res = await probeAllParserEngines();
      setEngines(res.items || []);
      setNotice(
        `实时状态探测完成：共 ${res.summary.total} 个引擎，可用 ${res.summary.available} 个，不可用 ${res.summary.unavailable} 个`
      );
    } catch (err) {
      setError(getErrorMessage(err, '批量探测解析引擎失败'));
    } finally {
      setProbingAll(false);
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

  const copyText = async (text: string, label: string) => {
    if (text && navigator.clipboard) {
      await navigator.clipboard.writeText(text);
      setNotice(`${label}已复制到剪贴板`);
    }
  };

  return (
    <AdminLayout
      title="解析引擎矩阵"
      subtitle="卡片化管理内置轻量解析（Native / MarkItDown）、PaddleOCR-VL（云端 API / 本地私有）与 MinerU 引擎，支持实时可用性探测与双路对比"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadData()} disabled={loading}>
            刷新
          </Button>
          <AdminLoadingButton
            variant="outlined"
            loading={probingAll}
            label="实时探测全部"
            loadingLabel="探测中..."
            startIcon={<ProbeIcon />}
            onClick={() => void handleProbeAll()}
          />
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
        <Stack spacing={2.5}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          <Tabs value={tab} onChange={(_, val) => setTab(val)}>
            <Tab value="engines" label="解析引擎矩阵" />
            <Tab value="compare" icon={<CompareIcon fontSize="small" />} iconPosition="start" label="单文件效果对比" />
            <Tab value="deploy" icon={<DeployIcon fontSize="small" />} iconPosition="start" label="部署与 API 接入指引" />
          </Tabs>

          {tab === 'engines' && (
            <Stack spacing={2.5}>
              {/* Matrix Summary Bar */}
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(4, 1fr)' }, gap: 1.5 }}>
                <Card variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Typography variant="caption" color="text.secondary">已配置引擎</Typography>
                    <Typography variant="h5" fontWeight={700}>{matrixSummary.total}</Typography>
                  </CardContent>
                </Card>
                <Card variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Typography variant="caption" color="text.secondary">实时可用</Typography>
                    <Typography variant="h5" fontWeight={700} color="success.main">{matrixSummary.available}</Typography>
                  </CardContent>
                </Card>
                <Card variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Typography variant="caption" color="text.secondary">不可用 / 异常</Typography>
                    <Typography variant="h5" fontWeight={700} color="error.main">{matrixSummary.unavailable}</Typography>
                  </CardContent>
                </Card>
                <Card variant="outlined">
                  <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                    <Typography variant="caption" color="text.secondary">待探测</Typography>
                    <Typography variant="h5" fontWeight={700} color="text.secondary">{matrixSummary.unprobed}</Typography>
                  </CardContent>
                </Card>
              </Box>

              {/* Configured Engines Card Matrix */}
              <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: 'repeat(2, 1fr)', xl: 'repeat(3, 1fr)' }, gap: 2 }}>
                {engines.map((item) => {
                  const modeMeta = getDeploymentModeMeta(item.deployment_mode);
                  const availability = getParserAvailability(item);
                  const isProbing = probingUid === item.engine_uid || probingAll;
                  return (
                    <Card
                      key={item.engine_uid}
                      variant="outlined"
                      sx={{
                        display: 'flex',
                        flexDirection: 'column',
                        justifyContent: 'space-between',
                        borderColor: item.is_default ? '#0F5132' : undefined,
                        borderWidth: item.is_default ? 2 : 1,
                      }}
                    >
                      <CardContent>
                        <Stack spacing={1.25}>
                          <Stack direction="row" justifyContent="space-between" alignItems="flex-start" spacing={1}>
                            <Box sx={{ minWidth: 0 }}>
                              <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
                                <Typography variant="subtitle1" fontWeight={700} noWrap>
                                  {item.name}
                                </Typography>
                                {item.is_default && (
                                  <Chip size="small" color="success" icon={<DefaultIcon />} label="默认" />
                                )}
                                {item.is_builtin && <Chip size="small" variant="outlined" label="内置" />}
                              </Stack>
                              <Typography variant="caption" color="text.secondary" fontFamily="monospace">
                                {item.provider} · {item.engine_uid}
                              </Typography>
                            </Box>
                            <Chip
                              size="small"
                              color={availability.color}
                              icon={availability.available ? <AvailableIcon /> : <UnavailableIcon />}
                              label={availability.label}
                            />
                          </Stack>

                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            <Chip size="small" color={modeMeta.color} label={modeMeta.label} />
                            <Chip
                              size="small"
                              variant="outlined"
                              color={item.fallback_policy === 'strict_fail' ? 'warning' : 'default'}
                              label={item.fallback_policy === 'strict_fail' ? '失败报错' : '回退内置'}
                            />
                            <Chip size="small" variant="outlined" label={`超时 ${item.timeout_seconds}s`} />
                          </Stack>

                          <Box sx={{ p: 1.25, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e6ece9' }}>
                            <Typography variant="caption" color="text.secondary" display="block">
                              接入端点：{item.base_url ? `${item.base_url}${item.endpoint_path}` : '本地进程内直接执行'}
                            </Typography>
                            <Typography variant="caption" color="text.secondary" display="block">
                              认证凭据：{item.has_api_key ? item.api_key_masked : '无密钥'}
                              {item.last_health_version ? ` · 版本: ${item.last_health_version}` : ''}
                            </Typography>
                            {item.last_health_error && (
                              <Typography variant="caption" color="error.main" display="block" sx={{ mt: 0.5 }}>
                                诊断：{item.last_health_error}
                              </Typography>
                            )}
                          </Box>

                          <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap>
                            {(item.supported_extensions || []).map((ext) => (
                              <Chip key={ext} size="small" label={`.${ext}`} sx={{ height: 20, fontSize: '0.72rem' }} />
                            ))}
                          </Stack>
                        </Stack>
                      </CardContent>

                      <Box sx={{ px: 2, pb: 1.5, pt: 0.5, borderTop: '1px solid rgba(0,0,0,0.06)' }}>
                        <Stack direction="row" justifyContent="space-between" alignItems="center">
                          <Stack direction="row" spacing={0.5}>
                            <AdminLoadingButton
                              size="small"
                              loading={isProbing}
                              label="探测"
                              loadingLabel="探测中"
                              startIcon={<ProbeIcon />}
                              onClick={() => void handleProbe(item.engine_uid)}
                            />
                            {!item.is_default && (
                              <Button size="small" onClick={() => void handleSetDefault(item.engine_uid)} sx={{ color: '#0F5132' }}>
                                设为默认
                              </Button>
                            )}
                          </Stack>
                          <Stack direction="row" spacing={0.5}>
                            <IconButton size="small" onClick={() => openEdit(item)} aria-label={`edit-${item.engine_uid}`}>
                              <EditIcon fontSize="small" />
                            </IconButton>
                            {!item.is_builtin && (
                              <IconButton size="small" color="error" onClick={() => void handleDelete(item)} aria-label={`delete-${item.engine_uid}`}>
                                <DeleteIcon fontSize="small" />
                              </IconButton>
                            )}
                          </Stack>
                        </Stack>
                      </Box>
                    </Card>
                  );
                })}
              </Box>

              {/* Quick-Add Matrix Presets */}
              <Card variant="outlined">
                <CardContent>
                  <Stack spacing={1.5}>
                    <Box>
                      <Typography variant="subtitle1" fontWeight={700}>推荐适配器快捷接入矩阵</Typography>
                      <Typography variant="caption" color="text.secondary">
                        一键启用轻量内置 MarkItDown，或快速按模板配置 PaddleOCR-VL（云端 API / 本地服务）与 MinerU 引擎
                      </Typography>
                    </Box>
                    <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: 'repeat(2, 1fr)', xl: 'repeat(4, 1fr)' }, gap: 1.5 }}>
                      {PARSER_MATRIX_PRESETS.map((preset) => {
                        const alreadyExists = engines.some(
                          (e) => e.provider === preset.provider && e.deployment_mode === preset.deployment_mode
                        );
                        return (
                          <Card key={preset.id} variant="outlined" sx={{ bgcolor: '#fbfdfc' }}>
                            <CardContent sx={{ display: 'flex', flexDirection: 'column', height: '100%', justifyContent: 'space-between', gap: 1 }}>
                              <Box>
                                <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1} sx={{ mb: 0.5 }}>
                                  <Typography variant="body2" fontWeight={700}>{preset.name}</Typography>
                                  <Chip size="small" label={preset.badge} color={alreadyExists ? 'success' : 'default'} variant="outlined" />
                                </Stack>
                                <Typography variant="caption" color="text.secondary" display="block">
                                  {preset.description}
                                </Typography>
                              </Box>
                              <Button
                                size="small"
                                variant={alreadyExists ? 'outlined' : 'contained'}
                                disabled={saving}
                                onClick={() => void handleApplyPreset(preset)}
                                sx={alreadyExists ? undefined : { bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
                              >
                                {preset.deployment_mode === 'builtin'
                                  ? alreadyExists
                                    ? '已启用'
                                    : '一键启用'
                                  : alreadyExists
                                  ? '再接入一个实例'
                                  : '按模板接入'}
                              </Button>
                            </CardContent>
                          </Card>
                        );
                      })}
                    </Box>
                  </Stack>
                </CardContent>
              </Card>
            </Stack>
          )}

          {tab === 'compare' && (
            <Stack spacing={2}>
              <Card variant="outlined">
                <CardContent>
                  <Stack spacing={2}>
                    <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                      <TextField
                        label="样本文档名 (支持 .md/.html/.csv/.pdf)"
                        value={compareFilename}
                        onChange={(e) => setCompareFilename(e.target.value)}
                        size="small"
                        sx={{ minWidth: 240 }}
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
            <Stack spacing={2}>
              <Alert severity="info">{guide.security_note}</Alert>

              {guide.markitdown && (
                <Card variant="outlined">
                  <CardContent>
                    <Stack spacing={1.25}>
                      <Stack direction="row" justifyContent="space-between" alignItems="center">
                        <Typography variant="subtitle1" fontWeight={700}>
                          1. MarkItDown 轻量内置引擎（零部署开销）
                        </Typography>
                        <Chip size="small" color="success" label="Builtin" />
                      </Stack>
                      <Typography variant="body2" color="text.secondary">
                        {guide.markitdown.description}
                      </Typography>
                      <Typography variant="body2">
                        可选安装完整 Python 包（未安装时自动使用纯标准库轻量适配器）：
                        <code>{guide.markitdown.optional_pip_command}</code>
                      </Typography>
                    </Stack>
                  </CardContent>
                </Card>
              )}

              {guide.paddleocr_vl && (
                <Card variant="outlined">
                  <CardContent>
                    <Stack spacing={1.5}>
                      <Typography variant="subtitle1" fontWeight={700}>
                        2. PaddleOCR-VL 适配器（云端 API + 本地部署命令指引）
                      </Typography>
                      <Box sx={{ p: 1.5, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e0e7e4' }}>
                        <Typography variant="subtitle2" fontWeight={600} sx={{ mb: 0.5 }}>
                          方式 A：飞桨 AI Studio 云端 API
                        </Typography>
                        <Typography variant="body2" color="text.secondary" sx={{ mb: 0.5 }}>
                          {guide.paddleocr_vl.cloud_api.notes}
                        </Typography>
                        <Typography variant="body2">
                          接口地址：<code>{guide.paddleocr_vl.cloud_api.recommended_url}{guide.paddleocr_vl.cloud_api.endpoint_path}</code> · 鉴权头：<code>{guide.paddleocr_vl.cloud_api.auth_header}</code>
                        </Typography>
                      </Box>

                      <Box sx={{ p: 1.5, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e0e7e4' }}>
                        <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 1 }}>
                          <Typography variant="subtitle2" fontWeight={600}>
                            方式 B：本地 Docker / PaddleX 服务化部署（端口 {guide.paddleocr_vl.local_self_hosted.service_port}）
                          </Typography>
                          <Button
                            size="small"
                            startIcon={<CopyIcon />}
                            onClick={() => void copyText(guide.paddleocr_vl?.local_self_hosted.docker_run_command || '', 'PaddleOCR-VL Docker 命令')}
                          >
                            复制 Docker 命令
                          </Button>
                        </Stack>
                        <Typography variant="body2" sx={{ mb: 0.75 }}>
                          Docker 启动：<code>{guide.paddleocr_vl.local_self_hosted.docker_run_command}</code>
                        </Typography>
                        <Typography variant="body2" sx={{ mb: 0.75 }}>
                          PaddleX CLI（GPU）：<code>{guide.paddleocr_vl.local_self_hosted.cli_start_command}</code>
                        </Typography>
                        <Typography variant="body2" color="text.secondary">
                          CPU 回退：<code>{guide.paddleocr_vl.local_self_hosted.cpu_fallback_command}</code>
                        </Typography>
                      </Box>
                    </Stack>
                  </CardContent>
                </Card>
              )}

              <Card variant="outlined">
                <CardContent>
                  <Stack spacing={1.5}>
                    <Stack direction="row" justifyContent="space-between" alignItems="center">
                      <Typography variant="subtitle1" fontWeight={700}>
                        3. MinerU 私有部署 Compose 模板 (端口 {guide.service_port})
                      </Typography>
                      <Button size="small" startIcon={<CopyIcon />} onClick={() => void copyText(guide.compose_yaml, 'Docker Compose 模板')}>
                        复制 YAML
                      </Button>
                    </Stack>
                    <Box component="pre" sx={{ p: 2, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e0e7e4', overflowX: 'auto', m: 0 }}>
                      {guide.compose_yaml}
                    </Box>
                    <Typography variant="body2">
                      启动命令：<code>{guide.cli_start_command}</code> （无 GPU 时可设置 <code>{guide.cpu_fallback_env}</code>）
                    </Typography>
                  </Stack>
                </CardContent>
              </Card>
            </Stack>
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
                  label={editingUid ? '更新 API Key / Token (留空保留原密钥)' : 'API Key / Token (可选)'}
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
