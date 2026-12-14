# Portable listening history v2

Use **Settings → Export → Download portable history v2** to transfer your listening history between Koito JR installations that support schema 009. Sign in on the destination, choose the file, select **Preview restore**, review the counts and select **Restore to** the displayed account. The destination account comes from the session. The request must confirm that account, even if your session changed after you loaded Settings. A file is private listening history. Share it only with a person allowed to see and restore those listens.

Keep a consistent SQLite backup and the previous image digest for instance recovery. Portable v2 includes the exported listener’s events and the core catalog they reference. It excludes other listeners, account credentials, API keys, sessions, archives, configuration, artwork, Navidrome sync snapshots and unrelated catalog items. Copied artwork references may contain connection credentials or point at local files, so v2 omits those references too. Catalog identities in this format include MusicBrainz IDs. Provider-specific catalog matches remain part of the installation’s sync state.

## File format

The UTF-8 file is newline-delimited JSON. The first line is exactly `{"format":"koito-listening-history","version":"2"}`. Each following line is one record. Artist definitions precede album definitions, then track definitions and events. The final record has `kind: "end"`, an integer `events` count and a lower-case `sha256` digest of all preceding records including an LF after each line. The digest detects damaged or incomplete files and provides no authentication. An empty export contains the header and an end record with zero events.

| Record | Fields |
| --- | --- |
| Artist | File-local `ref`, nullable MusicBrainz `mbid` and `aliases`. Alias entries contain `name`, `source` and boolean `primary`, sorted by name. |
| Album | The same fields plus `various_artists` (false when omitted) and `credits` (empty when omitted). Credits contain file-local artist references and boolean `primary`, ordered by artist reference. |
| Track | The same identity and alias fields plus `album` (file-local album reference), `credits` and integer `duration_seconds` (zero when omitted). |
| Event | `origin`, `id`, file-local `track`, `listened_at_unix_second`, exact `client`, `source`, `provenance`, `ingestion`, `replay_namespace`, nullable `external_key` and nullable `measured_ms`. |

Identifiers and file-local references are decimal strings except `origin`, which is a 32-character generated hexadecimal installation identifier. Timestamps are integer Unix seconds, the precision Koito currently stores. Measured durations retain integer milliseconds. The values `null` and `0` mean absent and known zero, respectively. Catalog duration continues to supply the estimated-time metric. The format carries no source username or local user ID.

Example event from a synthetic file:

```json
{"kind":"event","origin":"2591e503f1164036bee9978b8f12af42","id":"18","track":"3","listened_at_unix_second":1735689600,"client":"","source":"spotify","provenance":"import_format","ingestion":"spotify_import","replay_namespace":"spotify:fixture","external_key":"sample-event-18","measured_ms":12345}
```

## Identity, restore and conflicts

Migration 009 assigns each new installation identity independently. A locally originated event exports as its installation identifier plus the non-reused local event ID. Restored events retain this pair when exported again, regardless of their new local IDs. Restore scopes portable identity and provider replay keys to the destination owner. Physical copies of one database retain the same installation identity. Treat copies as replicas or backups of that origin. If copies diverge, conflicting immutable event data is reported when portable IDs collide.

Restore reuses a unique exact catalog match, including compatible duration and credited relationships. A known MusicBrainz ID with different core details is a conflict. Ambiguous exact matches are a conflict too. Restore adds distinct missing catalog entries without enriching over the network or editing trusted destination metadata. The same source file can contain independent events for the same track and second. Every event carries its own portable identity, so their insertion bypasses the older keyless matching rule.

A repeated portable identity with different timestamp, client, ingestion, measured duration or replay evidence is a conflict. A separate event that claims an existing owner-scoped external key is also a conflict. Replays keep the destination’s current source, provenance and catalog link. Those fields can change through classification or catalog correction after import. Classification cannot alter the event’s portable or replay identity. Without portable identity or a provider key, v2 does not attempt to match observations already inserted through v1 or plain scrobbling. A restore can bring back an event deleted since the export. Portable history does not track deleted-event tombstones.

The candidate stages records in SQLite’s disk-backed temporary tables, validates the header, order, references, unique IDs and trailer, then reserves the database writer. Preview performs the same conflict checks and rolls back prospective changes. Restore runs the checks again and commits the entire file or rolls it back. On failure, reported inserts are zero. The rejected or conflict count describes the first blocking record or integrity check. Replay counts on failure reflect the records examined before that point. If the transfer closes before you receive a result, preview the same file again to see what is present.

## Transfer and operation

The session-only endpoint is `/apis/portable-history/v2/`. GET downloads the v2 file. POST accepts `application/x-ndjson`, `X-Koito-History-Mode: preview` or `restore`, and `X-Koito-History-Destination` containing the authenticated account ID. The destination header is a confirmation, and the session remains the authorization source. The existing `GET /apis/web/v1/export` and startup import workflow retain v1 behavior. Restored v2 events can add v1 warnings for identity and metadata omitted by the old format.

Each export reads catalog and events through one SQLite WAL snapshot. It streams one ordered cursor using the storage order of timestamp, track and event ID. Koito finishes writing a private temporary file and releases the snapshot before starting the download. Slow downloads therefore do not pin the SQLite snapshot, and a truncated download fails restore validation. Transfers are limited to one operation at a time per server process, 1 GiB per file, 32 MiB per record and five minutes. Allow temporary disk space and account for any lower reverse-proxy request size or timeout limits.

Large restores hold SQLite’s single writer while validating destination conflicts and applying the file. Measure that impact on isolated hardware before scheduling a production restore. Migration 009 is forward-only because older schemas lack portable identities. Roll back by restoring the verified compatible backup into a separate location and retain the upgraded database for reconciliation.

## Local verification

A disposable Arch Linux AMD64 benchmark with a Ryzen 7 5800X and 31 GiB RAM used 9,000 tracks and 260,000 events. The approximately 75 MB stream took 1.21 seconds to export and 39.9 seconds to restore. The Go test process peaked at about 69 MiB RSS across the run. One direct SQLite insert completed in 0.81 ms while another export held its read snapshot. These are single-run desktop measurements. They exclude HTTP upload and download, cache accounting, and mixed production traffic. Native ARM64 and the Pi 4 workload remain release gates.

Regression coverage includes exact event and core catalog comparisons after independent restore, missing and zero measurements, same-second plays, replay identity collisions, owner mapping, stale account rejection, source correction, snapshot isolation, truncated-file recovery, restart and v1 contract checks.
