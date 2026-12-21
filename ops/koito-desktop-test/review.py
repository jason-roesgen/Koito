"""Phase 6.4.2. Owner-operated plan preparation only, with no writer opt-in."""
import contextlib
import datetime as dt
import fcntl
import getpass
import hashlib
import json
import math
import os
from pathlib import Path
import re
import secrets
import shutil
import signal
import sqlite3
import stat
import subprocess
import sys
import tempfile
import time
import warnings
from zoneinfo import ZoneInfo

# run.sh supplies just the local helpers in the private, pinned build.
ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import sanitize_spotify as sanitizer
from rehearse import Server, SP, WEB

SOURCE = "537492093811271a726e665f29cf93ae951087a5"
LABEL = "Private desktop review"
STATE = ".koito-jr-desktop-test"
RESERVE = 12 * 1024**3


class Stop(Exception):
    """Only fixed messages, never server or filesystem text."""


def require(ok, message="Private verification failed. No execution was requested."):
    if not ok:
        raise Stop(message)


def read_file(path, limit):
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK), "rb") as file:
        info = os.fstat(file.fileno())
        require(stat.S_ISREG(info.st_mode) and info.st_uid == os.getuid() and info.st_nlink == 1)
        data = file.read(limit + 1)
        require(0 < len(data) == info.st_size <= limit)
        return data


def sha(data):
    return hashlib.sha256(data).hexdigest()


class Progress:
    def __init__(self, label):
        self.label = label
        self.started = time.monotonic()
        self.last = 0
        print(label + "…")

    def update(self, done, total):
        if not 0 < done <= total:
            return
        # Only coarse processing progress, never underlying sizes, counts or times of plays.
        fraction = done / total
        bucket = int(fraction * 10)
        if bucket <= self.last:
            return
        self.last = bucket
        if bucket == 10:
            print(f"{self.label} 100% · finalizing…")
            return
        remaining = (time.monotonic() - self.started) * (1 - fraction) / fraction
        eta = f"about {math.ceil(remaining/60)} min" if remaining >= 60 else "under a minute"
        print(f"{self.label} {bucket * 10}% · estimated processing time left for this step: {eta}")


def audio_bytes(directory, item):
    data = read_file(directory / "audio" / item["file"], sanitizer.MAX_FILE)
    require(sha(data) == item["output_sha256"], "Audio digest mismatch. Stop and check the frozen set.")
    return data


def verified_manifest(directory):
    require(directory.is_absolute() and directory.resolve(strict=True) == directory)
    audio = directory / "audio"
    require(audio.is_dir() and not audio.is_symlink())
    raw = read_file(directory / "manifest.json", 128 * 1024)
    manifest = json.loads(raw, object_pairs_hook=sanitizer.unique_object)
    require(set(manifest) == {"profile", "files"} and manifest["profile"] == sanitizer.PROFILE)
    require(raw == (json.dumps(manifest, sort_keys=True, indent=2) + "\n").encode(),
            "Expected the unchanged profile-v1 manifest.")
    files = manifest["files"]
    require(type(files) is list and 0 < len(files) <= sanitizer.MAX_FILES)
    forward, reverse = {}, {}
    for index, item in enumerate(files, 1):
        require(set(item) == {"file", "input_sha256", "output_sha256"})
        require(item["file"] == f"Streaming_History_Audio_{index:04d}.json")
        source, output = item["input_sha256"], item["output_sha256"]
        require(all(re.fullmatch("[0-9a-f]{64}", key) for key in (source, output)))
        require(forward.setdefault(source, output) == output and reverse.setdefault(output, source) == source)
    require({p.name for p in audio.iterdir()} == {item["file"] for item in files},
            "The selected directory does not match the sanitizer manifest.")
    # Check the complete set before parsing any JSON history or starting the API.
    for item in files:
        audio_bytes(directory, item)
    return sha(raw), files


def verify(directory):
    manifest, files = verified_manifest(directory)
    progress = Progress("Validating canonical files")
    rows = 0
    for index, item in enumerate(files, 1):
        data = audio_bytes(directory, item)
        parsed = sanitizer.parse(data)
        require(all(row.keys() <= sanitizer.KEEP for row in parsed)
                and sanitizer.render(parsed) == data, "Expected exact profile-v1 sanitized bytes.")
        item["records"] = len(parsed)
        rows += len(parsed)
        require(rows <= sanitizer.MAX_ROWS, "The verified set exceeds the draft limit.")
        del parsed
        progress.update(index, len(files))
    return manifest, files


def store(path, value):
    with tempfile.NamedTemporaryFile(dir=path.parent, mode="w", delete=False) as tmp:
        json.dump(value, tmp, sort_keys=True)
        tmp.flush()
        os.fsync(tmp.fileno())
    os.replace(tmp.name, path)


def private_dir(path):
    path.mkdir(mode=0o700, exist_ok=True)
    info = path.lstat()
    require(stat.S_ISDIR(info.st_mode) and info.st_uid == os.getuid() and info.st_mode & 0o077 == 0,
            "Desktop TEST requires its own private directory.")


def check_disk(path):
    fs = subprocess.check_output(["findmnt", "-n", "-T", str(path), "-o", "FSTYPE"],
                                 stderr=subprocess.DEVNULL, text=True).strip()
    require(fs and fs not in {"tmpfs", "ramfs", "nfs", "nfs4", "cifs", "smb3", "fuse.sshfs"},
            "Desktop TEST requires private durable local storage.")
    require(shutil.disk_usage(path).free >= RESERVE, "Insufficient space for the desktop planning reserve.")


def check_uncommitted(db):
    db.execute("PRAGMA query_only=ON")
    for table in ("listens", "tracks", "spotify_executions"):
        require(not db.execute("SELECT 1 FROM " + table + " LIMIT 1").fetchone(),
                "TEST is no longer an empty review instance. Keep it intact.")
    require(not db.execute("SELECT 1 FROM spotify_import_plans WHERE approved_at IS NOT NULL LIMIT 1").fetchone())


@contextlib.contextmanager
def workspace(home, manifest):
    base = home / STATE
    private_dir(base)
    lock = os.open(base, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        check_disk(base)
        config = base / "identity.json"
        if not any(base.iterdir()):
            store(config, {"source": SOURCE, "manifest": manifest, "password": secrets.token_hex(32)})
        saved = json.loads(read_file(config, 4096))
        require(saved["manifest"] == manifest and saved["source"] == SOURCE,
                "This TEST instance is bound to a different manifest or build. Keep it intact.")
        require(re.fullmatch("[0-9a-f]{64}", saved["password"]))
        for folder in (base / "data", base / "scratch"):
            private_dir(folder)
            require(folder.stat().st_dev == base.stat().st_dev)
        require(not any(p.is_symlink() for p in (base / "data").iterdir()))
        require(not (base / "data/import").exists() or not any((base / "data/import").iterdir()))
        require("scope" not in saved or (base / "data/koito.db").is_file(),
                "Existing scope has lost its database. Recover the matching private backup.")
        os.environ["SQLITE_TMPDIR"] = str(base / "scratch")
        database = base / "data/koito.db"
        if database.exists():
            require(database.is_file() and database.stat().st_nlink == 1)
            with contextlib.closing(sqlite3.connect(database.as_uri() + "?mode=ro", uri=True)) as db:
                check_uncommitted(db)
        yield base, saved
    finally:
        os.close(lock)


class ReviewServer(Server):
    def lock(self):
        state = self.premiere_status()
        remaining = dt.datetime.fromisoformat(state["unlock_at"]) - dt.datetime.fromisoformat(state["server_time"])
        require(remaining.total_seconds() > 60, "Premiere boundary too close. Stopping safely.")

    def check_disabled(self):
        # Confirm the server-side gate on an impossible plan, never call start.
        result = self.call(SP + "/plans/disposable/execution/cancel", {"revision": 1}, 403)
        require(result["error"] == "Spotify execution is disabled")

    def call(self, path, body=None, status=200, *, method=None, **options):
        verb = method or ("POST" if body is not None else "GET")
        # No Wrapped reports, analytics, decisions, challenges, confirmations or writes to listens.
        allowed = {
            "GET": [WEB + "/health", WEB + "/wrapped/premiere", SP + "/accounts",
                    SP + "/plans/[0-9a-f-]+(/files)?"],
            "POST": [WEB + "/login", SP + "/accounts", SP + "/drafts", SP + "/drafts/[0-9a-f-]+/(files|plan)",
                     SP + "/plans/disposable/execution/cancel"],
            "DELETE": [SP + "/drafts/[0-9a-f-]+"],
        }
        require(not self.writer and any(re.fullmatch(pattern, path) for pattern in allowed.get(verb, [])))
        return super().call(path, body, status, method=verb, **options)

    def scope(self, saved):
        accounts = self.call(SP + "/accounts") or []
        if not accounts and "scope" not in saved:
            accounts = [self.call(SP + "/accounts", {"label": LABEL}, 201)]
        require(len(accounts) == 1 and accounts[0]["label"] == LABEL)
        scope = accounts[0]["id"]
        require(re.fullmatch("[a-f0-9]{32}", scope) and scope == saved.get("scope", scope))
        if "scope" not in saved:
            saved["scope"] = scope
            store(self.path / "identity.json", saved)
        return scope

    def prepare(self, scope, policy, directory, files):
        request = {"account": scope, "policy": policy}
        draft = SP + "/drafts/" + self.call(SP + "/drafts", request, 201)["id"]
        receipts = {}
        try:
            progress = Progress("Staging verified bytes")
            for index, item in enumerate(files, 1):
                data = audio_bytes(directory, item)
                response = self.call(draft + "/files", data, timeout=100)
                key = item["output_sha256"]
                expected = {"sha256": key, "bytes": len(data), "records": item["records"], "repeated": False}
                require(response == expected | {"repeated": key in receipts}, "Draft receipt mismatch.")
                receipts[key] = expected
                progress.update(index, len(files))
            self.lock()
            progress = Progress("Analyzing for review")
            terminal = None

            def receive(message):
                nonlocal terminal
                require(terminal is None)
                if set(message) == {"progress"}:
                    update = message["progress"]
                    progress.update(update["analyzed"], update["eligible"])
                else:
                    require(set(message) == {"report"}, "Analysis incomplete. Keep the same verified files.")
                    terminal = message["report"]

            self.call(draft + "/plan", method="POST", timeout=750, on_line=receive)
            require(terminal and terminal.get("plan_id"), "No complete plan received.")
        finally:
            self.call(draft, method="DELETE", status=204)
        print("Checking the saved plan and file identities…")
        route = SP + "/plans/" + terminal["plan_id"]
        plan = self.call(route)
        require(plan["account"] == scope and plan["policy"] == policy and not plan["approved"] and not plan["stale"])
        require(self.call(route + "/files") == [receipts[k] for k in sorted(receipts)])
        report = plan["report"]
        require(terminal == report | {"plan_id": plan["id"]})
        require(report["files"] == len(receipts))
        require(report["detected"] == sum(row["records"] for row in receipts.values()))
        require(report["detected"] == report["eligible"] + sum(report["excluded"].values()))
        require(report["eligible"] == sum(report[k] for k in ("new", "recognized", "review", "repeated")))
        require(report["eligible"] == sum(plan[k] for k in ("keep", "unresolved", "excluded", "replays")))
        self.lock()
        self.check_disabled()
        return plan


def audit(base, plan, files):
    # Read the stopped TEST database only. Compare neighboring exported and
    # validated offline seconds for the same recording across distinct ordinals.
    with contextlib.closing(sqlite3.connect((base / "data/koito.db").as_uri() + "?mode=ro", uri=True)) as db:
        check_uncommitted(db)
        report = plan["report"]
        limits = {item["output_sha256"]: item["records"] for item in files}
        progress = Progress("Checking pending identities")
        count = 0
        rows = db.execute("""
            SELECT file_digest, ordinal, occurrence_id, portable_origin, execution_outcome
            FROM spotify_plan_occurrences o JOIN spotify_plan_groups g ON g.id=o.group_id
            WHERE g.plan=?""", (plan["id"],))
        for digest, ordinal, occurrence, origin, outcome in rows:
            require(outcome == "pending" and 1 <= ordinal <= limits[digest])
            seed = f"{plan['account']}:{digest}:{ordinal}".encode()
            require(occurrence == sha(b"koito:spotify:occurrence:v1:" + seed)[:32])
            require(origin == sha(b"koito:spotify:portable:v1:" + seed)[:32])
            count += 1
            progress.update(count, report["eligible"])
        require(count == report["eligible"])
        print("Screening exported and offline timestamps for possible overlaps…")
        nearby = db.execute("""
          WITH instants AS (
            SELECT g.recording, o.occurrence_id, o.second AS t
            FROM spotify_plan_occurrences o JOIN spotify_plan_groups g ON g.id=o.group_id WHERE g.plan=?1
            UNION ALL
            SELECT g.recording, o.occurrence_id, o.offline_second
            FROM spotify_plan_occurrences o JOIN spotify_plan_groups g ON g.id=o.group_id
            WHERE g.plan=?1 AND o.offline_second IS NOT NULL
          ), neighbors AS (
            SELECT occurrence_id, lag(occurrence_id) OVER w AS previous, t-lag(t) OVER w AS gap
            FROM instants WINDOW w AS (PARTITION BY recording ORDER BY t, occurrence_id)
          )
          SELECT 1 FROM neighbors WHERE previous<>occurrence_id AND gap<=2 LIMIT 1
        """, (plan["id"],)).fetchone()
    return {
        "eligibility exclusions": bool(report["excluded"]),
        "duplicate files or replay candidates": len(limits) != len(files) or any(report[k] for k in
            ("repeated", "recognized", "legacy_matches")),
        "ambiguous occurrence evidence": bool(report["evidence_ambiguity"]),
        "catalog decisions": bool(plan["unresolved"]),
        "possible timestamp overlap": bool(nearby or report["same_second"] or report["cross_source"]),
    }


def choose_policy():
    print("Review policy only. The writer stays disabled and the plan remains unapproved.")
    print("completed = trackdone even without measured time · positive = any positive measured time")
    print("minimum = measured time at or above your chosen threshold")
    choice = input("Choose completed, positive, or minimum (whole seconds). Enter to cancel: ").strip()
    require(choice in {"completed", "positive", "minimum"}, "No valid policy selected.")
    seconds = 0
    if choice == "minimum":
        value = input("Minimum seconds: ").strip()
        require(re.fullmatch("[0-9]{1,6}", value) and 1 <= int(value) <= 604800, "Invalid threshold.")
        seconds = int(value)
    return {"mode": choice, "minimum_ms": seconds * 1000}


def review(directory, home):
    base = home.resolve(strict=True) / STATE
    require(not directory.is_relative_to(base) and not base.is_relative_to(directory))
    print("Verifying profile and all file digests before processing…")
    manifest, files = verify(directory)
    policy = choose_policy()
    require((ROOT / "SOURCE").read_text().strip() == SOURCE)
    with workspace(home, manifest) as (base, saved):
        server = ReviewServer(base)
        server.password = saved["password"]
        now = dt.datetime.now(ZoneInfo("Europe/Berlin"))
        remaining = dt.datetime(now.year, 12, 31, tzinfo=now.tzinfo).timestamp() - time.time()
        require(remaining > 3600, "Too close to or past premiere. No TEST startup.")
        print("Starting private loopback TEST. Allow several minutes. Analysis has a 12-minute deadline.")
        signal.alarm(45 * 60)
        try:
            with server:
                scope = server.scope(saved)
                plan = server.prepare(scope, policy, directory, files)
                print("Stopping TEST and checking SQLite integrity…")
        finally:
            signal.alarm(0)
        require(sha(read_file(directory / "manifest.json", 128 * 1024)) == manifest)
        for item in files:
            audio_bytes(directory, item)
        flags = audit(base, plan, files)
        store(base / "review.json", {"plan": plan["id"], "revision": plan["revision"],
              "scope": scope, "manifest": manifest, "policy": policy, "expires_at": plan["expires_at"],
              "checks": flags, "cross_source": "not assessed", "approved": False})
    for label, flagged in flags.items():
        print(label + (": review needed" if flagged else ": no flag"))
    print("Flags do not prove duplication. No automatic overlap decisions were made.")
    print("Cross-source comparison pending. No destination history was accessed.")
    print("STOP · Unapproved review saved. No listening events committed. TEST is stopped.")


def main():
    try:
        require(__debug__ and len(sys.argv) == 1 and sys.stdin.isatty(), "Use a private interactive terminal.")
        os.umask(0o077)
        signal.signal(signal.SIGTERM, signal.default_int_handler)
        signal.signal(signal.SIGHUP, signal.default_int_handler)
        signal.signal(signal.SIGALRM, signal.default_int_handler)
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            value = getpass.getpass("Path to the sanitizer's verified directory (hidden, no quotes): ")
        home = Path.home()
        directory = home / value[2:] if value.startswith("~/") else Path(value)
        review(directory, home)
        return 0
    except Stop as error:
        print("STOP:", error, file=sys.stderr)
    except KeyboardInterrupt:
        print("Stopped. Keep the verified files and private TEST state intact.", file=sys.stderr)
    except Exception:
        print("STOP: private review incomplete. Check the verified path, available storage and draft limits.",
              file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
