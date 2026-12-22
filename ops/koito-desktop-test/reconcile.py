"""Owner-only offline migration and comparison. No application or restore entry point."""
from bisect import bisect_left, bisect_right
from collections import Counter, defaultdict
from contextlib import contextmanager
import fcntl
import json
import os
from pathlib import Path
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import unicodedata

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import diagnose as d
import ingest as i
import preserve as p
import review as r
import snapshot_source as snapshot

require = d.require
WORK = ".koito-jr-reconciliation"
RESERVE = 10 << 30
NS = 10**9
WINDOW = 2 * NS
LOCKED = dict(KOITO_WRAPPED_PREMIERE_LOCK="true", KOITO_WRAPPED_PREMIERE_TZ="Europe/Berlin",
              KOITO_WRAPPED_PREMIERE_AT="12-31T00:00", KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="false",
              KOITO_SKIP_IMPORT="true", KOITO_ENABLE_LBZ_RELAY="false", KOITO_NAVIDROME_METADATA="false",
              KOITO_WRAPPED_SOUNDTRACK="false", KOITO_FETCH_IMAGES_DURING_IMPORT="false",
              KOITO_DISABLE_MUSICBRAINZ="true", KOITO_DISABLE_DEEZER="true",
              KOITO_DISABLE_COVER_ART_ARCHIVE="true", KOITO_BIND_ADDR="127.0.0.1",
              KOITO_LOGIN_GATE="true", TZ="Europe/Berlin")


@contextmanager
def workspace(root, *, fresh_fork=False):
    for path in (root, root/"baseline", root/"control", root/"rehearsal", root/"scratch"):
        info = p.directory(path).stat()
        require(info.st_uid == os.getuid() and not info.st_mode & 0o077 and
                info.st_dev == root.stat().st_dev)
    fd = os.open(root, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        require(fresh_fork or not any((root/"rehearsal").iterdir()))
        with tempfile.TemporaryDirectory(dir=root/"scratch") as private:
            previous = os.environ.get("SQLITE_TMPDIR")
            os.environ["SQLITE_TMPDIR"] = private
            try:
                yield Path(private)
            finally:
                if previous is None:
                    del os.environ["SQLITE_TMPDIR"]
                else:
                    os.environ["SQLITE_TMPDIR"] = previous
    finally:
        os.close(fd)


def helper(mode, cwd, tmp):
    env = dict(LOCKED, HOME=str(tmp), TMPDIR=str(tmp), SQLITE_TMPDIR=str(tmp))
    result = subprocess.run([ROOT/"reconcile-snapshot", mode], cwd=cwd, env=env,
                            stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    require(result.returncode == 0)


def baseline(root):
    path = root/"baseline/koito.db"
    receipt = d.metadata(path.parent/"verified.json")
    require(not path.stat().st_mode & 0o277 and i.checksum(path) == receipt["sha256"])
    with p.immutable(path) as db:
        db.row_factory = None
        require(snapshot.owner(db) == receipt["schema"] <= 20)
        require(db.execute("PRAGMA integrity_check").fetchone()[0] == "ok")
        require(not db.execute("PRAGMA foreign_key_check").fetchone())
    return path, receipt


def migration_check(original, migrated):
    # Compare using SQLite, including opaque Wrapped payloads. Nothing is rendered.
    with p.immutable(migrated) as db:
        db.row_factory = None
        i.integrity(db)
        require(snapshot.owner(db) == 20)
        db.execute("ATTACH DATABASE ? AS old", (original.as_uri()+"?mode=ro&immutable=1",))
        tables = {row[0] for row in db.execute("SELECT name FROM old.sqlite_master WHERE type='table'")}
        essential = ("users", "artists", "tracks", "releases", "artist_aliases", "track_aliases",
                     "release_aliases", "artist_tracks", "artist_releases")
        require(set(essential) <= tables)
        for table in (*essential, "wrapped_editions", "wrapped_personal_editions",
                      "navidrome_track_metadata", "navidrome_album_metadata", "portable_instance",
                      "spotify_import_accounts", "spotify_execution_recordings", "spotify_replay_links"):
            if table not in tables:
                if table != "portable_instance":
                    require(not db.execute(f"SELECT 1 FROM main.{table} LIMIT 1").fetchone())
                continue
            for left, right in (("old", "main"), ("main", "old")):
                require(not db.execute(f"SELECT * FROM {left}.{table} EXCEPT SELECT * FROM {right}.{table} LIMIT 1").fetchone())
        # Migration 005 retains the legacy rowid. New source fields start unclassified.
        cols = {row[1] for row in db.execute("PRAGMA old.table_info(listens)")}
        require({"track_id", "listened_at", "user_id", "client"} <= cols)
        require(cols <= {row[1] for row in db.execute("PRAGMA main.table_info(listens)")})
        tests = [f'a."{c}" IS b."{c}"' for c in cols - {"portable_origin", "portable_event"}]
        for name, value in (("source", "'unknown'"), ("provenance", "'unclassified'"),
                            ("ingestion", "'unknown'"), ("measured_ms", "NULL"),
                            ("external_key", "NULL"), ("listened_at_nanos", "NULL"),
                            ("spotify_timestamp_evidence", "NULL")):
            if name not in cols:
                tests.append(f"b.{name} IS {value}")
        if "replay_namespace" not in cols:
            tests.append("b.replay_namespace=CASE WHEN b.source='unknown' THEN 'legacy' ELSE b.source END")
        if "portable_origin" in cols:
            tests.append("""((a.portable_origin IS NULL AND b.portable_event=a.rowid) OR
                          (a.portable_origin IS b.portable_origin AND a.portable_event IS b.portable_event))""")
        else:
            tests.append("b.portable_event=a.rowid")
        require(db.execute("SELECT (SELECT count(*) FROM old.listens)=(SELECT count(*) FROM main.listens)").fetchone()[0])
        require(not db.execute("""SELECT 1 FROM old.listens a LEFT JOIN main.listens b ON b.event_id=a.rowid
            WHERE b.event_id IS NULL OR (""" + " AND ".join(tests) + ") IS NOT TRUE LIMIT 1").fetchone())
        require(not db.execute("""SELECT 1 FROM main.listens WHERE portable_origin IS NULL OR
            length(portable_origin)<>32 OR portable_event IS NULL OR portable_event<=0 OR
            portable_recording_evidence IS NULL OR length(portable_recording_evidence)<>32 LIMIT 1""").fetchone())


def control(root, tmp, original, receipt, *, source=d.SOURCE):
    folder = root/"control/migrated"
    db = folder/"koito.db"
    binding = dict(source=source, baseline=receipt["sha256"])
    if not os.path.lexists(folder):
        require(shutil.disk_usage(root).free > RESERVE + 4 * original.stat().st_size)
        stage = tmp/"migration"
        stage.mkdir(mode=0o700)
        path = stage/"koito.db"
        p.copy_file(original, path, receipt["sha256"])
        helper("migrate", stage, tmp)
        migration_check(original, path)
        require(shutil.disk_usage(root).free > RESERVE and i.checksum(original) == receipt["sha256"])
        r.store(stage/"verified.json", dict(binding, sha256=i.checksum(path)))
        for file in (path, stage/"verified.json"):
            file.chmod(0o400)
        stage.rename(folder)
    else:
        p.directory(folder)
        require(d.metadata(folder/"verified.json") == dict(binding, sha256=i.checksum(db)))
        migration_check(original, db)
    return db


def norm(value):
    return " ".join(unicodedata.normalize("NFKC", value).casefold().split())


VERSION = re.compile(r"\b(remix|mix|edit|version|live|remaster(?:ed)?|acoustic|instrumental|demo|radio|mono|stereo|extended)\b")


def base_title(value):
    # A loose candidate key only. Always keep full titles for conflict detection.
    return re.split(r"\s+(?:-|–|—|\(|\[|feat\.?\s|ft\.?\s)", value, maxsplit=1)[0]


def catalog(db):
    result = defaultdict(lambda: defaultdict(set))
    for track, recording, release in db.execute("""SELECT t.id,t.musicbrainz_id,r.musicbrainz_id
            FROM tracks t JOIN releases r ON t.release_id=r.id"""):
        item = result[track]
        for kind, value in (("mbid", recording), ("release", release)):
            if value:
                item[kind].add(value.lower())
    for track, uri in db.execute("SELECT track,recording FROM spotify_execution_recordings"):
        if track in result and re.fullmatch("spotify:track:[A-Za-z0-9]{22}", uri):
            result[track]["uri"].add(uri)
    for track, label, primary in db.execute("SELECT track_id,alias,is_primary FROM track_aliases"):
        item = result[track]
        item["title"].add(norm(label))
        if primary:
            item["primary title"].add(norm(label))
    for track, label in db.execute("""SELECT t.id,a.alias FROM tracks t
            JOIN release_aliases a ON a.release_id=t.release_id"""):
        result[track]["album"].add(norm(label))
    for track, artist, primary, mbid in db.execute("""SELECT a.track_id,n.alias,a.is_primary,r.musicbrainz_id
            FROM artist_tracks a JOIN artist_aliases n USING(artist_id) JOIN artists r ON r.id=a.artist_id"""):
        item = result[track]
        item["artist"].add(norm(artist))
        if primary:
            item["primary artist"].add(norm(artist))
        if mbid:
            item["credit"].add(mbid.lower())
    for track, artist, primary in db.execute("""SELECT t.id,n.alias,a.is_primary FROM tracks t
            JOIN artist_releases a ON a.release_id=t.release_id JOIN artist_aliases n USING(artist_id)"""):
        result[track]["album credits"].add((norm(artist), primary))
    for track, raw, album in db.execute("""SELECT t.track_id,t.metadata,a.metadata
            FROM navidrome_track_metadata t LEFT JOIN navidrome_album_metadata a
            ON a.source=t.source AND a.external_id=t.album_id"""):
        item = result[track]
        meta = json.loads(raw)
        release = json.loads(album) if album else {}
        if release.get("version"):
            item["version"].add(norm(release["version"]))
        for key in ("title", "album", "artist", "version"):
            if meta.get(key):
                item[key].add(norm(meta[key]))
        for key, value in (("mbid", meta.get("recording_mbid")), ("release", release.get("release_mbid"))):
            if value:
                item[key].add(value.lower())
        for code in meta.get("isrc") or []:
            if re.fullmatch("[A-Z]{2}[A-Z0-9]{3}[0-9]{7}", code):
                item["isrc"].add(code)
    for item in result.values():
        for title in item["title"]:
            if base_title(title):
                item["base"].add(base_title(title))
            if VERSION.search(title):
                item["version"].add(title)
    return result


# Each output category counts a given incoming track or event at most once.
CATALOG = {
    "uri": "Shared Spotify recording identifier", "mbid": "Shared recording MBID",
    "isrc": "Shared ISRC support", "release": "Shared release MBID", "credit": "Shared artist MBID",
    "labels": "Matching normalized title and artist evidence",
    "identifier conflict": "Competing recording identifiers",
    "title": "Title or alias differences", "artist": "Artist or primary credit differences",
    "album": "Album or release differences", "version": "Version or mix differences",
    "multiple": "Multiple destination recording candidates", "none": "No catalog candidate found",
}
EVENTS = {
    "replay": "Portable identity and immutable facts agree",
    "collision": "Conflicting portable identity, scoped key or replay claim",
    "marker": "Shared opaque recording evidence",
    "exact": "Candidate with exact known precision",
    "second": "Candidate in same stored second with unknown precision",
    "near": "Nearby candidate at distinct instants", "offline": "Offline timestamp candidate",
    "boundary": "Whole-second boundary with uncertain precision",
    "start": "Measured start versus end hypothesis",
    "time only": "Time coincidence without corroborated catalog match",
    "navidrome": "Candidate against Navidrome-classified history",
    "unknown": "Candidate against unclassified history",
    "spotify": "Candidate against Spotify-classified history",
    "repeat": "Separated repeat consistent with another play",
    "multiple": "Competing event pairings",
    "possible": "Any independently keyed possible duplicate",
}


def compare_catalog(incoming, existing):
    index = defaultdict(set)
    keys = ("uri", "mbid", "isrc", "base")
    for track, item in existing.items():
        for key in keys:
            for value in item.get(key, ()):
                index[key, value].add(track)
    counts, matches = Counter(), {}
    for track, item in incoming.items():
        flags = set()
        found = matches[track] = set()
        candidates = set()
        for key in keys:
            for value in item.get(key, ()):
                candidates.update(index.get((key, value), ()))
        for candidate in candidates:
            other = existing[candidate]
            shared = {k for k in item.keys() & other.keys() if item[k] & other[k]}
            if not (shared & {"uri", "mbid", "isrc"} or
                    ("base" in shared and shared & {"artist", "album", "credit", "release"})):
                continue
            found.add(candidate)
            flags.update(shared & {"uri", "mbid", "isrc", "release", "credit"})
            if {"title", "artist"} <= shared:
                flags.add("labels")
            if any(item.get(k) and other.get(k) and item[k] != other[k] for k in ("mbid", "uri", "isrc")):
                flags.add("identifier conflict")
            if item.get("credit") != other.get("credit"):
                flags.add("artist")
            if item.get("album credits") != other.get("album credits"):
                flags.add("album")
            for key, detail in (("artist", "primary artist"), ("title", "primary title"),
                                ("album", "release"), ("version", "version")):
                if item.get(key) != other.get(key) or item.get(detail) != other.get(detail):
                    flags.add(key)
        if not found:
            flags.add("none")
        if len(found) > 1:
            flags.add("multiple")
        counts.update(flags)
    return counts, matches


def points(row):
    end = row["listened_at"] * NS + (row["listened_at_nanos"] or 0)
    yield end, "export"
    if row["measured_ms"] and row["measured_ms"] > 0:
        yield end - row["measured_ms"] * 10**6, "start"
    if row["spotify_offline_ms"] is not None:
        yield row["spotify_offline_ms"] * 10**6, "offline"


FACTS = ("listened_at", "listened_at_nanos", "client", "ingestion", "measured_ms",
         "replay_namespace", "external_key", "portable_recording_evidence", "spotify_timestamp_evidence")


def compare_events(src, dst, matches, record_pair=None):
    # Both immutable stores have already been checked for a single owner.
    timeline, by_id, claims, markers = [], {}, set(), set()
    for row in dst.execute("SELECT * FROM listens"):
        by_id[row["portable_origin"], row["portable_event"]] = row
        markers.add(row["portable_recording_evidence"])
        namespace, external = row["replay_namespace"], row["external_key"]
        if external is not None:
            claims.add((namespace, external))
            if row["ingestion"] == "spotify_import":
                claims.add((namespace, external[65:97]))
        for t, kind in points(row):
            timeline.append((t, kind, row["event_id"], row))
    for account, occurrence, origin in dst.execute("SELECT account,occurrence,origin FROM spotify_replay_links"):
        claims.add(("spotify:account:v1:"+account, occurrence))
        claims.add(origin)
    timeline.sort(key=lambda point: point[0])
    clock = [point[0] for point in timeline]
    last, first, contested = {}, {}, set()
    counts = Counter()
    total = src.execute("SELECT count(*) FROM listens").fetchone()[0]
    progress = r.Progress("Comparing identities and timing evidence")
    for n, row in enumerate(src.execute("SELECT * FROM listens ORDER BY listened_at,event_id"), 1):
        flags, paired = set(), set()
        origin = row["portable_origin"]
        known = by_id.get((origin, row["portable_event"]))
        namespace, external = row["replay_namespace"], row["external_key"]
        if known is not None:
            flags.add("replay" if all(row[k] == known[k] for k in FACTS) else "collision")
        elif origin in claims or (namespace, external) in claims or (namespace, external[65:97]) in claims:
            flags.add("collision")
        if row["portable_recording_evidence"] in markers:
            flags.add("marker")
        track = row["track_id"]
        for t, kind in points(row):
            if kind == "export":
                if track in last and t-last[track] > WINDOW + (row["measured_ms"] or 0)*10**6:
                    flags.add("repeat")
                last[track] = t
            # Unknown precision spans its stored second. Keep uncertain edge
            # candidates separate from measured differences within the window.
            for j in range(bisect_left(clock, t-WINDOW-NS+1), bisect_right(clock, t+WINDOW+NS-1)):
                when, other, event, dest = timeline[j]
                if dest is known or kind == other == "start":
                    continue
                edge = abs(t-when) > WINDOW
                if edge:
                    earlier, role = (row, kind) if t < when else (dest, other)
                    if role == "offline" or earlier["listened_at_nanos"] is not None:
                        continue
                plausible = dest["track_id"] in matches[track]
                if record_pair is not None:
                    record_pair(row, dest, kind, other, edge, plausible)
                if not plausible:
                    flags.add("time only")
                    continue
                paired.add(event)
                flags.update(("possible", dest["source"]))
                if edge:
                    flags.add("boundary")
                if "offline" in (kind, other):
                    flags.add("offline")
                if "start" in (kind, other):
                    flags.add("start")
                if kind == other == "export" and not edge:
                    if row["listened_at"] == dest["listened_at"] and (
                            row["listened_at_nanos"] is None or dest["listened_at_nanos"] is None):
                        flags.add("second")
                    else:
                        flags.add("exact" if t == when else "near")
        if len(paired) > 1:
            contested.add(n)
        for event in paired:
            earlier = first.setdefault(event, n)
            if earlier != n:
                contested.update((n, earlier))
        counts.update(flags)
        progress.update(n, total)
    counts["multiple"] = len(contested)
    return counts, total


def run(home, bundle):
    root = home/WORK
    require(not root.is_relative_to(bundle) and not bundle.is_relative_to(root))
    with workspace(root) as tmp:
        print("Step 1/5 · Checking the inventory, account scope, deferrals and PROD snapshot…")
        index = r.read_file(bundle/p.INDEX, 128 * 1024)
        require(p.verify(bundle))
        original, receipt = baseline(root)
        print("Step 2/5 · Validating portable v4 against the pinned export projection…")
        helper("verify", bundle, tmp)
        print("Step 3/5 · Checking the isolated migration, catalog and saved editions…")
        path = control(root, tmp, original, receipt)
        digest = d.metadata(path.parent/"verified.json")["sha256"]
        with p.immutable(bundle/"committed/data/koito.db") as src, p.immutable(path) as dst:
            print("Step 4/5 · Indexing recording identifiers, credits, editions and aliases…")
            incoming, existing = catalog(src), catalog(dst)
            used = {row[0] for row in src.execute("SELECT DISTINCT track_id FROM listens")}
            incoming = {track: incoming[track] for track in used}
            support = {key: all(any(item.get(key) for item in library.values())
                                for library in (incoming, existing)) for key in ("uri", "mbid", "isrc")}
            catalog_counts, matches = compare_catalog(incoming, existing)
            event_counts, total = compare_events(src, dst, matches)
        print("Step 5/5 · Checking original and control digests…")
        require(i.checksum(original) == receipt["sha256"] and i.checksum(path) == digest)
        require(r.read_file(bundle/p.INDEX, 128 * 1024) == index and p.inventory(bundle) == json.loads(index)["files"])
        print("Verified · isolated migration, preserved destination and portable v4 evidence.")
        for key, label in (("uri", "Spotify recording IDs"), ("mbid", "Recording MBIDs"), ("isrc", "ISRCs")):
            print(label + (" · available on both sides" if support[key] else " · unavailable on one or both sides"))
        for group, labels, counts, size in (("Incoming recordings", CATALOG, catalog_counts, len(incoming)),
                                           ("Committed incoming events", EVENTS, event_counts, total)):
            print(group + " · overlapping categories, never add bands")
            for key, label in labels.items():
                print(label + " · " + d.band(counts[key], size))
        if event_counts["collision"]:
            print("HOLD · resolve identity conflicts before considering any restore.")
        if event_counts["possible"] or event_counts["time only"]:
            print("Review possible overlaps and timing conventions. Preserve independently supported repeats.")
        if any(catalog_counts[k] for k in ("multiple", "identifier conflict", "version", "album", "artist", "title")):
            print("Review competing catalog, credit or edition evidence before assignment.")
        print("Stopped before restore · no events added, no services started. Keep the verified control.")


def main():
    os.umask(0o077)
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.default_int_handler)
    try:
        require(__debug__ and sys.stdin.isatty() and sys.stdout.isatty())
        require((ROOT/"SOURCE").read_text().strip() == d.SOURCE)
        print("Offline analysis only. Allow several minutes for verification and migration.")
        bundle = p.prompt("Verified recovery bundle directory")
        run(Path.home(), bundle)
    except (Exception, KeyboardInterrupt):
        print("STOP · Incomplete comparison. Preserve originals and any verified control. No restore attempted.",
              file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
