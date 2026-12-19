"use client";

import { useEffect, useRef, useState } from "react";
import { num } from "@/lib/format";
import { translator, type Lang } from "@/lib/i18n";
import { decimals, spread, ticks } from "@/lib/scale";

export interface Series { name: string; values: (number | null)[]; slot: 1 | 2 | 3 | 4 | "mute" }
type Edge = (number | null)[];
export interface Interval { name: string; lo: Edge; hi: Edge }
export interface Band { from: number; to: number; label: string }

interface Props { lang: Lang; title: string; years: number[]; series: Series[]; bands?: Band[]; digits?: number; height?: number; mark?: number; range?: [number, number]; intervals?: Interval[] }

/** Vaqt qatori: kursor yaqin yilni topadi va barcha qatorlar qiymatini birdan ko'rsatadi. */
export function LineChart({ lang, title, years, series, bands, digits = 1, height = 280, mark, range, intervals = [] }: Props) {
  const t = translator(lang);
  const box = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(720);
  const [at, setAt] = useState<number | null>(null);
  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const seen = new ResizeObserver(([e]) => setWidth(Math.max(240, Math.round(e!.contentRect.width))));
    seen.observe(el);
    return () => seen.disconnect();
  }, []);

  const all = [...series.map((s) => s.values), ...intervals.flatMap((v) => [v.lo, v.hi])].flat().filter((v): v is number => v != null);
  if (!all.length) return <p className="empty">{t("noData")}</p>;
  const scale = ticks(Math.min(...all, ...(range ?? [])), Math.max(...all, ...(range ?? [])));
  const [lo, hi] = [scale[0]!, scale.at(-1)!];
  const named = series.length > 1 && width >= 560;
  const tickDigits = decimals(scale);
  // Chap chetda eng uzun son to'liq sig'sin.
  const pad = { l: Math.max(44, 12 + 7.5 * Math.max(...scale.map((v) => num(v, lang, tickDigits).length))), r: named ? 150 : 16, t: 12, b: 28 };
  const x = (i: number) => pad.l + (i / Math.max(1, years.length - 1)) * (width - pad.l - pad.r);
  const y = (v: number) => pad.t + ((hi - v) / (hi - lo)) * (height - pad.t - pad.b);
  const every = Math.ceil(years.length / Math.max(2, Math.floor((width - pad.l - pad.r) / 52)));
  const path = (v: (number | null)[]) => v.reduce((d, p, i) =>
    p == null ? d : `${d}${i > 0 && v[i - 1] != null ? "L" : "M"}${x(i).toFixed(1)} ${y(p).toFixed(1)}`, "");
  const ribbon = (v: Interval) => {
    const known = years.map((_, i) => i).filter((i) => v.lo[i] != null && v.hi[i] != null);
    const pts = [...known.map((i) => [i, v.hi[i]!]), ...known.reverse().map((i) => [i, v.lo[i]!])];
    return pts.map(([i, p]) => `${x(i!).toFixed(1)},${y(p!).toFixed(1)}`).join(" ");
  };
  const ends = series.map((s) => s.values.findLastIndex((v) => v != null));
  const labels = spread(series.map((s, i) => (ends[i]! >= 0 ? y(s.values[ends[i]!]!) : height)), 18, pad.t, height - pad.b);
  const marked = mark == null ? -1 : years.indexOf(mark);
  const focus = at ?? (marked >= 0 ? marked : null);

  return (
    <figure className="chart">
      {series.length > 1 && (
        <ul className="legend">{series.map((s) => <li key={s.name} data-slot={s.slot}><i />{s.name}</li>)}
          {intervals.map((v, i) => <li key={v.name} className="ribbon-key" data-slot="2"><i data-depth={i} />{v.name}</li>)}</ul>
      )}
      <div ref={box} className="plot">
        <svg width={width} height={height} role="img" aria-label={title} tabIndex={0}
          onPointerMove={(e) => {
            const px = e.clientX - e.currentTarget.getBoundingClientRect().left;
            const i = Math.round(((px - pad.l) / (width - pad.l - pad.r)) * (years.length - 1));
            setAt(Math.min(years.length - 1, Math.max(0, i)));
          }}
          onPointerLeave={() => setAt(null)} onBlur={() => setAt(null)}
          onKeyDown={(e) => {
            const move = { ArrowLeft: -1, ArrowRight: 1 }[e.key];
            if (!move) return;
            e.preventDefault();
            setAt(Math.min(years.length - 1, Math.max(0, (at ?? years.length - 1) + move)));
          }}>
          {bands?.map((b, i) => {
            const [top, bottom] = [y(Math.min(hi, b.to)), y(Math.max(lo, b.from))];
            return bottom - top > 0 && (
              <g key={b.label}>
                <rect x={pad.l} y={top} width={width - pad.l - pad.r} height={bottom - top} className={i % 2 ? "band alt" : "band"} />
                {bottom - top > 18 && <text x={width - pad.r - 6} y={top + 14} textAnchor="end">{b.label}</text>}
              </g>
            );
          })}
          {intervals.map((v, i) => <polygon key={v.name} points={ribbon(v)} className="ribbon" data-slot="2" data-depth={i} />)}
          {scale.map((v) => (
            <g key={v}>
              <line x1={pad.l} x2={width - pad.r} y1={y(v)} y2={y(v)} className="grid" />
              <text x={pad.l - 8} y={y(v) + 4} textAnchor="end">{num(v, lang, tickDigits)}</text>
            </g>
          ))}
          {years.map((yr, i) => (years.length - 1 - i) % every === 0 && (
            <text key={yr} x={x(i)} y={height - 8} textAnchor="middle">{yr}</text>
          ))}
          {focus != null && <line x1={x(focus)} x2={x(focus)} y1={pad.t} y2={height - pad.b} className="cross" />}
          {series.map((s, i) => (
            <g key={s.name} data-slot={s.slot}>
              <path d={path(s.values)} className="line" />
              {focus != null && s.values[focus] != null
                ? <circle cx={x(focus)} cy={y(s.values[focus]!)} r={5} className="dot" />
                : ends[i]! >= 0 && <circle cx={x(ends[i]!)} cy={y(s.values[ends[i]!]!)} r={4} className="dot" />}
              {named && ends[i]! >= 0 && (
                <>
                  <path d={`M${x(ends[i]!) + 6} ${y(s.values[ends[i]!]!)}L${width - pad.r + 12} ${labels[i]}`} className="leader" />
                  <text x={width - pad.r + 16} y={labels[i]! + 4} className="strong">{s.name.length > 19 ? `${s.name.slice(0, 18)}…` : s.name}</text>
                </>
              )}
            </g>
          ))}
        </svg>
        {at != null && (
          <div className="tip" role="status" style={x(at) > width / 2 ? { right: width - x(at) + 12 } : { left: x(at) + 12 }}>
            <span>{years[at]}</span>
            {series.map((s) => <div key={s.name} data-slot={s.slot}><i /><b>{num(s.values[at], lang, digits)}</b> {series.length > 1 && s.name}</div>)}
            {intervals.map((v) => v.lo[at] != null && <div key={v.name}>{v.name}: {num(v.lo[at], lang, digits)}–{num(v.hi[at], lang, digits)}</div>)}
          </div>
        )}
      </div>
      <details className="as-table">
        <summary>{t("table")}</summary>
        <div className="scroll">
          <table>
            <caption className="sr">{title}</caption>
            <thead><tr><th scope="col">{t("year")}</th>{series.map((s) => <th key={s.name} scope="col" className="n">{s.name}</th>)}{intervals.map((v) => <th key={v.name} scope="col" className="n">{v.name}</th>)}</tr></thead>
            <tbody>{years.map((yr, i) => (
              <tr key={yr}><th scope="row">{yr}</th>{series.map((s) => <td key={s.name} className="n">{num(s.values[i], lang, digits)}</td>)}
                {intervals.map((v) => <td key={v.name} className="n">{v.lo[i] == null ? "—" : `${num(v.lo[i], lang, digits)}–${num(v.hi[i], lang, digits)}`}</td>)}</tr>
            ))}</tbody>
          </table>
        </div>
      </details>
    </figure>
  );
}
