"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { lastQuery, numeric, sourceHref, type Answer, type Part } from "@/lib/ask";
import { translator, type Lang, type T } from "@/lib/i18n";
import { send } from "@/lib/send";

interface Turn { id: number; question: string; answer?: Answer; error?: string }

const LIMIT = 500;

export function Chat({ lang, years }: { lang: Lang; years: [number, number] }) {
  const t = translator(lang);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [text, setText] = useState("");
  const busy = turns.some((x) => !x.answer && !x.error);
  const last = useRef<HTMLLIElement>(null);

  useEffect(() => {
    if (turns.length) last.current?.scrollIntoView({ block: "nearest" });
  }, [turns]);

  async function put(raw: string) {
    const question = raw.trim();
    if (!question || busy) return;
    const id = turns.length;
    setText("");
    setTurns((all) => [...all, { id, question }]);
    const previous = lastQuery(turns.map((x) => x.answer));
    const res = await send(lang, "POST", "/ask", { question, lang, ...(previous ? { previous } : {}) });
    setTurns((all) => all.map((x) => (x.id === id ? { ...x, ...(res.ok ? { answer: res.data as Answer } : { error: res.message }) } : x)));
  }

  const examples = [t("askExample1"), t("askExample2"), t("askExample3"), t("askExample4"), t("askExample5"), t("askExample6")];
  return (
    <section className="section chat">
      {turns.length === 0 && (
        <div><h2>{t("askExamples")}</h2><Examples list={examples} put={put} /></div>
      )}
      <ol className="turns" aria-live="polite" aria-busy={busy}>
        {turns.map((x, i) => (
          <li key={x.id} ref={i === turns.length - 1 ? last : undefined}>
            <p className="question"><span className="sr">{t("yourQuestion")}: </span>{x.question}</p>
            {x.answer ? <Reply a={x.answer} lang={lang} t={t} put={put} /> : x.error
              ? <p className="warn" role="alert">{x.error}</p> : <p className="note thinking"><i /><i /><i />{t("askWait")}</p>}
          </li>
        ))}
      </ol>
      <form onSubmit={(e: FormEvent) => { e.preventDefault(); void put(text); }}>
        <label className="field">{t("askLabel")}
          <input name="question" value={text} maxLength={LIMIT} autoComplete="off" onChange={(e) => setText(e.target.value)} placeholder={examples[1]} />
        </label>
        <button className="button solid" disabled={busy || !text.trim()}>{t("askSend")}</button>
      </form>
      <p className="note">{t("askScope").replace("{years}", years.join("–"))}</p>
    </section>
  );
}

const Examples = ({ list, put }: { list: string[]; put: (q: string) => void }) => (
  <ul className="examples">{list.map((q) => <li key={q}><button type="button" onClick={() => put(q)}>{q}</button></li>)}</ul>
);

function Reply({ a, lang, t, put }: { a: Answer; lang: Lang; t: T; put: (q: string) => void }) {
  // Hujjat manbasi bandning o'zi yonida turadi.
  const based = a.sources.filter((s) => s.kind !== "document");
  return (
    <div className="reply" data-status={a.status}>
      {a.summary && <p className="summary">{a.summary}</p>}
      {a.parts ? <ol className="parts">{a.parts.map((p, i) => <li key={i}><Body p={p} t={t} /></li>)}</ol> : <Body p={a} t={t} />}
      {a.status === "forbidden" && <p><Link href={`/${lang}/login`} prefetch={false}>{t("askLogin")}</Link></p>}
      {based.length > 0 && (
        <p className="based"><span>{t("askBased")}:</span> {based.map((s) => {
          const to = sourceHref(lang, s.href);
          return to ? <Link key={s.label} href={to.href} prefetch={false}>{s.label}</Link> : <span key={s.label}>{s.label}</span>;
        })}</p>
      )}
      {a.by === "model" && <p className="note">{t(a.summary ? "askSummary" : "askByModel")}</p>}
      {a.suggest && <><p className="note">{t("askTry")}</p><Examples list={a.suggest} put={put} /></>}
    </div>
  );
}

const Body = ({ p, t }: { p: Part; t: T }) => (
  <>
    {p.text.map((x) => <p key={x}>{x}</p>)}
    {p.table && (
      <div className="scroll"><table>
        <thead><tr>{p.table.columns.map((c, i) => <th key={c} scope="col" className={numeric(p.table!.rows, i) ? "n" : undefined}>{c}</th>)}</tr></thead>
        <tbody>{p.table.rows.map((r) => <tr key={r.join("|")}>{r.map((v, i) => <td key={i} className={numeric(p.table!.rows, i) ? "n" : undefined}>{v}</td>)}</tr>)}</tbody>
      </table></div>
    )}
    {p.quotes?.map((q) => (
      <figure key={q.href}>
        <blockquote lang="uz">{q.text}</blockquote>
        <figcaption><a href={q.href} target="_blank" rel="noreferrer">№ {q.document}{q.clause && `, ${q.clause}`}</a> <span lang="uz">{q.title}</span>
          {q.deadline && <b>{t("askDeadline")}: {q.deadline.split("-").reverse().join(".")}</b>}</figcaption>
      </figure>
    ))}
  </>
);
