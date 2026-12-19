import { Atlas } from "@/components/atlas";
import { LineChart } from "@/components/line-chart";
import { L } from "@/components/nav";
import { Delta, Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, type Props } from "@/lib/page";
import { mean } from "@/lib/scale";

export default async function Page(props: Props) {
  const { lang, t, year, run } = await context(props);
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
  const { iti: now } = data;

  return (
    <>
      <Head title={`${t("full")}, ${year}`} action={<L className="button" href={`/${lang}/map`}>{t("openMap")}</L>} />
      <dl className="stats cells">
        <div><dt>{t("iti")}</dt><dd>{num(now.value, lang)}<small>{t(now.level)}{now.previous != null && <>, <Delta v={now.value - now.previous} lang={lang} /> {t("vsPrev")}</>}</small></dd></div>
        <div><dt>{t("meanHithi")}</dt><dd>{num(data.hithi.mean, lang)}<small>{t("points")}</small></dd></div>
        <div><dt>{t("highest")}</dt><dd>{num(best.value, lang)}<small>{best.name}</small></dd></div>
        <div><dt>{t("lowest")}</dt><dd>{num(worst.value, lang)}<small>{worst.name}</small></dd></div>
        <div><dt>{t("gap")}</dt><dd>{num(best.value - worst.value, lang)}<small>{t("points")}</small></dd></div>
      </dl>
      <Atlas lang={lang} first={run.first_year} last={run.last_year} />

      <div className="halves">
        <Section title={t("itiTitle")} note={t("itiHelp")}>
          <LineChart lang={lang} title={t("iti")} years={iti.data.map((p) => p.year)} mark={year}
            series={[{ name: t("iti"), slot: 1, values: iti.data.map((p) => p.value) }]} />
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
