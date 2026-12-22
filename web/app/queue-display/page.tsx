"use client";

import { useEffect, useState } from "react";

type Ticket = { ticket: string; service: string; status: string };
type Display = { kind: "loading" } | { kind: "ready"; tickets: Ticket[]; updated: Date } | { kind: "error" };

// Never keep a previously loaded queue visible after a refresh fails: a stale
// display could call someone whose place has already changed.
export default function QueueDisplay() {
  const [display, setDisplay] = useState<Display>({ kind: "loading" });
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    let active = true;
    let controller: AbortController | null = null;
    let timer: ReturnType<typeof setTimeout>;
    async function refresh() {
      controller = new AbortController();
      const timeout = setTimeout(() => controller?.abort(), 10000);
      try {
        const response = await fetch("/api/public-queue", { cache: "no-store", signal: controller.signal });
        if (!response.ok) throw new Error("Queue unavailable");
        const data: unknown = await response.json();
        if (!Array.isArray(data) || !data.every((item: unknown) => {
          if (!item || typeof item !== "object") return false;
          const row = item as Record<string, unknown>;
          return typeof row.ticket === "string" && typeof row.service === "string" && (row.status === "checked_in" || row.status === "late");
        })) throw new Error("Invalid queue response");
        if (active) setDisplay({ kind: "ready", tickets: data as Ticket[], updated: new Date() });
      } catch {
        if (active) setDisplay({ kind: "error" });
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
