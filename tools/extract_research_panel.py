"""Tadqiqot dashbordlaridan INDEX ma'lumot paketini yig'adi.

Kirish (loyiha tadqiqot guruhi tayyorlagan, oraliq hisobotda tilga olingan):
  --raw      HITHI_Dashboard.html        — 12 yo'nalish, 181 indikator, xom qiymatlar
  --results  HITHI_ITI_Dashboard.html    — normallashtirilgan ballar, yo'nalish ballari,
                                            HITHI, ITI va dispersiya komponentlari

Chiqish (data/ ichida):
  indicators.csv, observations.csv           — indikatorlar reyestri va xom panel (uzun format)
  reference/report_v1.json                   — oraliq hisobot nazorat qiymatlari (regressiya testi uchun)

Faqat standart kutubxona ishlatiladi:
  python tools/extract_research_panel.py --raw ... --results ... --out data
"""

from __future__ import annotations

import argparse
import csv
import json
import re
import statistics
from pathlib import Path

DIRECTION_ORDER = ["TI", "DM", "AS", "MB", "UJ", "HI", "KM", "IS", "EK", "AM", "XJ", "RI"]

# Hudud nomi (dashbordlardagi yozilishi) -> MHOBT (SOATO) kodi
REGION_SOATO = {
    "Qoraqalpog'iston Respublikasi": 1735,
    "Andijon viloyati": 1703,
    "Buxoro viloyati": 1706,
    "Jizzax viloyati": 1708,
    "Qashqadaryo viloyati": 1710,
    "Navoiy viloyati": 1712,
    "Namangan viloyati": 1714,
    "Samarqand viloyati": 1718,
    "Surxondaryo viloyati": 1722,
    "Sirdaryo viloyati": 1724,
    "Toshkent viloyati": 1727,
    "Farg'ona viloyati": 1730,
    "Xorazm viloyati": 1733,
    "Toshkent shahri": 1726,
}

# Manba varaqlarining bir qismida hududlar qisqa yozilgan. Oraliq hisobot hisobida bu
# yozuvlar hududga bog'lanmagan (natijada 13 hudud neytral 50 ball olgan). INDEX ularni
# SOATO bo'yicha tiklaydi, lekin `in_report=0` belgisi bilan — hisobotni qayta hosil
# qilish (metodologiya 1.0) faqat `in_report=1` kuzatuvlardan foydalanadi.
REGION_ALIASES = {
    "Qoraqalpog'iston Resp.": 1735,
    "Andijon": 1703,
    "Buxoro": 1706,
    "Jizzax": 1708,
    "Qashqadaryo": 1710,
    "Navoiy": 1712,
    "Namangan": 1714,
    "Samarqand": 1718,
    "Surxondaryo": 1722,
    "Sirdaryo": 1724,
    "Toshkent vil.": 1727,
    "Farg'ona": 1730,
    "Xorazm": 1733,
}

# Hudud nomi o'rniga varaqda turgan yig'ma qatorlar (dispersiya, izoh) — kuzatuv emas
def _is_region_label(name: str) -> bool:
    return name in REGION_SOATO or name in REGION_ALIASES


def _embedded_object(html: str, var: str) -> dict:
    """`const VAR = {...}` JS literalini (yoki tayyor JSON faylni) o'qiydi."""
    if html.lstrip().startswith("{"):
        return json.loads(re.sub(r"\bNaN\b", "null", html))
    start = html.index(f"const {var} = ") + len(f"const {var} = ")
    depth, quote, escaped = 0, None, False
    for pos in range(start, len(html)):
        ch = html[pos]
        if quote:
            if escaped:
                escaped = False
            elif ch == "\\":
                escaped = True
            elif ch == quote:
                quote = None
            continue
        if ch in "\"'`":
            quote = ch
        elif ch in "{[":
            depth += 1
        elif ch in "}]":
            depth -= 1
            if depth == 0:
                text = html[start : pos + 1]
                text = re.sub(r"\bNaN\b", "null", text)
                return json.loads(text)
    raise ValueError(f"{var} topilmadi")


_TITLE_RE = re.compile(r"^\s*(?:#\d+\s*[—-]\s*)?(?:\d+-ilova\.\s*)?(?P<name>.*?)\s*(?:\((?P<unit>[^()]*)\))?\s*$", re.I)


# U-tipli (optimal nuqtaga ega) indikatorlar uchun metodologik optimumlar
# (oraliq hisobot, 2.2.3-jadval). Ro'yxatda bo'lmasa — panel medianasi olinadi.
OPTIMA = {"AS-003": 23.2, "AS-004": 24.5, "AS-005": 21.5, "UJ-001": 7044.6, "HI-001": 7044.6}


def split_title(title: str) -> tuple[str, str]:
    m = _TITLE_RE.match(title)
    name = (m.group("name") if m else title).strip()
    unit = (m.group("unit") or "").strip() if m else ""
    name = re.sub(r"\s*\(📍[^)]*\)", "", name).strip()
    if unit.lower() in {"jami", "shahar", "qishloq", "erkaklar", "ayollar"}:
        name, unit = f"{name} ({unit})", ""
    return name, unit


def fill_row(values: list[float | None]) -> list[float | None]:
    """Ichki bo'shliq — chiziqli interpolyatsiya, chetdagisi — eng yaqin qiymat."""
    known = [(i, v) for i, v in enumerate(values) if v is not None]
    if not known:
        return list(values)
    out: list[float | None] = []
    for i in range(len(values)):
        if values[i] is not None:
            out.append(values[i])
            continue
        left = max((k for k in known if k[0] < i), default=None, key=lambda k: k[0])
        right = min((k for k in known if k[0] > i), default=None, key=lambda k: k[0])
        if left and right:
            (i0, v0), (i1, v1) = left, right
            out.append(v0 + (v1 - v0) * (i - i0) / (i1 - i0))
        else:
            out.append((left or right)[1])
    return out


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--raw", required=True, type=Path)
    ap.add_argument("--results", required=True, type=Path)
    ap.add_argument("--out", required=True, type=Path)
    args = ap.parse_args()

    raw = _embedded_object(args.raw.read_text(encoding="utf-8"), "HITHI_DATA")
    res = _embedded_object(args.results.read_text(encoding="utf-8"), "DATA")
    regions: list[str] = res["regions"]
    years: list[int] = res["years"]
    unknown = [r for r in regions if r not in REGION_SOATO]
    if unknown:
        raise SystemExit(f"SOATO kodi yo'q: {unknown}")

    out = args.out
    (out / "reference").mkdir(parents=True, exist_ok=True)

    indicator_rows, obs_rows = [], []
    for d_idx, direction in enumerate(raw["directions"]):
        dcode = DIRECTION_ORDER[d_idx]
        for ordinal, item in enumerate(direction["indicators_data"], start=1):
            code = f"{dcode}-{ordinal:03d}"
            short = f"{dcode}-{ordinal}"
            name, unit = split_title(item["title"])
            computed = res["indicators"].get(short)
            per_region = item["regions"] or {}
            is_static = bool(item.get("static"))

            all_years = sorted({int(y) for v in per_region.values() if isinstance(v, dict) for y in v})
            seen: dict[tuple[int, int], int] = {}
            for rname, series in per_region.items():
                if not _is_region_label(rname) or not isinstance(series, dict):
                    continue
                in_report = 1 if rname in REGION_SOATO else 0
                soato = REGION_SOATO.get(rname) or REGION_ALIASES[rname]
                for y, v in series.items():
                    if v is None:
                        continue
                    key = (soato, int(y))
                    if key in seen:
                        if seen[key] != v:
                            raise SystemExit(f"{code} {key}: ziddiyatli qiymatlar")
                        continue
                    seen[key] = v
                    obs_rows.append((code, soato, int(y), v, in_report))

            placeholder = bool(re.fullmatch(r"\d+-ILOVA", name, re.I))
            covered = len({s for s, _ in seen})
            if computed:
                status, reason = "active", ""
            elif placeholder:
                status, reason = "excluded", "Indikator nomi va qiymatlari manbada aniqlanmagan"
            elif is_static:
                status, reason = "excluded", "Faqat respublika darajasidagi qiymat — hududlar kesimi yo'q"
            elif covered == 0:
                status, reason = "excluded", "Hududlar bo'yicha qiymatlar mavjud emas"
            else:
                status, reason = "excluded", "To'liqlik mezoni bajarilmagan"

            optimum = ""
            if computed and computed["orientation"] == "U" and code in OPTIMA:
                optimum = OPTIMA[code]
            elif computed and computed["orientation"] == "U":
                panel = []
                for rname in regions:
                    s = per_region.get(rname)
                    row = [s.get(str(y)) if isinstance(s, dict) else None for y in years]
                    panel.extend(v for v in fill_row(row) if v is not None)
                optimum = round(statistics.median(panel), 6) if panel else ""

            indicator_rows.append({
                "code": code,
                "direction": dcode,
                "ordinal": ordinal,
                "name_uz": name if not placeholder else f"{dcode} {ordinal}-indikator (aniqlanmagan)",
                "unit_uz": unit,
                "orientation": (computed or {}).get("orientation", "P"),
                "optimum": optimum,
                "status": status,
                "exclusion_reason": reason,
                "regional_coverage": covered,
                "first_year": all_years[0] if all_years else "",
                "last_year": all_years[-1] if all_years else "",
                "source_sheet": item.get("sheet_name") or "",
            })

    with (out / "indicators.csv").open("w", newline="", encoding="utf-8") as fh:
        w = csv.DictWriter(fh, fieldnames=list(indicator_rows[0].keys()), lineterminator="\n")
        w.writeheader()
        w.writerows(indicator_rows)

    obs_rows.sort(key=lambda r: (r[0], r[1], r[2]))
    with (out / "observations.csv").open("w", newline="", encoding="utf-8") as fh:
        w = csv.writer(fh, lineterminator="\n")
        w.writerow(["indicator", "region", "year", "value", "in_report"])
        w.writerows(obs_rows)

    soato = [REGION_SOATO[r] for r in regions]
    directions = [c for c, _ in res["directions"]]
    reference = {
        "source": "Oraliq hisobot AL-9124104362 (OTT-2026), 2.2-paragraf — tadqiqot hisob-kitoblari",
        "methodology": "1.0",
        "regions": soato,
        "years": years,
        "goalposts": {
            f"{k.split('-')[0]}-{int(k.split('-')[1]):03d}": {"p5": v["p5"], "p95": v["p95"], "orientation": v["orientation"]}
            for k, v in res["indicators"].items()
        },
        "direction_scores": {d: res["S"][d] for d in directions},
        "hithi": res["HITHI"],
        "iti": res["ITI"],
        "dispersion": res["dispersion"],
        "dispersion_normalized": res["norm_dispersion"],
    }
    (out / "reference" / "report_v1.json").write_text(
        json.dumps(reference, ensure_ascii=False, separators=(",", ":")), encoding="utf-8"
    )

    active = sum(1 for r in indicator_rows if r["status"] == "active")
    restored = sum(1 for r in obs_rows if not r[4])
    print(f"indikatorlar: {len(indicator_rows)} (hisobda {active}), kuzatuvlar: {len(obs_rows)}"
          f" (shundan qisqa nomdan tiklangan: {restored})")
    for r in indicator_rows:
        if r["status"] != "active":
            print(f"  chiqarilgan {r['code']}: {r['name_uz'][:50]} — {r['exclusion_reason']}")


if __name__ == "__main__":
    main()
