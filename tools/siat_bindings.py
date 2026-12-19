"""Panel indikatorlarining rasmiy manbasini SIAT (siat.stat.uz) katalogidan topadi.

Panelning 104 indikatorida manba raqami yo'q, 16 tasining nomi ham noma'lum. Bu vosita
hududiy yillik to'plamlarni yuklab olib, har bir indikatorni qiymatlari bo'yicha solishtiradi.

  python tools/siat_bindings.py fetch    — katalog va yillik to'plamlarni keshga yuklash
  python tools/siat_bindings.py match    — solishtirish, data/siat_bindings.csv ni yozish
                                           va noma'lum indikatorlarga rasmiy nom berish

match ustuni:
  sheet    — raqam manba varag'ining nomida ko'rsatilgan
  exact    — umumiy kataklarning kamida 95 foizi bir xil
  revised  — ayrim yillar to'liq mos, qolganlarini SIAT keyin qayta hisoblagan
  series   — nomi va hududlar tartibi mos, lekin butun qator qayta hisoblangan

Bog'lanish — taklif: uni tizimda operator tasdiqlaydi. fetch faqat standart kutubxonani,
match esa numpy ni talab qiladi.
"""

from __future__ import annotations

import argparse
import csv
import json
import re
import threading
import time
import urllib.error
import urllib.request
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

CATALOG_URL = "https://siat.stat.uz/api/sdmx/json/"
DATASET_URL = "https://api.siat.stat.uz/media/uploads/sdmx/sdmx_data_{}.json"
PERIODS = {"Yillik", "Yangilanmaydigan"}
# Mas'ul xodimlarning ismi, telefoni va pochtasi saqlanmaydi.
PRIVATE_META = re.compile(r"mas.?ul|telefon|pochta", re.IGNORECASE)

YEARS = range(2000, 2027)
MIN_CELLS = 28  # kamida ikki yil x 14 hudud
EXACT = 5e-4  # yaxlitlash farqi
UNKNOWN = "(aniqlanmagan)"

# Avtomatik tanlov yetarli bo'lmagan holatlar: raqamlar to'liq qayta hisoblangan yoki
# ikki to'plam bir xil mos keladi. Tanlov nom, birlik va qo'shni indikatorlar bo'yicha qilingan.
REVIEWED = {
    "DM-008": 1178,  # 2015-yil aynan mos; DM-009 shu ko'rsatkichning o'sish sur'ati
    "DM-010": 1239,  # DM-011 shu ko'rsatkichning o'sish sur'ati
    "IS-004": 3843,
    "IS-006": 3845,
    "UJ-014": 1254,  # 2014-2018 aynan mos
    "XJ-002": 807,  # 805 (jinoyat sodir etganlar) ham mos, lekin indikator jinoyatlar soni haqida
}


def get(url: str) -> bytes:
    req = urllib.request.Request(url, headers={"User-Agent": "open-data-client/1.0"})
    with urllib.request.urlopen(req, timeout=60) as resp:
        return resp.read()


def leaves(nodes: list[dict]):
    for n in nodes:
        if n.get("children"):
            yield from leaves(n["children"])
        elif n.get("period"):
            yield {k: n.get(k) for k in ("id", "code", "name_uz", "name_ru", "name_en", "period")}


def fetch(cache: Path) -> None:
    (cache / "data").mkdir(parents=True, exist_ok=True)
    catalog = list(leaves(json.loads(get(CATALOG_URL))))
    (cache / "catalog.json").write_text(json.dumps(catalog, ensure_ascii=False))
    failed: dict[int, str] = {}
    stop = threading.Event()  # manba javob bermay qolsa, so'rovlar to'xtatiladi
    in_row = 0

    def one(item: dict) -> None:
        nonlocal in_row
        path = cache / "data" / f"{item['id']}.json"
        if path.exists() or stop.is_set():
            return
        for attempt in range(3):
            try:
                doc = json.loads(get(DATASET_URL.format(item["id"])))[0]
                out = {
                    "meta": {m["name_uz"]: m["value_uz"] for m in doc["metadata"]
                             if not PRIVATE_META.search(m["name_uz"] or "")},
                    "rows": [{k: v for k, v in row.items() if k == "Code" or re.fullmatch(r"\d{4}", k)}
                             for row in doc["data"]],
                }
                tmp = path.with_suffix(".tmp")
                tmp.write_text(json.dumps(out, ensure_ascii=False))
                tmp.replace(path)
                failed.pop(item["id"], None)
                in_row = 0
                return
            except urllib.error.HTTPError as e:
                failed[item["id"]] = str(e.code)
                if e.code == 404:
                    return
            except Exception as e:  # noqa: BLE001 — bitta to'plam qolganlarini to'xtatmaydi
                failed[item["id"]] = repr(e)[:80]
            time.sleep(1.5 * (attempt + 1))
        in_row += 1
        if in_row >= 8:
            stop.set()

    with ThreadPoolExecutor(4) as pool:
        list(pool.map(one, (c for c in catalog if c["period"] in PERIODS)))
    print(f"katalog: {len(catalog)}, xato: {len(failed)} {failed or ''}{' — to`xtatildi' if stop.is_set() else ''}")


def number(v) -> float:
    if v is None:
        return float("nan")
    try:
        return float(str(v).replace("\xa0", "").replace(" ", "").replace(",", "."))
    except ValueError:
        return float("nan")


def clean(text: str | None) -> str:
    return re.sub(r"\s+", " ", text or "").strip()


def unit_of(meta: dict) -> str:
    return clean(next((v for k, v in meta.items() if "lchov birligi" in k and v), ""))


def match(cache: Path, data: Path) -> None:
    import numpy as np

    def table(path: Path) -> list[dict]:
        with path.open(encoding="utf-8", newline="") as f:
            return list(csv.DictReader(f))

    region = {r["soato"]: i for i, r in enumerate(table(data / "regions.csv"))}
    col = {str(y): i for i, y in enumerate(YEARS)}
    shape = (len(region), len(col))
    indicators = table(data / "indicators.csv")
    panel: dict[str, np.ndarray] = {}
    for o in table(data / "observations.csv"):
        if o["year"] in col:
            panel.setdefault(o["indicator"], np.full(shape, np.nan))[region[o["region"]], col[o["year"]]] = float(o["value"])

    catalog = {c["id"]: c for c in json.loads((cache / "catalog.json").read_text())}
    ids, cubes = [], []
    for path in sorted((cache / "data").glob("*.json"), key=lambda p: int(p.stem)):
        cube = np.full(shape, np.nan)
        for row in json.loads(path.read_text())["rows"]:
            r = region.get(str(row.get("Code")).strip())
            if r is not None:
                for y, v in row.items():
                    if y in col:
                        cube[r, col[y]] = number(v)
        if np.isfinite(cube).sum() >= MIN_CELLS and int(path.stem) in catalog:
            ids.append(int(path.stem))
            cubes.append(cube)
    stack = np.stack(cubes)
    pos = {d: i for i, d in enumerate(ids)}

    def compare(p):
        """Har bir to'plam uchun: aynan mos ulush, 5% ichidagi ulush, mediana farq, qamrov."""
        with np.errstate(all="ignore"):
            both = np.isfinite(stack) & np.isfinite(p) & ((p != 0) | (stack != 0))
            n = both.sum((1, 2))
            rel = np.where(both, np.abs(stack - p) / np.maximum(np.abs(p), 1e-12), np.nan)
            exact = (rel < EXACT).sum((1, 2)) / np.maximum(n, 1)
            near = (rel < 0.05).sum((1, 2)) / np.maximum(n, 1)
            med = np.array([np.nanmedian(x) if k else np.inf for x, k in zip(rel, n)])
            cover = np.minimum(n / max(1, (np.isfinite(p) & (p != 0)).sum()), 1)
        score = (exact + 0.25 * near - 2 * np.minimum(med, 1)) * cover
        score[n < MIN_CELLS] = -np.inf
        return score, exact, rel, both

    out, control, hit, unmatched = [], 0, 0, []
    for ind in indicators:
        code = ind["code"]
        if code not in panel:
            continue
        score, exact, rel, both = compare(panel[code])
        best = ids[int(np.argmax(score))]
        sheet = re.search(r"_sdmx_(\d+)$", ind["source_sheet"])
        if sheet:
            dataset = int(sheet[1])
            control += 1
            hit += best == dataset
        else:
            dataset = REVIEWED.get(code, best)
        i = pos[dataset]
        years = [y for y, c in zip(YEARS, range(shape[1])) if both[i, :, c].sum() >= 10
                 and np.nanmean(rel[i, :, c][both[i, :, c]] < EXACT) >= 0.95]
        if sheet:
            kind = "sheet"
        elif exact[i] >= 0.95:
            kind = "exact"
        elif years:
            kind = "revised"
        elif code in REVIEWED or np.nanmedian(rel[i]) < 0.15:
            kind = "series"
        else:
            unmatched.append(code)
            continue
        c = catalog[dataset]
        meta = json.loads((cache / "data" / f"{dataset}.json").read_text())["meta"]
        out.append({
            "indicator": code, "dataset": dataset, "match": kind, "exact_share": f"{exact[i]:.3f}",
            "exact_years": len(years), "last_exact_year": years[-1] if years else "",
            "name_uz": clean(c["name_uz"]), "name_ru": clean(c["name_ru"]),
            "name_en": clean(c["name_en"]), "unit_uz": unit_of(meta),
        })

    with (data / "siat_bindings.csv").open("w", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(f, fieldnames=list(out[0]), lineterminator="\n")
        w.writeheader()
        w.writerows(out)

    # Nomi noma'lum indikatorlar rasmiy nom va birlikni oladi; kod, qiymat va yo'nalganlik o'zgarmaydi.
    official = {b["indicator"]: b for b in out}
    named = 0
    for ind in indicators:
        b = official.get(ind["code"])
        if b and UNKNOWN in ind["name_uz"]:
            unit = b["unit_uz"].replace("so`m", "so‘m").removesuffix(" hisobida")
            if "o‘sish sur" in b["name_uz"]:
                unit = "o'tgan yilga nisbatan, %"
            elif unit.lower() in ("foiz", "foizda"):
                unit = "%"
            ind["name_uz"], ind["unit_uz"] = b["name_uz"], unit[:1].lower() + unit[1:]
            named += 1
    with (data / "indicators.csv").open("w", encoding="utf-8", newline="") as f:
        w = csv.DictWriter(f, fieldnames=list(indicators[0]), lineterminator="\n")
        w.writeheader()
        w.writerows(indicators)

    kinds: dict[str, int] = {}
    for b in out:
        kinds[b["match"]] = kinds.get(b["match"], 0) + 1
    print(f"nazorat (raqami ma'lum): {hit}/{control} qiymat bo'yicha birinchi o'rinda topildi")
    print(f"bog'landi: {len(out)} {kinds}; nom berildi: {named}; topilmadi: {unmatched or 'yo`q'}")


def main() -> None:
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("command", choices=["fetch", "match"])
    ap.add_argument("--cache", type=Path, default=Path("var/siat"))
    ap.add_argument("--data", type=Path, default=Path("data"))
    args = ap.parse_args()
    if args.command == "fetch":
        fetch(args.cache)
    else:
        match(args.cache, args.data)


if __name__ == "__main__":
    main()
