import React, { useCallback, useEffect, useMemo, useState } from 'react';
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
  Drawer,
  FormControl,
  FormControlLabel,
  IconButton,
  InputLabel,
  MenuItem,
  Paper,
  Select,
  Slider,
  Stack,
  Switch,
  Tab,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  Tabs,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add,
  AutoGraph,
  Close,
  DeleteOutline,
  DeleteSweep,
  Edit as EditIcon,
  ManageSearch as RecallIcon,
  Description,
  Preview,
  RestoreFromTrash,
  Save,
  Shield,
  ViewAgenda,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { useI18n } from '../../i18n';
import { jobsApi } from '../../services/adminService';
import {
  clearDocuments,
  deleteDocument,
  listDeletedDocuments,
  listDocuments,
  restoreDocument,
  type DeletedDocumentItem,
  type DocumentItem,
  type DocumentVerificationSnapshot,
} from '../../services/documents';
import {
  buildRetrievalProfileForIndexMode,
  createAdminKnowledgeBase,
  getAdminKnowledgeBaseDetail,
  getDocumentChunks,
  getKBPublications,
  previewChunksLive,
  resetDocumentChunkOverride,
  resolveKBIndexMode,
  runKbRecallTest,
  updateAdminKnowledgeBase,
  updateDocumentChunkOverride,
  updateKBParserProfile,
  type AdminKBRecord,
  type DocumentChunkItem,
  type DocumentChunksResponse,
  type KBIndexMode,
  type KBPublicationSummaryItem,
  type KBPublicationsSummary,
} from '../../services/kbGovernanceService';
import {
  buildParserProfilePayload,
  CHUNK_SIZE_MAX,
  CHUNK_SIZE_MIN,
  CHUNK_STRATEGIES,
  computeRecycleRemainingLabel,
  mapProjectionStatusBadge,
  parseParserProfileConfig,
  validatePreviewInput,
  type ChunkPreviewResult,
  type ChunkStrategy,
} from '../../services/kbGovernanceUtils';
import {
  ALLOWED_PARSER_ADAPTERS,
  buildMergedParserProfilePayload,
  EXTENSION_PARSER_DEFAULTS,
  parseParentChildAndParserConfig,
  validateParentChildAndParserConfig,
  type ParserAdapterName,
} from '../../services/stage18StudioUtils';
import {
  formatRecallScore,
  normalizeRecallHits,
  validateChunkOverrideInput,
  type RecallHitItem,
} from '../../services/stage26UxRecallUtils';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import { useGraphStore } from '../../store/graphStore';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { getErrorMessage } from '../../utils/errorMessage';

const CLEAR_CONFIRM_TEXT = 'CLEAR';

const DEFAULT_PREVIEW_SAMPLE = `# GraphInsight 知识图谱架构概览

GraphInsight 将文档分块版本（chunk_revisions）与 Neo4j 知识图谱、Milvus 向量索引进行代际发布绑定。

## 分块与增量发布

当用户调整切片策略（fixed / paragraph / markdown / regex）并触发重建任务后，系统生成新的不可变发布清单（publication_manifests），确保问答过程读取到版本一致的快照。

## 权限与安全治理

所有知识库文档、分块检查与会话消息严格遵循 tenant/project/kb RBAC 作用域与 Fail-Closed 认证校验。`;

function formatFileSize(size: number) {
  if (!Number.isFinite(size) || size <= 0) return '-';
  if (size < 1024) return `${size} B`;
  if (size < 1024 * 1024) return `${Math.round(size / 1024)} KB`;
  return `${(size / 1024 / 1024).toFixed(1)} MB`;
}

function formatDate(value?: number) {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '-';
  return date.toLocaleString('zh-CN');
}

function buildGraphSummary(graph?: { documents: number; chunks: number; relations: number; orphan_entities: number }) {
  if (!graph) return '';
  return `图谱清理：文档 ${graph.documents}，片段 ${graph.chunks}，关系 ${graph.relations}`;
}

function buildVerificationSummary(verification?: DocumentVerificationSnapshot) {
  if (!verification?.after) return '';
  const graph = verification.after.graph;
  if (!graph) {
    return `校验：当前文档 ${verification.after.active_documents}，回收站 ${verification.after.deleted_documents}`;
  }
  return `校验：当前文档 ${verification.after.active_documents}，图文档 ${graph.documents ?? 0}，图关系 ${graph.relations ?? 0}`;
}

const KnowledgeBasePage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useI18n();
  const storeKbId = useGraphStore((s) => s.activeKbId);
  const setStoreKbId = useGraphStore((s) => s.setActiveKbId);

  const [activeTab, setActiveTab] = useState(0);
  const [knowledgeBases, setKnowledgeBases] = useState<WorkspaceKnowledgeBase[]>([]);
  const [selectedKbId, setSelectedKbId] = useState<string>(storeKbId || '');
  const [currentKbDetail, setCurrentKbDetail] = useState<AdminKBRecord | null>(null);

  const [kbDialogMode, setKbDialogMode] = useState<'create' | 'edit' | null>(null);
  const [kbFormName, setKbFormName] = useState('');
  const [kbFormSlug, setKbFormSlug] = useState('');
  const [kbFormDesc, setKbFormDesc] = useState('');
  const [kbFormIndexMode, setKbFormIndexMode] = useState<KBIndexMode>('hybrid');
  const [kbDialogError, setKbDialogError] = useState('');
  const [savingKbMeta, setSavingKbMeta] = useState(false);

  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [deletedDocuments, setDeletedDocuments] = useState<DeletedDocumentItem[]>([]);
  const [pubSummary, setPubSummary] = useState<KBPublicationsSummary | null>(null);

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [restoringId, setRestoringId] = useState<string | null>(null);
  const [clearOpen, setClearOpen] = useState(false);
  const [clearConfirmText, setClearConfirmText] = useState('');
  const [clearing, setClearing] = useState(false);
  const [creatingBuildGraphJob, setCreatingBuildGraphJob] = useState(false);
  const [latestBuildGraphJobId, setLatestBuildGraphJobId] = useState<number | null>(null);
  const [clearPreview, setClearPreview] = useState<{
    candidate_files?: number;
    candidate_names_preview?: string[];
    graph?: { documents: number; chunks: number; relations: number; orphan_entities: number };
  } | null>(null);

  const [inspectorOpen, setInspectorOpen] = useState(false);
  const [inspectorDoc, setInspectorDoc] = useState<DocumentItem | null>(null);
  const [inspectorData, setInspectorData] = useState<DocumentChunksResponse | null>(null);
  const [inspectorLoading, setInspectorLoading] = useState(false);
  const [inspectorOffset, setInspectorOffset] = useState(0);

  const [editingChunkId, setEditingChunkId] = useState<string | null>(null);
  const [editChunkContent, setEditChunkContent] = useState('');
  const [editChunkEnabled, setEditChunkEnabled] = useState(true);
  const [editChunkHints, setEditChunkHints] = useState<string[]>([]);
  const [editHintDraft, setEditHintDraft] = useState('');
  const [savingChunkId, setSavingChunkId] = useState<string | null>(null);

  const [recallQuery, setRecallQuery] = useState('');
  const [recallTopK, setRecallTopK] = useState<number>(5);
  const [recallModes, setRecallModes] = useState<string[]>(['vector', 'keyword', 'graph']);
  const [recallLoading, setRecallLoading] = useState(false);
  const [recallHits, setRecallHits] = useState<RecallHitItem[]>([]);
  const [recallBestMode, setRecallBestMode] = useState<string>('');

  const [strategy, setStrategy] = useState<ChunkStrategy>('fixed');
  const [chunkSize, setChunkSize] = useState<number>(512);
  const [chunkOverlap, setChunkOverlap] = useState<number>(64);
  const [regexPattern, setRegexPattern] = useState<string>('');
  const [existingParserProfile, setExistingParserProfile] = useState<Record<string, unknown>>({});
  const [parentChildEnabled, setParentChildEnabled] = useState<boolean>(false);
  const [parentChunkSize, setParentChunkSize] = useState<number>(1200);
  const [childChunkSize, setChildChunkSize] = useState<number>(320);
  const [childOverlap, setChildOverlap] = useState<number>(64);
  const [defaultParser, setDefaultParser] = useState<ParserAdapterName>('native');
  const [extensionParsers, setExtensionParsers] = useState<Record<string, ParserAdapterName>>(() => ({ ...EXTENSION_PARSER_DEFAULTS }));
  const [sampleText, setSampleText] = useState<string>(DEFAULT_PREVIEW_SAMPLE);
  const [previewResult, setPreviewResult] = useState<ChunkPreviewResult | null>(null);
  const [previewLoading, setPreviewLoading] = useState(false);
  const [savingProfile, setSavingProfile] = useState(false);

  const totalSize = useMemo(
    () => documents.reduce((sum, item) => sum + Number(item.size || 0), 0),
    [documents]
  );

  const publicationByDocId = useMemo(() => {
    const map = new Map<string, KBPublicationSummaryItem>();
    for (const pub of pubSummary?.publications || []) {
      map.set(pub.doc_id, pub);
    }
    return map;
  }, [pubSummary]);

  const loadKbCatalog = useCallback(async () => {
    try {
      const kbs = await listWorkspaceKnowledgeBases();
      setKnowledgeBases(kbs);
      if (!selectedKbId && kbs.length > 0) {
        const nextKb = storeKbId || kbs[0].kb_id;
        setSelectedKbId(nextKb);
        setStoreKbId(nextKb);
      }
    } catch {
      // Keep fallback if catalog fails
    }
  }, [selectedKbId, setStoreKbId, storeKbId]);

  const loadData = useCallback(async (showSpinner = true) => {
    if (!selectedKbId) {
      setDocuments([]);
      setDeletedDocuments([]);
      setPubSummary(null);
      if (showSpinner) setLoading(false);
      return;
    }
    if (showSpinner) setLoading(true);
    setError('');
    try {
      if (useGraphStore.getState().activeKbId !== selectedKbId) {
        setStoreKbId(selectedKbId);
      }
      const [activeItems, deletedItems] = await Promise.all([
        listDocuments(),
        listDeletedDocuments(),
      ]);
      setDocuments(activeItems);
      setDeletedDocuments(deletedItems);

      if (selectedKbId) {
        const [pubRes, kbDetail] = await Promise.all([
          getKBPublications(selectedKbId).catch(() => null),
          getAdminKnowledgeBaseDetail(selectedKbId).catch(() => null),
        ]);
        setPubSummary(pubRes);
        setCurrentKbDetail(kbDetail);
        if (kbDetail?.parser_profile) {
          setExistingParserProfile({ ...kbDetail.parser_profile });
          const parsedCfg = parseParserProfileConfig(kbDetail.parser_profile);
          setStrategy(parsedCfg.strategy);
          setChunkSize(parsedCfg.chunkSize);
          setChunkOverlap(parsedCfg.chunkOverlap);
          setRegexPattern(parsedCfg.regexPattern || '');
          const pcCfg = parseParentChildAndParserConfig(kbDetail.parser_profile);
          setParentChildEnabled(pcCfg.parentChildEnabled);
          setParentChunkSize(pcCfg.parentChunkSize);
          setChildChunkSize(pcCfg.childChunkSize);
          setChildOverlap(pcCfg.childOverlap);
          setDefaultParser(pcCfg.defaultParser);
          setExtensionParsers(pcCfg.extensionParsers);
        }
      } else {
        setPubSummary(null);
        setCurrentKbDetail(null);
      }
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('kbGov.loadFailed')));
    } finally {
      if (showSpinner) setLoading(false);
    }
  }, [selectedKbId, setStoreKbId, t]);

  useEffect(() => {
    void loadKbCatalog();
  }, [loadKbCatalog]);

  useEffect(() => {
    void loadData();
  }, [loadData]);

  const currentIndexMode = useMemo(
    () => resolveKBIndexMode(currentKbDetail?.retrieval_profile),
    [currentKbDetail]
  );

  const indexModeLabel =
    currentIndexMode === 'graph_only'
      ? '仅知识图谱（Neo4j）'
      : currentIndexMode === 'vector_only'
        ? '仅向量检索（Milvus）'
        : '图谱 + 向量双引擎（Neo4j + Milvus）';

  const openCreateKbDialog = () => {
    setKbDialogError('');
    setKbFormName('');
    setKbFormSlug('');
    setKbFormDesc('');
    setKbFormIndexMode('hybrid');
    setKbDialogMode('create');
  };

  const openEditKbDialog = () => {
    if (!selectedKbId) return;
    const summary = knowledgeBases.find((item) => item.kb_id === selectedKbId);
    setKbDialogError('');
    setKbFormName(currentKbDetail?.name || summary?.name || selectedKbId);
    setKbFormSlug(currentKbDetail?.slug || '');
    setKbFormDesc(currentKbDetail?.description || '');
    setKbFormIndexMode(currentIndexMode);
    setKbDialogMode('edit');
  };

  const handleSaveKbDialog = async () => {
    const cleanName = kbFormName.trim();
    if (!cleanName || cleanName.length > 200) {
      setKbDialogError('知识库名称不能为空且不能超过 200 个字符');
      return;
    }
    if (kbFormSlug.trim().length > 100) {
      setKbDialogError('英文标识 Slug 不能超过 100 个字符');
      return;
    }
    setSavingKbMeta(true);
    setKbDialogError('');
    setError('');
    setMessage('');
    try {
      const retrievalProfile = {
        ...(kbDialogMode === 'edit' ? (currentKbDetail?.retrieval_profile || {}) : {}),
        ...buildRetrievalProfileForIndexMode(kbFormIndexMode),
      };
      if (kbDialogMode === 'create') {
        const activeMeta = knowledgeBases.find((item) => item.kb_id === selectedKbId);
        const created = await createAdminKnowledgeBase({
          tenant_id: currentKbDetail?.tenant_id || activeMeta?.tenant_id || 'default',
          project_id: currentKbDetail?.project_id || activeMeta?.project_id || 'default',
          name: cleanName,
          slug: kbFormSlug.trim() || undefined,
          description: kbFormDesc.trim() || undefined,
          retrieval_profile: retrievalProfile,
        });
        await loadKbCatalog();
        setSelectedKbId(created.id);
        setStoreKbId(created.id);
        setCurrentKbDetail(created);
        setKbDialogMode(null);
        setMessage(`已创建知识库「${created.name}」（${created.id}）`);
      } else if (kbDialogMode === 'edit' && selectedKbId) {
        const updated = await updateAdminKnowledgeBase(selectedKbId, {
          name: cleanName,
          slug: kbFormSlug.trim(),
          description: kbFormDesc.trim(),
          retrieval_profile: retrievalProfile,
        });
        setCurrentKbDetail(updated);
        await Promise.all([loadKbCatalog(), loadData(false)]);
        setKbDialogMode(null);
        setMessage(`已更新知识库「${updated.name}」`);
      }
    } catch (err: unknown) {
      setKbDialogError(getErrorMessage(err, '保存知识库失败'));
    } finally {
      setSavingKbMeta(false);
    }
  };

  const startEditingChunk = (chunk: DocumentChunkItem) => {
    setEditingChunkId(chunk.chunk_id);
    setEditChunkContent(chunk.content || '');
    setEditChunkEnabled(chunk.is_enabled !== false);
    setEditChunkHints(Array.isArray(chunk.qa_hints) ? chunk.qa_hints : []);
    setEditHintDraft('');
  };

  const handleAddChunkHint = () => {
    const clean = editHintDraft.trim();
    if (!clean || editChunkHints.includes(clean)) return;
    setEditChunkHints((prev) => [...prev, clean]);
    setEditHintDraft('');
  };

  const handleSaveChunkOverride = async (chunkId: string) => {
    if (!selectedKbId || !inspectorDoc) return;
    setError('');
    setMessage('');
    const check = validateChunkOverrideInput({
      overrideContent: editChunkContent,
      isEnabled: editChunkEnabled,
      qaHints: editChunkHints,
    });
    if (!check.valid) {
      setError(check.error || '分块微调内容校验失败');
      return;
    }
    setSavingChunkId(chunkId);
    try {
      await updateDocumentChunkOverride(selectedKbId, inspectorDoc.id, chunkId, {
        override_content: editChunkContent,
        is_enabled: editChunkEnabled,
        qa_hints: check.normalizedHints,
      });
      setMessage(`分块 ${chunkId} 覆盖配置已保存`);
      setEditingChunkId(null);
      await openChunkInspector(inspectorDoc, inspectorOffset);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '保存分块覆盖失败'));
    } finally {
      setSavingChunkId(null);
    }
  };

  const handleResetChunkOverride = async (chunkId: string) => {
    if (!selectedKbId || !inspectorDoc) return;
    setError('');
    setMessage('');
    setSavingChunkId(chunkId);
    try {
      await resetDocumentChunkOverride(selectedKbId, inspectorDoc.id, chunkId);
      setMessage(`分块 ${chunkId} 已恢复原始解析内容`);
      if (editingChunkId === chunkId) {
        setEditingChunkId(null);
      }
      await openChunkInspector(inspectorDoc, inspectorOffset);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '恢复分块原文失败'));
    } finally {
      setSavingChunkId(null);
    }
  };

  const handleToggleRecallMode = (mode: string) => {
    setRecallModes((prev) => {
      if (prev.includes(mode)) {
        return prev.length > 1 ? prev.filter((m) => m !== mode) : prev;
      }
      return [...prev, mode];
    });
  };

  const handleRunRecallTest = async () => {
    if (!selectedKbId) {
      setError(t('kbGov.selectKbFirst'));
      return;
    }
    const q = recallQuery.trim();
    if (!q) {
      setError('请输入需要诊断的召回测试问题');
      return;
    }
    setError('');
    setRecallLoading(true);
    try {
      const resp = await runKbRecallTest(selectedKbId, q, recallTopK, recallModes);
      setRecallHits(normalizeRecallHits(resp));
      setRecallBestMode(resp?.summary?.best_mode || '');
    } catch (err: unknown) {
      setError(getErrorMessage(err, '在线召回测试执行失败'));
      setRecallHits([]);
    } finally {
      setRecallLoading(false);
    }
  };

  const openChunkInspector = async (doc: DocumentItem, nextOffset = 0) => {
    if (!selectedKbId) {
      setError(t('kbGov.selectKbFirst'));
      return;
    }
    setInspectorDoc(doc);
    setInspectorOpen(true);
    setInspectorLoading(true);
    setInspectorOffset(nextOffset);
    try {
      const res = await getDocumentChunks(doc.id, selectedKbId, nextOffset, 50);
      setInspectorData(res);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('kbGov.chunksLoadFailed')));
      setInspectorData(null);
    } finally {
      setInspectorLoading(false);
    }
  };

  const handleRunPreview = async () => {
    setError('');
    const check = validatePreviewInput(sampleText, {
      strategy,
      chunkSize,
      chunkOverlap,
      regexPattern,
    });
    if (!check.ok) {
      setError(check.error || t('kbGov.invalidPreviewInput'));
      return;
    }
    setPreviewLoading(true);
    try {
      const res = await previewChunksLive({
        text: sampleText,
        strategy,
        chunk_size: chunkSize,
        chunk_overlap: chunkOverlap,
        regex_pattern: strategy === 'regex' ? regexPattern.trim() : undefined,
      });
      setPreviewResult(res);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('kbGov.previewFailed')));
    } finally {
      setPreviewLoading(false);
    }
  };

  const handleSaveParserProfile = async () => {
    if (!selectedKbId) {
      setError(t('kbGov.selectKbFirst'));
      return;
    }
    const pcCheck = validateParentChildAndParserConfig({
      parentChildEnabled,
      parentChunkSize,
      childChunkSize,
      childOverlap,
      defaultParser,
      extensionParsers,
    });
    if (!pcCheck.ok) {
      setError(pcCheck.error || t('kbGov.invalidPreviewInput'));
      return;
    }
    setSavingProfile(true);
    setError('');
    setMessage('');
    try {
      const baseChunk = buildParserProfilePayload({
        strategy,
        chunkSize,
        chunkOverlap,
        regexPattern,
      });
      const payload = buildMergedParserProfilePayload(
        baseChunk,
        {
          parentChildEnabled,
          parentChunkSize,
          childChunkSize,
          childOverlap,
          defaultParser,
          extensionParsers,
        },
        existingParserProfile
      );
      await updateKBParserProfile(selectedKbId, payload);
      setExistingParserProfile(payload);
      setMessage(t('kbGov.profileSaved'));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('kbGov.profileSaveFailed')));
    } finally {
      setSavingProfile(false);
    }
  };

  const handleDeleteOne = async (item: DocumentItem) => {
    setDeletingId(item.id);
    setError('');
    setMessage('');
    try {
      const preview = await deleteDocument(item.id, {
        purgeGraph: true,
        softDelete: true,
        dryRun: true,
        verifyAfter: false,
      });
      const confirmed = window.confirm(
        [`确认软删除「${item.name}」？`, buildGraphSummary(preview.graph), '删除后可在回收站恢复。']
          .filter(Boolean)
          .join('\n')
      );
      if (!confirmed) return;
      const result = await deleteDocument(item.id, {
        purgeGraph: true,
        softDelete: true,
        dryRun: false,
        verifyAfter: true,
      });
      setMessage(
        [`已移入回收站：${item.name}`, buildGraphSummary(result.graph), buildVerificationSummary(result.verification)]
          .filter(Boolean)
          .join('。')
      );
      await loadData(false);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '文档删除失败'));
    } finally {
      setDeletingId(null);
    }
  };

  const handleRestore = async (item: DeletedDocumentItem) => {
    const confirmed = window.confirm(`确认恢复文档「${item.name}」？恢复后需要重新建图。`);
    if (!confirmed) return;
    setRestoringId(item.doc_id);
    setError('');
    setMessage('');
    try {
      const result = await restoreDocument(item.doc_id);
      setMessage(
        [`已恢复：${result.restored_name}`, buildVerificationSummary(result.verification), result.note]
          .filter(Boolean)
          .join('。')
      );
      await loadData(false);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '文档恢复失败'));
    } finally {
      setRestoringId(null);
    }
  };

  const openClearDialog = async () => {
    setClearOpen(true);
    setClearConfirmText('');
    setClearPreview(null);
    setError('');
    try {
      const preview = await clearDocuments({
        purgeGraph: true,
        softDelete: true,
        dryRun: true,
        verifyAfter: false,
      });
      setClearPreview(preview);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '清空预览失败'));
    }
  };

  const handleClearAll = async () => {
    setClearing(true);
    setError('');
    setMessage('');
    try {
      const result = await clearDocuments({
        purgeGraph: true,
        softDelete: true,
        dryRun: false,
        verifyAfter: true,
      });
      setMessage(
        [`已软删除 ${result.removed_files || 0} 个文档`, buildGraphSummary(result.graph), buildVerificationSummary(result.verification)]
          .filter(Boolean)
          .join('。')
      );
      setClearOpen(false);
      setClearConfirmText('');
      setClearPreview(null);
      await loadData(false);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '清空知识库失败'));
    } finally {
      setClearing(false);
    }
  };

  const handleCreateBuildGraphJob = async () => {
    setCreatingBuildGraphJob(true);
    setError('');
    setMessage('');
    try {
      const job = await jobsApi.createBuildGraph({
        payload: { source: 'admin_knowledge_base_page', force: false },
        max_retries: 3,
      });
      setLatestBuildGraphJobId(job.id);
      setMessage(`建图任务 #${job.id} 已创建，可在任务中心查看进度。`);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '创建建图任务失败'));
    } finally {
      setCreatingBuildGraphJob(false);
    }
  };

  const actionBar = (
    <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap alignItems="center">
      {knowledgeBases.length > 0 && (
        <FormControl size="small" sx={{ minWidth: 200 }}>
          <InputLabel id="kb-gov-selector-label">{t('kbGov.kbSelectLabel')}</InputLabel>
          <Select
            labelId="kb-gov-selector-label"
            label={t('kbGov.kbSelectLabel')}
            value={selectedKbId}
            onChange={(e) => {
              const next = String(e.target.value);
              setSelectedKbId(next);
              setStoreKbId(next);
            }}
          >
            {knowledgeBases.map((kb) => (
              <MenuItem key={kb.kb_id} value={kb.kb_id}>
                {kb.name} ({kb.kb_id})
              </MenuItem>
            ))}
          </Select>
        </FormControl>
      )}
      <Button variant="outlined" startIcon={<Add />} onClick={openCreateKbDialog}>
        新建知识库
      </Button>
      <Button
        variant="outlined"
        startIcon={<EditIcon />}
        disabled={!selectedKbId}
        onClick={openEditKbDialog}
      >
        编辑知识库
      </Button>
      <AdminLoadingButton
        variant="contained"
        startIcon={<AutoGraph />}
        loading={creatingBuildGraphJob}
        onClick={handleCreateBuildGraphJob}
        disabled={creatingBuildGraphJob || documents.length === 0}
        label={t('kbGov.action.buildGraph')}
        loadingLabel="创建中..."
      />
      <Button variant="outlined" onClick={() => navigate('/admin/jobs?job_type=build_graph')}>
        {t('kbGov.action.viewJobs')}
      </Button>
      <AdminRefreshButton onClick={() => void loadData()} loading={loading} />
    </Stack>
  );

  return (
    <AdminLayout title={t('kbGov.pageTitle')} subtitle={t('kbGov.pageSubtitle')} actions={actionBar}>
      <Container maxWidth="lg" sx={{ px: 0 }}>
        {error && (
          <Alert severity="error" sx={{ mb: 3 }} onClose={() => setError('')}>
            {error}
          </Alert>
        )}
        {message && (
          <Alert
            severity="success"
            sx={{ mb: 3 }}
            onClose={() => setMessage('')}
            action={
              latestBuildGraphJobId ? (
                <Button color="inherit" size="small" onClick={() => navigate('/admin/jobs?job_type=build_graph')}>
                  去任务中心
                </Button>
              ) : undefined
            }
          >
            {message}
          </Alert>
        )}

        <Stack direction={{ xs: 'column', md: 'row' }} spacing={2} sx={{ mb: 3 }}>
          <Card sx={{ flex: 1 }}>
            <CardContent>
              <Typography variant="body2" color="text.secondary">{t('kbGov.kpi.activeDocs')}</Typography>
              <Typography variant="h4">{documents.length}</Typography>
              <Typography variant="caption" color="text.secondary">{formatFileSize(totalSize)}</Typography>
            </CardContent>
          </Card>
          <Card sx={{ flex: 1 }}>
            <CardContent>
              <Typography variant="body2" color="text.secondary">{t('kbGov.kpi.publishedDocs')}</Typography>
              <Typography variant="h4">{pubSummary?.published_count ?? 0}</Typography>
              <Typography variant="caption" color="text.secondary">{t('kbGov.kpi.publishedHint')}</Typography>
            </CardContent>
          </Card>
          <Card sx={{ flex: 1 }}>
            <CardContent>
              <Typography variant="body2" color="text.secondary">{t('kbGov.kpi.pendingGc')}</Typography>
              <Typography variant="h4">{pubSummary?.pending_gc_count ?? 0}</Typography>
              <Typography variant="caption" color="text.secondary">{t('kbGov.kpi.pendingGcHint')}</Typography>
            </CardContent>
          </Card>
          <Card sx={{ flex: 1 }}>
            <CardContent>
              <Typography variant="body2" color="text.secondary">{t('kbGov.kpi.recycleBin')}</Typography>
              <Typography variant="h4">{deletedDocuments.length}</Typography>
              <Typography variant="caption" color="text.secondary">{t('kbGov.kpi.recycleHint')}</Typography>
            </CardContent>
          </Card>
        </Stack>

        <Paper sx={{ mb: 3 }}>
          <Tabs
            value={activeTab}
            onChange={(_e, val) => setActiveTab(val)}
            variant="scrollable"
            scrollButtons="auto"
          >
            <Tab label={t('kbGov.tab.activeAndChunks')} />
            <Tab label={t('kbGov.tab.chunkingStrategy')} />
            <Tab label={`${t('kbGov.tab.recycleBin')} (${deletedDocuments.length})`} />
            <Tab label={t('kbGov.tab.recallTest')} />
          </Tabs>
        </Paper>

        {activeTab === 0 && (
          <Card sx={{ mb: 3 }}>
            <CardContent>
              <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 2 }}>
                <Box>
                  <Typography variant="h6">{t('kbGov.tab.activeAndChunks')}</Typography>
                  <Typography variant="body2" color="text.secondary">
                    {t('kbGov.activeDocsSubtitle')}
                  </Typography>
                </Box>
                <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
                  <Chip
                    size="small"
                    color={currentIndexMode === 'hybrid' ? 'secondary' : 'default'}
                    variant="outlined"
                    label={indexModeLabel}
                  />
                  <Chip icon={<Shield />} color="primary" variant="outlined" label={t('kbGov.rbacBoundBadge')} />
                </Stack>
              </Stack>
              <Divider sx={{ mb: 2 }} />
              {loading ? (
                <LoadingState label="正在加载知识库" minHeight={260} />
              ) : documents.length === 0 ? (
                <Stack spacing={1.5} alignItems="center" sx={{ py: 5 }}>
                  <Typography color="text.secondary" textAlign="center">
                    {t('kbGov.emptyActiveDocs')}
                  </Typography>
                  <Button
                    variant="contained"
                    size="small"
                    onClick={() => navigate('/workspace')}
                  >
                    前往图谱工作台上传文档
                  </Button>
                </Stack>
              ) : (
                <TableContainer>
                  <Table>
                    <TableHead>
                      <TableRow>
                        <TableCell>{t('kbGov.col.document')}</TableCell>
                        <TableCell>{t('kbGov.col.format')}</TableCell>
                        <TableCell>{t('kbGov.col.size')}</TableCell>
                        <TableCell>{t('kbGov.col.publication')}</TableCell>
                        <TableCell>{t('kbGov.col.projections')}</TableCell>
                        <TableCell>{t('kbGov.col.updatedAt')}</TableCell>
                        <TableCell align="right">{t('kbGov.col.actions')}</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {documents.map((item) => {
                        const pub = publicationByDocId.get(item.id);
                        const graphBadge = mapProjectionStatusBadge(pub?.graph_status || 'pending');
                        const vecBadge = mapProjectionStatusBadge(pub?.vector_status || 'pending');
                        return (
                          <TableRow key={item.id} hover>
                            <TableCell>
                              <Stack direction="row" spacing={1} alignItems="center">
                                <Description fontSize="small" color="primary" />
                                <Typography variant="body2" title={item.name} noWrap sx={{ maxWidth: 320 }}>
                                  {item.name}
                                </Typography>
                              </Stack>
                            </TableCell>
                            <TableCell>
                              <Chip size="small" variant="outlined" label={item.ext.replace('.', '').toUpperCase() || '-'} />
                            </TableCell>
                            <TableCell>{formatFileSize(item.size)}</TableCell>
                            <TableCell>
                              {pub ? (
                                <Chip size="small" color="primary" label={`gen ${pub.current_generation}`} />
                              ) : (
                                <Chip size="small" variant="outlined" label={t('kbGov.unpublished')} />
                              )}
                            </TableCell>
                            <TableCell>
                              <Stack direction="row" spacing={0.5}>
                                <Chip size="small" color={graphBadge.color} label={`G:${graphBadge.label}`} />
                                <Chip size="small" color={vecBadge.color} label={`V:${vecBadge.label}`} />
                              </Stack>
                            </TableCell>
                            <TableCell>{formatDate(item.updated_at)}</TableCell>
                            <TableCell align="right">
                              <Stack direction="row" spacing={0.75} justifyContent="flex-end">
                                <Button
                                  size="small"
                                  variant="outlined"
                                  startIcon={<ViewAgenda fontSize="small" />}
                                  onClick={() => void openChunkInspector(item, 0)}
                                >
                                  {t('kbGov.action.viewChunks')}
                                </Button>
                                <AdminLoadingButton
                                  size="small"
                                  color="error"
                                  variant="text"
                                  startIcon={<DeleteOutline fontSize="small" />}
                                  loading={deletingId === item.id}
                                  disabled={deletingId === item.id}
                                  onClick={() => void handleDeleteOne(item)}
                                  label="软删除"
                                  loadingLabel="删除中..."
                                />
                              </Stack>
                            </TableCell>
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </Table>
                </TableContainer>
              )}
            </CardContent>
          </Card>
        )}

        {activeTab === 1 && (
          <Stack spacing={3}>
            <Card>
              <CardContent>
                <Typography variant="h6" gutterBottom>
                  {t('kbGov.tab.chunkingStrategy')}
                </Typography>
                <Typography variant="body2" color="text.secondary" sx={{ mb: 2.5 }}>
                  {t('kbGov.chunkingSubtitle')}
                </Typography>

                <Stack spacing={2.5}>
                  <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                    <FormControl size="small" sx={{ minWidth: 220 }}>
                      <InputLabel id="chunk-strategy-label">{t('kbGov.strategyLabel')}</InputLabel>
                      <Select
                        labelId="chunk-strategy-label"
                        label={t('kbGov.strategyLabel')}
                        value={strategy}
                        onChange={(e) => setStrategy(e.target.value as ChunkStrategy)}
                      >
                        {CHUNK_STRATEGIES.map((s) => (
                          <MenuItem key={s} value={s}>
                            {s.toUpperCase()}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>

                    {strategy === 'regex' && (
                      <TextField
                        size="small"
                        fullWidth
                        label={t('kbGov.regexLabel')}
                        placeholder="e.g. \n---+\n"
                        value={regexPattern}
                        onChange={(e) => setRegexPattern(e.target.value)}
                      />
                    )}
                  </Stack>

                  <Stack direction={{ xs: 'column', md: 'row' }} spacing={4}>
                    <Box sx={{ flex: 1 }}>
                      <Typography variant="body2" gutterBottom>
                        {t('kbGov.chunkSizeLabel')}: <strong>{chunkSize}</strong>
                      </Typography>
                      <Slider
                        value={chunkSize}
                        min={CHUNK_SIZE_MIN}
                        max={CHUNK_SIZE_MAX}
                        step={32}
                        onChange={(_e, v) => {
                          const nextSize = Number(v);
                          setChunkSize(nextSize);
                          if (chunkOverlap >= nextSize) {
                            setChunkOverlap(Math.max(0, nextSize - 32));
                          }
                        }}
                      />
                    </Box>

                    <Box sx={{ flex: 1 }}>
                      <Typography variant="body2" gutterBottom>
                        {t('kbGov.chunkOverlapLabel')}: <strong>{chunkOverlap}</strong>
                      </Typography>
                      <Slider
                        value={chunkOverlap}
                        min={0}
                        max={Math.max(0, chunkSize - 1)}
                        step={8}
                        onChange={(_e, v) => setChunkOverlap(Number(v))}
                      />
                    </Box>
                  </Stack>

                  <Divider />
                  <Box>
                    <Stack direction="row" justifyContent="space-between" alignItems="center" flexWrap="wrap" useFlexGap>
                      <Box>
                        <Typography variant="subtitle1" fontWeight={700}>
                          {t('kbGov.parentChildTitle')}
                        </Typography>
                        <Typography variant="caption" color="text.secondary">
                          {t('kbGov.parentChildSubtitle')}
                        </Typography>
                      </Box>
                      <FormControlLabel
                        control={
                          <Switch
                            checked={parentChildEnabled}
                            onChange={(e) => setParentChildEnabled(e.target.checked)}
                          />
                        }
                        label={t('kbGov.parentChildEnabled')}
                      />
                    </Stack>

                    {parentChildEnabled && (
                      <Stack direction={{ xs: 'column', md: 'row' }} spacing={2} sx={{ mt: 2 }}>
                        <TextField
                          size="small"
                          type="number"
                          label={t('kbGov.parentChunkSize')}
                          value={parentChunkSize}
                          onChange={(e) => setParentChunkSize(Number(e.target.value) || 1200)}
                          sx={{ minWidth: 180 }}
                        />
                        <TextField
                          size="small"
                          type="number"
                          label={t('kbGov.childChunkSize')}
                          value={childChunkSize}
                          onChange={(e) => setChildChunkSize(Number(e.target.value) || 320)}
                          sx={{ minWidth: 180 }}
                        />
                        <TextField
                          size="small"
                          type="number"
                          label={t('kbGov.childOverlap')}
                          value={childOverlap}
                          onChange={(e) => setChildOverlap(Number(e.target.value) || 0)}
                          sx={{ minWidth: 180 }}
                        />
                      </Stack>
                    )}
                  </Box>

                  <Divider />
                  <Box>
                    <Typography variant="subtitle1" fontWeight={700} gutterBottom>
                      {t('kbGov.parserRoutingTitle')}
                    </Typography>
                    <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                      <FormControl size="small" sx={{ minWidth: 160 }}>
                        <InputLabel>{t('kbGov.defaultParserLabel')}</InputLabel>
                        <Select
                          label={t('kbGov.defaultParserLabel')}
                          value={defaultParser}
                          onChange={(e) => setDefaultParser(e.target.value as ParserAdapterName)}
                        >
                          {ALLOWED_PARSER_ADAPTERS.map((ad) => (
                            <MenuItem key={ad} value={ad}>
                              {ad}
                            </MenuItem>
                          ))}
                        </Select>
                      </FormControl>
                      {Object.keys(EXTENSION_PARSER_DEFAULTS).map((ext) => (
                        <FormControl key={ext} size="small" sx={{ minWidth: 135 }}>
                          <InputLabel>{ext}</InputLabel>
                          <Select
                            label={ext}
                            value={extensionParsers[ext] || EXTENSION_PARSER_DEFAULTS[ext]}
                            onChange={(e) =>
                              setExtensionParsers((prev) => ({
                                ...prev,
                                [ext]: e.target.value as ParserAdapterName,
                              }))
                            }
                          >
                            {ALLOWED_PARSER_ADAPTERS.map((ad) => (
                              <MenuItem key={ad} value={ad}>
                                {ad}
                              </MenuItem>
                            ))}
                          </Select>
                        </FormControl>
                      ))}
                    </Stack>
                  </Box>

                  <TextField
                    multiline
                    minRows={5}
                    maxRows={12}
                    label={t('kbGov.sampleTextLabel')}
                    value={sampleText}
                    onChange={(e) => setSampleText(e.target.value)}
                  />

                  <Stack direction="row" spacing={1.5} flexWrap="wrap" useFlexGap>
                    <AdminLoadingButton
                      variant="contained"
                      startIcon={<Preview />}
                      loading={previewLoading}
                      onClick={() => void handleRunPreview()}
                      label={t('kbGov.action.previewChunks')}
                      loadingLabel={t('kbGov.action.previewing')}
                    />
                    <AdminLoadingButton
                      variant="outlined"
                      startIcon={<Save />}
                      loading={savingProfile}
                      disabled={!selectedKbId}
                      onClick={() => void handleSaveParserProfile()}
                      label={t('kbGov.action.saveProfile')}
                      loadingLabel={t('kbGov.action.savingProfile')}
                    />
                  </Stack>
                </Stack>
              </CardContent>
            </Card>

            {previewResult && (
              <Card>
                <CardContent>
                  <Stack direction="row" spacing={1.5} alignItems="center" sx={{ mb: 2 }}>
                    <Typography variant="h6">
                      {t('kbGov.previewOutputTitle')} ({previewResult.total_chunks})
                    </Typography>
                    <Chip size="small" label={previewResult.strategy.toUpperCase()} color="primary" />
                    <Chip size="small" label={`size ${previewResult.chunk_size}`} variant="outlined" />
                    <Chip size="small" label={`overlap ${previewResult.chunk_overlap}`} variant="outlined" />
                  </Stack>
                  <Stack spacing={1.5}>
                    {previewResult.chunks.map((chunk) => (
                      <Paper key={chunk.index} variant="outlined" sx={{ p: 1.5, borderRadius: 2 }}>
                        <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 0.75 }} flexWrap="wrap" useFlexGap>
                          <Chip size="small" color="primary" label={`#${chunk.index + 1}`} />
                          <Chip size="small" variant="outlined" label={`${chunk.char_count} chars`} />
                          <Chip size="small" variant="outlined" label={`runes ${chunk.start_rune}..${chunk.end_rune}`} />
                          {chunk.overlap_chars > 0 && (
                            <Chip size="small" color="secondary" label={`overlap ${chunk.overlap_chars}`} />
                          )}
                        </Stack>
                        <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', fontFamily: 'monospace' }}>
                          {chunk.text}
                        </Typography>
                      </Paper>
                    ))}
                  </Stack>
                </CardContent>
              </Card>
            )}
          </Stack>
        )}

        {activeTab === 2 && (
          <Stack spacing={3}>
            <Card>
              <CardContent>
                <Typography variant="h6">{t('kbGov.tab.recycleBin')}</Typography>
                <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                  软删除文档在保留期内可恢复。恢复后需要重新建图才能重新参与图谱问答。
                </Typography>

                {loading ? (
                  <LoadingState label="正在加载回收站" minHeight={220} />
                ) : deletedDocuments.length === 0 ? (
                  <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
                    回收站为空。
                  </Typography>
                ) : (
                  <TableContainer>
                    <Table>
                      <TableHead>
                        <TableRow>
                          <TableCell>文档</TableCell>
                          <TableCell>大小</TableCell>
                          <TableCell>删除时间</TableCell>
                          <TableCell>剩余保留期</TableCell>
                          <TableCell align="right">操作</TableCell>
                        </TableRow>
                      </TableHead>
                      <TableBody>
                        {deletedDocuments.map((item) => (
                          <TableRow key={`${item.doc_id}-${item.deleted_at}`} hover>
                            <TableCell>
                              <Typography variant="body2" title={item.name} noWrap sx={{ maxWidth: 420 }}>
                                {item.name}
                              </Typography>
                              <Typography variant="caption" color="text.secondary">
                                {item.operator || 'system'}
                              </Typography>
                            </TableCell>
                            <TableCell>{formatFileSize(item.size)}</TableCell>
                            <TableCell>{formatDate(item.deleted_at)}</TableCell>
                            <TableCell>
                              <Chip
                                size="small"
                                color="warning"
                                variant="outlined"
                                label={computeRecycleRemainingLabel(item.remaining_ms)}
                              />
                            </TableCell>
                            <TableCell align="right">
                              <AdminLoadingButton
                                size="small"
                                variant="outlined"
                                startIcon={<RestoreFromTrash fontSize="small" />}
                                loading={restoringId === item.doc_id}
                                disabled={restoringId === item.doc_id}
                                onClick={() => void handleRestore(item)}
                                label="恢复"
                                loadingLabel="恢复中..."
                              />
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </TableContainer>
                )}
              </CardContent>
            </Card>

            <Card>
              <CardContent>
                <Stack direction={{ xs: 'column', md: 'row' }} spacing={2} alignItems={{ xs: 'stretch', md: 'center' }} justifyContent="space-between">
                  <Box>
                    <Typography variant="h6" color="error">危险操作</Typography>
                    <Typography variant="body2" color="text.secondary">
                      清空知识库会软删除当前文档并清理文档图谱。适合管理员做环境重置、测试数据清理或重大版本重建前处理。
                    </Typography>
                  </Box>
                  <AdminLoadingButton
                    color="error"
                    variant="contained"
                    startIcon={<DeleteSweep />}
                    onClick={() => void openClearDialog()}
                    disabled={documents.length === 0}
                    label="清空当前知识库"
                  />
                </Stack>
              </CardContent>
            </Card>
          </Stack>
        )}

        {activeTab === 3 && (
          <Stack spacing={3}>
            <Card>
              <CardContent>
                <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" alignItems={{ xs: 'flex-start', sm: 'center' }} spacing={1} sx={{ mb: 2 }}>
                  <Box>
                    <Typography variant="h6">{t('kbGov.tab.recallTest')}</Typography>
                    <Typography variant="body2" color="text.secondary">
                      调用检索诊断引擎实时对比 Vector / BM25 / Graph / Rerank 多路召回得分。
                    </Typography>
                  </Box>
                  {recallBestMode && <Chip size="small" color="primary" label={`推荐通道: ${recallBestMode}`} />}
                </Stack>

                <Stack spacing={2}>
                  <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
                    <TextField
                      fullWidth
                      size="small"
                      label="测试问题 / 检索词"
                      placeholder="输入用于验证召回效果的问题，例如：知识库隔离策略是如何实现的？"
                      value={recallQuery}
                      onChange={(e) => setRecallQuery(e.target.value)}
                    />
                    <FormControl size="small" sx={{ minWidth: 120 }}>
                      <InputLabel id="recall-topk-label">Top K</InputLabel>
                      <Select
                        labelId="recall-topk-label"
                        label="Top K"
                        value={recallTopK}
                        onChange={(e) => setRecallTopK(Number(e.target.value))}
                      >
                        {[3, 5, 10, 20].map((k) => (
                          <MenuItem key={k} value={k}>
                            Top {k}
                          </MenuItem>
                        ))}
                      </Select>
                    </FormControl>
                  </Stack>

                  <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                    <Typography variant="body2" color="text.secondary">检索通道:</Typography>
                    {[
                      { id: 'vector', label: 'Vector 语义' },
                      { id: 'keyword', label: 'BM25 关键词' },
                      { id: 'graph', label: 'Graph 图谱' },
                    ].map((ch) => (
                      <Chip
                        key={ch.id}
                        label={ch.label}
                        color={recallModes.includes(ch.id) ? 'primary' : 'default'}
                        variant={recallModes.includes(ch.id) ? 'filled' : 'outlined'}
                        onClick={() => handleToggleRecallMode(ch.id)}
                      />
                    ))}
                    <Box sx={{ flex: 1 }} />
                    <AdminLoadingButton
                      variant="contained"
                      startIcon={<RecallIcon />}
                      loading={recallLoading}
                      onClick={() => void handleRunRecallTest()}
                      label="执行召回测试"
                      loadingLabel="检索诊断中..."
                    />
                  </Stack>
                </Stack>
              </CardContent>
            </Card>

            <Card>
              <CardContent>
                <Typography variant="subtitle1" fontWeight={700} sx={{ mb: 1.5 }}>
                  命中证据详情 ({recallHits.length})
                </Typography>
                {recallHits.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ py: 3, textAlign: 'center' }}>
                    尚未运行测试或当前检索无命中分块。
                  </Typography>
                ) : (
                  <Stack spacing={1.5}>
                    {recallHits.map((hit, idx) => (
                      <Paper key={hit.key} variant="outlined" sx={{ p: 2, borderRadius: 2 }}>
                        <Stack direction={{ xs: 'column', sm: 'row' }} justifyContent="space-between" spacing={1} sx={{ mb: 1 }}>
                          <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
                            <Chip size="small" color="primary" label={`#${idx + 1}`} />
                            <Typography variant="subtitle2" fontWeight={700}>{hit.docName}</Typography>
                            <Chip size="small" variant="outlined" label={hit.chunkId} />
                            {hit.modes.map((m) => (
                              <Chip key={m} size="small" label={m} />
                            ))}
                          </Stack>
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            <Chip size="small" color="success" variant="outlined" label={`Final: ${formatRecallScore(hit.finalScore)}`} />
                            <Chip size="small" variant="outlined" label={`Vector: ${formatRecallScore(hit.vectorScore)}`} />
                            <Chip size="small" variant="outlined" label={`BM25: ${formatRecallScore(hit.bm25Score)}`} />
                            <Chip size="small" variant="outlined" label={`Graph: ${formatRecallScore(hit.graphScore)}`} />
                            <Chip size="small" variant="outlined" label={`Rerank: ${formatRecallScore(hit.rerankScore)}`} />
                          </Stack>
                        </Stack>
                        <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap', color: 'text.primary' }}>
                          {hit.content || '(空分块正文)'}
                        </Typography>
                      </Paper>
                    ))}
                  </Stack>
                )}
              </CardContent>
            </Card>
          </Stack>
        )}
      </Container>

      <Drawer
        anchor="right"
        open={inspectorOpen}
        onClose={() => setInspectorOpen(false)}
        sx={{ '& .MuiDrawer-paper': { width: { xs: '100%', sm: 520 }, p: 2.5 } }}
      >
        <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 1.5 }}>
          <Box sx={{ minWidth: 0 }}>
            <Typography variant="h6" noWrap>
              {t('kbGov.inspectorTitle')}
            </Typography>
            <Typography variant="caption" color="text.secondary" noWrap>
              {inspectorDoc?.name} ({inspectorDoc?.id})
            </Typography>
          </Box>
          <IconButton onClick={() => setInspectorOpen(false)}>
            <Close />
          </IconButton>
        </Stack>

        {inspectorData?.publication && (
          <Alert severity="info" sx={{ mb: 2 }}>
            Generation #{inspectorData.publication.generation} · Manifest {inspectorData.publication.manifest_id} ·
            Graph: {inspectorData.publication.graph_status} · Vector: {inspectorData.publication.vector_status}
          </Alert>
        )}

        {inspectorLoading ? (
          <LoadingState label="加载文档分块..." minHeight={240} />
        ) : !inspectorData || inspectorData.chunks.length === 0 ? (
          <Typography variant="body2" color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
            {t('kbGov.noChunksFound')}
          </Typography>
        ) : (
          <Stack spacing={1.5} sx={{ flex: 1, overflowY: 'auto' }}>
            <Typography variant="caption" color="text.secondary">
              Total: {inspectorData.total} (offset {inspectorOffset})
            </Typography>
            {inspectorData.chunks.map((chunk) => {
              const gBadge = mapProjectionStatusBadge(chunk.graph_status);
              const vBadge = mapProjectionStatusBadge(chunk.vector_status);
              const isEditing = editingChunkId === chunk.chunk_id;
              const isSaving = savingChunkId === chunk.chunk_id;
              const isDisabled = chunk.is_enabled === false;
              return (
                <Paper key={chunk.chunk_id} variant="outlined" sx={{ p: 1.5, borderRadius: 2, opacity: isDisabled && !isEditing ? 0.72 : 1 }}>
                  <Stack direction="row" spacing={0.75} alignItems="center" justifyContent="space-between" sx={{ mb: 0.75 }} flexWrap="wrap" useFlexGap>
                    <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
                      <Chip size="small" label={chunk.chunk_id} variant="outlined" />
                      <Chip size="small" color="primary" label={`rev ${chunk.content_revision}`} />
                      <Chip size="small" color={gBadge.color} label={`G:${gBadge.label}`} />
                      <Chip size="small" color={vBadge.color} label={`V:${vBadge.label}`} />
                      {chunk.has_override && (
                        <Chip size="small" color="info" label={t('kbGov.chunk.edited')} />
                      )}
                      {isDisabled && (
                        <Chip size="small" color="warning" label={t('kbGov.chunk.disabled')} />
                      )}
                    </Stack>
                    <Stack direction="row" spacing={0.5}>
                      <Button
                        size="small"
                        startIcon={<EditIcon fontSize="small" />}
                        onClick={() => (isEditing ? setEditingChunkId(null) : startEditingChunk(chunk))}
                      >
                        {isEditing ? '取消' : '微调'}
                      </Button>
                      {chunk.has_override && (
                        <Button
                          size="small"
                          color="warning"
                          disabled={isSaving}
                          onClick={() => void handleResetChunkOverride(chunk.chunk_id)}
                        >
                          {t('kbGov.chunk.resetOverride')}
                        </Button>
                      )}
                    </Stack>
                  </Stack>

                  {isEditing ? (
                    <Stack spacing={1.5} sx={{ mt: 1 }}>
                      <FormControlLabel
                        control={
                          <Switch
                            size="small"
                            checked={editChunkEnabled}
                            onChange={(e) => setEditChunkEnabled(e.target.checked)}
                          />
                        }
                        label={editChunkEnabled ? '参与问答召回（已启用）' : '暂停问答召回（已禁用）'}
                      />
                      <TextField
                        fullWidth
                        multiline
                        minRows={4}
                        maxRows={10}
                        size="small"
                        label="分块覆盖正文"
                        value={editChunkContent}
                        onChange={(e) => setEditChunkContent(e.target.value)}
                      />
                      <Box>
                        <Stack direction="row" spacing={1} sx={{ mb: 1 }}>
                          <TextField
                            fullWidth
                            size="small"
                            label="新增 QA 引导问题"
                            placeholder="例如：该切片如何处理权限越界？"
                            value={editHintDraft}
                            onChange={(e) => setEditHintDraft(e.target.value)}
                          />
                          <Button variant="outlined" size="small" onClick={handleAddChunkHint}>
                            添加
                          </Button>
                        </Stack>
                        {editChunkHints.length > 0 && (
                          <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
                            {editChunkHints.map((hint) => (
                              <Chip
                                key={hint}
                                size="small"
                                label={hint}
                                onDelete={() => setEditChunkHints((prev) => prev.filter((item) => item !== hint))}
                              />
                            ))}
                          </Stack>
                        )}
                      </Box>
                      <Stack direction="row" spacing={1}>
                        <AdminLoadingButton
                          size="small"
                          variant="contained"
                          startIcon={<Save fontSize="small" />}
                          loading={isSaving}
                          onClick={() => void handleSaveChunkOverride(chunk.chunk_id)}
                          label={t('kbGov.chunk.saveOverride')}
                          loadingLabel="保存中..."
                        />
                        {chunk.has_override && (
                          <Button
                            size="small"
                            color="warning"
                            variant="outlined"
                            disabled={isSaving}
                            onClick={() => void handleResetChunkOverride(chunk.chunk_id)}
                          >
                            {t('kbGov.chunk.resetOverride')}
                          </Button>
                        )}
                      </Stack>
                    </Stack>
                  ) : (
                    <>
                      <Typography variant="body2" sx={{ whiteSpace: 'pre-wrap' }}>
                        {chunk.content}
                      </Typography>
                      {Array.isArray(chunk.qa_hints) && chunk.qa_hints.length > 0 && (
                        <Stack direction="row" spacing={0.5} flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                          {chunk.qa_hints.map((hint) => (
                            <Chip key={hint} size="small" variant="outlined" label={`Q: ${hint}`} />
                          ))}
                        </Stack>
                      )}
                    </>
                  )}
                </Paper>
              );
            })}
            <Stack direction="row" justifyContent="space-between" sx={{ pt: 1 }}>
              <Button
                size="small"
                disabled={inspectorOffset <= 0}
                onClick={() => inspectorDoc && void openChunkInspector(inspectorDoc, Math.max(0, inspectorOffset - 50))}
              >
                Prev
              </Button>
              <Button
                size="small"
                disabled={inspectorOffset + inspectorData.chunks.length >= inspectorData.total}
                onClick={() => inspectorDoc && void openChunkInspector(inspectorDoc, inspectorOffset + 50)}
              >
                Next
              </Button>
            </Stack>
          </Stack>
        )}
      </Drawer>

      <Dialog open={clearOpen} onClose={() => setClearOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>确认清空当前知识库？</DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            所有当前文档将进入回收站并清理图谱关联数据。请输入 <strong>{CLEAR_CONFIRM_TEXT}</strong> 确认操作。
          </Typography>
          {clearPreview && (
            <Alert severity="warning" sx={{ mb: 2 }}>
              预计软删除文档数：{clearPreview.candidate_files ?? documents.length}
            </Alert>
          )}
          <TextField
            fullWidth
            size="small"
            value={clearConfirmText}
            onChange={(e) => setClearConfirmText(e.target.value)}
            placeholder={CLEAR_CONFIRM_TEXT}
          />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setClearOpen(false)}>取消</Button>
          <AdminLoadingButton
            color="error"
            variant="contained"
            disabled={clearConfirmText.trim() !== CLEAR_CONFIRM_TEXT || clearing}
            loading={clearing}
            onClick={() => void handleClearAll()}
            label="确认清空"
            loadingLabel="清空中..."
          />
        </DialogActions>
      </Dialog>

      <Dialog
        open={kbDialogMode !== null}
        onClose={() => {
          if (!savingKbMeta) setKbDialogMode(null);
        }}
        maxWidth="sm"
        fullWidth
      >
        <DialogTitle>{kbDialogMode === 'create' ? '新建知识库' : '编辑知识库配置'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ pt: 1 }}>
            {kbDialogError && <Alert severity="error">{kbDialogError}</Alert>}
            <TextField
              autoFocus
              required
              fullWidth
              size="small"
              label="知识库名称"
              placeholder="例如：传统农耕器具研究库"
              value={kbFormName}
              onChange={(e) => setKbFormName(e.target.value)}
            />
            <TextField
              fullWidth
              size="small"
              label="英文标识 Slug（选填）"
              placeholder="例如：agri-tools-kb"
              value={kbFormSlug}
              onChange={(e) => setKbFormSlug(e.target.value)}
            />
            <TextField
              fullWidth
              size="small"
              multiline
              minRows={2}
              label="知识库说明（选填）"
              value={kbFormDesc}
              onChange={(e) => setKbFormDesc(e.target.value)}
            />
            <TextField
              select
              fullWidth
              size="small"
              label="底层索引引擎模式"
              value={kbFormIndexMode}
              onChange={(e) => setKbFormIndexMode(e.target.value as KBIndexMode)}
              helperText="每个知识库统一管理文档、切片及检索策略：支持 Neo4j 知识图谱与 Milvus 向量库双投影隔离，也可按库限定单引擎模式。"
            >
              <MenuItem value="hybrid">图谱 + 向量混合双引擎（Neo4j + Milvus，默认推荐）</MenuItem>
              <MenuItem value="graph_only">仅知识图谱（Neo4j 实体/关系/事件图谱）</MenuItem>
              <MenuItem value="vector_only">仅向量检索（Milvus 语义切片召回）</MenuItem>
            </TextField>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button disabled={savingKbMeta} onClick={() => setKbDialogMode(null)}>
            取消
          </Button>
          <AdminLoadingButton
            variant="contained"
            loading={savingKbMeta}
            disabled={savingKbMeta || !kbFormName.trim()}
            onClick={() => void handleSaveKbDialog()}
            label={kbDialogMode === 'create' ? '创建知识库' : '保存修改'}
            loadingLabel="保存中..."
          />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
};

export default KnowledgeBasePage;
