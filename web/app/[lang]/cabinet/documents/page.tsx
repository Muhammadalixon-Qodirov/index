import Link from "next/link";
import { notFound } from "next/navigation";
import { ActionForm, AutoRefresh } from "@/components/action";
import { Badge } from "@/components/cabinet";
import { docName, DocSummary, kindName, Positions, TaskCard } from "@/components/legal";
import { Head, Section } from "@/components/ui";
import { api, optional } from "@/lib/api";
import { closed, member, titledC, type DocRow, type DocState, type ExecutorRow, type ReviewDoc } from "@/lib/closed";
import { when } from "@/lib/format";
import { apostrophes, nm } from "@/lib/i18n";
import { day, today, type DocStatus, type Task } from "@/lib/legal";
import type { Props } from "@/lib/page";

export const generateMetadata = titledC("documents");
const STATUSES: DocStatus[] = ["new", "no_text", "sent", "irrelevant"];
const LEVEL = { new: "mid", no_text: "calm", sent: "good", irrelevant: "calm" } as const;

export default async function Page(props: Props) {
  const { lang, t, c, q } = await member(props, "/documents", "assignments.manage");
  const [directions, regions] = await Promise.all([api.directions(), api.regions()]);
  const ctx = { lang, t, c, now: today(), directions, regions };
  const base = `/${lang}/cabinet/documents`;

  if (/^\d{1,9}$/.test(q("id"))) {
    const doc = await optional(closed<ReviewDoc>(`/documents/${q("id")}`));
    if (!doc) notFound();
    const editing = doc.status === "new" ? doc.tasks.find((x) => String(x.id) === q("task")) : undefined;
    const known = editing ? await api.executors() : [];
    const active = doc.tasks.filter((x) => x.active);
    return (
      <>
        <Head title={docName(doc, c)}>{apostrophes(doc.title)}</Head>
        <p><Link href={`${base}?status=${doc.status}`}>{c("toList")}</Link></p>
        <DocSummary doc={doc} total={doc.total_tasks} tasks={active} personal={false} ctx={ctx} />
        <Section title={c("review")} note={c(`d_${doc.status}Note`)}>
          <p><Badge level={LEVEL[doc.status]}>{c(`d_${doc.status}`)}</Badge>{doc.revision > 1 && ` ${c("revision")}: ${doc.revision}.`}{doc.note && ` ${c("comment")}: ${apostrophes(doc.note)}`}{doc.decider && ` ${doc.decider}${doc.sent_at ? `, ${when(doc.sent_at)}` : ""}`}</p>
          {doc.status === "new" && active.length > 0 && <ActionForm lang={lang} path={`/documents/${doc.id}/send`} submit={`${c("sendDoc")}: ${active.length}`} confirm={c("sendConfirm")} done={c("sentDone")} affectsPublic />}
          {(doc.status === "new" || doc.status === "no_text") && <ActionForm lang={lang} path={`/documents/${doc.id}/dismiss`} submit={c("dismiss")} danger><label className="field wide">{t("reason")}<input name="reason" required maxLength={500} /></label></ActionForm>}
          {(doc.status === "sent" || doc.status === "irrelevant") && <ActionForm lang={lang} path={`/documents/${doc.id}/reopen`} submit={c("reopen")} confirm={doc.status === "sent" ? c("reopenConfirm") : undefined} affectsPublic />}
        </Section>
        {doc.status === "sent" && (
          <Section title={`${c("control")}: ${doc.control.filter((x) => x.acked_at).length} / ${doc.control.length}`} note={c("controlNote")}>
            {doc.control.length ? <div className="scroll"><table>
              <thead><tr><th>{c("who")}</th><th>{c("org")}, {t("region").toLowerCase()}</th><th className="n">{c("tasks")}</th><th>{c("opened")}</th><th>{c("acquaint")}</th></tr></thead>
              <tbody>{doc.control.map((x, i) => (
                <tr key={i}><th scope="row">{x.user}</th><td>{x.org ?? (x.region && nm(regions.find((r) => r.soato === x.region)!.name, lang)) ?? "—"}</td><td className="n">{x.tasks}</td><td>{when(x.opened_at)}</td>
                  <td>{x.acked_at ? <><Badge level="good">{c("ackDone")}</Badge> {when(x.acked_at)}{x.signed && `, ${c("signedMock")}`}</> : <Badge level={x.opened_at ? "mid" : "bad"}>{c(x.opened_at ? "openedOnly" : "notOpened")}</Badge>}</td></tr>
              ))}</tbody></table></div> : <p className="empty">{c("noRecipients")}</p>}
          </Section>
        )}
        <Positions rows={doc.positions} ctx={ctx} />
        <Section title={`${c("tasks")}: ${active.length}`} note={doc.status === "new" ? c("checkTasks") : undefined}>
          {!doc.tasks.length && <p className="empty">{c("noTasks")}</p>}
          <div className="tasks">{doc.tasks.map((x) => (
            <TaskCard key={x.id} task={x} doc={doc} ctx={ctx}>
              {doc.status === "new" && (x === editing ? <TaskForm task={x} known={known} ctx={ctx} /> : <p><Link href={`${base}?id=${doc.id}&task=${x.id}#t${x.id}`} scroll={false}>{c("fix")}</Link></p>)}
            </TaskCard>
          ))}</div>
        </Section>
      </>
    );
  }

  const [docs, state] = await Promise.all([closed<DocRow[]>("/documents"), closed<DocState>("/documents/sync")]);
  const status = STATUSES.find((s) => s === q("status")) ?? "new";
  const rows = docs.filter((d) => d.status === status);
  return (
    <>
      <Head title={c("documents")}>{c("documentsLead")}</Head>
      <Section title={c("lexCheck")} note={c("lexNote")}>
        {state.running && <AutoRefresh />}
        <p>{state.running ? c("lexRunning") : state.last ? <>{when(state.last.finished_at)}. {c("announced")}: {state.last.announced}, {c("added")}: {state.last.added}, {c("changedDocs")}: {state.last.changed}, {c("waiting")}: {state.last.waiting}, {c("failed")}: {state.last.failed}.{state.last.error && ` ${apostrophes(state.last.error)}`}</> : c("lexNever")}</p>
        <div className="filters">
          {!state.running && <ActionForm lang={lang} path="/documents/sync" submit={c("checkNow")} done={c("lexRunning")} />}
          <ActionForm lang={lang} path="/documents" submit={c("add")}><label className="field wide">{c("lexLink")}<input name="url" type="text" inputMode="url" required placeholder="https://lex.uz/uz/docs/-8263817" /></label></ActionForm>
        </div>
      </Section>
      <nav className="tabs" aria-label={c("state")}>{STATUSES.map((s) => <Link key={s} href={`${base}?status=${s}`} aria-current={s === status ? "page" : undefined}>{c(`d_${s}`)}: {docs.filter((d) => d.status === s).length}</Link>)}</nav>
      <Section title={c(`d_${status}`)} note={c(`d_${status}Note`)}>
        {rows.length ? <div className="scroll"><table>
          <thead><tr><th>{c("document")}</th><th>{c("adopted")}</th><th className="n">{c("tasks")}</th><th>{t("directions")}</th>{status === "sent" && <th>{c("acquainted")}</th>}{status === "irrelevant" && <th>{t("reason")}</th>}</tr></thead>
          <tbody>{rows.map((d) => (
            <tr key={d.id}><th scope="row"><Link href={`${base}?id=${d.id}`}>{docName(d, c)}</Link> <span className="quiet">{kindName(d, c)}</span><span className="doc-title" lang="uz">{apostrophes(d.title)}</span></th><td>{day(d.adopted)}</td><td className="n">{d.tasks}</td>
              <td>{d.directions.slice(0, 3).map((x) => nm(directions.find((y) => y.code === x)!.name, lang)).join(", ") || "—"}</td>
              {status === "sent" && <td><Badge level={d.recipients && d.acked === d.recipients ? "good" : "mid"}>{d.acked} / {d.recipients}</Badge></td>}{status === "irrelevant" && <td>{apostrophes(d.note ?? "—")}</td>}</tr>
          ))}</tbody></table></div> : <p className="empty">{c("noneFound")}</p>}
      </Section>
    </>
  );
}

/** Faqat ajratilgan ma'lumot tuzatiladi: hujjat matni o'zgarmaydi. */
function TaskForm({ task, known, ctx }: { task: Task; known: ExecutorRow[]; ctx: Parameters<typeof TaskCard>[0]["ctx"] }) {
  const { lang, t, c } = ctx;
  const group = (lead: boolean, name: string, title: string) => (
    <fieldset><legend>{title}</legend><div className="picks">
      {task.executors.filter((e) => e.lead === lead && e.code).map((e) => <label key={e.code}><input type="checkbox" name={name} data-list value={e.code!} defaultChecked />{nm(e.name, lang)}</label>)}
      {[0, 1].map((i) => <select key={i} name={name} data-list aria-label={`${title}: ${c("addOne")}`} defaultValue=""><option value="">{c("addOne")}</option>{known.map((e) => <option key={e.code} value={e.code}>{nm(e.name, lang)}</option>)}</select>)}
    </div></fieldset>
  );
  return (
    <ActionForm key={JSON.stringify(task)} lang={lang} path={`/tasks/${task.id}`} method="PATCH" submit={c("save")} className="stack">
      <div className="picks"><label><input type="checkbox" name="active" defaultChecked={task.active} />{c("isTask")}</label></div>
      {group(true, "lead", c("executor"))}{group(false, "co", c("coExecutor"))}
      <div className="filters"><label className="field">{c("deadline")}<input type="date" name="deadline" defaultValue={task.deadline ?? ""} /></label>
        <label className="field">{c("direction")}<select name="direction" defaultValue={task.direction ?? ""}><option value="">—</option>{ctx.directions.map((d) => <option key={d.code} value={d.code}>{nm(d.name, lang)}</option>)}</select></label></div>
      <fieldset><legend>{t("regions")}</legend><div className="picks">
        <label><input type="checkbox" name="all_regions" defaultChecked={task.all_regions} />{t("allRegions")}</label>
        {ctx.regions.map((r) => <label key={r.soato}><input type="checkbox" name="regions" data-list data-type="number" value={r.soato} defaultChecked={task.regions.includes(r.soato)} />{nm(r.name, lang)}</label>)}
      </div></fieldset>
    </ActionForm>
  );
}
