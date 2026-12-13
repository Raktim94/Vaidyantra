"use client";

import { useRef, useState } from "react";
import { useT } from "../i18n";

type Row = { lineNo: number; status: "accepted" | "rejected"; reason: string; name: string; form: string; strength: string; baseUnit: string };
type Report = { batchId: number; dryRun: boolean; sha256: string; rows: number; accepted: number; rejected: number; results: Row[] };

const example = "name,form,strength,base_unit\nSaline 0.9%,solution,0.9%,ml\nGauze pad,pad,10x10,pack\nParacetamol,tablet,500 mg,tablet\n";

// Imports a catalogue CSV (profile catalogue-csv-v1). Check first: the server validates every
// row and writes nothing. Import then writes only the accepted rows; rejected rows stay out.
export function CatalogueImport({ instance, csrf, onExpired, onImported }: { instance: string; csrf: string; onExpired: () => void; onImported: () => void }) {
  const { t } = useT();
  const [file, setFile] = useState("");
  const [report, setReport] = useState<Report | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // A retry of the same file reuses its key, so a lost response cannot import twice.
  const pending = useRef<{ file: string; key: string } | null>(null);

  async function send(dryRun: boolean) {
    if (busy || file.trim() === "") return;
    if (!dryRun && (!pending.current || pending.current.file !== file)) pending.current = { file, key: crypto.randomUUID() };
    setBusy(true); setError("");
    try {
      const headers: Record<string, string> = { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": dryRun ? crypto.randomUUID() : pending.current!.key };
      const response = await fetch("/api/inventory/catalogue-imports", { method: "POST", headers, body: JSON.stringify({ profile: "catalogue-csv-v1", csv: file, dryRun }) });
      if (response.status === 401) { onExpired(); return; }
      const payload = await response.json().catch(() => null);
      if (!response.ok) { setError(payload?.error ?? t("The file could not be checked.")); return; }
      setReport(payload);
      if (!dryRun) { pending.current = null; onImported(); }
    } catch {
      setError(dryRun ? t("The file could not be checked.") : t("The result is unknown. Check the catalogue before importing again."));
    } finally {
      setBusy(false);
    }
  }

  return <section aria-labelledby="catalogue-import-heading">
    <h3 id="catalogue-import-heading">{t("Import catalogue file")}</h3>
    <p className="help">{t("Paste a CSV with the header name,form,strength,base_unit. Check first: nothing is written. Rejected rows stay out of the catalogue.")}</p>
    <label>{t("CSV file contents")}<textarea rows={6} maxLength={65536} value={file} onChange={(event) => { setFile(event.target.value); setReport(null); }} /></label>
    <div className="quick-links">
      <button className="secondary" type="button" onClick={() => { setFile(example); setReport(null); }}>{t("Load example")}</button>
      <button className="secondary" type="button" disabled={busy || file.trim() === ""} onClick={() => void send(true)}>{t("Check file")}</button>
      <button type="button" disabled={busy || file.trim() === ""} onClick={() => void send(false)}>{t("Import accepted rows")}</button>
    </div>
    {error && <p role="alert" className="error">{error}</p>}
    {report && <div role="status">
      <p><strong>{report.dryRun ? t("Check only. Nothing was written.") : `${t("Imported batch")} ${report.batchId}`}</strong> · {t("Accepted")} {report.accepted} · {t("Rejected")} {report.rejected} · {report.rows} {t("rows")}</p>
      <div className="scroll catalogue-scroll" role="region" aria-label={t("Import results")} tabIndex={0}>
      <table className="data-table catalogue-table"><thead><tr><th scope="col">{t("Line")}</th><th scope="col">{t("Result")}</th><th scope="col">{t("Name")}</th><th scope="col">{t("Base unit")}</th><th scope="col">{t("Reason")}</th></tr></thead>
        <tbody>{report.results.map((row) => <tr key={row.lineNo}><td data-label={t("Line")}>{row.lineNo}</td><td data-label={t("Result")}><span className={`status ${row.status === "accepted" ? "status-handed_off" : "status-late"}`}>{t(row.status === "accepted" ? "Accepted" : "Rejected")}</span></td><td data-label={t("Name")}>{row.name}</td><td data-label={t("Base unit")}>{row.baseUnit}</td><td data-label={t("Reason")}>{row.reason}</td></tr>)}</tbody></table>
      </div>
    </div>}
  </section>;
}
