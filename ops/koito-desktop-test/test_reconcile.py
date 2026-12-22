"""Only generated identities and temporary databases. No desktop or SSH inputs."""
import contextlib
import io
import json
from pathlib import Path
import shutil
import sqlite3
import sys
import unittest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import reconcile as c
import restore_rehearsal as restore_checks


def exercise(case, bundle):
    from test_review import run_terminal
    root = case.home/c.WORK
    root.mkdir(mode=0o700)
    for name in ("baseline", "control", "scratch", "rehearsal"):
        (root/name).mkdir(mode=0o700)
    original = root/"baseline/koito.db"
    with contextlib.closing(sqlite3.connect(original)) as db:
        db.execute("""CREATE TABLE goose_db_version(id INTEGER PRIMARY KEY AUTOINCREMENT,
            version_id INTEGER NOT NULL,is_applied INTEGER NOT NULL,tstamp TIMESTAMP DEFAULT CURRENT_TIMESTAMP)""")
        db.execute("INSERT INTO goose_db_version(version_id,is_applied) VALUES(0,1)")
        for n in range(1, 5):
            script, = (HERE.parents[1]/"db/migrations_sqlite").glob(f"{n:03}_*.sql")
            db.executescript(script.read_text().split("-- +goose Down")[0])
            db.execute("INSERT INTO goose_db_version(version_id,is_applied) VALUES(?,1)", (n,))
        db.executescript("""
            INSERT INTO users VALUES(17,'PRIVATE','admin',zeroblob(4));
            INSERT INTO wrapped_editions VALUES('PRIVATE',17,'PRIVATE',1,'{}',x'0102');
            INSERT INTO artists(id) VALUES(10);
            INSERT INTO artist_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO releases(id) VALUES(10);
            INSERT INTO release_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO artist_releases VALUES(10,10,1);
            INSERT INTO tracks(id,release_id) VALUES(10,10);
            INSERT INTO track_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO artist_tracks VALUES(10,10,1);
            INSERT INTO listens VALUES(10,1577836801,17,'PRIVATE');
        """)
    original.chmod(0o400)
    sha = c.i.checksum(original)
    c.r.store(original.parent/"verified.json", dict(sha256=sha, schema=4, image="synthetic"))
    original_inventory = c.p.inventory(bundle)
    control = root/"control/migrated/koito.db"
    for run in range(2):
        output = run_terminal(case.env, [HERE/"run.sh", "reconcile"], [
            (b"bundle directory (hidden, absolute or ~/ path, no quotes): ", bytes(bundle))])
        case.assertIn("Stopped before restore", output)
        case.assertIn("Nearby candidate at distinct instants · 0.01% to below 0.1%", output)
        case.assertNotRegex(output, r"PRIVATE|spotify:track:|15778368|Traceback|1201")
        case.assertNotIn(str(case.home), output)
        case.assertEqual(c.p.inventory(bundle), original_inventory)
        case.assertEqual(sha, c.i.checksum(original))
        case.assertFalse(list((root/"rehearsal").iterdir()))
        case.assertFalse(list((root/"scratch").iterdir()))
        if run:
            case.assertEqual(digest, c.i.checksum(control))
        digest = c.i.checksum(control)
    with c.p.immutable(control) as db:
        case.assertEqual([tuple(row) for row in db.execute("SELECT user_id,source,ingestion FROM listens")],
                         [(17,"unknown","unknown")])
        case.assertEqual(db.execute("SELECT payload FROM wrapped_editions").fetchone()[0], b"\x01\x02")
    for n, change in enumerate(("UPDATE wrapped_editions SET payload=x'02'",
                                "UPDATE track_aliases SET alias='changed'",
                                "UPDATE listens SET listened_at=listened_at+1",
                                "UPDATE listens SET source='navidrome',provenance='connection'",
                                "UPDATE users SET username='changed'")):
        changed = case.home/f"mutated-{n}.db"
        c.p.copy_file(control, changed)
        with contextlib.closing(sqlite3.connect(changed)) as db:
            db.execute(change)
            db.commit()
        with case.assertRaises(c.d.Stop):
            c.migration_check(original, changed)
    with case.assertRaises(c.d.Stop):
        c.control(root, root/"scratch", original, dict(sha256="wrong"))
    def restore(confirmation, env=case.env):
        return run_terminal(env, [HERE/"run.sh", "restore-rehearsal"], [
            (b"bundle directory (hidden, absolute or ~/ path, no quotes): ", bytes(bundle)),
            (b"Type RESTORE DISPOSABLE", confirmation)])

    case.assertIn("Cancelled before restore", restore(b"NO"))
    case.assertFalse(list((root/"rehearsal").iterdir()))
    out = restore(b"RESTORE DISPOSABLE")
    case.assertIn("identical replay added no events", out)
    case.assertNotRegex(out, r"PRIVATE|spotify:track:|15778368|Traceback|1201")
    case.assertNotIn(str(case.home), out)
    case.assertEqual(c.p.inventory(bundle), original_inventory)
    case.assertEqual(sha, c.i.checksum(original))
    case.assertEqual(digest, c.i.checksum(control))
    case.assertFalse(list((root/"scratch").iterdir()))
    fork, = (root/"rehearsal").iterdir()
    ledger = json.loads((fork/"overlaps.json").read_bytes())
    case.assertEqual(ledger["policy"], "unfiltered-review-only")
    case.assertTrue(any("candidate" in pair["reasons"] for pair in ledger["pairs"]))
    with c.p.immutable(fork/"koito.db") as db:
        case.assertEqual(db.execute("SELECT count(*) FROM listens WHERE source='unknown'").fetchone()[0], 1)
        case.assertEqual(db.execute("SELECT count(DISTINCT track_id) FROM listens WHERE source='spotify'").fetchone()[0], 2)
        case.assertTrue(db.execute("SELECT 1 FROM listens WHERE track_id=10 AND source='spotify'").fetchone())
        case.assertFalse(db.execute("SELECT 1 FROM listens WHERE user_id<>17").fetchone())
    old_inventory = c.p.inventory(fork)
    for token in (b"NO", b"COMPARE DISPOSABLE"):
        comparison = run_terminal(case.env, [HERE/"run.sh", "compare-restore"], [
            (b"bundle directory (hidden, absolute or ~/ path, no quotes): ", bytes(bundle)),
            (b"Type COMPARE DISPOSABLE", token)])
        case.assertNotRegex(comparison, r"PRIVATE|spotify:track:|15778368|Traceback|1201")
        case.assertNotIn(str(case.home), comparison)
        case.assertEqual(c.p.inventory(fork), old_inventory)
        case.assertEqual(c.p.inventory(bundle), original_inventory)
        case.assertEqual(sha, c.i.checksum(original))
        case.assertEqual(digest, c.i.checksum(control))
        case.assertFalse(list((root/"scratch").iterdir()))
        if token == b"NO":
            case.assertIn("Cancelled before restore", comparison)
            case.assertEqual(list((root/"rehearsal").iterdir()), [fork])
        else:
            case.assertIn("Separate comparison retained", comparison)
            case.assertIn("Replay additions · None / None", comparison)
            case.assertIn("artist · combined only", comparison)
            case.assertIn("Hybrid gap", comparison)
            new, = (root/"rehearsal").glob("reconciled-*")
            case.assertEqual(c.d.metadata(new/"verified.json")["previous"], old_inventory["koito.db"])
    # Reproduce the original duration conflict on another synthetic control.
    other = case.home/"duration-case"
    other.mkdir()
    for folder in (c.d.STATE, c.i.WORK):
        shutil.copytree(case.home/folder, other/folder)
    workspace = other/c.WORK
    workspace.mkdir(mode=0o700)
    for name in ("baseline", "control", "scratch", "rehearsal"):
        (workspace/name).mkdir(mode=0o700)
    variant = workspace/"baseline/koito.db"
    c.p.copy_file(original, variant)
    with contextlib.closing(sqlite3.connect(variant)) as db:
        db.execute("UPDATE tracks SET duration=213")
        db.commit()
    variant.chmod(0o400)
    c.r.store(variant.parent/"verified.json", dict(sha256=c.i.checksum(variant), schema=4, image="synthetic"))
    env = dict(case.env, HOME=str(other))
    run_terminal(env, [HERE/"run.sh", "reconcile"], [
        (b"bundle directory (hidden, absolute or ~/ path, no quotes): ", bytes(bundle))])
    original_digest = c.i.checksum(variant)
    control_digest = c.i.checksum(workspace/"control/migrated/koito.db")
    output = restore(b"RESTORE DISPOSABLE", env)
    case.assertIn("Verified · original baseline, control, recovery inventory and stopped sources.", output)
    case.assertIn("Unknown incoming, known destination · 5% or greater", output)
    case.assertIn("Known destination catalog length retained for unknown input · 5% or greater", output)
    case.assertIn("identical replay added no events", output)
    case.assertNotRegex(output, r"PRIVATE|spotify:track:|15778368|Traceback|1201|213")
    case.assertEqual(original_digest, c.i.checksum(variant))
    case.assertEqual(control_digest, c.i.checksum(workspace/"control/migrated/koito.db"))
    case.assertEqual(original_inventory, c.p.inventory(bundle))
    fork, = (workspace/"rehearsal").iterdir()
    with c.p.immutable(fork/"koito.db") as db:
        case.assertEqual(db.execute("SELECT duration FROM tracks WHERE id=10").fetchone()[0], 213)
        case.assertTrue(db.execute("""SELECT 1 FROM listens WHERE track_id=10 AND source='spotify'
            AND measured_ms=40000 AND spotify_offline_ms IS NOT NULL""").fetchone())
        case.assertTrue(db.execute("SELECT 1 FROM listens WHERE track_id=10 AND source='unknown'").fetchone())
    with contextlib.closing(sqlite3.connect(other/c.i.WORK/"data/koito.db")) as db:
        db.execute("PRAGMA user_version=999")
    with case.assertRaises(c.d.Stop):
        restore_checks.verify_stopped_sources(other, workspace/"scratch", original_inventory)
    (workspace/"scratch/committed.db").unlink()
    case.assertFalse(list((workspace/"scratch").iterdir()))


def row(event, second, *, nanos=0, track=1, **values):
    return dict(event_id=event, portable_origin=str(event), portable_event=1,
                portable_recording_evidence="e"+str(event), replay_namespace="scope",
                external_key="a"*65 + str(event).zfill(32) + ":evidence",
                spotify_offline_ms=None, spotify_timestamp_evidence=None, source="unknown",
                track_id=track, listened_at=second, listened_at_nanos=nanos,
                measured_ms=None, client="fixture", ingestion="spotify_import") | values


def events(rows):
    db = sqlite3.connect(":memory:")
    db.row_factory = sqlite3.Row
    db.execute("CREATE TABLE spotify_replay_links(account,occurrence,origin)")
    columns = ",".join(row(0, 0))
    db.execute("CREATE TABLE listens(" + columns + ")")
    db.executemany("INSERT INTO listens VALUES(" + ",".join(":"+k for k in row(0, 0)) + ")", rows)
    return db


class Comparison(unittest.TestCase):
    def test_duration_categories(self):
        for pair, category in (((0, 1), "Unknown incoming, known destination"),
                               ((1, 0), "Known incoming, unknown destination"),
                               ((0, 0), "Both unknown"), ((1, 1), "Equal known lengths"),
                               ((1, 2), "Different known lengths"), ((1, 1000), "Different known lengths"),
                               ((-1, 0), "Nonstandard negative catalog value")):
            self.assertEqual(restore_checks.duration_category(*pair), category)

    def test_restored_evidence_and_scoped_aggregation(self):
        spotify = row(2, 102, source="spotify", measured_ms=12345,
                      spotify_timestamp_evidence='{"offline_unix_ms":1000}')
        with contextlib.closing(events([row(1, 100), spotify])) as db:
            db.executescript("""
                ALTER TABLE listens ADD COLUMN user_id INTEGER DEFAULT 17;
                ALTER TABLE listens ADD COLUMN provenance TEXT DEFAULT 'unclassified';
                UPDATE listens SET provenance='import_format' WHERE event_id=2;
                CREATE TABLE users(id INTEGER);
                INSERT INTO users VALUES(17);
                ATTACH ':memory:' AS prior;
                ATTACH ':memory:' AS incoming;
                CREATE TABLE prior.users AS SELECT * FROM users;
                CREATE TABLE prior.listens AS SELECT * FROM main.listens WHERE event_id=1;
                CREATE TABLE incoming.listens AS SELECT * FROM main.listens WHERE event_id=2;
                UPDATE incoming.listens SET user_id=1;
            """)
            self.assertEqual(restore_checks.check_events(db, 1, 0), {1: 1})
            for change in ("measured_ms=NULL", "spotify_timestamp_evidence=NULL", "user_id=1",
                           "listened_at_nanos=NULL", "replay_namespace='other'", "source='unknown'",
                           "portable_recording_evidence='other'", "portable_origin='other'"):
                db.execute("UPDATE listens SET " + change + " WHERE event_id=2")
                with self.assertRaises(c.d.Stop):
                    restore_checks.check_events(db, 1, 0)
                db.rollback()
            db.execute("UPDATE listens SET source='navidrome' WHERE event_id=1")
            with self.assertRaises(c.d.Stop):
                restore_checks.check_events(db, 1, 0)

    def test_fragment_signals_count_entities_once(self):
        with contextlib.closing(sqlite3.connect(":memory:")) as db:
            db.execute("ATTACH ':memory:' AS prior")
            for kind in ("artist", "release"):
                db.executescript(f"""
                    CREATE TABLE prior.{kind}s(id INTEGER);
                    INSERT INTO prior.{kind}s VALUES(1);
                    CREATE TABLE {kind}_aliases({kind}_id INTEGER,alias TEXT);
                    INSERT INTO {kind}_aliases VALUES(1,'PRIVATE'),(2,'Private'),(2,' private '),(3,'Other');
                """)
                self.assertEqual(restore_checks.fragments(db, kind), 1)

    def compare(self, incoming, destination):
        with contextlib.closing(events(incoming)) as src, contextlib.closing(events(destination)) as dst, \
                contextlib.redirect_stdout(io.StringIO()):
            src.execute("PRAGMA query_only=ON")
            dst.execute("PRAGMA query_only=ON")
            return c.compare_events(src, dst, {1: {1}})[0]

    def test_symmetric_boundaries_and_repeat(self):
        for delta in (-2, -1, 1, 2):
            counts = self.compare([row(1, 50)], [row(3, 50+delta)])
            self.assertEqual(counts["near"], 1)
        self.assertFalse(self.compare([row(1, 50)], [row(3, 52, nanos=1)])["possible"])
        self.assertEqual(self.compare([row(1, 50, nanos=None)], [row(3, 52, nanos=1)])["boundary"], 1)
        counts = self.compare([row(1, 50), row(2, 60)], [row(3, 50), row(4, 60, nanos=None)])
        self.assertEqual((counts["exact"], counts["second"], counts["repeat"]), (1, 1, 1))
        self.assertEqual(counts["unknown"], 2)

    def test_time_hypotheses_and_competition(self):
        counts = self.compare([row(1, 200, measured_ms=40000, spotify_offline_ms=300000)],
                              [row(2, 160, source="navidrome"), row(3, 301), row(4, 200, track=3)])
        for k in ("start", "offline", "possible", "multiple", "navidrome", "unknown", "time only"):
            self.assertEqual(counts[k], 1)
        counts = self.compare([row(1, 10), row(2, 12)], [row(3, 11)])
        self.assertEqual(counts["multiple"], 2)
        self.assertEqual(self.compare([row(1, 10)], [row(2, 10, track=2)])["possible"], 0)

    def test_replays_and_conflicts(self):
        original = row(1, 10)
        replay = self.compare([original], [original | dict(source="navidrome", track_id=4)])
        self.assertEqual((replay["replay"], replay["possible"]), (1, 0))
        for conflict in (row(1, 11), row(2, 100, external_key=original["external_key"]),
                         row(3, 100, external_key=original["external_key"]+"x")):
            self.assertEqual(self.compare([original], [conflict])["collision"], 1)
        different_scope = row(2, 100, replay_namespace="other", external_key=original["external_key"])
        self.assertFalse(self.compare([original], [different_scope])["collision"])

    def test_versions_and_corroboration(self):
        track = dict(uri={"a"}, mbid={"x"}, isrc={"id"}, artist={"a"}, title={"song"},
                     base={"song"}, album={"album"}, release={"r"})
        remix = track | dict(uri={"b"}, title={"song - remix"}, version={"remix"},
                             mbid={"y"}, album={"other"}, artist={"b"})
        counts, pairs = c.compare_catalog({1: track}, {3: track, 4: remix})
        self.assertEqual(pairs, {1: {3,4}})
        for key in ("uri", "mbid", "release", "isrc", "version", "album", "artist", "multiple",
                    "title", "identifier conflict"):
            self.assertEqual(counts[key], 1)


if __name__ == "__main__":
    unittest.main()
