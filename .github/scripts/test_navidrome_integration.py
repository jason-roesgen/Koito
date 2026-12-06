"""Test real Navidrome metadata and Wrapped streaming with generated audio on localhost."""

import argparse
from array import array
from contextlib import closing, contextmanager
import hashlib
import json
import os
from pathlib import Path
import shutil
import sqlite3
import subprocess
import tempfile
import time
from urllib.parse import urlencode
import uuid

import test_security_upgrade as koito


NAV_USER = "fixture"
PASSWORD = "Local-integration-only-64"
RECORDING = "11111111-1111-4111-8111-111111111111"
ALTERNATE = "22222222-2222-4222-8222-222222222222"
EDITION = "33333333-3333-4333-8333-333333333333"
LIVE_EDITION = "44444444-4444-4444-8444-444444444444"
ARTIST = "55555555-5555-4555-8555-555555555555"
START = 1704067200
METADATA = "/navidrome-metadata"
SOUNDTRACK = "/wrapped/soundtrack"


def generate_library(root):
    music = root / "music"
    music.mkdir()
    samples = {}
    for name, seconds, frequency in (("long", 20, 440), ("other", 20, 554), ("live", 20, 660), ("short", 2, 330)):
        sample = root / f"{name}.flac"
        subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", f"sine=frequency={frequency}",
                        "-t", str(seconds), str(sample)], check=True, timeout=15)
        samples[name] = sample

    def track(filename, title, album, number, sample="short", tags=()):
        path = music / filename
        shutil.copyfile(samples[sample], path)
        values = (f"TITLE={title}", f"ALBUM={album}", "ARTIST=Koito Fixture Artist", "ALBUMARTIST=Koito Fixture Artist",
                  f"MUSICBRAINZ_ARTISTID={ARTIST}", f"MUSICBRAINZ_ALBUMARTISTID={ARTIST}",
                  f"TRACKNUMBER={number}", *tags)
        subprocess.run(["metaflac", *(f"--set-tag={tag}" for tag in values), str(path)], check=True, timeout=10)
        return path

    rich = track("a.flac", "Fixture Theme", "Fixture Studio", 1, "long", (
        "GENRE=Jazz", "GENRE=Soul", "MOOD=Warm", "MOOD=Reflective", "BPM=123", "DATE=2018-03-12",
        "ORIGINALDATE=1998-07-05", "RELEASETYPE=album", f"MUSICBRAINZ_TRACKID={RECORDING}",
        f"MUSICBRAINZ_ALBUMID={EDITION}", "ISRC=USAAA1800001",
    ))
    track("b.flac", "Fixture Encore", "Fixture Studio", 2, "other", (
        f"MUSICBRAINZ_ALBUMID={EDITION}", "DATE=2018-03-12", "ORIGINALDATE=1998-07-05", "RELEASETYPE=album",
    ))
    track("c.flac", "Fixture Theme (Live)", "Fixture Live", 1, "live", (
        f"MUSICBRAINZ_TRACKID={ALTERNATE}", f"MUSICBRAINZ_ALBUMID={LIVE_EDITION}", "ALBUMVERSION=Live Cut",
    ))
    track("d.flac", "Fixture Duplicate", "Fixture Singles", 1)
    track("e.flac", "Fixture Duplicate", "Fixture Singles", 2)
    for index in range(246):
        track(f"page-{index:03d}.flac", f"Fixture Page {index:03d}", "Fixture Pagination", index + 1)
    return rich


@contextmanager
def native_server(binary, root, port):
    data = root / "navidrome"
    data.mkdir()
    with (root / "navidrome.log").open("w+") as log:
        process = subprocess.Popen([binary, "--address", "127.0.0.1", "--port", str(port), "--datafolder", str(data),
                                    "--musicfolder", str(root / "music"), "--scaninterval", "0", "--nobanner"],
                                   cwd=root, env={"PATH": os.environ["PATH"], "ND_ENABLEINSIGHTSCOLLECTOR": "false"},
                                   stdout=log, stderr=log)
        try:
            yield
        except Exception:
            log.seek(0)
            print("Navidrome startup/scan log tail:", *log.readlines()[-20:], sep="\n")
            raise
        finally:
            process.terminate()
            try:
                process.wait(10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(10)


@contextmanager
def container(docker, image, label, args):
    name = f"koito-interop-{label}-{uuid.uuid4().hex[:10]}"
    created = subprocess.run([*docker, "run", "--detach", "--pull=never", "--network=host",
                              "--name", name, "--user", f"{os.getuid()}:{os.getgid()}", *args, image],
                             check=True, capture_output=True, text=True, timeout=90)
    container_id = created.stdout.strip()
    assert len(container_id) == 64 and all(c in "0123456789abcdef" for c in container_id), created.stdout
    try:
        yield
    except Exception:
        subprocess.run([*docker, "logs", "--tail=25", container_id], check=False, timeout=15)
        raise
    finally:
        try:
            subprocess.run([*docker, "stop", "--time=8", container_id], check=False, capture_output=True, timeout=25)
        finally:
            subprocess.run([*docker, "rm", "--force", container_id], check=True, capture_output=True, timeout=25)


def docker_navidrome(docker, image, root, port):
    data = root / "navidrome"
    data.mkdir()
    return container(docker, image, "navidrome", [
        "--mount", f"type=bind,src={data},dst=/data",
        "--mount", f"type=bind,src={root / 'music'},dst=/music,readonly",
        "--env", "ND_ADDRESS=127.0.0.1", "--env", f"ND_PORT={port}",
        "--env", "ND_DATAFOLDER=/data", "--env", "ND_MUSICFOLDER=/music",
        "--env", "ND_SCANINTERVAL=0", "--env", "ND_ENABLEINSIGHTSCOLLECTOR=false",
    ])


@contextmanager
def docker_koito(docker, image, root, opts):
    port = koito.local_port()
    data = root / "koito"
    data.mkdir()
    settings = koito.env("koito", port, PASSWORD) | opts | {"KOITO_CONFIG_DIR": "/etc/koito"}
    settings.pop("PATH")  # Use the image's PATH.
    args = ["--mount", f"type=bind,src={data},dst=/etc/koito"]
    for name, value in settings.items():
        args.extend(["--env", f"{name}={value}"])
    with container(docker, image, "koito", args):
        wait_for(lambda: koito.req(port, koito.WEB + "/health")[0] == 200, "Koito container health")
        yield port, settings


def wait_for(check, description, seconds=40):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        try:
            value = check()
            if value:
                return value
        except (OSError, KeyError):
            pass
        time.sleep(.15)
    raise AssertionError(f"Timed out waiting for {description}")


def auth_params():
    salt = "local-fixture"
    return {"u": NAV_USER, "s": salt, "t": hashlib.md5((PASSWORD + salt).encode(), usedforsecurity=False).hexdigest()}


def subsonic(port, endpoint, **params):
    query = urlencode({**auth_params(), "v": "1.16.1", "c": "KoitoFixture", "f": "json", **params})
    _, _, body = koito.req(port, f"/rest/{endpoint}?{query}")
    result = json.loads(body)["subsonic-response"]
    assert result["status"] == "ok", result.get("error")
    return result


def inventory(port):
    return [song for offset in (0, 250) for song in subsonic(
        port, "search3", query="", albumCount=0, artistCount=0, songCount=250, songOffset=offset
    )["searchResult3"].get("song", [])]


def seed_koito(root):
    with closing(sqlite3.connect(root / "koito" / "koito.db")) as conn, conn:
        conn.execute("INSERT INTO artists(id,musicbrainz_id) VALUES(1,?)", (ARTIST,))
        conn.execute("INSERT INTO artist_aliases VALUES(1,'Koito Fixture Artist','test',1)")
        for index, name, mbid in ((1, "Fixture Studio", EDITION), (2, "Fixture Live", LIVE_EDITION),
                                  (3, "Fixture Singles", None), (4, "Koito Only", None)):
            conn.execute("INSERT INTO releases(id,musicbrainz_id) VALUES(?,?)", (index, mbid))
            conn.execute("INSERT INTO release_aliases VALUES(?,?,'test',1)", (index, name))
            conn.execute("INSERT INTO artist_releases VALUES(1,?,1)", (index,))
        for index, title, release, seconds, mbid, plays in (
            (1, "Fixture Theme", 1, 20, RECORDING, 30), (2, "Fixture Encore", 1, 20, None, 20),
            (3, "Fixture Theme (Live)", 2, 20, ALTERNATE, 10), (4, "Fixture Duplicate", 3, 2, None, 4),
            (5, "Unavailable Fixture", 4, 20, None, 1),
        ):
            conn.execute("INSERT INTO tracks VALUES(?,?,?,?)", (index, mbid, release, seconds))
            conn.execute("INSERT INTO track_aliases VALUES(?,?,'test',1)", (index, title))
            conn.execute("INSERT INTO artist_tracks VALUES(1,?,1)", (index,))
            conn.executemany("INSERT INTO listens(track_id,listened_at,user_id) VALUES(?,?,1)",
                             [(index, START + i * 60) for i in range(plays)])


def web(port, path, auth=None, method="GET", status=200):
    actual, _, body = koito.req(port, koito.WEB + path, method, headers=auth)
    assert actual == status, (path, actual, status, body[:300])
    return json.loads(body) if actual == 200 else None


def test_api(port, nav_port, auth, root, rich, rich_id):
    web(port, METADATA, status=401)
    assert web(port, METADATA, auth)["report"] is None
    db_path = root / "koito" / "koito.db"

    def snapshot():
        with closing(sqlite3.connect(db_path)) as conn:
            return conn.execute("SELECT track_id,external_id,metadata FROM navidrome_track_metadata ORDER BY track_id").fetchall()

    def sync(first=False):
        before = snapshot()
        preview = web(port, METADATA + "/preview", auth, "POST")
        report = preview["report"]
        assert (report["discovered"], report["matched"], report["ambiguous"], report["unmatched"]) == (251, 3, 2, 246), report
        assert snapshot() == before
        if first:
            print("Initial coverage:", {name: field["tracks"] for name, field in report["fields"].items()}, flush=True)
        apply = METADATA + "/apply/" + preview["preview_id"]
        assert web(port, apply, auth, "POST") == report
        web(port, apply, auth, "POST", 409)
        assert web(port, METADATA, auth)["report"] == report
        return snapshot()

    first = sync(first=True)
    assert [row[0] for row in first] == [1, 2, 3]
    assert first[0][1] == rich_id
    assert sync() == first
    subprocess.run(["metaflac", "--remove-tag=BPM", "--set-tag=BPM=131", str(rich)], check=True)
    subsonic(nav_port, "startScan", fullScan="true")
    wait_for(lambda: subsonic(nav_port, "getSong", id=rich_id)["song"].get("bpm") == 131, "rescanned BPM")
    refreshed = sync()
    assert [row[:2] for row in refreshed] == [row[:2] for row in first]
    assert json.loads(refreshed[0][2])["bpm"] == 131
    assert koito.stats(port, auth) == 65
    print("PASS authenticated Preview/Apply, pagination, duplicate refusal, repeated sync and BPM refresh", flush=True)


def assert_tone(data, expected):
    decoded = subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-i", "pipe:0", "-ss", "1", "-t", "1",
                              "-f", "s16le", "-ar", "8000", "-ac", "1", "pipe:1"],
                             input=data, capture_output=True, check=True, timeout=15).stdout
    points = array("h", decoded)
    assert len(points) == 8000
    measured = sum(a < 0 <= b for a, b in zip(points, points[1:]))
    assert abs(measured - expected) <= 3, (measured, expected)


def browser_check(port, root):
    driver_port = koito.local_port()

    def command(path, data=None, method=None):
        status, _, body = koito.req(driver_port, path, method or ("POST" if data is not None else "GET"), data)
        assert status == 200, (path, status, body[:600])
        return json.loads(body)["value"]

    session = None
    with (root / "browser.log").open("w") as log:
        driver = subprocess.Popen(["chromedriver", f"--port={driver_port}"], stdout=log, stderr=log)
        try:
            wait_for(lambda: command("/status")["ready"], "ChromeDriver")
            chrome = {"binary": shutil.which("chromium"), "args": ["--headless=new", "--no-sandbox", "--mute-audio",
                       "--disable-background-networking", "--proxy-server=http://127.0.0.1:1", "--window-size=1440,1000"]}
            session = command("/session", {"capabilities": {"alwaysMatch": {"browserName": "chrome", "goog:chromeOptions": chrome}}})["sessionId"]
            prefix = "/session/" + session

            def js(source, *args, asynchronous=False):
                return command(prefix + ("/execute/async" if asynchronous else "/execute/sync"), {"script": source, "args": args})

            def click(selector):
                element = command(prefix + "/element", {"using": "css selector", "value": selector})
                command(prefix + "/element/" + element["element-6066-11e4-a52e-4f735466cecf"] + "/click", {})

            base = f"http://127.0.0.1:{port}"
            command(prefix + "/url", {"url": base})
            status = js("""const done = arguments[1];
                fetch('/apis/web/v1/login', {method:'POST', headers:{'Content-Type':'application/json'},
                  body:JSON.stringify({username:'admin',password:arguments[0]})}).then(r=>done(r.status));""",
                        PASSWORD, asynchronous=True)
            assert status == 204, status
            command(prefix + "/url", {"url": base + "/wrapped?year=2024"})
            wait_for(lambda: js("return !!document.querySelector('[aria-label=\"Play soundtrack\"]')"), "Wrapped soundtrack controls")
            assert js("const a=document.querySelector('audio');return a.paused && !a.getAttribute('src')")
            click('[aria-label="Play soundtrack"]')
            wait_for(lambda: js("const a=document.querySelector('audio');return !a.paused && a.currentTime>.2 && a.src.endsWith('/1')"), "first track")
            click('[aria-label="Pause soundtrack"]')
            assert js("return document.querySelector('audio').paused")
            click('[aria-label="Play soundtrack"]')
            wait_for(lambda: js("return document.querySelector('[aria-label=\"Pause soundtrack\"]') !== null"), "resume")
            click('[aria-label="Mute soundtrack"]')
            assert js("return document.querySelector('audio').muted")
            click('[aria-label="Unmute soundtrack"]')
            assert js("return !document.querySelector('audio').muted")
            js("""const input=document.querySelector('.wrapped-soundtrack input[type=range]');
                Object.getOwnPropertyDescriptor(HTMLInputElement.prototype,'value').set.call(input,.7);
                input.dispatchEvent(new Event('input',{bubbles:true}));""")
            wait_for(lambda: js("return Math.abs(document.querySelector('audio').volume-.7)<.01"), "volume adjustment")
            js("window.audioFixture=document.querySelector('audio');window.oldTime=window.audioFixture.currentTime;"
               "window.sourceLoads=0;window.audioFixture.addEventListener('loadstart',()=>window.sourceLoads++);")
            click('[aria-label="Totals"]')
            wait_for(lambda: js("return document.querySelector('[data-theme=totals]') && window.audioFixture.currentTime>window.oldTime+.1"),
                     "same-track chapter continuity")
            assert js("return document.querySelector('audio')===window.audioFixture && window.sourceLoads===0 && window.audioFixture.src.endsWith('/1')")
            click('[aria-label="Song #2"]')
            wait_for(lambda: js("const a=document.querySelector('audio');return !a.paused && a.currentTime>.2 && a.src.endsWith('/2')"), "different-track chapter")
            click('[aria-label="Song #5"]')
            wait_for(lambda: js("return document.querySelector('.wrapped-soundtrack').innerText.includes('is unavailable')"), "unavailable recording state")
            click('[aria-label="Song #2"]')
            wait_for(lambda: js("const a=document.querySelector('audio');return !a.paused && a.currentTime>.2 && a.src.endsWith('/2')"), "recovery after unavailable track")
            click('a[href="/"]')
            wait_for(lambda: js("return location.pathname==='/' && !document.querySelector('audio') && window.audioFixture.paused && !window.audioFixture.getAttribute('src')"),
                     "audio released after SPA navigation")
            print("PASS Chromium playback, pause/resume, mute, volume, same-track continuity, chapter changes, unavailable recovery and unmount", flush=True)
        finally:
            if session:
                command("/session/" + session, method="DELETE")
            driver.terminate()
            driver.wait(10)


def run(navidrome, candidate, root, browser, docker):
    koito.root = root
    rich = generate_library(root)
    nav_port = koito.local_port()
    nav_server = docker_navidrome(docker, navidrome, root, nav_port) if docker else native_server(navidrome, root, nav_port)
    with nav_server:
        wait_for(lambda: koito.req(nav_port, "/ping")[0] < 500, "Navidrome HTTP")
        status, _, body = koito.req(nav_port, "/auth/createAdmin", "POST", {"username": NAV_USER, "password": PASSWORD})
        assert status in (200, 201), (status, body[:300])
        songs = wait_for(lambda: (rows if len(rows := inventory(nav_port)) == 251 else None), "full library scan")
        assert len({song["id"] for song in songs}) == 251
        main = next(song for song in songs if song["title"] == "Fixture Theme")
        missing = next(song for song in songs if song["title"] == "Fixture Encore")
        live = next(song for song in songs if song["title"] == "Fixture Theme (Live)")
        album = subsonic(nav_port, "getAlbum", id=main["albumId"])["album"]
        song_fields = ("genres", "moods", "bpm", "musicBrainzId", "isrc", "albumId", "version")
        album_fields = ("songCount", "musicBrainzId", "releaseDate", "originalReleaseDate", "releaseTypes", "version")
        print("Rich song:", {key: main[key] for key in song_fields if key in main}, flush=True)
        print("Sparse song:", {key: missing[key] for key in song_fields if key in missing}, flush=True)
        print("Studio edition:", {key: album[key] for key in album_fields if key in album}, flush=True)
        print("Song artist credits:", main.get("artists"), flush=True)
        artist = subsonic(nav_port, "getArtist", id=main["artists"][0]["id"])["artist"]
        print("Separate getArtist MBID:", artist.get("musicBrainzId"), flush=True)
        print("Live edition version:", subsonic(nav_port, "getAlbum", id=live["albumId"])["album"].get("version"), flush=True)
        assert {genre["name"] for genre in main["genres"]} == {"Jazz", "Soul"}
        assert set(main["moods"]) == {"Warm", "Reflective"} and main["bpm"] == 123
        assert main["musicBrainzId"] == RECORDING and main["isrc"] == ["USAAA1800001"]
        assert not missing["genres"] and not missing["moods"] and not missing["bpm"] and not missing["isrc"]
        assert main["albumId"] != live["albumId"] and album["songCount"] == 2
        assert album["releaseDate"] == {"year": 2018, "month": 3, "day": 12}
        assert album["originalReleaseDate"] == {"year": 1998, "month": 7, "day": 5}
        opts = {"KOITO_SUBSONIC_URL": f"http://127.0.0.1:{nav_port}", "KOITO_SUBSONIC_PARAMS": urlencode(auth_params()),
                "KOITO_NAVIDROME_METADATA": "true", "KOITO_WRAPPED_SOUNDTRACK": "true"}
        koito_server = docker_koito(docker, candidate, root, opts) if docker else koito.app(candidate, "koito", PASSWORD, **opts)
        with koito_server as (port, _):
            seed_koito(root)
            auth = koito.login(port, PASSWORD)
            test_api(port, nav_port, auth, root, rich, main["id"])
            web(port, SOUNDTRACK + "/1", status=401)
            api_key = web(port, "/user/apikeys", auth)[0]["key"]
            web(port, SOUNDTRACK + "/1", {"Authorization": "Token " + api_key}, status=401)
            web(port, SOUNDTRACK + "/1", {**auth, "Sec-Fetch-Site": "cross-site"}, status=404)
            web(port, SOUNDTRACK + "/5", auth, status=404)
            web(port, SOUNDTRACK + "/4", auth, status=404)

            def nav_counts():
                rows = [subsonic(nav_port, "getSong", id=song["id"])["song"] for song in (main, missing, live)]
                return [(row.get("playCount", 0), row.get("played")) for row in rows]

            before_nav = nav_counts()
            with closing(sqlite3.connect(root / "koito" / "koito.db")) as conn:
                before_koito = conn.execute("SELECT * FROM listens ORDER BY rowid").fetchall()
            for track, tone in ((1, 440), (2, 554), (3, 660)):
                status, headers, audio = koito.req(port, koito.WEB + SOUNDTRACK + f"/{track}", headers=auth)
                assert status == 200 and headers["Content-Type"] == "audio/mpeg", (status, headers)
                assert headers["Cross-Origin-Resource-Policy"] == "same-origin"
                assert_tone(audio, tone)
            print("PASS authorized audio, guest and cross-site rejection, missing and ambiguous recordings", flush=True)
            if browser:
                browser_check(port, root)
            time.sleep(.5)
            assert nav_counts() == before_nav
            assert not subsonic(nav_port, "getNowPlaying")["nowPlaying"].get("entry")
            with closing(sqlite3.connect(root / "koito" / "koito.db")) as conn:
                assert conn.execute("SELECT * FROM listens ORDER BY rowid").fetchall() == before_koito
            print("PASS Navidrome play counts, played timestamps, now-playing and Koito history unchanged", flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("navidrome", help="Navidrome binary, or a local image reference in Docker mode")
    parser.add_argument("koito", help="Koito binary, or a local image reference in Docker mode")
    parser.add_argument("--browser", action="store_true", help="also drive Chromium through the production frontend")
    parser.add_argument("--docker", action="store_true", help="use both local Docker images with loopback-only server bindings on Linux")
    parser.add_argument("--sudo", action="store_true", help="use sudo -n docker after authenticating in your terminal")
    args = parser.parse_args()
    if args.sudo and not args.docker:
        parser.error("--sudo requires --docker")
    docker = None
    if args.docker:
        docker = ["sudo", "-n"] if args.sudo else []
        docker += ["env", "-u", "DOCKER_CONTEXT", "-u", "DOCKER_HOST", "docker", "--host=unix:///var/run/docker.sock"]

        def local_image(reference):
            return subprocess.check_output([*docker, "image", "inspect", "--format", "{{.Id}}", "--", reference],
                                           text=True, timeout=10).strip()

        navidrome = local_image(args.navidrome)
        candidate = local_image(args.koito)
    else:
        navidrome = Path(args.navidrome).resolve(strict=True)
        candidate = Path(args.koito).resolve(strict=True)
    with tempfile.TemporaryDirectory(prefix="koito-real-navidrome-") as folder:
        run(navidrome, candidate, Path(folder), args.browser, docker)
