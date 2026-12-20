"""Rehearse the v0.4.0 upgrade and backup restore with two local cmd/api binaries."""

import argparse
from contextlib import closing
from datetime import datetime, timedelta, timezone
import json
from pathlib import Path
import shutil
import sqlite3
import tempfile
import time

import test_security_upgrade as harness


CANDIDATE_SCHEMA = 20
PASSWORD = "Disposable-v040-password"
CONFIG = {"KOITO_DEFAULT_THEME": "catppuccin", "KOITO_FORCE_TZ": "Europe/Berlin"}
TABLES = ("listens", "tracks", "track_aliases", "artists", "artist_aliases", "artist_tracks",
          "releases", "release_aliases", "artist_releases", "users", "api_keys")


def get(port, path, headers=None, status=200):
    actual, _, body = harness.req(port, harness.WEB + path, headers=headers)
    assert actual == status, (path, actual, status)
    return json.loads(body) if body and actual == 200 else None


def listen_fixture():
    start = datetime(2024, 1, 1, tzinfo=timezone.utc)

    def alias(name):
        return {"alias": name, "source": "Canonical", "is_primary": True}

    listens = []
    for i in range(1202):
        second_track = i in (1, 1000) or i > 1100
        second = i if i < 1000 else i - 1
        listens.append({
            "listened_at": (start + timedelta(seconds=second * 600)).isoformat(),
            "client": "synthetic-v1",
            "track": {"mbid": None, "duration": 120 if second_track else 180,
                      "aliases": [alias("Other recording" if second_track else "Long rotation")]},
            "album": {"mbid": None, "image_url": "", "various_artists": False,
                      "aliases": [alias("Synthetic release")]},
            # The legacy SQLite v1 round trip does not preserve the track/artist primary flag.
            "artists": [{"mbid": "12345678-1234-1234-1234-123456789abc", "image_url": "", "is_primary": False,
                         "aliases": [alias("Synthetic artist")]}],
        })
    return {"version": "1", "user": "admin", "exported_at": "2025-01-01T00:00:00Z", "listens": listens}


def seed_import(root, name, filename, payload):
    directory = root / name / "import"
    directory.mkdir(parents=True, exist_ok=True)
    (directory / filename).write_text(json.dumps(payload))


def wait_import(root, name, filename, port, session, count):
    completed = root / name / "import_complete" / filename
    deadline = time.monotonic() + 60
    while not completed.exists() and time.monotonic() < deadline:
        time.sleep(0.1)
    assert completed.exists(), f"Import did not finish: {name}/{filename}"
    assert harness.stats(port, session) == count


def migrate_state(path, version):
    with closing(sqlite3.connect(path)) as conn:
        assert conn.execute("PRAGMA integrity_check").fetchall() == [("ok",)]
        assert not conn.execute("PRAGMA foreign_key_check").fetchall()
        actual = conn.execute("SELECT MAX(version_id) FROM goose_db_version WHERE is_applied=1").fetchone()[0]
        assert actual == version, (actual, version)
        rows = {}
        for table in TABLES:
            columns = {
                "listens": "track_id,listened_at,user_id,client",
                "api_keys": "id,key,user_id,created_at,label",
            }.get(table, "*")
            rows[table] = conn.execute(f"SELECT {columns} FROM {table} ORDER BY rowid").fetchall()
        return rows


def copy_install(source, destination):
    shutil.copytree(source, destination, ignore=shutil.ignore_patterns("koito.db", "koito.db-wal", "koito.db-shm"))
    with closing(sqlite3.connect(source / "koito.db")) as original, closing(sqlite3.connect(destination / "koito.db")) as backup:
        original.backup(backup)


def contract_listens(export):
    assert export["version"] == "1" and export["user"] == "admin"
    assert datetime.fromisoformat(export["exported_at"]).utcoffset() == timedelta(0)
    listens = export["listens"]
    assert isinstance(listens, list)

    def aliases(items):
        assert isinstance(items, list) and items
        for alias in items:
            assert type(alias["is_primary"]) is bool and isinstance(alias["source"], str)
        return next(alias["alias"] for alias in items if alias["is_primary"])

    values = []
    for listen in listens:
        assert type(listen["track"]["duration"]) is int and type(listen["album"]["various_artists"]) is bool
        assert isinstance(listen["album"]["image_url"], str) and isinstance(listen["client"], str)
        at = datetime.fromisoformat(listen["listened_at"])
        assert at.utcoffset() == timedelta(0) and at.microsecond == 0
        assert isinstance(listen["artists"], list) and listen["artists"]
        for artist in listen["artists"]:
            assert type(artist["is_primary"]) is bool and isinstance(artist["image_url"], str)
        values.append((at, listen["client"], listen["track"]["mbid"], listen["track"]["duration"],
                       aliases(listen["track"]["aliases"]), listen["album"]["mbid"], aliases(listen["album"]["aliases"]),
                       tuple((artist["mbid"], aliases(artist["aliases"]), artist["is_primary"]) for artist in listen["artists"])))
    assert [row[0] for row in values] == sorted(row[0] for row in values)
    return values


def observe(port, session, token, user_password):
    assert harness.req(port, harness.LISTENBRAINZ + "/validate-token", headers=token)[0] == 200
    user = get(port, "/user", session)
    assert get(port, "/user", harness.login(port, user_password))["username"] == "admin"
    assert get(port, "/user", status=401) is None
    ranks = [get(port, f"/top/{kind}?period=all_time", session) for kind in ("tracks", "artists", "albums")]
    assert all(ranks)
    certs = get(port, "/track/1/certifications", session)
    assert certs["current"]["tier"] == "diamond" and certs["current"]["plays"] == 1000
    config = get(port, "/config")
    assert config["default_theme"] == CONFIG["KOITO_DEFAULT_THEME"]
    return user, ranks, certs, config["default_theme"], harness.stats(port, session)


def rehearse(root, baseline, candidate):
    harness.root = root
    name = "installation"
    seed = listen_fixture()
    count = len(seed["listens"])
    seed_import(root, name, "koito_v1_fixture.json", seed)
    with harness.app(baseline, name, PASSWORD, **CONFIG) as (port, _):
        session = harness.login(port, PASSWORD)
        wait_import(root, name, "koito_v1_fixture.json", port, session, count)
        with closing(sqlite3.connect(root / name / "koito.db")) as conn, conn:
            assert conn.execute("UPDATE artist_tracks SET is_primary=1 WHERE track_id=1").rowcount == 1
        token = {"Authorization": "Token " + get(port, "/user/apikeys", session)[0]["key"]}
        old_observation = observe(port, session, token, PASSWORD)
        old_export = get(port, "/export", session)
        expected = contract_listens(seed)
        actual = contract_listens(old_export)
        assert actual == expected, next(((a, b) for a, b in zip(actual, expected) if a != b), (len(actual), len(expected)))
    original = root / name
    backup = root / "pre-upgrade"
    copy_install(original, backup)
    old_rows = migrate_state(backup / "koito.db", 2)

    with harness.app(candidate, name, "Must-not-replace-existing-password", **CONFIG) as (port, _):
        assert observe(port, session, token, PASSWORD) == old_observation
        harness.login(port, "Must-not-replace-existing-password", 401)
        blocked, _, body = harness.req(port, "/apis/spotify-history/plans/disposable/execution/start", "POST",
                                       {"revision": 1}, session | {"X-Koito-Spotify-Preview": "1"})
        assert blocked == 403 and "Spotify execution is disabled" in body.decode(), (blocked, body)
        new_export = get(port, "/export", session)
        assert contract_listens(new_export) == contract_listens(old_export)
        assert migrate_state(original / "koito.db", CANDIDATE_SCHEMA) == old_rows
        report = get(port, "/wrapped?year=2024&rank_by=plays&tz=Europe/Berlin", session)
        assert report["schema_version"] == 1 and report["totals"]["plays"] == count
        assert report["totals"]["estimated_seconds"] == sum(row[3] for row in contract_listens(seed))
        assert harness.req(port, harness.WEB + "/wrapped/editions?tz=Europe/Berlin", "POST",
                           {"name": "Synthetic 2024", "year": 2024, "rank_by": "plays"}, session)[0] == 201
        legacy = get(port, "/wrapped/editions", session)
        assert len(legacy) == 1 and legacy[0]["archive_version"] == 1
        preview_code, _, payload = harness.req(port, harness.WEB + "/wrapped/personal-editions/preview", "POST",
                                                {"year": 2024, "sources": ["unknown"]}, session)
        assert preview_code == 201
        preview = json.loads(payload)
        personal_code, _, personal_payload = harness.req(port, harness.WEB + "/wrapped/personal-editions", "POST",
                                                           {"reference": preview["reference"], "name": "Personal 2024"}, session)
        assert personal_code == 201 and json.loads(personal_payload)["archive_version"] == 2
        personal_path = "/wrapped/personal-editions/" + preview["reference"]
        expected_personal = get(port, personal_path, session)
        assert expected_personal["snapshot"]["report"] == preview["report"]
        harness.ingest(port, token, int(datetime(2025, 1, 1, tzinfo=timezone.utc).timestamp()))
        assert harness.stats(port, session) == count + 1
    print(f"PASS upgraded migration 002 to {CANDIDATE_SCHEMA:03} with {count:,} listens, catalog links, rankings, "
          "certifications, password, existing session, API key and runtime settings intact")
    print("PASS Spotify execution rejected with no experimental opt-in")

    # A v1 reader must ignore added optional fields at both envelope and listen level.
    for consumer, consumer_name, payload in ((baseline, "old-importer", new_export),
                                              (candidate, "new-importer", old_export)):
        payload["optional_fixture"] = {"synthetic": True}
        payload["listens"][0]["optional_fixture"] = True
        for suffix in ("a", "b"):
            seed_import(root, consumer_name, f"koito_v1_{suffix}.json", payload)
        with harness.app(consumer, consumer_name, PASSWORD, **CONFIG) as (port, _):
            auth = harness.login(port, PASSWORD)
            wait_import(root, consumer_name, "koito_v1_b.json", port, auth, count)
            assert contract_listens(get(port, "/export", auth)) == contract_listens(old_export)
    print("PASS general JSON v1 in both version directions and through duplicate import, including same-second pagination")

    with harness.app(candidate, name, **CONFIG) as (port, _):
        assert get(port, personal_path, session) == expected_personal
        assert get(port, "/wrapped/editions", session) == legacy
    print("PASS legacy and personal archives survived a candidate restart")

    restored = root / "restored-installation"
    copy_install(backup, restored)
    assert migrate_state(restored / "koito.db", 2) == old_rows
    with harness.app(baseline, restored.name, **CONFIG) as (port, _):
        assert observe(port, session, token, PASSWORD) == old_observation
        assert contract_listens(get(port, "/export", session)) == contract_listens(old_export)
    assert len(migrate_state(original / "koito.db", CANDIDATE_SCHEMA)["listens"]) == count + 1
    print("PASS backup restore booted v0.4.0 with exact pre-upgrade rows; the upgraded database was preserved separately")

def rehearse_rc1(root, rc1, candidate):
    harness.root = root
    name = "rc1-installation"
    seed = listen_fixture()
    seed_import(root, name, "koito_v1_fixture.json", seed)
    legacy_path = "/wrapped/editions"
    with harness.app(rc1, name, PASSWORD, **CONFIG) as (port, _):
        session = harness.login(port, PASSWORD)
        wait_import(root, name, "koito_v1_fixture.json", port, session, len(seed["listens"]))
        code, _, body = harness.req(port, harness.WEB + legacy_path, "POST",
                                    {"year": 2024, "rank_by": "plays", "name": "RC1 legacy"}, session)
        assert code == 201
        edition_path = legacy_path + "/" + json.loads(body)["id"]
        original_code, _, original_edition = harness.req(port, harness.WEB + edition_path, headers=session)
        assert original_code == 200

    installation = root / name
    backup = root / "rc1-backup"
    copy_install(installation, backup)
    before = migrate_state(backup / "koito.db", 4)
    with harness.app(candidate, name, **CONFIG) as (port, _):
        assert migrate_state(installation / "koito.db", CANDIDATE_SCHEMA) == before
        code, _, updated = harness.req(port, harness.WEB + edition_path, headers=session)
        assert code == 200 and updated == original_edition
    restored = root / "rc1-restored"
    copy_install(backup, restored)
    with harness.app(rc1, restored.name, **CONFIG) as (port, _):
        assert migrate_state(restored / "koito.db", 4) == before
        code, _, restored_edition = harness.req(port, harness.WEB + edition_path, headers=session)
        assert code == 200 and restored_edition == original_edition
    assert migrate_state(installation / "koito.db", CANDIDATE_SCHEMA) == before
    print(f"PASS RC1 schema 004 to {CANDIDATE_SCHEMA:03} and backup restore preserved the legacy edition byte for byte")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("baseline", type=Path)
    parser.add_argument("candidate", type=Path)
    parser.add_argument("--rc1", type=Path, help="also rehearse from the local v0.5.0-rc.1 binary")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="koito-wrapped-upgrade-") as work:
        candidate = args.candidate.resolve(strict=True)
        rehearse(Path(work), args.baseline.resolve(strict=True), candidate)
        if args.rc1:
            rehearse_rc1(Path(work), args.rc1.resolve(strict=True), candidate)
