"use client";

import { AlertTriangle, Boxes, ScrollText } from "lucide-react";
import { useState } from "react";

import { EmptyState, ErrorState } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { errorMessage } from "@/lib/api";
import { formatDateTime, formatRelative } from "@/lib/format";
import { useAppStatus, usePodLogs } from "@/lib/queries";
import type { PodStatus, Project } from "@/lib/types";
import { cn } from "@/lib/utils";

/** The app as Kubernetes runs it right now: Deployment replicas and each pod. */
export function AppStatusCard({ project }: { project: Project }) {
  const status = useAppStatus(project.id);
  const [logsFor, setLogsFor] = useState<PodStatus | null>(null);
  const s = status.data;
  const d = s?.deployment;

  return (
    <Card>
      <CardHeader>
        <CardTitle>Running in Kubernetes</CardTitle>
        <CardDescription>
          Namespace <span className="font-mono">{project.namespace}</span>. Read live from the cluster every 5 seconds.
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {status.isLoading && <Skeleton className="h-24" />}
        {status.error && <ErrorState error={status.error} onRetry={() => status.refetch()} />}
        {s && s.cluster !== "connected" && (
          <Alert variant={s.cluster === "unreachable" ? "destructive" : "default"}>
            <AlertTriangle />
            <AlertTitle>{s.cluster === "unreachable" ? "Can't reach Kubernetes" : "No cluster connected"}</AlertTitle>
            <AlertDescription>{s.message}</AlertDescription>
          </Alert>
        )}
        {s?.cluster === "connected" && !d && (
          <EmptyState icon={Boxes} title="Not in the cluster" className="py-8">
            Nothing runs for this project yet. It appears here once a build is deployed.
          </EmptyState>
        )}
        {d && (
          <div className="flex flex-wrap gap-x-8 gap-y-2 text-sm">
            <Stat label="Version" value={<span className="font-mono">{d.version.slice(0, 7) || "?"}</span>} />
            <Stat label="Ready" value={`${d.ready} of ${d.replicas}`} warn={d.ready < d.replicas} />
            <Stat label="Up to date" value={`${d.updated} of ${d.replicas}`} warn={d.updated < d.replicas} />
          </div>
        )}
        {!!s?.pods.length && (
          <div className="overflow-x-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>Pod</TableHead>
                  <TableHead className="w-36">State</TableHead>
                  <TableHead className="w-24">Restarts</TableHead>
                  <TableHead className="w-28">Version</TableHead>
                  <TableHead className="w-28">Age</TableHead>
                  <TableHead className="w-20 text-right">Logs</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {s.pods.map((p) => (
                  <TableRow key={p.name} className="align-top">
                    <TableCell className="font-mono text-xs">{p.name}</TableCell>
                    <TableCell>
                      <PodState pod={p} />
                    </TableCell>
                    <TableCell className="text-sm tabular-nums">
                      {p.restarts}
                      {p.last_exit_code !== null && (
                        <div className="text-xs text-muted-foreground">
                          last exit {p.last_exit_code}
                          {p.last_exit_reason && ` (${p.last_exit_reason})`}
                        </div>
                      )}
                    </TableCell>
                    <TableCell className="font-mono text-xs">{p.version.slice(0, 7)}</TableCell>
                    <TableCell className="text-sm" title={formatDateTime(p.created_at)}>
                      {formatRelative(p.created_at)}
                    </TableCell>
                    <TableCell className="text-right">
                      <Button variant="ghost" size="sm" onClick={() => setLogsFor(p)}>
                        <ScrollText /> Logs
                      </Button>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
        )}
      </CardContent>
      {logsFor && <LogsDialog projectId={project.id} pod={logsFor} onClose={() => setLogsFor(null)} />}
    </Card>
  );
}

function Stat({ label, value, warn }: { label: string; value: React.ReactNode; warn?: boolean }) {
  return (
    <div>
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className={cn("font-medium", warn && "text-warning")}>{value}</div>
    </div>
  );
}

function PodState({ pod }: { pod: PodStatus }) {
  const label = pod.waiting_reason ?? (pod.ready ? "Ready" : pod.phase === "Running" ? "Not ready" : pod.phase);
  const good = pod.ready && !pod.waiting_reason;
  return (
    <div>
      <Badge variant="outline" className={good ? "border-success/30 bg-success/10 text-success" : "border-warning/30 bg-warning/10 text-warning"}>
        {label}
      </Badge>
      {pod.waiting_message && <p className="mt-1 max-w-xs text-xs break-words text-muted-foreground">{pod.waiting_message}</p>}
    </div>
  );
}

function LogsDialog({ projectId, pod, onClose }: { projectId: string; pod: PodStatus; onClose: () => void }) {
  const [previous, setPrevious] = useState(false);
  const [follow, setFollow] = useState(true);
  const logs = usePodLogs(projectId, pod.name, previous, follow);

  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent className="sm:max-w-4xl">
        <DialogHeader>
          <DialogTitle className="font-mono text-base">{pod.name}</DialogTitle>
          <DialogDescription>
            Last 200 lines from Kubernetes{logs.data && <>, read {formatRelative(logs.data.fetched_at)}</>}.
          </DialogDescription>
        </DialogHeader>
        <div className="flex flex-wrap items-center gap-6">
          <div className="flex items-center gap-2">
            <Switch id="follow" checked={follow && !previous} disabled={previous} onCheckedChange={setFollow} />
            <Label htmlFor="follow">Refresh every 5 s</Label>
          </div>
          {pod.restarts > 0 && (
            <div className="flex items-center gap-2">
              <Switch id="previous" checked={previous} onCheckedChange={setPrevious} />
              <Label htmlFor="previous">Before the last restart</Label>
            </div>
          )}
          <Button variant="outline" size="sm" onClick={() => logs.refetch()} disabled={logs.isFetching}>
            {logs.isFetching ? "Reading…" : "Refresh now"}
          </Button>
        </div>
        {logs.isLoading && <Skeleton className="h-64" />}
        {logs.error && <p className="text-sm text-destructive">{errorMessage(logs.error)}</p>}
        {logs.data && (
          <pre className="max-h-[60vh] overflow-auto rounded-md border bg-muted/40 p-3 font-mono text-xs leading-relaxed whitespace-pre-wrap">
            {logs.data.logs || "(no output)"}
          </pre>
        )}
      </DialogContent>
    </Dialog>
  );
}
