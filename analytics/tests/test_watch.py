"""Kutish rejimi: yadro yuborgan xabar tahlilni ishga tushiradi (INDEX_TEST_DATABASE_URL kerak)."""

import os
import threading

import psycopg
import pytest

from index_analytics import __main__ as app

URL = os.environ.get("INDEX_TEST_DATABASE_URL")
pytestmark = pytest.mark.skipif(not URL, reason="INDEX_TEST_DATABASE_URL berilmagan")


def test_watch_analyses_each_finished_run(monkeypatch):
    done, ready = [], threading.Event()

    def fake_run(_conn, run_id, _force):
        done.append(run_id)
        if run_id == 7:
            raise ValueError("buzilgan sikl")

    monkeypatch.setattr(app.data, "target_runs", lambda _conn: [3])
    monkeypatch.setattr(app, "analyse_run", fake_run)
    monkeypatch.setattr(app, "analyse_districts", lambda _conn, _force: ready.set())

    worker = threading.Thread(target=app.watch, args=(URL, 2), daemon=True)
    worker.start()
    assert ready.wait(10)
    with psycopg.connect(URL, autocommit=True) as conn:
        for run_id in (7, 8):  # 7-sikl xatosi 8-siklga xalaqit bermaydi
            conn.execute("SELECT pg_notify(%s, %s)", (app.CHANNEL, str(run_id)))
    worker.join(10)
    assert not worker.is_alive()
    assert done == [3, 7, 8]


def test_step_is_repeated_when_the_run_changes_meanwhile():
    """Tahlil paytida sikl e'lon qilinsa, qadam yangi ko'rinishda qayta bajariladi."""
    seen = []

    with psycopg.connect(URL, autocommit=True) as conn, psycopg.connect(URL, autocommit=True) as other:
        other.execute("CREATE TABLE IF NOT EXISTS watch_probe (id int PRIMARY KEY, status text)")
        try:
            other.execute("INSERT INTO watch_probe VALUES (1, 'succeeded')")

            def step(c):
                seen.append(c.execute("SELECT status FROM watch_probe").fetchone()[0])
                if len(seen) == 1:
                    other.execute("UPDATE watch_probe SET status = 'published'")
                c.execute("SELECT 1 FROM watch_probe FOR SHARE")

            app.in_snapshot(conn, step)
        finally:
            other.execute("DROP TABLE watch_probe")
    assert seen == ["succeeded", "published"]
