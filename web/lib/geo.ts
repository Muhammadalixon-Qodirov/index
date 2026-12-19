import type { Feature } from "./api.ts";

export interface Shape { id: number; d: string }

/** Chegaralarni tekis proyeksiyada (o'rta kenglik bo'yicha) SVG yo'llariga aylantiradi. */
export function shapes(features: Feature[], width = 800): { shapes: Shape[]; width: number; height: number } {
  const polys = features.map((f) => ({
    id: f.id,
    rings: (f.geometry.type === "Polygon" ? [f.geometry.coordinates] : f.geometry.coordinates).flat() as number[][][],
  }));
  let [x0, x1, y0, y1] = [Infinity, -Infinity, Infinity, -Infinity];
  for (const p of polys) for (const ring of p.rings) for (const [x, y] of ring) {
    x0 = Math.min(x0, x!); x1 = Math.max(x1, x!); y0 = Math.min(y0, y!); y1 = Math.max(y1, y!);
  }
  const k = Math.cos((((y0 + y1) / 2) * Math.PI) / 180);
  const pad = 4;
  const scale = (width - 2 * pad) / ((x1 - x0) * k);
  return {
    width,
    height: Math.ceil((y1 - y0) * scale + 2 * pad),
    shapes: polys.map((p) => ({
      id: p.id,
      d: p.rings.map((ring) => "M" + ring.map(([x, y]) =>
        `${(pad + (x! - x0) * k * scale).toFixed(1)} ${(pad + (y1 - y!) * scale).toFixed(1)}`).join("L") + "Z").join(""),
    })),
  };
}
