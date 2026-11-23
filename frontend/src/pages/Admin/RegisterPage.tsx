/**
 * 管理系统注册页面
 */
import React, { useState } from 'react';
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
import { getErrorMessage } from '../../utils/errorMessage';

const RegisterPage: React.FC = () => {
  const navigate = useNavigate();
  const { t } = useI18n();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [showConfirmPassword, setShowConfirmPassword] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');

  const handleRegister = async (e: React.FormEvent) => {
    e.preventDefault();

    if (!email || !password) {
      setError('请填写邮箱和密码');
      return;
    }

    if (!email.includes('@') || !email.split('@')[1].includes('.')) {
      setError('请输入有效的邮箱地址');
      return;
    }

    if (password !== confirmPassword) {
      setError('两次输入的密码不一致');
      return;
    }

    if (password.length < 8) {
      setError('密码长度至少为 8 位');
      return;
    }

    if (!/\d/.test(password)) {
      setError('密码必须包含数字');
      return;
    }

    if (!/[a-zA-Z]/.test(password)) {
      setError('密码必须包含字母');
      return;
    }

    setLoading(true);
    setError('');
    setSuccess('');

    try {
      const response = await authApi.register({
        email,
        password,
      });

      const successMessage = response?.message || '注册成功！';
      setSuccess(successMessage);

      setTimeout(() => {
        navigate('/admin/login');
      }, 3000);
    } catch (err: unknown) {
      setError(getErrorMessage(err, '注册失败，请稍后重试'));
    } finally {
      setLoading(false);
    }
  };

  return (
    <AdminAuthLayout title={t('auth.register.title')} subtitle={t('auth.register.subtitle')}>
      <Card>
        <CardContent sx={{ p: 4 }}>
          {error && (
            <Alert severity="error" sx={{ mb: 2 }}>
              {error}
            </Alert>
          )}

          {success && (
            <Alert severity="success" sx={{ mb: 2 }}>
              {success}
              <br />
              <Typography variant="caption">{t('auth.register.redirecting')}</Typography>
            </Alert>
          )}

          <form onSubmit={handleRegister}>
            <Stack spacing={2}>
              <TextField
                fullWidth
                label={t('auth.register.email')}
                type="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                required
                autoFocus
                disabled={loading || !!success}
                placeholder="your@email.com"
                helperText={t('auth.register.emailHelp')}
              />

              <TextField
                fullWidth
                label={t('auth.register.password')}
                type={showPassword ? 'text' : 'password'}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                required
                disabled={loading || !!success}
                helperText={t('auth.register.passwordHelp')}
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

              <TextField
                fullWidth
                label={t('auth.register.confirmPassword')}
                type={showConfirmPassword ? 'text' : 'password'}
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
                required
                disabled={loading || !!success}
                helperText={t('auth.register.confirmPasswordHelp')}
                InputProps={{
                  endAdornment: (
                    <InputAdornment position="end">
                      <IconButton
                        onClick={() => setShowConfirmPassword((prev) => !prev)}
                        edge="end"
                        aria-label={showConfirmPassword ? t('auth.login.hidePassword') : t('auth.login.showPassword')}
                      >
                        {showConfirmPassword ? <VisibilityOff /> : <Visibility />}
                      </IconButton>
                    </InputAdornment>
                  ),
                }}
              />

              <AdminLoadingButton
                type="submit"
                fullWidth
                variant="contained"
                size="large"
                loading={loading}
                disabled={loading || !!success}
                sx={{ py: 1.2 }}
                label={t('auth.register.submit')}
                loadingLabel={t('auth.register.submitting')}
              />

              <Typography variant="body2" color="text.secondary" align="center">
                {t('auth.register.hasAccount')}{' '}
                <Link component="button" type="button" variant="body2" onClick={() => navigate('/admin/login')}>
                  {t('auth.register.goLogin')}
                </Link>
              </Typography>
            </Stack>
          </form>
        </CardContent>
      </Card>
    </AdminAuthLayout>
  );
};

export default RegisterPage;
