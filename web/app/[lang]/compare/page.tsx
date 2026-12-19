import { LineChart } from "@/components/line-chart";
import { L } from "@/components/nav";
import { Chip, Head, Radar, Section, short } from "@/components/ui";
import { api } from "@/lib/api";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("compare");
const slot = (i: number) => (i + 1) as 1 | 2 | 3 | 4;

export default async function Page(props: Props) {
  const { lang, t, year, run, q, many } = await context(props);
  const byYear = q("mode") === "years";
  const [regions, directions, hithi] = await Promise.all([api.regions(), api.directions(), api.hithi()]);
  const axes = directions.map((d) => ({ code: d.code, name: nm(d.name, lang) }));
  const allYears = Array.from({ length: run.last_year - run.first_year + 1 }, (_, i) => run.first_year + i);

  // Tanlov yetarli bo'lmasa, sahifa bo'sh qolmasin: chetdagi ikki hudud yoki birinchi va tanlangan yil.
  const ranked = [...hithi.data].sort((a, b) => a.series.find((p) => p.year === year)!.rank - b.series.find((p) => p.year === year)!.rank);
  const asked = regions.filter((r) => many("r").includes(r.slug)).slice(0, 4);
  const extremes = [ranked[0]!, ranked.at(-1)!].map((x) => regions.find((r) => r.soato === x.soato)!);
  const chosen = asked.length >= 2 ? asked : extremes;
  const region = regions.find((r) => r.slug === q("region")) ?? regions[0]!;
  const askedYears = allYears.filter((y) => many("y").includes(String(y))).slice(0, 4);
  const years = askedYears.length >= 2 ? askedYears : [run.first_year, year === run.first_year ? run.last_year : year];

  const columns = byYear
    ? await api.region(region.soato).then(({ data }) => years.map((y) => ({
        key: String(y), name: String(y), hithi: data.hithi.find((p) => p.year === y)!.value,
        values: axes.map((a) => data.directions[a.code]?.find((p) => p.year === y)?.score ?? null),
      })))
    : await api.scores(year).then(({ data }) => chosen.map((r) => {
        const s = data.regions.find((x) => x.soato === r.soato)!;
        return { key: r.slug, name: nm(r.name, lang), hithi: s.hithi, values: axes.map((a) => s.scores[a.code] ?? null) };
      }));
  // Hech birida ma'lumot yo'q yo'nalish shaklda 0 bo'lib ko'rinmasin.
  const shown = axes.map((_, i) => columns.some((c) => c.values[i] != null));
  const lines = byYear
    ? [{ name: nm(region.name, lang), slot: slot(0), values: hithi.data.find((x) => x.soato === region.soato)!.series.map((p) => p.value) }]
    : chosen.map((r, i) => ({ name: nm(r.name, lang), slot: slot(i), values: hithi.data.find((x) => x.soato === r.soato)!.series.map((p) => p.value) }));

  return (
    <>
      <Head title={t("compareTitle")} />
      <nav className="tabs" aria-label={t("compareTitle")}>
        <L href={`/${lang}/compare`} aria-current={byYear ? undefined : "true"}>{t("compareRegions")}</L>
        <L href={`/${lang}/compare?mode=years`} aria-current={byYear ? "true" : undefined}>{t("compareYears")}</L>
      </nav>
      <form className="filters" key={columns.map((c) => c.key).join()}>
        <input type="hidden" name="year" value={year} />
        {byYear && (
          <>
            <input type="hidden" name="mode" value="years" />
            <label className="field">{t("region")}<select name="region" defaultValue={region.slug}>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
          </>
        )}
        <fieldset><legend>{t("pick")}</legend>
          <div className="picks">{byYear
            ? allYears.map((y) => <label key={y}><input type="checkbox" name="y" value={y} defaultChecked={years.includes(y)} />{y}</label>)
            : regions.map((r) => <label key={r.slug}><input type="checkbox" name="r" value={r.slug} defaultChecked={chosen.includes(r)} />{short(nm(r.name, lang))}</label>)}</div>
        </fieldset>
        <button className="button">{t("show")}</button>
      </form>
      <div className="cols">
        <Section title={byYear ? nm(region.name, lang) : `${t("directions")}, ${year}`}>
          <div className="scroll"><table>
            <thead><tr><th>{t("directions")}</th>{columns.map((c) => <th key={c.key} className="n">{c.name}</th>)}</tr></thead>
            <tbody>
              <tr><th scope="row"><b>HITHI</b></th>{columns.map((c) => <td key={c.key} className="n"><Chip v={c.hithi} lang={lang} /></td>)}</tr>
              {axes.map((a, i) => <tr key={a.code}><th scope="row">{a.name} <span className="mono" style={{ color: "var(--ink-2)" }}>{a.code}</span></th>{columns.map((c) => <td key={c.key} className="n"><Chip v={c.values[i]} lang={lang} /></td>)}</tr>)}
            </tbody></table></div>
        </Section>
        <Section title={t("radar")}>
          <Radar lang={lang} axes={axes.filter((_, i) => shown[i])} label={t("radar")} shapes={columns.map((c, i) => ({ name: c.name, slot: slot(i), values: c.values.filter((_, k) => shown[k]) }))} />
        </Section>
      </div>
      <Section title={`${t("hithi")}: ${t("dynamics")}`}>
        <LineChart lang={lang} title={t("hithi")} years={allYears} series={lines} mark={byYear ? undefined : year} height={320} />
      </Section>
    </>
  );
}
