import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { keys } from "@/lib/queries";
import type { Deployment, DeploymentList, Project } from "@/lib/types";

import { DeploymentsCard } from "./deployments-card";

const project = { id: "p1", repo_full_name: "octo/hello-go", branch: "main" } as Project;

const base: Deployment = {
  id: "d1", kind: "push", status: "built", commit_sha: "a".repeat(40), commit_message: "Add greeting", commit_author: "Ada",
  image: "ghcr.io/octo/hello-go:" + "a".repeat(40), workflow_run_id: 10, run_attempt: 1, workflow_run_url: "https://github.com/octo/hello-go/actions/runs/10",
  error: null, started_at: "2026-12-17T10:00:00Z", built_at: "2026-12-17T10:01:35Z", finished_at: null,
  created_at: "2026-12-17T10:00:00Z", updated_at: "2026-12-17T10:01:35Z",
};

function renderWith(list: DeploymentList) {
  const qc = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false } } });
  qc.setQueryData(keys.deployments(project.id), list);
  return render(
    <QueryClientProvider client={qc}>
      <DeploymentsCard project={project} />
    </QueryClientProvider>,
  );
}

describe("DeploymentsCard", () => {
  it("lists builds with status, commit, measured duration and the failure reason", () => {
    renderWith({
      last_synced_at: new Date().toISOString(),
      sync_error: null,
      deployments: [
        { ...base, id: "d2", status: "failed", commit_sha: "b".repeat(40), commit_message: "Break tests", built_at: null,
          finished_at: "2026-12-17T10:00:40Z", error: "Tests failed, so no image was built. Nothing was deployed.", run_attempt: 2 },
        base,
      ],
    });
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows).toHaveLength(2);
    const failed = within(rows[0]);
    expect(failed.getByText("Failed")).toBeInTheDocument();
    expect(failed.getByText("bbbbbbb")).toHaveAttribute("href", "https://github.com/octo/hello-go/commit/" + "b".repeat(40));
    expect(failed.getByText(/Tests failed/)).toBeInTheDocument();
    expect(failed.getByText(/attempt 2/)).toBeInTheDocument();
    expect(failed.getByText("40s")).toBeInTheDocument();
    const built = within(rows[1]);
    expect(built.getByText("Built")).toBeInTheDocument();
    expect(built.getByText("1m 35s")).toBeInTheDocument();
    expect(built.getByRole("link", { name: /Logs/ })).toHaveAttribute("href", base.workflow_run_url);
  });

  it("explains why builds can't be read and what to do when there are none", () => {
    renderWith({ last_synced_at: null, sync_error: "Sign in with GitHub so Aether can read this repository's builds.", deployments: [] });
    expect(screen.getByText("Can't read builds from GitHub")).toBeInTheDocument();
    expect(screen.getByText(/Sign in with GitHub/)).toBeInTheDocument();
    expect(screen.getByText("No builds yet")).toBeInTheDocument();
    expect(screen.getByText(/Not checked yet/)).toBeInTheDocument();
  });
});
