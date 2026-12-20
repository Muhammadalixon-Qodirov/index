import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { L } from "@/components/nav";
import { Chip, Head, Section, short, Spark } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { DISPUTED, exclusion, unit } from "@/lib/content";
import { num, raw } from "@/lib/format";
import { isLang, nm } from "@/lib/i18n";
import { context, type Props } from "@/lib/page";

type P = Props<{ code: string }>;
const CODE = /^[A-Z]{2}-\d{3}$/;

export async function generateMetadata({ params }: P): Promise<Metadata> {
  const { lang, code } = await params;
  const x = CODE.test(code) ? await optional(api.indicator(code)) : null;
  return x && isLang(lang) ? { title: nm(x.name, lang) } : {};
}

export default async function Page(props: P) {
  const { lang, t, year, params } = await context(props);
  if (!CODE.test(params.code)) notFound();
  const [x, res, regions, directions] = await Promise.all([
    optional(api.indicator(params.code)), optional(api.indicatorResult(params.code)), api.regions(), api.directions(),
  ]);
  if (!x) notFound();
  const u = unit(x.unit, lang);
  const dir = directions.find((d) => d.code === x.direction);
  const data = res?.data.included ? res.data : null;
  const rows = (data?.regions ?? []).map((r) => {
    const reg = regions.find((g) => g.soato === r.soato)!;
    return { ...r, slug: reg.slug, name: nm(reg.name, lang), now: r.series.find((p) => p.year === year) };
  }).sort((a, b) => (b.now?.score ?? -1) - (a.now?.score ?? -1));
  const { p5 = null, p95 = null } = data?.goalpost ?? {};
  // Misol uchun ball chegarada emas, oraliqda bo'lgan haqiqiy qiymat tushunarliroq.
  const sample = rows.find((r) => r.now && !r.now.imputed && r.now.score! > 10 && r.now.score! < 90);
  const f = (v: number | null) => raw(v, lang);
  // Hisobga kirmagan indikatorning ham manbadagi qiymatlari ko'rsatiladi.
  const plain = data ? [] : (await api.observations(x.code)).filter((o) => o.value != null && o.year >= 2010);
  const plainYears = [...new Set(plain.map((o) => o.year))].sort((a, b) => a - b);
  const formula = sample && p5 != null && p95 != null && p95 > p5 && x.orientation !== "U"
    ? (x.orientation === "P" ? `(${f(sample.now!.value)} − ${f(p5)})` : `(${f(p95)} − ${f(sample.now!.value)})`) + ` / (${f(p95)} − ${f(p5)}) × 100 = ${num(sample.now!.score, lang)}`
    : null;
  return (
    <>
      <Head title={nm(x.name, lang)}><span className="mono">{x.code}</span>{u && <>, {u}</>}</Head>
      {DISPUTED.has(x.code) && <p className="warn">{t("disputed")}</p>}
      {!data && <p className="warn">{t("notInRun")} {x.exclusion_reason && `${t("reason")}: ${exclusion(x.exclusion_reason, lang)}.`}</p>}
      <div className="halves">
        <Section title={t("indicators")}>
          <dl className="facts">
            {dir && <><dt>{t("directions")}</dt><dd><L href={`/${lang}/directions/${dir.code}`}>{nm(dir.name, lang)}</L></dd></>}
            <dt>{t("orientation")}</dt><dd>{t(x.orientation)}</dd>
            {x.optimum != null && <><dt>{t("optimum")}</dt><dd>{f(x.optimum)}</dd></>}
            {data && <><dt>{t("goalposts")}</dt><dd>{f(p5)} – {f(p95)}</dd><dt>{t("imputedShare")}</dt><dd>{num(data.imputed_share * 100, lang)} %</dd></>}
            {x.source && <><dt>{t("source")}</dt><dd>{x.source.url ? <a href={x.source.url} rel="noreferrer">{nm({ uz: x.source.name, ru: null, en: null }, "uz")}</a> : x.source.name}{x.source.reference && <> <span className="mono">{x.source.reference}</span></>}</dd></>}
          </dl>
        </Section>
        {data && (
          <Section title={t("howScored")}>
            <ol className="steps"><li>{t("step1")}</li><li>{t("step2")}</li><li>{t("step3")}</li></ol>
            {formula && <p>{t("example")}: {sample!.name}, {year}. <code>{formula}</code></p>}
          </Section>
        )}
      </div>
      {plain.length > 0 && (
        <Section title={t("rawValues")}>
          <div className="scroll" tabIndex={0} role="region" aria-label={t("rawValues")}><table>
            <thead><tr><th>{t("region")}</th>{plainYears.map((y) => <th key={y} className="n">{y}</th>)}</tr></thead>
            <tbody>{regions.map((r) => <tr key={r.soato}><th scope="row">{short(nm(r.name, lang))}</th>{plainYears.map((y) => <td key={y} className="n">{f(plain.find((o) => o.region === r.soato && o.year === y)?.value ?? null)}</td>)}</tr>)}</tbody>
          </table></div>
        </Section>
      )}
      {data && (
        <>
          <Section title={`${t("regions")}, ${year}`}>
            <div className="scroll"><table>
              <thead><tr><th>{t("region")}</th><th className="n">{t("value")}{u && `, ${u}`}</th><th className="n">{t("score")}</th><th>{t("dynamics")}</th></tr></thead>
              <tbody>{rows.map((r) => (
                <tr key={r.soato}><th scope="row"><L href={`/${lang}/regions/${r.slug}`}>{r.name}</L></th><td className="n">{f(r.now?.value ?? null)}{r.now?.imputed && "*"}</td>
                  <td className="n"><Chip v={r.now?.score} lang={lang} /></td><td><Spark values={r.series.map((p) => p.value)} label={`${r.name}: ${t("dynamics")}`} /></td></tr>
              ))}</tbody></table></div>
            {data.imputed_share > 0 && <p className="note">{t("imputedMark")}</p>}
          </Section>
          <Section title={t("rawValues")}>
            <div className="scroll" tabIndex={0} role="region" aria-label={t("rawValues")}><table>
              <thead><tr><th>{t("region")}</th>{rows[0]?.series.map((p) => <th key={p.year} className="n">{p.year}</th>)}</tr></thead>
              <tbody>{rows.map((r) => <tr key={r.soato}><th scope="row">{short(r.name)}</th>{r.series.map((p) => <td key={p.year} className="n">{f(p.value)}{p.imputed && "*"}</td>)}</tr>)}</tbody>
            </table></div>
          </Section>
        </>
      )}
    </>
  );
}
