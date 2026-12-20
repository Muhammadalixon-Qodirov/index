import { L } from "@/components/nav";
import { Head, Section, Tier } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { GLOSSARY, LEVELS, pickText, STEPS } from "@/lib/content";
import { num } from "@/lib/format";
import { apostrophes, nm, type Key } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("methodology");
const METHODS = ["arithmetic", "pca", "random_weights", "population", "per_capita", "poverty_rate", "deprivation_proxy"];

export default async function Page(props: Props) {
  const { lang, t, year } = await context(props);
  const [versions, { data }, sensitivity, directions] = await Promise.all([
    api.methodology(), api.overview(year), optional(api.sensitivity()), api.directions(),
  ]);
  const label = (m: string) => m.startsWith("without_")
    ? `${t("m_without")} ${nm(directions.find((d) => d.code === m.slice(8))!.name, lang)}` : t(`m_${m}` as Key);
  const tests = (sensitivity?.data ?? []).filter((s) => METHODS.includes(s.method) || s.method.startsWith("without_"));
  return (
    <>
      <Head title={t("methodTitle")}>{t("methodLead")}</Head>
      <Section title={t("steps")}>
        <ol className="steps">{STEPS.map((s) => <li key={s.title[0]}><b>{pickText(s.title, lang)}.</b> {pickText(s.text, lang)}{s.formula && <code>{s.formula}</code>}</li>)}</ol>
      </Section>
      <div className="halves">
        <Section title={t("tiers")} note={t("clusterNote")}>
          <table><thead><tr><th>{t("cluster")}</th><th>{t("name")}</th><th className="n">HITHI</th></tr></thead>
            <tbody>{data.clusters.map((c, i) => <tr key={c.code}><td><Tier c={c.code} t={t} /></td><td>{t(c.code)}</td><td className="n">{c.min_hithi == null ? `< ${num(data.clusters[i - 1]?.min_hithi, lang, 2)}` : `≥ ${num(c.min_hithi, lang, 2)}`}</td></tr>)}</tbody></table>
        </Section>
        <Section title={t("levels")} note={t("itiHelp")}>
          <table><thead><tr><th>{t("name")}</th><th className="n">ITI</th></tr></thead>
            <tbody>{LEVELS.map(([k, range]) => <tr key={k}><td>{t(k)}</td><td className="n">{range}</td></tr>)}</tbody></table>
        </Section>
      </div>
      {tests.length > 0 && (
        <Section title={t("robust")} note={t("robustText")}>
          <p className="warn">{t("robustWarn")}</p>
          <div className="scroll"><table>
            <thead><tr><th>{t("method")}</th><th className="n">{t("similarity")}</th><th className="n">{t("maxShift")}</th></tr></thead>
            <tbody>{tests.map((s) => <tr key={s.method}><th scope="row">{label(s.method)}</th><td className="n">{num(s.spearman, lang, 2)}</td><td className="n">{s.max_shift}</td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
      <Section title={t("versions")}>
        <dl className="facts">{versions.map((v) => (
          <div key={v.version} style={{ display: "contents" }}><dt>{v.version}, {t(v.is_current ? "current" : "draft")}</dt><dd lang="uz"><b>{apostrophes(v.title)}.</b> {apostrophes(v.description)}</dd></div>
        ))}</dl>
        {versions.filter((v) => v.changes.length > 0).map((v) => (
          <details key={v.version} className="more"><summary>{v.version}: {t("indicators").toLowerCase()} +{v.changes.filter((c) => c.change === "added").length}, −{v.changes.filter((c) => c.change === "removed").length}</summary>
            <p>{t("changesNote")}</p>{v.changes.some((c) => c.indicator === "RI-005") && <p style={{ marginTop: ".5rem" }}>{t("tashkentNote")}</p>}
            {(["added", "removed"] as const).map((k) => (
              <div key={k} style={{ marginTop: "1rem" }}><h3 style={{ marginBottom: ".5rem" }}>{t(k)}</h3><ul className="brief">{v.changes.filter((c) => c.change === k).map((c) => (
                <li key={c.indicator}><L href={`/${lang}/indicators/${c.indicator}`}>{c.indicator}</L> {nm(c.name, lang)}{c.other && <span className="quiet"> ({t(c.reason === "replaced" ? "replacedBy" : "sameAs")} {c.other})</span>}</li>
              ))}</ul></div>
            ))}
          </details>
        ))}
      </Section>
      <Section title={t("glossary")}>
        <dl className="facts">{GLOSSARY.map((g) => <div key={g.term[0]} style={{ display: "contents" }}><dt>{pickText(g.term, lang)}</dt><dd>{pickText(g.text, lang)}</dd></div>)}</dl>
      </Section>
    </>
  );
}
