"""Synthetic-only native API rehearsal. No input paths, external services or user credentials."""
import datetime as dt
import hashlib
import http.client
import json
import os
from pathlib import Path
import secrets
import socket
import sqlite3
import subprocess
import sys
import signal
import tempfile
import time
import zipfile
from zoneinfo import ZoneInfo

WEB = "/apis/web/v1"
SP = "/apis/spotify-history"
RESTORE = "/apis/portable-restore/"
HOST = "127.0.0.1"
ROOT = Path(__file__).resolve().parent
BASE = 1704067200
POLICY = {"mode": "minimum", "minimum_ms": 30000}


def poll(fn):
    limit = time.monotonic() + 40
    while time.monotonic() < limit:
        result = fn()
        if result:
            return result
        time.sleep(.08)
    raise TimeoutError("Synthetic operation did not complete")


class Server:
    def __init__(self, path, writer=False):
        self.path = path
        self.data = path / "data"
        self.scratch = path / "scratch"
        self.data.mkdir(parents=True, exist_ok=True)
        self.scratch.mkdir(exist_ok=True)
        self.password = secrets.token_hex(24)
        self.writer = writer

    def call(self, path, body=None, status=200, *, method=None, headers=None, raw=False,
             timeout=15, on_line=None):
        default = {"X-Koito-Spotify-Preview": "1", "Content-Type": "application/json"}
        if self.cookie:
            default["Cookie"] = self.cookie
        if body is not None and not isinstance(body, bytes):
            body = json.dumps(body).encode()
        con = http.client.HTTPConnection(HOST, self.port, timeout=timeout)
        try:
            con.request(method or ("POST" if body is not None else "GET"), path, body, default | (headers or {}))
            response = con.getresponse()
            if response.status != status:
                raise RuntimeError(f"Local API expected {status}, received {response.status}")
            if on_line is not None:
                for line in response:
                    on_line(json.loads(line))
                return
            data = response.read()
            if path == WEB + "/login":
                self.cookie = response.getheader("Set-Cookie").split(";", 1)[0]
            if status == 423:
                assert response.getheader("Cache-Control") == "private, no-store"
            return data if raw or not data else json.loads(data)
        finally:
            con.close()

    def __enter__(self):
        with socket.socket() as sock:
            sock.bind((HOST, 0))
            self.port = sock.getsockname()[1]
        self.cookie = None
        env = dict(HOME=str(self.path), TMPDIR=str(self.scratch), SQLITE_TMPDIR=str(self.scratch),
                   TZ="Europe/Berlin", KOITO_CONFIG_DIR=str(self.data), KOITO_BIND_ADDR=HOST,
                   KOITO_LISTEN_PORT=str(self.port), KOITO_DEFAULT_USERNAME="phase64",
                   KOITO_DEFAULT_PASSWORD=self.password, KOITO_LOGIN_GATE="true", KOITO_SKIP_IMPORT="true",
                   KOITO_DISABLE_MUSICBRAINZ="true", KOITO_DISABLE_DEEZER="true",
                   KOITO_DISABLE_COVER_ART_ARCHIVE="true", KOITO_ENABLE_LBZ_RELAY="false",
                   KOITO_NAVIDROME_METADATA="false", KOITO_WRAPPED_SOUNDTRACK="false",
                   KOITO_FETCH_IMAGES_DURING_IMPORT="false", KOITO_EXPERIMENTAL_SPOTIFY_IMPORT="false",
                   KOITO_WRAPPED_PREMIERE_LOCK="true", KOITO_WRAPPED_PREMIERE_TZ="Europe/Berlin",
                   KOITO_WRAPPED_PREMIERE_AT="12-31T00:00")
        if self.writer:
            env["KOITO_EXPERIMENTAL_SPOTIFY_IMPORT"] = "true"
        self.proc = subprocess.Popen([ROOT / "koito"], cwd=ROOT, env=env, stdin=subprocess.DEVNULL,
                                     stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)

        def healthy():
            if self.proc.poll() is not None:
                raise RuntimeError("Native TEST stopped during startup")
            try:
                return self.call(WEB + "/health", raw=True) is not None
            except (OSError, http.client.HTTPException, RuntimeError):
                return False

        try:
            poll(healthy)
            self.call(WEB + "/login", {"username": "phase64", "password": self.password}, 204)
            self.lock()
            if not self.writer:
                self.check_disabled()
            return self
        except BaseException:
            self.close()
            raise

    def check_disabled(self):
        result = self.call(SP + "/plans/disposable/execution/start", {"revision": 1}, 403)
        assert result["error"] == "Spotify execution is disabled"

    def premiere_status(self):
        state = self.call(WEB + "/wrapped/premiere")
        year = state["year"]
        unlock = dt.datetime(year, 12, 31, tzinfo=ZoneInfo("Europe/Berlin"))
        assert state["timezone"] == "Europe/Berlin" and dt.datetime.fromisoformat(state["unlock_at"]) == unlock
        # Never request a report after the scheduled unlock.
        assert state["locked"]
        return state

    def lock(self):
        year = self.premiere_status()["year"]
        if self.path == ROOT / "empty-test":
            return  # The prepared operator environment only checks lock metadata.
        body = self.call(WEB + f"/wrapped?year={year}&tz=Europe/Berlin", status=423)
        assert set(body) == {"error", "premiere"}

    def close(self):
        self.proc.terminate()
        try:
            self.proc.wait(timeout=12)
        except subprocess.TimeoutExpired:
            self.proc.kill()
            self.proc.wait()
            raise

    def __exit__(self, *args):
        self.close()
        if args[0] is None:
            with sqlite3.connect((self.data / "koito.db").as_uri() + "?mode=ro", uri=True) as db:
                assert db.execute("pragma integrity_check").fetchall() == [("ok",)]
                assert not db.execute("pragma foreign_key_check").fetchall()
                assert db.execute("select version_id,is_applied from goose_db_version order by id desc limit 1").fetchone() == (20, 1)
            db.close()

    def account(self):
        return self.call(SP + "/accounts", {"label": "Synthetic only"}, 201)["id"]

    def plan(self, account, data):
        draft = SP + "/drafts/" + self.call(SP + "/drafts", {"account": account, "policy": POLICY}, 201)["id"]
        try:
            receipt = self.call(draft + "/files", data)
            assert receipt["sha256"] == hashlib.sha256(data).hexdigest()
            stream = self.call(draft + "/plan", method="POST", raw=True)
            report = json.loads(stream.splitlines()[-1])["report"]
            assert (report["detected"], report["eligible"]) == (5, 4)
            route = SP + "/plans/" + report["plan_id"]
            groups = self.call(route + "/groups?after=0")["groups"]
            assert len(groups) == 4
            return route, groups
        finally:
            self.call(draft, method="DELETE", status=204)

    def execute(self, plan, action, expected):
        route, groups = plan
        summary = self.call(route)
        for group in groups:
            decision = action(group)
            if group["decision"] != decision:
                summary = self.call(route + "/groups/" + str(group["id"]),
                                    {"revision": summary["revision"], "action": decision})
        assert summary["unresolved"] == 0
        revision = {"revision": summary["revision"]}
        challenge = self.call(route + "/challenge", revision)
        confirmed = self.call(route + "/confirm", revision | {"token": challenge["token"]})
        self.call(route + "/execution/start", {"revision": confirmed["revision"]})

        def completed():
            result = self.call(route + "/execution")
            assert result["state"] in {"running", "ready", "completed"}
            return result if result["state"] == "completed" else None

        result = poll(completed)
        assert tuple(result[k] for k in ("committed", "replayed", "excluded", "pending")) == expected

    def navidrome(self):
        # Explicitly classify this synthetic connection before submitting any events.
        route = WEB + "/listening-sources"
        key = self.call(WEB + "/user/apikeys")[0]
        item = self.call(route)["connections"][0]
        self.call(route + "/connections/" + str(item["id"]),
                  {"revision": item["revision"], "source": "navidrome"}, 204, method="PATCH")
        for i, delta in enumerate((0, 120, 301)):
            metadata = {"track_name": f"Test {i}", "artist_name": "Test Artist", "release_name": "Test Album"}
            body = {"listen_type": "single", "payload": [{"listened_at": BASE + delta, "track_metadata": metadata}]}
            self.call("/apis/listenbrainz/1/submit-listens", body, headers={"Authorization": "Token " + key["key"]}, raw=True)

    def export(self):
        data = self.call("/apis/portable-history/v4/", raw=True)
        rows = [json.loads(line) for line in data.splitlines()]
        assert rows[0] == {"format": "koito-listening-history", "version": "4"} and rows[-1]["kind"] == "end"
        events = [r for r in rows if r.get("kind") == "event"]
        identities = {(r["origin"], r["id"]): r for r in events}
        assert len(identities) == len(events)
        return data, identities

    def restore(self, data, expected):
        headers = {"X-Koito-Portable-Restore": "1",
                   "X-Koito-History-Destination": str(self.call(WEB + "/user")["id"])}
        upload = self.call(RESTORE, data, 201, headers=headers | {"Content-Type": "application/x-ndjson"})
        assert upload["sha256"] == hashlib.sha256(data).hexdigest()
        route = RESTORE + upload["id"]

        def phase(target):
            def check():
                job = self.call(RESTORE)
                assert job["id"] == upload["id"] and job["state"] not in {"failed", "cancelled"}
                return job if job["state"] == target else None
            result = poll(check)
            assert (result["result"]["inserted"], result["result"]["replays"]) == expected
            return result

        before = self.export()[1]
        self.call(route + "/analyze", method="POST", status=202, headers=headers)
        review = phase("review")
        assert self.export()[1] == before
        self.call(route + "/apply", method="POST", status=202, headers=headers | {
            "X-Koito-History-Digest": upload["sha256"], "X-Koito-History-Preview": review["revision"]})
        phase("completed")


def fixture(root):
    rows = []
    for i, delta in enumerate((0, 180, 300, 600, 900)):
        stamp = dt.datetime.fromtimestamp(BASE + delta, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%S")
        rows.append({"ts": stamp + ".123456789Z", "ms_played": 42000+i if i < 4 else 0,
                     "master_metadata_track_name": f"Test {i}", "master_metadata_album_artist_name": "Test Artist",
                     "master_metadata_album_album_name": "Test Album", "spotify_track_uri": f"spotify:track:{i:022d}",
                     "reason_start": "clickrow", "reason_end": "trackdone", "skipped": False, "ip_addr": "192.0.2.1"})
    rows[1].update(offline=True, offline_timestamp=(BASE+120)*1000+45)
    original = root / "synthetic.zip"
    with zipfile.ZipFile(original, "w") as z:
        z.writestr("Spotify/Streaming_History_Audio_test.json", json.dumps(rows))
        z.writestr("other.json", "ignore")
    before = original.read_bytes()
    for mode in ("inspect", "sanitize"):
        out = subprocess.check_output([ROOT / "inspect", mode], input=str(original).encode(), env={"HOME": str(root)})
        assert b"192.0.2.1" not in out and b"Test Artist" not in out and b'"unused_fields_present":true' in out
        assert original.read_bytes() == before
    clean, = root.glob(".koito-private-*/*.json")
    data = clean.read_bytes()
    assert b"ip_addr" not in data and clean.stem == hashlib.sha256(data).hexdigest()
    return data


def overlap_signals(events):
    # Synthetic assertions within ONE destination export. File-local track refs
    # cannot be compared across exports. These signals never prove duplication.
    signals = set()
    for spotify in events.values():
        if spotify["ingestion"] != "spotify_import":
            continue
        second = spotify["listened_at_unix_second"]
        offline = spotify["spotify_timestamp"].get("offline_unix_ms")
        for prior in events.values():
            if prior["ingestion"] != "listenbrainz" or prior["track"] != spotify["track"]:
                continue
            other = prior["listened_at_unix_second"]
            if other == second:
                signals.add("same_second")
            if offline is not None and other == offline // 1000:
                signals.add("offline")
            if abs(other - second) == 1:
                signals.add("near")
    return signals


def run(root):
    data = fixture(root)
    src = Server(root / "source")
    with src:
        account = src.account()
        plan = src.plan(account, data)
        assert not src.export()[1]
    src.writer = True
    with src:
        src.execute(plan, lambda _: "new_recording", (4, 0, 1, 0))
        src.execute(src.plan(account, data), lambda _: "replay", (0, 4, 1, 0))
    src.writer = False
    with src:
        archive, imported = src.export()
        assert len(imported) == 4
        for event in imported.values():
            assert (event["source"], event["ingestion"], event["provenance"]) == ("spotify", "spotify_import", "import_format")
            assert event["listened_at_nanos"] == 123456789
        assert sorted(e["measured_ms"] for e in imported.values()) == [42000, 42001, 42002, 42003]
        assert any(e["spotify_timestamp"].get("offline_unix_ms") == (BASE+120)*1000+45 for e in imported.values())
    print("Synthetic archive, default-off planning, reviewed execution, exact replay and v4 export passed.")
    with Server(root / "destination") as dest:
        dest.navidrome()
        before = dest.export()[1]
        assert len(before) == 3 and all(e["source"] == "navidrome" for e in before.values())
        _, groups = dest.plan(dest.account(), data)
        # ReviewOverlap = 1 << 4. The near miss is deliberately outside this rule.
        flags = {g["title"]: (g["flags"], g["decision"]) for g in groups}
        assert flags == {"Test 0": (16, "review"), "Test 1": (16, "review"),
                         "Test 2": (0, "keep"), "Test 3": (2, "review")}
        # Deliberate negative control. The real workflow must stop for adjudication.

        dest.restore(archive, (4, 0))
        combined = dest.export()[1]
        assert combined.keys() == before.keys() | imported.keys()
        assert all(combined[key] == event for key, event in before.items())
        for key, event in imported.items():
            assert combined[key] | {"track": event["track"]} == event
        assert overlap_signals(combined) == {"same_second", "offline", "near"}
        assert all(e.get("listened_at_nanos") in (None, 0) for e in before.values())
        dest.restore(archive, (0, 4))
        assert dest.export()[1] == combined
        dest.lock()
    print("Synthetic mixed v4 restore retained all three overlap risks. Repeat restore inserted zero.")
    # Alternate fresh branch. Never mix exports from this scope with the first.
    filtered = Server(root / "filtered")
    with filtered:
        reviewed = filtered.plan(filtered.account(), data)
    filtered.writer = True
    with filtered:
        filtered.execute(reviewed, lambda g: "new_recording" if g["title"] == "Test 3" else "exclude",
                         (1, 0, 4, 0))
    filtered.writer = False
    with filtered:
        reduced, kept = filtered.export()
        assert len(kept) == 1 and next(iter(kept.values()))["measured_ms"] == 42003
    with Server(root / "reviewed-destination") as clean:
        clean.navidrome()
        initial = clean.export()[1]
        clean.restore(reduced, (1, 0))
        clean.restore(reduced, (0, 1))
        final = clean.export()[1]
        assert len(final) == 4 and final.keys() == initial.keys() | kept.keys()
        assert all(final[key] == event for key, event in initial.items())
        assert not overlap_signals(final)
        clean.lock()
    print("Synthetic review exclusions, clean transfer, default-off, SQLite and migration 020 passed.")


def empty_test(prepare):
    operator = ROOT / "empty-test"
    secret = operator / "password"
    if prepare:
        operator.mkdir(mode=0o700)
    server = Server(operator)
    if prepare:
        with secret.open("x") as f:
            f.write(server.password)
    else:
        server.password = secret.read_text()
    with server:
        if prepare:
            print("Empty native TEST initialized. Writer disabled, premiere locked.")
        else:
            print(f"Private TEST API on http://{HOST}:{server.port} (Ctrl-C to stop)", flush=True)
            server.proc.wait()


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run with assertions enabled.")
    os.umask(0o077)
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        if sys.argv[1:] in (["--prepare"], ["--serve"]):
            empty_test(sys.argv[1] == "--prepare")
        elif len(sys.argv) == 1:
            with tempfile.TemporaryDirectory(dir=ROOT) as tmp:
                run(Path(tmp))
        else:
            raise SystemExit("Unexpected arguments")
    except KeyboardInterrupt:
        raise SystemExit(130)
