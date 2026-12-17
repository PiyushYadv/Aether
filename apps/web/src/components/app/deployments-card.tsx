"use client";

import { AlertTriangle, ExternalLink, GitCommitHorizontal, History, Info, RefreshCw, Rocket, Undo2 } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { DeploymentStatusBadge } from "@/components/app/deployment-status";
import { EmptyState, ErrorState } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { errorMessage } from "@/lib/api";
import { formatDateTime, formatDuration, formatRelative } from "@/lib/format";
import { useDeployments, useRollback, useSyncDeployments } from "@/lib/queries";
import type { Deployment, Project } from "@/lib/types";

/** Deployment history for a project, kept current by Aether's GitHub polling. */
export function DeploymentsCard({ project }: { project: Project }) {
  const list = useDeployments(project.id);
  const sync = useSyncDeployments(project.id);
  const data = list.data;
  // The newest healthy deployment is what runs now: a failed rollout leaves it running.
  const liveId = data?.deployments.find((d) => d.status === "healthy")?.id;
  const live = data?.deployments.find((d) => d.id === liveId);
  // Rollback is possible to any earlier healthy version with another image, when deploying
  // is on and no rollout is running (the API checks all of this again).
  const rolloutRunning = !!data?.deployments.some((d) => d.status === "deploying");
  const canRollBack = (d: Deployment) => !!data?.deploys_enabled && !rolloutRunning && d.status === "healthy" && d.image !== live?.image;
  const [rollbackTo, setRollbackTo] = useState<Deployment | null>(null);
  const rollback = useRollback(project.id);

  const checkNow = async () => {
    try {
      const r = await sync.mutateAsync();
      if (!r.sync_error) toast.success("Checked GitHub Actions");
    } catch (e) {
      toast.error(errorMessage(e));
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Deployments</CardTitle>
        <CardDescription>
          Builds of <span className="font-mono">{project.branch}</span> from GitHub Actions.{" "}
          {data?.last_synced_at ? <>Last checked {formatRelative(data.last_synced_at)}.</> : "Not checked yet."}
        </CardDescription>
        <CardAction>
          <Button variant="outline" size="sm" onClick={checkNow} disabled={sync.isPending}>
            <RefreshCw className={sync.isPending ? "animate-spin" : undefined} /> {sync.isPending ? "Checking…" : "Check now"}
          </Button>
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-4">
        {data?.sync_error && (
          <Alert variant="destructive">
            <AlertTriangle />
            <AlertTitle>Problem talking to GitHub</AlertTitle>
            <AlertDescription>{data.sync_error}</AlertDescription>
          </Alert>
        )}
        {data && !data.deploys_enabled && data.deployments.some((d) => d.status === "built") && (
          <Alert>
            <Info />
            <AlertTitle>Built images are not being deployed</AlertTitle>
            <AlertDescription>
              This Aether has no GitOps repository or no access to a Kubernetes cluster. Set GITOPS_REPO and run{" "}
              <code className="font-mono">make cluster-up</code>, then restart the API.
            </AlertDescription>
          </Alert>
        )}
        {list.isLoading && <Skeleton className="h-32" />}
        {list.error && <ErrorState error={list.error} onRetry={() => list.refetch()} />}
        {data?.deployments.length === 0 && (
          <EmptyState icon={Rocket} title="No builds yet" className="py-10">
            Commit the workflow below to <span className="font-mono">{project.repo_full_name}</span>, then push to{" "}
            <span className="font-mono">{project.branch}</span>. Each push shows up here within about 20 seconds.
          </EmptyState>
        )}
        {!!data?.deployments.length && (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="w-28">Status</TableHead>
                  <TableHead>Commit</TableHead>
                  <TableHead className="w-36">Started</TableHead>
                  <TableHead className="w-24">Duration</TableHead>
                  <TableHead className="w-28 text-right" />
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.deployments.map((d) => (
                  <DeploymentRow
                    key={d.id}
                    d={d}
                    repo={project.repo_full_name}
                    live={d.id === liveId}
                    onRollBack={canRollBack(d) ? () => setRollbackTo(d) : undefined}
                  />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
        {liveId && data && (
          <p className="text-xs text-muted-foreground">
            Open the running app locally: <code className="font-mono">make app-forward NS={data.namespace}</code>, then{" "}
            <span className="font-mono">http://localhost:8082</span>.
          </p>
        )}
      </CardContent>
      <AlertDialog open={!!rollbackTo} onOpenChange={(o) => !o && setRollbackTo(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Roll back to {rollbackTo?.commit_sha.slice(0, 7)}?</AlertDialogTitle>
            <AlertDialogDescription>
              Aether commits this version&apos;s image tag to the GitOps repository, and Argo CD rolls it out. Nothing is rebuilt. It stays
              until the next push to <span className="font-mono">{project.branch}</span> is built and deployed.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {rollbackTo && <p className="truncate text-sm">&ldquo;{rollbackTo.commit_message || "No message"}&rdquo;</p>}
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <Button
              disabled={rollback.isPending}
              onClick={async () => {
                if (!rollbackTo) return;
                try {
                  await rollback.mutateAsync(rollbackTo.id);
                  toast.success(`Rolling back to ${rollbackTo.commit_sha.slice(0, 7)}`);
                  setRollbackTo(null);
                } catch (e) {
                  toast.error(errorMessage(e));
                }
              }}
            >
              {rollback.isPending ? "Starting…" : "Roll back"}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </Card>
  );
}

function DeploymentRow({ d, repo, live, onRollBack }: { d: Deployment; repo: string; live: boolean; onRollBack?: () => void }) {
  const end = d.finished_at ?? d.built_at;
  return (
    <TableRow className="align-top">
      <TableCell>
        <DeploymentStatusBadge status={d.status} />
        {live && <div className="mt-1 text-xs font-medium text-success">Running now</div>}
      </TableCell>
      <TableCell className="max-w-md whitespace-normal">
        <div className="flex items-center gap-2">
          <a
            href={`https://github.com/${repo}/commit/${d.commit_sha}`}
            target="_blank"
            rel="noreferrer"
            className="inline-flex shrink-0 items-center gap-1 font-mono text-xs text-muted-foreground hover:text-foreground"
          >
            <GitCommitHorizontal className="size-3.5" />
            {d.commit_sha.slice(0, 7)}
          </a>
          {d.kind === "rollback" && (
            <span className="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-muted-foreground">
              <History className="size-3.5" /> Rollback to
            </span>
          )}
          <span className="truncate">{d.commit_message || <span className="text-muted-foreground">No message</span>}</span>
        </div>
        <div className="mt-0.5 text-xs text-muted-foreground">
          {d.commit_author && <>by {d.commit_author}</>}
          {d.run_attempt > 1 && <> · re-run, attempt {d.run_attempt}</>}
          {d.gitops_commit_sha && (
            <>
              {" · "}
              <a href={d.gitops_commit_url ?? undefined} target="_blank" rel="noreferrer" className="hover:text-foreground">
                deployed by GitOps commit <span className="font-mono">{d.gitops_commit_sha.slice(0, 7)}</span>
              </a>
              {d.deploy_started_at && d.finished_at && <> (rollout {formatDuration(d.deploy_started_at, d.finished_at)})</>}
            </>
          )}
        </div>
        {d.error && <p className="mt-1 text-xs text-destructive">{d.error}</p>}
      </TableCell>
      <TableCell className="text-sm" title={d.started_at ? formatDateTime(d.started_at) : undefined}>
        {d.started_at ? formatRelative(d.started_at) : "Queued"}
      </TableCell>
      <TableCell className="text-sm tabular-nums">{d.started_at && end ? formatDuration(d.started_at, end) : "–"}</TableCell>
      <TableCell>
        <div className="flex flex-col items-end gap-1.5">
          {onRollBack && (
            <Button variant="outline" size="sm" onClick={onRollBack}>
              <Undo2 /> Roll back
            </Button>
          )}
          {d.workflow_run_url && (
            <a href={d.workflow_run_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground">
              Build logs <ExternalLink className="size-3" />
            </a>
          )}
        </div>
      </TableCell>
    </TableRow>
  );
}
