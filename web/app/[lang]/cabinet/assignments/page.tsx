import Link from "next/link";
import { notFound } from "next/navigation";
import { ActionForm } from "@/components/action";
import { Badge } from "@/components/cabinet";
import { docName, DocSummary, Due, executors, kindName, Positions, TaskCard } from "@/components/legal";
import { Opened } from "@/components/opened";
import { Head, Section } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { closed, member, titledC, type Assignment, type AssignmentDoc, type Notices } from "@/lib/closed";
import { when } from "@/lib/format";
import { apostrophes, nm } from "@/lib/i18n";
import { day, timing, today } from "@/lib/legal";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("assignments");
const TIMES = ["open", "soon", "past", "all"] as const;

export default async function Page(props: Props) {
  const m = await member(props, "/assignments", "assignments.ack");
  const { lang, t, c, user, q } = m;
  const [directions, regions] = await Promise.all([api.directions(), api.regions()]);
  const ctx = { lang, t, c, now: today(), directions, regions };
  const base = `/${lang}/cabinet/assignments`;

  if (/^\d{1,9}$/.test(q("id"))) {
    const doc = await optional(closed<AssignmentDoc>(`/assignments/${q("id")}`));
    if (!doc) notFound();
    const own = doc.tasks.filter((x) => x.own);
    const rest = doc.tasks.filter((x) => !x.own);
    return (
      <>
        <Opened lang={lang} id={doc.id} />
        <Head title={docName(doc, c)}>{apostrophes(doc.title)}</Head>
        <p><Link href={base}>{c("toList")}</Link></p>
        <DocSummary doc={doc} total={doc.total_tasks} tasks={doc.tasks} personal ctx={ctx} />
        <Section title={c("acquaint")}>
          {doc.acked_at ? <p><Badge level="good">{c("ackDone")}</Badge> {when(doc.acked_at)}{doc.signed && `, ${c("signedMock")}`}</p> : (
            <ActionForm lang={lang} path={`/assignments/${doc.id}/ack`} submit={c("ack")} done={c("ackDone")}>
              <p className="note" style={{ flexBasis: "100%" }}>{c(user.role === "regional" ? "ackSign" : "ackPlain")}</p>
              {user.role === "regional" && <label className="field">{c("signPassword")}<input name="password" type="password" autoComplete="current-password" required /></label>}
            </ActionForm>
          )}
        </Section>
        <Positions rows={doc.positions} ctx={ctx} />
        {own.length > 0 && <Section title={`${c("ownTasks")}: ${own.length}`}><div className="tasks">{own.map((x) => <TaskCard key={x.id} task={x} doc={doc} ctx={ctx} />)}</div></Section>}
        {rest.length > 0 && <Section title={`${c("otherTasks")}: ${rest.length}`} note={c("otherTasksNote")}><div className="tasks">{rest.map((x) => <TaskCard key={x.id} task={x} doc={doc} ctx={ctx} />)}</div></Section>}
      </>
    );
  }

  const [all, notices] = await Promise.all([closed<Assignment[]>("/assignments"), closed<Notices>("/notices")]);
  const docs = [...new Map(all.map((x) => [x.document.id, x])).values()];
  const unread = docs.filter((x) => !x.acked_at).sort((a, b) => b.document.adopted.localeCompare(a.document.adopted));
  const anyOwn = all.some((x) => x.own);
  const scope = q("scope") === "all" || (!anyOwn && q("scope") !== "own") ? "all" : "own";
  const time = TIMES.find((x) => x === q("time")) ?? "open";
  const inScope = all.filter((x) => scope === "all" || x.own);
  const rows = inScope.filter((x) => {
    const at = timing(x.deadline, ctx.now);
    return (time === "all" || (time === "open" ? at !== "past" : at === time)) && (!q("d") || x.direction === q("d"));
  }).sort((a, b) => (time === "past" ? -1 : 1) * (a.deadline ?? "9").localeCompare(b.deadline ?? "9"));
  const soon = inScope.filter((x) => timing(x.deadline, ctx.now) === "soon").length;
  const fresh = notices.items.filter((n) => !n.read);
  return (
    <>
      <Head title={c("assignments")}>{c(user.role === "regional" ? "assignLeadRegion" : "assignLeadAgency")}</Head>
      {!all.length && <p className="empty">{c("noAssignments")}</p>}
      {all.length > 0 && <section className="section"><dl className="stats" style={{ border: 0, padding: 0 }}>
        <div><dt>{c("notAcquainted")}</dt><dd>{unread.length} / {docs.length}</dd></div>
        <div><dt>{c(scope === "own" ? "ownTasks" : "tasks")}</dt><dd>{inScope.length}</dd></div>
        <div><dt>{c("within30")}</dt><dd>{soon}</dd></div>
      </dl></section>}
      {fresh.length > 0 && (
        <Section title={`${c("notices")}: ${notices.unread}`}>
          <ul className="list">{fresh.slice(0, 6).map((n) => (
            <li key={n.id}><span><b>{c(`n_${n.kind}`)}.</b> <Link href={`${base}?id=${n.document}`}>{docName(n, c)}</Link>{n.clause && `, ${c("clause").replace("{n}", n.clause)}, ${day(n.deadline)}`}</span><span className="quiet nowrap">{when(n.created_at)}</span></li>
          ))}</ul>
          <ActionForm lang={lang} path="/notices/read" submit={c("markRead")} />
        </Section>
      )}
      {unread.length > 0 && (
        <Section title={`${c("notAcquainted")}: ${unread.length}`}>
          <ul className="list">{unread.slice(0, 6).map((x) => (
            <li key={x.document.id}><span><Link href={`${base}?id=${x.document.id}`}>{docName(x.document, c)}</Link>, {day(x.document.adopted)}<span className="doc-title" lang="uz">{apostrophes(x.document.title)}</span></span>
              <span className="quiet doc-side">{kindName(x.document, c)}</span></li>
          ))}</ul>
          {unread.length > 6 && <details className="more"><summary>{c("all")}: {unread.length}</summary><ul className="list">{unread.slice(6).map((x) => (
            <li key={x.document.id}><span><Link href={`${base}?id=${x.document.id}`}>{docName(x.document, c)}</Link>, {day(x.document.adopted)}<span className="doc-title" lang="uz">{apostrophes(x.document.title)}</span></span></li>
          ))}</ul></details>}
        </Section>
      )}
      {all.length > 0 && (
        <Section title={c("tasks")} note={c("noExecution")}>
          <form className="filters">
            {user.role === "regional" && <label className="field">{c("whose")}<select name="scope" key={scope} defaultValue={scope}><option value="own">{c("ownTasks")}</option><option value="all">{c("wholeRegionTasks")}</option></select></label>}
            <label className="field">{c("deadline")}<select name="time" key={time} defaultValue={time}>{TIMES.map((x) => <option key={x} value={x}>{c(`time_${x}`)}</option>)}</select></label>
            <label className="field">{c("direction")}<select name="d" key={q("d")} defaultValue={q("d")}><option value="">{c("all")}</option>{directions.filter((d) => all.some((x) => x.direction === d.code)).map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</select></label>
            <button className="button">{t("show")}</button>
          </form>
          {rows.length ? <div className="scroll"><table>
            <thead><tr><th>{c("deadline")}</th><th>{c("task")}</th><th>{c("executor")}</th><th>{c("document")}</th></tr></thead>
            <tbody>{rows.map((x) => (
              <tr key={x.id}><td><Due task={x} now={ctx.now} c={c} /></td><th scope="row" className="clip" lang="uz"><span>{apostrophes(x.text)}</span></th><td>{executors(x, true, lang)}</td>
                <td><Link href={`${base}?id=${x.document.id}#t${x.id}`}><span className="nowrap">{docName(x.document, c)}</span>, <span className="nowrap">{c("clause").replace("{n}", x.clause)}</span></Link></td></tr>
            ))}</tbody></table></div> : <p className="empty">{c("noneFound")}</p>}
        </Section>
      )}
    </>
  );
}
