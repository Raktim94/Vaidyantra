"use client";

import { useEffect, useRef, useState } from "react";

type Ticket = { ticket: string; service: string; status: string };
type Display = { kind: "loading" } | { kind: "ready"; tickets: Ticket[]; updated: Date } | { kind: "error" };

// Never keep a previously loaded queue visible after a refresh fails: a stale
// display could call someone whose place has already changed.
export default function QueueDisplay() {
  const [display, setDisplay] = useState<Display>({ kind: "loading" });
  const [revision, setRevision] = useState(0);
  const visibilityEpoch = useRef(0);
  const offline = useRef(false);

  useEffect(() => {
    // Background tabs can have their timers suspended indefinitely. On return,
    // hide the old order until a fresh response arrives.
    function visibilityChanged() {
      // Invalidate in-flight responses synchronously, before React has had
      // a chance to clean up the previous polling effect.
      visibilityEpoch.current += 1;
      setDisplay({ kind: "loading" });
      if (!document.hidden) setRevision((value) => value + 1);
    }
    // A back-forward cache restore can bring back the old DOM without mounting
    // the component again. Discard it and fetch the current queue on restore.
    function pageRestored(event: PageTransitionEvent) {
      if (!event.persisted) return;
      visibilityEpoch.current += 1;
      setDisplay({ kind: "loading" });
      if (!document.hidden) setRevision((value) => value + 1);
    }
    function connectionLost() {
      offline.current = true;
      visibilityEpoch.current += 1;
      setDisplay({ kind: "error" });
    }
    function connectionRestored() {
      offline.current = false;
      visibilityEpoch.current += 1;
      setDisplay({ kind: "loading" });
      if (!document.hidden) setRevision((value) => value + 1);
    }
    document.addEventListener("visibilitychange", visibilityChanged);
    window.addEventListener("pageshow", pageRestored);
    window.addEventListener("offline", connectionLost);
    window.addEventListener("online", connectionRestored);
    return () => {
      document.removeEventListener("visibilitychange", visibilityChanged);
      window.removeEventListener("pageshow", pageRestored);
      window.removeEventListener("offline", connectionLost);
      window.removeEventListener("online", connectionRestored);
    };
  }, []);

  useEffect(() => {
    let active = true;
    let controller: AbortController | null = null;
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      // Visibility restoration starts a fresh polling effect. Avoid requests
      // while hidden, including timers that were queued before suspension.
      if (!active || document.hidden) return;
      if (offline.current) { setDisplay({ kind: "error" }); return; }
      const requestEpoch = visibilityEpoch.current;
      // A queue order is only current once this refresh has succeeded.
      if (active) setDisplay({ kind: "loading" });
      controller = new AbortController();
      const timeout = setTimeout(() => controller?.abort(), 10000);
      try {
        const response = await fetch("/api/public-queue", { cache: "no-store", signal: controller.signal });
        if (!response.ok) throw new Error("Queue unavailable");
        const data: unknown = await response.json();
        const seen = new Set<string>();
        if (!Array.isArray(data) || !data.every((item: unknown) => {
          if (!item || typeof item !== "object") return false;
          const row = item as Record<string, unknown>;
          // These fields are public only because their values come from a
          // constrained server-side vocabulary. Never render arbitrary strings
          // from a malformed response on a shared screen.
          if (typeof row.ticket !== "string" || !/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(row.ticket) ||
            (row.service !== "general" && row.service !== "follow-up") || (row.status !== "checked_in" && row.status !== "late")) return false;
          const ticket = row.ticket.toLowerCase();
          if (seen.has(ticket)) return false;
          seen.add(ticket);
          return true;
        })) throw new Error("Invalid queue response");
        if (active && requestEpoch === visibilityEpoch.current && !document.hidden) setDisplay({ kind: "ready", tickets: data as Ticket[], updated: new Date() });
      } catch {
        if (active && requestEpoch === visibilityEpoch.current && !document.hidden) setDisplay({ kind: "error" });
      } finally {
        clearTimeout(timeout);
        if (active) timer = setTimeout(refresh, 15000);
      }
    }
    void refresh();
    return () => { active = false; controller?.abort(); clearTimeout(timer); };
  }, [revision]);

  return <main className="queue-display">
    <header><p>Vaidyantra</p><h1>Outpatient queue</h1><p>Tickets are shown in current queue order.</p></header>
    {display.kind === "loading" && <p role="status">Loading the queue…</p>}
    {display.kind === "error" && <section role="alert"><h2>Queue unavailable</h2><p>Please ask reception for an update. The display will retry automatically.</p><button type="button" onClick={() => { setDisplay({ kind: "loading" }); setRevision((value) => value + 1); }}>Retry now</button></section>}
    {display.kind === "ready" && <section aria-labelledby="waiting-heading"><h2 id="waiting-heading">Waiting tickets</h2><p>Updated {display.updated.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" })}</p>
      {display.tickets.length === 0 ? <p role="status">No tickets are waiting.</p> : <ol className="queue-display-list">{display.tickets.map((item) => <li key={item.ticket}><strong>{item.ticket}</strong><span>{item.service}</span><span>{item.status === "late" ? "Late arrival" : "Checked in"}</span></li>)}</ol>}
    </section>}
  </main>;
}
