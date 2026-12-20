"""Check the sole authorized tag and verify the resulting ARM64 manifest."""
import base64
import hashlib
import json
import os
import re
import sys
import urllib.error
import urllib.parse
import urllib.request

HOST = "https://ghcr.io"
PACKAGE = "jason-roesgen/koito-test"
CANDIDATE = "537492093811271a726e665f29cf93ae951087a5"
TAG = "sha-" + CANDIDATE
ACCEPT = ", ".join((
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
))


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None


def token(opener, actor, credential):
    auth = base64.b64encode(f"{actor}:{credential}".encode()).decode("ascii")
    scope = urllib.parse.urlencode({"service": "ghcr.io", "scope": f"repository:{PACKAGE}:pull"})
    request = urllib.request.Request(f"{HOST}/token?{scope}", headers={"Authorization": f"Basic {auth}"})
    with opener.open(request, timeout=15) as response:
        payload = json.loads(response.read(65536))
    value = payload.get("token")
    if not isinstance(value, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]+", value):
        raise ValueError("Invalid registry token")
    return value


def manifest(opener, bearer, reference, allow_missing=False):
    request = urllib.request.Request(f"{HOST}/v2/{PACKAGE}/manifests/{reference}", headers={
        "Authorization": f"Bearer {bearer}", "Accept": ACCEPT, "Cache-Control": "no-cache",
    })
    try:
        with opener.open(request, timeout=15) as response:
            payload = response.read(2 << 20)
            digest = "sha256:" + hashlib.sha256(payload).hexdigest()
            if response.status != 200 or response.headers.get("Docker-Content-Digest") != digest:
                raise ValueError("Manifest digest could not be verified")
            if reference.startswith("sha256:") and digest != reference:
                raise ValueError("Registry returned a different manifest")
            return digest, json.loads(payload)
    except urllib.error.HTTPError as error:
        with error:
            if not allow_missing or error.code != 404:
                raise
            errors = json.loads(error.read(65536)).get("errors")
            if not errors or any(item.get("code") != "MANIFEST_UNKNOWN" for item in errors):
                raise ValueError("Registry did not confirm manifest absence")


def verify(opener, bearer, expected_image_id):
    root, body = manifest(opener, bearer, TAG)
    platform_digest = root
    if "manifests" in body:
        arm64 = [row for row in body["manifests"] if row.get("platform", {}).get("os") == "linux"
                 and row["platform"].get("architecture") == "arm64"]
        if len(arm64) != 1 or not re.fullmatch(r"sha256:[0-9a-f]{64}", arm64[0]["digest"]):
            raise ValueError("Expected one ARM64 descriptor")
        platform_digest, body = manifest(opener, bearer, arm64[0]["digest"])
    if body.get("config", {}).get("digest") != expected_image_id:
        raise ValueError("Registry config differs from the smoke-tested image")
    return {
        "source_repository": "jason-roesgen/Koito",
        "source_sha": CANDIDATE,
        "image_id": expected_image_id,
        "manifest_digest": root,
        "arm64_manifest_digest": platform_digest,
        "arm64_reference": f"ghcr.io/{PACKAGE}@{platform_digest}",
    }


def main():
    if len(sys.argv) != 2 or sys.argv[1] not in ("absent", "verify"):
        raise ValueError("Select absent or verify")
    if os.environ.get("IMAGE") != f"ghcr.io/{PACKAGE}:{TAG}":
        raise ValueError("Unexpected TEST image")
    actor, credential = os.environ["GITHUB_ACTOR"], os.environ["GHCR_TOKEN"]
    if actor != "jason-roesgen" or not credential:
        raise ValueError("Missing authorized registry identity")
    opener = urllib.request.build_opener(NoRedirect())
    bearer = token(opener, actor, credential)
    if sys.argv[1] == "absent":
        if manifest(opener, bearer, TAG, allow_missing=True) is not None:
            raise ValueError("TEST tag already exists")
    else:
        print(json.dumps(verify(opener, bearer, os.environ["TESTED_IMAGE_ID"]), indent=2))


if __name__ == "__main__":
    try:
        main()
    except (OSError, KeyError, ValueError, TypeError, AttributeError):
        # HTTP exceptions may carry authenticated request details.
        sys.exit("GHCR TEST manifest check failed. Stop and inspect registry state before retrying.")
