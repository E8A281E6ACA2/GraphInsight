export interface SharedSpaceItem {
  id: number;
  space_uid: string;
  name: string;
  description: string;
  owner_user_id: number;
  owner_subject: string;
  is_enabled: boolean;
  member_role?: string;
  grant_version?: number;
  created_at: string;
  updated_at: string;
}

export interface SpaceMemberItem {
  id: number;
  member_uid: string;
  space_uid: string;
  user_id: number;
  user_subject: string;
  role: 'owner' | 'contributor' | 'viewer' | string;
  status: 'active' | 'revoked' | string;
  grant_version: number;
  invited_by?: number | null;
  revoked_by?: number | null;
  revoked_at?: string | null;
  joined_at: string;
  updated_at: string;
}

export interface SpaceInviteItem {
  id: number;
  invite_uid: string;
  space_uid: string;
  code_prefix: string;
  role: 'contributor' | 'viewer' | string;
  max_uses: number;
  used_count: number;
  expires_at?: string | null;
  revoked_at?: string | null;
  created_by?: number | null;
  created_at: string;
}

export interface SpaceResourceItem {
  id: number;
  resource_uid: string;
  space_uid: string;
  resource_type: 'kb' | 'agent' | string;
  resource_id: string;
  access_level: 'read' | 'contribute' | string;
  shared_by?: number | null;
  created_at: string;
}

export interface SharedSpaceDetailResponse {
  space: SharedSpaceItem;
  members: SpaceMemberItem[];
  resources: SpaceResourceItem[];
}

export type MemoryCategory = 'preference' | 'fact' | 'project_context' | 'workflow';
export type MemoryStatus = 'pending_review' | 'active' | 'archived';

export interface UserMemoryItem {
  id: number;
  memory_uid: string;
  user_id: number;
  user_subject: string;
  kb_id?: string | null;
  session_uid?: string | null;
  category: MemoryCategory | string;
  title: string;
  content: string;
  confidence: number;
  status: MemoryStatus | string;
  source: 'manual' | 'extracted' | string;
  approved_at?: string | null;
  archived_at?: string | null;
  created_at: string;
  updated_at: string;
}

export function maskInvitePrefix(codeOrPrefix: string): string {
  const raw = (codeOrPrefix || '').trim();
  if (!raw) return 'gi_inv_••••';
  const visible = raw.slice(0, Math.min(14, raw.length));
  return `${visible}••••`;
}

export function validateInviteRedeemCode(rawCode: string): string | null {
  const trimmed = (rawCode || '').trim();
  if (!trimmed) {
    return '请输入邀请码';
  }
  if (!/^gi_inv_[A-Za-z0-9_-]{8,}$/.test(trimmed)) {
    return '邀请码格式无效，应以 gi_inv_ 开头';
  }
  return null;
}

export function filterActiveSpaces(spaces: SharedSpaceItem[]): SharedSpaceItem[] {
  return (spaces || []).filter((sp) => sp && sp.is_enabled !== false);
}

export function buildMemoryExportFilename(): string {
  return 'graphinsight-memories.json';
}

export function groupMemoriesByCategory(memories: UserMemoryItem[]): Record<string, UserMemoryItem[]> {
  const grouped: Record<string, UserMemoryItem[]> = {
    preference: [],
    fact: [],
    project_context: [],
    workflow: [],
  };
  for (const mem of memories || []) {
    const key = (mem.category || 'fact').trim().toLowerCase();
    if (!grouped[key]) {
      grouped[key] = [];
    }
    grouped[key].push(mem);
  }
  return grouped;
}

export function getSpaceRoleMeta(role: string): { label: string; color: 'primary' | 'success' | 'default' } {
  switch ((role || '').trim().toLowerCase()) {
    case 'owner':
      return { label: '创建者', color: 'primary' };
    case 'contributor':
      return { label: '协作者', color: 'success' };
    default:
      return { label: '只读成员', color: 'default' };
  }
}

export function getMemoryStatusMeta(status: string): { label: string; color: 'warning' | 'success' | 'default' } {
  switch ((status || '').trim().toLowerCase()) {
    case 'pending_review':
      return { label: '待审核', color: 'warning' };
    case 'active':
      return { label: '已启用', color: 'success' };
    case 'archived':
      return { label: '已归档', color: 'default' };
    default:
      return { label: status || '未知', color: 'default' };
  }
}
