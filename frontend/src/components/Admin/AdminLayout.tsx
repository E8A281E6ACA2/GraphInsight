import React, { useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import {
  Box,
  Button,
  Chip,
  Collapse,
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
  ChevronRight,
  Code,
  Dashboard,
  Description,
  DocumentScanner,
  ElectricalServices,
  ExpandMore,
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
  Storage,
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
  id: string;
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
          <Box sx={{ flex: '1 1 200px', minWidth: 160 }}>
            <Typography variant="h4" sx={{ whiteSpace: 'nowrap' }}>{title}</Typography>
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

  const workspaceNavGroups = useMemo<AdminNavGroup[]>(
    () => [
      {
        id: 'ws-overview',
        label: t('nav.group.overview'),
        items: [
          { label: t('nav.item.dashboard'), icon: <Dashboard />, path: '/admin/dashboard' },
          { label: t('nav.item.workspace'), icon: <Hub />, path: '/workspace' },
          { label: t('nav.item.chat'), icon: <Chat />, path: '/chat' },
        ],
      },
      {
        id: 'ws-knowledge',
        label: t('nav.group.knowledgeAndModels'),
        items: [
          { label: t('nav.item.knowledgeBase'), icon: <Folder />, path: '/admin/knowledge-base' },
          { label: t('nav.item.wiki'), icon: <AutoStories />, path: '/admin/wiki' },
        ],
      },
      {
        id: 'ws-capabilities',
        label: t('nav.group.opsAndQa'),
        items: [
          { label: t('nav.item.artifacts'), icon: <Widgets />, path: '/admin/artifacts' },
          { label: t('nav.item.automations'), icon: <Schedule />, path: '/admin/automations' },
          { label: t('nav.item.spaces'), icon: <Groups />, path: '/admin/spaces' },
          { label: t('nav.item.memories'), icon: <PsychologyAlt />, path: '/admin/memories' },
        ],
      },
    ],
    [t]
  );

  const adminNavGroups = useMemo<AdminNavGroup[]>(
    () => [
      {
        id: 'admin-engines',
        label: t('nav.group.adminEngines'),
        items: [
          { label: t('nav.item.models'), icon: <Memory />, path: '/admin/models' },
          { label: t('nav.item.agents'), icon: <Psychology />, path: '/admin/agents' },
          { label: t('nav.item.toolbox'), icon: <Extension />, path: '/admin/toolbox' },
          { label: t('nav.item.jobs'), icon: <WorkHistory />, path: '/admin/jobs' },
          { label: t('nav.item.parsers'), icon: <DocumentScanner />, path: '/admin/parsers' },
          { label: t('nav.item.vectorEngine'), icon: <Hub />, path: '/admin/vector-engine' },
          { label: t('nav.item.storageEngine'), icon: <Storage />, path: '/admin/storage-engine' },
        ],
      },
      {
        id: 'admin-integration',
        label: t('nav.group.adminIntegration'),
        items: [
          { label: t('nav.item.config'), icon: <Settings />, path: '/admin/config' },
          { label: t('nav.item.developer'), icon: <Code />, path: '/admin/developer' },
          { label: t('nav.item.integrations'), icon: <ElectricalServices />, path: '/admin/integrations' },
          { label: t('nav.item.license'), icon: <VerifiedUser />, path: '/admin/license' },
          { label: t('nav.item.branding'), icon: <Palette />, path: '/admin/branding' },
        ],
      },
      {
        id: 'admin-obs',
        label: t('nav.group.adminObsOps'),
        items: [
          { label: t('nav.item.qaTraces'), icon: <ManageSearch />, path: '/admin/qa-traces' },
          { label: t('nav.item.monitor'), icon: <MonitorHeart />, path: '/admin/monitor' },
          { label: t('nav.item.logs'), icon: <FactCheck />, path: '/admin/logs' },
          { label: t('nav.item.audit'), icon: <Shield />, path: '/admin/audit' },
          { label: t('nav.item.ops'), icon: <Tune />, path: '/admin/ops' },
          { label: t('nav.item.analytics'), icon: <Analytics />, path: '/admin/analytics' },
        ],
      },
      {
        id: 'admin-security',
        label: t('nav.group.adminSecurity'),
        items: [
          { label: t('nav.item.rbac'), icon: <Shield />, path: '/admin/rbac' },
          { label: t('nav.item.users'), icon: <Person />, path: '/admin/users' },
        ],
      },
    ],
    [t]
  );

  const findActiveAdminGroupId = useCallback(
    (pathname: string): string => {
      const matched = adminNavGroups.find((g) =>
        g.items.some((item) => pathname === item.path || pathname.startsWith(`${item.path}/`))
      );
      return matched ? matched.id : 'admin-engines';
    },
    [adminNavGroups]
  );

  const [expandedAdminGroups, setExpandedAdminGroups] = useState<Record<string, boolean>>(() => {
    const activeId = findActiveAdminGroupId(location.pathname);
    return { [activeId]: true };
  });

  useEffect(() => {
    const activeId = findActiveAdminGroupId(location.pathname);
    setExpandedAdminGroups((prev) => (prev[activeId] ? prev : { ...prev, [activeId]: true }));
  }, [findActiveAdminGroupId, location.pathname]);

  const toggleAdminGroup = useCallback((groupId: string) => {
    setExpandedAdminGroups((prev) => ({ ...prev, [groupId]: !prev[groupId] }));
  }, []);

  const visibleNavGroups = useMemo<AdminNavGroup[]>(() => {
    if (navMode === 'workspace') {
      const workspaceSet = new Set<string>(WORKSPACE_NAV_PATHS);
      return workspaceNavGroups.filter((group) => group.items.some((item) => workspaceSet.has(item.path)));
    }
    return adminNavGroups;
  }, [adminNavGroups, navMode, workspaceNavGroups]);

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
    <Stack sx={{ height: '100%', px: 2, py: 2, overflow: 'hidden' }}>
      <Stack direction="row" spacing={1.25} alignItems="center" sx={{ mb: 1.75 }}>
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

      <List sx={{ flex: 1, py: 0, overflowY: 'auto', minHeight: 0, pr: 0.25 }}>
        {visibleNavGroups.map((group) => {
          const isCollapsible = navMode === 'admin';
          const isExpanded = !isCollapsible || Boolean(expandedAdminGroups[group.id]);
          const hasSelected = group.items.some(
            (item) => location.pathname === item.path || location.pathname.startsWith(`${item.path}/`)
          );
          return (
            <Box key={group.id} sx={{ mb: 1 }}>
              {isCollapsible ? (
                <ListItemButton
                  onClick={() => toggleAdminGroup(group.id)}
                  aria-expanded={isExpanded}
                  sx={{
                    borderRadius: 1.5,
                    px: 1.25,
                    py: 0.5,
                    mb: 0.25,
                    justifyContent: 'space-between',
                    bgcolor: hasSelected ? 'rgba(27, 127, 121, 0.06)' : 'transparent',
                  }}
                >
                  <Typography
                    variant="caption"
                    sx={{
                      fontWeight: 700,
                      color: hasSelected ? 'primary.main' : 'text.secondary',
                    }}
                  >
                    {group.label}
                  </Typography>
                  {isExpanded ? (
                    <ExpandMore fontSize="small" sx={{ color: 'text.secondary', fontSize: 16 }} />
                  ) : (
                    <ChevronRight fontSize="small" sx={{ color: 'text.secondary', fontSize: 16 }} />
                  )}
                </ListItemButton>
              ) : (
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
              )}
              <Collapse in={isExpanded} timeout="auto" unmountOnExit={false}>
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
                        py: 0.5,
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
              </Collapse>
            </Box>
          );
        })}
      </List>

      <Stack spacing={0.75} sx={{ mt: 1, pt: 1.25, borderTop: '1px solid rgba(15, 31, 45, 0.08)' }}>
        <ListItemButton
          onClick={() => handleNavigate('/admin/profile')}
          sx={{ borderRadius: 2, py: 0.5, backgroundColor: 'rgba(15, 31, 45, 0.04)' }}
        >
          <ListItemIcon sx={{ minWidth: 36 }}>
            <Person fontSize="small" />
          </ListItemIcon>
          <ListItemText primary={t('nav.item.profile')} secondary={t('nav.item.profileSub')} />
        </ListItemButton>
        <ListItemButton
          onClick={() => handleNavigate('/workspace')}
          sx={{ borderRadius: 2, py: 0.5, backgroundColor: 'rgba(15, 31, 45, 0.04)' }}
        >
          <ListItemIcon sx={{ minWidth: 36 }}>
            <Description fontSize="small" />
          </ListItemIcon>
          <ListItemText primary={t('nav.item.workspaceOpen')} secondary={t('nav.item.workspaceOpenSub')} />
        </ListItemButton>
        <Button
          variant="outlined"
          color="error"
          size="small"
          startIcon={<Logout />}
          onClick={handleLogout}
          sx={{
            justifyContent: 'flex-start',
            borderRadius: 2,
            mt: 0.5,
            py: 0.85,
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
          <Toolbar sx={{ minHeight: 8 }} />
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
