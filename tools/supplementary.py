"""Indeksga kirmaydigan qo'shimcha hududiy qatorlarni yig'adi.

Ro'yxat data/supplementary_indicators.csv da (source, dataset, direction, purpose); nomi, birligi va
qamrovi manbadan to'ldiriladi, qiymatlar data/supplementary_observations.csv ga yoziladi.

  python tools/siat_bindings.py fetch    — avval SIAT keshi (var/siat)
  python tools/supplementary.py          — gender.stat.uz to'plami kerak bo'lsa yuklab olinadi

Faqat standart kutubxona ishlatiladi. Gender portali so'rovlarni cheklaydi (429), shuning uchun
undan faqat ro'yxatda ko'rsatilgan to'plam olinadi.
"""

from __future__ import annotations

import csv
import json
import re
import urllib.request
from pathlib import Path

SIAT, GENDER, DATA = Path("var/siat"), Path("var/gender"), Path("data")
GENDER_CATALOG = "https://api.stat.uz/api/v1.0/categories?filter%5Bcode%5D=ijtimoiy"
FIRST_YEAR = 2010
FIELDS = ["source", "dataset", "direction", "name_uz", "unit_uz", "first_year", "last_year", "purpose"]
# Portal JSON ida hudud kodi yo'q, nomi turlicha yoziladi.
NAMES = {
    "qoraqalpog": "1735", "andijon": "1703", "buxoro": "1706", "jizzax": "1708", "qashqadaryo": "1710",
    "navoiy": "1712", "namangan": "1714", "samarqand": "1718", "surxondaryo": "1722", "sirdaryo": "1724",
    "toshkent sh": "1726", "toshkent vil": "1727", "farg": "1730", "xorazm": "1733",
}


def get(url: str) -> bytes:
    req = urllib.request.Request(url, headers={"User-Agent": "open-data-client/1.0"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        return resp.read()


def number(v) -> float | None:
    try:
        return float(str(v).replace("\xa0", "").replace(" ", "").replace(",", "."))
    except ValueError:
        return None


def region_of(name: str) -> str | None:
    name = " ".join(name.split()).lower()
    return next((code for prefix, code in NAMES.items() if name.startswith(prefix)), None)


def siat(dataset: str) -> tuple[str, str, list]:
    item = next(c for c in json.loads((SIAT / "catalog.json").read_text()) if str(c["id"]) == dataset)
    doc = json.loads((SIAT / "data" / f"{dataset}.json").read_text())
    unit = next((v for k, v in doc["meta"].items() if "lchov birligi" in k and v), "")
    return item["name_uz"], unit, [(str(r["Code"]).strip(), r) for r in doc["rows"]]


def gender(dataset: str) -> tuple[str, str, list]:
    path = GENDER / "data" / f"{dataset}.json"
    if not path.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
        sets = [d for c in json.loads(get(GENDER_CATALOG))["data"] for g in c["groups"] for d in g["datasets"]]
        path.write_bytes(get(next(d for d in sets if str(d["id"]) == dataset)["links"]["uz"]["json"]))
    doc = json.loads(path.read_text(encoding="utf-8"))
    return doc["metadata"]["title_uz"], "%", [(region_of(r.get("Hududlar", "")), r) for r in doc["data"]]


def main() -> None:
    with (DATA / "regions.csv").open(encoding="utf-8") as f:
        regions = {r["soato"] for r in csv.DictReader(f)}
    with (DATA / "supplementary_indicators.csv").open(encoding="utf-8") as f:
        items = list(csv.DictReader(f))
    values = []
    for it in items:
        name, unit, rows = {"siat": siat, "gender": gender}[it["source"]](it["dataset"])
        cells = {}
        for code, row in rows:
            if code not in regions:
                continue
            for year, raw in row.items():
                if re.fullmatch(r"20\d\d", year) and int(year) >= FIRST_YEAR and (v := number(raw)) is not None:
                    cells[int(year), code] = v
        years = sorted(y for y in {y for y, _ in cells} if all((y, r) in cells for r in regions))
        if len(years) < 8:
            raise SystemExit(f"{it['source']} {it['dataset']}: to'liq yillar yetarli emas ({len(years)})")
        it.update(name_uz=" ".join(name.split()), unit_uz=" ".join(unit.split()), first_year=years[0], last_year=years[-1])
        values += [(it["source"], it["dataset"], r, y, repr(v))
                   for (y, r), v in sorted(cells.items()) if y in years]
    with (DATA / "supplementary_indicators.csv").open("w", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(f, fieldnames=FIELDS, lineterminator="\n")
        w.writeheader()
        w.writerows({k: it[k] for k in FIELDS} for it in items)
    with (DATA / "supplementary_observations.csv").open("w", encoding="utf-8", newline="") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(["source", "dataset", "region", "year", "value"])
        w.writerows(values)
    print(f"{len(items)} qator, {len(values)} qiymat")


if __name__ == "__main__":
    main()
