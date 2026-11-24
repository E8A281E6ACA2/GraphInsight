import React, { useState } from 'react';
import {
  Accordion,
  AccordionDetails,
  AccordionSummary,
  Alert,
  Box,
  Button,
  Chip,
  Paper,
  Stack,
  Typography,
} from '@mui/material';
import {
  Build as ActionIcon,
  CheckCircleOutline as ApproveIcon,
  Close as RejectIcon,
  ErrorOutline as ErrorIcon,
  ExpandMore as ExpandMoreIcon,
  FormatQuote as CitationIcon,
  Psychology as ThoughtIcon,
  Security as ApprovalIcon,
  Visibility as ObservationIcon,
} from '@mui/icons-material';
import { useI18n } from '../../i18n';
import type {
  AgentReActStep,
  AgentReActStepKind,
  PendingMCPApprovalState,
} from '../../services/stage18StudioUtils';

interface ReActTimelineProps {
  steps: AgentReActStep[];
  pendingApproval?: PendingMCPApprovalState | null;
  approving?: boolean;
  onApprovalDecision?: (decision: 'approve' | 'reject') => void;
  defaultExpanded?: boolean;
}

function stepMeta(kind: AgentReActStepKind): {
  label: string;
  color: 'default' | 'primary' | 'secondary' | 'success' | 'warning' | 'error' | 'info';
  icon: React.ReactNode;
} {
  switch (kind) {
    case 'thought':
      return { label: '思考', color: 'info', icon: <ThoughtIcon fontSize="small" /> };
    case 'action':
      return { label: '调用工具', color: 'primary', icon: <ActionIcon fontSize="small" /> };
    case 'observation':
      return { label: '观测结果', color: 'success', icon: <ObservationIcon fontSize="small" /> };
    case 'tool_error':
      return { label: '工具异常', color: 'error', icon: <ErrorIcon fontSize="small" /> };
    case 'citation':
      return { label: '引用证据', color: 'secondary', icon: <CitationIcon fontSize="small" /> };
    case 'approval_required':
      return { label: '等待审批', color: 'warning', icon: <ApprovalIcon fontSize="small" /> };
    case 'answer':
      return { label: '结论', color: 'success', icon: <ApproveIcon fontSize="small" /> };
  }
}

export const ReActTimeline: React.FC<ReActTimelineProps> = ({
  steps,
  pendingApproval,
  approving = false,
  onApprovalDecision,
  defaultExpanded = false,
}) => {
  const { t } = useI18n();
  const [expanded, setExpanded] = useState(defaultExpanded || Boolean(pendingApproval));

  if (steps.length === 0 && !pendingApproval) {
    return null;
  }

  return (
    <Box sx={{ mt: 1.25 }}>
      {steps.length > 0 && (
        <Accordion
          expanded={expanded}
          onChange={(_e, next) => setExpanded(next)}
          variant="outlined"
          disableGutters
          sx={{ borderRadius: 1.5, '&:before': { display: 'none' } }}
        >
          <AccordionSummary expandIcon={<ExpandMoreIcon />}>
            <Stack direction="row" spacing={1} alignItems="center">
              <ThoughtIcon fontSize="small" color="primary" />
              <Typography variant="caption" fontWeight={700}>
                {t('react.timelineTitle')} ({steps.length})
              </Typography>
            </Stack>
          </AccordionSummary>
          <AccordionDetails sx={{ pt: 0.5 }}>
            <Stack spacing={1}>
              {steps.map((step) => {
                const meta = stepMeta(step.kind);
                return (
                  <Paper
                    key={`${step.step}-${step.kind}`}
                    variant="outlined"
                    sx={{ p: 1, borderRadius: 1.25, bgcolor: 'background.default' }}
                  >
                    <Stack direction="row" spacing={0.75} alignItems="center" flexWrap="wrap" useFlexGap>
                      <Chip
                        size="small"
                        icon={meta.icon as React.ReactElement}
                        label={`#${step.step} ${meta.label}`}
                        color={meta.color}
                        variant="outlined"
                      />
                      {step.tool && <Chip size="small" label={step.tool} />}
                    </Stack>
                    {step.content && (
                      <Typography
                        variant="caption"
                        component="pre"
                        sx={{
                          mt: 0.75,
                          mb: 0,
                          whiteSpace: 'pre-wrap',
                          wordBreak: 'break-word',
                          fontFamily: 'inherit',
                        }}
                      >
                        {step.content}
                      </Typography>
                    )}
                  </Paper>
                );
              })}
            </Stack>
          </AccordionDetails>
        </Accordion>
      )}

      {pendingApproval && (
        <Alert
          severity="warning"
          icon={<ApprovalIcon />}
          sx={{ mt: 1.25, borderRadius: 1.5 }}
        >
          <Typography variant="subtitle2" fontWeight={700}>
            {t('react.approvalTitle')}
          </Typography>
          <Typography variant="caption" display="block" sx={{ mt: 0.5 }}>
            Server: <strong>{pendingApproval.server_uid}</strong> · Tool:{' '}
            <strong>{pendingApproval.tool_name}</strong> · Digest:{' '}
            <code>{pendingApproval.args_sha256.slice(0, 16)}...</code>
          </Typography>
          <Paper
            variant="outlined"
            sx={{ p: 1, mt: 1, bgcolor: 'background.paper', fontFamily: 'monospace', fontSize: 12, whiteSpace: 'pre-wrap' }}
          >
            {JSON.stringify(pendingApproval.arguments, null, 2)}
          </Paper>
          {onApprovalDecision && (
            <Stack direction="row" spacing={1} sx={{ mt: 1.25 }}>
              <Button
                size="small"
                variant="contained"
                color="primary"
                startIcon={<ApproveIcon />}
                disabled={approving}
                onClick={() => onApprovalDecision('approve')}
              >
                {t('react.approveBtn')}
              </Button>
              <Button
                size="small"
                variant="outlined"
                color="error"
                startIcon={<RejectIcon />}
                disabled={approving}
                onClick={() => onApprovalDecision('reject')}
              >
                {t('react.rejectBtn')}
              </Button>
            </Stack>
          )}
        </Alert>
      )}
    </Box>
  );
};
