/**
 * 个人设置页面
 */
import React, { useEffect, useRef, useState } from 'react';
import {
  Box,
  Container,
  Card,
  CardContent,
  TextField,
  Button,
  Typography,
  Alert,
  Avatar,
  Divider,
  ToggleButton,
  ToggleButtonGroup,
} from '@mui/material';
import Grid from '@mui/material/GridLegacy';
import {
  Save as SaveIcon,
  Lock as LockIcon,
  Person as PersonIcon,
} from '@mui/icons-material';
import { useNavigate } from 'react-router-dom';
import { profileApi } from '../../services/adminService';
import type { ProfileInfo } from '../../types/admin';
import PasswordDialog from '../../components/Admin/PasswordDialog';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { getErrorMessage } from '../../utils/errorMessage';
import { clearAdminSession, getAdminSessionEpoch, useAdminSessionEpoch, syncPreferredAdminHome, getPreferredAdminHome, type AdminHomePath } from '../../utils/adminAuth';

const ProfilePage: React.FC = () => {
 const epoch = useAdminSessionEpoch();
 return <ProfileEditor key={epoch} epoch={epoch} />;
};

const ProfileEditor: React.FC<{ epoch: number }> = ({ epoch }) => {
 const mounted = useRef(false);
 const generation = useRef(0);
 const reading = useRef(false);
 const writing = useRef(false);
 const dirty = useRef(new Set<string>());
 const [stale, setStale] = useState(true);
 const [confirmDraft, setConfirmDraft] = useState(false);
 const current = (id: number) => mounted.current && epoch === getAdminSessionEpoch() && id === generation.current;
  const navigate = useNavigate();
  const [profile, setProfile] = useState<ProfileInfo | null>(null);
  const [formData, setFormData] = useState({
    email: '',
    full_name: '',
    phone: '',
  });
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [success, setSuccess] = useState('');
  const [passwordDialogOpen, setPasswordDialogOpen] = useState(false);
  const [preferredHome, setPreferredHomeState] = useState<AdminHomePath>(getPreferredAdminHome());

  useEffect(() => {
 mounted.current = true;
 void fetchProfile();
 return () => { mounted.current = false; generation.current +=1; reading.current = false; };
 }, []);

 const applyProfile = (data: ProfileInfo, preserveDraft: boolean) => {
 setProfile(data);
 const values = { email: data.email || '', full_name: data.full_name || '', phone: data.phone || '' };
 setFormData(previous => ({
 email: preserveDraft && dirty.current.has('email') ? previous.email : values.email,
 full_name: preserveDraft && dirty.current.has('full_name') ? previous.full_name : values.full_name,
 phone: preserveDraft && dirty.current.has('phone') ? previous.phone : values.phone,
 }));
 if (!preserveDraft || !dirty.current.has('home')) setPreferredHomeState(data.preferred_home_path === '/workspace' || data.preferred_home_path === '/admin/dashboard' ? data.preferred_home_path : getPreferredAdminHome());
 setConfirmDraft(preserveDraft && dirty.current.size >0);
 };

 const fetchProfile = async () => {
 if (reading.current || writing.current) return;
 reading.current = true;
 const id = ++generation.current;
 setLoading(true);
 setStale(true);
 setError('');
 setSuccess('');
 try {
 const data = await profileApi.getProfile();
 if (!current(id)) return;
 applyProfile(data, true);
 syncPreferredAdminHome(data.preferred_home_path);
 setStale(false);
 } catch (err: unknown) {
 if (current(id)) setError(getErrorMessage(err, '加载个人信息失败'));
 } finally {
 if (current(id)) { reading.current = false; setLoading(false); }
 }
 };

 const handleSave = async () => {
 if (!profile || stale || confirmDraft || reading.current || writing.current || epoch !== getAdminSessionEpoch()) return;
 writing.current = true;
 const id = ++generation.current;
    try {
      setSaving(true);
      setError('');
      setSuccess('');

      // 验证邮箱格式
      if (formData.email && !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(formData.email)) {
        setError('邮箱格式不正确');
        return;
      }

      // 验证手机号格式（可选）
      if (formData.phone && !/^1[3-9]\d{9}$/.test(formData.phone)) {
        setError('手机号格式不正确');
        return;
      }

      const updated = await profileApi.updateProfile({
        ...formData,
        preferred_home_path: preferredHome,
      });
      if (!current(id)) return;
 dirty.current.clear();
 applyProfile(updated, false);
      setSuccess('保存成功！');
    } catch (err: unknown) {
      if (current(id)) setError(getErrorMessage(err, '保存失败'));
    } finally {
      if (current(id)) { writing.current = false; setSaving(false); }
    }
  };

  const handlePasswordChangeSuccess = () => {
 if (!mounted.current || epoch !== getAdminSessionEpoch()) return;
 clearAdminSession();
 navigate('/admin/login');
 };

 const handlePreferredHomeChange = (_event: React.MouseEvent<HTMLElement>, value: AdminHomePath | null) => {
    if (!value) {
      return;
    }
    dirty.current.add('home');
 setConfirmDraft(false);
 setPreferredHomeState(value);
  };

  if (loading && !profile) {
    return (
      <AdminLayout title="个人设置" subtitle="账号资料、安全与偏好">
        <LoadingState label="正在加载个人资料" minHeight={420} />
      </AdminLayout>
    );
  }

  const actionBar = (
    <AdminLoadingButton
      variant="outlined"
      startIcon={<SaveIcon />}
      loading={saving}
      onClick={handleSave}
      disabled={saving || loading || stale || confirmDraft || !profile}
      label="保存资料"
      loadingLabel="保存中..."
    />
  );

  return (
    <AdminLayout title="个人设置" subtitle="账号资料、安全与偏好" actions={actionBar}>
      <Container maxWidth="md" sx={{ px: 0 }}>
        {error && (
          <Alert severity="error" sx={{ mb: 3 }} onClose={() => setError('')}>
            {error}
          </Alert>
        )}

        {success && (
          <Alert severity="success" sx={{ mb: 3 }} onClose={() => setSuccess('')}>
            {success}
          </Alert>
        )}

        <Button onClick={fetchProfile} disabled={loading || saving}>{loading ? '正在刷新' : '重试加载 / 刷新资料'}</Button>
 {stale && profile && <Alert severity="warning">当前显示上次成功资料，尚未刷新；草稿保留，暂不可写入。</Alert>}
 {confirmDraft && <Alert severity="warning" action={<Button onClick={() => setConfirmDraft(false)}>已核对草稿</Button>}>资料已恢复，已修改草稿保留，请核对后保存。</Alert>}
 {!profile ? null : <>
 {/* 基本信息卡片 */}
        <Card sx={{ mb: 3 }}>
          <CardContent>
            <Box sx={{ display: 'flex', alignItems: 'center', mb: 3 }}>
              <PersonIcon sx={{ mr: 1 }} />
              <Typography variant="h6">基本信息</Typography>
            </Box>

            <Grid container spacing={3}>
              {/* 头像区域 */}
              <Grid item xs={12} sx={{ display: 'flex', justifyContent: 'center', mb: 2 }}>
                <Avatar
                  sx={{
                    width: 100,
                    height: 100,
                    bgcolor: 'primary.main',
                    fontSize: '2.5rem',
                  }}
                >
                  {profile?.username?.charAt(0).toUpperCase() || 'U'}
                </Avatar>
              </Grid>

              {/* 用户名（只读） */}
              <Grid item xs={12}>
                <TextField
                  fullWidth
                  label="用户名"
                  value={profile?.username || ''}
                  disabled
                  helperText="用户名不可修改"
                />
              </Grid>

              {/* 邮箱 */}
              <Grid item xs={12}>
                <TextField
                  fullWidth
                  label="邮箱"
                  type="email"
                  value={formData.email}
                  onChange={(e) => { dirty.current.add('email'); setConfirmDraft(false); setFormData({ ...formData, email: e.target.value }); }}
                  disabled={saving || loading || stale || !profile}
                  placeholder="your@email.com"
                />
              </Grid>

              {/* 真实姓名 */}
              <Grid item xs={12} sm={6}>
                <TextField
                  fullWidth
                  label="真实姓名"
                  value={formData.full_name}
                  onChange={(e) => { dirty.current.add('full_name'); setConfirmDraft(false); setFormData({ ...formData, full_name: e.target.value }); }}
                  disabled={saving || loading || stale || !profile}
                  placeholder="请输入真实姓名"
                />
              </Grid>

              {/* 手机号 */}
              <Grid item xs={12} sm={6}>
                <TextField
                  fullWidth
                  label="手机号"
                  value={formData.phone}
                  onChange={(e) => { dirty.current.add('phone'); setConfirmDraft(false); setFormData({ ...formData, phone: e.target.value }); }}
                  disabled={saving || loading || stale || !profile}
                  placeholder="请输入手机号"
                />
              </Grid>
            </Grid>

            <Divider sx={{ my: 3 }} />

            {/* 统计信息 */}
            <Box>
              <Typography variant="subtitle2" color="text.secondary" gutterBottom>
                账户统计
              </Typography>
              <Grid container spacing={2} sx={{ mt: 1 }}>
                <Grid item xs={12} sm={4}>
                  <Box>
                    <Typography variant="caption" color="text.secondary">
                      注册时间
                    </Typography>
                    <Typography variant="body2">
                      {profile?.created_at ? new Date(profile.created_at).toLocaleDateString() : '-'}
                    </Typography>
                  </Box>
                </Grid>
                <Grid item xs={12} sm={4}>
                  <Box>
                    <Typography variant="caption" color="text.secondary">
                      最后登录
                    </Typography>
                    <Typography variant="body2">
                      {profile?.last_login ? new Date(profile.last_login).toLocaleString() : '-'}
                    </Typography>
                  </Box>
                </Grid>
                <Grid item xs={12} sm={4}>
                  <Box>
                    <Typography variant="caption" color="text.secondary">
                      登录次数
                    </Typography>
                    <Typography variant="body2">
                      {profile?.login_count || 0} 次
                    </Typography>
                  </Box>
                </Grid>
              </Grid>
            </Box>

            <Box sx={{ mt: 3, display: 'flex', justifyContent: 'flex-end' }}>
              <AdminLoadingButton
                variant="contained"
                startIcon={<SaveIcon />}
                loading={saving}
                onClick={handleSave}
                disabled={saving || loading || stale || confirmDraft || !profile}
                label="保存修改"
                loadingLabel="保存中..."
              />
            </Box>
          </CardContent>
        </Card>

        <Card sx={{ mb: 3 }}>
          <CardContent>
            <Box sx={{ display: 'flex', alignItems: 'center', mb: 3 }}>
              <PersonIcon sx={{ mr: 1 }} />
              <Typography variant="h6">进入偏好</Typography>
            </Box>
            <Typography variant="body2" color="text.secondary" sx={{ mb: 2 }}>
              登录成功和打开首页时，默认进入你常用的工作区域。
            </Typography>
            <ToggleButtonGroup
              color="primary"
              exclusive
              disabled={saving || loading || stale}
 value={preferredHome}
              onChange={handlePreferredHomeChange}
              sx={{ flexWrap: 'wrap', gap: 1 }}
            >
              <ToggleButton value="/admin/dashboard">系统仪表板</ToggleButton>
              <ToggleButton value="/workspace">图谱工作台</ToggleButton>
            </ToggleButtonGroup>
          </CardContent>
        </Card>

        {/* 安全设置卡片 */}
        <Card>
          <CardContent>
            <Box sx={{ display: 'flex', alignItems: 'center', mb: 3 }}>
              <LockIcon sx={{ mr: 1 }} />
              <Typography variant="h6">安全设置</Typography>
            </Box>

            <Box sx={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', p: 2, bgcolor: 'grey.50', borderRadius: 1 }}>
              <Box>
                <Typography variant="subtitle1">登录密码</Typography>
                <Typography variant="body2" color="text.secondary">
                  定期修改密码可以提高账户安全性
                </Typography>
              </Box>
              <Button
                variant="outlined"
                startIcon={<LockIcon />}
                disabled={saving || loading || stale || !profile}
 onClick={() => setPasswordDialogOpen(true)}
              >
                修改密码
              </Button>
            </Box>

            {profile?.last_login_ip && (
              <Box sx={{ mt: 2, p: 2, bgcolor: 'grey.50', borderRadius: 1 }}>
                <Typography variant="subtitle2" gutterBottom>
                  最后登录信息
                </Typography>
                <Typography variant="body2" color="text.secondary">
                  IP 地址: {profile.last_login_ip}
                </Typography>
              </Box>
            )}
          </CardContent>
        </Card>
      </>}
 </Container>

      {/* 修改密码对话框 */}
      {profile && !stale && !loading && <PasswordDialog
        open={passwordDialogOpen}
        onClose={() => setPasswordDialogOpen(false)}
        onSuccess={handlePasswordChangeSuccess}
      />}
    </AdminLayout>
  );
};

export default ProfilePage;
