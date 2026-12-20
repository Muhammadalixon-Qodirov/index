"""Bosh sahifadagi 10 asosiy ko'rsatkich uchun SIAT ma'lumotlarini tayyorlaydi.

  python tools/headline.py    — to'plamlarni yuklaydi va quyidagi fayllarni yozadi

  data/headline_values.csv    — respublika qiymatlari (hudud kodi 1700), respublika bo'yicha
                                tengsizlik ko'rsatkichlari va 3–5 yoshli bolalar soni
  data/headline_sources.csv   — har bir to'plamning havolasi, yuklangan sanasi va SHA-256 kodi
  data/siat_updates.csv       — yangi indikatorlarning hududiy qiymatlari shu faylga qo'shiladi

Toshkent shahri va viloyatida internet va mobil aloqa bitta umumiy qiymat bilan beriladi: ayrim
operatorlar viloyat abonentlarini shahar hisobiga yozadi, alohida qiymatlar sun'iy farq beradi.
Qolgan qiymatlar manbadagi holicha olinadi, bo'sh kataklar to'ldirilmaydi.
"""

from __future__ import annotations

import csv
import datetime as dt
import hashlib
import json
import re
import urllib.request
from pathlib import Path

DATA = Path(__file__).resolve().parent.parent / "data"
URL = "https://api.siat.stat.uz/media/uploads/sdmx/sdmx_data_{}.json"
COUNTRY = "1700"
TASHKENT = ("1726", "1727")
YEARS = range(2010, 2026)

# Respublika qatori olinadigan indikatorlar.
NATIONAL = {
    "DM-001": 660, "KM-001": 3495, "MB-017": 1875, "DM-003": 329, "AS-009": 295, "AS-018": 586,
    "TI-002": 767, "HI-005": 2631, "RI-005": 1269, "RI-006": 417, "TI-024": 3471, "DM-014": 3003,
    "GINI": 624, "DECILE": 1317,
}
# Yangi indikatorlarning hududiy qiymatlari.
REGIONAL = {"MB-017": 1875, "RI-005": 1269, "RI-006": 417}
SUBSCRIBERS, POPULATION, CHILDREN, PRICES, STUDENTS = 1268, 246, 2838, 4691, 1357


def number(v) -> float | None:
    try:
        return float(str(v).replace("\xa0", "").replace(" ", "").replace(",", "."))
    except ValueError:
        return None


class Siat:
    def __init__(self) -> None:
        self.sources: dict[int, dict] = {}
        self.cache: dict[int, dict[str, dict[str, float]]] = {}

    def get(self, dataset: int) -> dict[str, dict[str, float]]:
        if dataset in self.cache:
            return self.cache[dataset]
        req = urllib.request.Request(URL.format(dataset), headers={"User-Agent": "open-data-client/1.0"})
        with urllib.request.urlopen(req, timeout=60) as resp:
            raw = resp.read()
        doc = json.loads(raw)[0]
        meta = {m["name_uz"]: m["value_uz"] for m in doc["metadata"]}
        name = next(v for k, v in meta.items() if "nomi" in k.lower())
        unit = next((v for k, v in meta.items() if "birlig" in k.lower()), "")
        self.sources[dataset] = {
            "dataset": dataset, "name_uz": " ".join(name.split()), "unit_uz": unit,
            "url": f"https://siat.stat.uz/reports-filed/{dataset}/table-data",
            "fetched": dt.date.today().isoformat(), "sha256": hashlib.sha256(raw).hexdigest(),
        }
        # "М" ba'zi to'plamlarda kirill harfi bilan yozilgan.
        self.cache[dataset] = {
            str(row["Code"]): {k.replace("М", "M"): x for k, v in row.items()
                               if re.match(r"\d{4}", k) and (x := number(v)) is not None}
            for row in doc["data"]
        }
        return self.cache[dataset]


def regional(siat: Siat, code: str, regions: list[str]) -> dict[tuple[str, int], float]:
    rows = siat.get(REGIONAL[code])
    out = {(r, y): rows[r][str(y)] for r in regions for y in YEARS if str(y) in rows.get(r, {})}
    if code not in ("RI-005", "RI-006"):
        return out
    people, subscribers = siat.get(POPULATION), siat.get(SUBSCRIBERS)
    for y in YEARS:
        if (TASHKENT[0], y) not in out:
            continue
        # Yillik o'rtacha aholi: yil boshi va keyingi yil boshi orasidagi o'rtacha.
        mean = {r: (people[r][str(y)] + people[r][str(y + 1)]) / 2 for r in TASHKENT}
        if code == "RI-005":
            total = sum(subscribers[r][str(y)] for r in TASHKENT)
        else:
            total = sum(out[r, y] * mean[r] / 100 for r in TASHKENT)
        for r in TASHKENT:
            out[r, y] = round(total / sum(mean.values()) * 100, 1)
    return out


def main() -> None:
    siat = Siat()
    regions = [r["soato"] for r in csv.DictReader(open(DATA / "regions.csv"))]

    values = [(code, COUNTRY, y, v) for code, dataset in NATIONAL.items()
              for y in YEARS if (v := siat.get(dataset)[COUNTRY].get(str(y))) is not None]
    children = siat.get(CHILDREN)
    values += [("CHILDREN", r, y, children[r][str(y)]) for r in [COUNTRY, *regions]
               for y in YEARS if str(y) in children[r]]
    with open(DATA / "headline_values.csv", "w", newline="") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(["series", "region", "year", "value"])
        w.writerows(values)

    new = {code: regional(siat, code, regions) for code in REGIONAL}
    # Hududlar kesimida tayyor nisbat yo'q: talabalar soni yil boshidagi aholiga bo'linadi.
    students, people = siat.get(STUDENTS), siat.get(POPULATION)
    new["TI-024"] = {(r, y): round(students[r][str(y)] / people[r][str(y)] * 10, 1) for r in regions for y in YEARS}
    # Yillik qiymat — dekabr oyi o'tgan yilning dekabriga nisbatan.
    prices = siat.get(PRICES)
    new["DM-014"] = {(r, y): prices[r][f"{y}-M12"] for r in regions for y in YEARS if f"{y}-M12" in prices[r]}

    path = DATA / "siat_updates.csv"
    kept = [r for r in csv.reader(open(path))]
    rows = [r for r in kept[1:] if r[0] not in new]
    rows += [[code, r, y, v] for code in sorted(new) for (r, y), v in sorted(new[code].items())]
    with open(path, "w", newline="") as f:
        w = csv.writer(f, lineterminator="\n")
        w.writerow(kept[0])
        w.writerows(rows)

    with open(DATA / "headline_sources.csv", "w", newline="") as f:
        w = csv.DictWriter(f, ["dataset", "name_uz", "unit_uz", "url", "fetched", "sha256"], lineterminator="\n")
        w.writeheader()
        w.writerows(siat.sources[k] for k in sorted(siat.sources))

    for code, cells in new.items():
        years = sorted({y for _, y in cells})
        print(code, f"{years[0]}–{years[-1]}", f"{len(cells)} katak, {len(regions) * len(years) - len(cells)} bo'sh")

    unemployed, active = siat.get(1313), siat.get(554)
    worst = max((abs(unemployed[r][str(y)] / active[r][str(y)] * 100 - new["MB-017"][r, y]), r, y)
                for r in regions for y in YEARS)
    print(f"ishsizlik darajasi: rasmiy foiz va (ishsizlar / iqtisodiy faol aholi) farqi ko'pi bilan {worst[0]:.2f} punkt ({worst[1]}, {worst[2]})")
    spread = [new["DM-014"][r, 2024] for r in regions]
    print(f"narxlar indeksi, 2024: eng katta va eng kichik hudud farqi {max(spread) - min(spread):.1f} punkt")


if __name__ == "__main__":
    main()
