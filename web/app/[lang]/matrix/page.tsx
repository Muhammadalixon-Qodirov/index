import { L } from "@/components/nav";
import { Head, ScoreLegend, Section, short } from "@/components/ui";
import { api } from "@/lib/api";
import { num, signed } from "@/lib/format";
import { nm } from "@/lib/i18n";
import { context, titled, type Props } from "@/lib/page";
import { step } from "@/lib/scale";

export const generateMetadata = titled("matrix");

export default async function Page(props: Props) {
  const { lang, t, year } = await context(props);
  const [hithi, regions] = await Promise.all([api.hithi(), api.regions()]);
  const years = hithi.data[0]!.series.map((p) => p.year);
  const rankIn = (s: { year: number; rank: number }[]) => s.find((p) => p.year === year)?.rank ?? 99;
  const rows = [...hithi.data].sort((a, b) => rankIn(a.series) - rankIn(b.series));
  return (
    <>
      <Head title={t("matrixTitle")}>{t("matrixText")}</Head>
      <Section title={t("hithi")} note={t("hithiHelp")}>
        <ScoreLegend t={t} lang={lang} />
        <div className="scroll" tabIndex={0} role="region" aria-label={t("matrixTitle")}>
          <table className="matrix">
            <thead><tr><th>{t("region")}</th>{years.map((y) => <th key={y} scope="col" aria-current={y === year ? "true" : undefined}>{y}</th>)}</tr></thead>
            <tbody>{rows.map((r) => {
              const reg = regions.find((x) => x.soato === r.soato)!;
              return (
                <tr key={r.soato}><th scope="row"><L href={`/${lang}/regions/${reg.slug}`}>{short(nm(reg.name, lang))}</L></th>
                  {r.series.map((p, i) => {
                    const prev = r.series[i - 1];
                    return <td key={p.year} data-tone={step(p.value)}><b>{num(p.value, lang)}</b><small>{p.rank} · {p.cluster}</small><small>{prev ? signed(p.value - prev.value, lang) : "—"}</small></td>;
                  })}
                </tr>
              );
            })}</tbody>
          </table>
        </div>
        <p className="note">{t("clusterNote")}</p>
      </Section>
    </>
  );
}
