"""End-to-end synthetic-only exercise of the pinned native API and private plan copy."""
import contextlib
import datetime as dt
import io
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import diagnose as d
import ingest as i
import rehearse
import review as r


class IngestTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory(dir=HERE)
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        env = dict(os.environ, HOME=str(self.home))
        for key in ("GOPATH", "GOCACHE"):
            env[key] = subprocess.check_output(["go", "env", key], text=True).strip()
        self.env = env
        result = subprocess.run([HERE / "run.sh", "prepare"], env=env, capture_output=True,
                                text=True, check=True)
        build = Path(result.stdout.strip().split()[-1])
        self.assertEqual(build.parent, Path("/tmp"))
        self.assertTrue(build.name.startswith("koito-phase64."))
        self.addCleanup(shutil.rmtree, build)
        for module in (i, r, rehearse):
            self.enterContext(patch.object(module, "ROOT", build))
        self.enterContext(patch.dict(os.environ, HOME=str(self.home)))
        self.output = self.enterContext(contextlib.redirect_stdout(io.StringIO()))
        self.work = self.home / i.WORK
        self.path = self.work / "data/koito.db"

    def fixture(self):
        initial = dt.datetime(2020, 1, 1, tzinfo=dt.timezone.utc)
        def row(n, **extra):
            return dict(ts=(initial + dt.timedelta(minutes=n)).isoformat(), ms_played=40000,
                        spotify_track_uri="spotify:track:" + "A"*22,
                        master_metadata_track_name="PRIVATE", master_metadata_album_artist_name="PRIVATE",
                        master_metadata_album_album_name="PRIVATE") | extra
        rows = [row(n, offline=False, offline_timestamp=1577836800+n*60) for n in range(1200)]
        # Same exported instant, distinct valid offline instants. Both share
        # the native unmatched group with all independent occurrences.
        rows[25:25] = [row(2000, offline_timestamp=1578836800), row(2000, offline_timestamp=1578836999)]
        rows[32:32] = [row(2100), row(2100), row(2200, ms_played=0)]
        rows += [row(2300+n, spotify_track_uri="spotify:track:"+"B"*22,
                     master_metadata_track_name="PRIVATE"+str(n)) for n in range(2)]
        # Same labels, separate recording, same second. No evidence-based hold.
        rows.append(row(300, spotify_track_uri="spotify:track:"+"C"*22))
        source = self.home / "synthetic.json"
        source.write_text(json.dumps(rows))
        self.directory = r.sanitizer.sanitize(source, self.home) / "verified"
        with patch.object(r, "choose_policy", return_value=d.POLICY):
            r.review(self.directory, self.home)

    def state(self):
        with contextlib.closing(sqlite3.connect(self.path)) as db:
            return db.execute("SELECT state,committed,excluded FROM spotify_executions").fetchone()

    def test_preserve(self):
        import preserve
        from test_review import run_terminal

        self.fixture()
        self.assertTrue(i.prepare(self.home))
        with patch("builtins.input", return_value="IMPORT DESKTOP TEST"), patch("sys.stdin", io.StringIO()):
            i.run(self.work)
        parent = self.home / "private backup"
        parent.mkdir(mode=0o700)
        with contextlib.closing(sqlite3.connect(self.path)) as db:
            # Leave a committed page in a synthetic WAL. The copied database must include it.
            db.execute("PRAGMA journal_mode=WAL")
            db.execute("PRAGMA wal_autocheckpoint=0")
            db.execute("PRAGMA user_version=97")
            self.assertTrue(self.path.with_name("koito.db-wal").stat().st_size)
            frozen = {p: p.read_bytes() for folder in (self.home / d.STATE, self.work, self.directory)
                      for p in folder.rglob("*") if p.is_file()}
            out = run_terminal(self.env, [HERE / "run.sh", "preserve"], [
                (b"verified/ directory (hidden, absolute or ~/ path, no quotes): ", os.fsencode(self.directory)),
                (b"backup parent (hidden, absolute or ~/ path, no quotes): ", os.fsencode(parent))])
            self.assertIn("TEST stayed stopped", out)
            self.assertTrue(all(p.read_bytes() == data for p, data in frozen.items()))
        bundle, = parent.iterdir()
        checked = run_terminal(self.env, [HERE / "run.sh", "verify-preservation"], [
            (b"bundle directory (hidden, absolute or ~/ path, no quotes): ", os.fsencode(bundle))])
        self.assertIn("TEST stayed stopped", checked)
        self.assertNotIn(str(self.home), out + checked)
        self.assertNotRegex(out + checked, "PRIVATE|spotify:track:|1578836800|Traceback")
        with preserve.immutable(bundle / "committed/data/koito.db") as db:
            self.assertEqual(db.execute("PRAGMA user_version").fetchone()[0], 97)
        from test_reconcile import exercise
        exercise(self, bundle)
        # Compare the standalone export with the pinned authenticated endpoint on
        # the disposable source only. No restore or destination access.
        server = i.ImportServer(self.work, d.metadata(self.work/"identity.json")["password"], "unused")
        with server:
            self.assertEqual(server.export()[0], (bundle / preserve.STREAM).read_bytes())
        for name in ("committed/deferrals.json", preserve.STREAM, "verified/manifest.json"):
            path = bundle / name
            saved = path.read_bytes()
            path.write_bytes(saved + b"x")
            with self.assertRaises(d.Stop):
                preserve.verify(bundle)
            path.write_bytes(saved)

    def test_partition_resume_and_recover(self):
        self.fixture()
        original = self.home / d.STATE
        frozen = {p: p.read_bytes() for folder in (original, self.directory)
                  for p in folder.rglob("*") if p.is_file()}
        self.assertTrue(i.prepare(self.home))
        self.assertFalse(i.prepare(self.home))
        file = self.work / "deferrals.json"
        saved = file.read_bytes()
        record = json.loads(saved)
        ledger = record["held"]
        self.assertEqual(len(ledger), 6)
        for reason in ("separate", "inconsistent", "within"):
            self.assertEqual(sum(reason in row["reasons"] for row in ledger.values()), 2)
        self.assertEqual(file.stat().st_mode & 0o777, 0o600)
        file.write_bytes(saved + b" ")
        with self.assertRaises(d.Stop):
            i.run(self.work)
        file.write_bytes(saved)
        with patch("builtins.input", return_value=""):
            i.run(self.work)
        self.assertIsNone(self.state())
        self.enterContext(patch("builtins.input", return_value="IMPORT DESKTOP TEST"))
        update = r.Progress.update

        def interrupt(progress, done, total):
            update(progress, done, total)
            if progress.label.startswith("Committing") and 0 < done < total:
                raise KeyboardInterrupt

        with patch.object(r.Progress, "update", interrupt), self.assertRaises(KeyboardInterrupt):
            i.run(self.work)
        state, committed, excluded = self.state()
        self.assertEqual(state, "paused")
        self.assertTrue(0 < committed < 1201)
        self.assertEqual(excluded, 7)
        request = i.ImportServer.request

        def interrupt_worker(api, suffix="", body=None):
            result = request(api, suffix, body)
            if suffix == "/execution" and result["state"] == "running" and result["pending"] > 0:
                api.proc.kill()
                api.proc.wait()
                raise ConnectionAbortedError
            return result

        with patch.object(i.ImportServer, "request", interrupt_worker), self.assertRaises(ConnectionAbortedError):
            i.run(self.work)
        self.assertEqual(self.state()[0], "running")
        self.assertGreaterEqual(self.state()[1], committed)
        i.run(self.work)
        self.assertEqual(self.state(), ("completed", 1201, 7))
        i.run(self.work)
        self.assertEqual(self.state(), ("completed", 1201, 7))
        self.assertEqual(file.read_bytes(), saved)
        self.assertTrue(all(p.read_bytes() == data for p, data in frozen.items()))
        with contextlib.closing(sqlite3.connect(self.path)) as db:
            self.assertEqual(db.execute("SELECT count(DISTINCT track_id) FROM listens").fetchone()[0], 2)
            track = db.execute("SELECT track FROM spotify_execution_recordings WHERE recording=?",
                               ("spotify:track:"+"A"*22,)).fetchone()[0]
        self.revisit(record, track)
        self.assertNotRegex(self.output.getvalue(), "PRIVATE|spotify:track:|1578836800|40000")

    def revisit(self, record, track):
        # A later, synthetic owner decision preserves every A occurrence, even
        # identical copies, and keeps the conflicting B labels on hold.
        review = record["review"]
        password = d.metadata(self.work / "identity.json")["password"]
        _, files = r.verify(self.directory)
        for retry in (False, True):
            api = r.ReviewServer(self.work)
            api.password = password
            with api:
                plan = api.prepare(review["scope"], d.POLICY, self.directory, files)
            with i.ImportServer(self.work, password, plan["id"], writer=True) as server:
                groups = server.request("/groups")["groups"]
                for group in groups:
                    if group["recording"].endswith("B"*22):
                        action = dict(action="exclude")
                    elif group["recording"].endswith("A"*22):
                        action = dict(action="keep", track=track)
                    else:
                        action = dict(action="replay")
                    for _ in range(2):
                        plan = server.request("/groups/"+str(group["id"]), action | {"revision": plan["revision"]})
                        current = server.request("/groups")["groups"]
                        if next(g for g in current if g["id"] == group["id"])["decision"] != "review":
                            break
                self.assertEqual(plan["unresolved"], 0)
                token = server.request("/challenge", dict(revision=plan["revision"]))
                server.request("/confirm", token)
                server.request("/execution/start", dict(revision=plan["revision"]))
                rehearse.poll(lambda: server.request("/execution")["state"] == "completed")
                status = server.request("/execution")
                self.assertEqual((status["committed"],status["replayed"]), (0,1205) if retry else (4,1201))
            with contextlib.closing(sqlite3.connect(self.path)) as db:
                origins = {row[0] for row in db.execute("SELECT portable_origin FROM listens")}
                self.assertEqual(len(origins), 1205)
                for item in record["held"].values():
                    self.assertEqual(item["origin"] in origins, "inconsistent" not in item["reasons"])


if __name__ == "__main__":
    unittest.main()
