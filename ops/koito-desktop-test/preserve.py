"""Owner-only preservation of a stopped, completed Desktop TEST. Never start the API."""
import contextlib
import getpass
import json
import os
from pathlib import Path
import resource
import shutil
import signal
import sqlite3
import subprocess
import sys
import tempfile
import warnings

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import diagnose as d
import ingest as i
import review as r

require = d.require
WORK_FILES = ("identity.json", "session.json", "deferrals.json", "before.db")
REVIEW_FILES = ("identity.json", "review.json")
STREAM = "history-v4.ndjson"
INDEX = "recovery.json"


def directory(path):
    require(path.is_absolute() and path.is_dir() and path.resolve(strict=True) == path)
    return path


def prompt(label):
    with warnings.catch_warnings():
        warnings.simplefilter("error", getpass.GetPassWarning)
        value = getpass.getpass(label + " (hidden, absolute or ~/ path, no quotes): ")
    return directory(Path.home() / value[2:] if value.startswith("~/") else Path(value))


def copy_file(src, dst, expected=None):
    before = d.regular(src)
    with os.fdopen(os.open(src, os.O_RDONLY | os.O_NOFOLLOW), "rb") as data, dst.open("xb") as out:
        shutil.copyfileobj(data, out, 1024 * 1024)
        out.flush()
        os.fsync(out.fileno())
    require(i.checksum(dst) == (expected or i.checksum(src)) and before == d.regular(src))


def backup(db, src, dst, names):
    dst.mkdir(mode=0o700)
    (dst / "data").mkdir(mode=0o700)
    for name in names:
        copy_file(src / name, dst / name)
    # SQLite's backup API includes committed WAL pages. Never checkpoint the source.
    with contextlib.closing(sqlite3.connect(dst / "data/koito.db")) as copy:
        db.backup(copy)


@contextlib.contextmanager
def immutable(file):
    d.regular(file)
    for suffix in ("-wal", "-journal"):
        require(not os.path.lexists(str(file) + suffix))
    with contextlib.closing(sqlite3.connect(file.as_uri() + "?mode=ro&immutable=1", uri=True)) as db:
        db.row_factory = sqlite3.Row
        db.execute("PRAGMA query_only=ON")
        yield db


def check_recovery(bundle):
    original, work = bundle / "review", bundle / "committed"
    session = d.metadata(work / "session.json")
    for name, key in (("before.db", "backup"), ("identity.json", "identity"), ("deferrals.json", "ledger")):
        require(i.checksum(work / name) == session[key])
    record = json.loads((work / "deferrals.json").read_bytes())
    review = d.metadata(original / "review.json")
    saved = d.metadata(work / "identity.json")
    require(record["review"] == review and saved == d.metadata(original / "identity.json"))
    require(saved["source"] == record["source"] == d.SOURCE and saved["scope"] == review["scope"]
            and saved["manifest"] == review["manifest"] and review["policy"] == d.POLICY
            and review["approved"] is False)
    digest, files = r.verified_manifest(bundle / "verified")
    require(digest == review["manifest"])
    frozen = {entry["output_sha256"] for entry in files}
    for path in (original / "data/koito.db", work / "before.db", work / "data/koito.db"):
        with immutable(path) as db:
            stored = {row[0] for row in db.execute(
                "SELECT digest FROM spotify_plan_files WHERE plan=?", (review["plan"],))}
            require(stored == frozen)
            if path == work / "data/koito.db":
                i.reconcile(db, review, record["held"], session, final=True)
            else:
                i.integrity(db)
                report = d.validate(db, review)
                require(report["eligible"] == session["eligible"] and report["detected"] == session["detected"])
                require(i.fingerprint(db, review["plan"]) == session["facts"])


def inventory(bundle):
    result = {}
    for p in bundle.rglob("*"):
        require(not p.is_symlink() and not p.stat().st_mode & 0o077)
        if p.is_dir() or p == bundle / INDEX:
            continue
        result[p.relative_to(bundle).as_posix()] = i.checksum(p)
    return result


def verify(bundle):
    directory(bundle)
    require(not bundle.stat().st_mode & 0o077)
    index = json.loads(r.read_file(bundle / INDEX, 128 * 1024))
    require(index["source"] == d.SOURCE and index["format"] == "desktop-recovery-v1")
    require(index["files"] == inventory(bundle))
    check_recovery(bundle)
    return STREAM in index["files"]


def preserve(home, verified, parent):
    directory(verified)
    directory(parent)
    original, work = home / d.STATE, home / i.WORK
    require(all(not parent.is_relative_to(src) for src in (original, work, verified)))
    r.check_disk(parent)
    with d.stopped_database(home) as (review_db, review), d.locked_database(work, WORK_FILES) as committed:
        require(i.checksum(verified / "manifest.json") == review["manifest"])
        digest, files = r.verified_manifest(verified)
        require(digest == review["manifest"])
        required = sum(db.execute("PRAGMA page_count").fetchone()[0] *
                       db.execute("PRAGMA page_size").fetchone()[0] for db in (review_db, committed))
        required += sum((work / name).stat().st_size for name in WORK_FILES)
        required += sum((verified / "audio" / entry["file"]).stat().st_size for entry in files)
        require(shutil.disk_usage(parent).free > required + (2 << 30))
        bundle = Path(tempfile.mkdtemp(dir=parent, prefix="koito-preserved-"))
        print("New private directory · " + bundle.name)
        print("Copying the stopped SQLite snapshots and private recovery files…")
        backup(review_db, original, bundle / "review", REVIEW_FILES)
        backup(committed, work, bundle / "committed", WORK_FILES)
        target = bundle / "verified"
        (target / "audio").mkdir(parents=True, mode=0o700)
        copy_file(verified / "manifest.json", target / "manifest.json", digest)
        for item in files:
            name = item["file"]
            copy_file(verified / "audio" / name, target / "audio" / name, item["output_sha256"])
        require(r.verified_manifest(verified) == (digest, files))
    print("Checking the saved plan, ledger, account, exact committed identities and database integrity…")
    check_recovery(bundle)
    files = inventory(bundle)
    print("Creating and reading back portable v4 locally…")
    # No private paths in argv. The helper sees only the new snapshot as its cwd.
    with tempfile.TemporaryDirectory(dir=bundle) as scratch:
        result = subprocess.run([ROOT / "export-snapshot"], cwd=bundle, env={
            "TMPDIR": scratch, "SQLITE_TMPDIR": scratch, "HOME": scratch,
        }, stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    if result.returncode == 0:
        files[STREAM] = i.checksum(bundle / STREAM)
    elif (bundle / STREAM).exists():
        partial = bundle / "unverified.partial"
        (bundle / STREAM).rename(partial)
        files[partial.name] = i.checksum(partial)
    require(files == inventory(bundle))
    r.store(bundle / INDEX, dict(format="desktop-recovery-v1", source=d.SOURCE, files=files))
    return bundle, result.returncode == 0


def main():
    try:
        os.umask(0o077)
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        for sig in (signal.SIGTERM, signal.SIGHUP):
            signal.signal(sig, signal.default_int_handler)
        require(__debug__ and sys.stdin.isatty() and (ROOT / "SOURCE").read_text().strip() == d.SOURCE)
        if sys.argv[1:] == ["preserve"]:
            verified = prompt("Frozen sanitizer verified/ directory")
            parent = prompt("Existing private local backup parent")
            _, complete = preserve(Path.home(), verified, parent)
        else:
            require(sys.argv[1:] == ["verify-preservation"])
            complete = verify(prompt("Preserved bundle directory"))
        if not complete:
            print("STOP · Recovery files verified, portable v4 unavailable. Keep the bundle. Do not transfer.")
            return 1
        print("Verified · Recovery snapshots, canonical files, deferrals and portable v4. TEST stayed stopped.")
        return 0
    except (Exception, KeyboardInterrupt):
        print("STOP · Preservation incomplete. Keep all originals. Never use an unverified copy.", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
