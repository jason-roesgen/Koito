"""Only generated identities and temporary databases. No desktop or SSH inputs."""
import contextlib
import io
from pathlib import Path
import sqlite3
import sys
import unittest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import reconcile as c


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
