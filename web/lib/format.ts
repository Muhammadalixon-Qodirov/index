import type { Lang } from "./i18n.ts";

// O'zbekcha va ruscha yozuvda bir xil: kasr vergul, minglik bo'sh joy bilan.
const locale = (lang: Lang) => (lang === "en" ? "en-GB" : "ru-RU");

export function num(v: number | null | undefined, lang: Lang, digits = 1): string {
  if (v == null || !Number.isFinite(v)) return "—";
  return new Intl.NumberFormat(locale(lang), { minimumFractionDigits: digits, maximumFractionDigits: digits })
    .format(v).replace("-", "−");
}

/** Xom qiymat: kattaligiga qarab 0–2 kasr xonasi. */
export function raw(v: number | null | undefined, lang: Lang): string {
  if (v == null || !Number.isFinite(v)) return "—";
  const a = Math.abs(v);
  return new Intl.NumberFormat(locale(lang), { maximumFractionDigits: a >= 1000 ? 0 : a >= 1 ? 1 : a === 0 ? 0 : 3 })
    .format(v).replace("-", "−");
}

export function signed(v: number | null | undefined, lang: Lang, digits = 1): string {
  if (v == null || !Number.isFinite(v)) return "—";
  const s = num(Math.abs(v), lang, digits);
  if (Number(Math.abs(v).toFixed(digits)) === 0) return s;
  return (v > 0 ? "+" : "−") + s;
}

/** Sana va vaqt Toshkent vaqti bo'yicha: 19.12.2026, 16:44. */
export function when(iso: string | null | undefined): string {
  if (!iso) return "—";
  return new Intl.DateTimeFormat("ru-RU", { dateStyle: "short", timeStyle: "short", timeZone: "Asia/Tashkent" }).format(new Date(iso));
}

export const percent = (v: number | null | undefined, lang: Lang, digits = 0) => (v == null ? "—" : `${num(v * 100, lang, digits)}%`);
