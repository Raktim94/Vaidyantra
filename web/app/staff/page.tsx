"use client";

import { useEffect, useState } from "react";

type Session = { staffId: string; role: string; csrfToken: string };
type Review = { id: number; instance: string; alias: string; reason: string; ownerId: string; receiverId: string | null; status: string };
type Intent = { id: number; instance: string; actor: string; key: string; action: "accepted" | "declined" | "resolved"; detail: string };
const storageKey = "vaidyantra.staff.review.pending.v1";

export default function StaffWorkspace() {
  const [session, setSession] = useState<Session | null>(null);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [detail, setDetail] = useState("");
  const [pending, setPending] = useState<Intent | null>(null);
  const [storageReady, setStorageReady] = useState(false);
  const [storageError, setStorageError] = useState("");
  async function refresh() {
    setLoading(true); setError("");
    try {
      const response = await fetch("/api/staff/session", { cache: "no-store" });
      if (!response.ok) throw new Error("A current staff session is required.");
      const current: Session = await response.json();
      const list = await fetch("/api/cancellation-reviews", { cache: "no-store" });
      if (!list.ok) throw new Error("The cancellation worklist is unavailable for this session.");
      const items: Review[] = await list.json();
      setSession(current); setReviews(items);
    } catch (failure) {
      setSession(null); setReviews([]);
      setError(failure instanceof Error ? failure.message : "Could not load the staff workspace.");
    } finally { setLoading(false); }
  }
  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(storageKey);
      if (raw) {
        const value = JSON.parse(raw) as Intent;
        if (!Number.isInteger(value.id) || !value.instance || !value.actor || !value.key || !value.detail || !["accepted", "declined", "resolved"].includes(value.action)) throw new Error();
        setPending(value);
      }
      setStorageReady(true);
    } catch { setStorageError("Saved review recovery is unreadable. Keep this browser data and contact support."); }
    void refresh();
  }, []);
  async function send(intent: Intent) {
    if (!session || session.staffId !== intent.actor) { setError("Sign in as the staff member who started this action to retry it."); return; }
    setLoading(true); setError("");
    try {
      const response = await fetch(`/api/cancellation-reviews/${intent.id}/actions`, {
        method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken, "Demo-Instance": intent.instance, "Idempotency-Key": intent.key },
        body: JSON.stringify({ action: intent.action, detail: intent.detail }),
      });
      if (!response.ok) {
        if (response.status === 401) { setSession(null); setReviews([]); }
        const issue = await response.json().catch(() => null);
        throw new Error(issue?.error ?? "The action could not be confirmed. Retry the original request.");
      }
      // A failed cleanup retains a replayable intent rather than losing recovery.
      sessionStorage.removeItem(storageKey); setPending(null); setDetail("");
      await refresh();
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setLoading(false); }
  }
  function start(review: Review, action: Intent["action"]) {
    if (!session || !storageReady || pending || loading || !detail.trim()) return;
    const intent: Intent = { id: review.id, instance: review.instance, actor: session.staffId, key: crypto.randomUUID(), action, detail: detail.trim() };
    try { sessionStorage.setItem(storageKey, JSON.stringify(intent)); setPending(intent); void send(intent); }
    catch { setError("Could not save recovery information. No action was sent."); }
  }
  return <main id="staff-workspace">
    <h1>Staff reception</h1>
    <p>Access requires a current staff session. Session issuance depends on the selected identity integration.</p>
    <button onClick={() => void refresh()} disabled={loading}>Refresh</button>
    {loading && <p role="status">Checking staff access…</p>}
    {error && <p role="alert">{error}</p>}
    {storageError && <p role="alert">{storageError}</p>}
    {pending && <section aria-label="Unconfirmed review action"><h2>Confirm review action</h2><p>Retry the original action to confirm its result. Keep this tab open until it is resolved.</p><button disabled={loading || !session} onClick={() => void send(pending)}>Retry original action</button></section>}
    {session && <section aria-labelledby="review-heading">
      <p>Signed in as {session.role.replaceAll("_", " ")}.</p>
      <h2 id="review-heading">Cancellation reviews</h2>
      <label>Action reason or evidence <input value={detail} maxLength={500} onChange={(event) => setDetail(event.target.value)} /></label>
      {reviews.length === 0 ? <p>No unresolved reviews.</p> : <ul>{reviews.map((review) => <li key={review.id}>
        <strong>{review.alias}</strong> · {review.reason} · {review.status} · owner {review.ownerId}
        {session.role === "receptionist" && review.receiverId === session.staffId && <><button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "accepted")}>Accept</button><button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "declined")}>Decline</button></>}
        {session.role === "receptionist" && review.ownerId === session.staffId && !review.receiverId && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "resolved")}>Resolve</button>}
      </li>)}</ul>}
    </section>}
  </main>;
}
