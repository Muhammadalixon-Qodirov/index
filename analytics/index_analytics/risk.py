"""Xavf zonalari: past natija, salbiy tendensiya va yuqori tarqoqlik birga tahlil qilinadi (TT)."""

from __future__ import annotations

from dataclasses import dataclass

import numpy as np
from scipy import stats

from .data import Panel

Array = np.ndarray
LOW_QUANTILE = 0.25  # hududlarning eng past choragi
TREND_YEARS = 6  # oxirgi 6 nuqta — 5 yillik o'zgarish


@dataclass
class Zone:
    region: int
    direction: str | None
    level: str
    score: float
    trend: float
    dispersion: float
    reasons: list[str]
    evidence: list[dict]


def slope(v: Array) -> float:
    """Teil–Sen qiyaligi: bitta keskin yil trendni o'zgartirib yubormaydi."""
    return float(stats.theilslopes(v[-TREND_YEARS:])[0])


def level(reasons: list[str]) -> str | None:
    if "low" not in reasons:
        return None  # yuqori natijali hudud xavf zonasi emas
    return {1: "watch", 2: "medium", 3: "high"}[len(reasons)]


def run(p: Panel) -> list[Zone]:
    ok = [i for i in range(len(p.directions)) if np.isfinite(p.scores[i]).all()]
    last = p.scores[:, :, -1]
    cv = {i: float(last[i].std(ddof=1) / last[i].mean()) if last[i].mean() > 0 else 0.0 for i in ok}
    typical_cv = float(np.median(list(cv.values())))
    inner = last[ok].std(axis=0, ddof=1)  # hududning o'z yo'nalishlari orasidagi farq
    out = []

    def zone(r: int, d: str | None, s: Array, dispersion: float, usual: float, evidence: list[dict]) -> None:
        trend = slope(s[r])
        reasons = [name for name, hit in (("low", s[r, -1] <= np.quantile(s[:, -1], LOW_QUANTILE)),
                                          ("falling", trend < 0), ("dispersed", dispersion > usual)) if hit]
        if (lv := level(reasons)) is not None:
            out.append(Zone(p.regions[r], d, lv, float(s[r, -1]), trend, dispersion, reasons, evidence))

    back = min(TREND_YEARS, len(p.years))
    for r in range(len(p.regions)):
        weak = sorted(ok, key=lambda i: last[i, r])[:3]
        zone(r, None, p.hithi, float(inner[r]), float(np.median(inner)), [
            {"direction": p.directions[i], "score": float(last[i, r]), "national_mean": float(last[i].mean()),
             "trend": slope(p.scores[i, r])} for i in weak])
        for i in ok:
            d = p.directions[i]
            items = [x for x in p.indicators if x.direction == d and np.isfinite(x.scores[r]).all()]
            # Asos: eng past ballli uchta indikator.
            items.sort(key=lambda x: (x.scores[r, -1], x.code))
            zone(r, d, p.scores[i], cv[i], typical_cv, [
                {"indicator": x.code, "name": x.name, "value": finite(x.values[r, -1]), "score": float(x.scores[r, -1]),
                 "national_mean": float(np.nanmean(x.scores[:, -1])),
                 "change": float(x.scores[r, -1] - x.scores[r, -back])} for x in items[:3]])
    order = {"high": 0, "medium": 1, "watch": 2}
    return sorted(out, key=lambda z: (z.direction is not None, order[z.level], z.score))


def finite(v: float) -> float | None:
    return float(v) if np.isfinite(v) else None
