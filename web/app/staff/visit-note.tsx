"use client";

import { useEffect, useRef, useState } from "react";
import { useT } from "../i18n";
import { useSite } from "../site";

type Note = { id: number; appointmentId: number; body: string; signedAt: string };

// A doctor writes one note for a handed-off visit and signs it. A signed note cannot be
// edited, and reception cannot read it. Synthetic demo only.
export function VisitNote({ appointmentId, instance, csrf, onExpired, onUnsigned }: { onUnsigned?: (value: boolean) => void; appointmentId: number; instance: string; csrf: string; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [note, setNote] = useState<Note | null>(null);
  const [loading, setLoading] = useState(true);
  const [loadFailed, setLoadFailed] = useState(false);
  const [draft, setDraft] = useState({ complaint: "", findings: "", diagnosis: "", plan: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A retry of the same text reuses its key, so a lost response cannot sign a second note.
  const pending = useRef<{ text: string; key: string } | null>(null);

  // The draft lives only on this screen, so ask before a reload or close drops it.
  const unsigned = !note && Object.values(draft).some((value) => value.trim());
  useEffect(() => {
    onUnsigned?.(unsigned);
    if (!unsigned) return;
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", warn);
    return () => { window.removeEventListener("beforeunload", warn); onUnsigned?.(false); };
  }, [unsigned]);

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
    const fields = { complaint: draft.complaint.trim(), findings: draft.findings.trim(), diagnosis: draft.diagnosis.trim(), plan: draft.plan.trim() };
    if (busy || Object.values(fields).some((value) => !value)) return;
    const text = JSON.stringify(fields);
    if (!pending.current || pending.current.text !== text) pending.current = { text, key: crypto.randomUUID() };
    setBusy(true); setError("");
    try {
      const response = await fetch(`/api/appointments/${appointmentId}/visit-note`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": pending.current.key }, body: text });
      if (response.status === 401) { onExpired(); return; }
      const payload = await response.json().catch(() => null);
      if (response.ok) { setNote(payload); setDraft({ complaint: "", findings: "", diagnosis: "", plan: "" }); pending.current = null; return; }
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
    {([ ["complaint", "Complaint"], ["findings", "Findings"], ["diagnosis", "Diagnosis"], ["plan", "Plan"] ] as const).map(([field, label]) =>
      <label key={field}>{t(label)}<textarea rows={3} maxLength={900} value={draft[field]} onChange={(event) => setDraft({ ...draft, [field]: event.target.value })} /></label>
    )}
    {error && <p role="alert" className="error">{error}</p>}
    <button disabled={busy || Object.values(draft).some((value) => !value.trim())} onClick={() => void sign()}>{busy ? t("Signing…") : t("Sign note")}</button>
  </div>;
}
