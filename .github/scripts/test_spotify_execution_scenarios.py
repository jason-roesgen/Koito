"""Exercise replay recovery and a real pending conflict with small synthetic HTTP fixtures."""
import argparse
import hashlib
import json
import sqlite3
import time
from pathlib import Path

from benchmark_spotify_execution import API, Instance, START, approve, compare_portable, log, metadata, observe, plan, row, stages


def write(root, name, observations):
    path = root / (name + ".json")
    payload = (json.dumps(observations, ensure_ascii=False) + "\n").encode()
    path.write_bytes(payload)
    return path, hashlib.sha256(payload).hexdigest(), len(observations)


def execute(app, scope, files, name, *, threshold=30000, reverse=False, replay=False, exclusions=(), exclude_only_overlaps=False):
    draft = stages(app, scope, files, minimum=threshold, reverse=reverse, report_stage=name)
    route, report = plan(app, draft, name)
    reviewed = approve(app, route, set(exclusions), replay=replay, stage=name, exclude_only_overlaps=exclude_only_overlaps)
    app.call(draft, "DELETE", expected=204)
    app.call(route + "/execution/start", "POST", {"revision": reviewed})
    final = observe(app, route, lambda status: status["state"] == "completed")
    log("scenario", run=name, **final)
    return report, final


def run(binary, root):
    root.mkdir()
    src = Instance(binary, root, "source")
    dst = Instance(binary, root, "restored")
    try:
        src.start()
        src.seed(28, 0, START)
        scope = src.call(API + "/accounts", "POST", {"label":"Scenario account"}, expected=201)["id"]
        a = row(1, START + 123, 102321, (START + 40) * 1000)
        b = row(2, START + 134, 108487)
        short = row(3, START + 145, 10000)
        first = write(root, "one", [a, short])
        second = write(root, "two", [b])
        paths = [first, second]
        _, final = execute(src, scope, paths, "initial")
        assert (final["committed"], final["excluded"], final["replayed"]) == (2, 1, 0), final
        _, final = execute(src, scope, paths, "reordered-exact", reverse=True)
        assert (final["committed"], final["excluded"], final["replayed"]) == (0, 1, 2), final
        _, final = execute(src, scope, paths, "lower-threshold", threshold=5000)
        assert (final["committed"], final["excluded"], final["replayed"]) == (1, 0, 2), final
        changed = write(root, "changed", [a | {"offline_timestamp": a["offline_timestamp"]+1000}])
        detected, final = execute(src, scope, [changed], "changed-offline-evidence", exclusions=[1])
        assert detected["review"] == 1, detected
        assert (final["committed"], final["excluded"], final["replayed"]) == (0, 1, 0), final
        link = write(root, "explicit-link", [a])
        detected, final = execute(src, scope, [link], "explicit-replay", replay=True)
        assert detected["recognized"] == 1 and final["replayed"] == 1
        dst.start()
        compare_portable(src, dst, root/"linked.ndjson", "explicit-link")
        with sqlite3.connect(dst.db) as db:
            assert db.execute("SELECT count(*) FROM spotify_replay_links").fetchone()[0] == 1
            assert db.execute("SELECT count(*) FROM spotify_import_plans").fetchone()[0] == 0
        _, final = execute(dst, scope, [link], "linked-replay-after-portable")
        assert (final["committed"], final["replayed"]) == (0, 1), final

        conflict = write(root,"conflict",[row(4, START + 86400 + ordinal*20, 90000) for ordinal in range(4000)])
        draft = stages(src, scope, [conflict], report_stage="pending-conflict")
        route, _ = plan(src, draft, "pending-conflict")
        rev = approve(src,route,set(),stage="pending-conflict")
        src.call(draft,"DELETE",expected=204)
        src.call(route+"/execution/start","POST",{"revision":rev})
        observe(src,route,lambda s:s["committed"]>=32)
        with sqlite3.connect(src.db) as db:
            pending = db.execute("SELECT max(second) FROM spotify_plan_occurrences WHERE execution_outcome='pending'").fetchone()[0]
        title, artist, album = metadata(4)
        data = {"listen_type":"single", "payload":[{"listened_at":pending,"track_metadata":{
            "track_name":title,"artist_name":artist,"release_name":album}}]}
        src.call("/apis/listenbrainz/1/submit-listens","POST",data,headers={"Authorization":"Token "+src.key})
        stopped = observe(src,route,lambda s:s["state"]=="review_required")
        assert stopped["committed"]>=32 and stopped["committed"]+stopped["pending"]==4000
        with sqlite3.connect(src.db) as db:
            count, track = db.execute("SELECT count(*), min(track_id) FROM listens WHERE ingestion='listenbrainz' AND listened_at=?",(pending,)).fetchone()
            assert (count, track)==(1,4), (count,track)
        src.call(route+"/execution/retire","POST",{"revision":rev})
        final=src.call(route+"/execution")
        assert final["retired"] and final["committed"]==stopped["committed"]
        begin = time.monotonic()
        src.call(route, "DELETE", expected=404)
        src.call(route + "/abandon", "POST", {"revision": rev}, expected=404)
        assert src.call(route + "/execution")["committed"] == stopped["committed"]
        log("retired_cleanup_unavailable", run="pending-conflict", runtime=time.monotonic() - begin)
        log("scenario", run="pending-conflict", **final)
        detected, replacement = execute(src, scope, [conflict], "pending-conflict-replacement",
                                        exclusions=[4], exclude_only_overlaps=True, replay=True)
        assert (detected["recognized"], detected["review"]) == (stopped["committed"], 1), detected
        assert (replacement["committed"], replacement["replayed"], replacement["excluded"]) == (
            stopped["pending"] - 1, stopped["committed"], 1
        ), replacement
        with sqlite3.connect(src.db) as db:
            assert db.execute("SELECT count(*) FROM listens WHERE ingestion='spotify_import' AND track_id=4").fetchone() == (3999,)
    finally:
        dst.stop()
        src.stop()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("output", type=Path)
    args = parser.parse_args()
    run(args.binary.resolve(), args.output.resolve())
