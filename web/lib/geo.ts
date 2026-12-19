/** GeoJSON obyekti (faqat yuzali geometriya). */
export interface Feature { id: number; geometry: { type: "Polygon" | "MultiPolygon"; coordinates: number[][][] | number[][][][] } }

/** x, y — eng katta qismining o'rtasi: yorliq shu yerga qo'yiladi. box — egallagan joyi: [chap, yuqori, o'ng, past]. */
export interface Shape { id: number; d: string; x: number; y: number; box: [number, number, number, number] }

/** Chegaralarni tekis proyeksiyada (o'rta kenglik bo'yicha) SVG yo'llariga aylantiradi. */
export function shapes(features: Feature[], width = 800, step = 0): { shapes: Shape[]; width: number; height: number } {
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
    shapes: polys.map((p) => {
      const rings = p.rings.map((ring) => thin(ring.map(([x, y]): Point => [pad + (x! - x0) * k * scale, pad + (y1 - y!) * scale]), step));
      const [x, y] = centre(rings);
      const xs = rings.flatMap((ring) => ring.map((q) => Math.round(q[0]))), ys = rings.flatMap((ring) => ring.map((q) => Math.round(q[1])));
      return { id: p.id, x, y, box: [Math.min(...xs), Math.min(...ys), Math.max(...xs), Math.max(...ys)], d: rings.map((ring) => "M" + ring.map(([a, b]) => `${a.toFixed(1)} ${b.toFixed(1)}`).join("L") + "Z").join("") };
    }),
  };
}

type Point = [number, number];

/** Oldingi nuqtaga step dan yaqin nuqtalarni tashlaydi; juda kichik halqa o'zgarmaydi. */
function thin(ring: Point[], step: number): Point[] {
  if (!step) return ring;
  let last = ring[0]!;
  const kept = ring.filter((p, i) => {
    if (i && i < ring.length - 1 && Math.hypot(p[0] - last[0], p[1] - last[1]) < step) return false;
    last = p;
    return true;
  });
  return kept.length < 4 ? ring : kept;
}

/** Yuzasi eng katta halqaning og'irlik markazi. */
function centre(rings: Point[][]): Point {
  let best: { area: number; at: Point } = { area: 0, at: rings[0]?.[0] ?? [0, 0] };
  for (const ring of rings) {
    let [area, x, y] = [0, 0, 0];
    ring.forEach(([ax, ay], i) => {
      const [bx, by] = ring[(i + 1) % ring.length]!;
      const cross = ax * by - bx * ay;
      area += cross / 2; x += (ax + bx) * cross; y += (ay + by) * cross;
    });
    if (Math.abs(area) > best.area) best = { area: Math.abs(area), at: [Math.round(x / (6 * area)), Math.round(y / (6 * area))] };
  }
  return best.at;
}
