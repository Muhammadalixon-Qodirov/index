"use client";

import { useState, type PointerEvent, type ReactNode } from "react";
import type { Shape } from "@/lib/geo";

export interface Area { id: number; name: string; label: string; text: string; tone: number | string }

/** Kichik hududlarning yorlig'i chegaradan tashqarida, chiziq bilan ulanadi (xarita 800 birlik kenglikda). */
export const OUTSIDE: Record<number, [number, number]> = {
  1726: [570, 172], 1727: [706, 172], 1714: [776, 214], 1703: [842, 262], 1730: [768, 408], 1724: [664, 426], 1733: [140, 346], 1722: [656, 494],
};

/** Xarita: har bir hudud ustida nomi va qiymati yozilgan. Xuddi shu ma'lumot yonidagi ro'yxatda ham bor. */
export function RegionMap({ shapes, width, height, areas, label, picked, onPick, details, circles }: {
  shapes: Shape[]; width: number; height: number; areas: Area[]; label: string;
  picked: number | number[] | null; onPick: (id: number) => void; details: (id: number) => ReactNode; circles?: Record<number, number>;
}) {
  const [tip, setTip] = useState<{ id: number; x: number; y: number } | null>(null);
  const move = (id: number) => (e: PointerEvent) => {
    if (e.pointerType === "touch") return;
    const r = e.currentTarget.closest(".map")!.getBoundingClientRect();
    setTip({ id, x: e.clientX - r.left, y: e.clientY - r.top });
  };
  const items = shapes.flatMap((s) => {
    const a = areas.find((x) => x.id === s.id);
    return a ? [{ s, a }] : [];
  });
  const on = (id: number) => (Array.isArray(picked) ? picked.includes(id) : id === picked);
  // Tanlangan hudud chegarasi qo'shnilari ostida qolmasin.
  const drawn = [...items].sort((x, y) => Number(on(x.a.id)) - Number(on(y.a.id)));
  return (
    <div className="map">
      <svg viewBox={`0 0 ${width + 90} ${height}`} role="group" aria-label={label}>
        {drawn.map(({ s, a }) => (
          <path key={a.id} d={s.d} data-tone={a.tone} role="button" tabIndex={0} aria-pressed={on(a.id)} aria-label={`${a.name}: ${a.text}`}
            onClick={() => onPick(a.id)} onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); onPick(a.id); } }}
            onPointerMove={move(a.id)} onPointerLeave={() => setTip(null)} />
        ))}
        {circles && <g className="circles" aria-hidden="true">{items.map(({ s, a }) => circles[a.id]! > 0 && <circle key={a.id} cx={s.x} cy={s.y} r={circles[a.id]} />)}</g>}
        <g className="labels" aria-hidden="true" data-long={areas.some((a) => a.text.length > 5) || undefined}>
          {items.map(({ s, a }) => {
            const out = OUTSIDE[a.id];
            const [x, y] = out ?? [s.x, s.y];
            return (
              <g key={a.id} data-tone={out ? undefined : a.tone}>
                {out && <><path d={`M${s.x} ${s.y}L${x} ${y > s.y + 20 ? y - 30 : y + 8}`} /><circle cx={s.x} cy={s.y} r={2.5} /></>}
                <text x={x} y={y - 14} className="name">{a.label}</text>
                <text x={x} y={y + 3} className="value">{a.text}</text>
              </g>
            );
          })}
        </g>
      </svg>
      {tip && <div className="tip" style={{ left: `min(${tip.x + 14}px, calc(100% - 215px))`, top: tip.y + 14 }}>{details(tip.id)}</div>}
    </div>
  );
}
