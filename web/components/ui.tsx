import type { ReactNode } from "react";
import type { Cluster } from "@/lib/api";
import { num, signed } from "@/lib/format";
import type { Lang, T } from "@/lib/i18n";
import { BINS, step } from "@/lib/scale";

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

export function Spark({ values, label }: { values: (number | null)[]; label: string }) {
  const v = values.filter((x): x is number => x != null);
  if (v.length < 2) return null;
  const [lo, hi] = [Math.min(...v), Math.max(...v)];
  const pt = (x: number, i: number) => `${(2 + (i / (values.length - 1)) * 96).toFixed(1)} ${(26 - ((x - lo) / (hi - lo || 1)) * 22).toFixed(1)}`;
  let d = "";
  values.forEach((x, i) => { if (x != null) d += `${i > 0 && values[i - 1] != null ? "L" : "M"}${pt(x, i)}`; });
  return <svg className="spark" viewBox="0 0 100 30" preserveAspectRatio="none" role="img" aria-label={label}><path d={d} /></svg>;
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
