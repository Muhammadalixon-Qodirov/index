import type { CSSProperties, ReactNode } from "react";
import type { Cluster } from "@/lib/api";
import { num, signed } from "@/lib/format";
import type { Lang, T } from "@/lib/i18n";
import { BINS, mean, spread, step } from "@/lib/scale";
import { L } from "./nav";

/** "Andijon viloyati" → "Andijon": grafik yorliqlari uchun. */
export const short = (name: string) =>
  // Toshkent shahri va Toshkent viloyati qisqa holda farqlanmay qoladi.
  /Toshkent|Ташкент|Tashkent/.test(name) ? name : name.replace(/ (viloyati|Respublikasi|область|Region)$/, "").replace(/^(Республика|Republic of) /, "");

export function Head({ title, children, action }: { title: string; children?: ReactNode; action?: ReactNode }) {
  return <header className="page-head"><div><h1>{title}</h1>{children && <p className="lead">{children}</p>}</div>{action}</header>;
}

export function Section({ title, note, children, id }: { title: string; note?: ReactNode; children: ReactNode; id?: string }) {
  return <section className="section" id={id}><h2>{title}</h2>{note && <p className="note">{note}</p>}{children}</section>;
}

/** Ball katagi: rang + son. Rang hech qachon yolg'iz ishlatilmaydi. */
export const Chip = ({ v, lang }: { v: number | null | undefined; lang: Lang }) =>
  <span className="chip" data-tone={step(v)}>{num(v, lang)}</span>;

export const Tier = ({ c, t }: { c: Cluster; t: T }) => <span className="tier" title={t(c)}><i data-tone={c} />{c}</span>;

export function Delta({ v, lang }: { v: number | null | undefined; lang: Lang }) {
  if (v == null) return <span className="delta">—</span>;
  const flat = Math.abs(v) < 0.05;
  return <span className="delta" data-dir={flat ? "flat" : v > 0 ? "up" : "down"}>{flat ? "" : v > 0 ? "▲ " : "▼ "}{signed(v, lang).replace(/^[+−]/, "")}</span>;
}

/** O'rtachadan farq: nol chizig'idan ikki tomonga. */
export function GapBar({ v, max }: { v: number; max: number }) {
  const w = Math.min(50, (Math.abs(v) / max) * 50);
  return <span className="gapbar" aria-hidden="true"><i data-dir={v < 0 ? "down" : "up"} style={v < 0 ? { right: "50%", width: `${w}%` } : { left: "50%", width: `${w}%` }} /></span>;
}

export function ScoreLegend({ t, lang }: { t: T; lang: Lang }) {
  const bounds = [0, ...BINS, 100];
  return (
    <div className="scale" role="img" aria-label={`${t("scale")}: 0–100`}>
      {bounds.slice(0, -1).map((b, i) => <span key={b}><i data-tone={i + 1} />{num(b, lang, 0)}</span>)}
      <span className="end">100</span>
    </div>
  );
}

/** Tenglik darajalari (TT): har biri qaysi qiymatdan boshlanadi. */
export const LEVELS = [["critical", 0], ["high", 30], ["medium", 45], ["low", 60], ["very_low", 75]] as const;

/** ITI qiymati beshta darajaning qaysi biriga tushganini ko'rsatadi. */
export function Levels({ value, level, t }: { value: number; level: (typeof LEVELS)[number][0]; t: T }) {
  return (
    <div className="levels">
      <strong>{t(level)}</strong>
      <div className="levels-track" aria-hidden="true">
        {LEVELS.map(([k, from], i) => <i key={k} title={t(k)} data-on={k === level} style={{ flexGrow: (LEVELS[i + 1]?.[1] ?? 100) - from }} />)}
        <b style={{ left: `${value}%` }} />
      </div>
      <div className="levels-ends" aria-hidden="true">{LEVELS.map(([k, from]) => <span key={k} style={{ left: `${from}%` }}>{from}</span>)}<span style={{ left: "100%" }}>100</span></div>
    </div>
  );
}

export function Spark({ values, label }: { values: (number | null)[]; label: string }) {
  const v = values.filter((x): x is number => x != null);
  if (v.length < 2) return null;
  const [lo, hi] = [Math.min(...v), Math.max(...v)];
  const pt = (x: number, i: number) => `${(2 + (i / (values.length - 1)) * 96).toFixed(1)} ${(26 - ((x - lo) / (hi - lo || 1)) * 22).toFixed(1)}`;
  let d = "";
  values.forEach((x, i) => { if (x != null) d += `${i > 0 && values[i - 1] != null ? "L" : "M"}${pt(x, i)}`; });
  return <svg className="spark" viewBox="0 0 100 30" preserveAspectRatio="none" role="img" aria-label={label}><path d={d} /></svg>;
}

export interface Mark { id: number; name: string; value: number; href: string; tone: Cluster }

/**
 * Hududlar orasidagi masofa: 14 hudud bitta 0–100 shkalada. Indeksning asosiy savoli — farq —
 * shu yerda bevosita ko'rinadi. Keng ekranda yotiq, telefonda tik.
 */
export function Ruler({ marks, bounds, lang, t }: {
  marks: Mark[]; bounds: { code: Cluster; min: number }[]; lang: Lang; t: T;
}) {
  const lo = Math.floor(Math.min(...marks.map((m) => m.value))) - 1;
  const hi = Math.ceil(Math.max(...marks.map((m) => m.value))) + 1;
  const sorted = [...marks].sort((a, b) => a.value - b.value);
  const W = 1160, H = 230, mid = 112;
  const x = (v: number) => 20 + ((v - lo) / (hi - lo)) * (W - 40);
  const rows = [0, 1].map((side) => {
    const own = sorted.filter((_, i) => i % 2 === side);
    const at = spread(own.map((m) => x(m.value)), 138, 64, W - 64);
    return own.map((m, i) => ({ m, at: at[i]!, side }));
  }).flat();
  const VH = 520;
  const y = (v: number) => 14 + ((hi - v) / (hi - lo)) * (VH - 28);
  const desc = [...sorted].reverse();
  // Belgilar respublika o'rtachasidan ajralib, o'z joyiga suriladi: farq ko'z oldida ochiladi.
  const avg = mean(marks.map((m) => m.value));
  const vat = spread(desc.map((m) => y(m.value)), 30, 14, VH - 14);
  return (
    <>
      <svg className="ruler wide" viewBox={`0 0 ${W} ${H}`} role="group" aria-label={t("gapTitle")}>
        <line x1={x(sorted[0]!.value)} x2={x(sorted.at(-1)!.value)} y1={mid} y2={mid} className="span" />
        {bounds.map((b) => (
          <g key={b.code}><line x1={x(b.min)} x2={x(b.min)} y1={mid - 16} y2={mid + 16} className="bound" /></g>
        ))}
        {rows.map(({ m, at, side }) => {
          const end = side ? mid + 62 : mid - 58;
          return (
            <L key={m.id} href={m.href} aria-label={`${m.name}: ${num(m.value, lang)}`}>
              <path d={`M${x(m.value)} ${mid}L${x(m.value)} ${side ? mid + 24 : mid - 24}L${at} ${end}`} className="leader" />
              <circle cx={x(m.value)} cy={mid} r={9} data-tone={m.tone} className="pin" style={{ "--dx": `${(x(avg) - x(m.value)).toFixed(1)}px` } as CSSProperties} />
              <text x={at} y={side ? end + 18 : end - 24} textAnchor="middle" className="strong">{num(m.value, lang)}</text>
              <text x={at} y={side ? end + 36 : end - 7} textAnchor="middle">{short(m.name)}</text>
            </L>
          );
        })}
        {bounds.map((b) => <text key={b.code} x={x(b.min) + 5} y={mid + 24} className="tiny" aria-hidden="true">{b.code} →</text>)}
      </svg>
      <svg className="ruler tall" viewBox={`0 0 320 ${VH}`} role="group" aria-label={t("gapTitle")}>
        <line x1={24} x2={24} y1={y(sorted[0]!.value)} y2={y(sorted.at(-1)!.value)} className="span" />
        {bounds.map((b) => <line key={b.code} x1={8} x2={40} y1={y(b.min)} y2={y(b.min)} className="bound" />)}
        {desc.map((m, i) => (
          <L key={m.id} href={m.href} aria-label={`${m.name}: ${num(m.value, lang)}`}>
            <path d={`M24 ${y(m.value)}L46 ${y(m.value)}L78 ${vat[i]}`} className="leader" />
            <circle cx={24} cy={y(m.value)} r={8} data-tone={m.tone} className="pin" style={{ "--dy": `${(y(avg) - y(m.value)).toFixed(1)}px` } as CSSProperties} />
            <text x={84} y={vat[i]! + 5} className="strong">{num(m.value, lang)}</text>
            <text x={126} y={vat[i]! + 5}>{short(m.name)}</text>
          </L>
        ))}
      </svg>
    </>
  );
}

export interface Shape { name: string; slot: 1 | 2 | 3 | 4; values: (number | null)[] }

export function Radar({ axes, shapes, label, lang }: { axes: { code: string; name: string }[]; shapes: Shape[]; label: string; lang: Lang }) {
  const R = 150, C = 200;
  const at = (i: number, v: number) => {
    const a = (i / axes.length) * 2 * Math.PI - Math.PI / 2;
    return [C + Math.cos(a) * R * (v / 100), C + Math.sin(a) * R * (v / 100)] as const;
  };
  const poly = (vs: number[]) => vs.map((v, i) => at(i, v).map((n) => n.toFixed(1)).join(",")).join(" ");
  return (
    <figure className="chart radar">
      <svg viewBox="0 0 400 400" role="img" aria-label={label}>
        {[25, 50, 75, 100].map((r) => <polygon key={r} points={poly(axes.map(() => r))} className="grid" />)}
        {[50, 100].map((r) => <text key={r} x={C + 4} y={C - R * (r / 100) - 3} className="tiny">{r}</text>)}
        {axes.map((a, i) => {
          const [x, y] = at(i, 114);
          return <text key={a.code} x={x} y={y + 4} textAnchor="middle" className="strong"><title>{a.name}</title>{a.code}</text>;
        })}
        {shapes.map((s) => (
          <g key={s.name} data-slot={s.slot}>
            <polygon points={s.values.flatMap((v, i) => (v == null ? [] : [at(i, v).map((n) => n.toFixed(1)).join(",")])).join(" ")} className="area" />
            {s.values.map((v, i) => {
              const [x, y] = at(i, v ?? 0);
              return v != null && (
                <g key={axes[i]!.code}><circle cx={x} cy={y} r={4} className="dot" />
                  <circle cx={x} cy={y} r={12} fill="transparent"><title>{`${s.name}, ${axes[i]!.name}: ${num(v, lang)}`}</title></circle></g>
              );
            })}
          </g>
        ))}
      </svg>
      <ul className="legend">{shapes.map((s) => <li key={s.name} data-slot={s.slot}><i />{s.name}</li>)}</ul>
    </figure>
  );
}
