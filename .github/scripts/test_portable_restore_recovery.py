"""Interrupt staged HTTP jobs on disposable servers using a compact synthetic file."""
import argparse
from contextlib import closing
import hashlib
import json
from pathlib import Path
import sqlite3
import time

from benchmark_portable_restore import API, HEADERS
from benchmark_spotify_execution import Instance, compare_portable_files, log


def fixture(output, original, limit):
    # Reduce both the event and catalog portions. A complete hierarchy for the
    # retained events is required by the strict portable decoder.
    records = {"artist": {}, "album": {}, "track": {}}
    events = []
    linked = False
    with original.open("rb") as stream:
        header = next(stream)
        for line in stream:
            row = json.loads(line)
            kind = row["kind"]
            if kind == "event":
                if not linked and row.get("replay_namespace", "").startswith("spotify:account:v1:"):
                    row["spotify_replay_links"] = [{"occurrence": "d"*32, "origin": "e"*32}]
                    line = (json.dumps(row) + "\n").encode()
                    linked = True
                events.append((row, line))
                if len(events) == limit:
                    break
            elif kind != "end":
                records[kind][row["ref"]] = (row, line)
    assert len(events) == limit and linked
    tracks = {event["track"] for event, _ in events}
    albums = {records["track"][track][0]["album"] for track in tracks}
    artists = {credit["artist"] for kind, refs in (("track", tracks), ("album", albums))
               for ref in refs for credit in records[kind][ref][0].get("credits", [])}
    h = hashlib.sha256()
    with output.open("wb") as stream:
        def write(line):
            h.update(line)
            stream.write(line)
        write(header)
        for kind, refs in (("artist", artists), ("album", albums), ("track", tracks)):
            for ref, (_, line) in records[kind].items():
                if ref in refs:
                    write(line)
        for _, line in events:
            write(line)
        stream.write((json.dumps({"kind": "end", "events": limit, "sha256": h.hexdigest()}) + "\n").encode())


def wait(app, state, stage=None):
    end = time.monotonic() + 90
    while time.monotonic() < end:
        job = app.call(API)
        if job["state"] == state and (not stage or job.get("stage") == stage):
            return job
        if job["state"] in {"failed", "completed", "cancelled"}:
            raise RuntimeError(job)
        time.sleep(.02)
    raise RuntimeError(job)


def count(app, expected):
    with closing(sqlite3.connect(app.db)) as db:
        assert db.execute("SELECT count(*) FROM listens").fetchone() == (expected,)
        if not expected:
            assert db.execute("SELECT count(*) FROM tracks").fetchone() == (0,)


def run(binary, original, root):
    root.mkdir()
    path, alternate = root / "compact.ndjson", root / "alternate.ndjson"
    fixture(path, original, 12000)
    fixture(alternate, original, 12001)
    app = Instance(binary, root, "recovery")
    try:
        app.start()

        def fresh():
            job = app.call(API, "POST", path, expected=201, headers=HEADERS | {"Content-Type": "application/x-ndjson"})
            return API + job["id"]

        def analysis(route):
            app.call(route+"/analyze", "POST", expected=202, headers=HEADERS)
            return wait(app, "review")

        def confirm(route, job, code=202):
            app.call(route+"/apply", "POST", expected=code, headers=HEADERS | {
                "X-Koito-History-Preview": job["revision"], "X-Koito-History-Digest": job["sha256"],
            })

        def cancel(route, state):
            wait(app, state, "checking")
            app.call(route+"/cancel", "POST", expected=202, headers=HEADERS)
            wait(app, "cancelled")
            count(app, 0)
            assert not (app.root/"portable-restore"/"history.ndjson").exists()
            log("verified", scenario="cancel " + state)

        route = fresh()
        app.call(route+"/analyze", "POST", expected=202, headers=HEADERS)
        cancel(route, "analyzing")
        route = fresh()
        confirm(route, analysis(route))
        cancel(route, "restoring")

        route = fresh()
        prior = analysis(route)
        app.stop(abrupt=True)
        app.start()
        wait(app, "staged")
        confirm(route, prior, 409)
        count(app, 0)
        log("verified", scenario="restart before confirmation")
        confirm(route, analysis(route))
        wait(app, "restoring", "checking")
        app.stop(abrupt=True)
        app.start()
        wait(app, "staged")
        count(app, 0)
        log("verified", scenario="restart during apply")

        approval = analysis(route)
        (app.root/"portable-restore"/"history.ndjson").write_bytes(alternate.read_bytes())
        confirm(route, approval)
        rejected = wait(app, "failed")
        assert "no longer matches" in rejected["message"], rejected
        count(app, 0)
        log("verified", scenario="valid alternate file rejected by digest")
        app.call(route, "DELETE", expected=204, headers=HEADERS)

        route = fresh()
        confirm(route, analysis(route))
        completed = wait(app, "completed")
        assert completed["result"]["inserted"] == 12000
        count(app, 12000)
        reexport = root / "reexport.ndjson"
        app.download(reexport)
        assert compare_portable_files(path, reexport, root / "compare.sqlite") == 12000
        with closing(sqlite3.connect(app.db)) as db:
            assert db.execute("SELECT count(*) FROM spotify_replay_links").fetchone() == (1,)
        log("verified", scenario="explicit replay link preserved in staged restore and re-export")
        # Emulate loss of the terminal manifest update after SQLite committed.
        app.stop()
        manifest = app.root/"portable-restore"/"job.json"
        record = json.loads(manifest.read_text())
        record.update(state="restoring", result=None)
        manifest.write_text(json.dumps(record))
        app.start()
        recovered = wait(app, "completed")
        assert recovered["result"] == completed["result"]
        count(app, 12000)
        log("verified", scenario="lost terminal update reconciled by SQLite receipt")
    finally:
        app.stop()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("archive", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    run(args.binary.resolve(), args.archive.resolve(), args.output.resolve())
