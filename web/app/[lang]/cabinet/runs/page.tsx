import { ActionForm, AutoRefresh } from "@/components/action";
import { Badge } from "@/components/cabinet";
import { Head, Section } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { closed, member, titledC, type RunRow, type RunStatus } from "@/lib/closed";
import { num, when } from "@/lib/format";
import { apostrophes } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("runs");
const tone: Record<RunStatus, "bad" | "mid" | "calm" | "good"> = { queued: "calm", running: "mid", succeeded: "calm", failed: "bad", published: "good", withdrawn: "mid" };
interface Signature { signer: string; signed_at: string; valid: boolean; provider: string }

export default async function Page(props: Props) {
  const { lang, t, c, q, can } = await member(props, "/runs", "runs.internal");
  const id = Number(q("id"));
  const [runs, versions, one] = await Promise.all([
    closed<RunRow[]>("/runs?limit=30"), api.methodology(), Number.isInteger(id) && id > 0 ? optional(closed<RunRow>(`/runs/${id}`)) : null,
  ]);
  const signature = one?.signature_id ? await optional(closed<Signature>(`/runs/${one.id}/signature`)) : null;
  const publishText = c(one?.methodology === versions.find((v) => v.is_current)?.version ? "publishText" : "publishOther");
  const password = <label className="field">{c("signPassword")}<input type="password" name="password" autoComplete="current-password" required /></label>;
  return (
    <>
      <Head title={c("runs")}>{c("runsLead")}</Head>
      {runs.some((r) => r.status === "queued" || r.status === "running") && <AutoRefresh />}
      {can("runs.create") && (
        <ActionForm lang={lang} path="/runs" submit={c("startRun")} done={c("started")}>
          <label className="field">{t("methodology")}<select name="methodology" defaultValue={versions.find((v) => v.is_current)?.version}>{versions.map((v) => <option key={v.version} value={v.version}>{v.version} {apostrophes(v.title)}</option>)}</select></label>
        </ActionForm>
      )}
      {one && (
        <Section title={`№${one.id}, ${t("methodologyV")} ${one.methodology}`} note={<Badge level={tone[one.status]}>{c(`s_${one.status}`)}</Badge>}>
          {one.error && <p className="warn" role="alert">{apostrophes(one.error)}</p>}
          <dl className="facts">
            <dt>{t("iti")}</dt><dd>{num(one.summary?.iti?.value, lang, 2)}</dd>
            <dt>{t("coverage")}</dt><dd>{one.summary?.indicators ? `${one.summary.indicators.included} / ${one.summary.indicators.total}` : "—"}</dd>
            <dt>{c("inputHash")}</dt><dd className="mono">{one.input_hash ?? "—"}</dd>
            {signature && <><dt>{c("signature")}</dt><dd>{c(signature.valid ? "valid" : "invalid")}. {c("signedBy")}: {signature.signer}, {when(signature.signed_at)}. {signature.provider.includes("mock") && c("mockSign")}</dd></>}
          </dl>
          {one.stages && <details className="more"><summary>{c("stages")}</summary><ol className="steps">{one.stages.map((s) => <li key={s.stage}><span lang="uz">{apostrophes(s.name)}</span>: {s.status === "done" ? "✓" : s.status} {s.message && <span lang="uz">{apostrophes(s.message)}</span>}</li>)}</ol></details>}
          {can("runs.publish") && one.status === "succeeded" && (
            <div><h3>{c("publish")}</h3><p className="note">{publishText} {c("mockSign")}</p>
              <ActionForm lang={lang} path={`/runs/${one.id}/publish`} affectsPublic submit={c("publish")} confirm={`${c("publish")}? ${publishText}`}>{password}</ActionForm></div>
          )}
          {can("runs.publish") && one.status === "published" && (
            <details className="more"><summary>{c("withdraw")}</summary><p className="warn">{c("withdrawText")}</p>
              <ActionForm lang={lang} path={`/runs/${one.id}/withdraw`} affectsPublic submit={c("withdraw")} confirm={`${c("withdraw")}? ${c("withdrawText")}`} danger>
                <label className="field wide">{t("reason")}<input name="reason" required minLength={10} /></label>{password}</ActionForm></details>
          )}
        </Section>
      )}
      <Section title={c("runs")}>
        <div className="scroll"><table>
          <thead><tr><th>№</th><th>{t("methodology")}</th><th>{c("state")}</th><th className="n">ITI</th><th className="n">{t("indicators")}</th><th>{c("when")}</th></tr></thead>
          <tbody>{runs.map((r) => <tr key={r.id} data-fresh={r.id === one?.id}><th scope="row"><a href={`?id=${r.id}`}>{r.id}</a></th><td>{r.methodology}</td><td><Badge level={tone[r.status]}>{c(`s_${r.status}`)}</Badge></td><td className="n">{num(r.summary?.iti?.value, lang, 2)}</td><td className="n">{r.summary?.indicators?.included ?? "—"}</td><td>{when(r.created_at)}</td></tr>)}</tbody>
        </table></div>
      </Section>
    </>
  );
}
