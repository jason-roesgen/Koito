"""Owner-only RC1 archive preparation. No desktop daemon, image execution or tags."""
import base64
import contextlib
import getpass
import gzip
import hashlib
import io
import json
import os
from pathlib import Path
import re
import resource
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.error
import urllib.parse
import urllib.request
import warnings

sys.path.insert(0, str(Path(__file__).resolve().parent))
import staging_rehearsal as r

REPO, PIN = r.RC_IMAGE.split("@")
PACKAGE = REPO.removeprefix("ghcr.io/")
API = "https://ghcr.io/v2/" + PACKAGE
RESERVE = 10*1024*r.MIB
INDEX = ("application/vnd.oci.image.index.v1+json",
         "application/vnd.docker.distribution.manifest.list.v2+json")
MANIFEST = ("application/vnd.oci.image.manifest.v1+json",
            "application/vnd.docker.distribution.manifest.v2+json")
LAYER = ("application/vnd.oci.image.layer.v1.tar", "application/vnd.docker.image.rootfs.diff.tar")
COMPRESSED = (LAYER[0]+"+gzip", LAYER[1]+".gzip")
require = r.require


def hidden(prompt):
    with warnings.catch_warnings():
        warnings.simplefilter("error", getpass.GetPassWarning)
        return getpass.getpass(prompt)


class BlobRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        dest = urllib.parse.urlsplit(newurl)
        require(req.full_url.startswith(API+"/blobs/") and dest.scheme == "https"
                and dest.netloc in ("pkg-containers.githubusercontent.com", "ghcr.io"))
        # Never pass the GHCR Authorization header to a signed download URL.
        return urllib.request.Request(newurl)


class Registry:
    def __init__(self):
        self.opener = urllib.request.build_opener(urllib.request.ProxyHandler({}), BlobRedirect())
        self.bearer = None

    def authorize(self, user=""):
        query = urllib.parse.urlencode(dict(service="ghcr.io", scope="repository:"+PACKAGE+":pull"))
        req = urllib.request.Request("https://ghcr.io/token?"+query)
        if user:
            token = hidden("GHCR classic token with read:packages (hidden): ")
            require(token and ":" not in user)
            basic = base64.b64encode((user+":"+token).encode()).decode()
            req.add_unredirected_header("Authorization", "Basic "+basic)
        with self.opener.open(req, timeout=30) as resp:
            require(resp.status == 200)
            self.bearer = json.loads(resp.read(65536))["token"]
            require(re.fullmatch(r"[a-zA-Z0-9._~+/=-]+", self.bearer))

    def request(self, kind, digest):
        require(r.inv.digest(digest) == digest and digest != "unknown")
        req = urllib.request.Request(API+"/"+kind+"/"+digest)
        req.add_unredirected_header("Authorization", "Bearer "+self.bearer)
        if kind == "manifests":
            req.add_header("Accept", ", ".join(INDEX+MANIFEST))
        return self.opener.open(req, timeout=60)


def sha(data):
    return "sha256:"+hashlib.sha256(data).hexdigest()


def manifest(reg, digest, size=None):
    with reg.request("manifests", digest) as res:
        raw = res.read(2*r.MIB+1)
        require(res.status == 200 and len(raw) <= 2*r.MIB and sha(raw) == digest)
        require(res.headers.get("Docker-Content-Digest") == digest)
        require(size is None or size == len(raw))
    result = json.loads(raw)
    require(result["schemaVersion"] == 2)
    return result


def resolve(reg, config, layers):
    doc = manifest(reg, PIN)
    platform_digest = PIN
    if doc["mediaType"] in INDEX:
        desc, = [d for d in doc["manifests"] if d.get("platform", {}).get("os") == "linux"
                 and d["platform"].get("architecture") == "arm64"
                 and d["platform"].get("variant", "v8") in ("", "v8")]
        platform_digest = desc["digest"]
        doc = manifest(reg, platform_digest, desc["size"])
        require(doc["mediaType"] == desc["mediaType"])
    require(doc["mediaType"] in MANIFEST and doc["config"]["digest"] == config)
    require(doc["config"]["mediaType"] in ("application/vnd.oci.image.config.v1+json",
                                            "application/vnd.docker.container.image.v1+json"))
    require(len(doc["layers"]) == len(layers) > 0)
    for desc in doc["layers"]:
        require(desc["mediaType"] in LAYER+COMPRESSED and not desc.get("urls"))
    return platform_digest, doc


def fetch(reg, desc, dst, limit):
    size = desc["size"]
    require(type(size) is int and 0 < size <= limit)
    h = hashlib.sha256()
    with reg.request("blobs", desc["digest"]) as res:
        require(res.status == 200)
        while size:
            chunk = res.read(min(size, r.MIB))
            require(chunk)
            size -= len(chunk)
            h.update(chunk)
            dst.write(chunk)
        require(not res.read(1) and "sha256:"+h.hexdigest() == desc["digest"])


def space(parent, need):
    require(shutil.disk_usage(parent).free >= RESERVE + need)


def build_archive(reg, doc, config, layers, folder):
    # Docker's single-image manifest.json format with original config bytes
    # and raw layer tar streams. Never unpack a layer or introduce a tag.
    raw = io.BytesIO()
    fetch(reg, doc["config"], raw, 2*r.MIB)
    cfg = json.loads(raw.getvalue())
    require(sha(raw.getvalue()) == config and cfg["rootfs"]["type"] == "layers")
    require(cfg["rootfs"]["diff_ids"] == layers and cfg.get("variant", "v8") in ("", "v8"))
    info = dict(Id=config, RepoDigests=[r.RC_IMAGE], Os=cfg["os"], Architecture=cfg["architecture"],
                Config={"Labels": cfg["config"]["Labels"]}, RootFS={"Layers": layers})
    r.image(info, False)
    space(folder, 3*r.MAX_ARCHIVE)
    dest = folder/"rc1.partial"
    with tarfile.open(dest, "x:", format=tarfile.USTAR_FORMAT) as tar:
        def add(name, file, size):
            require(tar.offset+size+16384 <= r.MAX_ARCHIVE)
            entry = tarfile.TarInfo(name)
            entry.size = size
            file.seek(0)
            tar.addfile(entry, file)

        config_name = config[7:]+".json"
        add(config_name, raw, len(raw.getvalue()))
        names = []
        for i, (desc, diff) in enumerate(zip(doc["layers"], layers, strict=True)):
            print("Verifying RC1 layer", i+1, "of", len(layers), flush=True)
            require(re.fullmatch("sha256:[0-9a-f]{64}", diff))
            name = diff[7:]+"/layer.tar"
            space(folder, 2*r.MAX_ARCHIVE)
            with tempfile.TemporaryFile(dir=folder) as blob, tempfile.TemporaryFile(dir=folder) as layer:
                fetch(reg, desc, blob, r.MAX_ARCHIVE)
                blob.seek(0)
                data = gzip.GzipFile(fileobj=blob) if desc["mediaType"] in COMPRESSED else blob
                h = hashlib.sha256()
                while chunk := data.read(r.MIB):
                    require(layer.tell()+len(chunk) <= r.MAX_ARCHIVE)
                    h.update(chunk)
                    layer.write(chunk)
                require("sha256:"+h.hexdigest() == diff)
                if name not in names:
                    add(name, layer, layer.tell())
                names.append(name)
        index = json.dumps([dict(Config=config_name, RepoTags=[], Layers=names)]).encode()
        add("manifest.json", io.BytesIO(index), len(index))
    r.verify_image_tar(dest, info)
    final = folder/"rc1.tar"
    os.link(dest, final)
    dest.unlink()
    return final


def desktop(config, layers, folder):
    reg = Registry()
    r.step("GHCR availability and frozen RC1 manifest")
    try:
        reg.authorize()
        platform, doc = resolve(reg, config, layers)
    except urllib.error.HTTPError as error:
        error.close()
        if error.code not in (401, 403, 404):
            raise
        user = input("Anonymous GHCR access unavailable. GitHub username for RC1 read access (blank stops): ").strip()
        require(user)
        reg.authorize(user)
        platform, doc = resolve(reg, config, layers)
    r.step("desktop free space, OCI configuration, revision and layer bytes")
    archive = build_archive(reg, doc, config, layers, folder)
    r.write(folder/"identity.json", dict(repository=REPO, manifest=PIN, arm64_manifest=platform,
                                         config=config, revision=r.RC_REV, diff_ids=layers,
                                         archive_sha256=r.checksum(archive)))
    print("Verified RC1 manifest", PIN, "platform", platform, "config", config, flush=True)
    return archive


def exchange(proc):
    sent = False
    prompted = False
    transfer = None
    while line := proc.stdout.readline(65536):
        require(line.endswith(b"\n"))
        if line == r.SUDO_PROMPT.encode():
            require(not prompted and not sent)
            prompted = True
            proc.stdin.write(hidden("Pi #1 sudo password (hidden): ").encode()+b"\n")
            proc.stdin.flush()
        elif line.startswith(b"KOITO-NEED "):
            require(not sent)
            sent = True
            config, layers = json.loads(line.split(b" ", 1)[1])
            require(isinstance(layers, list) and layers and all(re.fullmatch(r"sha256:[a-f0-9]{64}", x)
                    for x in [config, *layers]))
            space(Path.home(), 3*r.MAX_ARCHIVE)
            folder = Path(tempfile.mkdtemp(prefix=".koito-rc1-", dir=Path.home()))
            print("Private desktop workspace ·", folder, flush=True)
            transfer = desktop(config, layers, folder)
            checksum = r.checksum(transfer)
            print("Archive SHA-256", checksum, flush=True)
            proc.stdin.write(f"KOITO-ARCHIVE {transfer.stat().st_size} {checksum}\n".encode())
            proc.stdin.flush()
        elif line == b"KOITO-SEND\n":
            require(transfer is not None)
            r.step("private paced transfer and independent Pi verification")
            # A guard stop can close the receiver mid-write. Drain the report
            # below, but never accept a receipt for an incomplete send.
            try:
                with transfer.open("rb") as src:
                    shutil.copyfileobj(src, proc.stdin, length=256*1024)
                proc.stdin.close()
            except BrokenPipeError:
                with contextlib.suppress(BrokenPipeError):
                    proc.stdin.close()
            else:
                transfer = None
        elif line == (b"KOITO-VERIFIED desktop\n" if sent else b"KOITO-VERIFIED retained\n"):
            require(transfer is None and proc.wait(timeout=20) == 0)
            return
        elif line.startswith((b"Checking ", b"STOP ", b"PASS ", b"UNVERIFIED ", b"Active swap ",
                              b"Active swap,",
                              b"Target interval ", b"Logical swap-out:", b'{"phase":')):
            print(line.decode().strip(), flush=True)
    raise RuntimeError()


def main():
    require(len(sys.argv) == 1 and sys.stdin.isatty() and sys.stdout.isatty())
    resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
    os.umask(0o077)
    r.step("Pi #1 retained RC1 archive verification")
    with subprocess.Popen(r.launcher("--archive-channel"), stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
        try:
            exchange(proc)
        finally:
            if proc.poll() is None:
                proc.terminate()
    print("Verified · RC1 recovery archive available on Pi #1. No service switched.")
    if input("Type REHEARSE to start the isolated upgrade and rollback now, or Enter to stop: ") == "REHEARSE":
        sys.exit(subprocess.call(r.launcher("--reuse-image")))


if __name__ == "__main__":
    try:
        main()
    except urllib.error.HTTPError as error:
        sys.exit(f"STOP · GHCR HTTP {error.code}. Registry identity or availability unverified. No rehearsal.")
    except (Exception, KeyboardInterrupt):
        sys.exit("STOP · "+r.PHASE+" did not complete. Preserve existing workspaces. Details suppressed.")
