"""Measure and verify Wrapped in Chromium against a disposable 260,000-event Koito.

Build client/ and cmd/api first. Pass the native binary and an empty local
artifact directory. This launches its own loopback API and mock metadata provider.
"""

import argparse
from contextlib import closing, contextmanager
import json
from pathlib import Path
import re
import sqlite3
import struct
import subprocess
import tempfile
import time
from urllib.error import HTTPError
from urllib.request import ProxyHandler, Request, build_opener
import zipfile

import benchmark_wrapped as fixture


ARCHIVE = "/apis/web/v1/wrapped/personal-editions"


@contextmanager
def chromium(downloads, viewport):
    driver = subprocess.Popen(["chromedriver", "--port=0"], stdout=subprocess.PIPE,
                              stderr=subprocess.STDOUT, text=True)
    server = None
    session = None
    opener = build_opener(ProxyHandler({}))

    def command(path, payload=None, method=None):
        resource = Request(server + path, None if payload is None else json.dumps(payload).encode(),
                           {"Content-Type": "application/json"}, method=method)
        try:
            with opener.open(resource, timeout=55) as response:
                return json.load(response)["value"]
        except HTTPError as error:
            raise AssertionError(json.load(error)["value"].get("message", str(error))) from error

    try:
        for line in driver.stdout:
            if match := re.search(r"started successfully on port (\d+)", line):
                server = f"http://127.0.0.1:{match[1]}"
                break
        if server is None:
            raise RuntimeError("ChromeDriver did not start")
        session = "/session/" + command("/session", {"capabilities": {"alwaysMatch": {
            "browserName": "chrome",
            "goog:loggingPrefs": {"browser": "ALL"},
            "goog:chromeOptions": {"args": ["--headless", "--no-first-run", "--disable-background-networking"]},
        }}})["sessionId"]

        def call(path, data=None, method=None):
            return command(session + path, data, method)

        def cdp(command_name, **params):
            return call("/goog/cdp/execute", {"cmd": command_name, "params": params})

        call("/window/rect", {"width": 1440, "height": 960})
        cdp("Emulation.setDeviceMetricsOverride", width=viewport[0], height=viewport[1],
            deviceScaleFactor=1, mobile=viewport[0] < 500)
        cdp("Emulation.setTimezoneOverride", timezoneId="UTC")
        cdp("Emulation.setEmulatedMedia", features=[{"name": "prefers-reduced-motion", "value": "reduce"}])
        cdp("Network.enable")
        cdp("Network.setBlockedURLs", urls=["https://*", "http://localhost/*"])
        cdp("Page.setDownloadBehavior", behavior="allow", downloadPath=str(downloads))
        cdp("Performance.enable")
        yield call, cdp
    finally:
        if session:
            command(session, method="DELETE")
        driver.terminate()
        driver.wait(timeout=10)


def expected_annual(db_path):
    with closing(sqlite3.connect(db_path)) as db, db:
        db.executescript("""
            UPDATE listens SET source=CASE event_id%5 WHEN 0 THEN 'unknown' WHEN 1 THEN 'navidrome'
                                       WHEN 2 THEN 'navidrome' ELSE 'spotify' END,
                provenance=CASE WHEN event_id%5=0 THEN 'unclassified' ELSE 'user_confirmed' END,
                measured_ms=CASE WHEN event_id%5 IN (3,4) THEN
                    CASE WHEN event_id%11=0 THEN 0 ELSE event_id%500000 END END;
            INSERT INTO artist_tracks(artist_id,track_id,is_primary)
                SELECT artist_id+1,track_id,0 FROM artist_tracks WHERE track_id%30=0 AND artist_id<450;
            ANALYZE;
        """)
        population = """FROM listens JOIN tracks ON tracks.id=listens.track_id
            WHERE user_id=1 AND source IN ('spotify','navidrome')
              AND listened_at>=unixepoch('2024-01-01') AND listened_at<unixepoch('2025-01-01')"""
        totals = db.execute("""SELECT COUNT(*), COUNT(measured_ms), SUM(measured_ms),
            COUNT(DISTINCT track_id), COUNT(DISTINCT release_id), SUM(duration) """ + population).fetchone()
        artists = db.execute("SELECT COUNT(DISTINCT artist_id) FROM (" +
                             "SELECT DISTINCT track_id " + population + ") scoped JOIN artist_tracks USING(track_id)").fetchone()[0]
        rankings = {}
        for kind, key, join in (
            ("tracks", "track_id", ""),
            ("albums", "release_id", ""),
            ("artists", "artist_id", " JOIN artist_tracks ON artist_tracks.track_id=listens.track_id"),
        ):
            query = population.replace("WHERE", join + " WHERE", 1)
            col = "listens.track_id" if key == "track_id" else key
            rankings[kind] = db.execute(f"SELECT {col}, SUM(measured_ms) {query} AND measured_ms IS NOT NULL "
                                        f"GROUP BY {col} ORDER BY SUM(measured_ms) DESC, {col} LIMIT 5").fetchall()
        assert db.execute("PRAGMA integrity_check").fetchone() == ("ok",)
        assert not db.execute("PRAGMA foreign_key_check").fetchall()
    return totals, artists, rankings


def reconcile(report, expected):
    totals, artists, rankings = expected
    plays, measured, milliseconds, tracks, albums, seconds = totals
    result = report["totals"]
    assert (result["plays"], result["unique_tracks"], result["unique_albums"], result["unique_artists"],
            result["estimated_seconds"]) == (plays, tracks, albums, artists, seconds)
    duration = report["duration"]
    assert (duration["mode"], duration["events"], duration["measured_events"],
            duration["selected_ms"]) == ("measured", plays, measured, str(milliseconds))
    assert report["sources"] == ["navidrome", "spotify"]
    assert report["generation"]["cutoff_exclusive"] == "2025-01-01T00:00:00Z"
    assert sum(row["events"] for row in report["hourly_duration"]) == plays
    assert sum(int(row["selected_ms"] or 0) for row in report["hourly_duration"]) == milliseconds
    for kind, rows in rankings.items():
        assert [(row["id"], int(row["duration"]["selected_ms"])) for row in report["top_" + kind]] == rows
    assert report["album_scores"]["top"][0]["revision"] == 1
    assert report["musical_profile"]["dimensions"]["genres"]["categories"]


def browser_flow(port, owner, expected, downloads, viewport):
    root = f"http://127.0.0.1:{port}"
    with chromium(downloads, viewport) as (call, cdp):
        def js(script):
            return call("/execute/sync", {"script": script, "args": []})

        def wait(script, seconds=45):
            deadline = time.monotonic() + seconds
            while time.monotonic() < deadline:
                if result := js(script):
                    return result
                time.sleep(.035)
            raise AssertionError(f"{script}: {js('return document.body.innerText.slice(0,2500)')}")

        def contains(value):
            return wait("return document.body.innerText.includes(" + json.dumps(value) + ")")

        def mark(target):
            return round(js(f"return performance.now()-window.{target}"), 1)

        def click(label, selector="button", attribute=None, marker=None):
            prop = f"e.getAttribute({json.dumps(attribute)})" if attribute else "e.textContent.trim()"
            expr = f"[...document.querySelectorAll({json.dumps(selector)})].find(e=>{prop}==={json.dumps(label)})"
            wait(f"return !!({expr}) && !({expr}).disabled")
            stamp = f"window.{marker}=performance.now();" if marker else ""
            js(f"{stamp} ({expr}).click();")

        def field(name, value):
            js(f"""const e=document.querySelector('[name={name}]');
                const native=Object.getOwnPropertyDescriptor(e.tagName==='SELECT'?HTMLSelectElement.prototype:HTMLInputElement.prototype,'value').set;
                native.call(e,{json.dumps(value)});
                e.dispatchEvent(new Event(e.tagName==='SELECT'?'change':'input',{{bubbles:true}}));""")

        def resource(path, query=False):
            return js(f"""return performance.getEntriesByType('resource').filter(r=>
               new URL(r.name).pathname==={json.dumps(path)} { '&& new URL(r.name).search !== ""' if query else '' })
               .map(r=>({{ms:Math.round(r.duration*10)/10, bytes:r.decodedBodySize}}));""")

        def download(suffix, prefix="koito-wrapped-"):
            deadline = time.monotonic() + 80
            while time.monotonic() < deadline:
                if files := list(downloads.glob(f"{prefix}*{suffix}")):
                    return files[0]
                time.sleep(.05)
            raise AssertionError("Missing download: " + suffix)

        cdp("Network.setCookie", name="koito_session", value=owner["Cookie"].split("=", 1)[1], url=root)
        call("/url", {"url": root + "/wrapped/studio"})
        contains("Generate preview")
        field("year", "2024")
        field("scope", "navidrome+spotify")
        field("duration_mode", "measured")
        field("rank_by", "time")
        click("Generate preview", marker="started")
        contains("Reviewed preview")
        generation = mark("started")
        reference = js("return new URLSearchParams(location.search).get('preview')")
        stage = resource(ARCHIVE + "/preview", query=True)
        preview_load = resource(ARCHIVE + "/preview/" + reference)
        assert len(stage) == len(preview_load) == 1 and stage[0]["bytes"] == 0, (stage, preview_load)
        code, _, body = fixture.koito.req(port, ARCHIVE + "/preview/" + reference, headers=owner)
        assert code == 200
        review = json.loads(body)["report"]
        reconcile(review, expected)
        click("Save reviewed edition", marker="saveStarted")
        contains("Saved edition · 2024 · Navidrome + Spotify")
        save = mark("saveStarted")
        valid_saved = js("return new URLSearchParams(location.search).get('edition')")
        assert valid_saved == reference
        code, _, body = fixture.koito.req(port, ARCHIVE + "/" + reference, headers=owner)
        assert code == 200 and json.loads(body)["snapshot"]["report"] == review
        click("Open presentation", "a", marker="openStarted")
        wait("return !!document.querySelector('.wrapped-stage[data-theme=intro]')")
        opened = mark("openStarted")
        assert js("return document.documentElement.scrollWidth <= innerWidth + 1")
        js("""window.navigationStarted=performance.now();const stage=document.querySelector('.wrapped-stage');
             stage.focus();stage.dispatchEvent(new KeyboardEvent('keydown',{key:'ArrowRight',bubbles:true}));""")
        wait("return !!document.querySelector('.wrapped-stage[data-theme=totals]')")
        navigation = mark("navigationStarted")
        assert js("return matchMedia('(prefers-reduced-motion: reduce)').matches")
        contains("Measured listening")
        assert js("""return document.querySelector('.wrapped-total-hero strong').textContent""") == js(
            f"return (BigInt({json.dumps(review['duration']['selected_ms'])}) / 60000n).toLocaleString() + ' min'")
        contains("Playback measured for")
        for index in range(js("return document.querySelectorAll('.wrapped-chapter-list button').length")):
            js(f"document.querySelectorAll('.wrapped-chapter-list button')[{index}].click()")
            wait(f"return document.querySelectorAll('.wrapped-chapter-list button')[{index}].getAttribute('aria-current')==='step'")
            assert js("return document.documentElement.scrollWidth <= innerWidth + 1")
        click("Artist collection", attribute="aria-label")
        contains("by measured listening time")
        click("Totals", attribute="aria-label")
        js("""window.exportText=[]; const draw=CanvasRenderingContext2D.prototype.fillText;
            CanvasRenderingContext2D.prototype.fillText=function(text,...args) {
                if (this.canvas.width>=1080) window.exportText.push(text);
                return draw.call(this,text,...args);
            };""")
        wait("return !!document.querySelector('summary.wrapped-action')")
        js("document.querySelector('summary.wrapped-action').click()")
        click("Download PNG", marker="pngStarted")
        contains("Download ready")
        png_time = mark("pngStarted")
        png = download(".png")
        data = png.read_bytes()
        assert data[:8] == b"\x89PNG\r\n\x1a\n" and struct.unpack(">II", data[16:24]) == (1080, 1920)
        painted = js("return window.exportText")
        assert "Measured listening" in painted and any("Playback measured for" in t for t in painted)
        assert any("Navidrome + Spotify" in t and "(exclusive)" in t for t in painted)
        assert any(t.endswith(" min") for t in painted)
        click("Download collection ZIP", marker="zipStarted")
        contains("Download ready")
        zip_time = mark("zipStarted")
        collection = download(".zip")
        with zipfile.ZipFile(collection) as archive:
            names = archive.namelist()
            assert len(names) == len(set(names)) and len(names) >= 40, names
            assert any(name.endswith("-totals.png") for name in names)
            assert any(name.endswith("-artist-1-front.png") for name in names)
            assert any(name.endswith("-summary-rankings.png") for name in names)
            assert archive.testzip() is None
            for name in names:
                image = archive.read(name)
                assert image[:8] == b"\x89PNG\r\n\x1a\n" and struct.unpack(">II", image[16:24]) == (1080, 1920)
        metrics = cdp("Performance.getMetrics")["metrics"]
        heap = next(item["value"] for item in metrics if item["name"] == "JSHeapUsedSize")
        saved_requests = resource(ARCHIVE + "/" + reference)
        archive_list_requests = resource(ARCHIVE)
        assert len(saved_requests) == 2 and saved_requests[1]["bytes"] < saved_requests[0]["bytes"], saved_requests
        for line in call("/log", {"type": "browser"}):
            if line["level"] == "SEVERE" and line["source"] != "network":
                print(f"Chromium warning: {line['message'][:220]}", flush=True)
        print(json.dumps({"viewport": viewport, "edition": reference, "plays": review["totals"]["plays"],
                          "stage_http": stage, "preview_http": preview_load, "preview_ready_ms": generation,
                          "save_and_studio_ready_ms": save, "presentation_ready_ms": opened,
                          "keyboard_chapter_ms": navigation, "archive_requests": archive_list_requests,
                          "edition_requests": saved_requests, "png_ms": png_time, "png_bytes": len(data),
                          "zip_ms": zip_time, "zip_bytes": collection.stat().st_size,
                          "zip_images": len(names), "renderer_js_heap_bytes_after_exports": heap}), flush=True)
        return reference


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("binary", type=Path)
    parser.add_argument("--artifacts", type=Path, required=True)
    args = parser.parse_args()
    output = args.artifacts.resolve()
    output.mkdir(parents=True, exist_ok=False)
    with tempfile.TemporaryDirectory(prefix="koito-wrapped-browser-") as directory:
        root = Path(directory)
        fixture.koito.root = root
        port = fixture.koito.local_port()
        with fixture.fixture_provider() as (library_port, credentials, _):
            with fixture.app(args.binary.resolve(), root, port, library_port, credentials) as (pid, owner):
                db = root / "koito" / "koito.db"
                fixture.seed(db)
                expected = expected_annual(db)
                _, preview = fixture.request(port, owner, "/navidrome-metadata/preview", "POST")
                assert preview["report"]["matched"] == fixture.TRACKS
                fixture.request(port, owner, "/navidrome-metadata/apply/" + preview["preview_id"], "POST")
                references = []
                for viewport in ((1440, 960), (390, 850)):
                    downloads = output / str(viewport[0])
                    downloads.mkdir()
                    references.append(browser_flow(port, owner, expected, downloads, viewport))
                assert references[0] != references[1]
                _, saved = fixture.request(port, owner, "/wrapped/personal-editions")
                assert {item["id"] for item in saved} == set(references)
                with closing(sqlite3.connect(db)) as conn:
                    assert conn.execute("PRAGMA integrity_check").fetchone() == ("ok",)
                    assert not conn.execute("PRAGMA foreign_key_check").fetchall()
                print("Peak backend RSS including fixture setup and both viewports:", fixture.memory(pid)["VmHWM"], "MiB")


if __name__ == "__main__":
    main()
