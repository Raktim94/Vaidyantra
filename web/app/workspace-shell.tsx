import type { ReactNode } from "react";

export function WorkspaceShell({ staff = false, children, onToday }: { staff?: boolean; children: ReactNode; onToday?: () => void }) {
  const front = staff ? "/" : "";
  return <>
    <a className="skip-link" href={staff ? "#staff-workspace" : "#workspace"}>Skip to workspace</a>
    <div className="app-shell">
      <aside className="rail" aria-label="Workspace navigation">
        <a className="brand" href={front || "#workspace"}><span className="brand-mark" aria-hidden="true">V</span>Vaidyantra</a>
        <p className="eyebrow">Hospital workspace</p>
        <nav>
          <a href={front + "#appointment-queue"} onClick={onToday} aria-current={staff ? undefined : "page"}>Today</a>
          <a href={front + "#patient-register"}>Search</a>
          <a href={front + "#book"}>Book</a>
          {!staff && <a className="mobile-tasks" href="/staff/#tasks">Tasks</a>}
          <a href="/staff/" aria-current={staff ? "page" : undefined}>Staff workspace</a>
        </nav>
        <div className="rail-note"><strong>Reception demo</strong><p>Synthetic records only.</p></div>
      </aside>
      {children}
    </div>
  </>;
}
