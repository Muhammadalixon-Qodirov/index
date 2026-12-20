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
  parts?: Part[];
  summary?: string;
}

/** Davomiy savol («Buxoroda-chi?») oxirgi tushunilgan savolga bog'lanadi: tushunilmagani suhbatni uzmaydi. */
export const lastQuery = (answers: (Answer | undefined)[]): Query | undefined =>
  answers.findLast((a) => a && a.query.topic !== "none")?.query;

/** Sayt ichidagi manba tanlangan tilda ochiladi, tashqisi (faqat https) o'zicha qoladi. */
export function sourceHref(lang: Lang, href?: string): { href: string; external: boolean } | null {
  if (!href) return null;
  if (href.startsWith("https://")) return { href, external: true };
  return href.startsWith("/") && !href.startsWith("//") ? { href: `/${lang}${href === "/" ? "" : href}`, external: false } : null;
}

/** Ustun sonli bo'lsa o'ngga tekislanadi. */
export const numeric = (rows: string[][], column: number): boolean =>
  rows.every((r) => /^[+−]?[\d—]/.test(r[column] ?? ""));
