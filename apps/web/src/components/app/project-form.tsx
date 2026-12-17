"use client";

import { useState } from "react";

import { FieldError } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { slugify } from "@/lib/format";
import type { ProjectInput } from "@/lib/types";

export const emptyProject: ProjectInput = {
  name: "",
  slug: "",
  repo_full_name: "",
  branch: "main",
  dockerfile_path: "Dockerfile",
  build_context: ".",
  port: 8080,
  health_check_path: "/healthz",
  replicas: 1,
  cpu_millicores: 250,
  memory_mib: 256,
  test_command: "go test ./...",
};

const numeric = ["port", "replicas", "cpu_millicores", "memory_mib"] as const;



type Props = {
  initial?: ProjectInput;
  mode: "create" | "edit";
  fieldErrors?: Record<string, string>;
  pending?: boolean;
  submitLabel: string;
  onSubmit: (value: ProjectInput) => void;
  onCancel?: () => void;
};

/** Create/edit form for a project's repository, build and runtime settings. */
export function ProjectForm({ initial = emptyProject, mode, fieldErrors = {}, pending, submitLabel, onSubmit, onCancel }: Props) {
  const [v, setV] = useState<ProjectInput>(initial);
  const [slugTouched, setSlugTouched] = useState(false);
  const set = <K extends keyof ProjectInput>(k: K, val: ProjectInput[K]) => setV((cur) => ({ ...cur, [k]: val }));

  const onName = (name: string) => setV((cur) => ({ ...cur, name, slug: mode === "create" && !slugTouched ? slugify(name) : cur.slug }));

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    // Built field by field, not by spreading: `initial` may be a full Project (with id,
    // namespace, …) and the API rejects unknown fields.
    const out: ProjectInput = {
      name: v.name,
      branch: v.branch,
      dockerfile_path: v.dockerfile_path,
      build_context: v.build_context,
      port: v.port,
      health_check_path: v.health_check_path,
      replicas: v.replicas,
      cpu_millicores: v.cpu_millicores,
      memory_mib: v.memory_mib,
      test_command: v.test_command,
    };
    for (const k of numeric) out[k] = Number(v[k]);
    if (mode === "create") {
      out.slug = v.slug;
      out.repo_full_name = v.repo_full_name;
    }
    onSubmit(out);
  };

  const field = (id: keyof ProjectInput, label: string, hint: React.ReactNode, input: React.ReactNode) => (
    <div className="space-y-1.5">
      <Label htmlFor={id}>{label}</Label>
      {input}
      {fieldErrors[id] ? <FieldError message={`${label} ${fieldErrors[id]}`} /> : <p className="text-xs text-muted-foreground">{hint}</p>}
    </div>
  );

  return (
    <form onSubmit={submit} className="space-y-8" noValidate>
      <fieldset className="grid gap-5 sm:grid-cols-2">
        <legend className="mb-4 text-sm font-medium">Application</legend>
        {field("name", "Name", "Shown in the dashboard.",
          <Input id="name" value={v.name} onChange={(e) => onName(e.target.value)} placeholder="Payments API" maxLength={64} aria-invalid={!!fieldErrors.name} required />)}
        {mode === "create" &&
          field("slug", "Slug", "Part of the Kubernetes namespace and image name. Cannot change later.",
            <Input id="slug" value={v.slug} onChange={(e) => { setSlugTouched(true); set("slug", e.target.value); }} placeholder="payments-api" className="font-mono" aria-invalid={!!fieldErrors.slug} />)}
        {mode === "create" &&
          field("repo_full_name", "Repository", "owner/name on GitHub. Must contain a Dockerfile.",
            <Input id="repo_full_name" value={v.repo_full_name} onChange={(e) => set("repo_full_name", e.target.value)} placeholder="octo-org/payments-api" className="font-mono" aria-invalid={!!fieldErrors.repo_full_name} required />)}
        {field("branch", "Branch", "Pushes to this branch are built and deployed.",
          <Input id="branch" value={v.branch} onChange={(e) => set("branch", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.branch} />)}
      </fieldset>

      <fieldset className="grid gap-5 sm:grid-cols-2">
        <legend className="mb-4 text-sm font-medium">Build and runtime</legend>
        {field("dockerfile_path", "Dockerfile path", "Relative to the repository root.",
          <Input id="dockerfile_path" value={v.dockerfile_path} onChange={(e) => set("dockerfile_path", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.dockerfile_path} />)}
        {field("build_context", "Build context", "Directory sent to docker build.",
          <Input id="build_context" value={v.build_context} onChange={(e) => set("build_context", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.build_context} />)}
        {field("port", "Container port", "The port your app listens on.",
          <Input id="port" type="number" min={1} max={65535} value={v.port} onChange={(e) => set("port", Number(e.target.value))} aria-invalid={!!fieldErrors.port} />)}
        {field("test_command", "Test command", "Runs in GitHub Actions before every build. If it fails, nothing is built or deployed.",
          <Input id="test_command" value={v.test_command} onChange={(e) => set("test_command", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.test_command} />)}
        {field("health_check_path", "Health check path", "Used for readiness and liveness probes.",
          <Input id="health_check_path" value={v.health_check_path} onChange={(e) => set("health_check_path", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.health_check_path} />)}
      </fieldset>

      <fieldset className="grid gap-5 sm:grid-cols-3">
        <legend className="mb-4 text-sm font-medium">Kubernetes resources</legend>
        {field("replicas", "Replicas", "1–5 pods. More than one keeps the app up during a pod restart.",
          <Input id="replicas" type="number" min={1} max={5} value={v.replicas} onChange={(e) => set("replicas", Number(e.target.value))} aria-invalid={!!fieldErrors.replicas} />)}
        {field("cpu_millicores", "CPU (millicores)", "1000 = one CPU core. Requested and limited per pod.",
          <Input id="cpu_millicores" type="number" min={50} max={2000} step={50} value={v.cpu_millicores} onChange={(e) => set("cpu_millicores", Number(e.target.value))} aria-invalid={!!fieldErrors.cpu_millicores} />)}
        {field("memory_mib", "Memory (MiB)", "Per pod. A pod using more is restarted (OOMKilled).",
          <Input id="memory_mib" type="number" min={64} max={4096} step={64} value={v.memory_mib} onChange={(e) => set("memory_mib", Number(e.target.value))} aria-invalid={!!fieldErrors.memory_mib} />)}
      </fieldset>

      <div className="flex justify-end gap-2 border-t pt-6">
        {onCancel && (
          <Button type="button" variant="ghost" onClick={onCancel}>
            Cancel
          </Button>
        )}
        <Button type="submit" disabled={pending || !v.name.trim()}>
          {pending ? "Saving…" : submitLabel}
        </Button>
      </div>
    </form>
  );
}
