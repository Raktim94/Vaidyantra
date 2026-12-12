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
};

type Ctx = { locale: Locale; setLocale: (value: Locale) => void; t: (text: string) => string };
const I18n = createContext<Ctx>({ locale: "en", setLocale: () => {}, t: (text) => text });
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
  const t = (text: string) => (locale === "bn" ? bn[text] ?? text : text);
  return <I18n.Provider value={{ locale, setLocale, t }}>{children}</I18n.Provider>;
}

export function LanguageSelect() {
  const { locale, setLocale, t } = useT();
  return <label className="language-select"><span className="sr-only">{t("Language")}</span>
    <select aria-label="Language / ভাষা" value={locale} onChange={(event) => setLocale(event.target.value as Locale)}><option value="en">English</option><option value="bn">বাংলা</option></select></label>;
}
