// Wire types for GET /api/models and GET /api/models/:name. They mirror the
// sanitized DTOs in internal/service/modelcatalog_dto.go: no raw storage paths,
// S3 URIs, credential names or profile environment values are exposed.

export type CatalogReason =
  | 'DISABLED'
  | 'NO_CLUSTER'
  | 'CRD_MISSING'
  | 'FORBIDDEN'
  | 'UNAUTHORIZED'
  | 'TIMEOUT'
  | 'API_ERROR'

export interface CatalogStatus {
  available: boolean
  reason?: CatalogReason | string
  message?: string
  retryable: boolean
  stale: boolean
  warning?: string
  profiles_available: boolean
  generated_at: string
}

export interface ModelSummary {
  model: string
  display_name: string
  publisher: string
  publisher_initials: string
  description: string
  architecture: string
  quantization: string
  task: string
  department: string
  modality: string
  evidence: string
  license: string
  distribution: string
  departments: string[]
  modalities: string[]
  tasks: string[]
  distributions: string[]
  tags: string[]
  usage_boundary: string
  storage_strategy: string
  latest_version: string
  version_count: number
  compatible_profile_count: number
  used_by_count: number
  featured: boolean
  runnable?: boolean
  accelerator?: string
  owner_id?: number
  visibility?: 'private' | 'public'
  created_at: string
  updated_at: string
}

export interface FacetValue {
  value: string
  count: number
}

export type ModelFacetKey = 'department' | 'evidence' | 'modality' | 'task' | 'license'

export type ModelFacets = Partial<Record<ModelFacetKey, FacetValue[]>>

export interface ModelList extends CatalogStatus {
  /** Full scope total (public catalog or "mine"), independent of filters. */
  total: number
  version_total: number
  profile_total: number
  /** Number of models matching the current search and facet filters. */
  filtered_total: number
  has_more: boolean
  next_cursor?: string
  facets?: ModelFacets
  models: ModelSummary[]
}

export interface StorageSummary {
  strategy: string
  storage_class?: string
  capacity?: string
  path_configured: boolean
  uri_configured: boolean
  credentials_configured: boolean
}

export interface UsedByRef {
  namespace: string
  name: string
  version?: string
}

export interface EngineSummary {
  name: string
  version: string
}

export interface ProfileRoleSummary {
  name: string
  vendor: string
  accelerator_models: string[]
  gpu_per_pod: number | null
}

export interface RuntimeProfileSummary {
  name: string
  description: string
  engine: EngineSummary
  vendor: string
  accelerator_models: string[]
  architectures: string[]
  quantizations: string[]
  serving_mode?: 'standard' | 'pd-separation' | string
  gpu_per_pod: number | null
  roles: ProfileRoleSummary[]
  compatible_versions: string[]
  assets_resolved: boolean | null
  deprecated: boolean | null
  drifted: boolean | null
  used_by_count: number
}

export interface ModelVersionDetail {
  ref: string
  version: string
  is_latest: boolean
  architecture: string
  quantization: string
  description: string
  storage: StorageSummary
  storage_resolved: boolean | null
  in_use: boolean | null
  root_path_resolved: boolean
  used_by: UsedByRef[]
  compatible_profiles: string[]
  runnable?: boolean
  /** Runnable and carrying a LoRA recipe for a known task; Studio hides 微调 otherwise. */
  fine_tunable?: boolean
  /** Tasks the LoRA recipe accepts; present only when this version has one. */
  finetune_tasks?: string[]
  /** Datasets this version explicitly names for fine-tuning, if any. */
  finetune_datasets?: string[]
  accelerator?: string
  created_at: string
}

export interface ModelOverviewBenchmark {
  name: string
  metric: string
  value: string
  split?: string
  source?: string
}

export interface ModelOverviewExample {
  title: string
  prompt?: string
  expected?: string
}

export interface ModelOverview {
  model: string
  description?: string
  readme?: string
  intended_use?: string
  examples?: ModelOverviewExample[]
  limitations?: string[]
  contraindications?: string[]
  out_of_scope?: string[]
  benchmarks?: ModelOverviewBenchmark[]
  regulatory_status?: string
  regulatory_note?: string
  disclaimer?: string
  links?: Record<string, string>
  extra?: Record<string, unknown>
}

export interface ModelDetail extends CatalogStatus, ModelSummary {
  latest_ref: string
  versions: ModelVersionDetail[]
  compatible_profiles: RuntimeProfileSummary[]
  used_by: UsedByRef[]
  overview?: ModelOverview | null
}

export interface LicenseInquiryInput {
  publisher: string
  organization: string
  contact: string
  purpose: string
}

export interface LicenseInquiry {
  id: number
  resource_type: DiscussionKind
  name: string
  publisher: string
  organization: string
  contact: string
  purpose: string
  status: string
  created_at: string
}

export interface DiscussionAuthor {
  username: string
  display_name: string
}

export type DiscussionKind = 'model' | 'dataset'

export interface DiscussionThread {
  id: number
  target_kind: DiscussionKind
  target_name: string
  title: string
  body: string
  author: DiscussionAuthor
  reply_count: number
  created_at: string
  can_delete: boolean
}

export interface DiscussionThreadList {
  total: number
  threads: DiscussionThread[]
  limit: number
  offset: number
  has_more: boolean
}

export interface DiscussionReply {
  id: number
  thread_id: number
  body: string
  author: DiscussionAuthor
  created_at: string
  can_delete: boolean
}

export interface DiscussionReplyList {
  total: number
  replies: DiscussionReply[]
  limit: number
  offset: number
  has_more: boolean
}
