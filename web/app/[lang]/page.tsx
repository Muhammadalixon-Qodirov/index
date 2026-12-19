import { LineChart } from "@/components/line-chart";
import { Count } from "@/components/motion";
import { L } from "@/components/nav";
import { ScoreMap } from "@/components/score-map";
import { Chip, Delta, Levels, Ruler, ScoreLegend, Section, Tier } from "@/components/ui";
import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, type Props } from "@/lib/page";
import { mean, step } from "@/lib/scale";

export default async function Page(props: Props) {
  const { lang, t, year } = await context(props);
  const [{ data }, iti, scores, regions, directions] = await Promise.all([
    api.overview(year), api.iti(), api.scores(year), api.regions(), api.directions(),
  ]);
  const by = new Map(regions.map((r) => [r.soato, r]));
  const rows = [...data.regions].sort((a, b) => a.rank - b.rank)
    .map((r) => ({ ...r, name: nm(by.get(r.soato)!.name, lang), href: `/${lang}/regions/${by.get(r.soato)!.slug}` }));
  const [best, worst] = [rows[0]!, rows.at(-1)!];
  // Bitta hududda ma'lumoti bor yo'nalish uchun farqni o'lchab bo'lmaydi.
  const spreads = directions.flatMap((d) => {
    const v = scores.data.regions.map((r) => r.scores[d.code]).filter((x): x is number => x != null);
    return v.length < 2 ? [] : [{ code: d.code, name: nm(d.name, lang), lo: Math.min(...v), hi: Math.max(...v), mid: mean(v) }];
  }).sort((a, b) => b.hi - b.lo - (a.hi - a.lo));
  const active = directions.reduce((n, d) => n + d.indicators.active, 0);
  const { iti: now } = data;

  return (
    <>
      <section className="stage">
        <div className="stage-text">
          <h1>{t("iti")}, {year}</h1>
          <div className="figure"><Count v={now.value} lang={lang} /></div>
          <Levels value={now.value} level={now.level} t={t} />
          <p>{t("itiHelp")}</p>
          {now.previous != null && <p><Delta v={now.value - now.previous} lang={lang} /> {t("vsPrev")}</p>}
        </div>
        <div className="stage-map">
          <ScoreMap relief label={t("mapTitle")} areas={rows.map((r) => ({ id: r.soato, name: r.name, value: r.value, text: num(r.value, lang), tone: String(step(r.value)), href: `${r.href}?year=${year}` }))} />
          <div className="stage-key"><ScoreLegend t={t} lang={lang} /><p>{t("hithi")}. {t("reliefHelp")}</p></div>
        </div>
      </section>
      <section className="section strip">
        <dl className="stats">
          <div><dt>{t("meanHithi")}</dt><dd><Count v={data.hithi.mean} lang={lang} /></dd></div>
          <div><dt>{t("highest")}</dt><dd><Count v={best.value} lang={lang} /><small>{best.name}</small></dd></div>
          <div><dt>{t("lowest")}</dt><dd><Count v={worst.value} lang={lang} /><small>{worst.name}</small></dd></div>
          <div><dt>{t("gap")}</dt><dd><Count v={best.value - worst.value} lang={lang} /><small>{t("points")}</small></dd></div>
          <div><dt>{t("coverage")}</dt><dd><Count v={active} lang={lang} digits={0} /><small>{t("indicatorsTitle")}</small></dd></div>
        </dl>
      </section>

      <Section title={t("gapTitle")} note={t("gapText")}>
        <Ruler lang={lang} t={t} marks={rows.map((r) => ({ id: r.soato, name: r.name, value: r.value, href: r.href, tone: r.cluster }))}
          bounds={data.clusters.flatMap((c) => (c.min_hithi == null ? [] : [{ code: c.code, min: c.min_hithi }]))} />
        <p className="note">{t("clusterNote")}</p>
      </Section>

      <Section title={t("itiTitle")} note={t("itiHelp")}>
        <LineChart lang={lang} title={t("iti")} years={iti.data.map((p) => p.year)} mark={year}
          series={[{ name: t("iti"), slot: 1, values: iti.data.map((p) => p.value) }]} />
      </Section>

      <div className="halves">
        <Section title={t("ranking")}>
          <div className="scroll">
            <table>
              <thead><tr><th className="n">№</th><th>{t("region")}</th><th className="n">{t("score")}</th><th>{t("cluster")}</th><th className="n">{t("change")}</th></tr></thead>
              <tbody>{rows.map((r) => (
                <tr key={r.soato}><td className="n">{r.rank}</td><th scope="row"><L href={r.href}>{r.name}</L></th>
                  <td className="n"><Chip v={r.value} lang={lang} /></td><td><Tier c={r.cluster} t={t} /></td><td className="n"><Delta v={r.change} lang={lang} /></td></tr>
              ))}</tbody>
            </table>
          </div>
        </Section>
        <Section title={t("directionsSpread")} note={t("spreadText")}>
          <div className="scroll">
            <table>
              <thead><tr><th>{t("directions")}</th><th><span className="sr">{t("scale")}</span></th><th className="n">{t("gap")}</th></tr></thead>
              <tbody>{spreads.map((d) => (
                <tr key={d.code}><th scope="row"><L href={`/${lang}/directions/${d.code}`}>{d.name}</L></th>
                  <td><span className="range" role="img" aria-label={`${num(d.lo, lang)} – ${num(d.mid, lang)} – ${num(d.hi, lang)}`} title={`${num(d.lo, lang)} – ${num(d.mid, lang)} – ${num(d.hi, lang)}`}>
                    <i style={{ left: `${d.lo}%`, width: `${d.hi - d.lo}%` }} /><b style={{ left: `${d.mid}%` }} /></span></td>
                  <td className="n">{num(d.hi - d.lo, lang)}</td></tr>
              ))}</tbody>
            </table>
          </div>
        </Section>
      </div>
    </>
  );
}
