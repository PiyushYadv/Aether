import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { keys } from "@/lib/queries";
import type { Deployment, DeploymentList, Project } from "@/lib/types";

import { DeploymentsCard } from "./deployments-card";

const project = { id: "p1", repo_full_name: "octo/hello-go", branch: "main" } as Project;

const base: Deployment = {
  id: "d1", kind: "push", status: "built", commit_sha: "a".repeat(40), commit_message: "Add greeting", commit_author: "Ada",
  image: "ghcr.io/octo/hello-go:" + "a".repeat(40), workflow_run_id: 10, run_attempt: 1, workflow_run_url: "https://github.com/octo/hello-go/actions/runs/10",
  error: null, started_at: "2026-12-17T10:00:00Z", built_at: "2026-12-17T10:01:35Z", finished_at: null,
  gitops_commit_sha: null, gitops_commit_url: null, deploy_started_at: null, rollback_of: null,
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
      deploys_enabled: true,
      namespace: "aether-hello-abc123",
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
    expect(built.getByRole("link", { name: /Build logs/ })).toHaveAttribute("href", base.workflow_run_url);
  });

  it("explains why builds can't be read and what to do when there are none", () => {
    renderWith({ last_synced_at: null, sync_error: "Sign in with GitHub so Aether can read this repository's builds.", deployments: [], deploys_enabled: true, namespace: "n" });
    expect(screen.getByText("Problem talking to GitHub")).toBeInTheDocument();
    expect(screen.getByText(/Sign in with GitHub/)).toBeInTheDocument();
    expect(screen.getByText("No builds yet")).toBeInTheDocument();
    expect(screen.getByText(/Not checked yet/)).toBeInTheDocument();
  });

  it("marks the running deployment, links its GitOps commit and shows rollout time", () => {
    renderWith({
      last_synced_at: null, sync_error: null, deploys_enabled: true, namespace: "aether-hello-abc123",
      deployments: [
        { ...base, id: "d3", status: "failed", commit_sha: "c".repeat(40), gitops_commit_sha: "e".repeat(40), gitops_commit_url: "https://github.com/o/g/commit/" + "e".repeat(40),
          deploy_started_at: "2026-12-17T11:00:00Z", finished_at: "2026-12-17T11:02:00Z", error: "Rollout failed: Kubernetes can't pull the image. The previous version is still running." },
        { ...base, id: "d2", status: "healthy", gitops_commit_sha: "f".repeat(40), gitops_commit_url: "https://github.com/o/g/commit/" + "f".repeat(40),
          deploy_started_at: "2026-12-17T10:02:00Z", finished_at: "2026-12-17T10:02:42Z" },
      ],
    });
    const rows = screen.getAllByRole("row").slice(1);
    expect(within(rows[0]).queryByText("Running now")).not.toBeInTheDocument();
    expect(within(rows[1]).getByText("Running now")).toBeInTheDocument();
    expect(within(rows[1]).getByText("fffffff").closest("a")).toHaveAttribute("href", "https://github.com/o/g/commit/" + "f".repeat(40));
    expect(within(rows[1]).getByText(/rollout 42s/)).toBeInTheDocument();
    expect(screen.getByText("make app-forward NS=aether-hello-abc123")).toBeInTheDocument();
  });

  it("says why built images are not deployed", () => {
    renderWith({ last_synced_at: null, sync_error: null, deploys_enabled: false, namespace: "n", deployments: [base] });
    expect(screen.getByText("Built images are not being deployed")).toBeInTheDocument();
  });

  afterEach(() => vi.restoreAllMocks());

  it("offers rollback only to earlier healthy versions, and asks first", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify({ ...base, id: "rb", kind: "rollback", status: "deploying" }), { status: 201 }));
    renderWith({
      last_synced_at: null, sync_error: null, deploys_enabled: true, namespace: "n",
      deployments: [
        { ...base, id: "d3", status: "healthy", commit_sha: "3".repeat(40), image: "img:3" },
        { ...base, id: "d2", status: "failed", commit_sha: "2".repeat(40), image: "img:2" },
        { ...base, id: "d1", status: "healthy", commit_sha: "1".repeat(40), image: "img:1", commit_message: "First release" },
      ],
    });
    const rows = screen.getAllByRole("row").slice(1);
    expect(within(rows[0]).queryByRole("button", { name: /Roll back/ })).not.toBeInTheDocument(); // running now
    expect(within(rows[1]).queryByRole("button", { name: /Roll back/ })).not.toBeInTheDocument(); // never healthy
    fireEvent.click(within(rows[2]).getByRole("button", { name: /Roll back/ }));

    expect(await screen.findByText("Roll back to 1111111?")).toBeInTheDocument();
    expect(screen.getByText(/Nothing is rebuilt/)).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Roll back" }));
    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects/p1/deployments/d1/rollback", expect.objectContaining({ method: "POST" })));
  });

  it("offers no rollback while a rollout runs or deploying is off", () => {
    const deployments: Deployment[] = [
      { ...base, id: "d3", status: "deploying", image: "img:3" },
      { ...base, id: "d2", status: "healthy", image: "img:2" },
      { ...base, id: "d1", status: "healthy", image: "img:1" },
    ];
    const { unmount } = renderWith({ last_synced_at: null, sync_error: null, deploys_enabled: true, namespace: "n", deployments });
    expect(screen.queryByRole("button", { name: /Roll back/ })).not.toBeInTheDocument();
    unmount();
    renderWith({ last_synced_at: null, sync_error: null, deploys_enabled: false, namespace: "n", deployments: deployments.slice(1) });
    expect(screen.queryByRole("button", { name: /Roll back/ })).not.toBeInTheDocument();
  });

  it("labels rollbacks", () => {
    renderWith({ last_synced_at: null, sync_error: null, deploys_enabled: true, namespace: "n",
      deployments: [{ ...base, id: "rb", kind: "rollback", status: "deploying", rollback_of: "d1", workflow_run_url: null }] });
    expect(screen.getByText("Rollback to")).toBeInTheDocument();
  });
});
