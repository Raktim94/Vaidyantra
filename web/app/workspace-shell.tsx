import { useEffect, useState, type ReactNode } from "react";
import { LanguageSelect, useT } from "./i18n";

export function WorkspaceShell({ staff = false, children, onToday }: { staff?: boolean; children: ReactNode; onToday?: () => void }) {
  const { t } = useT();
  const front = staff ? "/" : "";
  const [site, setSite] = useState<{ demo: boolean; facilityName: string } | null>(null);
  useEffect(() => { void fetch("/api/setup/status", { cache: "no-store" }).then((r) => (r.ok ? r.json() : null)).then((v) => setSite(v)).catch(() => undefined); }, []);
  return <>
    <a className="skip-link" href={staff ? "#staff-workspace" : "#workspace"}>{t("Skip to workspace")}</a>
    <div className="app-shell">
      <aside className="rail" aria-label={t("Workspace navigation")}>
        <a className="brand" href={front || "#workspace"}><img className="brand-mark" src="/logo.png" alt="" width={32} height={32} />Vaidyantra</a>
        <p className="eyebrow">{t("Hospital workspace")}</p>
        {site?.demo ? <nav>
          <a href={front + "#appointment-queue"} onClick={onToday} aria-current={staff ? undefined : "page"}>{t("Today")}</a>
          <a href={front + "#patient-register"}>{t("Search")}</a>
          <a href={front + "#book"}>{t("Book")}</a>
          {!staff && <a className="mobile-tasks" href="/staff/#tasks">{t("Tasks")}</a>}
          <a href="/staff/" aria-current={staff ? "page" : undefined}>{t("Staff workspace")}</a>
        </nav> : <nav>
          <a href="/staff/#overview" aria-current={staff ? "page" : undefined}>{t("Dashboard")}</a>
          <a href="/" aria-current={staff ? undefined : "page"}>{t("Front desk")}</a>
          <a href="/staff/#queue">{t("Queue")}</a>
          <a href="/staff/#patients">{t("Patients")}</a>
        </nav>}
        <div className="rail-language"><LanguageSelect /></div>
        {site?.demo ? <div className="rail-note"><strong>{t("Reception demo")}</strong><p>{t("Synthetic records only.")}</p></div> : site?.facilityName ? <div className="rail-note"><strong>{site.facilityName}</strong></div> : null}
      </aside>
      {children}
    </div>
  </>;
}
