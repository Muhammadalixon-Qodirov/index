import { L } from "@/components/nav";
import { Head, ScoreLegend } from "@/components/ui";
import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";
import { mean, step } from "@/lib/scale";

export const generateMetadata = titled("directions");

export default async function Page(props: Props) {
  const { lang, t, year } = await context(props);
  const [directions, scores] = await Promise.all([api.directions(), api.scores(year)]);
  return (
    <>
      <Head title={t("directionsTitle")}>{t("nationalMean")}, {year}. {t("hithiHelp")}</Head>
      <ul className="directions">{directions.map((d) => {
        const known = scores.data.regions.map((r) => r.scores[d.code]).filter((x): x is number => x != null);
        const v = known.length ? mean(known) : null;
        return (
          <li key={d.code}><L href={`/${lang}/directions/${d.code}`}>
            <h2 style={{ fontSize: "1.05rem" }}>{nm(d.name, lang)}</h2>
            <div><span className="big">{num(v, lang)}</span>
              <span style={{ display: "block", height: 6, margin: ".5rem 0", background: "var(--band)" }}><i data-tone={step(v)} style={{ display: "block", height: 6, width: `${v ?? 0}%` }} /></span>
              <small>{nm(d.pillar.name, lang)}. {d.indicators.active} {t("indicatorsIn")}{known.length < scores.data.regions.length && `. ${known.length} ${t("onlyRegions")}`}</small></div>
          </L></li>
        );
      })}</ul>
      <ScoreLegend t={t} lang={lang} />
    </>
  );
}
