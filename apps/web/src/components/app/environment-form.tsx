"use client";

import { useState } from "react";
import { toast } from "sonner";

import { FieldError } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { ApiError, errorMessage } from "@/lib/api";
import { useUpdateEnvironment, type EnvironmentPatch } from "@/lib/queries";
import type { Environment } from "@/lib/types";

// Only these fields are editable; sending anything else would be rejected by the API.
const editable = (env: Environment): EnvironmentPatch => ({
  branch: env.branch,
  cpu_request_millicores: env.cpu_request_millicores,
  cpu_limit_millicores: env.cpu_limit_millicores,
  memory_request_mib: env.memory_request_mib,
  memory_limit_mib: env.memory_limit_mib,
  min_replicas: env.min_replicas,
  max_replicas: env.max_replicas,
  auto_deploy: env.auto_deploy,
});

type NumKey = "cpu_request_millicores" | "cpu_limit_millicores" | "memory_request_mib" | "memory_limit_mib" | "min_replicas" | "max_replicas";

export function EnvironmentForm({ workspaceId, projectId, env, readOnly }: { workspaceId: string; projectId: string; env: Environment; readOnly: boolean }) {
  const update = useUpdateEnvironment(workspaceId, projectId);
  const [v, setV] = useState<EnvironmentPatch>(() => editable(env));
  const errors = update.error instanceof ApiError ? update.error.fields : {};
  const dirty = (Object.keys(v) as (keyof EnvironmentPatch)[]).some((k) => v[k] !== env[k]);

  const num = (k: NumKey, label: string, unit: string, min: number, max: number) => (
    <div className="space-y-1.5">
      <Label htmlFor={`${env.name}-${k}`}>{label}</Label>
      <div className="relative">
        <Input
          id={`${env.name}-${k}`}
          type="number"
          min={min}
          max={max}
          value={v[k] ?? ""}
          disabled={readOnly}
          onChange={(e) => setV((c) => ({ ...c, [k]: e.target.value === "" ? undefined : Number(e.target.value) }))}
          className="pr-14 tabular-nums"
          aria-invalid={!!errors[k]}
        />
        <span className="pointer-events-none absolute inset-y-0 right-3 flex items-center text-xs text-muted-foreground">{unit}</span>
      </div>
      <FieldError message={errors[k]} />
    </div>
  );

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await update.mutateAsync({ env: env.name, patch: v });
      toast.success(`${env.name} configuration saved`);
    } catch (err) {
      if (!(err instanceof ApiError && Object.keys(err.fields).length)) toast.error(errorMessage(err));
    }
  };

  return (
    <form onSubmit={save} className="space-y-6">
      <div className="grid gap-5 sm:grid-cols-2">
        <div className="space-y-1.5">
          <Label htmlFor={`${env.name}-branch`}>Tracked branch</Label>
          <Input id={`${env.name}-branch`} value={v.branch ?? ""} disabled={readOnly} onChange={(e) => setV((c) => ({ ...c, branch: e.target.value }))} className="font-mono" aria-invalid={!!errors.branch} />
          <FieldError message={errors.branch} />
        </div>
        <div className="space-y-1.5">
          <Label>Kubernetes namespace</Label>
          <Input value={env.namespace} disabled className="font-mono" />
          <p className="text-xs text-muted-foreground">Fixed at creation so renames never move workloads.</p>
        </div>
      </div>

      <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-4">
        {num("cpu_request_millicores", "CPU request", "mCPU", 10, 8000)}
        {num("cpu_limit_millicores", "CPU limit", "mCPU", 10, 8000)}
        {num("memory_request_mib", "Memory request", "MiB", 16, 16384)}
        {num("memory_limit_mib", "Memory limit", "MiB", 16, 16384)}
        {num("min_replicas", "Min replicas", "pods", 0, 20)}
        {num("max_replicas", "Max replicas", "pods", 1, 20)}
      </div>

      <div className="flex items-center justify-between rounded-lg border p-4">
        <div>
          <Label htmlFor={`${env.name}-auto`}>Deploy automatically</Label>
          <p className="text-xs text-muted-foreground">Release every commit pushed to the tracked branch.</p>
        </div>
        <Switch id={`${env.name}-auto`} checked={!!v.auto_deploy} disabled={readOnly} onCheckedChange={(c) => setV((s) => ({ ...s, auto_deploy: c }))} />
      </div>

      {!readOnly && (
        <div className="flex justify-end gap-2">
          <Button type="button" variant="ghost" disabled={!dirty} onClick={() => setV(editable(env))}>
            Reset
          </Button>
          <Button type="submit" disabled={!dirty || update.isPending}>
            {update.isPending ? "Saving…" : "Save configuration"}
          </Button>
        </div>
      )}
    </form>
  );
}
