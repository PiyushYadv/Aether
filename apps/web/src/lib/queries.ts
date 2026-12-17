"use client";

import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "./api";
import type {
  AuditEvent,
  Environment,
  EnvironmentName,
  Me,
  Member,
  Permission,
  Project,
  ProjectInput,
  Providers,
  Role,
  Variable,
  Workspace,
} from "./types";

// Query keys are hierarchical so one invalidation refreshes everything beneath it.
export const keys = {
  me: ["me"] as const,
  providers: ["providers"] as const,
  workspaces: ["workspaces"] as const,
  workspace: (ws: string) => ["workspaces", ws] as const,
  members: (ws: string) => ["workspaces", ws, "members"] as const,
  audit: (ws: string) => ["workspaces", ws, "audit"] as const,
  projects: (ws: string) => ["workspaces", ws, "projects"] as const,
  project: (ws: string, p: string) => ["workspaces", ws, "projects", p] as const,
  variables: (ws: string, p: string, env: EnvironmentName) => ["workspaces", ws, "projects", p, "variables", env] as const,
};

export const can = (ws: Workspace | undefined, p: Permission) => !!ws?.permissions.includes(p);

// ---- Reads -----------------------------------------------------------------------

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: () => api<Me>("/me") });

export const useProviders = () =>
  useQuery({ queryKey: keys.providers, queryFn: () => api<Providers>("/auth/providers"), retry: false });

export const useWorkspaces = () =>
  useQuery({ queryKey: keys.workspaces, queryFn: async () => (await api<{ workspaces: Workspace[] }>("/workspaces")).workspaces });

export const useWorkspace = (ws: string) =>
  useQuery({ queryKey: keys.workspace(ws), queryFn: () => api<Workspace>(`/workspaces/${ws}`) });

export const useMembers = (ws: string) =>
  useQuery({ queryKey: keys.members(ws), queryFn: async () => (await api<{ members: Member[] }>(`/workspaces/${ws}/members`)).members });

export const useAudit = (ws: string, enabled: boolean) =>
  useInfiniteQuery({
    queryKey: keys.audit(ws),
    enabled,
    initialPageParam: null as number | null,
    queryFn: ({ pageParam }) =>
      api<{ events: AuditEvent[]; next_before: number | null }>(
        `/workspaces/${ws}/audit-events?limit=25${pageParam ? `&before=${pageParam}` : ""}`,
      ),
    getNextPageParam: (last) => last.next_before,
  });

export const useProjects = (ws: string) =>
  useQuery({ queryKey: keys.projects(ws), queryFn: async () => (await api<{ projects: Project[] }>(`/workspaces/${ws}/projects`)).projects });

export const useProject = (ws: string, p: string) =>
  useQuery({ queryKey: keys.project(ws, p), queryFn: () => api<Project>(`/workspaces/${ws}/projects/${p}`) });

export const useVariables = (ws: string, p: string, env: EnvironmentName) =>
  useQuery({
    queryKey: keys.variables(ws, p, env),
    queryFn: async () => (await api<{ variables: Variable[] }>(`/workspaces/${ws}/projects/${p}/environments/${env}/variables`)).variables,
  });

// ---- Writes ----------------------------------------------------------------------

export function useDevLogin() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (login: string) => api<Me>("/auth/dev-login", { method: "POST", body: { login } }),
    onSuccess: (me) => qc.setQueryData(keys.me, me),
  });
}

export function useLogout() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>("/auth/logout", { method: "POST" }),
    onSuccess: () => qc.clear(),
  });
}

export function useCreateWorkspace() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => api<Workspace>("/workspaces", { method: "POST", body: { name } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspaces }),
  });
}

export function useUpdateWorkspace(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (name: string) => api<Workspace>(`/workspaces/${ws}`, { method: "PATCH", body: { name } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspaces }),
  });
}

export function useDeleteWorkspace(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>(`/workspaces/${ws}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.workspace(ws) });
      return qc.invalidateQueries({ queryKey: keys.workspaces, exact: true });
    },
  });
}

export function useAddMember(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { login: string; role: Role }) => api<Member>(`/workspaces/${ws}/members`, { method: "POST", body: v }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspace(ws) }),
  });
}

export function useUpdateMember(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { userId: string; role: Role }) =>
      api<void>(`/workspaces/${ws}/members/${v.userId}`, { method: "PATCH", body: { role: v.role } }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspaces }),
  });
}

export function useRemoveMember(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (userId: string) => api<void>(`/workspaces/${ws}/members/${userId}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspaces }),
  });
}

export function useCreateProject(ws: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ProjectInput) => api<Project>(`/workspaces/${ws}/projects`, { method: "POST", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.workspaces }),
  });
}

export function useUpdateProject(ws: string, p: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: Partial<ProjectInput>) => api<Project>(`/workspaces/${ws}/projects/${p}`, { method: "PATCH", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects(ws) }),
  });
}

export function useDeleteProject(ws: string, p: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>(`/workspaces/${ws}/projects/${p}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.project(ws, p) });
      return qc.invalidateQueries({ queryKey: keys.workspaces });
    },
  });
}

export type EnvironmentPatch = Partial<Omit<Environment, "name" | "namespace" | "updated_at">>;

export function useUpdateEnvironment(ws: string, p: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { env: EnvironmentName; patch: EnvironmentPatch }) =>
      api<Environment>(`/workspaces/${ws}/projects/${p}/environments/${v.env}`, { method: "PATCH", body: v.patch }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.project(ws, p), exact: true }),
  });
}

export function usePutVariable(ws: string, p: string, env: EnvironmentName) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (v: { key: string; value: string; is_secret: boolean }) =>
      api<Variable>(`/workspaces/${ws}/projects/${p}/environments/${env}/variables/${encodeURIComponent(v.key)}`, {
        method: "PUT",
        body: { value: v.value, is_secret: v.is_secret },
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.variables(ws, p, env) }),
  });
}

export function useDeleteVariable(ws: string, p: string, env: EnvironmentName) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (key: string) =>
      api<void>(`/workspaces/${ws}/projects/${p}/environments/${env}/variables/${encodeURIComponent(key)}`, { method: "DELETE" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.variables(ws, p, env) }),
  });
}
