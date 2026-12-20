import { api } from "@/lib/api";
import { shapes } from "@/lib/geo";
import { nm, type Lang } from "@/lib/i18n";
import { HeadlineMap } from "./headline-map";
import { short } from "./ui";

/** Bosh sahifadagi 10 ko'rsatkich: barcha yillar bitta yuklanadi, almashtirishda kutish bo'lmaydi. */
export async function HeadlineAtlas({ lang }: { lang: Lang }) {
  const [set, geo, regions] = await Promise.all([api.headline(), api.geo(), api.regions()]);
  return (
    <HeadlineMap lang={lang} map={shapes(geo.features, 800, 0.6)} years={set.years} gini={set.gini} decile={set.decile} sources={set.sources}
      regions={set.regions.map((id) => { const r = regions.find((x) => x.soato === id)!; return { id, name: nm(r.name, lang), label: short(nm(r.name, lang)), slug: r.slug }; })}
      items={set.items.map((x) => ({ ...x, people: x.people.map((row) => row.map((v) => (v == null ? null : Math.round(v)))) }))} />
  );
}
