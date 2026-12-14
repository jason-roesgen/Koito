# Spotify Extended Streaming History preview

Open **Settings → Listening Sources → Preview Spotify history**. Select one or more Extended Streaming History JSON files, choose a policy and select **Analyze files**. The manager validates the complete upload, reports analysis progress and can cancel the request. It performs no imports. The startup Spotify importer retains its existing rules and behavior.

Spotify’s [Extended Streaming History documentation](https://support.spotify.com/cg-en/article/understanding-your-data/) describes the timestamp as the end of playback, measured playback in milliseconds, and a track URI as a recording identifier. The preview retains the instant at the precision available in the file, up to nine fractional digits, and normalizes offsets to UTC. It uses the integer second only for comparing with Koito's stored history. It retains title, artist, album, recording URI, measured milliseconds, start and end reasons and the skip flag during analysis. Missing and zero measurements remain distinct. The report's earliest and latest dates cover detected valid timestamps, including excluded records.

## Eligibility

| Policy | Counts |
|---|---|
| Completed tracks only | Valid music rows marked `trackdone`, regardless of the skip flag or missing or zero measured time. This preserves the completion rule used by the legacy importer. |
| Minimum listening duration | Valid music rows with a known positive measurement at or above the specified integer millisecond threshold. A skipped track can count if it meets the threshold. The UI accepts whole seconds. |
| All positive-duration music plays | Valid music rows with a positive measured duration, including skips. |

A music row needs a track and artist name. A missing album is allowed and makes a confident catalog match harder. Podcast and audiobook markers and unsupported media URI types exclude the row. Missing recording URIs are allowed and flagged for identity review. Non-integer, negative or implausibly large measurements are rejected for that row. The upper bound is seven days per observation. Reported listening time sums eligible measured milliseconds before replay analysis. Coverage counts a known zero as measured. The preview analyzes the uploaded range independently of any startup import date rules.

## Replay and catalog decisions

The preview fingerprints the recording URI, original timestamp instant, nullable measured milliseconds, start reason, end reason and nullable skip flag. If no URI exists, it uses the trimmed track, artist and album tuple and flags weaker identity. Files, file ordering and array position carry no identity. Owner scoping comes from the authenticated Koito session. The preview does not infer a Spotify account from the file or prove that multiple files belong to one Spotify account.

For each fingerprint, the largest occurrence count within one file is the candidate count. Excess copies across files appear as repeated observations. Identical evidence remains reviewable even when file overlap looks likely, because there is no unique Spotify observation identifier. Existing keys in the reserved `spotify:extended:v1` namespace can recognize one candidate when the owner, ingestion method, stored second and measurement also agree. Other indistinguishable occurrences stay in review. Older `spotify_import` rows use legacy identity. When they share the matched recording, stored second and nullable duration, they are flagged as possible legacy matches. Distinct fingerprints in one stored second are counted independently. Nearby timestamps and other candidate recordings are outside the overlap comparison.

Catalog matching uses exact trimmed track and artist labels against existing aliases plus the album alias. It preserves version text, such as Live or Remix. With one complete match, the report shows a unique catalog match. Multiple populated matches, potential matches on another edition, and inconsistent labels for the same Spotify recording in the upload are flagged for review. An exact tuple is a candidate, since the current catalog has no verified Spotify recording mapping. The preview performs no network metadata lookup and never uses measured playback as catalog duration.

Cross-source overlap detection checks existing listens for the authenticated owner at the same matched recording and stored second. It flags non-Spotify history, including unclassified scrobbles. The report retains all observations and neither deletes nor merges them. Estimated new, recognized replays and needs review partition the candidate count after excess repeated observations are shown separately. Legacy, overlap and evidence flags can overlap within the review count.

## Limits and privacy

The session-only API is `POST /apis/spotify-history/preview?policy=completed|minimum|positive`, with `minimum_ms` for the minimum policy, `X-Koito-Spotify-Preview: 1` and file parts named `history`. Cross-origin request protection applies. The response streams NDJSON progress records followed by an aggregate report or a sanitized error. An upload is limited to 16 files, 256 MiB total, 600,000 rows, 128 KiB per record and four minutes. One preview can run at a time per process. Analysis counts eligible rows examined after upload and validation.

The server reads JSON incrementally. It discards unrelated fields such as IP, location and device information and does not save uploaded files. SQLite temporary tables stage only fields needed for comparisons and are rolled back; the underlying connection is closed after use. The response contains aggregate counts and dates, with no raw listening rows, labels, filenames or account data. The demo operates only on fictional files and never forwards uploads.

## Phase 3B.2 prerequisites

Before enabling writes, design an owner-bound confirmation over the exact files and policy, reviewable resolution for ambiguous recordings and event occurrences, explicit Spotify account scope, and atomic or demonstrably replay-safe persistence with cancellation. Preserve stable portable identities, immutable replay keys, measured milliseconds and original timestamp precision. Revalidate previews at commit and keep cross-source observations separate unless the owner explicitly reconciles them. Verify recovery through portable export and restore. Native ARM64 and representative mixed Pi 4 workloads remain release gates. Production Spotify history imports require separate approval.
