"use client";

import { Activity, AlertTriangle } from "lucide-react";
import { useState } from "react";

import { EmptyState, ErrorState } from "@/components/app/states";
import { clock, TimeSeriesChart } from "@/components/app/time-series-chart";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useAppMetrics } from "@/lib/queries";
import type { AppMetrics, MetricPoint, MetricRange, Project } from "@/lib/types";
import { cn } from "@/lib/utils";

const RANGES: MetricRange[] = ["15m", "1h", "6h", "24h"];

const millicores = (v: number) => (v >= 1000 ? `${+(v / 1000).toFixed(2)} cores` : `${+v.toFixed(v < 10 ? 1 : 0)}m`);
const mib = (v: number) => (v >= 1024 ? `${+(v / 1024).toFixed(2)} GiB` : `${+v.toFixed(v < 10 ? 1 : 0)} MiB`);
const count = (v: number) => `${+v.toFixed(0)}`;

/** CPU, memory and restarts of the project's app, measured by Prometheus. */
export function MetricsCard({ project }: { project: Project }) {
  const [range, setRange] = useState<MetricRange>("1h");
  const [table, setTable] = useState(false);
  const q = useAppMetrics(project.id, range);
  const m = q.data;
  const hasData = !!m && (m.cpu_millicores.length > 0 || m.memory_mib.length > 0);

  return (
    <Card>
      <CardHeader className="flex flex-row flex-wrap items-start justify-between gap-3">
        <div className="space-y-1.5">
          <CardTitle>Resource use</CardTitle>
          <CardDescription>Measured by Prometheus every 15 seconds. CPU and memory are the busiest pod&apos;s.</CardDescription>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div role="group" aria-label="Time range" className="flex rounded-md border p-0.5">
            {RANGES.map((r) => (
              <Button
                key={r}
                size="sm"
                variant={r === range ? "secondary" : "ghost"}
                aria-pressed={r === range}
                className="h-7 px-2.5"
                onClick={() => setRange(r)}
              >
                {r}
              </Button>
            ))}
          </div>
          <Button size="sm" variant="outline" className="h-8" aria-pressed={table} onClick={() => setTable(!table)} disabled={!hasData}>
            {table ? "Show charts" : "Show table"}
          </Button>
        </div>
      </CardHeader>
      <CardContent className={cn("space-y-4", q.isPlaceholderData && "opacity-60 transition-opacity")}>
        {q.isLoading && <Skeleton className="h-40" />}
        {q.error && <ErrorState error={q.error} onRetry={() => q.refetch()} />}
        {m && m.prometheus !== "connected" && (
          <Alert variant={m.prometheus === "unreachable" ? "destructive" : "default"}>
            <AlertTriangle />
            <AlertTitle>{m.prometheus === "unreachable" ? "Can't reach Prometheus" : "No metrics"}</AlertTitle>
            <AlertDescription>{m.message}</AlertDescription>
          </Alert>
        )}
        {m?.prometheus === "connected" && !hasData && (
          <EmptyState icon={Activity} title="No measurements in this range" className="py-8">
            Prometheus has nothing for this app from the last {range}. Charts fill in once the app runs.
          </EmptyState>
        )}
        {m?.prometheus === "connected" && hasData && (table ? <MetricsTable m={m} /> : <Charts m={m} />)}
      </CardContent>
    </Card>
  );
}

function Charts({ m }: { m: AppMetrics }) {
  const common = { start: m.start, end: m.end, step: m.step_seconds };
  const restarts = m.restarts.reduce((s, p) => s + p.v, 0);
  return (
    <div className="grid gap-6 lg:grid-cols-3">
      <Panel title="CPU" headline={latest(m.cpu_millicores, m, millicores)}>
        <TimeSeriesChart
          label="CPU of the busiest pod"
          kind="line"
          points={m.cpu_millicores}
          format={millicores}
          reference={m.cpu_request_millicores != null ? { label: "request", value: m.cpu_request_millicores } : null}
          minMax={10}
          {...common}
        />
      </Panel>
      <Panel title="Memory" headline={latest(m.memory_mib, m, mib)}>
        <TimeSeriesChart
          label="Memory of the busiest pod"
          kind="line"
          points={m.memory_mib}
          format={mib}
          reference={m.memory_limit_mib != null ? { label: "limit", value: m.memory_limit_mib } : null}
          minMax={16}
          {...common}
        />
      </Panel>
      <Panel title="Restarts" headline={`${restarts} in the last ${m.range}`}>
        <TimeSeriesChart label="Container restarts" kind="bars" points={m.restarts} format={count} minMax={1} {...common} />
      </Panel>
    </div>
  );
}

function Panel({ title, headline, children }: { title: string; headline: string; children: React.ReactNode }) {
  return (
    <section className="min-w-0 space-y-1">
      <h3 className="text-sm text-muted-foreground">{title}</h3>
      <p className="text-lg font-semibold tabular-nums">{headline}</p>
      {children}
    </section>
  );
}

/** The newest value, if it is recent (within two steps of the end of the range). */
function latest(points: MetricPoint[], m: AppMetrics, format: (v: number) => string) {
  const p = points.at(-1);
  if (!p || m.end - p.t > 2 * m.step_seconds) return "No recent data";
  return `${format(p.v)} now`;
}

/** The same numbers as the charts, one row per step, newest first. */
function MetricsTable({ m }: { m: AppMetrics }) {
  const rows = new Map<number, { cpu?: number; mem?: number; restarts?: number }>();
  const put = (pts: MetricPoint[], key: "cpu" | "mem" | "restarts") =>
    pts.forEach((p) => rows.set(p.t, { ...rows.get(p.t), [key]: p.v }));
  put(m.cpu_millicores, "cpu");
  put(m.memory_mib, "mem");
  put(m.restarts, "restarts");
  const sorted = [...rows.entries()].sort((a, b) => b[0] - a[0]);
  const cell = (v: number | undefined, f: (v: number) => string) => (v === undefined ? <span className="text-muted-foreground">–</span> : f(v));
  return (
    <div className="max-h-80 overflow-auto rounded-md border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>Time</TableHead>
            <TableHead className="text-right">CPU</TableHead>
            <TableHead className="text-right">Memory</TableHead>
            <TableHead className="text-right">Restarts</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {sorted.map(([t, r]) => (
            <TableRow key={t}>
              <TableCell className="tabular-nums">{clock(t, true)}</TableCell>
              <TableCell className="text-right tabular-nums">{cell(r.cpu, millicores)}</TableCell>
              <TableCell className="text-right tabular-nums">{cell(r.mem, mib)}</TableCell>
              <TableCell className="text-right tabular-nums">{cell(r.restarts, count)}</TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}
