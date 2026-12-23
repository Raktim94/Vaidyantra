"use client";

import { useState } from "react";
import { useT } from "../i18n";
import { useSite } from "../site";
import { services, type Service } from "../front-desk/model";

type Suggestion = { source: "ai" | "rules"; model?: string; service: string; urgency: "routine" | "expedited" | "emergency"; redFlags: string[]; summary: string; questions: string[]; notice: string; disclaimer: string };

const examples = ["Mild cough and sore throat for two days", "Dressing change and review of wound after stitches", "Sudden chest pain and short of breath", "Severe stomach pain since morning"];

// Advisory only: shows what the server suggests and never changes a record.
export function IntakeAssistant({ csrf, onExpired, onOpen }: { csrf: string; onExpired: () => void; onOpen: (tab: string) => void }) {
  const { demo } = useSite();
  const { t, locale } = useT();
  const [text, setText] = useState("");
  const [result, setResult] = useState<Suggestion | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);

  async function suggest(complaint = text) {
    if (busy || complaint.trim().length < 3) return;
    setBusy(true); setError(""); setResult(null); setCopied(false);
    try {
      const response = await fetch("/api/ai/intake-assist", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ complaint, language: locale }) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? t("No suggestion could be made."));
      setResult(await response.json());
    } catch (failure) { setError(failure instanceof Error ? failure.message : "No suggestion could be made."); }
    finally { setBusy(false); }
  }
  function print() {
    document.body.classList.add("printing-handoff");
    try { window.print(); } finally { document.body.classList.remove("printing-handoff"); }
  }
  async function copy() {
    if (!result) return;
    try { await navigator.clipboard.writeText(`${result.urgency.toUpperCase()} · ${services[result.service as Service] ?? result.service} · ${result.summary}`); setCopied(true); } catch { setError("Could not copy. Select the summary text instead."); }
  }
  return <section aria-labelledby="intake-heading">
    <h2 id="intake-heading">{t("AI intake assistant")}</h2>
    <p>{t("Type why the patient is visiting. The assistant suggests a service, an urgency and a handoff note. Staff make the decision. Do not type names or phone numbers.")}</p>
    <form onSubmit={(event) => { event.preventDefault(); void suggest(); }}>
      <label>{t("Reason for visit")}<textarea rows={3} maxLength={500} disabled={busy} value={text} onChange={(event) => { setText(event.target.value); setResult(null); setError(""); setCopied(false); }} placeholder={t("For example: fever and cough since yesterday")} /></label>
      <p className="help" aria-live="off">{text.length} / 500</p>
      <button disabled={busy || text.trim().length < 3}>{busy ? t("Thinking…") : t("Suggest")}</button>
    </form>
    <div className="chips" aria-label={t("Examples")}>{examples.map((example) => <button key={example} type="button" className="secondary chip" disabled={busy} onClick={() => { setText(t(example)); void suggest(t(example)); }}>{t(example)}</button>)}</div>
    {error && <p role="alert" className="error">{error}</p>}
    {busy && <p role="status" className="help">{t("Checking safety rules and reading the reason…")}</p>}
    {result && <div className={`ai-result urgency-${result.urgency}`} role="status">
      <div className="ai-head"><span className={`urgency-badge urgency-${result.urgency}`}>{t(result.urgency)}</span><span className="status">{t("Service")}: {t(services[result.service as Service] ?? result.service)}</span>
        <span className="status">{result.source === "ai" ? `AI · ${result.model}` : t("Safety rules only")}</span></div>
      <p className="ai-notice"><strong>{result.notice}</strong></p>
      {result.redFlags.length > 0 && <><h3>{t("Warning signs found")}</h3><ul>{result.redFlags.map((flag) => <li key={flag}>{flag}</li>)}</ul></>}
      <h3>{t("Handoff note")}</h3><p>{result.summary}</p>
      {result.questions.length > 0 && <><h3>{t("Questions to ask")}</h3><ul>{result.questions.map((question) => <li key={question}>{question}</li>)}</ul></>}
      <div className="quick-links"><button className="secondary" onClick={() => void copy()}>{copied ? t("Copied") : t("Copy handoff note")}</button><button className="secondary" onClick={print}>{t("Print handoff note")}</button><button className="secondary" onClick={() => onOpen("queue")}>{t("Open queue")}</button><button className="secondary" onClick={() => onOpen("patients")}>{t("Find a patient")}</button></div>
      <p className="help">{result.disclaimer}</p>
    </div>}
    {result && <div className="handoff-print"><h1>{t("Handoff note")}</h1><p><strong>{t(result.urgency)}</strong> · {t(services[result.service as Service] ?? result.service)}</p><p>{result.summary}</p><p>{t("Advisory only. Staff decide.")} {demo ? t("Synthetic demo only") : ""}</p></div>}
  </section>;
}
