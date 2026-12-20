"use client";

import Link from "next/link";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { fromStore, lastQuery, numeric, sourceHref, STORE, toStore, type Answer, type Part, type Turn } from "@/lib/ask";
import { translator, type Lang, type T } from "@/lib/i18n";
import { send } from "@/lib/send";

const LIMIT = 500;
const FEW = 5;

const stamp = (at: number) => {
  const d = new Date(at), two = (n: number) => String(n).padStart(2, "0");
  return `${two(d.getDate())}.${two(d.getMonth() + 1)} ${two(d.getHours())}:${two(d.getMinutes())}`;
};

/** Suhbat: alohida sahifada ham, suzuvchi oynada ham shu ishlaydi. Tarix ikkalasi uchun umumiy. */
export function Chat({ lang, years, compact = false }: { lang: Lang; years: [number, number]; compact?: boolean }) {
  const t = translator(lang);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [chat, setChat] = useState("");
  const [past, setPast] = useState(false);
  const [left, setLeft] = useState<number>();
  const [text, setText] = useState("");
  const input = useRef<HTMLInputElement>(null);
  const seen = useRef<string>("");
  const busy = turns.some((x) => !x.answer && !x.error);
  const here = turns.filter((x) => x.chat === chat);
  const context = here.findLast((x) => x.answer && x.answer.query.topic !== "none");

  // Saqlangan tarix faqat brauzerda bor, shuning uchun sahifa ochilgach o'qiladi.
  useEffect(() => {
    let old: Turn[] = [];
    try { old = fromStore(localStorage.getItem(STORE)); } catch { /* saqlash o'chirilgan */ }
    setTurns(old);
    setChat(old.at(-1)?.chat ?? crypto.randomUUID());
    if (compact) input.current?.focus();
  }, [compact]);

  useEffect(() => {
    const at = here.at(-1);
    if (!at || past) return;
    const mark = `${at.id}${at.answer ? 1 : 0}`;
    if (seen.current === mark) return;
    seen.current = mark;
    document.getElementById(`turn-${at.id}`)?.scrollIntoView({ block: at.answer ? "start" : "nearest" });
  });

  function save(list: Turn[]) {
    try { localStorage.setItem(STORE, JSON.stringify(toStore(list))); } catch { /* joy yo'q yoki o'chirilgan */ }
  }

  async function put(raw: string) {
    const question = raw.trim();
    if (!question || busy || !chat) return;
    const turn: Turn = { id: crypto.randomUUID(), chat, at: Date.now(), question };
    setText("");
    setPast(false);
    setTurns((all) => [...all, turn]);
    const previous = lastQuery(here.map((x) => x.answer));
    const res = await send(lang, "POST", "/ask", { question, lang, ...(previous ? { previous } : {}) });
    if (res.ok) setLeft(res.left);
    const done: Turn = { ...turn, ...(res.ok ? { answer: res.data as Answer } : { error: res.message }) };
    setTurns((all) => {
      const next = all.map((x) => (x.id === turn.id ? done : x));
      save(next);
      return next;
    });
  }

  function fresh() {
    setChat(crypto.randomUUID());
    setPast(false);
    input.current?.focus();
  }

  function show(x: Turn) {
    setChat(x.chat);
    setPast(false);
    seen.current = "";
    requestAnimationFrame(() => requestAnimationFrame(() => document.getElementById(`turn-${x.id}`)?.scrollIntoView({ block: "start" })));
  }

  const examples = [t("askExample1"), t("askExample2"), t("askExample7"), t("askExample3"), t("askExample5"), t("askExample6")];
  const history = toStore(turns).reverse();
  return (
    <section className="section chat" data-compact={compact || undefined}>
      <div className="chat-tools">
        <button type="button" aria-pressed={past} onClick={() => setPast(!past)}>{t("askHistory")}{history.length > 0 && ` (${history.length})`}</button>
        <button type="button" onClick={fresh} disabled={busy || !here.length}>{t("askNew")}</button>
      </div>
      <div className="chat-body">
        {past ? (
          history.length === 0 ? <p className="note">{t("askNoHistory")}</p> : (
            <>
              <ul className="history">{history.map((x) => (
                <li key={x.id}><button type="button" onClick={() => show(x)}>{x.question}<time dateTime={new Date(x.at).toISOString()}>{stamp(x.at)}</time></button></li>
              ))}</ul>
              <button type="button" className="clear" onClick={() => { setTurns([]); save([]); fresh(); }}>{t("askClear")}</button>
            </>
          )
        ) : (
          <>
            {here.length === 0 && <div><h2>{t("askExamples")}</h2><Examples list={compact ? examples.slice(0, 4) : examples} put={put} /></div>}
            <ol className="turns" aria-live="polite" aria-busy={busy}>
              {here.map((x) => (
                <li key={x.id} id={`turn-${x.id}`}>
                  <p className="question"><span className="sr">{t("yourQuestion")}: </span>{x.question}</p>
                  {x.answer ? <Reply a={x.answer} lang={lang} t={t} put={put} /> : x.error
                    ? <p className="warn" role="alert">{x.error}</p> : <p className="note thinking"><i /><i /><i />{t("askWait")}</p>}
                </li>
              ))}
            </ol>
          </>
        )}
      </div>
      <form onSubmit={(e: FormEvent) => { e.preventDefault(); void put(text); }}>
        {context && !past && <p className="context"><span>{t("askContext")}: {context.question}</span>
          <button type="button" onClick={fresh} aria-label={t("askNew")} title={t("askNew")}>×</button></p>}
        <label className="field"><span className={compact ? "sr" : undefined}>{t("askLabel")}</span>
          <input ref={input} name="question" value={text} maxLength={LIMIT} autoComplete="off" onChange={(e) => setText(e.target.value)} placeholder={context ? t("askMore") : examples[1]} />
        </label>
        <button className="button solid" disabled={busy || !text.trim()}>{t("askSend")}</button>
      </form>
      <p className="note">
        {left !== undefined && left <= FEW && <b>{t("askLeft").replace("{n}", String(left))} </b>}
        {text.length > LIMIT - 100 && <b>{text.length}/{LIMIT} </b>}
        {t(compact ? "askScopeShort" : "askScope").replace("{years}", years.join("–"))}
      </p>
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
