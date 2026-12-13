"use client";

import { useEffect, useState } from "react";
import type { Booking } from "./model";

export type BookingIntent = { key: string; instance: string; data: Booking };
const prefix = "vaidyantra.demo.booking.v1.";
const storageFailure = "Browser booking recovery is unavailable. No new booking will be sent. Restore access to this site's browser storage, then reload. Check the queue for any earlier requests.";

function readIntents(): BookingIntent[] {
  const intents: BookingIntent[] = [];
  for (let i = 0; i < localStorage.length; i++) {
    const name = localStorage.key(i);
    if (!name?.startsWith(prefix)) continue;
    const intent = JSON.parse(localStorage.getItem(name) ?? "null");
    if (!intent || typeof intent.key !== "string" || !/^[a-zA-Z0-9_-]{1,128}$/.test(intent.key) || name !== prefix + intent.key ||
      typeof intent.instance !== "string" || !/^[0-9a-f-]{36}$/.test(intent.instance) ||
      !intent.data || !Number.isSafeInteger(intent.data.patientId) || intent.data.patientId < 1 ||
      !["general", "follow-up"].includes(intent.data.service) ||
      (intent.data.policyVersion !== undefined && (!Number.isSafeInteger(intent.data.policyVersion) || intent.data.policyVersion < 1)) ||
      (intent.data.departmentId !== undefined && (!Number.isSafeInteger(intent.data.departmentId) || intent.data.departmentId < 1)) ||
      typeof intent.data.localTime !== "string" || !/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(intent.data.localTime)) {
      throw new Error(storageFailure);
    }
    intents.push({ key: intent.key, instance: intent.instance, data: { patientId: intent.data.patientId, service: intent.data.service, localTime: intent.data.localTime, policyVersion: intent.data.policyVersion, departmentId: intent.data.departmentId } });
  }
  return intents.sort((a, b) => a.key.localeCompare(b.key));
}

// Each intent owns its entry: independent tabs never replace a shared snapshot.
export function useBookingRecovery() {
  const [state, setState] = useState<{ ready: boolean; intents: BookingIntent[]; error: string }>({ ready: false, intents: [], error: "" });
  function reload() {
    try { setState({ ready: true, intents: readIntents(), error: "" }); }
    catch { setState((old) => ({ ...old, ready: false, error: storageFailure })); }
  }
  useEffect(() => {
    reload();
    window.addEventListener("storage", reload);
    window.addEventListener("pageshow", reload);
    window.addEventListener("focus", reload);
    return () => {
      window.removeEventListener("storage", reload);
      window.removeEventListener("pageshow", reload);
      window.removeEventListener("focus", reload);
    };
  }, []);

  function save(intent: BookingIntent) {
    try {
      if (readIntents().length) throw new Error("Resolve the earlier booking request before booking again.");
      localStorage.setItem(prefix + intent.key, JSON.stringify(intent));
      reload();
    } catch (error) {
      reload();
      throw error instanceof Error && error.message.startsWith("Resolve") ? error : new Error(storageFailure);
    }
  }
  function clear(intent: BookingIntent) {
    try { localStorage.removeItem(prefix + intent.key); }
    catch { throw new Error("The booking result was received, but browser recovery could not be cleared. Reload and retry the original request to confirm it safely."); }
    finally { reload(); }
  }
  return { ...state, save, clear };
}
