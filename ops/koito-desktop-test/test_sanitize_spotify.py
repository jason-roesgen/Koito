"""Only generated input. Run with python3 -I -S -B test_sanitize_spotify.py."""
import contextlib
import hashlib
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import tempfile
import unittest
from unittest.mock import patch
import zipfile


HERE = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("sanitizer", HERE / "sanitize_spotify.py")
s = importlib.util.module_from_spec(spec)
spec.loader.exec_module(s)


def encoded(value):
    return json.dumps(value, ensure_ascii=False).encode()


class TestSanitizer(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.home = Path(tmp.name)
        self.src = self.home / "sensitive-source-label.json"
        self.row = {
            "ts": "2024-01-01T18:01:10.123456789+05:30",
            "master_metadata_track_name": 'Fiction "雨" & <test>',
            "master_metadata_album_artist_name": "Synthetic artist",
            "master_metadata_album_album_name": "Synthetic release",
            "spotify_track_uri": "spotify:track:" + "Z" * 22,
            "ms_played": 34567, "reason_start": "clickrow", "reason_end": "trackdone",
            "offline": True, "offline_timestamp": 1704067200123, "skipped": False,
        }
        self.private = dict.fromkeys(s.DROP_TEXT, "SENSITIVE")
        self.private.update(ip_addr="192.0.2.7", conn_country="XX", shuffle=True, incognito_mode=False)

    def make_zip(self, files):
        self.src = self.home / "sensitive-source-label.zip"
        with zipfile.ZipFile(self.src, "w", compression=zipfile.ZIP_DEFLATED) as archive:
            for name, raw in files:
                archive.writestr(name, raw)

    def run_once(self):
        before = self.src.read_bytes()
        result = s.sanitize(self.src, self.home) / "verified"
        self.assertEqual(self.src.read_bytes(), before)
        self.assertEqual(result.stat().st_mode & 0o777, 0o700)
        return result

    def outputs(self, result):
        return [path.read_bytes() for path in sorted((result / "audio").glob("*.json"))]

    def test_wire_contract(self):
        source = (HERE.parents[1] / "internal/spotifyhistory/history.go").read_text()
        wire = source.split("type wireEvent struct {")[1].split("}")[0]
        self.assertEqual(set(re.findall(r'json:"(.*?)"', wire)), s.KEEP)
        self.assertFalse(s.KEEP & (s.DROP_TEXT | s.DROP_BOOL))

    def test_frozen_v1_bytes(self):
        # Changing this digest changes Koito occurrence identity. Version the
        # serialization profile explicitly before introducing a new encoding.
        self.src.write_bytes(encoded([self.row | self.private]))
        data, = self.outputs(self.run_once())
        self.assertEqual(hashlib.sha256(data).hexdigest(),
                         "93c24125af6178e79fc774e7211a5e6d3b3d8851b3e063e9a818da21d9efd6d2")

    def test_order_evidence_and_determinism(self):
        rows = [self.row, self.row, dict(self.row, ms_played=0, skipped=None, offline_timestamp=0),
                dict(self.row, ms_played=None, offline=None, offline_timestamp=None),
                dict(self.row, offline_timestamp=1704067200),
                {"ts": self.row["ts"], "episode_name": "Synthetic episode"},
                {"ts": self.row["ts"], "audiobook_chapter_uri": "synthetic"},
                {"ts": self.row["ts"], "master_metadata_track_name": None}]
        self.src.write_bytes(encoded([row | self.private for row in rows]))
        a, b = self.run_once(), self.run_once()
        self.assertNotEqual(a, b)
        self.assertEqual(self.outputs(a), self.outputs(b))
        data, = self.outputs(a)
        self.assertEqual(json.loads(data), rows)
        self.assertEqual((a / "manifest.json").read_bytes(), (b / "manifest.json").read_bytes())
        self.assertNotIn(b"SENSITIVE", data)
        self.assertNotIn(b"192.0.2.7", data)
        # Stable under object reordering and rerunning on the verified derivative.
        self.src.write_bytes(encoded([dict(reversed(list(row.items()))) for row in rows]))
        self.assertEqual(self.outputs(self.run_once()), [data])
        self.src.write_bytes(data)
        self.assertEqual(self.outputs(self.run_once()), [data])

    def test_lexical_numbers(self):
        self.src.write_bytes(b'[{"ts":"2024-01-01T00:00:00Z","episode_name":null,'
                             b'"offline_timestamp":1.00e+02,"ms_played":-0,"platform":null}]')
        data, = self.outputs(self.run_once())
        self.assertIn(b'"offline_timestamp":1.00e+02', data)
        self.assertIn(b'"ms_played":-0', data)
        self.assertNotIn(b"platform", data)

    def test_boundaries(self):
        first = encoded([self.row | self.private])
        second = encoded([dict(self.row, ts="2024-02-29T12:30:00Z")])
        self.make_zip([("SENSITIVE/Streaming_History_Audio_SENSITIVE.json", first),
                       ("other.json", b"unrelated"), ("endsong_1.json", second),
                       ("Streaming_History_Audio_2.json", first)])
        result = self.run_once()
        data = self.outputs(result)
        self.assertEqual(len(data), 3)
        self.assertEqual(data[0], data[2])
        manifest = json.loads((result / "manifest.json").read_bytes())
        self.assertNotIn("SENSITIVE", str(manifest))
        self.assertEqual(manifest["profile"], s.PROFILE)
        for i, raw in enumerate([first, second, first]):
            entry = manifest["files"][i]
            self.assertEqual(entry["input_sha256"], hashlib.sha256(raw).hexdigest())
            self.assertEqual(entry["output_sha256"], hashlib.sha256(data[i]).hexdigest())
            self.assertEqual((result / "audio" / entry["file"]).read_bytes(), data[i])

    def test_reject_clean_collision_and_bad_members(self):
        first = encoded([self.row])
        for name, body in [("endsong_1.json", encoded([self.row | self.private])),
                           ("../endsong_1.json", first), ("/endsong_1.json", first),
                           ("endsong_1.json", b"[{}]")]:
            self.make_zip([("endsong_0.json", first), (name, body)])
            with self.assertRaises(s.Stop):
                self.run_once()
            self.assertFalse(list(self.home.glob("koito-sanitized-*")))

    def test_schema_and_limits(self):
        for raw in [b'[{"ts":"a","TS":"b"}]', b'[{"ts":"a","ts":"b"}]', b"[]",
                    b'[{"ts":"2024-01-01T00:00:00Z","episode_name":null,}]',
                    encoded([self.row])+b" trailing", encoded([self.row | {"ms_played": True}]),
                    encoded([self.row | {"ts": "2024-02-30T00:00:00Z"}]),
                    encoded([self.row | {"offline_timestamp": {"secret": 1}}]),
                    encoded([self.row | {"offline": 1}]), encoded([self.row | {"platform": []}]),
                    encoded([{"endTime": "invalid"}]), b'[{"ts":NaN}]']:
            with self.assertRaises((s.Stop, ValueError)):
                s.parse(raw)
        self.src.write_bytes(encoded([self.row]))
        for flag in ["MAX_FILE", "MAX_ROW", "MAX_ROWS"]:
            with patch.object(s, flag, 0), self.assertRaises(s.Stop):
                self.run_once()
        self.assertFalse(list(self.home.glob("koito-sanitized-*")))

    def test_corruption_and_original_guard(self):
        rows = [self.row]
        with self.assertRaises(s.Stop):
            s.verify(rows, encoded([self.row | {"reason_end": "other"}]))
        with self.assertRaises(s.Stop):
            s.verify(rows, encoded([self.row | self.private]))
        self.src.write_bytes(encoded(rows))
        with patch.object(s, "fingerprint", side_effect=[b"a", b"b"]), self.assertRaises(s.Stop):
            s.sanitize(self.src, self.home)
        self.assertFalse(list(self.home.glob("koito-sanitized-*")))

    def test_terminal_privacy(self):
        for raw, rc in [(encoded([self.row | self.private]), 0),
                        (encoded([self.row | {"new_field": "SENSITIVE", "bad\nkey": "value"}]), 1),
                        (b"malformed SENSITIVE file", 1)]:
            self.src.write_bytes(raw)
            stream = io.StringIO()
            old = os.umask(0o077)
            try:
                with patch.object(s.resource, "setrlimit"), patch.object(s.sys, "argv", ["test"]), \
                     patch.object(s.sys.stdin, "isatty", return_value=True), \
                     patch.object(s.getpass, "getpass", return_value=str(self.src)), \
                     patch.object(Path, "home", return_value=self.home), \
                     contextlib.redirect_stdout(stream), contextlib.redirect_stderr(stream):
                    self.assertEqual(s.main(), rc)
            finally:
                os.umask(old)
            for value in ["SENSITIVE", "192.0.2.7", "Synthetic", "sensitive-source-label",
                          "2024-", "34567", "bad\nkey", str(self.home), "Traceback"]:
                self.assertNotIn(value, stream.getvalue())
            if b"new_field" in raw:
                self.assertIn("new_field", stream.getvalue())


if __name__ == "__main__":
    unittest.main()
