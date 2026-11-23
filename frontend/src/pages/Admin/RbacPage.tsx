/**
 * 权限管理页面
 */
import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  CardContent,
  Container,
  FormControl,
  IconButton,
  InputLabel,
  MenuItem,
  Select,
  Snackbar,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import { Delete } from '@mui/icons-material';
import { bindingScopeError, rbacApi, usersApi } from '../../services/adminService';
import type {
  AdminUserItem,
  BindingItem,
  BindingCreateRequest,
  RoleItem,
  ScopeType,
} from '../../types/admin';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminRefreshButton from '../../components/Admin/AdminRefreshButton';
import { LoadingState } from '../../components/Loading/AppleSpinner';
import { getAdminSessionEpoch, useAdminSessionEpoch } from '../../utils/adminAuth';
import { getErrorMessage } from '../../utils/errorMessage';

const scopeOptions: ScopeType[] = ['global', 'tenant', 'project', 'kb'];

const RbacPage: React.FC = () => {
 const epoch = useAdminSessionEpoch();
 return <RbacEditor key={epoch} epoch={epoch} />;
};

const RbacEditor: React.FC<{ epoch: number }> = ({ epoch }) => {
 const mounted = useRef(false);
 const directoryGeneration = useRef(0);
 const bindingGeneration = useRef(0);
 const selection = useRef<number | ''>('');
 const pendingWrite = useRef(false);
 const pendingDirectory = useRef(false);
 const [directoryReady, setDirectoryReady] = useState(false);
 const [bindingReady, setBindingReady] = useState(false);
 const [bindingLoading, setBindingLoading] = useState(false);
 const [bindingError, setBindingError] = useState('');
 const alive = () => mounted.current && epoch === getAdminSessionEpoch();
  const [roles, setRoles] = useState<RoleItem[]>([]);
  const [users, setUsers] = useState<AdminUserItem[]>([]);
  const [bindings, setBindings] = useState<BindingItem[]>([]);
  const [selectedUserId, setSelectedUserId] = useState<number | ''>('');
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const [form, setForm] = useState({
    role_name: '',
    scope_type: 'global' as ScopeType,
    tenant_id: '',
    project_id: '',
    kb_id: '',
    expires_at: '',
  });

  const selectedUser = useMemo(() => {
    if (!selectedUserId) return undefined;
    return users.find((user) => user.id === selectedUserId);
  }, [selectedUserId, users]);

  useEffect(() => {
 mounted.current = true;
 void loadInitial();
 return () => {
 mounted.current = false;
 pendingDirectory.current = false;
 directoryGeneration.current +=1;
 bindingGeneration.current +=1;
 };
 }, []);

 const loadBindings = async (userId: number): Promise<boolean> => {
 const id = ++bindingGeneration.current;
 const valid = () => alive() && id === bindingGeneration.current && selection.current === userId;
 setBindingLoading(true);
 setBindingReady(false);
 setBindingError('');
 try {
 const data = await rbacApi.getBindings({ user_id: userId });
 if (!valid()) return false;
 if (!Array.isArray(data) || data.some(binding => !binding || binding.user_id !== userId
 || !Number.isInteger(binding.id) || typeof binding.role_name !== 'string'
 || !scopeOptions.includes(binding.scope_type))) throw new Error();
 setBindings(data);
 setBindingReady(true);
 return true;
 } catch (err: unknown) {
 if (valid()) setBindingError(getErrorMessage(err, '加载绑定失败，当前列表未确认，请重试读取'));
 return false;
 } finally {
 if (valid()) setBindingLoading(false);
 }
 };

 const loadInitial = async () => {
 if (pendingDirectory.current || pendingWrite.current) return;
 pendingDirectory.current = true;
 const id = ++directoryGeneration.current;
 const valid = () => alive() && id === directoryGeneration.current;
 setLoading(true);
 setDirectoryReady(false);
 setError('');
 // Invalidate any earlier bindings read before this full refresh.
 bindingGeneration.current +=1;
 setBindingLoading(false);
 setBindingReady(false);
 try {
 const [roleData, userData] = await Promise.all([
 rbacApi.getRoles(), usersApi.getUsers({ page:1, page_size:200 }),
 ]);
 if (!valid()) return;
 if (!Array.isArray(roleData) || !userData || !Array.isArray(userData.items)) throw new Error();
 setRoles(roleData);
 setUsers(userData.items);
 setDirectoryReady(true);
 const userId = selection.current;
 if (userId && !userData.items.some(user => user.id === userId)) {
 selection.current = '';
 setSelectedUserId('');
 setBindings([]);
 setBindingError('');
 setMessage('用户已不在目录中，请重新选择用户');
 } else if (userId) {
 await loadBindings(userId);
 }
 } catch (err: unknown) {
 if (valid()) setError(getErrorMessage(err, '加载权限目录失败'));
 } finally {
 if (valid()) { pendingDirectory.current = false; setLoading(false); }
 }
 };

 const handleUserChange = (value: number | '') => {
 selection.current = value;
 bindingGeneration.current +=1;
 setSelectedUserId(value);
 setBindings([]);
 setBindingError('');
 setBindingReady(false);
 setBindingLoading(false);
 setMessage('');
 if (value) void loadBindings(value);
 };

 const canWrite = directoryReady && bindingReady && !!selectedUser && !loading && !bindingLoading && !saving;

 const mutateBinding = async (operation: () => Promise<unknown>) => {
 const userId = selection.current;
 if (!canWrite || !userId || pendingWrite.current || !alive()) return;
 pendingWrite.current = true;
 setSaving(true);
 setBindingReady(false);
 setBindingError('');
 setMessage('');
 const valid = () => alive() && selection.current === userId;
 try {
 await operation();
 if (!valid()) return;
 setMessage('操作响应成功；正在读取权威绑定列表');
 const confirmed = await loadBindings(userId);
 if (valid() && !confirmed) setMessage('操作响应成功；列表未确认，请重试读取（不会重放写入）');
 } catch (err: unknown) {
 if (!valid()) return;
 setMessage('操作失败或结果未知；未自动重放写入，请核对权威列表');
 setBindingError(getErrorMessage(err, '绑定操作失败'));
 await loadBindings(userId);
 } finally {
 if (alive()) { pendingWrite.current = false; setSaving(false); }
 }
 };

 const handleCreate = async () => {
 if (!canWrite || pendingWrite.current) return;
 if (!form.role_name.trim()) { setBindingError('请选择角色'); return; }
 if (!roles.some(role => role.name === form.role_name)) { setBindingError('角色目录已变化，请重新选择'); return; }
 const date = form.expires_at ? new Date(form.expires_at) : null;
 if (date && !Number.isFinite(date.getTime())) { setBindingError('过期时间不合法'); return; }
 const payload: BindingCreateRequest = {
 user_id: Number(selection.current), role_name: form.role_name, scope_type: form.scope_type,
 tenant_id: form.tenant_id || undefined, project_id: form.project_id || undefined,
 kb_id: form.kb_id || undefined, expires_at: date?.toISOString(),
 };
 const scopeError = bindingScopeError(payload);
 if (scopeError) { setBindingError(scopeError); return; }
 await mutateBinding(() => rbacApi.createBinding(payload));
 };

 const handleDelete = async (bindingId: number) => {
 if (!canWrite || !bindings.some(binding => binding.id === bindingId)) return;
 await mutateBinding(() => rbacApi.deleteBinding(bindingId));
 };

 const actionBar = (
    <AdminRefreshButton onClick={loadInitial} loading={loading || bindingLoading || saving} />
  );

  return (
    <AdminLayout title="权限管理" subtitle="角色、权限与作用域绑定" actions={actionBar}>
      <Container maxWidth="lg" sx={{ px: 0 }}>
        {error && (
          <Alert severity="error" sx={{ mb: 3 }}>
            {error}
          </Alert>
        )}

        {loading && roles.length === 0 ? (
          <LoadingState label="正在加载权限数据" minHeight={320} />
        ) : null}

        {(!directoryReady && !loading) && <Alert severity="warning">目录读取失败或尚未确认；已有目录仅供查看，禁止绑定写入。<Button onClick={loadInitial}>重试加载</Button></Alert>}
 {directoryReady && roles.length ===0 && <Alert severity="info">暂无角色</Alert>}
 {directoryReady && users.length ===0 && <Alert severity="info">暂无用户</Alert>}
 {bindingError && <Alert severity="error">{bindingError}</Alert>}
 {!!selectedUserId && !bindingReady && !bindingLoading && <Alert severity="warning">当前绑定列表尚未确认，已有资料仅供查看。</Alert>}
 {!!selectedUserId && <Button disabled={loading || bindingLoading || saving} onClick={() => void loadBindings(Number(selection.current))}>重试该用户绑定</Button>}
 <Stack spacing={3}>
          <Card>
            <CardContent>
              <Typography variant="h6" sx={{ mb: 2 }}>
                选择用户
              </Typography>
              <FormControl fullWidth>
                <InputLabel>用户</InputLabel>
                <Select
                  label="用户"
 disabled={saving || loading}
                  value={selectedUserId}
                  onChange={(event) => {
                    const value = event.target.value as string | number;
                    handleUserChange(value === '' ? '' : Number(value));
                  }}
                >
                  <MenuItem value="">
                    <em>请选择</em>
                  </MenuItem>
                  {users.map((user) => (
                    <MenuItem key={user.id} value={user.id}>
                      {user.username} {user.email ? `(${user.email})` : ''}
                    </MenuItem>
                  ))}
                </Select>
              </FormControl>
            </CardContent>
          </Card>

          <Card>
            <CardContent>
              <Typography variant="h6" sx={{ mb: 2 }}>
                新增绑定
              </Typography>
              <Stack spacing={2}>
                <FormControl fullWidth>
                  <InputLabel>角色</InputLabel>
                  <Select
                    label="角色"
                    value={form.role_name}
                    onChange={(event) => setForm((prev) => ({ ...prev, role_name: String(event.target.value) }))}
                  >
                    <MenuItem value="">
                      <em>请选择</em>
                    </MenuItem>
                    {roles.map((role) => (
                      <MenuItem key={role.id} value={role.name}>
                        {role.name} {role.description ? `- ${role.description}` : ''}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <FormControl fullWidth>
                  <InputLabel>作用域</InputLabel>
                  <Select
                    label="作用域"
                    value={form.scope_type}
                    onChange={(event) =>
                      setForm((prev) => ({ ...prev, scope_type: event.target.value as ScopeType }))
                    }
                  >
                    {scopeOptions.map((option) => (
                      <MenuItem key={option} value={option}>
                        {option}
                      </MenuItem>
                    ))}
                  </Select>
                </FormControl>

                <TextField
                  label="Tenant ID"
                  value={form.tenant_id}
                  onChange={(event) => setForm((prev) => ({ ...prev, tenant_id: event.target.value }))}
                  placeholder="可选"
                />
                <TextField
                  label="Project ID"
                  value={form.project_id}
                  onChange={(event) => setForm((prev) => ({ ...prev, project_id: event.target.value }))}
                  placeholder="可选"
                />
                <TextField
                  label="Knowledge Base ID"
                  value={form.kb_id}
                  onChange={(event) => setForm((prev) => ({ ...prev, kb_id: event.target.value }))}
                  placeholder="可选"
                />
                <TextField
                  label="过期时间"
                  type="datetime-local"
                  InputLabelProps={{ shrink: true }}
                  value={form.expires_at}
                  onChange={(event) => setForm((prev) => ({ ...prev, expires_at: event.target.value }))}
                />
                <Button variant="contained" onClick={handleCreate} disabled={!canWrite}>
                  创建绑定
                </Button>
              </Stack>
            </CardContent>
          </Card>

          <Card>
            <CardContent>
              <Typography variant="h6" sx={{ mb: 2 }}>
                绑定列表
              </Typography>
              {bindings.length === 0 ? (
                <Typography variant="body2" color="text.secondary">
                  {!selectedUserId ? '请先选择用户' : bindingLoading ? '正在加载绑定' : bindingReady ? '当前用户暂无绑定' : '绑定尚未成功加载'}
                </Typography>
              ) : (
                <Table size="small">
                  <TableHead>
                    <TableRow>
                      <TableCell>绑定 ID</TableCell>
 <TableCell>角色</TableCell>
                      <TableCell>作用域</TableCell>
                      <TableCell>Tenant</TableCell>
                      <TableCell>Project</TableCell>
                      <TableCell>KB</TableCell>
                      <TableCell>到期时间</TableCell>
                      <TableCell align="right">操作</TableCell>
                    </TableRow>
                  </TableHead>
                  <TableBody>
                    {bindings.map((binding) => (
                      <TableRow key={binding.id}>
                        <TableCell>{binding.id}</TableCell>
 <TableCell>{binding.role_name}</TableCell>
                        <TableCell>{binding.scope_type}</TableCell>
                        <TableCell>{binding.tenant_id || '-'}</TableCell>
                        <TableCell>{binding.project_id || '-'}</TableCell>
                        <TableCell>{binding.kb_id || '-'}</TableCell>
                        <TableCell>{binding.expires_at ? new Date(binding.expires_at).toLocaleString() : '-'}</TableCell>
                        <TableCell align="right">
                          <IconButton onClick={() => handleDelete(binding.id)} size="small" disabled={!canWrite}>
                            <Delete fontSize="small" />
                          </IconButton>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              )}
            </CardContent>
          </Card>
        </Stack>
      </Container>

      <Snackbar
        open={!!message}
        autoHideDuration={3000}
        onClose={() => setMessage('')}
        message={message}
      />
    </AdminLayout>
  );
};

export default RbacPage;
