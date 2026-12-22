"use client";

import { useCallback, useEffect, useState, type FormEvent } from "react";

type Attachment = { id: number; title: string; contentType: string; sizeBytes: number; patientId: number; patientAlias: string };

export function Attachments({ patientId, instance, csrf, canWrite, onExpired }: { patientId: number; instance: string; csrf: string; canWrite: boolean; onExpired: () => void }) {
  const [items, setItems] = useState<Attachment[] | null>(null);
  const [file, setFile] = useState<File | null>(null);
  const [title, setTitle] = useState("");
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [grants, setGrants] = useState<Record<number, number>>({});
  const request = useCallback(async (path: string, init: RequestInit = {}) => {
    const response = await fetch(path, { ...init, cache: "no-store", headers: { ...init.headers, "X-CSRF-Token": csrf, "Demo-Instance": instance } });
    if (response.status === 401) onExpired();
    if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not complete the request.");
    return response;
  }, [csrf, instance, onExpired]);
  const load = useCallback(async () => {
    const response = await request(`/api/patients/${patientId}/attachments`);
    setItems(await response.json());
  }, [patientId, request]);
  useEffect(() => { let active = true; setItems(null); setError(""); void request(`/api/patients/${patientId}/attachments`).then(r => r.json()).then(data => { if (active) setItems(data); }).catch(e => { if (active) setError(e.message); }); return () => { active = false; }; }, [patientId, request]);
  async function run(action: () => Promise<void>) { setBusy(true); setError(""); setMessage(""); try { await action(); } catch (e) { setError(e instanceof Error ? e.message : "Could not complete the request."); } finally { setBusy(false); } }
  function upload(event: FormEvent<HTMLFormElement>) { event.preventDefault(); if (!file) return; const form = event.currentTarget; void run(async () => {
    if (file.size > 10 * 1024 * 1024) throw new Error("File exceeds the 10 MB limit.");
    await request(`/api/patients/${patientId}/attachments`, { method: "POST", headers: { "Content-Type": file.type, "X-Attachment-Title": title.trim() }, body: file });
    setFile(null); setTitle(""); form.reset(); await load(); setMessage("Attachment uploaded.");
  }); }
  return <section aria-labelledby="attachments-heading"><h4 id="attachments-heading">Attachments</h4>
    {error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {items === null ? (!error && <p role="status">Loading attachments…</p>) : items.length === 0 ? <p>No attachments.</p> : <ul>{items.map(item => <li key={item.id}>
      <a href={`/api/attachments/${item.id}/download`}>{item.title}</a> ({item.contentType}, {item.sizeBytes} bytes)
      {item.patientId !== patientId && <span> · Originally recorded on {item.patientAlias}</span>}
      {canWrite && <><button type="button" disabled={busy} onClick={() => void run(async () => {
        const response = await request(`/api/attachments/${item.id}/grants`, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({}) });
        const grant: { id: number; token: string } = await response.json(); setGrants(current => ({ ...current, [item.id]: grant.id }));
        await navigator.clipboard.writeText(`${window.location.origin}/api/attachments/${item.id}/download?grant=${encodeURIComponent(grant.token)}`); setMessage("Link copied. It expires in five minutes and requires a staff session.");
      })}>Copy expiring link</button>
      {grants[item.id] && <button type="button" disabled={busy} onClick={() => void run(async () => { await request(`/api/attachment-grants/${grants[item.id]}/revoke`, { method: "POST" }); setGrants(current => { const next = { ...current }; delete next[item.id]; return next; }); setMessage("Link revoked."); })}>Revoke link</button>}
      <button type="button" disabled={busy} onClick={() => void run(async () => { await request(`/api/attachments/${item.id}/revoke`, { method: "POST" }); await load(); setMessage("Attachment revoked."); })}>Revoke attachment</button></>}
    </li>)}</ul>}
    {canWrite && <form onSubmit={upload}><label>Title <input required maxLength={200} value={title} onChange={e => setTitle(e.target.value)} /></label>
      <label>PDF, PNG or JPEG (maximum 10 MB) <input required type="file" accept="application/pdf,image/png,image/jpeg" onChange={e => setFile(e.target.files?.[0] ?? null)} /></label>
      <button disabled={busy || !file || !title.trim()}>Upload attachment</button></form>}
  </section>;
}
