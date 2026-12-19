import type { Name, Lang } from "./i18n.ts";
import { apostrophes, nm } from "./i18n.ts";

export type DocKind = "law" | "decree" | "resolution" | "government";
export type DocStatus = "no_text" | "new" | "sent" | "irrelevant";
export interface Doc { id: number; lex_id: number; kind: DocKind; number: string; title: string; adopted: string; effective: string | null; revision: number }
export interface Executor { code: string | null; name: Name; lead: boolean }
export interface Task {
  id: number; clause: string; paragraph_lex_id: number; context: string; text: string; details: string[];
  deadline: string | null; deadline_text: string | null; deadline_kind: "date" | "period" | "year" | "recurring" | null;
  funding: string | null; direction: string | null; all_regions: boolean; regions: number[]; executors: Executor[];
  own?: boolean; active?: boolean; edited?: boolean;
}
export interface Position { direction: string; region: number; year: number; score: number; rank: number; of: number }
export interface RegionDoc extends Doc { tasks: number; all_regions: boolean; directions: string[]; next_deadline: string | null }

export const lexUrl = (doc: number, paragraph?: number) => `https://lex.uz/uz/docs/${doc}${paragraph ? `#${paragraph}` : ""}`;

/** Bugungi sana Toshkent vaqti bo'yicha, YYYY-MM-DD. */
export const today = (now = new Date()) => new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Tashkent" }).format(now);

export const day = (iso: string | null | undefined) => (iso ? iso.slice(0, 10).split("-").reverse().join(".") : "—");

export type Timing = "past" | "soon" | "later" | "none";
/** Muddat holati: 30 kun ichidagisi yaqin hisoblanadi. Ijro holati tizimda yuritilmaydi, shuning uchun «bajarilmagan» deyilmaydi. */
export function timing(deadline: string | null, now: string): Timing {
  if (!deadline) return "none";
  if (deadline < now) return "past";
  return Date.parse(deadline) - Date.parse(now) <= 30 * 864e5 ? "soon" : "later";
}

const list = (xs: string[], max: number) => (xs.length > max ? `${xs.slice(0, max).join(", ")} …` : `${xs.join(", ")}.`);
const times = <K>(xs: K[]) => {
  const m = new Map<K, number>();
  for (const x of xs) m.set(x, (m.get(x) ?? 0) + 1);
  return [...m].sort((a, b) => b[1] - a[1]).map(([k]) => k);
};

/**
 * Hujjatning 4–7 qatorli mazmuni. Matn o'ylab topilmaydi: har bir qator hujjatdan ajratilgan
 * ma'lumotdan yig'iladi.
 */
export function summary(lang: Lang, x: { doc: Doc; total: number; tasks: Task[]; personal: boolean; now: string; names: { direction: (code: string) => string; region: (soato: number) => string } }): string[] {
  const { doc, total, tasks, now } = x;
  const i = { uz: 0, ru: 1, en: 2 }[lang];
  const say = (...v: [string, string, string]) => v[i]!;
  const out: string[] = [];
  const on = day(doc.adopted);
  const eff = doc.effective && doc.effective !== doc.adopted ? day(doc.effective) : "";
  out.push(say(`Hujjat ${on} kuni qabul qilingan${eff ? `, ${eff} dan kuchga kiradi` : ""}.`, `Документ принят ${on}${eff ? `, вступает в силу с ${eff}` : ""}.`,
    `Adopted on ${on}${eff ? `, in force from ${eff}` : ""}.`));
  const own = tasks.filter((k) => k.own).length;
  out.push(say(`Unda ${total} ta topshiriq bor${x.personal ? `. Sizga tegishlisi ${tasks.length} ta, idorangiz ijrochi bo‘lgani ${own} ta` : ""}.`,
    `Поручений в документе: ${total}${x.personal ? `. Касаются вас: ${tasks.length}, ваше ведомство исполнитель: ${own}` : ""}.`,
    `It contains ${total} assignments${x.personal ? `. ${tasks.length} concern you, and your body is an executor in ${own}` : ""}.`));
  const leads = times(tasks.flatMap((k) => k.executors.filter((e) => e.lead).map((e) => nm(e.name, lang))));
  if (leads.length) out.push(say("Asosiy ijrochilar: ", "Основные исполнители: ", "Main executors: ") + list(leads, 3));
  const dated = tasks.filter((k) => k.deadline).sort((a, b) => a.deadline!.localeCompare(b.deadline!));
  const next = dated.find((k) => k.deadline! >= now);
  if (next) out.push(say(`Eng yaqin muddat ${day(next.deadline)}, ${next.clause}-band.`, `Ближайший срок ${day(next.deadline)}, пункт ${next.clause}.`, `Nearest deadline ${day(next.deadline)}, clause ${next.clause}.`));
  else if (dated.length) out.push(say("Belgilangan muddatlarning hammasi o‘tgan.", "Все указанные сроки прошли.", "All stated deadlines have passed."));
  const money = times(tasks.flatMap((k) => (k.funding ? [apostrophes(k.funding)] : [])));
  if (money.length) out.push(say("Moliyalashtirish: ", "Финансирование: ", "Funding: ") + list(money, 2));
  const dirs = times(tasks.flatMap((k) => (k.direction ? [k.direction] : [])));
  if (dirs.length) out.push(say("INDEX yo‘nalishlari: ", "Направления INDEX: ", "INDEX directions: ") + list(dirs.map(x.names.direction), 3));
  const regions = times(tasks.flatMap((k) => k.regions));
  if (!x.personal && tasks.some((k) => k.all_regions)) out.push(say("Barcha hududlarga tegishli.", "Касается всех регионов.", "It applies to all regions."));
  else if (!x.personal && regions.length) out.push(say("Hududlar: ", "Регионы: ", "Regions: ") + list(regions.map(x.names.region), 4));
  return out;
}
