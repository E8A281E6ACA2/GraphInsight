import { useCallback, useEffect, useState } from 'react';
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
  InputLabel,
  MenuItem,
  Select,
  Stack,
  Switch,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  CheckCircleOutline as ApproveIcon,
  DeleteOutline as DeleteIcon,
  HighlightOff as RejectIcon,
  PlayArrow as TriggerIcon,
  Refresh as RefreshIcon,
  Schedule as ScheduleIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import {
  createAutomation,
  deleteAutomation,
  listAutomationRuns,
  listAutomations,
  listPendingApprovalRuns,
  resolveAutomationRunApproval,
  triggerAutomation,
} from '../../services/stage21WorkspaceService';
import {
  formatAutomationStatusMeta,
  validateAutomationForm,
  type AIAutomationItem,
  type AutomationRunItem,
} from '../../services/stage21WorkspaceUtils';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { getErrorMessage } from '../../utils/errorMessage';

export default function AutomationsPage() {
  const [kbs, setKbs] = useState<WorkspaceKnowledgeBase[]>([]);
  const [automations, setAutomations] = useState<AIAutomationItem[]>([]);
  const [pendingRuns, setPendingRuns] = useState<AutomationRunItem[]>([]);
  const [selectedAuto, setSelectedAuto] = useState<AIAutomationItem | null>(null);
  const [runs, setRuns] = useState<AutomationRunItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [nameInput, setNameInput] = useState('');
  const [kbInput, setKbInput] = useState('');
  const [promptInput, setPromptInput] = useState('扫描最新文档并生成摘要');
  const [scheduleTypeInput, setScheduleTypeInput] = useState<'cron' | 'interval' | 'manual'>('cron');
  const [scheduleExprInput, setScheduleExprInput] = useState('0 9 * * *');
  const [hasWriteInput, setHasWriteInput] = useState(true);
  const [hitlInput, setHitlInput] = useState(true);

  const loadAll = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [kbList, autoList, pendingList] = await Promise.all([
        listWorkspaceKnowledgeBases(),
        listAutomations(),
        listPendingApprovalRuns(),
      ]);
      setKbs(kbList);
      setAutomations(autoList);
      setPendingRuns(pendingList);
      if (kbList.length > 0 && !kbInput) {
        setKbInput(kbList[0].kb_id);
      }
      if (autoList.length > 0) {
        const target = selectedAuto && autoList.find((a) => a.automation_uid === selectedAuto.automation_uid)
          ? selectedAuto
          : autoList[0];
        setSelectedAuto(target);
        const autoRuns = await listAutomationRuns(target.automation_uid, target.kb_id);
        setRuns(autoRuns);
      } else {
        setSelectedAuto(null);
        setRuns([]);
      }
    } catch (err) {
      setError(getErrorMessage(err, '加载自动化任务失败'));
    } finally {
      setLoading(false);
    }
  }, [kbInput, selectedAuto]);

  useEffect(() => {
    void loadAll();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const handleSelectAutomation = async (item: AIAutomationItem) => {
    setSelectedAuto(item);
    try {
      const autoRuns = await listAutomationRuns(item.automation_uid, item.kb_id);
      setRuns(autoRuns);
    } catch (err) {
      setError(getErrorMessage(err, '加载执行记录失败'));
    }
  };

  const handleCreate = async () => {
    const validationErr = validateAutomationForm({
      name: nameInput,
      kb_id: kbInput,
      prompt_template: promptInput,
      schedule_type: scheduleTypeInput,
      schedule_expr: scheduleExprInput,
    });
    if (validationErr) {
      setError(validationErr);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      await createAutomation({
        name: nameInput.trim(),
        kb_id: kbInput.trim(),
        prompt_template: promptInput.trim(),
        schedule_type: scheduleTypeInput,
        schedule_expr: scheduleTypeInput === 'manual' ? '' : scheduleExprInput.trim(),
        has_write_actions: hasWriteInput,
        requires_hitl_approval: hitlInput,
      });
      setCreateOpen(false);
      setNameInput('');
      await loadAll();
      setNotice('已创建自动化任务');
    } catch (err) {
      setError(getErrorMessage(err, '创建自动化任务失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleTrigger = async (item: AIAutomationItem) => {
    setError(null);
    setNotice(null);
    try {
      const res = await triggerAutomation(item.automation_uid, item.kb_id);
      const statusMeta = formatAutomationStatusMeta(res.run.status);
      setNotice(`已触发「${item.name}」: ${statusMeta.label} (epoch=${res.run.fencing_epoch})`);
      await loadAll();
    } catch (err) {
      setError(getErrorMessage(err, '触发自动化任务失败'));
    }
  };

  const handleResolveApproval = async (run: AutomationRunItem, approve: boolean) => {
    setError(null);
    try {
      await resolveAutomationRunApproval(run.run_uid, approve, run.kb_id, approve ? undefined : '人工审批驳回');
      setNotice(approve ? `已批准执行 ${run.run_uid}` : `已驳回执行 ${run.run_uid}`);
      await loadAll();
    } catch (err) {
      setError(getErrorMessage(err, '审批操作失败'));
    }
  };

  const handleDelete = async (item: AIAutomationItem) => {
    setError(null);
    try {
      await deleteAutomation(item.automation_uid, item.kb_id);
      setNotice(`已删除任务「${item.name}」`);
      await loadAll();
    } catch (err) {
      setError(getErrorMessage(err, '删除任务失败'));
    }
  };

  return (
    <AdminLayout
      title="AI 自动化"
      subtitle="配置定时巡检与知识梳理任务，支持租约隔离、只读冻结保护与人工审批收件箱"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadAll()} disabled={loading}>
            刷新
          </Button>
          <Button
            variant="contained"
            startIcon={<AddIcon />}
            onClick={() => setCreateOpen(true)}
            sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}
          >
            新建任务
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2.5}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}

          {/* Pending Human Approval Inbox */}
          <Card variant="outlined" sx={{ borderColor: pendingRuns.length > 0 ? '#f59e0b' : undefined }}>
            <CardContent>
              <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 1.5 }}>
                <Typography variant="subtitle1" fontWeight={600}>
                  待人工审批收件箱 ({pendingRuns.length})
                </Typography>
                <Chip size="small" color={pendingRuns.length > 0 ? 'warning' : 'default'} label={pendingRuns.length > 0 ? '需人工确认' : '暂无待审'} />
              </Stack>
              {pendingRuns.length === 0 ? (
                <Typography variant="body2" color="text.secondary">
                  当前没有等待人工确认的写操作执行记录。
                </Typography>
              ) : (
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>执行编号</TableCell>
                      <TableCell>知识库</TableCell>
                      <TableCell>Fencing Epoch</TableCell>
                      <TableCell>摘要</TableCell>
                      <TableCell align="right">审批</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {pendingRuns.map((run) => (
                      <TableRow key={run.run_uid}>
                        <TableCell>{run.run_uid}</TableCell>
                        <TableCell>{run.kb_id}</TableCell>
                        <TableCell>#{run.fencing_epoch}</TableCell>
                        <TableCell>{run.output_summary}</TableCell>
                        <TableCell align="right">
                          <Stack direction="row" spacing={1} justifyContent="flex-end">
                            <Button
                              size="small"
                              variant="contained"
                              color="success"
                              startIcon={<ApproveIcon />}
                              onClick={() => void handleResolveApproval(run, true)}
                            >
                              批准
                            </Button>
                            <Button
                              size="small"
                              variant="outlined"
                              color="error"
                              startIcon={<RejectIcon />}
                              onClick={() => void handleResolveApproval(run, false)}
                            >
                              驳回
                            </Button>
                          </Stack>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>

          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', lg: '1.1fr 0.9fr' }, gap: 2 }}>
            <Card variant="outlined">
              <CardContent>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1.5 }}>
                  <ScheduleIcon fontSize="small" sx={{ color: '#0F5132' }} />
                  <Typography variant="subtitle1" fontWeight={600}>
                    任务列表 ({automations.length})
                  </Typography>
                </Stack>
                <Divider sx={{ mb: 1 }} />
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>任务名称</TableCell>
                      <TableCell>调度策略</TableCell>
                      <TableCell>安全门禁</TableCell>
                      <TableCell>租约代际</TableCell>
                      <TableCell align="right">操作</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {automations.map((auto) => (
                      <TableRow
                        key={auto.automation_uid}
                        hover
                        selected={selectedAuto?.automation_uid === auto.automation_uid}
                        onClick={() => void handleSelectAutomation(auto)}
                        sx={{ cursor: 'pointer' }}
                      >
                        <TableCell>
                          <Typography variant="body2" fontWeight={500}>{auto.name}</Typography>
                          <Typography variant="caption" color="text.secondary">{auto.kb_id}</Typography>
                        </TableCell>
                        <TableCell>{auto.schedule_type} {auto.schedule_expr}</TableCell>
                        <TableCell>
                          <Chip
                            size="small"
                            color={auto.requires_hitl_approval ? 'warning' : 'default'}
                            label={auto.requires_hitl_approval ? 'HITL 审批' : '自动放行'}
                          />
                        </TableCell>
                        <TableCell>epoch {auto.lease_epoch}</TableCell>
                        <TableCell align="right" onClick={(e) => e.stopPropagation()}>
                          <Stack direction="row" spacing={0.5} justifyContent="flex-end">
                            <Button
                              size="small"
                              startIcon={<TriggerIcon />}
                              onClick={() => void handleTrigger(auto)}
                              sx={{ color: '#0F5132' }}
                            >
                              触发
                            </Button>
                            <Button
                              size="small"
                              color="error"
                              startIcon={<DeleteIcon />}
                              onClick={() => void handleDelete(auto)}
                            >
                              删除
                            </Button>
                          </Stack>
                        </TableCell>
                      </TableRow>
                    ))}
                    {automations.length === 0 && (
                      <TableRow>
                        <TableCell colSpan={5} align="center">
                          <Typography variant="body2" color="text.secondary" sx={{ py: 2 }}>
                            暂无自动化任务
                          </Typography>
                        </TableCell>
                      </TableRow>
                    )}
                  </TableBody>
                </Table>
              </CardContent>
            </Card>

            <Card variant="outlined">
              <CardContent>
                <Typography variant="subtitle1" fontWeight={600} sx={{ mb: 1.5 }}>
                  执行历史 {selectedAuto ? `· ${selectedAuto.name}` : ''}
                </Typography>
                <Divider sx={{ mb: 1 }} />
                {runs.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ py: 2 }}>
                    暂无执行记录，可在左侧点击「触发」立即运行。
                  </Typography>
                ) : (
                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>状态</TableCell>
                        <TableCell>Epoch / 快照</TableCell>
                        <TableCell>来源</TableCell>
                        <TableCell>摘要</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {runs.map((run) => {
                        const meta = formatAutomationStatusMeta(run.status);
                        return (
                          <TableRow key={run.run_uid}>
                            <TableCell>
                              <Chip size="small" color={meta.color} label={meta.label} />
                            </TableCell>
                            <TableCell>
                              <Typography variant="caption" display="block">epoch #{run.fencing_epoch}</Typography>
                              {run.read_snapshot_id && (
                                <Typography variant="caption" color="text.secondary">{run.read_snapshot_id}</Typography>
                              )}
                            </TableCell>
                            <TableCell>{run.trigger_source}</TableCell>
                            <TableCell>{run.output_summary || run.error_message || '-'}</TableCell>
                          </TableRow>
                        );
                      })}
                    </TableBody>
                  </Table>
                )}
              </CardContent>
            </Card>
          </Box>
        </Stack>
      </Container>

      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>新建自动化任务</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField label="任务名称" value={nameInput} onChange={(e) => setNameInput(e.target.value)} size="small" fullWidth />
            <FormControl size="small" fullWidth>
              <InputLabel>目标知识库</InputLabel>
              <Select label="目标知识库" value={kbInput} onChange={(e) => setKbInput(String(e.target.value))}>
                {kbs.map((kb) => (
                  <MenuItem key={kb.kb_id} value={kb.kb_id}>{kb.name || kb.kb_id}</MenuItem>
                ))}
              </Select>
            </FormControl>
            <FormControl size="small" fullWidth>
              <InputLabel>调度类型</InputLabel>
              <Select
                label="调度类型"
                value={scheduleTypeInput}
                onChange={(e) => setScheduleTypeInput(e.target.value as 'cron' | 'interval' | 'manual')}
              >
                <MenuItem value="cron">Cron 定时</MenuItem>
                <MenuItem value="interval">固定间隔</MenuItem>
                <MenuItem value="manual">仅手动触发</MenuItem>
              </Select>
            </FormControl>
            {scheduleTypeInput !== 'manual' && (
              <TextField
                label={scheduleTypeInput === 'cron' ? 'Cron 表达式' : '时间间隔 (如 30m)'}
                value={scheduleExprInput}
                onChange={(e) => setScheduleExprInput(e.target.value)}
                size="small"
                fullWidth
              />
            )}
            <TextField
              label="提示词模板"
              value={promptInput}
              onChange={(e) => setPromptInput(e.target.value)}
              multiline
              minRows={3}
              fullWidth
            />
            <FormControlLabel
              control={<Switch checked={hasWriteInput} onChange={(e) => setHasWriteInput(e.target.checked)} />}
              label="包含知识库写入操作"
            />
            <FormControlLabel
              control={<Switch checked={hitlInput} onChange={(e) => setHitlInput(e.target.checked)} />}
              label="执行写操作前需人工审批 (HITL)"
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateOpen(false)}>取消</Button>
          <AdminLoadingButton
            variant="contained"
            loading={saving}
            label="创建任务"
            loadingLabel="创建中..."
            onClick={() => void handleCreate()}
            sx={{ bgcolor: '#0F5132' }}
          />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
