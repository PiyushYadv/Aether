"use client";

import { Pencil, Rocket, Trash2 } from "lucide-react";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { toast } from "sonner";

import { EnvironmentLabel } from "@/components/app/badges";
import { ProjectForm } from "@/components/app/project-form";
import { ProjectHeader } from "@/components/app/project-header";
import { EmptyState, ErrorState } from "@/components/app/states";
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
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { ApiError, errorMessage } from "@/lib/api";
import { cpu, formatDateTime, mem } from "@/lib/format";
import { can, useDeleteProject, useProject, useUpdateProject, useWorkspace } from "@/lib/queries";

export default function ProjectOverview() {
  const { workspaceId, projectId } = useParams<{ workspaceId: string; projectId: string }>();
  const router = useRouter();
  const ws = useWorkspace(workspaceId);
  const project = useProject(workspaceId, projectId);
  const update = useUpdateProject(workspaceId, projectId);
  const del = useDeleteProject(workspaceId, projectId);
  const [editing, setEditing] = useState(false);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [confirmText, setConfirmText] = useState("");

  if (project.error) return <ErrorState error={project.error} onRetry={() => project.refetch()} />;
  const p = project.data;
  const canWrite = can(ws.data, "project:write");
  const canDelete = can(ws.data, "project:delete");

  return (
    <div className="space-y-8">
      <ProjectHeader
        workspaceId={workspaceId}
        project={p}
        actions={
          canWrite && p && (
            <Button variant="outline" onClick={() => setEditing(true)}>
              <Pencil /> Edit build settings
            </Button>
          )
        }
      />

      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="lg:col-span-2">
          <CardHeader>
            <CardTitle>Deployments</CardTitle>
            <CardDescription>Current version, health and recent releases appear here once the pipeline is connected.</CardDescription>
          </CardHeader>
          <CardContent>
            <EmptyState icon={Rocket} title="Not deployed yet" className="py-10">
              This project has never been deployed, so there is no running version, URL or replica count to show. Deployments start after the repository is
              connected through the GitHub App and the build workflow is installed.
            </EmptyState>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Build configuration</CardTitle>
            <CardDescription>Used by the CI workflow and Kubernetes probes.</CardDescription>
          </CardHeader>
          <CardContent>
            {!p ? (
              <Skeleton className="h-40" />
            ) : (
              <dl className="space-y-3 text-sm">
                {[
                  ["Dockerfile", p.dockerfile_path],
                  ["Build context", p.build_context],
                  ["Container port", String(p.port)],
                  ["Health check", p.health_check_path],
                  ["Slug", p.slug],
                ].map(([k, v]) => (
                  <div key={k} className="flex items-center justify-between gap-4">
                    <dt className="text-muted-foreground">{k}</dt>
                    <dd className="truncate font-mono">{v}</dd>
                  </div>
                ))}
                <div className="flex items-center justify-between gap-4 border-t pt-3">
                  <dt className="text-muted-foreground">Last updated</dt>
                  <dd>{formatDateTime(p.updated_at)}</dd>
                </div>
              </dl>
            )}
          </CardContent>
        </Card>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Environments</CardTitle>
          <CardDescription>Each environment has its own namespace, branch, resources and variables.</CardDescription>
          <CardAction>
          {p && (
            <Button variant="outline" size="sm" asChild>
              <Link href={`/w/${workspaceId}/projects/${projectId}/environments`}>Configure</Link>
            </Button>
          )}
          </CardAction>
        </CardHeader>
        <CardContent>
          {!p ? (
            <Skeleton className="h-32" />
          ) : (
            <div className="overflow-x-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>Environment</TableHead>
                    <TableHead>Branch</TableHead>
                    <TableHead>Namespace</TableHead>
                    <TableHead>Replicas</TableHead>
                    <TableHead>CPU</TableHead>
                    <TableHead>Memory</TableHead>
                    <TableHead>Auto-deploy</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {p.environments?.map((e) => (
                    <TableRow key={e.name}>
                      <TableCell><EnvironmentLabel name={e.name} /></TableCell>
                      <TableCell className="font-mono text-xs">{e.branch}</TableCell>
                      <TableCell className="font-mono text-xs text-muted-foreground">{e.namespace}</TableCell>
                      <TableCell className="tabular-nums">{e.min_replicas}–{e.max_replicas}</TableCell>
                      <TableCell className="tabular-nums">{cpu(e.cpu_request_millicores)} / {cpu(e.cpu_limit_millicores)}</TableCell>
                      <TableCell className="tabular-nums">{mem(e.memory_request_mib)} / {mem(e.memory_limit_mib)}</TableCell>
                      <TableCell>{e.auto_deploy ? "On" : "Off"}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
        </CardContent>
      </Card>

      {canDelete && p && (
        <Card className="border-destructive/30">
          <CardHeader>
            <CardTitle>Delete project</CardTitle>
            <CardDescription>Removes the project, its environments and variables from Aether. This cannot be undone.</CardDescription>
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
          <DialogContent className="sm:max-w-2xl">
            <DialogHeader>
              <DialogTitle>Edit build settings</DialogTitle>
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
                  toast.success("Build settings saved");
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
        <AlertDialog open={confirmDelete} onOpenChange={(o) => { setConfirmDelete(o); setConfirmText(""); }}>
          <AlertDialogContent>
            <AlertDialogHeader>
              <AlertDialogTitle>Delete {p.name}?</AlertDialogTitle>
              <AlertDialogDescription>
                Type <span className="font-mono text-foreground">{p.slug}</span> to confirm. Environments and all variables, including secrets, are deleted.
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
                    router.push(`/w/${workspaceId}`);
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
