"use client";

import type { ReactNode } from "react";

export function WorklistSection({ children, labelledBy }: { children: ReactNode; labelledBy?: string }) {
  return <section className="worklist" aria-labelledby={labelledBy}>{children}</section>;
}

// On long pages a result can appear far from the button that caused it. Used as a ref,
// this brings it into view once, when it appears.
export function reveal(node: HTMLElement | null) {
  if (!node) return;
  node.scrollIntoView({ block: "nearest" });
}
export function revealAndFocus(node: HTMLElement | null) {
  if (!node || node.contains(document.activeElement)) return;
  reveal(node);
  node.querySelector<HTMLElement>("input, select, textarea, button")?.focus({ preventScroll: true });
}

export class SessionExpired extends Error {}

export function InlineError({ children }: { children: ReactNode }) {
  return <p ref={reveal} className="error" role="alert">{children}</p>;
}

export function Feedback({ error, message }: { error: string; message: string }) {
  return <>
    {error && <InlineError>{error}</InlineError>}
    <div aria-live="polite">{!error && message && <p ref={reveal} className="success" role="status">{message}</p>}</div>
  </>;
}

export function EmptyState({ children }: { children: ReactNode }) {
  return <p className="help">{children}</p>;
}
