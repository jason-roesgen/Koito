"""Compare instrumented pre-018 and post-018 binaries using short checkpoint runs."""
import argparse
from contextlib import closing
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import shutil
import sqlite3
import time

from benchmark_spotify_execution import API, Instance, START, identity, log, observe, stats

TOTAL = 600_000
RECORDINGS = 30_000
FILE = hashlib.sha256(b"synthetic checkpoint file").hexdigest()
PLAN = API + "/plans/checkpoint"
INSERT = """INSERT INTO listens(track_id,user_id,listened_at,ingestion)
            VALUES (?,?,?,'listenbrainz')"""


def occurrences(scope, committed):
    for n in range(1, TOTAL + 1):
        second = START + n * 2
        group = (n - 1) // 20 + 1000
        origin, token = identity(scope, FILE, n)
        evidence = {"exported_at": datetime.fromtimestamp(second, timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
                    "offline_status": "missing"}
        if n % 4 == 0:
            ms = (second - 91) * 1000 + 441
            evidence.update(offline_status="milliseconds", offline_raw=str(ms), offline_unix_ms=ms)
        candidate = hashlib.sha256(f"candidate:{n}".encode()).hexdigest()
        fingerprint = hashlib.sha256(f"evidence:{n}".encode()).hexdigest()
        yield (group, FILE, n, token, origin, candidate, fingerprint, second, 0, 65_000,
               json.dumps(evidence), "committed" if n <= committed else "pending")


def checkpoint(binary, root, committed):
    instance = Instance(binary, root, f"seed-{committed}")
    try:
        instance.start()
        instance.seed(RECORDINGS, 300, START)
        instance.scrobble(1)  # Existing track for all paced requests.
        scope = instance.call(API + "/accounts", "POST", {"label": "Checkpoint"}, expected=201)["id"]
    finally:
        instance.stop()
    with closing(sqlite3.connect(instance.db)) as db, db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("""INSERT INTO spotify_import_plans(
            id,owner,account,policy,minimum_ms,catalog_revision,history_revision,first_day,last_day,
            created_at,expires_at,report,input_digest,first_second,last_second)
            VALUES('checkpoint',1,?,'minimum',30000,0,0,0,0,0,2000000000,?,?,?,?)""",
                   (scope, json.dumps({"detected": TOTAL, "eligible": TOTAL}), FILE, START - 100, START + TOTAL * 2))
        db.execute("""INSERT INTO spotify_plan_files VALUES('checkpoint',?,0,?)""", (FILE, TOTAL))
        db.execute("""INSERT INTO spotify_plan_groups(
            id,plan,recording,title,artist,album,flags,suggested_track,selected_track,observations,decision)
            SELECT id+999,'checkpoint','track-'||id,'Fixture','Fixture','Fixture',0,id,id,20,'keep'
            FROM tracks WHERE id<=?""", (RECORDINGS,))
        db.executemany("""INSERT INTO spotify_plan_occurrences(group_id,file_digest,ordinal,occurrence_id,
            portable_origin,candidate,evidence,second,nanos,measured_ms,spotify_timestamp_evidence,execution_outcome)
            VALUES(?,?,?,?,?,?,?,?,?,?,?,?)""", occurrences(scope, committed))
        # Retire the plan while populating its already-completed synthetic listens.
        db.execute("UPDATE spotify_import_plans SET retired=1 WHERE id='checkpoint'")
        db.execute("""INSERT INTO listens(track_id,user_id,listened_at,listened_at_nanos,source,provenance,ingestion,
            measured_ms,replay_namespace,external_key,portable_origin,portable_event,portable_recording_evidence,
            spotify_timestamp_evidence)
            SELECT group_id-999,1,second,nanos,'spotify','import_format','spotify_import',measured_ms,?,
                   candidate||':'||occurrence_id||':'||evidence,portable_origin,1,occurrence_id,spotify_timestamp_evidence
            FROM spotify_plan_occurrences WHERE group_id>=1000 AND execution_outcome='committed'""",
                   ("spotify:account:v1:" + scope,))
        db.execute("UPDATE spotify_import_plans SET retired=0,approved_at=1 WHERE id='checkpoint'")
        db.execute("""INSERT INTO spotify_executions(plan,revision,state,total,excluded,committed,
            group_cursor,file_cursor,ordinal_cursor) VALUES('checkpoint',1,'paused',?,0,?,?,?,?)""",
                   (TOTAL, committed, (committed - 1) // 20 + 1000, FILE, committed))
        assert db.execute("PRAGMA foreign_key_check").fetchone() is None
    with closing(sqlite3.connect(instance.db)) as db:
        assert db.execute("PRAGMA wal_checkpoint(TRUNCATE)").fetchone() == (0, 0, 0)
    return instance.db, scope


def sql_probe(db, scope, committed, version):
    trigger, = db.execute("SELECT sql FROM sqlite_master WHERE name='spotify_review_listens_insert'").fetchone()
    predicate = trigger.split("WHERE owner=NEW.user_id", 1)[1].split(";\n", 1)[0]
    lookup = "SELECT id FROM spotify_import_plans WHERE owner=NEW.user_id" + predicate
    lookup = re.sub(r"NEW\.(\w+)", r":\1", lookup)
    track = committed // 20 + 1
    bindings = dict(track_id=track, user_id=1, listened_at=START + 2 * (committed + 1),
                    ingestion="spotify_import", replay_namespace="spotify:account:v1:" + scope,
                    external_key="unknown", portable_origin="unknown", spotify_offline_ms=None)
    plans = [line[-1] for line in db.execute("EXPLAIN QUERY PLAN " + lookup, bindings)]
    probes = []
    steps = [0]

    def count_steps():
        steps[0] += 1

    for _ in range(20):
        db.set_progress_handler(count_steps, 100)
        start = time.perf_counter()
        result = db.execute(lookup, bindings).fetchall()
        probes.append(time.perf_counter() - start)
        db.set_progress_handler(None, 0)
        assert result == [("checkpoint",)], result

    scrobbles = []
    for _ in range(30):
        db.execute("BEGIN")
        start = time.perf_counter()
        db.execute(INSERT, (30_001, 1, bindings["listened_at"]))
        scrobbles.append(time.perf_counter() - start)
        assert db.execute("SELECT history_stale FROM spotify_import_plans WHERE id='checkpoint'").fetchone() == (0,)
        db.rollback()

    index_bytes = dict(db.execute("""SELECT name,sum(pgsize) FROM dbstat
        WHERE name GLOB 'spotify_watch_*' OR name IN ('spotify_pending_exported_second','spotify_pending_offline_second')
        GROUP BY name"""))
    log("sqlite", version=version, committed=committed, lookup=stats(probes), approx_steps_per_lookup=steps[0] * 5,
        ordinary_insert=stats(scrobbles), index_bytes=index_bytes, query_plan=plans)


def run(binary, database, scope, committed, version, root):
    app = Instance(binary, root, f"v{version}-{committed}")
    shutil.copyfile(database, app.db)
    try:
        app.start()
        with closing(sqlite3.connect(app.db)) as db:
            assert db.execute("SELECT max(version_id) FROM goose_db_version WHERE is_applied=1").fetchone() == (version,)
            snapshot = db.execute("SELECT state,committed FROM spotify_executions").fetchone()
            assert snapshot == ("paused", committed), snapshot
            sql_probe(db, scope, committed, version)
        app.call(PLAN + "/execution/start", "POST", {"revision": 1})
        observe(app, PLAN, lambda s: s["committed"] >= committed + 32)
        attempts = []
        for seq in range(10_000, 10_024):
            data = {"listen_type": "single", "payload": [{"listened_at": START + 2 * (committed + seq % 100),
                    "track_metadata": {"track_name": "Scrobble known", "artist_name": "Scrobble fixture",
                                       "release_name": "Scrobble fixture"}}]}
            # Keep the request inside the active history window and off the selected recording.
            start = time.perf_counter()
            with app.response("/apis/listenbrainz/1/submit-listens", "POST", data,
                              {"Authorization": "Token " + app.key}) as response:
                attempts.append((response.status, time.perf_counter() - start))
                if response.status == 503:
                    assert response.getheader("Retry-After") == "5", response.read()
                else:
                    assert response.status == 200, response.read()
        observe(app, PLAN, lambda s: s["committed"] >= committed + 320)
        app.call(PLAN + "/execution/cancel", "POST", {"revision": 1})
        final = observe(app, PLAN, lambda s: s["state"] == "paused")
        accepted = sum(status == 200 for status, _ in attempts)
        with closing(sqlite3.connect(app.db)) as db:
            assert db.execute("SELECT count(*) FROM listens WHERE track_id=30001").fetchone() == (1 + accepted,)
            assert db.execute("SELECT count(*) FROM listens WHERE ingestion='spotify_import'").fetchone() == (final["committed"],)
            assert db.execute("PRAGMA quick_check").fetchone() == ("ok",)
            assert db.execute("PRAGMA foreign_key_check").fetchone() is None
        log("http", version=version, committed=committed, attempts=len(attempts),
            persisted=accepted, retryable=len(attempts) - accepted,
            latency=stats([elapsed for _, elapsed in attempts]), writer_delta=final["committed"] - committed)
    finally:
        app.stop()
    batches = [int(line.rsplit(" ", 1)[1]) / 1e9 for line in app.logs[0].read_text().splitlines()
               if "BENCHMARK_BATCH " in line]
    assert len(batches) > 1
    log("batch", version=version, committed=committed, latency=stats(batches[:-1]),
        peak_rss_kib=max(sample[0] for sample in app.samples), db_bytes=app.db.stat().st_size,
        peak_wal_bytes=max(sample[3] for sample in app.samples))
    # Leave the original seed available as a migration-017 backup for rollback verification.
    shutil.rmtree(app.root)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--progress", nargs="+", type=int, choices=(100_000, 300_000, 500_000),
                        default=(100_000, 300_000, 500_000))
    args = parser.parse_args()
    root = args.output.resolve()
    root.mkdir()
    for committed in dict.fromkeys(args.progress):
        seed, scope = checkpoint(args.before.resolve(), root, committed)
        for binary, version in ((args.before, 17), (args.after, 18)):
            run(binary.resolve(), seed, scope, committed, version, root)
