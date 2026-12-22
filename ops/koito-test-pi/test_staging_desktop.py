"""Rehearsal with generated desktop receipts and archives only. No SSH or Docker."""
import contextlib
import hashlib
import io
import json
import os
from pathlib import Path
import shlex
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch

sys.path.insert(0, str(Path(__file__).resolve().parent))
import staging_desktop as d
r = d.r


def sha(data):
    return "sha256:"+hashlib.sha256(data).hexdigest()


class Desktop(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.umask, os.umask(0o077))
        self.home = Path(tmp.name)
        self.folder = self.home/".koito-rc1-fixture"
        self.folder.mkdir(mode=0o700)
        self.archive = self.folder/"rc1.tar"
        self.receipt = self.folder/"identity.json"
        self.make_archive()

    def make_archive(self, revision=r.RC_REV, arch="arm64", corrupt=False):
        layer = b"SYNTHETIC-LAYER"
        layers = [sha(layer)]
        cfg = json.dumps(dict(os="linux", architecture=arch, rootfs=dict(type="layers", diff_ids=layers),
                              config=dict(Labels={"org.opencontainers.image.revision": revision,
                                         "org.opencontainers.image.version": "v0.5.0-rc.1"}))).encode()
        with tarfile.open(self.archive, "w") as tar:
            for name, data in [("cfg", cfg), ("layer.tar", b"bad" if corrupt else layer),
                               ("manifest.json", b'[{"Config":"cfg","RepoTags":[],"Layers":["layer.tar"]}]')]:
                info = tarfile.TarInfo(name)
                info.size = len(data)
                tar.addfile(info, io.BytesIO(data))
        repo, pin = r.RC_IMAGE.split("@")
        self.identity = dict(repository=repo, manifest=pin, arm64_manifest=sha(b"arm64"),
                             config=sha(cfg), revision=r.RC_REV, diff_ids=layers,
                             archive_sha256=r.checksum(self.archive))
        self.receipt.write_text(json.dumps(self.identity))

    def launch(self):
        with patch.object(sys, "argv", ["desktop"]), patch.object(sys.stdin, "isatty", return_value=True), \
                contextlib.redirect_stdout(io.StringIO()), patch.object(sys.stdout, "isatty", return_value=True), \
                patch.object(Path, "home", return_value=self.home), patch.object(d.subprocess, "call", return_value=0) as call:
            try:
                self.assertEqual(d.main(), 0)
            except ValueError:
                call.assert_not_called()
                raise
            call.assert_called_once()
            return call.call_args.args[0]

    def test_only_receipt_on_one_interactive_connection(self):
        before = {p: p.read_bytes() for p in self.folder.iterdir()}
        args = self.launch()
        self.assertEqual(args[:2], ["ssh", "-t"])
        self.assertEqual(args[-2], r.inv.TARGET)
        shell = shlex.split(args[-1])
        self.assertEqual(shell[-2], "--desktop-image")
        self.assertEqual(json.loads(shell[-1]), self.identity)
        self.assertNotIn(str(self.folder), args[-1])
        self.assertNotIn("SYNTHETIC-LAYER", args[-1])
        self.assertEqual(before, {p: p.read_bytes() for p in self.folder.iterdir()})
        for obsolete in ["--archive-channel", "--reuse-image"]:
            with self.assertRaises(ValueError):
                r.launcher(obsolete)

    def test_refuse_tampering_before_connection(self):
        for change in (dict(archive_sha256="0"*64), dict(config=sha(b"no")), dict(diff_ids=[]),
                       dict(manifest=sha(b"bad")), dict(revision="bad"), dict(extra="private")):
            self.receipt.write_text(json.dumps(self.identity | change))
            with self.subTest(change=change), self.assertRaises(ValueError):
                self.launch()
        for change in (dict(revision="bad"), dict(arch="amd64"), dict(corrupt=True)):
            self.make_archive(**change)
            with self.assertRaises(ValueError):
                self.launch()

    def test_selection_and_private_files(self):
        other = self.home/".koito-rc1-other"
        other.mkdir()
        self.assertEqual(d.locate(self.home), self.folder)
        for file in ("rc1.tar", "identity.json"):
            (other/file).touch()
        with patch("builtins.input", return_value=str(self.folder)) as prompt:
            self.assertEqual(d.locate(self.home), self.folder)
            prompt.assert_called_once()
        self.archive.chmod(0o644)
        with patch("builtins.input", return_value=str(self.folder)), self.assertRaises(ValueError):
            self.launch()
        self.archive.chmod(0o600)
        self.archive.rename(self.folder/"other")
        self.archive.symlink_to("other")
        with self.assertRaises(ValueError):
            d.verify_local(self.folder)


if __name__ == "__main__":
    unittest.main()
