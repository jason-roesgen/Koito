"""Owner-run Pi #1 live RC1 backup and two disposable boots. No shared mounts."""
import datetime as dt
import getpass
import gzip
import hashlib
import http.client
import json
import os
from pathlib import Path
import platform
import secrets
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
from contextlib import closing, contextmanager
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
DB = "koito.db"
SQLITE = {DB, DB+"-wal", DB+"-shm", DB+"-journal"}
MIB = 1024**2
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


def verify_image_tar(path, info):
    with tarfile.open(path) as t:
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
            require("sha256:"+digest(f) == expected)


def seal(bundle):
    entries = {}
    for p in bundle.iterdir():
        os.chmod(p, 0o600)
        with p.open("rb") as f:
            os.fsync(f.fileno())
            entries[p.name] = digest(f)
    write(bundle/"sha256.json", entries)
    return checksum(bundle/"sha256.json")


def verify(bundle, receipt):
    require(checksum(bundle/"sha256.json") == receipt)
    entries = json.loads((bundle/"sha256.json").read_text())
    require(set(entries) == {DB, "metadata.json", "files.tar", "rc1.tar"})
    require(all(checksum(bundle/name) == value for name, value in entries.items()))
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


def pressure(prev, now):
    ram, pin, pout, ticks, wait, ssd, hdd, clock = now
    elapsed = max(.01, clock-prev[7])
    io = max(ssd-prev[5], hdd-prev[6]) / (elapsed*1000)
    iowait = (wait-prev[4])/max(1, ticks-prev[3])
    return (ram < 1024 or pout > prev[2] or pin-prev[1] > 256*elapsed or io > .85 or iowait > .20)


class Watch:
    def __init__(self, base, original):
        self.base = base
        self.original = original
        self.done = threading.Event()
        self.reason = None

    def check(self):
        if self.reason:
            raise RuntimeError()

    def run(self):
        try:
            last = counters()
            streak = n = 0
            while not self.done.wait(2):
                now = counters()
                streak = streak+1 if pressure(last, now) else 0
                if now[0] < 768 or streak >= 3 or now[2]-last[2] >= 1024:
                    self.reason = "host memory, swap or I/O pressure"
                    return
                if shutil.disk_usage(self.base).free < snap.RESERVE:
                    self.reason = "SSD reserve"
                    return
                if int(Path("/sys/class/thermal/thermal_zone0/temp").read_text()) >= 75000:
                    self.reason = "thermal guard"
                    return
                if n % 3 == 0:
                    current(self.original)
                n += 1
                last = now
        except Exception:
            self.reason = "service health, lifecycle or monitor failure"

    def __enter__(self):
        a = counters()
        time.sleep(2)
        b = counters()
        require(min(a[0], b[0]) >= 1280 and not pressure(a, b))
        require(int(Path("/sys/class/thermal/thermal_zone0/temp").read_text()) < 75000)
        self.thread = threading.Thread(target=self.run, daemon=True)
        self.thread.start()
        return self

    def __exit__(self, *exc):
        self.done.set()
        self.thread.join()
        self.check()


def long_docker(guard, *args, output=subprocess.DEVNULL):
    with subprocess.Popen([*inv.DOCKER, *args], stdout=output, stderr=subprocess.DEVNULL,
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


def backup(work, baseline, root, ids, guard):
    rc = baseline[inv.RC]
    old, = json.loads(inv.docker("image", "inspect", rc["Image"]))
    image(old, False)
    require(old["Id"] == rc["Image"])
    require(not rc["HostConfig"]["AutoRemove"])
    networks = [json.loads(inv.docker("network", "inspect", n["NetworkID"]))[0]
                for n in rc["NetworkSettings"]["Networks"].values()]
    bundle = work/"backup"
    bundle.mkdir(mode=0o700)
    files = inventory(root)
    need = sum(row[1] for row in files.values()) + sum((root/k).stat().st_size for k in SQLITE if (root/k).exists())
    require(shutil.disk_usage(work).free > snap.RESERVE + 5*need + 3*old["Size"] + 1024*MIB)
    guard()
    step("WAL-aware RC1 online backup")
    write(bundle/"metadata.json", dict(container=rc, network=networks, image=old,
                                       db_owner=attrs(root/DB), files=files))
    online(root/DB, bundle/DB, guard)
    step("private files and deployment metadata")
    pack(root, bundle/"files.tar", files)
    require(inventory(root) == files and source(current(baseline)) == (root, ids))
    guard()
    step("recoverable RC1 image and layer identities")
    with (bundle/"rc1.tar").open("xb") as f:
        long_docker(guard, "image", "save", old["Id"], output=f)
    verify_image_tar(bundle/"rc1.tar", old)
    receipt = seal(bundle)
    verify(bundle, receipt)
    guard()
    return bundle, receipt, files


def settings(new):
    return dict(KOITO_CONFIG_DIR="/etc/koito", KOITO_BIND_ADDR="0.0.0.0" if new else "127.0.0.1",
                KOITO_LISTEN_PORT="4110", KOITO_LOGIN_GATE="true", KOITO_SKIP_IMPORT="true",
                KOITO_WRAPPED_PREMIERE_LOCK="true", KOITO_WRAPPED_PREMIERE_TZ="Europe/Berlin",
                KOITO_WRAPPED_PREMIERE_AT="12-31T00:00", KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="false",
                KOITO_DISABLE_MUSICBRAINZ="true", KOITO_DISABLE_DEEZER="true", KOITO_ENABLE_LBZ_RELAY="false",
                KOITO_DISABLE_COVER_ART_ARCHIVE="true", KOITO_FETCH_IMAGES_DURING_IMPORT="false",
                KOITO_NAVIDROME_METADATA="false", KOITO_WRAPPED_SOUNDTRACK="false",
                TMPDIR="/scratch", SQLITE_TMPDIR="/scratch")


def inspect_copy(cid, label, new, data, scratch, network, old_id):
    obj, = json.loads(inv.docker("container", "inspect", cid))
    cfg, hc = obj["Config"], obj["HostConfig"]
    require(obj["Id"] == cid and cfg["Labels"][LABEL] == label)
    require(obj["Image"] == (NEW_CONFIG if new else old_id))
    env = dict(x.split("=", 1) for x in cfg["Env"])
    require({k: v for k, v in env.items() if k.startswith("KOITO_") or k in ("TMPDIR", "SQLITE_TMPDIR")} == settings(new))
    require(hc["RestartPolicy"]["Name"] == "no" and not hc["Privileged"] and hc["NetworkMode"] == network)
    require((hc["NanoCpus"], hc["Memory"], hc["MemorySwap"]) == (2000000000, 1 << 30, 1 << 30))
    require({m["Destination"]: m["Source"] for m in obj["Mounts"]} ==
            {"/etc/koito": str(data), "/scratch": str(scratch)})
    if new:
        binding, = hc["PortBindings"]["4110/tcp"]
        require(binding["HostIp"] == "127.0.0.1" and len(hc["PortBindings"]) == 1)
    else:
        require(not hc.get("PortBindings"))
    return obj


def check_premiere(state):
    zone = ZoneInfo("Europe/Berlin")
    require(state["locked"] is True and state["timezone"] == zone.key)
    require(dt.datetime.fromisoformat(state["unlock_at"]) == dt.datetime(state["year"], 12, 31, tzinfo=zone))


def ready(obj, new):
    try:
        if not new:
            # RC1 has no Premiere support. Only its network namespace can reach health.
            pid = int(obj["State"]["Pid"])
            require(pid > 1 and not obj["NetworkSettings"].get("Ports"))
            code = ("import http.client; c=http.client.HTTPConnection('127.0.0.1',4110,timeout=2);"
                    "c.request('GET','/apis/web/v1/health');print(c.getresponse().status)")
            return inv.run("nsenter", "--target", str(pid), "--net", "/usr/bin/python3",
                           "-I", "-S", "-B", "-c", code) == "200"
        (key, host, port), = inv.ports(obj["NetworkSettings"]["Ports"])
        require(key == "4110/tcp" and host == "127.0.0.1" and int(port) not in (4110, 4111))
        if inv.health([(key, host, port)], int(port)) != 200:
            return False
        c = http.client.HTTPConnection(host, int(port), timeout=4)
        try:
            c.request("GET", "/apis/web/v1/wrapped/premiere")
            r = c.getresponse()
            require(r.status == 200)
            check_premiere(json.loads(r.read(4096)))
        finally:
            c.close()
        # An invalid synthetic identifier must be rejected before reaching the handler.
        c = http.client.HTTPConnection(host, int(port), timeout=4)
        try:
            c.request("GET", "/apis/web/v1/artist/invalid")
            require(c.getresponse().status == 401)
        finally:
            c.close()
        return True
    except (OSError, http.client.HTTPException, subprocess.CalledProcessError):
        return False


@contextmanager
def bridge(name):
    net = inv.docker("network", "create", "--driver", "bridge", "--label", LABEL+"="+name, name)
    try:
        info, = json.loads(inv.docker("network", "inspect", net))
        require(info["Id"] == net and info["Labels"][LABEL] == name and not info.get("Containers"))
        yield name
    finally:
        info, = json.loads(inv.docker("network", "inspect", net))
        require(info["Id"] == net and info["Labels"][LABEL] == name and not info.get("Containers"))
        inv.docker("network", "rm", net)


def boot(data, new, name, old_id, guard):
    network = name if new else "none"
    label = name + ("-upgrade" if new else "-rollback")
    scratch = data.parent/"scratch"
    scratch.mkdir(mode=0o700)
    for p in (data, data/DB, scratch):
        os.chown(p, 65532, 65532)
        os.chmod(p, 0o700 if p.is_dir() else 0o600)
    env = [v for k, value in settings(new).items() for v in ("--env", k+"="+value)]
    publish = ["--publish", "127.0.0.1::4110/tcp"] if new else []
    check_db(data/DB, 4)
    guard()
    cid = inv.docker("create", "--name", label, "--label", LABEL+"="+label, "--network", network,
                     "--platform=linux/arm64", "--pull=never", "--restart=no", "--user", "65532:65532",
                     "--cap-drop=ALL", "--security-opt=no-new-privileges", "--log-driver=none",
                     "--cpus=2", "--memory=1g", "--memory-swap=1g", "--pids-limit=256",
                     "--mount", f"type=bind,source={data},target=/etc/koito",
                     "--mount", f"type=bind,source={scratch},target=/scratch", *env, *publish,
                     NEW_IMAGE if new else old_id)
    try:
        def inspect():
            return inspect_copy(cid, label, new, data, scratch, network, old_id)
        require(inspect()["State"]["Status"] == "created")
        guard()
        inv.docker("start", cid)
        deadline = time.monotonic()+90
        while True:
            guard()
            obj = inspect()
            require(obj["State"]["Running"] and obj["RestartCount"] == 0)
            require(set(obj["NetworkSettings"]["Networks"]) == {network})
            if ready(obj, new):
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


def exercise(work, base, root, ids, guard):
    name = "koito-v050-" + secrets.token_hex(8)
    old_id = base[inv.RC]["Image"]
    bundle, receipt, files = backup(work, base, root, ids, guard)
    step("independent extraction and SQLite comparison")
    upgrade = extract(bundle, work/"upgrade", files)
    require(source(current(base)) == (root, ids))
    guard()
    write(work/"backup-verified.json", {"inventory_sha256": receipt})
    print("PASS · independent RC1 backup verified · inventory SHA-256", receipt, flush=True)
    step("immutable candidate image")
    candidate(guard)
    guard()
    step("isolated candidate startup, resource limits and Premiere status")
    zone = ZoneInfo("Europe/Berlin")
    now = dt.datetime.now(zone)
    require(now + dt.timedelta(minutes=5) < dt.datetime(now.year, 12, 31, tzinfo=zone))
    with bridge(name):
        boot(upgrade, True, name, old_id, guard)
    step("migration 020, event identities, catalog, accounts and saved editions")
    check_db(upgrade/DB, 20, bundle/DB)
    print("PASS · isolated upgrade and preservation", flush=True)
    guard()
    step("fresh RC1 recovery extraction")
    verify(bundle, receipt)
    rollback = extract(bundle, work/"rollback", files)
    require(not (rollback/DB).samefile(upgrade/DB))
    step("RC1 network-disabled rollback and schema 004 recovery")
    boot(rollback, False, name, old_id, guard)
    check_db(rollback/DB, 4, bundle/DB)
    guard()
    verify(bundle, receipt)
    require(source(current(base)) == (root, ids))
    print("PASS · independent rollback, original backup and source mount identities", flush=True)


def remote():
    os.umask(0o077)
    for sig in (signal.SIGHUP, signal.SIGTERM, signal.SIGINT, signal.SIGALRM):
        signal.signal(sig, snap.cancelled)
    signal.alarm(1200)
    require(os.geteuid() == 0 and platform.machine() == "aarch64")
    require(Path("/proc/device-tree/model").read_text().startswith("Raspberry Pi 4 Model B"))
    require(shutil.which("nsenter") and shutil.which("tar") and sys.stdin.isatty())
    require(sys.version_info >= (3, 11))
    srv, dev = snap.ssd()
    require(shutil.disk_usage(srv).free > snap.RESERVE+2048*MIB)
    require(inv.docker("info", "--format", "{{.Architecture}} {{.Driver}}") in
            ("aarch64 overlay2", "arm64 overlay2"))
    step("original Koito health, lifecycle and storage isolation")
    base = current()
    root, ids = source(base)
    work = Path(tempfile.mkdtemp(prefix="koito-staging-v050-", dir=srv))
    snap.check_private(work, dev, stat.S_IFDIR | 0o700)
    print("Private workspace ·", work, flush=True)
    os.environ["TMPDIR"] = os.environ["SQLITE_TMPDIR"] = str(work)
    watch = Watch(work, base)
    try:
        for obj in base.values():
            require(all(not inv.intersects(p, work) for p in inv.paths(obj)))
        step("shared-host headroom")
        with watch:
            exercise(work, base, root, ids, watch.check)
    finally:
        try:
            current(base)
        except Exception:
            sys.exit("STOP · existing Koito health or lifecycle could not be verified. Preserve workspace.")
        print("PASS · original Koito health, IDs, mounts and restart state unchanged", flush=True)
        if watch.reason:
            sys.exit("STOP · " + watch.reason + ". Preserve workspace.")
    signal.alarm(0)
    print("PASS · rehearsal complete. Backup and stopped copies retained. No service switched.")


def launcher():
    import base64
    import zlib
    modules = []
    for name, path in (("staging_inspect", inv.__file__), ("snapshot_source", snap.__file__)):
        modules.append(f"m=types.ModuleType('{name}');sys.modules[m.__name__]=m;exec({Path(path).read_text()!r},m.__dict__)")
    payload = "\n".join(["import types,sys", *modules, Path(__file__).read_text()])
    encoded = base64.b64encode(zlib.compress(payload.encode())).decode()
    inline = "import zlib,base64;exec(zlib.decompress(base64.b64decode("+repr(encoded)+")))"
    cmd = ('test "$(id -un)" = pi4 && test "$(printf %s "$SSH_CONNECTION" | cut -d " " -f 3)" = 192.168.178.24 '
           '|| exit 1; ulimit -c 0; exec sudo -- /usr/bin/python3 -I -S -B -u -c ' + shlex.quote(inline))
    return ["ssh", "-t", "-F", "/dev/null", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no",
            "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "PubkeyAuthentication=no",
            "-o", "ConnectTimeout=10", inv.TARGET, cmd]


if __name__ == "__main__":
    if "__file__" in globals():
        if len(sys.argv) != 1 or not sys.stdin.isatty() or not sys.stdout.isatty():
            sys.exit("Run interactively without arguments.")
        sys.exit(subprocess.call(launcher()))
    try:
        remote()
    except (Exception, KeyboardInterrupt):
        sys.exit("STOP · " + PHASE + " failed or interrupted. Preserve workspace. Details suppressed for privacy.")
