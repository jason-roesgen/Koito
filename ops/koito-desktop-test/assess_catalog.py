"""Owner-only structural assessment of an already verified desktop fork. No writes or server."""
from collections import Counter, defaultdict
from contextlib import contextmanager, ExitStack
import json
import os
from pathlib import Path
import re
import resource
import sys

sys.path.insert(0, str(Path(__file__).resolve().parent))
import reconcile as c
import restore_rehearsal as restore
from reconcile import d, i, p, r, require

BANDS = ("None", "<0.01%", "0.01–<0.1%", "0.1–<1%", "1–<5%", "5–<10%", "10–<25%", "25–<50%", ">=50%")
THRESHOLDS = (1, 10, 100, 500, 1000, 2500, 5000)
FEATURE = re.compile(r"\b(?:ft|feat|featuring)\b\.?")
VERSION = re.compile(r"\b(?:remix|mix|edit|version|live|remaster(?:ed)?|acoustic|instrumental|demo|radio|mono|stereo|extended|sped up|slowed|cover|karaoke|rerecorded|re-recorded)\b")


def band(n, total):
    require(0 <= n <= total and total > 0)
    return BANDS[0 if not n else 1 + sum(n*10000 >= k*total for k in THRESHOLDS)]


def private(path):
    info = p.directory(path).stat()
    require(info.st_uid == os.getuid() and not info.st_mode & 0o077)
    return path


def select_fork(root):
    parent = private(root/"rehearsal")
    forks = [path for path in parent.glob("restore-*") if not path.is_symlink() and path.is_dir()]
    require(forks)
    path = forks[0] if len(forks) == 1 else p.prompt("Successful restore fork directory")
    require(path in forks)
    return private(path)


@contextmanager
def inputs(home, bundle):
    root = private(home/c.WORK)
    fork = select_fork(root)
    control = private(private(root/"control")/"migrated")
    src = private(private(private(bundle)/"committed")/"data")/"koito.db"
    receipt = d.metadata(fork/"verified.json")
    binding = d.metadata(control/"verified.json")
    index = json.loads(r.read_file(bundle/p.INDEX, 128*1024))
    require(index["format"] == "desktop-recovery-v1" and
            receipt["source"] == binding["source"] == index["source"] == d.SOURCE and
            receipt["restore_source"] == restore.RESTORE_SOURCE)
    files = index["files"]
    require(receipt["stream"] == files[p.STREAM] and receipt["control"] == binding["sha256"])
    paths = {src: files["committed/data/koito.db"], bundle/p.STREAM: receipt["stream"],
             fork/"koito.db": receipt["combined"], control/"koito.db": binding["sha256"],
             fork/"overlaps.json": receipt["ledger"]}
    before = {path: d.regular(path) for path in paths}
    require(all(i.checksum(path) == digest for path, digest in paths.items()))
    ledger = json.loads(r.read_file(fork/"overlaps.json", 64 << 20))
    require(ledger["format"] == "koito-overlap-review-v1" and ledger["policy"] == "unfiltered-review-only"
            and ledger["control"] == receipt["control"] and ledger["stream"] == receipt["stream"])
    with ExitStack() as stack:
        source, prior, combined = [stack.enter_context(p.immutable(path)) for path in
                                   (src, control/"koito.db", fork/"koito.db")]
        for db in (source, prior, combined):
            db.execute("PRAGMA temp_store=MEMORY")
            require(db.execute("PRAGMA query_only").fetchone()[0] == 1)
            require(db.execute("SELECT count(*) FROM users").fetchone()[0] == 1)
        for schema, path in (("prior", control/"koito.db"), ("incoming", src)):
            combined.execute(f"ATTACH DATABASE ? AS {schema}", (path.as_uri()+"?mode=ro&immutable=1",))
        yield source, prior, combined, ledger["pairs"]
    require(all(d.regular(path) == original for path, original in before.items()))


def compact(value):
    return " ".join(re.findall(r"[^\W_]+", c.norm(value)))


def leads(item, field):
    values = item.get("primary "+field) or item.get(field, ())
    return {key for value in values if (key := compact(FEATURE.split(value, 1)[0]))}


def featured(item):
    return any(FEATURE.search(text) for field in ("artist", "title") for text in item.get(field, ()))


def credit_tokens(item):
    # Descriptive screen only. A delimiter may also be part of a band's name.
    return {compact(part) for name in item.get("artist", ())
            for part in re.split(r"\s*(?:,|&|;|\s+x\s+)\s*", name) if compact(part)}


def versions(item):
    values = set(item.get("version", ()))
    for field in ("title", "album"):
        values.update(s for s in item.get(field, ()) if VERSION.search(s))
    return {compact(s) for s in values if compact(s)}


def extra_candidates(source, prior):
    # Supplemental search for punctuation and featured-credit changes that the
    # original stem+credit screen might have missed. Never split arbitrary names on '&'.
    def keys(item):
        return ((title, artist) for title in leads(item, "title") for artist in leads(item, "artist"))
    index = defaultdict(set)
    for track, item in prior.items():
        for key in keys(item):
            index[key].add(track)
    return {track: {other for key in keys(item) for other in index.get(key, ())}
            for track, item in source.items()}


def relation(a, b):
    def share(key):
        return bool(a.get(key, set()) & b.get(key, set()))
    def conflict(key):
        return a.get(key) and b.get(key) and not share(key)
    if any(conflict(k) or len(a.get(k, ())) > 1 or len(b.get(k, ())) > 1 for k in ("mbid", "uri")):
        return "conflicting"
    if conflict("isrc") or conflict("credit"):
        return "conflicting"
    if versions(a) != versions(b):
        return "version"
    other_release = conflict("release") or conflict("album")
    names = leads(a, "title") & leads(b, "title")
    artists = leads(a, "artist") & leads(b, "artist")
    if (share("mbid") or share("uri")) and names and artists:
        return "strong_release" if other_release else "strong"
    if not names:
        return "ambiguous"
    if other_release and artists:
        return "release"
    if (featured(a) or featured(b)) and artists and any(
            a.get(k) != b.get(k) for k in ("title", "artist", "primary artist")):
        return "featured"
    if len(credit_tokens(a)) > 1 and credit_tokens(a) == credit_tokens(b) and a.get("artist") != b.get("artist"):
        return "credit"
    if not artists:
        return "ambiguous"
    if share("isrc"):
        return "isrc"
    if share("album") or share("release"):
        return "metadata" if a.get("artist") == b.get("artist") else "credit"
    return "ambiguous"


CLASSES = {
    "reuse_risk": "Reuse with contrary identifier, version or release evidence",
    "reuse_weak": "Reuse with limited or competing evidence",
    "reuse_strong": "Reuse with corroborating recording identifier",
    "none": "Separate with no candidate",
    "multiple": "Separate with competing candidates",
    "contested": "Separate with one candidate shared by several incoming identities",
    "conflicting": "Separate with conflicting identifier evidence",
    "version": "Distinct edition, mix or version signals",
    "strong_release": "Strong recording evidence across releases",
    "strong": "Strong recording evidence without release conflict",
    "release": "Similar recording labels across possible releases",
    "featured": "Featured-credit formatting candidate",
    "credit": "Other credit-set or formatting difference",
    "isrc": "ISRC plus descriptive support only",
    "metadata": "Probable descriptive-only difference",
    "ambiguous": "Other ambiguous identity",
}


def classify(item, prior, candidates, local, contested=False):
    if local in prior:
        evidence = relation(item, prior[local])
        if evidence in {"conflicting", "version", "strong_release", "release"}:
            return "reuse_risk"
        return "reuse_strong" if evidence == "strong" and candidates == {local} and not contested else "reuse_weak"
    if len(candidates) != 1:
        return "multiple" if candidates else "none"
    if contested:
        return "contested"
    return relation(item, prior[next(iter(candidates))])


def alias_splits(db, kind):
    names = set()
    added = defaultdict(set)
    for entity, name, old in db.execute(f"""SELECT a.{kind}_id,a.alias,b.id FROM main.{kind}_aliases a
            LEFT JOIN prior.{kind}s b ON b.id=a.{kind}_id"""):
        if (key := c.norm(name)):
            (names if old is not None else added[entity]).add(key)
    return {key for key, aliases in added.items() if aliases & names}


def weights(db):
    return dict(db.execute("SELECT track_id,count(*) FROM listens GROUP BY track_id"))


def weighted(label, selected, counts):
    selected = set(selected)
    require(selected <= counts.keys())
    return f"{label} · {band(len(selected),len(counts))} / {band(sum(counts[t] for t in selected),sum(counts.values()))}"


def mapping_for(db, total):
    replays = db.execute("""SELECT count(*) FROM incoming.listens a WHERE EXISTS
         (SELECT 1 FROM prior.listens b WHERE b.user_id=(SELECT id FROM prior.users)
          AND a.portable_origin=b.portable_origin AND a.portable_event=b.portable_event)""").fetchone()[0]
    return restore.check_events(db, total, replays)


def combined_screens(db, combined):
    # Include within-source splits which a transfer-only comparison cannot see.
    artist_names = defaultdict(set)
    album_names = defaultdict(set)
    titles = defaultdict(set)
    for kind, names in (("artist", artist_names), ("release", album_names), ("track", titles)):
        for key, alias in db.execute(f"SELECT {kind}_id,alias FROM {kind}_aliases WHERE is_primary"):
            if c.norm(alias):
                names[key].add(c.norm(alias))
    signatures, by_artist, by_album = defaultdict(set), defaultdict(set), defaultdict(set)
    for track, release, artist, primary in db.execute("""SELECT t.id,t.release_id,a.artist_id,a.is_primary
            FROM tracks t JOIN artist_tracks a ON t.id=a.track_id"""):
        if track not in combined:
            continue
        for name in artist_names[artist]:
            by_artist[name, artist].add(track)
            if primary:
                for album in album_names[release]:
                    by_album[(album, name), release].add(track)
                    for title in titles[track]:
                        signatures[title, name, album].add(track)

    def split_entities(index):
        ids = defaultdict(set)
        for key, entity in index:
            ids[key].add(entity)
        return {track for (key, entity), group in index.items() if len(ids[key]) > 1 for track in group}

    same = {track for group in signatures.values() if len(group) > 1 for track in group}
    return [weighted("Repeated primary title, artist and album under distinct tracks", same, combined),
            weighted("Shared primary artist name under distinct credited identities", split_entities(by_artist), combined),
            weighted("Shared primary album and track artist under distinct releases", split_entities(by_album), combined)]


def catalog_report(src, prior, db, mapping, counts):
    original = c.catalog(src)
    incoming = {k: original[k] for k in mapping}
    old = c.catalog(prior)
    _, matches = c.compare_catalog(incoming, old)
    extras = extra_candidates(incoming, old)
    demand = Counter(other for k in mapping for other in matches[k] | extras[k])
    core_id = {k for k, mbid in src.execute("SELECT id,musicbrainz_id FROM tracks") if mbid}
    existing = weights(prior)
    combined = weights(db)
    artists = alias_splits(db, "artist")
    releases = alias_splits(db, "release")
    credits = defaultdict(set)
    for track, artist in db.execute("SELECT track_id,artist_id FROM artist_tracks"):
        credits[track].add(artist)
    albums = dict(db.execute("SELECT id,release_id FROM tracks"))
    metadata = {k for k, in db.execute("SELECT DISTINCT track_id FROM navidrome_track_metadata")}
    unknown = {k for k, in db.execute("SELECT id FROM tracks WHERE duration<=0")}
    classes, flags = defaultdict(set), defaultdict(set)
    affected = set()
    for track, local in mapping.items():
        choices = matches[track] | extras[track]
        contested = any(demand[other] > 1 for other in choices)
        result = classify(incoming[track], old, choices, local, contested)
        classes[result].add(track)
        if local in old:
            if track not in core_id or matches[track] != {local}:
                flags["Original uncertain reuse"].add(track)
        elif matches[track]:
            flags["Original potential recording fragmentation"].add(track)
        if extras[track] - matches[track]:
            flags["Supplemental title and credit candidates"].add(track)
        if local not in old and choices & existing.keys():
            flags["Separate with prior listening evidence"].add(track)
            if result in {"strong", "metadata", "isrc", "credit", "featured"}:
                other, = choices
                affected.update((local, other))
                flags["Focused split review"].add(track)
                if credits[local] != credits[other]:
                    flags["Focused split with different credited identities"].add(track)
                if albums[local] != albums[other]:
                    flags["Focused split across local release identities"].add(track)
                if local not in metadata and other in metadata:
                    flags["Focused split with metadata on prior track only"].add(track)
        if credits[local] & artists:
            flags["New credited artist sharing a prior alias"].add(track)
        if albums[local] in releases:
            flags["New album sharing a prior alias"].add(track)
        if local in unknown:
            flags["Missing positive catalog length"].add(track)
        if local not in metadata:
            flags["No linked Navidrome metadata"].add(track)
    require(sum(len(x) for x in classes.values()) == len(counts))
    lines = ["Exclusive incoming classes · recording share / event share"]
    lines.extend(weighted(name, classes[key], counts) for key, name in CLASSES.items())
    lines.append("Independent screens · recording share / event share · do not add")
    for label in ("Original potential recording fragmentation", "Original uncertain reuse",
                  "Supplemental title and credit candidates", "Separate with prior listening evidence",
                  "Focused split review", "Focused split with different credited identities",
                  "Focused split across local release identities", "Focused split with metadata on prior track only",
                  "New credited artist sharing a prior alias", "New album sharing a prior alias",
                  "Missing positive catalog length", "No linked Navidrome metadata"):
        lines.append(weighted(label, flags[label], counts))
    lines.append("Combined scope · played recording share / event share")
    lines.append(weighted("Either side of a focused split", affected, combined))
    lines.extend(combined_screens(db, combined))
    return lines, incoming, old


def lookup(db, key):
    row = db.execute("""SELECT * FROM listens WHERE user_id=(SELECT id FROM users)
        AND portable_origin=? AND portable_event=?""", key).fetchone()
    require(row is not None)
    return row


def pair_flags(a, b, same, evidence, plausible):
    flags = {"Catalog-supported pair" if plausible else "Time-only pair"}
    if same:
        flags.add("Same restored track identity")
    if evidence in {"strong", "strong_release"}:
        flags.add("Shared recording identifier")
    if evidence in {"version", "conflicting", "release", "strong_release"}:
        flags.add("Version, release or identifier concern")
    if b["source"] == "unknown":
        flags.add("Unclassified destination")
    if b["source"] == "navidrome":
        flags.add("Navidrome-classified destination")
    if b["ingestion"] == "listenbrainz":
        flags.add("ListenBrainz ingestion evidence")
    temporal = set()
    for x, left in c.points(a):
        for y, right in c.points(b):
            if left == right == "start":
                continue
            edge = abs(x-y) > c.WINDOW
            if edge:
                earlier, role = (a, left) if x < y else (b, right)
                if abs(x-y) >= c.WINDOW+c.NS or role == "offline" or earlier["listened_at_nanos"] is not None:
                    continue
                temporal.add("Unknown precision edge")
            if "offline" in (left, right):
                temporal.add("Offline evidence")
                for event, point in ((a, left), (b, right)):
                    if point == "offline" and json.loads(event["spotify_timestamp_evidence"]).get("offline") is False:
                        temporal.add("Offline instant with online marker")
            if "start" in (left, right):
                temporal.add("Derived start hypothesis")
            if left == right == "export" and not edge:
                temporal.add("Direct exported evidence")
                if x == y and None not in (a["listened_at_nanos"], b["listened_at_nanos"]):
                    temporal.add("Exact known precision")
                elif x == y:
                    temporal.add("Shared second with unknown precision")
                else:
                    temporal.add("Nearby distinct exported instants")
    require(temporal)
    if "Direct exported evidence" not in temporal:
        temporal.add("Indirect or boundary timing only")
    if plausible:
        flags.add("Catalog candidate with direct timing" if "Direct exported evidence" in temporal
                  else "Catalog candidate with indirect or boundary timing only")
        if same:
            flags.add("Catalog candidate on reused track")
        if b["source"] == "unknown":
            flags.add("Catalog candidate with unclassified destination")
    return flags | temporal


def overlap_report(src, prior, pairs, mapping, counts, incoming, old):
    flags, tracks = defaultdict(set), {}
    lefts, rights = defaultdict(set), defaultdict(set)
    for pair in pairs:
        left, right = tuple(pair["incoming"]), tuple(pair["destination"])
        require(left != right and right not in lefts[left])
        a, b = lookup(src, left), lookup(prior, right)
        require(pair["scope"] == a["replay_namespace"])
        plausible = "candidate" in pair["reasons"]
        require(plausible != ("time_only" in pair["reasons"]))
        tracks[left] = track = a["track_id"]
        other = b["track_id"]
        kind = relation(incoming[track], old[other])
        for label in pair_flags(a, b, mapping[track] == other, kind, plausible):
            flags[label].add(left)
        lefts[left].add(right)
        rights[right].add(left)
    for left, targets in lefts.items():
        if len(targets) > 1 or any(len(rights[key]) > 1 for key in targets):
            flags["Competing ledger pairings"].add(left)
    flags["Any ledger entry"] = set(tracks)
    total = sum(counts.values())
    lines = ["Ledger screens · affected incoming recordings / participating incoming events · do not add"]
    for label in ("Any ledger entry", "Catalog-supported pair", "Time-only pair",
                  "Same restored track identity", "Shared recording identifier",
                  "Version, release or identifier concern", "Direct exported evidence", "Exact known precision",
                  "Shared second with unknown precision", "Nearby distinct exported instants",
                  "Indirect or boundary timing only", "Offline evidence", "Offline instant with online marker",
                  "Derived start hypothesis", "Unknown precision edge", "Competing ledger pairings",
                  "Catalog candidate with direct timing", "Catalog candidate with indirect or boundary timing only",
                  "Catalog candidate on reused track", "Catalog candidate with unclassified destination",
                  "Navidrome-classified destination", "Unclassified destination", "ListenBrainz ingestion evidence"):
        selected = flags[label]
        lines.append(f"{label} · {band(len({tracks[k] for k in selected}),len(counts))} / {band(len(selected),total)}")
    return lines


def assess(home, bundle):
    with inputs(home, bundle) as (src, prior, db, pairs):
        counts = weights(src)
        mapping = mapping_for(db, sum(counts.values()))
        require(counts.keys() == mapping.keys())
        lines, incoming, old = catalog_report(src, prior, db, mapping, counts)
        lines.extend(overlap_report(src, prior, pairs, mapping, counts, incoming, old))
    return lines


def main():
    try:
        resource.setrlimit(resource.RLIMIT_CORE, (0, 0))
        require(sys.stdin.isatty() and sys.stdout.isatty())
        bundle = p.prompt("Verified recovery bundle directory")
        print("Checking the retained fork, evidence and catalog offline…")
        lines = assess(Path.home(), bundle)
        print(*lines, sep="\n")
        print("Verified · read-only screens complete. No decisions applied.")
    except (Exception, KeyboardInterrupt):
        print("STOP · Check the private bundle, verified fork and control. No decisions applied.", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
