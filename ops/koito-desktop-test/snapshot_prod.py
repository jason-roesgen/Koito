"""Owner-run PROD snapshot into a fresh, stopped desktop reconciliation workspace."""
import getpass
import hashlib
import json
import os
from pathlib import Path
import re
import shlex
import shutil
import subprocess
import sys
import tempfile
import warnings

sys.path.insert(0, str(Path(__file__).resolve().parent))
import snapshot_source as source

PROMPT = b"KOITO-SUDO\n"
RESERVE = 10 * 1024**3
TARGET = "pi4@192.168.178.24"
AUTH = "SSH connection, trusted host key, authentication or sudo startup failed."
TRANSFER = "Snapshot transfer was interrupted or malformed."
LOCAL = "Desktop storage or permissions failed. Keep 10 GiB free after receipt."
REMOTE = {
    source.STORAGE: "Pi storage check failed. Check /srv, SSD identity, permissions and the 4 GiB reserve.",
    source.VERIFICATION: "Pi verification failed. Check live container, WAL, owner scope and SQLite integrity.",
    source.INTERRUPTED: "Pi snapshot interrupted or timed out.",
    source.TRANSFER: TRANSFER,
}


class Refused(ValueError):
    """Only fixed, non-private messages may be displayed."""


def check(condition, message):
    if not condition:
        raise Refused(message)


def finished(proc, fallback):
    try:
        status = proc.wait(timeout=15)
    except subprocess.TimeoutExpired:
        raise Refused(fallback) from None
    check(status == 0, REMOTE.get(status, fallback))


def command():
    helper = Path(source.__file__).read_text(encoding="utf-8")
    # Keep the SSH channel binary. Only a fixed sudo prompt can request a password.
    remote = shlex.join(["/usr/bin/sudo", "-S", "-p", PROMPT.decode(), "--",
                         "/usr/bin/python3", "-I", "-S", "-B", "-c", helper])
    return ["/usr/bin/ssh", "-F", "/dev/null", "-T", "-o", "StrictHostKeyChecking=yes",
            "-o", "UpdateHostKeys=no", "-o", "ClearAllForwardings=yes",
            "-o", "ForwardAgent=no", "-o", "PubkeyAuthentication=no",
            "-o", "PreferredAuthentications=password,keyboard-interactive",
            "-o", "ConnectTimeout=15", "-o", "ServerAliveInterval=15",
            "-o", "ServerAliveCountMax=3", TARGET, remote + " 2>&1"]


def receive(proc, path):
    stream = proc.stdout
    line = stream.readline(128)
    if line == PROMPT:
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            password = getpass.getpass("Pi #1 sudo password (hidden) · ")
        try:
            proc.stdin.write(password.encode() + b"\n")
            proc.stdin.close()
        except BrokenPipeError:
            raise Refused(AUTH) from None
        finally:
            del password
        line = stream.readline(128)
    if not line:
        finished(proc, AUTH)
        raise Refused(TRANSFER)
    header = re.fullmatch(rb"KOITO1 ([1-9][0-9]{0,17}) (sha256:[a-f0-9]{64})\n", line)
    check(header, TRANSFER if line.startswith(b"KOITO1") else AUTH)
    remaining = int(header[1])
    check(shutil.disk_usage(path.parent).free > RESERVE + remaining, LOCAL)
    print("Receiving private snapshot and verifying integrity…", flush=True)
    with path.open("xb") as out:
        while remaining:
            chunk = stream.read(min(source.BLOCK, remaining))
            if not chunk:
                finished(proc, TRANSFER)
                raise Refused(TRANSFER)
            check(shutil.disk_usage(path.parent).free > RESERVE + len(chunk), LOCAL)
            out.write(chunk)
            remaining -= len(chunk)
        out.flush()
        os.fsync(out.fileno())
    trailer = stream.readline(66)
    check(not stream.read(1), TRANSFER)
    finished(proc, TRANSFER)
    with path.open("rb") as saved:
        digest = hashlib.file_digest(saved, "sha256").hexdigest()
    check(trailer == digest.encode("ascii") + b"\n", "Snapshot checksum verification failed.")
    try:
        schema = source.verify(path)
    except (ValueError, TypeError, source.sqlite3.Error) as error:
        if source.failure_code(error) == source.STORAGE:
            raise Refused(LOCAL) from None
        raise Refused("Desktop SQLite or owner verification failed.") from None
    return dict(sha256=digest, image=header[2].decode(), schema=schema)


def transfer(path):
    with subprocess.Popen(command(), stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                          stderr=subprocess.DEVNULL,
                          env=dict(os.environ, SSH_ASKPASS_REQUIRE="never")) as proc:
        try:
            return receive(proc, path)
        finally:
            if proc.poll() is None:
                proc.kill()


def prepare(home):
    root = home / ".koito-jr-reconciliation"
    check(not os.path.lexists(root), "Reconciliation workspace already exists. Nothing overwritten.")
    check(shutil.disk_usage(home).free > RESERVE, LOCAL)
    with tempfile.TemporaryDirectory(dir=home, prefix=".koito-incoming-") as tmp:
        baseline = Path(tmp) / "baseline"
        baseline.mkdir(mode=0o700)
        path = baseline / "koito.db"
        receipt = transfer(path)
        receipt_path = baseline / "verified.json"
        receipt_path.write_text(json.dumps(receipt) + "\n", encoding="ascii")
        path.chmod(0o400)
        receipt_path.chmod(0o400)
        # Exclusive directory creation also guards against a concurrent launcher.
        root.mkdir(mode=0o700)
        for name in ("control", "rehearsal", "scratch"):
            (root / name).mkdir(mode=0o700)
        baseline.rename(root / "baseline")
        (root / "baseline").chmod(0o500)


def main():
    os.umask(0o077)
    check(sys.stdin.isatty() and sys.stdout.isatty() and os.geteuid() != 0,
          "Run as the desktop owner in a private interactive terminal.")
    print("Proceed only if the entire PROD database belongs exclusively to you.")
    if input("Type OWNER ONLY to snapshot koito on Pi #1 · ") != "OWNER ONLY":
        print("Cancelled before connection.")
        return
    print("Authenticating privately. The online backup may take several minutes.", flush=True)
    prepare(Path.home())
    print("Verified · private baseline saved, rehearsal stopped and empty.")


if __name__ == "__main__":
    try:
        main()
    except Refused as failure:
        sys.exit(f"Snapshot not accepted. {failure}")
    except (KeyboardInterrupt, EOFError):
        sys.exit("Snapshot cancelled.")
    except getpass.GetPassWarning:
        sys.exit("Snapshot not accepted. Secure password entry unavailable.")
    except OSError:
        sys.exit(f"Snapshot not accepted. {LOCAL}")
    except Exception:
        sys.exit("Snapshot not accepted. Unexpected launcher failure.")
