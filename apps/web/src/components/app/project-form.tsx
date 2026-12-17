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
  default_branch: "main",
  dockerfile_path: "Dockerfile",
  build_context: ".",
  port: 8080,
  health_check_path: "/healthz",
};

type Props = {
  initial?: ProjectInput;
  mode: "create" | "edit";
  fieldErrors?: Record<string, string>;
  pending?: boolean;
  submitLabel: string;
  onSubmit: (value: ProjectInput) => void;
  onCancel?: () => void;
};

/** Create/edit form for a project's repository and build settings. */
export function ProjectForm({ initial = emptyProject, mode, fieldErrors = {}, pending, submitLabel, onSubmit, onCancel }: Props) {
  const [v, setV] = useState<ProjectInput>(initial);
  const [slugTouched, setSlugTouched] = useState(false);
  const set = <K extends keyof ProjectInput>(k: K, val: ProjectInput[K]) => setV((cur) => ({ ...cur, [k]: val }));

  const onName = (name: string) => setV((cur) => ({ ...cur, name, slug: mode === "create" && !slugTouched ? slugify(name) : cur.slug }));

  const submit = (e: React.FormEvent) => {
    e.preventDefault();
    const out: ProjectInput = { ...v, port: Number(v.port) };
    if (mode === "edit") {
      delete out.slug;
      delete out.repo_full_name;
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
          field("slug", "Slug", "Used in Kubernetes namespaces. Cannot change later.",
            <Input id="slug" value={v.slug} onChange={(e) => { setSlugTouched(true); set("slug", e.target.value); }} placeholder="payments-api" className="font-mono" aria-invalid={!!fieldErrors.slug} />)}
        {mode === "create" &&
          field("repo_full_name", "Repository", "owner/name on GitHub. Must contain a Dockerfile.",
            <Input id="repo_full_name" value={v.repo_full_name} onChange={(e) => set("repo_full_name", e.target.value)} placeholder="octo-org/payments-api" className="font-mono" aria-invalid={!!fieldErrors.repo_full_name} required />)}
        {field("default_branch", "Default branch", "Each environment can track its own branch later.",
          <Input id="default_branch" value={v.default_branch} onChange={(e) => set("default_branch", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.default_branch} />)}
      </fieldset>

      <fieldset className="grid gap-5 sm:grid-cols-2">
        <legend className="mb-4 text-sm font-medium">Build and runtime</legend>
        {field("dockerfile_path", "Dockerfile path", "Relative to the repository root.",
          <Input id="dockerfile_path" value={v.dockerfile_path} onChange={(e) => set("dockerfile_path", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.dockerfile_path} />)}
        {field("build_context", "Build context", "Directory sent to docker build.",
          <Input id="build_context" value={v.build_context} onChange={(e) => set("build_context", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.build_context} />)}
        {field("port", "Container port", "The port your app listens on.",
          <Input id="port" type="number" min={1} max={65535} value={v.port} onChange={(e) => set("port", Number(e.target.value))} aria-invalid={!!fieldErrors.port} />)}
        {field("health_check_path", "Health check path", "Used for readiness and liveness probes.",
          <Input id="health_check_path" value={v.health_check_path} onChange={(e) => set("health_check_path", e.target.value)} className="font-mono" aria-invalid={!!fieldErrors.health_check_path} />)}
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
