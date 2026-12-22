"""Private temporary synthetic data only. No SSH, Docker, Pi or owner inputs."""
import base64
import contextlib
import hashlib
import http.client as client
import socket
import io
import json
import os
from pathlib import Path
import shlex
import sqlite3
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zlib

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import staging_rehearsal as r


def migrate(db, start, end):
    for n in range(start, end+1):
        script, = (HERE.parents[1]/"db/migrations_sqlite").glob(f"{n:03}_*.sql")
        db.executescript(script.read_text().split("-- +goose Down")[0])
        db.execute("INSERT INTO goose_db_version(version_id,is_applied) VALUES(?,1)", (n,))
    db.commit()


def boot_fixture(data, new, *args):
    with r.closing(sqlite3.connect(data/r.DB)) as db:
        if r.version(db) != 4:
            raise AssertionError("wrong pre-boot database")
        if new:
            migrate(db, 5, 20)


class Rehearsal(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.work = Path(tmp.name)
        self.src = self.work/"live"
        self.src.mkdir()
        (self.src/"import").mkdir()
        (self.src/"-private config").write_bytes(b"fixture")
        self.live = sqlite3.connect(self.src/r.DB)
        self.addCleanup(self.live.close)
        self.live.executescript("""PRAGMA journal_mode=WAL;
            PRAGMA wal_autocheckpoint=0;
            CREATE TABLE goose_db_version(id INTEGER PRIMARY KEY, version_id INTEGER, is_applied INTEGER);
        """)
        migrate(self.live, 1, 4)
        self.live.execute("PRAGMA wal_checkpoint(TRUNCATE)")
        self.live.executescript("""
            INSERT INTO users VALUES(17,'PRIVATE','admin',zeroblob(4));
            INSERT INTO api_keys VALUES(1,'PRIVATE',17,12,'PRIVATE');
            INSERT INTO wrapped_editions VALUES('PRIVATE',17,'PRIVATE',1,'{}',x'0102');
            INSERT INTO artists(id) VALUES(10);
            INSERT INTO artist_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO releases(id) VALUES(10);
            INSERT INTO release_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO artist_releases VALUES(10,10,1);
            INSERT INTO tracks(id,release_id) VALUES(10,10);
            INSERT INTO track_aliases VALUES(10,'PRIVATE','test',1);
            INSERT INTO artist_tracks VALUES(10,10,1);
            INSERT INTO listens(rowid,track_id,listened_at,user_id,client) VALUES(77,10,1,17,'PRIVATE');
        """)
        self.bundle = self.work/"backup"
        self.bundle.mkdir()
        self.original = self.bundle/r.DB

    def snapshot(self):
        self.assertGreater((self.src/"koito.db-wal").stat().st_size, 0)
        r.online(self.src/r.DB, self.original, lambda: None)
        files = r.inventory(self.src)
        self.assertTrue(set(files).isdisjoint(r.SQLITE))
        r.pack(self.src, self.bundle/"files.tar", files)
        r.write(self.bundle/"metadata.json", dict(db_owner=r.attrs(self.src/r.DB)))
        (self.bundle/"rc1.tar").write_bytes(b"fixture")
        receipt = r.seal(self.bundle)
        r.verify(self.bundle, receipt)
        return files, receipt

    def test_wal_restore_upgrade_rollback(self):
        files, receipt = self.snapshot()
        self.live.execute("INSERT INTO listens VALUES(10,2,17,'PRIVATE')")
        self.live.commit()
        first = r.extract(self.bundle, self.work/"upgrade", files)
        boot_fixture(first, True)
        r.check_db(first/r.DB, 20, self.original)
        second = r.extract(self.bundle, self.work/"rollback", files)
        boot_fixture(second, False)
        r.check_db(second/r.DB, 4, self.original)
        self.assertFalse((first/r.DB).samefile(second/r.DB))
        self.assertEqual(self.live.execute("SELECT COUNT(*) FROM listens").fetchone(), (2,))
        self.assertEqual(r.version(self.live), 4)
        with r.closing(sqlite3.connect(first/r.DB)) as conn:
            self.assertEqual(conn.execute("SELECT event_id FROM listens").fetchall(), [(77,)])
        r.verify(self.bundle, receipt)

    def test_preservation_failures(self):
        files, receipt = self.snapshot()
        data = r.extract(self.bundle, self.work/"upgrade", files)
        boot_fixture(data, True)
        for sql in ("UPDATE wrapped_editions SET payload=x'99'", "UPDATE listens SET client='changed'",
                    "UPDATE users SET username='changed'", "DELETE FROM api_keys",
                    "UPDATE tracks SET duration=2", "DELETE FROM listens"):
            with self.subTest(sql=sql), r.closing(sqlite3.connect(data/r.DB)) as conn:
                conn.execute(sql)
                conn.commit()
                with self.assertRaises(ValueError):
                    r.check_db(data/r.DB, 20, self.original)
                (data/r.DB).unlink()
                (data/r.DB).write_bytes(self.original.read_bytes())
                boot_fixture(data, True)
        (self.bundle/"files.tar").write_bytes(b"damaged")
        with self.assertRaises(ValueError):
            r.verify(self.bundle, receipt)

    def test_files_and_no_overwrite(self):
        files, receipt = self.snapshot()
        with self.assertRaises(FileExistsError):
            r.online(self.src/r.DB, self.original, lambda: None)
        (self.src/"symlink").symlink_to(self.src/r.DB)
        with self.assertRaises(ValueError):
            r.inventory(self.src)
        r.verify(self.bundle, receipt)

    def test_guards(self):
        a = (1900, 0, 0, 100, 0, 200, 200, 5)
        b = (1800, 59, 0, 200, 1, 230, 230, 7)
        self.assertFalse(r.pressure(a, b))
        for i, bad in [(0, 800), (2, 1), (4, 30), (5, 2200), (6, 2200)]:
            changed = list(b)
            changed[i] = bad
            self.assertTrue(r.pressure(a, changed))
        state = dict(locked=True, timezone="Europe/Berlin", year=2026, unlock_at="2026-12-31T00:00:00+01:00")
        r.check_premiere(state)
        for change in (dict(locked=False), dict(timezone="UTC"), dict(unlock_at="2026-12-31T00:00:00Z")):
            with self.assertRaises(ValueError):
                r.check_premiere(state | change)

    def test_rc_image_bytes(self):
        sha = lambda data: "sha256:"+hashlib.sha256(data).hexdigest()
        layer = b"example synthetic layer"
        root = dict(diff_ids=[sha(layer)])
        config = json.dumps(dict(rootfs=root, os="linux", architecture="arm64")).encode()
        info = dict(Id=sha(config), RootFS=dict(Layers=root["diff_ids"]), RepoDigests=[r.RC_IMAGE],
                    Architecture="arm64", Os="linux", Config=dict(Labels={
                        "org.opencontainers.image.revision": r.RC_REV,
                        "org.opencontainers.image.version": "v0.5.0-rc.1"}))
        r.image(info, False)
        with self.assertRaises(ValueError):
            r.image(info, True)
        for data in (layer, b"tampered"):
            path = self.work/"test.tar"
            with tarfile.open(path, "w") as t:
                for k, v in (("config", config), ("layer", data),
                             ("manifest.json", b'[{"Config":"config","Layers":["layer"]}]')):
                    item = tarfile.TarInfo(k)
                    item.size = len(v)
                    t.addfile(item, io.BytesIO(v))
            if data == layer:
                r.verify_image_tar(path, info)
            else:
                with self.assertRaises(ValueError):
                    r.verify_image_tar(path, info)

    def test_plan_and_isolation(self):
        for new in (False, True):
            env = r.settings(new)
            self.assertEqual(env["KOITO_EXPERIMENTAL_SPOTIFY_IMPORT"], "false")
            self.assertEqual(env["KOITO_WRAPPED_PREMIERE_LOCK"], "true")
            self.assertFalse(any("SUBSONIC" in k for k in env))
            data, scratch = self.work/"data", self.work/"scratch"
            hc = dict(RestartPolicy={"Name": "no"}, Privileged=False, NetworkMode="none",
                      NanoCpus=2000000000, Memory=1 << 30, MemorySwap=1 << 30,
                      PortBindings=None)
            obj = dict(Id="id", Image=r.NEW_CONFIG if new else "old", HostConfig=hc, NetworkSettings={"Ports": {"4110/tcp": None}},
                       Config=dict(Labels={r.LABEL: "test"}, Env=[k+"="+v for k, v in env.items()]),
                       Mounts=[dict(Destination="/etc/koito", Source=str(data)),
                               dict(Destination="/scratch", Source=str(scratch))])
            with patch.object(r.inv, "docker", side_effect=lambda *args: json.dumps([obj])):
                args = ("id", "test", new, data, scratch, "old")
                r.inspect_copy(*args)
                for k, v in [("MemorySwap", 0), ("NetworkMode", "host"), ("NetworkMode", "bridge"), ("PublishAllPorts", True), ("PortBindings",
                             {"4110/tcp": [dict(HostIp="0.0.0.0")]})]:
                    with patch.dict(hc, {k: v}), self.assertRaises(ValueError):
                        r.inspect_copy(*args)
                with patch.dict(obj["NetworkSettings"], Ports={"4110/tcp": [{"HostIp": "127.0.0.1"}]}), self.assertRaises(ValueError):
                    r.inspect_copy(*args)
                obj["Config"]["Env"].append("KOITO_SUBSONIC_PARAMS=PRIVATE")
                with self.assertRaises(ValueError):
                    r.inspect_copy(*args)

    def test_probe_rejects_egress_before_http(self):
        for inode, names, routes in [(9, ["lo"], ""), (8, ["lo", "eth0"], ""),
                                     (8, ["lo"], "header\neth0 00000000"),
                                     (8, ["lo"], "00000000 eth0")]:
            with patch.object(sys, "argv", ["probe", "8", "candidate"]), \
                    patch.object(os, "stat") as stat, patch.object(socket, "if_nameindex", return_value=list(enumerate(names))), \
                    patch.object(Path, "read_text", return_value=routes), \
                    patch.object(client, "HTTPConnection") as http, self.assertRaises(SystemExit):
                stat.return_value.st_ino = inode
                exec(r.PROBE, {})
            http.assert_not_called()

    def test_probe_paths(self):
        for new in (False, True):
            with patch.object(sys, "argv", ["probe", "8", "candidate" if new else "rc1"]), \
                    patch.object(os, "stat") as stat, patch.object(socket, "if_nameindex", return_value=[(1, "lo")]), \
                    patch.object(Path, "read_text", return_value=""), patch.object(client, "HTTPConnection") as http, \
                    contextlib.redirect_stdout(io.StringIO()):
                stat.return_value.st_ino = 8
                response = http.return_value.getresponse.return_value
                response.status = 200
                response.read.return_value = b"{}"
                exec(r.PROBE, {})
            paths = ["health"] + (["wrapped/premiere", "artist/invalid"] if new else [])
            self.assertEqual([c.args for c in http.return_value.request.call_args_list],
                             [("GET", "/apis/web/v1/"+path) for path in paths])
            self.assertTrue(all(c.args == ("127.0.0.1", 4110) for c in http.call_args_list))

    def test_inline_payload_only(self):
        args = r.launcher()
        self.assertEqual(args[-2], "pi4@192.168.178.24")
        script = shlex.split(args[-1].split("exec sudo -- ", 1)[1])[-1]
        encoded = script.split("'")[1]
        source = zlib.decompress(base64.b64decode(encoded)).decode()
        self.assertTrue(source.endswith(Path(r.__file__).read_text()))
        ns = {"__name__": "synthetic_bundle"}
        with patch.dict(sys.modules):
            exec(compile(source, "<synthetic>", "exec"), ns)
            self.assertEqual(ns["NEW_CONFIG"], r.NEW_CONFIG)

    def test_isolated_boot_cleanup_on_health_failure(self):
        files, _ = self.snapshot()
        for new in (False, True):
            folder = self.work/str(new)
            data = r.extract(self.bundle, folder, files)
            calls = []
            def docker(*args):
                calls.append(args)
                if args[0] == "create":
                    label = args[args.index("--name")+1]
                    network = args[args.index("--network")+1]
                    self.assertEqual(network, "none")
                    self.assertNotIn("--publish", args)
                    self.assertIn("KOITO_BIND_ADDR=127.0.0.1", args)
                    self.assertTrue(all(str(self.src) not in v for v in args))
                    self.assertEqual(args[-1], r.NEW_IMAGE if new else "old_id")
                    obj.update(Id="new_id", Config={"Labels": {r.LABEL: label}},
                               State=dict(Running=False, Status="created", ExitCode=0, OOMKilled=False),
                               NetworkSettings=dict(Networks={network: {}}), RestartCount=0)
                    return "new_id"
                if args == ("start", "new_id"):
                    obj["State"].update(Running=True, Status="running")
                elif args == ("container", "inspect", "new_id"):
                    return json.dumps([obj])
                elif args != ("rm", "new_id"):
                    self.fail(args)

            def stop(args, **kw):
                self.assertEqual(args, [*r.inv.DOCKER, "stop", "--time=20", "new_id"])
                obj["State"].update(Running=False, Status="exited")

            obj = {}
            with patch.object(r.inv, "docker", docker), patch.object(r.os, "chown"), \
                    patch.object(r, "inspect_copy", return_value=obj), patch.object(r.subprocess, "run", stop), \
                    patch.object(r, "ready", side_effect=ValueError("synthetic")), self.assertRaises(ValueError):
                r.boot(data, new, "disposable", "old_id", lambda: None)
            self.assertEqual(calls[-1], ("rm", "new_id"))

    def test_missing_wal_and_stale_upgrade_rejected(self):
        files, _ = self.snapshot()
        data = r.extract(self.bundle, self.work/"upgrade", files)
        with self.assertRaises(FileNotFoundError):
            r.online(data/r.DB, self.work/"forbidden", lambda: None)
        boot_fixture(data, True)
        with patch.object(r.os, "chown"), patch.object(r.inv, "docker") as docker, self.assertRaises(ValueError):
            r.boot(data, False, "disposable", "old_id", lambda: None)
        docker.assert_not_called()


if __name__ == "__main__":
    unittest.main()
