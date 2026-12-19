import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { LineChart } from "@/components/line-chart";
import { L } from "@/components/nav";
import { Chip, GapBar, Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { unit } from "@/lib/content";
import { num, signed } from "@/lib/format";
import { isLang, nm } from "@/lib/i18n";
import { context, type Props } from "@/lib/page";
import { mean } from "@/lib/scale";

type P = Props<{ code: string }>;

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, code } = await params;
  const d = (await api.directions()).find((x) => x.code === code);
  return d && isLang(lang) ? { title: nm(d.name, lang) } : {};
}

export default async function Page(props: P) {
  const { lang, t, year, run, params } = await context(props);
  const d = (await api.directions()).find((x) => x.code === params.code);
  if (!d) notFound();
  const [scores, regions, indicators, conv, first] = await Promise.all([
    api.scores(year), api.regions(), api.indicators(), api.convergence(), api.region(1726),
  ]);
  const rows = scores.data.regions.flatMap((r) => {
    const v = r.scores[d.code];
    const reg = regions.find((x) => x.soato === r.soato)!;
    return v == null ? [] : [{ id: r.soato, name: nm(reg.name, lang), slug: reg.slug, v }];
  }).sort((a, b) => b.v - a.v);
  const avg = rows.length ? mean(rows.map((r) => r.v)) : 0;
  const max = Math.max(0.1, ...rows.map((r) => Math.abs(r.v - avg)));
  // O'rtacha qator barcha hududlar javobida bir xil, shuning uchun bitta hudud yetadi.
  const trend = first.data.directions[d.code] ?? [];
  const sigma = conv.data.find((c) => c.scope === d.code)?.sigma.trend;
  return (
    <>
      <Head title={nm(d.name, lang)}>{t("nationalMean")}, {year}: {num(avg, lang)}. {d.indicators.active} {t("indicatorsIn")}.{rows.length < regions.length && ` ${rows.length} ${t("onlyRegions")}.`}</Head>
      <div className="cols">
        <Section title={`${t("ranking")}, ${year}`}>
          <div className="scroll"><table>
            <thead><tr><th className="n">№</th><th>{t("region")}</th><th className="n">{t("score")}</th><th>{t("vsMean")}</th><th /></tr></thead>
            <tbody>{rows.map((r, i) => (
              <tr key={r.id}><td className="n">{i + 1}</td><th scope="row"><L href={`/${lang}/regions/${r.slug}`}>{r.name}</L></th>
                <td className="n"><Chip v={r.v} lang={lang} /></td><td><GapBar v={r.v - avg} max={max} /></td><td className="n">{signed(r.v - avg, lang)}</td></tr>
            ))}</tbody></table></div>
        </Section>
        <Section title={t("dynamics")} note={`${t("nationalMean")}, ${run.first_year}–${run.last_year}`}>
          <LineChart lang={lang} title={nm(d.name, lang)} years={trend.map((p) => p.year)} mark={year}
            series={[{ name: t("nationalMean"), slot: 1, values: trend.map((p) => p.national_mean) }]} />
          {sigma != null && <p>{t("convergence")}: <b>{t(sigma > 0 ? "diverging" : "converging")}</b> ({signed(sigma, lang, 2)} {t("perYear")}). <span style={{ color: "var(--ink-2)" }}>{t("sigmaText")}.</span></p>}
        </Section>
      </div>
      <Section title={t("indicators")}>
        <div className="scroll"><table>
          <thead><tr><th>№</th><th>{t("name")}</th><th>{t("unit")}</th><th>{t("status")}</th></tr></thead>
          <tbody>{indicators.filter((x) => x.direction === d.code).map((x) => (
            <tr key={x.code}><td className="mono">{x.code}</td><th scope="row"><L href={`/${lang}/indicators/${x.code}`}>{nm(x.name, lang)}</L></th>
              <td>{unit(x.unit, lang) ?? "—"}</td><td>{t(x.status)}</td></tr>
          ))}</tbody></table></div>
      </Section>
    </>
  );
}
