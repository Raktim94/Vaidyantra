"use client";

import { useEffect, useState } from "react";

export type Person = { staffId: string; displayName: string; role: string };

// Colleagues in this facility, so a person is picked by name instead of a pasted ID.
// Being listed grants nothing: the server still decides who may receive work.
export function useDirectory(onExpired: () => void, enabled = true) {
  const [people, setPeople] = useState<Person[]>([]);
  const [error, setError] = useState("");
  useEffect(() => {
    if (!enabled) return;
    let live = true;
    void fetch("/api/staff/directory", { cache: "no-store" }).then(async (response) => {
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      const rows: Person[] = await response.json();
      if (live) setPeople(rows);
    }).catch(() => { if (live) setError("The staff list could not be loaded, so colleagues cannot be chosen."); });
    return () => { live = false; };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [enabled]);
  const nameOf = (id: string | null | undefined) => (id ? people.find((person) => person.staffId === id)?.displayName ?? `Staff ${id.slice(0, 8)}` : "");
  return { people, error, nameOf };
}

// Receptionists other than `exclude`: the people who can receive work.
export function PersonSelect({ label, value, onChange, people, exclude, emptyLabel }: { label: string; value: string; onChange: (id: string) => void; people: Person[]; exclude?: string; emptyLabel: string }) {
  const options = people.filter((person) => person.role === "receptionist" && person.staffId !== exclude);
  return <label>{label} <select value={value} onChange={(event) => onChange(event.target.value)}>
    <option value="">{emptyLabel}</option>
    {options.map((person) => <option key={person.staffId} value={person.staffId}>{person.displayName}</option>)}
  </select></label>;
}
