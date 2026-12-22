"""Continue a completed synthetic Spotify writer campaign through staged HTTP recovery."""
import argparse
from contextlib import closing
import json
from pathlib import Path
import sqlite3

from benchmark_portable_restore import run as restore
from benchmark_spotify_execution import API, Instance, approve, log, observe, plan, stages
from test_spotify_execution_scenarios import write


def linked_observation(campaign):
    with (campaign / "archive" / "Synthetic_000.json").open() as source:
        # Ordinal three is a committed, non-offline fixture in the independent manifest.
        return json.load(source)[2]


def export_campaign(args, root):
    writer = args.writer.resolve()
    assert (writer / "archive" / "manifest.sqlite").is_file()
    assert (writer / "source" / "koito.db").is_file()
    app = Instance(args.binary.resolve(), writer, "source", reuse=True)
    with closing(sqlite3.connect(app.db.as_uri() + "?mode=ro", uri=True)) as db:
        state, committed, replays = db.execute(
            "SELECT state, committed, replayed FROM spotify_executions"
        ).fetchone()
        assert state == "completed" and replays == 0
        spotify = db.execute("SELECT count(*), sum(measured_ms) FROM listens WHERE ingestion='spotify_import'").fetchone()
        assert spotify[0] == committed
        assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
        assert db.execute("PRAGMA foreign_key_check").fetchone() is None
        log("source_storage", db_bytes=app.db.stat().st_size, spotify_events=spotify[0], measured_ms=spotify[1],
            pending_indexes=dict(db.execute(
                "SELECT name, sum(pgsize) FROM dbstat WHERE name LIKE 'spotify_watch_%' OR name='spotify_execution_pending' GROUP BY name"
            )))
    try:
        app.start()
        accounts = app.call(API + "/accounts")
        assert len(accounts) == 1
        scope = accounts[0]["id"]
        linked = write(root, "one-reviewed-replay", [linked_observation(writer)])
        stage = "campaign-explicit-replay"
        draft = stages(app, scope, [linked], report_stage=stage)
        route, report = plan(app, draft, stage)
        assert (report["recognized"], report["new"]) == (1, 0), report
        revision = approve(app, route, set(), replay=True, stage=stage)
        pending = app.call(route + "/execution")
        assert pending["pending"] == 1 and pending["committed"] == 0, pending
        app.call(draft, "DELETE", expected=204)
        app.call(route + "/execution/start", "POST", {"revision": revision})
        final = observe(app, route, lambda status: status["state"] == "completed")
        assert (final["committed"], final["replayed"]) == (0, 1), final
        with closing(sqlite3.connect(app.db.as_uri() + "?mode=ro", uri=True)) as db:
            assert db.execute("SELECT count(*) FROM spotify_replay_links").fetchone() == (1,)
            assert db.execute("SELECT count(*), sum(measured_ms) FROM listens WHERE ingestion='spotify_import'").fetchone() == spotify
            events, missing = db.execute("SELECT count(*), sum(measured_ms IS NULL) FROM listens").fetchone()
        archive = root / "imported.ndjson"
        seconds = app.download(archive)
        log("source_export", events=events, spotify_events=spotify[0], missing_duration=missing,
            explicit_replay_links=1, seconds=seconds, bytes=archive.stat().st_size)
    finally:
        app.stop()
        if app.samples:
            log("source_recovery_resources", peak_rss_kib=max(sample[0] for sample in app.samples))
    return archive, events


def run(args):
    root = args.output.resolve()
    root.mkdir()
    archive, events = export_campaign(args, root)
    restore(argparse.Namespace(binary=args.binary, archive=archive, output=root / "destination",
                               events=events, contending_scrobbles=args.contending_scrobbles))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("writer", type=Path, help="Finished synthetic benchmark_spotify_execution.py directory")
    parser.add_argument("output", type=Path)
    parser.add_argument("--contending-scrobbles", type=int, default=4)
    run(parser.parse_args())
