"""Generated registries and local file descriptors only. No Docker or SSH."""
import contextlib
import gzip
import io
import json
import os
from pathlib import Path
import shlex
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch, Mock
import urllib.request

sys.path.insert(0, str(Path(__file__).resolve().parent))
import staging_desktop as d
r = d.r


def encode(obj):
    return json.dumps(obj).encode()


class Synthetic:
    def __init__(self, *, index=False, revision=r.RC_REV, arch="arm64", duplicate=False):
        self.payloads = {}
        self.layers = []
        descriptors = []
        for i in range(2):
            data = io.BytesIO()
            with tarfile.open(fileobj=data, mode="w") as archive:
                archive.addfile(tarfile.TarInfo(f"synthetic-{i}"))
            raw = data.getvalue()
            self.layers.append(d.sha(raw))
            descriptors.append(self.add(gzip.compress(raw), d.COMPRESSED[0]) if i
                               else self.add(raw, d.LAYER[1]))
        cfg = self.add(encode(dict(os="linux", architecture=arch, rootfs=dict(type="layers", diff_ids=self.layers),
                                   config=dict(Labels={"org.opencontainers.image.revision": revision,
                                                       "org.opencontainers.image.version": "v0.5.0-rc.1"}))),
                       "application/vnd.oci.image.config.v1+json")
        self.config = cfg["digest"]
        doc = self.add(encode(dict(schemaVersion=2, mediaType=d.MANIFEST[0], config=cfg, layers=descriptors)),
                       d.MANIFEST[0])
        self.platform = doc["digest"]
        if index:
            doc["platform"] = dict(architecture="arm64", os="linux")
            doc = self.add(encode(dict(schemaVersion=2, mediaType=d.INDEX[0],
                                       manifests=[doc, doc] if duplicate else [doc])), d.INDEX[0])
        self.pin = doc["digest"]

    def add(self, raw, media):
        self.payloads[d.sha(raw)] = raw
        return dict(size=len(raw), mediaType=media, digest=d.sha(raw))

    def request(self, kind, key):
        res = io.BytesIO(self.payloads[key])
        res.status, res.headers = 200, {"Docker-Content-Digest": key}
        return res


class Desktop(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.umask, os.umask(0o077))
        self.work = Path(tmp.name)
        self.work.chmod(0o700)
        self.reg = Synthetic(index=True)
        self.info = dict(Id=self.reg.config, RootFS=dict(Layers=self.reg.layers))
        log = contextlib.redirect_stdout(io.StringIO())
        log.__enter__()
        self.addCleanup(log.__exit__, None, None, None)

    def build(self, reg):
        with patch.object(d, "PIN", reg.pin), patch.object(d, "space"):
            platform, doc = d.resolve(reg, reg.config, reg.layers)
            self.assertEqual(platform, reg.platform)
            return d.build_archive(reg, doc, reg.config, reg.layers, self.work)

    def test_digest_platform_layers_and_untagged_docker_archive(self):
        path = self.build(self.reg)
        r.verify_image_tar(path, self.info)
        with tarfile.open(path) as t:
            entry, = json.load(t.extractfile("manifest.json"))
            self.assertEqual(entry["RepoTags"], [])
            self.assertEqual(d.sha(t.extractfile(entry["Config"]).read()), self.reg.config)
            self.assertEqual([d.sha(t.extractfile(x).read()) for x in entry["Layers"]], self.reg.layers)

    def test_direct_manifest(self):
        self.build(Synthetic())

    def test_wrong_identity_or_ambiguous_platform(self):
        for reg in (Synthetic(arch="amd64"), Synthetic(revision="wrong"), Synthetic(index=True, duplicate=True)):
            with self.assertRaises(ValueError):
                self.build(reg)
        with patch.object(d, "PIN", self.reg.pin):
            with self.assertRaises(ValueError):
                d.resolve(self.reg, d.sha(b"other"), self.reg.layers)
        self.reg.layers.reverse()
        with self.assertRaises(ValueError):
            self.build(self.reg)

    def test_tampering(self):
        for key in [self.reg.pin, self.reg.platform, self.reg.config, self.reg.layers[0]]:
            with patch.dict(self.reg.payloads, {key: b"bad"}), self.assertRaises(ValueError):
                self.build(self.reg)

    def test_space_and_registry_refusal(self):
        with patch.object(d.shutil, "disk_usage") as disk, self.assertRaises(ValueError):
            disk.return_value.free = d.RESERVE
            d.space(self.work, 1)
        with patch.object(d, "Registry") as reg, patch("builtins.input", return_value=""), \
                patch.object(d, "build_archive") as build, self.assertRaises(ValueError):
            reg.return_value.authorize.side_effect = d.urllib.error.HTTPError("url", 404, "", {}, None)
            d.desktop(self.reg.config, self.reg.layers, self.work)
        build.assert_not_called()

    def test_redirect_drops_credentials(self):
        handler = d.BlobRedirect()
        req = urllib.request.Request(d.API+"/blobs/"+self.reg.config, headers={"Authorization":"SECRET"})
        redirect = handler.redirect_request(req, None, 307, "", {}, "https://pkg-containers.githubusercontent.com/blob")
        self.assertFalse(redirect.has_header("Authorization"))
        for bad in ("http://ghcr.io/blob", "https://elsewhere.invalid/blob"):
            with self.assertRaises(ValueError):
                handler.redirect_request(req, None, 307, "", {}, bad)

    def test_existing_shortcut_and_binary_ssh(self):
        args = r.launcher("--archive-channel")
        self.assertIn("-T", args)
        shell = shlex.split(args[-1].split("exec sudo ", 1)[1])
        self.assertEqual(shell[:4], ["-S", "-p", r.SUDO_PROMPT, "--"])
        proc = Mock(stdout=io.BytesIO(b"KOITO-VERIFIED retained\n"))
        proc.wait.return_value = 0
        with patch.object(d, "desktop") as build:
            d.exchange(proc)
        build.assert_not_called()
        self.assertEqual(r.RETAINED[0], "koito-staging-v050-eqoa5_eg")

    def test_protocol(self):
        output = io.BytesIO()
        proc = Mock(stdout=io.BytesIO(r.SUDO_PROMPT.encode()+b"KOITO-NEED "+
                      encode([self.reg.config, self.reg.layers])+b"\nKOITO-SEND\nKOITO-VERIFIED desktop\n"))
        proc.wait.return_value = 0
        proc.stdin.write = output.write
        path = self.build(self.reg)
        with patch.object(d, "hidden", return_value="synthetic"), patch.object(d, "space"), \
                patch.object(d.tempfile, "mkdtemp", return_value=str(self.work)), patch.object(d, "desktop", return_value=path):
            d.exchange(proc)
        expected = f"synthetic\nKOITO-ARCHIVE {path.stat().st_size} {r.checksum(path)}\n"
        self.assertEqual(output.getvalue(), expected.encode()+path.read_bytes())

    def test_pressure_stop_during_send(self):
        proc = Mock(stdout=io.BytesIO(b"KOITO-NEED "+encode([self.reg.config, self.reg.layers])+
                    b'\nKOITO-SEND\n{"phase": "transfer"}\nSTOP guard\nKOITO-VERIFIED desktop\n'))
        proc.stdin.write.side_effect = [None, BrokenPipeError()]
        proc.wait.return_value = 0
        path = self.build(self.reg)
        with patch.object(d, "space"), patch.object(d.tempfile, "mkdtemp", return_value=str(self.work)), \
                patch.object(d, "desktop", return_value=path), contextlib.redirect_stdout(io.StringIO()) as log, \
                self.assertRaises(ValueError):
            d.exchange(proc)
        self.assertIn('{"phase": "transfer"}\nSTOP guard', log.getvalue())

    def test_full_duplex_local_receiver_then_reuse(self):
        # Real pipes and the actual receiver. Replace all Pi access with fixtures.
        helper = """
import contextlib, json, os, sys
from pathlib import Path
from unittest.mock import Mock
sys.path.insert(0,sys.argv[1])
import staging_rehearsal as r
os.umask(0o077)
srv=Path(sys.argv[2])
old=json.loads(sys.argv[3])
r.current=Mock()
r.inv.docker=Mock(return_value=json.dumps([old]))
r.shutil.disk_usage=Mock(return_value=Mock(free=20*1024*r.MIB))
r.Watch=Mock(return_value=contextlib.nullcontext())
r.Watch.return_value.check=Mock()
r.Watch.return_value.reason=None
r.archive_session(srv,srv.stat().st_dev,{r.inv.RC:{"Image":old["Id"]}})
"""
        old = self.info | dict(RepoDigests=[r.RC_IMAGE], Os="linux", Architecture="arm64", Config={
            "Labels":{"org.opencontainers.image.revision":r.RC_REV,
                      "org.opencontainers.image.version":"v0.5.0-rc.1"}})
        archive = self.build(self.reg)
        with patch.object(d, "space"), patch.object(d.tempfile, "mkdtemp", return_value=str(self.work)), \
                patch.object(d, "desktop", return_value=archive) as build:
            for _ in range(2):
                with subprocess.Popen([sys.executable, "-I", "-S", "-B", "-u", "-c", helper,
                                       str(Path(__file__).resolve().parent), str(self.work), json.dumps(old)],
                                      stdin=subprocess.PIPE, stdout=subprocess.PIPE) as proc:
                    d.exchange(proc)
            build.assert_called_once()
        self.assertEqual(r.checksum(archive), r.checksum(self.work/r.DESKTOP/"backup/rc1.tar"))

    def test_receive_and_reuse(self):
        path = self.build(self.reg)
        device = self.work.stat().st_dev
        with patch.object(r.shutil, "disk_usage") as disk:
            disk.return_value.free = 20*1024*r.MIB
            for error in ("checksum", "size", "identity", None):
                info = self.info if error != "identity" else dict(self.info, Id="wrong")
                check = "0"*64 if error == "checksum" else r.checksum(path)
                length = path.stat().st_size + (error == "size")
                with path.open("rb") as stream, (self.assertRaises(ValueError) if error else contextlib.nullcontext()):
                    r.receive_archive(self.work, device, info, length, check, stream, lambda: None)
                if error:
                    self.assertFalse((self.work/r.DESKTOP).exists())
        selected = r.retained_checks(self.work, device, self.info, lambda: None, diagnose_all=False)
        self.assertEqual(r.checksum(selected), r.checksum(path))
        with path.open("rb") as stream, self.assertRaises(ValueError):
            r.receive_archive(self.work, device, info, length, check, stream, lambda: None)


if __name__ == "__main__":
    unittest.main()
