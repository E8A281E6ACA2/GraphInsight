import { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Divider,
  IconButton,
  LinearProgress,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import {
  CheckCircleOutline as EnabledIcon,
  ContentCopy as CopyIcon,
  HighlightOff as DisabledIcon,
  Key as ActivateIcon,
  Preview as PreviewIcon,
  Refresh as RefreshIcon,
  RestartAlt as ResetIcon,
  VerifiedUser as LicenseIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  activateAdminLicense,
  fetchAdminLicense,
  resetAdminLicense,
  verifyPreviewLicense,
} from '../../services/licenseService';
import {
  computeQuotaUsagePercent,
  formatLicenseDaysRemaining,
  getEditionFeaturesSummary,
  parseLicenseStatusBadge,
  validateLicenseTokenFormat,
  type EffectiveLicenseInfo,
  type LicenseUsageCounters,
} from '../../services/licenseUtils';
import { getErrorMessage } from '../../utils/errorMessage';

export default function LicensePage() {
  const [license, setLicense] = useState<EffectiveLicenseInfo | null>(null);
  const [usage, setUsage] = useState<LicenseUsageCounters>({ users: 0, knowledge_bases: 0, documents: 0 });
  const [tokenInput, setTokenInput] = useState('');
  const [previewResult, setPreviewResult] = useState<EffectiveLicenseInfo | null>(null);
  const [loading, setLoading] = useState(false);
  const [activating, setActivating] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const loadLicense = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetchAdminLicense();
      setLicense(res.license);
      setUsage(res.usage);
    } catch (err) {
      setError(getErrorMessage(err, '获取授权许可状态失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadLicense();
  }, [loadLicense]);

  const statusBadge = useMemo(
    () => parseLicenseStatusBadge(license?.status || 'unlicensed'),
    [license?.status]
  );

  const featureRows = useMemo(
    () => getEditionFeaturesSummary(license?.features || {}),
    [license?.features]
  );

  const handleCopyFingerprint = async () => {
    if (license?.machine_fingerprint && navigator.clipboard) {
      await navigator.clipboard.writeText(license.machine_fingerprint);
      setNotice('设备指纹已复制到剪贴板');
    }
  };

  const handleVerifyPreview = async () => {
    const valErr = validateLicenseTokenFormat(tokenInput);
    if (valErr) {
      setError(valErr);
      return;
    }
    setPreviewing(true);
    setError(null);
    setPreviewResult(null);
    try {
      const res = await verifyPreviewLicense(tokenInput.trim());
      setPreviewResult(res);
      setNotice('离线令牌签名与设备指纹校验通过（尚未写入激活）');
    } catch (err) {
      setError(getErrorMessage(err, '离线验签失败'));
    } finally {
      setPreviewing(false);
    }
  };

  const handleActivate = async () => {
    const valErr = validateLicenseTokenFormat(tokenInput);
    if (valErr) {
      setError(valErr);
      return;
    }
    setActivating(true);
    setError(null);
    try {
      const res = await activateAdminLicense(tokenInput.trim());
      setLicense(res.license);
      setUsage(res.usage);
      setPreviewResult(null);
      setTokenInput('');
      setNotice(`已成功激活 ${res.license.edition.toUpperCase()} 授权`);
    } catch (err) {
      setError(getErrorMessage(err, '激活离线授权失败'));
    } finally {
      setActivating(false);
    }
  };

  const handleReset = async () => {
    setError(null);
    try {
      const res = await resetAdminLicense();
      setLicense(res);
      setPreviewResult(null);
      setNotice('已重置为社区基础版默认授权');
    } catch (err) {
      setError(getErrorMessage(err, '重置授权状态失败'));
    }
  };

  const quotaCards = useMemo(() => {
    if (!license) return [];
    return [
      { label: '管理员 / 用户数', used: usage.users, max: license.quotas.max_users },
      { label: '知识库数量', used: usage.knowledge_bases, max: license.quotas.max_kbs },
      { label: '活跃文档数量', used: usage.documents, max: license.quotas.max_documents },
    ];
  }, [license, usage]);

  return (
    <AdminLayout
      title="授权许可"
      subtitle="管理 Ed25519 离线商业授权、设备指纹绑定、配额上限与只读宽限保护"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadLicense()} disabled={loading}>
            刷新
          </Button>
          {license && license.status !== 'unlicensed' && (
            <Button variant="outlined" color="warning" startIcon={<ResetIcon />} onClick={() => void handleReset()}>
              重置为社区版
            </Button>
          )}
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2.5}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}
          {license?.readonly_grace && (
            <Alert severity="warning">
              当前处于「{statusBadge.label}」模式：核心查询保持可用，请尽快在下方激活新授权以恢复完整写操作权限。
            </Alert>
          )}

          {/* Hero Status & Machine Fingerprint */}
          <Card variant="outlined">
            <CardContent>
              <Stack spacing={2}>
                <Stack direction="row" justifyContent="space-between" alignItems="center" flexWrap="wrap" gap={1}>
                  <Stack direction="row" spacing={1.5} alignItems="center">
                    <LicenseIcon sx={{ color: '#0F5132', fontSize: 30 }} />
                    <Box>
                      <Stack direction="row" spacing={1} alignItems="center">
                        <Typography variant="h6">
                          {(license?.edition || 'community').toUpperCase()} 版本
                        </Typography>
                        <Chip size="small" color={statusBadge.color} label={statusBadge.label} />
                      </Stack>
                      <Typography variant="body2" color="text.secondary">
                        {license ? formatLicenseDaysRemaining(license.status, license.days_remaining, license.grace_days) : '加载中...'}
                        {license?.customer_name ? ` · 授权主体: ${license.customer_name}` : ''}
                        {license?.masked_token ? ` · 令牌: ${license.masked_token}` : ''}
                      </Typography>
                    </Box>
                  </Stack>
                  {license?.expires_at && (
                    <Typography variant="caption" color="text.secondary">
                      到期时间: {license.expires_at}
                    </Typography>
                  )}
                </Stack>

                <Divider />
                <Stack direction="row" alignItems="center" justifyContent="space-between" flexWrap="wrap" gap={1}>
                  <Box>
                    <Typography variant="caption" color="text.secondary" display="block">
                      当前节点设备指纹 (用于签发节点绑定许可)
                    </Typography>
                    <Typography variant="body2" sx={{ fontFamily: 'monospace', wordBreak: 'break-all' }}>
                      {license?.machine_fingerprint || '-'}
                    </Typography>
                  </Box>
                  <IconButton size="small" onClick={() => void handleCopyFingerprint()} aria-label="复制设备指纹">
                    <CopyIcon fontSize="small" />
                  </IconButton>
                </Stack>
              </Stack>
            </CardContent>
          </Card>

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '1fr 1fr' }, gap: 2 }}>
            {/* Quota Usage */}
            <Card variant="outlined">
              <CardContent>
                <Typography variant="subtitle1" fontWeight={600} sx={{ mb: 2 }}>
                  配额使用概览
                </Typography>
                <Stack spacing={2}>
                  {quotaCards.map((q) => {
                    const pct = computeQuotaUsagePercent(q.used, q.max);
                    return (
                      <Box key={q.label}>
                        <Stack direction="row" justifyContent="space-between" sx={{ mb: 0.5 }}>
                          <Typography variant="body2">{q.label}</Typography>
                          <Typography variant="body2" color="text.secondary">
                            {q.used} / {q.max > 0 ? q.max : '不限'}
                          </Typography>
                        </Stack>
                        <LinearProgress
                          variant="determinate"
                          value={q.max > 0 ? pct : 15}
                          color={pct >= 90 ? 'error' : pct >= 75 ? 'warning' : 'success'}
                          sx={{ height: 8, borderRadius: 4 }}
                        />
                      </Box>
                    );
                  })}
                </Stack>
              </CardContent>
            </Card>

            {/* Feature Matrix */}
            <Card variant="outlined">
              <CardContent>
                <Typography variant="subtitle1" fontWeight={600} sx={{ mb: 2 }}>
                  功能模块授权清单
                </Typography>
                <Box sx={{ display: 'grid', gridTemplateColumns: 'repeat(2, 1fr)', gap: 1 }}>
                  {featureRows.map((feat) => (
                    <Chip
                      key={feat.key}
                      size="small"
                      variant={feat.enabled ? 'filled' : 'outlined'}
                      color={feat.enabled ? 'success' : 'default'}
                      icon={feat.enabled ? <EnabledIcon /> : <DisabledIcon />}
                      label={feat.label}
                      sx={{ justifyContent: 'flex-start' }}
                    />
                  ))}
                </Box>
              </CardContent>
            </Card>
          </Box>

          {/* Offline Verify & Activate */}
          <Card variant="outlined">
            <CardContent>
              <Stack spacing={2}>
                <Typography variant="subtitle1" fontWeight={600}>
                  离线许可验证与激活
                </Typography>
                <TextField
                  label="粘贴离线授权令牌 (GI1.<payload>.<signature>)"
                  value={tokenInput}
                  onChange={(e) => setTokenInput(e.target.value)}
                  multiline
                  minRows={3}
                  fullWidth
                />
                <Stack direction="row" spacing={1.5}>
                  <AdminLoadingButton
                    variant="outlined"
                    loading={previewing}
                    label="预校验令牌"
                    loadingLabel="校验中..."
                    startIcon={<PreviewIcon />}
                    onClick={() => void handleVerifyPreview()}
                  />
                  <AdminLoadingButton
                    variant="contained"
                    loading={activating}
                    label="激活授权"
                    loadingLabel="激活中..."
                    startIcon={<ActivateIcon />}
                    onClick={() => void handleActivate()}
                    sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
                  />
                </Stack>
                {previewResult && (
                  <Alert severity="info">
                    预校验通过：版本 {previewResult.edition.toUpperCase()} · 客户 {previewResult.customer_name} · 状态 {parseLicenseStatusBadge(previewResult.status).label} · 到期 {previewResult.expires_at}
                  </Alert>
                )}
              </Stack>
            </CardContent>
          </Card>
        </Stack>
      </Container>
    </AdminLayout>
  );
}
