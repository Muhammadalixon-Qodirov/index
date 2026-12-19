import { Badge, riskLevel } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { closed, member, titledC, type RiskZone } from "@/lib/closed";
import { num, signed } from "@/lib/format";
import { nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("risks");
const LEVELS = ["high", "medium", "watch"] as const;

export default async function Page(props: Props) {
  const { lang, t, c, user, q } = await member(props, "/risks", "analytics.read");
  const [regions, directions, indicators] = await Promise.all([api.regions(), api.directions(), api.indicators()]);
  // Hududiy nazoratchi avval o'z hududini ko'radi; "all" — hammasi.
  const region = regions.find((r) => r.slug === q("region")) ?? (q("region") ? undefined : regions.find((r) => r.soato === user.region));
  const level = LEVELS.find((l) => l === q("level"));
  const params = new URLSearchParams({ ...(region && { region: String(region.soato) }), ...(level && { level }) });
  const found = await optional(closed<{ data: RiskZone[] }>(`/analytics/risk-zones?${params}`));
  if (!found) return <><Head title={c("risks")}>{c("risksLead")}</Head><p className="warn" role="status">{c("analysisPending")}</p></>;
  const { data } = found;
  const label = (e: RiskZone["evidence"][number]) =>
    nm((e.indicator ? indicators.find((i) => i.code === e.indicator) : directions.find((d) => d.code === e.direction))!.name, lang);
  const block = (title: string, zones: RiskZone[]) => zones.length > 0 && (
    <Section title={`${title}: ${zones.length}`}>
      <div className="scroll"><table>
        <thead><tr><th>{c("level")}</th><th>{t("region")}</th>{zones[0]!.direction && <th>{t("directions")}</th>}<th className="n">{t("score")}</th><th className="n">{t("trend")}, {c("perYear")}</th><th>{c("why")}</th><th>{c("weakest")}</th>{zones[0]!.direction && <th>{c("leading")}</th>}</tr></thead>
        <tbody>{zones.map((z) => (
          <tr key={`${z.soato}${z.direction}`}><td><Badge level={riskLevel[z.level]}>{c(`l_${z.level}`)}</Badge></td><td>{nm(regions.find((r) => r.soato === z.soato)!.name, lang)}</td>
            {z.direction && <th scope="row">{nm(directions.find((d) => d.code === z.direction)!.name, lang)}</th>}
            <td className="n">{num(z.score, lang)}</td><td className="n">{signed(z.trend, lang, 2)}</td><td>{z.reasons.map((r) => c(`r_${r}`)).join(", ")}</td>
            <td><details className="more"><summary>{z.evidence.length}</summary><ul className="list">{z.evidence.map((e, i) => <li key={i}>{label(e)}<span className="n">{num(e.score, lang)}</span></li>)}</ul></details></td>
            {z.direction && <td>{z.leading_instrument ? c(z.leading_instrument) : "—"}</td>}</tr>
        ))}</tbody></table></div>
    </Section>
  );
  return (
    <>
      <Head title={c("risks")}>{c("risksLead")}</Head>
      <form className="filters">
        <label className="field">{t("region")}<select name="region" defaultValue={region?.slug ?? "all"}><option value="all">{t("allRegions")}</option>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
        <label className="field">{c("level")}<select name="level" defaultValue={level ?? ""}><option value="">{c("all")}</option>{LEVELS.map((l) => <option key={l} value={l}>{c(`l_${l}`)}</option>)}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      <p className="warn">{c("diagnostic")}</p>
      {!data.length && <p className="empty">{c("noRisk")}</p>}
      {block(c("wholeRegion"), data.filter((z) => !z.direction))}
      {block(t("directions"), data.filter((z) => z.direction))}
    </>
  );
}
