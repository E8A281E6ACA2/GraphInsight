import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Checkbox,
  Chip,
  Container,
  Divider,
  FormControl,
  FormControlLabel,
  Grid,
  IconButton,
  InputAdornment,
  InputLabel,
  List,
  ListItemButton,
  ListItemText,
  MenuItem,
  Paper,
  Select,
  Slider,
  Stack,
  Switch,
  Tab,
  Tabs,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  ContentCopy as CloneIcon,
  DeleteOutline as DeleteIcon,
  Psychology as AgentIcon,
  Save as SaveIcon,
  Search as SearchIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { useI18n } from '../../i18n';
import { agentService } from '../../services/agentService';
import {
  AGENT_TOOL_DESCRIPTORS,
  ALLOWED_AGENT_TOOLS,
  getAgentModeBadge,
  validateAgentProfileInput,
  type AgentMode,
  type AgentProfileItem,
} from '../../services/agentUtils';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import { mcpService } from '../../services/mcpService';
import type { MCPServer } from '../../services/mcpUtils';
import { modelService } from '../../services/modelService';
import type { ModelConfigItem } from '../../services/modelUtils';
import {
  AGENT_PROMPT_TEMPLATE_VARS,
  buildClonedAgentDraft,
  extractAgentExtraSections,
  mergeAgentExtraSections,
  renderAgentPromptPreview,
  type AgentCitationStyle,
  type AgentOutputFormat,
} from '../../services/stage18StudioUtils';
import { webSearchService } from '../../services/webSearchService';
import type { WebSearchProviderItem } from '../../services/webSearchUtils';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { getErrorMessage } from '../../utils/errorMessage';

interface AgentDraftState {
  isNew: boolean;
  isBuiltin: boolean;
  agentUid: string;
  name: string;
  description: string;
  mode: AgentMode;
  isEnabled: boolean;
  modelUid: string;
  systemPrompt: string;
  promptTemplate: string;
  maxIterations: number;
  temperature: number;
  enabledTools: string[];
  kbScopeIds: string[];
  webSearchEnabled: boolean;
  webSearchProviderUid: string;
  mcpServerUids: string[];
  outputFormat: AgentOutputFormat;
  citationStyle: AgentCitationStyle;
  baseExtraConfig: Record<string, unknown>;
}

const AGENT_MODES: readonly AgentMode[] = ['fast_qa', 'react', 'graph_analyst', 'wiki_qa', 'custom'];

function draftFromProfile(item: AgentProfileItem): AgentDraftState {
  const extra = extractAgentExtraSections(item.extra_config);
  return {
    isNew: false,
    isBuiltin: item.is_builtin,
    agentUid: item.agent_uid,
    name: item.name,
    description: item.description || '',
    mode: item.mode,
    isEnabled: item.is_enabled,
    modelUid: item.model_uid || '',
    systemPrompt: item.system_prompt || '',
    promptTemplate: item.prompt_template || '{{question}}',
    maxIterations: item.max_iterations,
    temperature: item.temperature,
    enabledTools: [...(item.enabled_tools || [])],
    kbScopeIds: [...(item.kb_scope_ids || [])],
    webSearchEnabled: extra.web_search_enabled,
    webSearchProviderUid: extra.web_search_provider_uid,
    mcpServerUids: extra.mcp_server_uids,
    outputFormat: extra.output_format,
    citationStyle: extra.citation_style,
    baseExtraConfig:
      item.extra_config && typeof item.extra_config === 'object' ? { ...item.extra_config } : {},
  };
}

function createEmptyDraft(): AgentDraftState {
  return {
    isNew: true,
    isBuiltin: false,
    agentUid: '',
    name: '',
    description: '',
    mode: 'react',
    isEnabled: true,
    modelUid: '',
    systemPrompt: '你是严谨的企业知识助手，请基于已授权资料作答。',
    promptTemplate: '问题: {{question}}\n知识库: {{kb_ids}}\n日期: {{current_date}}',
    maxIterations: 6,
    temperature: 0.2,
    enabledTools: ['search_kb', 'read_doc', 'think'],
    kbScopeIds: [],
    webSearchEnabled: false,
    webSearchProviderUid: '',
    mcpServerUids: [],
    outputFormat: 'markdown',
    citationStyle: 'inline',
    baseExtraConfig: {},
  };
}

const AgentStudioPage: React.FC = () => {
  const { t } = useI18n();
  const [agents, setAgents] = useState<AgentProfileItem[]>([]);
  const [models, setModels] = useState<ModelConfigItem[]>([]);
  const [knowledgeBases, setKnowledgeBases] = useState<WorkspaceKnowledgeBase[]>([]);
  const [wsProviders, setWsProviders] = useState<WebSearchProviderItem[]>([]);
  const [mcpServers, setMcpServers] = useState<MCPServer[]>([]);

  const [selectedUid, setSelectedUid] = useState<string | null>(null);
  const [draft, setDraft] = useState<AgentDraftState>(() => createEmptyDraft());
  const [filterText, setFilterText] = useState('');
  const [previewSampleQuestion, setPreviewSampleQuestion] = useState('请汇总近期的关键实验结果');
  const [editorTab, setEditorTab] = useState<'basic' | 'capabilities' | 'guardrails' | 'preview'>('basic');

  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [agentList, modelList, kbList, wsList, mcpList] = await Promise.all([
        agentService.listAgents(false),
        modelService.listModels('llm').catch(() => []),
        listWorkspaceKnowledgeBases().catch(() => []),
        webSearchService.listProviders().catch(() => []),
        mcpService.listServers().catch(() => []),
      ]);
      setAgents(agentList);
      setModels(modelList.filter((m) => m.is_enabled));
      setKnowledgeBases(kbList);
      setWsProviders(wsList.filter((p) => p.is_enabled));
      setMcpServers(mcpList.filter((s) => s.is_enabled));

      if (agentList.length > 0) {
        const match =
          (selectedUid && agentList.find((a) => a.agent_uid === selectedUid)) || agentList[0];
        setSelectedUid(match.agent_uid);
        setDraft(draftFromProfile(match));
      } else {
        setSelectedUid(null);
        setDraft(createEmptyDraft());
      }
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('agents.loadFailed')));
    } finally {
      setLoading(false);
    }
  }, [selectedUid, t]);

  useEffect(() => {
    void loadAll();
  }, [loadAll]);

  const filteredAgents = useMemo(() => {
    const q = filterText.trim().toLowerCase();
    if (!q) return agents;
    return agents.filter(
      (a) =>
        a.name.toLowerCase().includes(q) ||
        a.agent_uid.toLowerCase().includes(q) ||
        a.mode.toLowerCase().includes(q)
    );
  }, [agents, filterText]);

  const handleSelectAgent = (item: AgentProfileItem) => {
    setSelectedUid(item.agent_uid);
    setDraft(draftFromProfile(item));
    setMessage('');
    setError('');
  };

  const handleNewDraft = () => {
    setSelectedUid(null);
    setDraft(createEmptyDraft());
    setMessage('');
    setError('');
  };

  const handleCloneAgent = (source: AgentProfileItem) => {
    const cloned = buildClonedAgentDraft(source);
    const extra = extractAgentExtraSections(cloned.extra_config);
    setSelectedUid(null);
    setDraft({
      isNew: true,
      isBuiltin: false,
      agentUid: '',
      name: cloned.name,
      description: cloned.description || '',
      mode: cloned.mode,
      isEnabled: true,
      modelUid: cloned.model_uid || '',
      systemPrompt: cloned.system_prompt || '',
      promptTemplate: cloned.prompt_template || '{{question}}',
      maxIterations: cloned.max_iterations,
      temperature: cloned.temperature,
      enabledTools: [...cloned.enabled_tools],
      kbScopeIds: [...(cloned.kb_scope_ids || [])],
      webSearchEnabled: extra.web_search_enabled,
      webSearchProviderUid: extra.web_search_provider_uid,
      mcpServerUids: extra.mcp_server_uids,
      outputFormat: extra.output_format,
      citationStyle: extra.citation_style,
      baseExtraConfig:
        cloned.extra_config && typeof cloned.extra_config === 'object'
          ? { ...cloned.extra_config }
          : {},
    });
    setMessage(t('agents.clonePrepared'));
    setError('');
  };

  const toggleTool = (toolName: string) => {
    setDraft((prev) => {
      const exists = prev.enabledTools.includes(toolName);
      const next = exists
        ? prev.enabledTools.filter((item) => item !== toolName)
        : [...prev.enabledTools, toolName];
      return { ...prev, enabledTools: next };
    });
  };

  const toggleKbScope = (kbId: string) => {
    setDraft((prev) => {
      const exists = prev.kbScopeIds.includes(kbId);
      const next = exists
        ? prev.kbScopeIds.filter((id) => id !== kbId)
        : [...prev.kbScopeIds, kbId];
      return { ...prev, kbScopeIds: next };
    });
  };

  const toggleMcpServer = (serverUid: string) => {
    setDraft((prev) => {
      const exists = prev.mcpServerUids.includes(serverUid);
      const next = exists
        ? prev.mcpServerUids.filter((id) => id !== serverUid)
        : [...prev.mcpServerUids, serverUid];
      return { ...prev, mcpServerUids: next };
    });
  };

  const insertTemplateVar = (token: string) => {
    setDraft((prev) => ({
      ...prev,
      promptTemplate: prev.promptTemplate ? `${prev.promptTemplate} ${token}` : token,
    }));
  };

  const handleSave = async () => {
    setError('');
    setMessage('');
    const check = validateAgentProfileInput({
      name: draft.name,
      mode: draft.mode,
      max_iterations: draft.maxIterations,
      temperature: draft.temperature,
      enabled_tools: draft.enabledTools,
    });
    if (!check.ok) {
      setError(check.error || t('agents.validationFailed'));
      return;
    }

    const mergedExtra = mergeAgentExtraSections(draft.baseExtraConfig, {
      web_search_enabled: draft.webSearchEnabled,
      web_search_provider_uid: draft.webSearchProviderUid,
      mcp_server_uids: draft.mcpServerUids,
      output_format: draft.outputFormat,
      citation_style: draft.citationStyle,
    });

    setSaving(true);
    try {
      if (draft.isNew) {
        const created = await agentService.createAgent({
          agent_uid: draft.agentUid.trim() || undefined,
          name: draft.name.trim(),
          description: draft.description.trim(),
          mode: draft.mode,
          is_enabled: draft.isEnabled,
          model_uid: draft.modelUid || null,
          system_prompt: draft.systemPrompt,
          prompt_template: draft.promptTemplate || '{{question}}',
          max_iterations: draft.maxIterations,
          temperature: draft.temperature,
          enabled_tools: draft.enabledTools,
          kb_scope_ids: draft.kbScopeIds,
          extra_config: mergedExtra,
        });
        setAgents((prev) => [...prev, created]);
        setSelectedUid(created.agent_uid);
        setDraft(draftFromProfile(created));
        setMessage(t('agents.createdSuccess'));
      } else {
        const updated = await agentService.updateAgent(draft.agentUid, {
          name: draft.name.trim(),
          description: draft.description.trim(),
          mode: draft.mode,
          is_enabled: draft.isEnabled,
          model_uid: draft.modelUid || null,
          system_prompt: draft.systemPrompt,
          prompt_template: draft.promptTemplate || '{{question}}',
          max_iterations: draft.maxIterations,
          temperature: draft.temperature,
          enabled_tools: draft.enabledTools,
          kb_scope_ids: draft.kbScopeIds,
          extra_config: mergedExtra,
        });
        setAgents((prev) =>
          prev.map((a) => (a.agent_uid === updated.agent_uid ? updated : a))
        );
        setDraft(draftFromProfile(updated));
        setMessage(t('agents.savedSuccess'));
      }
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('agents.saveFailed')));
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async () => {
    if (draft.isNew || draft.isBuiltin || !draft.agentUid) return;
    setError('');
    setMessage('');
    setSaving(true);
    try {
      await agentService.deleteAgent(draft.agentUid);
      const remaining = agents.filter((a) => a.agent_uid !== draft.agentUid);
      setAgents(remaining);
      if (remaining.length > 0) {
        setSelectedUid(remaining[0].agent_uid);
        setDraft(draftFromProfile(remaining[0]));
      } else {
        handleNewDraft();
      }
      setMessage(t('agents.deletedSuccess'));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('agents.deleteFailed')));
    } finally {
      setSaving(false);
    }
  };

  const livePreviewText = useMemo(
    () =>
      renderAgentPromptPreview(draft.promptTemplate, {
        question: previewSampleQuestion,
        kbIds: draft.kbScopeIds,
      }),
    [draft.kbScopeIds, draft.promptTemplate, previewSampleQuestion]
  );

  return (
    <AdminLayout
      title={t('agents.pageTitle')}
      subtitle={t('agents.pageSubtitle')}
      actions={
        <Stack direction="row" spacing={1.25}>
          <Button variant="outlined" startIcon={<AddIcon />} onClick={handleNewDraft}>
            {t('agents.action.newAgent')}
          </Button>
          <AdminRefreshButton onClick={() => void loadAll()} loading={loading} />
        </Stack>
      }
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

        {loading && agents.length === 0 ? (
          <LoadingState label={t('agents.loading')} minHeight={360} />
        ) : (
          <Grid container spacing={2.5} alignItems="flex-start">
            <Grid size={{ xs: 12, md: 4, lg: 3 }}>
              <Card>
                <CardContent sx={{ p: 2 }}>
                  <TextField
                    size="small"
                    fullWidth
                    placeholder={t('agents.searchPlaceholder')}
                    value={filterText}
                    onChange={(e) => setFilterText(e.target.value)}
                    InputProps={{
                      startAdornment: (
                        <InputAdornment position="start">
                          <SearchIcon fontSize="small" />
                        </InputAdornment>
                      ),
                    }}
                    sx={{ mb: 1.5 }}
                  />
                  <List dense disablePadding sx={{ maxHeight: '72vh', overflowY: 'auto' }}>
                    {filteredAgents.map((item) => {
                      const badge = getAgentModeBadge(item.mode);
                      const isSelected = !draft.isNew && selectedUid === item.agent_uid;
                      return (
                        <ListItemButton
                          key={item.agent_uid}
                          selected={isSelected}
                          onClick={() => handleSelectAgent(item)}
                          sx={{
                            borderRadius: 1.5,
                            mb: 0.75,
                            border: '1px solid',
                            borderColor: isSelected ? 'primary.main' : 'divider',
                            alignItems: 'flex-start',
                            flexDirection: 'column',
                            gap: 0.5,
                          }}
                        >
                          <Stack
                            direction="row"
                            justifyContent="space-between"
                            alignItems="center"
                            sx={{ width: '100%' }}
                          >
                            <Stack direction="row" spacing={0.75} alignItems="center" minWidth={0}>
                              <AgentIcon fontSize="small" color="primary" />
                              <Typography variant="subtitle2" fontWeight={700} noWrap>
                                {item.name}
                              </Typography>
                            </Stack>
                            <Tooltip title={t('agents.action.cloneTooltip')}>
                              <IconButton
                                size="small"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  handleCloneAgent(item);
                                }}
                                aria-label={`clone-${item.agent_uid}`}
                              >
                                <CloneIcon fontSize="small" />
                              </IconButton>
                            </Tooltip>
                          </Stack>
                          <ListItemText
                            primary={item.agent_uid}
                            secondary={item.description}
                            primaryTypographyProps={{ variant: 'caption', color: 'text.secondary' }}
                            secondaryTypographyProps={{ variant: 'caption', noWrap: true }}
                            sx={{ m: 0, width: '100%' }}
                          />
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            <Chip size="small" label={badge.label} color={badge.color} />
                            {item.is_builtin && (
                              <Chip size="small" label={t('agents.builtinBadge')} variant="outlined" />
                            )}
                            {!item.is_enabled && (
                              <Chip size="small" label={t('agents.disabledBadge')} color="default" />
                            )}
                          </Stack>
                        </ListItemButton>
                      );
                    })}
                  </List>
                </CardContent>
              </Card>
            </Grid>

            <Grid size={{ xs: 12, md: 8, lg: 9 }}>
              <Stack spacing={2}>
                <Card
                  sx={{
                    borderRadius: '14px',
                    position: 'sticky',
                    top: 12,
                    zIndex: 5,
                    backdropFilter: 'blur(10px)',
                    bgcolor: 'rgba(255, 255, 255, 0.94)',
                  }}
                >
                  <CardContent sx={{ px: 2.25, pt: 1.75, pb: '0 !important' }}>
                    <Stack
                      direction="row"
                      justifyContent="space-between"
                      alignItems="center"
                      spacing={1.5}
                      flexWrap="wrap"
                      useFlexGap
                      sx={{ pb: 1.25 }}
                    >
                      <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                        <Typography variant="h6" fontWeight={700} sx={{ lineHeight: 1.25 }}>
                          {draft.name.trim() || '未命名智能体'}
                        </Typography>
                        <Chip
                          size="small"
                          label={getAgentModeBadge(draft.mode).label}
                          color={getAgentModeBadge(draft.mode).color}
                        />
                        {draft.isNew && <Chip size="small" label="新建草稿" color="info" variant="outlined" />}
                        {draft.isBuiltin && <Chip size="small" label={t('agents.builtinBadge')} variant="outlined" />}
                        {!draft.isEnabled && <Chip size="small" label={t('agents.disabledBadge')} color="default" />}
                      </Stack>
                      <Stack direction="row" spacing={1} alignItems="center">
                        <Tooltip
                          title={
                            draft.isBuiltin ? '系统内置智能体不可删除' : t('agents.action.delete')
                          }
                        >
                          <span>
                            <Button
                              size="small"
                              color="error"
                              variant="outlined"
                              startIcon={<DeleteIcon />}
                              disabled={draft.isNew || draft.isBuiltin || saving}
                              onClick={() => void handleDelete()}
                            >
                              {t('agents.action.delete')}
                            </Button>
                          </span>
                        </Tooltip>
                        <AdminLoadingButton
                          size="small"
                          variant="contained"
                          startIcon={<SaveIcon />}
                          loading={saving}
                          onClick={() => void handleSave()}
                          label={draft.isNew ? t('agents.action.create') : t('agents.action.save')}
                          loadingLabel={t('agents.action.saving')}
                        />
                      </Stack>
                    </Stack>
                    <Divider />
                    <Tabs
                      value={editorTab}
                      onChange={(_e, next) => setEditorTab(next)}
                      variant="scrollable"
                      scrollButtons="auto"
                      sx={{
                        minHeight: 42,
                        '& .MuiTab-root': {
                          minHeight: 42,
                          py: 1,
                          px: 1.75,
                          fontSize: '0.875rem',
                          fontWeight: 600,
                        },
                      }}
                    >
                      <Tab value="basic" label="基础配置" />
                      <Tab value="capabilities" label={`工具能力 (${draft.enabledTools.length})`} />
                      <Tab value="guardrails" label="参数护栏" />
                      <Tab value="preview" label="效果预览" />
                    </Tabs>
                  </CardContent>
                </Card>

                {editorTab === 'basic' && (
                <>
                <Card id="agent-section-identity">
                  <CardContent>
                    <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                      {t('agents.section.identity')}
                    </Typography>
                    <Grid container spacing={2}>
                      <Grid size={{ xs: 12, md: 4 }}>
                        <TextField
                          size="small"
                          fullWidth
                          label={t('agents.field.uid')}
                          value={draft.agentUid}
                          disabled={!draft.isNew || draft.isBuiltin}
                          placeholder={t('agents.field.uidPlaceholder')}
                          onChange={(e) => setDraft((p) => ({ ...p, agentUid: e.target.value }))}
                        />
                      </Grid>
                      <Grid size={{ xs: 12, md: 5 }}>
                        <TextField
                          size="small"
                          fullWidth
                          required
                          label={t('agents.field.name')}
                          value={draft.name}
                          onChange={(e) => setDraft((p) => ({ ...p, name: e.target.value }))}
                        />
                      </Grid>
                      <Grid size={{ xs: 12, md: 3 }}>
                        <FormControlLabel
                          control={
                            <Switch
                              checked={draft.isEnabled}
                              onChange={(e) => setDraft((p) => ({ ...p, isEnabled: e.target.checked }))}
                            />
                          }
                          label={t('agents.field.enabled')}
                        />
                      </Grid>
                      <Grid size={{ xs: 12 }}>
                        <TextField
                          size="small"
                          fullWidth
                          label={t('agents.field.description')}
                          value={draft.description}
                          onChange={(e) => setDraft((p) => ({ ...p, description: e.target.value }))}
                        />
                      </Grid>
                    </Grid>
                  </CardContent>
                </Card>

                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, md: 6 }} id="agent-section-model">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.model')}
                        </Typography>
                        <FormControl size="small" fullWidth>
                          <InputLabel id="agent-model-label">{t('agents.field.model')}</InputLabel>
                          <Select
                            labelId="agent-model-label"
                            label={t('agents.field.model')}
                            value={draft.modelUid}
                            onChange={(e) => setDraft((p) => ({ ...p, modelUid: String(e.target.value) }))}
                          >
                            <MenuItem value="">{t('agents.field.defaultModel')}</MenuItem>
                            {models.map((m) => (
                              <MenuItem key={m.model_uid} value={m.model_uid}>
                                {m.name} ({m.model_name})
                              </MenuItem>
                            ))}
                          </Select>
                        </FormControl>
                      </CardContent>
                    </Card>
                  </Grid>
                  <Grid size={{ xs: 12, md: 6 }} id="agent-section-mode">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.mode')}
                        </Typography>
                        <FormControl size="small" fullWidth>
                          <InputLabel id="agent-mode-label">{t('agents.field.mode')}</InputLabel>
                          <Select
                            labelId="agent-mode-label"
                            label={t('agents.field.mode')}
                            value={draft.mode}
                            onChange={(e) => setDraft((p) => ({ ...p, mode: e.target.value as AgentMode }))}
                          >
                            {AGENT_MODES.map((m) => (
                              <MenuItem key={m} value={m}>
                                {getAgentModeBadge(m).label} ({m})
                              </MenuItem>
                            ))}
                          </Select>
                        </FormControl>
                      </CardContent>
                    </Card>
                  </Grid>
                </Grid>

                <Card id="agent-section-prompts">
                  <CardContent>
                    <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                      {t('agents.section.prompts')}
                    </Typography>
                    <Stack spacing={2}>
                      <TextField
                        multiline
                        minRows={3}
                        label={t('agents.field.systemPrompt')}
                        value={draft.systemPrompt}
                        onChange={(e) => setDraft((p) => ({ ...p, systemPrompt: e.target.value }))}
                      />
                      <Box>
                        <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1 }} flexWrap="wrap" useFlexGap>
                          <Typography variant="caption" color="text.secondary">
                            {t('agents.field.templateVarsHint')}:
                          </Typography>
                          {AGENT_PROMPT_TEMPLATE_VARS.map((tok) => (
                            <Chip
                              key={tok}
                              size="small"
                              label={tok}
                              color="primary"
                              variant="outlined"
                              onClick={() => insertTemplateVar(tok)}
                            />
                          ))}
                        </Stack>
                        <TextField
                          multiline
                          minRows={3}
                          fullWidth
                          label={t('agents.field.promptTemplate')}
                          value={draft.promptTemplate}
                          onChange={(e) => setDraft((p) => ({ ...p, promptTemplate: e.target.value }))}
                        />
                      </Box>
                    </Stack>
                  </CardContent>
                </Card>

                </>
                )}

                {editorTab === 'capabilities' && (
                <>
                <Card id="agent-section-tools">
                  <CardContent>
                    <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                      {t('agents.section.tools')} ({draft.enabledTools.length}/10)
                    </Typography>
                    <Grid container spacing={1.25}>
                      {ALLOWED_AGENT_TOOLS.map((toolName) => {
                        const desc = AGENT_TOOL_DESCRIPTORS[toolName];
                        const checked = draft.enabledTools.includes(toolName);
                        return (
                          <Grid size={{ xs: 12, sm: 6 }} key={toolName}>
                            <Paper
                              variant="outlined"
                              onClick={() => toggleTool(toolName)}
                              sx={{
                                p: 1.25,
                                borderRadius: '12px',
                                cursor: 'pointer',
                                borderColor: checked ? 'primary.main' : 'divider',
                                bgcolor: checked ? 'action.selected' : 'background.paper',
                              }}
                            >
                              <Stack direction="row" alignItems="flex-start" spacing={1}>
                                <Checkbox size="small" checked={checked} sx={{ p: 0.25 }} />
                                <Box minWidth={0}>
                                  <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
                                    <Typography variant="body2" fontWeight={700}>
                                      {desc.label}
                                    </Typography>
                                    <Chip size="small" label={toolName} variant="outlined" />
                                    {desc.snapshotProtected && (
                                      <Chip size="small" label="ReadSnapshot" color="success" variant="outlined" />
                                    )}
                                  </Stack>
                                  <Typography variant="caption" color="text.secondary">
                                    {desc.description}
                                  </Typography>
                                </Box>
                              </Stack>
                            </Paper>
                          </Grid>
                        );
                      })}
                    </Grid>
                  </CardContent>
                </Card>

                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, md: 4 }} id="agent-section-knowledge_bases">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.knowledgeBases')}
                        </Typography>
                        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                          {knowledgeBases.length === 0 ? (
                            <Typography variant="caption" color="text.secondary">
                              {t('agents.emptyKbs')}
                            </Typography>
                          ) : (
                            knowledgeBases.map((kb) => {
                              const active = draft.kbScopeIds.includes(kb.kb_id);
                              return (
                                <Chip
                                  key={kb.kb_id}
                                  size="small"
                                  label={kb.name}
                                  color={active ? 'primary' : 'default'}
                                  variant={active ? 'filled' : 'outlined'}
                                  onClick={() => toggleKbScope(kb.kb_id)}
                                />
                              );
                            })
                          )}
                        </Stack>
                      </CardContent>
                    </Card>
                  </Grid>

                  <Grid size={{ xs: 12, md: 4 }} id="agent-section-web_search">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.webSearch')}
                        </Typography>
                        <Stack spacing={1.5}>
                          <FormControlLabel
                            control={
                              <Switch
                                checked={draft.webSearchEnabled}
                                onChange={(e) =>
                                  setDraft((p) => ({ ...p, webSearchEnabled: e.target.checked }))
                                }
                              />
                            }
                            label={t('agents.field.webSearchEnabled')}
                          />
                          <FormControl size="small" fullWidth disabled={!draft.webSearchEnabled}>
                            <InputLabel id="agent-ws-label">{t('agents.field.webSearchProvider')}</InputLabel>
                            <Select
                              labelId="agent-ws-label"
                              label={t('agents.field.webSearchProvider')}
                              value={draft.webSearchProviderUid}
                              onChange={(e) =>
                                setDraft((p) => ({ ...p, webSearchProviderUid: String(e.target.value) }))
                              }
                            >
                              <MenuItem value="">{t('agents.field.defaultWebSearch')}</MenuItem>
                              {wsProviders.map((ws) => (
                                <MenuItem key={ws.provider_uid} value={ws.provider_uid}>
                                  {ws.name} ({ws.provider_type})
                                </MenuItem>
                              ))}
                            </Select>
                          </FormControl>
                        </Stack>
                      </CardContent>
                    </Card>
                  </Grid>

                  <Grid size={{ xs: 12, md: 4 }} id="agent-section-mcp_servers">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.mcpServers')}
                        </Typography>
                        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                          {mcpServers.length === 0 ? (
                            <Typography variant="caption" color="text.secondary">
                              {t('agents.emptyMcp')}
                            </Typography>
                          ) : (
                            mcpServers.map((srv) => {
                              const active = draft.mcpServerUids.includes(srv.server_uid);
                              return (
                                <Chip
                                  key={srv.server_uid}
                                  size="small"
                                  label={`${srv.name} (${srv.transport})`}
                                  color={active ? 'secondary' : 'default'}
                                  variant={active ? 'filled' : 'outlined'}
                                  onClick={() => toggleMcpServer(srv.server_uid)}
                                />
                              );
                            })
                          )}
                        </Stack>
                      </CardContent>
                    </Card>
                  </Grid>
                </Grid>

                </>
                )}

                {editorTab === 'guardrails' && (
                <Grid container spacing={2}>
                  <Grid size={{ xs: 12, md: 6 }} id="agent-section-guardrails">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.guardrails')}
                        </Typography>
                        <Stack spacing={2}>
                          <Box>
                            <Typography variant="body2">
                              {t('agents.field.maxIterations')}: <strong>{draft.maxIterations}</strong>
                            </Typography>
                            <Slider
                              value={draft.maxIterations}
                              min={1}
                              max={12}
                              step={1}
                              onChange={(_e, v) =>
                                setDraft((p) => ({ ...p, maxIterations: Number(v) }))
                              }
                            />
                          </Box>
                          <Box>
                            <Typography variant="body2">
                              {t('agents.field.temperature')}: <strong>{draft.temperature.toFixed(2)}</strong>
                            </Typography>
                            <Slider
                              value={draft.temperature}
                              min={0}
                              max={2}
                              step={0.05}
                              onChange={(_e, v) =>
                                setDraft((p) => ({ ...p, temperature: Number(v) }))
                              }
                            />
                          </Box>
                        </Stack>
                      </CardContent>
                    </Card>
                  </Grid>

                  <Grid size={{ xs: 12, md: 6 }} id="agent-section-output">
                    <Card sx={{ height: '100%' }}>
                      <CardContent>
                        <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                          {t('agents.section.output')}
                        </Typography>
                        <Stack spacing={2}>
                          <FormControl size="small" fullWidth>
                            <InputLabel id="agent-outfmt-label">{t('agents.field.outputFormat')}</InputLabel>
                            <Select
                              labelId="agent-outfmt-label"
                              label={t('agents.field.outputFormat')}
                              value={draft.outputFormat}
                              onChange={(e) =>
                                setDraft((p) => ({
                                  ...p,
                                  outputFormat: e.target.value as AgentOutputFormat,
                                }))
                              }
                            >
                              <MenuItem value="markdown">Markdown</MenuItem>
                              <MenuItem value="structured_json">Structured JSON</MenuItem>
                            </Select>
                          </FormControl>
                          <FormControl size="small" fullWidth>
                            <InputLabel id="agent-cite-label">{t('agents.field.citationStyle')}</InputLabel>
                            <Select
                              labelId="agent-cite-label"
                              label={t('agents.field.citationStyle')}
                              value={draft.citationStyle}
                              onChange={(e) =>
                                setDraft((p) => ({
                                  ...p,
                                  citationStyle: e.target.value as AgentCitationStyle,
                                }))
                              }
                            >
                              <MenuItem value="inline">Inline [1]</MenuItem>
                              <MenuItem value="footnote">Footnote</MenuItem>
                              <MenuItem value="none">None</MenuItem>
                            </Select>
                          </FormControl>
                        </Stack>
                      </CardContent>
                    </Card>
                  </Grid>
                </Grid>

                )}

                {editorTab === 'preview' && (
                <Card id="agent-section-preview">
                  <CardContent>
                    <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                      {t('agents.section.preview')}
                    </Typography>
                    <TextField
                      size="small"
                      fullWidth
                      label={t('agents.field.previewQuestion')}
                      value={previewSampleQuestion}
                      onChange={(e) => setPreviewSampleQuestion(e.target.value)}
                      sx={{ mb: 1.5 }}
                    />
                    <Paper
                      variant="outlined"
                      sx={{ p: 1.5, borderRadius: '12px', bgcolor: 'background.default', fontFamily: 'monospace', fontSize: 13, whiteSpace: 'pre-wrap', mb: 2 }}
                    >
                      {livePreviewText}
                    </Paper>
                    <Divider sx={{ mb: 2 }} />
                    <Stack direction="row" justifyContent="space-between" alignItems="center" flexWrap="wrap" useFlexGap>
                      <Tooltip
                        title={
                          draft.isBuiltin ? '系统内置智能体不可删除' : t('agents.action.delete')
                        }
                      >
                        <span>
                          <Button
                            color="error"
                            variant="outlined"
                            startIcon={<DeleteIcon />}
                            disabled={draft.isNew || draft.isBuiltin || saving}
                            onClick={() => void handleDelete()}
                          >
                            {t('agents.action.delete')}
                          </Button>
                        </span>
                      </Tooltip>

                      <AdminLoadingButton
                        variant="contained"
                        startIcon={<SaveIcon />}
                        loading={saving}
                        onClick={() => void handleSave()}
                        label={draft.isNew ? t('agents.action.create') : t('agents.action.save')}
                        loadingLabel={t('agents.action.saving')}
                      />
                    </Stack>
                  </CardContent>
                </Card>
                )}
              </Stack>
            </Grid>
          </Grid>
        )}
      </Container>
    </AdminLayout>
  );
};

export default AgentStudioPage;
