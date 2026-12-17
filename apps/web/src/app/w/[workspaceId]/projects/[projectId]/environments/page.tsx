"use client";

import { useParams } from "next/navigation";

import { EnvironmentLabel } from "@/components/app/badges";
import { EnvironmentForm } from "@/components/app/environment-form";
import { ProjectHeader } from "@/components/app/project-header";
import { ErrorState } from "@/components/app/states";
import { VariablesPanel } from "@/components/app/variables-panel";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { can, useProject, useWorkspace } from "@/lib/queries";
import { ENVIRONMENTS } from "@/lib/types";

export default function EnvironmentsPage() {
  const { workspaceId, projectId } = useParams<{ workspaceId: string; projectId: string }>();
  const ws = useWorkspace(workspaceId);
  const project = useProject(workspaceId, projectId);
  if (project.error) return <ErrorState error={project.error} onRetry={() => project.refetch()} />;
  const readOnly = !can(ws.data, "project:write");

  return (
    <div className="space-y-8">
      <ProjectHeader workspaceId={workspaceId} project={project.data} />
      {!project.data ? (
        <Skeleton className="h-96" />
      ) : (
        <Tabs defaultValue="development">
          <TabsList>
            {ENVIRONMENTS.map((e) => (
              <TabsTrigger key={e} value={e}>
                <EnvironmentLabel name={e} />
              </TabsTrigger>
            ))}
          </TabsList>
          {project.data.environments?.map((env) => (
            <TabsContent key={env.name} value={env.name} className="mt-6 space-y-6">
              <Card>
                <CardHeader>
                  <CardTitle>Runtime configuration</CardTitle>
                  <CardDescription>Resource requests are what the scheduler reserves; limits are the hard cap. Replicas bound the autoscaler.</CardDescription>
                </CardHeader>
                <CardContent>
                  <EnvironmentForm key={env.updated_at} workspaceId={workspaceId} projectId={projectId} env={env} readOnly={readOnly} />
                </CardContent>
              </Card>
              <Card>
                <CardHeader>
                  <CardTitle>Environment variables</CardTitle>
                  <CardDescription>All values are encrypted at rest with AES-256-GCM. Secret values are write-only.</CardDescription>
                </CardHeader>
                <CardContent>
                  <VariablesPanel workspaceId={workspaceId} projectId={projectId} env={env.name} readOnly={readOnly} />
                </CardContent>
              </Card>
            </TabsContent>
          ))}
        </Tabs>
      )}
    </div>
  );
}
