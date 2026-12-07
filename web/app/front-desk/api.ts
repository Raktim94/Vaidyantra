"use client";

import { useEffect, useState } from "react";

export class ApiError extends Error {
  constructor(message: string, public uncertain = false) { super(message); }
}

export async function api<T>(path: string, signal?: AbortSignal, change?: { method: string; data: object; key?: string; instance?: string }): Promise<T> {
  let response: Response;
  try {
    response = await fetch("/api/" + path, {
      signal, cache: "no-store",
      ...(change ? { method: change.method, headers: { "Content-Type": "application/json", ...(change.key ? { "Idempotency-Key": change.key } : {}), ...(change.instance ? { "Demo-Instance": change.instance } : {}) }, body: JSON.stringify(change.data) } : {}),
    });
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new ApiError("Connection lost. The server result is unknown.", true);
  }
  if (!response.ok) {
    const issue = await response.json().catch(() => null);
    throw new ApiError(issue?.error ?? "The front desk service is unavailable.", response.status >= 500);
  }
  try { return await response.json(); }
  catch { throw new ApiError("The server response could not be read. The result is unknown.", true); }
}

// A response belongs to its exact request, never to newly selected filters.
export function useResource<T>(path: string | null, revision: number) {
  const key = JSON.stringify([path, revision]);
  const [state, setState] = useState<{ key: string; data?: T; error?: string; updated?: Date }>({ key: "" });
  useEffect(() => {
    if (!path) return;
    const request = new AbortController();
    api<T>(path, request.signal).then((data) => {
      if (!request.signal.aborted) setState({ key, data, updated: new Date() });
    }).catch((error) => {
      if (!request.signal.aborted) setState({ key, error: error instanceof Error ? error.message : "Could not load records." });
    });
    return () => request.abort();
  }, [path, key]);
  const current = Boolean(path) && state.key === key;
  return { data: current ? state.data : undefined, error: current ? state.error : undefined,
    ready: current && state.data !== undefined, loading: Boolean(path) && !current, updated: current ? state.updated : undefined };
}
