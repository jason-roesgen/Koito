"""Owner-only Desktop TEST. Default mode prepares a private copy without starting Koito."""
import contextlib
import datetime as dt
import fcntl
import hashlib
import json
import os
from pathlib import Path
import resource
import select
import shutil
import signal
import sqlite3
import sys
import tempfile
import time
from zoneinfo import ZoneInfo

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
import diagnose as d
import review as r
from rehearse import Server, SP

WORK = ".koito-jr-desktop-import"
require = d.require


def checksum(path):
    d.regular(path)
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def integrity(db):
    require(db.execute("PRAGMA integrity_check").fetchone()[0] == "ok")
    require(not db.execute("PRAGMA foreign_key_check").fetchone())
    require(tuple(db.execute("SELECT version_id,is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1")
                  .fetchone()) == (20, 1))


def fingerprint(db, plan):
    # Exclude only mutable membership, review actions and execution outcome.
    # Sort fixed-size hashes instead of sorting private labels and evidence in SQLite.
    rows = db.execute("""
        SELECT g.recording,g.title,g.artist,g.album,g.flags,g.suggested_track,
               o.file_digest,o.ordinal,o.occurrence_id,o.portable_origin,o.candidate,o.evidence,
               o.second,o.nanos,o.measured_ms,o.possible_replay_key,o.spotify_timestamp_evidence
        FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
        WHERE g.plan=?""", (plan,))
    hashes = [hashlib.sha256(json.dumps(tuple(row), separators=(",", ":")).encode()).digest()
              for row in rows]
    hashes.sort()
    result = hashlib.sha256()
    for value in hashes:
        result.update(value)
    return result.hexdigest()


def partition(db, review, holds):
    """Refine only pending, untouched groups on an offline working copy."""
    plan = review["plan"]
    db.execute("PRAGMA foreign_keys=ON")
    db.execute("BEGIN IMMEDIATE")
    with db:
        report = d.validate(db, review)
        require(review["revision"] == 1 and review["expires_at"] > time.time())
        before = fingerprint(db, plan)
        rows = db.execute("""SELECT id,decision,selected_track,suggested_track,target_flags,observations
                             FROM spotify_plan_groups WHERE plan=?""", (plan,)).fetchall()
        require(all(decision == "review" and selected is None and suggested is None and not target
                    for _, decision, selected, suggested, target, _ in rows))
        sizes = {row[0]: row[-1] for row in rows}
        pending = {}
        ledger = {}
        for group, file, ordinal, key, origin in db.execute("""
                SELECT g.id,o.file_digest,o.ordinal,o.occurrence_id,o.portable_origin
                FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
                WHERE g.plan=?""", (plan,)):
            if key in holds:
                require(key not in ledger)
                ledger[key] = dict(file=file, ordinal=ordinal, origin=origin, reasons=holds[key])
                pending.setdefault(group, []).append((group, file, ordinal))
        require(ledger.keys() == holds.keys() and len(ledger) < report["eligible"])
        # Neither an action nor an approval is written here. The clone retains all
        # native review flags. The API will decide each resulting group separately.
        for group, members in pending.items():
            if len(members) == sizes[group]:
                continue
            require(0 < len(members) < sizes[group])
            new = db.execute("""INSERT INTO spotify_plan_groups
                (plan,recording,title,artist,album,flags,observations,decision)
                SELECT plan,recording,title,artist,album,flags,?,'review'
                FROM spotify_plan_groups WHERE id=? AND plan=? AND flags=2""",
                (len(members), group, plan))
            require(new.rowcount == 1)
            db.executemany("""UPDATE spotify_plan_occurrences SET group_id=?
                WHERE group_id=? AND file_digest=? AND ordinal=? AND execution_outcome='pending'""",
                ((new.lastrowid, *member) for member in members))
            db.execute("UPDATE spotify_plan_groups SET observations=observations-? WHERE id=?",
                       (len(members), group))
        changed = db.execute("""UPDATE spotify_import_plans SET revision=revision+1,
                challenge_hash=NULL,challenge_expires=NULL WHERE id=? AND revision=? AND approved_at IS NULL
                AND challenge_hash IS NULL AND retired=0 AND catalog_stale=0 AND history_stale=0 AND expires_at>?""",
                (plan, review["revision"], int(time.time())))
        require(changed.rowcount == 1 and before == fingerprint(db, plan))
        d.validate(db, review | {"revision": review["revision"] + 1})
        actions(db, plan, ledger)
    return before, ledger


def actions(db, plan, ledger):
    """No mixed membership, no default keep, and no silent change to a previous decision."""
    targets = {}
    seen = set()
    sizes = {}
    for group, key, digest, ordinal, origin, outcome in db.execute("""
            SELECT g.id,o.occurrence_id,o.file_digest,o.ordinal,o.portable_origin,o.execution_outcome
            FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id WHERE g.plan=?""", (plan,)):
        action = "exclude" if key in ledger else "new_recording"
        if key in ledger:
            item = ledger[key]
            require((digest, ordinal, origin) == (item["file"], item["ordinal"], item["origin"]))
            require(outcome == "pending" and key not in seen)
            seen.add(key)
        require(targets.setdefault(group, action) == action)
        sizes[group] = sizes.get(group, 0) + 1
    require(seen == ledger.keys())
    remaining = []
    for group, flags, current, count, selected, target in db.execute("""
            SELECT id,flags,decision,observations,selected_track,target_flags
            FROM spotify_plan_groups WHERE plan=? ORDER BY id""", (plan,)):
        require(count == sizes[group] and selected is None and not target)
        action = targets[group]
        require(action == "exclude" or flags == 2)
        require(current in ("review", action))
        if current == "review":
            remaining.append((group, action))
    return remaining, len(targets)


def prepare(home):
    dest = home / WORK
    with d.stopped_database(home) as (db, review):
        report = d.validate(db, review)
        plan = review["plan"]
        print("Screening the stopped review. No API or writer will start.")
        holds = d.deferrals(db, plan, *d.screen(db, plan))
        print("Revised observation-level hold footprint · " + d.band(len(holds), report["eligible"]))
        if review["expires_at"] <= time.time():
            print("STOP · Expired review. Restage the frozen set with the same scope and policy before preparation.")
            return False
        if dest.exists() or dest.is_symlink():
            print("STOP · Existing import workspace preserved. Do not replace an in-progress job.")
            return False
        r.check_disk(home)
        tmp = Path(tempfile.mkdtemp(dir=home, prefix=".koito-preparing-"))
        try:
            r.private_dir(tmp / "data")
            r.private_dir(tmp / "scratch")
            saved = tmp / "before.db"
            print("Verifying a private SQLite backup…")
            with contextlib.closing(sqlite3.connect(saved)) as backup:
                db.backup(backup)
                backup.row_factory = sqlite3.Row
                integrity(backup)
                require(d.validate(backup, review) == report)
                require(fingerprint(backup, plan) == fingerprint(db, plan))
            identity = d.metadata(home / d.STATE / "identity.json")
            require(identity["scope"] == review["scope"] and identity["manifest"] == review["manifest"])
            r.store(tmp / "identity.json", identity)
            work = tmp / "data/koito.db"
            shutil.copyfile(saved, work)
            digest = checksum(saved)
            require(digest == checksum(work))
            saved.chmod(0o400)
            print("Separating held observations and checking unchanged evidence…")
            with contextlib.closing(sqlite3.connect(work)) as copy:
                copy.row_factory = sqlite3.Row
                facts, ledger = partition(copy, review, holds)
                integrity(copy)
            r.store(tmp / "deferrals.json", dict(source=d.SOURCE, review=review, held=ledger))
            r.store(tmp / "session.json", dict(backup=digest, facts=facts,
                    ledger=checksum(tmp / "deferrals.json"), identity=checksum(tmp / "identity.json"),
                    eligible=report["eligible"], detected=report["detected"]))
            require(not dest.exists() and review["expires_at"] > time.time())
            tmp.rename(dest)
        finally:
            if tmp.exists():
                shutil.rmtree(tmp)
    print("STOP · Private copy, backup and deferrals verified. No decisions, approval or import applied.")
    return True


class ImportServer(Server):
    lock = r.ReviewServer.lock
    check_disabled = r.ReviewServer.check_disabled

    def __init__(self, path, password, plan, writer=False):
        super().__init__(path, writer=writer)
        self.password = password
        self.route = SP + "/plans/" + plan

    def request(self, suffix="", body=None):
        return self.call(self.route + suffix, body, timeout=90)

    def decide(self, review, remaining, total):
        plan = self.request()
        require(plan["account"] == review["scope"] and plan["policy"] == d.POLICY and not plan["stale"])
        require(plan["revision"] == review["revision"] + 1 + total - len(remaining))
        if remaining:
            require(not plan["approved"] and not self.writer)
            progress = r.Progress("Applying reviewed group decisions")
            for i, (group, action) in enumerate(remaining, 1):
                revision = plan["revision"]
                plan = self.request("/groups/" + str(group), dict(revision=revision, action=action))
                require(plan["revision"] == revision + 1 and not plan["approved"] and not plan["stale"])
                progress.update(i, len(remaining))
        require(not plan["unresolved"] and not plan["replays"])
        self.lock()
        return plan

    def execute(self, expected, excluded):
        require(self.writer)
        plan = self.request()
        require(plan["id"] == expected["id"] and plan["account"] == expected["account"]
                and plan["policy"] == d.POLICY and plan["revision"] == expected["revision"]
                and not plan["stale"] and not plan["unresolved"] and plan["keep"] == expected["keep"]
                and plan["excluded"] == expected["excluded"] and not plan["replays"])
        revision = dict(revision=plan["revision"])
        if not plan["approved"]:
            challenge = self.request("/challenge", revision)
            approved = self.request("/confirm", revision | {"token": challenge["token"]})
            require(approved["approved"] and approved["revision"] == plan["revision"])
        status = self.request("/execution")
        require(status["enabled"] and status["excluded"] == excluded)
        # An interrupted worker owns a short lease. Never start a second worker.
        deadline = time.monotonic() + 40
        while status["state"] in ("running", "cancel_requested"):
            require(time.monotonic() < deadline)
            time.sleep(1)
            status = self.request("/execution")
        if status["state"] == "completed":
            return
        require(status["state"] in ("ready", "paused"))
        progress = r.Progress("Committing supported observations")
        print("Press Enter to request a pause at a committed batch boundary.")
        try:
            status = self.request("/execution/start", revision)
            while True:
                require(status["committed"] + status["pending"] == plan["keep"] and not status["replayed"]
                        and status["excluded"] == excluded)
                progress.update(status["committed"], plan["keep"])
                if status["state"] == "completed":
                    require(not status["pending"])
                    break
                require(status["state"] == "running")
                if sys.stdin.isatty():
                    if select.select([sys.stdin], [], [], 0.5)[0]:
                        sys.stdin.readline()
                        raise KeyboardInterrupt
                else:
                    time.sleep(0.5)
                status = self.request("/execution")
        except BaseException:
            if self.proc.poll() is None:
                status = self.request("/execution/cancel", revision)
                deadline = time.monotonic() + 15
                while status["state"] == "cancel_requested" and time.monotonic() < deadline:
                    time.sleep(.2)
                    status = self.request("/execution")
                if status["state"] == "paused":
                    print("Paused at a committed boundary. Preserve this workspace for resume.")
            raise
        self.lock()


def reconcile(db, review, ledger, session, *, final=False):
    plan = review["plan"]
    integrity(db)
    require(fingerprint(db, plan) == session["facts"])
    remaining, total = actions(db, plan, ledger)
    p = db.execute("""SELECT owner,revision,approved_at,retired FROM spotify_import_plans
        WHERE id=? AND account=? AND policy='minimum' AND minimum_ms=? AND NOT catalog_stale
        AND NOT history_stale AND expires_at=? AND owner=(SELECT id FROM users WHERE username='phase64')
        AND (SELECT count(*) FROM users)=1 AND EXISTS(SELECT 1 FROM spotify_import_accounts
            WHERE id=? AND owner=spotify_import_plans.owner)""",
        (plan, review["scope"], d.POLICY["minimum_ms"], review["expires_at"], review["scope"])).fetchone()
    require(p and p["revision"] == review["revision"] + 1 + total - len(remaining))
    require(p["approved_at"] is not None or review["expires_at"] > time.time())
    expected = session["eligible"] - len(ledger)
    job = db.execute("SELECT * FROM spotify_executions WHERE plan=?", (plan,)).fetchone()
    committed = job["committed"] if job else 0
    if job:
        require(p["approved_at"] and not remaining and job["revision"] == p["revision"]
                and job["total"] == expected and not job["replayed"]
                and job["excluded"] == session["detected"] - expected)
    if final:
        require(job and job["state"] == "completed" and p["retired"] and committed == expected)
    require(db.execute("SELECT count(*) FROM listens").fetchone()[0] == committed)
    require(db.execute("SELECT count(*) FROM spotify_replay_links").fetchone()[0] == 0)
    # Match every committed identity including its actual catalog mapping and original evidence.
    # Excluded ordinals stay in the private ledger and must have no listen.
    result = db.execute("""
        SELECT count(*),sum(o.execution_outcome='committed'),sum(CASE
          WHEN o.execution_outcome='pending' AND l.event_id IS NULL THEN 0
          WHEN o.execution_outcome='committed' AND g.decision='new_recording'
            AND l.user_id=? AND l.track_id=m.track AND l.ingestion='spotify_import'
            AND l.source='spotify' AND l.provenance='import_format' AND l.replay_namespace=?
            AND l.external_key=o.candidate||':'||o.occurrence_id||':'||o.evidence
            AND l.listened_at=o.second AND l.listened_at_nanos IS o.nanos
            AND l.measured_ms IS o.measured_ms AND l.spotify_timestamp_evidence=o.spotify_timestamp_evidence
          THEN 0 ELSE 1 END)
        FROM spotify_plan_groups g JOIN spotify_plan_occurrences o ON o.group_id=g.id
        LEFT JOIN spotify_execution_recordings m ON m.plan=g.plan AND m.recording=g.recording
        LEFT JOIN listens l ON l.user_id=? AND l.portable_origin=o.portable_origin AND l.portable_event=1
        WHERE g.plan=?""", (p["owner"], "spotify:account:v1:" + review["scope"], p["owner"], plan))
    require(tuple(result.fetchone()) == (session["eligible"], committed, 0))
    return remaining, total


def run(work):
    require((ROOT / "SOURCE").read_text().strip() == d.SOURCE)
    for directory in (work, work / "data", work / "scratch"):
        require(directory.is_dir() and not directory.is_symlink())
        r.private_dir(directory)
    lock = os.open(work, os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        r.check_disk(work)
        os.environ["SQLITE_TMPDIR"] = str(work / "scratch")
        require(not any(p.is_symlink() for p in (work / "data").iterdir()))
        dbfile = work / "data/koito.db"
        d.regular(dbfile)
        session = d.metadata(work / "session.json")
        require(checksum(work / "before.db") == session["backup"]
                and checksum(work / "deferrals.json") == session["ledger"]
                and checksum(work / "identity.json") == session["identity"])
        saved = d.metadata(work / "identity.json")
        record = json.loads((work / "deferrals.json").read_bytes())
        review, ledger = record["review"], record["held"]
        require(record["source"] == saved["source"] == d.SOURCE and review["policy"] == d.POLICY
                and review["scope"] == saved["scope"] and review["manifest"] == saved["manifest"])
        args = work, saved["password"], review["plan"]
        with contextlib.closing(sqlite3.connect(dbfile.as_uri()+"?mode=ro", uri=True)) as db:
            db.row_factory = sqlite3.Row
            done = bool(db.execute("SELECT 1 FROM spotify_executions WHERE plan=? AND state='completed'",
                                   (review["plan"],)).fetchone())
            remaining, total = reconcile(db, review, ledger, session, final=done)
            if done:
                print("Already completed and verified. TEST remains stopped.")
                return
        print("Private backup and proposed holds verified. Only the isolated copy can change.")
        print("Held groups will be explicitly excluded from this pass. The original review remains intact.")
        if input("After separate authorization type IMPORT DESKTOP TEST to proceed or resume: ") != "IMPORT DESKTOP TEST":
            print("Stopped without enabling execution.")
            return
        now = dt.datetime.now(ZoneInfo("Europe/Berlin"))
        budget = int(dt.datetime(now.year, 12, 31, tzinfo=now.tzinfo).timestamp() - time.time()) - 180
        require(budget > 600)
        signal.alarm(budget)
        with ImportServer(*args) as api:
            expected = api.decide(review, remaining, total)
            require(expected["excluded"] == len(ledger) and expected["keep"] + len(ledger) == session["eligible"])
        try:
            with ImportServer(*args, writer=True) as api:
                api.execute(expected, session["detected"] - expected["keep"])
        finally:
            with ImportServer(*args) as api:
                api.lock()
            signal.alarm(0)
        print("Checking exact identities, source, catalog, timestamps, playback evidence and SQLite…")
        with contextlib.closing(sqlite3.connect(dbfile.as_uri()+"?mode=ro", uri=True)) as db:
            db.row_factory = sqlite3.Row
            reconcile(db, review, ledger, session, final=True)
        print("Verified · Desktop TEST stopped, writer disabled, premiere locked. Keep the backup and deferrals.")
    finally:
        os.close(lock)


def main():
    try:
        require(__debug__)
        os.umask(0o077)
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        for sig in (signal.SIGTERM, signal.SIGHUP, signal.SIGALRM):
            signal.signal(sig, signal.default_int_handler)
        if len(sys.argv) == 1:
            return 0 if prepare(Path.home()) else 1
        require(sys.argv[1:] == ["execute"] and sys.stdin.isatty())
        run(Path.home() / WORK)
        return 0
    except (Exception, KeyboardInterrupt):
        print("STOP · Desktop TEST incomplete. Preserve the private workspace, review and backup. "
              "Do not start a new import.", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
