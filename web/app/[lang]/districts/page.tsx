import { LineChart } from "@/components/line-chart";
import { L } from "@/components/nav";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { unit } from "@/lib/content";
import { raw } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";
import { median } from "@/lib/scale";

export const generateMetadata = titled("districts");

export default async function Page(props: Props) {
  const { lang, t, year, q } = await context(props);
  const [metrics, regions, all] = await Promise.all([api.districtMetrics(), api.regions(), api.districts()]);
  const metric = metrics.find((m) => m.code === q("metric")) ?? metrics[0]!;
  const region = regions.find((r) => r.slug === q("region"));
  const at = Math.min(metric.last_year, Math.max(metric.first_year, year));
  const { values } = await api.districtValues(metric.code, at, region?.soato);
  const rows = [...values].sort((a, b) => (metric.orientation === "P" ? b.value - a.value : a.value - b.value));
  const top = Math.max(...rows.map((r) => r.value));
  const pool = region ? all.filter((d) => d.region === region.soato) : all;
  const asked = (key: string) => all.find((d) => d.code === Number(q(key)));
  const a = asked("a") ?? pool[0]!;
  const b = asked("b") ?? [...pool, ...all].find((d) => d.code !== a.code)!;
  const pair = a.code === b.code ? [] : await api.compareDistricts([a.code, b.code]);
  const [da, db] = [pair.find((d) => d.code === a.code), pair.find((d) => d.code === b.code)];
  const regionName = (soato: number) => nm(regions.find((r) => r.soato === soato)!.name, lang);
  const years = Array.from({ length: metric.last_year - metric.first_year + 1 }, (_, i) => metric.first_year + i);
  const u = unit(metric.unit, lang);
  const options = regions.map((r) => (
    <optgroup key={r.soato} label={nm(r.name, lang)}>{all.filter((d) => d.region === r.soato).map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</optgroup>
  ));
  return (
    <>
      <Head title={t("districtsTitle")} action={<L className="button" href={`/${lang}/map?level=districts&metric=${metric.code}${region ? `&region=${region.slug}` : ""}`}>{t("onMap")}</L>}>{t("districtsText")}</Head>
      <form className="filters" key={`${metric.code}${region?.slug}${a.code}${b.code}`}>
        <input type="hidden" name="year" value={year} />
        <label className="field">{t("what")}<select name="metric" defaultValue={metric.code}>{metrics.map((m) => <option key={m.code} value={m.code}>{nm(m.name, lang)}, {unit(m.unit, lang)}</option>)}</select></label>
        <label className="field">{t("region")}<select name="region" defaultValue={region?.slug ?? ""}><option value="">{t("allRegions")}</option>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
        <label className="field">{t("first")}<select name="a" defaultValue={a.code}>{options}</select></label>
        <label className="field">{t("second")}<select name="b" defaultValue={b.code}>{options}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      {da && db && (
        <Section title={t("compareTwo")}>
          <div className="scroll"><table>
            <thead><tr><th>{t("what")}</th><th className="n">{nm(a.name, lang)}</th><th className="n">{nm(b.name, lang)}</th><th>{t("better")}</th><th className="n">{t("year")}</th></tr></thead>
            <tbody>
              <tr><th scope="row">{t("population")}</th><td className="n">{raw(a.population_thousand, lang)}</td><td className="n">{raw(b.population_thousand, lang)}</td><td /><td /></tr>
              {metrics.map((m) => {
                const y = Math.min(m.last_year, Math.max(m.first_year, year));
                const [x, z] = [da, db].map((d) => d.metrics[m.code]?.find((p) => p.year === y)?.value ?? null) as [number | null, number | null];
                const win = x == null || z == null || x === z ? null : (x > z) === (m.orientation === "P") ? a : b;
                return <tr key={m.code}><th scope="row">{nm(m.name, lang)}, {unit(m.unit, lang)}</th><td className="n">{raw(x, lang)}</td><td className="n">{raw(z, lang)}</td><td>{win ? nm(win.name, lang) : "—"}</td><td className="n">{y}</td></tr>;
              })}
            </tbody></table></div>
          <h3>{nm(metric.name, lang)}, {u}</h3>
          <LineChart lang={lang} title={nm(metric.name, lang)} years={years} mark={at}
            series={[da, db].map((d, i) => ({ name: nm(d.name, lang), slot: (i + 1) as 1 | 2, values: years.map((y) => d.metrics[metric.code]?.find((p) => p.year === y)?.value ?? null) }))} />
        </Section>
      )}
      <Section title={`${nm(metric.name, lang)}, ${at}`} note={<>{u}. {t(metric.orientation === "P" ? "more" : "less")}. {rows.length > 0 && <>{t("median")}: {raw(median(rows.map((r) => r.value)), lang)}. </>}SIAT {metric.siat_datasets.join(", ")}.</>}>
        {rows.length ? (
          <div className="scroll"><table>
            <thead><tr><th className="n">№</th><th>{t("district")}</th>{!region && <th>{t("region")}</th>}<th className="n">{t("value")}</th><th><span className="sr">{t("scale")}</span></th></tr></thead>
            <tbody>{rows.map((r, i) => (
              <tr key={r.code}><td className="n">{i + 1}</td><th scope="row">{nm(r.name, lang)}</th>{!region && <td>{regionName(r.region)}</td>}
                <td className="n">{raw(r.value, lang)}</td><td className="bar-cell"><i style={{ width: `${Math.max(0, (r.value / top) * 100)}%` }} /></td></tr>
            ))}</tbody></table></div>
        ) : <p className="empty">{t("noData")}</p>}
      </Section>
    </>
  );
}
