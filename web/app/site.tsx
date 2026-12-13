"use client";

import { useEffect, useState } from "react";

type Site = { demo: boolean; facilityName: string };
let cached: Promise<Site | null> | null = null;

// Whether this server is the synthetic demo or a real installation. Unknown (still loading or
// unreachable) counts as real: a real install must never flash demo wording.
export function useSite(): Site {
  const [site, setSite] = useState<Site>({ demo: false, facilityName: "" });
  useEffect(() => {
    cached ??= fetch("/api/setup/status", { cache: "no-store" }).then((r) => (r.ok ? r.json() : null)).catch(() => null);
    let live = true;
    void cached.then((value) => { if (live && value) setSite(value); });
    return () => { live = false; };
  }, []);
  return site;
}
