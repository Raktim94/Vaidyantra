"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { ThemeToggle } from "../ui";
import { departmentKindNames, facilityTypeNames } from "../staff/setup-wizard";

type Listing = { profile: { name: string; type: string; address: string; phone: string; email: string }; services: { name: string; kind: string }[]; timeZone: string };

// Public, read-only profile. It appears only after an administrator switches the listing on.
export default function PublicProfile() {
  const { t } = useT();
  const [state, setState] = useState<"loading" | "missing" | "error" | Listing>("loading");
  useEffect(() => {
    void fetch("/api/public/facility").then(async (r) => { if (r.status === 404) setState("missing"); else if (!r.ok) setState("error"); else setState(await r.json()); }).catch(() => setState("error"));
  }, []);
  const ready = typeof state === "object";
  return <div className="public-page">
    <header className="public-top"><a className="brand" href="/find/"><img className="brand-mark" src="/logo.png" alt="" width={32} height={32} />Vaidyantra</a><ThemeToggle /></header>
    <main id="main" className="public-main">
      {state === "loading" && <div className="skeleton" role="status" aria-label={t("Loading")}><span className="skeleton-line" style={{ width: "60%" }} /><span className="skeleton-line" style={{ width: "40%" }} /><span className="skeleton-line" style={{ width: "80%" }} /></div>}
      {state === "missing" && <section className="empty-state"><h1>{t("No public profile")}</h1><p>{t("This facility has not published a public profile.")}</p></section>}
      {state === "error" && <p role="alert" className="error">{t("The profile could not be loaded. Try again later.")}</p>}
      {ready && <article className="public-card" aria-labelledby="public-name">
        <p className="eyebrow">{t(facilityTypeNames[state.profile.type] ?? "Healthcare provider")}</p>
        <h1 id="public-name">{state.profile.name}</h1>
        <dl className="summary">
          {state.profile.address && <><dt>{t("Address")}</dt><dd>{state.profile.address}</dd></>}
          {state.profile.phone && <><dt>{t("Phone")}</dt><dd><a href={`tel:${state.profile.phone.replace(/[^0-9+]/g, "")}`}>{state.profile.phone}</a></dd></>}
          {state.profile.email && <><dt>{t("Email")}</dt><dd><a href={`mailto:${state.profile.email}`}>{state.profile.email}</a></dd></>}
          <dt>{t("Time zone")}</dt><dd>{state.timeZone}</dd>
        </dl>
        <h2>{t("Services and departments")}</h2>
        {state.services.length ? <ul className="plain-list" aria-label={t("Services and departments")}>{state.services.map((s) => <li key={s.name}>{s.name}{t(departmentKindNames[s.kind] ?? "Other") !== s.name && <small>{t(departmentKindNames[s.kind] ?? "Other")}</small>}</li>)}</ul> : <p className="help">{t("No departments are listed yet.")}</p>}
        <p className="help">{t("Create an account to ask for an appointment. The clinic replies with a confirmed time; nothing is booked until then.")}</p>
        <p><a className="button-link cta" href="/account/">{t("Request an appointment")}</a>{state.profile.phone && <> <a className="button-link" href={`tel:${state.profile.phone.replace(/[^0-9+]/g, "")}`}>{t("Call to book")}</a></>}</p>
      </article>}
    </main>
    <footer className="public-foot">{t("Information supplied by the facility. In an emergency, call your local emergency number.")}</footer>
  </div>;
}
