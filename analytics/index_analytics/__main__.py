"""Tahlilni ishga tushirish:

    python -m index_analytics                rasmiy va oxirgi sikllar, so'ng tumanlar
    python -m index_analytics --run 5        faqat bitta sikl
    python -m index_analytics --districts    faqat tumanlar
    python -m index_analytics --force        o'zgarmagan ma'lumotni ham qayta tahlil qilish
    python -m index_analytics --watch        hisob sikli tugashini kutib, darrov tahlil qilish

Baza manzili INDEX_DATABASE_URL dan olinadi.
"""

from __future__ import annotations

import argparse
import logging
import os
import sys
from collections.abc import Callable
from datetime import UTC, datetime

import numpy as np
import psycopg
from psycopg import sql

from . import anomaly, clusters, data, districts, forecast, risk, sensitivity, store

log = logging.getLogger("index_analytics")

# core/internal/calc: FinishedChannel
CHANNEL = "index_run_finished"
ATTEMPTS = 5


def forecasts(p: data.Panel) -> tuple[list[tuple], list[tuple], dict]:
    """ml.forecast va ml.backtest qatorlari."""
    nr = len(p.regions)
    used = [i for i in range(len(p.directions)) if np.isfinite(p.scores[i]).all()]
    tasks = [
        ("HITHI", p.hithi, np.zeros(nr, int), [("HITHI", r) for r in p.regions]),
        ("DIRECTIONS", p.scores[used].reshape(-1, len(p.years)), np.repeat(np.arange(len(used)), nr),
         [(p.directions[i], r) for i in used for r in p.regions]),
        ("ITI", p.iti[None], np.zeros(1, int), [("ITI", None)]),
    ]
    rows, scores, chosen = [], [], {}
    for name, series, groups, keys in tasks:
        f = forecast.run(series, groups, p.years)
        chosen[name] = f.model
        values = np.clip(f.value, 0, 100)
        for (target, region), value, r80, r95 in zip(keys, values, f.radius80, f.radius95, strict=True):
            for h in range(forecast.HORIZONS):
                a, b = float(r80[h]), float(r95[h])
                v = float(value[h])
                rows.append((target, region, p.years[-1] + h + 1, h + 1, v, max(v - a, 0.0), min(v + a, 100.0),
                             max(v - b, 0.0), min(v + b, 100.0), f.model))
        scores += [(name, s.model, s.horizon, s.period, s.n, s.mae, s.rmse, s.skill, s.cover80, s.cover95, s.selected)
                   for s in f.scores]
    return rows, scores, chosen


def analyse_run(conn: psycopg.Connection, run_id: int, force: bool) -> None:
    started = datetime.now(UTC)
    p = data.load_panel(conn, run_id)
    digest = p.digest()
    if not force and (job := store.find(conn, run_id, digest)):
        log.info("%d-sikl: o'zgarish yo'q (tahlil %d)", run_id, job)
        return
    if forecast.testable(p.years):
        rows, scores, chosen = forecasts(p)
    else:
        log.info("%d-sikl: davr qisqa, modelni sinab bo'lmaydi, prognoz qilinmaydi", run_id)
        rows, scores, chosen = [], [], {}
    found = [(i.code, a) for i in p.indicators for a in anomaly.detect(i.values)]
    profiles, cluster_metrics = clusters.profile(p)
    checks = sensitivity.run(p)
    zones = risk.run(p)
    params = {
        "forecast": {"horizons": forecast.HORIZONS, "selection_end": forecast.SELECTION_END},
        "anomaly": {"threshold": anomaly.THRESHOLD, "break_threshold": anomaly.BREAK_THRESHOLD},
        "risk": {"low_quantile": risk.LOW_QUANTILE, "trend_years": risk.TREND_YEARS},
    }
    metrics = {"forecast_models": chosen, "anomaly": anomaly.evaluate([i.values for i in p.indicators]),
               "clusters": cluster_metrics, "indicators": len(p.indicators)}
    job = store.create(conn, run_id, digest, params, metrics, started)
    store.copy(conn, "forecast", ("job_id", "target", "region", "year", "horizon", "value", "lo80", "hi80", "lo95",
                                  "hi95", "model"), ((job, *r) for r in rows))
    store.copy(conn, "backtest", ("job_id", "target", "model", "horizon", "period", "n", "mae", "rmse", "skill",
                                  "cover80", "cover95", "selected"), ((job, *r) for r in scores))
    store.copy(conn, "anomaly", ("job_id", "indicator", "region", "year", "kind", "value", "expected", "lo", "hi",
                                 "score"),
               ((job, code, None if a.region is None else p.regions[a.region], p.years[a.year], a.kind, a.value,
                 a.expected, a.lo, a.hi, a.score) for code, a in found))
    store.copy(conn, "cluster_profile", ("job_id", "region", "cluster", "profile"), ((job, *r) for r in profiles))
    store.copy(conn, "sensitivity", ("job_id", "method", "spearman", "kendall", "max_shift", "detail"),
               ((job, s.method, s.spearman, s.kendall, s.max_shift, s.detail) for s in checks))
    store.copy(conn, "risk_zone", ("job_id", "region", "direction", "level", "score", "trend", "dispersion", "reasons",
                                   "evidence"),
               ((job, z.region, z.direction, z.level, z.score, z.trend, z.dispersion, z.reasons, z.evidence)
                for z in zones))
    log.info("%d-sikl: tahlil %d, prognoz %d (%s), anomaliya %d, xavf zonasi %d", run_id, job, len(rows), chosen,
             len(found), len(zones))


def analyse_districts(conn: psycopg.Connection, force: bool) -> None:
    started = datetime.now(UTC)
    d = data.load_districts(conn)
    if d is None:
        log.info("tumanlar ma'lumoti yuklanmagan")
        return
    digest = d.digest()
    if not force and (job := store.find(conn, None, digest)):
        log.info("tumanlar: o'zgarish yo'q (tahlil %d)", job)
        return
    idx, dist = districts.peers(d)
    found = districts.gaps(d, idx)
    params = {"peers": districts.PEERS, "tolerance": districts.TOLERANCE, "smooth_years": districts.SMOOTH}
    job = store.create(conn, None, digest, params, {}, started)
    store.copy(conn, "district_peer", ("job_id", "district", "peer", "rank", "distance"),
               ((job, code, d.codes[j], k + 1, float(dist[i, k]))
                for i, code in enumerate(d.codes) for k, j in enumerate(idx[i])))
    store.copy(conn, "district_gap", ("job_id", "district", "metric", "year", "value", "benchmark", "ratio", "position",
                                      "shortage", "status"),
               ((job, g.district, g.metric, g.year, g.value, g.benchmark, g.ratio, g.position, g.shortage, g.status)
                for g in found))
    log.info("tumanlar: tahlil %d, %d solishtiruv, %d ortda qolish", job, len(found),
             sum(g.status == "behind" for g in found))


def in_snapshot(conn: psycopg.Connection, step: Callable, *args) -> None:
    """Qadamni bitta o'zgarmas ko'rinishda bajaradi.

    Tahlil paytida sikl e'lon qilinsa yoki qaytarib olinsa, uning qatori o'zgaradi va baza yozishni
    rad etadi; shunda qadam yangi ko'rinishda boshidan bajariladi.
    """
    for attempt in range(1, ATTEMPTS + 1):
        try:
            with conn.transaction():
                conn.execute("SET TRANSACTION ISOLATION LEVEL REPEATABLE READ")
                step(conn, *args)
            return
        except psycopg.errors.SerializationFailure:
            if attempt == ATTEMPTS:
                raise
            log.info("ma'lumot tahlil paytida o'zgardi, qayta bajariladi")


def analyse(conn: psycopg.Connection, runs: list[int], force: bool, with_districts: bool) -> None:
    """Bir vaqtda faqat bitta tahlil ishlaydi: ikkinchisi kutadi va natijani ikki marta yozmaydi."""
    conn.execute("SELECT pg_advisory_lock(hashtext('index_analytics'))")
    try:
        for run_id in runs:
            in_snapshot(conn, analyse_run, run_id, force)
        if with_districts:
            in_snapshot(conn, analyse_districts, force)
    finally:
        if not conn.closed:
            conn.execute("SELECT pg_advisory_unlock(hashtext('index_analytics'))")


def attempt(conn: psycopg.Connection, runs: list[int], with_districts: bool) -> None:
    """Bitta siklning xatosi qolganlarini to'xtatmaydi."""
    try:
        analyse(conn, runs, force=False, with_districts=with_districts)
    except Exception:
        if conn.closed:
            raise
        log.exception("tahlil qilinmadi: %s", runs or "tumanlar")


def watch(url: str, limit: int | None = None) -> None:
    """Har bir tugagan siklni tahlil qiladi. limit — nechta xabardan keyin to'xtash (testlar uchun).

    Baza uzilsa, xato bilan chiqadi: systemd qayta ishga tushiradi va o'tkazib yuborilgan sikllar
    boshlanishdagi to'liq tekshiruvda tahlil qilinadi.
    """
    # Tinglash alohida ulanishda: tahlil paytida kelgan xabar yo'qolmaydi.
    with psycopg.connect(url, autocommit=True) as ears, psycopg.connect(url, autocommit=True) as conn:
        ears.execute(sql.SQL("LISTEN {}").format(sql.Identifier(CHANNEL)))
        for run_id in data.target_runs(conn):
            attempt(conn, [run_id], with_districts=False)
        attempt(conn, [], with_districts=True)
        log.info("yangi hisob sikli kutilmoqda")
        for note in ears.notifies(stop_after=limit):
            attempt(conn, [int(note.payload)], with_districts=False)


def main() -> int:
    ap = argparse.ArgumentParser(prog="index_analytics", description="INDEX tahlil moduli")
    ap.add_argument("--run", type=int, help="hisob sikli raqami")
    ap.add_argument("--districts", action="store_true", help="faqat tumanlar")
    ap.add_argument("--force", action="store_true", help="o'zgarish bo'lmasa ham qayta tahlil qilish")
    ap.add_argument("--watch", action="store_true", help="hisob sikli tugashini kutib ishlash")
    args = ap.parse_args()
    logging.basicConfig(level=logging.INFO, format="%(asctime)s %(message)s", datefmt="%H:%M:%S")
    url = os.environ.get("INDEX_DATABASE_URL")
    if not url:
        log.error("INDEX_DATABASE_URL o'rnatilmagan")
        return 2
    if args.watch:
        watch(url)
        return 0
    with psycopg.connect(url, autocommit=True) as conn:
        runs = [] if args.districts else [args.run] if args.run else data.target_runs(conn)
        try:
            analyse(conn, runs, args.force, with_districts=not args.run)
        except LookupError as err:
            log.error("%s", err)
            return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
