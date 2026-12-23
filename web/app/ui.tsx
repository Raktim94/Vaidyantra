"use client";

import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from "react";
import { useT } from "./i18n";

// ---------- Password field: show/hide and a plain-language strength hint ----------

export function passwordStrength(value: string): { score: 0 | 1 | 2 | 3 | 4; label: string } {
  if (!value) return { score: 0, label: "" };
  let score = 0;
  if (value.length >= 10) score++;
  if (value.length >= 14) score++;
  if (/[a-z]/.test(value) && /[A-Z]/.test(value)) score++;
  if (/\d/.test(value) && /[^A-Za-z0-9]/.test(value)) score++;
  if (value.length < 10) score = Math.min(score, 1) as 0 | 1;
  const labels = ["Too short", "Weak", "Fair", "Good", "Strong"];
  return { score: score as 0 | 1 | 2 | 3 | 4, label: labels[score] };
}

export function PasswordField({ label, value, onChange, autoComplete = "new-password", meter = false, match }: {
  label: string; value: string; onChange: (value: string) => void; autoComplete?: string; meter?: boolean; match?: string;
}) {
  const { t } = useT();
  const [shown, setShown] = useState(false);
  const id = useId();
  const strength = useMemo(() => passwordStrength(value), [value]);
  const mismatch = match !== undefined && value.length > 0 && value !== match;
  const same = match !== undefined && value.length > 0 && value === match;
  return <div className="field password-field">
    <label htmlFor={id}>{label}</label>
    <div className="password-wrap">
      <input id={id} type={shown ? "text" : "password"} autoComplete={autoComplete} minLength={autoComplete === "new-password" ? 10 : undefined} maxLength={128} value={value} onChange={(event) => onChange(event.target.value)} required aria-describedby={`${id}-hint`} aria-invalid={mismatch || undefined} />
      <button type="button" className="secondary reveal" aria-pressed={shown} onClick={() => setShown((v) => !v)}>{shown ? t("Hide") : t("Show")}</button>
    </div>
    <div id={`${id}-hint`} className="field-hint" aria-live="polite">
      {meter && value && <><span className={`strength strength-${strength.score}`} aria-hidden="true"><i /><i /><i /><i /></span><span>{t(strength.label)}</span></>}
      {mismatch && <span className="hint-bad">{t("The two passwords do not match.")}</span>}
      {same && <span className="hint-good">✓ {t("Passwords match")}</span>}
    </div>
  </div>;
}

// ---------- Count-up number (respects reduced motion) ----------

export function CountUp({ value }: { value: number }) {
  const [shown, setShown] = useState(value);
  const from = useRef(0);
  useEffect(() => {
    if (!Number.isFinite(value)) { setShown(value); return; }
    if (typeof window === "undefined" || window.matchMedia("(prefers-reduced-motion: reduce)").matches) { setShown(value); return; }
    const start = performance.now(), begin = from.current, span = Math.min(900, 300 + Math.abs(value - begin) * 12);
    let raf = 0;
    const tick = (now: number) => {
      const p = Math.min(1, (now - start) / span), eased = 1 - Math.pow(1 - p, 3);
      setShown(Math.round(begin + (value - begin) * eased));
      if (p < 1) raf = requestAnimationFrame(tick); else from.current = value;
    };
    raf = requestAnimationFrame(tick);
    return () => cancelAnimationFrame(raf);
  }, [value]);
  return <>{shown}</>;
}

// ---------- Skeleton placeholder for loading panels ----------

export function Skeleton({ rows = 3, label }: { rows?: number; label: string }) {
  return <div className="skeleton" role="status" aria-label={label}>{Array.from({ length: rows }, (_, i) => <span key={i} className="skeleton-line" style={{ width: `${92 - i * 14}%` }} />)}</div>;
}

// ---------- Theme: system by default, with a saved manual choice ----------

type Theme = "system" | "light" | "dark";
const themeKey = "vaidyantra.theme.v1";

export function useTheme(): [Theme, (theme: Theme) => void] {
  const [theme, setTheme] = useState<Theme>("system");
  useEffect(() => { try { const saved = localStorage.getItem(themeKey); if (saved === "light" || saved === "dark") setTheme(saved); } catch { /* system */ } }, []);
  useEffect(() => {
    const root = document.documentElement;
    if (theme === "system") root.removeAttribute("data-theme"); else root.setAttribute("data-theme", theme);
    try { if (theme === "system") localStorage.removeItem(themeKey); else localStorage.setItem(themeKey, theme); } catch { /* applies for this visit */ }
  }, [theme]);
  return [theme, setTheme];
}

export function ThemeToggle() {
  const { t } = useT();
  const [theme, setTheme] = useTheme();
  const next: Theme = theme === "system" ? "dark" : theme === "dark" ? "light" : "system";
  return <button type="button" className="secondary theme-toggle" onClick={() => setTheme(next)} aria-label={`${t("Theme")}: ${t(theme === "system" ? "Automatic" : theme === "dark" ? "Dark" : "Light")}. ${t("Switch to")} ${t(next === "system" ? "Automatic" : next === "dark" ? "Dark" : "Light")}`}>
    <span className={`theme-dot theme-${theme}`} aria-hidden="true" /> {t("Theme")}: {t(theme === "system" ? "Automatic" : theme === "dark" ? "Dark" : "Light")}
  </button>;
}

// ---------- Command palette: Ctrl/Cmd+K to jump anywhere ----------

export type Command = { id: string; label: string; hint?: string; run: () => void };

export function CommandPalette({ commands }: { commands: Command[] }) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [index, setIndex] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const opener = useRef<HTMLElement | null>(null);
  const listId = useId();
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if ((event.ctrlKey || event.metaKey) && event.key.toLowerCase() === "k") { event.preventDefault(); opener.current = document.activeElement as HTMLElement; setOpen((v) => !v); }
    };
    const onOpen = () => { opener.current = document.activeElement as HTMLElement; setOpen(true); };
    window.addEventListener("keydown", onKey); window.addEventListener("vaidyantra:palette", onOpen);
    return () => { window.removeEventListener("keydown", onKey); window.removeEventListener("vaidyantra:palette", onOpen); };
  }, []);
  useEffect(() => { if (open) { setQuery(""); setIndex(0); requestAnimationFrame(() => input.current?.focus()); } else opener.current?.focus?.(); }, [open]);
  const shown = commands.filter((c) => `${t(c.label)} ${c.hint ?? ""}`.toLowerCase().includes(query.trim().toLowerCase()));
  const choose = (c?: Command) => { if (!c) return; setOpen(false); c.run(); };
  if (!open) return null;
  return <div className="palette-backdrop" onMouseDown={(event) => { if (event.target === event.currentTarget) setOpen(false); }}>
    <div className="palette" role="dialog" aria-modal="true" aria-label={t("Command palette")}
      onKeyDown={(event) => {
        if (event.key === "Escape") { event.preventDefault(); setOpen(false); }
        else if (event.key === "ArrowDown") { event.preventDefault(); setIndex((i) => Math.min(shown.length - 1, i + 1)); }
        else if (event.key === "ArrowUp") { event.preventDefault(); setIndex((i) => Math.max(0, i - 1)); }
        else if (event.key === "Enter") { event.preventDefault(); choose(shown[index]); }
      }}>
      <input ref={input} role="combobox" aria-expanded="true" aria-controls={listId} aria-activedescendant={shown[index] ? `${listId}-${shown[index].id}` : undefined} aria-label={t("Search sections and actions")} placeholder={t("Go to a section or run an action…")} value={query} onChange={(event) => { setQuery(event.target.value); setIndex(0); }} />
      <ul id={listId} role="listbox">
        {shown.length === 0 && <li className="palette-empty" role="presentation">{t("Nothing matches that.")}</li>}
        {shown.map((c, i) => <li key={c.id} id={`${listId}-${c.id}`} role="option" aria-selected={i === index} onMouseMove={() => setIndex(i)} onClick={() => choose(c)}><span>{t(c.label)}</span>{c.hint && <kbd>{c.hint}</kbd>}</li>)}
      </ul>
      <p className="palette-foot"><kbd>↑</kbd><kbd>↓</kbd> {t("move")} · <kbd>Enter</kbd> {t("open")} · <kbd>Esc</kbd> {t("close")}</p>
    </div>
  </div>;
}

export function PaletteButton() {
  const { t } = useT();
  return <button type="button" className="secondary palette-open" onClick={() => window.dispatchEvent(new Event("vaidyantra:palette"))}>{t("Search")} <kbd>Ctrl K</kbd></button>;
}

// ---------- Full-screen stage used by sign-in and first-run setup ----------

export function AuthStage({ children, facility }: { children: ReactNode; facility?: string }) {
  const { t } = useT();
  return <div className="auth-stage">
    <aside className="auth-hero" aria-hidden="false">
      <a className="brand" href="/"><img className="brand-mark" src="/logo.png" alt="" width={32} height={32} />Vaidyantra</a>
      <div className="hero-copy">
        <p className="eyebrow">{facility || t("Open-source hospital management")}</p>
        <h1>{facility ? t("Welcome back.") : t("Run your hospital from one calm place.")}</h1>
        <ul className="hero-points">
          <li><span aria-hidden="true">◆</span>{t("Reception, queue and hand-off in one workspace")}</li>
          <li><span aria-hidden="true">◆</span>{t("Double bookings blocked by the database")}</li>
          <li><span aria-hidden="true">◆</span>{t("Role-based access and a full audit trail")}</li>
          <li><span aria-hidden="true">◆</span>{t("Your data stays on your own server")}</li>
        </ul>
      </div>
      <p className="hero-foot">{t("Pre-pilot software. Not for real patient records yet.")}</p>
    </aside>
    <main className="auth-main" id="staff-workspace">
      <div className="auth-top"><ThemeToggle /></div>
      {children}
    </main>
  </div>;
}
