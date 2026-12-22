"""Generate disposable fixtures only. Pass --native to test the packaged CLI on loopback."""
import contextlib
import io
import json
import os
from pathlib import Path
import pty
import select
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import zipfile

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import review as r
import diagnose as d

NATIVE = "--native" in sys.argv
if NATIVE:
    sys.argv.remove("--native")


class ReviewTests(unittest.TestCase):
    def setUp(self):
        # The native CLI tests require a disk-backed synthetic home.
        folder = tempfile.TemporaryDirectory(dir=HERE if NATIVE else None)
        self.addCleanup(folder.cleanup)
        self.home = Path(folder.name)
        self.row = {"ts": "2024-01-01T00:00:00.123456789Z", "ms_played": 41571,
                    "master_metadata_track_name": "SYNTHETIC-PRIVATE",
                    "master_metadata_album_artist_name": "SYNTHETIC-PRIVATE",
                    "master_metadata_album_album_name": "SYNTHETIC-PRIVATE",
                    "spotify_track_uri": "spotify:track:" + "Z" * 22,
                    "reason_end": "trackdone", "ip_addr": "192.0.2.8"}
        self.original = self.home / "private-example.zip"
        with zipfile.ZipFile(self.original, "w") as archive:
            first = json.dumps([self.row, self.row | {"ms_played": 0},
                                self.row | {"ms_played": 29999},
                                self.row | {"ms_played": None},
                                self.row | {"ms_played": 1200, "reason_end": "other"},
                                self.row | {"episode_name": "SYNTHETIC-PRIVATE"},
                                self.row | {"spotify_track_uri": "spotify:local:synthetic"},
                                self.row | {"master_metadata_track_name": " "},
                                self.row | {"ms_played": 30000, "reason_end": "other"}])
            archive.writestr("Streaming_History_Audio_a.json", first)
            archive.writestr("Streaming_History_Audio_b.json", first)
            archive.writestr("Streaming_History_Audio_c.json", json.dumps([
                self.row, self.row | {"ms_played": 0},
                self.row | {"ts": "2024-01-01T00:00:01Z", "offline_timestamp": 1704067200}]))
        self.directory = r.sanitizer.sanitize(self.original, self.home) / "verified"
        self.manifest = self.directory / "manifest.json"
        self.audio = self.directory / "audio"
        self.first = sorted(self.audio.iterdir())[0]

    def verify(self):
        with contextlib.redirect_stdout(io.StringIO()):
            return r.verify(self.directory)

    def test_canonical_input(self):
        digest, files = self.verify()
        self.assertEqual(digest, r.sha(self.manifest.read_bytes()))
        self.assertEqual(files[0]["output_sha256"], files[1]["output_sha256"])
        self.first.write_bytes(b"changed")
        with self.assertRaises(r.Stop):
            r.audio_bytes(self.directory, files[0])
        with patch.object(r.sanitizer, "parse", side_effect=AssertionError), self.assertRaises(r.Stop):
            self.verify()

    def test_completion_policy_binds_to_exact_review(self):
        manifest, files = self.verify()
        summary = {"manifest": manifest, "plan": "fixture"}
        counts = {item["output_sha256"]: item["records"] for item in files}
        counts_a, counts_c = counts
        report = {"detected": sum(counts.values()), "excluded": dict(
            below_minimum=2, zero_duration=2, missing_duration=1, unsupported_media=2, missing_metadata=1)}
        with contextlib.closing(sqlite3.connect(":memory:")) as db:
            db.executescript("""
                CREATE TABLE spotify_plan_files(plan,digest,record_count);
                CREATE TABLE spotify_plan_groups(id,plan);
                INSERT INTO spotify_plan_groups VALUES(1,'fixture');
                CREATE TABLE spotify_plan_occurrences(group_id,file_digest,ordinal);
            """)
            db.executemany("INSERT INTO spotify_plan_files VALUES('fixture',?,?)", counts.items())
            db.executemany("INSERT INTO spotify_plan_occurrences VALUES(1,?,?)",
                           [(counts_a,1), (counts_a,9), (counts_c,1), (counts_c,3)])
            results = d.completion(db, summary, report, self.directory)
            self.assertIn("Additional eligible under completed_or_minimum", "\n".join(results))
            with self.assertRaises(d.Stop):
                d.completion(db, summary | {"manifest": "0" * 64}, report, self.directory)
            db.execute("UPDATE spotify_plan_occurrences SET ordinal=8 WHERE ordinal=9")
            with self.assertRaises(d.Stop):
                d.completion(db, summary, report, self.directory)
            self.first.write_bytes(b"tampered")
            with self.assertRaises(r.Stop):
                d.completion(db, summary, report, self.directory)

    def test_manifest_rejections(self):
        raw = self.manifest.read_bytes()
        for field, value in [("file", "../x"), ("input_sha256", "bad"), ("output_sha256", "0" * 64)]:
            manifest = json.loads(raw)
            manifest["files"][0][field] = value
            self.manifest.write_text(json.dumps(manifest, sort_keys=True, indent=2) + "\n")
            with self.assertRaises(r.Stop):
                self.verify()
        self.manifest.write_bytes(raw)
        link = self.audio / "extra"
        link.symlink_to(self.first)
        with self.assertRaises(r.Stop):
            self.verify()
        link.unlink()
        self.first.unlink()
        self.first.symlink_to(sorted(self.audio.iterdir())[0])
        with self.assertRaises(OSError):
            self.verify()

    def test_resigned_private_field_rejected(self):
        manifest = json.loads(self.manifest.read_bytes())
        data = json.dumps([self.row]).encode()
        path = self.audio / manifest["files"][-1]["file"]
        path.write_bytes(data)
        manifest["files"][-1]["output_sha256"] = r.sha(data)
        self.manifest.write_text(json.dumps(manifest, sort_keys=True, indent=2) + "\n")
        with self.assertRaises(r.Stop):
            self.verify()

    def test_no_write_routes(self):
        server = r.ReviewServer(self.home / "instance")
        for path in [r.SP + "/plans/ab/confirm", r.SP + "/plans/ab/challenge",
                     r.SP + "/plans/ab/execution/start", r.WEB + "/wrapped",
                     "/apis/listenbrainz/1/submit-listens", r.SP + "/plans/ab/groups/1"]:
            with self.assertRaises(r.Stop):
                server.call(path, {})

    def test_resume_protections(self):
        with patch.object(r, "check_disk"), patch.dict(os.environ):
            with r.workspace(self.home, "manifest"):
                with self.assertRaises(BlockingIOError):
                    with r.workspace(self.home, "manifest"):
                        self.fail()
            with self.assertRaises(r.Stop):
                with r.workspace(self.home, "different"):
                    self.fail()

    def test_policy(self):
        for mode in ("minimum", "completed", "positive"):
            with patch("builtins.input", side_effect=[mode, "30"]), contextlib.redirect_stdout(io.StringIO()):
                policy = r.choose_policy()
            self.assertEqual(policy, {"mode": mode, "minimum_ms": 30000 if mode == "minimum" else 0})

    def test_nonempty_or_approved_database_blocked(self):
        with contextlib.closing(sqlite3.connect(":memory:")) as db:
            for table in ("listens", "tracks", "spotify_executions", "spotify_import_plans"):
                db.execute("CREATE TABLE " + table + "(approved_at INTEGER)")
            r.check_uncommitted(db)
            for table in ("listens", "tracks", "spotify_executions", "spotify_import_plans"):
                db.execute("PRAGMA query_only=OFF")
                db.execute("INSERT INTO " + table + " VALUES(1)")
                with self.assertRaises(r.Stop):
                    r.check_uncommitted(db)
                db.rollback()

    def test_offline_neighbors_and_identity_failure(self):
        base = self.home / "audit"
        (base / "data").mkdir(parents=True)
        report = dict(eligible=2, excluded={}, repeated=0, recognized=0, evidence_ambiguity=0,
                      legacy_matches=0, same_second=0, cross_source=0)
        plan = dict(id="plan", account="scope", report=report, unresolved=0)
        files = [dict(output_sha256="digest", records=3)]

        def check():
            with contextlib.redirect_stdout(io.StringIO()):
                return r.audit(base, plan, files)["possible timestamp overlap"]

        with contextlib.closing(sqlite3.connect(base / "data/koito.db")) as db:
            for table in ("listens", "tracks", "spotify_executions", "spotify_import_plans"):
                db.execute("CREATE TABLE " + table + "(approved_at INTEGER)")
            db.execute("CREATE TABLE spotify_plan_groups(id, plan, recording)")
            db.execute("INSERT INTO spotify_plan_groups VALUES(1,'plan','key')")
            db.execute("""CREATE TABLE spotify_plan_occurrences(group_id, file_digest, ordinal, occurrence_id,
                          portable_origin, execution_outcome, second, offline_second)""")
            for ordinal, second, offline in [(1, 100, 100), (3, 200, 103)]:
                seed = f"scope:digest:{ordinal}".encode()
                db.execute("INSERT INTO spotify_plan_occurrences VALUES(1,'digest',?,?,?,'pending',?,?)",
                           (ordinal, r.sha(b"koito:spotify:occurrence:v1:" + seed)[:32],
                            r.sha(b"koito:spotify:portable:v1:" + seed)[:32], second, offline))
            db.commit()
            self.assertFalse(check())  # Self-overlap and a gap of three seconds do not flag.
            db.execute("UPDATE spotify_plan_occurrences SET offline_second=102 WHERE ordinal=3")
            db.commit()
            self.assertTrue(check())
            db.execute("UPDATE spotify_plan_occurrences SET ordinal=2 WHERE ordinal=3")
            db.commit()
            with self.assertRaises(r.Stop):
                check()

    @unittest.skipUnless(NATIVE, "requires loopback and native build dependencies")
    def test_packaged_review_twice(self):
        before = {f: f.read_bytes() for f in [self.original, self.manifest, *self.audio.iterdir()]}
        env = dict(os.environ, HOME=str(self.home), KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="true",
                   KOITO_CONFIG_DIR=str(self.home / "wrong"), KOITO_ENABLE_LBZ_RELAY="true")
        for key in ("GOPATH", "GOCACHE"):
            env[key] = subprocess.check_output(["go", "env", key], text=True).strip()
        identity = None
        for _ in range(2):
            output = terminal(env, self.directory)
            for private in [str(self.home), str(self.directory), "SYNTHETIC-PRIVATE", "41571", "192.0.2.8",
                            "2024-01-01", "Traceback", "spotify:track:", "Streaming_History", "eligible\":"]:
                self.assertNotIn(private, output)
            self.assertIn("Unapproved review saved", output)
            self.assertFalse((self.home / "wrong").exists())
            state = self.home / r.STATE
            summary = json.loads((state / "review.json").read_bytes())
            self.assertTrue(all(summary["checks"].values()))
            self.assertFalse(summary["approved"])
            if identity:
                self.assertEqual(identity, summary)
            identity = summary
            with contextlib.closing(sqlite3.connect((state / "data/koito.db").as_uri()+"?mode=ro", uri=True)) as db:
                for table in ("listens", "spotify_executions", "tracks"):
                    self.assertFalse(db.execute("SELECT 1 FROM " + table).fetchone())
                self.assertEqual(db.execute("SELECT id FROM spotify_import_accounts").fetchall(), [(identity["scope"],)])
                self.assertEqual(db.execute("SELECT id, approved_at FROM spotify_import_plans").fetchall(),
                                 [(identity["plan"], None)])
            self.assertTrue(all(path.read_bytes() == data for path, data in before.items()))
            self.assertEqual(state.stat().st_mode & 0o777, 0o700)
            self.assertEqual((state / "identity.json").stat().st_mode & 0o777, 0o600)
            saved = {p: p.read_bytes() for p in state.rglob("*") if p.is_file()}
            diagnostic = terminal(env, self.directory, diagnostic=True)
            safe = diagnostic
            for band in d.BANDS:
                safe = safe.replace(band, "")
            self.assertNotRegex(safe, r"[0-9]|SYNTHETIC|spotify:|Traceback")
            self.assertNotIn(str(self.home), diagnostic)
            self.assertIn("Identical importer evidence across files · " + d.BANDS[5], diagnostic)
            self.assertIn("Same recording near another observation via offline evidence · " + d.BANDS[5], diagnostic)
            self.assertIn("Additional eligible under completed_or_minimum · " + d.BANDS[5], diagnostic)
            for category in ("positive subthreshold", "zero", "missing"):
                self.assertIn(f"marked with {category} measurement · " + d.BANDS[5], diagnostic)
            self.assertIn("Marked but still invalid or unsupported · " + d.BANDS[5], diagnostic)
            self.assertTrue(all(path.read_bytes() == data for path, data in before.items()))
            self.assertEqual(saved, {p: p.read_bytes() for p in state.rglob("*") if p.is_file()})


def terminal(env, directory, diagnostic=False):
    prompts = [(b"no quotes): ", os.fsencode(directory)), (b"Enter to cancel: ", b"minimum"),
               (b"Minimum seconds: ", b"30")]
    if diagnostic:
        prompts = [(b"Enter to skip: ", os.fsencode(directory))]
    command = ([sys.executable, "-I", "-S", "-B", HERE / "diagnose.py"] if diagnostic
               else [HERE / "run.sh", "review"])
    return run_terminal(env, command, prompts)


def run_terminal(env, command, prompts):
    pid, fd = pty.fork()
    if not pid:
        os.execve(command[0], command, env)
    output = b""
    try:
        while True:
            if not select.select([fd], [], [], 180)[0]:
                raise TimeoutError()
            try:
                block = os.read(fd, 4096)
            except OSError:
                break
            if not block:
                break
            output += block
            if prompts and prompts[0][0] in output:
                os.write(fd, prompts.pop(0)[1] + b"\n")
    finally:
        os.close(fd)
        _, status = os.waitpid(pid, 0)
    if status:
        raise RuntimeError("Synthetic launcher failed", output.decode(errors="replace")[-650:])
    return output.decode()


if __name__ == "__main__":
    unittest.main()
