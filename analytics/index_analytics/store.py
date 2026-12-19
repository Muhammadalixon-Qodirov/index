"""Natijalarni ml sxemasiga yozish. Har bir tahlil — bitta tranzaksiya."""

from __future__ import annotations

from collections.abc import Iterable, Sequence
from datetime import datetime

import psycopg
from psycopg import sql
from psycopg.types.json import Jsonb

from . import __version__


def find(conn: psycopg.Connection, run_id: int | None, digest: str) -> int | None:
    """Shu kirish va shu kod versiyasi bilan bajarilgan oxirgi tahlil."""
    row = conn.execute(
        "SELECT id, version, data_hash FROM ml.job WHERE run_id IS NOT DISTINCT FROM %s ORDER BY id DESC LIMIT 1",
        [run_id]).fetchone()
    return row[0] if row and (row[1], row[2]) == (__version__, digest) else None


def create(conn: psycopg.Connection, run_id: int | None, digest: str, params: dict, metrics: dict,
           started: datetime) -> int:
    return conn.execute("""
        INSERT INTO ml.job (run_id, version, data_hash, params, metrics, started_at)
        VALUES (%s, %s, %s, %s, %s, %s) RETURNING id""",
        [run_id, __version__, digest, Jsonb(params), Jsonb(metrics), started]).fetchone()[0]


def copy(conn: psycopg.Connection, table: str, columns: Sequence[str], rows: Iterable[Sequence]) -> int:
    n = 0
    stmt = sql.SQL("COPY {} ({}) FROM STDIN").format(
        sql.Identifier("ml", table), sql.SQL(", ").join(map(sql.Identifier, columns)))
    with conn.cursor() as cur, cur.copy(stmt) as out:
        for row in rows:
            out.write_row([Jsonb(v) if isinstance(v, dict | list) else v for v in row])
            n += 1
    return n
