import type { ReactNode } from "react";
import { LanguageSelect, useT } from "./i18n";

export function WorkspaceShell({ staff = false, children, onToday }: { staff?: boolean; children: ReactNode; onToday?: () => void }) {
  const { t } = useT();
  const front = staff ? "/" : "";
  return <>
    <a className="skip-link" href={staff ? "#staff-workspace" : "#workspace"}>{t("Skip to workspace")}</a>
    <div className="app-shell">
      <aside className="rail" aria-label={t("Workspace navigation")}>
        <a className="brand" href={front || "#workspace"}><span className="brand-mark" aria-hidden="true">V</span>Vaidyantra</a>
        <p className="eyebrow">{t("Hospital workspace")}</p>
        <nav>
          <a href={front + "#appointment-queue"} onClick={onToday} aria-current={staff ? undefined : "page"}>{t("Today")}</a>
          <a href={front + "#patient-register"}>{t("Search")}</a>
          <a href={front + "#book"}>{t("Book")}</a>
          {!staff && <a className="mobile-tasks" href="/staff/#tasks">{t("Tasks")}</a>}
          <a href="/staff/" aria-current={staff ? "page" : undefined}>{t("Staff workspace")}</a>
        </nav>
        <div className="rail-language"><LanguageSelect /></div>
        <div className="rail-note"><strong>{t("Reception demo")}</strong><p>{t("Synthetic records only.")}</p></div>
      </aside>
      {children}
    </div>
  </>;
}
