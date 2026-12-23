"use client";

import { Fragment, createContext, useContext, useEffect, useRef, type KeyboardEvent } from "react";
import { useT } from "../i18n";

export type Tab = { id: string; label: string };

// Menu order and headings for wide screens. A tab not listed stays at the top.
const groups: [string, string[]][] = [
  ["", ["overview"]],
  ["Front desk", ["intake", "queue", "follow-up", "patients", "tasks", "reviews", "waitlist", "wristbands", "online"]],
  ["Clinical", ["doctor", "nursing", "lab", "pharmacy", "beds", "cleaning", "service-requests", "emergency"]],
  ["Stores", ["inventory", "stock-safety", "procurement"]],
  ["Administration", ["team", "organization", "departments", "policy"]],
  ["Safety", ["equipment", "incidents"]],
];
const groupOf = (id: string) => Math.max(0, groups.findIndex(([, ids]) => ids.includes(id)));
const rank = (id: string) => groupOf(id) * 100 + Math.max(0, groups[groupOf(id)][1].indexOf(id));

// Accessible tab list: arrow keys, Home and End move between tabs and select
// them. Panels stay mounted (hidden) so an unconfirmed action is never lost.
export function TabList({ tabs: unsorted, active, onSelect }: { tabs: Tab[]; active: string; onSelect: (id: string) => void }) {
  const { t } = useT();
  const tabs = [...unsorted].sort((a, b) => rank(a.id) - rank(b.id));
  const headed = tabs.length > 6;
  // On a narrow screen the menu scrolls sideways; keep the selected section visible.
  useEffect(() => { document.getElementById(`tab-${active}`)?.scrollIntoView({ block: "nearest", inline: "nearest" }); }, [active]);
  function onKey(event: KeyboardEvent<HTMLDivElement>) {
    const index = tabs.findIndex((tab) => tab.id === active);
    const next = event.key === "ArrowRight" || event.key === "ArrowDown" ? (index + 1) % tabs.length : event.key === "ArrowLeft" || event.key === "ArrowUp" ? (index - 1 + tabs.length) % tabs.length : event.key === "Home" ? 0 : event.key === "End" ? tabs.length - 1 : -1;
    if (next < 0) return;
    event.preventDefault(); onSelect(tabs[next].id);
    document.getElementById(`tab-${tabs[next].id}`)?.focus();
  }
  return <>
    {tabs.length > 1 && <p className="tab-scroll-hint">Swipe or use the arrow keys to see more sections.</p>}
    <div className="tabs" role="tablist" aria-label="Staff workspace sections" onKeyDown={onKey}>
    {tabs.map((tab, index) => {
      const heading = groups[groupOf(tab.id)][0];
      const first = index === 0 || groupOf(tabs[index - 1].id) !== groupOf(tab.id);
      return <Fragment key={tab.id}>
        {headed && first && heading && <span className="tab-group" role="presentation" aria-hidden="true">{t(heading)}</span>}
        <button id={`tab-${tab.id}`} role="tab" type="button" aria-selected={tab.id === active} aria-controls={`panel-${tab.id}`} tabIndex={tab.id === active ? 0 : -1} onClick={() => onSelect(tab.id)}>{t(tab.label)}</button>
      </Fragment>;
    })}
    </div>
  </>;
}

const PanelActive = createContext(false);
export const workspaceRefresh = "vaidyantra:refresh";

// Panels stay mounted, so each one reloads when its tab is opened again and on
// "Refresh workspace". Screens where a late update can hurt also poll.
export function useLiveReload(load: () => unknown, poll = false) {
  const active = useContext(PanelActive);
  const latest = useRef(load);
  latest.current = load;
  const mounted = useRef(false);
  useEffect(() => {
    if (!active) return;
    // A background reload must not surface as an unhandled rejection; the panel keeps what it had.
    const run = () => { if (document.visibilityState === "visible") void Promise.resolve(latest.current()).catch(() => undefined); };
    // The panel's own first load already covers the first render.
    if (mounted.current) run();
    window.addEventListener(workspaceRefresh, run);
    const timer = poll ? window.setInterval(run, 30_000) : 0;
    return () => { window.removeEventListener(workspaceRefresh, run); window.clearInterval(timer); };
  }, [active, poll]);
  useEffect(() => { mounted.current = true; }, []);
}

export function TabPanel({ id, active, children }: { id: string; active: string; children: React.ReactNode }) {
  return <div role="tabpanel" id={`panel-${id}`} aria-labelledby={`tab-${id}`} hidden={id !== active} tabIndex={0}><PanelActive.Provider value={id === active}>{children}</PanelActive.Provider></div>;
}
