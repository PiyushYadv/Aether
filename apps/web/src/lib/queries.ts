"use client";

import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "./api";
import type { AppMetrics, AppStatus, Deployment, DeploymentList, Me, MetricRange, PodLogs, Project, ProjectInput, Providers, WorkflowFile } from "./types";

// Query keys are hierarchical so one invalidation refreshes everything beneath it.
export const keys = {
  me: ["me"] as const,
  providers: ["providers"] as const,
  projects: ["projects"] as const,
  project: (id: string) => ["projects", id] as const,
  deployments: (id: string) => ["projects", id, "deployments"] as const,
  workflow: (id: string) => ["projects", id, "workflow"] as const,
  status: (id: string) => ["projects", id, "status"] as const,
  logs: (id: string, pod: string, previous: boolean) => ["projects", id, "logs", pod, previous] as const,
  metrics: (id: string, range: MetricRange) => ["projects", id, "metrics", range] as const,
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

// Read live from Kubernetes on every request (through Aether's API), every 5 s.
export const useAppStatus = (id: string) =>
  useQuery({ queryKey: keys.status(id), queryFn: () => api<AppStatus>(`/projects/${id}/status`), refetchInterval: 5_000 });

// CPU, memory and restarts from Prometheus. It scrapes every 15 s; re-asking every 30 s is plenty.
export const useAppMetrics = (id: string, range: MetricRange) =>
  useQuery({
    queryKey: keys.metrics(id, range),
    queryFn: () => api<AppMetrics>(`/projects/${id}/metrics?range=${range}`),
    refetchInterval: 30_000,
    placeholderData: keepPreviousData,
  });

// The last 200 lines of a pod's log. With follow on, re-read every 5 s: each refresh is a
// real request to Kubernetes, never generated text.
export const usePodLogs = (id: string, pod: string | null, previous: boolean, follow: boolean) =>
  useQuery({
    queryKey: keys.logs(id, pod ?? "", previous),
    queryFn: () => api<PodLogs>(`/projects/${id}/pods/${encodeURIComponent(pod!)}/logs?tail=200${previous ? "&previous=true" : ""}`),
    enabled: !!pod,
    refetchInterval: follow && !previous ? 5_000 : false,
    retry: false,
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

export function useRollback(projectId: string) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (deploymentId: string) => api<Deployment>(`/projects/${projectId}/deployments/${deploymentId}/rollback`, { method: "POST" }),
    onSuccess: () => qc.invalidateQueries({ queryKey: keys.project(projectId) }),
  });
}
