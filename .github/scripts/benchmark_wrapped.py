"""Loopback benchmark with 9,000 synthetic catalog tracks and 260,000 SQLite listens."""

import argparse
from concurrent.futures import ThreadPoolExecutor
from contextlib import closing, contextmanager
from http.client import HTTPConnection
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import json
from pathlib import Path
import shutil
import sqlite3
import statistics
import subprocess
import tempfile
import threading
import time
from urllib.parse import parse_qs, urlencode, urlsplit

import test_navidrome_integration as integration
import test_security_upgrade as koito


PASSWORD = "Local-benchmark-only-50"
TRACKS = 9000
LISTENS = 260000
YEAR = 2024


def track_name(i):
    return f"Song {i:04d}"


def album_name(i):
    return f"Album {i:04d}"


def artist_name(i):
    return f"Artist {i:04d}"


def recording_id(i):
    return f"00000000-0000-4000-8000-{i:012x}"


class FixtureLibrary(BaseHTTPRequestHandler):
    songs = [dict(id=f"song-{i}", title=track_name(i), artist=artist_name((i - 1) // 10 % 450 + 1),
                  album=album_name((i - 1) // 10 + 1), albumId=f"album-{(i - 1) // 10 + 1}",
                  duration=120 + i % 241, track=(i - 1) % 10 + 1, discNumber=1, musicBrainzId=recording_id(i),
                  genres=[{"name": f"Genre {i % 40}"}, {"name": "Shared"}] if i % 11 else [],
                  moods=[f"Mood {i % 12}"] if i % 7 else [], bpm=70 + i % 110 if i % 9 else 0)
             for i in range(1, TRACKS + 1)]
    albums = [dict(id=f"album-{i}", name=album_name(i), songCount=10,
                   originalReleaseDate={"year": 1960 + i % 65}, releaseTypes=["Album"])
              for i in range(1, TRACKS // 10 + 1)]

    def do_GET(self):
        url = urlsplit(self.path)
        data = {"status": "ok", "version": "1.16.1"}
        if url.path in ("/rest/search3", "/rest/search3.view"):
            params = parse_qs(url.query)
            data["searchResult3"] = {}
            for key, values in (("song", self.songs), ("album", self.albums)):
                offset = int(params.get(key + "Offset", [0])[0])
                count = int(params.get(key + "Count", [0])[0])
                data["searchResult3"][key] = values[offset:offset + count]
        elif url.path not in ("/rest/ping", "/rest/ping.view"):
            self.send_error(404)
            return
        body = json.dumps({"subsonic-response": data}).encode()
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *_):
        pass


def seed(db_path):
    with closing(sqlite3.connect(db_path)) as db, db:
        db.executescript("""
        WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<450)
        INSERT INTO artists(id) SELECT n FROM seq;
        INSERT INTO artist_aliases SELECT id,printf('Artist %04d',id),'fixture',1 FROM artists;
        WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<900)
        INSERT INTO releases(id) SELECT n FROM seq;
        INSERT INTO release_aliases SELECT id,printf('Album %04d',id),'fixture',1 FROM releases;
        INSERT INTO artist_releases SELECT (id-1)%450+1,id,1 FROM releases;
        WITH RECURSIVE seq(n) AS (VALUES(1) UNION ALL SELECT n+1 FROM seq WHERE n<9000)
        INSERT INTO tracks(id,release_id,duration) SELECT n,(n-1)/10+1,120+n%241 FROM seq;
        INSERT INTO track_aliases SELECT id,printf('Song %04d',id),'fixture',1 FROM tracks;
        INSERT INTO artist_tracks SELECT (release_id-1)%450+1,id,1 FROM tracks;
        """)
        db.execute("""
        WITH RECURSIVE seq(n) AS (VALUES(0) UNION ALL SELECT n+1 FROM seq WHERE n+1<?)
        INSERT INTO listens(track_id,listened_at,user_id,client)
        SELECT CASE WHEN n%3=0 THEN (n/3)%100+1 ELSE n%9000+1 END,1640995200+n*360,1,'fixture' FROM seq
        """, (LISTENS,))
        db.executemany("UPDATE tracks SET musicbrainz_id=? WHERE id=?", ((recording_id(i), i) for i in range(1, TRACKS + 1)))
        assert db.execute("SELECT COUNT(*) FROM listens").fetchone()[0] == LISTENS


@contextmanager
def app(binary, root, port, library_port, credentials):
    env = koito.env("koito", port, PASSWORD) | {
        "KOITO_SUBSONIC_URL": f"http://127.0.0.1:{library_port}", "KOITO_SUBSONIC_PARAMS": credentials,
        "KOITO_NAVIDROME_METADATA": "true", "KOITO_SKIP_IMPORT": "true",
    }
    with (root / "koito.log").open("a+") as log:
        process = subprocess.Popen([binary], env=env, cwd=koito.repo, stdout=log, stderr=log)
        try:
            for _ in range(100):
                if process.poll() is not None:
                    log.seek(0)
                    raise RuntimeError("".join(log.readlines()[-12:]))
                try:
                    if koito.req(port, koito.WEB + "/health")[0] == 200:
                        break
                except OSError:
                    pass
                time.sleep(.1)
            else:
                raise RuntimeError("Koito health check timed out")
            yield process.pid, koito.login(port, PASSWORD)
        finally:
            process.terminate()
            try:
                process.wait(10)
            except subprocess.TimeoutExpired:
                process.kill()
                process.wait(10)


def request(port, auth, path, method="GET", body=None, status=200):
    con = HTTPConnection("127.0.0.1", port, timeout=100)
    start = time.perf_counter()
    try:
        con.request(method, koito.WEB + path, None if body is None else json.dumps(body),
                    {**auth, "Content-Type": "application/json"})
        res = con.getresponse()
        data = res.read()
        duration = time.perf_counter() - start
        assert res.status == status, (path, res.status, data[:300])
        return duration, json.loads(data)
    finally:
        con.close()


def memory(pid):
    fields = dict(line.split(":", 1) for line in Path(f"/proc/{pid}/status").read_text().splitlines() if ":" in line)
    return {k: round(int(fields[k].split()[0]) / 1024, 1) for k in ("VmRSS", "VmHWM")}


@contextmanager
def fixture_provider():
    with ThreadingHTTPServer(("127.0.0.1", 0), FixtureLibrary) as library:
        thread = threading.Thread(target=library.serve_forever, daemon=True)
        thread.start()
        try:
            yield library.server_port, "u=fixture&p=local-only", "mock provider"
        finally:
            library.shutdown()
            thread.join(5)


@contextmanager
def native_provider(binary, root):
    music = root / "music"
    music.mkdir()
    sample = root / "sample.flac"
    subprocess.run(["ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440",
                    "-t", "1", str(sample)], check=True, timeout=15)
    for i in range(1, TRACKS + 1):
        album = (i - 1) // 10 + 1
        artist = artist_name((album - 1) % 450 + 1)
        path = music / f"{i:04d}.flac"
        shutil.copyfile(sample, path)
        tags = [f"TITLE={track_name(i)}", f"ARTIST={artist}", f"ALBUMARTIST={artist}", f"ALBUM={album_name(album)}",
                f"MUSICBRAINZ_TRACKID={recording_id(i)}", f"TRACKNUMBER={(i - 1) % 10 + 1}",
                f"ORIGINALDATE={1960 + album % 65}", "RELEASETYPE=album"]
        if i % 11:
            tags.extend((f"GENRE=Genre {i % 40}", "GENRE=Shared"))
        if i % 7:
            tags.append(f"MOOD=Mood {i % 12}")
        if i % 9:
            tags.append(f"BPM={70 + i % 110}")
        subprocess.run(["metaflac", *(f"--set-tag={tag}" for tag in tags), str(path)], check=True, timeout=10)
    port = koito.local_port()
    with integration.native_server(binary, root, port):
        integration.wait_for(lambda: koito.req(port, "/ping")[0] < 500, "Navidrome HTTP")
        status, _, _ = koito.req(port, "/auth/createAdmin", "POST",
                                 {"username": integration.NAV_USER, "password": integration.PASSWORD})
        assert status in (200, 201), status
        integration.wait_for(lambda: integration.subsonic(port, "search3", query="", songOffset=TRACKS-1,
                                                         songCount=2, albumCount=0, artistCount=0)["searchResult3"].get("song"),
                             "9,000 scanned tracks", seconds=120)
        yield port, urlencode(integration.auth_params()), "real Navidrome FLAC library"


def run(binary, root, navidrome):
    koito.root = root
    provider = native_provider(navidrome, root) if navidrome else fixture_provider()
    with provider as (library_port, credentials, source):
        port = koito.local_port()
        with app(binary, root, port, library_port, credentials) as (pid, auth):
            seed(root / "koito" / "koito.db")
            sync_times = []
            for _ in range(2):
                preview_time, preview = request(port, auth, "/navidrome-metadata/preview", "POST")
                assert preview["report"]["matched"] == TRACKS, preview["report"]["matched"]
                apply_time, _ = request(port, auth, "/navidrome-metadata/apply/" + preview["preview_id"], "POST")
                sync_times.append((round(preview_time, 3), round(apply_time, 3)))
            print(f"{source} first/repeated (preview s, apply s):", sync_times, memory(pid), flush=True)

        archive = "/wrapped/editions?tz=UTC"
        paths = {
            "Wrapped incl. Album Score rankings": f"/wrapped?year={YEAR}&tz=UTC",
            "Musical Profile": "/musical-profile?range=all&tz=UTC&section=genres&category=shared",
            "Album Score detail": "/album/1/score",
            "Hall of Fame": "/hall-of-fame?view=songs&metric=plays",
            "Certification history": "/hall-of-fame/history?month=2024-11&metric=time&tz=UTC",
        }
        for name, path in paths.items():
            with app(binary, root, port, library_port, credentials) as (pid, auth):
                idle = memory(pid)["VmRSS"]
                first, payload = request(port, auth, path)
                if name.startswith("Wrapped"):
                    assert payload["album_scores"]["top"] and payload["totals"]["plays"] > 80000
                if name == "Musical Profile":
                    assert payload["totals"]["plays"] == LISTENS
                warm = [request(port, auth, path)[0] for _ in range(3)]
                print(f"{name}: first {first:.3f}s, warm median {statistics.median(warm):.3f}s "
                      f"({min(warm):.3f}–{max(warm):.3f}s), idle {idle} MiB, {memory(pid)}", flush=True)

        with app(binary, root, port, library_port, credentials) as (pid, auth):
            def archive_pair(i):
                create, edition = request(port, auth, archive, "POST", {"name": f"Bench {i}", "year": YEAR, "rank_by": "plays"}, 201)
                fetch, stored = request(port, auth, "/wrapped/editions/" + edition["id"])
                assert stored["edition"]["id"] == edition["id"]
                return round(create, 3), round(fetch, 3), edition["storage_bytes"]

            print("Archive first + three repeats (create s, read s, compressed bytes):",
                  [archive_pair(i) for i in range(4)], memory(pid), flush=True)

        with app(binary, root, port, library_port, credentials) as (pid, auth):
            with ThreadPoolExecutor(max_workers=4) as pool:
                start = time.perf_counter()
                futures = [pool.submit(request, port, auth, paths[name]) for name in (
                    "Wrapped incl. Album Score rankings", "Wrapped incl. Album Score rankings",
                    "Musical Profile", "Hall of Fame")]
                durations = [round(future.result()[0], 3) for future in futures]
            print(f"Concurrent 2× Wrapped + Profile + Hall of Fame: {durations}, wall {time.perf_counter() - start:.3f}s,",
                  memory(pid), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("koito", type=Path)
    parser.add_argument("--navidrome", type=Path, help="benchmark sync against this actual Navidrome binary")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="koito-analytics-benchmark-") as folder:
        run(args.koito.resolve(strict=True), Path(folder), args.navidrome.resolve(strict=True) if args.navidrome else None)
