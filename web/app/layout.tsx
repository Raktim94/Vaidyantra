import type { ReactNode } from "react";
import "./style.css";
import { I18nProvider } from "./i18n";

export const metadata = { title: "Front desk · Vaidyantra", description: "Hospital operations: patient registration, appointment booking, arrivals and handoff." };

export default function Layout({ children }: { children: ReactNode }) {
  return <html lang="en"><body><noscript>This reception workspace needs JavaScript. Enable it and reload to view and change records.</noscript><I18nProvider>{children}</I18nProvider></body></html>;
}
