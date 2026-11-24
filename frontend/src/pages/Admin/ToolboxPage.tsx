import React, { useCallback, useEffect, useState } from 'react';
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
  Grid,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Switch,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Extension as McpIcon,
  NetworkCheck as ProbeIcon,
  Public as WebSearchIcon,
  Sync as SyncIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { useI18n } from '../../i18n';
import { mcpService } from '../../services/mcpService';
import {
  ALLOWED_MCP_PERMISSION_MODES,
  ALLOWED_MCP_TRANSPORTS,
  buildMCPAuthHeadersUpdatePayload,
  getMCPPermissionBadge,
  validateMCPEndpointUrl,
  type MCPPermissionMode,
  type MCPServer,
  type MCPTool,
  type MCPTransport,
} from '../../services/mcpUtils';
import { webSearchService } from '../../services/webSearchService';
import {
  ALLOWED_WEB_SEARCH_PROVIDERS,
  buildWebSearchUpdatePayload,
  validateWebSearchProviderInput,
  type WebSearchProviderItem,
  type WebSearchProviderType,
} from '../../services/webSearchUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const ToolboxPage: React.FC = () => {
  const { t } = useI18n();
  const [activeTab, setActiveTab] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');

  // MCP State
  const [servers, setServers] = useState<MCPServer[]>([]);
  const [selectedServerUid, setSelectedServerUid] = useState<string | null>(null);
  const [toolsByServer, setToolsByServer] = useState<Record<string, MCPTool[]>>({});
  const [discoveringUid, setDiscoveringUid] = useState<string | null>(null);
  const [mcpDialogOpen, setMcpDialogOpen] = useState(false);
  const [mcpEditing, setMcpEditing] = useState<MCPServer | null>(null);
  const [mcpName, setMcpName] = useState('');
  const [mcpUid, setMcpUid] = useState('');
  const [mcpDesc, setMcpDesc] = useState('');
  const [mcpTransport, setMcpTransport] = useState<MCPTransport>('streamable_http');
  const [mcpEndpoint, setMcpEndpoint] = useState('');
  const [mcpHeaderKey, setMcpHeaderKey] = useState('Authorization');
  const [mcpHeaderVal, setMcpHeaderVal] = useState('');
  const [mcpClearHeaders, setMcpClearHeaders] = useState(false);
  const [mcpAllowPrivate, setMcpAllowPrivate] = useState(false);
  const [mcpTimeout, setMcpTimeout] = useState(15);
  const [mcpEnabled, setMcpEnabled] = useState(true);
  const [mcpSaving, setMcpSaving] = useState(false);

  // Web Search State
  const [providers, setProviders] = useState<WebSearchProviderItem[]>([]);
  const [probingUid, setProbingUid] = useState<string | null>(null);
  const [wsDialogOpen, setWsDialogOpen] = useState(false);
  const [wsEditing, setWsEditing] = useState<WebSearchProviderItem | null>(null);
  const [wsName, setWsName] = useState('');
  const [wsUid, setWsUid] = useState('');
  const [wsType, setWsType] = useState<WebSearchProviderType>('searxng');
  const [wsBaseUrl, setWsBaseUrl] = useState('');
  const [wsApiKey, setWsApiKey] = useState('');
  const [wsClearApiKey, setWsClearApiKey] = useState(false);
  const [wsIsDefault, setWsIsDefault] = useState(false);
  const [wsIsEnabled, setWsIsEnabled] = useState(true);
  const [wsSaving, setWsSaving] = useState(false);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [srvList, wsList] = await Promise.all([
        mcpService.listServers(),
        webSearchService.listProviders(),
      ]);
      setServers(srvList);
      setProviders(wsList);
      if (srvList.length > 0) {
        const targetUid =
          (selectedServerUid && srvList.some((s) => s.server_uid === selectedServerUid)
            ? selectedServerUid
            : srvList[0].server_uid) || null;
        setSelectedServerUid(targetUid);
        if (targetUid) {
          const toolList = await mcpService.listServerTools(targetUid).catch(() => []);
          setToolsByServer((prev) => ({ ...prev, [targetUid]: toolList }));
        }
      } else {
        setSelectedServerUid(null);
      }
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.loadFailed')));
    } finally {
      setLoading(false);
    }
  }, [selectedServerUid, t]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const handleSelectServer = async (srv: MCPServer) => {
    setSelectedServerUid(srv.server_uid);
    try {
      const list = await mcpService.listServerTools(srv.server_uid);
      setToolsByServer((prev) => ({ ...prev, [srv.server_uid]: list }));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.loadFailed')));
    }
  };

  const openMcpCreate = () => {
    setMcpEditing(null);
    setMcpUid('');
    setMcpName('');
    setMcpDesc('');
    setMcpTransport('streamable_http');
    setMcpEndpoint('');
    setMcpHeaderKey('Authorization');
    setMcpHeaderVal('');
    setMcpClearHeaders(false);
    setMcpAllowPrivate(false);
    setMcpTimeout(15);
    setMcpEnabled(true);
    setMcpDialogOpen(true);
  };

  const openMcpEdit = (srv: MCPServer) => {
    const firstHeaderKey = Object.keys(srv.auth_headers_masked || {})[0] || 'Authorization';
    setMcpEditing(srv);
    setMcpUid(srv.server_uid);
    setMcpName(srv.name);
    setMcpDesc(srv.description || '');
    setMcpTransport(srv.transport);
    setMcpEndpoint(srv.endpoint_url || '');
    setMcpHeaderKey(firstHeaderKey);
    setMcpHeaderVal('');
    setMcpClearHeaders(false);
    setMcpAllowPrivate(srv.allow_private_hosts);
    setMcpTimeout(srv.timeout_seconds || 15);
    setMcpEnabled(srv.is_enabled);
    setMcpDialogOpen(true);
  };

  const handleSaveMcp = async () => {
    setError('');
    setMessage('');
    const urlCheck = validateMCPEndpointUrl(mcpEndpoint, mcpTransport, mcpAllowPrivate);
    if (!urlCheck.ok) {
      setError(urlCheck.error || t('toolbox.invalidConfig'));
      return;
    }
    if (!mcpName.trim()) {
      setError(t('toolbox.invalidConfig'));
      return;
    }
    setMcpSaving(true);
    try {
      const draftHeaders: Record<string, string> = {};
      if (mcpHeaderKey.trim() && mcpHeaderVal.trim()) {
        draftHeaders[mcpHeaderKey.trim()] = mcpHeaderVal.trim();
      }
      if (mcpEditing) {
        const hdrUpdate = buildMCPAuthHeadersUpdatePayload(
          draftHeaders,
          mcpEditing.auth_headers_masked || {},
          mcpClearHeaders
        );
        const updated = await mcpService.updateServer(mcpEditing.server_uid, {
          name: mcpName.trim(),
          description: mcpDesc.trim(),
          transport: mcpTransport,
          endpoint_url: mcpEndpoint.trim(),
          allow_private_hosts: mcpAllowPrivate,
          timeout_seconds: mcpTimeout,
          is_enabled: mcpEnabled,
          ...hdrUpdate,
        });
        setServers((prev) =>
          prev.map((s) => (s.server_uid === updated.server_uid ? updated : s))
        );
        setMessage(t('toolbox.mcpSaved'));
      } else {
        const created = await mcpService.createServer({
          server_uid: mcpUid.trim() || undefined,
          name: mcpName.trim(),
          description: mcpDesc.trim(),
          transport: mcpTransport,
          endpoint_url: mcpEndpoint.trim(),
          allow_private_hosts: mcpAllowPrivate,
          timeout_seconds: mcpTimeout,
          is_enabled: mcpEnabled,
          auth_headers: Object.keys(draftHeaders).length > 0 ? draftHeaders : undefined,
        });
        setServers((prev) => [...prev, created]);
        setSelectedServerUid(created.server_uid);
        setMessage(t('toolbox.mcpSaved'));
      }
      setMcpDialogOpen(false);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.saveFailed')));
    } finally {
      setMcpSaving(false);
    }
  };

  const handleDeleteMcp = async (srv: MCPServer) => {
    setError('');
    setMessage('');
    try {
      await mcpService.deleteServer(srv.server_uid);
      const next = servers.filter((s) => s.server_uid !== srv.server_uid);
      setServers(next);
      if (selectedServerUid === srv.server_uid) {
        setSelectedServerUid(next[0]?.server_uid || null);
      }
      setMessage(t('toolbox.mcpDeleted'));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.deleteFailed')));
    }
  };

  const handleDiscoverTools = async (srv: MCPServer) => {
    setDiscoveringUid(srv.server_uid);
    setError('');
    setMessage('');
    try {
      const res = await mcpService.discoverTools(srv.server_uid);
      setServers((prev) =>
        prev.map((s) => (s.server_uid === res.server.server_uid ? res.server : s))
      );
      setToolsByServer((prev) => ({ ...prev, [srv.server_uid]: res.tools || [] }));
      setSelectedServerUid(srv.server_uid);
      setMessage(`${t('toolbox.discoverSuccess')} (${res.sync_status})`);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.discoverFailed')));
    } finally {
      setDiscoveringUid(null);
    }
  };

  const handleUpdateToolPolicy = async (
    tool: MCPTool,
    updates: { permission_mode?: MCPPermissionMode; is_enabled?: boolean }
  ) => {
    setError('');
    try {
      const updated = await mcpService.updateTool(tool.tool_uid, updates);
      setToolsByServer((prev) => ({
        ...prev,
        [tool.server_uid]: (prev[tool.server_uid] || []).map((item) =>
          item.tool_uid === updated.tool_uid ? updated : item
        ),
      }));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.saveFailed')));
    }
  };

  const openWsCreate = () => {
    setWsEditing(null);
    setWsUid('');
    setWsName('');
    setWsType('searxng');
    setWsBaseUrl('');
    setWsApiKey('');
    setWsClearApiKey(false);
    setWsIsDefault(false);
    setWsIsEnabled(true);
    setWsDialogOpen(true);
  };

  const openWsEdit = (item: WebSearchProviderItem) => {
    setWsEditing(item);
    setWsUid(item.provider_uid);
    setWsName(item.name);
    setWsType(item.provider_type);
    setWsBaseUrl(item.base_url || '');
    setWsApiKey('');
    setWsClearApiKey(false);
    setWsIsDefault(item.is_default);
    setWsIsEnabled(item.is_enabled);
    setWsDialogOpen(true);
  };

  const handleSaveWs = async () => {
    setError('');
    setMessage('');
    const check = validateWebSearchProviderInput({
      name: wsName,
      provider_type: wsType,
      base_url: wsBaseUrl,
    });
    if (!check.ok) {
      setError(check.error || t('toolbox.invalidConfig'));
      return;
    }
    setWsSaving(true);
    try {
      if (wsEditing) {
        const payload = buildWebSearchUpdatePayload(
          {
            name: wsName.trim(),
            provider_type: wsType,
            base_url: wsBaseUrl.trim(),
            api_key: wsApiKey.trim() || undefined,
            clear_api_key: wsClearApiKey,
            is_default: wsIsDefault,
            is_enabled: wsIsEnabled,
          },
          wsEditing.api_key_masked
        );
        const updated = await webSearchService.updateProvider(wsEditing.provider_uid, payload);
        setProviders((prev) =>
          prev.map((p) =>
            p.provider_uid === updated.provider_uid
              ? updated
              : updated.is_default
                ? { ...p, is_default: false }
                : p
          )
        );
        setMessage(t('toolbox.wsSaved'));
      } else {
        const created = await webSearchService.createProvider({
          provider_uid: wsUid.trim() || undefined,
          name: wsName.trim(),
          provider_type: wsType,
          base_url: wsBaseUrl.trim(),
          api_key: wsApiKey.trim() || undefined,
          is_default: wsIsDefault,
          is_enabled: wsIsEnabled,
        });
        setProviders((prev) => [
          ...prev.map((p) => (created.is_default ? { ...p, is_default: false } : p)),
          created,
        ]);
        setMessage(t('toolbox.wsSaved'));
      }
      setWsDialogOpen(false);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.saveFailed')));
    } finally {
      setWsSaving(false);
    }
  };

  const handleDeleteWs = async (item: WebSearchProviderItem) => {
    setError('');
    setMessage('');
    try {
      await webSearchService.deleteProvider(item.provider_uid);
      setProviders((prev) => prev.filter((p) => p.provider_uid !== item.provider_uid));
      setMessage(t('toolbox.wsDeleted'));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.deleteFailed')));
    }
  };

  const handleProbeWs = async (item: WebSearchProviderItem) => {
    setProbingUid(item.provider_uid);
    setError('');
    setMessage('');
    try {
      const res = await webSearchService.testProvider(item.provider_uid);
      setProviders((prev) =>
        prev.map((p) => (p.provider_uid === res.provider.provider_uid ? res.provider : p))
      );
      setMessage(`${item.name}: ${res.test_status} (${res.latency_ms} ms) — ${res.message}`);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('toolbox.probeFailed')));
    } finally {
      setProbingUid(null);
    }
  };

  const activeTools = selectedServerUid ? toolsByServer[selectedServerUid] || [] : [];

  return (
    <AdminLayout
      title={t('toolbox.pageTitle')}
      subtitle={t('toolbox.pageSubtitle')}
      actions={<AdminRefreshButton onClick={() => void loadAll()} loading={loading} />}
    >
      <Container maxWidth="xl" sx={{ py: 1 }}>
        {error && (
          <Alert severity="error" onClose={() => setError('')} sx={{ mb: 2 }}>
            {error}
          </Alert>
        )}
        {message && (
          <Alert severity="success" onClose={() => setMessage('')} sx={{ mb: 2 }}>
            {message}
          </Alert>
        )}

        <Tabs value={activeTab} onChange={(_e, v) => setActiveTab(v)} sx={{ mb: 2.5 }}>
          <Tab icon={<McpIcon />} iconPosition="start" label={t('toolbox.tab.mcp')} />
          <Tab icon={<WebSearchIcon />} iconPosition="start" label={t('toolbox.tab.webSearch')} />
        </Tabs>

        {loading && servers.length === 0 && providers.length === 0 ? (
          <LoadingState label={t('toolbox.loading')} minHeight={320} />
        ) : activeTab === 0 ? (
          <Stack spacing={2.5}>
            <Stack direction="row" justifyContent="space-between" alignItems="center">
              <Typography variant="h6" fontWeight={700}>
                {t('toolbox.mcp.serversTitle')}
              </Typography>
              <Button variant="contained" startIcon={<AddIcon />} onClick={openMcpCreate}>
                {t('toolbox.mcp.addServer')}
              </Button>
            </Stack>

            <Grid container spacing={2}>
              {servers.map((srv) => {
                const isSelected = selectedServerUid === srv.server_uid;
                const maskedCount = Object.keys(srv.auth_headers_masked || {}).length;
                return (
                  <Grid size={{ xs: 12, md: 6, lg: 4 }} key={srv.server_uid}>
                    <Card
                      variant="outlined"
                      onClick={() => void handleSelectServer(srv)}
                      sx={{
                        cursor: 'pointer',
                        borderColor: isSelected ? 'primary.main' : 'divider',
                        borderWidth: isSelected ? 2 : 1,
                      }}
                    >
                      <CardContent>
                        <Stack direction="row" justifyContent="space-between" alignItems="flex-start">
                          <Box minWidth={0}>
                            <Typography variant="subtitle1" fontWeight={700} noWrap>
                              {srv.name}
                            </Typography>
                            <Typography variant="caption" color="text.secondary" display="block" noWrap>
                              {srv.server_uid} · {srv.endpoint_url || 'stdio'}
                            </Typography>
                          </Box>
                          <Stack direction="row" spacing={0.5} onClick={(e) => e.stopPropagation()}>
                            <IconButton size="small" onClick={() => openMcpEdit(srv)}>
                              <EditIcon fontSize="small" />
                            </IconButton>
                            <IconButton size="small" color="error" onClick={() => void handleDeleteMcp(srv)}>
                              <DeleteIcon fontSize="small" />
                            </IconButton>
                          </Stack>
                        </Stack>

                        <Stack direction="row" spacing={0.75} sx={{ mt: 1.25 }} flexWrap="wrap" useFlexGap>
                          <Chip size="small" label={srv.transport} color="primary" variant="outlined" />
                          <Chip
                            size="small"
                            label={srv.is_enabled ? t('toolbox.enabled') : t('toolbox.disabled')}
                            color={srv.is_enabled ? 'success' : 'default'}
                          />
                          {srv.has_auth_headers && (
                            <Chip size="small" label={`${t('toolbox.maskedHeaders')} (${maskedCount})`} />
                          )}
                          {srv.last_sync_status && (
                            <Chip
                              size="small"
                              label={`Sync: ${srv.last_sync_status}`}
                              color={srv.last_sync_status === 'success' ? 'success' : 'warning'}
                            />
                          )}
                        </Stack>

                        <Box sx={{ mt: 1.5 }} onClick={(e) => e.stopPropagation()}>
                          <AdminLoadingButton
                            size="small"
                            variant="outlined"
                            startIcon={<SyncIcon />}
                            loading={discoveringUid === srv.server_uid}
                            onClick={() => void handleDiscoverTools(srv)}
                            label={t('toolbox.mcp.discoverTools')}
                            loadingLabel={t('toolbox.mcp.discovering')}
                          />
                        </Box>
                      </CardContent>
                    </Card>
                  </Grid>
                );
              })}
            </Grid>

            {selectedServerUid && (
              <Card>
                <CardContent>
                  <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                    {t('toolbox.mcp.toolsTitle')} ({selectedServerUid})
                  </Typography>
                  <Divider sx={{ mb: 1.5 }} />
                  {activeTools.length === 0 ? (
                    <Typography variant="body2" color="text.secondary">
                      {t('toolbox.mcp.noTools')}
                    </Typography>
                  ) : (
                    <Table size="small">
                      <TableHead>
                        <TableRow>
                          <TableCell>{t('toolbox.mcp.colTool')}</TableCell>
                          <TableCell>{t('toolbox.mcp.colDescription')}</TableCell>
                          <TableCell>{t('toolbox.mcp.colPermission')}</TableCell>
                          <TableCell>{t('toolbox.mcp.colEnabled')}</TableCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {activeTools.map((tool) => {
                          const badge = getMCPPermissionBadge(tool.permission_mode);
                          return (
                            <TableRow key={tool.tool_uid}>
                              <TableCell>
                                <Typography variant="body2" fontWeight={700}>
                                  {tool.tool_name}
                                </Typography>
                                <Typography variant="caption" color="text.secondary">
                                  {tool.tool_uid}
                                </Typography>
                              </TableCell>
                              <TableCell>
                                <Typography variant="body2">{tool.description || '-'}</Typography>
                              </TableCell>
                              <TableCell>
                                <Stack direction="row" spacing={1} alignItems="center">
                                  <FormControl size="small" sx={{ minWidth: 180 }}>
                                    <Select
                                      value={tool.permission_mode}
                                      onChange={(e) =>
                                        void handleUpdateToolPolicy(tool, {
                                          permission_mode: e.target.value as MCPPermissionMode,
                                        })
                                      }
                                    >
                                      {ALLOWED_MCP_PERMISSION_MODES.map((m) => (
                                        <MenuItem key={m} value={m}>
                                          {getMCPPermissionBadge(m).label} ({m})
                                        </MenuItem>
                                      ))}
                                    </Select>
                                  </FormControl>
                                  <Chip size="small" label={badge.label} color={badge.color} />
                                </Stack>
                              </TableCell>
                              <TableCell>
                                <Switch
                                  checked={tool.is_enabled}
                                  onChange={(e) =>
                                    void handleUpdateToolPolicy(tool, { is_enabled: e.target.checked })
                                  }
                                />
                              </TableCell>
                            </TableRow>
                          );
                        })}
                      </TableBody>
                    </Table>
                  )}
                </CardContent>
              </Card>
            )}
          </Stack>
        ) : (
          <Stack spacing={2.5}>
            <Stack direction="row" justifyContent="space-between" alignItems="center">
              <Typography variant="h6" fontWeight={700}>
                {t('toolbox.ws.title')}
              </Typography>
              <Button variant="contained" startIcon={<AddIcon />} onClick={openWsCreate}>
                {t('toolbox.ws.addProvider')}
              </Button>
            </Stack>

            <Card>
              <CardContent>
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>{t('toolbox.ws.colName')}</TableCell>
                      <TableCell>{t('toolbox.ws.colType')}</TableCell>
                      <TableCell>{t('toolbox.ws.colEndpoint')}</TableCell>
                      <TableCell>{t('toolbox.ws.colKey')}</TableCell>
                      <TableCell>{t('toolbox.ws.colStatus')}</TableCell>
                      <TableCell align="right">{t('toolbox.ws.colActions')}</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {providers.map((item) => (
                      <TableRow key={item.provider_uid}>
                        <TableCell>
                          <Stack direction="row" spacing={0.75} alignItems="center">
                            <Typography variant="body2" fontWeight={700}>
                              {item.name}
                            </Typography>
                            {item.is_default && (
                              <Chip size="small" label={t('toolbox.ws.defaultBadge')} color="primary" />
                            )}
                          </Stack>
                          <Typography variant="caption" color="text.secondary">
                            {item.provider_uid}
                          </Typography>
                        </TableCell>
                        <TableCell>{item.provider_type}</TableCell>
                        <TableCell>{item.base_url || '-'}</TableCell>
                        <TableCell>
                          {item.has_api_key ? (
                            <Chip size="small" label={item.api_key_masked || '****'} variant="outlined" />
                          ) : (
                            '-'
                          )}
                        </TableCell>
                        <TableCell>
                          <Stack direction="row" spacing={0.75} alignItems="center">
                            <Chip
                              size="small"
                              label={item.is_enabled ? t('toolbox.enabled') : t('toolbox.disabled')}
                              color={item.is_enabled ? 'success' : 'default'}
                            />
                            {item.last_test_status && (
                              <Chip
                                size="small"
                                label={`${item.last_test_status}${item.last_test_latency_ms != null ? ` (${item.last_test_latency_ms}ms)` : ''}`}
                                color={item.last_test_status === 'success' ? 'success' : 'warning'}
                              />
                            )}
                          </Stack>
                        </TableCell>
                        <TableCell align="right">
                          <Stack direction="row" spacing={0.75} justifyContent="flex-end">
                            <AdminLoadingButton
                              size="small"
                              variant="outlined"
                              startIcon={<ProbeIcon />}
                              loading={probingUid === item.provider_uid}
                              onClick={() => void handleProbeWs(item)}
                              label={t('toolbox.ws.testBtn')}
                              loadingLabel={t('toolbox.ws.testingBtn')}
                            />
                            <Tooltip title={t('toolbox.edit')}>
                              <IconButton size="small" onClick={() => openWsEdit(item)}>
                                <EditIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                            <Tooltip title={t('toolbox.delete')}>
                              <IconButton size="small" color="error" onClick={() => void handleDeleteWs(item)}>
                                <DeleteIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </Stack>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>
          </Stack>
        )}

        {/* MCP Server Create/Edit Dialog */}
        <Dialog open={mcpDialogOpen} onClose={() => setMcpDialogOpen(false)} maxWidth="sm" fullWidth>
          <DialogTitle>{mcpEditing ? t('toolbox.mcp.editServer') : t('toolbox.mcp.addServer')}</DialogTitle>
          <DialogContent>
            <Stack spacing={2} sx={{ mt: 1 }}>
              {!mcpEditing && (
                <TextField
                  size="small"
                  label="Server UID (可选)"
                  value={mcpUid}
                  onChange={(e) => setMcpUid(e.target.value)}
                />
              )}
              <TextField
                size="small"
                required
                label={t('toolbox.field.name')}
                value={mcpName}
                onChange={(e) => setMcpName(e.target.value)}
              />
              <TextField
                size="small"
                label={t('toolbox.field.description')}
                value={mcpDesc}
                onChange={(e) => setMcpDesc(e.target.value)}
              />
              <FormControl size="small" fullWidth>
                <InputLabel>Transport</InputLabel>
                <Select
                  label="Transport"
                  value={mcpTransport}
                  onChange={(e) => setMcpTransport(e.target.value as MCPTransport)}
                >
                  {ALLOWED_MCP_TRANSPORTS.map((tr) => (
                    <MenuItem key={tr} value={tr}>
                      {tr}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              <TextField
                size="small"
                label="Endpoint URL"
                placeholder="https://mcp.example.com/sse"
                value={mcpEndpoint}
                onChange={(e) => setMcpEndpoint(e.target.value)}
              />
              <TextField
                size="small"
                type="number"
                label="Timeout (1-60s)"
                value={mcpTimeout}
                onChange={(e) => setMcpTimeout(Number(e.target.value) || 15)}
              />
              <Stack direction="row" spacing={1.5}>
                <TextField
                  size="small"
                  label="Auth Header Key"
                  value={mcpHeaderKey}
                  onChange={(e) => setMcpHeaderKey(e.target.value)}
                  sx={{ width: '40%' }}
                />
                <TextField
                  size="small"
                  type="password"
                  fullWidth
                  label={t('toolbox.field.secretValue')}
                  placeholder={
                    mcpEditing?.has_auth_headers
                      ? mcpEditing.auth_headers_masked[mcpHeaderKey] || '**** (留空保持不变)'
                      : 'Bearer ...'
                  }
                  value={mcpHeaderVal}
                  onChange={(e) => setMcpHeaderVal(e.target.value)}
                />
              </Stack>
              {mcpEditing?.has_auth_headers && (
                <FormControlLabel
                  control={
                    <Switch
                      checked={mcpClearHeaders}
                      onChange={(e) => setMcpClearHeaders(e.target.checked)}
                    />
                  }
                  label={t('toolbox.field.clearSecrets')}
                />
              )}
              <FormControlLabel
                control={
                  <Switch
                    checked={mcpAllowPrivate}
                    onChange={(e) => setMcpAllowPrivate(e.target.checked)}
                  />
                }
                label={t('toolbox.field.allowPrivateHosts')}
              />
              <FormControlLabel
                control={
                  <Switch checked={mcpEnabled} onChange={(e) => setMcpEnabled(e.target.checked)} />
                }
                label={t('toolbox.enabled')}
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setMcpDialogOpen(false)}>{t('toolbox.cancel')}</Button>
            <AdminLoadingButton
              variant="contained"
              loading={mcpSaving}
              onClick={() => void handleSaveMcp()}
              label={t('toolbox.save')}
              loadingLabel={t('toolbox.saving')}
            />
          </DialogActions>
        </Dialog>

        {/* Web Search Provider Create/Edit Dialog */}
        <Dialog open={wsDialogOpen} onClose={() => setWsDialogOpen(false)} maxWidth="sm" fullWidth>
          <DialogTitle>{wsEditing ? t('toolbox.ws.editProvider') : t('toolbox.ws.addProvider')}</DialogTitle>
          <DialogContent>
            <Stack spacing={2} sx={{ mt: 1 }}>
              {!wsEditing && (
                <TextField
                  size="small"
                  label="Provider UID (可选)"
                  value={wsUid}
                  onChange={(e) => setWsUid(e.target.value)}
                />
              )}
              <TextField
                size="small"
                required
                label={t('toolbox.field.name')}
                value={wsName}
                onChange={(e) => setWsName(e.target.value)}
              />
              <FormControl size="small" fullWidth>
                <InputLabel>Provider Type</InputLabel>
                <Select
                  label="Provider Type"
                  value={wsType}
                  onChange={(e) => setWsType(e.target.value as WebSearchProviderType)}
                >
                  {ALLOWED_WEB_SEARCH_PROVIDERS.map((pt) => (
                    <MenuItem key={pt} value={pt}>
                      {pt}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
              <TextField
                size="small"
                label="Base URL"
                placeholder="https://searx.example.org/search"
                value={wsBaseUrl}
                onChange={(e) => setWsBaseUrl(e.target.value)}
              />
              <TextField
                size="small"
                type="password"
                label={t('toolbox.field.apiKey')}
                placeholder={
                  wsEditing?.has_api_key
                    ? `${wsEditing.api_key_masked} (留空保持不变)`
                    : '输入新 API Key'
                }
                value={wsApiKey}
                onChange={(e) => setWsApiKey(e.target.value)}
              />
              {wsEditing?.has_api_key && (
                <FormControlLabel
                  control={
                    <Switch
                      checked={wsClearApiKey}
                      onChange={(e) => setWsClearApiKey(e.target.checked)}
                    />
                  }
                  label={t('toolbox.field.clearSecrets')}
                />
              )}
              <FormControlLabel
                control={
                  <Switch checked={wsIsDefault} onChange={(e) => setWsIsDefault(e.target.checked)} />
                }
                label={t('toolbox.ws.setDefault')}
              />
              <FormControlLabel
                control={
                  <Switch checked={wsIsEnabled} onChange={(e) => setWsIsEnabled(e.target.checked)} />
                }
                label={t('toolbox.enabled')}
              />
            </Stack>
          </DialogContent>
          <DialogActions>
            <Button onClick={() => setWsDialogOpen(false)}>{t('toolbox.cancel')}</Button>
            <AdminLoadingButton
              variant="contained"
              loading={wsSaving}
              onClick={() => void handleSaveWs()}
              label={t('toolbox.save')}
              loadingLabel={t('toolbox.saving')}
            />
          </DialogActions>
        </Dialog>
      </Container>
    </AdminLayout>
  );
};

export default ToolboxPage;
