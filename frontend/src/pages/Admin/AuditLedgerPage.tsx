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
  InputLabel,
  MenuItem,
  Pagination,
  Paper,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableContainer,
  TableHead,
  TableRow,
  TextField,
  Tooltip,
  Typography,
} from '@mui/material';
import {
  FactCheck,
  Replay,
  Shield,
  Tune,
  Visibility,
} from '@mui/icons-material';
import type { AxiosError } from 'axios';
import { useNavigate } from 'react-router-dom';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { useI18n } from '../../i18n';
import { auditOpsService } from '../../services/auditOpsService';
import {
  getAuditOutcomeChipColor,
  type AuditEventItem,
  type AuditSpillReplayResult,
  type AuditSpillStatus,
} from '../../services/auditOpsUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const AUDIT_ACTION_LABELS: Record<string, string> = {
  login: '管理员登录',
  logout: '退出登录',
  chat_session_created: '创建对话会话',
  chat_message_sent: '发送对话消息',
  authz_rejected: '权限校验拦截',
  branding_read_rejected: '品牌配置读取拦截',
  branding_updated: '更新品牌配置',
  license_read_rejected: '授权信息读取拦截',
  license_activated: '激活商业授权',
  parser_engine_read_rejected: '解析引擎读取拦截',
  parser_engine_created: '新增解析引擎',
  parser_engine_updated: '更新解析引擎',
  parser_engine_deleted: '删除解析引擎',
  document_uploaded: '上传文档',
  document_deleted: '删除文档',
  document_restored: '恢复文档',
  kb_created: '创建知识库',
  kb_updated: '更新知识库',
  chunk_override_updated: '更新单切片覆写',
  chunk_override_deleted: '重置单切片覆写',
};

const AUDIT_OUTCOME_LABELS: Record<string, string> = {
  success: '成功',
  rejected: '已拦截',
  error: '异常',
};

const AUDIT_ERROR_CODE_LABELS: Record<string, string> = {
  UNAUTHORIZED: '未登录或令牌失效',
  FORBIDDEN: '权限不足',
};

const AUDIT_SCOPE_LABELS: Record<string, string> = {
  global: '全局',
  kb: '知识库',
  tenant: '租户',
};

const AUDIT_DELIVERY_LABELS: Record<string, string> = {
  independent_tx: '独立事务',
  spill: '溢出缓冲',
  inline_tx: '同步事务',
};

function formatAuditAction(action: string): string {
  return AUDIT_ACTION_LABELS[action] || action;
}

function formatAuditOutcome(outcome: string, errorCode?: string | null): string {
  const base = AUDIT_OUTCOME_LABELS[outcome] || outcome;
  if (!errorCode) return base;
  const errLabel = AUDIT_ERROR_CODE_LABELS[errorCode] || errorCode;
  return `${base} (${errLabel})`;
}

const AuditLedgerPage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useI18n();

  const [items, setItems] = useState<AuditEventItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const pageSize = 20;

  const [traceIdFilter, setTraceIdFilter] = useState('');
  const [actionFilter, setActionFilter] = useState('');
  const [outcomeFilter, setOutcomeFilter] = useState('');
  const [kbIdFilter, setKbIdFilter] = useState('');

  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');

  const [spillStatus, setSpillStatus] = useState<AuditSpillStatus | null>(null);
  const [spillDenied, setSpillDenied] = useState(false);
  const [replaying, setReplaying] = useState(false);
  const [replaySummary, setReplaySummary] = useState<AuditSpillReplayResult | null>(null);

  const [detailTarget, setDetailTarget] = useState<AuditEventItem | null>(null);

  const loadEventsAndSpill = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const listRes = await auditOpsService.listAuditEvents({
        trace_id: traceIdFilter,
        action: actionFilter,
        outcome: outcomeFilter,
        kb_id: kbIdFilter,
        page,
        page_size: pageSize,
      });
      setItems(listRes.items || []);
      setTotal(listRes.total || 0);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('auditLedger.loadFailed')));
    } finally {
      setLoading(false);
    }

    try {
      const status = await auditOpsService.getAuditSpillStatus();
      setSpillStatus(status);
      setSpillDenied(false);
    } catch (err: unknown) {
      const axErr = err as AxiosError | undefined;
      if (axErr?.response?.status === 403) {
        // ADV-15A-04: Scoped administrators degrade gracefully on global spill status card.
        setSpillStatus(null);
        setSpillDenied(true);
      }
    }
  }, [actionFilter, kbIdFilter, outcomeFilter, page, t, traceIdFilter]);

  useEffect(() => {
    void loadEventsAndSpill();
  }, [loadEventsAndSpill]);

  const handleReplaySpill = async () => {
    setReplaying(true);
    setError('');
    setMessage('');
    try {
      const res = await auditOpsService.replayAuditSpill();
      setReplaySummary(res);
      setMessage(
        `${t('auditLedger.replaySuccess')} (replayed=${res.replayed_count}, duplicate=${res.duplicate_skipped}, torn=${res.torn_skipped}, remaining=${res.remaining_lines})`
      );
      await loadEventsAndSpill();
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('auditLedger.replayFailed')));
    } finally {
      setReplaying(false);
    }
  };

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  const actionBar = (
    <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
      <Button
        variant="outlined"
        size="small"
        startIcon={<Tune />}
        onClick={() => navigate('/admin/ops')}
      >
        {t('nav.item.ops')}
      </Button>
      <AdminRefreshButton onClick={() => void loadEventsAndSpill()} loading={loading} />
    </Stack>
  );

  return (
    <AdminLayout
      title={t('auditLedger.pageTitle')}
      subtitle={t('auditLedger.pageSubtitle')}
      actions={actionBar}
    >
      <Container maxWidth="lg" sx={{ px: 0 }}>
        {error && (
          <Alert severity="error" sx={{ mb: 2.5 }} onClose={() => setError('')}>
            {error}
          </Alert>
        )}
        {message && (
          <Alert severity="success" sx={{ mb: 2.5 }} onClose={() => setMessage('')}>
            {message}
          </Alert>
        )}

        {/* Durable Spill Observability Card */}
        <Card sx={{ mb: 3 }}>
          <CardContent>
            <Stack
              direction={{ xs: 'column', md: 'row' }}
              spacing={2}
              alignItems={{ xs: 'stretch', md: 'center' }}
              justifyContent="space-between"
            >
              <Box>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 0.5 }}>
                  <Shield color="primary" fontSize="small" />
                  <Typography variant="h6">{t('auditLedger.spillCardTitle')}</Typography>
                  {spillDenied && (
                    <Chip
                      size="small"
                      color="info"
                      variant="outlined"
                      label={t('auditLedger.spillScopedNotice')}
                    />
                  )}
                </Stack>
                {spillDenied ? (
                  <Typography variant="body2" color="text.secondary">
                    {t('auditLedger.spillScopedHint')}
                  </Typography>
                ) : spillStatus ? (
                  <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap sx={{ mt: 1 }}>
                    <Chip size="small" label={`Buffered: ${spillStatus.spill_buffered_count}`} />
                    <Chip size="small" color="success" label={`Replayed: ${spillStatus.spill_replayed_count}`} />
                    <Chip size="small" color={spillStatus.spill_pending_lines > 0 ? 'warning' : 'default'} label={`Pending: ${spillStatus.spill_pending_lines}`} />
                    <Chip size="small" color={spillStatus.quarantined_spill_lines_count > 0 ? 'warning' : 'default'} label={`Quarantined: ${spillStatus.quarantined_spill_lines_count}`} />
                    <Chip size="small" color={spillStatus.durability_gap_count > 0 ? 'error' : 'success'} label={`Gaps: ${spillStatus.durability_gap_count}`} />
                  </Stack>
                ) : (
                  <Typography variant="body2" color="text.secondary">
                    {t('auditLedger.spillLoading')}
                  </Typography>
                )}
                {replaySummary && (
                  <Typography variant="caption" color="primary" display="block" sx={{ mt: 1 }}>
                    Last replay: replayed={replaySummary.replayed_count}, duplicate_skipped={replaySummary.duplicate_skipped}, torn_skipped={replaySummary.torn_skipped}, remaining={replaySummary.remaining_lines}
                  </Typography>
                )}
              </Box>
              {!spillDenied && (
                <AdminLoadingButton
                  variant="contained"
                  startIcon={<Replay />}
                  loading={replaying}
                  disabled={replaying}
                  onClick={() => void handleReplaySpill()}
                  label={t('auditLedger.action.replaySpill')}
                  loadingLabel={t('auditLedger.action.replaying')}
                />
              )}
            </Stack>
          </CardContent>
        </Card>

        {/* Filters */}
        <Card sx={{ mb: 3 }}>
          <CardContent>
            <Stack direction={{ xs: 'column', md: 'row' }} spacing={1.5} alignItems={{ xs: 'stretch', md: 'center' }}>
              <TextField
                size="small"
                label="Trace ID"
                value={traceIdFilter}
                onChange={(e) => {
                  setTraceIdFilter(e.target.value);
                  setPage(1);
                }}
                sx={{ flex: 1 }}
              />
              <TextField
                size="small"
                label={t('auditLedger.filter.action')}
                value={actionFilter}
                onChange={(e) => {
                  setActionFilter(e.target.value);
                  setPage(1);
                }}
                sx={{ flex: 1 }}
              />
              <FormControl size="small" sx={{ minWidth: 160 }}>
                <InputLabel id="audit-outcome-filter-label">{t('auditLedger.filter.outcome')}</InputLabel>
                <Select
                  labelId="audit-outcome-filter-label"
                  label={t('auditLedger.filter.outcome')}
                  value={outcomeFilter}
                  onChange={(e) => {
                    setOutcomeFilter(String(e.target.value));
                    setPage(1);
                  }}
                >
                  <MenuItem value="">{t('auditLedger.filter.all')}</MenuItem>
                  <MenuItem value="success">成功 (success)</MenuItem>
                  <MenuItem value="rejected">已拦截 (rejected)</MenuItem>
                  <MenuItem value="error">异常 (error)</MenuItem>
                </Select>
              </FormControl>
              <TextField
                size="small"
                label="KB ID"
                value={kbIdFilter}
                onChange={(e) => {
                  setKbIdFilter(e.target.value);
                  setPage(1);
                }}
                sx={{ minWidth: 180 }}
              />
              <Button
                variant="outlined"
                onClick={() => {
                  setTraceIdFilter('');
                  setActionFilter('');
                  setOutcomeFilter('');
                  setKbIdFilter('');
                  setPage(1);
                }}
              >
                {t('auditLedger.filter.reset')}
              </Button>
            </Stack>
          </CardContent>
        </Card>

        {/* Ledger Table */}
        <Card>
          <CardContent>
            <Stack direction="row" justifyContent="space-between" alignItems="center" sx={{ mb: 2 }}>
              <Stack direction="row" spacing={1} alignItems="center">
                <FactCheck color="primary" fontSize="small" />
                <Typography variant="h6">{t('auditLedger.tableTitle')}</Typography>
              </Stack>
              <Chip size="small" variant="outlined" label={`Total: ${total}`} />
            </Stack>
            <Divider sx={{ mb: 2 }} />
            {loading ? (
              <LoadingState label={t('auditLedger.loading')} minHeight={260} />
            ) : items.length === 0 ? (
              <Typography color="text.secondary" sx={{ py: 4, textAlign: 'center' }}>
                {t('auditLedger.empty')}
              </Typography>
            ) : (
              <>
                <TableContainer>
                  <Table size="small">
                    <TableHead>
                      <TableRow>
                        <TableCell>{t('auditLedger.col.occurredAt')}</TableCell>
                        <TableCell>{t('auditLedger.col.action')}</TableCell>
                        <TableCell>{t('auditLedger.col.outcome')}</TableCell>
                        <TableCell>{t('auditLedger.col.actor')}</TableCell>
                        <TableCell>{t('auditLedger.col.scope')}</TableCell>
                        <TableCell>{t('auditLedger.col.delivery')}</TableCell>
                        <TableCell align="right">{t('auditLedger.col.details')}</TableCell>
                      </TableRow>
                    </TableHead>
                    <TableBody>
                      {items.map((row) => (
                        <TableRow key={row.event_id} hover>
                          <TableCell sx={{ whiteSpace: 'nowrap' }}>
                            {new Date(row.occurred_at).toLocaleString()}
                          </TableCell>
                          <TableCell sx={{ maxWidth: 260 }}>
                            <Tooltip title={`${row.action} · ${row.resource}${row.resource_id ? `:${row.resource_id}` : ''}`} arrow>
                              <Typography variant="body2" fontWeight={600}>
                                {formatAuditAction(row.action)}
                              </Typography>
                            </Tooltip>
                            <Typography
                              variant="caption"
                              color="text.secondary"
                              display="block"
                              sx={{ wordBreak: 'break-all' }}
                            >
                              {row.resource}{row.resource_id ? `:${row.resource_id}` : ''}
                            </Typography>
                          </TableCell>
                          <TableCell>
                            <Tooltip title={row.error_code ? `${row.outcome} (${row.error_code})` : row.outcome} arrow>
                              <Chip
                                size="small"
                                color={getAuditOutcomeChipColor(row.outcome)}
                                label={formatAuditOutcome(row.outcome, row.error_code)}
                              />
                            </Tooltip>
                          </TableCell>
                          <TableCell sx={{ maxWidth: 200 }}>
                            <Typography variant="body2">{row.actor_subject || '-'}</Typography>
                            <Typography
                              variant="caption"
                              color="text.secondary"
                              display="block"
                              sx={{ wordBreak: 'break-all' }}
                            >
                              {row.trace_id || row.event_id}
                            </Typography>
                          </TableCell>
                          <TableCell>
                            <Tooltip title={row.scope_type} arrow>
                              <Chip size="small" variant="outlined" label={AUDIT_SCOPE_LABELS[row.scope_type] || row.scope_type} />
                            </Tooltip>
                            {row.kb_id && (
                              <Typography variant="caption" color="text.secondary" display="block">
                                {row.kb_id}
                              </Typography>
                            )}
                          </TableCell>
                          <TableCell>
                            <Tooltip title={row.delivery_mode} arrow>
                              <Chip size="small" variant="outlined" label={AUDIT_DELIVERY_LABELS[row.delivery_mode] || row.delivery_mode} />
                            </Tooltip>
                          </TableCell>
                          <TableCell align="right">
                            <Button
                              size="small"
                              startIcon={<Visibility fontSize="small" />}
                              onClick={() => setDetailTarget(row)}
                            >
                              {t('auditLedger.action.inspect')}
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </TableContainer>
                <Box sx={{ display: 'flex', justifyContent: 'center', mt: 2 }}>
                  <Pagination
                    count={totalPages}
                    page={page}
                    onChange={(_e, next) => setPage(next)}
                    color="primary"
                  />
                </Box>
              </>
            )}
          </CardContent>
        </Card>
      </Container>

      <Dialog open={Boolean(detailTarget)} onClose={() => setDetailTarget(null)} maxWidth="md" fullWidth>
        <DialogTitle>{t('auditLedger.detailDialogTitle')}</DialogTitle>
        <DialogContent dividers>
          {detailTarget && (
            <Stack spacing={1.5}>
              <Typography variant="body2">
                <strong>Event ID:</strong> {detailTarget.event_id} · <strong>Trace ID:</strong> {detailTarget.trace_id || '-'}
              </Typography>
              <Typography variant="body2">
                <strong>Source Plane:</strong> {detailTarget.source_plane} · <strong>Delivery Mode:</strong> {detailTarget.delivery_mode}
              </Typography>
              <Paper variant="outlined" sx={{ p: 1.5, bgcolor: 'action.hover' }}>
                <Typography component="pre" variant="caption" sx={{ m: 0, whiteSpace: 'pre-wrap', fontFamily: 'monospace' }}>
                  {JSON.stringify(detailTarget.details ?? {}, null, 2)}
                </Typography>
              </Paper>
            </Stack>
          )}
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDetailTarget(null)}>{t('auditLedger.action.close')}</Button>
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
};

export default AuditLedgerPage;
