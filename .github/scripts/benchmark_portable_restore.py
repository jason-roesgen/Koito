"""Measure staged portable recovery against an isolated Koito binary."""
import argparse
from contextlib import closing
import hashlib
from pathlib import Path
import sqlite3
import time

from benchmark_spotify_execution import Instance, PORTABLE, compare_portable_files, log, stats

API = "/apis/portable-restore/"
HEADERS = {"X-Koito-Portable-Restore": "1", "X-Koito-History-Destination": "1"}


def phase(app, expected, deadline=5400, during=None):
    end = time.monotonic() + deadline
    hashes = set()
    while time.monotonic() < end:
        state = app.call(API)
        if state["state"] == expected:
            return state
        if state["state"] in {"failed", "cancelled", "staged"}:
            raise RuntimeError(state)
        marker = (state["state"], state.get("stage"))
        if marker not in hashes:
            log("progress", state=state["state"], phase=state.get("stage"), events=state["events"])
            hashes.add(marker)
        if during and state.get("stage") == "checking" and state["events"] >= 1024:
            during()
            during = None
        time.sleep(1)
    raise RuntimeError(f"timed out waiting for {expected}")


def scrobble(app):
    data = {"listen_type": "single", "payload": [{"listened_at": 1800000001, "track_metadata": {
        "track_name": "Concurrent synthetic request", "artist_name": "Synthetic request", "release_name": "Synthetic request"}}]}
    begin = time.monotonic()
    with app.response("/apis/listenbrainz/1/submit-listens", "POST", data,
                      {"Authorization": "Token " + app.key}) as r:
        status, retry = r.status, r.getheader("Retry-After")
        r.read()
    elapsed = time.monotonic() - begin
    assert status in (200, 503), status
    if status == 503:
        assert retry == "5", retry
    log("scrobble", status=status, seconds=elapsed, retry_after=retry)
    return status, elapsed


def run(args):
    root = args.output.resolve()
    root.mkdir()
    file = args.archive.resolve()
    with file.open("rb") as stream:
        expected_digest = hashlib.file_digest(stream, "sha256").hexdigest()
    app = Instance(args.binary.resolve(), root, "restore")
    timings = []
    try:
        app.start()
        started = time.monotonic()
        job = app.call(API, "POST", file, expected=201, headers=HEADERS | {"Content-Type": "application/x-ndjson"})
        assert job["sha256"] == expected_digest and job["bytes"] == file.stat().st_size
        log("upload", seconds=time.monotonic()-started, size=job["bytes"])
        route = API + job["id"]
        started = time.monotonic()
        app.call(route + "/analyze", "POST", expected=202, headers=HEADERS)
        job = phase(app, "review")
        log("analysis", seconds=time.monotonic()-started, result=job["result"])
        assert job["result"]["inserted"] == args.events
        headers = HEADERS | {"X-Koito-History-Digest": expected_digest, "X-Koito-History-Preview": job["revision"]}
        started = time.monotonic()
        app.call(route + "/apply", "POST", expected=202, headers=headers)
        log("confirmation", seconds=time.monotonic()-started)
        def contention():
            for _ in range(getattr(args, "contending_scrobbles", 4)):
                timings.append(scrobble(app))
        result = phase(app, "completed", during=contention)
        log("restore", seconds=time.monotonic()-started, result=result["result"])
        assert result["result"]["inserted"] == args.events
        assert not list((app.root/"portable-restore").glob("*.ndjson"))
        for entry in app.logs:
            with entry.open() as lines:
                for line in lines:
                    if "BENCHMARK_PORTABLE_CLEANUP " in line:
                        duration_ns = int(line.split("BENCHMARK_PORTABLE_CLEANUP ")[1])
                        log("payload_cleanup", seconds=duration_ns / 1e9)
        with closing(sqlite3.connect(app.db)) as db:
            assert db.execute("SELECT count(*) FROM listens").fetchone() == (args.events,)
            assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
            assert db.execute("PRAGMA foreign_key_check").fetchone() is None
        output = root / "restored.ndjson"
        elapsed = app.download(output)
        assert compare_portable_files(file, output, root/"comparison.sqlite") == args.events
        log("verified", events=args.events, export_seconds=elapsed)
        assert scrobble(app)[0] == 200
        assert scrobble(app)[0] == 200
        with closing(sqlite3.connect(app.db)) as db:
            assert db.execute("SELECT count(*) FROM listens").fetchone() == (args.events+1,)
        started = time.monotonic()
        app.call(route, "DELETE", expected=204, headers=HEADERS)
        log("summary_dismissal", seconds=time.monotonic()-started,
            scrobble_latency=stats([t for _, t in timings]),
            retryable_responses=sum(status == 503 for status, _ in timings))
        assert app.call(API) is None
    finally:
        app.stop()
        if app.samples:
            log("resources", **dict(zip(("peak_rss_kib","peak_open_scratch_bytes","peak_db_bytes","peak_wal_bytes"),
                                         map(max, zip(*app.samples)))))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("archive", type=Path)
    parser.add_argument("output", type=Path)
    parser.add_argument("--events", type=int, default=600_164)
    run(parser.parse_args())
