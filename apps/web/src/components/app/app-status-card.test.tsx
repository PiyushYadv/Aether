import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { keys } from "@/lib/queries";
import type { AppStatus, Project } from "@/lib/types";

import { AppStatusCard } from "./app-status-card";

const project = { id: "p1", namespace: "aether-hello-abc123" } as Project;

function renderWith(status: AppStatus) {
  const qc = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false, refetchInterval: false } } });
  qc.setQueryData(keys.status(project.id), status);
  return render(
    <QueryClientProvider client={qc}>
      <AppStatusCard project={project} />
    </QueryClientProvider>,
  );
}

const sha = "f".repeat(40);

describe("AppStatusCard", () => {
  afterEach(() => vi.restoreAllMocks());

  it("shows replicas and pods as Kubernetes reports them, and opens real logs", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(
      new Response(JSON.stringify({ pod: "app-1", previous: false, tail: 200, logs: "2026-12-17T10:00:00Z listening on :8080\n", fetched_at: new Date().toISOString() })),
    );
    renderWith({
      cluster: "connected", namespace: project.namespace,
      deployment: { image: "img:" + sha, version: sha, replicas: 2, updated: 2, ready: 1, available: 1, conditions: [] },
      pods: [
        { name: "app-1", phase: "Running", ready: true, restarts: 0, created_at: new Date().toISOString(), started_at: null, image: "img:" + sha, version: sha, node: "n", last_exit_code: null },
        { name: "app-2", phase: "Running", ready: false, restarts: 3, created_at: new Date().toISOString(), started_at: null, image: "img:" + sha, version: sha, node: "n",
          waiting_reason: "CrashLoopBackOff", waiting_message: "back-off 40s restarting failed container", last_exit_code: 2, last_exit_reason: "Error" },
      ],
    });
    expect(screen.getByText("1 of 2")).toBeInTheDocument();
    const rows = screen.getAllByRole("row").slice(1);
    expect(within(rows[0]).getByText("Ready")).toBeInTheDocument();
    expect(within(rows[1]).getByText("CrashLoopBackOff")).toBeInTheDocument();
    expect(within(rows[1]).getByText("last exit 2 (Error)")).toBeInTheDocument();

    fireEvent.click(within(rows[0]).getByRole("button", { name: /Logs/ }));
    expect(await screen.findByText(/listening on :8080/)).toBeInTheDocument();
    expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects/p1/pods/app-1/logs?tail=200", expect.anything());
  });

  it("says when there is no cluster instead of showing anything made up", () => {
    renderWith({ cluster: "not_configured", message: "Aether has no access to a Kubernetes cluster.", namespace: project.namespace, deployment: null, pods: [] });
    expect(screen.getByText("No cluster connected")).toBeInTheDocument();
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
  });

  it("says when the app is not deployed", () => {
    renderWith({ cluster: "connected", namespace: project.namespace, deployment: null, pods: [] });
    expect(screen.getByText("Not in the cluster")).toBeInTheDocument();
  });
});
