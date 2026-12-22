"""Generated controls only. Optional --native builds the frozen helper and loopback API."""
from contextlib import closing, redirect_stdout
import io
import json
import os
from pathlib import Path
import shutil
import socket
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import stage_combined as s
from stage_combined import pi, c, r, i, p

NATIVE = "--native" in sys.argv
if NATIVE:
    sys.argv.remove("--native")


class Staging(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.umask, os.umask(0o077))
        self.home = Path(tmp.name)

    def test_continuity_and_hybrid(self):
        old, fresh = self.home/"old", self.home/"fresh"
        with closing(sqlite3.connect(old)) as db:
            db.executescript("""
                CREATE TABLE users(id,username);
                CREATE TABLE tracks(id,duration);
                CREATE TABLE listens(track_id,source,measured_ms);
                INSERT INTO users VALUES(1,'PRIVATE');
                INSERT INTO tracks VALUES(1,180),(2,0);
                INSERT INTO listens VALUES(1,'spotify',0),(1,'spotify',41000),(2,'unknown',NULL);
            """)
        shutil.copyfile(old, fresh)
        with closing(sqlite3.connect(fresh)) as db:
            db.executescript("INSERT INTO listens VALUES(1,'unknown',NULL)")
            self.assertEqual(pi.hybrid(db), {"spotify":(2,2,41000), "unknown":(2,1,180000)})
            s.continuity(old, fresh)
            db.executescript("DELETE FROM listens WHERE rowid=2")
            with self.assertRaises(s.d.Stop):
                s.continuity(old, fresh)

    def test_stream_guards(self):
        src = self.home/"input"
        src.write_bytes(b"fixture")
        for size, digest in [(8, i.checksum(src)), (7,"0"*64)]:
            with src.open("rb") as stream, self.assertRaises(ValueError):
                pi.receive_combined(stream, self.home/str(size), size, digest, lambda: None)
        with src.open("rb") as stream, self.assertRaises(InterruptedError):
            pi.receive_combined(stream, self.home/"abort", 7, i.checksum(src),
                                lambda: (_ for _ in ()).throw(InterruptedError()))
        self.assertIn("-T", pi.launcher("--combined"))

    @unittest.skipUnless(NATIVE, "build synthetic source and pinned application")
    def test_native(self):
        repo = HERE.parents[1]
        build = self.home/"tools"
        build.mkdir()
        subprocess.run(["bash","ops/koito-test-pi/restore/prepare.sh",build,"--local"], cwd=repo, check=True)
        tools = build/"bundle"
        (tools/"restore-snapshot").symlink_to("restore")
        shutil.copyfile(HERE/"reconcile_snapshot.go", build/"build/reconcile_snapshot.go")
        subprocess.run(["go","build","-mod=readonly","-buildvcs=false","-o",tools/"reconcile-snapshot",
                        "reconcile_snapshot.go","portable_export.go"], cwd=build/"build", check=True,
                       env=dict(os.environ, GOPROXY="off", GOWORK="off", GOENV="off", GOTOOLCHAIN="local",
                                GOCACHE=str(build/"cache")))
        with patch.object(s.restore, "ROOT", tools), patch.object(c, "ROOT", tools):
            self.exercise(tools)

    def exercise(self, tools):
        bundle = self.home/"recovery"
        incoming = bundle/"committed/data"
        incoming.mkdir(parents=True)
        stream = bundle/p.STREAM
        shutil.copyfile(tools/"source.ndjson", stream)
        source = incoming/"koito.db"
        shutil.copyfile(tools/"tagged.db", source)
        with closing(sqlite3.connect(source)) as db:
            db.executescript("""
                DELETE FROM listens; DELETE FROM artist_tracks; DELETE FROM artist_releases;
                DELETE FROM track_aliases; DELETE FROM release_aliases; DELETE FROM artist_aliases;
                DELETE FROM tracks; DELETE FROM releases; DELETE FROM artists;
            """)
        s.restore.execute(incoming,self.home,stream,i.checksum(stream),i.checksum(source),4,0,reconcile=True)
        r.store(bundle/p.INDEX, dict(files=p.inventory(bundle)))
        baseline = self.home/c.WORK/"baseline"
        baseline.mkdir(parents=True)
        old = baseline/"koito.db"
        shutil.copyfile(tools/"tagged.db", old)
        with closing(sqlite3.connect(old)) as db:
            db.executescript("""
                INSERT INTO api_keys(id,key,user_id,created_at,label) VALUES(3,'PRIVATEKEY',1,1,'test');
                INSERT INTO sessions VALUES('PRIVATESESSION',1,1,1,0);
                INSERT INTO wrapped_editions VALUES('PRIVATE',1,'NAME',1,'{}',x'0102');
            """)
        prod = "sha256:"+"a"*64
        old.chmod(0o400)
        r.store(baseline/"verified.json", dict(sha256=i.checksum(old), schema=20, image=prod))
        migrated = baseline.parent/"control/migrated"
        previous = baseline.parent/"rehearsal/reconciled-fixture"
        for folder in (migrated, previous):
            folder.mkdir(parents=True)
        r.store(migrated/"verified.json",dict(source=s.d.SOURCE, baseline=i.checksum(old), sha256="prior"))
        r.store(previous/"verified.json",dict(source=s.d.SOURCE, restore_source=s.restore.RESTORE_SOURCE,
                                              control="prior",stream=i.checksum(stream)))
        with self.assertRaises(s.d.Stop):
            s.accepted_stream(baseline.parent, dict(sha256=i.checksum(old)), "changed")
        def snapshot(path):
            shutil.copyfile(old, path)
            with closing(sqlite3.connect(path)) as db:
                db.executescript("INSERT INTO listens(track_id,user_id,listened_at) VALUES(3,1,12345)")
            return dict(sha256=i.checksum(path), schema=20, image=prod)
        # Only the owner recovery envelope, remote source and live host are substituted.
        log = io.StringIO()
        with patch.object(s.snapshot, "transfer", side_effect=snapshot) as get, patch.object(p,"verify",return_value=True), \
                patch.object(s, "send") as send, patch("builtins.input",side_effect=["OWNER ONLY","COMBINE","","STAGE COPY"]), \
                patch.object(pi,"locked_window"), patch.object(shutil,"disk_usage") as disk, redirect_stdout(log):
            disk.return_value.free = 40<<30
            s.run(self.home,bundle)
            send.assert_not_called()
            with patch.object(s.restore, "execute", side_effect=AssertionError("repeated restore")):
                s.run(self.home,bundle)
            get.assert_called_once()
            send.assert_called_once()
        self.assertNotRegex(log.getvalue(), "PRIVATE|Artist|157783|Song")
        path, receipt = send.call_args.args
        self.assertNotIn(b"PRIVATEKEY",path.read_bytes())
        self.assertNotIn(b"PRIVATESESSION",path.read_bytes())
        with p.immutable(path) as db:
            self.assertEqual(pi.hybrid(db)["spotify"],(4,4,120000))
            self.assertEqual(db.execute("SELECT count(*) FROM listens").fetchone()[0],8)
            self.assertEqual(db.execute("SELECT count(*) FROM tracks").fetchone()[0],4)
        self.receive(path, receipt, tools)

    def receive(self, path, receipt, tools):
        # Real pipes with generated image metadata. The child cannot invoke SSH or Docker.
        helper = """
import json, os, sys
from pathlib import Path
from unittest.mock import Mock
sys.path.insert(0,sys.argv[1])
import staging_rehearsal as r
os.umask(0o077)
srv=Path(sys.argv[2])
work=srv/'isolated'
work.mkdir()
prior=srv/r.ROLLBACK_WORK
prior.mkdir()
r.write(prior/'rollback-verified.json',r.rollback_proof('old'))
obj=dict(Id=r.NEW_CONFIG,RepoDigests=[r.NEW_IMAGE],Os='linux',Architecture='arm64',
         Config={'Labels':{'org.opencontainers.image.revision':r.NEW_REV,
                          'org.opencontainers.image.version':'ci-arm64-'+r.NEW_REV[:12]}})
base={r.inv.RC:{'Image':'old'},r.inv.PROD:{'Image':'sha256:'+'a'*64}}
r.inv.docker=Mock(side_effect=['',json.dumps([obj])])
r.current=Mock(return_value=base)
r.source=Mock(return_value=('root',set()))
r.check_space=Mock()
r.locked_window=Mock()
r.boot=Mock()
r.combined_copy(work,work.stat().st_dev,base,'root',set(),lambda:None)
r.boot.assert_called_once()
assert r.boot.call_args.kwargs['combined']
print('PASS · combined copy verified and stopped. No service switched.')
"""
        with subprocess.Popen([sys.executable,"-I","-S","-B","-u","-c",helper, str(Path(pi.__file__).parent),
                               self.home],stdin=subprocess.PIPE,stdout=subprocess.PIPE) as proc:
            s.exchange(proc,path,receipt)
        target = self.home/"isolated/data/koito.db"
        self.assertEqual(i.checksum(target),receipt["sha256"])
        self.boot(target, tools)
        self.assertEqual(pi.check_combined(target,lambda:None,final=True),receipt["history"])
        with closing(sqlite3.connect(target)) as db:
            db.executescript("UPDATE wrapped_editions SET payload=x'99'")
        self.assertNotEqual(pi.check_combined(target,lambda:None,final=True),receipt["history"])

    def boot(self, path, tools):
        import rehearse as api
        server = api.Server(path.parent.parent)
        with socket.socket() as sock:
            sock.bind(("127.0.0.1",0))
            server.port = sock.getsockname()[1]
        server.cookie = None
        env = dict(pi.settings(True), HOME=str(server.path), KOITO_CONFIG_DIR=str(path.parent),
                   KOITO_LISTEN_PORT=str(server.port),TMPDIR=str(server.scratch),SQLITE_TMPDIR=str(server.scratch))
        server.proc = subprocess.Popen([tools/"koito"],env=env,cwd=tools,stdout=subprocess.DEVNULL,
                                       stderr=subprocess.DEVNULL,stdin=subprocess.DEVNULL)
        try:
            def healthy():
                try:
                    return server.call(api.WEB+"/health",raw=True) is not None
                except OSError:
                    return False
            api.poll(healthy)
            server.premiere_status()
            server.call(api.WEB+"/artist/invalid",status=401,raw=True)
        finally:
            server.close()
        self.assertEqual(server.proc.returncode,0)


if __name__ == "__main__":
    unittest.main()
