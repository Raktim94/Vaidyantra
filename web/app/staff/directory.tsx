"use client";

import { useEffect, useState } from "react";
import { workspaceRefresh } from "./tabs";

export type Person = { staffId: string; displayName: string; role: string; canReceiveTasks?: boolean };

// Colleagues in this facility, so a person is picked by name instead of a pasted ID.
// Being listed grants nothing: the server still decides who may receive work. A failed
// load only disables the pickers; expiry of the session is detected by the real actions.
export function useDirectory(enabled = true) {
  const [people, setPeople] = useState<Person[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    const load = () => void fetch("/api/staff/directory", { cache: "no-store" }).then(async (response) => {
      if (!response.ok) throw new Error();
      const rows: Person[] = await response.json();
      if (live) setPeople(rows);
    }).catch(() => { if (live) setError("The staff list could not be loaded, so colleagues cannot be chosen."); });
    load();
    // Staff added since the screen opened appear after "Refresh workspace".
    window.addEventListener(workspaceRefresh, load);
    return () => { live = false; window.removeEventListener(workspaceRefresh, load); };
  }, [enabled]);
  const nameOf = (id: string | null | undefined) => (id ? people.find((person) => person.staffId === id)?.displayName ?? `Staff ${id.slice(0, 8)}` : "");
  return { people, error, nameOf };
}

// Receptionists other than `exclude`: the people who can receive work.
export function PersonSelect({ label, value, onChange, people, exclude, emptyLabel }: { label: string; value: string; onChange: (id: string) => void; people: Person[]; exclude?: string; emptyLabel: string }) {
  const options = people.filter((person) => (person.canReceiveTasks ?? person.role === "receptionist") && person.staffId !== exclude);
  return <label>{label} <select value={value} onChange={(event) => onChange(event.target.value)}>
    <option value="">{emptyLabel}</option>
    {options.map((person) => <option key={person.staffId} value={person.staffId}>{person.displayName}</option>)}
  </select></label>;
}
