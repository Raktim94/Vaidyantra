"use client";

import { createContext, useContext, useEffect, useState, type ReactNode } from "react";

export type Locale = "en" | "bn";
const storageKey = "vaidyantra.language.v1";

// English text is the key. A missing Bengali entry falls back to English, so a
// new string is never blank. Clinical wording should be reviewed by a native
// speaker before any pilot.
const bn: Record<string, string> = {
  // Navigation and shell
  "Outpatient reception": "বহির্বিভাগ রিসেপশন", "Front desk": "ফ্রন্ট ডেস্ক", "Find a patient, reserve a time, and manage arrivals.": "রোগী খুঁজুন, সময় ঠিক করুন এবং আগমন পরিচালনা করুন।",
  "Synthetic data demo": "কৃত্রিম তথ্যের ডেমো", "Search by name, chart code or full phone number.": "নাম, চার্ট কোড বা সম্পূর্ণ ফোন নম্বর দিয়ে খুঁজুন।",
  "Book an appointment": "অ্যাপয়েন্টমেন্ট বুক করুন", "Availability includes bookings and active holds.": "উপলব্ধতায় বুকিং ও সক্রিয় সংরক্ষণ ধরা আছে।",
  "Today’s appointment queue": "আজকের অ্যাপয়েন্টমেন্টের সারি", "Appointment queue": "অ্যাপয়েন্টমেন্টের সারি", "All statuses": "সব অবস্থা", "Show status": "অবস্থা দেখান",
  "Sign in with a synthetic staff account": "কৃত্রিম স্টাফ অ্যাকাউন্টে সাইন ইন করুন",
  
  
  
  
  "Sign out": "সাইন আউট",
  "Skip to workspace": "মূল কাজের অংশে যান", "Workspace navigation": "ওয়ার্কস্পেস নেভিগেশন", "Hospital workspace": "হাসপাতাল ওয়ার্কস্পেস",
  "Today": "আজ", "Search": "খোঁজ", "Book": "বুকিং", "Tasks": "কাজ", "Staff workspace": "স্টাফ ওয়ার্কস্পেস",
  "Reception demo": "রিসেপশন ডেমো", "Synthetic records only.": "শুধুমাত্র কৃত্রিম রেকর্ড।", "Language": "ভাষা",
  // Staff header
  "Vaidyantra · synthetic demo": "বৈদ্যযন্ত্র · কৃত্রিম ডেমো", "Choose a section to continue your work.": "কাজ চালিয়ে যেতে একটি বিভাগ বেছে নিন।",
  "Back to the front desk": "ফ্রন্ট ডেস্কে ফিরুন", "Refresh workspace": "ওয়ার্কস্পেস রিফ্রেশ করুন", "Checking staff access…": "স্টাফ অ্যাক্সেস যাচাই হচ্ছে…",
  "Your role · single synthetic facility": "আপনার ভূমিকা · একটি কৃত্রিম সুবিধা",
  "Manage the queue, patient records, follow-up and shared work.": "সারি, রোগীর রেকর্ড, ফলো-আপ ও যৌথ কাজ পরিচালনা করুন।",
  "Manage reception work and review patient identity decisions.": "রিসেপশনের কাজ পরিচালনা করুন ও রোগীর পরিচয়-সংক্রান্ত সিদ্ধান্ত পর্যালোচনা করুন।",
  "View reception work. Changes require an authorized staff member.": "রিসেপশনের কাজ দেখুন। পরিবর্তনের জন্য অনুমোদিত স্টাফ প্রয়োজন।",
  "Publish reception policies and record clinician absences.": "রিসেপশন নীতি প্রকাশ করুন ও চিকিৎসকের অনুপস্থিতি নথিভুক্ত করুন।",
  "Manage the item catalogue, receipts and transfers.": "পণ্য তালিকা, প্রাপ্তি ও স্থানান্তর পরিচালনা করুন।",
  "View the item catalogue, receipts, stock and transfers.": "পণ্য তালিকা, প্রাপ্তি, মজুত ও স্থানান্তর দেখুন।",
  "receptionist": "রিসেপশনিস্ট", "identity steward": "পরিচয় তত্ত্বাবধায়ক", "reception viewer": "রিসেপশন দর্শক",
  "scheduling admin": "সময়সূচি প্রশাসক", "stores manager": "ভাণ্ডার ব্যবস্থাপক", "stores viewer": "ভাণ্ডার দর্শক",
  // Tabs
  "Overview": "সারসংক্ষেপ", "AI intake": "এআই ইনটেক", "Queue": "সারি", "Follow-up": "ফলো-আপ", "Patients": "রোগী",
  "Cancellation reviews": "বাতিলের পর্যালোচনা", "Policy and absences": "নীতি ও অনুপস্থিতি", "Inventory": "ইনভেন্টরি",
  // Overview
  "Synthetic single facility": "একটি কৃত্রিম সুবিধা", "Refresh figures": "সংখ্যা রিফ্রেশ করুন", "Refreshing…": "রিফ্রেশ হচ্ছে…",
  "Some summary figures could not be loaded.": "কিছু সারসংক্ষেপ সংখ্যা লোড করা যায়নি।",
  "Appointments today": "আজকের অ্যাপয়েন্টমেন্ট", "Waiting at desk": "ডেস্কে অপেক্ষায়", "Checked in or late": "চেক-ইন বা দেরিতে আসা",
  "In outpatient queue": "বহির্বিভাগের সারিতে", "Open tasks": "খোলা কাজ", "overdue": "মেয়াদোত্তীর্ণ",
  "Today by status": "আজ অবস্থা অনুযায়ী", "Today's appointments are unavailable.": "আজকের অ্যাপয়েন্টমেন্ট পাওয়া যাচ্ছে না।",
  "No appointments are booked today.": "আজ কোনো অ্যাপয়েন্টমেন্ট বুক করা নেই।", "Needs attention": "মনোযোগ দরকার",
  "Nothing is overdue.": "কিছুই মেয়াদোত্তীর্ণ নয়।", "Task": "কাজ", "Review": "পর্যালোচনা", "Due": "সময়সীমা",
  "Open queue": "সারি খুলুন", "Find a patient": "রোগী খুঁজুন", "Catalogue items": "তালিকাভুক্ত পণ্য", "Facility date": "সুবিধার তারিখ",
  "Manage policy and absences": "নীতি ও অনুপস্থিতি পরিচালনা", "Open inventory": "ইনভেন্টরি খুলুন",
  "scheduled": "নির্ধারিত", "checked in": "চেক-ইন হয়েছে", "late": "দেরি", "handed off": "হস্তান্তরিত", "cancelled": "বাতিল", "no show": "অনুপস্থিত",
  "Loading overview…": "সারসংক্ষেপ লোড হচ্ছে…",
  "Tasks could not be loaded. Refresh to retry.": "কাজের তালিকা লোড হয়নি। আবার চেষ্টা করতে রিফ্রেশ করুন।",
  "Visits needing action": "যেসব ভিজিটে কাজ বাকি",
  "No visits need action right now.": "এই মুহূর্তে কোনো ভিজিটে কাজ বাকি নেই।",
  "More visits are in the queue.": "সারিতে আরও ভিজিট আছে।",
  "General outpatient": "সাধারণ বহির্বিভাগ",
  // AI intake
  "AI intake assistant": "এআই ইনটেক সহায়ক",
  "Type why the patient is visiting. The assistant suggests a service, an urgency and a handoff note. Staff make the decision. Do not type names or phone numbers.": "রোগী কেন এসেছেন তা লিখুন। সহায়ক একটি সেবা, জরুরিত্বের মাত্রা ও হস্তান্তর নোট প্রস্তাব করবে। সিদ্ধান্ত নেবেন স্টাফ। নাম বা ফোন নম্বর লিখবেন না।",
  "Reason for visit": "আসার কারণ", "For example: fever and cough since yesterday": "যেমন: গতকাল থেকে জ্বর ও কাশি", "Suggest": "প্রস্তাব দিন", "Thinking…": "ভাবছি…",
  "Examples": "উদাহরণ", "Mild cough and sore throat for two days": "দুই দিন ধরে হালকা কাশি ও গলাব্যথা",
  "Dressing change and review of wound after stitches": "সেলাইয়ের পর ক্ষতের ড্রেসিং বদল ও পর্যালোচনা",
  "Sudden chest pain and short of breath": "হঠাৎ বুকে ব্যথা ও শ্বাসকষ্ট", "Severe stomach pain since morning": "সকাল থেকে পেটে তীব্র ব্যথা",
  "Warning signs found": "সতর্কতামূলক লক্ষণ পাওয়া গেছে", "Handoff note": "হস্তান্তর নোট", "Questions to ask": "যে প্রশ্নগুলো করা যায়",
  "Service": "সেবা", "Safety rules only": "শুধু নিরাপত্তা নিয়ম", "Copy handoff note": "হস্তান্তর নোট কপি করুন", "Copied": "কপি হয়েছে",
  "Find a patient ": "রোগী খুঁজুন", "No suggestion could be made.": "কোনো প্রস্তাব দেওয়া যায়নি।", "routine": "সাধারণ", "expedited": "দ্রুত", "emergency": "জরুরি",
  "general": "সাধারণ", "follow-up": "ফলো-আপ",
  // Front desk booking, queue and history
  "Booking and queue date": "বুকিং ও সারির তারিখ",
  "Starts every {minutes} minutes": "প্রতি {minutes} মিনিট পর শুরু",
  "Schedule details could not load. Refresh to retry.": "সময়সূচি লোড হয়নি। আবার চেষ্টা করতে রিফ্রেশ করুন।",
  "Sign in to load the schedule.": "সময়সূচি দেখতে সাইন ইন করুন।",
  "Sign in to use the front desk.": "ফ্রন্ট ডেস্ক ব্যবহার করতে সাইন ইন করুন।",
  "Refresh": "রিফ্রেশ করুন",
  "Saving changes…": "পরিবর্তন সংরক্ষণ হচ্ছে…",
  "Reschedule this appointment": "এই অ্যাপয়েন্টমেন্টের সময় বদলান",
  "Your entries are preserved. Refresh to check the current records before retrying.": "আপনার দেওয়া তথ্য রাখা হয়েছে। আবার চেষ্টা করার আগে রিফ্রেশ করে বর্তমান রেকর্ড দেখুন।",
  "The demo database could not be identified. Changes are paused. Refresh to retry.": "ডেমো ডেটাবেস শনাক্ত করা যায়নি। পরিবর্তন স্থগিত আছে। আবার চেষ্টা করতে রিফ্রেশ করুন।",
  "Your role can view reception records. An authorized colleague can register patients and manage visits.": "আপনার ভূমিকায় রিসেপশনের রেকর্ড দেখা যায়। অনুমোদিত সহকর্মী রোগী নিবন্ধন ও ভিজিট পরিচালনা করতে পারবেন।",
  "Unconfirmed booking": "অনিশ্চিত বুকিং",
  "Check the booking result": "বুকিংয়ের ফল যাচাই করুন",
  "Patient reference #{id}": "রোগীর রেফারেন্স #{id}",
  "This request is saved in this browser. Retry it to confirm the result; if it never reached the server, it can book the original time while that time is still in the future. No request is sent automatically. Keep this site’s browser data until recovery is complete.": "এই অনুরোধটি এই ব্রাউজারে সংরক্ষিত। ফল নিশ্চিত করতে আবার চেষ্টা করুন। অনুরোধটি সার্ভারে না পৌঁছে থাকলে, মূল সময়টি এখনো ভবিষ্যতে থাকলে বুকিং হতে পারে। স্বয়ংক্রিয়ভাবে কোনো অনুরোধ পাঠানো হয় না। ফল নিশ্চিত না হওয়া পর্যন্ত এই সাইটের ব্রাউজার তথ্য মুছবেন না।",
  "{count} unresolved booking request(s). Resolve each before making other changes.": "{count}টি বুকিং অনুরোধের ফল জানা যায়নি। অন্য পরিবর্তনের আগে প্রতিটির ফল যাচাই করুন।",
  "Booking request confirmed. Check its current status in the queue.": "বুকিং অনুরোধ নিশ্চিত হয়েছে। সারিতে এর বর্তমান অবস্থা দেখুন।",
  "Retry original booking": "মূল বুকিং আবার চেষ্টা করুন",
  "Select a date": "তারিখ বেছে নিন",
  "Updated {time}": "হালনাগাদ: {time}",
  "Queue totals": "সারির মোট সংখ্যা",
  "Queue unavailable": "সারি পাওয়া যাচ্ছে না",
  "Could not load the appointment queue. Actions are paused until records reload.": "অ্যাপয়েন্টমেন্টের সারি লোড হয়নি। রেকর্ড আবার লোড না হওয়া পর্যন্ত কাজ স্থগিত।",
  "Retry queue": "সারি আবার লোড করুন",
  "Select a date to view appointments.": "অ্যাপয়েন্টমেন্ট দেখতে তারিখ বেছে নিন।",
  "Loading appointments…": "অ্যাপয়েন্টমেন্ট লোড হচ্ছে…",
  "No appointments with this status": "এই অবস্থায় কোনো অ্যাপয়েন্টমেন্ট নেই",
  "A clear queue for this date": "এই তারিখে সারি খালি",
  "Choose another status to see the rest of the queue.": "সারির অন্য অ্যাপয়েন্টমেন্ট দেখতে অন্য অবস্থা বেছে নিন।",
  "Find a patient and book an available time to get started.": "শুরু করতে রোগী খুঁজে একটি খালি সময় বুক করুন।",
  "Appointments for {date}": "{date} তারিখের অ্যাপয়েন্টমেন্ট",
  "Time": "সময়",
  "Patient / service": "রোগী / সেবা",
  "Status": "অবস্থা",
  "Next action": "পরবর্তী কাজ",
  "Waiting {minutes} min": "{minutes} মিনিট ধরে অপেক্ষায়",
  "Check in": "উপস্থিতি নথিভুক্ত করুন",
  "Cancel": "বাতিল করুন",
  "Mark late arrival": "দেরিতে আগমন নথিভুক্ত করুন",
  "Hand off": "হস্তান্তর করুন",
  "Reception complete": "রিসেপশনের কাজ শেষ",
  "Slot released": "সময়টি খালি হয়েছে",
  "Name, patient code or phone": "নাম, রোগীর কোড বা ফোন নম্বর",
  "e.g. Sharma or 0042": "যেমন: শর্মা বা 0042",
  "Find patients": "রোগী খুঁজুন",
  "Leave blank to show the latest 100 patients.": "সর্বশেষ ১০০ জন রোগী দেখতে খালি রাখুন।",
  "Loading patient register…": "রোগীর তালিকা লোড হচ্ছে…",
  "Could not load the patient register.": "রোগীর তালিকা লোড হয়নি।",
  "Retry register": "তালিকা আবার লোড করুন",
  "Patient records belong to a different demo database. Refresh the patient register before booking.": "রোগীর রেকর্ড অন্য ডেমো ডেটাবেসের। বুকিংয়ের আগে রোগীর তালিকা রিফ্রেশ করুন।",
  "No patients found. Check the search or register a new demo patient.": "কোনো রোগী পাওয়া যায়নি। অনুসন্ধান যাচাই করুন বা নতুন ডেমো রোগী নিবন্ধন করুন।",
  "New patient?": "নতুন রোগী?",
  "New demo patient code": "নতুন ডেমো রোগীর কোড",
  "Register patient": "রোগী নিবন্ধন করুন",
  "Patient": "রোগী",
  "Select a demo patient": "ডেমো রোগী বেছে নিন",
  "Checking availability…": "খালি সময় খোঁজা হচ্ছে…",
  "Select an available time": "খালি সময় বেছে নিন",
  "Find or register a patient to see available times.": "খালি সময় দেখতে রোগী খুঁজুন বা নিবন্ধন করুন।",
  "Availability could not be loaded. Refresh to retry.": "খালি সময় লোড হয়নি। আবার চেষ্টা করতে রিফ্রেশ করুন।",
  "No available times. Choose another service or date.": "কোনো খালি সময় নেই। অন্য সেবা বা তারিখ বেছে নিন।",
  "{minutes} minutes · {count} {places} available at {slot} {zone}.": "{minutes} মিনিট · {slot} {zone}-এ {count}টি স্থান খালি।",
  "facility time": "কেন্দ্রের সময়",
  "Choose a time to book for the selected date. Capacity is confirmed when saved.": "নির্বাচিত তারিখে বুক করতে একটি সময় বেছে নিন। সংরক্ষণের সময় খালি স্থান নিশ্চিত করা হবে।",
  "Book appointment": "অ্যাপয়েন্টমেন্ট বুক করুন",
  "One facility · Synthetic reception demo · Handoff records reception progress, not a completed consultation.": "একটি কেন্দ্র · কৃত্রিম রিসেপশন ডেমো · হস্তান্তর রিসেপশনের অগ্রগতি নথিভুক্ত করে, পরামর্শ সম্পন্ন হওয়া নয়।",
  "Patient registered.": "রোগী নিবন্ধিত হয়েছে।",
  "The request failed. Refresh and try again.": "অনুরোধ ব্যর্থ হয়েছে। রিফ্রেশ করে আবার চেষ্টা করুন।",
  "The demo database changed. Find the patient again before booking.": "ডেমো ডেটাবেস বদলেছে। বুক করার আগে রোগীকে আবার খুঁজুন।",
  "Appointment booked for {patient} · {service} · {date} at {time}.": "{patient}-এর অ্যাপয়েন্টমেন্ট বুক হয়েছে · {service} · {date}, {time}।",
  "Cancel {service} for {patient} at {time}? This releases the slot.": "{time}-এ {patient}-এর {service} বাতিল করবেন? এতে সময়টি খালি হবে।",
  "Appointment marked {status}.": "অ্যাপয়েন্টমেন্টের অবস্থা: {status}।",
  "General outpatient": "সাধারণ বহির্বিভাগ",
  "Scheduled": "নির্ধারিত",
  "Checked in": "উপস্থিতি নথিভুক্ত",
  "Handed off": "হস্তান্তরিত",
  "Cancelled": "বাতিল",
  "Arrived late": "দেরিতে এসেছেন",
  "No-show": "অনুপস্থিত",
  "Temporarily held": "সাময়িকভাবে সংরক্ষিত",
  "Service fully booked": "এই সেবার সব সময় বুক করা হয়েছে",
  "Patient already booked": "রোগীর সময় আগে থেকেই বুক করা আছে",
  "Shared capacity unavailable": "যৌথ সেবার জন্য খালি স্থান নেই",
  "That appointment time has passed. Choose a future time.": "অ্যাপয়েন্টমেন্টের সময় পেরিয়ে গেছে। ভবিষ্যতের একটি সময় বেছে নিন।",
  "Connection lost. The server result is unknown.": "সংযোগ বিচ্ছিন্ন হয়েছে। সার্ভারের ফল জানা যায়নি।",
  "The server response could not be read. The result is unknown.": "সার্ভারের উত্তর পড়া যায়নি। ফল জানা যায়নি।",
  "Time has passed": "সময় পেরিয়ে গেছে",
  "History": "ইতিহাস",
  "for appointment {id}": "অ্যাপয়েন্টমেন্ট {id}-এর জন্য",
  "Loading history…": "ইতিহাস লোড হচ্ছে…",
  "Retry history": "ইতিহাস আবার লোড করুন",
};

type Values = Record<string, string | number>;

function interpolate(text: string, values?: Values) {
  return values ? text.replace(/\{(\w+)\}/g, (placeholder, key: string) => String(values[key] ?? placeholder)) : text;
}

type Ctx = { locale: Locale; setLocale: (value: Locale) => void; t: (text: string, values?: Values) => string };
const I18n = createContext<Ctx>({ locale: "en", setLocale: () => {}, t: interpolate });
export const useT = () => useContext(I18n);

function detect(): Locale {
  try {
    const saved = localStorage.getItem(storageKey);
    if (saved === "en" || saved === "bn") return saved;
  } catch { /* storage may be blocked; fall through to the browser preference */ }
  const preferred = typeof navigator === "undefined" ? [] : navigator.languages?.length ? navigator.languages : [navigator.language];
  for (const tag of preferred) { const base = tag.toLowerCase().split("-")[0]; if (base === "bn") return "bn"; if (base === "en") return "en"; }
  return "en";
}

export function I18nProvider({ children }: { children: ReactNode }) {
  const [locale, setLocaleState] = useState<Locale>("en");
  // Start in English so server and first client render match, then apply the preference.
  useEffect(() => { setLocaleState(detect()); }, []);
  useEffect(() => { document.documentElement.lang = locale; }, [locale]);
  function setLocale(value: Locale) { setLocaleState(value); try { localStorage.setItem(storageKey, value); } catch { /* choice applies for this visit only */ } }
  const t = (text: string, values?: Values) => interpolate(locale === "bn" ? bn[text] ?? text : text, values);
  return <I18n.Provider value={{ locale, setLocale, t }}>{children}</I18n.Provider>;
}

export function LanguageSelect() {
  const { locale, setLocale, t } = useT();
  return <label className="language-select"><span className="sr-only">{t("Language")}</span>
    <select aria-label="Language / ভাষা" value={locale} onChange={(event) => setLocale(event.target.value as Locale)}><option value="en">English</option><option value="bn">বাংলা</option></select></label>;
}
