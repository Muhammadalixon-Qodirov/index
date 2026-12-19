"""Tuman chegaralarini INDEX tuman kodlariga (SOATO) bog'laydi va veb xarita uchun soddalashtiradi.

  python tools/build_district_geometry.py --osm kontur_boundaries_UZ.gpkg --ocha uzb_admin2.geojson \
      --data data --out web/public/geo/districts.json

Asosiy manba — Kontur Boundaries (OpenStreetMap, ODbL 1.0). Unda alohida chizilmagan shaharlar
OCHA COD-AB (CC BY-IGO) dan olinadi. Qaysi kod qaysi obyektga mosligi data/geo/district_sources.csv da:
  osm   — Kontur faylidagi fid;
  ocha  — adm2_srcid;
  gap   — tumanlar orasida qolgan bo'sh joy ("uzunlik kenglik" nuqtasi bo'yicha); tuman allaqachon
          bo'lsa, unga qo'shiladi (qaysi tumanga tegishliligi OCHA chegarasidan olingan);
  point — ishonchli chegara topilmagan kichik shahar, xaritada nuqta bo'lib turadi (o'rni geoBoundaries ADM2 dan).
Kerak: shapely >= 2.1.
"""

from __future__ import annotations

import argparse
import csv
import json
import sqlite3
from pathlib import Path

import shapely
from shapely import MultiPolygon, Point, Polygon
from shapely.geometry import mapping, shape

GRID = 1e-5


def polygons(geom):
    """Faqat yuzali qismlar: kesishmadan qolgan chiziq va nuqtalar tashlanadi."""
    parts = [p for p in shapely.get_parts(geom, return_index=False) if isinstance(p, (Polygon, MultiPolygon))]
    return shapely.union_all(parts)


def clean(geom):
    return polygons(shapely.set_precision(shapely.make_valid(geom), GRID))


def read_osm(path: Path) -> dict[int, tuple[str, object]]:
    envelope = {0: 0, 1: 32, 2: 48, 3: 48, 4: 64}
    out = {}
    with sqlite3.connect(f"file:{path}?mode=ro", uri=True) as db:
        for fid, name, blob in db.execute("SELECT fid, name, geom FROM boundaries"):
            # GeoPackage sarlavhasi: 8 bayt va ixtiyoriy to'rtburchak, undan keyin oddiy WKB
            out[fid] = (name, shapely.from_wkb(blob[8 + envelope[(blob[3] >> 1) & 7]:]))
    return out


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--osm", required=True, type=Path)
    ap.add_argument("--ocha", required=True, type=Path)
    ap.add_argument("--data", required=True, type=Path)
    ap.add_argument("--out", required=True, type=Path)
    ap.add_argument("--tolerance", type=float, default=0.008, help="soddalashtirish, gradus")
    args = ap.parse_args()

    districts = {r["code"]: r for r in csv.DictReader((args.data / "districts.csv").open(encoding="utf-8"))}
    links = list(csv.DictReader((args.data / "geo" / "district_sources.csv").open(encoding="utf-8")))
    osm = read_osm(args.osm)
    if {r["code"] for r in links} != set(districts):
        raise SystemExit("district_sources.csv tumanlar ro'yxatiga mos emas")
    ocha = {f["properties"]["adm2_srcid"]: f for f in json.loads(args.ocha.read_text(encoding="utf-8"))["features"]}

    geoms = {}
    for r in links:
        if r["source"] == "osm":
            name, geom = osm[int(r["source_id"])]
            if name != r["source_name"]:
                raise SystemExit(f"{r['code']}: fid {r['source_id']} endi {name!r}, {r['source_name']!r} emas")
            geoms[r["code"]] = clean(geom)
        elif r["source"] == "ocha":
            geoms[r["code"]] = clean(shape(ocha[r["source_id"]]["geometry"]))
    country = clean(next(g for name, g in osm.values() if name == "Oʻzbekiston"))
    holes = shapely.get_parts(polygons(shapely.difference(country, shapely.union_all(list(geoms.values())))))
    for r in links:
        if r["source"] == "gap":
            at = Point(*map(float, r["source_id"].split()))
            hole = next(h for h in holes if h.contains(at))
            geoms[r["code"]] = shapely.union(geoms[r["code"]], hole, grid_size=GRID) if r["code"] in geoms else hole

    # Shahar o'zini o'rab turgan tumandan kesib olinadi: kichik hudud ustun.
    codes = sorted(geoms, key=lambda c: geoms[c].area)
    taken = []
    for c in codes:
        near = [t for t in taken if t.intersects(geoms[c])]
        if near:
            geoms[c] = polygons(shapely.difference(geoms[c], shapely.union_all(near), grid_size=GRID))
        taken.append(geoms[c])
    # Umumiy chegara ikki tumanda ham bir xil soddalashadi: orada tirqish qolmaydi.
    codes.sort()
    for c, g in zip(codes, shapely.coverage_simplify([geoms[c] for c in codes], args.tolerance)):
        geoms[c] = g

    def feature(id_, geom):
        geom = shapely.set_precision(geom, 1e-4)
        # 1 km² dan kichik parchalar ko'rinmaydi, hajmni esa oshiradi
        parts = sorted(shapely.get_parts(polygons(geom)), key=lambda p: -p.area)
        parts = [p for i, p in enumerate(parts) if i == 0 or p.area > 1e-4]
        g = mapping(MultiPolygon(parts) if len(parts) > 1 else parts[0])
        return {"type": "Feature", "id": int(id_), "geometry": json.loads(
            json.dumps(g), parse_float=lambda x: round(float(x), 4))}

    # Viloyat chizig'i tumanlarning o'zidan yig'iladi: ikkalasi ustma-ust tushadi.
    regions = sorted({d["region"] for d in districts.values()})
    outlines = [feature(r, shapely.union_all([geoms[c] for c in codes if districts[c]["region"] == r], grid_size=1e-4))
                for r in regions]
    points = [{"type": "Feature", "id": int(r["code"]), "geometry": {
        "type": "Point", "coordinates": [float(x) for x in r["source_id"].split()]}} for r in links if r["source"] == "point"]
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps({
        "type": "FeatureCollection",
        "attribution": "Kontur Boundaries, geoBoundaries, OpenStreetMap contributors (ODbL 1.0); OCHA COD-AB (CC BY-IGO)",
        "features": [feature(c, geoms[c]) for c in codes],
        "points": points,
        "regions": outlines,
    }, separators=(",", ":")), encoding="utf-8")
    print(f"{len(codes)} tuman, {len(outlines)} viloyat -> {args.out} ({args.out.stat().st_size // 1024} KB); nuqta: {len(points)}")


if __name__ == "__main__":
    main()
