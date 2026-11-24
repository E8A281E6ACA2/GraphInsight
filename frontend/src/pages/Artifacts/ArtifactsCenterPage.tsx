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
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  DeleteOutline as DeleteIcon,
  Edit as EditIcon,
  Lock as SandboxIcon,
  Refresh as RefreshIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  createArtifact,
  deleteArtifact,
  listArtifacts,
  updateArtifact,
} from '../../services/stage21WorkspaceService';
import {
  buildArtifactSandboxAttrs,
  sanitizeArtifactPreviewSummary,
  type GeneratedArtifactItem,
} from '../../services/stage21WorkspaceUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const ARTIFACT_TYPES = ['html', 'svg', 'mermaid', 'markdown', 'json'] as const;

export default function ArtifactsCenterPage() {
  const [items, setItems] = useState<GeneratedArtifactItem[]>([]);
  const [typeFilter, setTypeFilter] = useState<string>('');
  const [selectedUid, setSelectedUid] = useState<string>('');
  const [viewTab, setViewTab] = useState<'preview' | 'source'>('preview');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingUid, setEditingUid] = useState<string | undefined>(undefined);
  const [titleInput, setTitleInput] = useState('');
  const [typeInput, setTypeInput] = useState<string>('html');
  const [contentInput, setContentInput] = useState('');

  const loadList = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list = await listArtifacts(typeFilter ? { artifact_type: typeFilter } : undefined);
      setItems(list);
      setSelectedUid((prev) => {
        if (prev && list.some((a) => a.artifact_uid === prev)) return prev;
        return list[0]?.artifact_uid || '';
      });
    } catch (err) {
      setError(getErrorMessage(err, '加载产物列表失败'));
    } finally {
      setLoading(false);
    }
  }, [typeFilter]);

  useEffect(() => {
    void loadList();
  }, [loadList]);

  const selected = useMemo(
    () => items.find((a) => a.artifact_uid === selectedUid) || items[0] || null,
    [items, selectedUid]
  );

  const sandboxAttrs = useMemo(() => buildArtifactSandboxAttrs(selected), [selected]);

  const previewHtmlDoc = useMemo(() => {
    if (!selected) return '';
    if (selected.artifact_type === 'html' || selected.artifact_type === 'svg') {
      return selected.content_text;
    }
    const escaped = (selected.content_text || '')
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;');
    return `<!doctype html><html><body style="font-family:sans-serif;padding:16px;margin:0;"><pre style="white-space:pre-wrap;">${escaped}</pre></body></html>`;
  }, [selected]);

  const openCreate = () => {
    setEditingUid(undefined);
    setTitleInput('');
    setTypeInput('html');
    setContentInput('<section style="padding:16px;color:#0F5132;"><h2>GraphInsight 沙箱产物示例</h2><p>静态 HTML 预览完全隔离。</p></section>');
    setDialogOpen(true);
  };

  const openEdit = (item: GeneratedArtifactItem) => {
    setEditingUid(item.artifact_uid);
    setTitleInput(item.title);
    setTypeInput(item.artifact_type);
    setContentInput(item.content_text);
    setDialogOpen(true);
  };

  const handleSave = async () => {
    setSaving(true);
    setError(null);
    try {
      const saved = editingUid
        ? await updateArtifact(editingUid, { title: titleInput.trim(), content_text: contentInput })
        : await createArtifact({
            title: titleInput.trim(),
            artifact_type: typeInput,
            content_text: contentInput,
          });
      setDialogOpen(false);
      await loadList();
      setSelectedUid(saved.artifact_uid);
      setNotice(editingUid ? `产物已更新至版本 v${saved.version}` : '新产物已创建');
    } catch (err) {
      setError(getErrorMessage(err, '保存产物失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (item: GeneratedArtifactItem) => {
    setError(null);
    try {
      await deleteArtifact(item.artifact_uid);
      await loadList();
      setNotice(`已删除产物「${item.title}」`);
    } catch (err) {
      setError(getErrorMessage(err, '删除产物失败'));
    }
  };

  return (
    <AdminLayout
      title="产物中心"
      subtitle="统一管理结构化图表与文档产物，所有渲染预览均运行于零权限隔离沙箱"
      actions={
        <Stack direction="row" spacing={1.5} alignItems="center">
          <FormControl size="small" sx={{ minWidth: 150 }}>
            <InputLabel>类型筛选</InputLabel>
            <Select
              label="类型筛选"
              value={typeFilter}
              onChange={(e) => setTypeFilter(String(e.target.value))}
            >
              <MenuItem value="">全部类型</MenuItem>
              {ARTIFACT_TYPES.map((t) => (
                <MenuItem key={t} value={t}>{t.toUpperCase()}</MenuItem>
              ))}
            </Select>
          </FormControl>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadList()} disabled={loading}>
            刷新
          </Button>
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={openCreate}
            sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
          >
            新建产物
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '320px 1fr' }, gap: 2 }}>
            <Card variant="outlined">
              <CardContent sx={{ p: 1.5 }}>
                <Typography variant="subtitle2" sx={{ px: 1, mb: 1 }}>
                  产物清单 ({items.length})
                </Typography>
                <Divider sx={{ mb: 1 }} />
                {items.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ p: 1.5 }}>
                    暂无产物，点击右上角「新建产物」开始创建。
                  </Typography>
                ) : (
                  <List dense disablePadding>
                    {items.map((art) => (
                      <ListItemButton
                        key={art.artifact_uid}
                        selected={selected?.artifact_uid === art.artifact_uid}
                        onClick={() => setSelectedUid(art.artifact_uid)}
                        sx={{ borderRadius: 1, mb: 0.5 }}
                      >
                        <ListItemText
                          primary={art.title}
                          secondary={`${art.artifact_type.toUpperCase()} · v${art.version} · ${sanitizeArtifactPreviewSummary(art.content_text, 48)}`}
                        />
                      </ListItemButton>
                    ))}
                  </List>
                )}
              </CardContent>
            </Card>

            <Card variant="outlined">
              <CardContent>
                {!selected ? (
                  <Typography variant="body2" color="text.secondary">
                    请在左侧选择一个产物进行安全预览或源码查看。
                  </Typography>
                ) : (
                  <Stack spacing={2}>
                    <Stack direction="row" justifyContent="space-between" alignItems="center" flexWrap="wrap" gap={1}>
                      <Stack direction="row" spacing={1} alignItems="center">
                        <Typography variant="h6">{selected.title}</Typography>
                        <Chip size="small" label={selected.artifact_type.toUpperCase()} sx={{ bgcolor: '#e8f5ee', color: '#0F5132' }} />
                        <Chip size="small" variant="outlined" label={`v${selected.version}`} />
                        <Chip size="small" icon={<SandboxIcon />} color="info" variant="outlined" label="零权限沙箱隔离" />
                      </Stack>
                      <Stack direction="row" spacing={1}>
                        <Button size="small" startIcon={<EditIcon />} onClick={() => openEdit(selected)}>
                          编辑版本
                        </Button>
                        <Button size="small" color="error" startIcon={<DeleteIcon />} onClick={() => void handleDelete(selected)}>
                          删除
                        </Button>
                      </Stack>
                    </Stack>

                    <Tabs value={viewTab} onChange={(_, val) => setViewTab(val)}>
                      <Tab value="preview" label="沙箱安全预览" />
                      <Tab value="source" label="原始内容源码" />
                    </Tabs>

                    {viewTab === 'preview' ? (
                      <Box sx={{ border: '1px solid #d7e2dd', borderRadius: 1.5, overflow: 'hidden', bgcolor: '#fff' }}>
                        <iframe
                          title={sandboxAttrs.title}
                          sandbox=""
                          referrerPolicy={sandboxAttrs.referrerPolicy}
                          srcDoc={previewHtmlDoc}
                          style={{ width: '100%', minHeight: 420, border: 0, display: 'block' }}
                        />
                      </Box>
                    ) : (
                      <Box
                        component="pre"
                        sx={{
                          p: 2,
                          borderRadius: 1.5,
                          bgcolor: '#f8faf9',
                          border: '1px solid #e0e7e4',
                          overflowX: 'auto',
                          fontSize: '0.85rem',
                          m: 0,
                        }}
                      >
                        {selected.content_text}
                      </Box>
                    )}
                  </Stack>
                )}
              </CardContent>
            </Card>
          </Box>
        </Stack>
      </Container>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="md" fullWidth>
        <DialogTitle>{editingUid ? '编辑产物版本' : '新建产物'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField
              label="产物标题"
              value={titleInput}
              onChange={(e) => setTitleInput(e.target.value)}
              fullWidth
              size="small"
            />
            <FormControl size="small" fullWidth disabled={Boolean(editingUid)}>
              <InputLabel>产物格式</InputLabel>
              <Select
                label="产物格式"
                value={typeInput}
                onChange={(e) => setTypeInput(String(e.target.value))}
              >
                {ARTIFACT_TYPES.map((t) => (
                  <MenuItem key={t} value={t}>{t.toUpperCase()}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <TextField
              label="产物内容"
              value={contentInput}
              onChange={(e) => setContentInput(e.target.value)}
              fullWidth
              multiline
              minRows={10}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>取消</Button>
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            label="保存"
            loadingLabel="保存中..."
            onClick={() => void handleSave()}
            sx={{ bgcolor: '#0F5132' }}
          />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
