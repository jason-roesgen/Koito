# Spotify Extended Streaming History preview

Open **Settings → Listening Sources → Preview Spotify history**. Select one or more Extended Streaming History JSON files, choose a policy and select **Analyze files**. The manager validates the complete upload, reports analysis progress and can cancel the request. It performs no imports. The startup Spotify importer retains its existing rules and behavior.

Spotify’s [Extended Streaming History documentation](https://support.spotify.com/cg-en/article/understanding-your-data/) describes the timestamp as the end of playback, measured playback in milliseconds, and a track URI as a recording identifier. The preview retains the instant at the precision available in the file, up to nine fractional digits, and normalizes offsets to UTC. It requires offsets within ±23:59 and a normalized UTC year from 1 through 9999. Exact precision is used for scoped replay candidates. Broader overlap checks use the stored second. It retains title, artist, album, recording URI, measured milliseconds, start and end reasons and the skip flag during analysis. Missing and zero measurements remain distinct. The report's earliest and latest dates cover detected valid timestamps, including excluded records.

## Eligibility

| Policy | Counts |
|---|---|
| Completed tracks only | Valid music rows marked `trackdone`, regardless of the skip flag or missing or zero measured time. This preserves the completion rule used by the legacy importer. |
| Minimum listening duration | Valid music rows with a known positive measurement at or above the specified integer millisecond threshold. A skipped track can count if it meets the threshold. The UI accepts whole seconds. |
| All positive-duration music plays | Valid music rows with a positive measured duration, including skips. |

A music row needs a track and artist name. A missing album is allowed and makes a confident catalog match harder. Podcast and audiobook markers and unsupported media URI types exclude the row. Missing recording URIs are allowed and flagged for identity review. Non-integer, negative or implausibly large measurements are rejected for that row. The upper bound is seven days per observation. Reported listening time sums eligible measured milliseconds before replay analysis. Coverage counts a known zero as measured. The preview analyzes the uploaded range independently of any startup import date rules.

## Replay and catalog decisions

Create a **Spotify account scope** with a local label, or select an existing one. Use the same scope for all files from one Spotify account. An owner-scoped random identifier persists in SQLite (migration 012). The label is for the signed-in user and is neither a login nor proof of provider identity. Scope identifiers contain no credentials. A portable restore recovers scopes referenced by restored events under generic labels. The complete instance backup preserves user-entered labels and empty scopes.

Replay analysis distinguishes three concepts:

| Concept | Meaning |
| --- | --- |
| Candidate match | A hash of a Spotify recording URI and exact UTC instant, looked up only in the selected owner's account scope. A URI identifies a recording. Several plays of it can share an instant. |
| Occurrence identity | The proposed scoped namespace is `spotify:account:v1:<scope-id>`. Each eventual stored occurrence has a separate opaque token, with the key layout `<candidate-hash>:<occurrence-token>:<evidence-hash>`. Preview allocates no event identities. |
| Playback evidence | The existing fingerprint includes the recording identity, UTC instant, nullable measured milliseconds, start/end reasons and nullable skip flag. Missing or changed evidence sends a candidate to review. Filenames, array order and labels carry no occurrence identity. |

A unique uploaded candidate can be recognized only when exactly one stored occurrence in its scope has agreeing immutable evidence, including precision, measured duration and Spotify import ingestion. Mutable source classification and catalog corrections do not affect that check. Multiple possible occurrences, including identical copies across overlapping files, require review. The largest multiplicity of each identical evidence set within one file contributes to the candidate count. Excess copies are shown separately as *repeated across files*, an overlap estimate. Different evidence for the same candidate remains visible for review without claiming a play count. Missing recording URIs also require review. Legacy Spotify imports and reserved `spotify:extended:v1` keys lack account attribution. They are possible matches at the stored second, including when playback evidence or the catalog track differs. An exact older replay key also flags a possible match if the stored row conflicts. They do not prove a replay in an explicitly selected account.

Catalog matching compares exact trimmed aliases for track, artist and album, including version text such as Live or Remix. It flags competing editions, changing labels for one URI and multiple URIs that resolve to the same local track. An exact label match provides candidate evidence only. There are no provider lookups, catalog writes or measured-duration substitutions for catalog duration.

Potential overlap uses the stored track and second for the signed-in owner. An event recorded by another or unknown ingestion method stays visible even if a user changes its classification to Spotify. ListenBrainz alone cannot identify its provider. Overlap detection does not search nearby seconds or resolved alternative versions. The report partitions eligible observations into estimated new, recognized replays, needs review, and excess copies across files. Review signals can overlap.

## Limits and privacy

The session-only API is `POST /apis/spotify-history/preview?account=<scope-id>&policy=completed|minimum|positive`, with `minimum_ms` for the minimum policy, `X-Koito-Spotify-Preview: 1` and file parts named `history`. `GET /apis/spotify-history/accounts` lists scopes and `POST` to that path creates one using a JSON label and the same preview header. Both use the signed-in owner's session and same-origin protections. The response streams NDJSON progress records followed by one terminal aggregate report or a sanitized error. An interrupted or unterminated stream fails in the UI. After Cancel, keyboard focus returns to Analyze files. An upload is limited to 16 files, 256 MiB total, 600,000 rows, 128 KiB per record and four minutes. One preview can run at a time per process. Analysis counts eligible rows examined after upload and validation.

The server reads JSON incrementally. It discards unrelated fields such as IP, location and device information and does not save uploaded files. SQLite temporary tables stage only fields needed for comparisons and are rolled back; the underlying connection is closed after use. The response contains aggregate counts and dates, with no raw listening rows, labels, filenames or account data. The demo operates only on fictional scopes and files and never forwards uploads. The real browser cancellation regression is documented in [the demo guide](client/DEMO.md).

## Phase 3B.2 prerequisites

Before enabling writes, bind confirmation to the owner, exact files, eligibility policy and selected account scope. Provide review for ambiguous recordings and occurrences. Verify atomic or replay-safe persistence with cancellation. Preserve stable portable identities, immutable replay keys, measured milliseconds and original timestamp precision. Revalidate previews at commit and keep cross-source observations separate unless the owner explicitly reconciles them. Verify recovery through portable export and restore. Native ARM64 and representative mixed Pi 4 workloads remain release gates. Production Spotify history imports require separate approval.
