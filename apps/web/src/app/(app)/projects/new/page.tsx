"use client";

import { Info } from "lucide-react";
import { useRouter } from "next/navigation";
import { toast } from "sonner";

import { ProjectForm } from "@/components/app/project-form";
import { PageHeader } from "@/components/app/states";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Card, CardContent } from "@/components/ui/card";
import { ApiError, errorMessage } from "@/lib/api";
import { useCreateProject } from "@/lib/queries";

export default function NewProjectPage() {
  const router = useRouter();
  const create = useCreateProject();
  const fieldErrors = create.error instanceof ApiError ? create.error.fields : {};

  return (
    <div className="space-y-8">
      <PageHeader title="New project" description="Tell Aether where your code lives and how to build and run it." />
      <Alert>
        <Info />
        <AlertTitle>Settings only for now</AlertTitle>
        <AlertDescription>
          Aether saves these settings but does not contact the repository yet. Connecting GitHub Actions builds is the next step of the project.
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
                toast.success(`${p.name} created`);
                router.push(`/projects/${p.id}`);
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
