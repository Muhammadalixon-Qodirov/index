import { num } from "./format.ts";
import { LANGS, type Lang, type Name } from "./i18n.ts";

export type PeopleRule = "worse" | "share" | "rest" | "children" | "count";
type Row = (number | null)[];

/** Qatorlar tartibi: values[hudud][yil], hududlar va yillar Headline ichidagi ro'yxat bo'yicha. */
export interface HeadlineItem {
  code: string; direction: string; name: Name; unit: Name; orientation: "P" | "N" | "U"; digits: number;
  people_rule: PeopleRule; datasets: number[]; national: Row; values: Row[]; people: Row[];
}
export interface Headline {
  years: number[]; regions: number[]; items: HeadlineItem[]; gini: Row; decile: Row;
  sources: { dataset: number; name: string; unit: string | null; url: string; fetched: string; sha256: string }[];
}

const known = (row: Row) => row.filter((v): v is number => v != null);

/** Hududlar qiymatlarining standart og'ishi: xarita ranglari shu o'lchovda bo'linadi. */
export function sigma(row: Row): number {
  const v = known(row);
  if (v.length < 2) return 0;
  const m = v.reduce((a, b) => a + b, 0) / v.length;
  return Math.sqrt(v.reduce((a, b) => a + (b - m) ** 2, 0) / v.length);
}

/** Respublika qiymatidan farq, σ birligida; musbat — ahvol yaxshiroq. */
export function lead(v: number | null | undefined, national: number | null | undefined, s: number, less: boolean): number | null {
  if (v == null || national == null || !s) return null;
  return ((v - national) / s) * (less ? -1 : 1);
}

export const NEAR = 0.25, FAR = 1;
export type Tone = "W2" | "W1" | "M" | "B1" | "B2" | 0;
/** Besh pog'ona: ancha yomon, yomonroq, respublikaga yaqin, yaxshiroq, ancha yaxshi; ma'lumot yo'q — 0. */
export function tone(d: number | null): Tone {
  if (d == null) return 0;
  if (Math.abs(d) < NEAR) return "M";
  return d > 0 ? (d >= FAR ? "B2" : "B1") : d <= -FAR ? "W2" : "W1";
}

/** 0–100 shkala: 0 — shu yildagi eng yomon hudud, 100 — eng yaxshi hudud. */
export function position(v: number | null | undefined, row: Row, less: boolean): number | null {
  const k = known(row);
  if (v == null || k.length < 2) return null;
  const [lo, hi] = [Math.min(...k), Math.max(...k)];
  if (hi === lo) return null;
  const p = ((v - lo) / (hi - lo)) * 100;
  return Math.min(100, Math.max(0, less ? 100 - p : p));
}

export function rankOf(i: number, row: Row, less: boolean): number | null {
  const v = row[i];
  return v == null ? null : 1 + known(row).filter((x) => (less ? x < v : x > v)).length;
}

/** Kishi soni: 1 234 → "1 234", 45 600 → "46 ming", 2 340 000 → "2,3 mln". */
export function people(v: number | null | undefined, lang: Lang): string {
  if (v == null) return "—";
  const i = LANGS.indexOf(lang);
  if (v >= 999_500) return `${num(v / 1e6, lang, 1)} ${["mln", "млн", "mln"][i]}`;
  if (v >= 10_000) return `${num(v / 1e3, lang, 0)} ${["ming", "тыс.", "thousand"][i]}`;
  return num(v, lang, 0);
}

// Har bir yozuv: [o'zbekcha, ruscha, inglizcha].
const texts = {
  title: ["10 asosiy ko‘rsatkich", "10 основных показателей", "10 key indicators"],
  national: ["Respublika", "Республика", "National"],
  away: ["Respublikadan farq", "Отличие от республики", "Difference from national"],
  affected: ["Ta’sirlangan aholi", "Затронуто людей", "People affected"],
  circles: ["Doiralar", "Круги", "Circles"],
  circleKey: ["Doira yuzasi ta’sirlangan aholi soniga mos. Eng kattasi", "Площадь круга соответствует числу затронутых людей. Самый большой", "Circle area shows the number of people affected. The largest"],
  noCircle: ["Bu yilda o‘rtachadan orqada qolgan hudud yo‘q.", "В этом году нет отстающих регионов.", "No region is behind in this year."],
  worse: ["respublikadan yomon", "хуже республики", "worse than national"],
  better: ["respublikadan yaxshi", "лучше республики", "better than national"],
  less: ["Kam bo‘lgani yaxshi", "Чем меньше, тем лучше", "Less is better"],
  more: ["Ko‘p bo‘lgani yaxshi", "Чем больше, тем лучше", "More is better"],
  change: ["O‘tgan yilga nisbatan", "К прошлому году", "Vs previous year"],
  dataFrom: ["Bu ko‘rsatkich bo‘yicha hududlar ma’lumoti bor yillar", "Данные по регионам есть за годы", "Regional data are available for"],
  compareMode: ["Solishtirish", "Сравнить", "Compare"],
  compareHint: ["2–4 ta hududni xaritadan yoki ro‘yxatdan tanlang.", "Выберите 2–4 региона на карте или в списке.", "Choose 2–4 regions on the map or in the list."],
  compareOff: ["Solishtirishni yopish", "Закрыть сравнение", "Close comparison"],
  profile: ["Hudud 10 ko‘rsatkich bo‘yicha", "Регион по 10 показателям", "The region across 10 indicators"],
  barKey: ["Chiziq 0–100: shu yildagi eng yomon hududdan eng yaxshisigacha. Tik belgi — respublika qiymati.", "Полоса 0–100: от худшего региона года до лучшего. Отметка — значение по республике.", "The bar runs 0–100 from the worst region of the year to the best. The tick marks the national value."],
  weakest: ["Eng zaif 3 ko‘rsatkich", "3 самых слабых показателя", "3 weakest indicators"],
  noWeak: ["Respublikadan yomon ko‘rsatkich yo‘q.", "Нет показателей хуже республиканских.", "No indicator is worse than the national value."],
  documents: ["Shu hududga oid hujjatlar", "Документы по региону", "Documents for this region"],
  tasks: ["topshiriq", "поруч.", "assignments"],
  deadline: ["muddat", "срок", "due"],
  how: ["Qanday hisoblandi", "Как рассчитано", "How it is calculated"],
  biggest: ["Eng katta farq", "Самый большой разрыв", "The biggest gap"],
  ratio: ["Necha marta", "Во сколько раз", "Ratio"],
  times: ["marta", "раза", "times"],
  bestRegion: ["Eng yaxshi", "Лучший", "Best"],
  worstRegion: ["Eng yomon", "Худший", "Worst"],
  indicator: ["Ko‘rsatkich", "Показатель", "Indicator"],
  giniTitle: ["Aholi daromadlari tengsizligi", "Неравенство доходов населения", "Income inequality"],
  giniNote: ["Faqat respublika bo‘yicha. Hududlar kesimida rasmiy ma’lumot e’lon qilinmaydi.", "Только по республике. Официальных данных по регионам не публикуется.", "National level only. No official regional data are published."],
  gini: ["Jini koeffitsiyenti", "Коэффициент Джини", "Gini coefficient"],
  giniHelp: ["0 — daromad hammada teng, 1 — hammasi bir kishida", "0 — доходы равны, 1 — всё у одного", "0 means equal incomes, 1 means one person has everything"],
  decile: ["10% eng boy va 10% eng kam daromadli aholi farqi", "Разрыв между 10% самых богатых и 10% самых бедных", "Gap between the richest 10% and the poorest 10%"],
  raw: ["Bu yerda manbadagi asl qiymatlar ko‘rsatilgan, bo‘sh yillar to‘ldirilmagan.", "Показаны исходные значения из источника, пропуски не заполнены.", "These are the original source values; missing years are not filled."],
  fetched: ["yuklangan", "загружено", "downloaded"],
  key: ["nazorat kodi", "контрольный код", "checksum"],
  r_worse: ["Hududning qiymati respublikanikidan yomon bo‘lsa, butun aholisi ta’sirlangan deb olinadi, aks holda 0.", "Если значение региона хуже республиканского, затронутым считается всё его население, иначе 0.", "If the region is worse than the national value, its whole population counts as affected; otherwise 0."],
  r_share: ["Aholi soni × ko‘rsatkich foizi.", "Население × процент показателя.", "Population × the indicator’s percentage."],
  r_rest: ["Aholi soni × (100 − ko‘rsatkich foizi). Uylar ulushi aholi ulushiga teng deb olingan, natija taxminiy.", "Население × (100 − процент показателя). Доля жилья принята равной доле населения, результат приблизительный.", "Population × (100 − the percentage). The share of homes is taken as the share of people, so the result is approximate."],
  r_children: ["3–5 yoshli bolalar soni × (100 − qamrov foizi). Yosh guruhi qamrov ko‘rsatkichi (3–6 yosh) bilan to‘liq bir xil emas, natija taxminiy.", "Число детей 3–5 лет × (100 − процент охвата). Возрастная группа не полностью совпадает с охватом (3–6 лет), результат приблизительный.", "Children aged 3–5 × (100 − coverage). The age group does not fully match the coverage indicator (3–6), so the result is approximate."],
  r_unemployed: ["Rasmiy e’lon qilingan ishsizlar soni.", "Официально опубликованное число безработных.", "The officially published number of unemployed people."],
  r_infants: ["1 yoshgacha vafot etgan bolalarning rasmiy soni.", "Официальное число умерших детей до 1 года.", "The official number of children who died before age one."],
  n_internet: ["Abonentlar shartnomalar bo‘yicha sanaladi, shuning uchun qiymat 100 dan oshishi mumkin. Toshkent shahri va Toshkent viloyati birga hisoblangan, ikkalasiga bitta qiymat berilgan.", "Абонентов считают по договорам, поэтому значение может превышать 100. Город Ташкент и Ташкентская область посчитаны вместе, у них одно значение.", "Subscribers are counted by contract, so the value can exceed 100. Tashkent City and Tashkent Region are calculated together and share one value."],
  colourKey: ["Rang — respublika qiymatidan farq", "Цвет — отличие от республики", "Colour shows the difference from the national value"],
} satisfies Record<string, readonly [string, string, string]>;

export type HeadlineKey = keyof typeof texts;
export const headlineText = (lang: Lang) => (key: HeadlineKey) => texts[key][LANGS.indexOf(lang)] as string;

/** Ta'sirlangan aholi formulasining matni. Hisobning o'zi serverda: core/internal/headline/people.go */
export const ruleText = (x: { code: string; people_rule: PeopleRule }): HeadlineKey =>
  x.people_rule === "count" ? (x.code === "MB-017" ? "r_unemployed" : "r_infants") : `r_${x.people_rule}`;

/** "Navoiy viloyati" → "Navoiy viloyatida"; rus va ingliz tillarida nom o'zgarmaydi. */
export const inRegion = (name: string, lang: Lang) => (lang === "uz" ? `${name}da` : name);
