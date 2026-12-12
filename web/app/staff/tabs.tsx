"use client";

import type { KeyboardEvent } from "react";
import { useT } from "../i18n";

export type Tab = { id: string; label: string };

// Accessible tab list: arrow keys, Home and End move between tabs and select
// them. Panels stay mounted (hidden) so an unconfirmed action is never lost.
export function TabList({ tabs, active, onSelect }: { tabs: Tab[]; active: string; onSelect: (id: string) => void }) {
  const { t } = useT();
  function onKey(event: KeyboardEvent<HTMLDivElement>) {
    const index = tabs.findIndex((tab) => tab.id === active);
    const next = event.key === "ArrowRight" ? (index + 1) % tabs.length : event.key === "ArrowLeft" ? (index - 1 + tabs.length) % tabs.length : event.key === "Home" ? 0 : event.key === "End" ? tabs.length - 1 : -1;
    if (next < 0) return;
    event.preventDefault(); onSelect(tabs[next].id);
    document.getElementById(`tab-${tabs[next].id}`)?.focus();
  }
  return <>
    {tabs.length > 1 && <p className="tab-scroll-hint">Swipe or use the arrow keys to see more sections.</p>}
    <div className="tabs" role="tablist" aria-label="Staff workspace sections" onKeyDown={onKey}>
    {tabs.map((tab) => <button key={tab.id} id={`tab-${tab.id}`} role="tab" type="button" aria-selected={tab.id === active} aria-controls={`panel-${tab.id}`} tabIndex={tab.id === active ? 0 : -1} onClick={() => onSelect(tab.id)}>{t(tab.label)}</button>)}
    </div>
  </>;
}

export function TabPanel({ id, active, children }: { id: string; active: string; children: React.ReactNode }) {
  return <div role="tabpanel" id={`panel-${id}`} aria-labelledby={`tab-${id}`} hidden={id !== active} tabIndex={-1}>{children}</div>;
}
