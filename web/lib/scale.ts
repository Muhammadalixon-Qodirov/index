/** Ball uchun yagona rang shkalasi: xarita, matritsa va jadvallarda barcha yillar uchun bir xil. */
export const BINS = [20, 30, 40, 50, 60, 70] as const;

/** 1 (eng past) … 7 (eng yuqori); qiymat yo'q — 0. */
export function step(v: number | null | undefined): number {
  if (v == null || !Number.isFinite(v)) return 0;
  return 1 + BINS.filter((b) => v >= b).length;
}

/** Qiymatlarni yomondan yaxshiga qarab yettita teng guruhga bo'ladi: 1 (eng past) … 7; teng qiymatlar bitta guruhda. */
export function sevenths(values: (number | null | undefined)[], lessIsBetter = false): number[] {
  const merit = values.map((v) => (v == null ? null : lessIsBetter ? -v : v));
  const known = merit.filter((v): v is number => v != null).sort((a, b) => a - b);
  return merit.map((v) => {
    if (v == null) return 0;
    const below = known.filter((x) => x < v).length, same = known.filter((x) => x === v).length;
    return 1 + Math.min(6, Math.floor(((below + (same - 1) / 2) / known.length) * 7));
  });
}

/** O'q uchun yaxlit belgilar: [quyi, …, yuqori], 4–7 ta. */
export function ticks(min: number, max: number): number[] {
  if (!(max > min)) {
    const pad = Math.abs(min) * 0.1 || 1;
    return ticks(min - pad, min + pad);
  }
  const rough = (max - min) / 4;
  const power = 10 ** Math.floor(Math.log10(rough));
  const size = [1, 2, 2.5, 5, 10].map((m) => m * power).find((s) => s >= rough) ?? 10 * power;
  const out: number[] = [];
  for (let i = Math.floor(min / size + 1e-9); ; i++) {
    const v = Number((i * size).toPrecision(12));
    out.push(v);
    if (v >= max - size * 1e-9) return out;
  }
}

/** Belgilar ustma-ust tushmasligi uchun ularni kamida gap masofaga suradi (tartib saqlanadi). */
export function spread(xs: number[], gap: number, lo: number, hi: number): number[] {
  const order = xs.map((x, i) => [x, i] as const).sort((a, b) => a[0] - b[0]);
  const pos = order.map(([x]) => x);
  for (let i = 1; i < pos.length; i++) pos[i] = Math.max(pos[i]!, pos[i - 1]! + gap);
  const over = (pos.at(-1) ?? lo) - hi;
  if (over > 0) {
    pos[pos.length - 1] = hi;
    for (let i = pos.length - 2; i >= 0; i--) pos[i] = Math.min(pos[i]!, pos[i + 1]! - gap);
  }
  const out = new Array<number>(xs.length);
  order.forEach(([, i], k) => { out[i] = Math.max(lo, pos[k]!); });
  return out;
}

export const mean = (v: number[]) => v.reduce((a, b) => a + b, 0) / v.length;

export function median(v: number[]): number {
  const s = [...v].sort((a, b) => a - b);
  const m = s.length >> 1;
  return s.length % 2 ? s[m]! : (s[m - 1]! + s[m]!) / 2;
}

/** O'q belgilarini yaxlitlashda yo'qotmaslik uchun kerakli kasr xonalari soni. */
export const decimals = (v: number[]) =>
  Math.max(0, ...v.map((x) => (String(Number(x.toPrecision(10))).split(".")[1] ?? "").length));
