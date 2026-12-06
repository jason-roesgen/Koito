"""Allow publication only when GHCR explicitly reports the manifest missing."""

import base64
import json
import os
import re
import urllib.error
import urllib.parse
import urllib.request


REGISTRY = "https://ghcr.io"
REPOSITORY = "jason-roesgen/koito"
MANIFEST_TYPES = ", ".join((
    "application/vnd.oci.image.manifest.v1+json",
    "application/vnd.oci.image.index.v1+json",
    "application/vnd.docker.distribution.manifest.v2+json",
    "application/vnd.docker.distribution.manifest.list.v2+json",
))


class RejectRedirects(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def require_available(tag, actor, credential, opener):
    if not actor or not credential or not re.fullmatch(r"jr-v[\w.-]{1,124}", tag, re.ASCII):
        raise ValueError("Missing GHCR credentials or invalid image tag")

    scope = urllib.parse.urlencode({"service": "ghcr.io", "scope": f"repository:{REPOSITORY}:pull"})
    basic = base64.b64encode(f"{actor}:{credential}".encode()).decode("ascii")
    token_request = urllib.request.Request(
        f"{REGISTRY}/token?{scope}", headers={"Authorization": f"Basic {basic}"}
    )
    with opener.open(token_request, timeout=15) as response:
        if response.status != 200:
            raise ValueError("Unexpected GHCR token response")
        payload = json.loads(response.read(65536))
        token = payload.get("token") if isinstance(payload, dict) else None
    if not isinstance(token, str) or not re.fullmatch(r"[A-Za-z0-9._~+/=-]+", token):
        raise ValueError("Invalid GHCR registry token response")

    request = urllib.request.Request(
        f"{REGISTRY}/v2/{REPOSITORY}/manifests/{tag}",
        headers={"Authorization": f"Bearer {token}", "Accept": MANIFEST_TYPES, "Cache-Control": "no-cache"},
    )
    try:
        with opener.open(request, timeout=15) as response:
            if response.status == 200:
                raise ValueError("The GHCR image tag already exists")
            raise ValueError("Unexpected GHCR manifest response")
    except urllib.error.HTTPError as error:
        with error:
            if error.code != 404:
                raise
            payload = json.loads(error.read(65536))
        errors = payload.get("errors") if isinstance(payload, dict) else None
        if not isinstance(errors, list) or not errors or any(
            not isinstance(item, dict) or item.get("code") != "MANIFEST_UNKNOWN" for item in errors
        ):
            raise ValueError("GHCR did not confirm that the manifest is missing")


if __name__ == "__main__":
    try:
        require_available(os.environ["RELEASE_TAG"], os.environ["GITHUB_ACTOR"], os.environ["GHCR_TOKEN"],
                          urllib.request.build_opener(RejectRedirects()))
    except (OSError, KeyError, ValueError):
        raise SystemExit("::error::GHCR did not confirm the release tag is unused. Refusing to push.") from None
