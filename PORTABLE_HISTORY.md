# Portable listening history v3

Use **Settings → Export → Download portable history v3** to transfer listening history between current Koito JR installations. Sign in on the destination, choose the file, select **Preview restore**, review the counts and select **Restore to** the displayed account. The destination account comes from the session. The request must confirm that account, even if your session changed after you loaded Settings. A file is private listening history. Share it only with a person allowed to see and restore those listens.

Keep a consistent SQLite backup and the previous image digest for instance recovery. Portable history includes the exported listener’s events and the core catalog they reference. It excludes other listeners, account credentials, API keys, sessions, archives, configuration, artwork, Navidrome sync snapshots and unrelated catalog items. Copied artwork references may contain connection credentials or point at local files, so the format omits those references too. Catalog identities in this format include MusicBrainz IDs. Provider-specific catalog matches remain part of the installation’s sync state.

## File format

The UTF-8 file is newline-delimited JSON. The first line is exactly `{"format":"koito-listening-history","version":"3"}`. V2 uses version `"2"` with the same envelope. Each following line is one record. Artist definitions precede album definitions, then track definitions and events. The final record has `kind: "end"`, an integer `events` count and a lower-case `sha256` digest of all preceding records including an LF after each line. The digest detects damaged or incomplete files and provides no authentication. An empty export contains the header and an end record with zero events.

| Record | Fields |
| --- | --- |
| Artist | File-local `ref`, nullable MusicBrainz `mbid` and `aliases`. Alias entries contain `name`, `source` and boolean `primary`, sorted by name. |
| Album | The same fields plus `various_artists` (false when omitted) and `credits` (empty when omitted). Credits contain file-local artist references and boolean `primary`, ordered by artist reference. |
| Track | The same identity and alias fields plus `album` (file-local album reference), `credits` and integer `duration_seconds` (zero when omitted). |
| Event | `origin`, `id`, file-local `track`, `listened_at_unix_second`, exact `client`, `source`, `provenance`, `ingestion`, `replay_namespace`, nullable `external_key` and nullable `measured_ms`, and `recording_evidence` for current exports. V3 adds optional integer `listened_at_nanos`. |

Identifiers and file-local references are decimal strings except `origin`, which is a 32-character generated hexadecimal installation identifier. The event's time combines integer Unix seconds and, when available, a nanosecond offset from 0 through 999,999,999. Missing precision means the event only has a legacy second, and explicit zero records an exact second. Precise instants support UTC years 1–9999. Migration 011 adds the nullable offset without changing legacy event IDs, ownership or values. V2 export refuses any selection containing explicit precision. This includes known zero. V3 restore reads supported v2 files and retains unknown precision. Measured durations retain integer milliseconds. The values `null` and `0` mean absent and known zero, respectively. Catalog duration continues to supply the estimated-time metric. The format carries no source username or local user ID.

Example event from a synthetic file:

```json
{"kind":"event","origin":"2591e503f1164036bee9978b8f12af42","id":"18","track":"3","listened_at_unix_second":1735689600,"listened_at_nanos":123456789,"client":"","source":"spotify","provenance":"import_format","ingestion":"spotify_import","replay_namespace":"spotify:fixture","external_key":"sample-event-18","measured_ms":12345,"recording_evidence":"6dedb6325c7645ddbc86983d5ba82bc7"}
```

## Identity, restore and conflicts

Migration 010 assigns every new native observation a random 128-bit origin and a constant event component of `"1"`. Restored identities keep their original pair. The database now enforces uniqueness for native and restored events alike. Copies of a database retain identities for observations they already share. Independently recorded events in those copies receive independent identities.

Migration 010 materializes implicit 009 identities. If a native identity already collides with a restored identity in the same owner’s history, it preserves the restored identity and rekeys the native row without dropping either event. It also assigns a persistent observation marker to existing rows. Future exports include that marker as `recording_evidence`. It is independent of the current track link and carries no credentials. Copies made after migration keep the evidence on shared rows. Independent migrations of already divergent copies may assign different markers to an older shared identity, so restoring it can require explicit reconciliation.

Schema-009 v2 files can add missing identities, which get new evidence on import. If a file lacks evidence and an identity is already present, restore reports an ambiguous replay and rolls back. Re-export the history from an upgraded installation for future repeat restores. Older schema-009 readers reject the added `recording_evidence` field. A valid checksum proves file integrity only. V2 and v3 readers reject duplicate JSON object members, including case aliases that would otherwise address the same decoded field.

Restore reuses a unique exact catalog match. Alias names and primary flags participate in matching. Alias provenance is audit metadata and remains unchanged on matching destination entries. Conflicting MusicBrainz catalog details and multiple exact matches fail the restore. Restore inserts distinct missing catalog entries without metadata lookups.

A repeated portable identity is recognized only when its immutable evidence, timestamp and precision, client, ingestion, measured duration, and replay metadata match. Replays keep the destination’s current classification and catalog link. A separate observation claiming an existing owner-scoped external key is a conflict. A retry using a valid scoped Spotify occurrence key preserves later catalog and classification corrections when the immutable timestamp, measured duration, client and ingestion facts agree. Legacy keyless submissions still cannot distinguish independent plays with the same owner, track and second from retries. A restore can bring back a deleted event because portable history has no tombstones.

The candidate stages records in SQLite’s disk-backed temporary tables, validates the header, order, references, unique IDs and trailer, then reserves the database writer. A successful preview retains only the account, the verified file digest, and a one-use confirmation token valid for five minutes. A different upload or expired confirmation requires a new preview. Preview performs the same conflict checks and rolls back prospective changes. Restore runs the checks again and commits the entire file or rolls it back. On failure, reported inserts are zero. The rejected or conflict count describes the first blocking record or integrity check. Replay counts on failure reflect the records examined before that point. If the transfer closes before you receive a result, preview the same file again to see what is present.

## Transfer and operation

The session-only endpoint is `/apis/portable-history/v3/`. GET downloads v3. POST accepts v2 and v3. The v2 endpoint remains available for v2 only and returns HTTP 409 if an export would lose precision. POST accepts `application/x-ndjson`, `X-Koito-History-Mode: preview` or `restore`, and `X-Koito-History-Destination` containing the authenticated account ID. Restore additionally requires `X-Koito-History-Preview` from the preview response’s `preview_id`. The destination header is a confirmation, and the session remains the authorization source. The existing `GET /apis/web/v1/export` and startup import workflow retain v1 behavior. V1 can report that portable identities and event metadata are omitted by the old format.

Each export reads catalog and events through one SQLite WAL snapshot. It streams one ordered cursor ordered by timestamp second, fractional offset, track and event ID. Koito finishes writing a private temporary file and releases the snapshot before starting the download. Slow downloads therefore do not pin the SQLite snapshot, and a truncated download fails restore validation. Transfers are limited to one operation at a time per server process, 1 GiB per file, 32 MiB per record and five minutes. Allow temporary disk space and account for any lower reverse-proxy request size or timeout limits.

Preview and restore both hold SQLite’s writer while checking destination conflicts. ListenBrainz submissions that fail with SQLite writer contention return HTTP 503 and `Retry-After: 5`. Koito has no durable ingestion queue. Confirm that a given sender retries before relying on that response.

For a large restore, take a consistent backup, choose a window when scrobbles can be paused at the sender, and record the cutoff and counts. Preview, restore, and verify the result before resuming submission. Reconcile any scrobbles that failed during the interruption. Verify this procedure on isolated hardware first.

Migrations 009 through 011 are forward-only. Migration 012 adds local Spotify scope labels. Portable files retain scoped replay keys but omit account labels and scopes with no events. To roll back, restore the verified compatible backup into a separate location and retain the upgraded database for reconciliation.

## Local verification

The initial Phase 3A benchmark on Arch Linux AMD64 with a Ryzen 7 5800X and 31 GiB RAM used 9,000 tracks and 260,000 events. The approximately 75 MB stream took 1.21 seconds to export and 39.9 seconds to restore. The Go test process peaked at about 69 MiB RSS across the run. One direct SQLite insert completed in 0.81 ms while another export held its read snapshot. These are single-run desktop measurements. They exclude HTTP upload and download, cache accounting, and mixed production traffic. Native ARM64 and the Pi 4 workload remain release gates. Phase 3A.1 also ran an actual 100,000-event desktop restore. A competing ListenBrainz submission returned 503 with Retry-After and wrote no event. Two retries after completion left one event. Automatic Navidrome retry behavior remains unverified.

Regression coverage includes exact nanosecond round trips and re-export across independent installations, explicit zero versus absent precision, and v2 rejection of precision loss. It also checks exact event and core catalog comparisons after independent restore, missing and zero measurements, same-second plays, replay identity collisions, owner mapping, stale account rejection, source correction, snapshot isolation, truncated-file recovery, restart and v1 contract checks.
