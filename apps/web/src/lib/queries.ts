"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "./api";
import type { DeploymentList, Me, Project, ProjectInput, Providers, WorkflowFile } from "./types";

// Query keys are hierarchical so one invalidation refreshes everything beneath it.
export const keys = {
  me: ["me"] as const,
  providers: ["providers"] as const,
  projects: ["projects"] as const,
  project: (id: string) => ["projects", id] as const,
  deployments: (id: string) => ["projects", id, "deployments"] as const,
  workflow: (id: string) => ["projects", id, "workflow"] as const,
};

// ---- Reads -----------------------------------------------------------------------

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: () => api<Me>("/me") });

export const useProviders = () =>
  useQuery({ queryKey: keys.providers, queryFn: () => api<Providers>("/auth/providers"), retry: false });

export const useProjects = () =>
  useQuery({ queryKey: keys.projects, queryFn: async () => (await api<{ projects: Project[] }>("/projects")).projects });

export const useProject = (id: string) => useQuery({ queryKey: keys.project(id), queryFn: () => api<Project>(`/projects/${id}`) });

// Re-reads Aether's own API, which the server keeps current by polling GitHub: every
// 5 s while a build is running, otherwise every 30 s.
export const useDeployments = (id: string) =>
  useQuery({
    queryKey: keys.deployments(id),
    queryFn: () => api<DeploymentList>(`/projects/${id}/deployments`),
    // Faster while something is in progress, so a build or rollout finishing shows up quickly.
    refetchInterval: (q) => (q.state.data?.deployments.some((d) => d.status === "building" || d.status === "deploying") ? 5_000 : 30_000),
  });

export const useWorkflow = (id: string, enabled: boolean) =>
  useQuery({ queryKey: keys.workflow(id), queryFn: () => api<WorkflowFile>(`/projects/${id}/workflow`), enabled });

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

export function useCreateProject() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: ProjectInput) => api<Project>("/projects", { method: "POST", body: input }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.projects }),
  });
}

export function useUpdateProject(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (input: Partial<ProjectInput>) => api<Project>(`/projects/${id}`, { method: "PATCH", body: input }),
    onSuccess: (p) => {
      qc.setQueryData(keys.project(id), p);
      qc.removeQueries({ queryKey: keys.workflow(id) }); // settings feed the workflow file
      return qc.invalidateQueries({ queryKey: keys.projects, exact: true });
    },
  });
}

export function useDeleteProject(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<void>(`/projects/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.removeQueries({ queryKey: keys.project(id) });
      return qc.invalidateQueries({ queryKey: keys.projects, exact: true });
    },
  });
}

export function useSyncDeployments(id: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api<DeploymentList>(`/projects/${id}/deployments/sync`, { method: "POST" }),
    onSuccess: (list) => qc.setQueryData(keys.deployments(id), list),
  });
}
