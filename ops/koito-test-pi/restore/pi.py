"""Owner-run Pi #2 boundary. No access to existing TEST volumes or credentials."""
from contextlib import contextmanager
import getpass
import hashlib
import http.client
import json
import os
from pathlib import Path
import platform
import secrets
import shutil
import socket
import subprocess
import tarfile
import tempfile

import rehearse as api

REV = "2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9"
MANIFEST = "sha256:fbe2ecfc4035f47f2029d7fe55064f8a4ba1d7ff17443737aab0b3e1e355bc3b"
CONFIG = "sha256:44fbd8801bb7162f7d326aacb14d29bce7e73276581ba023ad4947f2ec7aeb83"
IMAGE = "ghcr.io/jason-roesgen/koito-test@" + MANIFEST
BASE = Path("/srv/koito-test")
SESSION = "koito-68-" + secrets.token_hex(8)
LABEL = "org.koito.restore-session"
DOCKER = ["sudo", "-n", "docker", "--host", "unix:///var/run/docker.sock"]


def docker(*args, **kw):
    return subprocess.check_output(DOCKER + list(args), timeout=kw.pop("timeout", 60), **kw).decode().strip()


def baseline():
    fields = docker("container", "inspect", "--format",
                    "{{.Id}} {{.State.Status}} {{.RestartCount}} {{.State.StartedAt}}", "koito-jr-test-koito")
    assert fields.split()[1] == "running"
    con = http.client.HTTPConnection(api.HOST, 14110, timeout=5)
    try:
        con.request("GET", api.WEB + "/health")
        assert con.getresponse().status == 200
    finally:
        con.close()
    return fields


def image_config(info, archive):
    # The exact RepoDigest binds the platform manifest. Independently hash
    # serialized config bytes, even when Docker 29 reports a manifest as .Id.
    assert IMAGE in info["RepoDigests"] and info["Id"] in (CONFIG, MANIFEST)
    assert (info["Os"], info["Architecture"]) == ("linux", "arm64")
    with tarfile.open(fileobj=archive) as tar:
        def read(name):
            item = tar.getmember(name)
            assert item.isfile() and 0 < item.size <= 2 << 20
            return tar.extractfile(item).read()
        entry, = json.loads(read("manifest.json"))
        raw = read(entry["Config"])
    assert "sha256:" + hashlib.sha256(raw).hexdigest() == CONFIG
    cfg = json.loads(raw)
    assert (cfg["os"], cfg["architecture"]) == ("linux", "arm64")
    assert cfg["rootfs"]["diff_ids"] == info["RootFS"]["Layers"]
    for labels in (info["Config"]["Labels"], cfg["config"]["Labels"]):
        assert labels["org.opencontainers.image.revision"] == REV
        assert labels["org.opencontainers.image.version"] == "ci-arm64-" + REV[:12]


def ensure_image():
    try:
        raw = docker("image", "inspect", IMAGE, stderr=subprocess.PIPE)
    except subprocess.CalledProcessError as e:
        if b"No such image" not in e.stderr and b"No such object" not in e.stderr:
            raise RuntimeError("Cannot inspect Docker cache") from None
        with tempfile.TemporaryDirectory(dir="/dev/shm", prefix=SESSION) as config:
            cmd = ["--config", config]
            try:
                user = input("GitHub username with TEST read access: ").strip()
                token = getpass.getpass("GHCR read:packages token (hidden): ")
                assert user and token
                docker(*cmd, "login", "ghcr.io", "--username", user, "--password-stdin",
                       input=(token + "\n").encode(), stderr=subprocess.DEVNULL)
                del token
                docker(*cmd, "pull", "--platform=linux/arm64", IMAGE, timeout=240)
            finally:
                docker(*cmd, "logout", "ghcr.io", stderr=subprocess.DEVNULL)
        raw = docker("image", "inspect", IMAGE)
    info, = json.loads(raw)
    with tempfile.TemporaryFile(dir=BASE) as archive:
        subprocess.run(DOCKER + ["image", "save", IMAGE], check=True, stdout=archive, timeout=180)
        archive.seek(0)
        image_config(info, archive)
    print("PASS · linux/arm64, immutable manifest, config bytes, revision and version")


def guard():
    assert shutil.disk_usage(BASE).free >= 12 << 30
    assert subprocess.check_output(["vcgencmd", "get_throttled"], text=True).strip() == "throttled=0x0"
    assert int(Path("/sys/class/thermal/thermal_zone0/temp").read_text()) < 75000
    available = Path("/proc/meminfo").read_text().split("MemAvailable:")[1].split()[0]
    assert int(available) >= 512 * 1024


def check_container(info, data, scratch):
    assert info["Config"]["Labels"][LABEL] == SESSION
    assert info["Image"] in (CONFIG, MANIFEST) and info["Config"]["Image"] == IMAGE
    assert info["State"]["Running"] and info["RestartCount"] == 0
    assert {m["Destination"]: m["Source"] for m in info["Mounts"]} == {
        "/etc/koito": str(data), "/scratch": str(scratch)}
    assert set(info["NetworkSettings"]["Networks"]) == {SESSION}
    binding, = info["NetworkSettings"]["Ports"]["4110/tcp"]
    assert binding["HostIp"] == "127.0.0.1"
    host = info["HostConfig"]
    assert host["RestartPolicy"]["Name"] == "no"
    assert (host["NanoCpus"], host["Memory"], host["MemorySwap"]) == (2000000000, 1 << 30, 1 << 30)
    return int(binding["HostPort"])


class PiServer(api.Server):
    def __enter__(self):
        guard()
        settings = dict(KOITO_CONFIG_DIR="/etc/koito", KOITO_BIND_ADDR="0.0.0.0", KOITO_LISTEN_PORT="4110",
                        KOITO_LOGIN_GATE="true", KOITO_SKIP_IMPORT="true", KOITO_DISABLE_MUSICBRAINZ="true",
                        KOITO_DISABLE_DEEZER="true", KOITO_DISABLE_COVER_ART_ARCHIVE="true",
                        KOITO_ENABLE_LBZ_RELAY="false", KOITO_NAVIDROME_METADATA="false",
                        KOITO_WRAPPED_SOUNDTRACK="false", KOITO_FETCH_IMAGES_DURING_IMPORT="false",
                        KOITO_WRAPPED_PREMIERE_LOCK="true", KOITO_WRAPPED_PREMIERE_TZ="Europe/Berlin",
                        KOITO_WRAPPED_PREMIERE_AT="12-31T00:00", KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="false",
                        TMPDIR="/scratch", SQLITE_TMPDIR="/scratch")
        env = self.path / "container.env"
        env.write_text("".join(f"{key}={value}\n" for key, value in settings.items()))
        name = SESSION + "-" + self.path.name
        self.cookie = None
        self.cid = docker("create", "--pull=never", "--platform=linux/arm64", "--restart=no",
                          "--name", name, "--label", LABEL+"="+SESSION, "--network", SESSION,
                          "--user", f"{os.getuid()}:{os.getgid()}", "--cpus", "2", "--memory", "1g",
                          "--memory-swap", "1g", "--log-driver", "local", "--log-opt", "max-size=5m",
                          "--publish", "127.0.0.1::4110/tcp", "--env-file", str(env),
                          "--mount", f"type=bind,source={self.data},target=/etc/koito",
                          "--mount", f"type=bind,source={self.scratch},target=/scratch", IMAGE)
        try:
            docker("start", self.cid)
            self.port = check_container(self.inspect(), self.data, self.scratch)

            def healthy():
                try:
                    return self.call(api.WEB + "/health", raw=True) is not None
                except (OSError, http.client.HTTPException, RuntimeError):
                    return False
            api.poll(healthy)
            self.call(api.WEB + "/login", {"username": "phase64", "password": self.password}, 204)
            self.lock()
            self.check_disabled()
            return self
        except BaseException:
            self.close()
            raise

    def inspect(self):
        info, = json.loads(docker("container", "inspect", self.cid))
        assert info["Id"] == self.cid and info["Config"]["Labels"][LABEL] == SESSION
        return info

    def close(self):
        if self.inspect()["State"]["Running"]:
            docker("stop", "--time", "15", self.cid)
        state = self.inspect()["State"]
        docker("rm", self.cid)
        assert not state["OOMKilled"] and state["ExitCode"] not in (137, 139)


@contextmanager
def isolation():
    assert socket.gethostname() == "pi-4-node-02" and platform.machine() == "aarch64"
    assert BASE.resolve(strict=True) == BASE and os.getuid() != 0
    guard()
    original = baseline()
    try:
        ensure_image()
        guard()
        network = docker("network", "create", "--label", LABEL+"="+SESSION, SESSION)
        try:
            yield BASE, PiServer
        finally:
            obj, = json.loads(docker("network", "inspect", network))
            assert obj["Labels"][LABEL] == SESSION and obj["Id"] == network
            docker("network", "rm", network)
    finally:
        assert baseline() == original
        print("PASS · existing TEST remained healthy with unchanged container and restart state")
    guard()
