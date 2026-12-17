"use client";

import { Pencil, Trash2 } from "lucide-react";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { AppStatusCard } from "@/components/app/app-status-card";
import { DeploymentsCard } from "@/components/app/deployments-card";
import { MetricsCard } from "@/components/app/metrics-card";
import { ProjectForm } from "@/components/app/project-form";
import { ProjectHeader } from "@/components/app/project-header";
import { ErrorState } from "@/components/app/states";
import { WorkflowSetup } from "@/components/app/workflow-setup";
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiError, errorMessage } from "@/lib/api";
import { cpu, formatDateTime, mem } from "@/lib/format";
import { useDeleteProject, useDeployments, useProject, useUpdateProject } from "@/lib/queries";
import type { Project } from "@/lib/types";

export default function ProjectPage() {
  const { projectId } = useParams<{ projectId: string }>();
  const router = useRouter();
  const project = useProject(projectId);
  const update = useUpdateProject(projectId);
  const del = useDeleteProject(projectId);
  const deployments = useDeployments(projectId);
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [confirmText, setConfirmText] = useState("");

  if (project.error) return <ErrorState error={project.error} onRetry={() => project.refetch()} />;
  const p = project.data;

  return (
    <div className="space-y-8">
      <ProjectHeader
        project={p}
        actions={
          p && (
            <Button variant="outline" onClick={() => setEditing(true)}>
              <Pencil /> Edit settings
            </Button>
          )
        }
      />

      {p && <AppStatusCard project={p} />}

      {p && <MetricsCard project={p} />}

      {p ? <DeploymentsCard project={p} /> : <Skeleton className="h-48" />}

      {p && deployments.data && (
        // Open by default until the first build shows up: committing it is the next step.
        <WorkflowSetup key={p.updated_at} project={p} defaultOpen={deployments.data.deployments.length === 0} />
      )}

      <div className="grid gap-4 lg:grid-cols-2">
        <SettingsCard
          title="Build"
          description="How GitHub Actions builds the image."
          project={p}
          rows={(x) => [
            ["Branch", x.branch],
            ["Test command", x.test_command],
            ["Dockerfile", x.dockerfile_path],
            ["Build context", x.build_context],
            ["Image", `ghcr.io/${x.repo_full_name.toLowerCase()}:<commit>`],
          ]}
        />
        <SettingsCard
          title="Runtime"
          description="How Kubernetes runs it."
          project={p}
          rows={(x) => [
            ["Namespace", x.namespace],
            ["Container port", String(x.port)],
            ["Health check", x.health_check_path],
            ["Replicas", String(x.replicas)],
            ["CPU / pod", cpu(x.cpu_millicores)],
            ["Memory / pod", mem(x.memory_mib)],
          ]}
          footer={(x) => `Last updated ${formatDateTime(x.updated_at)}`}
        />
      </div>

      {p && (
        <Card className="border-destructive/30">
          <CardHeader>
            <CardTitle>Delete project</CardTitle>
            <CardDescription>Removes the project and its settings from Aether. This cannot be undone.</CardDescription>
            <CardAction>
              <Button variant="destructive" onClick={() => setConfirmDelete(true)}>
                <Trash2 /> Delete
              </Button>
            </CardAction>
          </CardHeader>
        </Card>
      )}

      {p && (
        <Dialog open={editing} onOpenChange={setEditing}>
          <DialogContent className="max-h-[90svh] overflow-y-auto sm:max-w-2xl">
            <DialogHeader>
              <DialogTitle>Edit settings</DialogTitle>
            </DialogHeader>
            <ProjectForm
              key={p.updated_at}
              mode="edit"
              initial={{ ...p }}
              submitLabel="Save changes"
              pending={update.isPending}
              fieldErrors={update.error instanceof ApiError ? update.error.fields : {}}
              onCancel={() => setEditing(false)}
              onSubmit={async (value) => {
                try {
                  await update.mutateAsync(value);
                  toast.success("Settings saved");
                  setEditing(false);
                } catch (e) {
                  if (!(e instanceof ApiError && Object.keys(e.fields).length)) toast.error(errorMessage(e));
                }
              }}
            />
          </DialogContent>
        </Dialog>
      )}

      {p && (
        <AlertDialog
          open={confirmDelete}
          onOpenChange={(o) => {
            setConfirmDelete(o);
            setConfirmText("");
          }}
        >
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Delete {p.name}?</AlertDialogTitle>
              <AlertDialogDescription>
                This also removes the app from the cluster (Aether deletes its folder in the GitOps repository). Type{" "}
                <span className="font-mono text-foreground">{p.slug}</span> to confirm.
              </AlertDialogDescription>
            </AlertDialogHeader>
            <Input value={confirmText} onChange={(e) => setConfirmText(e.target.value)} className="font-mono" aria-label="Project slug" autoFocus />
            <AlertDialogFooter>
              <AlertDialogCancel>Cancel</AlertDialogCancel>
              <Button
                variant="destructive"
                disabled={confirmText !== p.slug || del.isPending}
                onClick={async () => {
                  try {
                    await del.mutateAsync();
                    toast.success(`${p.name} deleted`);
                    router.push("/dashboard");
                  } catch (e) {
                    toast.error(errorMessage(e));
                  }
                }}
              >
                {del.isPending ? "Deleting…" : "Delete project"}
              </Button>
            </AlertDialogFooter>
          </AlertDialogContent>
        </AlertDialog>
      )}
    </div>
  );
}

function SettingsCard({
  title,
  description,
  project,
  rows,
  footer,
}: {
  title: string;
  description: string;
  project?: Project;
  rows: (p: Project) => [string, string][];
  footer?: (p: Project) => string;
}) {
  return (
    <Card>
      <CardHeader>
        <CardTitle>{title}</CardTitle>
        <CardDescription>{description}</CardDescription>
      </CardHeader>
      <CardContent>
        {!project ? (
          <Skeleton className="h-40" />
        ) : (
          <dl className="space-y-3 text-sm">
            {rows(project).map(([k, v]) => (
              <div key={k} className="flex items-center justify-between gap-4">
                <dt className="shrink-0 text-muted-foreground">{k}</dt>
                <dd className="truncate font-mono" title={v}>
                  {v}
                </dd>
              </div>
            ))}
            {footer && <div className="border-t pt-3 text-xs text-muted-foreground">{footer(project)}</div>}
          </dl>
        )}
      </CardContent>
    </Card>
  );
}
