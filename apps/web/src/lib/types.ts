// Mirrors backend/api/openapi.yaml.

export type Role = "owner" | "developer" | "viewer";
export type Permission =
  | "workspace:read"
  | "project:write"
  | "project:delete"
  | "deployment:create"
  | "workspace:manage"
  | "members:manage"
  | "audit:read";
export type EnvironmentName = "development" | "staging" | "production";
export const ENVIRONMENTS: EnvironmentName[] = ["development", "staging", "production"];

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

export interface Workspace {
  id: string;
  slug: string;
  name: string;
  is_personal: boolean;
  role: Role;
  permissions: Permission[];
  project_count?: number;
  member_count?: number;
  created_at: string;
}

export interface Member {
  user_id: string;
  login: string;
  name: string;
  avatar_url: string;
  role: Role;
  joined_at: string;
}

export interface AuditEvent {
  id: number;
  action: string;
  target_type: string;
  target_id: string;
  metadata: Record<string, unknown>;
  actor_login: string | null;
  actor_avatar_url: string | null;
  request_id: string;
  created_at: string;
}

export interface Environment {
  name: EnvironmentName;
  branch: string;
  namespace: string;
  cpu_request_millicores: number;
  cpu_limit_millicores: number;
  memory_request_mib: number;
  memory_limit_mib: number;
  min_replicas: number;
  max_replicas: number;
  auto_deploy: boolean;
  updated_at: string;
}

export interface Project {
  id: string;
  workspace_id: string;
  slug: string;
  name: string;
  repo_full_name: string;
  default_branch: string;
  dockerfile_path: string;
  build_context: string;
  port: number;
  health_check_path: string;
  created_at: string;
  updated_at: string;
  environments?: Environment[];
}

export interface ProjectInput {
  name: string;
  slug?: string;
  repo_full_name?: string;
  default_branch: string;
  dockerfile_path: string;
  build_context: string;
  port: number;
  health_check_path: string;
}

export interface Variable {
  key: string;
  value: string | null;
  is_secret: boolean;
  updated_at: string;
}
