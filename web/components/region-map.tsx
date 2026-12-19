"use client";

import { useRouter } from "next/navigation";
import { useState, type PointerEvent } from "react";
import type { Shape } from "@/lib/geo";

export interface Area { id: number; name: string; text: string; tone: string; href: string }

/** Xarita. Xuddi shu ma'lumot sahifada jadval ko'rinishida ham bor. */
export function RegionMap({ shapes, width, height, areas, label }: {
  shapes: Shape[]; width: number; height: number; areas: Area[]; label: string;
}) {
  const router = useRouter();
  const [tip, setTip] = useState<{ area: Area; x: number; y: number } | null>(null);
  const byId = new Map(areas.map((a) => [a.id, a]));
  const move = (area: Area) => (e: PointerEvent) => {
    const r = e.currentTarget.closest(".map")!.getBoundingClientRect();
    setTip({ area, x: e.clientX - r.left, y: e.clientY - r.top });
  };
  return (
    <div className="map">
      <svg viewBox={`0 0 ${width} ${height}`} role="group" aria-label={label}>
        {shapes.map((s) => {
          const a = byId.get(s.id);
          if (!a) return null;
          return (
            <a key={s.id} href={a.href} aria-label={`${a.name}: ${a.text}`}
              onClick={(e) => { if (!e.metaKey && !e.ctrlKey) { e.preventDefault(); router.push(a.href); } }}
              onFocus={() => setTip({ area: a, x: 12, y: 12 })} onBlur={() => setTip(null)}>
              <path d={s.d} data-tone={a.tone} onPointerMove={move(a)} onPointerLeave={() => setTip(null)} />
            </a>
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
