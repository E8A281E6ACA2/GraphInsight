import { useCallback, useEffect, useState, type ChangeEvent } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Divider,
  FormControlLabel,
  Stack,
  Switch,
  TextField,
  Typography,
} from '@mui/material';
import {
  Brush as BrandIcon,
  CloudUpload as UploadIcon,
  Refresh as RefreshIcon,
  RestartAlt as ResetIcon,
  Save as SaveIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { useBranding } from '../../contexts/BrandingContext';
import {
  fetchAdminBranding,
  resetAdminBranding,
  updateAdminBranding,
  uploadAdminBrandAsset,
} from '../../services/brandingService';
import {
  DEFAULT_BRANDING,
  normalizeHexColor,
  resolveBrandAssetUrl,
  validateBrandUploadFile,
} from '../../services/brandingUtils';
import { getErrorMessage } from '../../utils/errorMessage';

export default function BrandingPage() {
  const navigate = useNavigate();
  const { refreshBranding } = useBranding();

  const [licensed, setLicensed] = useState(false);
  const [edition, setEdition] = useState('community');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [brandName, setBrandName] = useState(DEFAULT_BRANDING.brand_name);
  const [brandSubtitle, setBrandSubtitle] = useState(DEFAULT_BRANDING.brand_subtitle);
  const [browserTitle, setBrowserTitle] = useState(DEFAULT_BRANDING.browser_title);
  const [loginHeading, setLoginHeading] = useState(DEFAULT_BRANDING.login_heading);
  const [loginSubheading, setLoginSubheading] = useState(DEFAULT_BRANDING.login_subheading);
  const [footerCopyright, setFooterCopyright] = useState(DEFAULT_BRANDING.footer_copyright);
  const [hidePoweredBy, setHidePoweredBy] = useState(false);
  const [primaryColor, setPrimaryColor] = useState(DEFAULT_BRANDING.primary_color);
  const [accentColor, setAccentColor] = useState(DEFAULT_BRANDING.accent_color);
  const [logoUrl, setLogoUrl] = useState('');
  const [faviconUrl, setFaviconUrl] = useState('');
  const [heroUrl, setHeroUrl] = useState('');

  const loadConfig = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const res = await fetchAdminBranding();
      const b = res.branding;
      setLicensed(res.white_label_licensed);
      setEdition(res.license_edition || 'community');
      setBrandName(b.brand_name || DEFAULT_BRANDING.brand_name);
      setBrandSubtitle(b.brand_subtitle || DEFAULT_BRANDING.brand_subtitle);
      setBrowserTitle(b.browser_title || DEFAULT_BRANDING.browser_title);
      setLoginHeading(b.login_heading || DEFAULT_BRANDING.login_heading);
      setLoginSubheading(b.login_subheading || DEFAULT_BRANDING.login_subheading);
      setFooterCopyright(b.footer_copyright || DEFAULT_BRANDING.footer_copyright);
      setHidePoweredBy(Boolean(b.hide_powered_by));
      setPrimaryColor(b.primary_color || DEFAULT_BRANDING.primary_color);
      setAccentColor(b.accent_color || DEFAULT_BRANDING.accent_color);
      setLogoUrl(b.logo_url || '');
      setFaviconUrl(b.favicon_url || '');
      setHeroUrl(b.login_hero_url || '');
    } catch (err) {
      setError(getErrorMessage(err, '加载品牌外观配置失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadConfig();
  }, [loadConfig]);

  const handleSave = async () => {
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      await updateAdminBranding({
        brand_name: brandName.trim(),
        brand_subtitle: brandSubtitle.trim(),
        browser_title: browserTitle.trim(),
        login_heading: loginHeading.trim(),
        login_subheading: loginSubheading.trim(),
        footer_copyright: footerCopyright.trim(),
        hide_powered_by: hidePoweredBy,
        primary_color: normalizeHexColor(primaryColor, DEFAULT_BRANDING.primary_color),
        accent_color: normalizeHexColor(accentColor, DEFAULT_BRANDING.accent_color),
      });
      await Promise.all([loadConfig(), refreshBranding()]);
      setNotice('品牌外观配置已保存并立即生效');
    } catch (err) {
      setError(getErrorMessage(err, '保存品牌外观配置失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleUploadAsset = (slot: 'logo' | 'favicon' | 'login_hero') => async (e: ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    const valErr = validateBrandUploadFile(slot, file);
    if (valErr) {
      setError(valErr);
      return;
    }
    setError(null);
    setNotice(null);
    try {
      const base64 = await new Promise<string>((resolve, reject) => {
        const reader = new FileReader();
        reader.onload = () => {
          const res = String(reader.result || '');
          const idx = res.indexOf(',');
          resolve(idx >= 0 ? res.slice(idx + 1) : res);
        };
        reader.onerror = () => reject(new Error('文件读取失败'));
        reader.readAsDataURL(file);
      });
      await uploadAdminBrandAsset(slot, {
        mime_type: file.type || 'image/png',
        content_base64: base64,
      });
      await Promise.all([loadConfig(), refreshBranding()]);
      setNotice(`已更新 ${slot} 品牌资源`);
    } catch (err) {
      setError(getErrorMessage(err, '上传品牌资源失败'));
    }
  };

  const handleReset = async () => {
    setError(null);
    try {
      await resetAdminBranding();
      await Promise.all([loadConfig(), refreshBranding()]);
      setNotice('已重置为系统默认品牌外观');
    } catch (err) {
      setError(getErrorMessage(err, '重置品牌外观失败'));
    }
  };

  return (
    <AdminLayout
      title="品牌外观"
      subtitle="定制白标名称、主题配色、登录页欢迎语以及经安全过滤的 Logo/Favicon 资源"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadConfig()} disabled={loading}>
            刷新
          </Button>
          <Button variant="outlined" color="warning" startIcon={<ResetIcon />} onClick={() => void handleReset()}>
            恢复默认
          </Button>
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            disabled={!licensed}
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
          {!licensed && (
            <Alert
              severity="warning"
              action={
                <Button color="inherit" size="small" onClick={() => navigate('/admin/license')}>
                  前往激活
                </Button>
              }
            >
              当前授权版本 ({edition.toUpperCase()}) 尚未包含白标 OEM 功能。如需修改自定义品牌名称、配色与图标，请先在授权许可中心激活企业或 OEM 授权。
            </Alert>
          )}
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1.2fr 0.8fr' }, gap: 2.5 }}>
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Stack direction="row" spacing={1} alignItems="center">
                    <BrandIcon fontSize="small" sx={{ color: '#0F5132' }} />
                    <Typography variant="subtitle1" fontWeight={600}>
                      品牌文本与配色
                    </Typography>
                  </Stack>
                  <Divider />
                  <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', sm: '1fr 1fr' }, gap: 2 }}>
                    <TextField label="品牌名称" value={brandName} onChange={(e) => setBrandName(e.target.value)} size="small" disabled={!licensed} />
                    <TextField label="副标题" value={brandSubtitle} onChange={(e) => setBrandSubtitle(e.target.value)} size="small" disabled={!licensed} />
                  </Box>
                  <TextField label="浏览器标签页标题" value={browserTitle} onChange={(e) => setBrowserTitle(e.target.value)} size="small" fullWidth disabled={!licensed} />
                  <TextField label="登录页主标题" value={loginHeading} onChange={(e) => setLoginHeading(e.target.value)} size="small" fullWidth disabled={!licensed} />
                  <TextField label="登录页引导说明" value={loginSubheading} onChange={(e) => setLoginSubheading(e.target.value)} size="small" fullWidth multiline minRows={2} disabled={!licensed} />
                  <TextField label="页脚版权声明" value={footerCopyright} onChange={(e) => setFooterCopyright(e.target.value)} size="small" fullWidth disabled={!licensed} />
                  <Box sx={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 2 }}>
                    <TextField label="主题主色 (#RRGGBB)" value={primaryColor} onChange={(e) => setPrimaryColor(e.target.value)} size="small" disabled={!licensed} />
                    <TextField label="强调色 (#RRGGBB)" value={accentColor} onChange={(e) => setAccentColor(e.target.value)} size="small" disabled={!licensed} />
                  </Box>
                  <FormControlLabel
                    control={<Switch checked={hidePoweredBy} onChange={(e) => setHidePoweredBy(e.target.checked)} disabled={!licensed} />}
                    label="隐藏默认系统标识 (OEM 模式)"
                  />

                  <Divider />
                  <Typography variant="subtitle2">图片资源上传 (自动执行 Magic-Byte 与 SVG 安全过滤)</Typography>
                  <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap>
                    <Button component="label" variant="outlined" startIcon={<UploadIcon />} disabled={!licensed}>
                      上传 Logo (&lt;=512KB)
                      <input type="file" hidden accept="image/png,image/jpeg,image/webp,image/svg+xml" onChange={handleUploadAsset('logo')} />
                    </Button>
                    <Button component="label" variant="outlined" startIcon={<UploadIcon />} disabled={!licensed}>
                      上传 Favicon (&lt;=128KB)
                      <input type="file" hidden accept="image/png,image/x-icon,image/svg+xml" onChange={handleUploadAsset('favicon')} />
                    </Button>
                    <Button component="label" variant="outlined" startIcon={<UploadIcon />} disabled={!licensed}>
                      上传登录展示图 (&lt;=1MB)
                      <input type="file" hidden accept="image/png,image/jpeg,image/webp,image/svg+xml" onChange={handleUploadAsset('login_hero')} />
                    </Button>
                  </Stack>
                </Stack>
              </CardContent>
            </Card>

            {/* Live Preview */}
            <Card variant="outlined">
              <CardContent>
                <Stack spacing={2}>
                  <Typography variant="subtitle1" fontWeight={600}>
                    实时外观预览
                  </Typography>
                  <Divider />
                  <Box sx={{ border: '1px solid #d9e2ec', borderRadius: 2, overflow: 'hidden' }}>
                    <Box sx={{ px: 2, py: 1.5, bgcolor: normalizeHexColor(primaryColor), color: '#fff', display: 'flex', alignItems: 'center', gap: 1.5 }}>
                      <Box
                        component="img"
                        src={resolveBrandAssetUrl(logoUrl, '/icon.png')}
                        alt={brandName}
                        sx={{ width: 32, height: 32, borderRadius: 1, bgcolor: '#fff', objectFit: 'contain' }}
                      />
                      <Box>
                        <Typography variant="subtitle2" fontWeight={700}>{brandName}</Typography>
                        <Typography variant="caption" sx={{ opacity: 0.9 }}>{brandSubtitle}</Typography>
                      </Box>
                    </Box>
                    <Box sx={{ p: 2, bgcolor: '#f8fafc' }}>
                      <Typography variant="subtitle1" fontWeight={700} sx={{ mb: 0.5 }}>{loginHeading}</Typography>
                      <Typography variant="body2" color="text.secondary" sx={{ mb: 1.5 }}>{loginSubheading}</Typography>
                      {heroUrl && (
                        <Box component="img" src={heroUrl} alt="Login Hero" sx={{ width: '100%', maxHeight: 140, objectFit: 'cover', borderRadius: 1.5, mb: 1.5 }} />
                      )}
                      <Stack direction="row" spacing={1}>
                        <Chip size="small" label={`主色 ${normalizeHexColor(primaryColor)}`} sx={{ bgcolor: normalizeHexColor(primaryColor), color: '#fff' }} />
                        <Chip size="small" label={`强调色 ${normalizeHexColor(accentColor)}`} sx={{ bgcolor: normalizeHexColor(accentColor), color: '#fff' }} />
                        {faviconUrl && <Chip size="small" variant="outlined" label="已配置 Favicon" />}
                      </Stack>
                      <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 2 }}>
                        {footerCopyright}
                      </Typography>
                    </Box>
                  </Box>
                </Stack>
              </CardContent>
            </Card>
          </Box>
        </Stack>
      </Container>
    </AdminLayout>
  );
}
