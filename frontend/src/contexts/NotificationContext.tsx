import React, { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import { Alert, Snackbar } from '@mui/material';
import type { AlertColor, SnackbarCloseReason } from '@mui/material';

export const DEFAULT_TOAST_DURATION_MS = 1200;

interface ToastPayload {
  id: number;
  message: string;
  severity: AlertColor;
  durationMs: number;
}

interface NotificationContextValue {
  notify: (message: string, severity?: AlertColor, durationMs?: number) => void;
  notifySuccess: (message: string, durationMs?: number) => void;
  notifyError: (message: string, durationMs?: number) => void;
  notifyWarning: (message: string, durationMs?: number) => void;
  notifyInfo: (message: string, durationMs?: number) => void;
}

const noop = () => {};

const NotificationContext = createContext<NotificationContextValue>({
  notify: noop,
  notifySuccess: noop,
  notifyError: noop,
  notifyWarning: noop,
  notifyInfo: noop,
});

export function NotificationProvider({ children }: { children: React.ReactNode }) {
  const nextIdRef = useRef(1);
  const [toast, setToast] = useState<ToastPayload | null>(null);
  const [open, setOpen] = useState(false);

  const notify = useCallback(
    (message: string, severity: AlertColor = 'info', durationMs = DEFAULT_TOAST_DURATION_MS) => {
      const trimmed = message.trim();
      if (!trimmed) {
        return;
      }
      const id = nextIdRef.current++;
      setToast({
        id,
        message: trimmed,
        severity,
        durationMs: Math.max(800, durationMs),
      });
      setOpen(true);
    },
    []
  );

  const notifySuccess = useCallback(
    (message: string, durationMs = DEFAULT_TOAST_DURATION_MS) => {
      notify(message, 'success', durationMs);
    },
    [notify]
  );

  const notifyError = useCallback(
    (message: string, durationMs = DEFAULT_TOAST_DURATION_MS) => {
      notify(message, 'error', durationMs);
    },
    [notify]
  );

  const notifyWarning = useCallback(
    (message: string, durationMs = DEFAULT_TOAST_DURATION_MS) => {
      notify(message, 'warning', durationMs);
    },
    [notify]
  );

  const notifyInfo = useCallback(
    (message: string, durationMs = DEFAULT_TOAST_DURATION_MS) => {
      notify(message, 'info', durationMs);
    },
    [notify]
  );

  const handleClose = useCallback(
    (_event?: React.SyntheticEvent | Event, reason?: SnackbarCloseReason) => {
      if (reason === 'clickaway') {
        return;
      }
      setOpen(false);
    },
    []
  );

  const value = useMemo<NotificationContextValue>(
    () => ({
      notify,
      notifySuccess,
      notifyError,
      notifyWarning,
      notifyInfo,
    }),
    [notify, notifySuccess, notifyError, notifyWarning, notifyInfo]
  );

  return (
    <NotificationContext.Provider value={value}>
      {children}
      <Snackbar
        key={toast?.id}
        open={open && Boolean(toast)}
        autoHideDuration={toast?.durationMs ?? DEFAULT_TOAST_DURATION_MS}
        onClose={handleClose}
        anchorOrigin={{ vertical: 'top', horizontal: 'right' }}
        sx={{
          top: { xs: 14, sm: 18 },
          right: { xs: 14, sm: 22 },
          zIndex: (theme) => theme.zIndex.modal + 200,
        }}
      >
        <Alert
          onClose={handleClose}
          severity={toast?.severity ?? 'info'}
          variant="filled"
          sx={{
            minWidth: 240,
            maxWidth: 420,
            borderRadius: 2,
            fontWeight: 500,
            boxShadow: '0 10px 28px rgba(15, 23, 42, 0.16)',
            alignItems: 'center',
          }}
        >
          {toast?.message ?? ''}
        </Alert>
      </Snackbar>
    </NotificationContext.Provider>
  );
}

export function useNotification(): NotificationContextValue {
  return useContext(NotificationContext);
}
