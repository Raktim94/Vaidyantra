import type { ReactNode } from "react";
import "./style.css";

export const metadata = { title: "Front desk · Vaidyantra", description: "Synthetic outpatient reception demo: patient registration, appointment booking, and arrival handoff." };

export default function Layout({ children }: { children: ReactNode }) {
  return <html lang="en"><body><noscript>This reception workspace needs JavaScript. Enable it and reload to view and change synthetic records.</noscript>{children}</body></html>;
}
