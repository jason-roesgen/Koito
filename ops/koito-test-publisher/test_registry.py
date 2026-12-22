import hashlib
import io
import json
import unittest
import urllib.error
from unittest.mock import Mock, patch

import registry


def response(payload):
    body = json.dumps(payload).encode()
    digest = "sha256:" + hashlib.sha256(body).hexdigest()
    result = io.BytesIO(body)
    result.status = 200
    result.headers = {"Docker-Content-Digest": digest}
    return result, digest


class RegistryTests(unittest.TestCase):
    def setUp(self):
        self.opener = Mock()

    def test_only_explicit_missing_manifest_allows_publication(self):
        for status, code in ((404, "MANIFEST_UNKNOWN"), (404, "NAME_UNKNOWN"), (403, "DENIED")):
            with self.subTest(status=status, code=code):
                self.opener.open.side_effect = urllib.error.HTTPError(
                    "https://ghcr.io", status, "fixture", {},
                    io.BytesIO(json.dumps({"errors": [{"code": code}]}).encode()))
                if code == "MANIFEST_UNKNOWN":
                    self.assertIsNone(registry.manifest(self.opener, "fixture", registry.TAG, allow_missing=True))
                else:
                    with self.assertRaises((ValueError, urllib.error.HTTPError)):
                        registry.manifest(self.opener, "fixture", registry.TAG, allow_missing=True)

    def test_existing_tag_blocks_publication_without_contacting_other_package(self):
        self.opener.open.return_value = response({"config": {"digest": "fixture"}})[0]
        with patch.object(registry, "token", return_value="fixture"), \
                patch.object(registry.urllib.request, "build_opener", return_value=self.opener), \
                patch.object(registry.sys, "argv", ["registry.py", "absent"]), \
                patch.dict(registry.os.environ, {
                    "IMAGE": f"ghcr.io/{registry.PACKAGE}:{registry.TAG}",
                    "GITHUB_ACTOR": "jason-roesgen", "GHCR_TOKEN": "fixture",
                }):
            with self.assertRaisesRegex(ValueError, "already exists"):
                registry.main()
        request = self.opener.open.call_args.args[0]
        self.assertIn(f"/v2/{registry.PACKAGE}/manifests/{registry.TAG}", request.full_url)

    def test_manifest_digest_header_is_required(self):
        entry, _ = response({})
        entry.headers["Docker-Content-Digest"] = "sha256:" + "a" * 64
        self.opener.open.return_value = entry
        with self.assertRaisesRegex(ValueError, "could not be verified"):
            registry.manifest(self.opener, "fixture", registry.TAG)

    def test_single_manifest_must_match_tested_image_config(self):
        image = "sha256:" + "a" * 64
        for expected in (image, "sha256:" + "b" * 64):
            entry, digest = response({"config": {"digest": image}})
            self.opener.open.return_value = entry
            if expected == image:
                result = registry.verify(self.opener, "fixture", expected)
                self.assertEqual(result["arm64_reference"], f"ghcr.io/{registry.PACKAGE}@{digest}")
            else:
                with self.assertRaisesRegex(ValueError, "differs"):
                    registry.verify(self.opener, "fixture", expected)

    def test_index_resolves_only_arm64_descriptor(self):
        image = "sha256:" + "c" * 64
        child, digest = response({"config": {"digest": image}})
        root, root_digest = response({"manifests": [
            {"platform": {"os": "linux", "architecture": "amd64"}, "digest": "sha256:" + "f" * 64},
            {"platform": {"os": "linux", "architecture": "arm64"}, "digest": digest},
        ]})
        self.opener.open.side_effect = [root, child]
        result = registry.verify(self.opener, "fixture", image)
        self.assertEqual(result["arm64_manifest_digest"], digest)
        self.assertEqual(result["manifest_digest"], root_digest)


if __name__ == "__main__":
    unittest.main()
