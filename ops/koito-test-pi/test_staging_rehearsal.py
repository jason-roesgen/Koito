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
import shutil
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

    def image_fixture(self):
        record = dict(repository=r.RC_IMAGE.split("@")[0], manifest=r.RC_IMAGE.split("@")[1],
                      arm64_manifest="sha256:"+"1"*64, revision=r.RC_REV, config="sha256:"+"2"*64,
                      diff_ids=["sha256:"+"3"*64], archive_sha256="4"*64)
        old = dict(Id=record["config"], RootFS=dict(Layers=record["diff_ids"]), RepoDigests=[r.RC_IMAGE],
                   Architecture="arm64", Os="linux", Size=1, Config=dict(Labels={
                       "org.opencontainers.image.revision": r.RC_REV,
                       "org.opencontainers.image.version": "v0.5.0-rc.1"}))
        base = {r.inv.RC: dict(Image=old["Id"], HostConfig=dict(AutoRemove=False),
                               NetworkSettings=dict(Networks={}))}
        base[r.inv.RC].update(Name="/koito-rc", Id="staging", State={"Pid": 23, "StartedAt": "same"},
                              RestartCount=0, Mounts=[])
        return record, old, base

    def test_desktop_receipt_backup_upgrade_and_rollback(self):
        record, old, base = self.image_fixture()
        work = self.work/"run"
        work.mkdir()
        fixed = r.dt.datetime(2026, 1, 1, tzinfo=r.ZoneInfo("Europe/Berlin"))
        with patch.object(r.inv, "docker", return_value=json.dumps([old])) as docker, \
                patch.object(r, "source", return_value=(self.src, set())), patch.object(r, "current", return_value=base), \
                patch.object(r, "candidate"), patch.object(r, "boot", side_effect=boot_fixture) as boot, \
                patch.object(r.dt, "datetime", wraps=r.dt.datetime) as clock, patch.object(r.shutil, "disk_usage") as disk, \
                contextlib.redirect_stdout(io.StringIO()):
            clock.now.return_value = fixed
            disk.return_value.free = 20*1024*r.MIB
            for change in (dict(config="sha256:"+"5"*64), dict(diff_ids=["sha256:"+"6"*64])):
                with self.assertRaises(ValueError):
                    r.exercise(work, base, self.src, set(), lambda: None, record | change)
                self.assertEqual(list(work.iterdir()), [])
                boot.assert_not_called()
            r.exercise(work, base, self.src, set(), lambda: None, record)
            self.assertTrue(all(c.args == ("image", "inspect", old["Id"]) for c in docker.call_args_list))
        self.assertEqual([c.args[1] for c in boot.call_args_list], [True, False])
        self.assertEqual(boot.call_args.args[3], old["Id"])
        bundle = work/"backup"
        self.assertEqual({p.name for p in bundle.iterdir()}, {r.DB, "files.tar", "metadata.json", "sha256.json"})
        meta = json.loads((bundle/"metadata.json").read_text())
        self.assertEqual(meta["desktop_archive"], record)
        self.assertEqual(meta["image"], old)
        receipt = json.loads((work/"backup-verified.json").read_text())["inventory_sha256"]
        r.verify(bundle, receipt)
        meta["desktop_archive"]["archive_sha256"] = "0"*64
        (bundle/"metadata.json").write_text(json.dumps(meta))
        with self.assertRaises(ValueError):
            r.verify(bundle, receipt)

    def test_rollback_only(self):
        self.addCleanup(os.umask, os.umask(0o077))
        self.assertEqual(shlex.split(r.launcher("--rollback-only")[-1])[-1], "--rollback-only")
        record, old, base = self.image_fixture()
        work = self.work/r.ROLLBACK_WORK
        work.mkdir(mode=0o700)
        files, _ = self.snapshot()
        bundle = work/"backup"
        self.bundle.rename(bundle)
        bundle.chmod(0o700)
        meta = dict(image=old, container=base[r.inv.RC], files=files, desktop_archive=record,
                    db_owner=r.attrs(self.src/r.DB))
        (bundle/"metadata.json").write_text(json.dumps(meta))
        (bundle/"sha256.json").unlink()
        pin = r.seal(bundle)
        marker = work/"backup-verified.json"
        r.write(marker, {"inventory_sha256":pin})
        marker.chmod(0o600)
        for previous in ("upgrade", "rollback"):
            folder = work/previous/"data"
            folder.mkdir(parents=True)
            (folder/r.DB).write_bytes(b"untouched")
        original = {p:r.checksum(p) for p in work.rglob("*") if p.is_file()}
        def docker(*args):
            if args == ("image", "inspect", old["Id"]):
                return json.dumps([old])
            if args == ("ps", "-aq", "--filter", "label="+r.LABEL):
                return ""
            self.fail(args)
        with patch.object(r.inv, "docker", side_effect=docker), patch.object(r, "current", return_value=base), \
                patch.object(r, "source", return_value=(self.src, set())), patch.object(r.shutil, "disk_usage") as disk, \
                patch.object(r, "boot", side_effect=boot_fixture) as boot, patch.object(r, "backup") as backup, \
                patch.object(r, "candidate") as candidate, patch.object(r, "ROLLBACK_ARCHIVE", record["archive_sha256"]), \
                patch.object(r, "ROLLBACK_INVENTORY", pin), contextlib.redirect_stdout(io.StringIO()) as log:
            disk.return_value.free = 20*1024*r.MIB
            def run():
                return r.rollback_only(work, work.stat().st_dev, base, self.src, set(), lambda: None)
            for attr in ("ROLLBACK_INVENTORY", "ROLLBACK_ARCHIVE"):
                with patch.object(r, attr, "f"*64), self.assertRaises(ValueError):
                    run()
            with patch.dict(base[r.inv.RC], RestartCount=1), self.assertRaises(ValueError):
                run()
            with patch.object(r.inv, "docker", side_effect=[json.dumps([old]), "leftover"]), self.assertRaises(ValueError):
                run()
            boot.assert_not_called()
            self.assertFalse(list(work.glob("rc1-check-*")))
            proof = run()
            self.assertEqual(boot.call_count, 1)
            data, new, _, image_id, _ = boot.call_args.args
            self.assertFalse(new)
            self.assertEqual(image_id, old["Id"])
            self.assertTrue(data.parent.name.startswith("rc1-check-"))
            self.assertFalse((data/r.DB).samefile(bundle/r.DB))
            verified = work/"rollback-verified.json"
            r.write(verified, proof)
            verified.chmod(0o600)
            self.assertIsNone(run())
            (bundle/"files.tar").write_bytes(b"bad")
            with self.assertRaises(ValueError):
                run()
            self.assertEqual(boot.call_count, 1)
            candidate.assert_not_called()
            backup.assert_not_called()
        for path, digest in original.items():
            if path != bundle/"files.tar":
                self.assertEqual(r.checksum(path), digest)
        self.assertNotIn("PRIVATE", log.getvalue())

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
        with patch.object(r.shutil, "disk_usage") as disk:
            disk.return_value.free = r.snap.RESERVE
            with self.assertRaisesRegex(SystemExit, f"Available {r.snap.RESERVE} bytes"):
                r.check_space(self.work, r.snap.RESERVE)
            disk.return_value.free += 1
            r.check_space(self.work, r.snap.RESERVE)
        a = (1900, 0, 0, 100, 0, 200, 200, 5)
        b = (1800, 59, 0, 200, 1, 230, 230, 7)
        self.assertFalse(r.sample(a, b)["flags"])
        for i, bad in [(0, 800), (1, 513), (4, 30), (5, 2200), (6, 2200)]:
            changed = list(b)
            changed[i] = bad
            self.assertTrue(r.sample(a, changed)["flags"])
        state = dict(locked=True, timezone="Europe/Berlin", year=2026, unlock_at="2026-12-31T00:00:00+01:00")
        r.check_premiere(state)
        for change in (dict(locked=False), dict(timezone="UTC"), dict(unlock_at="2026-12-31T00:00:00Z")):
            with self.assertRaises(ValueError):
                r.check_premiere(state | change)

    def replay(self, *samples, transfer=False):
        watch = r.Watch(self.work, {})
        if transfer:
            watch.transfer = r.Transfer()
        prev = (1900, 0, 0, 0, 0, 0, 0, 0)
        with patch.object(r, "PAGE", 4096), patch.object(r.shutil, "disk_usage") as disk, \
                patch.object(Path, "read_text") as temp:
            for changes in samples:
                disk.return_value.free = changes.get("free", 10*1024*r.MIB)
                temp.return_value = str(changes.get("temp", 38000))
                seconds = changes.get("seconds", 2)
                elapsed = (0, changes.get("incoming", 0), changes.get("outgoing", 0),
                           changes.get("ticks", 200), changes.get("wait", 0),
                           changes.get("sda", 0), changes.get("sdb", 0), seconds)
                now = tuple(x+y for x, y in zip(prev, elapsed))
                now = (changes.get("ram", 1900), *now[1:])
                watch.record(prev, now, entry=changes.get("entry", False))
                if watch.reason:
                    break
                prev = now
        return watch

    def test_combined_transfer_pressure(self):
        def replay(*samples):
            with contextlib.redirect_stdout(io.StringIO()):
                return self.replay(*samples, transfer=True)

        # The two preceding intervals are synthetic, chosen to reproduce the
        # reported rolling mean over six seconds, not historical measurements.
        burst = dict(ram=2162, outgoing=1203, incoming=1, sda=179, seconds=2.004,
                     wait=128, ticks=10000, temp=38946)
        rows = [dict(outgoing=574, seconds=1.998), dict(outgoing=571, seconds=1.998), burst]
        self.assertIn("swap-out burst", self.replay(*rows).reason)
        self.assertEqual(r.Transfer().rate, 2*r.MIB)
        watch = replay(*rows)
        row = watch.history[-1]
        self.assertEqual((row["window_out_MiB_s"], row["corroborating_intervals"], row["sda_busy_pct"],
                          row["iowait_pct"], row["cpu_C"]), (1.5286, 0, 8.93, 1.28, 38.946))
        self.assertIsNone(watch.reason)
        self.assertTrue(row["transfer_paused"])
        self.assertEqual(watch.transfer.pauses, 1)
        self.assertIsNotNone(replay(*rows, {}, {}).transfer.paused_at)
        recovered = replay(*rows, {}, {}, {})
        self.assertIsNone(recovered.reason)
        self.assertIsNone(recovered.transfer.paused_at)
        self.assertEqual(recovered.transfer.rate, r.MIB)
        self.assertEqual(replay(*rows, *[{}]*15).transfer.rate, 2*r.MIB)
        self.assertIsNotNone(replay(*[dict(outgoing=600)]*3).transfer.paused_at)
        self.assertIn("persistent", replay(*[dict(outgoing=600)]*6).reason)
        self.assertIn("corroborat", replay(*rows, dict(incoming=600, outgoing=400)).reason)
        self.assertIn("burst", replay(burst | dict(ram=1150)).reason)
        self.assertIn("burst", replay(burst | dict(incoming=900)).reason)
        self.assertIn("burst", replay(burst | dict(sda=1900)).reason)
        self.assertIn("limit", replay(*([burst, {}, {}, {}]*5)).reason)
        self.assertIn("30 seconds", replay(burst, *([dict(outgoing=180), {}]*8)).reason)
        for changes, cause in [({"ram":700}, "critical"), ({"free":0},"reserve"), ({"temp":75000},"thermal")]:
            self.assertIn(cause, replay(burst, changes).reason)
        for key, value in (("ram",900),("sda",1800),("wait",44),("incoming",600)):
            self.assertIsNotNone(replay(burst, *[{key:value}]*3).reason)

    def test_owner_intervals(self):
        rows = [(2.003, 1989, 35, 1.4, 59.31, 14.43),
                (2.242, 2006, 723, 7.31, 3.92, 1.25),
                (2.004, 2021, 208, 9.18, 0, 1.4)]
        samples = [dict(seconds=t, ram=ram, outgoing=pages, sda=ssd*t*10, sdb=hdd*t*10,
                        ticks=10000, wait=wait*100) for t, ram, pages, ssd, hdd, wait in rows]
        w = self.replay(*samples)
        self.assertIsNone(w.reason)
        self.assertEqual([(x["seconds"], x["available_MiB"], x["out_pages"], x["sda_busy_pct"],
                           x["sdb_busy_pct"], x["iowait_pct"]) for x in w.history], rows)
        last = w.history[-1]
        self.assertEqual(last["window_s"], 6.249)
        self.assertEqual(last["window_out_MiB_s"], round(966/256/6.249, 4))
        self.assertEqual(last["corroborating_intervals"], 0)
        self.assertTrue(all(not row["flags"] and not row["in_pages"] for row in w.history))

    def test_swap_windows(self):
        run = self.replay
        self.assertIsNone(run(*[dict(outgoing=1)]*12).reason)
        self.assertIsNone(run(*[dict(outgoing=512, seconds=4)]*3).reason)
        self.assertIsNone(run(*[dict(outgoing=600, seconds=1)]*5).reason)
        self.assertIn("high logical", run(*[dict(outgoing=512)]*3).reason)
        self.assertIn("high logical", run(*[dict(outgoing=600, seconds=1)]*6).reason)
        for signal in [dict(incoming=128), dict(ram=1200), dict(sdb=1800), dict(wait=50)]:
            w = run(dict(outgoing=128), *[dict(outgoing=128, **signal)]*2)
            self.assertIn("corroborating", w.reason)
        self.assertIsNone(run(dict(outgoing=850, incoming=250), dict(incoming=250), {}).reason)
        for flag, reason in [(dict(ram=1000), "ram"), (dict(incoming=513), "swap-in"),
                             (dict(sda=1750), "sda"), (dict(sdb=1750), "sdb"), (dict(wait=41), "iowait")]:
            self.assertIn(reason, run(*[flag]*3).reason)
        self.assertIn("thermal", run(dict(temp=75000)).reason)
        self.assertIn("SSD reserve", run(dict(free=1)).reason)
        self.assertIn("entry swap-out", run(dict(entry=True, outgoing=1)).reason)

    def test_swap_devices(self):
        proc = self.work/"swaps"
        proc.write_text("Filename Type Size Used Priority\n/dev/sda3 partition 4096 128 -2\n"
                        "/private/SECRET file 2048 0 5\n/dev/zram0 partition 4096 64 100\n")
        (self.work/"zram0").mkdir()
        (self.work/"zram0/backing_dev").write_text("none\n")
        devices = r.swap_devices(proc, self.work)
        self.assertEqual([x["device"] for x in devices], ["zram0", "swapfile", "sda3"])
        self.assertEqual([x["priority"] for x in devices], [100, 5, -2])
        self.assertFalse(devices[0]["backing_configured"])
        self.assertNotIn("SECRET", str(devices))
        proc.write_text("Filename Type Size Used Priority\n")
        self.assertEqual(r.swap_devices(proc, self.work), [])

    def test_pressure_evidence(self):
        run = self.replay
        self.assertIsNone(run(dict(incoming=59), dict(outgoing=1), {}, dict(outgoing=1)).reason)
        self.assertIn("swap-out burst", run(dict(outgoing=1024)).reason)
        stop = run(dict(ram=2087, outgoing=1053, ticks=10000, wait=2013, temp=41868))
        self.assertEqual(stop.reason, "swap-out burst")
        self.assertEqual(stop.history[-1]["flags"], ["iowait"])
        self.assertIn("critical RAM", run(dict(ram=767)).reason)
        w = run(dict(incoming=513), dict(sdb=1701), dict(wait=41))
        self.assertIn("mixed causes", w.reason)
        self.assertEqual([x["flags"] for x in w.history], [["swap-in"], ["sdb"], ["iowait"]])
        self.assertEqual(w.history[-1]["iowait_pct"], 20.5)
        self.assertEqual(w.history[0]["in_pages_s"], 256.5)
        w = run(*[{}]*10, dict(ram=1024, incoming=512, sda=1700, wait=40))
        self.assertEqual(len(w.history), 8)
        self.assertFalse(w.history[-1]["flags"])
        self.assertEqual(w.history[-1]["seconds"], 2)

    def test_service_failure_stops_even_when_quiet(self):
        watch = r.Watch(self.work, {})
        with patch.object(r, "counters", side_effect=[(1900, 0, 0, 0, 0, 0, 0, 0),
                                                     (1900, 0, 0, 200, 1, 0, 0, 2)]), \
                patch.object(watch.done, "wait", return_value=False), \
                patch.object(r.shutil, "disk_usage") as disk, patch.object(Path, "read_text", return_value="38000"), \
                patch.object(r, "current", side_effect=ValueError()) as health:
            disk.return_value.free = 10*1024*r.MIB
            watch.run()
            health.assert_called_once()
            self.assertIn("service health", watch.reason)
            with self.assertRaises(RuntimeError):
                watch.check()

    def test_rollback_route_gates_receipt_on_final_health_and_pressure(self):
        work = self.work/r.ROLLBACK_WORK
        work.mkdir(mode=0o700)
        receipt = work/"rollback-verified.json"
        with patch.object(r, "current", return_value={}) as current, patch.object(r, "source", return_value=(self.src, set())), \
                patch.object(r, "exercise") as full, patch.object(r, "rollback_only", return_value={"schema":4}) as only, \
                patch.object(r, "Watch") as watch, patch.object(r, "check_space"), patch.dict(os.environ), \
                patch.object(r.signal, "signal"), patch.object(r.signal, "alarm"), patch.object(r.os, "umask"), \
                patch.object(r.os, "geteuid", return_value=0), patch.object(r.snap, "check_private"), \
                patch.object(r.platform, "machine", return_value="aarch64"), patch.object(sys.stdin, "isatty", return_value=True), \
                patch.object(r.inv, "docker", return_value="aarch64 overlay2"), patch.object(sys, "argv", ["-c", "--rollback-only"]), \
                patch.object(r.snap, "ssd", return_value=(self.work, 1)), patch.object(Path, "read_text", return_value="Raspberry Pi 4 Model B"), \
                patch.object(r.shutil, "which", return_value=True), contextlib.redirect_stdout(io.StringIO()):
            watch.return_value.reason = "swap-out burst"
            with self.assertRaisesRegex(SystemExit, "swap-out burst"):
                r.remote()
            self.assertFalse(receipt.exists())
            watch.return_value.reason = None
            current.side_effect = [{}, ValueError()]
            with self.assertRaisesRegex(SystemExit, "health or lifecycle"):
                r.remote()
            self.assertFalse(receipt.exists())
            current.side_effect = None
            r.remote()
            self.assertEqual(only.call_args.args[0], work)
            full.assert_not_called()
        self.assertEqual(json.loads(receipt.read_text()), {"schema":4})

    def test_read_only_mode(self):
        self.assertEqual(shlex.split(r.launcher("--diagnose")[-1])[-1], "--diagnose")
        with self.assertRaises(ValueError):
            r.launcher("--unknown")
        with patch.object(r, "current", return_value={}), patch.object(r, "source") as live, \
                patch.object(r.tempfile, "mkdtemp") as mkdir, patch.object(r, "exercise") as launch, \
                patch.object(r, "diagnose") as check, patch.object(r.signal, "signal"), \
                patch.object(r.signal, "alarm"), patch.object(r.os, "umask"), patch.object(r.os, "geteuid", return_value=0), \
                patch.object(r.platform, "machine", return_value="aarch64"), patch.object(sys.stdin, "isatty", return_value=True), \
                patch.object(r.inv, "docker", return_value="aarch64 overlay2"), patch.object(sys, "argv", ["-c", "--diagnose"]), \
                patch.object(r.snap, "ssd", return_value=(self.work, 1)), patch.object(Path, "read_text", return_value="Raspberry Pi 4 Model B"), \
                contextlib.redirect_stdout(io.StringIO()):
            r.remote()
            check.assert_called_once_with(self.work, 1, {})
            live.assert_not_called()
            mkdir.assert_not_called()
            launch.assert_not_called()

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
                data = path.read_bytes()
                truncated = self.work/"partial"
                with tarfile.open(path) as t:
                    end = t.getmembers()[-1].offset_data+512
                truncated.write_bytes(data[:end])
                with self.assertRaises(ValueError):
                    r.verify_image_tar(truncated, info)
                self.check_retained(info, path)
                self.assertEqual(path.read_bytes(), data)
            else:
                with self.assertRaises(ValueError):
                    r.verify_image_tar(path, info)

    def check_retained(self, info, path):
        files, _ = self.snapshot()
        meta = dict(image=info, files=files, container=dict(Name="/koito-rc", Image=info["Id"]))
        (self.bundle/"metadata.json").write_text(json.dumps(meta))
        (self.bundle/"rc1.tar").write_bytes(path.read_bytes())
        (self.bundle/"rc1.tar").chmod(0o600)
        (self.bundle/"sha256.json").unlink()
        self.bundle.chmod(0o700)
        prior = {p.name: r.checksum(p) for p in self.bundle.iterdir()}
        newer = self.work/"newer"/"backup"
        shutil.copytree(self.bundle, newer)
        newer.parent.chmod(0o700)
        (newer/"rc1.tar").write_bytes(b"partial")
        with patch.object(r, "RETAINED", ("newer", ".")), patch.object(r, "swap_devices", return_value=[]), \
                patch.object(r.inv, "docker", return_value=json.dumps([info])), \
                patch.object(r, "current"), patch.object(r, "counters", return_value=(1900,0,0,0,0,0,0,1)), \
                patch.object(r.time, "sleep"), patch.object(r.Watch, "__enter__"), patch.object(r.Watch, "__exit__"), \
                contextlib.redirect_stdout(io.StringIO()) as log:
            r.diagnose(self.work, self.work.stat().st_dev, {r.inv.RC: {"Image": info["Id"]}})
            selected = r.retained_checks(self.work, self.work.stat().st_dev, info, lambda: None, diagnose_all=False)
            self.assertEqual(selected, self.bundle/"rc1.tar")
        self.assertEqual(log.getvalue().count("PASS ·"), 6)
        self.assertEqual((newer/"rc1.tar").read_bytes(), b"partial")
        self.assertIn("UNVERIFIED · RC1 archive", log.getvalue())
        (newer/"rc1.tar").write_bytes(path.read_bytes())
        (newer/"sha256.json").write_text(json.dumps({"rc1.tar": "wrong"}))
        with self.assertRaises(ValueError):
            r.retained_image(newer, info, lambda: None)
        with patch.object(r, "RETAINED", ("newer",)), contextlib.redirect_stdout(io.StringIO()):
            (newer/"sha256.json").chmod(0o600)
            self.assertIsNone(r.retained_checks(self.work, self.work.stat().st_dev, info,
                                                lambda: None, diagnose_all=False))
        self.assertNotIn("PRIVATE", log.getvalue())
        self.assertEqual(prior, {p.name: r.checksum(p) for p in self.bundle.iterdir()})
        with tarfile.open(self.bundle/"files.tar", "w"):
            pass
        with self.assertRaises(ValueError):
            r.retained_files(self.bundle, info, lambda: None)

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
        args = r.launcher("--diagnose")
        self.assertEqual(args[-2], "pi4@192.168.178.24")
        script = shlex.split(args[-1].split("exec sudo -- ", 1)[1])[-2]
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
