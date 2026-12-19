import { api, type Cluster } from "@/lib/api";
import { shapes } from "@/lib/geo";
import { nm, type Lang } from "@/lib/i18n";
import { Explorer } from "./explorer";
import { short } from "./ui";

const round = (v: number | null | undefined) => (v == null ? null : Math.round(v * 1e4) / 1e4);

/** Xarita uchun barcha yillar bitta yuklanadi: ko'rsatkich va yil almashganda kutish bo'lmaydi. */
export async function Atlas({ lang, first, last, full = false }: { lang: Lang; first: number; last: number; full?: boolean }) {
  const years = Array.from({ length: last - first + 1 }, (_, i) => first + i);
  const [geo, regions, directions, indicators, scores] = await Promise.all([
    api.geo(), api.regions(), api.directions(), full ? api.indicators() : [], Promise.all(years.map((y) => api.scores(y))),
  ]);
  const at = (soato: number, i: number) => scores[i]!.data.regions.find((r) => r.soato === soato);
  const grid = (pick: (r: NonNullable<ReturnType<typeof at>>) => number | undefined) =>
    regions.map((r) => years.map((_, i) => { const row = at(r.soato, i); return round(row && pick(row)); }));
  return (
    <Explorer lang={lang} full={full} years={years} map={shapes(geo.features, 800, 0.6)}
      regions={regions.map((r) => ({ id: r.soato, name: nm(r.name, lang), label: short(nm(r.name, lang)), slug: r.slug }))}
      clusters={regions.map((r) => years.map((_, i): Cluster | null => at(r.soato, i)?.cluster ?? null))}
      directions={directions.map((d) => ({ code: d.code, name: nm(d.name, lang) }))}
      scores={{ HITHI: grid((r) => r.hithi), ...Object.fromEntries(directions.map((d) => [d.code, grid((r) => r.scores[d.code])])) }}
      indicators={indicators.filter((i) => i.status === "active").map((i) => ({ code: i.code, direction: i.direction, name: nm(i.name, lang), unit: i.unit, orientation: i.orientation }))} />
  );
}
