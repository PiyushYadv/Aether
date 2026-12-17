import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { keys } from "@/lib/queries";
import type { AppMetrics, Project } from "@/lib/types";

import { MetricsCard } from "./metrics-card";
import { niceCeil, segments } from "./time-series-chart";

const project = { id: "p1", namespace: "aether-hello-abc123" } as Project;
const end = 1_800_000_000;

function metrics(over: Partial<AppMetrics> = {}): AppMetrics {
  return {
    prometheus: "connected", range: "1h", step_seconds: 30, start: end - 3600, end,
    cpu_millicores: [{ t: end - 60, v: 2.1 }, { t: end - 30, v: 15.4 }],
    memory_mib: [{ t: end - 60, v: 5 }, { t: end - 30, v: 5.5 }],
    restarts: [{ t: end - 60, v: 0 }, { t: end - 30, v: 2 }],
    cpu_request_millicores: 250, memory_limit_mib: 256,
    ...over,
  };
}

function renderWith(m: AppMetrics) {
  const qc = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity, retry: false, refetchInterval: false } } });
  qc.setQueryData(keys.metrics(project.id, "1h"), m);
  return render(
    <QueryClientProvider client={qc}>
      <MetricsCard project={project} />
    </QueryClientProvider>,
  );
}

describe("MetricsCard", () => {
  afterEach(() => vi.restoreAllMocks());

  it("shows the measured numbers, the request and limit lines, and a tooltip", () => {
    renderWith(metrics());
    expect(screen.getByText("15m now")).toBeInTheDocument();
    expect(screen.getByText("5.5 MiB now")).toBeInTheDocument();
    expect(screen.getByText("2 in the last 1h")).toBeInTheDocument();
    expect(screen.getByText("request 250m")).toBeInTheDocument();
    expect(screen.getByText("limit 256 MiB")).toBeInTheDocument();

    const cpu = screen.getByRole("img", { name: "CPU of the busiest pod" });
    const hit = within(cpu.parentElement!).getByTestId("chart-hit");
    vi.spyOn(hit, "getBoundingClientRect").mockReturnValue({ left: 0, width: 100 } as DOMRect);
    fireEvent.pointerMove(hit, { clientX: 100 });
    expect(within(cpu.parentElement!).getByRole("tooltip")).toHaveTextContent("15m");
  });

  it("has the same numbers as a table", () => {
    renderWith(metrics());
    fireEvent.click(screen.getByRole("button", { name: "Show table" }));
    const rows = screen.getAllByRole("row").slice(1);
    expect(rows).toHaveLength(2);
    expect(rows[0]).toHaveTextContent("15m");
    expect(rows[0]).toHaveTextContent("5.5 MiB");
    expect(rows[0]).toHaveTextContent("2");
  });

  it("asks for another range", async () => {
    const fetchMock = vi.spyOn(globalThis, "fetch").mockResolvedValue(new Response(JSON.stringify(metrics({ range: "6h" }))));
    renderWith(metrics());
    fireEvent.click(screen.getByRole("button", { name: "6h" }));
    expect(screen.getByRole("button", { name: "6h" })).toHaveAttribute("aria-pressed", "true");
    await vi.waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/api/v1/projects/p1/metrics?range=6h", expect.anything()));
  });

  it("says when Prometheus is missing instead of drawing anything", () => {
    renderWith(metrics({ prometheus: "unreachable", message: "Prometheus isn't running in the cluster. Run `make monitoring-up`.", cpu_millicores: [], memory_mib: [], restarts: [] }));
    expect(screen.getByText("Can't reach Prometheus")).toBeInTheDocument();
    expect(screen.queryByRole("img")).not.toBeInTheDocument();
  });

  it("says when there are no measurements, and when they are old", () => {
    const { unmount } = renderWith(metrics({ cpu_millicores: [], memory_mib: [], restarts: [] }));
    expect(screen.getByText("No measurements in this range")).toBeInTheDocument();
    unmount();
    renderWith(metrics({ cpu_millicores: [{ t: end - 600, v: 3 }] }));
    expect(screen.getByText("No recent data")).toBeInTheDocument();
  });
});

describe("chart helpers", () => {
  it("breaks lines where steps are missing", () => {
    const s = segments([{ t: 0, v: 1 }, { t: 30, v: 1 }, { t: 120, v: 1 }, { t: 150, v: 1 }], 30);
    expect(s.map((x) => x.length)).toEqual([2, 2]);
  });
  it("rounds axis tops to readable numbers", () => {
    expect([0, 0.7, 3, 7, 23, 260].map(niceCeil)).toEqual([1, 1, 5, 10, 25, 500]);
  });
});
