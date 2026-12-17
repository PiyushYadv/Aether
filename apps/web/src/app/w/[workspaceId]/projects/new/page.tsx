"use client";

import { Info } from "lucide-react";
import { useParams, useRouter } from "next/navigation";
import { toast } from "sonner";

import { ProjectForm } from "@/components/app/project-form";
import { ErrorState, PageHeader } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Card, CardContent } from "@/components/ui/card";
import { ApiError, errorMessage } from "@/lib/api";
import { can, useCreateProject, useWorkspace } from "@/lib/queries";

export default function NewProjectPage() {
  const { workspaceId } = useParams<{ workspaceId: string }>();
  const router = useRouter();
  const ws = useWorkspace(workspaceId);
  const create = useCreateProject(workspaceId);
  const fieldErrors = create.error instanceof ApiError ? create.error.fields : {};

  if (ws.error) return <ErrorState error={ws.error} />;
  if (ws.data && !can(ws.data, "project:write")) {
    return (
      <Alert className="max-w-xl">
        <AlertTitle>Read-only access</AlertTitle>
        <AlertDescription>Your role in this workspace ({ws.data.role}) can view projects but not import them.</AlertDescription>
      </Alert>
    );
  }

  return (
    <div className="space-y-8">
      <PageHeader title="Import a repository" description="Tell Aether where your code lives and how to build and run it." />
      <Alert>
        <Info />
        <AlertTitle>Manual repository entry</AlertTitle>
        <AlertDescription>
          Enter the repository as owner/name. Browsing your repositories and installing the build workflow arrive with the GitHub App integration; until then
          Aether stores the configuration but does not contact the repository.
        </AlertDescription>
      </Alert>
      <Card>
        <CardContent className="pt-6">
          <ProjectForm
            mode="create"
            submitLabel="Create project"
            fieldErrors={fieldErrors}
            pending={create.isPending}
            onCancel={() => router.back()}
            onSubmit={async (value) => {
              try {
                const p = await create.mutateAsync(value);
                toast.success(`${p.name} created with development, staging and production environments`);
                router.push(`/w/${workspaceId}/projects/${p.id}`);
              } catch (e) {
                if (!(e instanceof ApiError && Object.keys(e.fields).length)) toast.error(errorMessage(e));
              }
            }}
          />
        </CardContent>
      </Card>
    </div>
  );
}
