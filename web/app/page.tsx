"use client";

import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";
import { api, ApiError, useResource } from "./front-desk/api";
import { useBookingRecovery, type BookingIntent } from "./front-desk/booking-recovery";
import { useT } from "./i18n";
import { WorkspaceShell } from "./workspace-shell";
import { History } from "./front-desk/history";
import { clockTime, facilityClock, patientLabel, patientSearch, services, statuses, type Appointment, type Patient, type SchedulingPolicy, type Service, type Slot, type Status } from "./front-desk/model";
import { useSite } from "./site";

export default function FrontDesk() {
  const { t } = useT();
  const [chosenDate, setDate] = useState<string | null>(null);
  const [revision, setRevision] = useState(0);
  const [code, setCode] = useState("");
  const [patientCode, setPatientCode] = useState("");
  const [selected, setSelected] = useState<Patient | null>(null);
  const [service, setService] = useState<Service>("general");
  const [slot, setSlot] = useState("");
  const [departmentId, setDepartmentId] = useState("");
  const slotPatient = useRef<Patient | null>(null);
  const [filter, setFilter] = useState<Status | "all">("all");
  const [queueDepartment, setQueueDepartment] = useState("");
  const [busy, setBusy] = useState(false);
  const mutationLock = useRef(false);
  const [notice, setNotice] = useState("");
  const [booked, setBooked] = useState<{ id: number; date: string; instance: string } | null>(null);
  const [failure, setFailure] = useState("");
  const recovery = useBookingRecovery();
  const demo = useResource<{ id: string; canWrite?: boolean; staffMode?: boolean; demo?: boolean }>("demo-instance", revision);
  const facility = useResource<SchedulingPolicy>("scheduling-policy", revision);
  const date = chosenDate ?? facility.data?.today ?? "";
  const alternatePolicy = useResource<SchedulingPolicy>(date && date !== facility.data?.today ? "scheduling-policy?date=" + date : null, revision);
  const policy = date === facility.data?.today ? facility : alternatePolicy;
  const timeZone = facility.data?.timeZone ?? alternatePolicy.data?.timeZone;
  const clock = useMemo(() => timeZone ? facilityClock(timeZone) : null, [timeZone]);
  const lastInstance = useRef("");
  const pending = recovery.intents[0] ?? null;
  const paused = !recovery.ready || !demo.ready || Boolean(pending);
  const writesPaused = paused || demo.data?.canWrite === false;
  const site = useSite();
  const isDemo = site.demo;
  useEffect(() => { if (!site.demo && demo.error?.includes("Sign in")) window.location.replace("/staff/"); }, [site.demo, demo.error]);
  const search = patientSearch(patientCode);
  const patients = useResource<Patient[]>(demo.data || !demo.error ? search.path : null, revision, search.query);
  const departments = useResource<{ id: number; name: string }[]>(demo.data || !demo.error ? "departments" : null, revision);
  const queue = useResource<Appointment[]>(date ? "appointments?date=" + date + (queueDepartment ? "&department=" + encodeURIComponent(queueDepartment) : "") : null, revision);
  const currentPatients = patients.data?.filter((p) => p.instance === demo.data?.id) ?? [];
  const soleMatch = patientCode && !/^\+?[\d ().-]{7,}$/.test(patientCode) && currentPatients.length === 1 ? currentPatients[0] : null;
  const patient = selected?.instance === demo.data?.id ? selected ?? soleMatch : soleMatch;
  const incompatiblePatients = Boolean((selected && !patient) || patients.data?.some((p) => p.instance !== demo.data?.id));
  const availability = useResource<Slot[]>(date && patient ? `availability?date=${date}&service=${service}&patientId=${patient.id}` : null, revision);
  const [now, setNow] = useState(() => Date.now());
  const activeQueue = queue.data?.some(item => item.waitingSince || item.status === "scheduled");
  useEffect(() => {
    if (!activeQueue) return;
    setNow(Date.now());
    const timer = window.setInterval(() => setNow(Date.now()), 30_000);
    return () => window.clearInterval(timer);
  }, [activeQueue]);
  const patientOptions = patient && !currentPatients.some((p) => p.id === patient.id) ? [patient, ...currentPatients] : currentPatients;
  const selectedSlot = slotPatient.current?.id === patient?.id && slotPatient.current?.instance === patient?.instance ? availability.data?.find((item) => item.localTime === slot && item.available) : undefined;
  const rows = queue.data?.filter((item) => filter === "all" || item.status === filter) ?? [];
  const refresh = () => setRevision((value) => value + 1);
  // On a phone the result of an action can be off screen; bring it into view.
  const feedback = useRef<HTMLDivElement>(null);
  useEffect(() => { if (failure || notice) feedback.current?.scrollIntoView({ block: "nearest" }); }, [failure, notice]);

  const today = facility.data?.today;
  useEffect(() => {
    if (!demo.data) return;
    if (lastInstance.current && lastInstance.current !== demo.data.id) {
      setSelected(null); setSlot("");
      setFailure("The demo database changed. Find the patient again before booking.");
    }
    lastInstance.current = demo.data.id;
  }, [demo.data?.id]);
  useEffect(() => { if (pending) setDate(pending.data.localTime.slice(0, 10)); }, [pending?.key]);
  useEffect(() => {
    function resume() { if (document.visibilityState === "visible") refresh(); }
    window.addEventListener("online", refresh);
    document.addEventListener("visibilitychange", resume);
    return () => { window.removeEventListener("online", refresh); document.removeEventListener("visibilitychange", resume); };
  }, []);

  async function change(action: () => Promise<void>, message: string) {
    if (mutationLock.current) return;
    mutationLock.current = true;
    setBusy(true); setNotice(""); setBooked(null); setFailure("");
    try { await action(); setNotice(message); }
    catch (error) { setFailure(error instanceof Error ? error.message : "The request failed. Refresh and try again."); }
    finally { refresh(); mutationLock.current = false; setBusy(false); }
  }

  function register(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (writesPaused) return;
    void change(async () => {
      const patient = await api<Patient>("patients", undefined, { method: "POST", data: { code } });
      setPatientCode(""); setSelected(patient); setCode(""); setSlot("");
    }, t("Patient registered."));
  }

  async function sendBooking(intent: BookingIntent) {
    try {
      const receipt = await api<{ id: number }>("appointments", undefined, { method: "POST", data: intent.data, key: intent.key, instance: intent.instance });
      if (Number.isSafeInteger(receipt.id) && receipt.id > 0) setBooked({ id: receipt.id, date: intent.data.localTime.slice(0, 10), instance: intent.instance });
      setSlot("");
    } catch (error) {
      if (error instanceof ApiError && !error.uncertain) recovery.clear(intent);
      throw error;
    }
    recovery.clear(intent);
  }

  function book(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!patient || !selectedSlot || writesPaused) return;
    const already = queue.data?.find((item) => item.alias === patient.alias && item.service === service && item.status === "scheduled");
    if (!isDemo && already && !window.confirm(t("This patient already has a booking for this service on this date. Book another?"))) return;
    const intent = { key: crypto.randomUUID(), instance: patient.instance, data: { patientId: patient.id, service, localTime: date + "T" + slot, policyVersion: selectedSlot.policyVersion, ...(departmentId ? { departmentId: Number(departmentId) } : {}) } };
    void change(async () => { recovery.save(intent); await sendBooking(intent); }, t("Appointment booked for {patient} · {service} · {date} at {time}.", { patient: patientLabel(patient), service: t(services[service]), date, time: slot }));
  }

  function update(item: Appointment, status: Status) {
    if (writesPaused) return;
    if (status === "checked_in" && !isDemo && today && date > today && !window.confirm(t("This visit is on {date}, not today. Check in anyway?", { date }))) return;
    if (status === "cancelled" && (!clock || !window.confirm(t("Cancel {service} for {patient} at {time}? This releases the slot.", { service: t(services[item.service]), patient: patientLabel(item), time: clock.time(new Date(item.startsAt)) })))) return;
    void change(async () => {
      await api("appointments/" + item.id, undefined, { method: "PATCH", data: { status }, instance: item.instance });
    }, t("Appointment marked {status}.", { status: t(statuses[status]).toLowerCase() }));
  }

  return <WorkspaceShell onToday={() => { setDate(null); setSlot(""); }}>
      <main id="workspace" aria-busy={busy}>
        <header className="page-header"><div><h1>{t("Front desk")}</h1><p>{t("Find a patient, reserve a time, and manage arrivals.")}</p></div>{isDemo && <span className="demo-label">{t("Synthetic data demo")}</span>}</header>
        <div className="day-bar">
          <label>{t("Booking and queue date")}<input type="date" value={date} disabled={busy || paused} onChange={(event) => { setDate(event.target.value); setSlot(""); }} /></label>
          <div className="day-context">{clock && <strong>{clock.name}</strong>}{policy.data && <span>{clockTime(policy.data.opensMinute)}–{clockTime(policy.data.closesMinute)} · {t("Starts every {minutes} minutes", { minutes: policy.data.slotMinutes })}</span>}{(policy.error || facility.error) && <span role="alert">{(policy.error || facility.error)?.includes("Sign in") ? <>{t("Sign in to load the schedule.")} <a href="/staff/">{t("Staff workspace")}</a></> : t("Schedule details could not load. Refresh to retry.")}</span>}</div>
          <button className="secondary" onClick={refresh} disabled={busy}>{t("Refresh")}</button>
        </div>
        <div className="feedback" aria-live="polite" ref={feedback}>{busy && <p>{t("Saving changes…")}</p>}{notice && <p className="success">{notice}{booked && demo.data?.staffMode && <> <a href={`/staff/?visit=${booked.id}&date=${booked.date}&instance=${encodeURIComponent(booked.instance)}#follow-up`}>{t("Reschedule this appointment")}</a></>}</p>}</div>
        {failure && <p role="alert" className="error">{t(failure)} {!pending && t("Your entries are preserved. Refresh to check the current records before retrying.")}</p>}
        {demo.error && <p role="alert" className="error">{demo.error.includes("Sign in") ? <>{t("Sign in to use the front desk.")} <a href="/staff/">{t("Staff workspace")}</a></> : isDemo ? t("The demo database could not be identified. Changes are paused. Refresh to retry.") : t("The database could not be identified. Changes are paused. Refresh to retry.")}</p>}
        {demo.data?.canWrite === false && <p className="help">{t("Your role can view reception records. An authorized colleague can register patients and manage visits.")}</p>}
        {recovery.error && <p role="alert" className="error">{recovery.error}</p>}
        {pending && <section className="recovery" aria-label={t("Unconfirmed booking")}><h2>{t("Check the booking result")}</h2><p>{t("Patient reference #{id}", { id: pending.data.patientId })} · {t(services[pending.data.service])} · {pending.data.localTime.replace("T", " at ")}{clock && " · " + clock.name}</p><p>{t("This request is saved in this browser. Retry it to confirm the result; if it never reached the server, it can book the original time while that time is still in the future. No request is sent automatically. Keep this site’s browser data until recovery is complete.")}</p><p>{t("{count} unresolved booking request(s). Resolve each before making other changes.", { count: recovery.intents.length })}</p><button disabled={busy || !recovery.ready} onClick={() => void change(() => sendBooking(pending), t("Booking request confirmed. Check its current status in the queue."))}>{t("Retry original booking")}</button></section>}
        <section id="appointment-queue" aria-labelledby="queue-heading">
          <div className="queue-heading"><div><h2 id="queue-heading">{date && date === today ? t("Today’s appointment queue") : t("Appointment queue")}</h2><p>{date || t("Select a date")}{queue.updated && clock && " · " + t("Updated {time}", { time: clock.time(queue.updated) })}</p></div><div className="queue-filters">{departments.data && departments.data.length > 0 && <div className="field"><label htmlFor="queue-department">{t("Show department")}</label><select id="queue-department" value={queueDepartment} onChange={(event) => setQueueDepartment(event.target.value)}><option value="">{t("All departments")}</option><option value="none">{t("No department")}</option>{departments.data.map((department) => <option key={department.id} value={department.id}>{department.name}</option>)}</select></div>}<div className="field"><label htmlFor="queue-status">{t("Show status")}</label><select id="queue-status" value={filter} onChange={(event) => setFilter(event.target.value as Status | "all")}><option value="all">{t("All statuses")}</option>{Object.entries(statuses).map(([id, label]) => <option key={id} value={id}>{t(label)}</option>)}</select></div></div></div>
          <div className="queue-summary" aria-label={t("Queue totals")}>{(["scheduled", "checked_in", "handed_off"] as const).map((status) => <p key={status}><strong>{queue.ready ? queue.data?.filter((item) => item.status === status).length : "—"}</strong>{t(statuses[status])}</p>)}</div>
          {queue.error ? <div className="empty error" role="alert"><h3>{t("Queue unavailable")}</h3><p>{t("Could not load the appointment queue. Actions are paused until records reload.")}</p><button className="secondary" onClick={refresh}>{t("Retry queue")}</button></div> : !date ? <p className="empty">{t("Select a date to view appointments.")}</p> : queue.loading ? <p className="empty" role="status">{t("Loading appointments…")}</p> : rows.length === 0 ? <div className="empty"><h3>{filter !== "all" || queue.data?.length ? t("No appointments with this status") : t("A clear queue for this date")}</h3><p>{queue.data?.length ? t("Choose another status to see the rest of the queue.") : queueDepartment ? t("No appointments match this department. Choose another filter to see more.") : t("Find a patient and book an available time to get started.")}</p></div> :
          <div className="scroll"><table><caption className="sr-only">{t("Appointments for {date}", { date })}{clock && ", " + clock.name}</caption><thead><tr><th scope="col">{t("Patient / service")}</th><th scope="col">{t("Status")}</th><th scope="col">{t("Next action")}</th></tr></thead>
            <tbody>{rows.map((item) => <tr key={item.id}>
              <td><strong>{patientLabel(item)}</strong> · {clock?.time(new Date(item.startsAt)) ?? item.startsAt}<span className="cell-meta">{t(services[item.service])} · #{item.id}</span>{item.waitingSince && <span className="cell-meta">{t("Waiting {minutes} min", { minutes: Math.max(0, Math.floor((now - Date.parse(item.waitingSince)) / 60_000)) })}</span>}</td>
              <td>{t(statuses[item.status])}</td>
              <td><div className="row-actions">{item.status === "scheduled" && <><button disabled={busy || writesPaused || !queue.ready} onClick={() => update(item, "checked_in")}>{t("Check in")}</button><details><summary>{t("More")}</summary><button className="secondary" disabled={busy || writesPaused || !queue.ready || !clock} onClick={() => update(item, "cancelled")}>{t("Cancel")}</button>{demo.data?.staffMode && new Date(item.startsAt).getTime() < now && <button className="secondary" disabled={busy || writesPaused || !queue.ready} onClick={() => update(item, "late")}>{t("Mark late arrival")}</button>}{demo.data?.staffMode && demo.data.canWrite !== false && <a href={`/staff/?visit=${item.id}&date=${date}&instance=${encodeURIComponent(item.instance)}#follow-up`}>{t("Reschedule")}</a>}</details></>}{(item.status === "checked_in" || item.status === "late") && <button disabled={busy || writesPaused || !queue.ready} onClick={() => update(item, "handed_off")}>{t("Hand off")}</button>}{item.status === "handed_off" && <span className="help">{t("Reception complete")}</span>}{(item.status === "cancelled" || item.status === "no_show") && <span className="help">{t("Slot released")}</span>}</div><History key={`${item.instance}:${item.id}`} id={item.id} instance={item.instance} revision={revision} formatTime={clock?.event} /></td>
            </tr>)}</tbody></table></div>}
        </section>
        <div className="controls">
          <section id="patient-register" aria-labelledby="patients-heading">
            <div className="section-heading"><div><h2 id="patients-heading">{t("Find a patient")}</h2><p>{t("Search by name, chart code or full phone number.")}</p></div></div>
            <form onSubmit={(event) => { event.preventDefault(); setPatientCode(String(new FormData(event.currentTarget).get("patientCode")).trim()); setSelected(null); setSlot(""); }}>
              <label>{t("Name, patient code or phone")}<input name="patientCode" maxLength={120} placeholder={t("e.g. Sharma or 0042")} disabled={busy || paused} /></label>
              <button className="secondary" disabled={busy || paused}>{t("Find patients")}</button>
            </form>
            <p className="help">{t("Leave blank to show the latest 100 patients.")}</p>
            {patients.loading && <p role="status">{t("Loading patient register…")}</p>}
            {patients.error && <p role="alert" className="error">{t("Could not load the patient register.")} <button className="secondary" onClick={refresh}>{t("Retry register")}</button></p>}
            {incompatiblePatients && <p role="alert" className="error">{isDemo ? t("Patient records belong to a different demo database. Refresh the patient register before booking.") : t("Patient records changed. Refresh the patient register before booking.")}</p>}
            {patients.ready && !patients.data?.length && <p>{isDemo ? t("No patients found. Check the search or register a new demo patient.") : t("No patients found. Check the search or register a new patient.")}</p>}
            <div className="register-block"><h3>{t("New patient?")}</h3>{!isDemo ? <p><a href="/staff/#patients">{t("Register a new patient in the staff workspace")}</a></p> : <form onSubmit={register}>
              <label>{t("New demo patient code")}<input value={code} onChange={(event) => setCode(event.target.value)} pattern="[0-9]{4}" inputMode="numeric" maxLength={4} placeholder="0042" required disabled={busy || writesPaused} /></label>
              <button className="secondary" disabled={busy || writesPaused}>{t("Register patient")}</button>
            </form>}</div>
          </section>
          <section id="book" aria-labelledby="booking-heading">
            <div className="section-heading"><div><h2 id="booking-heading">{t("Book an appointment")}</h2><p>{t("Availability includes bookings and active holds.")}</p></div></div>
            <form onSubmit={book} className="booking-form">
              <div className="field"><label htmlFor="booking-patient">{t("Patient")}</label><select id="booking-patient" value={patient?.id ?? ""} onChange={(event) => { setSelected(patientOptions.find((p) => String(p.id) === event.target.value) ?? null); setSlot(""); }} required disabled={busy || paused || !patients.ready}>
                <option value="">{isDemo ? t("Select a demo patient") : t("Select a patient")}</option>{patientOptions.map((p) => <option key={p.id} value={p.id}>{patientLabel(p)}</option>)}
              </select></div>
              <div className="field"><label htmlFor="booking-service">Service</label><select id="booking-service" value={service} onChange={(event) => { setService(event.target.value as Service); setSlot(""); }} disabled={busy || paused}>{Object.entries(services).map(([id, label]) => <option key={id} value={id}>{t(label)}</option>)}</select></div>
              {departments.data && departments.data.length > 0 && <div className="field"><label htmlFor="booking-department">{t("Department (optional)")}</label><select id="booking-department" value={departmentId} onChange={(event) => setDepartmentId(event.target.value)} disabled={busy || paused}><option value="">{t("No department")}</option>{departments.data.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select>{!departmentId && <p className="help">{t("Doctors and nurses assigned to a department will not see this visit.")}</p>}</div>}
              <div className="field"><label htmlFor="booking-time">{t("Time")}</label><select id="booking-time" value={selectedSlot ? slot : ""} onChange={(event) => { slotPatient.current = patient; setSlot(event.target.value); }} required disabled={busy || paused || !availability.ready}>
                <option value="">{availability.loading ? t("Checking availability…") : t("Select an available time")}</option>
                {availability.data?.map((item) => <option key={item.localTime} value={item.localTime} disabled={!item.available}>{item.localTime}{item.reason ? " · " + t(item.reason) : ""}</option>)}
              </select></div>
              <button type="button" className="secondary" disabled={busy || paused || !availability.data?.some((item) => item.available)} onClick={() => { const first = availability.data?.find((item) => item.available); if (first) { slotPatient.current = patient; setSlot(first.localTime); } }}>{t("Pick the next available time")}</button>
              <p className="help booking-help" role={availability.error ? "alert" : undefined}>{!patient ? t("Find or register a patient to see available times.") : availability.error ? t("Availability could not be loaded. Refresh to retry.") : availability.ready && !availability.data?.some((s) => s.available) ? t("No available times. Choose another service or date.") : selectedSlot ? t("{minutes} minutes · {count} {places} available at {slot} {zone}.", { minutes: selectedSlot.durationMinutes, count: selectedSlot.remaining, places: selectedSlot.remaining === 1 ? "place" : "places", slot, zone: clock?.name ?? t("facility time") }) : t("Choose a time to book for the selected date. Capacity is confirmed when saved.")}</p>
              {availability.ready && !availability.data?.some((item) => item.available) && date && <button type="button" className="secondary" onClick={() => { const d = new Date(`${date}T00:00:00Z`); d.setUTCDate(d.getUTCDate() + 1); setDate(d.toISOString().slice(0, 10)); setSlot(""); }}>{t("Try the next day")}</button>}
              <button disabled={busy || writesPaused || !date || !selectedSlot || !patients.ready}>{t("Book appointment")}</button>
            </form>
          </section>
        </div>
        <footer>{isDemo ? t("One facility · Synthetic reception demo · Handoff records reception progress, not a completed consultation.") : t("Handoff records reception progress, not a completed consultation.")}</footer>
      </main>
    </WorkspaceShell>;
}
