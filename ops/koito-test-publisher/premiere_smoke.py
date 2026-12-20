"""Exercise the real image with a disposable volume and a controlled premiere schedule."""
import datetime as dt
import http.cookiejar
import json
from pathlib import Path
import secrets
import sqlite3
import sys
import tempfile
import time
import urllib.error
import urllib.request
from contextlib import contextmanager, closing
from zoneinfo import ZoneInfo

from docker_smoke import docker, inspect, LABEL, RejectRedirects

ZONE_NAME = "Europe/Berlin"
ZONE = ZoneInfo(ZONE_NAME)
WEB = "/apis/web/v1"
LEGACY = WEB + "/wrapped/editions"
PERSONAL = WEB + "/wrapped/personal-editions"
PREMIERE = WEB + "/wrapped/premiere"
FIXTURE = "Synthetic TEST hidden track"


def require(condition, label):
    if not condition:
        raise RuntimeError(label)
    print("PASS", label, flush=True)


def startup(root, image, volume, owner, password, lock, at=None):
    @contextmanager
    def container():
        name = f"koito-test-premiere-{secrets.token_hex(10)}"
        env = {
            "KOITO_CONFIG_DIR": "/etc/koito", "KOITO_BIND_ADDR": "0.0.0.0",
            "KOITO_LISTEN_PORT": "4110", "KOITO_LOGIN_GATE": "true", "KOITO_SKIP_IMPORT": "true",
            "KOITO_DISABLE_MUSICBRAINZ": "true", "KOITO_DISABLE_DEEZER": "true",
            "KOITO_DISABLE_COVER_ART_ARCHIVE": "true", "KOITO_ENABLE_LBZ_RELAY": "false",
            "KOITO_WRAPPED_PREMIERE_LOCK": "true" if lock else "false",
            "KOITO_WRAPPED_PREMIERE_TZ": ZONE_NAME,
            "KOITO_DEFAULT_USERNAME": "disposable-smoke", "KOITO_DEFAULT_PASSWORD": password,
        }
        if at is not None:
            env["KOITO_WRAPPED_PREMIERE_AT"] = at.strftime("%m-%dT%H:%M")
        env_path = root / "test.env"
        env_path.touch(mode=0o600)
        env_path.write_text("".join(f"{key}={value}\n" for key, value in env.items()))
        try:
            docker("run", "--detach", "--pull=never", "--platform=linux/arm64", "--restart=no",
                   "--name", name, "--label", f"{LABEL}={owner}", "--publish", "127.0.0.1::4110/tcp",
                   "--mount", f"type=volume,source={volume},target=/etc/koito",
                   "--env-file", str(env_path), image)
            info = inspect("container", name)
            host = info["NetworkSettings"]["Ports"]["4110/tcp"][0]
            require(host["HostIp"] == "127.0.0.1", "Premiere fixture is loopback-only")
            base = "http://127.0.0.1:" + host["HostPort"]
            jar = http.cookiejar.CookieJar()
            client = urllib.request.build_opener(
                urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(jar), RejectRedirects())

            def request(path, data=None, expected=200, headers=None, raw=False):
                body = None if data is None else json.dumps(data).encode()
                req = urllib.request.Request(base + path, body, {
                    **({"Content-Type": "application/json"} if body else {}), **(headers or {}),
                })
                try:
                    response = client.open(req, timeout=5)
                except urllib.error.HTTPError as error:
                    response = error
                with response:
                    payload = response.read()
                    if response.status != expected:
                        raise RuntimeError(f"{path.split('?')[0]} returned {response.status}, expected {expected}")
                    if expected == 423:
                        require(response.headers.get("Cache-Control") == "private, no-store"
                                and FIXTURE.encode() not in payload and b'"totals"' not in payload,
                                f"Locked response contains no report data for {path.split('?')[0]}")
                return payload if raw else json.loads(payload) if payload else None

            until = time.monotonic() + 30
            while True:
                try:
                    request(WEB + "/health", raw=True)
                    break
                except (OSError, RuntimeError):
                    if time.monotonic() >= until or not inspect("container", name)["State"]["Running"]:
                        raise RuntimeError("Premiere fixture failed to start") from None
                    time.sleep(0.25)
            yield name, request
        finally:
            env_path.unlink(missing_ok=True)
            info = inspect("container", name)
            if info is not None:
                if (info["Config"].get("Labels") or {}).get(LABEL) != owner:
                    raise RuntimeError("Unexpected Premiere fixture container owner")
                docker("rm", "-f", name)
    return container()


def login(request, password):
    request(WEB + "/login", {"username": "disposable-smoke", "password": password}, expected=204)


def verify_cold_start(root, name, request):
    state = request(PREMIERE)
    now = dt.datetime.fromisoformat(state["server_time"]).astimezone(ZONE)
    unlock = dt.datetime(now.year, 12, 31, tzinfo=ZONE)
    require(state["timezone"] == ZONE_NAME and state["year"] == now.year
            and dt.datetime.fromisoformat(state["unlock_at"]) == unlock
            and state["locked"] == (now < unlock), "Named timezone and December 31 00:00 on first startup")
    docker("exec", name, "sh", "-ec", """
        test -s /app/client/build/client/index.html
        test ! -e /app/test_assets
        test -z "$(find /app/client/build/client -name '*WrappedArchivePreview*' -print -quit)"
        if grep -rlF --include='*.js' 'Fictional listening history' /app/client/build/client; then
            exit 1
        else
            test "$?" -eq 1
        fi
    """)
    require(True, "Production bundle excludes development-only Wrapped preview and demo fixtures")
    docker("stop", name)
    docker("cp", f"{name}:/etc/koito/koito.db", str(root / "checked.db"))
    with closing(sqlite3.connect(f"file:{root / 'checked.db'}?mode=ro", uri=True)) as db:
        require(db.execute("SELECT version_id FROM goose_db_version WHERE is_applied ORDER BY id DESC LIMIT 1").fetchone() == (20,)
                and db.execute("PRAGMA quick_check").fetchone() == ("ok",), "SQLite migration 020 and quick check")


def run(image):
    with tempfile.TemporaryDirectory(prefix="koito-test-premiere-") as directory:
        root = Path(directory)
        owner, password = secrets.token_hex(12), secrets.token_urlsafe(24)
        volume = f"koito-test-premiere-{owner}"
        docker("volume", "create", "--label", f"{LABEL}={owner}", volume)
        try:
            with startup(root, image, volume, owner, password, lock=True) as (name, request):
                verify_cold_start(root, name, request)

            with startup(root, image, volume, owner, password, lock=False) as (_, request):
                login(request, password)
                now = dt.datetime.now(ZONE)
                year = now.year
                key = request(WEB + "/user/apikeys")[0]["key"]
                event = {"listened_at": int(now.timestamp()), "track_metadata": {
                    "track_name": FIXTURE, "artist_name": "Synthetic TEST artist",
                    "release_name": "Synthetic TEST album", "additional_info": {"duration": 180},
                }}
                request("/apis/listenbrainz/1/submit-listens", {"listen_type": "single", "payload": [event]},
                        headers={"Authorization": "Token " + key}, raw=True)
                legacy_payload = {"year": year, "rank_by": "plays", "name": "Synthetic TEST legacy"}
                legacy_id = request(LEGACY + "?tz=" + ZONE_NAME, legacy_payload, expected=201)["id"]
                legacy_path = LEGACY + "/" + legacy_id
                frozen_legacy = request(legacy_path)
                generate = {"year": year, "sources": ["navidrome", "spotify"], "duration_mode": "hybrid"}
                preview_path = PERSONAL + "/preview"
                save_preview = request(preview_path + "?tz=" + ZONE_NAME, generate, expected=201)
                pending = request(preview_path + "?tz=" + ZONE_NAME, generate, expected=201)
                request(PERSONAL, {"reference": save_preview["reference"], "name": "Synthetic TEST personal"}, expected=201)
                saved_path = PERSONAL + "/" + save_preview["reference"]
                frozen_personal = request(saved_path)
                require(frozen_legacy["snapshot"]["report"]["totals"]["plays"] == 1
                        and frozen_personal["snapshot"]["report"]["sources"] == ["navidrome", "spotify"],
                        "Legacy and personal snapshots created from synthetic fixtures")

            # Control the configured boundary while leaving the real runner clock intact.
            unlock = (dt.datetime.now(ZONE) + dt.timedelta(minutes=2)).replace(second=0, microsecond=0)
            require(unlock.year == year and unlock.utcoffset() == now.utcoffset(),
                    "Controlled schedule stays within the fixture year and timezone offset")
            with startup(root, image, volume, owner, password, lock=True, at=unlock) as (_, request):
                login(request, password)
                state = request(PREMIERE)
                require(state["locked"] and dt.datetime.fromisoformat(state["unlock_at"]) == unlock,
                        "Controlled image schedule starts locked")
                query = f"?year={year}&tz={ZONE_NAME}"
                live = WEB + "/wrapped"
                scoped = WEB + "/analytics/wrapped"
                request(live + query, expected=423)
                for sources in ("", "&source=navidrome", "&source=spotify", "&source=navidrome&source=spotify"):
                    request(scoped + query + sources, expected=423)
                request(legacy_path, expected=423)
                request(LEGACY, legacy_payload, expected=423)
                request(saved_path, expected=423)
                request(saved_path + "?view=report", expected=423)
                request(preview_path + "/" + pending["reference"], expected=423)
                request(preview_path, generate, expected=423)
                request(PERSONAL, {"reference": pending["reference"], "name": "Synthetic TEST pending"}, expected=423)
                request(WEB + "/wrapped/soundtrack/1", expected=423)
                require(request(LEGACY) == [] and request(PERSONAL) == [], "Current editions hidden from listings")
                past = request(live + f"?year={year - 1}&tz={ZONE_NAME}")
                require(past["period"]["year"] == year - 1
                        and all(entry["year"] < year for entry in past["memories"]["years"])
                        and FIXTURE not in json.dumps(past),
                        "Prior-year Wrapped stays available without current-year Time Machine data")
                for path in ("/wrapped", "/wrapped/studio", "/wrapped/playground"):
                    page = request(path, raw=True)
                    require(b"<html" in page.lower() and FIXTURE.encode() not in page, "Recap bootstrap is spoiler-free")
                request(PREMIERE + "/override", {"year": year}, expected=400)
                deadline = time.monotonic() + 135
                while state["locked"] and time.monotonic() < deadline:
                    time.sleep(0.5)
                    state = request(PREMIERE)
                require(not state["locked"] and dt.datetime.fromisoformat(state["server_time"]) >= unlock,
                        "Actual image unlocks automatically on its configured server boundary")
                require(request(legacy_path) == frozen_legacy and request(saved_path) == frozen_personal
                        and request(saved_path + "?view=report")["report"] == frozen_personal["snapshot"]["report"],
                        "Legacy and personal snapshots and report presentation stay unchanged")
        finally:
            info = inspect("volume", volume)
            if info is not None:
                if info.get("Labels", {}).get(LABEL) != owner:
                    raise RuntimeError("Unexpected Premiere fixture volume owner")
                docker("volume", "rm", volume)


if __name__ == "__main__":
    run(sys.argv[1])
