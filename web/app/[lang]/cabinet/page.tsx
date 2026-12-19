import Link from "next/link";
import { Badge, riskLevel } from "@/components/cabinet";
import { docName, Due } from "@/components/legal";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC, type Assignment, type DocRow, type Forecast, type Goalpost, type QualitySummary, type RiskZone, type RunRow } from "@/lib/closed";
import { num, when } from "@/lib/format";
import { apostrophes, nm } from "@/lib/i18n";
import { today } from "@/lib/legal";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("cabinet");

export default async function Page(props: Props) {
  const { lang, t, c, user, run, q, can } = await member(props, "");
  const base = `/${lang}/cabinet`;
  const analytics = can("analytics.read") && run;
  const [regions, directions, zones, forecast, quality, runs, goalposts, tasks, docs] = await Promise.all([
    api.regions(), api.directions(),
    analytics ? closed<{ data: RiskZone[] }>(`/analytics/risk-zones${user.region ? `?region=${user.region}` : ""}`).catch(() => null) : null,
    analytics ? closed<{ data: Forecast }>("/analytics/forecast?target=ITI").catch(() => null) : null,
    can("quality.read") ? closed<QualitySummary>("/quality/summary") : null,
    can("runs.internal") ? closed<RunRow[]>("/runs?limit=5") : null,
    can("goalposts.propose") ? closed<Goalpost[]>("/goalposts?status=proposed") : null,
    can("assignments.ack") ? closed<Assignment[]>("/assignments") : null,
    can("assignments.manage") ? closed<DocRow[]>("/documents?status=new") : null,
  ]);
  const name = (soato: number) => nm(regions.find((r) => r.soato === soato)!.name, lang);
  const dir = (code: string | null) => (code ? nm(directions.find((d) => d.code === code)!.name, lang) : c("wholeRegion"));
  const top = zones?.data.filter((z) => z.level !== "watch") ?? [];
  const next = forecast?.data.series[0]?.points[0];
  const now = today();
  const unread = new Set(tasks?.filter((x) => !x.acked_at).map((x) => x.document.id)).size;
  const due = tasks?.filter((x) => x.own && x.deadline && x.deadline >= now).sort((a, b) => a.deadline!.localeCompare(b.deadline!)).slice(0, 5) ?? [];
  return (
    <>
      <Head title={user.region ? name(user.region) : c("home")} />
      {q("denied") && <p className="warn" role="alert">{c("denied")}</p>}
      {(zones || next || quality) && (
        <section className="section"><dl className="stats" style={{ border: 0, padding: 0 }}>
          {zones && (["high", "medium", "watch"] as const).map((l) => (
            <div key={l}><dt>{c("risks")}, {c(`l_${l}`)}</dt><dd>{zones.data.filter((z) => z.level === l).length}</dd></div>
          ))}
          {next && <div><dt>ITI, {next.year}, {c("predicted").toLowerCase()}</dt><dd>{num(next.value, lang)}<small>{num(next.lo80, lang)}–{num(next.hi80, lang)}</small></dd></div>}
          {quality && <div><dt>{c("issues")}</dt><dd>{Object.values(quality.open).reduce((a, b) => a + b, 0)}<small>{c("critical")}: {quality.open.critical}</small></dd></div>}
        </dl></section>
      )}
      {quality?.blocked && <p className="warn">{c("blocked")} <Link href={`${base}/quality`}>{c("quality")}</Link></p>}
      {goalposts && goalposts.length > 0 && <p className="warn">{c("pending")}: {goalposts.length}. <Link href={`${base}/goalposts`}>{c("open")}</Link></p>}
      {docs && docs.length > 0 && <p className="warn">{c("toReview")}: {docs.length}. <Link href={`${base}/documents`}>{c("open")}</Link></p>}
      {tasks && tasks.length > 0 && (
        <Section title={c("assignments")}>
          {unread > 0 && <p className="warn">{c("notAcquainted")}: {unread}. <Link href={`${base}/assignments`}>{c("open")}</Link></p>}
          {due.length > 0 && <div className="scroll"><table>
            <thead><tr><th>{c("deadline")}</th><th>{c("task")}</th><th>{c("document")}</th></tr></thead>
            <tbody>{due.map((x) => <tr key={x.id}><td><Due task={x} now={now} c={c} /></td><th scope="row" className="clip" lang="uz"><span>{apostrophes(x.text)}</span></th><td><Link href={`${base}/assignments?id=${x.document.id}#t${x.id}`}>{docName(x.document, c)}</Link></td></tr>)}</tbody></table></div>}
        </Section>
      )}
      {top.length > 0 && (
        <Section title={c("risks")} note={c("diagnostic")}>
          <div className="scroll"><table>
            <thead><tr><th>{c("level")}</th>{!user.region && <th>{t("region")}</th>}<th>{t("directions")}</th><th className="n">{t("score")}</th><th>{c("why")}</th></tr></thead>
            <tbody>{top.slice(0, 8).map((z) => (
              <tr key={`${z.soato}${z.direction}`}><td><Badge level={riskLevel[z.level]}>{c(`l_${z.level}`)}</Badge></td>{!user.region && <td>{name(z.soato)}</td>}
                <th scope="row">{dir(z.direction)}</th><td className="n">{num(z.score, lang)}</td><td>{z.reasons.map((r) => c(`r_${r}`)).join(", ")}</td></tr>
            ))}</tbody></table></div>
          <p><Link href={`${base}/risks`}>{c("all")}: {zones!.data.length}</Link></p>
        </Section>
      )}
      {runs && (
        <Section title={c("runs")}>
          <div className="scroll"><table>
            <thead><tr><th>№</th><th>{t("methodology")}</th><th>{c("state")}</th><th className="n">ITI</th><th>{c("when")}</th></tr></thead>
            <tbody>{runs.map((r) => <tr key={r.id}><td><Link href={`${base}/runs?id=${r.id}`}>{r.id}</Link></td><td>{r.methodology}</td><td>{c(`s_${r.status}`)}</td><td className="n">{num(r.summary?.iti?.value, lang)}</td><td>{when(r.created_at)}</td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
      {!zones && !quality && !runs && <Section title={c("apiKeys")} note={c("apiKeysText")}><p><Link href={`${base}/account`}>{c("account")}</Link></p></Section>}
    </>
  );
}
