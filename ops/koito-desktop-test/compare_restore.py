"""Owner-only corroborated v4 restore and comparison against a retained fork."""
from collections import defaultdict
import json
import os
from pathlib import Path
import shutil
import signal
import sys

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import assess_catalog as a
import restore_rehearsal as restore
from reconcile import d, i, p, r, require
import reconcile as c


def graph(db, schema):
    # The native writer creates one primary artist, shared by track and album.
    links = {}
    for kind in ("track", "release"):
        group = links[kind] = defaultdict(list)
        for key, artist, primary in db.execute(f"SELECT {kind}_id,artist_id,is_primary FROM {schema}.artist_{kind}s"):
            group[key].append((artist, primary))
    result = {}
    for track, album in db.execute(f"SELECT id,release_id FROM {schema}.tracks"):
        credits = links["track"][track]
        if len(credits) == 1 and credits[0][1] and credits == links["release"][album]:
            result[track] = (track, album, credits[0][0])
    return result


def verify_graph(db, mapping):
    """Check injective credit/edition links, all labels and every retained MBID."""
    src, dst = graph(db, "incoming"), graph(db, "main")
    require(mapping.keys() <= src.keys() and set(mapping.values()) <= dst.keys())
    prior = {k for k, in db.execute("SELECT id FROM prior.tracks")}
    for col, kind in enumerate(("track", "release", "artist")):
        links = {}
        for track, target in mapping.items():
            first, second = src[track][col], dst[target][col]
            require(links.setdefault(first, second) == second)
        require(len(set(links.values())) == len(links))
        old = {k for k, in db.execute(f"SELECT id FROM prior.{kind}s")}
        new = {k for k, in db.execute(f"SELECT id FROM main.{kind}s")} - old
        require(new == set(links.values()) - old)
        # preserved() checks every column of all prior catalog rows.
        require(not db.execute(f"""SELECT 1 FROM main.{kind}s WHERE musicbrainz_id IS NOT NULL
            AND id NOT IN (SELECT id FROM prior.{kind}s) LIMIT 1""").fetchone())
        require(not db.execute(f"SELECT 1 FROM incoming.{kind}s WHERE musicbrainz_id IS NOT NULL LIMIT 1").fetchone())

        def aliases(schema):
            result = defaultdict(set)
            for k, name, primary in db.execute(f"SELECT {kind}_id,alias,is_primary FROM {schema}.{kind}_aliases"):
                result[k].add((name, primary))
            return result
        left, right = aliases("incoming"), aliases("main")
        require(all(left[k] == right[v] for k, v in links.items()))
    lengths = dict(db.execute("SELECT id,duration FROM tracks"))
    require(not db.execute("SELECT 1 FROM incoming.tracks WHERE duration<>0 LIMIT 1").fetchone())
    require(all(lengths[t] >= 0 if t in prior else lengths[t] == 0 for t in mapping.values()))
    require(not db.execute("SELECT 1 FROM incoming.releases WHERE various_artists LIMIT 1").fetchone())
    various = {k for k, in db.execute("SELECT id FROM releases WHERE various_artists")}
    require(not any(dst[t][1] in various for t in mapping.values()))


def comparison(src, prior, before, after, original, corrected):
    # Use the same input IDs and the same combined events. A catalog change
    # changes the number of played track IDs, so compare event shares only.
    require(original.keys() == corrected.keys())
    previous, incoming = c.catalog(prior), c.catalog(src)
    _, matches = c.compare_catalog(incoming, previous)
    core = {k for k, mbid in src.execute("SELECT id,musicbrainz_id FROM tracks") if mbid}
    signatures = [a.signatures(conn) for conn in (src, prior, before, after)]
    flags = []
    for mapping in (original, corrected):
        uncertain, contrary = set(), set()
        for k, target in mapping.items():
            if target in previous:
                if k not in core or matches[k] != {target}:
                    uncertain.add(k)
                if a.classify(incoming[k], previous, matches[k], target) == "reuse_risk":
                    contrary.add(k)
        flags.append((uncertain, contrary))
    report = ["Event-weighted screens · previous / corrected · do not add"]
    for title, bounds in a.calendar_scopes():
        where = " WHERE listened_at>=? AND listened_at<?" if bounds else ""

        def population(conn):
            return dict(conn.execute("SELECT track_id,count(*) FROM listens"+where+" GROUP BY track_id", bounds))
        source, old, left, right = map(population, (src, prior, before, after))
        total = sum(left.values())
        require(total == sum(right.values()) == sum(old.values()) + sum(source.values()))
        if not total:
            continue
        report.append(title)

        def pair(label, values, denominator=total):
            x, y = values
            report.append(f"{label} · {a.band(x, denominator)} / {a.band(y, denominator)}")

        for kind in ("artist", "release", "track"):
            original_src, original_prior, one, two = [s[kind] for s in signatures]
            existing = a.splits(original_prior, old)
            imported = a.splits(original_src, source)
            combined, combined_only = [], []
            for labels, pop, mapping in ((one, left, original), (two, right, corrected)):
                split = a.splits(labels, pop)
                inherited = existing | {mapping[t] for t in imported}
                require(inherited <= split)
                combined.append(sum(pop[t] for t in split))
                combined_only.append(sum(pop[t] for t in split - inherited))
            pair(kind+" · combined", combined)
            pair(kind+" · combined only", combined_only)
        if source:
            for j, label in enumerate(("Original uncertain recording reuse", "Reuse with contrary evidence")):
                pair("Incoming · "+label, [sum(source.get(k, 0) for k in f[j]) for f in flags], sum(source.values()))
        # The exact event evidence and aggregate checks also protect measured time.
        metrics = [tuple(conn.execute("""SELECT count(*) FILTER(WHERE measured_ms IS NULL AND t.duration<=0),
                      count(*) FILTER(WHERE t.duration<=0),count(*) FILTER(WHERE measured_ms IS NULL)
                      FROM listens JOIN tracks t ON track_id=t.id"""+where, bounds).fetchone())
                   for conn in (before, after)]
        for col, label in enumerate(("Hybrid gap", "Estimated gap", "Measured gap")):
            pair(label, [m[col] for m in metrics])
        require(metrics[0][0] == metrics[1][0] and metrics[0][2] == metrics[1][2])
        # check_events and preserved have already verified every event on both
        # sides. Reconcile this window independently by actual track allocation.
        differences = []
        for pop, mapping in ((left, original), (right, corrected)):
            expected = defaultdict(int, old)
            for k, n in source.items():
                expected[mapping[k]] += n
            differences.append(sum(max(n - pop.get(k, 0), 0) for k, n in expected.items()))
        require(not any(differences))
        pair("Event allocation mismatch", differences)
    return report


def run(home, bundle):
    root = home/c.WORK
    require(not root.is_relative_to(bundle) and not bundle.is_relative_to(root))
    with c.workspace(root, fresh_fork=True) as tmp:
        print("Checking the retained fork, control, baseline and recovery inventory…")
        previous = a.select_fork(root)
        receipt = d.metadata(previous/"verified.json")
        index = r.read_file(bundle/p.INDEX, 128*1024)
        require(p.verify(bundle))
        files = json.loads(index)["files"]
        baseline, original = c.baseline(root)
        control = root/"control/migrated/koito.db"
        require(d.metadata(control.parent/"verified.json") == dict(
            source=d.SOURCE, baseline=original["sha256"], sha256=i.checksum(control)))
        c.migration_check(baseline, control)
        c.helper("verify", bundle, tmp)
        stream, spotify = bundle/p.STREAM, bundle/"committed/data/koito.db"
        reserve = c.RESERVE + 2*control.stat().st_size + 4*(stream.stat().st_size + spotify.stat().st_size)
        require(shutil.disk_usage(root).free > reserve)
        with a.inputs(home, bundle, previous=previous) as (src, prior, old, _):
            restore.preserved(old)
            total = src.execute("SELECT count(*) FROM listens").fetchone()[0]
            before = restore.check_events(old, total, 0)
            print("Verified · original fork and canonical input. A fresh copy will use corroborated catalog reuse.")
            if input("Type COMPARE DISPOSABLE to preview, restore and replay · ") != "COMPARE DISPOSABLE":
                print("Cancelled before restore.")
                return
            stage = tmp/"comparison"
            stage.mkdir(mode=0o700)
            path = stage/"koito.db"
            p.copy_file(control, path, receipt["control"])
            ledger = stage/"overlaps.json"
            p.copy_file(previous/"overlaps.json", ledger, receipt["ledger"])
            restore.execute(stage, tmp, stream, receipt["stream"], receipt["control"], total, 0, reconcile=True)
            print("Checking identities, preserved evidence, SQLite and comparable screens…")
            with p.immutable(path) as db:
                db.execute("PRAGMA temp_store=MEMORY")
                i.integrity(db)
                for schema, source in (("prior", control), ("incoming", spotify)):
                    db.execute(f"ATTACH DATABASE ? AS {schema}", (source.as_uri()+"?mode=ro&immutable=1",))
                restore.preserved(db)
                after = restore.check_events(db, total, 0)
                verify_graph(db, after)
                report = comparison(src, prior, old, db, before, after)
        require(i.checksum(previous/"koito.db") == receipt["combined"] and
                d.metadata(previous/"verified.json") == receipt and i.checksum(ledger) == receipt["ledger"])
        require(i.checksum(baseline) == original["sha256"] and i.checksum(control) == receipt["control"])
        require(r.read_file(bundle/p.INDEX, 128*1024) == index and p.inventory(bundle) == files)
        require(shutil.disk_usage(root).free > c.RESERVE)
        r.store(stage/"verified.json", dict(source=d.SOURCE, restore_source=restore.RESTORE_SOURCE,
                previous=receipt["combined"], control=receipt["control"], stream=receipt["stream"],
                combined=i.checksum(path), ledger=receipt["ledger"], comparison=report))
        for file in (path, ledger, stage/"verified.json"):
            file.chmod(0o400)
        dest = root/"rehearsal"/("reconciled-"+tmp.name)
        require(not os.path.lexists(dest))
        stage.rename(dest)
        print(*report, sep="\n")
        print("Verified · prior inputs unchanged, destination and incoming events preserved.")
        print("Replay additions · None / None · prior receipt and fresh verified replay.")
        print("Separate comparison retained. Identity decisions remain open. No services started.")


def main():
    os.umask(0o077)
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.default_int_handler)
    try:
        require(__debug__ and sys.stdin.isatty() and sys.stdout.isatty())
        require((ROOT/"SOURCE").read_text().strip() == d.SOURCE)
        require((ROOT/"RESTORE_SOURCE").read_text().strip() == restore.RESTORE_SOURCE)
        run(Path.home(), p.prompt("Verified recovery bundle directory"))
    except (Exception, KeyboardInterrupt):
        print("STOP · Comparison not accepted. Keep all original inputs and the previous fork.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
