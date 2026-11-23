export type AuditOutcomeFilter = '' | 'success' | 'rejected' | 'error';

export interface AuditEventFilters {
  trace_id?: string | null;
  action?: string | null;
  outcome?: string | null;
  kb_id?: string | null;
  page?: number;
  page_size?: number;
}

export interface AuditEventItem {
  id: number;
  event_id: string;
  trace_id?: string;
  actor_id?: number;
  actor_subject?: string;
  actor_auth_version?: number;
  scope_type: string;
  tenant_id?: string;
  project_id?: string;
  kb_id?: string;
  action: string;
  resource: string;
  resource_id?: string;
  outcome: string;
  error_code?: string;
  source_plane: string;
  delivery_mode: string;
  details: Record<string, unknown>;
  occurred_at: string;
  persisted_at: string;
}

export interface AuditEventListResponse {
  items: AuditEventItem[];
  total: number;
  page: number;
  page_size: number;
}

export interface AuditSpillStatus {
  spill_buffered_count: number;
  spill_replayed_count: number;
  quarantined_spill_lines_count: number;
  durability_gap_count: number;
  spill_pending_lines: number;
  last_gap_event_id?: string;
  last_gap_trace_id?: string;
  last_gap_reason?: string;
  last_gap_at?: string;
}

export interface AuditSpillReplayResult {
  replayed_count: number;
  duplicate_skipped: number;
  torn_skipped: number;
  remaining_lines: number;
}

export interface OpsProtocolStatus {
  state_key: string;
  protocol_version: number;
  schema_version: string;
  switchover_state: string;
  write_freeze: boolean;
  min_reader_version: number;
  frozen_pre_digest?: string;
  frozen_post_digest?: string;
  last_error_code?: string;
  updated_by?: number;
  updated_at: string;
}

export interface OpsControlStatusResponse {
  protocol: OpsProtocolStatus;
  ops_write_freeze_check_enabled: boolean;
}

export function buildAuditEventQueryString(filters: AuditEventFilters): string {
  const params = new URLSearchParams();
  const traceId = (filters.trace_id || '').trim();
  const action = (filters.action || '').trim();
  const outcome = (filters.outcome || '').trim();
  const kbId = (filters.kb_id || '').trim();
  if (traceId) params.set('trace_id', traceId);
  if (action) params.set('action', action);
  if (outcome) params.set('outcome', outcome);
  if (kbId) params.set('kb_id', kbId);
  if (typeof filters.page === 'number' && Number.isInteger(filters.page) && filters.page >= 1) {
    params.set('page', String(filters.page));
  }
  if (
    typeof filters.page_size === 'number' &&
    Number.isInteger(filters.page_size) &&
    filters.page_size >= 1
  ) {
    params.set('page_size', String(filters.page_size));
  }
  return params.toString();
}

export function getAuditOutcomeChipColor(
  outcome: string | null | undefined
): 'success' | 'warning' | 'error' | 'default' {
  const norm = (outcome || '').trim().toLowerCase();
  if (norm === 'success') return 'success';
  if (norm === 'rejected') return 'warning';
  if (norm === 'error' || norm === 'failed') return 'error';
  return 'default';
}

export function getSwitchoverStateTone(
  state: string | null | undefined,
  writeFreeze: boolean
): { label: string; color: 'error' | 'warning' | 'success' | 'default' } {
  const norm = (state || '').trim().toLowerCase();
  if (writeFreeze || norm === 'write_frozen' || norm === 'aborted') {
    return { label: norm || 'write_frozen', color: 'error' };
  }
  if (norm === 'migrating' || norm === 'reconciling') {
    return { label: norm, color: 'warning' };
  }
  if (norm === 'active') {
    return { label: 'active', color: 'success' };
  }
  return { label: norm || 'unknown', color: 'default' };
}

export function validateWriteFreezeConfirmation(
  targetFreeze: boolean,
  confirmInput: string,
  reason: string
): { ok: boolean; error?: string } {
  const expectedKeyword = targetFreeze ? 'FREEZE' : 'UNFREEZE';
  if ((confirmInput || '').trim() !== expectedKeyword) {
    return {
      ok: false,
      error: `Confirmation keyword must match exact "${expectedKeyword}"`,
    };
  }
  const cleanReason = (reason || '').trim();
  if (targetFreeze && !cleanReason) {
    return {
      ok: false,
      error: 'Audit reason is required when enabling write freeze',
    };
  }
  if (cleanReason.length > 256) {
    return {
      ok: false,
      error: 'Audit reason must be <= 256 characters',
    };
  }
  return { ok: true };
}
