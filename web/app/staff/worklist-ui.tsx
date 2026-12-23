"use client";

import type { ReactNode } from "react";

export function WorklistSection({ children, labelledBy }: { children: ReactNode; labelledBy?: string }) {
  return <section className="worklist" aria-labelledby={labelledBy}>{children}</section>;
}

export function InlineError({ children }: { children: ReactNode }) {
  return <p className="error" role="alert">{children}</p>;
}

export function Feedback({ error, message }: { error: string; message: string }) {
  return <>
    {error && <InlineError>{error}</InlineError>}
    <div aria-live="polite">{!error && message && <p className="success" role="status">{message}</p>}</div>
  </>;
}

export function EmptyState({ children }: { children: ReactNode }) {
  return <p className="help">{children}</p>;
}
