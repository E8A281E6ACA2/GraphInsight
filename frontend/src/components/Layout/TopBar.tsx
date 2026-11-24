import { AppBar, Box, Button, Chip, IconButton, Toolbar, Tooltip, Typography } from '@mui/material';
import {
  Brightness4 as DarkModeIcon,
  Brightness7 as LightModeIcon,
  Dashboard as DashboardIcon,
  FileDownload as ExportIcon,
  Help as HelpIcon,
  Language as LanguageIcon,
  Chat as ChatIcon,
  Memory as MemoryIcon,
  Search as SearchIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import logoSvg from '../../assets/images/logo.svg';
import { useI18n } from '../../i18n';
import { useBranding } from '../../contexts/BrandingContext';
import { resolveBrandAssetUrl } from '../../services/brandingUtils';
import { useGraphStore } from '../../store/graphStore';
import { KnowledgeBaseSelector } from '../Workspace/KnowledgeBaseSelector';
import { dispatchOpenCommandPalette } from './CommandPalette';

interface TopBarProps {
  onExportClick?: () => void;
}

export function TopBar({ onExportClick }: TopBarProps) {
  const navigate = useNavigate();
  const { locale, toggleLocale, t } = useI18n();
  const { branding } = useBranding();
  const isDarkMode = useGraphStore((state) => state.isDarkMode);
  const toggleTheme = useGraphStore((state) => state.toggleTheme);

  return (
    <AppBar position="static" elevation={1}>
      <Toolbar>
        <Box sx={{ display: 'flex', alignItems: 'center', flexGrow: 1, minWidth: 0 }}>
          <img
            src={resolveBrandAssetUrl(branding.logo_url, logoSvg)}
            alt={branding.brand_name || 'GraphInsight Logo'}
            style={{ height: 32, marginRight: 8, objectFit: 'contain' }}
          />
          <Typography variant="h6" component="div" sx={{ fontWeight: 600, flexShrink: 0 }}>
            {branding.brand_name || t('brand.name')}
          </Typography>
          <Typography
            variant="body2"
            sx={{
              ml: 1.5,
              opacity: 0.8,
              display: { xs: 'none', lg: 'block' },
              fontSize: '0.875rem',
              fontWeight: 400,
              minWidth: 0,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
            }}
          >
            {branding.brand_subtitle || t('nav.workspaceSubtitle')}
          </Typography>
        </Box>

        <Box sx={{ display: 'flex', alignItems: 'center', gap: 1, flexShrink: 0, minWidth: 0 }}>
          <KnowledgeBaseSelector />

          <Button
            variant="outlined"
            size="small"
            startIcon={<SearchIcon />}
            endIcon={<Chip label="Ctrl+K" size="small" sx={{ height: 20, fontSize: '0.68rem' }} />}
            onClick={dispatchOpenCommandPalette}
            sx={{
              display: { xs: 'none', md: 'inline-flex' },
              borderColor: 'rgba(15, 31, 45, 0.24)',
              color: 'text.primary',
              bgcolor: 'background.paper',
            }}
          >
            {t('nav.quickSearch')}
          </Button>
          <Tooltip title={`${t('nav.quickSearch')} (Ctrl+K)`}>
            <IconButton
              color="inherit"
              size="large"
              onClick={dispatchOpenCommandPalette}
              sx={{ display: { xs: 'inline-flex', md: 'none' } }}
            >
              <SearchIcon />
            </IconButton>
          </Tooltip>

          <Button
            variant="outlined"
            size="small"
            startIcon={<ChatIcon />}
            onClick={() => navigate('/chat')}
            sx={{
              display: { xs: 'none', md: 'inline-flex' },
              borderColor: 'rgba(27, 127, 121, 0.35)',
              color: 'text.primary',
              bgcolor: 'background.paper',
            }}
          >
            {t('nav.item.chat')}
          </Button>

          <Button
            variant="outlined"
            size="small"
            startIcon={<MemoryIcon />}
            onClick={() => navigate('/admin/models')}
            sx={{
              display: { xs: 'none', md: 'inline-flex' },
              borderColor: 'rgba(27, 127, 121, 0.35)',
              color: 'text.primary',
              bgcolor: 'background.paper',
            }}
          >
            {t('nav.item.models')}
          </Button>

          <Button
            variant="outlined"
            color="inherit"
            startIcon={<DashboardIcon />}
            onClick={() => navigate('/admin/dashboard')}
            sx={{
              display: { xs: 'none', sm: 'inline-flex' },
              borderColor: 'rgba(15, 31, 45, 0.24)',
              color: 'text.primary',
              bgcolor: 'background.paper',
              '&:hover': {
                borderColor: 'primary.main',
                bgcolor: 'rgba(27, 127, 121, 0.08)',
              },
            }}
          >
            {t('nav.adminConsole')}
          </Button>
          <Tooltip title={t('nav.adminConsole')}>
            <IconButton
              color="inherit"
              size="large"
              onClick={() => navigate('/admin/dashboard')}
              sx={{ display: { xs: 'inline-flex', sm: 'none' } }}
            >
              <DashboardIcon />
            </IconButton>
          </Tooltip>

          <Tooltip title={`Switch Language (${locale})`}>
            <IconButton color="inherit" size="large" onClick={toggleLocale} aria-label={`topbar-locale-${locale}`}>
              <LanguageIcon />
            </IconButton>
          </Tooltip>

          <Tooltip title={t('nav.export')}>
            <IconButton color="inherit" size="large" onClick={onExportClick}>
              <ExportIcon />
            </IconButton>
          </Tooltip>

          <Tooltip title={isDarkMode ? t('nav.themeToLight') : t('nav.themeToDark')}>
            <IconButton color="inherit" onClick={toggleTheme} size="large">
              {isDarkMode ? <LightModeIcon /> : <DarkModeIcon />}
            </IconButton>
          </Tooltip>

          <Tooltip title={t('nav.help')}>
            <IconButton color="inherit" size="large">
              <HelpIcon />
            </IconButton>
          </Tooltip>
        </Box>
      </Toolbar>
    </AppBar>
  );
}
