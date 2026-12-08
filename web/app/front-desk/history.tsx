"use client";

import { useState } from "react";
import { useResource } from "./api";
import { statuses, type AppointmentEvent } from "./model";

export function History({ id, instance, revision, formatTime }: { id: number; instance: string; revision: number; formatTime?: (time: Date) => string }) {
  const [open, setOpen] = useState(false);
  const [retry, setRetry] = useState(0);
  const history = useResource<AppointmentEvent[]>(open ? `appointments/${id}/events?instance=${encodeURIComponent(instance)}` : null, revision + retry);
  return <details onToggle={(event) => setOpen(event.currentTarget.open)}>
    <summary>History <span className="sr-only">for appointment {id}</span></summary>
    {history.loading && <p role="status">Loading history…</p>}
    {history.error && <p role="alert">{history.error} <button className="secondary" onClick={() => setRetry((value) => value + 1)}>Retry history</button></p>}
    {history.data && <ol className="history">{history.data.map((event) => <li key={event.id}><strong>{statuses[event.status]}</strong><time dateTime={event.recordedAt}>{formatTime?.(new Date(event.recordedAt)) ?? event.recordedAt}</time></li>)}</ol>}
  </details>;
}
