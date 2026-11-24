import React, { useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import {
  Box,
  Button,
  Chip,
  CssBaseline,
  Drawer,
  IconButton,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Stack,
  Toolbar,
  Typography,
  useMediaQuery,
} from '@mui/material';
import {
  Analytics,
  AutoStories,
  Chat,
  Code,
  Dashboard,
  Description,
  DocumentScanner,
  ElectricalServices,
  Extension,
  FactCheck,
  Groups,
  Folder,
  Hub,
  Language,
  Logout,
  ManageSearch,
  Memory,
  Menu as MenuIcon,
  MonitorHeart,
  Palette,
  Person,
  Psychology,
  PsychologyAlt,
  Search as SearchIcon,
  Settings,
  Tune,
  VerifiedUser,
  Shield,
  Schedule,
  Widgets,
  WorkHistory,
} from '@mui/icons-material';
import { ThemeProvider } from '@mui/material/styles';
import { useLocation, useNavigate } from 'react-router-dom';
import { useI18n } from '../../i18n';
import { useBranding } from '../../contexts/BrandingContext';
import { resolveBrandAssetUrl } from '../../services/brandingUtils';
import { resolveNavModeForPath, WORKSPACE_NAV_PATHS, type NavMode } from '../../services/stage26UxRecallUtils';
import { logoutAdminSession } from '../../services/adminSession';
import { adminTheme } from '../../theme/adminTheme';
import { dispatchOpenCommandPalette } from '../Layout/CommandPalette';
import '../../styles/adminTheme.css';

type AdminLayoutProps = {
  title: string;
  subtitle?: string;
  actions?: ReactNode;
  children: ReactNode;
};

const drawerWidth = 264;

type AdminFrameControls = {
  isMobile: boolean;
  openMobileNav: () => void;
};

type AdminNavItem = {
  label: string;
  icon: ReactNode;
  path: string;
};

type AdminNavGroup = {
  label: string;
  items: AdminNavItem[];
};

const AdminShellControlsContext = React.createContext<AdminFrameControls | null>(null);

const AdminPageChrome: React.FC<AdminLayoutProps & { controls: AdminFrameControls }> = ({
  title,
  subtitle,
  actions,
  children,
  controls,
}) => {
  const { locale, toggleLocale, t } = useI18n();
  const navigate = useNavigate();

  return (
    <Box sx={{ flexGrow: 1, minWidth: 0, px: { xs: 2, md: 5 }, pt: 3.5, pb: { xs: 8, md: 10 } }}>
      <Stack
        direction={{ xs: 'column', sm: 'row' }}
        alignItems={{ xs: 'stretch', sm: 'center' }}
        justifyContent="space-between"
        spacing={2}
        sx={{ mb: 3.5 }}
      >
        <Stack direction="row" alignItems="center" spacing={1.5} sx={{ minWidth: 0, flex: 1 }}>
          {controls.isMobile && (
            <IconButton onClick={controls.openMobileNav} aria-label="open-admin-drawer">
              <MenuIcon />
            </IconButton>
          )}
          <Box sx={{ flex: 1, minWidth: 0 }}>
            <Typography variant="h4">{title}</Typography>
            {subtitle && (
              <Typography variant="body2" color="text.secondary">
                {subtitle}
              </Typography>
            )}
          </Box>
        </Stack>

        <Stack direction="row" alignItems="center" spacing={1} flexWrap="wrap" useFlexGap>
          <Button
            variant="outlined"
            size="small"
            startIcon={<SearchIcon />}
            endIcon={<Chip label="Ctrl+K" size="small" sx={{ height: 20, fontSize: '0.68rem' }} />}
            onClick={dispatchOpenCommandPalette}
            sx={{
              bgcolor: 'rgba(255, 255, 255, 0.86)',
              borderColor: 'rgba(15, 31, 45, 0.16)',
              color: 'text.primary',
            }}
          >
            {t('nav.quickSearch')}
          </Button>
          <Button
            variant="outlined"
            size="small"
            startIcon={<Language />}
            onClick={toggleLocale}
            aria-label={`admin-locale-${locale}`}
            sx={{
              bgcolor: 'rgba(255, 255, 255, 0.86)',
              borderColor: 'rgba(15, 31, 45, 0.16)',
              color: 'text.primary',
            }}
          >
            {t('locale.switchLabel')}
          </Button>
          <Button
            variant="outlined"
            size="small"
            startIcon={<Hub />}
            onClick={() => navigate('/workspace')}
            sx={{
              display: { xs: 'none', lg: 'inline-flex' },
              bgcolor: 'rgba(255, 255, 255, 0.86)',
              borderColor: 'rgba(27, 127, 121, 0.28)',
              color: 'primary.dark',
            }}
          >
            {t('nav.item.workspace')}
          </Button>
          {actions}
        </Stack>
      </Stack>
      {children}
    </Box>
  );
};

const AdminFrame: React.FC<{ children: (controls: AdminFrameControls) => ReactNode }> = ({ children }) => {
  const navigate = useNavigate();
  const location = useLocation();
  const { t } = useI18n();
  const { branding } = useBranding();
  const isMobile = useMediaQuery(adminTheme.breakpoints.down('md'));
  const [navMode, setNavMode] = useState<NavMode>(() => resolveNavModeForPath(location.pathname));

  useEffect(() => {
    setNavMode(resolveNavModeForPath(location.pathname));
  }, [location.pathname]);
  const [mobileOpen, setMobileOpen] = useState(false);
  const openMobileNav = useCallback(() => setMobileOpen(true), []);
  const controls = useMemo(() => ({ isMobile, openMobileNav }), [isMobile, openMobileNav]);

  const navGroups = useMemo<AdminNavGroup[]>(
    () => [
      {
        label: t('nav.group.overview'),
        items: [
          { label: t('nav.item.dashboard'), icon: <Dashboard />, path: '/admin/dashboard' },
          { label: t('nav.item.workspace'), icon: <Hub />, path: '/workspace' },
          { label: t('nav.item.chat'), icon: <Chat />, path: '/chat' },
        ],
      },
      {
        label: t('nav.group.knowledgeAndModels'),
        items: [
          { label: t('nav.item.knowledgeBase'), icon: <Folder />, path: '/admin/knowledge-base' },
          { label: t('nav.item.models'), icon: <Memory />, path: '/admin/models' },
          { label: t('nav.item.agents'), icon: <Psychology />, path: '/admin/agents' },
          { label: t('nav.item.toolbox'), icon: <Extension />, path: '/admin/toolbox' },
          { label: t('nav.item.jobs'), icon: <WorkHistory />, path: '/admin/jobs' },
          { label: t('nav.item.parsers'), icon: <DocumentScanner />, path: '/admin/parsers' },
        ],
      },
      {
        label: t('nav.group.opsAndQa'),
        items: [
          { label: t('nav.item.qaTraces'), icon: <ManageSearch />, path: '/admin/qa-traces' },
          { label: t('nav.item.config'), icon: <Settings />, path: '/admin/config' },
          { label: t('nav.item.developer'), icon: <Code />, path: '/admin/developer' },
          { label: t('nav.item.integrations'), icon: <ElectricalServices />, path: '/admin/integrations' },
          { label: t('nav.item.wiki'), icon: <AutoStories />, path: '/admin/wiki' },
          { label: t('nav.item.artifacts'), icon: <Widgets />, path: '/admin/artifacts' },
          { label: t('nav.item.automations'), icon: <Schedule />, path: '/admin/automations' },
          { label: t('nav.item.spaces'), icon: <Groups />, path: '/admin/spaces' },
          { label: t('nav.item.memories'), icon: <PsychologyAlt />, path: '/admin/memories' },
          { label: t('nav.item.license'), icon: <VerifiedUser />, path: '/admin/license' },
          { label: t('nav.item.branding'), icon: <Palette />, path: '/admin/branding' },
        ],
      },
      {
        label: t('nav.group.observability'),
        items: [
          { label: t('nav.item.monitor'), icon: <MonitorHeart />, path: '/admin/monitor' },
          { label: t('nav.item.logs'), icon: <FactCheck />, path: '/admin/logs' },
          { label: t('nav.item.audit'), icon: <Shield />, path: '/admin/audit' },
          { label: t('nav.item.ops'), icon: <Tune />, path: '/admin/ops' },
          { label: t('nav.item.analytics'), icon: <Analytics />, path: '/admin/analytics' },
        ],
      },
      {
        label: t('nav.group.security'),
        items: [
          { label: t('nav.item.rbac'), icon: <Shield />, path: '/admin/rbac' },
          { label: t('nav.item.users'), icon: <Person />, path: '/admin/users' },
        ],
      },
    ],
    [t]
  );

  const visibleNavGroups = useMemo<AdminNavGroup[]>(() => {
    const workspaceSet = new Set<string>(WORKSPACE_NAV_PATHS);
    return navGroups
      .map((group) => ({
        ...group,
        items: group.items.filter((item) =>
          navMode === 'workspace' ? workspaceSet.has(item.path) : !workspaceSet.has(item.path)
        ),
      }))
      .filter((group) => group.items.length > 0);
  }, [navGroups, navMode]);

  const handleNavigate = (path: string) => {
    if (location.pathname !== path) {
      navigate(path);
    }
    if (isMobile) {
      setMobileOpen(false);
    }
  };

  const handleLogout = () => {
    void logoutAdminSession();
    navigate('/admin/login', { replace: true });
    if (isMobile) {
      setMobileOpen(false);
    }
  };

  const drawer = (
    <Stack sx={{ height: '100%', px: 2, py: 3 }}>
      <Stack direction="row" spacing={1.25} alignItems="center" sx={{ mb: 3 }}>
        <Box
          component="img"
          src={resolveBrandAssetUrl(branding.logo_url, '/icon.png')}
          alt={branding.brand_name || 'GraphInsight'}
          sx={{ width: 34, height: 34, borderRadius: 1.75, objectFit: 'contain' }}
        />
        <Box>
          <Typography variant="h6" sx={{ fontWeight: 700, lineHeight: 1.15 }}>
            {branding.brand_name || t('brand.name')}
          </Typography>
          <Typography variant="caption" color="text.secondary">
            {branding.brand_subtitle || t('brand.controlPlane')}
          </Typography>
        </Box>
      </Stack>

      <Stack
        direction="row"
        spacing={0.75}
        sx={{
          mb: 2,
          p: 0.5,
          borderRadius: 2,
          bgcolor: 'rgba(15, 31, 45, 0.05)',
        }}
      >
        <Button
          fullWidth
          size="small"
          variant={navMode === 'workspace' ? 'contained' : 'text'}
          onClick={() => setNavMode('workspace')}
          sx={{ borderRadius: 1.5, py: 0.5, fontWeight: 600 }}
        >
          {t('nav.mode.workspace')}
        </Button>
        <Button
          fullWidth
          size="small"
          variant={navMode === 'admin' ? 'contained' : 'text'}
          onClick={() => setNavMode('admin')}
          sx={{ borderRadius: 1.5, py: 0.5, fontWeight: 600 }}
        >
          {t('nav.mode.admin')}
        </Button>
      </Stack>

      <List sx={{ flex: 1, py: 0 }}>
        {visibleNavGroups.map((group) => (
          <Box key={group.label} sx={{ mb: 1.25 }}>
            <Typography
              variant="caption"
              sx={{
                display: 'block',
                px: 1.5,
                pb: 0.35,
                fontWeight: 700,
                color: 'text.secondary',
              }}
            >
              {group.label}
            </Typography>
            {group.items.map((item) => {
              const selected =
                location.pathname === item.path || location.pathname.startsWith(`${item.path}/`);
              return (
                <ListItemButton
                  key={item.path}
                  selected={selected}
                  onClick={() => handleNavigate(item.path)}
                  sx={{
                    borderRadius: 2,
                    mb: 0.25,
                    py: 0.55,
                    '&.Mui-selected': {
                      backgroundColor: 'rgba(27, 127, 121, 0.12)',
                    },
                    '&.Mui-selected:hover': {
                      backgroundColor: 'rgba(27, 127, 121, 0.18)',
                    },
                  }}
                >
                  <ListItemIcon sx={{ minWidth: 34, color: selected ? 'primary.main' : 'text.secondary' }}>
                    {item.icon}
                  </ListItemIcon>
                  <ListItemText primary={item.label} />
                </ListItemButton>
              );
            })}
          </Box>
        ))}
      </List>

      <Stack spacing={1} sx={{ mt: 2, pt: 2, borderTop: '1px solid rgba(15, 31, 45, 0.08)' }}>
        <ListItemButton
          onClick={() => handleNavigate('/admin/profile')}
          sx={{ borderRadius: 2, backgroundColor: 'rgba(15, 31, 45, 0.04)' }}
        >
          <ListItemIcon sx={{ minWidth: 40 }}>
            <Person />
          </ListItemIcon>
          <ListItemText primary={t('nav.item.profile')} secondary={t('nav.item.profileSub')} />
        </ListItemButton>
        <ListItemButton
          onClick={() => handleNavigate('/workspace')}
          sx={{ borderRadius: 2, backgroundColor: 'rgba(15, 31, 45, 0.04)' }}
        >
          <ListItemIcon sx={{ minWidth: 40 }}>
            <Description />
          </ListItemIcon>
          <ListItemText primary={t('nav.item.workspaceOpen')} secondary={t('nav.item.workspaceOpenSub')} />
        </ListItemButton>
        <Button
          variant="outlined"
          color="error"
          startIcon={<Logout />}
          onClick={handleLogout}
          sx={{
            justifyContent: 'flex-start',
            borderRadius: 2,
            mt: 1,
            py: 1.2,
          }}
        >
          {t('nav.logout')}
        </Button>
      </Stack>
    </Stack>
  );

  return (
    <Box className="admin-root" sx={{ minHeight: '100vh', position: 'relative' }}>
      <Box sx={{ display: 'flex', position: 'relative', zIndex: 1 }}>
        <Drawer
          variant={isMobile ? 'temporary' : 'permanent'}
          open={isMobile ? mobileOpen : true}
          onClose={() => setMobileOpen(false)}
          sx={{
            width: drawerWidth,
            flexShrink: 0,
            '& .MuiDrawer-paper': {
              width: drawerWidth,
              boxSizing: 'border-box',
              backgroundColor: 'rgba(255, 255, 255, 0.92)',
              backdropFilter: 'blur(10px)',
              borderRight: '1px solid rgba(15, 31, 45, 0.08)',
            },
          }}
        >
          <Toolbar sx={{ minHeight: 24 }} />
          {drawer}
        </Drawer>

        {children(controls)}
      </Box>
    </Box>
  );
};

export const AdminShell: React.FC<{ children: ReactNode }> = ({ children }) => (
  <ThemeProvider theme={adminTheme}>
    <CssBaseline />
    <AdminFrame>
      {(controls) => (
        <AdminShellControlsContext.Provider value={controls}>
          {children}
        </AdminShellControlsContext.Provider>
      )}
    </AdminFrame>
  </ThemeProvider>
);

const AdminLayout: React.FC<AdminLayoutProps> = ({ title, subtitle, actions, children }) => {
  const shellControls = useContext(AdminShellControlsContext);

  if (shellControls) {
    return (
      <AdminPageChrome title={title} subtitle={subtitle} actions={actions} controls={shellControls}>
        {children}
      </AdminPageChrome>
    );
  }

  return (
    <AdminShell>
      <AdminShellControlsContext.Consumer>
        {(controls) => (
          <AdminPageChrome
            title={title}
            subtitle={subtitle}
            actions={actions}
            controls={controls || { isMobile: false, openMobileNav: () => {} }}
          >
            {children}
          </AdminPageChrome>
        )}
      </AdminShellControlsContext.Consumer>
    </AdminShell>
  );
};

export default AdminLayout;
