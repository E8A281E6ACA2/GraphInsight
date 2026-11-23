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
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import {
  FactCheck,
  Lock,
  LockOpen,
  Shield,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { useI18n } from '../../i18n';
import { auditOpsService } from '../../services/auditOpsService';
import {
  getSwitchoverStateTone,
  validateWriteFreezeConfirmation,
  type OpsControlStatusResponse,
} from '../../services/auditOpsUtils';
import { getErrorMessage } from '../../utils/errorMessage';

const OpsControlPage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useI18n();

  const [statusData, setStatusData] = useState<OpsControlStatusResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [message, setMessage] = useState('');

  const [dialogOpen, setDialogOpen] = useState(false);
  const [targetFreeze, setTargetFreeze] = useState(true);
  const [confirmKeyword, setConfirmKeyword] = useState('');
  const [reason, setReason] = useState('');
  const [submitting, setSubmitting] = useState(false);

  const loadStatus = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const res = await auditOpsService.getOpsStatus();
      setStatusData(res);
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('opsControl.loadFailed')));
    } finally {
      setLoading(false);
    }
  }, [t]);

  useEffect(() => {
    void loadStatus();
  }, [loadStatus]);

  const openToggleDialog = (nextFreeze: boolean) => {
    setTargetFreeze(nextFreeze);
    setConfirmKeyword('');
    setReason('');
    setError('');
    setDialogOpen(true);
  };

  const handleConfirmToggle = async () => {
    const check = validateWriteFreezeConfirmation(targetFreeze, confirmKeyword, reason);
    if (!check.ok) {
      setError(check.error || t('opsControl.validationFailed'));
      return;
    }
    setSubmitting(true);
    setError('');
    setMessage('');
    try {
      const res = await auditOpsService.setOpsWriteFreeze({
        write_freeze: targetFreeze,
        reason: reason.trim(),
      });
      setStatusData(res);
      setDialogOpen(false);
      setMessage(targetFreeze ? t('opsControl.freezeActivated') : t('opsControl.freezeLifted'));
    } catch (err: unknown) {
      setError(getErrorMessage(err, t('opsControl.toggleFailed')));
    } finally {
      setSubmitting(false);
    }
  };

  const proto = statusData?.protocol;
  const tone = getSwitchoverStateTone(proto?.switchover_state, Boolean(proto?.write_freeze));

  const actionBar = (
    <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
      <Button
        variant="outlined"
        size="small"
        startIcon={<FactCheck />}
        onClick={() => navigate('/admin/audit')}
      >
        {t('nav.item.audit')}
      </Button>
      <AdminRefreshButton onClick={() => void loadStatus()} loading={loading} />
    </Stack>
  );

  return (
    <AdminLayout
      title={t('opsControl.pageTitle')}
      subtitle={t('opsControl.pageSubtitle')}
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

        {proto?.write_freeze && (
          <Alert
            severity="warning"
            sx={{ mb: 3 }}
            action={
              <Button color="inherit" size="small" onClick={() => openToggleDialog(false)}>
                {t('opsControl.action.unfreeze')}
              </Button>
            }
          >
            {t('opsControl.activeFreezeBanner')}
          </Alert>
        )}

        {loading && !statusData ? (
          <LoadingState label={t('opsControl.loading')} minHeight={300} />
        ) : proto ? (
          <Stack spacing={3}>
            <Stack direction={{ xs: 'column', md: 'row' }} spacing={2}>
              <Card sx={{ flex: 1 }}>
                <CardContent>
                  <Typography variant="body2" color="text.secondary">
                    {t('opsControl.card.switchoverState')}
                  </Typography>
                  <Box sx={{ mt: 1 }}>
                    <Chip color={tone.color} label={tone.label} />
                  </Box>
                  <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 1 }}>
                    state_key: {proto.state_key}
                  </Typography>
                </CardContent>
              </Card>

              <Card sx={{ flex: 1 }}>
                <CardContent>
                  <Typography variant="body2" color="text.secondary">
                    {t('opsControl.card.writeFreeze')}
                  </Typography>
                  <Box sx={{ mt: 1 }}>
                    <Chip
                      icon={proto.write_freeze ? <Lock /> : <LockOpen />}
                      color={proto.write_freeze ? 'error' : 'success'}
                      label={proto.write_freeze ? 'FROZEN (Read-Only)' : 'ACTIVE (Writable)'}
                    />
                  </Box>
                  <Typography variant="caption" color="text.secondary" display="block" sx={{ mt: 1 }}>
                    Guard Check Enabled: {statusData.ops_write_freeze_check_enabled ? 'true' : 'false'}
                  </Typography>
                </CardContent>
              </Card>

              <Card sx={{ flex: 1 }}>
                <CardContent>
                  <Typography variant="body2" color="text.secondary">
                    {t('opsControl.card.protocolVersion')}
                  </Typography>
                  <Typography variant="h4" sx={{ mt: 0.5 }}>
                    v{proto.protocol_version}
                  </Typography>
                  <Typography variant="caption" color="text.secondary">
                    {proto.schema_version} · min_reader v{proto.min_reader_version}
                  </Typography>
                </CardContent>
              </Card>
            </Stack>

            <Card>
              <CardContent>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ mb: 1.5 }}>
                  <Shield color="primary" />
                  <Typography variant="h6">{t('opsControl.controlCardTitle')}</Typography>
                </Stack>
                <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
                  {t('opsControl.controlCardDesc')}
                </Typography>
                <Divider sx={{ mb: 2 }} />
                <Stack direction={{ xs: 'column', sm: 'row' }} spacing={2} alignItems={{ xs: 'stretch', sm: 'center' }} justifyContent="space-between">
                  <Box>
                    <Typography variant="caption" color="text.secondary" display="block">
                      {t('opsControl.lastUpdated')}: {new Date(proto.updated_at).toLocaleString()}
                      {proto.updated_by ? ` (Actor #${proto.updated_by})` : ''}
                    </Typography>
                    {proto.last_error_code && (
                      <Typography variant="caption" color="error">
                        last_error_code: {proto.last_error_code}
                      </Typography>
                    )}
                  </Box>
                  <Stack direction="row" spacing={1.5}>
                    <Button
                      variant="contained"
                      color="error"
                      startIcon={<Lock />}
                      disabled={proto.write_freeze}
                      onClick={() => openToggleDialog(true)}
                    >
                      {t('opsControl.action.freeze')}
                    </Button>
                    <Button
                      variant="contained"
                      color="success"
                      startIcon={<LockOpen />}
                      disabled={!proto.write_freeze}
                      onClick={() => openToggleDialog(false)}
                    >
                      {t('opsControl.action.unfreeze')}
                    </Button>
                  </Stack>
                </Stack>
              </CardContent>
            </Card>
          </Stack>
        ) : null}
      </Container>

      <Dialog open={dialogOpen} onClose={() => setDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>
          {targetFreeze ? t('opsControl.dialog.freezeTitle') : t('opsControl.dialog.unfreezeTitle')}
        </DialogTitle>
        <DialogContent>
          <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
            {targetFreeze
              ? t('opsControl.dialog.freezePrompt')
              : t('opsControl.dialog.unfreezePrompt')}
          </Typography>
          <Stack spacing={2}>
            <TextField
              fullWidth
              size="small"
              label={targetFreeze ? 'Type FREEZE' : 'Type UNFREEZE'}
              value={confirmKeyword}
              onChange={(e) => setConfirmKeyword(e.target.value)}
            />
            <TextField
              fullWidth
              size="small"
              multiline
              minRows={2}
              label={t('opsControl.dialog.reasonLabel')}
              value={reason}
              onChange={(e) => setReason(e.target.value)}
            />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setDialogOpen(false)}>{t('models.action.cancel')}</Button>
          <AdminLoadingButton
            variant="contained"
            color={targetFreeze ? 'error' : 'success'}
            loading={submitting}
            disabled={
              submitting ||
              !validateWriteFreezeConfirmation(targetFreeze, confirmKeyword, reason).ok
            }
            onClick={() => void handleConfirmToggle()}
            label={targetFreeze ? t('opsControl.action.freeze') : t('opsControl.action.unfreeze')}
            loadingLabel={t('opsControl.action.submitting')}
          />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
};

export default OpsControlPage;
