"use client";

import { FolderGit2, GitBranch, Plus } from "lucide-react";
import Link from "next/link";
import { useParams } from "next/navigation";

import { RoleBadge } from "@/components/app/badges";
import { CardsSkeleton, EmptyState, ErrorState, PageHeader, Stat } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { can, useMembers, useProjects, useWorkspace } from "@/lib/queries";
import { formatRelative } from "@/lib/format";

export default function WorkspaceOverview() {
  const { workspaceId } = useParams<{ workspaceId: string }>();
  const ws = useWorkspace(workspaceId);
  const projects = useProjects(workspaceId);
  const members = useMembers(workspaceId);

  if (ws.error) return <ErrorState error={ws.error} onRetry={() => ws.refetch()} />;
  const canWrite = can(ws.data, "project:write");
  const newProject = canWrite && (
    <Button asChild>
      <Link href={`/w/${workspaceId}/projects/new`}>
        <Plus /> Import repository
      </Link>
    </Button>
  );

  return (
    <div className="space-y-8">
      <PageHeader
        eyebrow={ws.data?.is_personal ? "Personal workspace" : "Team workspace"}
        title={ws.data?.name ?? "…"}
        description={ws.data && <span className="inline-flex items-center gap-2">Your role <RoleBadge role={ws.data.role} /></span>}
        actions={newProject}
      />

      <div className="grid gap-3 sm:grid-cols-3">
        <Stat label="Projects" value={projects.data?.length ?? "–"} />
        <Stat label="Environments" value={projects.data ? projects.data.length * 3 : "–"} hint="development · staging · production" />
        <Stat label="Members" value={members.data?.length ?? "–"} />
      </div>

      <section className="space-y-4">
        <h2 className="text-sm font-medium text-muted-foreground">Projects</h2>
        {projects.isLoading && <CardsSkeleton />}
        {projects.error && <ErrorState error={projects.error} onRetry={() => projects.refetch()} />}
        {projects.data?.length === 0 && (
          <EmptyState icon={FolderGit2} title="No projects yet" action={newProject}>
            {canWrite
              ? "Import a repository that contains a Dockerfile. Aether creates development, staging and production environments for it."
              : "A developer or owner of this workspace can import the first repository."}
          </EmptyState>
        )}
        {!!projects.data?.length && (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {projects.data.map((p) => (
              <Link key={p.id} href={`/w/${workspaceId}/projects/${p.id}`} className="group">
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
                      <GitBranch className="size-3.5" /> {p.default_branch}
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
