"""Small offline retained-fork fixtures. No restore, service or personal files."""
from contextlib import closing
import json
import os
from pathlib import Path
import sqlite3
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import assess_catalog as a
import compare_restore as compare
from test_review import run_terminal


def item(**extra):
    return {"title": {"song"}, "artist": {"artist"}, "album": {"release"}} | extra


def synthetic(path, origin):
    path.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    with closing(sqlite3.connect(path)) as db:
        db.executescript("""
            CREATE TABLE users(id);
            INSERT INTO users VALUES(1);
            CREATE TABLE listens(event_id,track_id,user_id,source,provenance,ingestion,
              portable_origin,portable_event,replay_namespace,external_key,measured_ms,
              portable_recording_evidence,spotify_timestamp_evidence,spotify_offline_ms,
              listened_at,listened_at_nanos,client);
            CREATE TABLE tracks(id,release_id,musicbrainz_id,duration);
            CREATE TABLE releases(id,musicbrainz_id);
            CREATE TABLE artists(id,musicbrainz_id);
            CREATE TABLE track_aliases(track_id,alias,is_primary);
            CREATE TABLE artist_aliases(artist_id,alias,is_primary);
            CREATE TABLE release_aliases(release_id,alias,is_primary);
            CREATE TABLE artist_tracks(artist_id,track_id,is_primary);
            CREATE TABLE artist_releases(artist_id,release_id,is_primary);
            CREATE TABLE navidrome_track_metadata(track_id,source,metadata,album_id);
            CREATE TABLE navidrome_album_metadata(source,metadata,external_id);
            CREATE TABLE spotify_execution_recordings(track,recording);
        """)
        for side in origin:
            key = 1 if side == "a" else 2
            db.executescript(f"""
                INSERT INTO tracks VALUES({key},{key},NULL,0);
                INSERT INTO releases VALUES({key},NULL);
                INSERT INTO artists VALUES({key},NULL);
                INSERT INTO track_aliases VALUES({key},'PRIVATE TITLE',1);
                INSERT INTO artist_aliases VALUES({key},'PRIVATE ARTIST',1);
                INSERT INTO release_aliases VALUES({key},'PRIVATE RELEASE',1);
                INSERT INTO artist_tracks VALUES({key},{key},1);
                INSERT INTO artist_releases VALUES({key},{key},1);
            """)
        if "a" in origin:
            db.execute("UPDATE artists SET musicbrainz_id='fbd01fb6-8969-431b-a486-9280f0b72308' WHERE id=1")
            db.execute("""INSERT INTO listens VALUES(1,1,1,'unknown','unclassified','unknown',
                'prior',1,'legacy',NULL,NULL,'marker',NULL,NULL,1767222000,NULL,'')""")
        if "b" in origin:
            for n in range(10):
                db.execute("""INSERT INTO listens VALUES(?,2,1,'spotify','import_format','spotify_import',
                    'new',?,'scope','key',42000,'marker','{"offline":false}',1767222000000,?,?, '')""",
                    (n+2,n+1,1767222042+n*100,0))
        db.commit()
    path.chmod(0o400)


class Audit(unittest.TestCase):
    def test_comparison_uses_events_and_checks_credit_edges(self):
        with tempfile.TemporaryDirectory() as temp:
            src, prior, retained = (Path(temp)/name for name in ("source", "prior", "retained"))
            for path, origin in ((src, "b"), (prior, "a"), (retained, "ab")):
                synthetic(path, origin)
                path.chmod(0o600)
                with closing(sqlite3.connect(path)) as db:
                    db.execute("ALTER TABLE releases ADD COLUMN various_artists DEFAULT 0")
                    db.execute("UPDATE tracks SET duration=180 WHERE id=1")
                    db.commit()
            with a.p.immutable(src) as source, a.p.immutable(prior) as original, \
                    a.p.immutable(retained) as old, closing(sqlite3.connect(":memory:", uri=True)) as new:
                original.backup(new)
                for schema, path in (("prior", prior), ("incoming", src)):
                    new.execute(f"ATTACH DATABASE ? AS {schema}", (path.as_uri()+"?mode=ro&immutable=1",))
                new.execute("INSERT INTO main.listens SELECT * FROM incoming.listens")
                new.execute("UPDATE main.listens SET track_id=1 WHERE source='spotify'")
                compare.verify_graph(new, {2:1})
                report = compare.comparison(source, original, old, new, {2:2}, {2:1})
                for kind in ("artist", "release", "track"):
                    self.assertEqual(report.count(kind+" · combined only · >=50% / None"), 2)
                self.assertEqual(report.count("Hybrid gap · None / None"), 2)
                self.assertEqual(report.count("Estimated gap · >=50% / None"), 2)
                self.assertEqual(report.count("Incoming · Original uncertain recording reuse · None / >=50%"), 2)
                self.assertEqual(report.count("Event allocation mismatch · None / None"), 2)
                new.execute("UPDATE main.artist_releases SET is_primary=0")
                with self.assertRaises(a.d.Stop):
                    compare.verify_graph(new, {2:1})

    def test_bands(self):
        for k, point in enumerate(a.THRESHOLDS, 2):
            self.assertEqual(a.band(point, 10000), a.BANDS[k])
            self.assertEqual(a.band(point*2-1, 20000), a.BANDS[k-1])
        self.assertEqual(a.band(0, 100), "None")
        self.assertEqual(a.weighted("X", [1,1], {1:2,2:98}), "X · >=50% / 1–<5%")

    def test_identity(self):
        self.assertEqual(a.relation(item(mbid={"x"}),item(mbid={"x"})), "strong")
        self.assertEqual(a.relation(item(mbid={"x"}),item(mbid={"x"},artist={"other"})), "ambiguous")
        self.assertEqual(a.relation(item(uri={"x"}),item(uri={"x"},album={"other"})), "strong_release")
        self.assertEqual(a.relation(item(),item(album={"other"})), "release")
        self.assertEqual(a.relation(item(),item(title={"song (feat. b)"})), "featured")
        self.assertEqual(a.relation(item(artist={"a & b"}),item(artist={"a","b"})), "credit")
        self.assertEqual(a.relation(item(isrc={"x"}),item(isrc={"x"})), "isrc")
        self.assertEqual(a.relation(item(),item()), "metadata")
        self.assertEqual(a.relation(item(),item(artist={"other"})), "ambiguous")
        for version in ("remix", "edit", "remastered", "acoustic", "live"):
            self.assertEqual(a.relation(item(),item(title={"song - "+version})), "version")
        dest = {1:item(mbid={"x"}),2:item(mbid={"y"})}
        self.assertEqual(a.classify(item(),dest,{1,2},3), "multiple")
        self.assertEqual(a.classify(item(),dest,{1},3,contested=True), "contested")
        self.assertEqual(a.classify(item(mbid={"x"}),dest,{1},1,contested=True), "reuse_weak")
        self.assertEqual(a.classify(item(credit={"x"}),{1:item(credit={"y"})},{1},1), "reuse_risk")
        self.assertEqual(a.classify(item(mbid={"x"}),dest,{1},1), "reuse_strong")
        self.assertEqual(a.classify(item(),dest,{1},1), "reuse_weak")
        self.assertEqual(a.classify(item(mbid={"y"}),dest,{1},1), "reuse_risk")
        self.assertEqual(a.classify(item(),{1:item(title={"song - edit"})},{1},1), "reuse_risk")

    def test_overlap_evidence(self):
        x = dict(listened_at=10, listened_at_nanos=0, measured_ms=None, spotify_offline_ms=None,
                 source="unknown", ingestion="listenbrainz")
        def flags(**values):
            return a.pair_flags(x, x | values, True, "metadata", True)
        self.assertIn("Exact known precision", flags())
        self.assertIn("Shared second with unknown precision", flags(listened_at_nanos=None))
        for offset in (-2, -1, 1, 2):
            self.assertIn("Nearby distinct exported instants", flags(listened_at=10+offset))
        edge = a.pair_flags(x | dict(listened_at_nanos=1), x | dict(listened_at=8, listened_at_nanos=None),
                            False, "version", False)
        self.assertIn("Unknown precision edge", edge)
        self.assertIn("Time-only pair", edge)
        self.assertNotIn("Direct exported evidence", edge)
        self.assertNotIn("Catalog candidate with direct timing", edge)

    def test_shadow_is_conservative(self):
        with tempfile.TemporaryDirectory() as temp:
            paths = [Path(temp)/name for name in ("source", "prior", "combined")]
            for path, origin in zip(paths, ("b", "a", "ab")):
                synthetic(path, origin)
            with a.p.immutable(paths[0]) as src, a.p.immutable(paths[1]) as prior, a.p.immutable(paths[2]) as db:
                self.assertEqual(a.shadow_pairs(src, prior, db, {2:2}), {"artist":{2:1}, "track":{2:1}})
            # Opposed identifiers, version evidence, contested names and a
            # distinct release must not contribute even to the sensitivity model.
            for sql in ("UPDATE artists SET musicbrainz_id='other'",
                        "INSERT INTO track_aliases VALUES(2,'Private Title (Live)',0)",
                        "UPDATE release_aliases SET alias='Another'",
                        "INSERT INTO artist_tracks VALUES(1,2,0)"):
                with self.subTest(sql=sql), closing(sqlite3.connect(":memory:")) as src, \
                        a.p.immutable(paths[0]) as source, a.p.immutable(paths[1]) as prior, \
                        closing(sqlite3.connect(":memory:")) as db, a.p.immutable(paths[2]) as combined:
                    source.backup(src)
                    combined.backup(db)
                    src.execute(sql)
                    db.execute(sql)
                    self.assertEqual(a.shadow_pairs(src, prior, db, {2:2}), {"artist":{}, "track":{}})

    def test_inherited_splits_and_calendar_boundary(self):
        # A pre-existing split in the destination is not a new transfer split.
        with tempfile.TemporaryDirectory() as temp:
            paths = [Path(temp)/name for name in ("source", "prior", "combined")]
            for path, origin in zip(paths, ("b", "a", "ab")):
                synthetic(path, origin)
            with a.p.immutable(paths[0]) as src, closing(sqlite3.connect(":memory:")) as prior, \
                    closing(sqlite3.connect(":memory:")) as db:
                for path, conn in zip(paths[1:], (prior, db)):
                    with a.p.immutable(path) as original:
                        original.backup(conn)
                    conn.executescript("""
                        INSERT INTO tracks VALUES(3,1,NULL,0);
                        INSERT INTO track_aliases VALUES(3,'PRIVATE TITLE',1);
                        INSERT INTO artist_tracks VALUES(1,3,1);
                        INSERT INTO listens(event_id,user_id,track_id,listened_at,measured_ms)
                            VALUES(20,1,3,1767221999,0);
                    """)
                db.execute("ATTACH DATABASE ? AS prior", (str(paths[1]),))
                lines = a.impact_report(src, prior, db, {2:2}, {2:10})
                self.assertEqual([x for x in lines if x.startswith("track · destination")], [
                    "track · destination before transfer · >=50% / >=50%",
                    "track · destination before transfer · None / None"])
                self.assertIn("track · combined only · 25–<50% / >=50%", lines)
                self.assertIn("track · combined only · >=50% / >=50%", lines)
                self.assertIn("Combined · measured gap · 25–<50% / 5–<10%", lines)

    def test_offline_command(self):
        with tempfile.TemporaryDirectory() as temp:
            home = Path(temp)
            root = home/a.c.WORK
            bundle = home/"PRIVATE BUNDLE"
            control = root/"control/migrated"
            fork = root/"rehearsal/restore-test"
            for folder in (root, root/"control", root/"rehearsal", control, fork, bundle, bundle/"committed"):
                folder.mkdir(mode=0o700)
            source = bundle/"committed/data/koito.db"
            synthetic(source, "b")
            synthetic(control/"koito.db", "a")
            synthetic(fork/"koito.db", "ab")
            (bundle/a.p.STREAM).write_bytes(b"synthetic stream")
            stream = a.i.checksum(bundle/a.p.STREAM)
            base = a.i.checksum(control/"koito.db")
            a.r.store(bundle/a.p.INDEX,dict(format="desktop-recovery-v1", source=a.d.SOURCE,
                      files={a.p.STREAM:stream, "committed/data/koito.db":a.i.checksum(source)}))
            a.r.store(control/"verified.json",dict(source=a.d.SOURCE,sha256=base))
            ledger = fork/"overlaps.json"
            a.r.store(ledger,dict(format="koito-overlap-review-v1",policy="unfiltered-review-only",
                stream=stream,control=base,pairs=[dict(incoming=["new",1],destination=["prior",1],
                    scope="scope",reasons=["candidate","offline/export","start/export"])]))
            a.r.store(fork/"verified.json",dict(source=a.d.SOURCE,restore_source=a.restore.PREVIOUS_SOURCE,
                stream=stream,control=base,ledger=a.i.checksum(ledger),combined=a.i.checksum(fork/"koito.db")))
            def state():
                return {p:(p.read_bytes(),p.stat().st_mtime_ns) for p in home.rglob("*") if p.is_file()}
            frozen = state()
            out = run_terminal(dict(os.environ, HOME=temp), [sys.executable,"-I","-S","-B",HERE/"assess_catalog.py"],
                   [(b"bundle directory (hidden, absolute or ~/ path, no quotes): ",bytes(bundle))])
            self.assertNotRegex(out, "PRIVATE|176722|42000|Traceback|restore-test")
            self.assertIn("Focused split review · >=50% / >=50%",out)
            self.assertIn("Offline instant with online marker · >=50% / 10–<25%",out)
            self.assertIn("Derived start hypothesis · >=50% / 10–<25%",out)
            self.assertIn("Any ledger entry · >=50% / 10–<25%",out)
            self.assertIn("Catalog candidate with indirect or boundary timing only · >=50% / 10–<25%",out)
            self.assertIn("Shared primary artist name under distinct credited identities · >=50% / >=50%",out)
            self.assertIn("Shared primary album and track artist under distinct releases · >=50% / >=50%",out)
            self.assertIn("Verified · read-only screens complete",out)
            impact = run_terminal(dict(os.environ, HOME=temp),
                [sys.executable,"-I","-S","-B",HERE/"assess_catalog.py","--impact"],
                [(b"bundle directory (hidden, absolute or ~/ path, no quotes): ",bytes(bundle))])
            self.assertNotRegex(impact, "PRIVATE|176722|42000|Traceback|restore-test|2026|fbd01fb6")
            self.assertIn("Destination-only artist identifier with exact aliases · >=50% / >=50%", impact)
            for kind in ("artist", "track", "release"):
                self.assertEqual(impact.count(kind+" · destination before transfer · None / None"), 2)
                self.assertEqual(impact.count(kind+" · Spotify before transfer · None / None"), 2)
                self.assertEqual(impact.count(kind+" · combined only · >=50% / >=50%"), 2)
            for kind in ("artist", "track"):
                self.assertEqual(impact.count(kind+" · residual under hypothetical grouping · None / None"), 2)
            self.assertIn("Incoming · estimated gap · >=50% / >=50%", impact)
            self.assertIn("Incoming · hybrid gap · None / None", impact)
            self.assertIn("Combined · hybrid gap · >=50% / 5–<10%", impact)
            self.assertIn("Verified · read-only screens complete",impact)
            self.assertEqual(state(), frozen)
            wal = fork/"koito.db-wal"
            wal.touch()
            with self.assertRaises(a.d.Stop):
                a.assess(home,bundle)
            wal.unlink()
            ledger.write_bytes(b"changed")
            with self.assertRaises(a.d.Stop):
                a.assess(home,bundle)


if __name__ == "__main__":
    unittest.main()
