import { ExternalLink, GitBranch } from "lucide-react";

import { PageHeader } from "@/components/app/states";
import { Skeleton } from "@/components/ui/skeleton";
import type { Project } from "@/lib/types";

export function ProjectHeader({ project, actions }: { project?: Project; actions?: React.ReactNode }) {
  return (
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
              <GitBranch className="size-3.5" /> {project.branch}
            </span>
          </span>
        )
      }
      actions={actions}
    />
  );
}
