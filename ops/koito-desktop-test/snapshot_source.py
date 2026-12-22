"""Read-only SQLite source helper. Sent inline by snapshot_prod, never installed."""
from contextlib import closing
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import signal
import sqlite3
import stat
import subprocess
import sys
import tempfile
import time

BLOCK = 1024 * 1024
RESERVE = 4 * 1024**3
STORAGE, VERIFICATION, INTERRUPTED, TRANSFER = 70, 71, 72, 73


class StorageError(ValueError):
    pass


def storage(condition):
    if not condition:
        raise StorageError("unsafe or insufficient storage")


def check_volume(parent, device, mounts):
    storage(stat.S_ISBLK(device.st_mode) and parent.st_dev == device.st_rdev)
    storage(stat.S_ISDIR(parent.st_mode) and parent.st_uid == 0 and not parent.st_mode & 0o022)
    # /srv usually belongs to the root filesystem. Reject redirected subtrees.
    candidates = [row for row in map(str.split, mounts) if len(row) > 5 and row[4] in ("/", "/srv")]
    direct = [row for row in candidates if row[4] == "/srv"]
    active = direct or [row for row in candidates if row[4] == "/"]
    storage(len(active) == 1)
    row = active[0]
    storage(row[2] == f"{os.major(parent.st_dev)}:{os.minor(parent.st_dev)}")
    storage(row[3] == "/" and "rw" in row[5].split(",") and row[-4:-2] == ["-", "ext4"])


def ssd():
    root = Path("/srv")
    storage(os.geteuid() == 0 and root.resolve(strict=True) == root)
    parent = root.lstat()
    with open("/proc/self/mountinfo", encoding="ascii", errors="replace") as mounts:
        check_volume(parent, Path("/dev/sda2").stat(), mounts)
    storage(not os.statvfs(root).f_flag & os.ST_RDONLY)
    return root, parent.st_dev


def check_private(path, device, mode):
    info = path.lstat()
    storage(info.st_uid == os.geteuid() and info.st_dev == device and info.st_mode == mode)


def require(condition):
    if not condition:
        raise ValueError("snapshot refused")


def locate(info, proc=Path("/proc")):
    state = info["State"]
    require(info["Name"] == "/koito" and state["Status"] == "running" and state["Pid"] > 0)
    require(re.fullmatch(r"sha256:[0-9a-f]{64}", info["Image"]))
    config = "/etc/koito"
    for entry in info["Config"]["Env"]:
        key, _, value = entry.partition("=")
        if key == "KOITO_CONFIG_DIR" and value:
            config = value
        if key == "KOITO_DATABASE_URL":
            require(not value)
    inside = Path(config) / "koito.db"
    require(inside.is_absolute() and ".." not in inside.parts)
    mounts = [(Path(m["Destination"]), m) for m in info["Mounts"]
              if inside.is_relative_to(m["Destination"])]
    dest, mount = max(mounts, key=lambda item: len(item[0].parts))
    require(mount["Type"] in ("bind", "volume") and dest != inside)
    path = Path(mount["Source"]) / inside.relative_to(dest)
    require(path.is_absolute() and path.resolve(strict=True) == path and path.is_file())
    process = proc / str(state["Pid"])
    live = process / "root" / inside.relative_to("/")
    for suffix in ("", "-wal", "-shm"):
        host = path.with_name(path.name + suffix)
        require(host.is_file() and not host.is_symlink() and
                host.samefile(live.with_name(live.name + suffix)))
    # A configured mount alone could point to a dormant database.
    stat = path.stat()
    for fd in (process / "fd").iterdir():
        try:
            if os.path.samestat(stat, fd.stat()):
                return (path, stat.st_dev, stat.st_ino, info["Id"], state["Pid"],
                        state["StartedAt"], info["Image"])
        except FileNotFoundError:
            continue
    raise ValueError("inactive source")


def production():
    raw = subprocess.check_output(
        ["/usr/bin/docker", "--host", "unix:///var/run/docker.sock",
         "container", "inspect", "koito"], stderr=subprocess.DEVNULL, timeout=10)
    info, = json.loads(raw)
    return locate(info)


def reader(path, *, standalone=False):
    uri = path.as_uri() + "?mode=ro" + ("&immutable=1" if standalone else "")
    db = sqlite3.connect(uri, uri=True, timeout=1)
    db.execute("PRAGMA query_only=ON")
    db.execute("PRAGMA trusted_schema=OFF")
    return db


def owner(db):
    require(db.execute("SELECT count(*) FROM users").fetchone() == (1,))
    db.execute("SELECT track_id, listened_at, user_id FROM listens LIMIT 0")
    db.execute("SELECT id FROM tracks LIMIT 0")
    version, applied = db.execute(
        "SELECT version_id,is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1").fetchone()
    require(type(version) is int and version > 0 and applied == 1)
    return version


def verify(path):
    with closing(reader(path, standalone=True)) as db:
        version = owner(db)
        require(db.execute("PRAGMA integrity_check").fetchall() == [("ok",)])
        require(db.execute("PRAGMA foreign_key_check").fetchone() is None)
        require(db.execute("""SELECT 1 FROM listens l WHERE NOT EXISTS
            (SELECT 1 FROM users u WHERE u.id=l.user_id) LIMIT 1""").fetchone() is None)
        return version


def backup(source, target):
    # No explicit read transaction. Yield between steps so writers can make progress.
    with closing(reader(source)) as db:
        require(db.execute("PRAGMA journal_mode").fetchone() == ("wal",))
        version = owner(db)
        page = db.execute("PRAGMA page_size").fetchone()[0]
        size = page * db.execute("PRAGMA page_count").fetchone()[0]
        storage(shutil.disk_usage(target.parent).free > RESERVE + 2 * size)
        deadline = time.monotonic() + 300

        def progress(status, remaining, total):
            if time.monotonic() >= deadline:
                raise InterruptedError()
            storage(total * page <= 2 * size and shutil.disk_usage(target.parent).free > RESERVE)
            if status == sqlite3.SQLITE_OK:
                time.sleep(0.005)

        target.touch(mode=0o600, exist_ok=False)
        check_private(target, target.parent.stat().st_dev, stat.S_IFREG | 0o600)
        with closing(sqlite3.connect(target)) as copy:
            db.backup(copy, pages=128, progress=progress, sleep=0.1)
            require(copy.execute("PRAGMA journal_mode=DELETE").fetchone() == ("delete",))
    require(not any(target.parent.glob(target.name + "-*")))
    require(verify(target) == version)


def send(stream, image, out):
    digest = hashlib.sha256()
    size = os.fstat(stream.fileno()).st_size
    out.write(f"KOITO1 {size} {image}\n".encode("ascii"))
    while chunk := stream.read(BLOCK):
        digest.update(chunk)
        out.write(chunk)
    out.write(digest.hexdigest().encode("ascii") + b"\n")
    out.flush()


def cancelled(*_):
    raise InterruptedError()


def snapshot(out):
    scratch, device = ssd()
    live = production()
    storage(not scratch.is_relative_to(live[0].parent) and not scratch.samefile(live[0].parent))
    with tempfile.TemporaryDirectory(prefix="koito-snapshot-", dir=scratch) as tmp:
        directory = Path(tmp)
        check_private(directory, device, stat.S_IFDIR | 0o700)
        path = directory / "snapshot.db"
        backup(live[0], path)
        check_private(path, device, stat.S_IFREG | 0o600)
        require(production() == live)
        with path.open("rb") as stream:
            path.unlink()
            send(stream, live[-1], out)


def failure_code(error):
    if isinstance(error, (InterruptedError, KeyboardInterrupt, subprocess.TimeoutExpired)):
        return INTERRUPTED
    if isinstance(error, BrokenPipeError):
        return TRANSFER
    sqlite_code = getattr(error, "sqlite_errorcode", 0) & 255
    if isinstance(error, (StorageError, OSError)) or sqlite_code in (
            sqlite3.SQLITE_FULL, sqlite3.SQLITE_IOERR, sqlite3.SQLITE_CANTOPEN, sqlite3.SQLITE_READONLY):
        return STORAGE
    return VERIFICATION


if __name__ == "__main__":
    try:
        os.umask(0o077)
        os.nice(10)
        for sig in (signal.SIGHUP, signal.SIGTERM, signal.SIGINT, signal.SIGALRM):
            signal.signal(sig, cancelled)
        signal.alarm(900)
        snapshot(sys.stdout.buffer)
    except BaseException as error:
        sys.exit(failure_code(error))
