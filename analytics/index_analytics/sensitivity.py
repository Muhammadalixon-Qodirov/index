"""Sezgirlik tahlili (TT, metodologiya 12-band): reyting hisoblash usuliga qanchalik bog'liq."""

from __future__ import annotations

from dataclasses import dataclass

import numpy as np
from scipy import stats

from .data import Panel

Array = np.ndarray
DRAWS = 2000


@dataclass
class Result:
    method: str
    spearman: float
    kendall: float
    max_shift: int
    detail: dict


def geometric(scores: Array, epsilon: float, weights: Array | None = None) -> Array:
    """scores: [yo'nalish, hudud]; bo'sh yo'nalish hisobga olinmaydi (yadrodagi qoida)."""
    w = np.ones(len(scores)) if weights is None else weights
    ok = np.isfinite(scores)
    logs = np.where(ok, np.log(np.maximum(np.where(ok, scores, 1), epsilon)), 0)
    return np.exp((w[:, None] * logs).sum(axis=0) / (w[:, None] * ok).sum(axis=0))


def ranks(v: Array) -> Array:
    return stats.rankdata(-v, method="min").astype(int)


def pca_weights(scores: Array) -> Array | None:
    """Vaznlar — xos qiymati 1 dan katta komponentalardagi yuklamalar (OECD qo'llanmasi usuli).

    Faqat barcha hudud va yillarda balli bor yo'nalishlar qatnashadi, qolganining vazni nol: aks holda
    komponentalar ma'lumoti to'liq bitta-ikkita hududdan hisoblanardi. Ikkitadan kam bo'lsa — None.
    """
    full = np.isfinite(scores).all(axis=(1, 2))
    if full.sum() < 2:
        return None
    x = scores[full].reshape(int(full.sum()), -1).T
    sd = x.std(axis=0)
    z = (x - x.mean(axis=0)) / np.where(sd > 0, sd, 1)
    value, vector = np.linalg.eigh(np.cov(z.T))
    keep = value > 1
    w = (vector[:, keep] ** 2) @ value[keep]
    out = np.zeros(len(scores))
    out[full] = w / w.sum()
    return out


def deprivation(ext: dict[str, Array]) -> Array | None:
    """Ko'p o'lchovli mahrumlik: salomatlik, ta'lim va turmush sharoiti teng vaznda (0 — mahrumlik yo'q).

    Hududlar kesimida rasmiy ko'p o'lchovli kambag'allik indeksi e'lon qilinmagan, shuning uchun
    uning uch o'lchovi ochiq ko'rsatkichlardan tiklanadi. Bu yaqinlashma, rasmiy indeks emas.
    """
    dims = {"health": (("AS-018", 1), ("AS-015", 1)), "education": (("TI-002", -1),),
            "living": (("UJ-018", -1), ("UJ-020", -1), ("UJ-022", -1))}
    parts = []
    for items in dims.values():
        cols = []
        for code, sign in items:
            v = latest(ext[code])
            if v is None or np.ptp(v) == 0:
                return None
            v = sign * v
            cols.append((v - v.min()) / np.ptp(v))
        parts.append(np.mean(cols, axis=0))
    return np.mean(parts, axis=0)


def size_dependent(values: Array, population: Array) -> bool:
    """Indikator aholi soniga deyarli mutanosibmi: log–log qiyalik 0,5 dan, R² 0,5 dan katta."""
    if not (np.nan_to_num(values, nan=1) >= 0).all():
        return False
    with np.errstate(all="ignore"):
        ok = np.isfinite(values) & (values > 0) & np.isfinite(population)
        mean = np.array([np.mean(np.log(v[k])) if k.any() else np.nan for v, k in zip(values, ok, strict=True)])
        size = np.array([np.mean(np.log(v[k])) if k.any() else np.nan for v, k in zip(population, ok, strict=True)])
    keep = np.isfinite(mean)
    if keep.sum() < 10 or np.ptp(mean[keep]) == 0:
        return False
    fit = stats.linregress(size[keep], mean[keep])
    return bool(fit.slope > 0.5 and fit.rvalue**2 > 0.5)


def per_capita(p: Panel) -> tuple[Array, list[str]]:
    """Oxirgi yil yo'nalish ballari: kattalikka bog'liq indikatorlar aholi jon boshiga keltirilgan.

    Qolgan qadamlar yadrodagidek: P5–P95 oralig'i bo'yicha 0–100 ball, yo'nalish ichida o'rtacha.
    Aholi sonining o'zi (UJ-002) va optimal qiymatli indikatorlar o'zgartirilmaydi.
    """
    population = p.external["UJ-002"]
    scores, sized = {d: [] for d in p.directions}, []
    for i in p.indicators:
        last = i.scores[:, -1]
        if i.orientation != "U" and i.code != "UJ-002" and size_dependent(i.values, population):
            rate = i.values / population
            lo, hi = np.nanpercentile(rate, [5, 95])
            year = np.flatnonzero(np.isfinite(rate).any(axis=0))[-1]
            if hi > lo:
                last = np.clip((rate[:, year] - lo) / (hi - lo), 0, 1) * 100
                last = 100 - last if i.orientation == "N" else last
                sized.append(i.code)
        scores[i.direction].append(last)
    out = np.full((len(p.directions), len(p.regions)), np.nan)
    for i, d in enumerate(p.directions):
        if scores[d]:
            x = np.array(scores[d])
            n = np.isfinite(x).sum(axis=0)
            out[i, n > 0] = np.nansum(x, axis=0)[n > 0] / n[n > 0]
    return out, sized


def latest(values: Array) -> Array | None:
    """Barcha hududlarda qiymati bor oxirgi yil."""
    full = np.flatnonzero(np.isfinite(values).all(axis=0) & (np.nanmax(np.abs(np.nan_to_num(values)), axis=0) > 0))
    return values[:, full[-1]] if full.size else None


def run(p: Panel) -> list[Result]:
    last = p.scores[:, :, -1]
    base = geometric(last, p.epsilon)
    base_rank = ranks(base)
    out = []

    def add(method: str, v: Array, **extra: object) -> None:
        r = ranks(v)
        out.append(Result(method, float(stats.spearmanr(base, v).statistic), float(stats.kendalltau(base, v).statistic),
                          int(np.abs(r - base_rank).max()),
                          {"regions": [{"soato": s, "value": float(x), "rank": int(k), "base_rank": int(b)}
                                       for s, x, k, b in zip(p.regions, v, r, base_rank, strict=True)], **extra}))

    add("arithmetic", np.nanmean(last, axis=0))
    if (w := pca_weights(p.scores)) is not None:
        add("pca", geometric(last, p.epsilon, w), weights=dict(zip(p.directions, map(float, w), strict=True)))
    for i, d in enumerate(p.directions):
        add(f"without_{d}", geometric(np.delete(last, i, axis=0), p.epsilon))

    # Tasodifiy vaznlar: hudud o'rnining ishonch oralig'i.
    rng = np.random.default_rng(0)
    sim = np.array([ranks(geometric(last, p.epsilon, x)) for x in rng.dirichlet(np.full(len(last), 4.0), DRAWS)])
    lo, mid, hi = np.percentile(sim, [5, 50, 95], axis=0)
    add("random_weights", -mid, draws=DRAWS,
        rank_interval=[{"soato": s, "lo": float(a), "hi": float(b)} for s, a, b in zip(p.regions, lo, hi, strict=True)])

    if (dep := deprivation(p.external)) is not None:
        add("deprivation_proxy", -dep, indicators=["AS-015", "AS-018", "TI-002", "UJ-018", "UJ-020", "UJ-022"],
            note="Rasmiy hududiy ko'p o'lchovli kambag'allik indeksi yo'q: ochiq ko'rsatkichlardan tiklangan")
    if (poverty := latest(p.external["KM-001"])) is not None:
        add("poverty_rate", -poverty, note="Rasmiy kambag'allik darajasi (KM-001)")
    if (population := latest(p.external["UJ-002"])) is not None:
        add("population", population, note="Nazorat: indeks hududning katta-kichikligini o'lchamasligi kerak")
        scores, sized = per_capita(p)
        add("per_capita", geometric(scores, p.epsilon), size_dependent=sized,
            population_spearman=float(stats.spearmanr(population, geometric(scores, p.epsilon)).statistic),
            note="Hudud kattaligiga bog'liq indikatorlar aholi soniga bo'lib hisoblangan")
    return out
