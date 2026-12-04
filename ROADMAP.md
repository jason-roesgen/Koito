# Koito JR roadmap

Last updated 1 December 2026

Koito JR is my self-hosted Koito fork for exploring my listening history, mainly from Navidrome. This roadmap records where the project stands, what I’d like to add, and what each idea depends on. Version numbers are tentative. The scope is private listening analytics.

Use this file alongside the code when researching or brainstorming. **Merged** means the code has landed on main. **Implemented** means the feature is ready for review. **Planned** means there’s an idea to build. **Research** means feasibility or permission is still open. Inspiration names describe the idea, and each feature should fit Koito’s own design.

## What’s already in the fork

- Dashboard visibility settings, listening milestones, and listening-by-hour statistics.
- Monthly, yearly, and year-to-date Rewind, plus calendar navigation for track, album, and artist rankings.
- Rankings by plays or estimated listening time for tracks, albums, and artists.
- Play-count and estimated listening-time certifications, including per-track award history and next-award progress. Hall of Fame already shows certified songs and artists and can expand individual songs’ award history. [Hall of Fame](client/HALL_OF_FAME.md)
- Spotify file imports and general Koito JSON history export. The annual recap export and the listening-source work below build on these. [Spotify importer](internal/importer/spotify.go) · [Koito export](internal/export/export.go)

## v0.4.0 — Listening Evolution

| Feature | Status | What it does |
|---|---|---|
| Repeat Sessions | **Merged** in PR #16 | Finds consecutive replays in one run. Comes with an all-time overview, a featured longest run, and searchable, sortable session history. |
| Daily Loops | **Implemented**, ready for PR review | Finds 50 or more plays of one track by one listener in one calendar day, including imported history. Includes an all-time overview and record, searchable and sortable calendar history, and expandable first play, last play, and hourly activity. |

Daily Loops uses the browser timezone or Koito’s forced timezone. Repeat Sessions uses a minimum of 3 consecutive plays. [Listening Evolution](client/LISTENING_EVOLUTION.md)

### Follow-up — Listening Evolution settings

**Planned.** Add a Listening Evolution section with independent minimum play counts and a Restore defaults action. The defaults are 50 plays per calendar day and 3 consecutive plays. Existing dashboard preferences live in the browser. Shared settings that survive container restarts need durable server storage and a write API.

- Store both values in a small, instance-level SQLite settings record on the existing persistent volume. Read defaults when there is no override.
- Require an authenticated account with permission to change instance settings. Use the same session-cookie authentication as account settings. Validate both fields server-side as integers within documented bounds and save or reset them atomically.
- Read the relevant value once per analytics request. Apply it after forming complete days or consecutive runs, against all recorded history. Use the same qualifying set for the overview, record, filtered counts, pagination, and details. Preserve the recorded listens.
- Reload the Listening Evolution results after a successful save or reset. Test restart persistence, independent changes, invalid input, unauthorized writes, restoring defaults, and recalculation of historical results.

## v0.5.0 — Hall of Fame extensions and Koito Wrapped

Koito Wrapped is the next major development focus after v0.4.0. Its feature catalogue and design will be reviewed in a separate specification.

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Monthly certification history | **Planned extension** | My own Hall of Fame idea. Show awards earned in each calendar month for both play-count and listening-time certifications. Use existing threshold-crossing dates and agree on the timezone and how corrected listening history changes past results. |
| Annual statistics and JSON export | **Planned extension** | Reuse Rewind’s annual summaries and rankings where practical. Add a versioned recap export for my separate 2026 Wrapped project. Agree on calendar boundaries, metric definitions, and how to label estimated listening time. Keep personal exports out of Git and use fictional fixtures for development. |
| Interactive annual Wrapped | **Planned in Koito JR** | Inspired by Spotify Wrapped. Use the annual dataset for an original recap with animated, navigable slides, keyboard controls, and reduced-motion support. The separate 2026 Wrapped project can consume the same export. |
| Optional Navidrome background music | **Planned exploration** | Let the listener opt in to slide-related music from their own Navidrome library. Needs reliable track matching, authorized playback, user controls, and slides that work without audio. [Navidrome Subsonic API](https://www.navidrome.org/docs/developers/subsonic-api/) |

Start with the annual JSON contract so the separate Wrapped project can use it independently of the Koito slides. Existing annual summaries already provide ranked tracks, artists and albums, totals, and discovery counts. [Summary engine](internal/summary/summary.go) · [Rewind](client/app/routes/RewindPage.tsx)

## v0.6.0 — Listening Sources

| Feature | Status | What exists and what’s needed |
|---|---|---|
| Better Spotify Extended Streaming History imports | **Planned extension** | The importer reads Extended Streaming History, accepts `trackdone` rows, and labels them `spotify`. Review supported event types, stable track IDs, timestamp semantics, and repeat imports before expanding coverage. |
| Actual listening duration | **Planned extension** | The Spotify importer reads `ms_played` but passes whole seconds into track metadata. The listen row has no measured-duration field. Store measured time per event when available, retain its precision through export, and distinguish it from catalog-duration estimates. Older data may require reimporting to recover the original values. |
| Source identification and filtering | **Planned extension** | Listens already store a `client` string and general JSON exports can include it. Define what counts as the listening source, handle missing and legacy values, and add filters that use that definition consistently. |
| Improved duplicate detection | **Planned extension** | SQLite currently ignores a second listen with the same track and Unix second. Define replay-safe imports and cross-source overlap rules while keeping legitimate repeats. Prefer stable source event IDs where available. |
| Automatic Spotify scrobbling for a friend | **Research** | Check whether a user-authorized scrobbler or relay can send real plays through Koito’s existing ListenBrainz-compatible endpoint. Spotify has a Recently Played endpoint, and its developer policy restricts transfers and derived listening analytics. Confirm permission for the exact use case, API access, and consent before choosing an integration. [Spotify Recently Played](https://developer.spotify.com/documentation/web-api/reference/get-recently-played) · [Spotify Developer Policy](https://developer.spotify.com/policy) |

[Spotify importer](internal/importer/spotify.go) · [Listen storage](internal/db/sqlite/listen.go) · [SQLite schema](db/migrations_sqlite/001_initial_schema.sql)

## v0.7.0 — Extended Listening Evolution

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Historical chart positions | **Planned extension** | Inspired by Billboard chart histories, using personal Koito rankings. Existing calendar charts show one period at a time. Add position over time, peak rank, and time on chart. Decide the period, ranking metric, ties, and how imports or corrections affect history. |
| Editable listening notes | **Planned** | Inspired by Spotify Notes. Add personal notes to individual Repeat Sessions, Daily Loops, and Obsession Periods, with editing and deletion. The existing `MediaItemNote` component displays notes. Persisting user-authored notes and keeping their links valid after history changes are new work. [Current note component](client/app/components/MediaItemNote.tsx) |
| Multi-day listening obsessions | **Planned** | Find sustained listening to a track across multiple days, including non-consecutive plays. Define the listening window, intensity threshold, and how to group overlapping periods before attaching notes. |

## v0.8.0 — Achievements and Notifications

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Telegram certification notifications | **Planned** | Send optional alerts for newly earned awards. Needs server-side credentials, persistent delivery tracking to prevent repeated alerts, and a way to handle historical imports without sending a backlog. Scrobble ingestion should succeed independently of notification delivery. |
| Personal listening records | **Planned** | Inspired by stats.fm. Highlight personal bests such as biggest listening day or longest repeat session. Reuse existing metrics where possible and define timezone, ties, and how history corrections affect a record. |
| Global progress toward upcoming certifications | **Planned extension** | Track pages already show the next award. Add a cross-track view of approaching milestones, with separate play-count and listening-time modes and clear progress ordering. |

## v0.9.0 — Advanced Listening Intelligence

The features below are **planned**. Calendar rankings, recent history, and Rewind provide some of the underlying queries.

| Feature | Inspiration or direction | Main dependency |
|---|---|---|
| Artist momentum | Last.fm Artist Velocity | Compare recent artist listening with a prior baseline and account for sparse histories. |
| Listening Time Machine | Revisit a past period and its standout listens | Reuse calendar ranges and decide which events to surface. |
| Forgotten favorites | Surface former favorites that have fallen out of rotation | Define prior listening strength and time since last play. |
| On This Day | Revisit this local calendar date in previous years | Handle calendar boundaries and leap days. |
| Period comparisons | Compare listening across two chosen periods | Define comparable windows and show whether totals or per-day rates are being compared. |
| Discovery versus repeat listening | Show first-time and returning listens | Define first-seen across imported history and choose which entities to count. |
| Artist loyalty | Show sustained listening to an artist over time | Define consistency and how collaborations and artist aliases count. |

## Future backlog

| Feature | Status and dependencies |
|---|---|
| Genre and release-decade statistics | **Planned.** Inspired by stats.fm. Choose metadata sources, account for missing tags, and define original release dates versus reissues. |
| Album collages | **Planned.** Inspired by Last.fm Album Quilt. Reuse rankings and artwork, with a layout that handles missing covers. |
| Library coverage statistics | **Planned.** Use a Navidrome library inventory as the denominator and match it to recorded listens. |
| Rediscovery and discovery playlists | **Planned.** Inspired by ListenBrainz. Agree on what gets recommended, using listening history for rediscovery and a suitable catalog signal for discovery. |
| Navidrome playlist generation | **Planned.** Build on Navidrome’s playlist support. Match Koito tracks to library IDs and use authorized playlist creation. [Navidrome Subsonic API](https://www.navidrome.org/docs/developers/subsonic-api/) |
| Private hosted beta for Gardevoir | **Planned.** Give Gardevoir a separate Koito JR container and database, with authenticated remote browser access over a private connection or trusted HTTPS. This deployment can proceed independently of shared-instance multi-user support and automatic Spotify integration. |
| Optional live Spotify integration | **Research.** Any integration depends on the exact use case, user consent, API access, and current Spotify policy. This is a broader idea than the scrobbling investigation. [Spotify Developer Policy](https://developer.spotify.com/policy) |
| Potential hosted multi-user support | **Research.** User accounts and listen ownership already exist. Hosting private analytics for multiple users needs end-to-end data isolation across queries, caches, exports, and access controls. |
