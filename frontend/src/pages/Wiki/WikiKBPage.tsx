import { useCallback, useEffect, useMemo, useState } from 'react';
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
  InputLabel,
  List,
  ListItemButton,
  ListItemText,
  MenuItem,
  Select,
  Stack,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  AutoStories as WikiIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Refresh as RefreshIcon,
  Sync as CompileIcon,
  WarningAmber as StaleIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import {
  compileWikiSnapshot,
  deleteWikiPage,
  listWikiPages,
  upsertWikiPage,
} from '../../services/stage21WorkspaceService';
import {
  buildWikiCrossLinks,
  detectWikiStaleStatus,
  type WikiPageItem,
} from '../../services/stage21WorkspaceUtils';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { getErrorMessage } from '../../utils/errorMessage';

export default function WikiKBPage() {
  const [kbs, setKbs] = useState<WorkspaceKnowledgeBase[]>([]);
  const [selectedKbId, setSelectedKbId] = useState<string>('');
  const [pages, setPages] = useState<WikiPageItem[]>([]);
  const [selectedPageUid, setSelectedPageUid] = useState<string>('');
  const [snapshotId, setSnapshotId] = useState<string>('');
  const [loading, setLoading] = useState(false);
  const [compiling, setCompiling] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [editorOpen, setEditorOpen] = useState(false);
  const [editPageUid, setEditPageUid] = useState<string | undefined>(undefined);
  const [slugInput, setSlugInput] = useState('');
  const [titleInput, setTitleInput] = useState('');
  const [summaryInput, setSummaryInput] = useState('');
  const [contentInput, setContentInput] = useState('');

  useEffect(() => {
    let active = true;
    listWorkspaceKnowledgeBases()
      .then((list) => {
        if (!active) return;
        setKbs(list);
        if (list.length > 0 && !selectedKbId) {
          setSelectedKbId(list[0].kb_id);
        }
      })
      .catch((err) => {
        if (active) setError(getErrorMessage(err, '加载知识库列表失败'));
      });
    return () => {
      active = false;
    };
  }, [selectedKbId]);

  const loadPages = useCallback(async (kbId: string) => {
    if (!kbId) return;
    setLoading(true);
    setError(null);
    try {
      const res = await listWikiPages(kbId);
      setPages(res.items);
      setSnapshotId(res.read_snapshot_id || '');
      setSelectedPageUid((prev) => {
        if (prev && res.items.some((p) => p.page_uid === prev)) return prev;
        return res.items[0]?.page_uid || '';
      });
    } catch (err) {
      setError(getErrorMessage(err, '加载百科页面失败'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (selectedKbId) {
      void loadPages(selectedKbId);
    }
  }, [selectedKbId, loadPages]);

  const selectedPage = useMemo(
    () => pages.find((p) => p.page_uid === selectedPageUid) || pages[0] || null,
    [pages, selectedPageUid]
  );

  const staleMeta = useMemo(
    () => (selectedPage ? detectWikiStaleStatus(selectedPage) : null),
    [selectedPage]
  );

  const crossLinks = useMemo(
    () => (selectedPage ? buildWikiCrossLinks(selectedPage.content_md) : []),
    [selectedPage]
  );

  const handleCompile = async () => {
    if (!selectedKbId) return;
    setCompiling(true);
    setError(null);
    setNotice(null);
    try {
      const res = await compileWikiSnapshot(selectedKbId);
      setSnapshotId(res.read_snapshot_id || '');
      await loadPages(selectedKbId);
      setNotice(`已基于只读快照编译 ${res.items.length} 个百科词条`);
    } catch (err) {
      setError(getErrorMessage(err, '编译百科快照失败'));
    } finally {
      setCompiling(false);
    }
  };

  const openCreateDialog = () => {
    setEditPageUid(undefined);
    setSlugInput('');
    setTitleInput('');
    setSummaryInput('');
    setContentInput('# 新建词条\n\n使用 [[概念名称]] 添加概念互链。\n');
    setEditorOpen(true);
  };

  const openEditDialog = (page: WikiPageItem) => {
    setEditPageUid(page.page_uid);
    setSlugInput(page.slug);
    setTitleInput(page.title);
    setSummaryInput(page.summary);
    setContentInput(page.content_md);
    setEditorOpen(true);
  };

  const handleSavePage = async () => {
    if (!selectedKbId) return;
    setSaving(true);
    setError(null);
    try {
      const saved = await upsertWikiPage(selectedKbId, {
        page_uid: editPageUid,
        slug: slugInput.trim(),
        title: titleInput.trim(),
        summary: summaryInput.trim(),
        content_md: contentInput,
      });
      setEditorOpen(false);
      await loadPages(selectedKbId);
      setSelectedPageUid(saved.page_uid);
      setNotice('百科词条已保存');
    } catch (err) {
      setError(getErrorMessage(err, '保存百科词条失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleDeletePage = async (page: WikiPageItem) => {
    if (!selectedKbId) return;
    setError(null);
    try {
      await deleteWikiPage(selectedKbId, page.page_uid);
      await loadPages(selectedKbId);
      setNotice(`已移除词条「${page.title}」`);
    } catch (err) {
      setError(getErrorMessage(err, '删除词条失败'));
    }
  };

  return (
    <AdminLayout
      title="知识库百科"
      subtitle="按只读快照自动汇编知识结构，追踪源文档版本变化并维护概念互链"
      actions={
        <Stack direction="row" spacing={1.5} alignItems="center">
          <FormControl size="small" sx={{ minWidth: 210 }}>
            <InputLabel>目标知识库</InputLabel>
            <Select
              label="目标知识库"
              value={selectedKbId}
              onChange={(e) => setSelectedKbId(String(e.target.value))}
            >
              {kbs.map((kb) => (
                <MenuItem key={kb.kb_id} value={kb.kb_id}>
                  {kb.name || kb.kb_id}
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <Button
            variant="outlined"
            startIcon={<RefreshIcon />}
            onClick={() => void loadPages(selectedKbId)}
            disabled={!selectedKbId || loading}
          >
            刷新
          </Button>
          <AdminLoadingButton
            variant="contained"
            loading={compiling}
            label="汇编知识快照"
            loadingLabel="汇编中..."
            startIcon={<CompileIcon />}
            onClick={() => void handleCompile()}
            disabled={!selectedKbId}
            sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
          />
          <Button variant="outlined" startIcon={<AddIcon />} onClick={openCreateDialog} disabled={!selectedKbId}>
            新建词条
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}
          {snapshotId && (
            <Typography variant="caption" color="text.secondary">
              当前只读快照编号: {snapshotId}
            </Typography>
          )}

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '300px 1fr' }, gap: 2 }}>
            <Card variant="outlined">
              <CardContent sx={{ p: 1.5 }}>
                <Stack direction="row" alignItems="center" spacing={1} sx={{ mb: 1, px: 1 }}>
                  <WikiIcon fontSize="small" sx={{ color: '#0F5132' }} />
                  <Typography variant="subtitle2">百科目录 ({pages.length})</Typography>
                </Stack>
                <Divider sx={{ mb: 1 }} />
                {pages.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ p: 1.5 }}>
                    暂无百科页面，点击「汇编知识快照」即可从活跃文档生成。
                  </Typography>
                ) : (
                  <List dense disablePadding>
                    {pages.map((page) => {
                      const st = detectWikiStaleStatus(page);
                      return (
                        <ListItemButton
                          key={page.page_uid}
                          selected={selectedPage?.page_uid === page.page_uid}
                          onClick={() => setSelectedPageUid(page.page_uid)}
                          sx={{ borderRadius: 1, mb: 0.5 }}
                        >
                          <ListItemText
                            primary={page.title}
                            secondary={`v${page.version} · /${page.slug}`}
                          />
                          {st.isStale && (
                            <Tooltip title={st.reason}>
                              <Chip size="small" color="warning" icon={<StaleIcon />} label="待刷新" />
                            </Tooltip>
                          )}
                        </ListItemButton>
                      );
                    })}
                  </List>
                )}
              </CardContent>
            </Card>

            <Card variant="outlined">
              <CardContent>
                {!selectedPage ? (
                  <Typography variant="body2" color="text.secondary">
                    请在左侧选择或创建百科词条。
                  </Typography>
                ) : (
                  <Stack spacing={2}>
                    <Stack direction="row" justifyContent="space-between" alignItems="flex-start" flexWrap="wrap" gap={1}>
                      <Box>
                        <Stack direction="row" spacing={1} alignItems="center">
                          <Typography variant="h6">{selectedPage.title}</Typography>
                          {staleMeta && (
                            <Chip
                              size="small"
                              color={staleMeta.badgeTone}
                              label={staleMeta.badgeLabel}
                            />
                          )}
                          <Chip size="small" variant="outlined" label={`版本 v${selectedPage.version}`} />
                        </Stack>
                        <Typography variant="body2" color="text.secondary" sx={{ mt: 0.5 }}>
                          {selectedPage.summary || '暂无摘要'}
                        </Typography>
                      </Box>
                      <Stack direction="row" spacing={1}>
                        <Button size="small" startIcon={<EditIcon />} onClick={() => openEditDialog(selectedPage)}>
                          编辑
                        </Button>
                        <Button
                          size="small"
                          color="error"
                          startIcon={<DeleteIcon />}
                          onClick={() => void handleDeletePage(selectedPage)}
                        >
                          删除
                        </Button>
                      </Stack>
                    </Stack>

                    {staleMeta?.isStale && (
                      <Alert severity="warning">
                        源文档版本变化提示：{staleMeta.reason}。建议重新点击「汇编知识快照」以更新引用。
                      </Alert>
                    )}

                    {crossLinks.length > 0 && (
                      <Stack direction="row" spacing={1} flexWrap="wrap" alignItems="center">
                        <Typography variant="caption" color="text.secondary">
                          概念互链:
                        </Typography>
                        {crossLinks.map((link) => (
                          <Chip key={link} size="small" label={link} sx={{ bgcolor: '#e8f5ee', color: '#0F5132' }} />
                        ))}
                      </Stack>
                    )}

                    <Box
                      component="pre"
                      sx={{
                        p: 2,
                        borderRadius: 1.5,
                        bgcolor: '#f8faf9',
                        border: '1px solid #e0e7e4',
                        whiteSpace: 'pre-wrap',
                        fontFamily: 'inherit',
                        fontSize: '0.92rem',
                        lineHeight: 1.65,
                        m: 0,
                      }}
                    >
                      {selectedPage.content_md}
                    </Box>

                    <Divider />
                    <Box>
                      <Typography variant="subtitle2" sx={{ mb: 1 }}>
                        来源文档引文 ({selectedPage.citations?.length || 0})
                      </Typography>
                      {selectedPage.citations && selectedPage.citations.length > 0 ? (
                        <Stack direction="row" spacing={1} flexWrap="wrap">
                          {selectedPage.citations.map((cite) => (
                            <Chip
                              key={cite.doc_id}
                              size="small"
                              variant="outlined"
                              label={`${cite.title || cite.doc_id} (epoch=${selectedPage.source_epochs?.[cite.doc_id] ?? 0})`}
                            />
                          ))}
                        </Stack>
                      ) : (
                        <Typography variant="caption" color="text.secondary">
                          当前页暂无活跃引用文档。
                        </Typography>
                      )}
                    </Box>
                  </Stack>
                )}
              </CardContent>
            </Card>
          </Box>
        </Stack>
      </Container>

      <Dialog open={editorOpen} onClose={() => setEditorOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editPageUid ? '编辑百科词条' : '新建百科词条'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField
              label="词条标识 (Slug)"
              value={slugInput}
              onChange={(e) => setSlugInput(e.target.value)}
              disabled={Boolean(editPageUid)}
              fullWidth
              size="small"
            />
            <TextField
              label="词条标题"
              value={titleInput}
              onChange={(e) => setTitleInput(e.target.value)}
              fullWidth
              size="small"
            />
            <TextField
              label="摘要"
              value={summaryInput}
              onChange={(e) => setSummaryInput(e.target.value)}
              fullWidth
              size="small"
            />
            <TextField
              label="Markdown 正文"
              value={contentInput}
              onChange={(e) => setContentInput(e.target.value)}
              fullWidth
              multiline
              minRows={8}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setEditorOpen(false)}>取消</Button>
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            label="保存词条"
            loadingLabel="保存中..."
            onClick={() => void handleSavePage()}
            sx={{ bgcolor: '#0F5132' }}
          />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
