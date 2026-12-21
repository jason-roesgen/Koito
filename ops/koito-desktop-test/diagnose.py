"""Offline Phase 6.4.3. Inspect the stopped owner's unapproved desktop plan only."""
import contextlib
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import resource
import shutil
import signal
import sqlite3
import stat
import sys
import tempfile
import time

SOURCE = "537492093811271a726e665f29cf93ae951087a5"
STATE = ".koito-jr-desktop-test"
POLICY = {"mode": "minimum", "minimum_ms": 30000}
EXCLUSIONS = {
    "below_minimum": "Positive measurement below policy threshold",
    "zero_duration": "Explicit zero measurement",
    "missing_duration": "Missing measurement",
    "unsupported_media": "Unsupported media or URI",
    "missing_metadata": "Missing required catalog metadata",
    "invalid_duration": "Invalid measurement",
    "invalid_fields": "Invalid fields",
    "invalid_timestamp": "Invalid exported timestamp",
}


class Stop(Exception):
    """Never include a path, stored string or exception in a diagnostic."""


def require(ok):
    if not ok:
        raise Stop()


def sha(data):
    return hashlib.sha256(data).hexdigest()


def regular(path):
    info = path.lstat()
    require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and info.st_nlink == 1)
    return info.st_ino, info.st_size, info.st_mtime_ns, info.st_ctime_ns


def metadata(path):
    require(0 < regular(path)[1] <= 8192)
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), "rb") as f:
        return json.loads(f.read(8193))


def snapshot(base):
    # Immutable SQLite ignores WAL. Never use that mode for an uncheckpointed database.
    names = ("identity.json", "review.json", "data/koito.db", "data/koito.db-wal",
             "data/koito.db-shm", "data/koito.db-journal")
    result = {}
    for name in names:
        try:
            result[name] = regular(base / name)
        except FileNotFoundError:
            require(name.endswith(("-wal", "-shm", "-journal")))
    require("data/koito.db-journal" not in result)
    return result


@contextlib.contextmanager
def stopped_database(home):
    base = home / STATE
    for folder in (base, base / "data"):
        info = folder.lstat()
        require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and not info.st_mode & 0o077)
    lock = os.open(base, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        # Same lock as review.py. No API startup, pruning or refresh of an expired plan.
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        before = snapshot(base)
        identity = metadata(base / "identity.json")
        review = metadata(base / "review.json")
        require(identity["source"] == SOURCE and identity["scope"] == review["scope"]
                and identity["manifest"] == review["manifest"] and review["approved"] is False
                and review["policy"] == POLICY and review["cross_source"] == "not assessed"
                and re.fullmatch("[0-9a-f]{64}", review["manifest"])
                and re.fullmatch("[0-9a-f]{32}", review["scope"]))
        with contextlib.ExitStack() as stack:
            path = base / "data/koito.db"
            options = "?mode=ro&immutable=1"
            if before.get("data/koito.db-wal", (0, 0))[1]:
                # Isolate SQLite's WAL index creation from every original file.
                tmp = Path(stack.enter_context(tempfile.TemporaryDirectory(dir=home, prefix=".koito-audit-")))
                for src in (path, path.with_name("koito.db-wal")):
                    shutil.copyfile(src, tmp / src.name)
                require(snapshot(base) == before)
                path = tmp / "koito.db"
                options = "?mode=ro"
            db = stack.enter_context(contextlib.closing(sqlite3.connect(path.as_uri() + options, uri=True)))
            db.row_factory = sqlite3.Row
            db.execute("PRAGMA temp_store=MEMORY")
            db.execute("PRAGMA query_only=ON")
            db.execute("BEGIN")
            yield db, review
        require(snapshot(base) == before)
    finally:
        os.close(lock)


def validate(db, review):
    plan = review["plan"]
    require(tuple(db.execute("SELECT version_id,is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1")
                  .fetchone()) == (20, 1))
    for table in ("listens", "tracks", "spotify_executions"):
        require(not db.execute("SELECT 1 FROM " + table + " LIMIT 1").fetchone())
    require(not db.execute("SELECT 1 FROM spotify_import_plans WHERE approved_at IS NOT NULL LIMIT 1").fetchone())
    p = db.execute("""
        SELECT p.report,p.input_digest,p.expires_at FROM spotify_import_plans p
        JOIN spotify_import_accounts a ON a.owner=p.owner AND a.id=p.account
        WHERE p.id=? AND p.account=? AND p.policy=? AND p.minimum_ms=? AND p.revision=?
          AND p.expires_at=? AND p.retired=0 AND p.catalog_stale=0 AND p.history_stale=0
          AND p.challenge_hash IS NULL AND p.owner=(SELECT id FROM users WHERE username='phase64')
          AND (SELECT count(*) FROM users)=1 AND (SELECT count(*) FROM spotify_import_accounts)=1
        """, (plan, review["scope"], POLICY["mode"], POLICY["minimum_ms"],
              review["revision"], review["expires_at"])).fetchone()
    require(p is not None)
    report = json.loads(p["report"])
    files = dict(db.execute("SELECT digest,record_count FROM spotify_plan_files WHERE plan=?", (plan,)))
    require(files and len(files) == report["files"] and sum(files.values()) == report["detected"])
    require(sha("\n".join(sorted(files)).encode()) == p["input_digest"])
    require(set(report["excluded"]) <= EXCLUSIONS.keys())
    require(report["detected"] == report["eligible"] + sum(report["excluded"].values()))
    require(report["eligible"] == sum(report[k] for k in ("new", "review", "recognized", "repeated")))
    require(not report["cross_source"] and not report["recognized"] and not report["legacy_matches"])
    rows = db.execute("""
        SELECT o.file_digest,o.ordinal,o.occurrence_id,o.portable_origin,o.execution_outcome,o.measured_ms
        FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?
        """, (plan,))
    count = 0
    for digest, ordinal, occurrence, origin, outcome, measured in rows:
        require(outcome == "pending" and 1 <= ordinal <= files[digest] and measured >= POLICY["minimum_ms"])
        seed = f"{review['scope']}:{digest}:{ordinal}".encode()
        require(occurrence == sha(b"koito:spotify:occurrence:v1:" + seed)[:32]
                and origin == sha(b"koito:spotify:portable:v1:" + seed)[:32])
        count += 1
    require(count == report["eligible"])
    return report


# All result labels are fixed. Queries return booleans only. Never output database values.
ROWS = """
    SELECT g.recording, o.occurrence_id AS id, o.file_digest, o.evidence, o.candidate,
           o.second, o.nanos, o.measured_ms, o.offline_second,
           json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms') AS offline_ms,
           json_extract(o.spotify_timestamp_evidence,'$.offline_status') AS status,
           json_extract(o.spotify_timestamp_evidence,'$.offline') AS offline
    FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?1
"""


def signals(db, plan):
    def screen(labels, sql):
        row = db.execute("WITH obs AS (" + ROWS + ") " + sql, (plan,)).fetchone()
        require(len(row) == len(labels))
        return [label for label, flag in zip(labels, row) if flag]

    # Bit assignments from internal/spotifyhistory/plan.go at the pinned source.
    yield from screen([
        "Catalog creation or assignment required",
        "Competing catalog matches or recording identifiers",
        "Inconsistent catalog labels under a recording key",
        "Missing album evidence",
    ], """SELECT max((flags & 2) != 0), max((flags & 33) != 0), max((flags & 128) != 0),
                 max(album='') FROM spotify_plan_groups WHERE plan=?1""")
    yield from screen([
        "Different recording keys share the same catalog labels",
        "Same title and artist labels across different album labels",
    ], """, labels AS (
          SELECT title,artist,album,min(recording)<>max(recording) AS competing
          FROM spotify_plan_groups WHERE plan=?1 GROUP BY title,artist,album
        ), editions AS (
          SELECT max(competing) AS competing,count(*) AS variants FROM labels GROUP BY title,artist
        ) SELECT max(competing),max(variants>1) FROM editions""")
    yield from screen([
        "Missing recording URI",
        "Malformed or implausible offline evidence",
        "Offline marker without a usable instant",
        "Offline instant with an explicit online marker",
    ], """SELECT max(candidate=''), max(status IN ('negative','malformed','overflow','out_of_range')),
                 max(offline=1 AND offline_ms IS NULL), max(offline=0 AND offline_ms IS NOT NULL)
          FROM obs""")
    yield from screen([
        "Identical importer evidence within a file",
        "Identical importer evidence across files",
    ], """, copies AS (
          SELECT count(*) AS n, count(DISTINCT file_digest) AS files FROM obs GROUP BY evidence
        ) SELECT max(n>files), max(files>1) FROM copies""")
    yield from screen([
        "Competing evidence at an exact URI and exported instant",
        "Different validated offline instants for one export candidate",
        "Mixed availability of offline evidence for one export candidate",
    ], """, candidates AS (
          SELECT count(DISTINCT evidence) AS variants, count(DISTINCT offline_ms) AS instants,
                 count(offline_ms) < count(*) AS incomplete
          FROM obs WHERE candidate<>'' GROUP BY candidate
        ) SELECT max(variants>1 AND (incomplete OR variants>instants)),
                 max(instants>1), max(incomplete AND instants>0) FROM candidates""")
    yield from screen(["Reused offline instant with different observation evidence"], """
        SELECT EXISTS(SELECT 1 FROM obs WHERE offline_ms IS NOT NULL GROUP BY recording,offline_ms
                      HAVING min(evidence)<>max(evidence))""")
    # Use relative differences to preserve fractional precision without epoch-nanosecond overflow.
    yield from screen([
        "Separated repeats consistent with distinct plays",
        "Same recording and exact exported instant",
        "Nearby distinct export instants for the same recording",
        "Possible playback interval overlap at distinct export instants",
        "Shared export second across recording keys",
    ], """, ordered AS (
          SELECT recording,measured_ms,second-lag(second) OVER rec AS gap, nanos-lag(nanos) OVER rec AS fraction,
                 second-lag(second) OVER timeline AS global_gap,
                 nanos-lag(nanos) OVER timeline AS global_fraction,
                 lag(recording) OVER timeline AS prior
          FROM obs WINDOW rec AS (PARTITION BY recording ORDER BY second,nanos,id),
                          timeline AS (ORDER BY second,nanos,id)
        ) SELECT max(gap>2 AND (gap>604800 OR gap*1000000000+fraction>=measured_ms*1000000)),
                 max(gap=0 AND fraction=0),
                 max(gap<=2 AND (gap<>0 OR fraction<>0)),
                 max(global_gap<=604800 AND global_gap*1000000000+global_fraction
                     BETWEEN 1 AND measured_ms*1000000-1),
                 max(global_gap=0 AND prior<>recording) FROM ordered""")
    yield from screen(["Same recording near another observation via offline evidence"], """
        , instants AS (
          SELECT recording,id,second AS t,0 AS off FROM obs
          UNION ALL SELECT recording,id,offline_second,1 FROM obs WHERE offline_second IS NOT NULL
        ), neighbors AS (
          SELECT off, min(id) OVER w AS first_id, max(id) OVER w AS last_id
          FROM instants WINDOW w AS (PARTITION BY recording ORDER BY t
                                     RANGE BETWEEN 2 PRECEDING AND 2 FOLLOWING)
        ) SELECT max(off AND first_id<>last_id) FROM neighbors""")


def diagnose(home):
    with stopped_database(home) as (db, review):
        report = validate(db, review)
        findings = [label for reason, label in EXCLUSIONS.items() if report["excluded"].get(reason)]
        if review["checks"]["duplicate files or replay candidates"] and not report["repeated"]:
            findings.append("Repeated file receipt in saved review")
        findings.extend(signals(db, review["plan"]))
        expired = review["expires_at"] <= time.time()
    return expired, findings


def main():
    try:
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        os.umask(0o077)
        signal.signal(signal.SIGTERM, signal.default_int_handler)
        signal.signal(signal.SIGHUP, signal.default_int_handler)
        require(len(sys.argv) == 1)
        print("Checking the stopped Desktop TEST review offline…", flush=True)
        expired, findings = diagnose(Path.home())
        print("Expired plan · diagnostic use only" if expired else "Saved plan · unapproved")
        print("Structural review signals")
        for label in findings:
            print("- " + label)
        print("Completion and natural length of excluded material cannot be recovered from this plan.")
        print("Repeated evidence and possible overlaps require adjudication. Destination comparison pending.")
        print("STOP · No decisions, approval or import applied.")
        return 0
    except (Exception, KeyboardInterrupt):
        print("STOP · Cannot verify a private, stopped, unchanged review. Preserve the existing state.",
              file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
