import { LANGS, type Lang } from "./i18n.ts";

type Text = readonly [string, string, string];
export const pickText = (t: Text, lang: Lang) => t[LANGS.indexOf(lang)] as string;

export const STEPS: { title: Text; text: Text; formula?: string }[] = [
  { title: ["Tekshiruv", "Проверка", "Validation"], text: ["Ma’lumotda jiddiy xato bo‘lsa, hisob boshlanmaydi. Kirish ma’lumotlari nazorat kodi (SHA-256) bilan muhrlanadi.", "При серьёзной ошибке в данных расчёт не начинается. Входные данные фиксируются контрольным кодом (SHA-256).", "If the data has a serious error, the calculation does not start. Inputs are sealed with a checksum (SHA-256)."] },
  { title: ["Bo‘shliqlarni to‘ldirish", "Заполнение пропусков", "Filling gaps"], text: ["Ikki yil orasidagi bo‘shliq to‘g‘ri chiziq bo‘yicha, chetdagisi eng yaqin yil bilan to‘ldiriladi. To‘ldirilgan qiymat belgilab qo‘yiladi.", "Пропуск между годами заполняется по прямой, крайний — ближайшим годом. Такие значения помечаются.", "Gaps between years are filled along a straight line, gaps at the ends with the nearest year. Filled values are marked."] },
  { title: ["Chegaralar", "Границы", "Goalposts"], text: ["Har bir indikator uchun barcha hudud va yillar bo‘yicha 5- va 95-persentil olinadi.", "Для каждого индикатора берутся 5-й и 95-й перцентили по всем регионам и годам.", "For each indicator, the 5th and 95th percentiles are taken over all regions and years."], formula: "P5, P95" },
  { title: ["Ballga o‘tkazish", "Перевод в баллы", "Scoring"], text: ["Qiymat 0–100 ballga o‘tadi. Kam bo‘lgani yaxshi indikatorlarda shkala teskari.", "Значение переводится в 0–100 баллов. Если лучше меньшее значение, шкала обратная.", "The value becomes a 0–100 score. Where less is better, the scale is reversed."], formula: "(X − P5) / (P95 − P5) × 100" },
  { title: ["Yo‘nalish bali", "Балл направления", "Direction score"], text: ["Yo‘nalishdagi indikatorlar ballarining oddiy o‘rtachasi.", "Простое среднее баллов индикаторов направления.", "The simple mean of the indicator scores in the direction."] },
  { title: ["Hudud indeksi", "Индекс региона", "Regional index"], text: ["12 yo‘nalish balining geometrik o‘rtachasi: bitta yo‘nalishdagi kuchli orqada qolishni boshqasi to‘liq yopa olmaydi. Ma’lumoti yo‘q yo‘nalish hisobga kirmaydi.", "Среднее геометрическое 12 направлений: сильное отставание в одном не покрывается полностью другими. Направление без данных не учитывается.", "The geometric mean of the 12 directions: a serious lag in one cannot be fully offset by another. A direction without data is left out."], formula: "HITHI = (D₁ × D₂ × … × Dₙ)^(1/n)" },
  { title: ["O‘rin, toifa, tendensiya", "Место, группа, тенденция", "Rank, tier, trend"], text: ["O‘rin har yil alohida qo‘yiladi. Toifa HITHI chegaralari bo‘yicha, tendensiya o‘rtacha yillik o‘sish bo‘yicha aniqlanadi.", "Место определяется за каждый год. Группа — по порогам HITHI, тенденция — по среднегодовому росту.", "Ranks are set for each year. The tier follows HITHI thresholds; the trend follows average annual growth."] },
  { title: ["Tengsizlik indeksi", "Индекс неравенства", "Inequality index"], text: ["14 hudud indeksidan to‘rt o‘lchov olinadi, har biri 0–100 ballga keltiriladi va o‘rtachasi chiqariladi.", "По индексам 14 регионов считаются четыре меры, каждая приводится к 0–100 и усредняется.", "Four measures are computed from the 14 regional indices, each rescaled to 0–100, then averaged."], formula: "ITI = mean((1 − C / Cmax) × 100)" },
  { title: ["Yaqinlashuv", "Сближение", "Convergence"], text: ["Hududlar yillar davomida bir-biriga yaqinlashyaptimi yoki uzoqlashyaptimi, shu tekshiriladi.", "Проверяется, сближаются регионы с годами или расходятся.", "Checks whether regions are drawing closer or moving apart over the years."] },
  { title: ["Strategik tavsiya", "Стратегические рекомендации", "Strategic guidance"], text: ["Toifa va tendensiyaga qarab qaysi chora muhimroq ekani hisoblanadi. Bu qism davlat organlari uchun yopiq bo‘limda.", "По группе и тенденции определяется приоритет мер. Этот раздел закрыт и доступен госорганам.", "The tier and trend determine which measures matter most. This part is closed and serves public bodies."] },
];

export const GLOSSARY: { term: Text; text: Text }[] = [
  { term: ["HITHI", "HITHI", "HITHI"], text: ["Hududdagi ijtimoiy sharoitni 0–100 ballda ko‘rsatuvchi indeks.", "Индекс социальных условий региона от 0 до 100.", "An index of social conditions in a region, from 0 to 100."] },
  { term: ["ITI", "ITI", "ITI"], text: ["Hududlar orasidagi tenglikni 0–100 ballda ko‘rsatadi. Yuqori ball — farq kam.", "Показывает равенство между регионами от 0 до 100. Выше балл — меньше разрыв.", "Shows equality between regions from 0 to 100. A higher score means a smaller gap."] },
  { term: ["Persentil (P5, P95)", "Перцентиль (P5, P95)", "Percentile (P5, P95)"], text: ["P5 — qiymatlarning 5 foizi undan past bo‘lgan chegara, P95 — 95 foizi past bo‘lgan chegara.", "P5 — порог, ниже которого 5% значений; P95 — ниже которого 95%.", "P5 is the level below which 5% of values fall; P95 the level below which 95% fall."] },
  { term: ["Jini", "Джини", "Gini"], text: ["Tengsizlik o‘lchovi: 0 — hamma teng, 1 — hammasi bittada.", "Мера неравенства: 0 — все равны, 1 — всё у одного.", "A measure of inequality: 0 means all equal, 1 means one holds everything."] },
  { term: ["Teyl L", "Тейл L", "Theil L"], text: ["Past qiymatli hududlarga sezgirroq tengsizlik o‘lchovi.", "Мера неравенства, более чувствительная к отстающим регионам.", "A measure of inequality that is more sensitive to lagging regions."] },
  { term: ["Variatsiya (CV)", "Вариация (CV)", "Variation (CV)"], text: ["Hududlar o‘rtachadan o‘rtacha necha foizga farq qilishi.", "На сколько процентов регионы в среднем отклоняются от среднего.", "How far regions typically deviate from the mean, in per cent."] },
  { term: ["Uilyamson", "Уильямсон", "Williamson"], text: ["CV ga o‘xshaydi, lekin aholisi ko‘p hududning ta’siri kattaroq.", "Похож на CV, но больший вес имеют регионы с большим населением.", "Similar to CV, but regions with more people weigh more."] },
];

export const LEVELS = [["very_low", "≥ 75"], ["low", "60–75"], ["medium", "45–60"], ["high", "30–45"], ["critical", "< 30"]] as const;

/** Hisobotda bolalar o'limi "ko'p bo'lsa yaxshi" deb belgilangan; rasmiy 1.0 buni aynan takrorlaydi. */
export const DISPUTED = new Set(["AS-012", "AS-013", "AS-014"]);

const UNITS: Record<string, readonly [string, string]> = {
  "kishi": ["чел.", "people"], "ming kishi": ["тыс. чел.", "thousand people"], "birlik": ["ед.", "units"], "ming birlik": ["тыс. ед.", "thousand units"],
  "Promille": ["промилле", "per mille"], "yillik": ["за год", "per year"], "yil": ["лет", "years"], "foiz": ["%", "%"],
  "o'tgan yilga nisbatan, %": ["% к прошлому году", "% of previous year"], "ming so'm": ["тыс. сумов", "thousand soums"], "so'm": ["сумов", "soums"],
  "joriy narxlarda, ming so'm": ["тыс. сумов в текущих ценах", "thousand soums, current prices"], "ommaviy mulk": ["публичная собственность", "public property"],
  "xususiy mulk": ["частная собственность", "private property"], "tug'ruqlarga": ["на роды", "per deliveries"],
  "10K aholiga": ["на 10 000 населения", "per 10,000 people"], "10000 aholiga": ["на 10 000 населения", "per 10,000 people"], "10 000 aholiga": ["на 10 000 населения", "per 10,000 people"],
  "100 000 aholiga": ["на 100 000 населения", "per 100,000 people"], "1 000 aholiga": ["на 1 000 населения", "per 1,000 people"],
  "100K tirik tug'ilganga": ["на 100 000 живорождённых", "per 100,000 live births"], "1 000 tug'ilganga": ["на 1 000 рождённых", "per 1,000 births"],
  "foizda": ["%", "%"], "100 ta aholiga nisbatan": ["на 100 человек", "per 100 people"],
  "1 000 aholiga kv. m": ["кв. м на 1 000 населения", "sq. m per 1,000 people"],
};

/** Birlik tanlangan tilda; manbadagi "NUQTALI" belgisi birlik emas. */
export function unit(u: string | null, lang: Lang): string | null {
  if (!u || /NUQTALI/.test(u)) return null;
  const plain = u.replace(/[‘’ʻ`]/g, "'");
  if (lang !== "uz" && UNITS[plain]) return UNITS[plain][lang === "ru" ? 0 : 1];
  return plain.replace(/([oOgG])'/g, "$1‘").replace(/'/g, "’").replace(/^10K/, "10 000").replace(/^100K/, "100 000").replace(/^10000/, "10 000");
}

const REASONS: Record<string, readonly [string, string]> = {
  "To'liqlik mezoni bajarilmagan": ["Не выполнен критерий полноты", "Completeness criterion not met"],
  "Indikator nomi va qiymatlari manbada aniqlanmagan": ["Название и значения не найдены в источнике", "Name and values not identified in the source"],
  "Faqat respublika darajasidagi qiymat — hududlar kesimi yo'q": ["Есть только значение по республике, без разбивки по регионам", "National value only, no regional breakdown"],
  "Kontekst uchun: talaba o'qish joyi bo'yicha hisoblanadi, yashash joyi bo'yicha emas": ["Для контекста: студент учитывается по месту учёбы, а не жительства", "For context: students are counted where they study, not where they live"],
  "Kontekst uchun: hududlar orasida narx o'sishi deyarli farq qilmaydi": ["Для контекста: рост цен по регионам почти не различается", "For context: price growth barely differs between regions"],
  "Hududlar bo'yicha qiymatlar mavjud emas": ["Нет значений по регионам", "No values by region"],
};
const CONTEXT = /^Kontekst uchun/;
/** Hisobga kiritilmay, faqat kontekst sifatida ko'rsatiladigan indikator. */
export const isContext = (r: string | null) => CONTEXT.test(r ?? "");
export const exclusion = (r: string | null, lang: Lang) =>
  r && lang !== "uz" && REASONS[r] ? REASONS[r][lang === "ru" ? 0 : 1] : (r ?? "").replace(/([oOgG])'/g, "$1‘").replace(/'/g, "’");

/** Qidiruv uchun: katta-kichik harf va tutuq belgisi farq qilmaydi. */
export const fold = (s: string | null | undefined) => (s ?? "").toLowerCase().replace(/['‘’ʻʼ`]/g, "").replace(/ё/g, "е");
export const matches = (q: string, ...fields: (string | null | undefined)[]) => {
  const hay = fold(fields.join(" "));
  return fold(q).split(/\s+/).every((w) => hay.includes(w));
};
