"""Bazadan o'qish: hisob sikli natijalari va tumanlar paneli."""

from __future__ import annotations

import hashlib
import json
from dataclasses import dataclass, field

import numpy as np
import psycopg

Array = np.ndarray


@dataclass
class Indicator:
    code: str
    direction: str
    orientation: str
    name: str
    values: Array  # [hudud, yil]; kuzatuv yo'q yoki to'ldirilgan — NaN
    scores: Array  # [hudud, yil], 0–100


@dataclass
class Panel:
    run_id: int
    regions: list[int]
    years: list[int]
    directions: list[str]
    hithi: Array  # [hudud, yil]
    iti: Array  # [yil]
    scores: Array  # [yo'nalish, hudud, yil]
    indicators: list[Indicator]
    clusters: list[tuple[str, float | None]]  # (kod, quyi chegara), yuqoridan pastga
    epsilon: float
    external: dict[str, Array] = field(default_factory=dict)  # xom kuzatuvlar [hudud, yil]

    def digest(self) -> str:
        h = hashlib.sha256()
        h.update(json.dumps([self.run_id, self.regions, self.years, self.directions, self.clusters]).encode())
        for a in (self.hithi, self.iti, self.scores):
            h.update(np.ascontiguousarray(a).tobytes())
        for i in self.indicators:
            h.update(i.code.encode() + i.values.tobytes() + i.scores.tobytes())
        for k in sorted(self.external):
            h.update(k.encode() + self.external[k].tobytes())
        return h.hexdigest()


# Aholi soni va ko'p o'lchovli mahrumlik indeksi uchun ochiq ko'rsatkichlar (sensitivity.py).
EXTERNAL = ("UJ-002", "AS-018", "AS-015", "TI-002", "UJ-018", "UJ-020", "UJ-022", "KM-001")


def target_runs(conn: psycopg.Connection) -> list[int]:
    """Har bir metodologiyaning rasmiy va oxirgi muvaffaqiyatli sikli."""
    rows = conn.execute("""
        SELECT id FROM calc.run WHERE status = 'published'
        UNION
        SELECT max(id) FROM calc.run WHERE status IN ('succeeded', 'published') GROUP BY methodology
        ORDER BY 1""").fetchall()
    return [r[0] for r in rows if r[0] is not None]


def load_panel(conn: psycopg.Connection, run_id: int) -> Panel:
    head = conn.execute("""
        SELECT r.compass, m.first_year, m.last_year, m.epsilon
        FROM calc.run r JOIN ref.methodology_version m ON m.version = r.methodology
        WHERE r.id = %s AND r.status IN ('succeeded', 'published', 'withdrawn')""", [run_id]).fetchone()
    if head is None:
        raise LookupError(f"{run_id}-sikl topilmadi yoki yakunlanmagan")
    compass, first, last, epsilon = head
    regions = [r[0] for r in conn.execute("SELECT soato FROM ref.region ORDER BY sort")]
    directions = [r[0] for r in conn.execute("SELECT code FROM ref.direction ORDER BY sort")]
    years = list(range(first, last + 1))
    ri, di = {s: i for i, s in enumerate(regions)}, {d: i for i, d in enumerate(directions)}
    shape = (len(regions), len(years))

    hithi = np.full(shape, np.nan)
    for s, y, v in conn.execute("SELECT region, year, value FROM calc.hithi WHERE run_id = %s", [run_id]):
        hithi[ri[s], y - first] = v
    iti = np.full(len(years), np.nan)
    for y, v in conn.execute("SELECT year, value FROM calc.iti WHERE run_id = %s", [run_id]):
        iti[y - first] = v
    scores = np.full((len(directions), *shape), np.nan)
    for d, s, y, v in conn.execute(
        "SELECT direction, region, year, score FROM calc.direction_score WHERE run_id = %s AND score IS NOT NULL",
        [run_id],
    ):
        scores[di[d], ri[s], y - first] = v

    indicators: dict[str, Indicator] = {}
    for code, d, o, name in conn.execute("""
        SELECT i.code, i.direction, i.orientation::text, i.name_uz
        FROM calc.indicator_goalpost g JOIN ref.indicator i ON i.code = g.indicator
        JOIN ref.direction d ON d.code = i.direction
        WHERE g.run_id = %s AND g.included ORDER BY d.sort, i.ordinal""", [run_id]):
        indicators[code] = Indicator(code, d, o, name, np.full(shape, np.nan), np.full(shape, np.nan))
    for code, s, y, v, imputed, score in conn.execute(
        "SELECT indicator, region, year, value, imputed, score FROM calc.indicator_score WHERE run_id = %s", [run_id]
    ):
        if (ind := indicators.get(code)) is None:
            continue
        if v is not None and not imputed:
            ind.values[ri[s], y - first] = v
        if score is not None:
            ind.scores[ri[s], y - first] = score

    external = {c: np.full(shape, np.nan) for c in EXTERNAL}
    for code, s, y, v in conn.execute("""
        SELECT indicator, region, year, value FROM obs.observation
        WHERE indicator = ANY(%s) AND year BETWEEN %s AND %s""", [list(EXTERNAL), first, last]):
        external[code][ri[s], y - first] = v

    clusters = conn.execute("SELECT code, min_hithi FROM cfg.cluster WHERE compass = %s ORDER BY sort", [compass])
    return Panel(run_id, regions, years, directions, hithi, iti, scores, list(indicators.values()),
                 [(c, m) for c, m in clusters], epsilon, external)


@dataclass
class DistrictMetric:
    code: str
    orientation: str
    gap_scale: float | None


@dataclass
class Districts:
    codes: list[int]
    is_city: Array
    population: Array  # ming kishi, oxirgi yil
    urban: Array
    density: Array
    years: list[int]
    metrics: list[DistrictMetric]
    values: dict[str, Array]  # ko'rsatkich -> [tuman, yil]

    def digest(self) -> str:
        h = hashlib.sha256(json.dumps([self.codes, self.years, [vars(m) for m in self.metrics]]).encode())
        context = (self.is_city, self.population, self.urban, self.density)
        for a in (*context, *(self.values[m.code] for m in self.metrics)):
            h.update(np.ascontiguousarray(a).tobytes())
        return h.hexdigest()


def load_districts(conn: psycopg.Connection) -> Districts | None:
    rows = conn.execute("""
        SELECT d.code, d.is_city, c.population_thousand, c.urban_share, n.density
        FROM ref.district d
        JOIN LATERAL (SELECT * FROM obs.district_context c
            WHERE c.district = d.code ORDER BY year DESC LIMIT 1) c ON true
        -- Maydon qayta o'lchanganda zichlik bir yilda keskin o'zgaradi: oxirgi uch yil medianasi.
        JOIN LATERAL (SELECT percentile_cont(0.5) WITHIN GROUP (ORDER BY t.density) AS density FROM (
            SELECT density FROM obs.district_context x
            WHERE x.district = d.code AND x.density IS NOT NULL ORDER BY year DESC LIMIT 3) t) n ON n.density > 0
        ORDER BY d.code""").fetchall()
    if not rows:
        return None
    codes = [r[0] for r in rows]
    pos = {c: i for i, c in enumerate(codes)}
    metrics = [DistrictMetric(*r) for r in conn.execute(
        "SELECT code, orientation::text, gap_scale FROM ref.district_metric ORDER BY sort")]
    first, last = conn.execute("SELECT min(year), max(year) FROM obs.district_observation").fetchone()
    values = {m.code: np.full((len(codes), last - first + 1), np.nan) for m in metrics}
    for m, d, y, v in conn.execute("SELECT metric, district, year, value FROM obs.district_observation"):
        if d in pos:
            values[m][pos[d], y - first] = v
    num = np.array([[float(x) for x in r[2:]] for r in rows])
    return Districts(codes, np.array([r[1] for r in rows]), num[:, 0], num[:, 1], num[:, 2],
                     list(range(first, last + 1)), metrics, values)
