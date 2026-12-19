import { ActionForm } from "@/components/action";
import { Head, Section } from "@/components/ui";
import { api } from "@/lib/api";
import { closed, member, titledC, type Goalpost } from "@/lib/closed";
import { raw, when } from "@/lib/format";
import { apostrophes, nm } from "@/lib/i18n";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("goalposts");

export default async function Page(props: Props) {
  const { lang, t, c, user, q, can } = await member(props, "/goalposts", "goalposts.propose");
  const [all, directions] = await Promise.all([closed<Goalpost[]>("/goalposts"), api.directions()]);
  const approved = all.filter((g) => g.status === "approved");
  const pending = all.filter((g) => g.status === "proposed");
  // Tizim import qilgan qiymatlar tarixga kirmaydi: ularda taklif qilgan odam yo'q.
  const decided = all.filter((g) => g.proposed_by && g.status !== "proposed").sort((a, b) => (b.decided_at ?? "").localeCompare(a.decided_at ?? ""));
  const x = approved.find((g) => g.indicator === q("indicator"));
  const pair = (g: { p5: number; p95: number } | null) => (g ? `${raw(g.p5, lang)} – ${raw(g.p95, lang)}` : "—");
  return (
    <>
      <Head title={c("goalposts")}>{c("goalpostsLead")}</Head>
      <Section title={`${c("pending")}: ${pending.length}`}>
        {!pending.length && <p className="empty">{c("noPending")}</p>}
        {pending.map((g) => (
          <div key={g.id} className="stack">
            <h3>{g.indicator} {nm(g.name, lang)}</h3>
            <dl className="facts"><dt>{c("currentGoal")}</dt><dd>{pair(g.current)}</dd><dt>{c("proposedGoal")}</dt><dd><b>{pair(g)}</b></dd><dt>{c("rationale")}</dt><dd>{g.rationale}</dd><dt>{c("who")}</dt><dd>{g.proposer}, {when(g.proposed_at)}</dd></dl>
            {g.proposed_by === user.id ? <p className="warn">{c("ownProposal")}</p> : can("goalposts.approve") && (
              <div className="filters">
                <ActionForm lang={lang} path={`/goalposts/${g.id}/approve`} submit={c("approve")} confirm={`${c("approve")}? ${g.indicator}: ${pair(g)}`} />
                <ActionForm lang={lang} path={`/goalposts/${g.id}/reject`} submit={c("reject")} danger><label className="field">{t("reason")}<input name="note" required /></label></ActionForm>
              </div>
            )}
          </div>
        ))}
      </Section>
      <Section title={c("propose")} note={c("nextRun")}>
        <form className="filters"><label className="field wide">{t("indicators")}<select name="indicator" defaultValue={x?.indicator ?? ""} required><option value="">—</option>
          {directions.map((d) => <optgroup key={d.code} label={nm(d.name, lang)}>{approved.filter((g) => g.indicator.startsWith(d.code)).map((g) => <option key={g.id} value={g.indicator}>{g.indicator} {nm(g.name, lang)}</option>)}</optgroup>)}</select></label>
          <button className="button">{t("show")}</button></form>
        {x && (
          <div className="stack"><p>{c("currentGoal")}: <b>{pair(x)}</b>, {t("methodologyV")} {x.methodology}</p>
            <ActionForm key={x.indicator} lang={lang} path="/goalposts" submit={c("sendProposal")}>
              <input type="hidden" name="methodology" value={x.methodology} /><input type="hidden" name="indicator" value={x.indicator} />
              <label className="field">P5<input type="number" step="any" name="p5" required /></label><label className="field">P95<input type="number" step="any" name="p95" required /></label>
              <label className="field wide">{c("rationale")}<textarea name="rationale" required minLength={10} /></label>
            </ActionForm></div>
        )}
      </Section>
      {decided.length > 0 && (
        <Section title={c("history")}>
          <div className="scroll"><table>
            <thead><tr><th>{t("indicators")}</th><th className="n">P5 – P95</th><th>{c("state")}</th><th>{c("proposedGoal")}</th><th>{c("who")}</th><th>{c("comment")}</th></tr></thead>
            <tbody>{decided.map((g) => <tr key={g.id}><th scope="row">{g.indicator}</th><td className="n">{pair(g)}</td><td>{c(`g_${g.status}`)}</td><td>{g.proposer}</td><td>{g.decider}, {when(g.decided_at)}</td><td>{apostrophes(g.decision_note ?? "—")}</td></tr>)}</tbody>
          </table></div>
        </Section>
      )}
    </>
  );
}
