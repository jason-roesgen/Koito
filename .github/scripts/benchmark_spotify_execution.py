"""Run a disposable, loopback-only Spotify durability campaign against cmd/api."""
import argparse
import concurrent.futures
import contextlib
import datetime as dt
import hashlib
import http.client
import json
import os
from pathlib import Path
import random
import shutil
import socket
import sqlite3
import subprocess
import threading
import time

API = "/apis/spotify-history"
PORTABLE = "/apis/portable-history"
PASSWORD = "synthetic-campaign-password"
START = 1546300800
REVIEW_OVERLAP = 1 << 4  # Reviewed-plan flags in internal/spotifyhistory/plan.go


def log(stage, **fields):
    print(json.dumps(dict(stage=stage, **fields), ensure_ascii=False), flush=True)


def uri(number):
    return f"spotify:track:{number:022d}"


def metadata(track):
    return (f"Track {track:05d}" + (" 夜 Écho (Live)" if track % 89 == 0 else ""),
            f"Artist {(track - 1) % 4200:04d}" + (" Søl" if (track - 1) % 4200 % 71 == 0 else ""),
            f"Album {(track - 1) // 3:05d}")


def row(track, second, duration, offline_ms=None, recording=None, reason="trackdone"):
    title, artist, album = metadata(track)
    data = dict(ts=dt.datetime.fromtimestamp(second, dt.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ"),
                spotify_track_uri=uri(recording or track), master_metadata_track_name=title,
                master_metadata_album_album_name=album, master_metadata_album_artist_name=artist,
                ms_played=duration, reason_end=reason)
    if offline_ms is not None:
        data.update(offline=True, offline_timestamp=offline_ms)
    return data


def generate(folder, observations, recordings, files):
    start = time.monotonic()
    rng = random.Random(1496018)
    folder.mkdir()
    index = sqlite3.connect((folder / "manifest.sqlite").as_uri(), uri=True)
    index.execute("""CREATE TABLE manifest (
      file TEXT, ordinal INTEGER, track INTEGER, recording INTEGER, second INTEGER, ms INTEGER,
      offline_ms INTEGER, outcome TEXT, PRIMARY KEY(file,ordinal)) WITHOUT ROWID""")
    count = dict(committed=0, excluded=0, ineligible=0, measured_ms=0, offline=0, short=0)
    paths = []
    measured_duration = [84_000, 128_752, 180_000, 246_731, 321_000, 492_008]
    # Dedicated groups keep expected outcomes independent of the review engine.
    duplicate = row(recordings - 3, START - 17, 130000, (START - 117) * 1000)
    fixtures = {
        0: (recordings - 3, duplicate, "excluded"),
        observations // files: (recordings - 3, duplicate, "excluded"),
        1: (recordings - 2, row(recordings - 2, START - 29, 141000, (START - 129) * 1000), "excluded"),
        2: (recordings - 1, row(recordings - 1, START - 31, 150000), "committed"),
        3: (recordings - 1, row(recordings - 1, START - 32, 150000, recording=recordings + 1), "excluded"),
        4: (recordings, row(recordings, START - 35, 160000, (START - 135) * 1000), "committed"),
        5: (recordings, row(recordings, START - 35, 160000, (START - 134) * 1000), "committed"),
        6: (recordings, row(recordings, START - 35, 123000), "committed"),
    }
    for pos in range(files):
        first, last = observations * pos // files, observations * (pos + 1) // files
        path = folder / f"Synthetic_{pos:03d}.json"
        records = []
        with path.open("wb") as output:
            output.write(b"[")
            for i in range(first, last):
                if i in fixtures:
                    track, data, outcome = fixtures[i]
                    second = int(dt.datetime.fromisoformat(data["ts"]).timestamp())
                else:
                    if i < recordings - 4 + 7:
                        track = (i - 7) % (recordings - 4) + 1
                    else:
                        track = rng.randrange(1, (recordings - 3) if i % 4 else min(3001, recordings - 3))
                    second = START + i * 177
                    ms = (0 if i % 10 == 0 else 501 + i % 28500) if i % 10 < 4 else measured_duration[i % 6] + i % 19111
                    data = row(track, second, ms, (second - 97 - (i % 101) * 857) * 1000 + i % 1000 if i % 4 == 0 else None,
                               reason="fwdbtn" if i % 13 == 0 else "trackdone")
                    outcome = "ineligible" if ms < 30000 else "committed"
                if i > first:
                    output.write(b",\n")
                output.write(json.dumps(data, ensure_ascii=False, separators=(",", ":")).encode())
                duration = data["ms_played"]
                offline = data.get("offline_timestamp")
                count[outcome] += 1
                count["offline"] += offline is not None
                count["short"] += duration < 30000
                count["measured_ms"] += duration if outcome == "committed" else 0
                records.append((i - first + 1, track, int(data["spotify_track_uri"].split(":")[-1]), second, duration, offline, outcome))
            output.write(b"]\n")
        with path.open("rb") as source:
            digest = hashlib.file_digest(source, "sha256").hexdigest()
        index.executemany("INSERT INTO manifest VALUES (?, ?, ?, ?, ?, ?, ?, ?)", ((digest, *rec) for rec in records))
        paths.append((path, digest, last - first))
    index.commit()
    log("archive", runtime=time.monotonic() - start, observations=observations, files=files,
        recordings=index.execute("SELECT count(DISTINCT recording) FROM manifest").fetchone()[0],
        bytes=sum(p.stat().st_size for p, _, _ in paths), max_file=max(p.stat().st_size for p, _, _ in paths), **count)
    return index, paths, count


class Instance:
    def __init__(self, binary, root, label, *, reuse=False):
        self.root = root / label
        self.root.mkdir(exist_ok=reuse)
        self.scratch = self.root / "scratch"
        self.scratch.mkdir(exist_ok=reuse)
        self.binary = binary
        self.db = self.root / "koito.db"
        self.process = None
        self.epochs = max((int(path.stem.removeprefix("server-"))
                           for path in self.root.glob("server-*.log")), default=0)
        self.samples = []
        self.logs = []

    def start(self, *, experimental=True):
        with socket.socket() as reservation:
            reservation.bind(("127.0.0.1", 0))
            self.port = reservation.getsockname()[1]
        env = dict(PATH=os.environ["PATH"], TMPDIR=str(self.scratch), SQLITE_TMPDIR=str(self.scratch),
                   KOITO_CONFIG_DIR=str(self.root), KOITO_LISTEN_PORT=str(self.port), KOITO_BIND_ADDR="127.0.0.1",
                   KOITO_LOGIN_GATE="true", KOITO_DISABLE_MUSICBRAINZ="true", KOITO_DISABLE_DEEZER="true",
                   KOITO_DISABLE_COVER_ART_ARCHIVE="true", KOITO_SKIP_IMPORT="true", KOITO_DEFAULT_PASSWORD=PASSWORD,
                   KOITO_LOG_LEVEL="error")
        if experimental:
            env["KOITO_EXPERIMENTAL_SPOTIFY_IMPORT"] = "true"
        self.epochs += 1
        logpath = self.root / f"server-{self.epochs}.log"
        self.logs.append(logpath)
        with logpath.open("wb") as logfile:
            self.process = subprocess.Popen([self.binary], cwd=self.root, env=env, stdout=logfile, stderr=logfile)
        end = time.monotonic() + 20
        while time.monotonic() < end:
            if self.process.poll() is not None:
                raise RuntimeError(f"instance exited, see {logpath}")
            try:
                self.call("/apis/web/v1/health")
                break
            except OSError:
                time.sleep(.075)
        else:
            raise RuntimeError("instance did not become healthy")
        with self.response("/apis/web/v1/login", "POST", {"username": "admin", "password": PASSWORD}) as res:
            assert res.status == 204, res.read()
            self.cookie = res.getheader("Set-Cookie").split(";")[0]
        self.key = self.call("/apis/web/v1/user/apikeys")[0]["key"]
        process = self.process
        thread = threading.Thread(target=self.monitor, args=(process,), daemon=True)
        thread.start()
        return self

    def monitor(self, process):
        while process.poll() is None:
            try:
                proc = Path("/proc") / str(process.pid)
                rss = next(int(s.split()[1]) for s in (proc / "status").read_text().splitlines() if s.startswith("VmHWM:"))
                scratch = 0
                for fd in (proc / "fd").iterdir():
                    try:
                        target = os.readlink(fd)
                        if target.startswith(str(self.scratch)) or "/etilqs_" in target:
                            scratch += fd.stat().st_size
                    except FileNotFoundError:
                        pass
                self.samples.append((rss, scratch, self.db.stat().st_size, size(Path(str(self.db) + "-wal"))))
            except (OSError, StopIteration):
                pass
            time.sleep(.25)

    def stop(self, abrupt=False):
        if self.process and self.process.poll() is None:
            (self.process.kill if abrupt else self.process.terminate)()
            try:
                self.process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                self.process.kill()
                self.process.wait()

    @contextlib.contextmanager
    def response(self, path, method="GET", data=None, headers=None):
        heads = {"X-Koito-Spotify-Preview": "1"}
        if getattr(self, "cookie", None):
            heads["Cookie"] = self.cookie
        if headers:
            heads.update(headers)
        connection = http.client.HTTPConnection("127.0.0.1", self.port, timeout=750)
        try:
            if isinstance(data, Path):
                heads["Content-Length"] = str(data.stat().st_size)
                heads.setdefault("Content-Type", "application/json")
                with data.open("rb") as body:
                    connection.request(method, path, body, heads)
            else:
                if data is not None:
                    heads["Content-Type"] = "application/json"
                connection.request(method, path, None if data is None else json.dumps(data), heads)
            yield connection.getresponse()
        finally:
            connection.close()

    def call(self, path, method="GET", data=None, expected=200, headers=None):
        with self.response(path, method, data, headers) as response:
            raw = response.read()
            if response.status != expected:
                raise RuntimeError(f"{method} {path}: HTTP {response.status} {raw[:300]!r}")
            return json.loads(raw) if raw else None

    def seed(self, recordings, retired, second):
        begin = time.monotonic()
        with sqlite3.connect(self.db, timeout=5) as db:
            db.execute("PRAGMA foreign_keys=ON")
            names = [metadata(i) for i in range(1, recordings + 1)]
            artists = dict.fromkeys(artist for _, artist, _ in names)
            artists = {name: i for i, name in enumerate(artists, 1)}
            albums = dict.fromkeys(album for _, _, album in names)
            albums = {name: i for i, name in enumerate(albums, 1)}
            db.executemany("INSERT INTO artists(id) VALUES (?)", ((i,) for i in artists.values()))
            db.executemany("INSERT INTO artist_aliases VALUES (?,?,'fixture',1)", ((i, name) for name, i in artists.items()))
            db.executemany("INSERT INTO releases(id) VALUES (?)", ((i,) for i in albums.values()))
            db.executemany("INSERT INTO release_aliases VALUES (?,?,'fixture',1)", ((i, name) for name, i in albums.items()))
            db.executemany("INSERT OR IGNORE INTO artist_releases VALUES (?,?,1)", ((artists[a], albums[b]) for _, a, b in names))
            db.executemany("INSERT INTO tracks(id,release_id,duration) VALUES (?,?,?)",
                           ((i, albums[b], 120 + i % 300) for i, (_, _, b) in enumerate(names, 1)))
            db.executemany("INSERT INTO track_aliases VALUES (?,?,'fixture',1)", ((i, t) for i, (t, _, _) in enumerate(names, 1)))
            db.executemany("INSERT INTO artist_tracks VALUES (?,?,1)", ((artists[a], i) for i, (_, a, _) in enumerate(names, 1)))
            db.execute("INSERT INTO listens(track_id,user_id,listened_at,ingestion) VALUES(?,1,?,'listenbrainz')",
                       (recordings - 2, START - 129))
            # Pre-existing retired fixtures only. Actual campaign plans use HTTP.
            db.executemany("""INSERT INTO spotify_import_plans(id,owner,account,policy,minimum_ms,catalog_revision,history_revision,
                first_day,last_day,created_at,expires_at,report,input_digest,first_second,last_second,retired)
                VALUES(?,1,'retired','completed',0,0,0,0,0,0,2000000000,'{}',?,?,?,1)""",
                           ((f"old-{i}", f"synthetic-{i}", second, second) for i in range(retired)))
            db.execute("""INSERT INTO spotify_plan_groups(plan,recording,title,artist,album,flags,selected_track,observations,decision)
                SELECT id,'track','song','artist','album',0,1,1,'keep' FROM spotify_import_plans""")
            db.execute("""INSERT INTO spotify_plan_occurrences(group_id,file_digest,ordinal,occurrence_id,portable_origin,candidate,evidence,second,nanos,execution_outcome)
                SELECT id,'file',1,'occ','orig','candidate','evidence',?,0,'committed' FROM spotify_plan_groups""", (second,))
            assert db.execute("PRAGMA foreign_key_check").fetchone() is None
        log("seed", runtime=time.monotonic()-begin, recordings=recordings, artists=len(artists), albums=len(albums), retired=retired)

    def scrobble(self, seq):
        stamp = 1800000000 + seq
        title, artist, album = ("Scrobble known", "Scrobble fixture", "Scrobble fixture") if seq % 2 else (
            f"Scrobble new {seq}", "Scrobble fixture", "Scrobble fixture")
        data = {"listen_type": "single", "payload": [{"listened_at": stamp, "track_metadata": {
            "track_name": title, "artist_name": artist, "release_name": album}}]}
        results = []
        for attempt in range(9):
            before = time.monotonic()
            with self.response("/apis/listenbrainz/1/submit-listens", "POST", data,
                               {"Authorization": "Token " + self.key}) as response:
                raw = response.read()
                status = response.status
                retry = response.getheader("Retry-After")
            results.append((status, time.monotonic()-before))
            if status == 200:
                return results
            if status != 503 or retry != "5":
                raise RuntimeError(f"scrobble HTTP {status}: {raw[:120]!r}")
            time.sleep(5)
        raise RuntimeError(f"scrobble retry budget exhausted for synthetic sequence {seq}")

    def download(self, destination):
        start = time.monotonic()
        with self.response(PORTABLE + "/v4/") as res:
            assert res.status == 200, res.read()
            with destination.open("wb") as outfile:
                shutil.copyfileobj(res, outfile)
        return time.monotonic()-start

    def restore(self, path):
        start = time.monotonic()
        route = PORTABLE + "/v4/"
        headers = {"Content-Type": "application/x-ndjson", "X-Koito-History-Destination": "1"}
        preview = self.call(route, "POST", path, headers=headers | {"X-Koito-History-Mode": "preview"})
        preview_seconds = time.monotonic() - start
        started = time.monotonic()
        result = self.call(route, "POST", path, headers=headers | {"X-Koito-History-Mode": "restore",
                                                                  "X-Koito-History-Preview": preview["preview_id"]})
        return preview_seconds, time.monotonic()-started, result


def size(path):
    return path.stat().st_size if path.exists() else 0


def stats(values):
    values = sorted(values)
    if not values:
        return {}
    return dict(n=len(values), p50_ms=1000*values[len(values)//2],
                p95_ms=1000*values[int((len(values)-1)*.95)], p99_ms=1000*values[int((len(values)-1)*.99)],
                max_ms=1000*values[-1])


def stages(app, scope, paths, minimum=30000, reverse=False, report_stage="main"):
    path = app.call(API + "/drafts", "POST", {"account": scope, "policy": {"mode": "minimum", "minimum_ms": minimum}},
                    expected=201)["id"]
    draft = API + "/drafts/" + path
    start = time.monotonic()
    for file, digest, records in (reversed(paths) if reverse else paths):
        receipt = app.call(draft+"/files", "POST", file)
        assert (receipt["sha256"], receipt["records"]) == (digest, records), receipt
    log("upload", run=report_stage, runtime=time.monotonic()-start, files=len(paths))
    return draft


def plan(app, draft, stage):
    start = time.monotonic()
    first = last = time.monotonic()
    last_percent = 0
    with app.response(draft+"/plan", "POST") as res:
        assert res.status == 200, res.read()
        final = None
        for line in res:
            obj = json.loads(line)
            if "progress" in obj:
                if obj["progress"]["analyzed"] == 0:
                    first = time.monotonic()
                last = time.monotonic()
                progress = obj["progress"]
                percent = 100 * progress["analyzed"] // max(progress["eligible"], 1)
                if percent >= last_percent + 25:
                    log("analysis_progress", run=stage, **progress)
                    last_percent = percent
            elif "report" in obj:
                final = obj["report"]
            elif "error" in obj:
                log("analysis_error", run=stage, runtime=time.monotonic()-start, response=obj)
                raise RuntimeError(obj)
        if final is None:
            raise RuntimeError("incomplete analysis stream")
    log("plan", run=stage, stage_seconds=first-start, analyzed_seconds=last-first,
        persistence_tail_seconds=time.monotonic()-last, total_seconds=time.monotonic()-start, report=final)
    return API + "/plans/" + final["plan_id"], final


def approve(app, route, exclusions, replay=False, stage="main", *, exclude_only_overlaps=False):
    begin = time.monotonic()
    summary = app.call(route)
    cursor, pages, groups, reviews = 0, [], [], []
    while True:
        t = time.monotonic()
        page = app.call(route + "/groups?after=" + str(cursor))
        pages.append(time.monotonic() - t)
        groups.extend(page["groups"])
        if not page.get("next"):
            break
        cursor = page["next"]
    for group in groups:
        recording = int(group["recording"].split(":")[-1])
        exclude = recording in exclusions and (not exclude_only_overlaps or group["flags"] & REVIEW_OVERLAP)
        if not exclude and group["decision"] != "review":
            continue
        action = "exclude" if exclude else ("replay" if replay else "keep")
        data = {"revision":summary["revision"],"action":action}
        if action == "keep":
            data["track"] = group["suggested_track"] or recording
        path = route + "/groups/" + str(group["id"])
        started = time.monotonic()
        summary = app.call(path, "POST", data)
        if action == "keep" and summary["unresolved"] and not group.get("selected_track"):
            data["revision"] = summary["revision"]
            summary = app.call(path, "POST", data)
        reviews.append(time.monotonic()-started)
    assert summary["unresolved"] == 0, summary
    start = time.monotonic()
    challenge = app.call(route+"/challenge", "POST", {"revision": summary["revision"]})
    approved = app.call(route+"/confirm", "POST", {"revision": summary["revision"], "token": challenge["token"]})
    log("review", run=stage, runtime=time.monotonic()-begin, pages=stats(pages), decisions=stats(reviews),
        confirmation_seconds=time.monotonic()-start, groups=len(groups), authorized=approved["keep"], replays=approved["replays"],
        excluded=approved["excluded"], unresolved=approved["unresolved"])
    return approved["revision"]


def observe(app, route, predicate, timeout=1800):
    deadline = time.monotonic()+timeout
    status = None
    prior = None
    while time.monotonic() < deadline:
        status = app.call(route+"/execution")
        if status["state"] != prior:
            log("execution", **status)
            prior = status["state"]
        if predicate(status):
            return status
        if status["state"] in ("failed","review_required","completed"):
            raise RuntimeError(status)
        time.sleep(.25)
    raise RuntimeError(f"timed out with {status}")


def identity(account, digest, ordinal):
    seed = f"{account}:{digest}:{ordinal}".encode()
    return (hashlib.sha256(b"koito:spotify:portable:v1:"+seed).hexdigest()[:32],
            hashlib.sha256(b"koito:spotify:occurrence:v1:"+seed).hexdigest()[:32])


def verify(app, index, scope, count, acknowledged):
    begin = time.monotonic()
    index.execute("CREATE TABLE expected(origin TEXT PRIMARY KEY, token TEXT, seconds INTEGER, ms INTEGER, offline_ms INTEGER, title TEXT)")
    cursor = index.execute("SELECT file,ordinal,track,second,ms,offline_ms FROM manifest WHERE outcome='committed'")
    while batch := cursor.fetchmany(8000):
        index.executemany("INSERT INTO expected VALUES (?,?,?,?,?,?)",
                          ((*identity(scope,digest,ordinal), second, ms, offline, metadata(track)[0])
                           for digest,ordinal,track,second,ms,offline in batch))
    index.commit()
    index.execute("ATTACH DATABASE ? AS live", (app.db.as_uri() + "?mode=ro",))
    actual = """SELECT l.portable_origin, substr(l.external_key,66,32), l.listened_at,l.measured_ms,l.spotify_offline_ms,a.alias
               FROM live.listens l JOIN live.track_aliases a ON a.track_id=l.track_id AND a.is_primary=1
               WHERE l.ingestion='spotify_import'"""
    summary = index.execute("SELECT count(*),sum(measured_ms),sum(source='spotify' AND provenance='import_format') FROM live.listens WHERE ingestion='spotify_import'").fetchone()
    assert summary == (count["committed"],count["measured_ms"],count["committed"]), summary
    assert index.execute(f"SELECT * FROM expected EXCEPT {actual} LIMIT 1").fetchone() is None
    assert index.execute(f"{actual} EXCEPT SELECT * FROM expected LIMIT 1").fetchone() is None
    scrobbles=index.execute("SELECT count(*) FROM live.listens WHERE ingestion='listenbrainz' AND listened_at>=1800000000").fetchone()[0]
    index.execute("DETACH DATABASE live")
    assert scrobbles == acknowledged, (scrobbles, acknowledged)
    log("reconciled", runtime=time.monotonic()-begin, committed=summary[0], measured_ms=summary[1], correct_provenance=summary[2], scrobbles=scrobbles,
        excluded=count["excluded"], ineligible=count["ineligible"], unresolved=0)


def portable_events(path):
    """Resolve local catalog references to stable values before comparing events."""
    artists, albums, tracks = {}, {}, {}
    with path.open() as stream:
        assert json.loads(next(stream)) == {"format": "koito-listening-history", "version": "4"}
        for line in stream:
            record = json.loads(line)
            kind = record["kind"]
            if kind == "event":
                record["track"] = tracks[record["track"]]
                yield record.pop("origin"), record.pop("id"), json.dumps(record, sort_keys=True)
                continue
            if kind == "end":
                break
            ref = record.pop("ref")
            if kind in ("album", "track"):
                credits = record.get("credits", [])
                for credit in credits:
                    credit["artist"] = artists[credit["artist"]]
                record["credits"] = sorted(credits, key=lambda credit: (credit["artist"], credit["primary"]))
            if kind == "track":
                record["album"] = albums[record["album"]]
            catalog = {"artist": artists, "album": albums, "track": tracks}[kind]
            catalog[ref] = hashlib.sha256(json.dumps(record, sort_keys=True).encode()).hexdigest()


def compare_portable_files(original, reexported, database):
    # Materialize events on disk, bounded by the SQLite page cache.
    with contextlib.closing(sqlite3.connect(database)) as db:
        db.execute("CREATE TABLE events(origin TEXT,event TEXT,body TEXT,PRIMARY KEY(origin,event)) WITHOUT ROWID")
        db.executemany("INSERT INTO events VALUES (?,?,?)", portable_events(original))
        count = db.execute("SELECT count(*) FROM events").fetchone()[0]
        for row in portable_events(reexported):
            assert db.execute("DELETE FROM events WHERE origin=? AND event=? AND body=?", row).rowcount == 1, row[:2]
        assert db.execute("SELECT count(*) FROM events").fetchone()[0] == 0
        return count


def compare_portable(first, restored, path, stage):
    exported = first.download(path)
    preview, duration, result = restored.restore(path)
    reexport = path.with_suffix(".reexport")
    reexported = restored.download(reexport)
    count = compare_portable_files(path, reexport, path.with_suffix(".compare.sqlite"))
    assert (result["inserted"], result["replays"], result["rejected"], result["conflicts"]) == (count, 0, 0, 0), result
    log("portable", run=stage, events=count, export_seconds=exported, preview_seconds=preview, restore_seconds=duration,
        reexport_seconds=reexported, size=path.stat().st_size, restore=result)


def campaign(args):
    root = args.output.resolve()
    root.mkdir() # Never reuse an existing directory.
    index, paths, expected = generate(root/"archive", args.observations, args.recordings, args.files)
    app = Instance(args.binary.resolve(), root, "source")
    instances = [app]
    my_scrobbles = 0
    try:
        app.start()
        app.seed(args.recordings, args.retired, 1800000001)
        scope = app.call(API+"/accounts", "POST", {"label":"Synthetic campaign"}, expected=201)["id"]
        def scrobble(stage):
            nonlocal my_scrobbles
            my_scrobbles += 1
            result=app.scrobble(my_scrobbles)
            log("scrobble", run=stage, seq=my_scrobbles, attempts=result)
        # Stage in a worker so submissions use the actual HTTP interface in parallel.
        with concurrent.futures.ThreadPoolExecutor(max_workers=2) as pool:
            task = pool.submit(stages, app, scope, paths)
            time.sleep(.15)
            scrobble("staging")
            scrobble("staging")
            draft=task.result()
            task = pool.submit(plan, app, draft, "main")
            time.sleep(.25)
            scrobble("planning")
            scrobble("planning")
            try:
                route, report = task.result()
            except RuntimeError as err:
                if "catalog or listening history changed" not in str(err):
                    raise
                log("retry_plan", reason="unrelated catalog creation changed the preparation snapshot")
                route, report = plan(app, draft, "main-retry")
        assert report["detected"] == args.observations and report["eligible"] == args.observations-expected["ineligible"], report
        rev=approve(app, route,{args.recordings-3,args.recordings-2,args.recordings+1})
        status=app.call(route+"/execution")
        assert status["pending"]==expected["committed"], status
        assert status["excluded"]==expected["excluded"]+expected["ineligible"],status
        clean=time.monotonic()
        with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
            cleanup = pool.submit(app.call, draft, "DELETE", expected=204)
            scrobble("cleanup")
            cleanup.result()
        log("draft_cleanup_and_scrobble", runtime=time.monotonic()-clean)
        start=time.monotonic()
        app.call(route+"/execution/start","POST",{"revision":rev})
        observe(app,route,lambda s:s["committed"]>=min(96,expected["committed"]//6))
        scrobble("running")
        app.call(route+"/execution/cancel","POST",{"revision":rev})
        paused=observe(app,route,lambda s:s["state"]=="paused")
        assert paused["pending"]>0 and paused["committed"]>0, paused
        log("cancellation",**paused)
        if args.portable:
            sub = Instance(args.binary.resolve(), root, "partial")
            instances.append(sub)
            sub.start()
            compare_portable(app,sub,root/"partial.ndjson","partial")
            sub.stop()
        app.call(route+"/execution/start","POST",{"revision":rev})
        observe(app,route,lambda s:s["committed"]>=paused["committed"]+min(96,expected["committed"]//8))
        time_before=time.monotonic()
        app.stop(abrupt=True)
        with sqlite3.connect(app.db) as db:
            progress=db.execute("SELECT committed,replayed,lease_until FROM spotify_executions").fetchone()
            committed=db.execute("SELECT count(*) FROM listens WHERE ingestion='spotify_import'").fetchone()[0]
            assert committed==progress[0]
        app.start()
        while app.call(route+"/execution")["state"]!="paused":
            if time.monotonic()-time_before>42:
                raise RuntimeError("expired lease did not recover")
            time.sleep(.3)
        log("restart", committed_before_resume=committed, recovery_seconds=time.monotonic()-time_before)
        app.call(route+"/execution/start","POST",{"revision":rev})
        with concurrent.futures.ThreadPoolExecutor(max_workers=1) as pool:
            task = pool.submit(observe, app, route, lambda status: status["state"] == "completed",
                               timeout=args.execution_timeout)
            for _ in range(args.execution_scrobbles):
                if task.done():
                    break
                scrobble("running_after_restart")
                time.sleep(args.scrobble_interval)
            if args.late_scrobbles and not task.done():
                observe(app, route, lambda status: status["committed"] >= args.late_after or status["state"] == "completed",
                        timeout=args.execution_timeout)
                for _ in range(args.late_scrobbles):
                    if task.done():
                        break
                    scrobble("running_late")
                    time.sleep(args.scrobble_interval)
            final = task.result()
        assert final["committed"]==expected["committed"] and final["pending"]==0 and final["replayed"]==0,final
        log("completion", seconds=time.monotonic()-start, **final)
        verify(app, index, scope, expected, my_scrobbles)
        if args.portable:
            sub = Instance(args.binary.resolve(), root, "complete")
            instances.append(sub)
            sub.start()
            compare_portable(app,sub,root/"completed.ndjson","complete")
            sub.stop()
        for version in ("v2", "v3"):
            with app.response(f"{PORTABLE}/{version}/") as old_export:
                assert old_export.status == 409, old_export.read()
        with sqlite3.connect(app.db) as db:
            retired, stale = db.execute("SELECT count(*),coalesce(sum(catalog_stale OR history_stale),0) FROM spotify_import_plans WHERE retired=1 AND id LIKE 'old-%'").fetchone()
            assert (retired,stale) == (args.retired,0), (retired,stale)
            assert db.execute("PRAGMA quick_check").fetchone() == ("ok",)
            assert db.execute("PRAGMA foreign_key_check").fetchone() is None
        cleanup_started = time.monotonic()
        app.call(route, "DELETE", expected=404)
        assert app.call(route + "/execution")["committed"] == expected["committed"]
        log("retired_cleanup_unavailable", runtime=time.monotonic()-cleanup_started)
        log("done", existing_retired_retained=retired, retired_invalidations=stale, scrobbles=my_scrobbles)
    finally:
        index.close()
        for instance in reversed(instances):
            instance.stop()
            batch_samples = []
            for logfile in instance.logs:
                with logfile.open() as data:
                    for line in data:
                        if "BENCHMARK_BATCH " in line:
                            batch_samples.append(int(line.split("BENCHMARK_BATCH ")[1].strip()) / 1e9)
            if batch_samples:
                log("batch_latency", instance=instance.root.name, active_batch_seconds=sum(batch_samples), **stats(batch_samples))
            if instance.samples:
                log("resources", instance=instance.root.name, **dict(zip(
                    ("peak_rss_kib","peak_open_scratch_bytes","peak_db_bytes","peak_wal_bytes"),
                    map(max, zip(*instance.samples)))))


if __name__ == "__main__":
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument("binary", type=Path)
    p.add_argument("output", type=Path)
    p.add_argument("--observations", type=int, default=1_000_000)
    p.add_argument("--recordings", type=int, default=30_000)
    p.add_argument("--files", type=int, default=100)
    p.add_argument("--retired", type=int, default=300)
    p.add_argument("--portable", action="store_true")
    p.add_argument("--execution-timeout", type=int, default=7200,
                   help="Maximum seconds to wait for execution after the forced restart")
    p.add_argument("--execution-scrobbles", type=int, default=12)
    p.add_argument("--scrobble-interval", type=float, default=.1)
    p.add_argument("--late-scrobbles", type=int, default=0)
    p.add_argument("--late-after", type=int, default=410_000, help="Committed listens before the late traffic wave")
    options=p.parse_args()
    if not (20 <= options.recordings < options.observations - 100 and 2 <= options.files <= 128
            and options.files * 10 < options.observations <= 1_200_000 and options.retired >= 0
            and options.execution_timeout > 0 and options.execution_scrobbles >= 0 and options.scrobble_interval >= 0
            and options.late_scrobbles >= 0 and options.late_after >= 0):
        p.error("dataset or traffic settings are outside supported synthetic bounds")
    campaign(options)
