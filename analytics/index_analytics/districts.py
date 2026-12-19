"""Tumanlarni o'ziga o'xshash tumanlar bilan solishtirish va yetishmovchilikni baholash.

Har bir tuman uchun turi (tuman yoki shahar) bir xil, aholisi, zichligi va shahar aholisi ulushi
eng yaqin PEERS ta tuman topiladi. Me'yor — ularning medianasi, ya'ni haqiqatda erishilgan daraja.
"""

from __future__ import annotations

from dataclasses import dataclass

import numpy as np

from .data import Districts

Array = np.ndarray
PEERS = 10
TOLERANCE = 0.10  # medianadan 10% gacha farq — odatdagi holat
# Yil sayin keskin tebranadigan ko'rsatkichlar uch yillik o'rtacha bilan olinadi.
SMOOTH = {"INFANT_DEATHS": 3, "INVESTMENT": 3, "NEW_HOUSING": 3}


@dataclass
class Gap:
    district: int
    metric: str
    year: int
    value: float
    benchmark: float
    ratio: float | None
    position: float
    shortage: float | None
    status: str


def peers(d: Districts) -> tuple[Array, Array]:
    """[tuman, PEERS] indekslar va masofalar."""
    x = np.column_stack([np.log(d.population), np.log(d.density), d.urban / 100])
    x = (x - x.mean(axis=0)) / x.std(axis=0)
    dist = np.linalg.norm(x[:, None] - x[None], axis=2)
    dist[d.is_city[:, None] != d.is_city[None]] = np.inf
    np.fill_diagonal(dist, np.inf)
    idx = np.argsort(dist, axis=1, kind="stable")[:, :PEERS]
    return idx, np.take_along_axis(dist, idx, axis=1)


def gaps(d: Districts, idx: Array) -> list[Gap]:
    out = []
    for m in d.metrics:
        v = d.values[m.code]
        years = np.flatnonzero(np.isfinite(v).any(axis=0))
        if not years.size:
            continue
        last = years[-1]
        window = v[:, last - SMOOTH.get(m.code, 1) + 1 : last + 1]
        now = np.where(np.isfinite(v[:, last]), np.nanmean(np.where(np.isfinite(window), window, np.nan), axis=1)
                       if np.isfinite(window).any(axis=1).all() else v[:, last], np.nan)
        for i, code in enumerate(d.codes):
            ref = now[idx[i]]
            ref = ref[np.isfinite(ref)]
            if not np.isfinite(now[i]) or ref.size < PEERS // 2:
                continue
            bench = float(np.median(ref))
            good = 1 if m.orientation == "P" else -1
            lead = good * (now[i] - bench)  # > 0 — o'xshashlardan yaxshi
            limit = TOLERANCE * abs(bench)
            status = "behind" if lead < -limit else "ahead" if lead > limit else "typical"
            shortage = None
            if m.gap_scale and lead < 0:
                shortage = float(-lead * d.population[i] * 1000 / m.gap_scale)
            # Teng qiymatlar yarim hisoblanadi: hamma bir xil bo'lsa, o'rin 0,5.
            position = float((good * ref < good * now[i]).mean() + 0.5 * (ref == now[i]).mean())
            out.append(Gap(code, m.code, d.years[last], float(now[i]), bench,
                           float(now[i] / bench) if bench else None, position, shortage, status))
    return out
