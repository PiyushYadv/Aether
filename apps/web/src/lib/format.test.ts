import { describe, expect, it } from "vitest";

import { cpu, formatRelative, mem, slugify } from "./format";

describe("slugify", () => {
  // Same cases as backend/internal/workspaces/authz_test.go TestSlugify, so the form's
  // preview matches what the API will store.
  it.each([
    ["Acme Corp", "acme-corp"],
    ["dev:alice", "dev-alice"],
    ["  --Hello__World--  ", "hello-world"],
    ["a-very-long-name-that-goes-on-and-on-and-on-forever", "a-very-long-name-that-goes-on-and-on-and"],
  ])("%s → %s", (input, want) => expect(slugify(input)).toBe(want));
});

describe("units", () => {
  it("formats CPU and memory", () => {
    expect(cpu(250)).toBe("250m");
    expect(cpu(1000)).toBe("1 vCPU");
    expect(cpu(1500)).toBe("1.5 vCPU");
    expect(mem(256)).toBe("256 MiB");
    expect(mem(2048)).toBe("2 GiB");
  });
});

describe("formatRelative", () => {
  it("describes past times", () => {
    const now = new Date("2026-01-01T12:00:00Z");
    expect(formatRelative("2026-01-01T11:59:50Z", now)).toBe("just now");
    expect(formatRelative("2026-01-01T10:00:00Z", now)).toBe("2 hours ago");
    expect(formatRelative("2025-12-31T12:00:00Z", now)).toBe("yesterday");
  });
});
