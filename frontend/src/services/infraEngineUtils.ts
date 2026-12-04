export type StorageProviderId = 'local' | 'minio' | 's3' | 'oss';

export interface VectorEngineConfig {
  enabled: boolean;
  provider: string;
  uri: string;
  db_name: string;
  collection: string;
  shadow_collection: string;
  dual_write: boolean;
  token_configured: boolean;
  token_preview: string;
}

export interface MilvusCollectionHealth {
  name: string;
  collection_id?: number;
  is_active: boolean;
  is_shadow: boolean;
  load_state: string;
  load_progress: number;
  row_count: number;
  vector_dim?: number;
  metric_type?: string;
  field_count: number;
  has_content_revision_int64: boolean;
  shards_num?: number;
  partitions_num?: number;
  fields?: string[];
}

export interface InfraProbeCheck {
  name: string;
  success: boolean;
  message: string;
  latency_ms?: number;
}

export interface VectorEngineHealth {
  status: 'healthy' | 'degraded' | 'unreachable' | string;
  reachable: boolean;
  latency_ms: number;
  checked_at: string;
  message: string;
  active_collection: string;
  active_collection_exists: boolean;
  total_collections: number;
  total_rows: number;
  checks: InfraProbeCheck[];
  collections: MilvusCollectionHealth[];
}

export interface VectorEngineOverview {
  config: VectorEngineConfig;
  health: VectorEngineHealth | null;
}

export interface LocalStorageDiskStats {
  document_path: string;
  media_path: string;
  parsed_path: string;
  document_dir_ready: boolean;
  media_dir_ready: boolean;
  parsed_dir_ready: boolean;
  writable: boolean;
  write_test_error?: string;
  total_bytes: number;
  free_bytes: number;
  used_bytes: number;
  document_files: number;
  document_bytes: number;
  walk_truncated: boolean;
}

export interface ObjectStorageConfig {
  provider: StorageProviderId | string;
  endpoint: string;
  bucket: string;
  region: string;
  prefix: string;
  access_key_id: string;
  secret_configured: boolean;
  secret_preview: string;
  use_ssl: boolean;
  path_style: boolean;
}

export interface StorageEngineConfig {
  active_provider: StorageProviderId | string;
  local: {
    document_path: string;
    media_path: string;
    parsed_path: string;
  };
  object_storage: ObjectStorageConfig;
}

export interface StorageEngineOverview {
  config: StorageEngineConfig;
  disk_stats: LocalStorageDiskStats;
}

export interface StorageProbeResult {
  success: boolean;
  provider: string;
  bucket?: string;
  http_status?: number;
  message: string;
  latency_ms: number;
  checked_at: string;
  checks: InfraProbeCheck[];
  disk_stats?: LocalStorageDiskStats;
}

export interface StorageProviderCardMeta {
  id: StorageProviderId;
  title: string;
  subtitle: string;
  badge: string;
  suggestedEndpoint: string;
  suggestedRegion: string;
  defaultPathStyle: boolean;
}

export const STORAGE_PROVIDER_CARDS: readonly StorageProviderCardMeta[] = [
  {
    id: 'local',
    title: '本地磁盘 (Local POSIX)',
    subtitle: '直接读写宿主机挂载卷，适合单机及轻量容器部署，零网络开销。',
    badge: '默认开箱',
    suggestedEndpoint: '',
    suggestedRegion: 'local',
    defaultPathStyle: true,
  },
  {
    id: 'minio',
    title: 'MinIO 私有对象存储',
    subtitle: '兼容 S3 v4 签名的私有化对象存储集群，支持 Path-Style 访问。',
    badge: '私有集群',
    suggestedEndpoint: 'http://127.0.0.1:9000',
    suggestedRegion: 'us-east-1',
    defaultPathStyle: true,
  },
  {
    id: 's3',
    title: 'Amazon S3 / 标准 S3',
    subtitle: '标准 AWS S3 或兼容 S3 v4 签名的公有云对象存储服务。',
    badge: '云原生',
    suggestedEndpoint: 'https://s3.us-east-1.amazonaws.com',
    suggestedRegion: 'us-east-1',
    defaultPathStyle: false,
  },
  {
    id: 'oss',
    title: '阿里云 OSS (S3 兼容模式)',
    subtitle: '通过阿里云 OSS S3 兼容 Endpoint 接入，支持 Bucket 与相对前缀隔离。',
    badge: '公有云',
    suggestedEndpoint: 'https://oss-cn-hangzhou.aliyuncs.com',
    suggestedRegion: 'cn-hangzhou',
    defaultPathStyle: false,
  },
];

export function formatByteSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) {
    return '-';
  }
  if (bytes === 0) {
    return '0 B';
  }
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let idx = 0;
  let value = bytes;
  while (value >= 1024 && idx < units.length - 1) {
    value /= 1024;
    idx++;
  }
  return `${value >= 10 || idx === 0 ? value.toFixed(0) : value.toFixed(2)} ${units[idx]}`;
}

export function getVectorHealthBadge(status?: string | null): {
  label: string;
  color: 'success' | 'warning' | 'error' | 'default';
} {
  switch ((status || '').trim().toLowerCase()) {
    case 'healthy':
      return { label: '健康在线', color: 'success' };
    case 'degraded':
      return { label: '部分降级', color: 'warning' };
    case 'unreachable':
      return { label: '不可达', color: 'error' };
    default:
      return { label: '未知', color: 'default' };
  }
}

export function validateVectorEngineForm(input: {
  uri: string;
  db_name: string;
  collection: string;
}): string | null {
  if (!input.uri.trim()) {
    return '请填写 Milvus 服务地址 URI';
  }
  if (!input.db_name.trim()) {
    return '请填写 Milvus 数据库名称';
  }
  if (!input.collection.trim()) {
    return '请填写默认向量集合名称';
  }
  return null;
}

export function validateStorageEngineForm(input: {
  active_provider: StorageProviderId | string;
  endpoint: string;
  bucket: string;
  prefix: string;
}): string | null {
  const prov = (input.active_provider || '').trim().toLowerCase();
  if (!['local', 'minio', 's3', 'oss'].includes(prov)) {
    return '请选择有效的存储引擎类型';
  }
  if (prov !== 'local') {
    if (!input.endpoint.trim()) {
      return '对象存储模式必须填写 Endpoint 地址';
    }
    if (!input.bucket.trim()) {
      return '对象存储模式必须填写 Bucket 名称';
    }
  }
  const prefix = input.prefix.trim();
  if (prefix) {
    if (prefix.startsWith('/') || prefix.startsWith('\\') || prefix.includes(':')) {
      return '对象存储前缀不能为绝对路径或包含盘符';
    }
    if (prefix.split(/[\\/]/).some((seg) => seg === '..')) {
      return '对象存储前缀不允许包含 ..';
    }
  }
  return null;
}
