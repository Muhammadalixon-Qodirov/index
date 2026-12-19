import { LineChart } from "@/components/line-chart";
import { Delta, Head, Section } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { closed, member, titledC, type Forecast } from "@/lib/closed";
import { num, percent } from "@/lib/format";
import { nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("forecast");

export default async function Page(props: Props) {
  const { lang, t, c, user, q } = await member(props, "/forecast", "analytics.read");
  const [regions, directions] = await Promise.all([api.regions(), api.directions()]);
  const region = regions.find((r) => r.slug === q("region")) ?? regions.find((r) => r.soato === user.region) ?? regions[0]!;
  const dir = directions.find((d) => d.code === q("target"));
  const target = dir?.code ?? (q("target") === "ITI" ? "ITI" : "HITHI");
  const [found, history, all] = await Promise.all([
    optional(closed<{ data: Forecast }>(`/analytics/forecast?target=${target}${target === "ITI" ? "" : `&region=${region.soato}`}`)),
    target === "ITI" ? api.iti().then((r) => r.data.map((p) => ({ year: p.year, value: p.value })))
      : api.region(region.soato).then((r) => (dir ? (r.data.directions[dir.code] ?? []).map((p) => ({ year: p.year, value: p.score })) : r.data.hithi)),
    target === "ITI" ? null : optional(closed<{ data: Forecast }>(`/analytics/forecast?target=${target}`)),
  ]);
  if (!found) return <><Head title={c("forecast")}>{c("forecastLead")}</Head><p className="warn" role="status">{c("analysisPending")}</p></>;
  const { data } = found;
  const s = data.series[0];
  const last = history.at(-1);
  const years = [...history.map((p) => p.year), ...(s?.points ?? []).map((p) => p.year)];
  // Prognoz chizig'i oxirgi haqiqiy nuqtadan boshlanadi.
  const ahead = (key: "value" | "lo80" | "hi80" | "lo95" | "hi95") =>
    [...history.map((p) => (p === last ? p.value : null)), ...(s?.points ?? []).map((p) => p[key])];
  const tests = data.quality.filter((x) => x.period === "test" && x.selected);
  const title = target === "ITI" ? t("iti") : `${nm(region.name, lang)}: ${dir ? nm(dir.name, lang) : t("hithi")}`;
  const rows = (all?.data.series ?? []).map((x) => {
    const r = regions.find((g) => g.soato === x.soato)!;
    return { slug: r.slug, name: nm(r.name, lang), end: x.points.at(-1)!, first: x.points[0]! };
  }).sort((a, b) => b.end.value - a.end.value);
  return (
    <>
      <Head title={c("forecast")}>{c("forecastLead")}</Head>
      <form className="filters">
        <label className="field">{t("what")}<select name="target" defaultValue={target}>
          <option value="HITHI">{t("hithi")}</option><option value="ITI">{t("iti")}</option>
          {directions.map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</select></label>
        <label className="field">{t("region")}<select name="region" defaultValue={region.slug}>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      {s ? (
        <Section title={title} note={c(s.model as "naive")}>
          <LineChart lang={lang} title={title} years={years} height={340}
            series={[{ name: c("actual"), slot: 1, values: years.map((_, i) => history[i]?.value ?? null) }, { name: c("predicted"), slot: 2, values: ahead("value") }]}
            intervals={[{ name: c("interval80"), lo: ahead("lo80"), hi: ahead("hi80") }, { name: c("interval95"), lo: ahead("lo95"), hi: ahead("hi95") }]} />
        </Section>
      ) : <p className="empty">{t("noData")}</p>}
      {tests.length > 0 && (
        <Section title={c("accuracy")} note={c("accuracyText")}>
          <div className="scroll"><table>
            <thead><tr><th>{c("horizon")}</th><th className="n">{c("mae")}</th><th className="n">{c("cover")}</th><th className="n">{c("tests")}</th></tr></thead>
            <tbody>{tests.map((x) => <tr key={x.horizon}><th scope="row">{x.horizon}</th><td className="n">{num(x.mae, lang, 2)}</td><td className="n">{percent(x.cover80, lang)}</td><td className="n">{x.n}</td></tr>)}</tbody>
          </table></div>
          {tests.some((x) => x.n < 20) && <p className="warn">{c("fewTests")}</p>}
        </Section>
      )}
      {rows.length > 0 && (
        <Section title={`${c("allForecast")}: ${dir ? nm(dir.name, lang) : t("hithi")}`}>
          <div className="scroll"><table>
            <thead><tr><th>{t("region")}</th><th className="n">{rows[0]!.first.year}</th><th className="n">{rows[0]!.end.year}</th><th className="n">{c("interval80")}, {rows[0]!.end.year}</th><th className="n">{t("change")}</th></tr></thead>
            <tbody>{rows.map((r) => <tr key={r.slug}><th scope="row"><a href={`?target=${target}&region=${r.slug}`}>{r.name}</a></th><td className="n">{num(r.first.value, lang)}</td><td className="n">{num(r.end.value, lang)}</td>
              <td className="n">{num(r.end.lo80, lang)}–{num(r.end.hi80, lang)}</td><td className="n"><Delta v={r.end.value - r.first.value} lang={lang} /></td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
    </>
  );
}
