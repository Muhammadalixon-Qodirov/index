"""Anomaliyalar: kutilgan oraliqdan chiqqan yoki keskin o'zgargan qiymatlar.

Kutilgan qiymat = hududning o'tgan yilgi qiymati + shu yilda barcha hududlarga xos (mediana) o'zgarish.
Og'ish hudud va indikatorning odatdagi tebranishi bilan o'lchanadi (mediana/MAD — bitta xato qiymat
o'lchovning o'zini buzmaydi). Qiymat hech qachon o'zgartirilmaydi, faqat operatorga ko'rsatiladi.
"""

from __future__ import annotations

from dataclasses import dataclass

import numpy as np

Array = np.ndarray
THRESHOLD = 8.0  # odatdagi tebranishdan necha marta katta og'ish belgilanadi
BREAK_THRESHOLD = 8.0
MIN_REGIONS = 8  # shu yilda taqqoslash uchun kerakli hududlar
SMALL_COUNT = 30  # sanoqda (OTT soni va h.k.) undan kichik sonlarning tebranishi tabiiy
FLOOR = 0.03  # 3% dan kichik tebranish "odatdagi" hisoblanadi


@dataclass
class Anomaly:
    region: int | None  # panel indeksi; None — barcha hududlar birdan siljigan
    year: int  # panel indeksi
    kind: str  # spike — keyingi yil qaytgan, shift — sakrash, break — umumiy uzilish
    value: float
    expected: float
    lo: float
    hi: float
    score: float


def _mad(x: Array, axis: int | None = None) -> Array:
    centre = np.nanmedian(x, axis=axis, keepdims=True)
    return 1.4826 * np.nanmedian(np.abs(x - centre), axis=axis)


def detect(values: Array) -> list[Anomaly]:
    """values: [hudud, yil], kuzatuv yo'q — NaN."""
    known = values[np.isfinite(values)]
    if known.size < 30 or np.ptp(known) == 0:
        return []
    if known.min() > 0:
        x, back = np.log(values), np.exp
    else:
        # Nol bor: asinh katta sonlarda logarifm, nol atrofida chiziqli — hududlar ko'lami farqi buzmaydi.
        unit = float(np.quantile(np.abs(known[known != 0]), 0.1))
        x, back = np.arcsinh(values / unit), lambda v: np.sinh(v) * unit
    counts = bool((known == np.round(known)).all())
    d = np.diff(x, axis=1)
    enough = np.isfinite(d).sum(axis=0) >= MIN_REGIONS
    d[:, ~enough] = np.nan
    if enough.sum() < 4:
        return []
    with np.errstate(all="ignore"):
        common = np.array([np.median(c[np.isfinite(c)]) if ok else np.nan for c, ok in zip(d.T, enough, strict=True)])
    e = d - common

    out: list[Anomaly] = []
    centre = float(np.nanmedian(common))
    spread = max(float(_mad(common)), FLOOR)
    broken = set()
    for t in np.flatnonzero(enough):
        z = abs(common[t] - centre) / spread
        if z > BREAK_THRESHOLD and abs(common[t]) > np.log(1.5):
            broken.add(t)
            pair = np.isfinite(d[:, t])
            prev = float(np.median(x[pair, t]))
            lim = BREAK_THRESHOLD * spread
            out.append(Anomaly(None, t + 1, "break", float(np.median(values[pair, t + 1])), float(back(prev + centre)),
                               float(back(prev + centre - lim)), float(back(prev + centre + lim)), float(z)))

    overall = float(_mad(e))
    for r in range(len(x)):
        row = e[r]
        if np.isfinite(row).sum() < 4:
            continue
        scale = max(float(np.hypot(_mad(row), overall) / np.sqrt(2)), FLOOR)
        z = row / scale
        t = 0
        while t < len(z):
            if np.isfinite(z[t]) and abs(z[t]) > THRESHOLD and t not in broken:
                nxt = z[t + 1] if t + 1 < len(z) else np.nan
                returned = np.isfinite(nxt) and nxt * z[t] < 0 and abs(nxt) > abs(z[t]) / 2
                want, lim = x[r, t] + common[t], THRESHOLD * scale
                value, expected = float(values[r, t + 1]), float(back(want))
                if not (counts and max(abs(value), abs(expected)) < SMALL_COUNT):
                    out.append(Anomaly(r, t + 1, "spike" if returned else "shift", value, expected,
                                       float(back(want - lim)), float(back(want + lim)), float(abs(z[t]))))
                t += 2 if returned else 1  # qaytish o'zi alohida anomaliya emas
            else:
                t += 1
    return sorted(out, key=lambda a: -a.score)


def evaluate(panels: list[Array], factors: tuple[float, ...] = (1.5, 2.0, 5.0, 10.0), n: int = 200) -> dict:
    """Aniqlash sifati: tasodifiy katakka sun'iy xato (qiymat × f) kiritib, topilgan ulushni o'lchaydi."""
    rng = np.random.default_rng(0)
    usable = [p for p in panels if np.isfinite(p).sum() > 100 and np.nanmin(p) > 0]
    cells = sum(int(np.isfinite(p).sum()) for p in panels)
    flagged = sum(a.region is not None for p in panels for a in detect(p))
    recall = {}
    if usable:
        for f in factors:
            hit = 0
            for _ in range(n):
                p = usable[rng.integers(len(usable))].copy()
                r, t = rng.integers(p.shape[0]), rng.integers(1, p.shape[1])
                while not np.isfinite(p[r, t - 1 : t + 1]).all():
                    r, t = rng.integers(p.shape[0]), rng.integers(1, p.shape[1])
                p[r, t] *= f
                hit += any(a.region == r and a.year == t for a in detect(p))
            recall[str(f)] = hit / n
    return {"cells": cells, "flagged": flagged, "flagged_share": flagged / max(cells, 1), "recall_by_factor": recall}
