import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  CircularProgress,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  FormControl,
  FormControlLabel,
  IconButton,
  InputAdornment,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Switch,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  CloudSync as OllamaSyncIcon,
  DeleteOutline as DeleteIcon,
  EditOutlined as EditIcon,
  NetworkCheck as ProbeIcon,
  Refresh as RefreshIcon,
  Star as DefaultStarIcon,
  Visibility,
  VisibilityOff,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import { useI18n } from '../../i18n';
import { modelService } from '../../services/modelService';
import {
  MODEL_CATEGORIES,
  MODEL_PROVIDER_PRESETS,
  buildModelUpdatePayload,
  formatModelErrorMessage,
  formatModelSizeBytes,
  hasStoredKeyBadge,
  sanitizeExtraConfigObject,
  validateModelUidInput,
  validateOllamaBaseUrl,
} from '../../services/modelUtils';
import type {
  ModelCategory,
  ModelConfigItem,
  ModelTestResult,
  ModelTestStatus,
  OllamaDiscoveredModel,
} from '../../services/modelUtils';

type CategoryTabValue = 'all' | ModelCategory;

interface ModelDialogFormState {
  mode: 'create' | 'edit';
  model_uid: string;
  name: string;
  category: ModelCategory;
  provider: string;
  base_url: string;
  model_name: string;
  api_key: string;
  clear_api_key: boolean;
  is_default: boolean;
  is_enabled: boolean;
  extra_config_text: string;
  has_existing_key: boolean;
  existing_masked_key: string;
}

const DEFAULT_FORM_STATE: ModelDialogFormState = {
  mode: 'create',
  model_uid: '',
  name: '',
  category: 'llm',
  provider: 'openai',
  base_url: 'https://api.openai.com/v1',
  model_name: '',
  api_key: '',
  clear_api_key: false,
  is_default: false,
  is_enabled: true,
  extra_config_text: '{}',
  has_existing_key: false,
  existing_masked_key: '',
};

function statusChipColor(status: ModelTestStatus | null): 'default' | 'success' | 'error' | 'warning' {
  switch (status) {
    case 'success':
      return 'success';
    case 'timeout':
      return 'warning';
    case 'failed':
    case 'unreachable':
      return 'error';
    default:
      return 'default';
  }
}

function hostDisplay(rawUrl: string): string {
  const trimmed = rawUrl.trim();
  if (!trimmed) {
    return '-';
  }
  try {
    const parsed = new URL(trimmed);
    return parsed.host + (parsed.pathname && parsed.pathname !== '/' ? parsed.pathname : '');
  } catch {
    return trimmed;
  }
}

const ModelsPage: React.FC = () => {
  const { locale, t } = useI18n();
  const [selectedTab, setSelectedTab] = useState<CategoryTabValue>('all');
  const [items, setItems] = useState<ModelConfigItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testingUid, setTestingUid] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState('');
  const [noticeMsg, setNoticeMsg] = useState('');

  const [dialogOpen, setDialogOpen] = useState(false);
  const [formState, setFormState] = useState<ModelDialogFormState>(DEFAULT_FORM_STATE);
  const [showApiKey, setShowApiKey] = useState(false);
  const [formError, setFormError] = useState('');
  const [dialogTesting, setDialogTesting] = useState(false);
  const [dialogTestResult, setDialogTestResult] = useState<ModelTestResult | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<ModelConfigItem | null>(null);
  const [deleting, setDeleting] = useState(false);

  // Ollama Quick-Connect dialog state
  const [ollamaOpen, setOllamaOpen] = useState(false);
  const [ollamaUrl, setOllamaUrl] = useState('http://127.0.0.1:11434');
  const [ollamaDiscovering, setOllamaDiscovering] = useState(false);
  const [ollamaSyncing, setOllamaSyncing] = useState(false);
  const [ollamaError, setOllamaError] = useState('');
  const [ollamaLatencyMs, setOllamaLatencyMs] = useState<number | null>(null);
  const [ollamaDiscovered, setOllamaDiscovered] = useState<OllamaDiscoveredModel[]>([]);
  const [ollamaSelected, setOllamaSelected] = useState<Record<string, boolean>>({});
  const [ollamaCategoryMap, setOllamaCategoryMap] = useState<Record<string, ModelCategory>>({});

  const loadModels = useCallback(async (tab: CategoryTabValue) => {
    setLoading(true);
    setErrorMsg('');
    try {
      const data = await modelService.listModels(tab === 'all' ? undefined : tab);
      setItems(data);
    } catch (err) {
      setErrorMsg(formatModelErrorMessage(err, '加载模型配置失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadModels(selectedTab);
  }, [selectedTab, loadModels]);

  const categoryCounts = useMemo(() => {
    const counts: Record<ModelCategory, number> = {
      llm: 0,
      embedding: 0,
      rerank: 0,
      vlm: 0,
      asr: 0,
    };
    for (const item of items) {
      counts[item.category] = (counts[item.category] || 0) + 1;
    }
    return counts;
  }, [items]);

  const openCreateDialog = () => {
    const initialCat: ModelCategory = selectedTab === 'all' ? 'llm' : selectedTab;
    setFormState({
      ...DEFAULT_FORM_STATE,
      mode: 'create',
      category: initialCat,
    });
    setShowApiKey(false);
    setFormError('');
    setDialogTestResult(null);
    setDialogOpen(true);
  };

  const openEditDialog = (item: ModelConfigItem) => {
    let extraPretty = '{}';
    try {
      extraPretty = JSON.stringify(item.extra_config ?? {}, null, 2);
    } catch {
      extraPretty = '{}';
    }
    setFormState({
      mode: 'edit',
      model_uid: item.model_uid,
      name: item.name,
      category: item.category,
      provider: item.provider,
      base_url: item.base_url,
      model_name: item.model_name,
      api_key: '',
      clear_api_key: false,
      is_default: item.is_default,
      is_enabled: item.is_enabled,
      extra_config_text: extraPretty,
      has_existing_key: item.has_api_key,
      existing_masked_key: item.api_key_masked,
    });
    setShowApiKey(false);
    setFormError('');
    setDialogTestResult(null);
    setDialogOpen(true);
  };

  const handleTestDraft = async () => {
    setFormError('');
    setDialogTestResult(null);
    if (!formState.provider.trim() || !formState.base_url.trim()) {
      setFormError('测试连接前请填写供应商与 Base URL');
      return;
    }
    setDialogTesting(true);
    try {
      const res = await modelService.testDraftModelConnection({
        model_uid: formState.mode === 'edit' ? formState.model_uid : undefined,
        category: formState.category,
        provider: formState.provider.trim().toLowerCase(),
        base_url: formState.base_url.trim(),
        model_name: formState.model_name.trim(),
        api_key: formState.api_key.trim() || undefined,
        clear_api_key: formState.clear_api_key,
      });
      setDialogTestResult(res);
    } catch (err) {
      setFormError(formatModelErrorMessage(err, '测试模型连接失败'));
    } finally {
      setDialogTesting(false);
    }
  };

  const handleSave = async () => {
    setFormError('');
    if (!formState.name.trim() || !formState.provider.trim() || !formState.model_name.trim()) {
      setFormError('显示名称、供应商和模型 ID 为必填项');
      return;
    }
    if (formState.mode === 'create') {
      const uidErr = validateModelUidInput(formState.model_uid);
      if (uidErr) {
        setFormError(uidErr);
        return;
      }
    }
    const extraResult = sanitizeExtraConfigObject(formState.extra_config_text);
    if (!extraResult.ok) {
      setFormError(extraResult.error);
      return;
    }

    setSaving(true);
    setNoticeMsg('');
    try {
      if (formState.mode === 'create') {
        await modelService.createModel({
          model_uid: formState.model_uid.trim() || undefined,
          name: formState.name.trim(),
          category: formState.category,
          provider: formState.provider.trim().toLowerCase(),
          base_url: formState.base_url.trim(),
          model_name: formState.model_name.trim(),
          api_key: formState.api_key.trim() || undefined,
          is_default: formState.is_default,
          is_enabled: formState.is_enabled,
          extra_config: extraResult.value,
        });
        setNoticeMsg(`已创建模型配置「${formState.name.trim()}」`);
      } else {
        const updatePayload = buildModelUpdatePayload({
          name: formState.name,
          category: formState.category,
          provider: formState.provider,
          base_url: formState.base_url,
          model_name: formState.model_name,
          api_key: formState.api_key,
          clear_api_key: formState.clear_api_key,
          is_default: formState.is_default,
          is_enabled: formState.is_enabled,
          extra_config: extraResult.value,
        });
        await modelService.updateModel(formState.model_uid, updatePayload);
        setNoticeMsg(`已更新模型配置「${formState.name.trim()}」`);
      }
      setDialogOpen(false);
      await loadModels(selectedTab);
    } catch (err) {
      setFormError(formatModelErrorMessage(err, '保存模型配置失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleTestConnectivity = async (item: ModelConfigItem) => {
    setTestingUid(item.model_uid);
    setErrorMsg('');
    setNoticeMsg('');
    try {
      const res = await modelService.testModelConnection(item.model_uid);
      if (res.test_status === 'success') {
        setNoticeMsg(
          `${item.name}: 连通性探测成功 (${res.latency_ms} ms${res.model_matched ? ', 模型目录已匹配' : ''})`
        );
      } else {
        setErrorMsg(`${item.name}: 探测状态=${res.test_status} (${res.latency_ms} ms) — ${res.message}`);
      }
      await loadModels(selectedTab);
    } catch (err) {
      setErrorMsg(formatModelErrorMessage(err, `模型 ${item.name} 连通性探测失败`));
    } finally {
      setTestingUid(null);
    }
  };

  const handleConfirmDelete = async () => {
    if (!deleteTarget) {
      return;
    }
    setDeleting(true);
    setErrorMsg('');
    try {
      await modelService.deleteModel(deleteTarget.model_uid);
      setNoticeMsg(`已删除模型配置「${deleteTarget.name}」`);
      setDeleteTarget(null);
      await loadModels(selectedTab);
    } catch (err) {
      setErrorMsg(formatModelErrorMessage(err, '删除模型配置失败'));
    } finally {
      setDeleting(false);
    }
  };

  const openOllamaDialog = () => {
    setOllamaError('');
    setOllamaLatencyMs(null);
    setOllamaDiscovered([]);
    setOllamaSelected({});
    setOllamaCategoryMap({});
    setOllamaOpen(true);
  };

  const handleOllamaDiscover = async (overrideUrl?: string) => {
    const targetUrl = (overrideUrl ?? ollamaUrl).trim();
    const urlErr = validateOllamaBaseUrl(targetUrl);
    if (urlErr) {
      setOllamaError(urlErr);
      return;
    }
    setOllamaDiscovering(true);
    setOllamaError('');
    try {
      const res = await modelService.discoverOllamaModels(targetUrl);
      setOllamaUrl(res.base_url);
      setOllamaLatencyMs(res.latency_ms);
      setOllamaDiscovered(res.models || []);
      const nextSel: Record<string, boolean> = {};
      const nextCats: Record<string, ModelCategory> = {};
      for (const m of res.models || []) {
        nextSel[m.model_name] = !m.already_registered;
        nextCats[m.model_name] = m.suggested_category || 'llm';
      }
      setOllamaSelected(nextSel);
      setOllamaCategoryMap(nextCats);
    } catch (err) {
      setOllamaError(formatModelErrorMessage(err, '连接 Ollama 并拉取模型列表失败'));
    } finally {
      setOllamaDiscovering(false);
    }
  };

  const handleOllamaSync = async () => {
    const picked = ollamaDiscovered.filter((m) => ollamaSelected[m.model_name]);
    if (picked.length === 0) {
      setOllamaError('请至少选择一个尚未接入的 Ollama 模型');
      return;
    }
    setOllamaSyncing(true);
    setOllamaError('');
    try {
      const res = await modelService.syncOllamaModels({
        base_url: ollamaUrl.trim(),
        models: picked.map((m) => ({
          model_name: m.model_name,
          name: m.display_name,
          category: ollamaCategoryMap[m.model_name] || m.suggested_category || 'llm',
          model_uid: m.suggested_uid,
        })),
      });
      setNoticeMsg(
        `Ollama 模型同步完成：新增 ${res.created_count} 个，跳过已存在 ${res.skipped_count} 个${res.failed_count > 0 ? `，失败 ${res.failed_count} 个` : ''}`
      );
      setOllamaOpen(false);
      await loadModels(selectedTab);
    } catch (err) {
      setOllamaError(formatModelErrorMessage(err, '同步 Ollama 模型失败'));
    } finally {
      setOllamaSyncing(false);
    }
  };

  return (
    <AdminLayout
      title={t('models.pageTitle')}
      subtitle={t('models.pageSubtitle')}
      actions={
        <Stack direction="row" spacing={1}>
          <Button
            variant="outlined"
            size="small"
            startIcon={<RefreshIcon />}
            onClick={() => void loadModels(selectedTab)}
            disabled={loading}
          >
            {t('models.action.refresh')}
          </Button>
          <Button
            variant="outlined"
            size="small"
            startIcon={<OllamaSyncIcon />}
            onClick={openOllamaDialog}
          >
            Ollama 快捷接入
          </Button>
          <Button
            variant="contained"
            size="small"
            startIcon={<AddIcon />}
            onClick={openCreateDialog}
          >
            {t('models.action.create')}
          </Button>
        </Stack>
      }
    >
      <Stack spacing={2.5}>
        {errorMsg && (
          <Alert severity="error" onClose={() => setErrorMsg('')}>
            {errorMsg}
          </Alert>
        )}
        {noticeMsg && (
          <Alert severity="success" onClose={() => setNoticeMsg('')}>
            {noticeMsg}
          </Alert>
        )}

        <Card>
          <Box sx={{ borderBottom: 1, borderColor: 'divider', px: 2, pt: 1 }}>
            <Tabs
              value={selectedTab}
              onChange={(_, val: CategoryTabValue) => setSelectedTab(val)}
              variant="scrollable"
              scrollButtons="auto"
            >
              <Tab value="all" label={`${t('models.tab.all')} (${items.length})`} />
              {MODEL_CATEGORIES.map((cat) => (
                <Tab
                  key={cat.value}
                  value={cat.value}
                  label={
                    locale === 'en-US'
                      ? `${cat.labelEn}${selectedTab === 'all' ? ` (${categoryCounts[cat.value]})` : ''}`
                      : `${cat.labelZh}${selectedTab === 'all' ? ` (${categoryCounts[cat.value]})` : ''}`
                  }
                />
              ))}
            </Tabs>
          </Box>

          <CardContent sx={{ p: 0 }}>
            {loading ? (
              <Box sx={{ py: 8, display: 'flex', justifyContent: 'center' }}>
                <CircularProgress size={32} />
              </Box>
            ) : items.length === 0 ? (
              <Box sx={{ py: 7, px: 3, textAlign: 'center' }}>
                <Typography variant="body1" color="text.secondary" sx={{ mb: 2 }}>
                  {t('models.empty')}
                </Typography>
                <Button variant="outlined" startIcon={<AddIcon />} onClick={openCreateDialog}>
                  {t('models.action.create')}
                </Button>
              </Box>
            ) : (
              <TableContainer>
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>名称 / UID</TableCell>
                      <TableCell>类别</TableCell>
                      <TableCell>供应商 / 模型</TableCell>
                      <TableCell>Base URL</TableCell>
                      <TableCell>凭据</TableCell>
                      <TableCell>状态</TableCell>
                      <TableCell>最近探测</TableCell>
                      <TableCell align="right">操作</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {items.map((item) => {
                      const isTesting = testingUid === item.model_uid;
                      return (
                        <TableRow key={item.model_uid} hover>
                          <TableCell>
                            <Stack spacing={0.25}>
                              <Stack direction="row" spacing={0.75} alignItems="center">
                                <Typography variant="body2" fontWeight={600}>
                                  {item.name}
                                </Typography>
                                {item.is_default && (
                                  <Chip
                                    icon={<DefaultStarIcon sx={{ fontSize: 14 }} />}
                                    label={t('models.badge.default')}
                                    size="small"
                                    color="primary"
                                    sx={{ height: 22 }}
                                  />
                                )}
                              </Stack>
                              <Typography variant="caption" color="text.secondary" fontFamily="monospace">
                                {item.model_uid}
                              </Typography>
                            </Stack>
                          </TableCell>

                          <TableCell>
                            <Chip label={item.category.toUpperCase()} size="small" variant="outlined" />
                          </TableCell>

                          <TableCell>
                            <Typography variant="body2" fontWeight={500}>
                              {item.model_name}
                            </Typography>
                            <Typography variant="caption" color="text.secondary">
                              {item.provider}
                            </Typography>
                          </TableCell>

                          <TableCell>
                            <Typography variant="caption" fontFamily="monospace" color="text.secondary">
                              {hostDisplay(item.base_url)}
                            </Typography>
                          </TableCell>

                          <TableCell>
                            {hasStoredKeyBadge(item) ? (
                              <Chip
                                label={item.api_key_masked || '****'}
                                size="small"
                                variant="outlined"
                                sx={{ fontFamily: 'monospace' }}
                              />
                            ) : (
                              <Chip label={t('models.badge.keyless')} size="small" />
                            )}
                          </TableCell>

                          <TableCell>
                            <Chip
                              label={item.is_enabled ? t('models.badge.enabled') : t('models.badge.disabled')}
                              size="small"
                              color={item.is_enabled ? 'success' : 'default'}
                              variant={item.is_enabled ? 'filled' : 'outlined'}
                            />
                          </TableCell>

                          <TableCell>
                            {item.last_test_status ? (
                              <Stack direction="row" spacing={0.75} alignItems="center">
                                <Chip
                                  label={item.last_test_status}
                                  size="small"
                                  color={statusChipColor(item.last_test_status)}
                                />
                                {typeof item.last_test_latency_ms === 'number' && (
                                  <Typography variant="caption" color="text.secondary">
                                    {item.last_test_latency_ms}ms
                                  </Typography>
                                )}
                              </Stack>
                            ) : (
                              <Typography variant="caption" color="text.secondary">
                                -
                              </Typography>
                            )}
                          </TableCell>

                          <TableCell align="right">
                            <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                              <Tooltip title={t('models.action.test')}>
                                <span>
                                  <IconButton
                                    size="small"
                                    color="primary"
                                    disabled={isTesting}
                                    onClick={() => void handleTestConnectivity(item)}
                                    aria-label={`probe-${item.model_uid}`}
                                  >
                                    {isTesting ? <CircularProgress size={16} /> : <ProbeIcon fontSize="small" />}
                                  </IconButton>
                                </span>
                              </Tooltip>
                              <Tooltip title={t('models.action.edit')}>
                                <IconButton
                                  size="small"
                                  onClick={() => openEditDialog(item)}
                                  aria-label={`edit-${item.model_uid}`}
                                >
                                  <EditIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                              <Tooltip title={t('models.action.delete')}>
                                <IconButton
                                  size="small"
                                  color="error"
                                  onClick={() => setDeleteTarget(item)}
                                  aria-label={`delete-${item.model_uid}`}
                                >
                                  <DeleteIcon fontSize="small" />
                                </IconButton>
                              </Tooltip>
                            </Stack>
                          </TableCell>
                        </TableRow>
                      );
                    })}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
          </CardContent>
        </Card>
      </Stack>

      <Dialog open={dialogOpen} onClose={() => !saving && setDialogOpen(false)} fullWidth maxWidth="sm">
        <DialogTitle>
          {formState.mode === 'create' ? t('models.action.create') : `${t('models.action.edit')}: ${formState.model_uid}`}
        </DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2} sx={{ mt: 0.5 }}>
            {formError && <Alert severity="error">{formError}</Alert>}
            {dialogTestResult && (
              <Alert severity={dialogTestResult.test_status === 'success' ? 'success' : 'error'}>
                <Stack spacing={0.75}>
                  <Typography variant="body2" fontWeight={600}>
                    {dialogTestResult.test_status === 'success'
                      ? `连通性测试成功 (${dialogTestResult.latency_ms} ms${dialogTestResult.model_matched ? '，已匹配模型 ID' : ''})`
                      : `测试状态: ${dialogTestResult.test_status} (${dialogTestResult.latency_ms} ms) — ${dialogTestResult.message}`}
                  </Typography>
                  {Array.isArray(dialogTestResult.available_models) && dialogTestResult.available_models.length > 0 && (
                    <Box>
                      <Typography variant="caption" color="text.secondary" display="block" sx={{ mb: 0.5 }}>
                        检测到上游可用模型（点击可直接填入上游模型 ID）：
                      </Typography>
                      <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap sx={{ maxHeight: 96, overflowY: 'auto' }}>
                        {dialogTestResult.available_models.slice(0, 24).map((mid) => (
                          <Chip
                            key={mid}
                            size="small"
                            label={mid}
                            color={formState.model_name.trim() === mid ? 'primary' : 'default'}
                            variant={formState.model_name.trim() === mid ? 'filled' : 'outlined'}
                            onClick={() =>
                              setFormState((prev) => ({
                                ...prev,
                                model_name: mid,
                                name: prev.name.trim() ? prev.name : mid,
                              }))
                            }
                          />
                        ))}
                      </Stack>
                    </Box>
                  )}
                </Stack>
              </Alert>
            )}

            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
              <FormControl fullWidth size="small">
                <InputLabel>模型类别</InputLabel>
                <Select
                  label="模型类别"
                  value={formState.category}
                  onChange={(e) =>
                    setFormState((prev) => ({ ...prev, category: e.target.value as ModelCategory }))
                  }
                >
                  {MODEL_CATEGORIES.map((cat) => (
                    <MenuItem key={cat.value} value={cat.value}>
                      {locale === 'en-US' ? cat.labelEn : cat.labelZh}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>

              <FormControl fullWidth size="small">
                <InputLabel>供应商</InputLabel>
                <Select
                  label="供应商"
                  value={formState.provider}
                  onChange={(e) => {
                    const nextProv = String(e.target.value);
                    const preset = MODEL_PROVIDER_PRESETS.find((p) => p.value === nextProv);
                    setFormState((prev) => ({
                      ...prev,
                      provider: nextProv,
                      base_url:
                        prev.mode === 'create' && preset && preset.suggestedBaseUrl
                          ? preset.suggestedBaseUrl
                          : prev.base_url,
                    }));
                  }}
                >
                  {MODEL_PROVIDER_PRESETS.map((p) => (
                    <MenuItem key={p.value} value={p.value}>
                      {p.label}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </Stack>

            <TextField
              fullWidth
              size="small"
              label="显示名称"
              required
              value={formState.name}
              onChange={(e) => setFormState((prev) => ({ ...prev, name: e.target.value }))}
              placeholder="例如：生产主力 Qwen-Flash"
            />

            {formState.mode === 'create' && (
              <TextField
                fullWidth
                size="small"
                label="模型标识 model_uid（可选，留空自动生成）"
                value={formState.model_uid}
                onChange={(e) => setFormState((prev) => ({ ...prev, model_uid: e.target.value }))}
                placeholder="例如：gpt-6.1-sol 或留空自动生成"
                helperText="支持小写字母、数字、点(.)、中划线(-)和下划线(_)"
              />
            )}

            <TextField
              fullWidth
              size="small"
              label="上游模型 ID (model_name)"
              required
              value={formState.model_name}
              onChange={(e) => setFormState((prev) => ({ ...prev, model_name: e.target.value }))}
              placeholder="例如：qwen-flash / text-embedding-v4 / bge-reranker-v2-m3"
            />

            <TextField
              fullWidth
              size="small"
              label="Base URL"
              value={formState.base_url}
              onChange={(e) => setFormState((prev) => ({ ...prev, base_url: e.target.value }))}
              placeholder="https://api.example.com/v1"
            />

            <TextField
              fullWidth
              size="small"
              label={
                formState.mode === 'edit' && formState.has_existing_key
                  ? `API Key（当前：${formState.existing_masked_key || '****'}）`
                  : 'API Key（本地 Ollama 可留空）'
              }
              type={showApiKey ? 'text' : 'password'}
              value={formState.api_key}
              disabled={formState.clear_api_key}
              onChange={(e) => setFormState((prev) => ({ ...prev, api_key: e.target.value }))}
              helperText={formState.mode === 'edit' ? t('models.apiKeyKeepHelp') : '采用 AES-256-GCM 加密存储，列表与审计不返回明文'}
              InputProps={{
                endAdornment: (
                  <InputAdornment position="end">
                    <IconButton onClick={() => setShowApiKey((prev) => !prev)} edge="end">
                      {showApiKey ? <VisibilityOff /> : <Visibility />}
                    </IconButton>
                  </InputAdornment>
                ),
              }}
            />

            {formState.mode === 'edit' && formState.has_existing_key && (
              <FormControlLabel
                control={
                  <Checkbox
                    checked={formState.clear_api_key}
                    onChange={(e) =>
                      setFormState((prev) => ({
                        ...prev,
                        clear_api_key: e.target.checked,
                        api_key: e.target.checked ? '' : prev.api_key,
                      }))
                    }
                  />
                }
                label={t('models.clearApiKey')}
              />
            )}

            <TextField
              fullWidth
              size="small"
              multiline
              minRows={3}
              label="附加参数 JSON (extra_config)"
              value={formState.extra_config_text}
              onChange={(e) => setFormState((prev) => ({ ...prev, extra_config_text: e.target.value }))}
              InputProps={{ sx: { fontFamily: 'monospace', fontSize: '0.85rem' } }}
            />

            <Stack direction="row" spacing={3}>
              <FormControlLabel
                control={
                  <Switch
                    checked={formState.is_default}
                    onChange={(e) => setFormState((prev) => ({ ...prev, is_default: e.target.checked }))}
                  />
                }
                label="设为该类别默认模型"
              />
              <FormControlLabel
                control={
                  <Switch
                    checked={formState.is_enabled}
                    onChange={(e) => setFormState((prev) => ({ ...prev, is_enabled: e.target.checked }))}
                  />
                }
                label="启用"
              />
            </Stack>
          </Stack>
        </DialogContent>
        <DialogActions sx={{ justifyContent: 'space-between', px: 3, py: 1.75 }}>
          <Button
            variant="outlined"
            startIcon={dialogTesting ? <CircularProgress size={16} /> : <ProbeIcon />}
            onClick={() => void handleTestDraft()}
            disabled={dialogTesting || saving}
          >
            {dialogTesting ? '测连中...' : '测试连接'}
          </Button>
          <Stack direction="row" spacing={1}>
            <Button onClick={() => setDialogOpen(false)} disabled={saving || dialogTesting}>
              {t('models.action.cancel')}
            </Button>
            <Button variant="contained" onClick={() => void handleSave()} disabled={saving || dialogTesting}>
              {saving ? <CircularProgress size={18} color="inherit" /> : t('models.action.save')}
            </Button>
          </Stack>
        </DialogActions>
      </Dialog>

      <Dialog open={!!deleteTarget} onClose={() => !deleting && setDeleteTarget(null)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('models.action.confirmDelete')}</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary">
            {deleteTarget ? `${deleteTarget.name} (${deleteTarget.model_uid}) — ${t('models.deletePrompt')}` : ''}
          </Typography>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDeleteTarget(null)} disabled={deleting}>
            {t('models.action.cancel')}
          </Button>
          <Button color="error" variant="contained" onClick={() => void handleConfirmDelete()} disabled={deleting}>
            {t('models.action.delete')}
          </Button>
        </DialogActions>
      </Dialog>

      <Dialog open={ollamaOpen} onClose={() => !ollamaSyncing && setOllamaOpen(false)} fullWidth maxWidth="md">
        <DialogTitle>Ollama 快捷接入（一键发现并同步本地模型）</DialogTitle>
        <DialogContent dividers>
          <Stack spacing={2} sx={{ mt: 0.5 }}>
            {ollamaError && <Alert severity="error">{ollamaError}</Alert>}
            <Stack direction={{ xs: 'column', sm: 'row' }} spacing={1.5} alignItems={{ sm: 'center' }}>
              <TextField
                fullWidth
                size="small"
                label="Ollama 服务地址"
                value={ollamaUrl}
                onChange={(e) => setOllamaUrl(e.target.value)}
                placeholder="http://127.0.0.1:11434"
              />
              <Button
                variant="contained"
                onClick={() => void handleOllamaDiscover()}
                disabled={ollamaDiscovering || ollamaSyncing}
                startIcon={ollamaDiscovering ? <CircularProgress size={16} color="inherit" /> : <OllamaSyncIcon />}
                sx={{ minWidth: 160, whiteSpace: 'nowrap' }}
              >
                {ollamaDiscovering ? '拉取中...' : '拉取本地模型'}
              </Button>
            </Stack>

            <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
              <Typography variant="caption" color="text.secondary">常用地址：</Typography>
              {['http://127.0.0.1:11434', 'http://localhost:11434'].map((preset) => (
                <Chip
                  key={preset}
                  size="small"
                  label={preset}
                  variant="outlined"
                  onClick={() => {
                    setOllamaUrl(preset);
                    void handleOllamaDiscover(preset);
                  }}
                />
              ))}
              {ollamaLatencyMs !== null && (
                <Chip size="small" color="success" label={`已连接 (${ollamaLatencyMs} ms)`} />
              )}
            </Stack>

            {ollamaDiscovered.length > 0 && (
              <TableContainer sx={{ maxHeight: 360, border: '1px solid rgba(0,0,0,0.08)', borderRadius: 1.5 }}>
                <Table size="small" stickyHeader>
                  <TableHead>
                    <TableRow>
                      <TableCell padding="checkbox">选择</TableCell>
                      <TableCell>模型名称</TableCell>
                      <TableCell>参数 / 量化</TableCell>
                      <TableCell>体积</TableCell>
                      <TableCell>目标类别</TableCell>
                      <TableCell>接入状态</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {ollamaDiscovered.map((m) => (
                      <TableRow key={m.model_name} hover>
                        <TableCell padding="checkbox">
                          <Checkbox
                            checked={Boolean(ollamaSelected[m.model_name])}
                            disabled={m.already_registered}
                            onChange={(e) =>
                              setOllamaSelected((prev) => ({
                                ...prev,
                                [m.model_name]: e.target.checked,
                              }))
                            }
                          />
                        </TableCell>
                        <TableCell>
                          <Typography variant="body2" fontWeight={600}>
                            {m.model_name}
                          </Typography>
                          <Typography variant="caption" color="text.secondary" fontFamily="monospace">
                            {m.suggested_uid}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Typography variant="caption" color="text.secondary">
                            {[m.family, m.parameter_size, m.quantization_level].filter(Boolean).join(' · ') || '-'}
                          </Typography>
                        </TableCell>
                        <TableCell>
                          <Typography variant="caption">{formatModelSizeBytes(m.size)}</Typography>
                        </TableCell>
                        <TableCell>
                          <Select
                            size="small"
                            disabled={m.already_registered}
                            value={ollamaCategoryMap[m.model_name] || m.suggested_category || 'llm'}
                            onChange={(e) =>
                              setOllamaCategoryMap((prev) => ({
                                ...prev,
                                [m.model_name]: e.target.value as ModelCategory,
                              }))
                            }
                            sx={{ minWidth: 120 }}
                          >
                            {MODEL_CATEGORIES.map((cat) => (
                              <MenuItem key={cat.value} value={cat.value}>
                                {cat.labelZh}
                              </MenuItem>
                            ))}
                          </Select>
                        </TableCell>
                        <TableCell>
                          {m.already_registered ? (
                            <Chip size="small" color="success" variant="outlined" label="已接入" />
                          ) : (
                            <Chip size="small" label="待同步" />
                          )}
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </TableContainer>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setOllamaOpen(false)} disabled={ollamaSyncing}>
            取消
          </Button>
          <Button
            variant="contained"
            onClick={() => void handleOllamaSync()}
            disabled={ollamaSyncing || ollamaDiscovering || ollamaDiscovered.length === 0}
          >
            {ollamaSyncing ? <CircularProgress size={18} color="inherit" /> : '一键同步选中模型'}
          </Button>
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
};

export default ModelsPage;
