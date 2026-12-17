"use client";

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import { api } from "./api";
import type { Me, Project, ProjectInput, Providers } from "./types";

// Query keys are hierarchical so one invalidation refreshes everything beneath it.
export const keys = {
  me: ["me"] as const,
  providers: ["providers"] as const,
  projects: ["projects"] as const,
  project: (id: string) => ["projects", id] as const,
};

// ---- Reads -----------------------------------------------------------------------

export const useMe = () => useQuery({ queryKey: keys.me, queryFn: () => api<Me>("/me") });

export const useProviders = () =>
  useQuery({ queryKey: keys.providers, queryFn: () => api<Providers>("/auth/providers"), retry: false });

export const useProjects = () =>
  useQuery({ queryKey: keys.projects, queryFn: async () => (await api<{ projects: Project[] }>("/projects")).projects });

export const useProject = (id: string) => useQuery({ queryKey: keys.project(id), queryFn: () => api<Project>(`/projects/${id}`) });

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
