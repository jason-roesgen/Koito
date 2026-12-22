"""Synthetic Docker responses only. No network, Docker or SSH required."""
import copy
import hashlib
import io
import json
from pathlib import Path
import subprocess
import sys
import tarfile
import unittest
from unittest.mock import patch

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parents[1] / "koito-desktop-test"))
sys.path.insert(0, str(HERE))
import pi


def saved(labels):
    raw = json.dumps({"architecture": "arm64", "os": "linux", "config": {"Labels": labels},
                      "rootfs": {"diff_ids": ["fixture"]}}).encode()
    file = io.BytesIO()
    with tarfile.open(fileobj=file, mode="w") as tar:
        for path, data in [("manifest.json", b'[{"Config":"config.json"}]'), ("config.json", raw)]:
            item = tarfile.TarInfo(path)
            item.size = len(data)
            tar.addfile(item, io.BytesIO(data))
    file.seek(0)
    return file, "sha256:" + hashlib.sha256(raw).hexdigest()


class TestBoundary(unittest.TestCase):
    def test_digest_and_config(self):
        labels = {"org.opencontainers.image.revision": pi.REV,
                  "org.opencontainers.image.version": "ci-arm64-" + pi.REV[:12]}
        archive, cfg = saved(labels)
        info = dict(Os="linux", Architecture="arm64", RepoDigests=[pi.IMAGE], Id=pi.MANIFEST,
                    Config=dict(Labels=labels), RootFS=dict(Layers=["fixture"]))
        with patch.object(pi, "CONFIG", cfg):
            for change in ({}, dict(Id=cfg)):
                archive.seek(0)
                pi.image_config(info | change, archive)
            for change in (dict(Id="other"), dict(Architecture="amd64"), dict(RepoDigests=[]),
                           dict(RootFS=dict(Layers=[]))):
                archive.seek(0)
                with self.assertRaises(AssertionError):
                    pi.image_config(info | change, archive)
            with self.assertRaises(AssertionError):
                pi.image_config(info, saved({})[0])

    def test_daemon_error_does_not_prompt_or_pull(self):
        err = subprocess.CalledProcessError(1, ["docker"], stderr=b"denied")
        with patch.object(pi, "docker", side_effect=err) as docker:
            with self.assertRaises(RuntimeError):
                pi.ensure_image()
            docker.assert_called_once_with("image", "inspect", pi.IMAGE, stderr=subprocess.PIPE)

    def test_isolation_without_health_metadata(self):
        settings = dict(HostIp="127.0.0.1", HostPort="32770")
        base = dict(Config=dict(Labels={pi.LABEL: pi.SESSION}, Image=pi.IMAGE), Image=pi.MANIFEST,
                    Mounts=[dict(Destination="/etc/koito", Source="/fixture"),
                            dict(Destination="/scratch", Source="/temp")],
                    NetworkSettings=dict(Networks={pi.SESSION: {}}, Ports={"4110/tcp": [settings]}),
                    State=dict(Running=True), RestartCount=0,
                    HostConfig=dict(NanoCpus=2000000000, Memory=1 << 30, MemorySwap=1 << 30,
                                    RestartPolicy=dict(Name="no")))
        self.assertEqual(pi.check_container(base, "/fixture", "/temp"), 32770)
        for path in (("Mounts", 0, "Source"), ("HostConfig", "MemorySwap"),
                     ("Config", "Image"), ("Config", "Labels", pi.LABEL),
                     ("NetworkSettings", "Networks"), ("NetworkSettings", "Ports", "4110/tcp", 0, "HostIp")):
            data = copy.deepcopy(base)
            row = data
            for key in path[:-1]:
                row = row[key]
            row[path[-1]] = "unexpected"
            with self.assertRaises(AssertionError):
                pi.check_container(data, "/fixture", "/temp")


if __name__ == "__main__":
    unittest.main()
