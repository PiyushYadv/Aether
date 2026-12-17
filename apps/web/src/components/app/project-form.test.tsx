import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";

import { ProjectForm, emptyProject } from "./project-form";

describe("ProjectForm", () => {
  it("derives the slug from the name until the slug is edited by hand", async () => {
    const user = userEvent.setup();
    render(<ProjectForm mode="create" submitLabel="Create" onSubmit={() => {}} />);
    await user.type(screen.getByLabelText("Name"), "Payments API");
    expect(screen.getByLabelText("Slug")).toHaveValue("payments-api");

    await user.clear(screen.getByLabelText("Slug"));
    await user.type(screen.getByLabelText("Slug"), "pay");
    await user.type(screen.getByLabelText("Name"), " v2");
    expect(screen.getByLabelText("Slug")).toHaveValue("pay");
  });

  it("submits typed values", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    render(<ProjectForm mode="create" submitLabel="Create" onSubmit={onSubmit} />);
    await user.type(screen.getByLabelText("Name"), "Web");
    await user.type(screen.getByLabelText("Repository"), "octo/web");
    await user.clear(screen.getByLabelText("Container port"));
    await user.type(screen.getByLabelText("Container port"), "3000");
    await user.clear(screen.getByLabelText("Replicas"));
    await user.type(screen.getByLabelText("Replicas"), "2");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(onSubmit).toHaveBeenLastCalledWith(
      expect.objectContaining({ name: "Web", slug: "web", repo_full_name: "octo/web", port: 3000, replicas: 2, memory_mib: 256, branch: "main", dockerfile_path: "Dockerfile" }),
    );
  });

  it("shows server-side field errors next to the field", () => {
    render(<ProjectForm mode="create" submitLabel="Create" onSubmit={() => {}} fieldErrors={{ repo_full_name: "must look like owner/repository" }} />);
    expect(screen.getByText("Repository must look like owner/repository")).toBeInTheDocument();
    expect(screen.getByLabelText("Repository")).toHaveAttribute("aria-invalid", "true");
  });

  it("sends only editable fields when editing", async () => {
    const user = userEvent.setup();
    const onSubmit = vi.fn();
    // `initial` is a full Project from the API, with read-only fields the API would reject.
    const project = { ...emptyProject, name: "Web", slug: "web", repo_full_name: "octo/web", id: "p1", namespace: "aether-web-abc123", last_synced_at: null, sync_error: null, created_at: "", updated_at: "" };
    render(<ProjectForm mode="edit" submitLabel="Save" initial={project} onSubmit={onSubmit} />);
    expect(screen.queryByLabelText("Slug")).not.toBeInTheDocument();
    expect(screen.queryByLabelText("Repository")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Save" }));
    const sent = onSubmit.mock.calls[0][0];
    expect(sent).not.toHaveProperty("slug");
    expect(sent).not.toHaveProperty("repo_full_name");
    expect(Object.keys(sent).sort()).toEqual(
      ["branch", "build_context", "cpu_millicores", "dockerfile_path", "health_check_path", "memory_mib", "name", "port", "replicas", "test_command"],
    );
  });
});
