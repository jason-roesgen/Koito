"""Owner-run Phase 6.10. One disposable desktop fork, one isolated Pi boot."""
from contextlib import closing, suppress
import getpass
import json
import os
import resource
from pathlib import Path
import shutil
import signal
import sqlite3
import subprocess
import sys
import warnings

ROOT = Path(__file__).resolve().parent
sys.path.insert(0, str(ROOT))
if ROOT.name == "koito-desktop-test":
    sys.path.insert(1, str(ROOT.parent/"koito-test-pi"))
from assess_catalog import private
import compare_restore as compare
import reconcile as c
from reconcile import d, i, p, r, require
import restore_rehearsal as restore
import snapshot_prod as snapshot
import staging_rehearsal as pi

WORK = ".koito-jr-staging-610"


def accepted_stream(root, original, digest):
    # Reuse the comparison receipt, never its stale destination database.
    prior = d.metadata(root/"control/migrated/verified.json")
    require(prior["baseline"] == original["sha256"] and prior["source"] == d.SOURCE)
    for folder in private(root/"rehearsal").glob("reconciled-*"):
        receipt = json.loads(r.read_file(private(folder)/"verified.json", 128*1024))
        if (receipt["restore_source"] == restore.RESTORE_SOURCE and receipt["source"] == d.SOURCE
                and receipt["control"] == prior["sha256"] and receipt["stream"] == digest):
            return
    raise d.Stop()


def continuity(old, fresh):
    # The current pre-event PROD schema uses rowid as migration 005's event ID.
    with p.immutable(fresh) as db:
        db.execute("ATTACH DATABASE ? AS old", (old.as_uri()+"?mode=ro&immutable=1",))
        for table, columns in (("users", "id,username"), ("listens", "rowid,*")):
            require(not db.execute(f"SELECT {columns} FROM old.{table} EXCEPT "
                                   f"SELECT {columns} FROM main.{table} LIMIT 1").fetchone())


def isolated_control(control, tmp):
    # Strip credentials before the large restore. VACUUM INTO leaves behind
    # free pages and journals. Never use this derivative for a cutover.
    scratch, clean = tmp/"private.db", tmp/"isolated.db"
    p.copy_file(control, scratch)
    with closing(sqlite3.connect(scratch)) as db:
        db.execute("PRAGMA foreign_keys=ON")
        db.execute("PRAGMA secure_delete=ON")
        db.execute("DELETE FROM sessions")
        db.execute("DELETE FROM api_keys")
        db.execute("UPDATE users SET username='phase610',password=X''")
        db.commit()
        db.execute("VACUUM INTO ?", (str(clean),))
    with p.immutable(control) as original, p.immutable(clean) as copy:
        i.integrity(copy)
        require(pi.history_digest(original) == pi.history_digest(copy))
    pi.check_combined(clean, lambda: None)
    return clean


def compare_history(path, control, spotify, total):
    with p.immutable(path) as db:
        db.execute("PRAGMA temp_store=MEMORY")
        i.integrity(db)
        for schema, source in (("prior", control), ("incoming", spotify)):
            db.execute(f"ATTACH DATABASE ? AS {schema}", (source.as_uri()+"?mode=ro&immutable=1",))
        restore.preserved(db)
        mapping = restore.check_events(db, total, 0)
        compare.verify_graph(db, mapping)
        expected = pi.hybrid(db, "prior")
        for source, values in pi.hybrid(db, "incoming").items():
            expected[source] = tuple(a+b for a, b in zip(expected.get(source, (0,0,0)), values))
        require(pi.hybrid(db) == expected)
        return pi.history_digest(db)


def prepare(root, tmp, bundle, control, binding):
    spotify = bundle/"committed/data/koito.db"
    stream = bundle/p.STREAM
    require(shutil.disk_usage(root).free > c.RESERVE + 5*control.stat().st_size +
            4*(stream.stat().st_size + spotify.stat().st_size))
    c.helper("verify", bundle, tmp)
    clean = isolated_control(control, tmp)
    print("Checking exact identities, timing evidence and catalog candidates…")
    with p.immutable(spotify) as src, p.immutable(clean) as dst:
        counts, total, pairs, _ = restore.screen(src, dst)
    require(not counts["replay"])
    print("Overlap candidates retained for private review." if pairs else "No overlap flags.")
    print("Preserve all independently keyed events. No automatic duplicate removal.")
    if input("Type COMBINE for the disposable corroborated restore and replay · ") != "COMBINE":
        return None
    stage = tmp/"combined"
    stage.mkdir(mode=0o700)
    path, ledger = stage/"koito.db", stage/"overlaps.json"
    p.copy_file(clean, path)
    r.store(ledger, dict(policy="unfiltered-review-only", pairs=pairs, **binding))
    restore.execute(stage, tmp, stream, binding["stream"], i.checksum(clean), total, 0, reconcile=True)
    print("Checking original and incoming events, catalog, editions, attribution, Hybrid and SQLite…")
    evidence = compare_history(path, clean, spotify, total)
    receipt = dict(binding, sha256=i.checksum(path), history=evidence, ledger=i.checksum(ledger))
    r.store(stage/"verified.json", receipt)
    for file in (path, ledger, stage/"verified.json"):
        file.chmod(0o400)
    return stage


def exchange(proc, path, receipt):
    before = d.regular(path)
    with os.fdopen(os.open(path, os.O_RDONLY | os.O_NOFOLLOW), "rb", buffering=0) as src:
        require(os.fstat(src.fileno()).st_ino == before[0])
        exchange_stream(proc, src, receipt)


def exchange_stream(proc, src, receipt):
    prompted = ready = sent = False
    progress = None
    while line := proc.stdout.readline(65536):
        require(line.endswith(b"\n"))
        if line == snapshot.PROMPT:
            require(not prompted and not ready)
            prompted = True
            with warnings.catch_warnings():
                warnings.simplefilter("error", getpass.GetPassWarning)
                secret = getpass.getpass("Pi #1 sudo password (hidden) · ")
            proc.stdin.write(secret.encode()+b"\n")
            proc.stdin.flush()
            del secret
        elif line == b"KOITO-READY\n":
            require(not ready)
            ready = True
            size = os.fstat(src.fileno()).st_size
            proc.stdin.write(f"COMBINED {size} {receipt['sha256']} {receipt['history']} {receipt['prod']}\n".encode())
            proc.stdin.flush()
        elif line == b"KOITO-SEND\n":
            require(ready and not sent)
            if progress is None:
                progress = r.Progress("Transferring disposable copy")
            length = min(pi.TRANSFER_BLOCK, size-src.tell())
            chunk = src.read(length)
            require(length > 0 and len(chunk) == length)
            try:
                proc.stdin.write(chunk)
                proc.stdin.flush()
                progress.update(src.tell(), size)
                if src.tell() == size:
                    require(not src.read(1))
                    proc.stdin.close()
                    sent = True
            except BrokenPipeError:
                with suppress(BrokenPipeError):
                    proc.stdin.close()
        elif line == (pi.COMBINED_PASS+"\n").encode():
            require(sent and proc.wait(timeout=20) == 0)
            print(line.decode().strip())
            return
        elif line.startswith((b"PAUSE ", b"RESUME ", b"Checking ", b"STOP ", b"PASS ", b"Private workspace ",
                              b"Active swap", b"Target interval ", b"Transfer override ", b"Logical swap-out:", b'{"phase":')):
            print(line.decode().strip())
    raise d.Stop()


def send(path, receipt):
    pi.locked_window()
    pi.check_combined(path, lambda: None)
    require(i.checksum(path) == receipt["sha256"])
    require(not any(path.parent.glob(path.name+"-*")))
    with subprocess.Popen(pi.launcher("--combined"), stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          env=dict(os.environ, SSH_ASKPASS_REQUIRE="never")) as proc:
        try:
            exchange(proc, path, receipt)
        finally:
            if proc.poll() is None:
                proc.terminate()


def offer_copy(root, binding):
    dest = private(root/"rehearsal/combined")
    receipt = d.metadata(dest/"verified.json")
    path = dest/"koito.db"
    require(receipt == dict(binding, sha256=i.checksum(path), history=receipt["history"],
                            ledger=i.checksum(dest/"overlaps.json")))
    require(not any(path.parent.glob(path.name+"-*")))
    require(pi.check_combined(path, lambda: None, final=True) == receipt["history"])
    print("Verified · private desktop copy and overlap ledger retained. Copied login, keys and sessions removed.")
    if input("Type STAGE COPY to send only the isolated database and test cached candidate · ") == "STAGE COPY":
        send(path, receipt)


def resume_transfer(home):
    # No snapshot, build, migration or restore fallback. Use only sealed artifacts.
    pi.locked_window()
    root = private(home/WORK)/c.WORK
    with c.workspace(root, fresh_fork=True):
        print("Checking retained Phase 6.10 copy, source bindings, ledger, Hybrid and SQLite…")
        dest = private(root/"rehearsal/combined")
        ledger = json.loads(r.read_file(dest/"overlaps.json", 64 << 20))
        require(ledger["policy"] == "unfiltered-review-only")
        _, snapshot_receipt = c.baseline(root)
        migrated = private(root/"control/migrated")
        control = i.checksum(migrated/"koito.db")
        require(d.metadata(migrated/"verified.json") == dict(source=pi.NEW_REV,
                baseline=snapshot_receipt["sha256"], sha256=control))
        old = home/c.WORK
        accepted_stream(old, d.metadata(old/"baseline/verified.json"), ledger["stream"])
        require(shutil.disk_usage(root).free > c.RESERVE)
        offer_copy(root, dict(candidate=pi.NEW_REV, image=pi.NEW_IMAGE,
                   baseline=snapshot_receipt["sha256"], prod=snapshot_receipt["image"],
                   control=control, recovery=ledger["recovery"], stream=ledger["stream"],
                   policy_name="ReconcileSpotify", duration="hybrid"))


def run(home, bundle):
    parent = home/WORK
    root = parent/c.WORK
    require(not parent.is_relative_to(bundle) and not bundle.is_relative_to(parent))
    pi.locked_window()
    print("Checking the verified recovery bundle, canonical files and deferrals…")
    index = r.read_file(bundle/p.INDEX, 128*1024)
    require(p.verify(bundle))
    files = json.loads(index)["files"]
    old, prior = c.baseline(home/c.WORK)
    accepted_stream(home/c.WORK, prior, files[p.STREAM])
    if not os.path.lexists(parent):
        parent.mkdir(mode=0o700)
    private(parent)
    if not os.path.lexists(root):
        if input("Type OWNER ONLY for a fresh read-only-source PROD snapshot · ") != "OWNER ONLY":
            return
        snapshot.prepare(parent)
    else:
        print("Resuming the retained Phase 6.10 snapshot. Subsequent PROD writes stay on PROD.")
    with c.workspace(root, fresh_fork=True) as tmp:
        print("Checking snapshot integrity and continuity with the previous PROD baseline…")
        fresh, original = c.baseline(root)
        require(prior["image"] == original["image"] and prior["schema"] == original["schema"])
        continuity(old, fresh)
        print("Verified · prior events retained. Later writes remain on live PROD. Migrating a separate copy…")
        control = c.control(root, tmp, fresh, original, source=pi.NEW_REV)
        binding = dict(candidate=pi.NEW_REV, image=pi.NEW_IMAGE, baseline=original["sha256"],
                       prod=original["image"], control=i.checksum(control), recovery=r.sha(index),
                       stream=files[p.STREAM], policy_name="ReconcileSpotify", duration="hybrid")
        dest = root/"rehearsal/combined"
        if not os.path.lexists(dest):
            stage = prepare(root, tmp, bundle, control, binding)
            if stage is None:
                return
            require(i.checksum(control) == binding["control"] and p.inventory(bundle) == files)
            require(not os.path.lexists(dest))
            stage.rename(dest)
        print("Checking the sealed desktop copy and unchanged inputs…")
        require(i.checksum(old) == prior["sha256"] and i.checksum(fresh) == original["sha256"])
        require(r.read_file(bundle/p.INDEX, 128*1024) == index and shutil.disk_usage(root).free > c.RESERVE)
        offer_copy(root, binding)


if __name__ == "__main__":
    os.umask(0o077)
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    for sig in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(sig, signal.default_int_handler)
    try:
        require(__debug__ and sys.stdin.isatty() and sys.stdout.isatty() and os.geteuid() != 0)
        if sys.argv[1:] == ["--resume-transfer"]:
            resume_transfer(Path.home())
        else:
            require(len(sys.argv) == 1 and (ROOT/"RESTORE_SOURCE").read_text().strip() == pi.NEW_REV)
            run(Path.home(), p.prompt("Verified recovery bundle directory"))
    except snapshot.Refused as error:
        sys.exit(f"STOP · {error}")
    except (Exception, KeyboardInterrupt):
        sys.exit("STOP · Combined rehearsal incomplete. Preserve inputs and any verified desktop copy.")
