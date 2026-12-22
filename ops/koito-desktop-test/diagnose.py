"""Offline Phase 6.4.3. Inspect the stopped owner's unapproved desktop plan only."""
from collections import Counter
import contextlib
import getpass
from itertools import groupby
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
import warnings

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


def snapshot(base, extra=("identity.json", "review.json")):
    # Immutable SQLite ignores WAL. Never use that mode for an uncheckpointed database.
    names = (*extra, "data/koito.db", "data/koito.db-wal",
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
def locked_database(base, extra):
    for folder in (base, base / "data"):
        info = folder.lstat()
        require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and not info.st_mode & 0o077)
    lock = os.open(base, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        # Same lock as review.py. No API startup, pruning or refresh of an expired plan.
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        before = snapshot(base, extra)
        with contextlib.ExitStack() as stack:
            path = base / "data/koito.db"
            options = "?mode=ro&immutable=1"
            if before.get("data/koito.db-wal", (0, 0))[1]:
                # Isolate SQLite's WAL index creation from every original file.
                tmp = Path(stack.enter_context(tempfile.TemporaryDirectory(dir=base.parent, prefix=".koito-audit-")))
                for src in (path, path.with_name("koito.db-wal")):
                    shutil.copyfile(src, tmp / src.name)
                require(snapshot(base, extra) == before)
                path = tmp / "koito.db"
                options = "?mode=ro"
            db = stack.enter_context(contextlib.closing(sqlite3.connect(path.as_uri() + options, uri=True)))
            db.row_factory = sqlite3.Row
            db.execute("PRAGMA temp_store=MEMORY")
            db.execute("PRAGMA query_only=ON")
            db.execute("BEGIN")
            yield db
        require(snapshot(base, extra) == before)
    finally:
        os.close(lock)


@contextlib.contextmanager
def stopped_database(home):
    base = home / STATE
    with locked_database(base, ("identity.json", "review.json")) as db:
        identity = metadata(base / "identity.json")
        review = metadata(base / "review.json")
        require(identity["source"] == SOURCE and identity["scope"] == review["scope"]
                and identity["manifest"] == review["manifest"] and review["approved"] is False
                and review["policy"] == POLICY and review["cross_source"] == "not assessed"
                and re.fullmatch("[0-9a-f]{64}", review["manifest"])
                and re.fullmatch("[0-9a-f]{32}", review["scope"]))
        yield db, review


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


# Do not expose values from these queries. Output labels and bands are constants.
ROWS = """
    SELECT g.recording, o.occurrence_id AS id, o.file_digest, o.evidence, o.candidate,
           o.second, o.nanos, o.measured_ms, o.offline_second,
           json_extract(o.spotify_timestamp_evidence,'$.offline_unix_ms') AS offline_ms,
           json_extract(o.spotify_timestamp_evidence,'$.offline_status') AS status,
           json_extract(o.spotify_timestamp_evidence,'$.offline') AS offline
    FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?1
"""


BANDS = ("None", "Below 0.01%", "0.01% to below 0.1%", "0.1% to below 1%",
         "1% to below 5%", "5% or greater")


def band(n, total):
    require(0 <= n <= total)
    if not n:
        return BANDS[0]
    return BANDS[1 + sum(n * 10000 >= total * threshold for threshold in (1, 10, 100, 500))]


# One bit per signal. OR makes participation independent of the number of matching pairs.
CATALOG = {
    "new": "Catalog creation or assignment required",
    "competing": "Competing catalog matches or recording identifiers",
    "inconsistent": "Inconsistent catalog labels under a recording key",
    "no_album": "Missing album evidence",
    "same_labels": "Different recording keys share the same catalog labels",
    "editions": "Same title and artist labels across different album labels",
}
EVENTS = {
    "no_uri": "Missing recording URI",
    "invalid": "Malformed or implausible offline evidence",
    "unusable": "Offline marker without a usable instant",
    "online": "Offline instant with an explicit online marker",
    "within": "Identical importer evidence within a file",
    "across": "Identical importer evidence across files",
    "conflict": "Competing evidence at an exact URI and exported instant",
    "separate": "Different validated offline instants for one export candidate",
    "mixed": "Mixed availability of offline evidence for one export candidate",
    "reuse": "Reused offline instant with different observation evidence",
    "repeat": "Separated repeats consistent with distinct plays",
    "exact": "Same recording and exact exported instant",
    "near": "Nearby distinct export instants for the same recording",
    "interval": "Possible playback interval overlap at distinct export instants",
    "shared": "Shared export second across recording keys",
    "offline_near": "Same recording near another observation via offline evidence",
}
BITS = {key: 1 << i for i, key in enumerate(CATALOG | EVENTS)}
# Proposed holds only. Proximity, online markers, shared labels and editions alone are advisory.
HOLD = sum(BITS[k] for k in ("competing", "inconsistent", "no_uri", "within", "across",
                              "conflict", "reuse", "exact", "mixed", "separate"))
RISK = sum(BITS[k] for k in CATALOG | EVENTS if k not in ("new", "repeat"))


def mask(keys, values):
    return sum(BITS[k] for k, value in zip(keys, values, strict=True) if value)


def screen(db, plan):
    # Bit assignments from internal/spotifyhistory/plan.go at the pinned source.
    groups = {}
    for group, *flags in db.execute("""
        SELECT id,flags & 2,flags & 33,flags & 128,album='',
               min(recording) OVER names<>max(recording) OVER names,
               min(album) OVER credits<>max(album) OVER credits
        FROM spotify_plan_groups WHERE plan=?
        WINDOW names AS (PARTITION BY title,artist,album), credits AS (PARTITION BY title,artist)
    """, (plan,)):
        groups[group] = mask(CATALOG, flags)

    def query(sql):
        return db.execute("WITH obs AS (" + ROWS + ") " + sql, (plan,))

    events = {}
    for key, *flags in query("""
        SELECT id,candidate='',status IN ('negative','malformed','overflow','out_of_range'),
               offline=1 AND offline_ms IS NULL,offline=0 AND offline_ms IS NOT NULL,
               count(*) OVER (PARTITION BY evidence,file_digest)>1,
               min(file_digest) OVER fp<>max(file_digest) OVER fp
        FROM obs WINDOW fp AS (PARTITION BY evidence)
    """):
        events[key] = mask(("no_uri","invalid","unusable","online","within","across"), flags)

    # Work on distinct evidence variants before classifying a shared candidate.
    for key, *flags in query("""
        , candidates AS (
          SELECT candidate,count(DISTINCT evidence) AS variants,count(DISTINCT offline_ms) AS instants,
                 count(offline_ms)<count(*) AS incomplete
          FROM obs WHERE candidate<>'' GROUP BY candidate HAVING count(DISTINCT evidence)>1
        ) SELECT id,incomplete OR variants>instants,instants>1,incomplete AND instants>0
          FROM obs JOIN candidates USING(candidate)
    """):
        events[key] |= mask(("conflict", "separate", "mixed"), flags)
    for key, reused in query("""
        SELECT id,min(evidence) OVER cohort<>max(evidence) OVER cohort
        FROM obs WHERE offline_ms IS NOT NULL WINDOW cohort AS (PARTITION BY recording,offline_ms)
    """):
        if reused:
            events[key] |= BITS["reuse"]

    # A pair qualifies if at least one point is offline and the two IDs differ.
    # Mark both endpoints, including when one observation supplies both kinds of point.
    for key, in query("""
        , instants AS (
          SELECT recording,id,second AS t,0 AS off FROM obs
          UNION ALL SELECT recording,id,offline_second,1 FROM obs WHERE offline_second IS NOT NULL
        ), neighbors AS (
          SELECT id,off,min(id) OVER w AS lo,max(id) OVER w AS hi,
                 min(id) FILTER(WHERE off) OVER w AS off_lo,max(id) FILTER(WHERE off) OVER w AS off_hi
          FROM instants WINDOW w AS (PARTITION BY recording ORDER BY t RANGE BETWEEN 2 PRECEDING AND 2 FOLLOWING)
        ) SELECT id FROM neighbors WHERE (off AND lo<>hi) OR off_lo<>id OR off_hi<>id
    """):
        events[key] |= BITS["offline_near"]

    ordered = query("""SELECT recording,second,nanos,id,measured_ms FROM obs
                       ORDER BY recording,second,nanos""")
    previous = []
    for (recording, second, nanos), rows in groupby(ordered, lambda row: row[:3]):
        current = [(row[3], row[4]) for row in rows]
        if len(current) > 1:
            for key, _ in current:
                events[key] |= BITS["exact"]
        if previous and recording == prior_recording:
            gap = (second - prior_second) * 1_000_000_000 + nanos - prior_nanos
            nearby = second - prior_second <= 2
            flag = BITS["near" if nearby else "repeat"]
            matched = False
            for key, measured in current:
                if nearby or gap >= measured * 1_000_000:
                    events[key] |= flag
                    matched = True
            if matched:
                for key, _ in previous:
                    events[key] |= flag
        previous = current
        prior_recording, prior_second, prior_nanos = recording, second, nanos

    # Descending sweep: a later interval overlaps an earlier end if its inferred
    # start precedes that end. Equal ends are handled separately, touching is OK.
    timeline = query("""SELECT second,nanos,id,measured_ms,
                        min(recording) OVER w<>max(recording) OVER w
                        FROM obs WINDOW w AS (PARTITION BY second) ORDER BY second DESC,nanos DESC""")
    later = []
    earliest = None
    for (second, nanos), rows in groupby(timeline, lambda row: row[:2]):
        end = second * 1_000_000_000 + nanos
        for key, start in later:
            if start < end:
                events[key] |= BITS["interval"]
        later = []
        for _, _, key, measured, shared in rows:
            if shared:
                events[key] |= BITS["shared"]
            if earliest is not None and earliest < end:
                events[key] |= BITS["interval"]
            later.append((key, end - measured * 1_000_000))
        minimum = min(start for _, start in later)
        earliest = minimum if earliest is None else min(minimum, earliest)
    return groups, events


def deferrals(db, plan, groups, events):
    """Stable IDs only. A catalog uncertainty applies to every group for that key."""
    by_recording = {}
    group_flags = {}
    for group, recording, flags in db.execute(
            "SELECT id,recording,flags FROM spotify_plan_groups WHERE plan=?", (plan,)):
        group_flags[group] = recording, flags
        uncertainty = groups[group] & (BITS["competing"] | BITS["inconsistent"])
        if not recording.startswith("spotify:track:"):
            uncertainty |= BITS["no_uri"]
        by_recording[recording] = by_recording.get(recording, 0) | uncertainty
    held = {}
    for group, key in db.execute("""SELECT g.id,o.occurrence_id FROM spotify_plan_groups g
            JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?""", (plan,)):
        recording, flags = group_flags[group]
        reasons = (events[key] & HOLD) | by_recording[recording]
        # Only plain ReviewUnmatched is eligible for automatic new-recording proposals.
        # Preserve even an unexpected native review flag conservatively.
        if reasons or flags != 2:
            held[key] = [k for k, bit in BITS.items() if bit & reasons] or ["native_review"]
    return held


def prevalence(db, plan, eligible):
    groups, events = screen(db, plan)
    require(len(events) == eligible)
    group_sizes = Counter()
    direct = union = 0
    held = set()
    for group, key in db.execute("""SELECT g.id,o.occurrence_id FROM spotify_plan_groups g
        JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?""", (plan,)):
        group_sizes[group] += 1
        flags = groups[group] | events[key]
        union += bool(flags & RISK)
        if flags & HOLD:
            direct += 1
            held.add(group)
    require(sum(group_sizes.values()) == eligible)
    affected = sum(group_sizes[k] for k in held)
    revised = len(deferrals(db, plan, groups, events))
    result = []
    for heading, labels, masks in (("All review groups", CATALOG, groups),
                                   ("All minimum-eligible observations", EVENTS, events)):
        frequencies = Counter(masks.values())
        result.append(heading)
        for key, label in labels.items():
            count = sum(n for bits, n in frequencies.items() if bits & BITS[key])
            result.append(f"- {label} · {band(count, len(masks))}")
    for label, count in (("Any caution signal, counted once", union),
                         ("Proposed direct holds", direct),
                         ("Additional observations in those groups", affected-direct),
                         ("Whole-group hold footprint", affected),
                         ("Revised observation-level hold footprint", revised)):
        result.append(f"- {label} · {band(count, eligible)}")
    return result


# Mirror the accepted Go parser on validated sanitizer-v1 rows. Use Go's Unicode
# whitespace set rather than stripping Python's additional control separators.
SPACE = "\t\n\v\f\r \x85\xa0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200a\u2028\u2029\u202f\u205f\u3000"
NON_MUSIC = ("episode_name", "episode_show_name", "spotify_episode_uri", "audiobook_title",
             "audiobook_uri", "audiobook_chapter_uri", "audiobook_chapter_title")


def exclusion(row):
    uri = row.get("spotify_track_uri")
    if any(row.get(field) for field in NON_MUSIC) or (uri and not re.fullmatch("spotify:track:[a-zA-Z0-9]{22}", uri)):
        return "unsupported_media"
    if any(not (row.get(k) or "").strip(SPACE) for k in
           ("master_metadata_track_name", "master_metadata_album_artist_name")):
        return "missing_metadata"
    if row.get("ms_played") is None:
        return "missing_duration"
    measured = int(row["ms_played"])
    if measured == 0:
        return "zero_duration"
    return "below_minimum" if measured < POLICY["minimum_ms"] else None


def completion(db, review, report, directory):
    # Only load the private-file reader for an explicitly selected directory.
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    import review as reader

    require(directory.is_absolute() and directory.resolve(strict=True) == directory)
    manifest = directory / "manifest.json"
    require(sha(reader.read_file(manifest, 128 * 1024)) == review["manifest"])
    digest, files = reader.verified_manifest(directory)
    require(digest == review["manifest"])
    plan = review["plan"]
    limits = dict(db.execute("SELECT digest,record_count FROM spotify_plan_files WHERE plan=?", (plan,)))
    require(set(limits) == {item["output_sha256"] for item in files})
    # Use the exact saved file and source ordinal, including gaps for exclusions.
    require(0 < sum(limits.values()) <= reader.sanitizer.MAX_ROWS)
    planned = {key: bytearray(n + 1) for key, n in limits.items()}
    for key, ordinal in db.execute("""SELECT file_digest,ordinal FROM spotify_plan_occurrences o
            JOIN spotify_plan_groups g ON o.group_id=g.id WHERE g.plan=?""", (plan,)):
        require(not planned[key][ordinal])
        planned[key][ordinal] = 1
    excluded, marked = Counter(), Counter()
    seen = set()
    for item in files:
        key = item["output_sha256"]
        data = reader.audio_bytes(directory, item)
        if key in seen:
            continue
        seen.add(key)
        rows = reader.sanitizer.parse(data)
        require(len(rows) == limits[key] and all(row.keys() <= reader.sanitizer.KEEP for row in rows)
                and reader.sanitizer.render(rows) == data)
        for ordinal, row in enumerate(rows, 1):
            reason = exclusion(row)
            require(bool(planned[key][ordinal]) == (reason is None))
            if reason:
                excluded[reason] += 1
                if row.get("reason_end") == "trackdone":
                    marked[reason] += 1
        del rows
    require(excluded == report["excluded"] and sha(reader.read_file(manifest, 128 * 1024)) == digest)
    total = report["detected"]
    additions = sum(marked[k] for k in ("below_minimum", "zero_duration", "missing_duration"))
    return [
        "Completion marker check · all detected observations in distinct files",
        "- Excluded with trackdone, all reasons · " + band(sum(marked.values()), total),
        "- Marked but still invalid or unsupported · " + band(sum(marked.values()) - additions, total),
        "- Additional eligible under completed_or_minimum · " + band(additions, total),
        "- Of all detected, marked with positive subthreshold measurement · " + band(marked["below_minimum"], total),
        "- Of all detected, marked with zero measurement · " + band(marked["zero_duration"], total),
        "- Of all detected, marked with missing measurement · " + band(marked["missing_duration"], total),
        "A completion marker does not establish natural length or uninterrupted playback.",
    ]


def diagnose(home, directory=None):
    with stopped_database(home) as (db, review):
        report = validate(db, review)
        findings = ["All detected observations in distinct files"]
        for key, label in EXCLUSIONS.items():
            findings.append(f"- {label} · {band(report['excluded'].get(key, 0), report['detected'])}")
        if review["checks"]["duplicate files or replay candidates"] and not report["repeated"]:
            findings.append("Repeated upload receipt · identical files counted once")
        findings.extend(prevalence(db, review["plan"], report["eligible"]))
        if directory is not None:
            findings.extend(completion(db, review, report, directory))
        else:
            findings.append("Completion check skipped. The saved plan lacks excluded completion markers.")
        expired = review["expires_at"] <= time.time()
    return expired, findings


def main():
    try:
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        os.umask(0o077)
        signal.signal(signal.SIGTERM, signal.default_int_handler)
        signal.signal(signal.SIGHUP, signal.default_int_handler)
        require(len(sys.argv) == 1)
        home = Path.home()
        directory = None
        if sys.stdin.isatty():
            with warnings.catch_warnings():
                warnings.simplefilter("error", getpass.GetPassWarning)
                value = getpass.getpass("Optional completion check · hidden verified/ path, Enter to skip: ")
            if value:
                directory = home / value[2:] if value.startswith("~/") else Path(value)
        print("Checking the stopped Desktop TEST review offline…", flush=True)
        expired, findings = diagnose(home, directory)
        print("Expired plan · diagnostic use only" if expired else "Saved plan · unapproved")
        print("Structural review signals · categories overlap, do not add bands")
        print(*findings, sep="\n")
        print("STOP · No decisions, approval or import applied. Destination comparison pending.")
        return 0
    except (Exception, KeyboardInterrupt):
        print("STOP · Cannot verify the stopped review or optional frozen input. Preserve the existing state.",
              file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
