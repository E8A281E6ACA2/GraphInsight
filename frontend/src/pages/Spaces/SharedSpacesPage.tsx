import { useCallback, useEffect, useState } from 'react';
import {
  Alert,
  Box,
  Button,
  Card,
  CardContent,
  Chip,
  Container,
  Dialog,
  DialogActions,
  DialogContent,
  DialogTitle,
  Divider,
  FormControl,
  IconButton,
  InputLabel,
  List,
  ListItemButton,
  ListItemText,
  MenuItem,
  Select,
  Stack,
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
  TextField,
  Typography,
} from '@mui/material';
import {
  Add as AddIcon,
  ContentCopy as CopyIcon,
  DeleteOutline as DeleteIcon,
  GroupAdd as JoinIcon,
  Groups as SpacesIcon,
  Key as InviteIcon,
  PersonRemove as RevokeIcon,
  Refresh as RefreshIcon,
  Share as ShareIcon,
} from '@mui/icons-material';
import AdminLayout from '../../components/Admin/AdminLayout';
import AdminLoadingButton from '../../components/Admin/AdminLoadingButton';
import { listWorkspaceKnowledgeBases } from '../../services/kbService';
import {
  addSpaceResource,
  createSharedSpace,
  createSpaceInvite,
  getSharedSpaceDetail,
  joinSpaceByInvite,
  listSharedSpaces,
  listSpaceInvites,
  removeSpaceResource,
  revokeSpaceInvite,
  revokeSpaceMember,
} from '../../services/stage22CollaborationService';
import {
  filterActiveSpaces,
  getSpaceRoleMeta,
  maskInvitePrefix,
  validateInviteRedeemCode,
  type SharedSpaceDetailResponse,
  type SharedSpaceItem,
  type SpaceInviteItem,
} from '../../services/stage22CollaborationUtils';
import type { WorkspaceKnowledgeBase } from '../../types/api';
import { getErrorMessage } from '../../utils/errorMessage';

export default function SharedSpacesPage() {
  const [spaces, setSpaces] = useState<SharedSpaceItem[]>([]);
  const [selectedSpaceUid, setSelectedSpaceUid] = useState('');
  const [detail, setDetail] = useState<SharedSpaceDetailResponse | null>(null);
  const [invites, setInvites] = useState<SpaceInviteItem[]>([]);
  const [kbs, setKbs] = useState<WorkspaceKnowledgeBase[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const [createOpen, setCreateOpen] = useState(false);
  const [spaceName, setSpaceName] = useState('');
  const [spaceDesc, setSpaceDesc] = useState('');

  const [joinOpen, setJoinOpen] = useState(false);
  const [joinCode, setJoinCode] = useState('');

  const [inviteDialogOpen, setInviteDialogOpen] = useState(false);
  const [inviteRole, setInviteRole] = useState<'contributor' | 'viewer'>('viewer');
  const [inviteMaxUses, setInviteMaxUses] = useState(10);
  const [issuedCodeOnce, setIssuedCodeOnce] = useState<string | null>(null);

  const [shareOpen, setShareOpen] = useState(false);
  const [shareType, setShareType] = useState<'kb' | 'agent'>('kb');
  const [shareId, setShareId] = useState('');
  const [shareAccess, setShareAccess] = useState<'read' | 'contribute'>('read');

  const loadSpaces = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const [list, kbList] = await Promise.all([listSharedSpaces(), listWorkspaceKnowledgeBases()]);
      const active = filterActiveSpaces(list);
      setSpaces(active);
      setKbs(kbList);
      if (kbList.length > 0 && !shareId) {
        setShareId(kbList[0].kb_id);
      }
      const nextUid =
        selectedSpaceUid && active.some((s) => s.space_uid === selectedSpaceUid)
          ? selectedSpaceUid
          : active[0]?.space_uid || '';
      setSelectedSpaceUid(nextUid);
      if (nextUid) {
        const d = await getSharedSpaceDetail(nextUid);
        setDetail(d);
        if (d.space.member_role === 'owner') {
          setInvites(await listSpaceInvites(nextUid));
        } else {
          setInvites([]);
        }
      } else {
        setDetail(null);
        setInvites([]);
      }
    } catch (err) {
      setError(getErrorMessage(err, '加载协作空间失败'));
    } finally {
      setLoading(false);
    }
  }, [selectedSpaceUid, shareId]);

  useEffect(() => {
    void loadSpaces();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const selectSpace = async (uid: string) => {
    setSelectedSpaceUid(uid);
    setError(null);
    try {
      const d = await getSharedSpaceDetail(uid);
      setDetail(d);
      if (d.space.member_role === 'owner') {
        setInvites(await listSpaceInvites(uid));
      } else {
        setInvites([]);
      }
    } catch (err) {
      setError(getErrorMessage(err, '加载空间详情失败'));
    }
  };

  const handleCreateSpace = async () => {
    if (!spaceName.trim()) {
      setError('请输入协作空间名称');
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const sp = await createSharedSpace({ name: spaceName.trim(), description: spaceDesc.trim() });
      setCreateOpen(false);
      setSpaceName('');
      setSpaceDesc('');
      setSelectedSpaceUid(sp.space_uid);
      setNotice(`已创建协作空间「${sp.name}」`);
      await loadSpaces();
    } catch (err) {
      setError(getErrorMessage(err, '创建协作空间失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleJoin = async () => {
    const valErr = validateInviteRedeemCode(joinCode);
    if (valErr) {
      setError(valErr);
      return;
    }
    setSaving(true);
    setError(null);
    try {
      const sp = await joinSpaceByInvite(joinCode.trim());
      setJoinOpen(false);
      setJoinCode('');
      setSelectedSpaceUid(sp.space_uid);
      setNotice(`已加入协作空间「${sp.name}」`);
      await loadSpaces();
    } catch (err) {
      setError(getErrorMessage(err, '兑换邀请码失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleCreateInvite = async () => {
    if (!selectedSpaceUid) return;
    setSaving(true);
    setError(null);
    try {
      const res = await createSpaceInvite(selectedSpaceUid, {
        role: inviteRole,
        max_uses: inviteMaxUses,
        expires_in_hours: 168,
      });
      setIssuedCodeOnce(res.invite_code);
      setInvites(await listSpaceInvites(selectedSpaceUid));
    } catch (err) {
      setError(getErrorMessage(err, '生成邀请码失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleCopyInvite = async () => {
    if (issuedCodeOnce && navigator.clipboard) {
      await navigator.clipboard.writeText(issuedCodeOnce);
      setNotice('邀请码已复制到剪贴板');
    }
  };

  const handleRevokeMember = async (userId: number) => {
    if (!selectedSpaceUid) return;
    setError(null);
    try {
      await revokeSpaceMember(selectedSpaceUid, userId);
      setNotice('已立即收回成员访问权限');
      await selectSpace(selectedSpaceUid);
    } catch (err) {
      setError(getErrorMessage(err, '移除成员失败'));
    }
  };

  const handleRevokeInvite = async (inviteUid: string) => {
    if (!selectedSpaceUid) return;
    setError(null);
    try {
      await revokeSpaceInvite(selectedSpaceUid, inviteUid);
      setNotice('已撤销邀请码');
      setInvites(await listSpaceInvites(selectedSpaceUid));
    } catch (err) {
      setError(getErrorMessage(err, '撤销邀请码失败'));
    }
  };

  const handleAddResource = async () => {
    if (!selectedSpaceUid || !shareId.trim()) return;
    setSaving(true);
    setError(null);
    try {
      await addSpaceResource(selectedSpaceUid, {
        resource_type: shareType,
        resource_id: shareId.trim(),
        access_level: shareAccess,
      });
      setShareOpen(false);
      setNotice('已共享资源到当前空间');
      await selectSpace(selectedSpaceUid);
    } catch (err) {
      setError(getErrorMessage(err, '共享资源失败'));
    } finally {
      setSaving(false);
    }
  };

  const handleRemoveResource = async (resourceUid: string) => {
    if (!selectedSpaceUid) return;
    setError(null);
    try {
      await removeSpaceResource(selectedSpaceUid, resourceUid);
      setNotice('已取消资源共享');
      await selectSpace(selectedSpaceUid);
    } catch (err) {
      setError(getErrorMessage(err, '取消共享失败'));
    }
  };

  const isOwner = detail?.space.member_role === 'owner';

  return (
    <AdminLayout
      title="协作空间"
      subtitle="通过一次性邀请码共享知识库与智能体，支持即时权限收回与跨空间隔离"
      actions={
        <Stack direction="row" spacing={1.5}>
          <Button variant="outlined" startIcon={<RefreshIcon />} onClick={() => void loadSpaces()} disabled={loading}>
            刷新
          </Button>
          <Button variant="outlined" startIcon={<JoinIcon />} onClick={() => setJoinOpen(true)}>
            邀请码加入
          </Button>
          <Button variant="contained" startIcon={<AddIcon />} onClick={() => setCreateOpen(true)} sx={{ bgcolor: '#0F5132', '&:hover': { bgcolor: '#0c4128' } }}>
            新建空间
          </Button>
        </Stack>
      }
    >
      <Container maxWidth="xl" sx={{ py: 2 }}>
        <Stack spacing={2}>
          {error && <Alert severity="error" onClose={() => setError(null)}>{error}</Alert>}
          {notice && <Alert severity="success" onClose={() => setNotice(null)}>{notice}</Alert>}
          <Box sx={{ display: 'grid', gridTemplateColumns: { xs: '1fr', md: '300px 1fr' }, gap: 2 }}>
            <Card variant="outlined">
              <CardContent sx={{ p: 1.5 }}>
                <Stack direction="row" spacing={1} alignItems="center" sx={{ px: 1, mb: 1 }}>
                  <SpacesIcon fontSize="small" sx={{ color: '#0F5132' }} />
                  <Typography variant="subtitle2">我的空间 ({spaces.length})</Typography>
                </Stack>
                <Divider sx={{ mb: 1 }} />
                {spaces.length === 0 ? (
                  <Typography variant="body2" color="text.secondary" sx={{ p: 1.5 }}>
                    尚未加入协作空间，可点击右上角新建空间或输入邀请码加入。
                  </Typography>
                ) : (
                  <List dense disablePadding>
                    {spaces.map((sp) => {
                      const roleMeta = getSpaceRoleMeta(sp.member_role || 'viewer');
                      return (
                        <ListItemButton key={sp.space_uid} selected={detail?.space.space_uid === sp.space_uid} onClick={() => void selectSpace(sp.space_uid)} sx={{ borderRadius: 1, mb: 0.5 }}>
                          <ListItemText primary={sp.name} secondary={sp.description || sp.space_uid} />
                          <Chip size="small" color={roleMeta.color} label={roleMeta.label} />
                        </ListItemButton>
                      );
                    })}
                  </List>
                )}
              </CardContent>
            </Card>
            <Card variant="outlined">
              <CardContent>
                {!detail ? (
                  <Typography variant="body2" color="text.secondary">请在左侧选择一个协作空间。</Typography>
                ) : (
                  <Stack spacing={3}>
                    <Stack direction="row" justifyContent="space-between" alignItems="center" flexWrap="wrap" gap={1}>
                      <Box>
                        <Typography variant="h6">{detail.space.name}</Typography>
                        <Typography variant="body2" color="text.secondary">{detail.space.description || '暂无空间描述'}</Typography>
                      </Box>
                      <Stack direction="row" spacing={1}>
                        {(isOwner || detail.space.member_role === 'contributor') && (
                          <Button size="small" variant="outlined" startIcon={<ShareIcon />} onClick={() => setShareOpen(true)}>共享资源</Button>
                        )}
                        {isOwner && (
                          <Button size="small" variant="contained" startIcon={<InviteIcon />} onClick={() => { setIssuedCodeOnce(null); setInviteDialogOpen(true); }} sx={{ bgcolor: '#0F5132' }}>
                            生成邀请码
                          </Button>
                        )}
                      </Stack>
                    </Stack>
                    <Box>
                      <Typography variant="subtitle2" sx={{ mb: 1 }}>共享资源 ({detail.resources.length})</Typography>
                      <Table size="small">
                        <TableHead>
                          <TableRow><TableCell>类型</TableCell><TableCell>资源标识</TableCell><TableCell>访问级别</TableCell><TableCell align="right">操作</TableCell></TableRow>
                        </TableHead>
                        <TableBody>
                          {detail.resources.map((res) => (
                            <TableRow key={res.resource_uid}>
                              <TableCell>{res.resource_type.toUpperCase()}</TableCell>
                              <TableCell>{res.resource_id}</TableCell>
                              <TableCell>{res.access_level}</TableCell>
                              <TableCell align="right">
                                {(isOwner || detail.space.member_role === 'contributor') && (
                                  <IconButton size="small" color="error" onClick={() => void handleRemoveResource(res.resource_uid)}><DeleteIcon fontSize="small" /></IconButton>
                                )}
                              </TableCell>
                            </TableRow>
                          ))}
                          {detail.resources.length === 0 && (
                            <TableRow><TableCell colSpan={4} align="center"><Typography variant="caption" color="text.secondary">暂未共享知识库或智能体</Typography></TableCell></TableRow>
                          )}
                        </TableBody>
                      </Table>
                    </Box>
                    <Box>
                      <Typography variant="subtitle2" sx={{ mb: 1 }}>成员名册 ({detail.members.length})</Typography>
                      <Table size="small">
                        <TableHead>
                          <TableRow><TableCell>成员</TableCell><TableCell>角色</TableCell><TableCell>状态</TableCell><TableCell>Grant Version</TableCell><TableCell align="right">管理</TableCell></TableRow>
                        </TableHead>
                        <TableBody>
                          {detail.members.map((m) => (
                            <TableRow key={m.member_uid}>
                              <TableCell>{m.user_subject || `User #${m.user_id}`}</TableCell>
                              <TableCell>{getSpaceRoleMeta(m.role).label}</TableCell>
                              <TableCell><Chip size="small" color={m.status === 'active' ? 'success' : 'default'} label={m.status === 'active' ? '正常' : '已收回'} /></TableCell>
                              <TableCell>v{m.grant_version}</TableCell>
                              <TableCell align="right">
                                {isOwner && m.role !== 'owner' && m.status === 'active' && (
                                  <Button size="small" color="error" startIcon={<RevokeIcon />} onClick={() => void handleRevokeMember(m.user_id)}>移除</Button>
                                )}
                              </TableCell>
                            </TableRow>
                          ))}
                        </TableBody>
                      </Table>
                    </Box>
                    {isOwner && (
                      <Box>
                        <Typography variant="subtitle2" sx={{ mb: 1 }}>邀请码记录 ({invites.length})</Typography>
                        <Table size="small">
                          <TableHead>
                            <TableRow><TableCell>前缀</TableCell><TableCell>赋予角色</TableCell><TableCell>已用 / 上限</TableCell><TableCell>状态</TableCell><TableCell align="right">操作</TableCell></TableRow>
                          </TableHead>
                          <TableBody>
                            {invites.map((inv) => (
                              <TableRow key={inv.invite_uid}>
                                <TableCell>{maskInvitePrefix(inv.code_prefix)}</TableCell>
                                <TableCell>{getSpaceRoleMeta(inv.role).label}</TableCell>
                                <TableCell>{inv.used_count} / {inv.max_uses}</TableCell>
                                <TableCell><Chip size="small" color={inv.revoked_at ? 'default' : 'success'} label={inv.revoked_at ? '已撤销' : '有效'} /></TableCell>
                                <TableCell align="right">
                                  {!inv.revoked_at && <Button size="small" color="error" onClick={() => void handleRevokeInvite(inv.invite_uid)}>撤销</Button>}
                                </TableCell>
                              </TableRow>
                            ))}
                          </TableBody>
                        </Table>
                      </Box>
                    )}
                  </Stack>
                )}
              </CardContent>
            </Card>
          </Box>
        </Stack>
      </Container>
      <Dialog open={createOpen} onClose={() => setCreateOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>新建协作空间</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <TextField label="空间名称" value={spaceName} onChange={(e) => setSpaceName(e.target.value)} size="small" fullWidth />
            <TextField label="简介" value={spaceDesc} onChange={(e) => setSpaceDesc(e.target.value)} size="small" fullWidth multiline minRows={2} />
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setCreateOpen(false)}>取消</Button>
          <AdminLoadingButton variant="contained" loading={saving} label="创建" loadingLabel="创建中..." onClick={() => void handleCreateSpace()} sx={{ bgcolor: '#0F5132' }} />
        </DialogActions>
      </Dialog>
      <Dialog open={joinOpen} onClose={() => setJoinOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>使用邀请码加入空间</DialogTitle>
        <DialogContent>
          <TextField label="邀请码 (gi_inv_...)" value={joinCode} onChange={(e) => setJoinCode(e.target.value)} size="small" fullWidth sx={{ mt: 1 }} />
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setJoinOpen(false)}>取消</Button>
          <AdminLoadingButton variant="contained" loading={saving} label="立即加入" loadingLabel="验证中..." onClick={() => void handleJoin()} sx={{ bgcolor: '#0F5132' }} />
        </DialogActions>
      </Dialog>
      <Dialog open={inviteDialogOpen} onClose={() => setInviteDialogOpen(false)} maxWidth="sm" fullWidth>
        <DialogTitle>生成协作空间邀请码</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            {issuedCodeOnce ? (
              <Alert severity="warning" action={<IconButton size="small" onClick={() => void handleCopyInvite()}><CopyIcon fontSize="small" /></IconButton>}>
                请立即复制邀请码，关闭后将无法再次查看：{issuedCodeOnce}
              </Alert>
            ) : (
              <>
                <FormControl size="small" fullWidth>
                  <InputLabel>授予角色</InputLabel>
                  <Select label="授予角色" value={inviteRole} onChange={(e) => setInviteRole(e.target.value as 'contributor' | 'viewer')}>
                    <MenuItem value="viewer">只读成员</MenuItem>
                    <MenuItem value="contributor">协作者</MenuItem>
                  </Select>
                </FormControl>
                <TextField label="最大使用次数" type="number" value={inviteMaxUses} onChange={(e) => setInviteMaxUses(Number(e.target.value) || 1)} size="small" fullWidth />
              </>
            )}
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setInviteDialogOpen(false)}>关闭</Button>
          {!issuedCodeOnce && <AdminLoadingButton variant="contained" loading={saving} label="生成" loadingLabel="生成中..." onClick={() => void handleCreateInvite()} sx={{ bgcolor: '#0F5132' }} />}
        </DialogActions>
      </Dialog>
      <Dialog open={shareOpen} onClose={() => setShareOpen(false)} maxWidth="xs" fullWidth>
        <DialogTitle>共享资源到空间</DialogTitle>
        <DialogContent>
          <Stack spacing={2} sx={{ mt: 1 }}>
            <FormControl size="small" fullWidth>
              <InputLabel>资源类型</InputLabel>
              <Select label="资源类型" value={shareType} onChange={(e) => setShareType(e.target.value as 'kb' | 'agent')}>
                <MenuItem value="kb">知识库 (KB)</MenuItem>
                <MenuItem value="agent">智能体 (Agent)</MenuItem>
              </Select>
            </FormControl>
            {shareType === 'kb' && kbs.length > 0 ? (
              <FormControl size="small" fullWidth>
                <InputLabel>选择知识库</InputLabel>
                <Select label="选择知识库" value={shareId} onChange={(e) => setShareId(String(e.target.value))}>
                  {kbs.map((kb) => <MenuItem key={kb.kb_id} value={kb.kb_id}>{kb.name || kb.kb_id}</MenuItem>)}
                </Select>
              </FormControl>
            ) : (
              <TextField label="资源编号" value={shareId} onChange={(e) => setShareId(e.target.value)} size="small" fullWidth />
            )}
            <FormControl size="small" fullWidth>
              <InputLabel>访问级别</InputLabel>
              <Select label="访问级别" value={shareAccess} onChange={(e) => setShareAccess(e.target.value as 'read' | 'contribute')}>
                <MenuItem value="read">只读</MenuItem>
                <MenuItem value="contribute">可协作</MenuItem>
              </Select>
            </FormControl>
          </Stack>
        </DialogContent>
        <DialogActions>
          <Button onClick={() => setShareOpen(false)}>取消</Button>
          <AdminLoadingButton variant="contained" loading={saving} label="确认共享" loadingLabel="保存中..." onClick={() => void handleAddResource()} sx={{ bgcolor: '#0F5132' }} />
        </DialogActions>
      </Dialog>
    </AdminLayout>
  );
}
