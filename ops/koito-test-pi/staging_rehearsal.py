"""Owner-run Pi #1 backup, isolated rehearsal and pinned RC1 rollback verification."""
import datetime as dt
import getpass
import gzip
import hashlib
import json
import os
from pathlib import Path
import platform
import re
import secrets
import select
from collections import deque
import shlex
import shutil
import signal
import sqlite3
import stat
import subprocess
import sys
import tarfile
import tempfile
import threading
import time
import warnings
import zlib
from contextlib import closing
from zoneinfo import ZoneInfo

if "__file__" in globals():
    sys.path.insert(0, str(Path(__file__).resolve().parent))
    sys.path.insert(1, str(Path(__file__).resolve().parents[1] / "koito-desktop-test"))
import staging_inspect as inv
import snapshot_source as snap

RC_IMAGE = "ghcr.io/jason-roesgen/koito@sha256:7380a7f03e48a4f2123e5ff384b8cb5411736a3c5aa421730619da9d1bed9ce4"
RC_REV = "b6d536d050b290b31139664a955a7645d5af9ff4"
NEW_IMAGE = "ghcr.io/jason-roesgen/koito-test@sha256:fbe2ecfc4035f47f2029d7fe55064f8a4ba1d7ff17443737aab0b3e1e355bc3b"
NEW_REV = "2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9"
NEW_CONFIG = "sha256:44fbd8801bb7162f7d326aacb14d29bce7e73276581ba023ad4947f2ec7aeb83"
COMBINED_PASS = "PASS · combined copy verified and stopped. No service switched."
DB = "koito.db"
SQLITE = {DB, DB+"-wal", DB+"-shm", DB+"-journal"}
MIB = 1024**2
DESKTOP = "koito-staging-v050-rc1-desktop"
RETAINED = ("koito-staging-v050-eqoa5_eg", DESKTOP,
            "koito-staging-v050-8lgup8z0", "koito-staging-v050-3iuw88ox")
ROLLBACK_WORK = "koito-staging-v050-n1pm9xeb"
ROLLBACK_INVENTORY = "e5de331d4737fc30720a8aa8626b0ff056e6deaad8f7f34c88fc4440be3902f6"
ROLLBACK_ARCHIVE = "c6465fe38195415627bd161f490f93dcccfd7276ea6d6f2e97688ec0d8142353"
PAGE = os.sysconf("SC_PAGE_SIZE")
SWAP_SECONDS = 6
FAST_OUT = MIB
MODERATE = MIB // 4
RATE = 8*MIB
TRANSFER_RATE = 2*MIB
TRANSFER_BLOCK = 256*1024
MAX_PAUSES = 4
SETTLE_SECONDS = 30
LABEL = "org.koito.staging-rehearsal"
TABLES = ("users", "api_keys", "artists", "artist_aliases", "releases", "artist_releases",
          "release_aliases", "tracks", "artist_tracks", "track_aliases", "wrapped_editions",
          "navidrome_metadata_sync", "navidrome_album_metadata", "navidrome_track_metadata")
PHASE = "host identity"
require = snap.require


def step(text):
    global PHASE
    PHASE = text
    print("Checking ·", text, flush=True)


def digest(stream):
    return hashlib.file_digest(stream, "sha256").hexdigest()


def checksum(path):
    with path.open("rb") as f:
        return digest(f)


def write(path, data):
    with path.open("x") as f:
        json.dump(data, f, sort_keys=True)
        f.flush()
        os.fsync(f.fileno())


def version(db):
    n, applied = db.execute("SELECT version_id,is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1").fetchone()
    require(applied == 1 and db.execute("SELECT 1 FROM users LIMIT 1").fetchone())
    return n


def check_db(path, expected, original=None):
    with closing(snap.reader(path)) as db:
        # Bookworm SQLite may lack the innocuous flag on built-in JSON functions
        # used by 015 generated columns. Only the pinned, migrated clone needs them.
        if expected == 20 and sqlite3.sqlite_version_info < (3, 42, 0):
            db.execute("PRAGMA trusted_schema=ON")
        require(version(db) == expected)
        require(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)])
        require(db.execute("PRAGMA foreign_key_check").fetchone() is None)
        if original is None:
            return
        require(not original.samefile(path))
        db.execute("ATTACH DATABASE ? AS old", (original.as_uri()+"?mode=ro&immutable=1",))
        for table in TABLES:
            columns = "id,key,user_id,created_at,label" if table == "api_keys" else "*"
            for a, b in (("main", "old"), ("old", "main")):
                require(not db.execute(f"SELECT {columns} FROM {a}.{table} EXCEPT SELECT {columns} FROM {b}.{table} LIMIT 1").fetchone())
        ident = "event_id" if expected == 20 else "rowid"
        require(db.execute("SELECT (SELECT count(*) FROM old.listens)=(SELECT count(*) FROM main.listens)").fetchone()[0])
        require(not db.execute(f"""SELECT 1 FROM old.listens a LEFT JOIN main.listens b ON a.rowid=b.{ident}
            WHERE b.{ident} IS NULL OR a.user_id IS NOT b.user_id OR a.track_id IS NOT b.track_id
            OR a.listened_at IS NOT b.listened_at OR a.client IS NOT b.client LIMIT 1""").fetchone())
        if expected == 20:
            require(not db.execute("SELECT 1 FROM api_keys WHERE listening_source IS NOT 'unknown' LIMIT 1").fetchone())
            require(not db.execute("SELECT 1 FROM wrapped_personal_editions LIMIT 1").fetchone())
            require(not db.execute("""SELECT 1 FROM listens WHERE source IS NOT 'unknown'
                OR provenance IS NOT 'unclassified' OR ingestion IS NOT 'unknown'
                OR replay_namespace IS NOT 'legacy' OR external_key IS NOT NULL OR measured_ms IS NOT NULL
                OR listened_at_nanos IS NOT NULL OR spotify_timestamp_evidence IS NOT NULL
                OR portable_event IS NOT event_id OR portable_origin IS NOT (SELECT origin FROM portable_instance)
                OR length(portable_origin) IS NOT 32 OR length(portable_recording_evidence) IS NOT 32 LIMIT 1""").fetchone())


def online(source, target, guard):
    # Do not let a read-only WAL connection create missing coordination files.
    for path in (source, Path(str(source)+"-wal"), Path(str(source)+"-shm")):
        require(stat.S_ISREG(path.lstat().st_mode) and path.stat().st_nlink == 1)
    with closing(snap.reader(source)) as src:
        require(src.execute("PRAGMA journal_mode").fetchone() == ("wal",) and version(src) == 4)
        deadline = time.monotonic()+180
        def progress(status, left, total):
            guard()
            require(time.monotonic() < deadline)
            if left and status == sqlite3.SQLITE_OK:
                time.sleep(.01)
        target.touch(mode=0o600, exist_ok=False)
        with closing(sqlite3.connect(target)) as dst:
            src.backup(dst, pages=128, progress=progress, sleep=.1)
            require(dst.execute("PRAGMA journal_mode=DELETE").fetchone() == ("delete",))
    require(not any(target.parent.glob(DB+"-*")))
    check_db(target, 4)


def attrs(p):
    s = p.lstat()
    return [s.st_uid, s.st_gid, s.st_mode, {k: os.getxattr(p, k).hex() for k in os.listxattr(p)}]


def inventory(root):
    # No symlink traversal, special files, secondary databases or nested filesystems.
    result = {}
    def visit(path):
        st = path.lstat()
        require(st.st_dev == root.stat().st_dev and (stat.S_ISDIR(st.st_mode) or stat.S_ISREG(st.st_mode)))
        rel = str(path.relative_to(root))
        if rel in SQLITE:
            require(stat.S_ISREG(st.st_mode) and st.st_nlink == 1)
            return
        if stat.S_ISDIR(st.st_mode):
            result[rel] = [attrs(path), 0, None]
            for item in path.iterdir():
                visit(item)
        else:
            require(st.st_nlink == 1 and not path.name.lower().endswith((".db", ".sqlite", ".sqlite3", "-wal", "-shm")))
            result[rel] = [attrs(path), st.st_size, checksum(path)]
    visit(root)
    return result


def pack(root, dest, files):
    # Explicit, NUL-separated allowlist. Never follow a directory into a live DB.
    listing = b"".join(os.fsencode(name)+b"\0" for name in files)
    subprocess.run(["tar", "--create", "--file", str(dest), "--numeric-owner", "--xattrs", "--acls",
                    "--atime-preserve=system", "--directory", str(root), "--no-recursion", "--null",
                    "--files-from=-"], input=listing, stderr=subprocess.DEVNULL, check=True, timeout=300)
    with tarfile.open(dest) as t:
        require(all((m.isfile() or m.isdir()) and m.name in files for m in t))


def extract(bundle, parent, files):
    data = parent/"data"
    data.mkdir(mode=0o700, parents=True)
    subprocess.run(["tar", "--extract", "--file", str(bundle/"files.tar"), "--directory", str(data),
                    "--numeric-owner", "--same-permissions", "--same-owner", "--xattrs", "--acls"],
                   stderr=subprocess.DEVNULL, check=True, timeout=300)
    require(inventory(data) == files and not any((data/k).exists() for k in SQLITE))
    target = data/DB
    with (bundle/DB).open("rb") as src, target.open("xb") as dst:
        shutil.copyfileobj(src, dst)
    uid, gid, mode, xattrs = json.loads((bundle/"metadata.json").read_text())["db_owner"]
    os.chown(target, uid, gid)
    os.chmod(target, stat.S_IMODE(mode))
    for k, value in xattrs.items():
        os.setxattr(target, k, bytes.fromhex(value))
    require(attrs(target) == [uid, gid, mode, xattrs] and checksum(target) == checksum(bundle/DB))
    check_db(target, 4, bundle/DB)
    return data


def image(info, new):
    ref = NEW_IMAGE if new else RC_IMAGE
    rev = NEW_REV if new else RC_REV
    labels = info["Config"]["Labels"]
    require(ref in info["RepoDigests"] and (info["Os"], info["Architecture"]) == ("linux", "arm64"))
    require(labels["org.opencontainers.image.revision"] == rev)
    require(labels["org.opencontainers.image.version"] == ("ci-arm64-"+rev[:12] if new else "v0.5.0-rc.1"))
    require(inv.digest(info["Id"]) != "unknown" and (not new or info["Id"] == NEW_CONFIG))


def paced_digest(f, guard):
    h = hashlib.sha256()
    while data := f.read(MIB):
        guard()
        h.update(data)
        time.sleep(len(data)/(4*RATE))
    return h.hexdigest()


def verify_image_tar(path, info, guard=lambda: None):
    with tarfile.open(path, "r:") as t:
        members = t.getmembers()
        require(members and len({m.name for m in members}) == len(members))
        require(all((m.isfile() or m.isdir()) and not Path(m.name).is_absolute()
                    and ".." not in Path(m.name).parts for m in members))
        # A cancelled save can have all layer bytes but no tar end marker.
        last = members[-1]
        end = last.offset_data + ((last.size+511)//512)*512
        t.fileobj.seek(end)
        require(t.fileobj.read(1024) == bytes(1024))
        require(path.stat().st_size % 512 == 0)
        while tail := t.fileobj.read(MIB):
            guard()
            require(not any(tail))
        entry, = json.load(t.extractfile("manifest.json"))
        raw = t.extractfile(entry["Config"]).read()
        require("sha256:"+hashlib.sha256(raw).hexdigest() == info["Id"])
        cfg = json.loads(raw)
        require(cfg["rootfs"]["diff_ids"] == info["RootFS"]["Layers"])
        require((cfg["os"], cfg["architecture"]) == ("linux", "arm64"))
        for key, expected in zip(entry["Layers"], info["RootFS"]["Layers"], strict=True):
            f = t.extractfile(key)
            if f.peek(2)[:2] == b"\x1f\x8b":
                f = gzip.GzipFile(fileobj=f)
            require("sha256:"+paced_digest(f, guard) == expected)
        return cfg


def seal(bundle, guard=lambda: None):
    entries = {}
    for p in bundle.iterdir():
        os.chmod(p, 0o600)
        with p.open("rb") as f:
            os.fsync(f.fileno())
            guard()
            entries[p.name] = digest(f)
    write(bundle/"sha256.json", entries)
    return checksum(bundle/"sha256.json")


def verify_inventory(bundle, receipt, guard, *, legacy=False):
    require(checksum(bundle/"sha256.json") == receipt)
    entries = json.loads((bundle/"sha256.json").read_text())
    expected = {DB, "metadata.json", "files.tar"}
    if legacy:
        expected.add("rc1.tar")
    require(set(entries) == expected)
    for name, value in entries.items():
        with (bundle/name).open("rb") as f:
            require((paced_digest(f, guard) if name == "rc1.tar" else digest(f)) == value)


def verify(bundle, receipt, guard=lambda: None):
    verify_inventory(bundle, receipt, guard)
    check_db(bundle/DB, 4)


def health(objects):
    require(set(objects) == set(inv.NAMES))
    require(objects[inv.OLD]["State"]["Status"] == "exited")
    for n, port in ((inv.PROD, 4110), (inv.RC, 4111)):
        obj = objects[n]
        state = obj["State"]
        require(state["Status"] == "running" and (state.get("Health") or {}).get("Status") != "unhealthy")
        ports = inv.ports(obj["NetworkSettings"]["Ports"])
        env = dict(x.split("=", 1) for x in obj["Config"]["Env"] if "=" in x)
        listen = env.get("KOITO_LISTEN_PORT") or "4110"
        if n == inv.RC:
            require(ports == [(listen+"/tcp", "127.0.0.1", "4111")])
        require(inv.health(ports, port, listen) == 200)


def source(objects):
    rc = objects[inv.RC]
    require(rc["HostConfig"]["RestartPolicy"]["Name"] == "no")
    mount, = rc["Mounts"]
    require(mount["Type"] == "bind" and mount["RW"] and mount["Destination"] == "/etc/koito")
    root, = inv.paths(rc)
    # Same-device bind mounts cannot be detected by st_dev alone.
    for row in Path("/proc/self/mountinfo").read_text().splitlines():
        target = row.split()[4].replace(r"\040", " ").replace(r"\134", "\\")
        require(root not in Path(target).parents)
    env = dict(x.split("=", 1) for x in rc["Config"]["Env"] if "=" in x)
    require((env.get("KOITO_CONFIG_DIR") or "/etc/koito") == "/etc/koito")
    require(not any(k.startswith("KOITO_") and k.endswith("_FILE") and v for k, v in env.items()))
    details, ids = inv.database(rc, env)
    require(details["open_fd"] and (root/DB).stat().st_nlink == 1)
    require(details["storage"]["device"] == "/dev/sdb1" and (root/DB).stat().st_dev == Path("/dev/sdb1").stat().st_rdev)
    for name in (inv.PROD, inv.OLD):
        other = objects[name]
        data = dict(x.split("=", 1) for x in other["Config"]["Env"] or [] if "=" in x)
        details, other_files = inv.database(other, data)
        if name == inv.PROD:
            require(details["open_fd"] and ids.isdisjoint(other_files))
            require(all(not inv.intersects(p, root) for p in inv.paths(other)))
        else:
            require(root in inv.paths(other) and ids == other_files)
    return root, ids


def current(baseline=None):
    objs = inv.snapshot()
    health(objs)
    if baseline is not None:
        require(inv.stamp(objs) == inv.stamp(baseline))
    return objs


def counters():
    cpu = list(map(int, Path("/proc/stat").read_text().splitlines()[0].split()[1:9]))
    return (*inv.pressure(), sum(cpu), cpu[4], *(int(Path("/sys/block", d, "stat").read_text().split()[9])
                                                   for d in ("sda", "sdb")), time.monotonic())


def swap_devices(proc=Path("/proc/swaps"), block=Path("/sys/block")):
    # pswpin/pswpout are host-wide logical pages. Device occupancy is a
    # snapshot, never a per-device write counter. Suppress private paths.
    devices = []
    for line in proc.read_text().splitlines()[1:]:
        path, kind, size, used, priority = line.rsplit(None, 4)
        name = path.removeprefix("/dev/")
        item = dict(priority=int(priority), size_KiB=int(size), used_KiB=int(used))
        if re.fullmatch(r"zram[0-9]+", name):
            item["device"] = name
            try:
                item["backing_configured"] = (block/name/"backing_dev").read_text().strip() != "none"
            except OSError:
                item["backing_configured"] = None
        elif re.fullmatch(r"(?:sd[a-z]|mmcblk[0-9]+p|dm-)[0-9]+", name):
            item["device"] = name
        else:
            item["device"] = "swapfile" if kind == "file" else "other block device"
        devices.append(item)
    return sorted(devices, key=lambda x: -x["priority"])


def swap_report():
    try:
        print("Active swap, descending priority ·", json.dumps(swap_devices()), flush=True)
    except (OSError, ValueError):
        print("Active swap topology unavailable. Logical page guards remain enabled.")


def sample(prev, now):
    ram, pin, pout, ticks, wait, ssd, hdd, clock = now
    elapsed = max(.01, clock-prev[7])
    incoming, outgoing = pin-prev[1], pout-prev[2]
    busy = [(ssd-prev[5])/(elapsed*1000), (hdd-prev[6])/(elapsed*1000)]
    iowait = (wait-prev[4])/max(1, ticks-prev[3])
    flags = [name for name, hit in (
        ("ram", ram < 1024),
        ("swap-in", incoming > 256*elapsed), ("sda", busy[0] > .85),
        ("sdb", busy[1] > .85), ("iowait", iowait > .20)) if hit]
    return dict(phase=PHASE, seconds=round(elapsed, 3), available_MiB=ram,
                in_pages=incoming, out_pages=outgoing, in_pages_s=round(incoming/elapsed, 2),
                out_MiB_s=round(outgoing*PAGE/elapsed/MIB, 4),
                sda_busy_pct=round(100*busy[0], 2), sdb_busy_pct=round(100*busy[1], 2),
                iowait_pct=round(100*iowait, 2), flags=flags)


def sustained_swap(window, row, elapsed):
    # Shortest recent suffix covering >=6 seconds AND >=3 samples. Use
    # unrounded elapsed times, and never weight a long interval as a short one.
    signals = list(row["flags"])
    if row["available_MiB"] < 1280 and "ram" not in signals:
        signals.append("limited headroom")
    if row["in_pages"]*PAGE >= MODERATE*elapsed and "swap-in" not in signals:
        signals.append("swap-in")
    window.append((elapsed, row["out_pages"]*PAGE, signals))
    seconds = volume = active = supported = 0
    for n, (duration, outgoing, evidence) in enumerate(reversed(window), 1):
        seconds += duration
        volume += outgoing
        active += outgoing >= MODERATE*duration
        supported += bool(evidence)
        if n >= 3 and seconds >= SWAP_SECONDS:
            break
    row.update(swap_signals=signals, window_s=round(seconds, 3),
               window_out_MiB_s=round(volume/seconds/MIB, 4),
               active_intervals=active, corroborating_intervals=supported)
    if n < 3 or seconds < SWAP_SECONDS or active < 2:
        return None
    if volume >= FAST_OUT*seconds:
        return "sustained high logical swap-out"
    if volume >= MODERATE*seconds and supported >= 2:
        return "sustained swap-out with corroborating pressure"
    return None


def limits():
    print("Target interval 2s, actual seconds below. Entry requires both RAM readings >=1280 MiB "
          "and no pressure flag or swap-out. Immediate stop: RAM <768 MiB or >=1024 pages out/interval. "
          "Three consecutive flagged intervals stop even with different flags: RAM <1024 MiB, "
          ">256 pages in/s, either disk >85% busy or CPU iowait >20%. "
          "Temperature >=75 C or SSD free <4096 MiB stops. Page bytes:", PAGE)
    print("Logical swap-out: >=3 intervals spanning >=6s, >=2 at >=0.25 MiB/s. "
          "Stop at mean >=1 MiB/s, or >=0.25 MiB/s with >=2 intervals showing "
          "RAM <1280 MiB, >=0.25 MiB/s swap-in or an independent pressure flag.")
    swap_report()


class Transfer:
    """Only active during combined database receipt and checksum readback."""
    def __init__(self):
        self.rate = TRANSFER_RATE
        self.pauses = self.quiet = self.active = 0
        self.paused_at = None
        self.last_start = 0

    def observe(self, row, last, now, triggers):
        self.last_start = last
        active = row["out_pages"]*PAGE >= MODERATE*(now-last)
        signals = row["swap_signals"]
        self.quiet = self.quiet+1 if not active and not signals else 0
        if self.paused_at is None:
            if triggers:
                if row["corroborating_intervals"]:
                    return triggers
                if self.pauses >= MAX_PAUSES:
                    return ["transfer recovery limit"]
                self.pauses += 1
                self.paused_at = now
                self.active = self.quiet = 0
                self.rate = MIB
                print(f"PAUSE · {' / '.join(triggers)} · {self.pauses}/{MAX_PAUSES} · "
                      f"{row['out_pages']} pages out, {row['in_pages']} in, "
                      f"{row['available_MiB']} MiB available", flush=True)
            elif self.quiet >= 3:
                self.rate = min(TRANSFER_RATE, self.rate + MIB//4)
                self.quiet = 0
        else:
            # The rolling window can still contain the original burst even
            # after writes stop. Judge recovery on subsequent intervals.
            self.active = self.active+1 if active else 0
            if (active and signals) or (triggers and row["corroborating_intervals"] >= 2):
                return ["corroborated swap pressure while paused"]
            if self.active >= 3:
                return ["persistent swap-out while paused"]
            if now-self.paused_at >= SETTLE_SECONDS:
                return ["transfer did not settle within 30 seconds"]
            if self.quiet >= 3 and now-self.paused_at >= SWAP_SECONDS:
                self.paused_at = None
                self.quiet = 0
                print("RESUME · host settled · 1 MiB/s", flush=True)
        row.update(transfer_paused=self.paused_at is not None, pauses=self.pauses, rate_MiB_s=self.rate/MIB)
        return []


class Watch:
    def __init__(self, base, original):
        self.base = base
        self.original = original
        self.done = threading.Event()
        self.reason = None
        self.history = deque(maxlen=8)
        self.streak = 0
        self.swap_window = deque(maxlen=8)
        self.transfer = None
        self.lock = threading.Lock()

    def check(self):
        if self.reason:
            raise RuntimeError()

    def report(self):
        limits()
        if self.transfer is not None:
            print("Transfer override · isolated swap-out stops grants for up to 30s, at most four times. "
                  "Three active intervals while paused or corroborated pressure stop recovery.")
        for row in self.history:
            print(json.dumps(row), flush=True)

    def record(self, last, now, *, entry=False):
        with self.lock:
            self._record(last, now, entry)

    def _record(self, last, now, entry):
        row = sample(last, now)
        free = shutil.disk_usage(self.base).free
        temp = int(Path("/sys/class/thermal/thermal_zone0/temp").read_text())
        self.streak = self.streak+1 if row["flags"] else 0
        row.update(streak=self.streak, free_MiB=free//MIB, cpu_C=temp/1000)
        self.history.append(row)
        reasons, swap_reasons = [], []
        if entry:
            row["start_MiB"] = last[0]
            if min(last[0], now[0]) < 1280:
                reasons.append("entry RAM")
            if row["flags"]:
                reasons.append("entry " + ", ".join(row["flags"]))
            if row["out_pages"] > 0:
                reasons.append("entry swap-out")
        else:
            swap_stop = sustained_swap(self.swap_window, row, max(.01, now[7]-last[7]))
            if swap_stop:
                swap_reasons.append(swap_stop)
        if now[0] < 768:
            reasons.append("critical RAM")
        if row["out_pages"] >= 1024:
            swap_reasons.append("swap-out burst")
        if self.streak >= 3:
            sets = [set(x["flags"]) for x in list(self.history)[-3:]]
            common = sorted(set.intersection(*sets))
            reasons.append("three consecutive flagged intervals: " +
                           (", ".join(common) if common else "mixed causes"))
        if free < snap.RESERVE:
            reasons.append("SSD reserve")
        if temp >= 75000:
            reasons.append("thermal guard")
        if self.transfer is not None and not entry and not reasons:
            swap_reasons = self.transfer.observe(row, last[7], now[7], swap_reasons)
        reasons.extend(swap_reasons)
        if reasons:
            self.reason = " / ".join(reasons)

    def run(self):
        try:
            last = counters()
            n = 0
            while not self.done.wait(2):
                now = counters()
                self.record(last, now)
                if self.reason:
                    return
                if n % 3 == 0:
                    current(self.original)
                n += 1
                last = now
        except Exception:
            self.reason = "service health, lifecycle or monitor failure"

    def __enter__(self):
        swap_report()
        a = counters()
        time.sleep(2)
        self.record(a, counters(), entry=True)
        self.check()
        self.thread = threading.Thread(target=self.run, daemon=True)
        self.thread.start()
        return self

    def __exit__(self, *exc):
        self.done.set()
        self.thread.join()
        self.check()


def long_docker(guard, *args):
    with subprocess.Popen([*inv.DOCKER, *args], stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                          stdin=subprocess.DEVNULL) as p:
        try:
            deadline = time.monotonic()+300
            while p.poll() is None:
                guard()
                require(time.monotonic() < deadline)
                time.sleep(.25)
            require(p.returncode == 0)
        finally:
            if p.poll() is None:
                p.kill()


def candidate(guard):
    probe = subprocess.run([*inv.DOCKER, "image", "inspect", NEW_IMAGE], capture_output=True, timeout=15)
    raw = probe.stdout
    if probe.returncode:
        require(b"No such image" in probe.stderr or b"No such object" in probe.stderr)
        step("private TEST pull by pinned digest")
        with tempfile.TemporaryDirectory(dir="/dev/shm", prefix="koito-pull-") as directory:
            user = input("GitHub username with TEST read access: ").strip()
            with warnings.catch_warnings():
                warnings.simplefilter("error", getpass.GetPassWarning)
                token = getpass.getpass("GHCR read:packages token (hidden): ")
            require(user and token)
            guard()
            args = ["--config", directory]
            try:
                subprocess.run([*inv.DOCKER, *args, "login", "ghcr.io", "--username", user, "--password-stdin"],
                               input=(token+"\n").encode(), stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL,
                               check=True, timeout=60)
                del token
                long_docker(guard, *args, "pull", "--platform=linux/arm64", NEW_IMAGE)
            finally:
                subprocess.run([*inv.DOCKER, *args, "logout", "ghcr.io"], stdout=subprocess.DEVNULL,
                               stderr=subprocess.DEVNULL, timeout=15)
        raw = inv.docker("image", "inspect", NEW_IMAGE)
    info, = json.loads(raw)
    image(info, True)


def validate_identity(record):
    # Only the previous desktop receipt schema is permitted on the command line.
    require(set(record) == {"repository", "manifest", "arm64_manifest", "config",
                            "revision", "diff_ids", "archive_sha256"})
    require((record["repository"], record["manifest"]) == tuple(RC_IMAGE.split("@")))
    require(record["revision"] == RC_REV and re.fullmatch("[0-9a-f]{64}", record["archive_sha256"]))
    layers = record["diff_ids"]
    require(isinstance(layers, list) and layers)
    require(all(inv.digest(d) != "unknown" for d in [record["arm64_manifest"], record["config"], *layers]))


def match_image(rc, record):
    validate_identity(record)
    old, = json.loads(inv.docker("image", "inspect", rc["Image"]))
    image(old, False)
    require(old["Id"] == rc["Image"] == record["config"])
    require(old["RootFS"]["Layers"] == record["diff_ids"])
    return old


def check_space(path, required):
    free = shutil.disk_usage(path).free
    if free <= required:
        sys.exit(f"STOP · SSD space at {PHASE}. Available {free} bytes, need more than {required} bytes "
                 "including reserve. Preserve all artifacts and use a host with sufficient space.")


def backup(work, baseline, root, ids, guard, record):
    rc = baseline[inv.RC]
    step("desktop RC1 identity against live STAGING and cached image")
    old = match_image(rc, record)
    print("PASS · live RC1 config and layers match · desktop SHA-256", record["archive_sha256"], flush=True)
    require(not rc["HostConfig"]["AutoRemove"])
    networks = [json.loads(inv.docker("network", "inspect", n["NetworkID"]))[0]
                for n in rc["NetworkSettings"]["Networks"].values()]
    bundle = work/"backup"
    bundle.mkdir(mode=0o700)
    files = inventory(root)
    need = sum(row[1] for row in files.values()) + sum((root/k).stat().st_size for k in SQLITE if (root/k).exists())
    check_space(work, snap.RESERVE + 5*need + 3*old["Size"] + 1024*MIB)
    guard()
    step("WAL-aware RC1 online backup")
    write(bundle/"metadata.json", dict(container=rc, network=networks, image=old, desktop_archive=record,
                                       db_owner=attrs(root/DB), files=files))
    online(root/DB, bundle/DB, guard)
    step("private files and deployment metadata")
    pack(root, bundle/"files.tar", files)
    require(inventory(root) == files and source(current(baseline)) == (root, ids))
    guard()
    step("sealing backup and rechecking digests")
    receipt = seal(bundle, guard)
    verify(bundle, receipt, guard)
    guard()
    return bundle, receipt, files


def settings(new):
    return dict(KOITO_CONFIG_DIR="/etc/koito", KOITO_BIND_ADDR="127.0.0.1",
                KOITO_LISTEN_PORT="4110", KOITO_LOGIN_GATE="true", KOITO_SKIP_IMPORT="true",
                KOITO_WRAPPED_PREMIERE_LOCK="true", KOITO_WRAPPED_PREMIERE_TZ="Europe/Berlin",
                KOITO_WRAPPED_PREMIERE_AT="12-31T00:00", KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="false",
                KOITO_DISABLE_MUSICBRAINZ="true", KOITO_DISABLE_DEEZER="true", KOITO_ENABLE_LBZ_RELAY="false",
                KOITO_DISABLE_COVER_ART_ARCHIVE="true", KOITO_FETCH_IMAGES_DURING_IMPORT="false",
                KOITO_NAVIDROME_METADATA="false", KOITO_WRAPPED_SOUNDTRACK="false",
                TMPDIR="/scratch", SQLITE_TMPDIR="/scratch")


def inspect_copy(cid, label, new, data, scratch, old_id):
    obj, = json.loads(inv.docker("container", "inspect", cid))
    cfg, hc = obj["Config"], obj["HostConfig"]
    require(obj["Id"] == cid and cfg["Labels"][LABEL] == label)
    require(obj["Image"] == (NEW_CONFIG if new else old_id))
    env = dict(x.split("=", 1) for x in cfg["Env"])
    require({k: v for k, v in env.items() if k.startswith("KOITO_") or k in ("TMPDIR", "SQLITE_TMPDIR")} == settings(new))
    require(hc["RestartPolicy"]["Name"] == "no" and not hc["Privileged"] and hc["NetworkMode"] == "none")
    require((hc["NanoCpus"], hc["Memory"], hc["MemorySwap"]) == (2000000000, 1 << 30, 1 << 30))
    require({m["Destination"]: m["Source"] for m in obj["Mounts"]} ==
            {"/etc/koito": str(data), "/scratch": str(scratch)})
    require(not hc.get("PortBindings") and not hc.get("PublishAllPorts"))
    require(not any((obj["NetworkSettings"].get("Ports") or {}).values()))
    return obj


def check_premiere(state):
    zone = ZoneInfo("Europe/Berlin")
    require(state["locked"] is True and state["timezone"] == zone.key)
    require(dt.datetime.fromisoformat(state["unlock_at"]) == dt.datetime(state["year"], 12, 31, tzinfo=zone))


# nsenter changes only the network namespace. Use host Python and never run a
# container-supplied executable. Reject an unexpected namespace before any HTTP.
PROBE = """
import http.client, json, os, socket, sys
from pathlib import Path

def isolated():
    expected = int(sys.argv[1])
    if os.stat("/proc/self/ns/net").st_ino != expected:
        raise SystemExit(2)
    if [name for _, name in socket.if_nameindex()] != ["lo"]:
        raise SystemExit(2)
    for file, skip, column in (("route", 1, 0), ("ipv6_route", 0, -1)):
        path = Path("/proc/net") / file
        if file == "ipv6_route" and not socket.has_ipv6:
            continue
        for line in path.read_text().splitlines()[skip:]:
            if line.split()[column] != "lo":
                raise SystemExit(2)

def request(path):
    c = http.client.HTTPConnection("127.0.0.1", 4110, timeout=2)
    try:
        c.request("GET", "/apis/web/v1/" + path)
        response = c.getresponse()
        if path == "wrapped/premiere" and response.status == 200:
            return json.loads(response.read(4096))
        return response.status
    finally:
        c.close()

isolated()
try:
    result = {"health": request("health")}
    if result["health"] == 200 and sys.argv[2] == "candidate":
        result["premiere"] = request("wrapped/premiere")
        result["anonymous"] = request("artist/invalid")
except (OSError, http.client.HTTPException):
    result = {"health": None}
isolated()
print(json.dumps(result))
"""


def ready(obj, new):
    pid = int(obj["State"]["Pid"])
    require(pid > 1)
    ns = os.stat(f"/proc/{pid}/ns/net").st_ino
    require(ns != os.stat("/proc/self/ns/net").st_ino)
    result = json.loads(inv.run("nsenter", "--target", str(pid), "--net", "/usr/bin/python3",
                                "-I", "-S", "-B", "-c", PROBE, str(ns), "candidate" if new else "rc1"))
    if result["health"] != 200:
        return False
    if new:
        check_premiere(result["premiere"])
        require(result["anonymous"] == 401)
    return True


def boot(data, new, name, old_id, guard, *, combined=False):
    label = name + ("-upgrade" if new else "-rollback")
    scratch = data.parent/"scratch"
    scratch.mkdir(mode=0o700)
    for p in (data, data/DB, scratch):
        os.chown(p, 65532, 65532)
        os.chmod(p, 0o700 if p.is_dir() else 0o600)
    env = [v for k, value in settings(new).items() for v in ("--env", k+"="+value)]
    if combined:
        require(new)
        check_combined(data/DB, guard)
    else:
        check_db(data/DB, 4)
    guard()
    cid = inv.docker("create", "--name", label, "--label", LABEL+"="+label, "--network", "none",
                     "--platform=linux/arm64", "--pull=never", "--restart=no", "--user", "65532:65532",
                     "--cap-drop=ALL", "--security-opt=no-new-privileges", "--log-driver=none",
                     "--cpus=2", "--memory=1g", "--memory-swap=1g", "--pids-limit=256",
                     "--mount", f"type=bind,source={data},target=/etc/koito",
                     "--mount", f"type=bind,source={scratch},target=/scratch", *env,
                     NEW_IMAGE if new else old_id)
    try:
        def inspect():
            return inspect_copy(cid, label, new, data, scratch, old_id)
        require(inspect()["State"]["Status"] == "created")
        guard()
        inv.docker("start", cid)
        deadline = time.monotonic()+90
        while True:
            guard()
            obj = inspect()
            require(obj["State"]["Running"] and obj["RestartCount"] == 0)
            require(set(obj["NetworkSettings"]["Networks"]) == {"none"})
            if ready(obj, new):
                final = inspect()
                require(final["State"]["Running"] and final["State"]["Pid"] == obj["State"]["Pid"])
                require(set(final["NetworkSettings"]["Networks"]) == {"none"} and not final["RestartCount"])
                print("PASS · private loopback only, no published ports or external interfaces", flush=True)
                break
            require(time.monotonic() < deadline)
            time.sleep(.8)
        guard()
    finally:
        obj, = json.loads(inv.docker("container", "inspect", cid))
        require(obj["Id"] == cid and obj["Config"]["Labels"][LABEL] == label)
        if obj["State"]["Running"]:
            subprocess.run([*inv.DOCKER, "stop", "--time=20", cid], check=True, timeout=30,
                           stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        obj, = json.loads(inv.docker("container", "inspect", cid))
        require(not obj["State"]["Running"] and obj["Id"] == cid)
        inv.docker("rm", cid)
        require(not obj["State"]["OOMKilled"] and obj["State"]["ExitCode"] in (0, 143))


def exercise(work, base, root, ids, guard, record):
    name = "koito-v050-" + secrets.token_hex(8)
    old_id = base[inv.RC]["Image"]
    bundle, receipt, files = backup(work, base, root, ids, guard, record)
    step("independent extraction and SQLite comparison")
    upgrade = extract(bundle, work/"upgrade", files)
    require(source(current(base)) == (root, ids))
    guard()
    write(work/"backup-verified.json", {"inventory_sha256": receipt})
    print("PASS · STAGING database and configuration verified · inventory SHA-256", receipt, flush=True)
    step("immutable candidate image")
    candidate(guard)
    guard()
    step("isolated candidate startup, resource limits and Premiere status")
    locked_window()
    boot(upgrade, True, name, old_id, guard)
    step("migration 020, event identities, catalog, accounts and saved editions")
    check_db(upgrade/DB, 20, bundle/DB)
    print("PASS · migration 020, preservation, anonymous access denied and Premiere Lock", flush=True)
    guard()
    step("fresh RC1 recovery extraction")
    verify(bundle, receipt, guard)
    rollback = extract(bundle, work/"rollback", files)
    require(not (rollback/DB).samefile(upgrade/DB))
    step("RC1 network-disabled rollback and schema 004 recovery")
    match_image(current(base)[inv.RC], record)
    boot(rollback, False, name, old_id, guard)
    check_db(rollback/DB, 4, bundle/DB)
    guard()
    verify(bundle, receipt, guard)
    require(source(current(base)) == (root, ids))
    print("PASS · independent rollback, original backup and source mount identities", flush=True)


def retained_bundle(srv, dev, name):
    require(name in RETAINED or name == ROLLBACK_WORK)
    work = srv/name
    bundle = work/"backup"
    for folder in (work, bundle):
        snap.check_private(folder, dev, stat.S_IFDIR | 0o700)
    for path in bundle.iterdir():
        require(path.name in {DB, "files.tar", "rc1.tar", "metadata.json", "sha256.json"})
        snap.check_private(path, dev, stat.S_IFREG | 0o600)
        require(path.stat().st_nlink == 1)
    return bundle


def retained_files(bundle, old, guard):
    meta = json.loads((bundle/"metadata.json").read_text())
    require(meta["container"]["Name"] == "/"+inv.RC and meta["container"]["Image"] == old["Id"])
    image(meta["image"], False)
    require(meta["image"]["Id"] == old["Id"])
    remaining = dict(meta["files"])
    with tarfile.open(bundle/"files.tar", "r:") as t:
        for member in t:
            guard()
            require(member.name in remaining and member.name not in SQLITE)
            (uid, gid, mode, _), size, sha = remaining.pop(member.name)
            require((member.uid, member.gid, member.mode, member.size) ==
                    (uid, gid, stat.S_IMODE(mode), size))
            if member.isdir():
                require(stat.S_ISDIR(mode) and sha is None)
            else:
                require(member.isfile() and stat.S_ISREG(mode) and paced_digest(t.extractfile(member), guard) == sha)
    require(not remaining)


def retained_db(path):
    # Only the standalone snapshot, never the active bind. No journal creation.
    require(not any(path.parent.glob(DB+"-*")) and path.is_file())
    with closing(snap.reader(path, standalone=True)) as db:
        db.execute("PRAGMA temp_store=MEMORY")
        require(version(db) == 4 and db.execute("PRAGMA integrity_check").fetchall() == [("ok",)])
        require(db.execute("PRAGMA foreign_key_check").fetchone() is None)


def retained_inventory(bundle, dev, guard):
    marker = bundle.parent/"backup-verified.json"
    if marker.is_file():
        snap.check_private(marker, dev, stat.S_IFREG | 0o600)
        receipt = json.loads(marker.read_text())["inventory_sha256"]
    else:
        receipt = checksum(bundle/"sha256.json")
    verify_inventory(bundle, receipt, guard, legacy=True)


# A missing or malformed artifact need not prevent checking its peer. Never
# swallow an interruption, a monitor stop or a filesystem I/O failure.
INVALID_ARTIFACT = (ValueError, KeyError, TypeError, FileNotFoundError, gzip.BadGzipFile,
                    tarfile.TarError, sqlite3.Error, EOFError, zlib.error, IndexError, AttributeError)


def retained_image(bundle, old, guard):
    path = bundle/"rc1.tar"
    verify_image_tar(path, old, guard)
    manifest = bundle/"sha256.json"
    if manifest.exists():
        with path.open("rb") as f:
            require(paced_digest(f, guard) == json.loads(manifest.read_text())["rc1.tar"])
    return path


def retained_checks(srv, dev, old, guard, *, diagnose_all):
    selected = None
    for name in RETAINED:
        step("retained workspace " + name)
        guard()
        try:
            bundle = retained_bundle(srv, dev, name)
        except INVALID_ARTIFACT:
            print("UNVERIFIED · workspace missing or unsafe")
            continue
        if diagnose_all and name != DESKTOP:
            path = bundle/"rc1.tar"
            print("Inventory present:", (bundle/"sha256.json").is_file(),
                  "verification marker present:", (bundle.parent/"backup-verified.json").is_file(),
                  "RC1 archive bytes:", path.stat().st_size if path.is_file() else 0)
            checks = [
                ("standalone schema 004, integrity and foreign keys", lambda: retained_db(bundle/DB)),
                ("file archive vs recorded private inventory", lambda: retained_files(bundle, old, guard))]
            if (bundle/"sha256.json").is_file() or (bundle.parent/"backup-verified.json").is_file():
                checks.append(("retained checksum inventory", lambda: retained_inventory(bundle, dev, guard)))
            for label, check in checks:
                guard()
                try:
                    check()
                except INVALID_ARTIFACT:
                    print("UNVERIFIED ·", label)
                else:
                    print("PASS ·", label)
        guard()
        try:
            candidate_path = retained_image(bundle, old, guard)
        except INVALID_ARTIFACT:
            print("UNVERIFIED · RC1 archive")
        else:
            print("PASS · RC1 archive reusable after revalidation")
            if selected is None:
                selected = candidate_path
            if not diagnose_all:
                break
    guard()
    return selected


def diagnose(srv, dev, base):
    step("current host samples, not historical measurements")
    limits()
    last = counters()
    window = deque(maxlen=8)
    for _ in range(5):
        time.sleep(2)
        now = counters()
        row = sample(last, now)
        row["swap_stop"] = sustained_swap(window, row, max(.01, now[7]-last[7]))
        print(json.dumps(row))
        last = now
    watch = Watch(srv, base)
    try:
        old, = json.loads(inv.docker("image", "inspect", base[inv.RC]["Image"]))
        image(old, False)
        require(old["Id"] == base[inv.RC]["Image"])
        with watch:
            selected = retained_checks(srv, dev, old, watch.check, diagnose_all=True)
        print("Verified RC1 archive candidate:", selected.parent.parent.name if selected else "none")
        print("Read-only assessment only. No backup accepted or rehearsal launched.")
    finally:
        watch.report()
        current(base)
        if watch.reason:
            sys.exit("STOP · "+watch.reason)


def rollback_only(work, dev, base, root, ids, guard):
    step("pinned STAGING backup, schema 004 and private configuration")
    require(work.name == ROLLBACK_WORK)
    bundle = retained_bundle(work.parent, dev, work.name)
    require({p.name for p in bundle.iterdir()} == {DB, "metadata.json", "files.tar", "sha256.json"})
    marker = work/"backup-verified.json"
    snap.check_private(marker, dev, stat.S_IFREG | 0o600)
    require(marker.stat().st_nlink == 1 and
            json.loads(marker.read_text()) == {"inventory_sha256": ROLLBACK_INVENTORY})
    verify_inventory(bundle, ROLLBACK_INVENTORY, guard)
    retained_db(bundle/DB)
    meta = json.loads((bundle/"metadata.json").read_text())
    record = meta["desktop_archive"]
    require(record["archive_sha256"] == ROLLBACK_ARCHIVE)
    step("live STAGING identity, cached RC1 and isolation")
    rc = base[inv.RC]
    require(inv.stamp({inv.RC: meta["container"]}) == inv.stamp({inv.RC: rc}))
    old = match_image(rc, record)
    retained_files(bundle, old, guard)
    require(not inv.docker("ps", "-aq", "--filter", "label="+LABEL))
    guard()
    print("PASS · pinned inventory, configuration, SQLite and cached RC1", flush=True)

    # af27741 stored only backup-verified.json. A schema 004 file alone cannot
    # establish a successful isolated health probe, shutdown and comparison.
    proof = rollback_proof(old["Id"])
    prior = work/"rollback-verified.json"
    if os.path.lexists(prior):
        snap.check_private(prior, dev, stat.S_IFREG | 0o600)
        require(prior.stat().st_nlink == 1 and json.loads(prior.read_text()) == proof)
        print("PASS · prior rollback receipt revalidated without another boot", flush=True)
        return None

    step("fresh independent RC1 extraction")
    files = meta["files"]
    need = (bundle/DB).stat().st_size + sum(row[1] for row in files.values())
    check_space(work, snap.RESERVE + 5*need + 3*old["Size"] + 1024*MIB)
    parent = Path(tempfile.mkdtemp(prefix="rc1-check-", dir=work))
    snap.check_private(parent, dev, stat.S_IFDIR | 0o700)
    data = extract(bundle, parent, files)
    require((data/DB).stat().st_nlink == 1 and source(current(base)) == (root, ids))
    guard()
    step("network-disabled cached RC1 health and shutdown")
    boot(data, False, "koito-v050-"+secrets.token_hex(8), old["Id"], guard)
    guard()
    step("schema 004 recovery, preserved records and sealed backup")
    check_db(data/DB, 4, bundle/DB)
    verify_inventory(bundle, ROLLBACK_INVENTORY, guard)
    retained_db(bundle/DB)
    require(source(current(base)) == (root, ids))
    guard()
    return proof


def rollback_proof(image_id):
    return dict(inventory_sha256=ROLLBACK_INVENTORY, archive_sha256=ROLLBACK_ARCHIVE,
                image=image_id, schema=4, isolated_health=True, clean_exit=True, compared=True)


def hybrid(db, schema="main"):
    require(schema in ("main", "prior", "incoming"))
    return {source: (count, covered, ms or 0) for source, count, covered, ms in db.execute(f"""
        SELECT source,count(*),count(value),sum(value) FROM (
          SELECT source,coalesce(l.measured_ms,CASE WHEN t.duration>0 THEN t.duration*1000 END) AS value
          FROM {schema}.listens l JOIN {schema}.tracks t ON l.track_id=t.id
        ) GROUP BY source""")}


def history_digest(db, guard=lambda: None):
    # Compare identical stored values across desktop and Pi, without rendering
    # editions. Ignore only the credentials explicitly replaced on the clone.
    h = hashlib.sha256()
    tables = (*TABLES, "listens", "wrapped_personal_editions", "portable_instance", "spotify_replay_links")
    for table in tables:
        if table == "api_keys":
            continue
        guard()
        columns = "id,role" if table == "users" else "*"
        order = "owner,account,occurrence" if table == "spotify_replay_links" else "rowid"
        h.update(table.encode()+b"\n")
        for n, row in enumerate(db.execute(f"SELECT {columns} FROM {table} ORDER BY {order}")):
            if n % 1024 == 0:
                guard()
            h.update(json.dumps(tuple(row), default=lambda b: {"blob": b.hex()},
                                separators=(",", ":")).encode("ascii")+b"\n")
    h.update(json.dumps(hybrid(db), sort_keys=True).encode("ascii"))
    return h.hexdigest()


def check_combined(path, guard, *, final=False):
    with closing(snap.reader(path, standalone=not final)) as db:
        if sqlite3.sqlite_version_info < (3, 42, 0):
            db.execute("PRAGMA trusted_schema=ON")
        db.set_progress_handler(lambda: guard() or 0, 100000)
        require(snap.owner(db) == 20)
        require(db.execute("SELECT username,password FROM users").fetchall() == [("phase610", b"")])
        for table in ("sessions", "api_keys", "spotify_import_plans", "spotify_executions"):
            require(not db.execute(f"SELECT 1 FROM {table} LIMIT 1").fetchone())
        if final:
            require(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)])
            require(not db.execute("PRAGMA foreign_key_check").fetchone())
            return history_digest(db, guard)


def locked_window():
    zone = ZoneInfo("Europe/Berlin")
    now = dt.datetime.now(zone)
    require(now + dt.timedelta(minutes=5) < dt.datetime(now.year, 12, 31, tzinfo=zone))


def receive_combined(stream, target, size, expected, watch):
    # One receiver credit per block, even over a buffered SSH connection.
    # Never leave an interrupted stream at the path Docker will open.
    part = target.with_suffix(".partial")
    require(not os.path.lexists(target) and size > 0)
    flow = Transfer()
    deadline = time.monotonic() + 300 + size/MIB
    with watch.lock:
        watch.transfer = flow

    def wait(due=0, *, request=0, finish=False):
        while True:
            with watch.lock:
                watch.check()
                now = time.monotonic()
                if now >= deadline:
                    raise SystemExit("STOP · combined transfer deadline exceeded.")
                if flow.paused_at is not None and now-flow.paused_at >= SETTLE_SECONDS:
                    raise SystemExit("STOP · transfer did not settle within 30 seconds.")
                if flow.paused_at is None and now >= due and (not finish or flow.last_start >= due):
                    if finish:
                        watch.transfer = None
                    if request:
                        print("KOITO-SEND", flush=True)
                        return now + request/flow.rate
                    return
            time.sleep(min(.1, due-now) if due > now else .1)

    def read(limit):
        while True:
            wait()
            if select.select([stream], [], [], .25)[0]:
                return os.read(stream.fileno(), limit)

    h = hashlib.sha256()
    remaining = size
    with part.open("xb") as dst:
        while remaining:
            length = min(remaining, TRANSFER_BLOCK)
            due = wait(request=length)
            left = length
            while left:
                chunk = read(left)
                require(chunk)
                left -= len(chunk)
                h.update(chunk)
                dst.write(chunk)
            remaining -= length
            dst.flush()
            if not remaining or dst.tell() % MIB == 0:
                os.fdatasync(dst.fileno())
            wait(due)
        require(not read(1) and dst.tell() == size and h.hexdigest() == expected)
        os.fsync(dst.fileno())
    with part.open("rb") as f:
        require(paced_digest(f, wait) == expected)
    # Include a complete host sample following the readback before boot.
    wait(time.monotonic(), finish=True)
    require(part.stat().st_size == size and not os.path.lexists(target))
    part.rename(target)


def combined_copy(work, dev, base, root, ids, watch):
    guard = watch.check
    step("rollback receipt, cached candidate, isolated mounts and Premiere window")
    locked_window()
    prior = work.parent/ROLLBACK_WORK
    snap.check_private(prior, dev, stat.S_IFDIR | 0o700)
    path = prior/"rollback-verified.json"
    snap.check_private(path, dev, stat.S_IFREG | 0o600)
    require(json.loads(path.read_text()) == rollback_proof(base[inv.RC]["Image"]))
    require(not inv.docker("ps", "-aq", "--filter", "label="+LABEL))
    info, = json.loads(inv.docker("image", "inspect", NEW_IMAGE))
    image(info, True)
    guard()
    print("KOITO-READY", flush=True)
    stream = sys.stdin.buffer
    line = stream.readline(256)
    header = re.fullmatch(rb"COMBINED ([1-9][0-9]{0,9}) ([a-f0-9]{64}) ([a-f0-9]{64}) (sha256:[a-f0-9]{64})\n", line)
    require(header and header[4].decode() == base[inv.PROD]["Image"])
    size = int(header[1])
    require(size <= 4*1024*MIB)
    check_space(work, snap.RESERVE + 3*size)
    data = work/"data"
    data.mkdir(mode=0o700)
    target = data/DB
    step("private transfer at up to 2 MiB/s and full SSD checksum")
    # Allow for 1 MiB/s recovery and bounded pauses, without extending boot.
    signal.alarm(330 + (size+MIB-1)//MIB)
    receive_combined(stream, target, size, header[2].decode(), watch)
    signal.alarm(1200)
    print("PASS · complete byte count and both transfer checksums", flush=True)
    snap.check_private(target, dev, stat.S_IFREG | 0o600)
    require(source(current(base)) == (root, ids))
    locked_window()
    step("isolated combined candidate, login gate and locked Premiere")
    boot(data, True, "koito-v050-"+secrets.token_hex(8), None, guard, combined=True)
    step("post-boot events, catalog, editions, attribution, Hybrid and SQLite")
    require(check_combined(target, guard, final=True) == header[3].decode())
    require(source(current(base)) == (root, ids))
    guard()


def remote():
    os.umask(0o077)
    for sig in (signal.SIGHUP, signal.SIGTERM, signal.SIGINT, signal.SIGALRM):
        signal.signal(sig, snap.cancelled)
    signal.alarm(1200)
    require(os.geteuid() == 0 and platform.machine() == "aarch64")
    require(Path("/proc/device-tree/model").read_text().startswith("Raspberry Pi 4 Model B"))
    rollback = sys.argv[1:] == ["--rollback-only"]
    combined = sys.argv[1:] == ["--combined"]
    require(combined or (sys.stdin.isatty() and (rollback or sys.argv[1:] == ["--diagnose"] or
            (len(sys.argv) == 3 and sys.argv[1] == "--desktop-image"))))
    require(sys.version_info >= (3, 11))
    srv, dev = snap.ssd()
    require(inv.docker("info", "--format", "{{.Architecture}} {{.Driver}}") in
            ("aarch64 overlay2", "arm64 overlay2"))
    step("original Koito health, lifecycle and storage isolation")
    base = current()
    if sys.argv[1:] == ["--diagnose"]:
        return diagnose(srv, dev, base)
    if not rollback and not combined:
        record = json.loads(sys.argv[2])
        validate_identity(record)
    require(shutil.which("nsenter") and shutil.which("tar"))
    check_space(srv, snap.RESERVE+2048*MIB)
    root, ids = source(base)
    prefix = "koito-combined-" if combined else "koito-staging-v050-"
    work = srv/ROLLBACK_WORK if rollback else Path(tempfile.mkdtemp(prefix=prefix, dir=srv))
    snap.check_private(work, dev, stat.S_IFDIR | 0o700)
    print("Private workspace ·", work, flush=True)
    os.environ["TMPDIR"] = os.environ["SQLITE_TMPDIR"] = str(work)
    watch = Watch(work, base)
    try:
        for obj in base.values():
            require(all(not inv.intersects(p, work) for p in inv.paths(obj)))
        step("shared-host headroom")
        with watch:
            if combined:
                combined_copy(work, dev, base, root, ids, watch)
            elif rollback:
                proof = rollback_only(work, dev, base, root, ids, watch.check)
            else:
                exercise(work, base, root, ids, watch.check, record)
    finally:
        if watch.reason or sys.exc_info()[0] is not None:
            watch.report()
        try:
            current(base)
        except Exception:
            sys.exit("STOP · existing Koito health or lifecycle could not be verified. Preserve workspace.")
        print("PASS · original Koito health, IDs, mounts and restart state unchanged", flush=True)
        if watch.reason:
            sys.exit(f"STOP · {watch.reason} during {PHASE}. Preserve workspace.")
    signal.alarm(0)
    if combined:
        print(COMBINED_PASS, flush=True)
        return
    if rollback:
        if proof is not None:
            step("recording verified rollback")
            write(work/"rollback-verified.json", proof)
        print("PASS · RC1 rollback verified. No service switched.")
        return
    print("PASS · rehearsal complete. Backup and stopped copies retained. No service switched.")


def launcher(mode, record=None):
    require(mode in ("--diagnose", "--desktop-image", "--rollback-only", "--combined"))
    if mode == "--desktop-image":
        validate_identity(record)
    else:
        require(record is None)
    import base64
    modules = []
    for name, path in (("staging_inspect", inv.__file__), ("snapshot_source", snap.__file__)):
        modules.append(f"m=types.ModuleType('{name}');sys.modules[m.__name__]=m;exec({Path(path).read_text()!r},m.__dict__)")
    payload = "\n".join(["import types,sys", *modules, Path(__file__).read_text()])
    encoded = base64.b64encode(zlib.compress(payload.encode())).decode()
    inline = "import zlib,base64;exec(zlib.decompress(base64.b64decode("+repr(encoded)+")))"
    cmd = ('test "$(id -un)" = pi4 && test "$(printf %s "$SSH_CONNECTION" | cut -d " " -f 3)" = 192.168.178.24 '
           '|| exit 1; ulimit -c 0; exec sudo -- /usr/bin/python3 -I -S -B -u -c ' + shlex.quote(inline))
    cmd += " " + mode
    if record is not None:
        cmd += " " + shlex.quote(json.dumps(record, separators=(",", ":")))
    if mode == "--combined":
        cmd = cmd.replace("exec sudo --", "exec sudo -S -p " + shlex.quote("KOITO-SUDO\n") + " --", 1) + " 2>&1"
    return ["ssh", "-T" if mode == "--combined" else "-t", "-F", "/dev/null", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
            "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "PubkeyAuthentication=no",
            "-o", "ConnectTimeout=10", inv.TARGET, cmd]


if __name__ == "__main__":
    if "__file__" in globals():
        if sys.argv[1:] not in (["--diagnose"], ["--rollback-only"]) or not sys.stdin.isatty() or not sys.stdout.isatty():
            sys.exit("Run interactively with --diagnose or --rollback-only.")
        sys.exit(subprocess.call(launcher(sys.argv[1])))
    try:
        remote()
    except (Exception, KeyboardInterrupt):
        sys.exit("STOP · " + PHASE + " failed or interrupted. Preserve workspace. Details suppressed for privacy.")
