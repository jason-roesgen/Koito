"""Owner-run Pi #1 metadata inspection. Only the redacted report crosses SSH."""
import http.client
import itertools
import json
import os
from pathlib import Path
import platform
import re
import shlex
import shutil
import stat
import subprocess
import sys
import time

TARGET = "pi4@192.168.178.24"
PROD, RC, OLD = "koito", "koito-rc", "koito-rc-before-subsonic"
NAMES = (PROD, RC, OLD)
DOCKER = ("/usr/bin/docker", "--host", "unix:///var/run/docker.sock")
PHASE = "host identity"


def run(*args):
    return subprocess.check_output(args, stderr=subprocess.DEVNULL, text=True, timeout=15).strip()


def docker(*args):
    return run(*DOCKER, *args)


def show(label, **fields):
    print(label, json.dumps(fields, sort_keys=True), flush=True)


def safe(value, pattern):
    return value if isinstance(value, str) and re.fullmatch(pattern, value) else "unknown"


def digest(value):
    return safe(value, r"sha256:[0-9a-f]{64}")


def fs(path):
    device, kind = run("findmnt", "-n", "-o", "SOURCE,FSTYPE", "-T", str(path)).split()
    return dict(device=safe(device, r"/dev/(?:sd[a-z]\d*|mmcblk\d+p?\d*)|tmpfs|folder2ram"),
                filesystem=safe(kind, r"ext[234]|tmpfs|overlay|xfs|btrfs|zfs"),
                free_GiB=round(shutil.disk_usage(path).free / 2**30, 2))


def pressure():
    fields = dict(line.split()[:2] for line in Path("/proc/vmstat").read_text().splitlines())
    ram = Path("/proc/meminfo").read_text().split("MemAvailable:")[1].split()[0]
    return int(ram) // 1024, int(fields["pswpin"]), int(fields["pswpout"])


def host():
    release = platform.freedesktop_os_release()
    model = Path("/proc/device-tree/model").read_text().rstrip("\0")
    if not model.startswith("Raspberry Pi 4 Model B") or platform.machine() != "aarch64":
        raise ValueError()
    srv = Path("/srv")
    disk = fs(srv)
    meta = srv.lstat()
    suitable = (disk["device"] == "/dev/sda2" and disk["filesystem"] == "ext4"
                and srv.resolve(strict=True) == srv and stat.S_ISDIR(meta.st_mode)
                and meta.st_uid == 0 and not meta.st_mode & 0o022
                and meta.st_dev == Path("/dev/sda2").stat().st_rdev
                and not os.statvfs(srv).f_flag & os.ST_RDONLY)
    mem = Path("/proc/meminfo").read_text().split("MemTotal:")[1].split()[0]
    block = Path("/sys/block/sda")
    show("host", model="Pi 4 Model B", architecture="aarch64", ram_MiB=int(mem)//1024,
         debian=release.get("ID") == "debian", version=safe(release.get("VERSION_ID"), r"[0-9.]+"),
         bookworm=release.get("VERSION_CODENAME") == "bookworm",
         omv_config_present=Path("/etc/openmediavault/config.xml").is_file(),
         sandisk=any("sandisk" in p.read_text().lower() for p in
                     (block/"device/model", block/"device/vendor") if p.is_file()),
         sda_GB=round(int((block/"size").read_text())*512/10**9) if block.exists() else None,
         rotational=int((block/"queue/rotational").read_text()) if block.exists() else None,
         srv=disk, root_same_disk_partition=meta.st_dev == Path("/").stat().st_dev,
         srv_expected_mount=suitable, var_tmp=fs("/var/tmp"))
    try:
        compose = safe(docker("compose", "version", "--short"), r"v?[0-9.]+")
    except subprocess.CalledProcessError:
        compose = "unavailable"
    version, arch, driver = docker("info", "--format", "{{.ServerVersion}} {{.Architecture}} {{.Driver}}").split()
    show("docker", server=safe(version, r"[0-9.]+"), architecture=safe(arch, "aarch64|arm64"),
         driver=safe(driver, "overlay2|overlayfs|btrfs|zfs"), compose=compose)
    first = pressure()
    time.sleep(2)
    last = pressure()
    show("pressure sample", available_MiB=min(first[0], last[0]), swap_in_pages=last[1]-first[1],
         swap_out_pages=last[2]-first[2])


def paths(obj):
    for mount in obj["Mounts"]:
        if mount["Type"] not in ("volume", "bind") or not mount.get("Source"):
            raise ValueError()
        p = Path(mount["Source"])
        if not p.is_absolute() or p.resolve(strict=True) != p:
            raise ValueError()
        yield p


def ancestors(path):
    return {(s.st_dev, s.st_ino) for s in (p.stat() for p in (path, *path.parents))}


def intersects(a, b):
    # Include nested paths and bind aliases of the same directory.
    x, y = a.stat(), b.stat()
    return (x.st_dev, x.st_ino) in ancestors(b) or (y.st_dev, y.st_ino) in ancestors(a)


def database(obj, env, proc=Path("/proc")):
    if any(env.get(k) for k in ("KOITO_DATABASE_URL", "KOITO_DATABASE_URL_FILE", "KOITO_CONFIG_DIR_FILE")):
        raise ValueError()
    inside = Path(env.get("KOITO_CONFIG_DIR") or "/etc/koito") / "koito.db"
    if not inside.is_absolute() or ".." in inside.parts:
        raise ValueError()
    root, mount = max(((Path(m["Destination"]), m) for m in obj["Mounts"]
                       if inside.is_relative_to(m["Destination"])), key=lambda x: len(x[0].parts))
    path = Path(mount["Source"]) / inside.relative_to(root)
    if path.resolve(strict=True) != path or not path.is_file() or root == inside:
        raise ValueError()
    pid = obj["State"]["Pid"]
    live = proc / str(pid) / "root" / inside.relative_to("/")
    opened = False
    if pid > 0:
        if not live.samefile(path):
            raise ValueError()
        for fd in (proc / str(pid) / "fd").iterdir():
            try:
                if fd.samefile(path):
                    opened = True
                    break
            except FileNotFoundError:
                continue
    files = {}
    for suffix in ("", "-wal", "-shm"):
        f = Path(str(path) + suffix)
        if f.is_symlink():
            raise ValueError()
        if f.exists():
            if not f.is_file() or (pid and not f.samefile(Path(str(live) + suffix))):
                raise ValueError()
            files[suffix or "main"] = f.stat()
    def owner(s):
        return f"{s.st_uid}:{s.st_gid} {stat.S_IMODE(s.st_mode):04o}"
    details = dict(mount_type=mount["Type"], mount_index=obj["Mounts"].index(mount),
                   writable=mount["RW"], open_fd=opened if pid else None,
                   target=safe(str(root), "/etc/koito|/config|/data|/etc|/app/data"),
                   directory=owner(path.parent.stat()), files={k: owner(v) for k, v in files.items()},
                   storage=fs(path), db_set_MiB=round(sum(v.st_size for v in files.values())/2**20, 1))
    return details, {(s.st_dev, s.st_ino) for s in files.values()}


def ports(bindings):
    return sorted((key, ip if ip in ("127.0.0.1", "::1", "0.0.0.0", "::", "") else "other",
                   str(int(b["HostPort"])) if b["HostPort"] else "dynamic")
                  for key, items in (bindings or {}).items() for b in items or []
                  for ip in [b["HostIp"]])


def staging(obj, env):
    img, = json.loads(docker("image", "inspect", obj["Image"]))
    if img["Id"] != obj["Image"] or digest(img["Id"]) == "unknown":
        raise ValueError()
    labels = img["Config"].get("Labels") or {}
    cfg = obj["Config"]
    hints = cfg.get("Labels") or {}
    mechanism = "unconfirmed"
    if hints.get("com.docker.swarm.service.id"):
        mechanism = "swarm"
    elif hints.get("com.docker.compose.project") and hints.get("com.docker.compose.service"):
        mechanism = "compose labels"
    elif any(k.startswith("io.portainer.") for k in hints):
        mechanism = "portainer hint"
    show("STAGING image", id=img["Id"], reference=safe(cfg["Image"],
         r"(?:ghcr.io/jason-roesgen/)?koito(?:-test|-jr)?(?::[a-zA-Z0-9_.-]+|@sha256:[0-9a-f]{64})?"),
         repo_digests=sorted({digest(d.split("@")[-1]) for d in img.get("RepoDigests") or []}),
         version_label=safe(labels.get("org.opencontainers.image.version"),
                            r"v?\d+(?:\.\d+){1,2}(?:-rc\.?\d+)?|ci-arm64-[a-f0-9]{12}"),
         revision=safe(labels.get("org.opencontainers.image.revision"), "[a-f0-9]{40}"),
         platform=safe(img["Os"]+"/"+img["Architecture"], "linux/(arm64|amd64|arm)"),
         manager=mechanism, compose_files_label=bool(hints.get("com.docker.compose.project.config_files")))
    hc = obj["HostConfig"]
    show("STAGING settings", restart=safe(hc["RestartPolicy"]["Name"], "no|always|unless-stopped|on-failure"),
         cpuset=safe(hc.get("CpusetCpus"), "[0-9,-]*"),
         privileged=hc["Privileged"], auto_remove=hc["AutoRemove"], read_only_root=hc["ReadonlyRootfs"],
         **{k: hc.get(k) for k in ("NanoCpus", "CpuQuota", "CpuPeriod", "CpuShares", "Memory",
                                    "MemorySwap", "MemoryReservation", "PidsLimit")})
    def setting(key):
        if env.get(key + "_FILE"):
            return "file reference"
        if not env.get(key):
            return "unset"
        return safe(env[key].lower(), "true|false|1|0")
    show("STAGING environment hints", **{k: setting("KOITO_"+k) for k in (
        "LOGIN_GATE", "WRAPPED_PREMIERE_LOCK", "EXPERIMENTAL_SPOTIFY_IMPORT", "ENABLE_LBZ_RELAY",
        "WRAPPED_SOUNDTRACK", "NAVIDROME_METADATA", "SKIP_IMPORT")},
        berlin=env.get("KOITO_WRAPPED_PREMIERE_TZ") == "Europe/Berlin",
        schedule=env.get("KOITO_WRAPPED_PREMIERE_AT") == "12-31T00:00",
        subsonic_configured=all(env.get(k) or env.get(k+"_FILE") for k in
                                 ("KOITO_SUBSONIC_URL", "KOITO_SUBSONIC_PARAMS")))


def health(bindings, port, inside="4110"):
    if not any(k == inside+"/tcp" and ip in ("0.0.0.0", "127.0.0.1") and p == str(port)
               for k, ip, p in bindings):
        return "unverified binding"
    con = http.client.HTTPConnection("127.0.0.1", port, timeout=4)
    try:
        con.request("GET", "/apis/web/v1/health")
        return con.getresponse().status
    except (OSError, http.client.HTTPException):
        return "unreachable"
    finally:
        con.close()


def snapshot():
    listed = set(docker("ps", "-a", "--format", "{{.Names}}").splitlines())
    wanted = [n for n in NAMES if n in listed]
    objects = json.loads(docker("container", "inspect", *wanted)) if wanted else []
    result = {obj["Name"].removeprefix("/"): obj for obj in objects}
    if set(result) != set(wanted):
        raise ValueError()
    return result


def stamp(objects):
    return {n: (o["Id"], o["State"]["Pid"], o["State"]["StartedAt"], o["RestartCount"],
                o["Mounts"], o["NetworkSettings"].get("Ports"), o["NetworkSettings"].get("Networks"))
            for n, o in objects.items()}


def survey():
    global PHASE
    PHASE = "Docker inventory"
    objects = snapshot()
    unhealthy = set(docker("ps", "--filter", "health=unhealthy", "--format", "{{.Names}}").splitlines())
    show("Docker health", gluetun_unhealthy="arr-gluetun" in unhealthy,
         other_unhealthy=bool(unhealthy - {"arr-gluetun"}))
    mounts, identities, networks, aliases = {}, {}, {}, {}
    for name in NAMES:
        PHASE = name + " metadata"
        if name not in objects:
            show(name, state="absent")
            continue
        obj = objects[name]
        state, net, hc = obj["State"], obj["NetworkSettings"], obj["HostConfig"]
        env = dict(s.split("=", 1) for s in obj["Config"].get("Env") or [] if "=" in s)
        if name == RC:
            staging(obj, env)
        bindings = ports(net.get("Ports"))
        networks[name] = set(net.get("Networks") or {})
        listen = env.get("KOITO_LISTEN_PORT") or ("unknown" if env.get("KOITO_LISTEN_PORT_FILE") else "4110")
        show(name, state=state["Status"], restarts=obj["RestartCount"],
             docker_health=(state.get("Health") or {}).get("Status", "absent"),
             configured_ports=ports(hc.get("PortBindings")), live_ports=bindings,
             health_http=health(bindings, 4111 if name == RC else 4110, listen)
             if name != OLD and state["Status"] == "running" else "skipped",
             mode=hc["NetworkMode"] if hc["NetworkMode"] in ("bridge", "host", "none", "default")
             else "container" if hc["NetworkMode"].startswith("container:") else "custom",
             networks=[aliases.setdefault(n, len(aliases)+1) for n in sorted(networks[name])],
             mounts=len(obj["Mounts"]))
        try:
            mounts[name] = list(paths(obj))
            detail, identities[name] = database(obj, env)
            show(name+" database", **detail)
        except (OSError, ValueError, RuntimeError, subprocess.SubprocessError):
            show(name+" database", verification="unresolved")
    for a, b in itertools.combinations(objects, 2):
        PHASE = "isolation"
        overlap = None
        if a in mounts and b in mounts:
            overlap = any(intersects(x, y) for x in mounts[a] for y in mounts[b])
        show(a+" / "+b, shared_or_nested_mount=overlap,
             shared_database_inode=bool(identities[a] & identities[b])
             if a in identities and b in identities else None,
             shared_network=bool(networks[a] & networks[b]) if networks[a] and networks[b] else None)
    PHASE = "stability"
    if stamp(objects) != stamp(snapshot()):
        raise ValueError()
    print("Inventory complete. Unknowns and shared resources require review. No upgrade approved.")


def main():
    global PHASE
    if sys.argv[1:] == ["--remote"]:
        try:
            if os.geteuid() != 0:
                raise ValueError()
            PHASE = "host, storage and Docker"
            host()
            survey()
        except Exception:
            sys.exit("STOP · inspection incomplete at " + PHASE + ". Details suppressed for privacy.")
    elif sys.argv[1:] == [] and sys.stdin.isatty() and sys.stdout.isatty():
        # Inline script contains no secrets. A single terminal handles both password prompts.
        source = Path(__file__).read_text()
        command = ('test "$(id -un)" = pi4 && '
                   'test "$(printf %s "$SSH_CONNECTION" | cut -d " " -f 3)" = 192.168.178.24 || exit 1; '
                   'exec sudo -- /usr/bin/python3 -I -S -B -c ' + shlex.quote(source) + ' --remote')
        sys.exit(subprocess.call(["ssh", "-t", "-F", "/dev/null", "-o", "StrictHostKeyChecking=yes",
                  "-o", "UpdateHostKeys=no", "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes",
                  "-o", "PubkeyAuthentication=no", "-o", "ConnectTimeout=10", TARGET, command]))
    else:
        sys.exit("Run this script without arguments in an interactive terminal.")


if __name__ == "__main__":
    main()
