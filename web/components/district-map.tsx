"use client";

import { useEffect, useRef, useState, type PointerEvent, type ReactNode } from "react";
import type { Shape } from "@/lib/geo";
import { OUTSIDE } from "./region-map";

/** Barcha o'lchamlar shu kenglikdagi tekislikda: viloyatga yaqinlashganda ham chiziqlar silliq qoladi. */
export const PLANE = 8000;
const SIDE = 900;

export interface Place { id: number; region: number; name: string; label: string; text: string; tone: number }

/** Yorliqlar kattadan kichikka qo'yiladi; hududiga yoki bo'sh joyga sig'magani tashlab ketiladi (nomi ro'yxatda bor). */
function fit(items: { s: Shape; p: Place }[], px: number) {
  const area = (s: Shape) => (s.box[2] - s.box[0]) * (s.box[3] - s.box[1]);
  const taken: number[][] = [];
  return [...items].sort((a, b) => area(b.s) - area(a.s)).flatMap(({ s, p }) => {
    const wide = s.box[2] - s.box[0], tall = s.box[3] - s.box[1];
    const name = p.label.length * 6.4 * px, value = p.text.length * 7.6 * px;
    const both = name <= wide * 1.05 && tall > 32 * px;
    if (!both && (value > wide || tall < 15 * px)) return [];
    const w = (both ? Math.max(name, value) : value) / 2, h = (both ? 15 : 8) * px;
    const at = [s.x - w, s.y - h, s.x + w, s.y + h];
    if (taken.some((t) => at[0]! < t[2]! && at[2]! > t[0]! && at[1]! < t[3]! && at[3]! > t[1]!)) return [];
    taken.push(at);
    return [{ s, p, both }];
  });
}

export function DistrictMap({ shapes, outlines, height, places, regionNames, region, picked, label, onRegion, onPick, details }: {
  shapes: Shape[]; outlines: Shape[]; height: number; places: Place[]; regionNames: Record<number, string>;
  region: number | null; picked: number | null; label: string;
  onRegion: (id: number) => void; onPick: (id: number) => void; details: (id: number) => ReactNode;
}) {
  const box = useRef<HTMLDivElement>(null);
  const [screen, setScreen] = useState(800);
  const [tip, setTip] = useState<{ id: number; x: number; y: number } | null>(null);
  useEffect(() => {
    const seen = new ResizeObserver(([e]) => setScreen(Math.max(200, e!.contentRect.width)));
    seen.observe(box.current!);
    return () => seen.disconnect();
  }, []);

  // Viloyat tanlansa, ko'rinish shu viloyatga yaqinlashadi; rasm nisbati o'zgarmaydi, sahifa sakramaydi.
  const full = { x: 0, y: 0, w: PLANE + SIDE, h: height };
  const near = outlines.find((s) => s.id === region);
  let view = full;
  if (near) {
    const [x0, y0, x1, y1] = near.box;
    const w = Math.max((x1 - x0) * 1.1, ((y1 - y0) * 1.1 * full.w) / full.h);
    view = { x: (x0 + x1 - w) / 2, y: (y0 + y1 - (w * full.h) / full.w) / 2, w, h: (w * full.h) / full.w };
  }
  const px = view.w / screen;

  const items = shapes.flatMap((s) => {
    const p = places.find((x) => x.id === s.id);
    return p ? [{ s, p }] : [];
  });
  const active = items.filter(({ p }) => region == null || p.region === region);
  // Tanlangan tuman chegarasi qo'shnilari ostida qolmasin.
  const drawn = [...active].sort((a, b) => Number(a.p.id === picked) - Number(b.p.id === picked));
  const move = (id: number) => (e: PointerEvent) => {
    if (e.pointerType === "touch") return;
    const r = box.current!.getBoundingClientRect();
    setTip({ id, x: e.clientX - r.left, y: e.clientY - r.top });
  };
  const choose = (p: Place) => { setTip(null); if (region == null) onRegion(p.region); else onPick(p.id); };

  return (
    <div className="map districts" ref={box}>
      <svg viewBox={[view.x, view.y, view.w, view.h].map(Math.round).join(" ")} role="group" aria-label={label}>
        <g className="base" aria-hidden="true">{outlines.map((s) => <path key={s.id} d={s.d} />)}</g>
        {drawn.map(({ s, p }) => {
          const common = {
            "data-tone": p.tone, "aria-pressed": region == null ? undefined : p.id === picked, "aria-label": `${p.name}: ${p.text}`,
            // Respublika ko'rinishida 206 ta to'xtash joyi bo'lmasin: klaviatura uchun yonidagi ro'yxat bor.
            role: "button", tabIndex: region == null ? -1 : 0, onClick: () => choose(p),
            onKeyDown: (e: React.KeyboardEvent) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); choose(p); } },
            onPointerMove: move(p.id), onPointerLeave: () => setTip(null),
          };
          // Chegarasi topilmagan kichik shahar: bitta nuqta
          return s.box[0] === s.box[2] ? <circle key={p.id} cx={s.x} cy={s.y} r={(region == null ? 2.5 : 7) * px} {...common} /> : <path key={p.id} d={s.d} {...common} />;
        })}
        <g className="outlines" aria-hidden="true">{outlines.filter((s) => region == null || s.id === region).map((s) => <path key={s.id} d={s.d} />)}</g>
        <g className="labels" aria-hidden="true">
          {region == null ? screen >= 560 && outlines.map((s) => {
            const out = OUTSIDE[s.id]?.map((v) => v * 10);
            const [x, y] = out ?? [s.x, s.y];
            return (
              <g key={s.id}>
                {out && <><path d={`M${s.x} ${s.y}L${x} ${y! > s.y + 200 ? y! - 14 * px : y! + 5 * px}`} /><circle cx={s.x} cy={s.y} r={2.5 * px} /></>}
                <text x={x} y={y} className="name halo" style={{ fontSize: 12.5 * px, strokeWidth: 3.5 * px }}>{regionNames[s.id]}</text>
              </g>
            );
          }) : fit(active, px).map(({ s, p, both }) => (
            <g key={p.id} data-tone={p.tone}>
              {both && <text x={s.x} y={s.y - 3 * px} style={{ fontSize: 11.5 * px, strokeWidth: 3 * px }}>{p.label}</text>}
              <text x={s.x} y={s.y + (both ? 12 : 5) * px} className="figure" style={{ fontSize: 14 * px, strokeWidth: 3 * px }}>{p.text}</text>
            </g>
          ))}
        </g>
      </svg>
      {tip && <div className="tip" style={{ left: `min(${tip.x + 14}px, calc(100% - 215px))`, top: tip.y + 14 }}>{details(tip.id)}</div>}
    </div>
  );
}
