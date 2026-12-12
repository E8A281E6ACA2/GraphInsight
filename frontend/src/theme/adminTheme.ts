import { createTheme } from '@mui/material/styles';

export const adminTheme = createTheme({
  palette: {
    mode: 'light',
    primary: {
      main: '#1b7f79',
      dark: '#145c58',
      light: '#3aa49e',
      contrastText: '#ffffff',
    },
    secondary: {
      main: '#f2b705',
      dark: '#c59100',
      light: '#ffd35a',
      contrastText: '#1f1f1f',
    },
    background: {
      default: '#f2f6f7',
      paper: '#ffffff',
    },
    text: {
      primary: '#0f1f2d',
      secondary: '#5f7186',
    },
  },
  typography: {
    fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
    h1: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 700,
    },
    h2: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 700,
    },
    h3: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 600,
    },
    h4: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 600,
    },
    h5: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 600,
    },
    h6: {
      fontFamily: '"Inter", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Noto Sans SC", "Segoe UI", system-ui, sans-serif',
      fontWeight: 600,
    },
  },
  shape: {
    borderRadius: 10,
  },
  components: {
    MuiPaper: {
      styleOverrides: {
        root: {
          borderRadius: 12,
          border: '1px solid rgba(15, 31, 45, 0.08)',
          boxShadow: '0 1px 3px rgba(15, 31, 45, 0.05), 0 4px 14px rgba(15, 31, 45, 0.04)',
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          borderRadius: 12,
          border: '1px solid rgba(15, 31, 45, 0.08)',
          boxShadow: '0 1px 3px rgba(15, 31, 45, 0.05), 0 4px 14px rgba(15, 31, 45, 0.04)',
        },
      },
    },
    MuiButton: {
      styleOverrides: {
        root: {
          textTransform: 'none',
          fontWeight: 600,
          borderRadius: 8,
        },
      },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: {
          borderRadius: 8,
          backgroundColor: '#ffffff',
        },
      },
    },
    MuiFormHelperText: {
      styleOverrides: {
        root: {
          marginTop: 5,
          lineHeight: 1.4,
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          borderRadius: 999,
        },
      },
    },
    MuiTableHead: {
      styleOverrides: {
        root: {
          backgroundColor: 'rgba(15, 31, 45, 0.04)',
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        head: {
          fontWeight: 600,
          color: '#0f1f2d',
        },
      },
    },
  },
});
