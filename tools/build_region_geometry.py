"""geoBoundaries ADM1 (ODbL) chegaralarini INDEX hudud kodlariga bog'laydi.

  python tools/build_region_geometry.py --src uzb-adm1.geojson --regions data/regions.csv \
      --out data/geo/regions.geojson

Koordinatalar 4 kasr xonagacha yaxlitlanadi (~11 m) — veb xarita uchun yetarli.
"""

from __future__ import annotations

import argparse
import csv
import json
from pathlib import Path


def _round(coords, nd=4):
    if isinstance(coords[0], (int, float)):
        return [round(coords[0], nd), round(coords[1], nd)]
    out = [_round(c, nd) for c in coords]
    # yaxlitlashdan keyin ketma-ket takrorlangan nuqtalarni olib tashlaymiz
    if out and isinstance(out[0][0], (int, float)):
        dedup = [out[0]] + [p for i, p in enumerate(out[1:], 1) if p != out[i - 1]]
        return dedup if len(dedup) >= 4 else out
    return out


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--src", required=True, type=Path)
    ap.add_argument("--regions", required=True, type=Path)
    ap.add_argument("--out", required=True, type=Path)
    args = ap.parse_args()

    by_iso = {r["iso"]: r for r in csv.DictReader(args.regions.open(encoding="utf-8"))}
    src = json.loads(args.src.read_text(encoding="utf-8"))
    features = []
    for f in src["features"]:
        iso = f["properties"]["shapeISO"]
        reg = by_iso.pop(iso, None)
        if reg is None:
            raise SystemExit(f"noma'lum hudud: {iso}")
        geom = f["geometry"]
        features.append({
            "type": "Feature",
            "id": int(reg["soato"]),
            "properties": {"soato": int(reg["soato"]), "iso": iso, "name_uz": reg["name_uz"]},
            "geometry": {"type": geom["type"], "coordinates": _round(geom["coordinates"])},
        })
    if by_iso:
        raise SystemExit(f"geometriyasiz hududlar: {sorted(by_iso)}")
    features.sort(key=lambda x: x["id"])
    args.out.parent.mkdir(parents=True, exist_ok=True)
    args.out.write_text(json.dumps({
        "type": "FeatureCollection",
        "attribution": "geoBoundaries (UZB-ADM1), OpenStreetMap contributors, ODbL 1.0",
        "features": features,
    }, ensure_ascii=False, separators=(",", ":")), encoding="utf-8")
    print(f"{len(features)} hudud -> {args.out}")


if __name__ == "__main__":
    main()
