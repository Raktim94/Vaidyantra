"use client";
import { EmptyState, InlineError, WorklistSection } from "./worklist-ui";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { facilityClock, patientLabel, services, type Appointment } from "../front-desk/model";
import { useLiveReload } from "./tabs";

type FacilityClock = { today: string; timeZone: string };

// This is reception handoff progress, not a nursing assignment or clinical record.
export function NursingWorklist({ onExpired }: { onExpired: () => void }) {
  const { t } = useT();
  const [data, setData] = useState<{ policy: FacilityClock; visits: Appointment[] } | null>(null);
  const [error, setError] = useState(false);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setData(null); setError(false);
    async function load() {
      try {
        const policyResponse = await fetch("/api/facility-clock", { cache: "no-store", signal: controller.signal });
        if (policyResponse.status === 401) { onExpired(); return; }
        if (!policyResponse.ok) throw new Error();
        const policy: FacilityClock = await policyResponse.json();
        const response = await fetch(`/api/appointments?date=${encodeURIComponent(policy.today)}`, { cache: "no-store", signal: controller.signal });
        if (response.status === 401) { onExpired(); return; }
        if (!response.ok) throw new Error();
        const visits: Appointment[] = await response.json();
        if (!controller.signal.aborted) setData({ policy, visits });
      } catch { if (!controller.signal.aborted) setError(true); }
    }
    void load();
    return () => controller.abort();
  }, [revision]);
  useLiveReload(() => setRevision(value => value + 1));
  const handedOff = data?.visits.filter(visit => visit.status === "handed_off") ?? [];
  return <WorklistSection labelledBy="nursing-heading">
    <div className="overview-head"><div><h2 id="nursing-heading">{t("Nursing worklist")}</h2>
      <p>{t("Today's reception handoffs for your department. This does not assign patients to a nurse.")}</p></div>
      <button type="button" className="secondary" onClick={() => setRevision(value => value + 1)}>{t("Refresh")}</button></div>
    {error ? <InlineError>{t("Handoffs could not be loaded. Refresh to retry.")}</InlineError> : !data ? <p role="status">{t("Loading handoffs…")}</p> : <>
      <p className="help">{t("Facility date")}: {data.policy.today} · {data.policy.timeZone}</p>
      {handedOff.length === 0 ? <EmptyState>{t("Refresh after reception hands off a visit to this department.")}</EmptyState> : <ul className="overview-visit-list">{handedOff.map(visit => <li key={visit.id}><div><strong>{patientLabel(visit)}</strong><span className="cell-meta">{facilityClock(data.policy.timeZone).time(new Date(visit.startsAt))} · {t(services[visit.service] ?? visit.service)}</span></div></li>)}</ul>}
    </>}
  </WorklistSection>;
}
