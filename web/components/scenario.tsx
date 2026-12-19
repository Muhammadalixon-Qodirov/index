"use client";

import { useEffect, useMemo, useState } from "react";
import { cabinetText } from "@/lib/cabinet-text";
import type { Compass, Instrument, Mix } from "@/lib/closed";
import { num, signed } from "@/lib/format";
import { translator, type Lang } from "@/lib/i18n";
import { send } from "@/lib/send";

const KEYS: Instrument[] = ["D", "B", "N", "I"];
const SLOT = { D: 1, B: 2, N: 3, I: 4 } as const;
type Table = Record<string, Mix>;
interface Change { id: number; indicator: string; region: string; percent: string }
interface Side { hithi: number | null; rank: number; cluster: string; mix: Mix }
interface Result {
  year: number;
  iti: { base: { value: number; level: string }; scenario: { value: number; level: string } };
  regions: { soato: number; base: Side; scenario: Side }[];
}
interface Props {
  lang: Lang; compass: Compass; home: number | null;
  regions: { id: number; name: string }[]; directions: { code: string; name: string }[]; indicators: { code: string; name: string }[];
}

const vec = (m: Mix) => KEYS.map((k) => m[k]);
/** Faqat o'zgargan qatorlar yuboriladi, qolgani siklning o'zidan olinadi. */
const changed = (now: Table, was: Table) =>
  Object.fromEntries(Object.entries(now).filter(([k, m]) => KEYS.some((x) => Math.abs(m[x] - was[k]![x]) > 1e-9)).map(([k, m]) => [k, vec(m)]));

export function Scenario({ lang, compass, home, regions, directions, indicators }: Props) {
  const c = cabinetText(lang);
  const t = translator(lang);
  const blank = (id: number): Change => ({ id, indicator: "", region: home ? String(home) : "", percent: "10" });
  const [changes, setChanges] = useState<Change[]>(() => [blank(1)]);
  const [kappa, setKappa] = useState<Table>(compass.kappa);
  const [tau, setTau] = useState<Table>(compass.tau);
  const [base, setBase] = useState<Table>(compass.base);
  const [mins, setMins] = useState(compass.cluster_mins);
  const [dir, setDir] = useState(directions[0]!.code);
  const [result, setResult] = useState<Result | null>(null);
  const [state, setState] = useState<{ busy: boolean; error: string }>({ busy: true, error: "" });

  const body = useMemo(() => {
    const used = changes.filter((x) => x.indicator && x.percent.trim() !== "" && Number.isFinite(Number(x.percent)));
    return JSON.stringify({
      indicators: used.map((x) => ({ indicator: x.indicator, percent: Number(x.percent), ...(x.region && { region: Number(x.region) }) })),
      kappa: changed(kappa, compass.kappa), tau: changed(tau, compass.tau), base: changed(base, compass.base),
      cluster_mins: Object.fromEntries(Object.entries(mins).filter(([k, v]) => v !== compass.cluster_mins[k])),
    });
  }, [changes, kappa, tau, base, mins, compass]);

  useEffect(() => {
    const stop = new AbortController();
    const id = setTimeout(async () => {
      setState({ busy: true, error: "" });
      try {
        const res = await send(lang, "POST", "/scenario", JSON.parse(body), stop.signal);
        if (res.ok) setResult(res.data as Result);
        setState({ busy: false, error: res.ok ? "" : res.message });
      } catch { /* yangi so'rov eskisini bekor qildi */ }
    }, 300);
    return () => { clearTimeout(id); stop.abort(); };
  }, [body, lang]);

  async function download(format: "csv" | "xlsx") {
    const res = await fetch(`/api/v1/scenario?format=${format}`, { method: "POST", headers: { "Content-Type": "application/json" }, body }).catch(() => null);
    if (!res?.ok) return setState({ busy: false, error: c("offline") });
    const url = URL.createObjectURL(await res.blob());
    const a = Object.assign(document.createElement("a"), { href: url, download: `index-ssenariy-rasmiy-emas.${format}` });
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }
  const edit = (id: number, part: Partial<Change>) => setChanges((all) => all.map((x) => (x.id === id ? { ...x, ...part } : x)));
  const cell = (label: string, value: number, was: number, set: (v: number) => void, step = 0.05) => (
    <input type="number" step={step} aria-label={label} defaultValue={Number(value.toFixed(4))} className={Math.abs(value - was) > 1e-9 ? "changed" : undefined}
      onChange={(e) => { if (e.target.value !== "") set(Number(e.target.value)); }} />
  );
  const grid = (title: string, rows: [string, string][], now: Table, was: Table, set: (f: (t: Table) => Table) => void, scale = 1) => (
    <div className="scroll"><table className="coef">
      <thead><tr><th>{title}</th>{KEYS.map((k) => <th key={k} className="n">{c(k)}</th>)}</tr></thead>
      <tbody>{rows.map(([key, name]) => <tr key={key}><th scope="row">{name}</th>{KEYS.map((k) => (
        <td key={k} className="n">{cell(`${name}, ${c(k)}`, now[key]![k] * scale, was[key]![k] * scale, (v) => set((old) => ({ ...old, [key]: { ...old[key]!, [k]: v / scale } })), scale === 1 ? 0.05 : 1)}</td>
      ))}</tr>)}</tbody></table></div>
  );
  const [version, setVersion] = useState(0);
  const reset = () => {
    setChanges([blank(1)]); setKappa(compass.kappa); setTau(compass.tau); setBase(compass.base); setMins(compass.cluster_mins); setVersion((v) => v + 1);
  };
  const rows = [...(result?.regions ?? [])].sort((a, b) => a.scenario.rank - b.scenario.rank);
  const name = (id: number) => regions.find((r) => r.id === id)!.name;

  return (
    <>
      <section className="section">
        <h2>{c("changeIndicator")}</h2>
        <div>{changes.map((x) => (
          <div key={x.id} className="scenario-row">
            <label className="field wide">{t("indicators")}<select value={x.indicator} onChange={(e) => edit(x.id, { indicator: e.target.value })}><option value="">—</option>
              {directions.map((d) => <optgroup key={d.code} label={d.name}>{indicators.filter((i) => i.code.startsWith(d.code)).map((i) => <option key={i.code} value={i.code}>{i.code} {i.name}</option>)}</optgroup>)}</select></label>
            <label className="field">{t("region")}<select value={x.region} onChange={(e) => edit(x.id, { region: e.target.value })}><option value="">{t("allRegions")}</option>{regions.map((r) => <option key={r.id} value={r.id}>{r.name}</option>)}</select></label>
            <label className="field narrow">{c("byPercent")}<input type="number" step="1" min="-100" max="1000" value={x.percent} onChange={(e) => edit(x.id, { percent: e.target.value })} /></label>
            {changes.length > 1 && <button type="button" className="button" onClick={() => setChanges((all) => all.filter((y) => y.id !== x.id))}>{c("remove")}</button>}
          </div>
        ))}</div>
        <div className="filters">
          <button type="button" className="button" onClick={() => setChanges((all) => [...all, blank(Math.max(...all.map((x) => x.id)) + 1)])}>{c("addChange")}</button>
          <button type="button" className="button" onClick={reset}>{c("resetAll")}</button>
        </div>
        <details className="more"><summary>{c("coefficients")}</summary>
          <div className="stack" key={version}>
            {grid(c("kappa"), Object.keys(kappa).sort().map((k) => [k, k]), kappa, compass.kappa, setKappa)}
            {grid(c("tau"), [["T+", t("up")], ["T-", t("down")]], tau, compass.tau, setTau)}
            <label className="field">{t("directions")}<select value={dir} onChange={(e) => setDir(e.target.value)}>{directions.map((d) => <option key={d.code} value={d.code}>{d.name}</option>)}</select></label>
            <div key={dir}>{grid(c("baseShares"), [[dir, directions.find((d) => d.code === dir)!.name]], base, compass.base, setBase, 100)}</div>
            <div className="scroll"><table className="coef"><thead><tr><th>{c("mins")}</th>{Object.keys(mins).sort().map((k) => <th key={k} className="n">{k}</th>)}</tr></thead>
              <tbody><tr><th scope="row">≥</th>{Object.keys(mins).sort().map((k) => <td key={k} className="n">{cell(`${c("mins")}, ${k}`, mins[k]!, compass.cluster_mins[k]!, (v) => setMins((m) => ({ ...m, [k]: v })), 0.5)}</td>)}</tr></tbody></table></div>
          </div>
        </details>
      </section>
      <section className="section" aria-busy={state.busy}>
        <p className="official-no">{c("notOfficial")}</p>
        <p className="form-note" data-ok="false" role="alert">{state.error}</p>
        {result ? (
          <>
            <dl className="stats" style={{ border: 0, padding: 0 }}>
              <div><dt>{t("iti")}, {c("was").toLowerCase()}</dt><dd>{num(result.iti.base.value, lang, 2)}</dd></div>
              <div><dt>{t("iti")}, {c("becomes").toLowerCase()}</dt><dd>{num(result.iti.scenario.value, lang, 2)}<small>{signed(result.iti.scenario.value - result.iti.base.value, lang, 2)} {t("points")}</small></dd></div>
              <div><dt>{t("year")}</dt><dd>{result.year}</dd></div>
            </dl>
            <div className="scroll"><table>
              <thead><tr><th>{t("region")}</th><th className="n">HITHI, {c("was").toLowerCase()}</th><th className="n">{c("becomes")}</th><th className="n">{t("change")}</th><th className="n">{t("rank")}</th><th>{t("cluster")}</th><th>{KEYS.map((k) => c(k)).join(", ")}, %</th></tr></thead>
              <tbody>{rows.map(({ soato, base: a, scenario: b }) => {
                const diff = a.hithi != null && b.hithi != null ? b.hithi - a.hithi : null;
                return (
                  <tr key={soato} data-fresh={diff != null && Math.abs(diff) >= 0.005 || a.cluster !== b.cluster}><th scope="row">{name(soato)}</th><td className="n">{num(a.hithi, lang, 2)}</td><td className="n">{num(b.hithi, lang, 2)}</td><td className="n">{signed(diff, lang, 2)}</td>
                    <td className="n">{a.rank === b.rank ? b.rank : <>{a.rank} <span className="arrow">→</span> {b.rank}</>}</td><td>{a.cluster === b.cluster ? b.cluster : <>{a.cluster} <span className="arrow">→</span> {b.cluster}</>}</td>
                    <td><span className="mix" aria-hidden="true">{KEYS.map((k) => <i key={k} data-slot={SLOT[k]} style={{ flexGrow: b.mix[k] }} />)}</span><small>{KEYS.map((k) => num(b.mix[k] * 100, lang, 0)).join(" · ")}</small></td></tr>
                );
              })}</tbody></table></div>
            <p className="facts-inline">{c("exportAs")}: <button type="button" className="button" onClick={() => download("xlsx")}>XLSX</button> <button type="button" className="button" onClick={() => download("csv")}>CSV</button></p>
          </>
        ) : state.busy && <p className="empty">{c("calculating")}</p>}
      </section>
    </>
  );
}
