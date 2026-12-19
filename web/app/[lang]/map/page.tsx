import { L } from "@/components/nav";
import { ScoreMap } from "@/components/score-map";
import { Chip, Head, ScoreLegend, Section, Tier } from "@/components/ui";
import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";
import { step } from "@/lib/scale";

export const generateMetadata = titled("map");

export default async function Page(props: Props) {
  const { lang, t, year, q } = await context(props);
  const [scores, regions, directions, { data }] = await Promise.all([api.scores(year), api.regions(), api.directions(), api.overview(year)]);
  const picked = directions.find((d) => d.code === q("m"));
  const tiers = !picked && q("layer") === "tier";
  const rows = scores.data.regions.map((r) => {
    const reg = regions.find((x) => x.soato === r.soato)!;
    return { id: r.soato, name: nm(reg.name, lang), href: `/${lang}/regions/${reg.slug}`, v: picked ? r.scores[picked.code] ?? null : r.hithi, cluster: r.cluster };
  }).sort((a, b) => (b.v ?? -1) - (a.v ?? -1));
  const name = picked ? nm(picked.name, lang) : t("hithi");

  return (
    <>
      <Head title={t("mapTitle")}>{t("hithiHelp")}</Head>
      <form className="filters">
        <input type="hidden" name="year" value={year} />
        <label className="field">{t("what")}
          <select name="m" defaultValue={picked?.code ?? ""}>
            <option value="">{t("hithi")}</option>
            {directions.map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}
          </select></label>
        <label className="field">{t("layer")}
          <select name="layer" defaultValue={tiers ? "tier" : "score"}>
            <option value="score">{t("layerScore")}</option><option value="tier">{t("layerCluster")} (HITHI)</option>
          </select></label>
        <button className="button">{t("show")}</button>
      </form>
      <div className="cols">
        <Section title={`${name}, ${year}`} note={tiers ? t("clusterNote") : undefined}>
          <ScoreMap label={name} areas={rows.map((r) => ({
            id: r.id, name: r.name, href: `${r.href}?year=${year}`, text: tiers ? `${r.cluster}, ${t(r.cluster)}` : num(r.v, lang), tone: tiers ? r.cluster : String(step(r.v)),
          }))} />
          {tiers
            ? <ul className="legend">{data.clusters.map((c) => <li key={c.code}><Tier c={c.code} t={t} /> {t(c.code)} ({c.regions})</li>)}</ul>
            : <ScoreLegend t={t} lang={lang} />}
        </Section>
        <Section title={t("regions")}>
          <div className="scroll">
            <table>
              <thead><tr><th className="n">№</th><th>{t("region")}</th><th className="n">{t("score")}</th>{!picked && <th>{t("cluster")}</th>}</tr></thead>
              <tbody>{rows.map((r, i) => (
                <tr key={r.id}><td className="n">{i + 1}</td><th scope="row"><L href={r.href}>{r.name}</L></th><td className="n"><Chip v={r.v} lang={lang} /></td>
                  {!picked && <td><Tier c={r.cluster} t={t} /></td>}</tr>
              ))}</tbody>
            </table>
          </div>
        </Section>
      </div>
    </>
  );
}
