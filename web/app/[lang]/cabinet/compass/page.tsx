import { INSTRUMENTS, MixBar, MixCells, MixHead, MixLegend } from "@/components/cabinet";
import { RegionDocs } from "@/components/legal";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC, type Compass, type Mix, type Strategy } from "@/lib/closed";
import { num } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { today } from "@/lib/legal";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("compass");
const of = (f: (k: keyof Mix) => number) => Object.fromEntries(INSTRUMENTS.map((k) => [k, f(k)])) as unknown as Mix;

export default async function Page(props: Props) {
  const { lang, t, c, user, q } = await member(props, "/compass", "analytics.read");
  const [regions, directions, strategy, compass] = await Promise.all([
    api.regions(), api.directions(), closed<{ data: Strategy[] }>("/results/strategy"), closed<Compass>("/analytics/compass"),
  ]);
  const region = regions.find((r) => r.slug === q("region")) ?? regions.find((r) => r.soato === user.region) ?? regions[0]!;
  const docs = await api.regionDocs(region.soato);
  const dir = directions.find((d) => d.code === q("d")) ?? directions[0]!;
  const own = strategy.data.find((s) => s.soato === region.soato)!;
  const average = (s: Strategy) => of((k) => Object.values(s.mix).reduce((a, m) => a + m[k], 0) / Object.keys(s.mix).length);
  const [base, kappa, tau] = [compass.base[dir.code]!, compass.kappa[own.cluster]!, compass.tau[own.trend]!];
  const product = of((k) => base[k] * kappa[k] * tau[k]);
  const z = INSTRUMENTS.reduce((a, k) => a + product[k], 0);
  const cells = (m: Mix, digits = 2) => INSTRUMENTS.map((k) => <td key={k} className="n">{num(m[k], lang, digits)}</td>);
  const state = (s: Strategy) => `${s.cluster}, ${t(s.trend === "T+" ? "up" : "down")}`;
  return (
    <>
      <Head title={c("compass")}>{c("compassLead")}</Head>
      <Section title={t("regions")} note={c("diagnostic")}>
        <MixLegend c={c} />
        <div className="scroll"><table>
          <thead><tr><th>{t("region")}</th><th>{t("cluster")}</th><th>{c("computed")}</th><MixHead c={c} /></tr></thead>
          <tbody>{strategy.data.map((s) => { const r = regions.find((x) => x.soato === s.soato)!; const m = average(s); return (
            <tr key={s.soato} data-fresh={s === own}><th scope="row"><a href={`?region=${r.slug}#region`}>{nm(r.name, lang)}</a></th><td>{state(s)}</td><td><MixBar mix={m} c={c} lang={lang} /></td><MixCells mix={m} lang={lang} /></tr>
          ); })}</tbody></table></div>
      </Section>
      <form className="filters" id="region">
        <label className="field">{t("region")}<select name="region" key={region.slug} defaultValue={region.slug}>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
        <label className="field">{t("directions")}<select name="d" key={dir.code} defaultValue={dir.code}>{directions.map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      <Section title={`${c("howCompass")}: ${nm(dir.name, lang)}`} note={c("howCompassText")}>
        <div className="scroll"><table>
          <thead><tr><th>{c("step")}</th>{INSTRUMENTS.map((k) => <th key={k} className="n">{c(k)}</th>)}<th className="n">{c("sum")}</th></tr></thead>
          <tbody>
            <tr><th scope="row">{c("base")}</th>{cells(base)}<td className="n">{num(1, lang, 2)}</td></tr>
            <tr><th scope="row">× {c("kappa")}, {own.cluster}</th>{cells(kappa)}<td /></tr>
            <tr><th scope="row">× {c("tau")}, {t(own.trend === "T+" ? "up" : "down")}</th>{cells(tau)}<td /></tr>
            <tr><th scope="row">= {c("product")}</th>{cells(product, 3)}<td className="n">{num(z, lang, 3)}</td></tr>
            <tr><th scope="row"><b>{c("share")}, %</b></th>{INSTRUMENTS.map((k) => <td key={k} className="n"><b>{num((product[k] / z) * 100, lang)}</b></td>)}<td className="n">100</td></tr>
          </tbody></table></div>
      </Section>
      <Section title={`${nm(region.name, lang)}: ${t("directions")}`}>
        <div className="scroll"><table>
          <thead><tr><th>{t("directions")}</th><th>{c("computed")}</th><MixHead c={c} /></tr></thead>
          <tbody>{directions.map((d) => own.mix[d.code] && <tr key={d.code}><th scope="row"><a href={`?region=${region.slug}&d=${d.code}#region`}>{nm(d.name, lang)}</a></th><td><MixBar mix={own.mix[d.code]!} c={c} lang={lang} /></td><MixCells mix={own.mix[d.code]!} lang={lang} /></tr>)}</tbody>
        </table></div>
      </Section>
      <RegionDocs docs={docs} ctx={{ lang, t, c, now: today(), directions, regions }} />
      {own.expert_mix && (
        <Section title={`${c("expert")}: ${nm(region.name, lang)}`} note={c("expertNote")}>
          <div className="scroll"><table>
            <thead><tr><th /><th /><MixHead c={c} /></tr></thead>
            <tbody>{([["computed", average(own)], ["expert", own.expert_mix]] as const).map(([k, m]) => <tr key={k}><th scope="row">{c(k)}</th><td><MixBar mix={m} c={c} lang={lang} /></td><MixCells mix={m} lang={lang} /></tr>)}</tbody>
          </table></div>
        </Section>
      )}
    </>
  );
}
