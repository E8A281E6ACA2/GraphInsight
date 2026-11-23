/**
 * 管理系统登录页
 */
import React, { useEffect, useRef, useState } from 'react';
import {
  Alert,
  Card,
  CardContent,
  IconButton,
  InputAdornment,
  Link,
  Stack,
  TextField,
  Typography,
} from '@mui/material';
import { Visibility, VisibilityOff } from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import AdminAuthLayout from '../../components/Admin/AdminAuthLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { useI18n } from '../../i18n';
import { authApi } from '../../services/adminService';
import { getAdminSessionEpoch, getPreferredAdminHome } from '../../utils/adminAuth';
import { getErrorMessage } from '../../utils/errorMessage';

const LoginPage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useI18n();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);

  const pending = useRef(false);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const handleLogin = async (e: React.FormEvent) => {
    e.preventDefault();
    if (pending.current || !email.trim() || !password.trim()) return;
    pending.current = true;
    const epoch = getAdminSessionEpoch();
    setError('');
    setLoading(true);

    try {
      await authApi.login({ username: email, password }, () => mounted.current);
      if (!mounted.current) return;
      navigate(getPreferredAdminHome());
    } catch (err: unknown) {
      if (!mounted.current || epoch !== getAdminSessionEpoch()) return;
      setError(getErrorMessage(err, t('auth.login.failed')));
    } finally {
      pending.current = false;
      if (mounted.current) setLoading(false);
    }
  };

  return (
    <AdminAuthLayout title={t('auth.login.title')} subtitle={t('auth.login.subtitle')}>
      <Card>
        <CardContent sx={{ p: 4 }}>
          <Stack spacing={1}>
            <Typography variant="h5" fontWeight={700}>
              {t('auth.login.cardTitle')}
            </Typography>
            <Typography variant="body2" color="text.secondary">
              {t('auth.login.cardSubtitle')}
            </Typography>
          </Stack>

          {error && (
            <Alert severity="error" sx={{ mt: 3 }}>
              {error}
            </Alert>
          )}

          <form onSubmit={handleLogin}>
            <Stack spacing={2.25} sx={{ mt: 3 }}>
              <TextField
                fullWidth
                label={t('auth.login.email')}
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                autoFocus
                placeholder="your@email.com"
              />
              <TextField
                fullWidth
                label={t('auth.login.password')}
                type={showPassword ? 'text' : 'password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                InputProps={{
                  endAdornment: (
                    <InputAdornment position="end">
                      <IconButton
                        onClick={() => setShowPassword((prev) => !prev)}
                        edge="end"
                        aria-label={showPassword ? t('auth.login.hidePassword') : t('auth.login.showPassword')}
                      >
                        {showPassword ? <VisibilityOff /> : <Visibility />}
                      </IconButton>
                    </InputAdornment>
                  ),
                }}
              />
              <AdminLoadingButton
                fullWidth
                type="submit"
                variant="contained"
                size="large"
                loading={loading}
                disabled={loading}
                sx={{ py: 1.2 }}
                label={t('auth.login.submit')}
                loadingLabel={t('auth.login.submitting')}
              />
              <Typography variant="body2" color="text.secondary" align="center">
                {t('auth.login.noAccount')}{' '}
                <Link component="button" type="button" variant="body2" onClick={() => navigate('/admin/register')}>
                  {t('auth.login.goRegister')}
                </Link>
              </Typography>
            </Stack>
          </form>
        </CardContent>
      </Card>
    </AdminAuthLayout>
  );
};

export default LoginPage;
