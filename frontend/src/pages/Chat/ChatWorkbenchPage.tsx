import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import {
  Alert,
  AppBar,
  Box,
  Button,
  Chip,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  IconButton,
  InputAdornment,
  InputLabel,
  List,
  ListItem,
  ListItemButton,
  ListItemText,
  MenuItem,
  Paper,
  Select,
  Stack,
  TextField,
  Toolbar,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  AutoGraph as AutoGraphIcon,
  Dashboard as DashboardIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Hub as HubIcon,
  Language as LanguageIcon,
  PushPin as PinIcon,
  PushPinOutlined as PinOutlinedIcon,
  Refresh as RefreshIcon,
  Search as SearchIcon,
  Send as SendIcon,
  StopCircle as StopIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import { useI18n } from '../../i18n';
import { dispatchOpenCommandPalette } from '../../components/Layout/CommandPalette';
import { CitationGraphDrawer } from '../../components/ChatPanel/CitationGraphDrawer';
import { ReActTimeline } from '../../components/ChatPanel/ReActTimeline';
import {
  ScopeMentionPicker,
  type MentionPickResult,
} from '../../components/ChatPanel/ScopeMentionPicker';
import { listDocuments, type DocumentItem } from '../../services/documents';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import type { ModelConfigItem } from '../../services/modelUtils';
import type { ScopedGenerationSnapshot } from '../../services/generationSession';
import {
  appendChatMessage,
  ChatGenerationStreamer,
  createChatSession,
  deleteChatSession,
  getChatSessionDetail,
  listChatSessions,
  listEnabledChatModels,
  updateChatSession,
} from '../../services/chatSessionService';
import {
  applyMentionReplacement,
  deduplicateChatMessages,
  extractCitationEntities,
  formatChatSessionTitleFromPrompt,
  parseMentionQuery,
  type ChatCitationItem,
  type ChatMessageItem,
  type ChatSessionItem,
} from '../../services/chatSessionUtils';
import { useGraphStore } from '../../store/graphStore';
import { agentService } from '../../services/agentService';
import type { AgentProfileItem } from '../../services/agentUtils';
import { mcpService } from '../../services/mcpService';
import {
  parseReActFramesFromEvents,
  resolveScopeClearedApprovals,
  type AgentReActStep,
  type PendingMCPApprovalState,
} from '../../services/stage18StudioUtils';
import { getAdminSessionEpoch } from '../../utils/adminAuth';
import type { WorkspaceKnowledgeBase } from '../../types/api';

const ChatWorkbenchPage: React.FC = () => {
  const navigate = useNavigate();
  const { locale, toggleLocale, t } = useI18n();
  const activeKbId = useGraphStore((s) => s.activeKbId);
  const setActiveKbId = useGraphStore((s) => s.setActiveKbId);

  const [sessions, setSessions] = useState<ChatSessionItem[]>([]);
  const [selectedSessionUid, setSelectedSessionUid] = useState<string | null>(null);
  const [messages, setMessages] = useState<ChatMessageItem[]>([]);
  const [knowledgeBases, setKnowledgeBases] = useState<WorkspaceKnowledgeBase[]>([]);
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [models, setModels] = useState<ModelConfigItem[]>([]);
  const [agents, setAgents] = useState<AgentProfileItem[]>([]);
  const [selectedAgentUid, setSelectedAgentUid] = useState<string>('');
  const [liveTraceSteps, setLiveTraceSteps] = useState<AgentReActStep[]>([]);
  const [pendingApproval, setPendingApproval] = useState<PendingMCPApprovalState | null>(null);
  const [approvingToolCall, setApprovingToolCall] = useState(false);
  const principalEpoch = getAdminSessionEpoch();
  const scopeGuardRef = useRef<{ epoch: number; sessionUid: string | null; kbId: string }>({
    epoch: principalEpoch,
    sessionUid: null,
    kbId: activeKbId || '',
  });

  const [sessionFilter, setSessionFilter] = useState('');
  const [selectedKbId, setSelectedKbId] = useState<string>(activeKbId || '');
  const [selectedModelUid, setSelectedModelUid] = useState<string>('');
  const [mentionDocIds, setMentionDocIds] = useState<string[]>([]);

  const [composerText, setComposerText] = useState('');
  const [cursorPos, setCursorPos] = useState<number>(0);
  const [streaming, setStreaming] = useState(false);
  const [streamSnapshot, setStreamSnapshot] = useState<ScopedGenerationSnapshot | null>(null);

  const [drawerOpen, setDrawerOpen] = useState(false);
  const [drawerCitations, setDrawerCitations] = useState<ChatCitationItem[]>([]);
  const [drawerEntities, setDrawerEntities] = useState<string[]>([]);

  const [renameTarget, setRenameTarget] = useState<ChatSessionItem | null>(null);
  const [renameDraft, setRenameDraft] = useState('');
  const [deletingSessionUid, setDeletingSessionUid] = useState<string | null>(null);
  const [errorMsg, setErrorMsg] = useState('');

  const streamerRef = useRef<ChatGenerationStreamer | null>(null);
  const timelineEndRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const streamer = new ChatGenerationStreamer();
    streamerRef.current = streamer;
    return () => {
      streamer.dispose();
    };
  }, []);

  const loadBootstrap = useCallback(async () => {
    setErrorMsg('');
    try {
      const [sessList, kbList, modelList, agentList] = await Promise.all([
        listChatSessions(false),
        listWorkspaceKnowledgeBases(),
        listEnabledChatModels(),
        agentService.listAgents(true).catch(() => []),
      ]);
      setAgents(agentList);
      setSessions(sessList);
      setKnowledgeBases(kbList);
      setModels(modelList);

      const defaultModel = modelList.find((m) => m.is_default) || modelList[0];
      if (defaultModel) {
        setSelectedModelUid((prev) => prev || defaultModel.model_uid);
      }
      setSelectedKbId((prev) => prev || activeKbId || kbList[0]?.kb_id || '');
      if (sessList.length > 0) {
        setSelectedSessionUid((prev) => prev ?? sessList[0].session_uid);
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.loadFailed'));
    }
  }, [activeKbId, t]);

  useEffect(() => {
    void loadBootstrap();
  }, [loadBootstrap]);

  useEffect(() => {
    if (!selectedKbId) {
      setDocuments([]);
      return;
    }
    if (useGraphStore.getState().activeKbId !== selectedKbId) {
      setActiveKbId(selectedKbId);
    }
    void listDocuments()
      .then((docs) => setDocuments(docs))
      .catch(() => setDocuments([]));
  }, [selectedKbId, setActiveKbId]);

  const loadSessionMessages = useCallback(async (uid: string) => {
    try {
      const detail = await getChatSessionDetail(uid, { limit: 200 });
      setMessages(detail.messages);
      if (detail.session.kb_id) {
        setSelectedKbId(detail.session.kb_id);
      }
      if (detail.session.model_uid) {
        setSelectedModelUid(detail.session.model_uid);
      }
      const lastAssistant = [...detail.messages]
        .reverse()
        .find((m) => m.role === 'assistant' && (m.citations.length > 0 || m.graph_entities.length > 0));
      if (lastAssistant) {
        setDrawerCitations(lastAssistant.citations);
        setDrawerEntities(lastAssistant.graph_entities);
      } else {
        setDrawerCitations([]);
        setDrawerEntities([]);
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.loadFailed'));
    }
  }, [t]);

  useEffect(() => {
    const prevScope = scopeGuardRef.current;
    setPendingApproval((cur) =>
      resolveScopeClearedApprovals(
        prevScope.epoch,
        principalEpoch,
        prevScope.sessionUid,
        selectedSessionUid,
        cur,
        prevScope.kbId,
        selectedKbId
      )
    );
    setLiveTraceSteps([]);
    scopeGuardRef.current = { epoch: principalEpoch, sessionUid: selectedSessionUid, kbId: selectedKbId };
  }, [principalEpoch, selectedSessionUid, selectedKbId]);

  useEffect(() => {
    if (selectedSessionUid) {
      void loadSessionMessages(selectedSessionUid);
    } else {
      setMessages([]);
    }
  }, [selectedSessionUid, loadSessionMessages]);

  useEffect(() => {
    timelineEndRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages.length, streamSnapshot?.answerText]);

  const activeSession = useMemo(
    () => sessions.find((s) => s.session_uid === selectedSessionUid) || null,
    [selectedSessionUid, sessions]
  );

  const filteredSessions = useMemo(() => {
    const q = sessionFilter.trim().toLowerCase();
    if (!q) return sessions;
    return sessions.filter((s) => s.title.toLowerCase().includes(q));
  }, [sessionFilter, sessions]);

  const mentionTrigger = useMemo(
    () => parseMentionQuery(composerText, cursorPos),
    [composerText, cursorPos]
  );

  const handleCreateSession = async () => {
    setErrorMsg('');
    try {
      const created = await createChatSession({
        title: t('chat.defaultSessionTitle'),
        kb_id: selectedKbId || undefined,
        kb_ids: selectedKbId ? [selectedKbId] : [],
        model_uid: selectedModelUid || undefined,
      });
      setSessions((prev) => [created, ...prev]);
      setSelectedSessionUid(created.session_uid);
      setMessages([]);
      setMentionDocIds([]);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.createSessionFailed'));
    }
  };

  const handleTogglePin = async (sess: ChatSessionItem) => {
    try {
      const updated = await updateChatSession(sess.session_uid, { pinned: !sess.pinned });
      setSessions((prev) =>
        prev
          .map((item) => (item.session_uid === updated.session_uid ? updated : item))
          .sort((a, b) => Number(b.pinned) - Number(a.pinned))
      );
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.updateSessionFailed'));
    }
  };

  const handleConfirmRename = async () => {
    if (!renameTarget || !renameDraft.trim()) return;
    try {
      const updated = await updateChatSession(renameTarget.session_uid, {
        title: renameDraft.trim(),
      });
      setSessions((prev) =>
        prev.map((item) => (item.session_uid === updated.session_uid ? updated : item))
      );
      setRenameTarget(null);
      setRenameDraft('');
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.updateSessionFailed'));
    }
  };

  const handleDeleteSession = async (sess: ChatSessionItem) => {
    if (deletingSessionUid === sess.session_uid) return;
    setErrorMsg('');
    setDeletingSessionUid(sess.session_uid);
    try {
      await deleteChatSession(sess.session_uid);
      const nextSessions = sessions.filter((item) => item.session_uid !== sess.session_uid);
      setSessions(nextSessions);
      if (selectedSessionUid === sess.session_uid) {
        const nextUid = nextSessions[0]?.session_uid || null;
        setSelectedSessionUid(nextUid);
        if (!nextUid) {
          setMessages([]);
          setDrawerCitations([]);
          setDrawerEntities([]);
        }
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.deleteSessionFailed'));
    } finally {
      setDeletingSessionUid((cur) => (cur === sess.session_uid ? null : cur));
    }
  };

  const handleSelectMention = (pick: MentionPickResult) => {
    const nextText = applyMentionReplacement(composerText, mentionTrigger, pick.token);
    setComposerText(nextText);
    setCursorPos(nextText.length);
    if (pick.kind === 'kb') {
      setSelectedKbId(pick.id);
    } else {
      setMentionDocIds((prev) => (prev.includes(pick.id) ? prev : [...prev, pick.id]));
    }
  };

  const runPromptTurn = async (
    promptText: string,
    opts: { regenerate?: boolean; parentGenerationId?: string } = {}
  ) => {
    const cleanPrompt = promptText.trim();
    if (!cleanPrompt || streaming) return;
    if (!selectedKbId) {
      setErrorMsg(t('chat.selectKbFirst'));
      return;
    }

    setErrorMsg('');
    let targetSessionUid = selectedSessionUid;
    if (!targetSessionUid) {
      const created = await createChatSession({
        title: formatChatSessionTitleFromPrompt(cleanPrompt),
        kb_id: selectedKbId,
        kb_ids: [selectedKbId],
        model_uid: selectedModelUid || undefined,
      });
      setSessions((prev) => [created, ...prev]);
      setSelectedSessionUid(created.session_uid);
      targetSessionUid = created.session_uid;
    } else if (
      activeSession &&
      activeSession.message_count === 0 &&
      (activeSession.title === '新对话' || activeSession.title === 'New Chat')
    ) {
      const autoTitle = formatChatSessionTitleFromPrompt(cleanPrompt);
      void updateChatSession(targetSessionUid, { title: autoTitle }).then((upd) => {
        setSessions((prev) =>
          prev.map((item) => (item.session_uid === upd.session_uid ? upd : item))
        );
      });
    }

    const history = messages
      .filter((m) => m.role === 'user' || m.role === 'assistant')
      .slice(-6)
      .map((m) => ({
        role: m.role as 'user' | 'assistant',
        content: m.content,
      }));

    if (!opts.regenerate) {
      const optimisticUser: ChatMessageItem = {
        message_uid: `opt-user-${Date.now()}`,
        seq: (messages[messages.length - 1]?.seq || 0) + 1,
        role: 'user',
        content: cleanPrompt,
        citations: [],
        graph_entities: [],
        mention_doc_ids: mentionDocIds,
        created_at: new Date().toISOString(),
        optimistic: true,
      };
      setMessages((prev) => deduplicateChatMessages(prev, [optimisticUser]));
      setComposerText('');

      try {
        const savedUser = await appendChatMessage(targetSessionUid, {
          role: 'user',
          content: cleanPrompt,
          mention_doc_ids: mentionDocIds,
        });
        setMessages((prev) => deduplicateChatMessages(prev, [savedUser.message]));
        setSessions((prev) =>
          prev.map((item) =>
            item.session_uid === savedUser.session.session_uid ? savedUser.session : item
          )
        );
      } catch (err: unknown) {
        setErrorMsg(err instanceof Error ? err.message : t('chat.sendFailed'));
        return;
      }
    }

    setStreaming(true);
    setStreamSnapshot(null);

    try {
      const streamer = streamerRef.current;
      if (!streamer) return;
      const result = await streamer.runTurn({
        sessionUid: targetSessionUid,
        kbId: selectedKbId,
        question: cleanPrompt,
        conversationHistory: history,
        modelUid: selectedModelUid || undefined,
        mentionDocIds,
        regenerate: opts.regenerate,
        parentGenerationId: opts.parentGenerationId,
        onSnapshot: (snap) => setStreamSnapshot(snap),
      });

      if (result.persistedMessage) {
        setMessages((prev) => deduplicateChatMessages(prev, [result.persistedMessage!]));
        setDrawerCitations(result.persistedMessage.citations);
        setDrawerEntities(result.persistedMessage.graph_entities);
        if (
          result.persistedMessage.citations.length > 0 ||
          result.persistedMessage.graph_entities.length > 0
        ) {
          setDrawerOpen(true);
        }
      } else {
        const extracted = extractCitationEntities(
          result.finalSnapshot.answerText,
          result.finalSnapshot.citations as Record<string, unknown>[]
        );
        setDrawerCitations(extracted.citations);
        setDrawerEntities(extracted.entityNames);
      }
      if (result.updatedSession) {
        setSessions((prev) =>
          prev.map((item) =>
            item.session_uid === result.updatedSession!.session_uid ? result.updatedSession! : item
          )
        );
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.sendFailed'));
    } finally {
      setStreaming(false);
      setStreamSnapshot(null);
    }
  };

  const handleApprovalDecision = async (decision: 'approve' | 'reject') => {
    if (!pendingApproval) return;
    setApprovingToolCall(true);
    setErrorMsg('');
    try {
      const res = await mcpService.approveToolCall({
        server_uid: pendingApproval.server_uid,
        tool_name: pendingApproval.tool_name,
        arguments: pendingApproval.arguments,
        args_digest: pendingApproval.args_sha256,
        decision,
      });
      setPendingApproval(null);
      setLiveTraceSteps((prev) => [
        ...prev,
        {
          step: prev.length + 1,
          kind: res.decision === 'approve' ? 'action' : 'tool_error',
          tool: `mcp:${res.server_uid}:${res.tool_name}`,
          content:
            res.decision === 'approve'
              ? t('react.approvedNote')
              : t('react.rejectedNote'),
        },
      ]);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : t('chat.sendFailed'));
    } finally {
      setApprovingToolCall(false);
    }
  };

  const handleStopStreaming = async () => {
    await streamerRef.current?.stop();
  };

  const handleRegenerateLast = () => {
    const lastUser = [...messages].reverse().find((m) => m.role === 'user');
    const lastAssistant = [...messages].reverse().find((m) => m.role === 'assistant');
    if (!lastUser) return;
    void runPromptTurn(lastUser.content, {
      regenerate: true,
      parentGenerationId: lastAssistant?.generation_id || undefined,
    });
  };

  const openMessageEvidence = (msg: ChatMessageItem) => {
    setDrawerCitations(msg.citations);
    setDrawerEntities(msg.graph_entities);
    setDrawerOpen(true);
  };

  return (
    <Box sx={{ display: 'flex', flexDirection: 'column', height: '100vh', bgcolor: 'background.default' }}>
      <AppBar position="static" elevation={1}>
        <Toolbar sx={{ gap: 1.25 }}>
          <Typography variant="h6" fontWeight={700} sx={{ flexShrink: 0 }}>
            {t('brand.name')} · {t('nav.item.chat')}
          </Typography>
          <Box sx={{ flexGrow: 1 }} />
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            startIcon={<SearchIcon />}
            onClick={dispatchOpenCommandPalette}
          >
            {t('nav.quickSearch')}
          </Button>
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            startIcon={<HubIcon />}
            onClick={() => navigate('/workspace')}
          >
            {t('nav.item.workspace')}
          </Button>
          <Button
            size="small"
            variant="outlined"
            color="inherit"
            startIcon={<DashboardIcon />}
            onClick={() => navigate('/admin/dashboard')}
          >
            {t('nav.adminConsole')}
          </Button>
          <Tooltip title={t('chat.citationDrawerTitle')}>
            <Button
              size="small"
              variant={drawerOpen ? 'contained' : 'outlined'}
              color={drawerOpen ? 'secondary' : 'inherit'}
              startIcon={<AutoGraphIcon />}
              onClick={() => setDrawerOpen((v) => !v)}
            >
              {t('chat.graphEvidenceBtn')}
            </Button>
          </Tooltip>
          <IconButton color="inherit" onClick={toggleLocale} aria-label={`chat-locale-${locale}`}>
            <LanguageIcon />
          </IconButton>
        </Toolbar>
      </AppBar>

      <Box sx={{ display: 'flex', flex: 1, minHeight: 0, overflow: 'hidden' }}>
        {/* Left Session Sidebar */}
        <Paper
          square
          elevation={0}
          sx={{
            width: { xs: 240, md: 280 },
            borderRight: '1px solid',
            borderColor: 'divider',
            display: 'flex',
            flexDirection: 'column',
            minHeight: 0,
          }}
        >
          <Box sx={{ p: 1.5, display: 'flex', flexDirection: 'column', gap: 1 }}>
            <Button
              variant="contained"
              fullWidth
              startIcon={<AddIcon />}
              onClick={() => void handleCreateSession()}
            >
              {t('chat.newSession')}
            </Button>
            <TextField
              size="small"
              placeholder={t('chat.searchSessions')}
              value={sessionFilter}
              onChange={(e) => setSessionFilter(e.target.value)}
              InputProps={{
                startAdornment: (
                  <InputAdornment position="start">
                    <SearchIcon fontSize="small" />
                  </InputAdornment>
                ),
              }}
            />
          </Box>
          <Divider />
          <List sx={{ flex: 1, overflowY: 'auto', px: 1 }}>
            {filteredSessions.length === 0 ? (
              <Box sx={{ p: 2, textAlign: 'center' }}>
                <Typography variant="body2" color="text.secondary">
                  {t('chat.noSessions')}
                </Typography>
              </Box>
            ) : (
              filteredSessions.map((sess) => {
                const selected = sess.session_uid === selectedSessionUid;
                const deleting = deletingSessionUid === sess.session_uid;
                return (
                  <ListItem
                    key={sess.session_uid}
                    disablePadding
                    sx={{ mb: 0.5 }}
                    secondaryAction={
                      <Stack direction="row" spacing={0.25} alignItems="center">
                        <Tooltip title={sess.pinned ? t('chat.unpinSession') : t('chat.pinSession')}>
                          <IconButton
                            size="small"
                            aria-label={sess.pinned ? t('chat.unpinSession') : t('chat.pinSession')}
                            onClick={() => void handleTogglePin(sess)}
                          >
                            {sess.pinned ? (
                              <PinIcon fontSize="inherit" color="primary" />
                            ) : (
                              <PinOutlinedIcon fontSize="inherit" />
                            )}
                          </IconButton>
                        </Tooltip>
                        <Tooltip title={t('chat.renameSession')}>
                          <IconButton
                            size="small"
                            aria-label={t('chat.renameSession')}
                            onClick={() => {
                              setRenameTarget(sess);
                              setRenameDraft(sess.title);
                            }}
                          >
                            <EditIcon fontSize="inherit" />
                          </IconButton>
                        </Tooltip>
                        <Tooltip title={t('chat.deleteSession')}>
                          <span>
                            <IconButton
                              size="small"
                              color="error"
                              aria-label={t('chat.deleteSession')}
                              disabled={deleting || (selected && streaming)}
                              onClick={() => void handleDeleteSession(sess)}
                            >
                              <DeleteIcon fontSize="inherit" />
                            </IconButton>
                          </span>
                        </Tooltip>
                      </Stack>
                    }
                  >
                    <ListItemButton
                      selected={selected}
                      onClick={() => setSelectedSessionUid(sess.session_uid)}
                      sx={{ borderRadius: 1.5, pr: 12, alignItems: 'flex-start' }}
                    >
                      <ListItemText
                        sx={{ minWidth: 0 }}
                        primary={sess.title}
                        secondary={`${sess.message_count} ${t('chat.turnsLabel')}${sess.kb_id ? ` · ${sess.kb_id}` : ''}`}
                        primaryTypographyProps={{ variant: 'body2', fontWeight: selected ? 700 : 500, noWrap: true }}
                        secondaryTypographyProps={{ variant: 'caption', noWrap: true }}
                      />
                    </ListItemButton>
                  </ListItem>
                );
              })
            )}
          </List>
        </Paper>

        {/* Main Chat Area */}
        <Box sx={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0, minHeight: 0 }}>
          {/* Scope & Model Bar */}
          <Paper
            square
            elevation={0}
            sx={{
              px: 2.5,
              py: 1.25,
              borderBottom: '1px solid',
              borderColor: 'divider',
              display: 'flex',
              alignItems: 'center',
              gap: 2,
              flexWrap: 'wrap',
            }}
          >
            <FormControl size="small" sx={{ minWidth: 220 }}>
              <InputLabel id="chat-kb-select-label">{t('chat.kbScopeLabel')}</InputLabel>
              <Select
                labelId="chat-kb-select-label"
                label={t('chat.kbScopeLabel')}
                value={selectedKbId}
                onChange={(e) => {
                  const next = String(e.target.value);
                  setSelectedKbId(next);
                  if (selectedSessionUid && next) {
                    void updateChatSession(selectedSessionUid, { kb_id: next, kb_ids: [next] });
                  }
                }}
              >
                {knowledgeBases.map((kb) => (
                  <MenuItem key={kb.kb_id} value={kb.kb_id}>
                    {kb.name} ({kb.kb_id})
                  </MenuItem>
                ))}
              </Select>
            </FormControl>

            <FormControl size="small" sx={{ minWidth: 220 }}>
              <InputLabel id="chat-model-select-label">{t('chat.modelSelectLabel')}</InputLabel>
              <Select
                labelId="chat-model-select-label"
                label={t('chat.modelSelectLabel')}
                value={selectedModelUid}
                onChange={(e) => {
                  const next = String(e.target.value);
                  setSelectedModelUid(next);
                  if (selectedSessionUid && next) {
                    void updateChatSession(selectedSessionUid, { model_uid: next });
                  }
                }}
              >
                {models.length === 0 ? (
                  <MenuItem value="">{t('chat.defaultModelFallback')}</MenuItem>
                ) : (
                  models.map((m) => (
                    <MenuItem key={m.model_uid} value={m.model_uid}>
                      {m.name} · {m.model_name}
                    </MenuItem>
                  ))
                )}
              </Select>
            </FormControl>

            <FormControl size="small" sx={{ minWidth: 200 }}>
              <InputLabel id="chat-agent-select-label">{t('chat.agentSelectLabel')}</InputLabel>
              <Select
                labelId="chat-agent-select-label"
                label={t('chat.agentSelectLabel')}
                value={selectedAgentUid}
                onChange={(e) => setSelectedAgentUid(String(e.target.value))}
              >
                <MenuItem value="">{t('chat.defaultAgentFallback')}</MenuItem>
                {agents.map((ag) => (
                  <MenuItem key={ag.agent_uid} value={ag.agent_uid}>
                    {ag.name}
                  </MenuItem>
                ))}
              </Select>
            </FormControl>

            {mentionDocIds.length > 0 && (
              <Stack direction="row" spacing={0.5} alignItems="center" flexWrap="wrap" useFlexGap>
                {mentionDocIds.map((docId) => (
                  <Chip
                    key={docId}
                    size="small"
                    label={`@doc:${docId}`}
                    onDelete={() =>
                      setMentionDocIds((prev) => prev.filter((id) => id !== docId))
                    }
                  />
                ))}
              </Stack>
            )}

            <Box sx={{ flexGrow: 1 }} />

            {activeSession && (
              <Button
                size="small"
                variant="outlined"
                color="error"
                startIcon={<DeleteIcon />}
                disabled={streaming || deletingSessionUid === activeSession.session_uid}
                onClick={() => void handleDeleteSession(activeSession)}
              >
                {t('chat.deleteCurrentSession')}
              </Button>
            )}
          </Paper>

          {errorMsg && (
            <Alert severity="error" onClose={() => setErrorMsg('')} sx={{ mx: 2, mt: 1.5 }}>
              {errorMsg}
            </Alert>
          )}

          {/* Timeline */}
          <Box sx={{ flex: 1, overflowY: 'auto', px: { xs: 2, md: 4 }, py: 2.5, display: 'flex', flexDirection: 'column', gap: 2 }}>
            {messages.length === 0 && !streamSnapshot ? (
              <Paper variant="outlined" sx={{ p: 3, maxWidth: 680, mx: 'auto', mt: 4, borderRadius: 2 }}>
                <Typography variant="h6" fontWeight={700} gutterBottom>
                  {t('chat.emptyTitle')}
                </Typography>
                <Typography variant="body2" color="text.secondary">
                  {t('chat.emptySubtitle')}
                </Typography>
              </Paper>
            ) : (
              messages.map((msg) => {
                const isUser = msg.role === 'user';
                return (
                  <Box
                    key={msg.message_uid}
                    sx={{
                      alignSelf: isUser ? 'flex-end' : 'flex-start',
                      maxWidth: '82%',
                    }}
                  >
                    <Paper
                      elevation={0}
                      variant="outlined"
                      sx={{
                        p: 1.75,
                        borderRadius: 2,
                        bgcolor: isUser ? 'primary.main' : 'background.paper',
                        color: isUser ? 'primary.contrastText' : 'text.primary',
                      }}
                    >
                      {isUser ? (
                        <Typography variant="body1" sx={{ whiteSpace: 'pre-wrap' }}>
                          {msg.content}
                        </Typography>
                      ) : (
                        <Box sx={{ '& p': { my: 0.5 }, '& pre': { overflowX: 'auto', p: 1, bgcolor: 'action.hover', borderRadius: 1 } }}>
                          <ReactMarkdown remarkPlugins={[remarkGfm]}>
                            {msg.content}
                          </ReactMarkdown>
                        </Box>
                      )}
                      {!isUser && (msg.citations.length > 0 || msg.graph_entities.length > 0) && (
                        <Stack direction="row" spacing={0.75} sx={{ mt: 1.25 }} flexWrap="wrap" useFlexGap>
                          {msg.graph_entities.slice(0, 6).map((ent) => (
                            <Chip
                              key={ent}
                              size="small"
                              label={ent}
                              color="primary"
                              variant="outlined"
                              onClick={() => openMessageEvidence(msg)}
                            />
                          ))}
                          {msg.citations.length > 0 && (
                            <Button
                              size="small"
                              startIcon={<AutoGraphIcon />}
                              onClick={() => openMessageEvidence(msg)}
                            >
                              {t('chat.inspectEvidence')} ({msg.citations.length})
                            </Button>
                          )}
                        </Stack>
                      )}
                    </Paper>
                  </Box>
                );
              })
            )}

            {(liveTraceSteps.length > 0 || pendingApproval) && (
              <Box sx={{ maxWidth: '82%' }}>
                <ReActTimeline
                  steps={liveTraceSteps}
                  pendingApproval={pendingApproval}
                  approving={approvingToolCall}
                  onApprovalDecision={(dec) => void handleApprovalDecision(dec)}
                  defaultExpanded
                />
              </Box>
            )}
            {streaming && streamSnapshot && (
              <Paper variant="outlined" sx={{ p: 1.75, maxWidth: '82%', borderRadius: 2 }}>
                <Typography variant="caption" color="primary" fontWeight={600}>
                  {t('chat.streamingStatus')}: {streamSnapshot.state}
                </Typography>
                <ReActTimeline
                  steps={parseReActFramesFromEvents((streamSnapshot as unknown as { traceFrames?: unknown }).traceFrames)}
                />
                <Box sx={{ mt: 0.75 }}>
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>
                    {streamSnapshot.answerText || '...'}
                  </ReactMarkdown>
                </Box>
              </Paper>
            )}
            <div ref={timelineEndRef} />
          </Box>

          {/* Composer */}
          <Box sx={{ p: 2, borderTop: '1px solid', borderColor: 'divider', bgcolor: 'background.paper', position: 'relative' }}>
            <ScopeMentionPicker
              open={mentionTrigger.active}
              mode={mentionTrigger.mode}
              query={mentionTrigger.query}
              knowledgeBases={knowledgeBases}
              documents={documents}
              onSelect={handleSelectMention}
            />
            <Stack direction="row" spacing={1.25} alignItems="flex-end">
              <TextField
                fullWidth
                multiline
                maxRows={5}
                placeholder={t('chat.composerPlaceholder')}
                value={composerText}
                onChange={(e) => {
                  setComposerText(e.target.value);
                  setCursorPos(e.target.selectionStart ?? e.target.value.length);
                }}
                onKeyDown={(e) => {
                  if (e.key === 'Enter' && !e.shiftKey && !mentionTrigger.active) {
                    e.preventDefault();
                    void runPromptTurn(composerText);
                  }
                }}
              />
              {messages.some((m) => m.role === 'user') && !streaming && (
                <Tooltip title={t('chat.regenerate')}>
                  <IconButton onClick={handleRegenerateLast} color="default">
                    <RefreshIcon />
                  </IconButton>
                </Tooltip>
              )}
              {streaming ? (
                <Button
                  variant="contained"
                  color="error"
                  startIcon={<StopIcon />}
                  onClick={() => void handleStopStreaming()}
                >
                  {t('chat.stopGenerating')}
                </Button>
              ) : (
                <Button
                  variant="contained"
                  endIcon={<SendIcon />}
                  disabled={!composerText.trim() || !selectedKbId}
                  onClick={() => void runPromptTurn(composerText)}
                >
                  {t('chat.send')}
                </Button>
              )}
            </Stack>
          </Box>
        </Box>

        <CitationGraphDrawer
          open={drawerOpen}
          onClose={() => setDrawerOpen(false)}
          kbId={selectedKbId || null}
          citations={drawerCitations}
          graphEntities={drawerEntities}
        />
      </Box>

      {/* Rename Session Dialog */}
      <Dialog open={Boolean(renameTarget)} onClose={() => setRenameTarget(null)} maxWidth="xs" fullWidth>
        <DialogTitle>{t('chat.renameSession')}</DialogTitle>
        <DialogContent>
          <TextField
            autoFocus
            fullWidth
            margin="dense"
            label={t('chat.sessionTitleLabel')}
            value={renameDraft}
            onChange={(e) => setRenameDraft(e.target.value)}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setRenameTarget(null)}>{t('models.action.cancel')}</Button>
          <Button variant="contained" onClick={() => void handleConfirmRename()}>
            {t('chat.saveTitle')}
          </Button>
        </DialogActions>
      </Dialog>
    </Box>
  );
};

export default ChatWorkbenchPage;
