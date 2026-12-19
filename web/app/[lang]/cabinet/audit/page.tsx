import { Badge } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import type { CKey } from "@/lib/cabinet-text";
import { closed, member, titledC, type AuditEvent } from "@/lib/closed";
import { num, when } from "@/lib/format";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("audit");
const GROUPS = ["auth", "user", "org", "run", "goalpost", "ingest", "siat", "quality", "api_key"];

export default async function Page(props: Props) {
  const { lang, t, c, q } = await member(props, "/audit", "audit.read");
  const action = GROUPS.find((a) => a === q("action")) ?? "";
  const before = Number(q("before"));
  const params = new URLSearchParams({ limit: "50", ...(action && { action }), ...(Number.isInteger(before) && before > 0 && { before: String(before) }) });
  const [events, chain] = await Promise.all([
    closed<AuditEvent[]>(`/admin/audit?${params}`), closed<{ checked: number; valid: boolean; broken_at?: number }>("/admin/audit/verify"),
  ]);
  return (
    <>
      <Head title={c("audit")}>{c("auditLead")}</Head>
      <p role="status"><Badge level={chain.valid ? "good" : "bad"}>{chain.valid ? `${c("chainOk")} ${num(chain.checked, lang, 0)}` : `${c("chainBad")} ${chain.broken_at ?? ""}`}</Badge></p>
      <form className="filters"><label className="field">{c("action")}<select name="action" defaultValue={action}><option value="">{c("all")}</option>{GROUPS.map((a) => <option key={a}>{a}</option>)}</select></label><button className="button">{t("show")}</button></form>
      <Section title={c("audit")}>
        {events.length ? <div className="scroll"><table>
          <thead><tr><th className="n">№</th><th>{c("when")}</th><th>{c("who")}</th><th>{c("action")}</th><th>{c("object")}</th><th>IP</th><th>{c("details")}</th></tr></thead>
          <tbody>{events.map((e) => <tr key={e.id}><td className="n">{e.id}</td><td>{when(e.at)}</td><td>{e.actor ? <>{e.actor.login} <small>({e.actor.role ? c(e.actor.role as CKey) : "—"})</small></> : c("system")}</td><td className="mono">{e.action}</td><td>{e.object_type} {e.object_id}</td><td className="mono">{e.ip ?? "—"}</td>
            <td>{e.details && Object.keys(e.details).length > 0 ? <details className="more"><summary>{c("open")}</summary><code>{JSON.stringify(e.details)}</code></details> : "—"}</td></tr>)}</tbody>
        </table></div> : <p className="empty">{t("noData")}</p>}
        {events.length === 50 && <p><a href={`?${new URLSearchParams({ action, before: String(events.at(-1)!.id) })}`}>{c("older")} →</a></p>}
      </Section>
    </>
  );
}
