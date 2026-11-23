import React, { useMemo } from 'react';
import {
  Box,
  Chip,
  List,
  ListItemButton,
  ListItemIcon,
  ListItemText,
  Paper,
  Typography,
} from '@mui/material';
import { Description as DocIcon, Folder as KbIcon } from '@mui/icons-material';
import type { DocumentItem } from '../../services/documents';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { useI18n } from '../../i18n';

export interface MentionPickResult {
  kind: 'kb' | 'doc';
  id: string;
  label: string;
  token: string;
}

interface ScopeMentionPickerProps {
  open: boolean;
  mode: 'all' | 'kb' | 'doc';
  query: string;
  knowledgeBases: WorkspaceKnowledgeBase[];
  documents: DocumentItem[];
  onSelect: (item: MentionPickResult) => void;
}

export const ScopeMentionPicker: React.FC<ScopeMentionPickerProps> = ({
  open,
  mode,
  query,
  knowledgeBases,
  documents,
  onSelect,
}) => {
  const { t } = useI18n();

  const items = useMemo<MentionPickResult[]>(() => {
    const q = query.trim().toLowerCase();
    const out: MentionPickResult[] = [];
    if (mode === 'all' || mode === 'kb') {
      for (const kb of knowledgeBases) {
        if (
          !q ||
          kb.name.toLowerCase().includes(q) ||
          kb.kb_id.toLowerCase().includes(q)
        ) {
          out.push({
            kind: 'kb',
            id: kb.kb_id,
            label: kb.name,
            token: `@kb:${kb.kb_id}`,
          });
        }
      }
    }
    if (mode === 'all' || mode === 'doc') {
      for (const doc of documents) {
        if (
          !q ||
          doc.name.toLowerCase().includes(q) ||
          doc.id.toLowerCase().includes(q)
        ) {
          out.push({
            kind: 'doc',
            id: doc.id,
            label: doc.name,
            token: `@doc:${doc.id}`,
          });
        }
      }
    }
    return out.slice(0, 12);
  }, [documents, knowledgeBases, mode, query]);

  if (!open) {
    return null;
  }

  return (
    <Paper
      elevation={6}
      sx={{
        position: 'absolute',
        bottom: '100%',
        left: 0,
        right: 0,
        mb: 1,
        maxHeight: 260,
        overflowY: 'auto',
        zIndex: 30,
        border: '1px solid',
        borderColor: 'divider',
        borderRadius: 2,
      }}
    >
      <Box
        sx={{
          px: 1.5,
          py: 0.75,
          borderBottom: '1px solid',
          borderColor: 'divider',
          bgcolor: 'action.hover',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <Typography variant="caption" fontWeight={600} color="text.secondary">
          {t('chat.mentionPickerTitle')}
        </Typography>
        <Chip size="small" label={mode.toUpperCase()} variant="outlined" />
      </Box>
      {items.length === 0 ? (
        <Box sx={{ p: 2 }}>
          <Typography variant="body2" color="text.secondary">
            {t('chat.mentionPickerEmpty')}
          </Typography>
        </Box>
      ) : (
        <List dense disablePadding>
          {items.map((item) => (
            <ListItemButton
              key={`${item.kind}:${item.id}`}
              onClick={() => onSelect(item)}
            >
              <ListItemIcon sx={{ minWidth: 32 }}>
                {item.kind === 'kb' ? (
                  <KbIcon fontSize="small" color="primary" />
                ) : (
                  <DocIcon fontSize="small" color="secondary" />
                )}
              </ListItemIcon>
              <ListItemText
                primary={item.label}
                secondary={item.token}
                primaryTypographyProps={{ variant: 'body2', noWrap: true }}
                secondaryTypographyProps={{ variant: 'caption', noWrap: true }}
              />
            </ListItemButton>
          ))}
        </List>
      )}
    </Paper>
  );
};
