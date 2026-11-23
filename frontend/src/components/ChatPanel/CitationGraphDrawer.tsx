import React, { useCallback, useMemo, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Chip,
  Divider,
  Drawer,
  IconButton,
  Paper,
  Stack,
  Typography,
} from '@mui/material';
import {
  AutoGraph as AutoGraphIcon,
  Close as CloseIcon,
  OpenInNew as OpenInNewIcon,
  Hub as HubIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import { useI18n } from '../../i18n';
import type { ChatCitationItem } from '../../services/chatSessionUtils';
import { loadFocusedDocumentGraph } from '../../services/documentGraphSync';
import { useGraphStore } from '../../store/graphStore';
import { GraphCanvas } from '../GraphCanvas/GraphCanvas';

interface CitationGraphDrawerProps {
  open: boolean;
  onClose: () => void;
  kbId: string | null;
  citations: ChatCitationItem[];
  graphEntities: string[];
}

export const CitationGraphDrawer: React.FC<CitationGraphDrawerProps> = ({
  open,
  onClose,
  kbId,
  citations,
  graphEntities,
}) => {
  const navigate = useNavigate();
  const { t } = useI18n();
  const [loadingGraph, setLoadingGraph] = useState(false);
  const [graphError, setGraphError] = useState('');
  const [focusedLabel, setFocusedLabel] = useState<string>('');

  const setActiveKbId = useGraphStore((s) => s.setActiveKbId);
  const setGraphData = useGraphStore((s) => s.setGraphData);
  const setSelectedNodeId = useGraphStore((s) => s.setSelectedNodeId);
  const setSelectedCitation = useGraphStore((s) => s.setSelectedCitation);
  const setHighlightAll = useGraphStore((s) => s.setHighlightAll);
  const setWorkspaceTab = useGraphStore((s) => s.setWorkspaceTab);
  const graphData = useGraphStore((s) => s.graphData);

  const allEntityNames = useMemo(() => {
    const merged = new Set<string>(graphEntities);
    for (const cit of citations) {
      for (const ent of cit.entity_names || []) {
        if (ent.trim()) merged.add(ent.trim());
      }
    }
    return Array.from(merged);
  }, [citations, graphEntities]);

  const handleFocusSubgraph = useCallback(
    async (opts: { entityName?: string; citation?: ChatCitationItem }) => {
      if (!kbId) {
        setGraphError(t('chat.selectKbFirst'));
        return;
      }
      setLoadingGraph(true);
      setGraphError('');
      try {
        setActiveKbId(kbId);
        const chunkIds = opts.citation
          ? [opts.citation.id]
          : citations.map((c) => c.id).filter(Boolean);
        const entities = opts.entityName
          ? [opts.entityName.toLowerCase()]
          : allEntityNames.map((e) => e.toLowerCase());
        const keywords = opts.entityName
          ? [opts.entityName.toLowerCase()]
          : allEntityNames.slice(0, 6).map((e) => e.toLowerCase());

        const { graphData: nextData } = await loadFocusedDocumentGraph({
          chunkIds,
          entityNames: entities,
          keywords,
        });
        setGraphData(nextData);
        setHighlightAll(true);

        if (opts.citation) {
          setSelectedCitation({
            id: opts.citation.id,
            title: opts.citation.title,
            snippet: opts.citation.snippet,
            location: opts.citation.location,
            entityNames: opts.citation.entity_names,
            retrievalScore: opts.citation.retrieval_score,
            confidence: opts.citation.confidence,
            confidenceLevel: opts.citation.confidence_level,
          });
        }

        const targetName = (opts.entityName || '').trim().toLowerCase();
        if (targetName && nextData.nodes.length > 0) {
          const matched = nextData.nodes.find((n) => {
            const pName = String(n.properties?.name || n.properties?.title || '').toLowerCase();
            return pName === targetName || pName.includes(targetName);
          });
          setSelectedNodeId(matched ? matched.id : nextData.nodes[0].id);
        } else if (nextData.nodes.length > 0) {
          setSelectedNodeId(nextData.nodes[0].id);
        }

        setFocusedLabel(opts.entityName || opts.citation?.title || kbId);
      } catch (err: unknown) {
        setGraphError(err instanceof Error ? err.message : t('chat.graphLoadFailed'));
      } finally {
        setLoadingGraph(false);
      }
    },
    [
      allEntityNames,
      citations,
      kbId,
      setActiveKbId,
      setGraphData,
      setHighlightAll,
      setSelectedCitation,
      setSelectedNodeId,
      t,
    ]
  );

  const handleOpenInWorkspace = () => {
    if (kbId) setActiveKbId(kbId);
    setWorkspaceTab('graph');
    setHighlightAll(true);
    navigate('/workspace');
  };

  return (
    <Drawer
      anchor="right"
      open={open}
      onClose={onClose}
      variant="persistent"
      sx={{
        width: open ? { xs: '100%', md: 420 } : 0,
        flexShrink: 0,
        '& .MuiDrawer-paper': {
          width: { xs: '100%', md: 420 },
          boxSizing: 'border-box',
          top: 64,
          height: 'calc(100% - 64px)',
          borderLeft: '1px solid',
          borderColor: 'divider',
        },
      }}
    >
      <Box sx={{ p: 2, display: 'flex', flexDirection: 'column', height: '100%', gap: 1.5, overflowY: 'auto' }}>
        <Stack direction="row" alignItems="center" justifyContent="space-between">
          <Stack direction="row" spacing={1} alignItems="center">
            <AutoGraphIcon color="primary" />
            <Typography variant="subtitle1" fontWeight={700}>
              {t('chat.citationDrawerTitle')}
            </Typography>
          </Stack>
          <IconButton size="small" onClick={onClose} aria-label="close-citation-drawer">
            <CloseIcon fontSize="small" />
          </IconButton>
        </Stack>

        <Stack direction="row" spacing={1} flexWrap="wrap" useFlexGap>
          <Button
            size="small"
            variant="contained"
            startIcon={<HubIcon />}
            disabled={loadingGraph || (!citations.length && !allEntityNames.length)}
            onClick={() => void handleFocusSubgraph({})}
          >
            {loadingGraph ? t('chat.graphLoading') : t('chat.highlightSubgraph')}
          </Button>
          <Button
            size="small"
            variant="outlined"
            startIcon={<OpenInNewIcon />}
            onClick={handleOpenInWorkspace}
          >
            {t('chat.openInWorkspace')}
          </Button>
        </Stack>

        {graphError && <Alert severity="warning">{graphError}</Alert>}
        {focusedLabel && (
          <Typography variant="caption" color="primary">
            {t('chat.focusedTarget')}: {focusedLabel}
          </Typography>
        )}

        <Box
          sx={{
            height: 260,
            minHeight: 260,
            border: '1px solid',
            borderColor: 'divider',
            borderRadius: 2,
            overflow: 'hidden',
            position: 'relative',
            bgcolor: 'background.default',
          }}
        >
          {graphData && graphData.nodes.length > 0 ? (
            <GraphCanvas />
          ) : (
            <Box
              sx={{
                height: '100%',
                display: 'grid',
                placeItems: 'center',
                p: 2,
                textAlign: 'center',
              }}
            >
              <Typography variant="body2" color="text.secondary">
                {t('chat.graphPreviewEmpty')}
              </Typography>
            </Box>
          )}
        </Box>

        <Divider />

        <Typography variant="subtitle2" fontWeight={600}>
          {t('chat.graphEntitiesHeading')} ({allEntityNames.length})
        </Typography>
        <Stack direction="row" spacing={0.75} flexWrap="wrap" useFlexGap>
          {allEntityNames.length === 0 ? (
            <Typography variant="caption" color="text.secondary">
              {t('chat.noEntities')}
            </Typography>
          ) : (
            allEntityNames.map((entity) => (
              <Chip
                key={entity}
                size="small"
                color="primary"
                variant="outlined"
                label={entity}
                onClick={() => void handleFocusSubgraph({ entityName: entity })}
              />
            ))
          )}
        </Stack>

        <Divider />

        <Typography variant="subtitle2" fontWeight={600}>
          {t('chat.retrievedCitationsHeading')} ({citations.length})
        </Typography>
        <Stack spacing={1}>
          {citations.length === 0 ? (
            <Typography variant="caption" color="text.secondary">
              {t('chat.noCitations')}
            </Typography>
          ) : (
            citations.map((cit, idx) => (
              <Paper
                key={`${cit.id}-${idx}`}
                variant="outlined"
                sx={{
                  p: 1.25,
                  cursor: 'pointer',
                  '&:hover': { borderColor: 'primary.main', bgcolor: 'action.hover' },
                }}
                onClick={() => void handleFocusSubgraph({ citation: cit })}
              >
                <Stack direction="row" justifyContent="space-between" alignItems="center" spacing={1}>
                  <Typography variant="body2" fontWeight={600} noWrap>
                    [{idx + 1}] {cit.title}
                  </Typography>
                  {typeof cit.confidence === 'number' && (
                    <Chip
                      size="small"
                      label={`${Math.round(cit.confidence * 100)}%`}
                      color={cit.confidence >= 0.7 ? 'success' : 'default'}
                    />
                  )}
                </Stack>
                {cit.location && (
                  <Typography variant="caption" color="text.secondary" display="block">
                    {cit.location}
                  </Typography>
                )}
                <Typography
                  variant="caption"
                  color="text.secondary"
                  sx={{
                    mt: 0.5,
                    display: '-webkit-box',
                    WebkitLineClamp: 3,
                    WebkitBoxOrient: 'vertical',
                    overflow: 'hidden',
                  }}
                >
                  {cit.snippet}
                </Typography>
              </Paper>
            ))
          )}
        </Stack>
      </Box>
    </Drawer>
  );
};
