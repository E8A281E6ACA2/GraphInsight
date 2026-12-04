import { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  Container,
  FormControlLabel,
  Stack,
  Switch,
  TextField,
  Typography,
} from '@mui/material';
import {
  CheckCircleOutline as OkIcon,
  ErrorOutline as ErrIcon,
  NetworkCheck as ProbeIcon,
  Refresh as RefreshIcon,
  Save as SaveIcon,
  Storage as CollectionIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  fetchVectorEngineOverview,
  probeVectorEngine,
  updateVectorEngineConfig,
} from '../../services/infraEngineService';
import {
  getVectorHealthBadge,
  validateVectorEngineForm,
  type VectorEngineConfig,
  type VectorEngineHealth,
} from '../../services/infraEngineUtils';
import { getErrorMessage } from '../../utils/errorMessage';

export default function VectorEnginePage() {
  const [loading, setLoading] = useState(false);
  const [probing, setProbing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [config, setConfig] = useState<VectorEngineConfig | null>(null);
  const [health, setHealth] = useState<VectorEngineHealth | null>(null);

  // Editable form state
  const [enabled, setEnabled] = useState(false);
  const [uri, setUri] = useState('http://127.0.0.1:19530');
  const [dbName, setDbName] = useState('default');
  const [collection, setCollection] = useState('graphinsight_chunks_v3');
  const [shadowCollection, setShadowCollection] = useState('');
  const [dualWrite, setDualWrite] = useState(false);
  const [token, setToken] = useState('');
  const [clearToken, setClearToken] = useState(false);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const overview = await fetchVectorEngineOverview(true);
      setConfig(overview.config);
      setHealth(overview.health);
      setEnabled(Boolean(overview.config.enabled));
      setUri(overview.config.uri || 'http://127.0.0.1:19530');
      setDbName(overview.config.db_name || 'default');
      setCollection(overview.config.collection || 'graphinsight_chunks_v3');
      setShadowCollection(overview.config.shadow_collection || '');
      setDualWrite(Boolean(overview.config.dual_write));
      setToken('');
      setClearToken(false);
    } catch (err) {
      setError(getErrorMessage(err, '加载向量引擎状态失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleProbe = async () => {
    const valErr = validateVectorEngineForm({ uri, db_name: dbName, collection });
    if (valErr) {
      setError(valErr);
      return;
    }
    setProbing(true);
    setError(null);
    try {
      const res = await probeVectorEngine({
        uri: uri.trim(),
        db_name: dbName.trim(),
        collection: collection.trim(),
        token: token.trim() || undefined,
        clear_token: clearToken,
      });
      setHealth(res);
      setNotice(`Milvus 探测完成：${res.message}`);
    } catch (err) {
      setError(getErrorMessage(err, 'Milvus 集合健康探测失败'));
    } finally {
      setProbing(false);
    }
  };

  const handleSave = async () => {
    const valErr = validateVectorEngineForm({ uri, db_name: dbName, collection });
    if (valErr) {
      setError(valErr);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const updated = await updateVectorEngineConfig({
        enabled,
        provider: 'milvus',
        uri: uri.trim(),
        db_name: dbName.trim(),
        collection: collection.trim(),
        shadow_collection: shadowCollection.trim(),
        dual_write: dualWrite,
        token: token.trim() || undefined,
        clear_token: clearToken,
      });
      setConfig(updated);
      setToken('');
      setClearToken(false);
      setNotice('向量引擎配置已保存');
      await handleProbe();
    } catch (err) {
      setError(getErrorMessage(err, '保存向量引擎配置失败'));
    } finally {
      setSaving(false);
    }
  };

  const healthMeta = getVectorHealthBadge(health?.status);

  return (
    <AdminLayout
      title="向量引擎 (Milvus)"
      subtitle="独立查看 Milvus 向量服务连通性、集合健康度（加载状态 / 维度 / 索引度量 / 行数 / content_revision 契约）与连接配置"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadData()} disabled={loading}>
            刷新
          </Button>
          <AdminLoadingButton
            variant="outlined"
            loading={probing}
            label="探测集合健康"
            loadingLabel="探测中..."
            startIcon={<ProbeIcon />}
            onClick={() => void handleProbe()}
          />
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            label="保存配置"
            loadingLabel="保存中..."
            startIcon={<SaveIcon />}
            onClick={() => void handleSave()}
            sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
          />
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2.5}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          {/* KPI Summary Cards */}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: 'repeat(2, 1fr)', md: 'repeat(4, 1fr)' }, gap: 1.5 }}>
            <Card variant="outlined">
              <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                <Typography variant="caption" color="text.secondary">服务运行状态</Typography>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mt: 0.5 }}>
                  <Chip size="small" color={healthMeta.color} label={healthMeta.label} />
                  {health && <Typography variant="caption" color="text.secondary">{health.latency_ms.toFixed(1)} ms</Typography>}
                </Stack>
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                <Typography variant="caption" color="text.secondary">Milvus 集合总数</Typography>
                <Typography variant="h5" fontWeight={700}>{health?.total_collections ?? 0}</Typography>
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                <Typography variant="caption" color="text.secondary">总向量行数</Typography>
                <Typography variant="h5" fontWeight={700}>{health?.total_rows ?? 0}</Typography>
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent sx={{ py: 1.5, '&:last-child': { pb: 1.5 } }}>
                <Typography variant="caption" color="text.secondary">当前目标集合</Typography>
                <Stack direction="row" spacing={0.75} alignItems="center" sx={{ mt: 0.5 }}>
                  <Typography variant="body2" fontWeight={600} fontFamily="monospace" noWrap>
                    {collection || '-'}
                  </Typography>
                  {health && (
                    <Chip
                      size="small"
                      color={health.active_collection_exists ? 'success' : 'warning'}
                      label={health.active_collection_exists ? '已就绪' : '未创建'}
                    />
                  )}
                </Stack>
              </CardContent>
            </Card>
          </Box>

          {/* Config Card + Probe Checklist Card */}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1.2fr 1fr' }, gap: 2 }}>
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Typography variant="subtitle1" fontWeight={700}>Milvus 连接与集合配置</Typography>
                    <FormControlLabel
                      control={<Switch checked={enabled} onChange={(e) => setEnabled(e.target.checked)} />}
                      label={enabled ? '已启用向量检索' : '向量检索已关闭'}
                    />
                  </Stack>

                  <TextField
                    size="small"
                    label="Milvus URI"
                    value={uri}
                    onChange={(e) => setUri(e.target.value)}
                    placeholder="http://127.0.0.1:19530"
                    fullWidth
                  />
                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                    <TextField
                      size="small"
                      label="Database"
                      value={dbName}
                      onChange={(e) => setDbName(e.target.value)}
                      fullWidth
                    />
                    <TextField
                      size="small"
                      label="主集合 Collection"
                      value={collection}
                      onChange={(e) => setCollection(e.target.value)}
                      fullWidth
                    />
                  </Stack>

                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2} alignItems={{ sm: 'center' }}>
                    <TextField
                      size="small"
                      label="影子集合 Shadow Collection（可选）"
                      value={shadowCollection}
                      onChange={(e) => setShadowCollection(e.target.value)}
                      fullWidth
                    />
                    <FormControlLabel
                      control={<Switch checked={dualWrite} onChange={(e) => setDualWrite(e.target.checked)} />}
                      label="开启双写"
                      sx={{ minWidth: 130 }}
                    />
                  </Stack>

                  <TextField
                    size="small"
                    type="password"
                    label={
                      config?.token_configured
                        ? `Milvus Token（当前：${config.token_preview || '****'}，留空保持不变）`
                        : 'Milvus Token（本地默认可留空）'
                    }
                    value={token}
                    disabled={clearToken}
                    onChange={(e) => setToken(e.target.value)}
                    fullWidth
                  />
                  {config?.token_configured && (
                    <FormControlLabel
                      control={
                        <Checkbox
                          checked={clearToken}
                          onChange={(e) => {
                            setClearToken(e.target.checked);
                            if (e.target.checked) setToken('');
                          }}
                        />
                      }
                      label="清除已存 Token"
                    />
                  )}
                </Stack>
              </CardContent>
            </Card>

            <Card variant="outlined">
              <CardContent>
                <Stack spacing={1.5}>
                  <Typography variant="subtitle1" fontWeight={700}>连通性诊断链路</Typography>
                  {health ? (
                    <>
                      <Alert severity={health.status === 'healthy' ? 'success' : health.status === 'degraded' ? 'warning' : 'error'}>
                        {health.message}
                      </Alert>
                      <Stack spacing={1}>
                        {(health.checks || []).map((chk) => (
                          <Stack
                            key={chk.name}
                            direction="row"
                            justifyContent="space-between"
                            alignItems="center"
                            sx={{ p: 1, borderRadius: 1, bgcolor: '#f8faf9', border: '1px solid #e6ece9' }}
                          >
                            <Stack direction="row" spacing={1} alignItems="center">
                              {chk.success ? <OkIcon color="success" fontSize="small" /> : <ErrIcon color="error" fontSize="small" />}
                              <Typography variant="body2">{chk.message}</Typography>
                            </Stack>
                            {typeof chk.latency_ms === 'number' && chk.latency_ms > 0 && (
                              <Typography variant="caption" color="text.secondary">
                                {chk.latency_ms.toFixed(1)} ms
                              </Typography>
                            )}
                          </Stack>
                        ))}
                      </Stack>
                    </>
                  ) : (
                    <Typography variant="body2" color="text.secondary">
                      点击右上角「探测集合健康」获取实时 Milvus 诊断结果。
                    </Typography>
                  )}
                </Stack>
              </CardContent>
            </Card>
          </Box>

          {/* Milvus Collection Health Matrix */}
          <Card variant="outlined">
            <CardContent>
              <Stack spacing={2}>
                <Stack direction="row" justifyContent="space-between" alignItems="center">
                  <Box>
                    <Typography variant="subtitle1" fontWeight={700}>Milvus 集合健康矩阵</Typography>
                    <Typography variant="caption" color="text.secondary">
                      实时探测各集合的 LoadState、向量维度、相似度度量、行数及 content_revision Schema 契约
                    </Typography>
                  </Box>
                  <Chip size="small" icon={<CollectionIcon />} label={`${health?.collections?.length ?? 0} 个集合`} />
                </Stack>

                {!health || health.collections.length === 0 ? (
                  <Alert severity="info">
                    当前 Milvus 实例中暂无已发现集合（可在执行文档向量建库后自动初始化，或点击上方重新探测）。
                  </Alert>
                ) : (
                  <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: 'repeat(2, 1fr)', xl: 'repeat(3, 1fr)' }, gap: 2 }}>
                    {health.collections.map((col) => (
                      <Card
                        key={col.name}
                        variant="outlined"
                        sx={{
                          borderColor: col.is_active ? '#0F5132' : undefined,
                          borderWidth: col.is_active ? 2 : 1,
                        }}
                      >
                        <CardContent>
                          <Stack spacing={1.25}>
                            <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                              <Typography variant="subtitle2" fontWeight={700} fontFamily="monospace" noWrap>
                                {col.name}
                              </Typography>
                              <Stack direction="row" spacing={0.5}>
                                {col.is_active && <Chip size="small" color="success" label="主集合" />}
                                {col.is_shadow && <Chip size="small" color="info" label="影子集合" />}
                              </Stack>
                            </Stack>

                            <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                              <Chip
                                size="small"
                                color={col.load_state === 'LoadStateLoaded' ? 'success' : 'warning'}
                                label={col.load_state === 'LoadStateLoaded' ? `已加载 (${col.load_progress}%)` : col.load_state}
                              />
                              <Chip size="small" variant="outlined" label={`行数 ${col.row_count}`} />
                              {col.vector_dim ? <Chip size="small" variant="outlined" label={`Dim ${col.vector_dim}`} /> : null}
                              {col.metric_type ? <Chip size="small" variant="outlined" label={col.metric_type} /> : null}
                            </Stack>

                            <Box sx={{ p: 1, borderRadius: 1, bgcolor: '#f8faf9', border: '1px solid #e6ece9' }}>
                              <Typography variant="caption" color="text.secondary" display="block">
                                字段数：{col.field_count} · Shards：{col.shards_num ?? 1} · Partitions：{col.partitions_num ?? 1}
                              </Typography>
                              <Typography
                                variant="caption"
                                color={col.has_content_revision_int64 ? 'success.main' : 'warning.main'}
                                display="block"
                                sx={{ mt: 0.25 }}
                              >
                                content_revision (Int64)：{col.has_content_revision_int64 ? '符合 M5 版本契约' : '缺失显式 Int64 字段'}
                              </Typography>
                            </Box>
                          </Stack>
                        </CardContent>
                      </Card>
                    ))}
                  </Box>
                )}
              </Stack>
            </CardContent>
          </Card>
        </Stack>
      </Container>
    </AdminLayout>
  );
}
