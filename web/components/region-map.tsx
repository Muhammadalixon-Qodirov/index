"use client";

import { useRouter } from "next/navigation";
import { useId, useState, type CSSProperties, type PointerEvent } from "react";
import type { Shape } from "@/lib/geo";

export interface Area { id: number; name: string; text: string; tone: string; href: string; value?: number | null }

const LAYERS = 18;
const TILT = 0.7;
const TALLEST = 70;

/**
 * Xarita. Xuddi shu ma'lumot sahifada jadval ko'rinishida ham bor.
 * relief: har bir hudud o'z ballicha ko'tariladi; balandlik noldan boshlanadi, farq bo'rttirilmaydi.
 */
export function RegionMap({ shapes, width, height, areas, label, relief = false }: {
  shapes: Shape[]; width: number; height: number; areas: Area[]; label: string; relief?: boolean;
}) {
  const router = useRouter();
  const uid = useId();
  const [tip, setTip] = useState<{ area: Area; x: number; y: number } | null>(null);
  const order = new Map(areas.map((a, i) => [a.id, i]));
  const move = (area: Area) => (e: PointerEvent) => {
    const r = e.currentTarget.closest(".map")!.getBoundingClientRect();
    setTip({ area, x: e.clientX - r.left, y: e.clientY - r.top });
  };
  const top = Math.max(1, ...areas.map((a) => a.value ?? 0));
  const tall = (a: Area) => ((a.value ?? 0) / top) * TALLEST;
  // Janubdagi hudud shimoldagisining oldida turadi.
  const drawn = relief ? [...shapes].sort((a, b) => a.y - b.y) : shapes;
  const flags = relief ? [areas[0], areas.at(-1)] : [];
  return (
    <div className={relief ? "map relief" : "map"}>
      <svg viewBox={relief ? `0 ${-TALLEST} ${width} ${Math.ceil(height * TILT) + TALLEST + 6}` : `0 0 ${width} ${height}`} role="group" aria-label={label}>
        {relief && <defs>{shapes.map((s) => <path key={s.id} id={`${uid}${s.id}`} d={s.d} transform={`scale(1 ${TILT})`} />)}</defs>}
        {drawn.map((s) => {
          const i = order.get(s.id);
          if (i == null) return null;
          const a = areas[i]!;
          return (
            <a key={s.id} href={a.href} aria-label={`${a.name}: ${a.text}`} style={{ "--i": i, "--h": tall(a).toFixed(1) } as CSSProperties}
              onClick={(e) => { if (!e.metaKey && !e.ctrlKey) { e.preventDefault(); router.push(a.href); } }}
              onFocus={() => setTip({ area: a, x: 12, y: 12 })} onBlur={() => setTip(null)}>
              {relief
                ? <g data-tone={a.tone} onPointerMove={move(a)} onPointerLeave={() => setTip(null)}>
                    {Array.from({ length: LAYERS + 1 }, (_, k) =>
                      <use key={k} href={`#${uid}${s.id}`} className={k === LAYERS ? "roof" : "wall"} style={{ "--k": (k / LAYERS).toFixed(3) } as CSSProperties} />)}
                  </g>
                : <path d={s.d} data-tone={a.tone} onPointerMove={move(a)} onPointerLeave={() => setTip(null)} />}
            </a>
          );
        })}
        {flags.map((a) => {
          const s = a && shapes.find((x) => x.id === a.id);
          if (!a || !s) return null;
          const y = s.y * TILT - tall(a);
          return (
            <g key={a.id} className="flag" aria-hidden="true">
              <path d={`M${s.x} ${y}V${y - 46}`} /><circle cx={s.x} cy={y} r={4} />
              <text x={s.x} y={y - 54} textAnchor={s.x > width / 2 ? "end" : "start"}><tspan>{a.text}</tspan> {a.name}</text>
            </g>
          );
        })}
      </svg>
      {tip && (
        <div className="tip" style={{ left: `min(${tip.x + 14}px, calc(100% - 190px))`, top: tip.y + 14 }}>
          <b>{tip.area.text}</b> {tip.area.name}
        </div>
      )}
    </div>
  );
}
