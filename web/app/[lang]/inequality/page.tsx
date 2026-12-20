import { GiniCard } from "@/components/headline-map";
import { LineChart } from "@/components/line-chart";
import { Delta, Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { num, signed } from "@/lib/format";
import { context, titled, type Props } from "@/lib/page";

export const generateMetadata = titled("inequality");

export default async function Page(props: Props) {
  const { lang, t, year } = await context(props);
  const [{ data }, conv, head] = await Promise.all([api.iti(), api.convergence(), api.headline()]);
  const years = data.map((p) => p.year);
  const at = data.findIndex((p) => p.year === year);
  const now = data[at]!, prev = data[at - 1];
  const sigma = conv.data.find((c) => c.scope === "HITHI")?.sigma.trend;
  const bands = ([["critical", 0, 30], ["high", 30, 45], ["medium", 45, 60], ["low", 60, 75], ["very_low", 75, 100]] as const)
    .map(([k, from, to]) => ({ from, to, label: t(k) }));
  return (
    <>
      <Head title={t("itiTitle")}>{t("itiHelp")}</Head>
      <Section title={`${t("iti")}: ${num(now.value, lang)}, ${year}`}
        note={<>{t(now.level)}{prev && <>. <Delta v={now.value - prev.value} lang={lang} /> {t("vsPrev")}</>}</>}>
        <LineChart lang={lang} title={t("iti")} years={years} bands={bands} range={[45, 80]} mark={year} height={340}
          series={[{ name: t("iti"), slot: 1, values: data.map((p) => p.value) }]} />
      </Section>
      <Section title={t("components")} note={t("componentsText")}>
        <div className="small">
          {(["gini", "theil", "cv", "williamson"] as const).map((k) => (
            <div key={k}><h3>{t(k)}: {num(now[k], lang, k === "cv" ? 1 : 3)}</h3>
              <LineChart lang={lang} title={t(k)} years={years} digits={k === "cv" ? 1 : 3} height={190} mark={year}
                series={[{ name: t(k), slot: 1, values: data.map((p) => p[k]) }]} /></div>
          ))}
        </div>
      </Section>
      <GiniCard lang={lang} years={head.years} gini={head.gini} decile={head.decile} at={head.years.indexOf(year)} />
      {sigma != null && (
        <Section title={`${t("convergence")}: ${t(sigma > 0 ? "diverging" : "converging")}`}>
          <p>{t("sigmaText")}: <b>{signed(sigma, lang, 2)}</b> {t("perYear")}, {years[0]}–{years.at(-1)}.</p>
        </Section>
      )}
    </>
  );
}
