// Thin fetch wrapper for the Aether API. All calls go to the same origin (/api/v1/...),
// which Next.js proxies to the Go server, so the HttpOnly session cookie rides along
// automatically and is never visible to this code.

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public fields: Record<string, string> = {},
    public requestId?: string,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export async function api<T>(path: string, init: { method?: Method; body?: unknown; signal?: AbortSignal } = {}): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, {
      method: init.method ?? "GET",
      credentials: "same-origin",
      headers: init.body !== undefined ? { "Content-Type": "application/json" } : undefined,
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
      signal: init.signal,
    });
  } catch (e) {
    if ((e as Error).name === "AbortError") throw e;
    throw new ApiError(0, "network", "Can't reach the Aether API. Check that the backend is running.");
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown = undefined;
  try {
    data = text ? JSON.parse(text) : undefined;
  } catch {
    // Non-JSON (e.g. the proxy's own 502 page) falls through to the generic error below.
  }
  if (!res.ok) {
    const err = (data as { error?: { code?: string; message?: string; fields?: Record<string, string>; request_id?: string } })?.error;
    if (err?.code) throw new ApiError(res.status, err.code, err.message ?? "Request failed.", err.fields ?? {}, err.request_id);
    if (res.status >= 500) throw new ApiError(res.status, "unavailable", "The Aether API is unavailable right now. Is the backend running?");
    throw new ApiError(res.status, "unknown", `Request failed with status ${res.status}.`);
  }
  return data as T;
}

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) {
    const fieldText = Object.entries(e.fields)
      .filter(([k]) => k === "_")
      .map(([, v]) => v);
    return [e.message, ...fieldText].join(" ");
  }
  return e instanceof Error ? e.message : "Something went wrong.";
}
