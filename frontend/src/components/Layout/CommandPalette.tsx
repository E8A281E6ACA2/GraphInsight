import React, { useEffect, useMemo, useState } from 'react';
import {
  Box,
  Chip,
  Dialog,
  DialogContent,
  InputAdornment,
  List,
  ListItemButton,
  ListItemText,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { Search as SearchIcon } from '@mui/icons-material';
import { useLocation, useNavigate } from 'react-router-dom';
import { useI18n } from '../../i18n';
import {
  COMMAND_PALETTE_ITEMS,
  OPEN_COMMAND_PALETTE_EVENT,
  filterCommandItems,
} from './commandPaletteUtils';

export function dispatchOpenCommandPalette(): void {
  if (typeof window !== 'undefined') {
    window.dispatchEvent(new CustomEvent(OPEN_COMMAND_PALETTE_EVENT));
  }
}

export const CommandPalette: React.FC = () => {
  const navigate = useNavigate();
  const location = useLocation();
  const { locale, t } = useI18n();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [selectedIndex, setSelectedIndex] = useState(0);

  const filteredItems = useMemo(
    () => filterCommandItems(COMMAND_PALETTE_ITEMS, query),
    [query]
  );

  useEffect(() => {
    const handleKeyDown = (e: KeyboardEvent) => {
      if (e.isComposing) {
        return;
      }
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setOpen((prev) => !prev);
      }
    };
    const handleOpenEvent = () => setOpen(true);

    window.addEventListener('keydown', handleKeyDown);
    window.addEventListener(OPEN_COMMAND_PALETTE_EVENT, handleOpenEvent);
    return () => {
      window.removeEventListener('keydown', handleKeyDown);
      window.removeEventListener(OPEN_COMMAND_PALETTE_EVENT, handleOpenEvent);
    };
  }, []);

  useEffect(() => {
    setSelectedIndex(0);
  }, [query, open]);

  const handleClose = () => {
    setOpen(false);
    setQuery('');
  };

  const handleSelectPath = (targetPath: string) => {
    handleClose();
    if (location.pathname !== targetPath) {
      navigate(targetPath);
    }
  };

  const handleInputKeyDown = (e: React.KeyboardEvent<HTMLInputElement>) => {
    if (e.nativeEvent.isComposing) {
      return;
    }
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      if (filteredItems.length > 0) {
        setSelectedIndex((prev) => (prev + 1) % filteredItems.length);
      }
      return;
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault();
      if (filteredItems.length > 0) {
        setSelectedIndex((prev) => (prev - 1 + filteredItems.length) % filteredItems.length);
      }
      return;
    }
    if (e.key === 'Enter' && filteredItems.length > 0) {
      e.preventDefault();
      const target = filteredItems[selectedIndex] ?? filteredItems[0];
      if (target) {
        handleSelectPath(target.path);
      }
    }
  };

  return (
    <Dialog
      open={open}
      onClose={handleClose}
      fullWidth
      maxWidth="sm"
      PaperProps={{
        sx: {
          borderRadius: 3,
          overflow: 'hidden',
          border: '1px solid rgba(27, 127, 121, 0.24)',
        },
      }}
    >
      <Box sx={{ px: 2.5, pt: 2, pb: 1.5, borderBottom: '1px solid rgba(15, 31, 45, 0.08)' }}>
        <TextField
          fullWidth
          autoFocus
          size="small"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={handleInputKeyDown}
          placeholder={t('palette.placeholder')}
          aria-label={t('palette.title')}
          InputProps={{
            startAdornment: (
              <InputAdornment position="start">
                <SearchIcon fontSize="small" color="primary" />
              </InputAdornment>
            ),
            endAdornment: (
              <InputAdornment position="end">
                <Chip label="Esc" size="small" variant="outlined" sx={{ height: 22, fontSize: '0.7rem' }} />
              </InputAdornment>
            ),
          }}
        />
      </Box>

      <DialogContent sx={{ p: 1, maxHeight: 380 }}>
        {filteredItems.length === 0 ? (
          <Box sx={{ py: 5, textAlign: 'center' }}>
            <Typography variant="body2" color="text.secondary">
              {t('palette.empty')}
            </Typography>
          </Box>
        ) : (
          <List disablePadding>
            {filteredItems.map((item, idx) => {
              const title = locale === 'en-US' ? item.titleEn : item.titleZh;
              const subtitle = locale === 'en-US' ? item.subtitleEn : item.subtitleZh;
              const isActiveRoute = location.pathname === item.path;
              return (
                <ListItemButton
                  key={item.id}
                  selected={idx === selectedIndex}
                  onMouseEnter={() => setSelectedIndex(idx)}
                  onClick={() => handleSelectPath(item.path)}
                  sx={{
                    borderRadius: 2,
                    mb: 0.5,
                    px: 1.75,
                    py: 1,
                    '&.Mui-selected': {
                      bgcolor: 'rgba(27, 127, 121, 0.12)',
                    },
                  }}
                >
                  <ListItemText
                    primary={
                      <Stack direction="row" alignItems="center" justifyContent="space-between" spacing={1}>
                        <Typography variant="body1" fontWeight={600}>
                          {title}
                        </Typography>
                        <Chip
                          label={item.path}
                          size="small"
                          variant={isActiveRoute ? 'filled' : 'outlined'}
                          color={isActiveRoute ? 'primary' : 'default'}
                          sx={{ height: 22, fontSize: '0.72rem', fontFamily: 'monospace' }}
                        />
                      </Stack>
                    }
                    secondary={
                      <Typography variant="caption" color="text.secondary">
                        {subtitle}
                      </Typography>
                    }
                  />
                </ListItemButton>
              );
            })}
          </List>
        )}
      </DialogContent>

      <Box
        sx={{
          px: 2.5,
          py: 1,
          borderTop: '1px solid rgba(15, 31, 45, 0.08)',
          bgcolor: 'rgba(15, 31, 45, 0.02)',
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
        }}
      >
        <Typography variant="caption" color="text.secondary">
          {t('palette.title')}
        </Typography>
        <Typography variant="caption" color="text.secondary">
          {t('palette.hint')}
        </Typography>
      </Box>
    </Dialog>
  );
};
