import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { LineChart } from "@/components/line-chart";
import { RegionDocs } from "@/components/legal";
import { L, PrintButton } from "@/components/nav";
import { Chip, GapBar, Head, Section, Tier } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { cabinetText } from "@/lib/cabinet-text";
import { num, raw, signed } from "@/lib/format";
import { apostrophes, isLang, nm } from "@/lib/i18n";
import { headlineText, lead, people, rankOf, sigma, tone } from "@/lib/headline";
import { today } from "@/lib/legal";
import { context, type Props } from "@/lib/page";
import { mean } from "@/lib/scale";

type P = Props<{ slug: string }>;

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, slug } = await params;
  const r = (await api.regions()).find((x) => x.slug === slug);
  return r && isLang(lang) ? { title: nm(r.name, lang) } : {};
}

export default async function Page(props: P) {
  const { lang, t, year, run, params } = await context(props);
  const regions = await api.regions();
  const region = regions.find((r) => r.slug === params.slug);
  if (!region) notFound();
  const [{ data }, hithi, directions, clusters, docs, head] = await Promise.all([
    api.region(region.soato), api.hithi(), api.directions(), optional(api.clusters()), api.regionDocs(region.soato), api.headline(),
  ]);
  const now = data.hithi.find((p) => p.year === year)!;
  const profile = directions.flatMap((d) => {
    const p = data.directions[d.code]?.find((x) => x.year === year);
    return p ? [{ code: d.code, name: nm(d.name, lang), score: p.score, gap: p.score - p.national_mean }] : [];
  }).sort((a, b) => b.gap - a.gap);
  const max = Math.max(...profile.map((p) => Math.abs(p.gap)));
  const strong = profile.filter((p) => p.gap > 0).slice(0, 3);
  const weak = profile.filter((p) => p.gap < 0).slice(-3).reverse();
  const near = clusters?.data.find((c) => c.soato === region.soato)?.profile;
  const avg = data.hithi.map((p) => mean(hithi.data.map((r) => r.series.find((s) => s.year === p.year)!.value)));
  const years = data.hithi.map((p) => p.year);
  const h = headlineText(lang), [row, at] = [head.regions.indexOf(region.soato), head.years.indexOf(year)];
  const key = head.items.map((x) => {
    const all = x.values.map((v) => v[at] ?? null), less = x.orientation === "N";
    const [v, national] = [all[row], x.national[at]];
    return { x, v, national, rank: rankOf(row, all, less), of: all.filter((p) => p != null).length, people: x.people[row]![at], tone: tone(lead(v, national, sigma(all), less)) };
  });
  const name = nm(region.name, lang);
  const list = (items: typeof profile, empty: string) => items.length
    ? <ul className="list">{items.map((p) => <li key={p.code}><L href={`/${lang}/directions/${p.code}`}>{p.name}</L><span className="n">{signed(p.gap, lang)}</span></li>)}</ul>
    : <p className="empty">{empty}</p>;
  return (
    <>
      <Head title={name} action={<PrintButton label={t("pdf")} />}>{t("population")}: {raw(region.population_thousand, lang)}</Head>
      <section className="section">
        <div className="hero">
          <div><h2>{t("hithi")}, {year}</h2><div className="figure">{num(now.value, lang)}</div></div>
          <div className="meaning"><strong><Tier c={now.cluster} t={t} /> {t(now.cluster)}</strong><p>{t("hithiHelp")}</p></div>
        </div>
        <dl className="stats">
          <div><dt>{t("rank")}</dt><dd>{now.rank}<small>/ {regions.length}</small></dd></div>
          <div><dt>{t("vsMean")}</dt><dd>{signed(now.value - avg[years.indexOf(year)]!, lang)}<small>{t("points")}</small></dd></div>
          <div><dt>{t("trend")}, {run.first_year}–{run.last_year}</dt><dd>{t(data.state.trend === "T+" ? "up" : "down")}</dd></div>
        </dl>
        {data.state.override_reason && <p className="warn">{t("override")} {apostrophes(data.state.override_reason)}.</p>}
        {near?.borderline && year === run.last_year && <p className="warn">{t("borderline")}</p>}
      </section>
      <Section title={t("dynamics")}>
        <LineChart lang={lang} title={`${name}: ${t("dynamics")}`} years={years} mark={year}
          series={[{ name, slot: 1, values: data.hithi.map((p) => p.value) }, { name: t("nationalMean"), slot: "mute", values: avg }]} />
      </Section>
      <div className="cols">
        <Section title={`${t("profile")}, ${year}`} note={t("profileText")}>
          <div className="scroll"><table>
            <thead><tr><th>{t("directions")}</th><th className="n">{t("score")}</th><th>{t("vsMean")}</th><th /></tr></thead>
            <tbody>{profile.map((p) => (
              <tr key={p.code}><th scope="row"><L href={`/${lang}/directions/${p.code}`}>{p.name}</L></th><td className="n"><Chip v={p.score} lang={lang} /></td>
                <td><GapBar v={p.gap} max={max} /></td><td className="n">{signed(p.gap, lang)}</td></tr>
            ))}</tbody></table></div>
        </Section>
        <div className="stack">
          <Section title={t("strengths")}>{list(strong, t("noStrength"))}</Section>
          <Section title={t("weaknesses")}>{list(weak, t("noWeakness"))}</Section>
          {near && near.similar.length > 0 && (
            <Section title={`${t("similar")}, ${run.last_year}`}>
              <ul className="list">{near.similar.map((s) => { const r = regions.find((x) => x.soato === s)!; return <li key={s}><L href={`/${lang}/regions/${r.slug}`}>{nm(r.name, lang)}</L></li>; })}</ul>
              <p className="no-print"><L href={`/${lang}/compare?${[region, ...near.similar.map((s) => regions.find((x) => x.soato === s)!)].slice(0, 4).map((r) => `r=${r.slug}`).join("&")}`}>{t("compareTitle")}</L></p>
            </Section>
          )}
          <p className="no-print"><L href={`/${lang}/districts?region=${region.slug}`}>{t("regionDistricts")}</L></p>
        </div>
      </div>
      <Section title={`${h("title")}, ${year}`} note={h("raw")}>
        <div className="scroll"><table>
          <thead><tr><th>{h("indicator")}</th><th className="n">{t("value")}</th><th className="n">{h("national")}</th><th className="n">{t("rank")}</th><th className="n">{h("affected")}</th></tr></thead>
          <tbody>{key.map((k) => (
            <tr key={k.x.code}><th scope="row"><L href={`/${lang}?k=${k.x.code}&region=${region.slug}&year=${year}`}>{nm(k.x.name, lang)}</L> <span className="quiet">{nm(k.x.unit, lang)}</span></th>
              <td className="n"><span className="chip" data-tone={k.tone}>{num(k.v, lang, k.x.digits)}</span></td><td className="n">{num(k.national, lang, k.x.digits)}</td>
              <td className="n">{k.rank == null ? "—" : `${k.rank} / ${k.of}`}</td><td className="n">{people(k.people, lang)}</td></tr>
          ))}</tbody></table></div>
        <p className="quiet">{h("colourKey")}. {h("gini")} ({h("national").toLowerCase()}): {num(head.gini[at], lang, 3)}. {h("giniNote")}</p>
      </Section>
      <RegionDocs docs={docs} ctx={{ lang, t, c: cabinetText(lang), now: today(), directions, regions }} />
    </>
  );
}
