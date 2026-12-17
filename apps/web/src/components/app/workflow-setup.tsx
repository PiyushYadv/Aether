"use client";

import { Check, Copy, Download } from "lucide-react";
import { useState } from "react";
import { toast } from "sonner";

import { ErrorState } from "@/components/app/states";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import { useWorkflow } from "@/lib/queries";
import type { Project } from "@/lib/types";

/** Shows the GitHub Actions workflow to commit, with the steps to connect a repository. */
export function WorkflowSetup({ project, defaultOpen }: { project: Project; defaultOpen: boolean }) {
  const [open, setOpen] = useState(defaultOpen);
  const wf = useWorkflow(project.id, open);
  const [copied, setCopied] = useState(false);

  const copy = async () => {
    if (!wf.data) return;
    try {
      await navigator.clipboard.writeText(wf.data.content);
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    } catch {
      toast.error("Couldn't copy. Select the text and copy it instead.");
    }
  };

  // A file download always works, even where the browser blocks clipboard access.
  const download = () => {
    if (!wf.data) return;
    const url = URL.createObjectURL(new Blob([wf.data.content], { type: "text/yaml" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "aether.yml";
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle>Build workflow</CardTitle>
        <CardDescription>GitHub Actions runs your tests, then builds and pushes the image. Aether reads the results.</CardDescription>
        <CardAction>
          <Button variant="ghost" size="sm" onClick={() => setOpen((o) => !o)} aria-expanded={open}>
            {open ? "Hide" : "Show workflow"}
          </Button>
        </CardAction>
      </CardHeader>
      {open && (
        <CardContent className="space-y-5">
          <ol className="list-decimal space-y-1.5 pl-5 text-sm text-muted-foreground">
            <li>
              Save the file below in <span className="font-mono text-foreground">{project.repo_full_name}</span> as{" "}
              <span className="font-mono text-foreground">{wf.data?.path ?? ".github/workflows/aether.yml"}</span>.
            </li>
            <li>
              Make sure Aether&apos;s GitHub App is installed on the repository, so Aether can read its Actions runs.
            </li>
            <li>
              Push to <span className="font-mono text-foreground">{project.branch}</span>. Images go to{" "}
              <span className="font-mono text-foreground">{wf.data?.image_repository ?? "ghcr.io/…"}</span>, tagged with the commit SHA.
            </li>
          </ol>
          {wf.isLoading && <Skeleton className="h-64" />}
          {wf.error && <ErrorState error={wf.error} onRetry={() => wf.refetch()} />}
          {wf.data && (
            <div className="relative">
              <div className="absolute top-2 right-2 flex gap-2">
                <Button variant="outline" size="sm" onClick={download}>
                  <Download /> Download
                </Button>
                <Button variant="outline" size="sm" onClick={copy}>
                  {copied ? <Check /> : <Copy />} {copied ? "Copied" : "Copy"}
                </Button>
              </div>
              <pre className="max-h-[28rem] overflow-auto rounded-lg border bg-muted/40 p-4 font-mono text-xs leading-relaxed" aria-label="Workflow file">
                {wf.data.content}
              </pre>
            </div>
          )}
        </CardContent>
      )}
    </Card>
  );
}
