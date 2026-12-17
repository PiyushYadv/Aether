"use client";

import { FolderGit2, GitBranch, Plus } from "lucide-react";
import Link from "next/link";

import { CardsSkeleton, EmptyState, ErrorState, PageHeader, Stat } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { formatRelative } from "@/lib/format";
import { useMe, useProjects } from "@/lib/queries";

export default function Dashboard() {
  const me = useMe();
  const projects = useProjects();
  const newProject = (
    <Button asChild>
      <Link href="/projects/new">
        <Plus /> New project
      </Link>
    </Button>
  );
  const replicas = projects.data?.reduce((n, p) => n + p.replicas, 0);

  return (
    <div className="space-y-8">
      <PageHeader eyebrow="Overview" title={me.data ? `Hi, ${me.data.name || me.data.login}` : "…"} description="Your applications on Aether." actions={newProject} />

      <div className="grid gap-3 sm:grid-cols-2">
        <Stat label="Projects" value={projects.data?.length ?? "–"} />
        <Stat label="Configured replicas" value={replicas ?? "–"} hint="Desired pods across all projects" />
      </div>

      <section className="space-y-4">
        <h2 className="text-sm font-medium text-muted-foreground">Projects</h2>
        {projects.isLoading && <CardsSkeleton />}
        {projects.error && <ErrorState error={projects.error} onRetry={() => projects.refetch()} />}
        {projects.data?.length === 0 && (
          <EmptyState icon={FolderGit2} title="No projects yet" action={newProject}>
            Add a GitHub repository that contains a Dockerfile. Aether keeps its build and runtime settings and deploys it to its own Kubernetes namespace.
          </EmptyState>
        )}
        {!!projects.data?.length && (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {projects.data.map((p) => (
              <Link key={p.id} href={`/projects/${p.id}`} className="group">
                <Card className="h-full transition-colors group-hover:border-primary/40">
                  <CardHeader>
                    <CardTitle className="flex items-center gap-2">
                      <FolderGit2 className="size-4 text-primary" />
                      <span className="truncate">{p.name}</span>
                    </CardTitle>
                    <CardDescription className="truncate font-mono text-xs">{p.repo_full_name}</CardDescription>
                  </CardHeader>
                  <CardContent className="flex items-center justify-between text-xs text-muted-foreground">
                    <span className="inline-flex items-center gap-1.5">
                      <GitBranch className="size-3.5" /> {p.branch}
                    </span>
                    <span>Created {formatRelative(p.created_at)}</span>
                  </CardContent>
                </Card>
              </Link>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
