import { ActionForm, AutoRefresh } from "@/components/action";
import { Badge, severityLevel } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC, type Anomaly, type Ingest, type Issue, type QualitySummary, type Severity } from "@/lib/closed";
import { num, percent, raw, when } from "@/lib/format";
import { apostrophes, nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("quality");
const SEVERITY: Severity[] = ["critical", "error", "warning", "info"];
const SIZE = 25;
interface Rule { code: string; title: string }

export default async function Page(props: Props) {
  const { lang, t, c, q, can, run } = await member(props, "/quality", "quality.read");
  const tab = (["anomalies", "ingestLog"] as const).find((x) => x === q("tab")) ?? "issues";
  const offset = Math.max(0, Math.trunc(Number(q("from"))) || 0);
  const severity = SEVERITY.find((s) => s === q("severity"));
  const [summary, sync, regions, directions, indicators, rules] = await Promise.all([
    closed<QualitySummary>("/quality/summary"), closed<{ running: boolean }>("/ingest/siat"), api.regions(), api.directions(), api.indicators(), closed<Rule[]>("/quality/rules"),
  ]);
  const issues = tab === "issues" ? await closed<{ total: number; items: Issue[] }>(`/quality/issues?limit=${SIZE}&offset=${offset}${severity ? `&severity=${severity}` : ""}`) : null;
  const anomalies = tab === "anomalies" && run ? (await closed<{ data: { total: number; items: Anomaly[] } }>(`/analytics/anomalies?limit=${SIZE}&offset=${offset}`)).data : null;
  const log = tab === "ingestLog" ? await closed<Ingest[]>(`/ingest?limit=${SIZE}&offset=${offset}`) : null;
  const region = (s: number | null) => (s ? nm(regions.find((r) => r.soato === s)!.name, lang) : t("allRegions"));
  const indicator = (code: string | null) => (code ? `${code} ${nm(indicators.find((i) => i.code === code)!.name, lang)}` : "—");
  const total = issues?.total ?? anomalies?.total;
  const more = total != null ? offset + SIZE < total : (log?.length ?? 0) === SIZE;
  const page = (from: number) => `?${new URLSearchParams({ tab, ...(severity && { severity }), from: String(from) })}#list`;
  return (
    <>
      <Head title={c("quality")}>{c(summary.blocked ? "blocked" : "notBlocked")}</Head>
      <section className="section">
        <dl className="stats" style={{ border: 0, padding: 0 }}>{SEVERITY.map((s) => <div key={s}><dt><Badge level={severityLevel[s]}>{c(s)}</Badge></dt><dd>{summary.open[s]}</dd></div>)}</dl>
        {can("data.enter") && (
          <div className="filters">
            <ActionForm lang={lang} path="/quality/scan" submit={c("rescan")} />
            {sync.running ? <p className="note">{c("siatRunning")}<AutoRefresh every={3000} /></p>
              : <ActionForm lang={lang} path="/ingest/siat" submit={c("siat")} done={c("started")} confirm={`${c("siat")}? ${c("siatText")}`} />}
          </div>
        )}
      </section>
      <Section title={c("completenessBy")}>
        <div className="scroll"><table>
          <thead><tr><th>{t("directions")}</th><th className="n">{t("indicators")}</th><th className="n">{c("completeness")}</th><th className="n">{c("incomplete")}</th></tr></thead>
          <tbody>{summary.directions.map((d) => <tr key={d.code}><th scope="row">{nm(directions.find((x) => x.code === d.code)!.name, lang)}</th><td className="n">{d.indicators}</td><td className="n">{percent(d.completeness, lang, 1)}</td><td className="n">{d.incomplete_indicators}</td></tr>)}</tbody>
        </table></div>
      </Section>
      <nav className="tabs" id="list" aria-label={c("quality")}>{(["issues", "anomalies", "ingestLog"] as const).map((x) => <a key={x} href={`?tab=${x}#list`} aria-current={x === tab ? "true" : undefined}>{c(x)}</a>)}</nav>
      {issues && (
        <Section title={`${c("issues")}: ${issues.total}`}>
          <p className="facts-inline"><a href="?tab=issues#list" aria-current={!severity || undefined}>{c("all")}</a>{SEVERITY.map((s) => <a key={s} href={`?tab=issues&severity=${s}#list`} aria-current={s === severity || undefined}>{c(s)}</a>)}</p>
          {issues.items.length ? <div className="scroll"><table>
            <thead><tr><th>{c("level")}</th><th>{c("rule")}</th><th>{t("indicators")}</th><th>{c("problem")}</th>{can("data.enter") && <th>{c("resolve")}</th>}</tr></thead>
            <tbody>{issues.items.map((x) => (
              <tr key={x.id}><td><Badge level={severityLevel[x.severity]}>{c(x.severity)}</Badge></td><td className="nowrap" title={apostrophes(rules.find((r) => r.code === x.rule)?.title ?? "")}>{x.rule}</td><td>{indicator(x.indicator)}</td>
                <td lang="uz">{apostrophes(x.message)} <small>({region(x.region)}{x.year && `, ${x.year}`})</small></td>
                {can("data.enter") && <td><details className="more"><summary>{c("open")}</summary>
                  <ActionForm lang={lang} path={`/quality/issues/${x.id}/resolve`} submit={c("save")} className="stack">
                    <label className="field">{c("action")}<select name="action">{(x.quarantined ? ["accept", "reject"] as const : ["dismiss"] as const).map((a) => <option key={a} value={a}>{c(`a_${a}`)}</option>)}</select></label>
                    <label className="field">{c("comment")}<input name="comment" required minLength={5} /></label>
                  </ActionForm></details></td>}</tr>
            ))}</tbody></table></div> : <p className="empty">{t("noData")}</p>}
        </Section>
      )}
      {anomalies && (
        <Section title={`${c("anomalies")}: ${anomalies.total}`} note={c("anomaliesNote")}>
          <div className="scroll"><table>
            <thead><tr><th>{t("indicators")}</th><th>{t("region")}</th><th className="n">{t("year")}</th><th className="n">{t("value")}</th><th className="n">{c("expected")}</th><th>{c("kind")}</th></tr></thead>
            <tbody>{anomalies.items.map((a, i) => <tr key={i}><th scope="row">{indicator(a.indicator)}</th><td>{region(a.soato)}</td><td className="n">{a.year}</td><td className="n">{raw(a.value, lang)}</td><td className="n">{raw(a.expected, lang)}</td><td>{c(`k_${a.kind}`)}</td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
      {tab === "anomalies" && !run && <p className="empty">{t("noData")}</p>}
      {log && (
        <Section title={c("ingestLog")}>
          <div className="scroll"><table>
            <thead><tr><th>{c("when")}</th><th>{t("source")}</th><th>{t("indicators")}</th><th className="n">{c("rows")}</th><th>{c("who")}</th><th>{c("state")}</th></tr></thead>
            <tbody>{log.map((g) => <tr key={g.id}><td>{when(g.started_at)}</td><td>{g.source}</td><td>{g.indicator ?? g.message ?? "—"}</td><td className="n">{num(g.rows_written, lang, 0)} / {num(g.rows_read, lang, 0)}</td><td>{g.user ?? c("system")}</td><td>{g.status}</td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
      <p className="facts-inline">{offset > 0 && <a href={page(Math.max(0, offset - SIZE))}>← {c("prev")}</a>}{more && <a href={page(offset + SIZE)}>{c("next")} →</a>}</p>
    </>
  );
}
