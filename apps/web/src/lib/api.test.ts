import { afterEach, describe, expect, it, vi } from "vitest";

import { ApiError, api, errorMessage } from "./api";

function mockFetch(status: number, body: string) {
  vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(status === 204 ? null : body, { status })));
}

afterEach(() => vi.unstubAllGlobals());

describe("api", () => {
  it("returns parsed JSON and sends JSON bodies same-origin", async () => {
    mockFetch(200, JSON.stringify({ id: "1" }));
    await expect(api("/me", { method: "POST", body: { a: 1 } })).resolves.toEqual({ id: "1" });
    const [url, init] = (fetch as unknown as ReturnType<typeof vi.fn>).mock.calls[0];
    expect(url).toBe("/api/v1/me");
    expect(init.credentials).toBe("same-origin");
    expect(init.headers).toEqual({ "Content-Type": "application/json" });
    expect(init.body).toBe('{"a":1}');
  });

  it("returns undefined for 204", async () => {
    mockFetch(204, "");
    await expect(api("/auth/logout", { method: "POST" })).resolves.toBeUndefined();
  });

  it("turns the API error envelope into an ApiError with fields and request id", async () => {
    mockFetch(422, JSON.stringify({ error: { code: "validation_failed", message: "Some fields are invalid.", fields: { port: "must be between 1 and 65535" }, request_id: "req-1" } }));
    const err = (await api("/x").catch((e: unknown) => e)) as ApiError;
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 422, code: "validation_failed", fields: { port: "must be between 1 and 65535" }, requestId: "req-1" });
  });

  it("explains a non-JSON 5xx (API down behind the proxy)", async () => {
    mockFetch(502, "<html>Bad Gateway</html>");
    const err = (await api("/x").catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe("unavailable");
    expect(errorMessage(err)).toMatch(/backend/);
  });

  it("explains a network failure", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new TypeError("Failed to fetch")));
    const err = (await api("/x").catch((e: unknown) => e)) as ApiError;
    expect(err).toMatchObject({ status: 0, code: "network" });
  });
});
