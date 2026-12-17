"use client";

import { ExternalLink, GitBranch } from "lucide-react";
import Link from "next/link";
import { usePathname } from "next/navigation";

import { PageHeader } from "@/components/app/states";
import { Skeleton } from "@/components/ui/skeleton";
import type { Project } from "@/lib/types";
import { cn } from "@/lib/utils";

export function ProjectHeader({ workspaceId, project, actions }: { workspaceId: string; project?: Project; actions?: React.ReactNode }) {
  const pathname = usePathname();
  const base = project ? `/w/${workspaceId}/projects/${project.id}` : "";
  const tabs = [
    { href: base, label: "Overview", exact: true },
    { href: `${base}/environments`, label: "Environments" },
  ];
  return (
    <div className="space-y-4">
      <PageHeader
        eyebrow="Project"
        title={project?.name ?? <Skeleton className="h-8 w-48" />}
        description={
          project && (
            <span className="flex flex-wrap items-center gap-x-4 gap-y-1">
              <a href={`https://github.com/${project.repo_full_name}`} target="_blank" rel="noreferrer" className="inline-flex items-center gap-1.5 font-mono hover:text-foreground">
                {project.repo_full_name} <ExternalLink className="size-3" />
              </a>
              <span className="inline-flex items-center gap-1.5 font-mono">
                <GitBranch className="size-3.5" /> {project.default_branch}
              </span>
            </span>
          )
        }
        actions={actions}
      />
      {project && (
        <nav className="-mt-px flex gap-1">
          {tabs.map((t) => {
            const active = t.exact ? pathname === t.href : pathname.startsWith(t.href);
            return (
              <Link
                key={t.href}
                href={t.href}
                className={cn("rounded-md px-3 py-1.5 text-sm", active ? "bg-accent font-medium text-foreground" : "text-muted-foreground hover:text-foreground")}
              >
                {t.label}
              </Link>
            );
          })}
        </nav>
      )}
    </div>
  );
}
