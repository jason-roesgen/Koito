"""Only packaged synthetic inputs, each restore starts on its own control copy."""
import hashlib
import json
import os
from pathlib import Path
import shutil
import signal
import sqlite3
import subprocess
import sys
import tempfile
from contextlib import closing, nullcontext

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import rehearse as api


def sha(data):
    return hashlib.sha256(data).hexdigest()


def decode(data):
    lines = data.splitlines(keepends=True)
    header, *rows, end = map(json.loads, lines)
    assert header == {"format": "koito-listening-history", "version": "4"}
    assert end["kind"] == "end" and end["sha256"] == sha(b"".join(lines[:-1]))
    events, catalog = {}, {}
    for row in rows:
        if row["kind"] == "event":
            key = row["origin"], row["id"]
            assert key not in events
            events[key] = row
        else:
            key = row["kind"], row["ref"]
            assert key not in catalog
            catalog[key] = row
    assert len(events) == end["events"]
    return events, catalog


def verify(control, stream, combined, reuse):
    old, catalog = decode(control)
    incoming, source = decode(stream)
    events, after = decode(combined)
    assert len(old) == 3 and len(incoming) == 4 and len(events) == 7
    assert events.keys() == old.keys() | incoming.keys()
    assert all(events[key] == row for key, row in old.items())
    assert all(after[key] == row for key, row in catalog.items())
    assert sorted(row["source"] for row in old.values()) == ["navidrome", "navidrome", "unknown"]
    # Refs are local to each stream. Identify prior recordings by preserved events.
    previous = {catalog["track", row["track"]]["aliases"][0]["name"]: row["track"] for row in old.values()}
    assert set(previous) == {"Song", "Second", "Alternate (Live)"}
    assigned = {}
    for key, row in incoming.items():
        out = events[key]
        assert out | {"track": row["track"]} == row
        assert row["source"] == "spotify" and row["ingestion"] == "spotify_import"
        assert row["measured_ms"] == 30000 and row["listened_at_nanos"] == 101000000
        assert row["spotify_timestamp"]["offline_unix_ms"] == 1577836800000
        target = after["track", out["track"]]
        title = source["track", row["track"]]["aliases"][0]["name"]
        assert target["aliases"][0]["name"] == title
        assert assigned.setdefault(title, out["track"]) == out["track"]
        if reuse and title in previous:
            assert out["track"] == previous[title] and target["duration_seconds"] > 0
        else:
            assert out["track"] not in previous.values() and not target.get("duration_seconds")
            assert target["mbid"] is None
        album = after["album", target["album"]]
        assert target["credits"] == album["credits"] and len(target["credits"]) == 1
        credit, = target["credits"]
        assert credit["primary"]
        assert (("artist", credit["artist"]) in catalog) == reuse
        assert (("album", target["album"]) in catalog) == reuse
    assert set(assigned) == {"Song", "Second", "Alternate"} and len(set(assigned.values())) == 3
    assert len(after) == len(catalog) + (1 if reuse else 5)


def audit(path, original):
    with closing(sqlite3.connect(path.as_uri() + "?mode=ro", uri=True)) as db:
        db.execute("ATTACH DATABASE ? AS prior", (original.as_uri() + "?mode=ro&immutable=1",))
        assert db.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        assert not db.execute("PRAGMA foreign_key_check").fetchall()
        assert db.execute("SELECT version_id,is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1").fetchone() == (20, 1)
        for table in ("users", "listens", "tracks", "artists", "releases", "artist_tracks",
                      "artist_releases", "track_aliases", "artist_aliases", "release_aliases"):
            assert not db.execute(f"SELECT * FROM prior.{table} EXCEPT SELECT * FROM main.{table}").fetchall(), table
        assert db.execute("SELECT count(*),sum(measured_ms) FROM listens WHERE user_id=1 AND source='spotify'").fetchone() == (4, 120000)
        assert db.execute("SELECT count(*) FROM listens").fetchone() == (7,)


def exercise(root, server):
    stream = (ROOT / "source.ndjson").read_bytes()
    for case, route in (("plain", "http"), ("tagged", "http"), ("tagged", "offline")):
        print(f"Checking {route} · {case} synthetic control", flush=True)
        original = ROOT / (case + ".db")
        control = (ROOT / (case + ".ndjson")).read_bytes()
        s = server(root / (route + "-" + case))
        s.password = (ROOT / "password").read_text()
        path = s.data / "koito.db"
        shutil.copyfile(original, path)
        digest = sha(original.read_bytes())
        if route == "offline":
            expected = dict(Control=digest, Digest=sha(stream), Total=4, Replays=0, Reconcile=True)
            (s.data / "expected.json").write_text(json.dumps(expected))
            with (ROOT / "source.ndjson").open("rb") as f:
                subprocess.run([ROOT / "restore"], cwd=s.data, stdin=f, check=True, timeout=90,
                               env=dict(HOME=str(s.path), TMPDIR=str(s.scratch), SQLITE_TMPDIR=str(s.scratch)))
            audit(path, original)
        with s:
            if route == "http":
                assert s.export()[0] == control
                s.restore(stream, (4, 0))
            combined = s.export()[0]
            verify(control, stream, combined, route == "offline" or case == "plain")
            if route == "http":
                s.restore(stream, (0, 4))
                assert s.export()[0] == combined
            s.lock()
            s.check_disabled()
        audit(path, original)
        assert sha(original.read_bytes()) == digest and (ROOT / "source.ndjson").read_bytes() == stream
        print("PASS · replay, v4 evidence, catalog, attribution, lock, default-off, migration and SQLite", flush=True)


def main():
    if not __debug__ or sys.argv[1:] not in (["--local"], ["--pi2"]):
        raise SystemExit(2)
    os.umask(0o077)
    for sig in (signal.SIGHUP, signal.SIGTERM):
        signal.signal(sig, signal.default_int_handler)
    local = sys.argv[1] == "--local"
    if not local:
        import pi
    with (nullcontext((ROOT, api.Server)) if local else pi.isolation()) as (parent, server):
        with tempfile.TemporaryDirectory(prefix="koito-68-", dir=parent) as tmp:
            exercise(Path(tmp), server)
    print("PASS · all disposable restore paths verified and cleaned up")


if __name__ == "__main__":
    main()
