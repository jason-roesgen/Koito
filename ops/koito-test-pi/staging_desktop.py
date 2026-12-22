"""Revalidate the owner’s local RC1 archive and send only its identity to Pi #1."""
import json
from pathlib import Path
import stat
import subprocess
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import staging_rehearsal as r


def locate(home):
    # Previous launcher created private ~/.koito-rc1-*/{identity.json,rc1.tar}.
    candidates = [p for p in home.glob(".koito-rc1-*") if not p.is_symlink()
                  and (p/"identity.json").is_file() and (p/"rc1.tar").is_file()]
    if len(candidates) == 1:
        return candidates[0]
    value = input("Enter the private directory containing rc1.tar and identity.json (blank stops): ").strip()
    r.require(value)
    return Path(value).expanduser()


def verify_local(folder):
    archive, receipt = folder/"rc1.tar", folder/"identity.json"
    device = folder.lstat().st_dev
    r.snap.check_private(folder, device, stat.S_IFDIR | 0o700)
    for path in (archive, receipt):
        r.snap.check_private(path, device, stat.S_IFREG | 0o600)
        r.require(path.stat().st_nlink == 1)
    r.require(receipt.stat().st_size <= 65536)
    identity = json.loads(receipt.read_text())
    r.validate_identity(identity)
    before = archive.stat()
    r.require(r.checksum(archive) == identity["archive_sha256"])
    config = r.verify_image_tar(archive, {"Id": identity["config"], "RootFS": {"Layers": identity["diff_ids"]}})
    r.require(config["rootfs"]["type"] == "layers" and config.get("variant", "v8") in ("", "v8"))
    labels = config["config"]["Labels"]
    r.require(labels["org.opencontainers.image.revision"] == r.RC_REV)
    r.require(labels["org.opencontainers.image.version"] == "v0.5.0-rc.1")
    after = archive.stat()
    r.require((before.st_dev, before.st_ino, before.st_ctime_ns) ==
              (after.st_dev, after.st_ino, after.st_ctime_ns))
    return identity


def main():
    r.require(len(sys.argv) == 1 and sys.stdin.isatty() and sys.stdout.isatty())
    r.step("desktop RC1 archive, checksum, platform, revision and layer identities")
    identity = verify_local(locate(Path.home()))
    print("PASS · desktop RC1 archive SHA-256", identity["archive_sha256"], flush=True)
    return subprocess.call(r.launcher("--desktop-image", identity))


if __name__ == "__main__":
    try:
        sys.exit(main())
    except (Exception, KeyboardInterrupt):
        sys.exit("STOP · desktop verification or launch failed. Keep the original archive and receipt.")
