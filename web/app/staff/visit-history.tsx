"use client";

import { useState } from "react";
import { useT } from "../i18n";
import { facilityClock } from "../front-desk/model";

type PriorNote = { id: number; appointmentId: number; body: string; signedAt: string; startsAt: string };

export function VisitHistory({ appointmentId, timeZone, onExpired }: { appointmentId: number; timeZone: string; onExpired: () => void }) {
  const { t } = useT();
  const clock = facilityClock(timeZone);
  const [open, setOpen] = useState(false);
  const [notes, setNotes] = useState<PriorNote[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function load() {
    setBusy(true); setError("");
    try {
      const response = await fetch(`/api/appointments/${appointmentId}/visit-history`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setNotes(await response.json());
    } catch { setError(t("Previous notes could not be loaded. Try again.")); }
    finally { setBusy(false); }
  }
  function toggle() {
    if (!open) { setOpen(true); void load(); } else setOpen(false);
  }
  return <section aria-label={t("Previous visit notes")}>
    <button type="button" className="secondary" aria-expanded={open} onClick={toggle}>{t(open ? "Hide previous notes" : "View previous notes")}</button>
    {open && <div>
      <p className="help">{t("Only earlier signed notes from your department are shown.")}</p>
      {busy && <p role="status">{t("Loading previous notes…")}</p>}
      {error && <p role="alert" className="error">{error} <button type="button" onClick={() => void load()}>{t("Try again")}</button></p>}
      {!busy && !error && notes && (notes.length === 0 ? <p className="empty-state">{t("No earlier signed notes in your department.")}</p> : <ul>{notes.map((note) => <li key={note.id}>
        <strong>{t("Visit")} {note.appointmentId}</strong> · {clock.event(new Date(note.startsAt))}
        <p className="visit-note-body">{note.body}</p>
        <p className="help">{t("Signed")} {clock.event(new Date(note.signedAt))}</p>
      </li>)}</ul>)}
      {notes?.length === 50 && <p className="help">{t("Showing the 50 most recent earlier notes.")}</p>}
    </div>}
  </section>;
}
