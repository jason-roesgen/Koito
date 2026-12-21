"""Offline synthetic checks. Every invocation has a dedicated temporary home."""
import contextlib
import fcntl
import json
import os
from pathlib import Path
import sqlite3
import subprocess
import sys
import tempfile
import unittest

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import diagnose as d


class DiagnosticTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.base = self.home / d.STATE
        self.base.mkdir(mode=0o700)
        (self.base / "data").mkdir(mode=0o700)
        self.db = sqlite3.connect(self.base / "data/koito.db")
        self.db.row_factory = sqlite3.Row
        self.addCleanup(self.db.close)
        identity = dict(scope="a"*32, manifest="b"*64, source=d.SOURCE, password="PRIVATE")
        summary = dict(scope=identity["scope"], manifest=identity["manifest"], plan="example",
                       policy=d.POLICY, revision=1, expires_at=1, approved=False,
                       checks={"duplicate files or replay candidates": False}, cross_source="not assessed")
        for name, obj in [("identity", identity), ("review", summary)]:
            (self.base / (name + ".json")).write_text(json.dumps(obj))
        self.db.executescript("""
          CREATE TABLE users(id,username);
          INSERT INTO users VALUES(1,'phase64');
          CREATE TABLE goose_db_version(id,version_id,is_applied);
          INSERT INTO goose_db_version VALUES(1,20,1);
          CREATE TABLE tracks(id);
          CREATE TABLE listens(id);
          CREATE TABLE spotify_executions(plan);
          CREATE TABLE spotify_import_accounts(owner,id);
          CREATE TABLE spotify_import_plans(id,owner,account,policy,minimum_ms,revision,expires_at,
            approved_at,retired,catalog_stale,history_stale,challenge_hash,report,input_digest);
          CREATE TABLE spotify_plan_files(plan,digest,record_count);
          CREATE TABLE spotify_plan_groups(id,plan,recording,flags,album,title,artist);
          INSERT INTO spotify_plan_groups VALUES(1,'example','PRIVATE',2,'PRIVATE','PRIVATE','PRIVATE'),
            (2,'example','OTHER',128,'','PRIVATE','PRIVATE');
          CREATE TABLE spotify_plan_occurrences(group_id,file_digest,ordinal,occurrence_id,portable_origin,
            execution_outcome,measured_ms,evidence,candidate,second,nanos,offline_second,spotify_timestamp_evidence);
        """)
        self.db.execute("INSERT INTO spotify_import_accounts VALUES(1,?)", (identity["scope"],))
        self.digest = d.sha(b"synthetic")
        self.db.execute("INSERT INTO spotify_plan_files VALUES('example',?,4)", (self.digest,))
        report = dict(files=1, detected=4, eligible=1, excluded=dict(below_minimum=1, missing_duration=1,
                      zero_duration=1), new=1, review=0, repeated=0, recognized=0, cross_source=0, legacy_matches=0)
        self.db.execute("""INSERT INTO spotify_import_plans VALUES('example',1,?,'minimum',30000,1,1,
                        NULL,0,0,0,NULL,?,?)""",
                        (identity["scope"], json.dumps(report), d.sha(self.digest.encode())))
        self.add(1, 100, offline=100000)
        self.db.commit()

    def add(self, ordinal, second, *, group=1, offline=None, candidate="A", evidence="X", nanos=0,
            status="missing", marker=None, file=None):
        digest = file or self.digest
        seed = f"{'a'*32}:{digest}:{ordinal}".encode()
        self.db.execute("""INSERT INTO spotify_plan_occurrences
                        VALUES(?,?,?,?,?,'pending',30000,?,?,?,?,?,?)""", (
            group, digest, ordinal, d.sha(b"koito:spotify:occurrence:v1:" + seed)[:32],
            d.sha(b"koito:spotify:portable:v1:" + seed)[:32], evidence, candidate, second, nanos,
            offline // 1000 if offline is not None else None,
            json.dumps(dict(offline_unix_ms=offline, offline_status=status if offline is None else "milliseconds",
                            offline=marker))))

    def signals(self):
        groups, events = d.screen(self.db, "example")
        return "\n".join(label for key, label in (d.CATALOG | d.EVENTS).items()
                         if any(bits & d.BITS[key] for bits in [*groups.values(), *events.values()]))

    def cli(self, ok=True):
        before = {p: p.read_bytes() for p in self.home.rglob("*") if p.is_file()}
        result = subprocess.run([sys.executable, "-I", "-S", "-B", HERE / "diagnose.py"],
                                env={"HOME": str(self.home)}, stdin=subprocess.DEVNULL, text=True, capture_output=True)
        self.assertEqual(result.returncode, 0 if ok else 1)
        self.assertEqual(before, {p: p.read_bytes() for p in self.home.rglob("*") if p.is_file()})
        redacted = result.stdout + result.stderr
        for band in d.BANDS:
            redacted = redacted.replace(band, "")
        self.assertNotRegex(redacted, r"[0-9]|PRIVATE|example|Traceback|OTHER")
        if not ok:
            self.assertNotIn("Structural review signals", result.stdout)
        return result.stdout

    def test_band_boundaries(self):
        for n, index in [(0,0),(1,1),(9,1),(10,2),(99,2),(100,3),(999,3),(1000,4),(4999,4),(5000,5)]:
            self.assertEqual(d.band(n, 100000), d.BANDS[index])
        self.assertEqual(d.band(0, 0), "None")
        with self.assertRaises(d.Stop):
            d.band(101, 100)

    def test_union_and_group_impact(self):
        self.add(2, 100, offline=100000)
        self.add(3, 230, candidate="B", evidence="B")
        for i in range(4, 51):
            self.add(i, i*90, group=2, candidate=str(i), evidence=str(i))
        self.db.execute("""UPDATE spotify_plan_groups SET flags=2, album=recording,title=recording,
                        recording='spotify:track:'||recording""")
        output = "\n".join(d.prevalence(self.db, "example", 50))
        for key in ["Proposed direct holds", "Additional observations in those groups",
                    "Any caution signal, counted once", "Same recording and exact exported instant"]:
            self.assertIn(key+" · "+d.BANDS[4], output)
        self.assertIn("Whole-group hold footprint · "+d.BANDS[5], output)
        self.assertIn("Revised observation-level hold footprint · "+d.BANDS[4], output)

    def test_recording_conflict_propagates_across_native_groups(self):
        self.db.execute("UPDATE spotify_plan_groups SET recording='spotify:track:'||'A'")
        self.add(2, 220, group=2, candidate="C", evidence="C")
        held = d.deferrals(self.db, "example", *d.screen(self.db, "example"))
        self.assertEqual(list(held.values()), [["inconsistent"], ["inconsistent"]])

    def test_interval_marks_both_ends_without_touching(self):
        self.add(2, 130, candidate="B", evidence="B")
        self.add(3, 159, candidate="C", evidence="C")
        self.add(4, 159, candidate="D", evidence="D")
        _, events = d.screen(self.db, "example")
        self.assertEqual(sum(bool(bits & d.BITS["interval"]) for bits in events.values()), 3)

    def test_expired_and_eligibility(self):
        out = self.cli()
        for field in ["Expired plan", "Missing measurement", "Explicit zero", "below policy",
                      "Inconsistent catalog", "Missing album", "Catalog creation"]:
            self.assertIn(field, out)
        self.assertIn("near another observation via offline evidence · None", out)
        with d.stopped_database(self.home) as (db, _), self.assertRaises(sqlite3.OperationalError):
            db.execute("INSERT INTO tracks VALUES(1)")

    def test_wal_and_lock(self):
        self.db.execute("PRAGMA journal_mode=WAL")
        self.db.execute("UPDATE spotify_plan_groups SET flags=1")
        self.db.commit()
        self.assertIn("Competing catalog", self.cli())
        with contextlib.ExitStack() as stack:
            fd = os.open(self.base, os.O_DIRECTORY)
            stack.callback(os.close, fd)
            fcntl.flock(fd, fcntl.LOCK_EX)
            self.cli(False)

    def test_reject_incompatible_state(self):
        for mutation in ["UPDATE spotify_plan_occurrences SET ordinal=2",
                         "UPDATE spotify_plan_occurrences SET execution_outcome='committed'",
                         "UPDATE spotify_import_plans SET minimum_ms=1",
                         "UPDATE spotify_import_plans SET approved_at=1",
                         "UPDATE spotify_import_plans SET catalog_stale=1",
                         "UPDATE spotify_import_plans SET input_digest='PRIVATE'",
                         "UPDATE spotify_import_plans SET revision=2",
                         "INSERT INTO users VALUES(2,'PRIVATE')", "INSERT INTO listens VALUES(1)"]:
            self.db.execute(mutation)
            with self.assertRaises(d.Stop):
                d.validate(self.db, json.loads((self.base / "review.json").read_text()))
            self.db.rollback()
        (self.base / "identity.json").write_text('{"PRIVATE":true}')
        self.cli(False)

    def test_exact_evidence_and_offline_variants(self):
        self.add(2, 100, offline=100000)
        self.assertIn("within a file", self.signals())
        self.assertNotIn("across files", self.signals())
        self.add(3, 100, offline=100000, file="different")
        self.add(4, 100, offline=110000, evidence="Y")
        out = self.signals()
        self.assertIn("across files", out)
        self.assertIn("Different validated offline", out)
        self.assertNotIn("Competing evidence", out)
        self.add(5, 100, evidence="Z")
        self.add(6, 180, candidate="B", evidence="B", offline=100000)
        out = self.signals()
        for text in ("Mixed availability", "Competing evidence", "Reused offline", "Separated repeats"):
            self.assertIn(text, out)

    def test_catalog_uncertainty(self):
        self.assertIn("different album labels", self.signals())
        self.assertNotIn("share the same catalog labels", self.signals())
        self.db.execute("UPDATE spotify_plan_groups SET album='PRIVATE'")
        self.assertNotIn("different album labels", self.signals())
        self.assertIn("share the same catalog labels", self.signals())

    def test_time_and_identity_boundaries(self):
        self.add(2, 130, candidate="B", evidence="B", offline=131000)
        self.assertNotIn("interval overlap", self.signals())
        self.assertNotIn("near another", self.signals())
        self.add(3, 133, candidate="C", evidence="C")
        out = self.signals()
        self.assertIn("near another", out)
        self.assertNotIn("Nearby distinct", out)
        self.add(4, 134, candidate="D", evidence="D", marker=True, status="out_of_range")
        self.add(5, 134, nanos=1, group=2, candidate="", evidence="E")
        out = self.signals()
        for field in ("Missing recording URI", "Shared export second", "Nearby distinct",
                      "interval overlap", "Offline marker without", "implausible offline"):
            self.assertIn(field, out)


if __name__ == "__main__":
    unittest.main()
