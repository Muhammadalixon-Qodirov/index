"""Tahlil modellarini javobi oldindan ma'lum sun'iy ma'lumotda tekshirish."""

import numpy as np
import pytest

from index_analytics import anomaly, clusters, districts, forecast, risk, sensitivity
from index_analytics.data import DistrictMetric, Districts, Indicator, Panel

YEARS = list(range(2010, 2025))


def series(n=14, slope=0.5, noise=0.3, seed=1):
    rng = np.random.default_rng(seed)
    return 40 + np.linspace(0, 20, n)[:, None] + slope * np.arange(15) + rng.normal(0, noise, (n, 15))


def panel(**over):
    nr, directions = 14, ["TI", "DM", "AS", "MB"]
    rng = np.random.default_rng(3)
    scores = np.clip(50 + rng.normal(0, 12, (4, nr, 1)) + rng.normal(0, 2, (4, nr, 15)), 1, 99)
    population = np.exp(rng.normal(7, 0.5, (nr, 1))) * 1.02 ** np.arange(15)
    indicators = [Indicator(f"{d}-001", d, "P", d, scores[i] * 3, scores[i]) for i, d in enumerate(directions)]
    external = {c: rng.uniform(5, 20, (nr, 15)) for c in
                ("AS-018", "AS-015", "TI-002", "UJ-018", "UJ-020", "UJ-022", "KM-001")}
    base = dict(run_id=1, regions=list(range(1701, 1715)), years=YEARS, directions=directions,
                hithi=np.exp(np.log(scores).mean(axis=0)), iti=np.linspace(60, 70, 15), scores=scores,
                indicators=indicators, clusters=[("K1", 54.0), ("K2", 49.0), ("K3", 43.0), ("K4", None)],
                epsilon=0.1, external={"UJ-002": population, **external})
    return Panel(**{**base, **over})


# --- prognoz ---

@pytest.mark.parametrize("name", forecast.MODELS)
def test_models_never_see_the_future(name):
    """Boshlang'ich yildan keyingi qiymatlar o'zgarsa ham, o'sha yildagi prognoz o'zgarmaydi."""
    s, g = series(), np.zeros(14, int)
    changed = s.copy()
    changed[:, 10:] += 1000
    a = forecast.backtest(s, g, YEARS, {name: forecast.MODELS[name]})[name]
    b = forecast.backtest(changed, g, YEARS, {name: forecast.MODELS[name]})[name]
    for key in [(1, 2017), (1, 2019), (2, 2019)]:
        np.testing.assert_allclose(a[key], b[key])
    # Boshlang'ich yil 2019 (10 ta qiymat), nishon 2020 — prognoz bir xil, xato 1000 ga farq qiladi.
    np.testing.assert_allclose(a[1, 2020] - b[1, 2020], 1000)


def test_trend_is_found_and_random_walk_is_not():
    g = np.zeros(14, int)
    trend = forecast.run(series(slope=1.5, noise=0.1), g, YEARS)
    assert trend.model != "naive"
    np.testing.assert_allclose(trend.value[:, 2] - trend.value[:, 0], 3.0, atol=0.6)
    walk = 50 + np.random.default_rng(5).normal(0, 2, (14, 15)).cumsum(axis=1)
    assert forecast.run(walk, g, YEARS).model == "naive"


def test_intervals_widen_and_cover():
    f = forecast.run(series(noise=1.0), np.zeros(14, int), YEARS)
    assert (np.diff(f.radius80, axis=1) >= 0).all() and (f.radius95 >= f.radius80).all()
    cover = [s.cover95 for s in f.scores if s.selected and s.period == "test"]
    assert len(cover) == 3 and min(cover) > 0.85


def test_single_series_skips_machine_learning_and_short_series_fail():
    f = forecast.run(np.linspace(60, 70, 15)[None], np.zeros(1, int), YEARS)
    assert {s.model for s in f.scores} == set(forecast.STATISTICAL)
    with pytest.raises(ValueError, match="kamida 10"):
        forecast.run(series()[:, :9], np.zeros(14, int), YEARS[:9])


# --- anomaliya ---

def stable(seed=2):
    rng = np.random.default_rng(seed)
    return np.exp(rng.normal(5, 1, (14, 1)) + 0.05 * np.arange(15) + rng.normal(0, 0.02, (14, 15)))


def test_anomaly_kinds():
    assert anomaly.detect(stable()) == []
    v = stable()
    v[3, 6] *= 10
    (a,) = anomaly.detect(v)
    assert (a.region, a.year, a.kind) == (3, 6, "spike") and not a.lo <= a.value <= a.hi
    v = stable()
    v[5, 9:] *= 3
    (a,) = anomaly.detect(v)
    assert (a.region, a.year, a.kind) == (5, 9, "shift")
    assert a.expected == pytest.approx(v[5, 9] / 3, rel=0.1)
    v = stable()
    v[:, 8:] *= 1000  # birlik o'zgargan
    (a,) = anomaly.detect(v)
    assert (a.region, a.year, a.kind) == (None, 8, "break")


def test_anomaly_ignores_small_counts_and_keeps_input():
    v = np.ones((14, 15))
    v[2, 7:] = 4  # OTT soni 1 dan 4 ga
    v[0] = 2
    assert anomaly.detect(v) == []
    v = stable()
    v[1, 4] *= 10
    before = v.copy()
    anomaly.detect(v)
    np.testing.assert_array_equal(v, before)


# --- sezgirlik, klaster, xavf ---

def test_geometric_matches_engine_rule():
    s = np.array([[0.0, 25.0], [100.0, np.nan], [50.0, 100.0]])
    np.testing.assert_allclose(sensitivity.geometric(s, 0.1), [(0.1 * 100 * 50) ** (1 / 3), 50.0])


def test_sensitivity_methods():
    p = panel()
    out = {r.method: r for r in sensitivity.run(p)}
    assert {"arithmetic", "pca", "without_TI", "random_weights", "deprivation_proxy", "poverty_rate", "population",
            "per_capita"} <= set(out)
    assert sum(out["pca"].detail["weights"].values()) == pytest.approx(1)
    assert all(i["lo"] <= i["hi"] for i in out["random_weights"].detail["rank_interval"])


def test_pca_ignores_directions_without_full_data():
    """Bitta hududda ma'lumoti bor yoki butunlay bo'sh yo'nalish vaznlarni buzmaydi."""
    s = panel().scores.copy()
    s[2, 1:] = np.nan
    s[3] = np.nan
    w = sensitivity.pca_weights(s)
    assert w is not None
    np.testing.assert_array_equal(w[2:], 0)
    np.testing.assert_allclose(w[:2], sensitivity.pca_weights(s[:2]))
    s[1] = np.nan
    assert sensitivity.pca_weights(s) is None


def test_size_dependence():
    p = panel()
    population = p.external["UJ-002"]
    noise = np.random.default_rng(0).normal(0, 0.05, population.shape)
    assert sensitivity.size_dependent(population * 0.02 * np.exp(noise), population)
    assert not sensitivity.size_dependent(50 * np.exp(noise), population)


def test_cluster_profile():
    p = panel()
    rows, metrics = clusters.profile(p)
    assert [r[1] for r in rows] == [clusters.assign(v, p.clusters) for v in p.hithi[:, -1]]
    for soato, _, info in rows:
        assert soato not in info["similar"] and len(info["similar"]) == 3
        assert all(x["gap"] > 0 for x in info["strengths"]) and all(x["gap"] < 0 for x in info["weaknesses"])
    assert metrics["usual_yearly_change"] > 0


def test_risk_needs_low_result():
    p = panel()
    p.scores[0, 2] = np.linspace(30, 3, 15)  # past va pasaymoqda
    p.indicators[0].scores[2] = p.scores[0, 2]
    p.scores[0, 5] = np.linspace(99, 90, 15)  # pasaymoqda, lekin yuqori
    zones = {(z.region, z.direction): z for z in risk.run(p)}
    z = zones[1703, "TI"]
    assert {"low", "falling"} <= set(z.reasons) and z.trend < 0 and z.evidence[0]["indicator"] == "TI-001"
    assert (1706, "TI") not in zones
    assert all("low" in z.reasons for z in zones.values())


# --- tumanlar ---

def test_district_gap():
    n = 24
    rng = np.random.default_rng(4)
    city = np.arange(n) < 12
    doctors = np.full((n, 2), 20.0)
    doctors[15] = 5.0
    unemployment = np.full((n, 2), 5.0)
    unemployment[15] = 9.0
    d = Districts(list(range(1703200, 1703200 + n)), city, rng.uniform(90, 110, n), np.where(city, 100.0, 30.0),
                  rng.uniform(300, 400, n), [2024, 2025],
                  [DistrictMetric("DOCTORS", "P", 10000), DistrictMetric("UNEMPLOYMENT", "N", None)],
                  {"DOCTORS": doctors, "UNEMPLOYMENT": unemployment})
    idx, _ = districts.peers(d)
    for i in range(n):
        assert i not in idx[i] and (city[idx[i]] == city[i]).all()
    gaps = {(g.district, g.metric): g for g in districts.gaps(d, idx)}
    g = gaps[1703215, "DOCTORS"]
    assert g.status == "behind" and g.position == 0 and g.benchmark == 20
    assert g.shortage == pytest.approx(15 * d.population[15] * 1000 / 10000)
    assert gaps[1703215, "UNEMPLOYMENT"].status == "behind" and gaps[1703215, "UNEMPLOYMENT"].shortage is None
    assert gaps[1703201, "DOCTORS"].status == "typical" and gaps[1703201, "DOCTORS"].position == 0.5


def test_short_period_is_not_forecast():
    assert forecast.testable(list(range(2010, 2026)))
    assert not forecast.testable(list(range(2015, 2026)))
