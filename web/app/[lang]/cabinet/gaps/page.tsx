import { Badge } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import type { CKey } from "@/lib/cabinet-text";
import { closed, member, titledC, type DistrictGap, type DistrictProfile } from "@/lib/closed";
import { unit } from "@/lib/content";
import { raw } from "@/lib/format";
import { nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("gaps");
const tone = { behind: "bad", typical: "calm", ahead: "good" } as const;
const SHORT: Record<string, CKey> = { DOCTORS: "u_shifokor", BEDS: "u_orin", CLINICS: "u_muassasa", SMALL_BUSINESS: "u_subyekt" };
const STATUS = ["behind", "typical", "ahead"] as const;

export default async function Page(props: Props) {
  const { lang, t, c, user, q } = await member(props, "/gaps", "analytics.read");
  const [metrics, regions, districts] = await Promise.all([api.districtMetrics(), api.regions(), api.districts()]);
  const metric = metrics.find((m) => m.code === q("metric")) ?? metrics[0]!;
  const region = regions.find((r) => r.slug === q("region")) ?? (q("region") ? undefined : regions.find((r) => r.soato === user.region));
  const status = STATUS.find((s) => s === q("status"));
  const picked = districts.find((d) => d.code === Number(q("d")));
  const params = new URLSearchParams({ metric: metric.code, ...(region && { region: String(region.soato) }), ...(status && { status }) });
  const [{ data }, profile] = await Promise.all([
    closed<{ data: DistrictGap[] }>(`/districts/gaps?${params}`),
    picked ? closed<{ data: DistrictProfile }>(`/districts/${picked.code}/gaps`) : null,
  ]);
  const name = (code: number) => nm(districts.find((d) => d.code === code)!.name, lang);
  const regionName = (soato: number) => nm(regions.find((r) => r.soato === soato)!.name, lang);
  const lack = (code: string, v: number | null) => (v ? `${raw(Math.ceil(v), lang)} ${SHORT[code] ? c(SHORT[code]) : ""}` : "—");
  const link = (code: number) => `?${new URLSearchParams({ metric: metric.code, region: region?.slug ?? "all", ...(status && { status }), d: String(code) })}#profile`;
  const rows = region ? data : data.slice(0, 50);
  return (
    <>
      <Head title={c("gaps")}>{c("gapsLead")}</Head>
      <form className="filters">
        <label className="field">{t("what")}<select name="metric" defaultValue={metric.code}>{metrics.map((m) => <option key={m.code} value={m.code}>{nm(m.name, lang)}</option>)}</select></label>
        <label className="field">{t("region")}<select name="region" defaultValue={region?.slug ?? "all"}><option value="all">{t("allRegions")}</option>{regions.map((r) => <option key={r.slug} value={r.slug}>{nm(r.name, lang)}</option>)}</select></label>
        <label className="field">{c("state")}<select name="status" defaultValue={status ?? ""}><option value="">{c("all")}</option>{STATUS.map((s) => <option key={s} value={s}>{c(s)}</option>)}</select></label>
        <button className="button">{t("show")}</button>
      </form>
      <p className="warn">{c("diagnostic")} {c("gapsNote")}</p>
      {picked && profile && (
        <Section id="profile" title={`${nm(picked.name, lang)}, ${regionName(picked.region)}`} note={`${c("peers")}: ${profile.data.peers.map((p) => name(p.code)).join(", ")}.`}>
          <div className="scroll"><table>
            <thead><tr><th>{t("what")}</th><th className="n">{t("year")}</th><th className="n">{t("value")}</th><th className="n">{c("benchmark")}</th><th className="n">{c("shortage")}</th><th>{c("state")}</th></tr></thead>
            <tbody>{profile.data.metrics.map((g) => { const m = metrics.find((x) => x.code === g.metric)!; return (
              <tr key={g.metric}><th scope="row">{nm(m.name, lang)}, {unit(m.unit, lang)}</th><td className="n">{g.year}</td><td className="n">{raw(g.value, lang)}</td><td className="n">{raw(g.benchmark, lang)}</td><td className="n">{lack(g.metric, g.shortage)}</td><td><Badge level={tone[g.status]}>{c(g.status)}</Badge></td></tr>
            ); })}</tbody></table></div>
        </Section>
      )}
      <Section title={`${nm(metric.name, lang)}, ${data[0]?.year ?? ""}`} note={<>{unit(metric.unit, lang)}. {t(metric.orientation === "P" ? "more" : "less")}. {!region && data.length > 50 && c("shownFirst")}</>}>
        {rows.length ? (
          <div className="scroll"><table>
            <thead><tr><th>{t("district")}</th>{!region && <th>{t("region")}</th>}<th className="n">{t("value")}</th><th className="n">{c("benchmark")}</th><th className="n">{c("shortage")}</th><th>{c("state")}</th></tr></thead>
            <tbody>{rows.map((g) => (
              <tr key={g.code} data-fresh={g.code === picked?.code}><th scope="row"><a href={link(g.code)}>{name(g.code)}</a></th>{!region && <td>{regionName(g.region)}</td>}<td className="n">{raw(g.value, lang)}</td><td className="n">{raw(g.benchmark, lang)}</td>
                <td className="n">{lack(metric.code, g.shortage)}</td><td><Badge level={tone[g.status]}>{c(g.status)}</Badge>{!g.reliable && <small> ({c("unreliable")})</small>}</td></tr>
            ))}</tbody></table></div>
        ) : <p className="empty">{t("noData")}</p>}
      </Section>
    </>
  );
}
