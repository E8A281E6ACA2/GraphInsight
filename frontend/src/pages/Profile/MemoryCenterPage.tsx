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
  FormControl,
  FormControlLabel,
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Switch,
  Tab,
  Tabs,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  Archive as ArchiveIcon,
  CheckCircleOutline as ApproveIcon,
  DeleteOutline as DeleteIcon,
  Download as ExportIcon,
  Edit as EditIcon,
  Lock as PrivacyIcon,
  Refresh as RefreshIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import {
  approveUserMemory,
  archiveUserMemory,
  createUserMemory,
  deleteUserMemory,
  exportUserMemoriesBundle,
  listUserMemories,
  updateUserMemory,
} from '../../services/stage22CollaborationService';
import {
  buildMemoryExportFilename,
  getMemoryStatusMeta,
  groupMemoriesByCategory,
  type UserMemoryItem,
} from '../../services/stage22CollaborationUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const CATEGORY_LABELS: Record<string, string> = {
  preference: '交互偏好',
  fact: '个人事实',
  project_context: '项目上下文',
  workflow: '常用流程',
};

export default function MemoryCenterPage() {
  const [memories, setMemories] = useState<UserMemoryItem[]>([]);
  const [statusTab, setStatusTab] = useState<string>('all');
  const [categoryFilter, setCategoryFilter] = useState<string>('');
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingUid, setEditingUid] = useState<string | undefined>(undefined);
  const [titleInput, setTitleInput] = useState('');
  const [categoryInput, setCategoryInput] = useState('preference');
  const [contentInput, setContentInput] = useState('');
  const [confidenceInput, setConfidenceInput] = useState(85);
  const [autoApproveInput, setAutoApproveInput] = useState(true);

  const loadMemories = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const list = await listUserMemories({
        status: statusTab === 'all' ? undefined : statusTab,
        category: categoryFilter || undefined,
      });
      setMemories(list);
    } catch (err) {
      setError(getErrorMessage(err, '加载个人记忆失败'));
    } finally {
      setLoading(false);
    }
  }, [statusTab, categoryFilter]);

  useEffect(() => {
    void loadMemories();
  }, [loadMemories]);

  const categoryCounts = useMemo(() => groupMemoriesByCategory(memories), [memories]);

  const openCreate = () => {
    setEditingUid(undefined);
    setTitleInput('');
    setCategoryInput('preference');
    setContentInput('');
    setConfidenceInput(85);
    setAutoApproveInput(true);
    setDialogOpen(true);
  };

  const openEdit = (mem: UserMemoryItem) => {
    setEditingUid(mem.memory_uid);
    setTitleInput(mem.title);
    setCategoryInput(mem.category);
    setContentInput(mem.content);
    setConfidenceInput(mem.confidence);
    setDialogOpen(true);
  };

  const handleSave = async () => {
    if (!titleInput.trim() || !contentInput.trim()) {
      setError('请填写记忆标题与内容');
      return;
    }
    setSaving(true);
    setError(null);
    try {
      if (editingUid) {
        await updateUserMemory(editingUid, {
          category: categoryInput,
          title: titleInput.trim(),
          content: contentInput.trim(),
          confidence: confidenceInput,
        });
        setNotice('已更新记忆条目');
      } else {
        await createUserMemory({
          category: categoryInput,
          title: titleInput.trim(),
          content: contentInput.trim(),
          confidence: confidenceInput,
          auto_approve: autoApproveInput,
        });
        setNotice('已保存个人记忆');
      }
      setDialogOpen(false);
      await loadMemories();
    } catch (err) {
      setError(getErrorMessage(err, '保存记忆失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleApprove = async (uid: string) => {
    setError(null);
    try {
      await approveUserMemory(uid);
      setNotice('记忆条目已审核启用');
      await loadMemories();
    } catch (err) {
      setError(getErrorMessage(err, '启用失败'));
    }
  };

  const handleArchive = async (uid: string) => {
    setError(null);
    try {
      await archiveUserMemory(uid);
      setNotice('记忆条目已归档');
      await loadMemories();
    } catch (err) {
      setError(getErrorMessage(err, '归档失败'));
    }
  };

  const handleDelete = async (uid: string) => {
    setError(null);
    try {
      await deleteUserMemory(uid);
      setNotice('已删除记忆条目');
      await loadMemories();
    } catch (err) {
      setError(getErrorMessage(err, '删除失败'));
    }
  };

  const handleExport = async () => {
    setError(null);
    try {
      const blob = await exportUserMemoriesBundle();
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = buildMemoryExportFilename();
      a.click();
      URL.revokeObjectURL(url);
      setNotice('已导出个人记忆备份文件');
    } catch (err) {
      setError(getErrorMessage(err, '导出记忆失败'));
    }
  };

  return (
    <AdminLayout
      title="记忆中心"
      subtitle="管理跨会话长期记忆，所有记忆严格归属于个人账号并支持审核、归档与导出"
      actions={
        <Stack direction="row" spacing={1} alignItems="center" flexWrap="wrap" useFlexGap>
          <FormControl size="small" sx={{ minWidth: 140 }}>
            <InputLabel>分类筛选</InputLabel>
            <Select label="分类筛选" value={categoryFilter} onChange={(e) => setCategoryFilter(String(e.target.value))}>
              <MenuItem value="">全部分类</MenuItem>
              {Object.entries(CATEGORY_LABELS).map(([k, label]) => (
                <MenuItem key={k} value={k}>
                  {label} ({categoryCounts[k]?.length ?? 0})
                </MenuItem>
              ))}
            </Select>
          </FormControl>
          <Button size="small" variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadMemories()} disabled={loading}>
            刷新
          </Button>
          <Button size="small" variant="outlined" startIcon={<ExportIcon />} onClick={() => void handleExport()}>
            导出 JSON
          </Button>
          <Button size="small" variant="contained" startIcon={<AddIcon />} onClick={openCreate} sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}>
            新建记忆
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2}>
          <Alert severity="info" icon={<PrivacyIcon />}>
            隐私隔离声明：个人长期记忆仅归属于当前登录账号，绝不会跨协作空间或向其他成员共享。待审核条目在您确认启用前不会注入对话上下文。
          </Alert>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}
          <Tabs value={statusTab} onChange={(_, val) => setStatusTab(val)}>
            <Tab value="all" label="全部" />
            <Tab value="pending_review" label="待审核" />
            <Tab value="active" label="已启用" />
            <Tab value="archived" label="已归档" />
          </Tabs>
          {memories.length === 0 ? (
            <Card variant="outlined"><CardContent><Typography variant="body2" color="text.secondary">当前筛选条件下暂无记忆条目。</Typography></CardContent></Card>
          ) : (
            <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: 'repeat(2, 1fr)' }, gap: 2 }}>
              {memories.map((mem) => {
                const stMeta = getMemoryStatusMeta(mem.status);
                return (
                  <Card key={mem.memory_uid} variant="outlined">
                    <CardContent>
                      <Stack spacing={1.5}>
                        <Stack direction="row" justifyContent="space-between" alignItems="center">
                          <Stack direction="row" spacing={1} alignItems="center">
                            <Typography variant="subtitle1" fontWeight={600}>{mem.title}</Typography>
                            <Chip size="small" color={stMeta.color} label={stMeta.label} />
                          </Stack>
                          <Chip size="small" variant="outlined" label={CATEGORY_LABELS[mem.category] || mem.category} />
                        </Stack>
                        <Typography variant="body2" color="text.secondary">{mem.content}</Typography>
                        <Stack direction="row" justifyContent="space-between" alignItems="center">
                          <Typography variant="caption" color="text.secondary">置信度 {mem.confidence}% · 来源 {mem.source}</Typography>
                          <Stack direction="row" spacing={0.5}>
                            {mem.status === 'pending_review' && (
                              <Button size="small" color="success" startIcon={<ApproveIcon />} onClick={() => void handleApprove(mem.memory_uid)}>启用</Button>
                            )}
                            {mem.status !== 'archived' && (
                              <Button size="small" startIcon={<ArchiveIcon />} onClick={() => void handleArchive(mem.memory_uid)}>归档</Button>
                            )}
                            <Button size="small" startIcon={<EditIcon />} onClick={() => openEdit(mem)}>编辑</Button>
                            <Button size="small" color="error" startIcon={<DeleteIcon />} onClick={() => void handleDelete(mem.memory_uid)}>删除</Button>
                          </Stack>
                        </Stack>
                      </Stack>
                    </CardContent>
                  </Card>
                );
              })}
            </Box>
          )}
        </Stack>
      </Container>
      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>{editingUid ? '编辑个人记忆' : '新建个人记忆'}</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <FormControl size="small" fullWidth>
              <InputLabel>记忆分类</InputLabel>
              <Select label="记忆分类" value={categoryInput} onChange={(e) => setCategoryInput(String(e.target.value))}>
                {Object.entries(CATEGORY_LABELS).map(([k, label]) => <MenuItem key={k} value={k}>{label}</MenuItem>)}
              </Select>
            </FormControl>
            <TextField label="标题" value={titleInput} onChange={(e) => setTitleInput(e.target.value)} size="small" fullWidth />
            <TextField label="记忆内容" value={contentInput} onChange={(e) => setContentInput(e.target.value)} multiline minRows={4} fullWidth />
            <TextField label="置信度 (0-100)" type="number" value={confidenceInput} onChange={(e) => setConfidenceInput(Math.max(0, Math.min(100, Number(e.target.value) || 0)))} size="small" fullWidth />
            {!editingUid && (
              <FormControlLabel control={<Switch checked={autoApproveInput} onChange={(e) => setAutoApproveInput(e.target.checked)} />} label="创建后立即启用注入" />
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>取消</Button>
          <AdminLoadingButton variant="contained" loading={saving} label="保存" loadingLabel="保存中..." onClick={() => void handleSave()} sx={{ bgcolor: '#0F5132' }} />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
