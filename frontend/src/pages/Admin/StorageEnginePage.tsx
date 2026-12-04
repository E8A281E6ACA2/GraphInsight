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
  LinearProgress,
  Stack,
  Switch,
  TextField,
  Typography,
} from '@mui/material';
import {
  CheckCircleOutline as OkIcon,
  CloudQueue as CloudIcon,
  ErrorOutline as ErrIcon,
  FolderOpen as LocalIcon,
  NetworkCheck as ProbeIcon,
  Refresh as RefreshIcon,
  Save as SaveIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  fetchStorageEngineOverview,
  probeStorageEngine,
  updateStorageEngineConfig,
} from '../../services/infraEngineService';
import {
  STORAGE_PROVIDER_CARDS,
  formatByteSize,
  validateStorageEngineForm,
  type LocalStorageDiskStats,
  type StorageProbeResult,
  type StorageProviderId,
} from '../../services/infraEngineUtils';
import { getErrorMessage } from '../../utils/errorMessage';

export default function StorageEnginePage() {
  const [loading, setLoading] = useState(false);
  const [probing, setProbing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [activeProvider, setActiveProvider] = useState<StorageProviderId>('local');
  const [diskStats, setDiskStats] = useState<LocalStorageDiskStats | null>(null);
  const [probeResult, setProbeResult] = useState<StorageProbeResult | null>(null);

  // Object storage fields
  const [endpoint, setEndpoint] = useState('');
  const [bucket, setBucket] = useState('graphinsight');
  const [region, setRegion] = useState('us-east-1');
  const [prefix, setPrefix] = useState('');
  const [accessKeyId, setAccessKeyId] = useState('');
  const [secretAccessKey, setSecretAccessKey] = useState('');
  const [secretConfigured, setSecretConfigured] = useState(false);
  const [secretPreview, setSecretPreview] = useState('');
  const [clearSecret, setClearSecret] = useState(false);
  const [useSSL, setUseSSL] = useState(false);
  const [pathStyle, setPathStyle] = useState(true);

  const loadData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const overview = await fetchStorageEngineOverview();
      const prov = (overview.config.active_provider || 'local').toLowerCase() as StorageProviderId;
      setActiveProvider(['local', 'minio', 's3', 'oss'].includes(prov) ? prov : 'local');
      setDiskStats(overview.disk_stats);
      const obj = overview.config.object_storage;
      setEndpoint(obj.endpoint || '');
      setBucket(obj.bucket || 'graphinsight');
      setRegion(obj.region || 'us-east-1');
      setPrefix(obj.prefix || '');
      setAccessKeyId(obj.access_key_id || '');
      setSecretConfigured(Boolean(obj.secret_configured));
      setSecretPreview(obj.secret_preview || '');
      setSecretAccessKey('');
      setClearSecret(false);
      setUseSSL(Boolean(obj.use_ssl));
      setPathStyle(Boolean(obj.path_style));
    } catch (err) {
      setError(getErrorMessage(err, '加载存储引擎配置失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const handleSelectProvider = (id: StorageProviderId) => {
    setActiveProvider(id);
    setProbeResult(null);
    const meta = STORAGE_PROVIDER_CARDS.find((c) => c.id === id);
    if (meta && id !== 'local') {
      if (!endpoint.trim() && meta.suggestedEndpoint) {
        setEndpoint(meta.suggestedEndpoint);
      }
      if (!region.trim() || region === 'local') {
        setRegion(meta.suggestedRegion);
      }
      setPathStyle(meta.defaultPathStyle);
      setUseSSL(meta.suggestedEndpoint.startsWith('https://'));
    }
  };

  const handleProbe = async (overrideProvider?: StorageProviderId) => {
    const targetProv = overrideProvider || activeProvider;
    const valErr = validateStorageEngineForm({
      active_provider: targetProv,
      endpoint,
      bucket,
      prefix,
    });
    if (valErr && targetProv !== 'local') {
      setError(valErr);
      return;
    }
    setProbing(true);
    setError(null);
    try {
      const res = await probeStorageEngine({
        provider: targetProv,
        endpoint: endpoint.trim(),
        bucket: bucket.trim(),
        region: region.trim(),
        prefix: prefix.trim(),
        access_key_id: accessKeyId.trim(),
        secret_access_key: secretAccessKey.trim() || undefined,
        clear_secret: clearSecret,
        use_ssl: useSSL,
        path_style: pathStyle,
      });
      setProbeResult(res);
      if (res.disk_stats) {
        setDiskStats(res.disk_stats);
      }
      if (res.success) {
        setNotice(res.message);
      } else {
        setError(res.message);
      }
    } catch (err) {
      setError(getErrorMessage(err, '存储引擎连通性测试失败'));
    } finally {
      setProbing(false);
    }
  };

  const handleSave = async () => {
    const valErr = validateStorageEngineForm({
      active_provider: activeProvider,
      endpoint,
      bucket,
      prefix,
    });
    if (valErr) {
      setError(valErr);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const updated = await updateStorageEngineConfig({
        active_provider: activeProvider,
        endpoint: endpoint.trim(),
        bucket: bucket.trim(),
        region: region.trim(),
        prefix: prefix.trim(),
        access_key_id: accessKeyId.trim(),
        secret_access_key: secretAccessKey.trim() || undefined,
        clear_secret: clearSecret,
        use_ssl: useSSL,
        path_style: pathStyle,
      });
      setSecretConfigured(Boolean(updated.object_storage.secret_configured));
      setSecretPreview(updated.object_storage.secret_preview || '');
      setSecretAccessKey('');
      setClearSecret(false);
      setNotice(`存储引擎配置已保存并激活「${activeProvider}」`);
    } catch (err) {
      setError(getErrorMessage(err, '保存存储引擎配置失败'));
    } finally {
      setSaving(false);
    }
  };

  const diskUsedPct =
    diskStats && diskStats.total_bytes > 0
      ? Math.min(100, Math.round((diskStats.used_bytes / diskStats.total_bytes) * 100))
      : 0;

  return (
    <AdminLayout
      title="存储引擎 (Local / S3 / MinIO / OSS)"
      subtitle="卡片化管理本地 POSIX 磁盘存储与 MinIO / Amazon S3 / 阿里云 OSS 对象存储配置，支持可写性检查与 SigV4 连通性探测"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadData()} disabled={loading}>
            刷新
          </Button>
          <AdminLoadingButton
            variant="outlined"
            loading={probing}
            label="测试连通性"
            loadingLabel="探测中..."
            startIcon={<ProbeIcon />}
            onClick={() => void handleProbe()}
          />
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            label="保存并激活"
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

          {/* Provider Selector Card Matrix */}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: 'repeat(2, 1fr)', xl: 'repeat(4, 1fr)' }, gap: 2 }}>
            {STORAGE_PROVIDER_CARDS.map((card) => {
              const selected = activeProvider === card.id;
              return (
                <Card
                  key={card.id}
                  variant="outlined"
                  onClick={() => handleSelectProvider(card.id)}
                  sx={{
                    cursor: 'pointer',
                    borderColor: selected ? '#0F5132' : undefined,
                    borderWidth: selected ? 2 : 1,
                    bgcolor: selected ? 'rgba(15, 81, 50, 0.03)' : undefined,
                  }}
                >
                  <CardContent>
                    <Stack spacing={1}>
                      <Stack direction="row" justifyContent="space-between" alignItems="center">
                        <Stack direction="row" spacing={1} alignItems="center">
                          {card.id === 'local' ? <LocalIcon color={selected ? 'primary' : 'action'} /> : <CloudIcon color={selected ? 'primary' : 'action'} />}
                          <Typography variant="subtitle2" fontWeight={700}>{card.title}</Typography>
                        </Stack>
                        <Chip size="small" color={selected ? 'success' : 'default'} label={selected ? '当前选中' : card.badge} />
                      </Stack>
                      <Typography variant="caption" color="text.secondary">
                        {card.subtitle}
                      </Typography>
                    </Stack>
                  </CardContent>
                </Card>
              );
            })}
          </Box>

          {/* Local Disk Card & Object Storage Card */}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1fr 1.25fr' }, gap: 2 }}>
            {/* Local Disk Health Card */}
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Typography variant="subtitle1" fontWeight={700}>本地磁盘存储状态</Typography>
                    <Button size="small" startIcon={<ProbeIcon />} onClick={() => void handleProbe('local')} disabled={probing}>
                      检测本地磁盘
                    </Button>
                  </Stack>

                  {diskStats ? (
                    <Stack spacing={1.5}>
                      <Box>
                        <Stack direction="row" justifyContent="space-between" sx={{ mb: 0.5 }}>
                          <Typography variant="caption" color="text.secondary">
                            磁盘占用 ({formatByteSize(diskStats.used_bytes)} / {formatByteSize(diskStats.total_bytes)})
                          </Typography>
                          <Typography variant="caption" fontWeight={600}>
                            剩余 {formatByteSize(diskStats.free_bytes)} ({diskUsedPct}%)
                          </Typography>
                        </Stack>
                        <LinearProgress variant="determinate" value={diskUsedPct} color={diskUsedPct > 90 ? 'error' : 'success'} sx={{ height: 8, borderRadius: 4 }} />
                      </Box>

                      <Box sx={{ p: 1.5, borderRadius: 1.5, bgcolor: '#f8faf9', border: '1px solid #e6ece9' }}>
                        <Typography variant="caption" color="text.secondary" display="block">
                          文档目录：<code>{diskStats.document_path}</code> ({diskStats.document_dir_ready ? '就绪' : '不存在'})
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.5 }}>
                          解析产物目录：<code>{diskStats.parsed_path}</code> ({diskStats.parsed_dir_ready ? '就绪' : '按需自动创建'})
                        </Typography>
                        <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 0.5 }}>
                          媒体目录：<code>{diskStats.media_path}</code> ({diskStats.media_dir_ready ? '就绪' : '不存在'})
                        </Typography>
                      </Box>

                      <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                        <Chip
                          size="small"
                          color={diskStats.writable ? 'success' : 'error'}
                          label={diskStats.writable ? '目录可写' : '不可写'}
                        />
                        <Chip
                          size="small"
                          variant="outlined"
                          label={`文件数 ${diskStats.document_files}${diskStats.walk_truncated ? '+' : ''}`}
                        />
                        <Chip size="small" variant="outlined" label={`文档体积 ${formatByteSize(diskStats.document_bytes)}`} />
                      </Stack>
                    </Stack>
                  ) : (
                    <Typography variant="body2" color="text.secondary">暂无本地磁盘统计信息</Typography>
                  )}
                </Stack>
              </CardContent>
            </Card>

            {/* S3 / MinIO / OSS Card */}
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Typography variant="subtitle1" fontWeight={700}>
                      S3 / MinIO / OSS 对象存储配置
                    </Typography>
                    <Chip
                      size="small"
                      color={activeProvider === 'local' ? 'default' : 'primary'}
                      label={activeProvider === 'local' ? '当前激活：本地磁盘（可预填并测试对象存储）' : `当前激活：${activeProvider.toUpperCase()}`}
                    />
                  </Stack>

                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                    <TextField
                      size="small"
                      label="Endpoint URL"
                      value={endpoint}
                      onChange={(e) => setEndpoint(e.target.value)}
                      placeholder="http://127.0.0.1:9000"
                      fullWidth
                    />
                    <TextField
                      size="small"
                      label="Bucket 名称"
                      value={bucket}
                      onChange={(e) => setBucket(e.target.value)}
                      placeholder="graphinsight"
                      fullWidth
                    />
                  </Stack>

                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                    <TextField
                      size="small"
                      label="Region"
                      value={region}
                      onChange={(e) => setRegion(e.target.value)}
                      placeholder="us-east-1"
                      fullWidth
                    />
                    <TextField
                      size="small"
                      label="相对目录前缀 Prefix (可选)"
                      value={prefix}
                      onChange={(e) => setPrefix(e.target.value)}
                      placeholder="graphinsight/prod"
                      fullWidth
                    />
                  </Stack>

                  <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2}>
                    <TextField
                      size="small"
                      label="Access Key ID"
                      value={accessKeyId}
                      onChange={(e) => setAccessKeyId(e.target.value)}
                      fullWidth
                    />
                    <TextField
                      size="small"
                      type="password"
                      label={
                        secretConfigured
                          ? `Secret Access Key（当前：${secretPreview || '****'}，留空保持不变）`
                          : 'Secret Access Key'
                      }
                      value={secretAccessKey}
                      disabled={clearSecret}
                      onChange={(e) => setSecretAccessKey(e.target.value)}
                      fullWidth
                    />
                  </Stack>

                  <Stack direction="row" spacing={2} flexWrap="wrap" alignItems="center">
                    <FormControlLabel
                      control={<Switch checked={useSSL} onChange={(e) => setUseSSL(e.target.checked)} />}
                      label="启用 HTTPS (SSL)"
                    />
                    <FormControlLabel
                      control={<Switch checked={pathStyle} onChange={(e) => setPathStyle(e.target.checked)} />}
                      label="Path-Style URL（MinIO 推荐）"
                    />
                    {secretConfigured && (
                      <FormControlLabel
                        control={
                          <Checkbox
                            checked={clearSecret}
                            onChange={(e) => {
                              setClearSecret(e.target.checked);
                              if (e.target.checked) setSecretAccessKey('');
                            }}
                          />
                        }
                        label="清除已存 Secret Key"
                      />
                    )}
                  </Stack>
                </Stack>
              </CardContent>
            </Card>
          </Box>

          {/* Connectivity Probe Result Card */}
          {probeResult && (
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={1.5}>
                  <Stack direction="row" justifyContent="space-between" alignItems="center">
                    <Typography variant="subtitle1" fontWeight={700}>
                      最近连通性测试结果 ({probeResult.provider.toUpperCase()})
                    </Typography>
                    <Chip
                      size="small"
                      color={probeResult.success ? 'success' : 'error'}
                      label={probeResult.success ? `通过 · ${probeResult.latency_ms.toFixed(1)} ms` : `失败 · ${probeResult.latency_ms.toFixed(1)} ms`}
                    />
                  </Stack>
                  <Alert severity={probeResult.success ? 'success' : 'error'}>{probeResult.message}</Alert>
                  <Stack spacing={1}>
                    {(probeResult.checks || []).map((chk) => (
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
                </Stack>
              </CardContent>
            </Card>
          )}
        </Stack>
      </Container>
    </AdminLayout>
  );
}
