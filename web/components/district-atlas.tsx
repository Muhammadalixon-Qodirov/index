import { api } from "@/lib/api";
import { unit } from "@/lib/content";
import { nm, type Lang } from "@/lib/i18n";
import { DistrictExplorer } from "./district-explorer";
import { short } from "./ui";

/** Tuman xaritasi: ro'yxatlar server tomonda tayyorlanadi, chegara va qiymatlarni brauzer o'zi yuklaydi. */
export async function DistrictAtlas({ lang }: { lang: Lang }) {
  const [metrics, regions, districts] = await Promise.all([api.districtMetrics(), api.regions(), api.districts()]);
  return (
    <DistrictExplorer lang={lang}
      metrics={metrics.map((m) => ({ code: m.code, name: nm(m.name, lang), unit: unit(m.unit, lang), less: m.orientation === "N", first: m.first_year, last: m.last_year }))}
      regions={regions.map((r) => ({ id: r.soato, name: nm(r.name, lang), label: short(nm(r.name, lang)), slug: r.slug }))}
      districts={districts.map((d) => ({ id: d.code, region: d.region, name: nm(d.name, lang) }))} />
  );
}
