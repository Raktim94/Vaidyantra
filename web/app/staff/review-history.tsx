"use client";

import { useState } from "react";

type ReviewEvent = { id: number; action: string; detail: string; actorId: string; receiverId: string | null; affectedReceiverId: string | null; recordedAt: string };

export function ReviewHistory({ reviewId, onExpired }: { reviewId: number; onExpired: () => void }) {
  const [events, setEvents] = useState<ReviewEvent[] | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);

  async function load() {
    setLoading(true); setError(""); setEvents(null);
    try {
      const response = await fetch(`/api/cancellation-reviews/${reviewId}/events`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error("Review history could not be loaded. Try again.");
      setEvents(await response.json());
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Review history could not be loaded. Try again."); }
    finally { setLoading(false); }
  }

  return <div>
    <button type="button" disabled={loading} onClick={() => void load()}>{events ? "Refresh review history" : "Load review history"}</button>
    {loading && <p role="status">Loading review history…</p>}
    {error && <p role="alert">{error}</p>}
    {events && <section aria-label={`Review ${reviewId} history`}><h3>Review history</h3><ol>{events.map((event) => { const receiver = event.affectedReceiverId || (event.action === "offered" ? event.receiverId : null); return <li key={event.id}>
      {event.action} · {event.recordedAt} · staff {event.actorId} · {event.detail}
      {receiver && <> · receiver {receiver}</>}
      {!receiver && ["offered", "accepted", "declined", "unavailable"].includes(event.action) && <> · receiver not recorded</>}
    </li>; })}</ol></section>}
  </div>;
}
