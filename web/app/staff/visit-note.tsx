"use client";

import { useEffect, useRef, useState } from "react";
import { useT } from "../i18n";
import { useSite } from "../site";

type Note = { id: number; appointmentId: number; body: string; signedAt: string };

// A doctor writes one note for a handed-off visit and signs it. A signed note cannot be
// edited, and reception cannot read it. Synthetic demo only.
export function VisitNote({ appointmentId, instance, csrf, onExpired }: { appointmentId: number; instance: string; csrf: string; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [note, setNote] = useState<Note | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A retry of the same text reuses its key, so a lost response cannot sign a second note.
  const pending = useRef<{ text: string; key: string } | null>(null);

  useEffect(() => {
    let active = true;
    (async () => {
      try {
        const response = await fetch(`/api/appointments/${appointmentId}/visit-note`, { cache: "no-store" });
        if (!active) return;
        if (response.status === 401) { onExpired(); return; }
        if (response.status === 404) { setNote(null); return; }
        if (!response.ok) throw new Error();
        setNote(await response.json());
      } catch {
        if (active) { setLoadFailed(true); setError(t("The visit note could not be loaded. Refresh to retry.")); }
      } finally {
        if (active) setLoading(false);
      }
    })();
    return () => { active = false; };
  }, [appointmentId]);

  async function sign() {
    const body = draft.trim();
    if (busy || body.length === 0) return;
    if (!pending.current || pending.current.text !== body) pending.current = { text: body, key: crypto.randomUUID() };
    setBusy(true); setError("");
    try {
      const response = await fetch(`/api/appointments/${appointmentId}/visit-note`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": pending.current.key }, body: JSON.stringify({ body }) });
      if (response.status === 401) { onExpired(); return; }
      const payload = await response.json().catch(() => null);
      if (response.ok) { setNote(payload); setDraft(""); pending.current = null; return; }
      setError(payload?.error ?? t("The note was not signed. Refresh and check before trying again."));
    } catch {
      setError(t("The result is unknown. Refresh before signing again."));
    } finally {
      setBusy(false);
    }
  }

  if (loading) return <div className="visit-note"><p role="status" className="help">{t("Loading visit note…")}</p></div>;
  if (loadFailed) return <div className="visit-note"><p role="alert" className="error">{error}</p></div>;
  if (note) return <div className="visit-note">
    <h4>{t("Signed visit note")}</h4>
    <p className="help">{t("Signed")} {new Date(note.signedAt).toLocaleString()} · {t("This note cannot be changed.")}</p>
    <p className="visit-note-body">{note.body}</p>
  </div>;
  return <div className="visit-note">
    <h4>{t("Visit note")}</h4>
    <p className="help">{demo ? t("Write the note, then sign it. A signed note cannot be edited. Synthetic demo only: do not type real patient details.") : t("Write the note, then sign it. A signed note cannot be edited.")}</p>
    <label>{t("Note")}<textarea rows={4} maxLength={1000} value={draft} onChange={(event) => setDraft(event.target.value)} /></label>
    <p className="help">{draft.length} / 1000</p>
    {error && <p role="alert" className="error">{error}</p>}
    <button disabled={busy || draft.trim().length === 0} onClick={() => void sign()}>{busy ? t("Signing…") : t("Sign note")}</button>
  </div>;
}
