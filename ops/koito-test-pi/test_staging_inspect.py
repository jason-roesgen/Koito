"""Synthetic mounts and mock Docker only. Never invoke the SSH launcher."""
from contextlib import redirect_stdout
import io
import json
from pathlib import Path
import shlex
import sys
import tempfile
from types import SimpleNamespace
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import staging_inspect as s


class Inspection(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name)
        self.proc = self.root / "proc"
        self.items = {}
        for i, name in enumerate(s.NAMES):
            source = self.root / ("private-secret-" + name)
            source.mkdir()
            db = source / "koito.db"
            db.touch()
            pid = i+1 if name != s.OLD else 0
            if pid:
                tree = self.proc / str(pid)
                (tree / "root/etc").mkdir(parents=True)
                (tree / "root/etc/koito").symlink_to(source)
                (tree / "fd").mkdir()
                (tree / "fd/4").symlink_to(db)
                (source / "koito.db-wal").touch()
            bindings = {"4110/tcp": [dict(HostIp="127.0.0.1", HostPort=str(4110+i))]}
            self.items[name] = dict(Name="/"+name, Id=name, Image="sha256:"+"a"*64, RestartCount=0,
                Config=dict(Env=["KOITO_SUBSONIC_PARAMS=private-secret", "KOITO_SUBSONIC_URL=private-secret"],
                            Image="ghcr.io/jason-roesgen/koito:jr-v0.5.0-rc.1", Labels=None),
                HostConfig=dict(PortBindings=bindings, NetworkMode="bridge", Privileged=False,
                                AutoRemove=False, ReadonlyRootfs=False, RestartPolicy={"Name": "no"}),
                State=dict(Pid=pid, StartedAt="hidden", Status="running" if pid else "exited"),
                NetworkSettings=dict(Ports=bindings if pid else None, Networks={"private-secret-net": {}}),
                Mounts=[dict(Type="bind", RW=True, Source=str(source), Destination="/etc/koito")])
        self.rc = self.items[s.RC]
        self.db = Path(self.rc["Mounts"][0]["Source"]) / "koito.db"
        fake = patch.object(s, "fs", return_value={"filesystem": "ext4"})
        fake.start()
        self.addCleanup(fake.stop)

    def test_mount_proof_and_absent_sidecar(self):
        details, identities = s.database(self.rc, {}, self.proc)
        self.assertTrue(details["open_fd"])
        self.assertEqual(len(identities), 2)
        (self.proc/"2/fd/4").unlink()
        self.assertFalse(s.database(self.rc, {}, self.proc)[0]["open_fd"])
        with self.assertRaises(ValueError):
            s.database(self.rc, {"KOITO_CONFIG_DIR_FILE": "secret"}, self.proc)
        (self.db.parent/"koito.db-shm").symlink_to(self.db)
        with self.assertRaises(ValueError):
            s.database(self.rc, {}, self.proc)

    def test_ssd_and_tmpfs_report(self):
        files = {"/proc/device-tree/model": "Raspberry Pi 4 Model B Rev 1.2\0",
                 "/proc/meminfo": "MemTotal: 4000000 kB", "/sys/block/sda/device/model": "SanDisk",
                 "/sys/block/sda/size": "234375000", "/sys/block/sda/queue/rotational": "0"}
        meta = SimpleNamespace(st_mode=0o40755, st_uid=0, st_dev=9, st_rdev=9)

        class FixturePath(type(Path())):
            def read_text(self):
                return files[str(self)]

            def exists(self):
                return True

            def is_file(self):
                return str(self) in files

            def resolve(self, strict):
                return self

            def lstat(self):
                return meta

            def stat(self, **kw):
                return meta

        out = io.StringIO()
        with patch.object(s, "Path", FixturePath), patch.object(s.platform, "machine", return_value="aarch64"), \
                patch.object(s.platform, "freedesktop_os_release", return_value={"ID": "debian"}), \
                patch.object(s.os, "statvfs", return_value=SimpleNamespace(f_flag=0)), \
                patch.object(s, "fs", side_effect=[dict(device="/dev/sda2", filesystem="ext4"),
                                                   dict(device="folder2ram", filesystem="tmpfs")]), \
                patch.object(s, "docker", side_effect=["5.6.0", "29.9.1 aarch64 overlay2"]), \
                patch.object(s, "pressure", side_effect=[(1500, 3, 5), (1400, 5, 5)]), \
                patch.object(s.time, "sleep"), redirect_stdout(out):
            s.host()
        for field in ('"srv_expected_mount": true', '"filesystem": "tmpfs"', '"swap_out_pages": 0',
                      '"swap_in_pages": 2', '"available_MiB": 1400', '"driver": "overlay2"'):
            self.assertIn(field, out.getvalue())

    def test_bind_alias_and_hard_link(self):
        self.assertTrue(s.intersects(self.root, self.db.parent))
        old = self.items[s.OLD]
        other = Path(old["Mounts"][0]["Source"]) / "koito.db"
        self.assertFalse(s.intersects(self.db.parent, other.parent))
        other.unlink()
        other.hardlink_to(self.db)
        self.assertTrue(s.database(self.rc, {}, self.proc)[1] & s.database(old, {}, self.proc)[1])

    def test_private_report(self):
        def docker(*args):
            if args[:2] == ("ps", "-a"):
                return "\n".join(s.NAMES)
            if args[:2] == ("ps", "--filter"):
                return "arr-gluetun"
            if args == ("container", "inspect", *s.NAMES):
                return json.dumps(list(self.items.values()))
            if args == ("image", "inspect", self.rc["Image"]):
                return json.dumps([dict(Id=self.rc["Image"], Config={"Labels": None},
                                        Os="linux", Architecture="arm64")])
            self.fail(args)
        log = io.StringIO()
        database = s.database
        with patch.object(s, "docker", docker), patch.object(s, "health", return_value=200), \
                patch.object(s, "database", lambda o, e: database(o, e, self.proc)), redirect_stdout(log):
            s.survey()
        out = log.getvalue()
        self.assertNotIn("private-secret", out)
        self.assertNotIn(str(self.root), out)
        for word in ('"manager": "unconfirmed"', '"docker_health": "absent"', '"shared_network": true',
                     '"gluetun_unhealthy": true', '"state": "exited"', '"shared_database_inode": false'):
            self.assertIn(word, out)

    def test_changed_network_and_unknown_binding(self):
        before = s.stamp(self.items)
        self.rc["NetworkSettings"]["Ports"] = None
        self.assertNotEqual(before, s.stamp(self.items))
        with patch.object(s.http.client, "HTTPConnection") as connection:
            self.assertEqual(s.health([("4110/tcp", "other", "4111")], 4111), "unverified binding")
            connection.assert_not_called()

    def test_one_inline_command_without_execution(self):
        with patch.object(s.sys, "argv", ["inspection"]), patch.object(s.sys.stdin, "isatty", return_value=True), \
                patch.object(s.sys.stdout, "isatty", return_value=True), \
                patch.object(s.subprocess, "call", return_value=0) as call, self.assertRaises(SystemExit):
            s.main()
        call.assert_called_once()
        cmd, = call.call_args.args
        self.assertEqual(cmd[-2], "pi4@192.168.178.24")
        self.assertIn("StrictHostKeyChecking=yes", cmd)
        self.assertEqual(shlex.split(cmd[-1].split("exec sudo -- ", 1)[1]),
                         ["/usr/bin/python3", "-I", "-S", "-B", "-c", Path(s.__file__).read_text(), "--remote"])


if __name__ == "__main__":
    unittest.main()
