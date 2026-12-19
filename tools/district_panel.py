"""Tuman va shaharlar panelini SIAT keshidan yig'adi.

Kirish: data/district_metrics.csv (ko'rsatkich = numerator / denominator * scale), var/siat/data.
Chiqish: data/districts.csv — 206 tuman va shahar;
         data/district_context.csv — aholi, shahar aholisi ulushi va zichlik (o'xshash tumanlarni topish uchun);
         data/district_observations.csv — ko'rsatkich qiymatlari.

  python tools/siat_bindings.py fetch    — avval SIAT keshi
  python tools/district_panel.py
"""

from __future__ import annotations

import csv
import json
import re
import urllib.request
from pathlib import Path

CACHE, DATA = Path("var/siat/data"), Path("data")
POPULATION, URBAN, DENSITY = "246", "248", "236"
NAMES_URL = f"https://api.siat.stat.uz/media/uploads/sdmx/sdmx_data_{POPULATION}.json"
YEARS = range(2010, 2026)


def clean(name: str) -> str:
    name = re.sub(r"(?<=[og])['’`](?=\w)", "‘", " ".join(name.split()))
    return re.sub(r"\s*(?:(shah)ri?|(shah)ar|(tuman)i?)$",
                  lambda m: " tumani" if m[3] else " shahri", name)


def number(v) -> float | None:
    try:
        return float(str(v).replace("\xa0", "").replace(" ", "").replace(",", "."))
    except ValueError:
        return None


def load(dataset: str) -> dict[tuple[str, int], float]:
    out = {}
    for row in json.loads((CACHE / f"{dataset}.json").read_text())["rows"]:
        code = str(row["Code"]).strip()
        if re.fullmatch(r"17\d{5}", code):
            for y in YEARS:
                v = number(row.get(str(y)))
                if v is not None:
                    out[code, y] = v
    return out


def write(path: Path, header: list[str], rows: list) -> None:
    with path.open("w", encoding="utf-8", newline="") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(header)
        w.writerows(rows)


def main() -> None:
    req = urllib.request.Request(NAMES_URL, headers={"User-Agent": "open-data-client/1.0"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        rows = json.load(resp)[0]["data"]
    population = load(POPULATION)
    districts = []
    for r in rows:
        code = str(r["Code"]).strip()
        # Faqat amaldagi tumanlar: oxirgi yilda aholisi bor.
        if (code, YEARS[-1]) in population:
            uz = clean(r["Klassifikator"])
            districts.append([code, code[:4], uz, clean(r["Klassifikator_ru"]), clean(r["Klassifikator_en"]),
                              str(uz.endswith(" shahri")).lower()])
    districts.sort()
    codes = {d[0] for d in districts}
    write(DATA / "districts.csv", ["code", "region", "name_uz", "name_ru", "name_en", "is_city"], districts)

    urban, density = load(URBAN), load(DENSITY)
    write(DATA / "district_context.csv", ["district", "year", "population_thousand", "urban_share", "density"], [
        [c, y, p, round(100 * urban.get((c, y), 0) / p, 2), density.get((c, y), "")]
        for (c, y), p in sorted(population.items()) if c in codes and p > 0])

    observations = []
    with (DATA / "district_metrics.csv").open(encoding="utf-8") as f:
        metrics = list(csv.DictReader(f))
    for m in metrics:
        num, scale = load(m["numerator"]), float(m["scale"])
        den = load(m["denominator"]) if m["denominator"] else None
        values = []
        for (c, y), v in sorted(num.items()):
            if c not in codes or (den is not None and not den.get((c, y))):
                continue
            values.append([m["code"], c, y, float(f"{(v / den[c, y] if den else v) * scale:.6g}")])
        # Hamma tumanda nol turgan yil — kiritilmagan ma'lumot, haqiqiy nol emas.
        nonzero = {v[2] for v in values if v[3] != 0}
        values = [v for v in values if v[2] in nonzero]
        last = max(v[2] for v in values)
        print(f"{m['code']:15} {len(values):5} qiymat, {min(v[2] for v in values)}–{last}, oxirgi yilda {sum(v[2] == last for v in values)} tuman")
        observations += values
    write(DATA / "district_observations.csv", ["metric", "district", "year", "value"], observations)
    print(f"{len(districts)} tuman, {len(observations)} qiymat")


if __name__ == "__main__":
    main()
