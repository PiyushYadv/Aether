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
  namespace: string;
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
}
