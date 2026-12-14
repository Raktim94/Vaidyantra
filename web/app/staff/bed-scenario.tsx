"use client";

import { useState } from "react";
import { useT } from "../i18n";

type Field = "physical" | "staffed" | "occupied" | "arrivalsLow" | "arrivalsHigh" | "departuresLow" | "departuresHigh" | "transfersInLow" | "transfersInHigh" | "transfersOutLow" | "transfersOutHigh" | "cleaned";
type Inputs = Record<Field, string>;
const fields: { key: Field; label: string }[] = [
  { key: "physical", label: "Physical beds" }, { key: "staffed", label: "Staffed beds" },
  { key: "occupied", label: "Occupied beds" }, { key: "arrivalsLow", label: "Minimum admissions" },
  { key: "arrivalsHigh", label: "Maximum admissions" },
  { key: "departuresLow", label: "Minimum departures" },
  { key: "departuresHigh", label: "Maximum departures" },
  { key: "transfersInLow", label: "Minimum transfers in" }, { key: "transfersInHigh", label: "Maximum transfers in" },
  { key: "transfersOutLow", label: "Minimum transfers out" }, { key: "transfersOutHigh", label: "Maximum transfers out" },
  { key: "cleaned", label: "Vacated beds that can be cleaned" },
];
const empty = (): Inputs => ({ physical: "", staffed: "", occupied: "", arrivalsLow: "", arrivalsHigh: "", departuresLow: "", departuresHigh: "", transfersInLow: "", transfersInHigh: "", transfersOutLow: "", transfersOutHigh: "", cleaned: "" });

function shortfall(staffed: number, occupied: number, arrivals: number, departures: number, cleaned: number) {
  const afterDepartures = occupied - departures;
  const ready = Math.min(Math.max(0, staffed - afterDepartures), Math.max(0, staffed - occupied) + Math.min(departures, cleaned));
  return Math.max(0, afterDepartures + arrivals - staffed, arrivals - ready);
}

function BedClass({ name }: { name: string }) {
  const { t } = useT();
  const [values, setValues] = useState<Inputs>(empty);
  const missing = fields.some(({ key }) => values[key] === "");
  const numbers = Object.fromEntries(fields.map(({ key }) => [key, Number(values[key])])) as Record<Field, number>;
  const invalid = !missing && (fields.some(({ key }) => !Number.isInteger(numbers[key]) || numbers[key] < 0 || numbers[key] > 10000) ||
    numbers.staffed > numbers.physical || numbers.occupied > numbers.physical || numbers.arrivalsLow > numbers.arrivalsHigh ||
    numbers.departuresLow > numbers.departuresHigh || numbers.transfersInLow > numbers.transfersInHigh ||
    numbers.transfersOutLow > numbers.transfersOutHigh || numbers.departuresHigh + numbers.transfersOutHigh > numbers.occupied);
  const best = !missing && !invalid ? shortfall(numbers.staffed, numbers.occupied, numbers.arrivalsLow + numbers.transfersInLow, numbers.departuresHigh + numbers.transfersOutHigh, numbers.cleaned) : null;
  const worst = !missing && !invalid ? shortfall(numbers.staffed, numbers.occupied, numbers.arrivalsHigh + numbers.transfersInHigh, numbers.departuresLow + numbers.transfersOutLow, numbers.cleaned) : null;
  return <fieldset><legend>{t(name)}</legend>
    <div className="inline-fields">{fields.map(({ key, label }) => <label key={key}>{t(label)}<input type="number" min="0" max="10000" step="1" value={values[key]} onChange={(event) => setValues({ ...values, [key]: event.target.value })} /></label>)}</div>
    {missing ? <p className="help">{t("Enter every assumption, including staffing and cleaning, to see a scenario.")}</p> : invalid ?
      <p role="alert" className="error">{t("Check the ranges: staffed and occupied beds cannot exceed physical beds, departures and transfers out together cannot exceed occupied beds, and each minimum must not exceed its maximum.")}</p> :
      <p role="status">{t("Possible unmet demand in this scenario:")} <strong>{best}–{worst}</strong></p>}
  </fieldset>;
}

export function BedScenario() {
  const { t } = useT();
  return <details className="overview-panel"><summary>{t("Explore a bed capacity scenario")}</summary>
    <p>{t("Hypothetical planning only: enter assumptions for one period. These figures are not live bed status or a validated forecast and are not saved.")}</p>
    <p className="help">{t("The scenario assumes currently unoccupied staffed beds are ready. Departures only create usable capacity when cleaning is assumed available. Ranges show uncertainty, not probabilities; a predicted departure never releases a bed.")}</p>
    <BedClass name="General beds" /><BedClass name="Isolation beds" />
  </details>;
}
