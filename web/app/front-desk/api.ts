"use client";

import { useEffect, useMemo, useState } from "react";

export class ApiError extends Error {
  constructor(message: string, public uncertain = false) { super(message); }
}

// Staff mode requires the session's CSRF token on writes. The token endpoint
// returns no content in anonymous demo mode.
let csrf: string | undefined;
async function csrfHeader(signal?: AbortSignal): Promise<Record<string, string>> {
  if (!csrf) {
    try {
      const response = await fetch("/api/staff/session", { signal, cache: "no-store" });
      if (response.status === 200) csrf = (await response.json()).csrfToken;
    } catch { /* a failed lookup leaves the write to be rejected by the server */ }
  }
  return csrf ? { "X-CSRF-Token": csrf } : {};
}

export async function api<T>(path: string, signal?: AbortSignal, change?: { method: string; data: object; key?: string; instance?: string }): Promise<T> {
  let response: Response;
  const extra = change ? await csrfHeader(signal) : {};
  try {
    response = await fetch("/api/" + path, {
      signal, cache: "no-store",
      ...(change ? { method: change.method, headers: { "Content-Type": "application/json", ...extra, ...(change.key ? { "Idempotency-Key": change.key } : {}), ...(change.instance ? { "Demo-Instance": change.instance } : {}) }, body: JSON.stringify(change.data) } : {}),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError("Connection lost. The server result is unknown.", true);
  }
  if (!response.ok) {
    if (response.status === 401 || response.status === 403) csrf = undefined;
    const issue = await response.json().catch(() => null);
    const hint = response.status === 401 ? " Sign in on the staff workspace." : "";
    throw new ApiError((issue?.error ?? "The front desk service is unavailable.") + hint, response.status >= 500);
  }
  try { return await response.json(); }
  catch { throw new ApiError("The server response could not be read. The result is unknown.", true); }
}

// Returning to an earlier filter still starts a fresh request.
export function useResource<T>(path: string | null, revision: number, query?: string) {
  const request = useMemo(() => ({ path, revision, query }), [path, revision, query]);
  const [state, setState] = useState<{ request: typeof request; data?: T; error?: string; updated?: Date }>();
  useEffect(() => {
    if (!request.path) return;
    const controller = new AbortController();
    api<T>(request.path, controller.signal, request.query === undefined ? undefined : { method: "POST", data: { query: request.query } }).then((data) => {
      if (!controller.signal.aborted) setState({ request, data, updated: new Date() });
    }).catch((error) => {
      if (!controller.signal.aborted) setState({ request, error: error instanceof Error ? error.message : "Could not load records." });
    });
    return () => controller.abort();
  }, [request]);
  const current = state?.request === request ? state : undefined;
  return { data: current?.data, error: current?.error, ready: current?.data !== undefined,
    loading: Boolean(path) && current === undefined, updated: current?.updated };
}
