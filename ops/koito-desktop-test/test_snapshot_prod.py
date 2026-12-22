"""Synthetic only. No SSH, sudo, Docker, real home or service access."""
from contextlib import closing, redirect_stdout
import hashlib
import io
import json
import os
from pathlib import Path
import shlex
import sqlite3
import stat
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import Mock, patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import snapshot_prod as client
import snapshot_source as source

IMAGE = "sha256:" + "1" * 64


class Snapshot(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.srv = self.home / "srv"
        self.srv.mkdir()
        self.path = self.home / "live" / "koito.db"
        self.path.parent.mkdir()
        self.target = self.home / "synthetic.db"
        self.writer = sqlite3.connect(self.path)
        self.addCleanup(self.writer.close)
        self.writer.executescript("""
            PRAGMA journal_mode=WAL;
            PRAGMA wal_autocheckpoint=0;
            CREATE TABLE users(id INTEGER PRIMARY KEY);
            CREATE TABLE tracks(id INTEGER PRIMARY KEY);
            CREATE TABLE listens(track_id REFERENCES tracks, listened_at, user_id REFERENCES users);
            CREATE TABLE goose_db_version(id,version_id,is_applied);
            INSERT INTO goose_db_version VALUES(1,12,1);
            INSERT INTO users VALUES(1);
            INSERT INTO tracks VALUES(1);
            CREATE TABLE padding(payload);
            INSERT INTO padding VALUES(zeroblob(1100000));
            PRAGMA wal_checkpoint(TRUNCATE);
            INSERT INTO listens VALUES(1,1,1);
        """)
        space = patch.object(source.shutil, "disk_usage", return_value=SimpleNamespace(free=25*1024**3))
        self.space = space.start()
        self.addCleanup(space.stop)

    def synthetic_snapshot(self, out):
        with patch.object(source, "ssd", return_value=(self.srv, self.srv.stat().st_dev)):
            source.snapshot(out)

    def test_live_writer_and_wal(self):
        with closing(source.reader(self.path, standalone=True)) as frozen:
            self.assertIsNone(frozen.execute("SELECT 1 FROM listens").fetchone())
        with closing(source.reader(self.path)) as db:
            with self.assertRaises(sqlite3.OperationalError):
                db.execute("DELETE FROM listens")
        def commit_between_steps(_):
            if not self.writer.in_transaction and not inserted:
                self.writer.execute("INSERT INTO listens VALUES(1,2,1)")
                self.writer.commit()
                inserted.append(True)
        inserted = []
        with patch.object(source.time, "sleep", commit_between_steps):
            source.backup(self.path, self.target)
        self.assertTrue(inserted)
        with closing(source.reader(self.target, standalone=True)) as db:
            self.assertEqual(db.execute("SELECT listened_at FROM listens ORDER BY 1").fetchall(),
                             [(1,), (2,)])
        self.assertEqual(self.writer.execute("PRAGMA journal_mode").fetchone(), ("wal",))
        self.assertFalse(list(self.home.glob("synthetic.db-*")))

    def test_source_gates(self):
        self.writer.execute("INSERT INTO users VALUES(2)")
        self.writer.commit()
        with self.assertRaises(ValueError):
            source.backup(self.path, self.target)
        self.assertFalse(self.target.exists())
        self.writer.executescript("DELETE FROM users WHERE id=2; INSERT INTO listens VALUES(2,2,1);")
        with self.assertRaises(ValueError):
            source.backup(self.path, self.target)

    def test_live_container_and_mount(self):
        proc = self.home / "proc"
        (proc / "5/root/etc").mkdir(parents=True)
        (proc / "5/root/etc/koito").symlink_to(self.path.parent)
        (proc / "5/fd").mkdir()
        fd = proc / "5/fd/3"
        fd.symlink_to(self.path)
        info = dict(Name="/koito", Image=IMAGE, Id="fake", Config=dict(Env=[]),
                    State=dict(Pid=5, Status="running", StartedAt="synthetic"),
                    Mounts=[dict(Type="volume", Source=str(self.path.parent), Destination="/etc/koito")])
        self.assertEqual(source.locate(info, proc)[0], self.path)
        for change in (dict(Name="/koito-rc"), dict(Mounts=[]), dict(State=dict(Status="paused")),
                       dict(Config=dict(Env=["KOITO_DATABASE_URL=unsupported"]))):
            with self.assertRaises(ValueError):
                source.locate(info | change, proc)
        fd.unlink()
        with self.assertRaises(ValueError):
            source.locate(info, proc)

    def frame(self):
        source.backup(self.path, self.target)
        stream = io.BytesIO()
        with self.target.open("rb") as incoming:
            source.send(incoming, IMAGE, stream)
        return stream.getvalue()

    def test_recheck_and_cleanup(self):
        active = (self.path, "original", IMAGE)
        out = io.BytesIO()
        with patch.object(source, "production", side_effect=[active, (self.path, "new", IMAGE)]):
            with self.assertRaises(ValueError):
                self.synthetic_snapshot(out)
        self.assertFalse(out.getvalue())
        self.assertFalse(list(self.srv.iterdir()))
        with patch.object(source, "production", return_value=active):
            self.synthetic_snapshot(out)
        self.assertFalse(list(self.srv.iterdir()))
        self.run_transfer(out.getvalue())
        baseline = self.home / ".koito-jr-reconciliation/baseline"
        self.addCleanup(baseline.chmod, 0o700)
        self.assertEqual(source.verify(baseline / "koito.db"), 12)

    def test_ssd_mount_and_parent(self):
        dev = os.makedev(8, 2)
        device = SimpleNamespace(st_mode=stat.S_IFBLK, st_rdev=dev)
        parent = SimpleNamespace(st_mode=stat.S_IFDIR | 0o755, st_uid=0, st_dev=dev)
        root = "1 0 8:2 / / rw,relatime shared:1 - ext4 /dev/root rw"
        srv = "2 1 8:2 / /srv rw - ext4 /dev/sda2 rw"
        source.check_volume(parent, device, [root])
        source.check_volume(parent, device, [root, srv])
        for mount in (srv.replace("ext4", "tmpfs"), srv.replace("8:2", "8:3"),
                      srv.replace("/ /srv", "/existing /srv"), srv.replace("rw", "ro")):
            with self.assertRaises(source.StorageError):
                source.check_volume(parent, device, [root, mount])
        for change in (dict(st_uid=1), dict(st_mode=stat.S_IFDIR | 0o775),
                       dict(st_mode=stat.S_IFLNK | 0o777), dict(st_dev=os.makedev(8, 3))):
            with self.assertRaises(source.StorageError):
                source.check_volume(SimpleNamespace(**(vars(parent) | change)), device, [root])

    def test_ssd_entry_point(self):
        srv, device = Mock(), Mock()
        srv.resolve.return_value = srv
        dev = os.makedev(8, 2)
        srv.lstat.return_value = SimpleNamespace(st_mode=stat.S_IFDIR | 0o755, st_uid=0, st_dev=dev)
        device.stat.return_value = SimpleNamespace(st_mode=stat.S_IFBLK, st_rdev=dev)
        mounts = "1 0 8:2 / / rw - ext4 /dev/root rw\n"
        with patch.object(source, "Path", side_effect={"/srv": srv, "/dev/sda2": device}.__getitem__), \
                patch.object(source.os, "geteuid", return_value=0) as uid, \
                patch.object(source.os, "statvfs", return_value=SimpleNamespace(f_flag=0)) as flags, \
                patch("builtins.open", side_effect=lambda *a, **k: io.StringIO(mounts)):
            self.assertEqual(source.ssd(), (srv, dev))
            flags.return_value.f_flag = os.ST_RDONLY
            with self.assertRaises(source.StorageError):
                source.ssd()
            flags.return_value.f_flag = 0
            srv.resolve.return_value = device
            with self.assertRaises(source.StorageError):
                source.ssd()
            srv.resolve.return_value = srv
            uid.return_value = 1000
            with self.assertRaises(source.StorageError):
                source.ssd()

    def test_private_modes_and_interruption(self):
        seen = set()
        def interrupt(path):
            self.assertEqual(path.parent.parent, self.srv)
            self.assertEqual(path.parent.stat().st_mode & 0o7777, 0o700)
            self.assertEqual(path.stat().st_mode & 0o7777, 0o600)
            self.assertEqual(path.stat().st_uid, os.geteuid())
            self.assertEqual(path.parent.stat().st_uid, os.geteuid())
            seen.add(path.parent)
            source.cancelled()
        with patch.object(source, "production", return_value=(self.path, IMAGE)), \
                patch.object(source, "verify", side_effect=interrupt):
            for _ in range(2):
                with self.assertRaises(InterruptedError):
                    self.synthetic_snapshot(io.BytesIO())
                self.assertFalse(list(self.srv.iterdir()))
        self.assertEqual(len(seen), 2)

    def test_storage_and_location_guards(self):
        with patch.object(source, "production", return_value=(self.srv / "koito.db", IMAGE)):
            with self.assertRaises(source.StorageError):
                self.synthetic_snapshot(io.BytesIO())
        with patch.object(source, "production", return_value=(self.path, IMAGE)):
            for space in ([source.RESERVE+1], [25*1024**3, source.RESERVE]):
                self.space.side_effect = [SimpleNamespace(free=n) for n in space]
                with self.assertRaises(source.StorageError):
                    self.synthetic_snapshot(io.BytesIO())
                self.assertFalse(list(self.srv.iterdir()))

    def run_transfer(self, data, status=0):
        proc = Mock(stdout=io.BytesIO(data), stdin=io.BytesIO())
        proc.wait.return_value = status
        log = io.StringIO()
        with patch.object(client.subprocess, "Popen") as popen, redirect_stdout(log), \
                patch.object(client.getpass, "getpass", return_value="synthetic-secret"):
            popen.return_value.__enter__.return_value = proc
            client.prepare(self.home)
        self.assertNotIn("synthetic", log.getvalue())
        self.assertNotIn(IMAGE, log.getvalue())

    def test_private_receipt_and_no_overwrite(self):
        frame = self.frame()
        self.run_transfer(client.PROMPT + frame)
        root = self.home / ".koito-jr-reconciliation"
        for name in ("control", "rehearsal", "scratch"):
            self.assertFalse(list((root / name).iterdir()))
        baseline = root / "baseline"
        self.addCleanup(baseline.chmod, 0o700)
        self.assertEqual(root.stat().st_mode & 0o777, 0o700)
        self.assertEqual((baseline / "koito.db").stat().st_mode & 0o777, 0o400)
        self.assertEqual(json.loads((baseline / "verified.json").read_text()),
                         dict(image=IMAGE, schema=12, sha256=hashlib.sha256(self.target.read_bytes()).hexdigest()))
        with self.assertRaises(ValueError):
            self.run_transfer(frame)

    def test_failed_transfers(self):
        frame = self.frame()
        for body, status in [(frame[:-100], 0), (frame[:-65]+b"x"*64+b"\n", 0),
                             (frame, 1), (frame+b"x", 0), (b"private error\n", 0)]:
            with self.assertRaises(ValueError):
                self.run_transfer(body, status)
            self.assertFalse((self.home / ".koito-jr-reconciliation").exists())
            self.assertFalse(list(self.home.glob(".koito-incoming-*")))
        self.space.return_value = SimpleNamespace(free=client.RESERVE+1)
        with self.assertRaises(ValueError):
            self.run_transfer(frame)

    def test_command_only(self):
        args = client.command()
        self.assertEqual(args[-2], "pi4@192.168.178.24")
        self.assertIn("StrictHostKeyChecking=yes", args)
        self.assertIn("-T", args)
        remote = shlex.split(args[-1])
        self.assertEqual(remote[3], client.PROMPT.decode())
        self.assertEqual(remote[-2], Path(source.__file__).read_text())

    def test_private_diagnostics(self):
        for error, code in ((source.StorageError(), source.STORAGE), (OSError(), source.STORAGE),
                            (ValueError(), source.VERIFICATION), (InterruptedError(), source.INTERRUPTED)):
            self.assertEqual(source.failure_code(error), code)
            with self.assertRaises(client.Refused) as refused:
                self.run_transfer(b"", code)
            self.assertEqual(str(refused.exception), client.REMOTE[code])
        for output, code in ((b"", 255), (client.PROMPT+b"private error\n", 1)):
            with self.assertRaises(client.Refused) as refused:
                self.run_transfer(output, code)
            self.assertEqual(str(refused.exception), client.AUTH)
        frame = self.frame()
        with self.assertRaisesRegex(client.Refused, "checksum"):
            self.run_transfer(frame[:-65]+b"x"*64+b"\n")
        with patch.object(source, "verify", side_effect=sqlite3.DatabaseError("private")):
            with self.assertRaisesRegex(client.Refused, "SQLite") as refused:
                self.run_transfer(frame)
            self.assertNotIn("private", str(refused.exception))
        self.space.return_value = SimpleNamespace(free=client.RESERVE)
        with self.assertRaisesRegex(client.Refused, "Desktop storage"):
            self.run_transfer(frame)


if __name__ == "__main__":
    unittest.main()
