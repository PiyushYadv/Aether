// Mirrors backend/api/openapi.yaml.

export interface Me {
  id: string;
  login: string;
  name: string;
  email: string | null;
  avatar_url: string;
  is_dev_account: boolean;
}

export interface Providers {
  github: boolean;
  dev_login: boolean;
}

export interface Project {
  id: string;
  slug: string;
  name: string;
  repo_full_name: string;
  branch: string;
  dockerfile_path: string;
  build_context: string;
  port: number;
  health_check_path: string;
  replicas: number;
  cpu_millicores: number;
  memory_mib: number;
  test_command: string;
  namespace: string;
  last_synced_at: string | null;
  sync_error: string | null;
  created_at: string;
  updated_at: string;
}

export interface ProjectInput {
  name: string;
  slug?: string;
  repo_full_name?: string;
  branch: string;
  dockerfile_path: string;
  build_context: string;
  port: number;
  health_check_path: string;
  replicas: number;
  cpu_millicores: number;
  memory_mib: number;
  test_command: string;
}

export type DeploymentStatus = "building" | "built" | "deploying" | "healthy" | "failed";

export interface Deployment {
  id: string;
  kind: "push" | "rollback";
  status: DeploymentStatus;
  commit_sha: string;
  commit_message: string;
  commit_author: string;
  image: string;
  workflow_run_id: number | null;
  run_attempt: number;
  workflow_run_url: string | null;
  error: string | null;
  started_at: string | null;
  built_at: string | null;
  finished_at: string | null;
  gitops_commit_sha: string | null;
  gitops_commit_url: string | null;
  deploy_started_at: string | null;
  rollback_of: string | null;
  created_at: string;
  updated_at: string;
}

export interface DeploymentList {
  deployments: Deployment[];
  last_synced_at: string | null;
  sync_error: string | null;
  deploys_enabled: boolean;
  namespace: string;
}

export interface WorkflowFile {
  path: string;
  content: string;
  image_repository: string;
}

export interface PodStatus {
  name: string;
  phase: string;
  ready: boolean;
  restarts: number;
  created_at: string;
  started_at: string | null;
  image: string;
  version: string;
  node: string;
  waiting_reason?: string;
  waiting_message?: string;
  last_exit_code: number | null;
  last_exit_reason?: string;
}

export interface AppStatus {
  cluster: "connected" | "not_configured" | "unreachable";
  message?: string;
  namespace: string;
  deployment: {
    image: string;
    version: string;
    replicas: number;
    updated: number;
    ready: number;
    available: number;
    conditions: { type: string; status: string; reason: string; message: string }[];
  } | null;
  pods: PodStatus[];
}

export interface PodLogs {
  pod: string;
  previous: boolean;
  tail: number;
  logs: string;
  fetched_at: string;
}

export type MetricRange = "15m" | "1h" | "6h" | "24h";

/** One sample: Unix seconds and a value. */
export interface MetricPoint {
  t: number;
  v: number;
}

/** GET /projects/{id}/metrics: from Prometheus. Steps with no data are missing, not zero. */
export interface AppMetrics {
  prometheus: "connected" | "not_configured" | "unreachable";
  message?: string;
  range: MetricRange;
  step_seconds: number;
  start: number;
  end: number;
  cpu_millicores: MetricPoint[];
  memory_mib: MetricPoint[];
  restarts: MetricPoint[];
  cpu_request_millicores: number | null;
  memory_limit_mib: number | null;
}
