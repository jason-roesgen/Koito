"""Owner-only, unfiltered portable restore on a fresh isolated fork. No API startup."""
from collections import Counter, defaultdict
from contextlib import closing
import json
import os
from pathlib import Path
import shutil
import signal
import sqlite3
import subprocess
import sys

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import reconcile as c
from reconcile import d, i, p, r, require

RESTORE_SOURCE = "86dac168a7c0866b403b32d638908cb7011d15ab"
PREVIOUS_SOURCE = "c5f0c0761bff73c251c3498f06211cf71a70f6fc"
FAILURES = {
    20: "Catalog details differ for an otherwise matching entity.",
    21: "Multiple exact destination catalog matches.",
    22: "MusicBrainz identity conflict.",
    23: "Identity, replay or destination revision conflict.",
    24: "Invalid stream or digest mismatch.",
    25: "Restore or replay result differs from the verified plan.",
    26: "Preview failed the rollback digest check.",
    27: "Matching track has conflicting catalog duration. Preserve both inputs for review.",
    28: "Insufficient independent recording evidence to retain the destination length.",
}


def verify_stopped_sources(home, tmp, files):
    # Reproduce the original online backups one at a time, including committed
    # WAL pages. Compare to the verified inventory, never raw live main files.
    for folder, saved, names in ((d.STATE, "review", p.REVIEW_FILES),
                                 (i.WORK, "committed", p.WORK_FILES)):
        base = home/folder
        with d.locked_database(base, names) as db:
            for name in names:
                require(i.checksum(base/name) == files[saved+"/"+name])
            copy = tmp/(saved+".db")
            with closing(sqlite3.connect(copy)) as dest:
                db.backup(dest)
            require(i.checksum(copy) == files[saved+"/data/koito.db"])
            copy.unlink()


def screen(src, dst):
    incoming = c.catalog(src)
    existing = c.catalog(dst)
    _, matches = c.compare_catalog(incoming, existing)
    pairs = {}

    def record(a, b, left, right, edge, plausible):
        # Never use row offsets, catalog IDs or timestamps as decision keys.
        key = (a["replay_namespace"], a["portable_origin"], a["portable_event"],
               b["portable_origin"], b["portable_event"])
        reasons = pairs.setdefault(key, set())
        reasons.add("candidate" if plausible else "time_only")
        reasons.add(left + "/" + right)
        if edge:
            reasons.add("unknown_precision_edge")

    counts, total = c.compare_events(src, dst, matches, record)
    require(total > 0 and not counts["collision"])
    ledger = [dict(scope=key[0], incoming=key[1:3], destination=key[3:5], reasons=sorted(reasons))
              for key, reasons in sorted(pairs.items())]
    return counts, total, ledger, matches


def execute(stage, tmp, stream, digest, control, total, replays, *, reconcile=False):
    expect = stage/"expected.json"
    r.store(expect, dict(Digest=digest, Control=control, Total=total, Replays=replays, Reconcile=reconcile))
    env = dict(c.LOCKED, HOME=str(tmp), TMPDIR=str(tmp), SQLITE_TMPDIR=str(tmp))
    with stream.open("rb") as data:
        result = subprocess.run([ROOT/"restore-snapshot"], cwd=stage, env=env,
                                stdin=data, stderr=subprocess.DEVNULL)
    if result.returncode:
        print(FAILURES.get(result.returncode, "SQLite restore did not complete. Check disk space and inputs."))
        raise d.Stop()
    expect.unlink()


def preserved(db):
    # Check every original event column, including mutable attribution and track assignments.
    fields = [row[1] for row in db.execute("PRAGMA main.table_info(listens)")]
    same = " AND ".join(f'a."{name}" IS b."{name}"' for name in fields)
    require(not db.execute(f"""SELECT 1 FROM prior.listens a LEFT JOIN main.listens b USING(event_id)
        WHERE b.event_id IS NULL OR NOT ({same}) LIMIT 1""").fetchone())
    for table in ("users", "api_keys", "sessions", "wrapped_editions", "wrapped_personal_editions",
                  "navidrome_metadata_sync", "navidrome_track_metadata", "navidrome_album_metadata",
                  "portable_instance", "spotify_import_accounts", "spotify_replay_links",
                  "spotify_execution_recordings", "portable_restore_receipts", "goose_db_version"):
        for left, right in (("prior", "main"), ("main", "prior")):
            require(not db.execute(f"SELECT * FROM {left}.{table} EXCEPT SELECT * FROM {right}.{table} LIMIT 1").fetchone())
    for table, parent, key in (
            ("artists", "artists", "id"), ("releases", "releases", "id"), ("tracks", "tracks", "id"),
            ("artist_aliases", "artists", "artist_id"), ("release_aliases", "releases", "release_id"),
            ("track_aliases", "tracks", "track_id"), ("artist_tracks", "tracks", "track_id"),
            ("artist_releases", "releases", "release_id")):
        old = f"SELECT * FROM prior.{table}"
        new = f"SELECT * FROM main.{table} WHERE {key} IN (SELECT id FROM prior.{parent})"
        for a, b in ((old, new), (new, old)):
            require(not db.execute(f"{a} EXCEPT {b} LIMIT 1").fetchone())


def check_events(db, total, replays):
    # The pinned v4 re-encoding already matched the input byte for byte.
    # Join across owners only after verifying a single owner on each side.
    owner, = db.execute("SELECT id FROM main.users").fetchone()
    require(db.execute("SELECT count(*) FROM main.users").fetchone()[0] == 1)
    require(db.execute("""SELECT (SELECT count(*) FROM main.listens) =
        (SELECT count(*) FROM prior.listens)+?""", (total-replays,)).fetchone()[0])
    same = " AND ".join(f'a.{k} IS b.{k}' for k in (*c.FACTS, "source", "provenance"))
    rows = db.execute(f"""SELECT a.track_id,min(b.track_id),max(b.track_id),count(*),
        sum(CASE WHEN b.user_id=? AND {same} THEN 1 ELSE 0 END)
        FROM incoming.listens a LEFT JOIN main.listens b
          ON b.user_id=? AND b.portable_origin=a.portable_origin AND b.portable_event=a.portable_event
        GROUP BY a.track_id""", (owner, owner))
    mapping, seen = {}, 0
    for track, lo, hi, count, valid in rows:
        require(valid == count and lo == hi and lo is not None)
        mapping[track] = lo
        seen += count
    require(seen == total and len(set(mapping.values())) == len(mapping))
    # Verify classified and unclassified contributions independently. Never infer
    # source from client or subtract an independently keyed candidate.
    def groups(query):
        return sorted(tuple(row) for row in db.execute("""SELECT source,provenance,ingestion,
            count(*),count(measured_ms),coalesce(sum(measured_ms),0) FROM (""" + query +
            ") GROUP BY source,provenance,ingestion"))
    columns = "source,provenance,ingestion,measured_ms"
    expected = groups(f"""SELECT {columns} FROM prior.listens UNION ALL
        SELECT {columns} FROM incoming.listens a WHERE NOT EXISTS (SELECT 1 FROM prior.listens b
        WHERE b.user_id=(SELECT id FROM prior.users) AND b.portable_origin=a.portable_origin
        AND b.portable_event=a.portable_event)""")
    require(expected == groups(f"SELECT {columns} FROM main.listens"))
    return mapping


def projection(db, schema):
    # Reconstruct the v4 catalog without comparing database-local artist IDs.
    # Alias provenance may differ on reuse. Names and primary roles must agree.
    aliases = {}
    for kind in ("artist", "release", "track"):
        names = defaultdict(set)
        for key, name, primary in db.execute(f"SELECT {kind}_id,alias,is_primary FROM {schema}.{kind}_aliases"):
            names[key].add((name, bool(primary)))
        aliases[kind] = names
    artists = {key: (mbid, frozenset(aliases["artist"][key]))
               for key, mbid in db.execute(f"SELECT id,musicbrainz_id FROM {schema}.artists")}
    credits = {}
    for kind in ("release", "track"):
        links = defaultdict(Counter)
        for key, artist, primary in db.execute(f"SELECT {kind}_id,artist_id,is_primary FROM {schema}.artist_{kind}s"):
            links[key][artists[artist], bool(primary)] += 1
        credits[kind] = links
    albums = {key: (mbid, bool(various), frozenset(aliases["release"][key]), frozenset(credits["release"][key].items()))
              for key, mbid, various in db.execute(f"SELECT id,musicbrainz_id,various_artists FROM {schema}.releases")}
    return {key: (album, (mbid, duration, frozenset(aliases["track"][key]), frozenset(credits["track"][key].items()), albums[album]))
            for key, mbid, duration, album in db.execute(f"SELECT id,musicbrainz_id,duration,release_id FROM {schema}.tracks")}


def without_duration(signature):
    return signature[0], *signature[2:]


def duration_category(incoming, existing):
    if incoming < 0 or existing < 0:
        return "Nonstandard negative catalog value"
    if not incoming:
        return "Unknown incoming, known destination" if existing else "Both unknown"
    if not existing:
        return "Known incoming, unknown destination"
    return "Equal known lengths" if incoming == existing else "Different known lengths"


def duration_screen(src, dst):
    # Preflight over exact structural projections, before the pinned matcher
    # consumes file-local references. Never select one of several candidates.
    index = defaultdict(list)
    for _, signature in projection(dst, "main").values():
        index[without_duration(signature)].append(signature[1])
    source = projection(src, "main")
    counts = Counter()
    for track, in src.execute("SELECT DISTINCT track_id FROM listens"):
        _, signature = source[track]
        lengths = index.get(without_duration(signature), ())
        if not lengths:
            counts["No exact projection"] += 1
        elif len(lengths) > 1:
            counts["Multiple exact projections"] += 1
        else:
            counts[duration_category(signature[1], lengths[0])] += 1
    print("Catalog length screening · incoming recordings, exact non-duration details")
    for label in ("Unknown incoming, known destination", "Known incoming, unknown destination",
                  "Both unknown", "Equal known lengths", "Different known lengths",
                  "Nonstandard negative catalog value", "Multiple exact projections", "No exact projection"):
        print(label + " · " + d.band(counts[label], sum(counts.values())))


def fragments(db, kind):
    old_names, new_names = set(), defaultdict(set)
    for key, alias, prior in db.execute(f"""SELECT a.{kind}_id,a.alias,b.id FROM main.{kind}_aliases a
            LEFT JOIN prior.{kind}s b ON b.id=a.{kind}_id"""):
        if c.norm(alias):
            (old_names if prior is not None else new_names[key]).add(c.norm(alias))
    return sum(bool(names & old_names) for names in new_names.values())


def catalog_bands(db, mapping, matches):
    incoming = projection(db, "incoming")
    combined = projection(db, "main")
    prior = {row[0] for row in db.execute("SELECT id FROM prior.tracks")}
    retained = 0
    reused, fragmented, uncertain, releases = set(), set(), set(), {}
    for track, target in mapping.items():
        album, signature = incoming[track]
        local_album, observed = combined[target]
        require(without_duration(signature) == without_duration(observed))
        require(releases.setdefault(album, local_album) == local_album)
        if signature[1] != observed[1]:
            # preserved() already required the entire original row to be unchanged.
            require(target in prior and signature[1] == 0 and observed[1] > 0)
            retained += 1
        if target in prior:
            reused.add(track)
            # Exact portable details alone cannot establish semantic identity.
            if not signature[0] or matches[track] != {target}:
                uncertain.add(track)
        elif matches[track]:
            fragmented.add(track)
    require(len(set(releases.values())) == len(releases))
    require(set(combined) - prior == set(mapping.values()) - prior)
    artists = db.execute("""SELECT count(*) FROM (
        SELECT artist_id FROM incoming.artist_tracks JOIN incoming.listens USING(track_id)
        UNION SELECT artist_id FROM incoming.artist_releases JOIN incoming.tracks USING(release_id)
        JOIN incoming.listens ON tracks.id=listens.track_id)""").fetchone()[0]
    return [
        ("Existing recording reuse", len(reused), len(mapping)),
        ("Known destination catalog length retained for unknown input", retained, len(mapping)),
        ("New recording identities", len(mapping)-len(reused), len(mapping)),
        ("Potential recording fragmentation", len(fragmented), len(mapping)),
        ("Uncertain recording reuse", len(uncertain), len(mapping)),
        ("New artist with existing normalized alias", fragments(db, "artist"), artists),
        ("New album with existing normalized alias", fragments(db, "release"), len(releases)),
        ("Preserved incoming recording projections", len(mapping), len(mapping)),
    ]


def verify_combined(path, control, spotify, total, counts, matches):
    with p.immutable(path) as db:
        i.integrity(db)
        for schema, source in (("prior", control), ("incoming", spotify)):
            db.execute(f"ATTACH DATABASE ? AS {schema}", (source.as_uri()+"?mode=ro&immutable=1",))
        preserved(db)
        mapping = check_events(db, total, counts["replay"])
        report = catalog_bands(db, mapping, matches)
        report.extend([
            ("Preserved incoming event identities and evidence", total, total),
            ("Consistent incoming source attribution", total, total),
            ("Potential independently keyed overlaps", counts["possible"], total),
            ("Time-only coincidences", counts["time only"], total),
        ])
        return [(label, d.band(n, base)) for label, n, base in report]


def run(home, bundle):
    root = home/c.WORK
    require(not root.is_relative_to(bundle) and not bundle.is_relative_to(root))
    with c.workspace(root, fresh_fork=True) as tmp:
        print("Checking verified inputs, private deferrals, owner scope and portable v4…")
        index = r.read_file(bundle/p.INDEX, 128 * 1024)
        require(p.verify(bundle))
        files = json.loads(index)["files"]
        original, receipt = c.baseline(root)
        folder = p.directory(root/"control/migrated")
        control = folder/"koito.db"
        binding = d.metadata(folder/"verified.json")
        require(binding == dict(source=d.SOURCE, baseline=receipt["sha256"], sha256=i.checksum(control)))
        c.migration_check(original, control)
        c.helper("verify", bundle, tmp)
        stream = bundle/p.STREAM
        spotify = bundle/"committed/data/koito.db"
        reserve = c.RESERVE + 2*control.stat().st_size + 4*(stream.stat().st_size + spotify.stat().st_size)
        require(shutil.disk_usage(root).free > reserve)
        print("Checking stopped review and Spotify working databases against preserved snapshots…")
        verify_stopped_sources(home, tmp, files)
        print("Verified · original baseline, control, recovery inventory and stopped sources.")
        print("Preparing the private overlap ledger. No automatic exclusion or merge decisions.")
        with p.immutable(spotify) as src, p.immutable(control) as dst:
            duration_screen(src, dst)
            counts, total, pairs, matches = screen(src, dst)
        print("Potential independently keyed overlaps · " + d.band(counts["possible"], total))
        print("This disposable restore includes all committed events, including uncertain candidates.")
        if input("Type RESTORE DISPOSABLE to preview, restore and replay the unfiltered stream · ") != "RESTORE DISPOSABLE":
            print("Cancelled before restore.")
            return
        stage = tmp/"fork"
        stage.mkdir(mode=0o700)
        path = stage/"koito.db"
        p.copy_file(control, path, binding["sha256"])
        ledger = stage/"overlaps.json"
        r.store(ledger, dict(format="koito-overlap-review-v1", control=binding["sha256"],
                             stream=files[p.STREAM], policy="unfiltered-review-only", pairs=pairs))
        ledger.chmod(0o400)
        ledger_hash = i.checksum(ledger)
        execute(stage, tmp, stream, files[p.STREAM], binding["sha256"], total, counts["replay"])
        print("Checking destination preservation, incoming evidence, catalog and source aggregates…")
        report = verify_combined(path, control, spotify, total, counts, matches)
        require(i.checksum(original) == receipt["sha256"] and i.checksum(control) == binding["sha256"])
        require(r.read_file(bundle/p.INDEX, 128*1024) == index and p.inventory(bundle) == files)
        require(i.checksum(ledger) == ledger_hash and shutil.disk_usage(root).free > c.RESERVE)
        r.store(stage/"verified.json", dict(source=d.SOURCE, restore_source=RESTORE_SOURCE, control=binding["sha256"],
                stream=files[p.STREAM], combined=i.checksum(path), ledger=ledger_hash, bands=report))
        for file in (path, stage/"verified.json"):
            file.chmod(0o400)
        dest = root/"rehearsal"/("restore-"+tmp.name)
        require(not os.path.lexists(dest))
        stage.rename(dest)
        print("Verified · original events, owner, saved editions, catalog, source aggregates and SQLite.")
        print("Verified · identical replay added no events. Structural bands overlap.")
        for label, band in report:
            print(label + " · " + band)
        print("Unfiltered rehearsal only · retained private fork and review ledger. No services started.")


def main():
    os.umask(0o077)
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.default_int_handler)
    try:
        require(__debug__ and sys.stdin.isatty() and sys.stdout.isatty())
        require((ROOT/"SOURCE").read_text().strip() == d.SOURCE)
        require((ROOT/"RESTORE_SOURCE").read_text().strip() == RESTORE_SOURCE)
        run(Path.home(), p.prompt("Verified recovery bundle directory"))
    except (Exception, KeyboardInterrupt):
        print("STOP · Rehearsal not accepted. Keep the original bundle, baseline and control.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
