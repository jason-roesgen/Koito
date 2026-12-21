"""Offline Spotify Extended Streaming History minimizer for Koito JR.

Run with python3 -I -S -B. No Koito installation or third-party modules required.
Only accepted field names and fixed status messages may reach the terminal.
"""
import datetime
import getpass
import hashlib
import json
import os
from pathlib import Path, PurePosixPath
import re
import resource
import shutil
import stat
import sys
import tempfile
import warnings
import zipfile


PROFILE = "koito-spotify-audio-v1"
MAX_FILE = 16 << 20
MAX_FILES = 128
MAX_ROWS = 1_200_000
MAX_ROW = 128 << 10

# All wireEvent fields at Koito 5374920. Non-music markers affect eligibility.
MEDIA = {
    "master_metadata_track_name", "master_metadata_album_artist_name",
    "master_metadata_album_album_name", "spotify_track_uri", "episode_name",
    "episode_show_name", "spotify_episode_uri", "audiobook_title", "audiobook_uri",
    "audiobook_chapter_title", "audiobook_chapter_uri",
}
TEXT = MEDIA | {"ts", "reason_start", "reason_end"}
BOOL = {"skipped", "offline"}
KEEP = TEXT | BOOL | {"ms_played", "offline_timestamp"}
# Reviewed, unconsumed metadata only. Never silently drop a new field.
DROP_TEXT = {
    "username", "user_name", "user_id", "spotify_username", "spotify_user_id",
    "ip_addr", "ip_addr_decrypted", "ip_address", "ip_address_decrypted",
    "conn_country", "country", "country_code", "platform", "device_id",
    "device_name", "device_type", "user_agent", "user_agent_decrypted",
}
DROP_BOOL = {"shuffle", "incognito_mode"}
KNOWN = KEEP | DROP_TEXT | DROP_BOOL
AUDIO = re.compile(r"(?:Streaming_History_Audio[^/]*|endsong(?:_[0-9]+)?)\.json", re.ASCII | re.I)
STAMP = re.compile(r"([0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2})(?:\.[0-9]{1,9})?(Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])")


class Stop(Exception):
    """Never pass an input value, path or underlying exception to this class."""


class Schema(Stop):
    def __init__(self, keys=()):
        # Arbitrary JSON keys can themselves contain personal data or terminal codes.
        self.keys = sorted({k for k in keys if re.fullmatch(r"[a-zA-Z][a-zA-Z0-9_]{0,63}", k)})[:32]


class Number(str):
    """A validated JSON number token, including exponent spelling and negative zero."""


def reject_constant(_):
    raise Schema()


def unique_object(pairs):
    row = {}
    seen = set()
    for key, value in pairs:
        if key.casefold() in seen:
            raise Schema([key])
        seen.add(key.casefold())
        row[key] = value
    return row


def parse(data):
    # Decode individual objects so both the input and output record limits are checked.
    decoder = json.JSONDecoder(object_pairs_hook=unique_object, parse_int=Number,
                               parse_float=Number, parse_constant=reject_constant)
    text = data.decode("utf-8")
    space = re.compile(r"[ \t\n\r]*")
    pos = space.match(text).end()
    if text[pos:pos+1] != "[":
        raise Schema()
    pos = space.match(text, pos+1).end()
    rows = []
    unknown = set()
    while True:
        if text[pos:pos+1] != "{":
            raise Schema()
        row, end = decoder.raw_decode(text, pos)
        if len(text[pos:end].encode()) > MAX_ROW:
            raise Stop("Object exceeds the importer limit.")
        if not row:
            raise Schema()
        unknown.update(row.keys() - KNOWN)
        if len(unknown) > 32:
            raise Schema(unknown)
        rows.append(row)
        pos = space.match(text, end).end()
        if text[pos:pos+1] == "]":
            if space.match(text, pos+1).end() != len(text):
                raise Schema()
            break
        if text[pos:pos+1] != ",":
            raise Schema()
        pos = space.match(text, pos+1).end()
    if unknown:
        raise Schema(unknown)
    for row in rows:
        validate(row)
    return rows


def validate(row):
    if not row.keys() & MEDIA:
        raise Schema(row.keys())
    stamp = row.get("ts")
    m = STAMP.fullmatch(stamp) if type(stamp) is str else None
    if not m:
        raise Schema(["ts"])
    try:
        # Validate calendar and UTC range without converting or rounding the stored value.
        datetime.datetime.fromisoformat(m[1] + m[2].replace("Z", "+00:00")).astimezone(datetime.timezone.utc)
    except (ValueError, OverflowError):
        raise Schema(["ts"]) from None
    for key, value in row.items():
        if value is None:
            continue
        if key in TEXT or key in DROP_TEXT:
            if type(value) is not str:
                raise Schema([key])
            value.encode("utf-8", "strict")
        elif key in BOOL or key in DROP_BOOL:
            if type(value) is not bool:
                raise Schema([key])
        elif key == "ms_played":
            if type(value) is not Number or not re.fullmatch(r"-?[0-9]{1,9}", value) or not 0 <= int(value) <= 604800000:
                raise Schema([key])
        elif key == "offline_timestamp":
            if type(value) is not Number or len(value) > 64:
                raise Schema([key])
        else:
            raise Schema([key])


def scalar(value):
    if type(value) is Number:
        return str(value)
    return json.dumps(value, ensure_ascii=False, allow_nan=False)


def render(rows):
    # Profile v1: UTF-8, sorted ASCII keys, compact JSON, LF, no Unicode normalization.
    output = bytearray(b"[")
    for i, row in enumerate(rows):
        if i:
            output.extend(b",")
        fields = (f'"{k}":{scalar(row[k])}' for k in sorted(row.keys() & KEEP))
        output.extend(("{" + ",".join(fields) + "}").encode("utf-8"))
    output.extend(b"]\n")
    if len(output) > MAX_FILE:
        raise Stop("Output would exceed the importer file limit.")
    return bytes(output)


def verify(rows, data):
    # Compare every wire field at every original ordinal, including excluded media.
    check = parse(data)
    if len(rows) != len(check):
        raise Stop("Record verification failed.")
    for before, after in zip(rows, check):
        if after.keys() != before.keys() & KEEP:
            raise Stop("Field verification failed.")
        for key, value in after.items():
            if type(value) is not type(before[key]) or value != before[key]:
                raise Stop("Evidence verification failed.")


def parts(source, extension):
    if extension == ".json":
        yield source.read(MAX_FILE + 1)
        return
    if extension != ".zip":
        raise Stop("Expected an audio JSON file or ZIP.")
    with zipfile.ZipFile(source) as archive:
        # Never extract untrusted names or open non-audio member bodies.
        members = [m for m in archive.infolist() if AUDIO.fullmatch(PurePosixPath(m.filename).name)]
        if not members or len(members) > MAX_FILES:
            raise Stop("Audio member selection or importer file limit requires review.")
        for member in members:
            path = PurePosixPath(member.filename)
            kind = stat.S_IFMT(member.external_attr >> 16)
            if (path.is_absolute() or ".." in path.parts or "\\" in member.filename
                    or member.orig_filename != member.filename or member.flag_bits & 1
                    or kind not in (0, stat.S_IFREG) or member.file_size > MAX_FILE):
                raise Stop("Unsafe, encrypted or oversized ZIP member.")
            with archive.open(member) as stream:
                raw = stream.read(MAX_FILE + 1)
                if len(raw) != member.file_size:
                    raise Stop("ZIP integrity verification failed.")
                yield raw


def fingerprint(stream):
    stream.seek(0)
    digest = hashlib.sha256()
    for block in iter(lambda: stream.read(1 << 20), b""):
        digest.update(block)
    stream.seek(0)
    return digest.digest()


def save(directory, name, data):
    path = directory / name
    with path.open("xb") as f:
        f.write(data)
        f.flush()
        os.fsync(f.fileno())
    written = path.read_bytes()
    if written != data:
        raise Stop("Output verification failed.")
    return written


def transform(source, extension, stage):
    audio = stage / "audio"
    audio.mkdir(mode=0o700)
    identities = {}
    files = []
    total = 0
    for index, raw in enumerate(parts(source, extension), 1):
        if len(raw) > MAX_FILE:
            raise Stop("Input exceeds the importer file limit.")
        rows = parse(raw)
        total += len(rows)
        if total > MAX_ROWS:
            raise Stop("Input exceeds the importer record limit.")
        clean = render(rows)
        original_id = hashlib.sha256(raw).hexdigest()
        output_id = hashlib.sha256(clean).hexdigest()
        if identities.setdefault(output_id, original_id) != original_id:
            raise Stop("Distinct inputs would collapse into one file identity. Review required.")
        name = f"Streaming_History_Audio_{index:04d}.json"
        verify(rows, save(audio, name, clean))
        files.append({"file": name, "input_sha256": original_id, "output_sha256": output_id})
    manifest = {"profile": PROFILE, "files": files}
    save(stage, "manifest.json", (json.dumps(manifest, sort_keys=True, indent=2) + "\n").encode())


def sanitize(path, parent):
    if not path.is_absolute() or not stat.S_ISREG(path.lstat().st_mode):
        raise Stop("Select an absolute regular file path without a symlink.")
    extension = path.suffix.lower()
    if extension not in {".json", ".zip"}:
        raise Stop("Expected an audio JSON file or ZIP.")
    flags = os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK
    with os.fdopen(os.open(path, flags), "rb") as source:
        info = os.fstat(source.fileno())
        if not stat.S_ISREG(info.st_mode):
            raise Stop("Expected a regular file.")
        if extension == ".json" and info.st_size > MAX_FILE:
            raise Stop("Input exceeds the importer file limit.")
        before = fingerprint(source)
        private = Path(tempfile.mkdtemp(prefix="koito-sanitized-", dir=parent))
        try:
            stage = private / ".incomplete"
            stage.mkdir(mode=0o700)
            transform(source, extension, stage)
            if not os.path.samestat(info, path.lstat()) or before != fingerprint(source):
                raise Stop("Source changed during verification.")
            stage.rename(private / "verified")
            return private
        except BaseException:
            shutil.rmtree(private, ignore_errors=True)
            raise


def main():
    try:
        os.umask(0o077)
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        if len(sys.argv) != 1 or not sys.stdin.isatty():
            raise Stop("Run directly in a private terminal without arguments.")
        with warnings.catch_warnings():
            warnings.simplefilter("error", getpass.GetPassWarning)
            entered = getpass.getpass("Absolute ZIP or audio JSON path (hidden, no quotes): ")
        home = Path.home()
        path = home / entered[2:] if entered.startswith("~/") else Path(entered)
        private = sanitize(path, home)
        print(f"Verified private output: ~/{private.name}/verified/")
        return 0
    except Schema as error:
        print("STOP: unfamiliar schema.", *error.keys, file=sys.stderr)
    except Stop as error:
        print("STOP:", error, file=sys.stderr)
    except (Exception, KeyboardInterrupt):
        print("STOP: could not complete private verification.", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
