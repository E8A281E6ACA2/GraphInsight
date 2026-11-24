import React from 'react';
import type { ReactNode } from 'react';
import {
  Box,
  Button,
  Chip,
  CssBaseline,
  Grid,
  Paper,
  Stack,
  ThemeProvider,
  Typography,
} from '@mui/material';
import {
  Hub,
  Language,
  Layers,
  Security,
  Stream,
} from '@mui/icons-material';
import { useI18n } from '../../i18n';
import { useBranding } from '../../contexts/BrandingContext';
import { resolveBrandAssetUrl } from '../../services/brandingUtils';
import { adminTheme } from '../../theme/adminTheme';
import '../../styles/adminTheme.css';

type AdminAuthLayoutProps = {
  title: string;
  subtitle?: string;
  children: ReactNode;
};

const AdminAuthLayout: React.FC<AdminAuthLayoutProps> = ({ title, subtitle, children }) => {
  const { locale, toggleLocale, t } = useI18n();
  const { branding } = useBranding();

  const capabilities = [
    {
      icon: <Hub fontSize="small" color="primary" />,
      title: t('auth.cap1.title'),
      desc: t('auth.cap1.desc'),
    },
    {
      icon: <Layers fontSize="small" color="primary" />,
      title: t('auth.cap2.title'),
      desc: t('auth.cap2.desc'),
    },
    {
      icon: <Stream fontSize="small" color="primary" />,
      title: t('auth.cap3.title'),
      desc: t('auth.cap3.desc'),
    },
    {
      icon: <Security fontSize="small" color="primary" />,
      title: t('auth.cap4.title'),
      desc: t('auth.cap4.desc'),
    },
  ];

  return (
    <ThemeProvider theme={adminTheme}>
      <CssBaseline />
      <Box className="admin-root" sx={{ minHeight: '100vh', position: 'relative' }}>
        <Box className="admin-orb" sx={{ top: 60, left: 120 }} />
        <Box className="admin-orb secondary" sx={{ bottom: 80, right: 80 }} />
        <Box
          sx={{
            minHeight: '100vh',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
            px: { xs: 2, md: 4 },
            py: { xs: 3, md: 5 },
            position: 'relative',
            zIndex: 1,
          }}
        >
          <Box sx={{ width: '100%', maxWidth: 1120 }}>
            <Stack
              direction="row"
              alignItems="center"
              justifyContent="space-between"
              sx={{ mb: 3 }}
            >
              <Stack direction="row" alignItems="center" spacing={1.5}>
                <Box
                  component="img"
                  src={resolveBrandAssetUrl(branding.logo_url, '/icon.png')}
                  alt={branding.brand_name || 'GraphInsight'}
                  sx={{ width: 38, height: 38, borderRadius: 2, objectFit: 'contain' }}
                />
                <Box>
                  <Typography variant="subtitle1" fontWeight={700} lineHeight={1.2}>
                    {branding.brand_name || t('brand.name')}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {branding.brand_subtitle || t('brand.tagline')}
                  </Typography>
                </Box>
              </Stack>

              <Button
                variant="outlined"
                size="small"
                startIcon={<Language />}
                onClick={toggleLocale}
                aria-label={`switch-locale-${locale}`}
                sx={{
                  bgcolor: 'rgba(255, 255, 255, 0.85)',
                  borderColor: 'rgba(15, 31, 45, 0.16)',
                  color: 'text.primary',
                }}
              >
                {t('locale.switchLabel')}
              </Button>
            </Stack>

            <Grid container spacing={4} alignItems="stretch">
              <Grid size={{ xs: 12, md: 6 }} sx={{ display: 'flex' }}>
                <Paper
                  elevation={0}
                  sx={{
                    width: '100%',
                    p: { xs: 3, md: 4 },
                    display: 'flex',
                    flexDirection: 'column',
                    justifyContent: 'space-between',
                    background:
                      'linear-gradient(155deg, rgba(15, 31, 45, 0.96) 0%, rgba(20, 92, 88, 0.94) 68%, rgba(27, 127, 121, 0.92) 100%)',
                    color: '#ffffff',
                    border: '1px solid rgba(255, 255, 255, 0.14)',
                  }}
                >
                  <Stack spacing={2.5}>
                    <Stack direction="row" spacing={1} alignItems="center">
                      <Chip
                        label={t('brand.controlPlane')}
                        size="small"
                        sx={{
                          bgcolor: 'rgba(242, 183, 5, 0.2)',
                          color: '#ffd35a',
                          fontWeight: 600,
                          borderRadius: 2,
                        }}
                      />
                    </Stack>
                    <Typography variant="h4" sx={{ color: '#ffffff', fontWeight: 700, lineHeight: 1.25 }}>
                      {branding.login_heading || t('auth.showcase.heading')}
                    </Typography>
                    <Typography variant="body2" sx={{ color: 'rgba(255, 255, 255, 0.82)', lineHeight: 1.6 }}>
                      {branding.login_subheading || t('auth.showcase.subheading')}
                    </Typography>
                    {branding.login_hero_url && (
                      <Box
                        component="img"
                        src={branding.login_hero_url}
                        alt={branding.brand_name || 'GraphInsight'}
                        sx={{ maxHeight: 160, width: '100%', objectFit: 'contain', borderRadius: 2, bgcolor: 'rgba(255, 255, 255, 0.08)', p: 1 }}
                      />
                    )}
                  </Stack>

                  <Grid container spacing={1.75} sx={{ mt: 3 }}>
                    {capabilities.map((cap) => (
                      <Grid key={cap.title} size={{ xs: 12, sm: 6 }}>
                        <Box
                          sx={{
                            p: 1.75,
                            height: '100%',
                            borderRadius: 2.5,
                            bgcolor: 'rgba(255, 255, 255, 0.08)',
                            border: '1px solid rgba(255, 255, 255, 0.14)',
                          }}
                        >
                          <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 0.75 }}>
                            <Box
                              sx={{
                                width: 28,
                                height: 28,
                                borderRadius: 1.5,
                                bgcolor: 'rgba(255, 255, 255, 0.92)',
                                display: 'grid',
                                placeItems: 'center',
                              }}
                            >
                              {cap.icon}
                            </Box>
                            <Typography variant="subtitle2" sx={{ color: '#ffffff', fontWeight: 600 }}>
                              {cap.title}
                            </Typography>
                          </Stack>
                          <Typography variant="caption" sx={{ color: 'rgba(255, 255, 255, 0.78)', display: 'block', lineHeight: 1.45 }}>
                            {cap.desc}
                          </Typography>
                        </Box>
                      </Grid>
                    ))}
                  </Grid>

                  <Typography
                    variant="caption"
                    sx={{ mt: 3, pt: 2, borderTop: '1px solid rgba(255, 255, 255, 0.14)', color: 'rgba(255, 255, 255, 0.72)' }}
                  >
                    {branding.footer_copyright || t('brand.portalNotice')}
                  </Typography>
                </Paper>
              </Grid>

              <Grid size={{ xs: 12, md: 6 }} sx={{ display: 'flex', flexDirection: 'column', justifyContent: 'center' }}>
                <Box sx={{ mb: 2.5 }}>
                  <Typography
                    variant="h4"
                    sx={{
                      mb: 0.75,
                      fontWeight: 700,
                      lineHeight: 1.15,
                    }}
                  >
                    {title}
                  </Typography>
                  {subtitle && (
                    <Typography variant="body2" color="text.secondary">
                      {subtitle}
                    </Typography>
                  )}
                </Box>
                {children}
              </Grid>
            </Grid>
          </Box>
        </Box>
      </Box>
    </ThemeProvider>
  );
};

export default AdminAuthLayout;
