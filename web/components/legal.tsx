import Link from "next/link";
import type { ReactNode } from "react";
import type { Direction, Region } from "@/lib/api";
import type { C } from "@/lib/cabinet-text";
import { num } from "@/lib/format";
import { apostrophes, nm, type Lang, type T } from "@/lib/i18n";
import { day, lexUrl, summary, timing, type Doc, type Position, type RegionDoc, type Task } from "@/lib/legal";
import { Badge } from "./cabinet";
import { Chip, Section } from "./ui";

export const docName = (d: { number: string }, c: C) => c("docNo").replace("{n}", d.number);
export const kindName = (d: Doc, c: C) => c(`k_${d.kind}`);

export function Due({ task, now, c }: { task: Pick<Task, "deadline" | "deadline_kind" | "deadline_text">; now: string; c: C }) {
  if (!task.deadline) return <>{task.deadline_kind === "recurring" ? apostrophes(task.deadline_text ?? "") : c("noDeadline")}</>;
  const at = timing(task.deadline, now);
  return at === "soon" || at === "past" ? <Badge level={at === "soon" ? "mid" : "calm"}>{day(task.deadline)}{at === "past" && `, ${c("passed")}`}</Badge> : <span className="nowrap">{day(task.deadline)}</span>;
}

export const executors = (t: Task, lead: boolean, lang: Lang) => t.executors.filter((e) => e.lead === lead).map((e) => nm(e.name, lang)).join(", ");

interface Ctx { lang: Lang; c: C; t: T; now: string; directions: Direction[]; regions: Region[] }
export const dirName = (x: Ctx, code: string) => nm(x.directions.find((d) => d.code === code)!.name, x.lang);
export const regionName = (x: Ctx, soato: number) => nm(x.regions.find((r) => r.soato === soato)!.name, x.lang);

export function TaskCard({ task, doc, ctx, children }: { task: Task; doc: Doc; ctx: Ctx; children?: ReactNode }) {
  const { lang, c, t, now } = ctx;
  const co = executors(task, false, lang);
  return (
    <article className="task" id={`t${task.id}`} data-off={task.active === false || undefined}>
      <header><h3>{c("clause").replace("{n}", task.clause)}</h3>
        {task.own && <Badge level="good">{c("ownTask")}</Badge>}{task.active === false && <Badge level="calm">{c("notTask")}</Badge>}{task.edited && <Badge level="calm">{c("editedTask")}</Badge>}
        <a href={lexUrl(doc.lex_id, task.paragraph_lex_id)} target="_blank" rel="noreferrer">{c("inSource")}</a></header>
      <div lang="uz">{task.context && <p className="context">{apostrophes(task.context)}</p>}<p>{apostrophes(task.text)}</p>
        {task.details.length > 0 && <details className="more"><summary>{c("subclauses")}: {task.details.length}</summary><ul>{task.details.map((d, i) => <li key={i}>{apostrophes(d)}</li>)}</ul></details>}</div>
      <dl className="facts">
        <dt>{c("deadline")}</dt><dd><Due task={task} now={now} c={c} />{task.deadline && task.deadline_text && <span className="quiet" lang="uz"> «{apostrophes(task.deadline_text)}»</span>}</dd>
        <dt>{c("executor")}</dt><dd>{executors(task, true, lang) || "—"}</dd>
        {co && <><dt>{c("coExecutor")}</dt><dd>{co}</dd></>}
        {task.funding && <><dt>{c("funding")}</dt><dd lang="uz">{apostrophes(task.funding)}</dd></>}
        {task.direction && <><dt>{c("direction")}</dt><dd>{dirName(ctx, task.direction)}</dd></>}
        <dt>{t("region")}</dt><dd>{task.all_regions ? t("allRegions") : task.regions.map((r) => regionName(ctx, r)).join(", ") || c("republic")}</dd>
      </dl>
      {children}
    </article>
  );
}

export function DocSummary({ doc, total, tasks, personal, ctx }: { doc: Doc; total: number; tasks: Task[]; personal: boolean; ctx: Ctx }) {
  const lines = summary(ctx.lang, { doc, total, tasks, personal, now: ctx.now, names: { direction: (d) => dirName(ctx, d), region: (r) => regionName(ctx, r) } });
  return (
    <Section title={ctx.c("brief")} note={<>{ctx.c("briefNote")} <a href={lexUrl(doc.lex_id)} target="_blank" rel="noreferrer">{ctx.c("official")}</a></>}>
      <ul className="brief">{lines.map((l) => <li key={l}>{l}</li>)}</ul>
    </Section>
  );
}

export function Positions({ rows, ctx }: { rows: Position[]; ctx: Ctx }) {
  if (!rows.length) return null;
  const { c, t, lang } = ctx;
  const many = new Set(rows.map((r) => r.region)).size > 1;
  return (
    <Section title={`${c("inIndex")}, ${rows[0]!.year}`} note={c("inIndexNote")}>
      <div className="scroll"><table>
        <thead><tr>{many && <th>{t("region")}</th>}<th>{t("directions")}</th><th>{t("rank")}</th><th className="n">{t("score")}</th></tr></thead>
        <tbody>{rows.map((r) => <tr key={`${r.region}${r.direction}`}>{many && <td>{regionName(ctx, r.region)}</td>}<th scope="row"><Link href={`/${lang}/directions/${r.direction}`}>{dirName(ctx, r.direction)}</Link></th>
          <td>{c("rankOf").replace("{r}", num(r.rank, lang, 0)).replace("{n}", num(r.of, lang, 0))}</td><td className="n"><Chip v={r.score} lang={lang} /></td></tr>)}</tbody>
      </table></div>
    </Section>
  );
}

/** Hududning huquqiy konteksti: ochiq sahifalarda ham, kompasda ham bir xil ko'rinadi. */
export function RegionDocs({ docs, ctx }: { docs: RegionDoc[]; ctx: Ctx }) {
  const { c, lang } = ctx;
  if (!docs.length) return null;
  const item = (d: RegionDoc) => (
    <li key={d.id}><span><a href={lexUrl(d.lex_id)} target="_blank" rel="noreferrer">{docName(d, c)}</a>, {day(d.adopted)}<span className="doc-title" lang="uz">{apostrophes(d.title)}</span>
      <span className="quiet">{d.directions.map((x) => nm(ctx.directions.find((y) => y.code === x)!.name, lang)).join(", ")}</span></span>
      <span className="quiet doc-side">{c("tasksN")}: {d.tasks}{d.next_deadline && <><br />{c("nextDeadline")}: {day(d.next_deadline)}</>}</span></li>
  );
  return (
    <Section title={c("regionDocs")} note={c("regionDocsNote")}>
      <ul className="list">{docs.slice(0, 4).map(item)}</ul>
      {docs.length > 4 && <details className="more"><summary>{c("all")}: {docs.length}</summary><ul className="list">{docs.slice(4).map(item)}</ul></details>}
    </Section>
  );
}
