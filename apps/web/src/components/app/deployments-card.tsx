"use client";

import { AlertTriangle, ExternalLink, GitCommitHorizontal, RefreshCw, Rocket } from "lucide-react";
import { toast } from "sonner";

import { DeploymentStatusBadge } from "@/components/app/deployment-status";
import { EmptyState, ErrorState } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { errorMessage } from "@/lib/api";
import { formatDateTime, formatDuration, formatRelative } from "@/lib/format";
import { useDeployments, useSyncDeployments } from "@/lib/queries";
import type { Deployment, Project } from "@/lib/types";

/** Deployment history for a project, kept current by Aether's GitHub polling. */
export function DeploymentsCard({ project }: { project: Project }) {
  const list = useDeployments(project.id);
  const sync = useSyncDeployments(project.id);
  const data = list.data;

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
            <AlertTitle>Can&apos;t read builds from GitHub</AlertTitle>
            <AlertDescription>{data.sync_error}</AlertDescription>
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
                  <TableHead className="w-20 text-right">Run</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {data.deployments.map((d) => (
                  <DeploymentRow key={d.id} d={d} repo={project.repo_full_name} />
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function DeploymentRow({ d, repo }: { d: Deployment; repo: string }) {
  const end = d.finished_at ?? d.built_at;
  return (
    <TableRow className="align-top">
      <TableCell>
        <DeploymentStatusBadge status={d.status} />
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
          <span className="truncate">{d.commit_message || <span className="text-muted-foreground">No message</span>}</span>
        </div>
        <div className="mt-0.5 text-xs text-muted-foreground">
          {d.commit_author && <>by {d.commit_author}</>}
          {d.run_attempt > 1 && <> · re-run, attempt {d.run_attempt}</>}
        </div>
        {d.error && <p className="mt-1 text-xs text-destructive">{d.error}</p>}
      </TableCell>
      <TableCell className="text-sm" title={d.started_at ? formatDateTime(d.started_at) : undefined}>
        {d.started_at ? formatRelative(d.started_at) : "Queued"}
      </TableCell>
      <TableCell className="text-sm tabular-nums">{d.started_at && end ? formatDuration(d.started_at, end) : "–"}</TableCell>
      <TableCell className="text-right">
        {d.workflow_run_url && (
          <a href={d.workflow_run_url} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1 text-xs text-muted-foreground hover:text-foreground">
            Logs <ExternalLink className="size-3" />
          </a>
        )}
      </TableCell>
    </TableRow>
  );
}
