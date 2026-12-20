import type { Lang } from "./i18n.ts";

export interface Query { topic: string; [key: string]: unknown }
/** Javobning bir qismi: murakkab savolda har bir vosita natijasi alohida turadi. */
export interface Part {
  status: "answered" | "no_data" | "forbidden";
  text: string[];
  table?: { columns: string[]; rows: string[][] };
  quotes?: { document: string; title: string; adopted: string; clause?: string; text?: string; deadline?: string; href: string }[];
}
export interface Answer extends Part {
  sources: { kind: string; label: string; href?: string }[];
  suggest?: string[];
  query: Query;
  by: "rules" | "model";
  tools?: string[];
  parts?: Part[];
  summary?: string;
}

/** Davomiy savol («Buxoroda-chi?») oxirgi tushunilgan savolga bog'lanadi: tushunilmagani suhbatni uzmaydi. */
export const lastQuery = (answers: (Answer | undefined)[]): Query | undefined =>
  answers.findLast((a) => a && a.query.topic !== "none")?.query;

/** Suhbatdagi bitta savol. chat — qaysi suhbatga tegishli ekani. */
export interface Turn { id: string; chat: string; at: number; question: string; answer?: Answer; error?: string }

export const HISTORY = 10;
export const STORE = "index-ask";

/** Brauzerda oxirgi 10 ta javob berilgan savol saqlanadi. Yopiq bo'lim javoblari saqlanmaydi. */
export const toStore = (turns: Turn[]): Turn[] =>
  turns.filter((x) => x.answer && !["forecast", "risk"].includes(x.answer.query.topic) && !x.answer.tools?.some((n) => n === "forecast" || n === "risk_zones")).slice(-HISTORY);

/** Saqlangan tarixni o'qiydi: buzilgan yoki eski ko'rinishdagi yozuv tashlab yuboriladi. */
export function fromStore(raw: string | null): Turn[] {
  try {
    const list: unknown = JSON.parse(raw ?? "[]");
    if (!Array.isArray(list)) return [];
    return list.filter((x): x is Turn => typeof x?.id === "string" && typeof x.chat === "string" && typeof x.at === "number" && typeof x.question === "string"
      && Array.isArray(x.answer?.text) && Array.isArray(x.answer.sources) && typeof x.answer.query?.topic === "string").slice(-HISTORY);
  } catch {
    return [];
  }
}

/** Sayt ichidagi manba tanlangan tilda ochiladi, tashqisi (faqat https) o'zicha qoladi. */
export function sourceHref(lang: Lang, href?: string): { href: string; external: boolean } | null {
  if (!href) return null;
  if (href.startsWith("https://")) return { href, external: true };
  return href.startsWith("/") && !href.startsWith("//") ? { href: `/${lang}${href === "/" ? "" : href}`, external: false } : null;
}

/** Ustun sonli bo'lsa o'ngga tekislanadi. */
export const numeric = (rows: string[][], column: number): boolean =>
  rows.every((r) => /^[+−]?[\d—]/.test(r[column] ?? ""));
