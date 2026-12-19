"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { cabinetText } from "@/lib/cabinet-text";
import { raw } from "@/lib/format";
import { apostrophes, translator, type Lang } from "@/lib/i18n";
import { send } from "@/lib/send";

export interface EntryRow { region: number; name: string; value: number | null; previous: number | null; doc_ref: string | null }
interface Finding { rule: string; severity: "info" | "warning" | "error" | "critical"; region: number | null; message: string }
interface Outcome { saved: boolean; findings: Finding[] | null }

/** Yozishdan oldin majburiy tekshiruv: kritik topilma bo'lsa, server hech narsa saqlamaydi. */
export function ManualEntry({ lang, indicator, year, rows, sources }: {
  lang: Lang; indicator: string; year: number; rows: EntryRow[]; sources: { code: string; name: string }[];
}) {
  const c = cabinetText(lang);
  const t = translator(lang);
  const router = useRouter();
  const form = useRef<HTMLFormElement>(null);
  const [busy, setBusy] = useState(false);
  const [checked, setChecked] = useState(false);
  const [note, setNote] = useState<{ ok: boolean; text: string; findings: Finding[] } | null>(null);

  async function submit(dry: boolean) {
    if (!form.current?.reportValidity()) return;
    const f = new FormData(form.current);
    const text = (k: string) => String(f.get(k) ?? "");
    const values = rows.filter((r) => text(`v${r.region}`) !== "").map((r) => ({ region: r.region, value: Number(text(`v${r.region}`)) }));
    if (!values.length) return setNote({ ok: false, text: c("fillOne"), findings: [] });
    setBusy(true);
    const res = await send(lang, "POST", "/ingest/manual", {
      indicator, year, source: text("source"), document: { title: text("title"), number: text("number"), date: text("date") }, values, dry_run: dry,
    });
    setBusy(false);
    if (!res.ok) return setNote({ ok: false, text: res.message || c("checkFail"), findings: [] });
    const out = res.data as Outcome;
    const findings = out.findings ?? [];
    const blocked = findings.some((x) => x.severity === "critical");
    setChecked(dry && !blocked);
    setNote({ ok: !blocked, text: c(out.saved ? "saved" : blocked ? "checkFail" : "checkOk"), findings });
    if (out.saved) { form.current?.reset(); router.refresh(); }
  }

  return (
    <form ref={form} className="stack" onChange={() => setChecked(false)} onSubmit={(e) => { e.preventDefault(); void submit(!checked); }}>
      <div className="scroll"><table className="coef">
        <thead><tr><th>{t("region")}</th><th className="n">{c("previousYear")}</th><th className="n">{c("currentValue")}</th><th className="n">{c("newValue")}</th></tr></thead>
        <tbody>{rows.map((r) => <tr key={r.region}><th scope="row">{r.name}</th><td className="n">{raw(r.previous, lang)}</td><td className="n" title={r.doc_ref ?? undefined}>{raw(r.value, lang)}</td>
          <td className="n"><input style={{ width: "9rem" }} type="number" step="any" name={`v${r.region}`} aria-label={`${r.name}: ${c("newValue")}`} /></td></tr>)}</tbody>
      </table></div>
      <div className="filters">
        <label className="field">{t("source")}<select name="source" required>{sources.map((s) => <option key={s.code} value={s.code}>{s.name}</option>)}</select></label>
        <label className="field wide">{c("docTitle")}<input name="title" required maxLength={500} /></label>
        <label className="field">{c("docNumber")}<input name="number" required maxLength={100} /></label>
        <label className="field">{c("docDate")}<input name="date" type="date" required /></label>
      </div>
      <div className="filters">
        <button type="button" className="button" disabled={busy} onClick={() => submit(true)}>{c("check")}</button>
        <button type="button" className="button solid" disabled={busy || !checked} onClick={() => submit(false)}>{c("save")}</button>
        <p className="form-note" data-ok={note?.ok} role="status">{note?.text}</p>
      </div>
      {note && note.findings.length > 0 && (
        <ul className="list">{note.findings.map((x, i) => <li key={i}><span><b>{c(x.severity)}</b>, {x.rule}: <span lang="uz">{apostrophes(x.message)}</span></span><span>{rows.find((r) => r.region === x.region)?.name}</span></li>)}</ul>
      )}
    </form>
  );
}
