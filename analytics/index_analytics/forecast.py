"""Prognoz: HITHI, yo'nalish ballari va ITI uchun 1–3 yil oldinga.

Qatorlar qisqa (15 yil), shuning uchun nomzodlar ataylab sodda. Qaysi model ishlatilishini ma'lumot
hal qiladi: modellar orqaga qarab sinaladi, g'olib SELECTION_END gacha bo'lgan yillarda tanlanadi,
sifati esa tanlovda ko'rilmagan keyingi yillarda o'lchanadi. "Oxirgi qiymat o'zgarmaydi" degan oddiy
usul (naive) ham nomzod: undan yaxshisi topilmasa, o'sha ishlatiladi.
"""

from __future__ import annotations

import itertools
from collections.abc import Callable
from dataclasses import dataclass

import numpy as np
from scipy import stats
from sklearn.ensemble import GradientBoostingRegressor
from sklearn.linear_model import Ridge
from sklearn.pipeline import make_pipeline
from sklearn.preprocessing import StandardScaler

Array = np.ndarray
HORIZONS = 3
MIN_TRAIN = 7  # birinchi sinov nuqtasidan oldingi yillar
SELECTION_END = 2020
MIN_YEARS = 10  # TT: kamida 10 yillik qator
MIN_GAIN = 0.05  # murakkab model oddiy usuldan kamida shuncha yaxshi bo'lishi kerak, aks holda farq — tasodif
CONFORMAL_MIN = 40  # shundan kam xato bo'lsa, interval t-taqsimotdan olinadi

# Model: (qatorlar [n, yil], guruhlar [n], gorizont) -> prognoz [n]
Model = Callable[[Array, Array, int], Array]


def naive(s: Array, _g: Array, _h: int) -> Array:
    return s[:, -1].copy()


def drift(s: Array, _g: Array, h: int) -> Array:
    return s[:, -1] + h * (s[:, -1] - s[:, 0]) / (s.shape[1] - 1)


def linear(s: Array, _g: Array, h: int) -> Array:
    window = min(s.shape[1], 8)
    x = np.arange(window) - (window - 1) / 2
    tail = s[:, -window:]
    slope = tail @ x / (x @ x)
    return tail.mean(axis=1) + slope * (x[-1] + h)


def holt(s: Array, _g: Array, h: int) -> Array:
    """So'nuvchi trendli Holt; silliqlash parametrlari barcha qatorlar uchun umumiy."""
    best, out = np.inf, s[:, -1]
    for a, b, phi in itertools.product((0.3, 0.5, 0.7, 0.9), (0.05, 0.2, 0.4), (0.7, 0.85, 0.95)):
        level, trend = s[:, 0], s[:, 1] - s[:, 0]
        sse = 0.0
        for t in range(1, s.shape[1]):
            pred = level + phi * trend
            if t > 1:
                sse += float(((s[:, t] - pred) ** 2).sum())
            new = a * s[:, t] + (1 - a) * pred
            trend = b * (new - level) + (1 - b) * phi * trend
            level = new
        if sse < best:
            best, out = sse, level + trend * sum(phi**i for i in range(1, h + 1))
    return out


def _features(s: Array, g: Array, t: int) -> Array:
    """t-yil oxirida ma'lum bo'lgan belgilar; keyingi yillar ishlatilmaydi.

    Guruhning umumiy o'zgarishi belgi sifatida olinmaydi: u yiliga bitta qiymat, 5–10 yildan
    o'rganilgan bog'lanish esa yangi yilda keskin xato beradi.
    """
    peers = np.vstack([s[g == k, : t + 1].mean(axis=0) for k in g])
    return np.column_stack([
        s[:, t], s[:, t] - peers[:, t], s[:, t] - s[:, t - 1], (s[:, t] - s[:, t - 3]) / 3,
    ])


def _learned(build: Callable[[], object]) -> Model:
    def model(s: Array, g: Array, h: int) -> Array:
        last = s.shape[1] - 1
        origins = range(3, last - h + 1)
        x = np.vstack([_features(s, g, t) for t in origins])
        y = np.concatenate([s[:, t + h] - s[:, t] for t in origins])
        change = build().fit(x, y).predict(_features(s, g, last))
        return s[:, -1] + np.clip(change, y.min(), y.max())  # tarixda ko'rilmagan o'zgarish bashorat qilinmaydi

    return model


ridge = _learned(lambda: make_pipeline(StandardScaler(), Ridge(alpha=10.0)))
boosting = _learned(lambda: GradientBoostingRegressor(
    loss="huber", n_estimators=120, max_depth=2, learning_rate=0.05, min_samples_leaf=8, random_state=0))


def ensemble(s: Array, g: Array, h: int) -> Array:
    return (drift(s, g, h) + holt(s, g, h) + ridge(s, g, h)) / 3


STATISTICAL: dict[str, Model] = {"naive": naive, "drift": drift, "linear": linear, "holt": holt}
MODELS: dict[str, Model] = {**STATISTICAL, "ridge": ridge, "boosting": boosting, "ensemble": ensemble}


@dataclass
class Score:
    model: str
    horizon: int
    period: str  # selection | test
    n: int
    mae: float
    rmse: float
    skill: float | None
    cover80: float | None
    cover95: float | None
    selected: bool


@dataclass
class Forecast:
    model: str
    value: Array  # [qator, gorizont]
    radius80: Array  # [qator, gorizont]
    radius95: Array
    scores: list[Score]


def backtest(series: Array, groups: Array, years: list[int], models: dict[str, Model]) -> dict[str, dict]:
    """Har bir model uchun {(gorizont, nishon yil): xatolar}. Model faqat boshlang'ich yilgacha ko'radi."""
    errors: dict[str, dict] = {m: {} for m in models}
    for origin in range(MIN_TRAIN, len(years)):
        train = series[:, :origin]
        for h in range(1, HORIZONS + 1):
            target = origin - 1 + h
            if target >= len(years):
                break
            for name, fn in models.items():
                errors[name][h, years[target]] = fn(train, groups, h) - series[:, target]
    return errors


def radius(errors: Array, level: float) -> float:
    """Prognoz oralig'ining yarim kengligi: conformal kvantil, xatolar kam bo'lsa — t-taqsimot."""
    n = errors.size
    if n >= CONFORMAL_MIN:
        rank = min(int(np.ceil((n + 1) * level)), n)
        return float(np.sort(np.abs(errors))[rank - 1])
    return float(np.sqrt(np.mean(errors**2)) * stats.t.ppf((1 + level) / 2, n))


def testable(years: list[int]) -> bool:
    """Har bir gorizont uchun tanlov davrida kamida bitta sinov yili bormi."""
    target = MIN_TRAIN - 1 + HORIZONS
    return len(years) > target and years[target] <= SELECTION_END


def run(series: Array, groups: Array, years: list[int]) -> Forecast:
    if series.shape[1] < MIN_YEARS:
        raise ValueError(f"prognoz uchun kamida {MIN_YEARS} yil kerak, {series.shape[1]} yil bor")
    if not np.isfinite(series).all():
        raise ValueError("qatorda bo'sh yil bor")
    # Yagona qatordan o'rganadigan (ML) model qurib bo'lmaydi.
    models = MODELS if len(series) > 1 else STATISTICAL
    errors = backtest(series, groups, years, models)

    def pooled(model: str, h: int, period: str) -> Array:
        return np.concatenate([e for (hh, y), e in errors[model].items()
                               if hh == h and (y <= SELECTION_END) == (period == "selection")])

    horizons = range(1, HORIZONS + 1)
    mae = {m: np.mean([np.abs(pooled(m, h, "selection")).mean() for h in horizons]) for m in models}
    winner = min(mae, key=mae.get)
    if mae[winner] > (1 - MIN_GAIN) * mae["naive"]:
        winner = "naive"

    def band(g: int, h: int, level: float, periods: tuple[str, ...]) -> float:
        """Oraliq guruh (yo'nalish) bo'yicha: yo'nalishlarning tebranishi turlicha."""
        own = [e[groups == g] for (hh, y), e in errors[winner].items()
               if hh == h and ("selection" if y <= SELECTION_END else "test") in periods]
        return radius(np.concatenate(own), level)

    scores = []
    for m, h, period in itertools.product(models, horizons, ("selection", "test")):
        e = pooled(m, h, period)
        base = np.abs(pooled("naive", h, period)).mean()
        cover = [None, None]
        if m == winner and period == "test":
            # Kenglik tanlov davri xatolaridan, qamrov — sinov davrida.
            cover = []
            for q in (0.80, 0.95):
                width = np.array([band(g, h, q, ("selection",)) for g in groups])
                cover.append(float((np.abs(e) <= np.tile(width, e.size // len(groups))).mean()))
        scores.append(Score(m, h, period, e.size, float(np.abs(e).mean()), float(np.sqrt((e**2).mean())),
                            float(1 - np.abs(e).mean() / base) if base > 0 else None, *cover, m == winner))

    value = np.column_stack([models[winner](series, groups, h) for h in horizons])
    both = ("selection", "test")
    # Uzoqroq yil uchun oraliq torroq bo'lishi mumkin emas.
    r80, r95 = (np.maximum.accumulate([[band(g, h, q, both) for h in horizons] for g in groups], axis=1)
                for q in (0.80, 0.95))
    return Forecast(winner, value, r80, np.maximum(r80, r95), scores)
