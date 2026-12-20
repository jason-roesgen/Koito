# Koito Wrapped

Last updated 20 December 2026 · Phase 6.2A Wrapped Premiere Lock.

Koito JR v0.5.0 · Target 31 December 2026

I want a musical year-in-review that feels like an experience and shows me what made each year different. Spotify Wrapped inspired the pacing and interaction. Koito uses its own visual identity and the listening history already in the instance. Wrapped has its own route, and Rewind remains available for regular period summaries.

## What works today

- The versioned annual JSON report, download and presentation at `/wrapped` cover annual totals, top-five music rankings, monthly and weekly charts, year bookends, Repeat Sessions, Daily Loops, monthly certification events and fastest first awards by tier. The top five songs get their own countdown, with details and monthly distributions for each song.
- Musical Identity explains annual listening habits and has an exportable listener card. Listening Rhythm compares favorite music across four local times of day and shows annual activity and records. Listening Patterns covers Obsession Periods, distinct days, emerging favorites and songs to revisit.
- Each chapter has its own composition and palette. Open **Presentation** to hide the application chrome and press Escape or use the exit button to return. Navigate with buttons, chapter dots, arrow keys or a horizontal swipe. Reduced-motion mode skips counter and slide animations.
- The synthetic demo feeds fictional, dated listening history into the same presentation and labels its JSON as synthetic. Koito’s Rewind, Hall of Fame and Listening Evolution views remain separate.

## Annual premiere lock

Enable the optional lock in Koito’s server environment and restart. Existing installs default to a disabled lock. The three settings are server configuration and need no database migration.

```dotenv
KOITO_WRAPPED_PREMIERE_LOCK=true
KOITO_WRAPPED_PREMIERE_TZ=Europe/Berlin
KOITO_WRAPPED_PREMIERE_AT=12-31T00:00
```

The timezone is required when the lock is enabled. Use an explicit IANA timezone or `UTC`. The optional schedule repeats each year in `MM-DDTHH:mm` format and defaults to `12-31T00:00`. The 2026 schedule opens as December 30 turns into December 31 in that timezone. A custom time in a forward clock gap advances to the first valid local time. A repeated wall time uses its later occurrence.

The server decides the premiere year and availability using its own clock and the configured premiere timezone. The Wrapped presentation, Studio and Playground show a countdown based on that server time. The status endpoint is `GET /apis/web/v1/wrapped/premiere` and contains only timing and access status. Locked live reports, preview, archive and report endpoints return HTTP 423 without report data. The rule covers legacy and all personal source selections, including combined and all-recorded. Studio hides locked editions from listings. Older reports remain available with locked Time Machine years and their exclusive catalog entries omitted from served reports. The stored snapshots retain their original contents. Wrapped soundtrack endpoints are temporarily unavailable while locked unless the administrator explicitly opens early. A soundtrack request identifies a track and carries no recap year.

The early-open action requires a signed-in administrator and a second confirmation with a spoiler warning. It grants access to the confirming browser session for that year. Restarting clears the grant, and it does not carry into a new premiere year. This protects against accidental spoilers through Wrapped. General analytics and scrobbling remain available. A downloaded or already-open recap, direct filesystem or database access, and normal listening-history views are outside the lock.

The premiere only determines when a recap can be opened or generated. The annual interval and selected reporting timezone still determine what appears in the report. A December 31 edition captures the year through its own generation cutoff. A full-year edition generated after the reporting year ends has a separate identity and snapshot. Use only synthetic Wrapped data in development, TEST, STAGING and acceptance checks. Leave the real 2026 recap ungenerated and unopened until the premiere.

## Feature catalogue

### Annual statistics

- **Implemented locally:** Recorded plays, active days, estimated listening time, unique counts, average listening per calendar day, busiest day and month, longest estimated listening day, longest streak, hourly activity, annual heatmap and a year-over-year comparison.
- **Planned:** Standalone all-time personal records and comparisons across user-selected periods.

### Favorite music

- **Implemented locally:** Top five songs, artists and albums by plays or estimated listening time. Songs count down individually from #5 to #1 (or from the lowest available rank), then appear together. The reveals use cover art and individually selected facts.
- **Planned:** Individual artist reveals, artwork collages, artist and album detail distributions, and album completion. Separate albums, EPs and singles when release data supports it.
- **Implemented locally:** Album Score uses listening frequency, track coverage and distribution of plays across tracks. Album pages show all-time scores and Wrapped shows the annual top five. [Methodology](#album-score)
- **Inspiration:** Spotify Wrapped, stats.fm, Last.fm Album Quilt and ListenBrainz.

### Listening Evolution

- **Implemented locally:** Longest and top five Repeat Sessions, highest daily play count and top five Daily Loops. The JSON includes thresholds, first and last plays, and hourly counts for qualifying daily highlights.
- **Implemented locally in Wrapped:** Multi-day Obsession Periods, most obsessive month, and songs played on the most distinct days. Replay concentration and first recorded versus repeat shares appear in Musical Identity.
- **Planned:** A standalone Obsession Periods view and session-specific personal notes.

### Historical charts and personal stories

- **Implemented locally:** Personal monthly and Monday-start weekly top-ten charts for songs and artists, monthly number ones, longest consecutive reign, peak positions, top climbs and leader changes. The chart race has play/pause, a timeline scrubber, and manual period controls.
- **Implemented locally:** Each featured song gets a story grounded in award events, repeat runs, single-day records, chart results, first recorded plays or the monthly distribution. Story selection is deterministic and tries to assign distinct categories across the countdown before repeating an angle. Song details show monthly plays and estimated listening time, both types of certified awards earned during the recap, and replay and chart records.
- **Planned:** Longer-term chart history beyond one Wrapped year and a dedicated historical chart view.
- **Inspiration:** Spotify Wrapped 2026 and Billboard.

### Hall of Fame and certifications

- **Implemented locally:** Calendar-based Hall of Fame history and an animated Wrapped timeline with annual Gold, Platinum and Diamond totals, Gold Rush, first award and highest Diamond earned. Both surfaces support Plays and Listening time.
- **Implemented locally:** Fastest first-tier upgrades, most decorated artists, next-award progress and Road to first Diamond. Wrapped adds metallic song and achievement cards with contextual soundtrack and PNG export.
- **Planned:** A dedicated story for newly recorded favorites that also earned awards.

### Musical memories and Time Machine

- **Implemented locally:** First and last recorded songs, first recorded encounters with the top songs and artists, and the most-played or most-listened-to songs and artists first recorded during the recap year.
- **Implemented locally:** The Time Machine browses every year with recorded plays and shows its defining song, artist and album. Musical Memories groups recurring favorites, songs still in rotation, forgotten favorites and rediscoveries. Past You compares the previous calendar year using shared top-five favorites and changes in activity and listening breadth.
- **Planned:** On This Day and long-term artist loyalty.
- **Inspiration:** Spotify Time Machine, Last.fm and our own listening-history ideas.

### Musical identity

- **Implemented locally:** Evidence-based Explorer, Loyalist, On Repeat, Night Listener and Wide Rotation labels, with a dominant label when any qualify. Also includes concentration and effective diversity, daypart favorites, emerging favorites and rediscovery suggestions.
- **Implemented locally:** Musical Profile supplies annual metadata stories. Wrapped includes top genres, genre evolution, favorite moods, decades and release age, tempo, and a Musical World with selectable regions. The Musical Identity card chapter shows leading tags when coverage supports them.
- **Planned:** Multi-year comparisons and comparisons by listening source when coverage supports them.
- **Optional later:** A local language model could help word stories. The deterministic analytics calculate all statistics, and the recap works without AI.

### Interactive collectibles

- **Implemented locally:** Top-five artist cards count up from the lowest available rank. Each has artwork, personal rank, and annual plays and estimated listening on the front. Flip it for lifetime totals, first recorded play, biggest year, peak month, favorite song and certification counts as of recap cutoff. The stack supports swipe, keyboard and buttons. Reduced-motion mode switches faces immediately.
- **Planned:** Additional song and achievement collectibles and a saved archive of collections. Artist faces already support individual and collection export.
- **Inspiration:** Spotify Wrapped 2026 artist cards.

### Interactive presentation

- **Implemented locally:** Responsive guided and immersive presentation, dynamic chapters, animated counters, artwork arrivals, staggered ranking reveals, swipe and keyboard navigation, and reduced motion.
- **Planned:** Artwork collages, richer chart animation and optional automatic progression.
- **Implemented locally:** Optional Navidrome soundtrack with contextual tracks, playback controls and short fades. Users press Play before any audio is requested. Adjacent chapters with the same recording keep the current playback position.

### Export and archival

- **In the first slice:** Versioned annual JSON download for the separate 2026 Wrapped project.
- **Implemented locally:** Studio and the presentation export images at 1080 × 1920, 1920 × 1080, or 1080 × 1080. The ZIP includes each available chapter, the identity card, both faces of every available artist and achievement collectible, plus both annual summaries. Song reveal images are included as chapters. Missing artwork gets a fallback, and long labels wrap or end with an ellipsis.
- The ZIP keeps the generated PNGs in browser memory until the download is ready. Allow extra time for full collections on slower devices.
- **Implemented locally:** Wrapped Studio and private editions, including explicit regeneration, comparison, archive JSON and annual JSON. [Archive format](#wrapped-studio-and-archives)

## Validation and release checks

- The full Go suite, frontend tests, typecheck and production builds passed locally. Chromium verified the three identity chapters at 320, 390, 768 and 1440 px, including reduced motion and synthetic soundtrack switching.
- An earlier 34-image ZIP passed in fresh Chromium sessions, but one resize-and-soundtrack test timed out while rendering. ZIP exports previously fetched and decoded the same artwork for several scenes. The current exporter reuses up to 16 decoded assets while rendering one image at a time. On desktop Chromium, the latest 2026 synthetic edition passed the resize-and-soundtrack scenario at 390 px with 59 valid portrait PNGs in 3.9 seconds, in a 65,857,231-byte ZIP. The earlier timeout’s precise cause and performance on slower devices remain unverified.
- A later AMD64 integration run used Navidrome 0.64.2 and confirmed live playback and chapter transitions without modifying play counts or listening history. Wrapped with Album Score took about 1.10 s warm for a 2024 recap from 260,000 recorded listens. Native ARM64 smoke, Pi 4 latency and memory, and seeking with other transcoding options still need validation. [Integration evidence and methods](docs/src/content/docs/guides/release-candidate-testing.md)

## Optional Navidrome soundtrack

Set `KOITO_WRAPPED_SOUNDTRACK=true` to opt in on a Koito instance that already has `KOITO_SUBSONIC_URL` and `KOITO_SUBSONIC_PARAMS` configured. A signed-in Koito session is required for both the soundtrack status and stream endpoints, even if the recap is public. Guests and instances without this setting can use the full recap and exports silently.

The browser requests a Koito track ID. The server resolves it against the configured Navidrome library using an exact recording MusicBrainz ID when present. Otherwise it requires a unique title, artist and album match with known durations within two seconds. Ambiguous results, missing metadata and incomplete candidate lists remain silent. A Spotify import can play only when Koito identifies a corresponding Navidrome recording. A same-origin audio proxy keeps credentials server-side, refuses upstream redirects and requests MP3 audio. The server streams up to eight soundtracks at once. Each stream ends after 30 minutes, or after two minutes without the browser accepting audio. Actual formats and seeking depend on Navidrome's transcoding configuration and browser support.

Koito only sends `search3` and `stream`. Navidrome documents that streaming does not count as a play. Wrapped sends neither playback reports nor scrobbles. The localhost demo independently produces short original tones, including an unavailable recording for exercising error handling. Production Navidrome interoperability still needs verification on a disposable instance. [Navidrome playback and scrobbling documentation](https://navidrome.org/docs/developers/subsonic-api/#play-counts-and-scrobbling)

## Annual contract and architecture

The [versioning policy](VERSIONING.md#methodologies-and-roadmap-compatibility) defines statistical revisions and the provenance saved Wrapped editions will need.

`GET /apis/web/v1/wrapped?year=2026&tz=Europe/Berlin&rank_by=plays` returns schema version **1**. The year defaults to the current year in the selected timezone, and a forced server timezone takes precedence. The supported ranking metrics are `plays` and `time`. The endpoint shares the existing web analytics login gate and sends `Cache-Control: no-store`. The same report feeds the slides and JSON download.

| Metric or field | Definition |
|---|---|
| Annual window | Local 1 January inclusive to the next local 1 January exclusive. Current-year results include recorded seconds through `as_of`. December is part of the window. |
| Completion and coverage | `calendar_year_complete` says whether the calendar window has ended. `history_coverage` is `unknown` because Koito cannot infer whether older history is complete. |
| Plays and active days | Stored listens in the window and distinct local calendar dates with at least one listen. Existing instance visibility rules apply. |
| Estimated listening | Sum of positive catalog track durations, once per recorded play. `plays_with_known_duration` shows coverage. Missing durations contribute zero and are omitted from time rankings. |
| Unique counts and rankings | Distinct Koito track, release and credited artist IDs. Each credited artist gets the full play in artist rankings. Total plays count the event once. Tied ranks sort by entity ID for a stable top five. |
| Album Score | Optional `album_scores` contains `eligible_albums` and up to five `top` entries with Koito album IDs, names, artwork and score components. It uses the same annual window regardless of `rank_by`. The field is omitted if no albums can be scored. [Methodology](#album-score) |
| Listening Evolution | The recap detects runs using only listens inside its annual window. A run crossing New Year can appear as separate pieces if each qualifies for three consecutive plays. Daily Loops require 50 plays of one track on the same local date by one listener. Both use the standalone detection rules within that window. |
| Certification events | Count every threshold crossing in its local calendar month for each metric and tier, including upgrades. Fastest awards rank one result per track and tier if its first crossing of that tier occurred in the selected year. Speed starts at the first stored listen, including earlier years. Ties use track ID. Time awards use current catalog duration, so later metadata or history corrections can change historical results. |
| Achievement stories | Each `certifications.plays` and `certifications.time` entry can include an optional `achievements` summary. It has its own methodology and revision, and leaves legacy monthly totals and fastest first-tier lists intact. [Definitions](#certification-analytics) |
| Historical charts | `historical_charts` contains monthly and weekly top-ten frames for songs and artists and deduplicated name and artwork catalogs keyed by ID. Period dates are local, with an exclusive end date. Weekly frames start on Monday and clip at the selected year boundaries. Current-year charts stop at the current period and flag it as partial, including its standings through `as_of`. Both rankings use the selected metric, break ties by lower entity ID, and credit every artist on a track. |
| Chart highlights | Peaks retain the earliest best rank for published and featured entities. Climbs compare the full ranks of the same entity in consecutive periods and keep up to five improvements that land in the top ten. Leader changes compare adjacent periods with leaders. An empty period breaks a reign and has no number one. The earliest equal-length reign wins. |
| Bookends | `bookends.first` and `bookends.last` identify the first and last stored plays inside the annual window. The lower track ID breaks timestamp ties. Both are null for an empty year. Look up their titles and covers in `historical_charts.track_catalog`. |
| Song details | `song_details` is keyed by featured track ID. It includes 12 local-month counts and catalog-duration estimates, the first-ever recorded play timestamp where available, and annual award summaries with crossing dates. Biggest days count one track per listener per local day. Longest consecutive runs use the existing gap and interruption rules with a minimum of two plays and clip at the year bounds. Both can be below the standalone Daily Loops and Repeat Sessions thresholds. Tied records use the earliest date or start time. |
| Time Machine | `memories.years` includes each non-empty local calendar year observed through `as_of`, even when browsing an older recap. Its three defining entries use the selected ranking metric and standard lower-ID tie break. The current year is partial. An entry can be null when the selected metric lacks eligible data. Resolve referenced IDs through the three `memories` catalogs. |
| First recorded encounters | `favorite_tracks` and `favorite_artists` attach earliest recorded timestamps to the selected year's top five. `first_recorded_tracks` and `first_recorded_artists` rank the entries whose first recorded play is in that year. Artist dates include any credited track. Incomplete history can make the earliest stored play later than the actual first listen. |
| Favorites over time | Each category publishes up to five songs through `lifetime_end_exclusive`, the earlier of next Jan 1 and one second past `as_of`. **Evergreens** have at least five plays in each of at least three years and sort by qualifying years, then total plays. **In rotation** requires plays both before and during the recap year and at least three in the trailing 90 local dates. **Forgotten** requires at least ten plays before the recap year, no plays during it, and at least 365 calendar days since the last play. These two categories rank by their qualifying play counts. **Rediscovered** requires at least three plays in the recap year and a return in it after at least 180 calendar days without a recorded play. Rank by the longest qualifying gap then annual plays. Ties use lower track ID, and equal gaps use the earliest return. |
| Past You | `memories.comparison` compares the immediately prior calendar year. For incomplete recaps, compare the same number of completed local dates from each January 1 and exclude the current day. The prior window can include different dates in a leap year. Each side gives totals plus the top five songs and artists in that window. Shared favorites are the intersections in selected-year rank order. The comparison is null if the prior window has no recorded plays. |
| Artist cards | `memories.artist_cards` follows the annual artist ranking and joins `top_artists` for artwork and annual totals. Lifetime statistics end at the selected recap cutoff, even if the timeline contains later data. Started dates and totals include all credited songs. Lifetime peak month, peak year and favorite track use the selected metric, with earliest-period and lower-track-ID tie breaks. Each metric’s certification counts group distinct credited songs by their current tier at cutoff. The visuals reflect these personal results. |
| Discovery and repeat | `musical_identity.first_plays` counts one first-ever stored listen per track when it falls in the recap window. `repeat_plays` counts every other play. Both shares use all annual plays as their denominator. Earlier imports may change the result. |
| Loyalty and diversity | Returning artist share is the fraction of artist credits for artists first heard before the recap year. A collaboration gives a credit to every credited artist. Leading artist and top-five song concentration use play rankings and divide by all annual events. Effective diversity, calculated separately for songs and artists, is the square of the sum of play counts divided by the sum of their squares. This measures the size of an equally played set with the same concentration. |
| Identity labels | At least 30 annual plays are required. The first qualifying rule in this order supplies the dominant label, and later qualifiers supply additional characteristics. **Explorer** requires at least 30% first recorded plays. **Loyalist** requires at least 35% credited to the leading artist. **On Repeat** requires at least 15% of plays in qualifying Repeat Sessions. **Night Listener** requires at least 35% at night. **Wide Rotation** requires at least 18 effective songs and 6 effective artists. The report includes the measured value, threshold and units for each qualifier. |
| Dayparts | Morning spans 05:00–11:59, afternoon 12:00–16:59, evening 17:00–21:59 and night 22:00–04:59 in the recap timezone. Totals and hourly counts use recorded start times. Repeated DST hours combine into the same clock-hour bucket. Favorite songs and artists use the selected ranking metric with lower-ID ties. |
| Activity and records | The daily series spans Jan 1 through the earlier of the current local date and Dec 31. Zero-play dates count in the average and break streaks. The current date contributes its activity through `as_of`. Day and month records rank by plays, with a separate estimated-time day record. Ties use the earliest date or month. Missing records are null. |
| Obsession Periods | For each track, find maximal runs of local dates with at least two recorded plays every day. Qualifying runs last at least three dates and include at least nine plays. Other tracks can play in between. The analysis uses the same instance-wide history as the annual totals, clipped to the recap window. The report counts every period and lists up to five by most plays, most days, earliest start, then track ID. The most obsessive month has the most qualifying song-days, counting different songs on the same day separately and splitting cross-month periods at the boundary. The earlier month wins ties. |
| Distinct days and suggestions | Songs rank by most distinct local play dates, then most annual plays and lower ID. Emerging favorites compare the last 90 completed local dates of the recap with the preceding 90. A song needs at least five recent plays and at least twice its prior count. Rank by gain, recent plays, then lower ID. The list is empty when fewer than 180 days have completed. Revisit suggestions reuse the existing Forgotten list from Musical Memories. Lists publish up to five tracks each. |
| Sources and artwork | `dataset` distinguishes recorded from synthetic history. Artwork paths are Koito references. A consumer of the JSON resolves relative artwork against its Koito instance or supplies its own assets. |

The [annual contract](internal/db/wrapped.go) and [SQLite reader](internal/db/sqlite/wrapped.go) use one read transaction. Totals, chart buckets, bookends and identity activity share the annual scan. Identity adds occupied track/day and track/daypart buckets, and reuses the repeat-session observer and the existing shared historical pass for first recorded encounters. The archive, memories, artist cards and annual award crossings also use that pass, ordered by track with the existing track/timestamp index. Identity loads names and artwork for the published results in batches. The report includes `musical_identity.track_catalog` and `artist_catalog` so clients can resolve those IDs. Slides use the returned report. Large archives can increase request time and memory use, and Pi 4 performance remains to be measured. The additive JSON fields retain schema version 1 and require no database migration.

## Certification analytics

Methodology `certification_analytics`, revision **1**, uses the [existing award rules](internal/db/certifications.go). The monthly Hall of Fame window begins at local midnight on the first day and ends at the next month or the current recorded second, whichever comes first. Wrapped uses the same calendar convention for the selected year. Awards and progress in historical reports use only plays before that window’s exclusive cutoff. Estimated listening time uses positive stored catalog duration per play.

| Story | Definition |
|---|---|
| Annual totals and held awards | Each reached threshold contributes one event to its assigned tier. A 2× Diamond crossing adds one Diamond event. Play-count steps award one tier even when thresholds coincide. A listen can cross multiple estimated-time thresholds. Plays and time are separate summaries. Held awards count each previously certified track once under its last award before the window. |
| Gold Rush and first award | Gold Rush is the month with the most new crossings across all three tiers within one metric. The earlier month wins ties. First award uses the earliest timestamp, then lower track ID and threshold. |
| Fastest upgrades | Measure first Gold to first Platinum and first Platinum to first Diamond, even when the starting award predates the selected window. The destination must occur within it. Ties use lower track ID. Same-listen upgrades can take zero seconds. The original first-tier speed still measures from the first recorded play. |
| Highest Diamond | The Hall of Fame ranks up to five tracks by their highest Diamond multiplier newly earned in the window. Wrapped highlights the leader. Ties favor the earliest crossing, then lower track ID. |
| Most decorated artists | Rank by distinct songs with new awards, then number of new crossing events and lower artist ID. A collaboration credits each artist once for the song and its qualifying events. Global totals count each crossing once. Artist totals can therefore exceed global totals when added together. |
| Progress | Rank the five closest tracks by accumulated plays or estimated seconds divided by the relevant cumulative target, with ties by lower track ID. Road to Diamond tracks the first Diamond only. The upcoming list uses the next eligible award, including repeat tiers. Zero-credit tracks are excluded from the respective metric. |
| Timeline and exports | Hall of Fame paginates all crossings newest first, with lower track ID and threshold for same-second ties. Wrapped keeps three chronological examples per month plus full counts. Each available story card face exports individually and in the collection ZIP. |

Wrapped shares the existing ordered history scan for these calculations. The separate Hall of Fame History endpoint streams recorded listens through the selected month before loading artwork in batches. The directory keeps its existing indexed all-time queries. Imports, deletions, duration edits and changes to artist credits can update earlier results. No additional database schema is required. Performance on a production-sized Pi 4 database remains unverified.

## Album Score

Methodology `album_score`, revision **1**, reports engagement with a verified album edition on a 0–100 scale. Existing plays, estimated listening time and album ranks keep their original meanings.

| Component | Weight | Calculation |
|---|---:|---|
| Frequency | 35% | Recorded plays divided by three times the edition track count, capped at 1. |
| Coverage | 40% | Distinct edition tracks played divided by the edition track count. |
| Balance | 25% | Effective tracks divided by the edition track count. Effective tracks is total plays squared divided by the sum of squared per-track play counts. It reaches the edition size when every track has the same play count. |

Add the weighted components and round the score to the nearest tenth. For example, a four-track edition with three plays per track scores 100. The same 12 plays concentrated on one track score 51.3. Equal annual scores sort by more recorded plays, then lower Koito album ID.

Eligibility requires at least one play and a complete tracklist from the active Navidrome metadata source. The edition includes tracks with no recorded plays. Every played Koito track for that album must map to a distinct member of the same edition. Conflicting edition links, editions shared across Koito album IDs and incomplete or ambiguous tracklists leave the album unscored. Unknown track duration still receives play credit. A valid single-track edition can receive a score.

`GET /apis/web/v1/album/{id}/score` returns the all-time score through the request time under the standard web login gate. An existing unscored album returns JSON `null`. A scored response includes `methodology`, `revision`, `score`, `plays`, `edition_tracks`, `played_tracks`, and the three components as fractions from 0 to 1. Wrapped reuses its annual play counts and reads local metadata in the same SQLite transaction. No new database migration or live Navidrome call is required. Corrections to recorded listens or synchronized edition metadata can change live scores. Future saved recaps should preserve the results, revision and metadata snapshot that produced them.

The permanent album page also supports personal listening sources through the session-only `/apis/web/v1/analytics/album/{id}/score` endpoint. Source selection changes the plays used by the revision 1 formula. The verified edition and its track count remain shared catalog metadata. The endpoint returns the canonical source list and a nullable score. Live Wrapped and saved editions retain their existing scope and calculations.

## Musical Profile

Open `/musical-profile` for Genres, Moods, Release decades and Tempo. The profile endpoint accepts `range=all`, `range=year&year=2026`, `range=month&month=2026-02` or `range=custom&from=2026-02-01&to=2026-02-28`. Calendar filters use the selected or server-enforced timezone. Custom end dates include that local date. Current periods stop at the report cutoff.

| Metric | Definition |
|---|---|
| Coverage | Each selected listen falls into one of four states per dimension. Usable metadata contributes to distributions. Unknown means no link in the active source snapshot. Missing means an enriched track has no usable field or linked edition. Placeholder-only genre or mood values are uninformative. A usable tag alongside a placeholder still counts as covered. Each percentage uses all selected plays or their known catalog-duration estimates as the denominator. |
| Genres and moods | Deduplicate tags after case and whitespace normalization while preserving different genre names and qualifiers. Each listen contributes one unit split equally among usable tags for play shares. Estimated seconds are split the same way for time shares. Shares use covered listening. Full-credit ranking gives every usable tag the complete play or duration and leaves percentages fractional. |
| Trends and favorites | Monthly trends show a category’s share of covered listening in that local month. The most recent 120 calendar months are available in the selected period. Months without covered listening show no share. Dayparts reuse the Wrapped boundaries of 05:00, 12:00, 17:00 and 22:00 local time. Category rankings show up to 40 results, plus a qualifying category selected from a daypart. Drill-downs use full plays or estimated durations within the selected category. Artist rankings credit every artist on a collaboration. |
| Release decade and age | Prefer original release year, then edition release year. Decade groups use that year. Age is the local listen year minus the release year. A play predating the known year still counts toward the decade and is excluded from the age average. Averages are weighted by plays or estimated seconds according to the selected metric. |
| Tempo and diversity | Tempo uses valid stored BPM values in the ranges under 80, 80–99, 100–119, 120–139, 140–159 and 160+. Average BPM uses known values weighted by the selected metric. Effective genre and mood diversity is the inverse Simpson count from fractional shares. An evenly split two-category history gives an effective count of two. |

The permanent page supports personal listening sources through the session-only `/apis/web/v1/analytics/musical-profile` endpoint. Its local Navidrome metadata snapshot applies to matched recordings played through any source. The global duration preference leaves its play and catalog-estimate weights unchanged. A combined profile weights the union of matching events. The legacy path and the annual calculator keep their instance-wide scope.

The annual JSON remains schema version 1 and adds optional `musical_profile`. Wrapped omits a dimension’s story unless at least five plays have usable metadata and those listens account for at least 20% of the selected metric. Musical World uses the qualifying regions. Interactive chapters select a representative track from each category for the optional soundtrack. PNGs use the selected category and the collection ZIP includes every available metadata chapter with its initial selection. The synthetic demo supplies fictional tags and includes missing and placeholder cases.

Musical Profile reads the active metadata snapshot in one SQLite read transaction and scans the selected listens. Wrapped feeds the same calculator from its existing annual scan. Coverage can change after metadata is refreshed because historical listens are described using the latest saved tags. This feature adds no migration beyond the existing metadata tables. Desktop tests measured 395 ms for a direct SQLite benchmark of 250,000 listens and a median of 755 ms for the complete HTTP genre drill-down on 260,000 listens. The live Navidrome tag coverage and test protocol are documented. ARM64 performance remains unverified. [Release candidate testing](docs/src/content/docs/guides/release-candidate-testing.md)

## Navidrome metadata foundation

Enable `KOITO_NAVIDROME_METADATA=true` alongside `KOITO_SUBSONIC_URL` and `KOITO_SUBSONIC_PARAMS` on the Koito server. Use a Navidrome account limited to the intended music libraries. Optionally set `KOITO_NAVIDROME_METADATA_FOLDER` to a Navidrome music folder ID. In **Settings → Metadata**, a Koito administrator can preview a sync and apply those reviewed results within ten minutes. Previews live in memory, one at a time per process. Changes to Koito’s track identities invalidate the preview. A successful preview scans the full visible library, while Apply uses the reviewed data and updates only changed or removed rows. Failed refreshes preserve the last applied snapshot.

The importer reads `search3` song and album pages of up to 250 records. It stops on empty pages and rejects duplicate IDs, malformed responses and inventories that exceed its limits. The scan is limited to 90 seconds, 50,000 tracks and 50,000 albums, with a 4 MiB response cap per page and 64 MiB across the inventory. Use a stable library during a preview. Offset paging cannot guarantee a point-in-time view if Navidrome reindexes concurrently. The source fingerprint uses the configured base URL, account name if supplied, and folder ID. For username-less credentials, changing the account at the same URL and folder reuses the source scope.

Recording matching prefers a unique compatible MusicBrainz recording ID. Otherwise it requires exact title, sole credited artist and album after case and whitespace normalization, plus a known duration within two seconds. Explicit version qualifiers and conflicting release or recording IDs can prevent a match. Existing external links require corroborating identity on refresh. Newly supplied ISRCs are recorded, and ISRC disagreement can block link reuse. Koito has no preexisting ISRC column to support a first match by ISRC alone. Duplicate claims are quarantined as ambiguous, and no Koito tracks are merged. Album metadata uses compatible linked editions and tracklists from the full song inventory, grouped by Navidrome album ID and ordered by disc and track position. A verified list agrees in length with Navidrome’s declared count for that visible edition. The count is not proof of a complete commercial release.

Coverage reports library outcomes and usable field coverage across the entire Koito catalog, weighted by its recorded plays and by estimated listening seconds. The time denominator uses Koito's stored positive durations. Missing duration contributes zero estimated seconds. Missing-field totals among matched tracks and examples of unmatched and ambiguous records are also available. Placeholder tags such as “unknown”, “other” and “uncategorized” are marked generic. A track counts as covered when it has a usable tag alongside a placeholder. Dates retain the year, month or day precision supplied by Navidrome. Missing or invalid values stay missing.

Migration 003 adds three SQLite tables for source/report observations, album editions and track metadata links. Existing catalog fields and listens are preserved. Automatic upgrade from version 2 and explicit downgrade of disposable databases were tested. Downgrading removes the enrichment tables and saved reports. Snapshot timestamps mark the last successful observation, and row timestamps mark when the stored metadata last changed. The sync reads Navidrome metadata only. It does not stream audio, send scrobbles or write to the library. Live library coverage, Pi 4 performance and actual Navidrome version compatibility remain unverified. Musical Profile, Album Score and Wrapped use this enrichment.

The local AMD64 benchmark averaged about 351 ms per preview and apply across three iterations with 9,000 synthetic tracks, 900 editions and 9,000 recorded plays. It made 42 loopback mock requests per preview. The entire test process peaked at about 92 MiB RSS, including the mock server, fixtures and SQLite. That figure does not isolate Koito memory or predict Pi performance for a larger listening history.

[Navidrome API support](https://www.navidrome.org/docs/developers/subsonic-api/#searching) · [OpenSubsonic song fields](https://opensubsonic.github.io/docs/responses/child/) · [OpenSubsonic album fields](https://opensubsonic.github.io/docs/responses/albumid3/)

## Presentation playground

Open the presentation playground through Wrapped Studio to compare four experimental directions on the same six sample chapters. It uses the selected live recap or saved edition, and switching directions keeps the selected chapter.

- **Cosmic** layers cover art over orbital paths and a receding star field. The artwork responds subtly to pointer movement.
- **Kinetic editorial** uses oversized type, a hard-edged color split, and clipped number and text reveals.
- **Prestige** places artwork in a metallic frame with a moving reflection and subtle pointer tilt.
- **Digital soundscape** uses a luminous grid and staged bar reveals. Bars show monthly plays, hourly plays for Musical Identity, or monthly certifications for Achievements. Soundtrack playback adds a gentle pulse.

Replay motion restarts the selected chapter. The layouts reflow on smaller screens, and reduced motion shows the finished scene without moving artwork, orbiting paths or animated bars. The playground uses CSS animation and the existing soundtrack control.

## Wrapped Studio and Archives

Open `/wrapped/studio` using the link in Wrapped. Select a year and ranking metric for a live recap or a partial-year preview. Studio provides direct chapter links, collectible and summary galleries, PNG and ZIP exports, and annual JSON. Multiple named editions can share a year. Compare saved headline totals with their cutoffs side by side. Rename changes the display name only. Regenerate creates a new edition from current history. Deletion is a separate explicit action.

Archive format **1** packages the edition manifest and the stored snapshot. It records generation time, application and annual schema versions, timezone, ranking metric, exact exclusive annual cutoff, observation time and calendar completion status. The report contains the original statistics, rankings, display labels and story inputs, plus metadata coverage where available. The snapshot adds methodology revisions, certification and Listening Evolution thresholds, raw client breakdown, catalog durations of annually played tracks, their matching enrichment records and the referenced editions. Navidrome’s last observed sync time is recorded when available. The report and evidence are read in one SQLite snapshot. The original annual JSON remains schema **1** as a separate download.

Saved results replay without rerunning statistical calculations. New listens, imports, threshold changes and metadata corrections affect live recaps and explicitly regenerated editions. Presentation, narrative formatting, live catalog links, artwork, and soundtrack availability can evolve as the app and library change. Store exported PNGs separately to preserve a specific rendering. The edition stores references, without copying music or artwork.

Archive CRUD uses the browser session and checks the edition owner on every read or mutation. Legacy editions capture the instance-wide history permitted by the original live Wrapped contract. Personal editions capture the signed-in listener’s selected source population. Deleting live history leaves archived reports available until their owner explicitly deletes them. Deleting an account removes its archives through the database foreign key.

`GET /apis/web/v1/wrapped/editions` lists the session owner’s manifests. `POST` creates an edition using `name`, `year`, `rank_by` and optional `tz` query. `GET /apis/web/v1/wrapped/editions/{id}` returns the full archive. `PATCH` accepts a new `name`, and `DELETE` removes that edition. Responses are private and not cached. An unknown or unowned edition returns 404.

Additive migration 004 adds `wrapped_editions`. Its down migration drops saved editions and preserves existing listening history and migration 003 metadata. Back up SQLite before upgrade. Keep a pre-upgrade backup for rollback and export important editions separately before downgrading. Edition JSON is portable for inspection, with archive import outside the current scope.

The [export contract tests](internal/db/sqlite/export_contract_test.go) cover the original annual v1 fields and units, optional metadata chapters, and archive v1 schema, cutoff, thresholds and methodology revisions. The [disposable upgrade and restore rehearsal](docs/src/content/docs/guides/installation.md#upgrade-from-koito-jr-v040-to-v050) exercised migrations 003 and 004 and saved an edition after upgrade. Native ARM64 candidate packaging and Pi-class workload measurements remain release checks.

Legacy generation-and-save runs one request at a time per server and stops after 90 seconds. Live Wrapped generation allows two concurrent requests per server, returns HTTP 429 when both are busy, and stops after 60 seconds. Each owner can save up to 32 editions or 64 MiB compressed, and each uncompressed snapshot is limited to 32 MiB. SQLite can retain freed pages and WAL space after deletion. The ZIP renders one image at a time, keeps a bounded artwork cache, and retains compressed PNGs until download. Production-sized Pi 4 performance remains unverified. Synthetic editions live in memory and reset when the development server restarts.

## Listening Sources compatibility

The integrated v0.5.0 milestone includes Navidrome-only, Spotify-only and combined views across source-aware analytics and Wrapped. Studio saves the exact selected source scope and source breakdown alongside the methodology revisions and cutoff. Archive v1 stores the current scope as `legacy_instance_all_recorded` and its raw client-label breakdown, with unlabeled listens still visible. A raw client label is evidence, not a verified source identity. An older snapshot lacking source fields retains the all-recorded meaning it had when saved. Future source-aware editions must never silently relabel or recalculate it as a new combined edition.

Listening Sources Phase 1 adds event identities and nullable playback milliseconds. The original live route and existing saved Wrapped editions retain their instance-wide catalog estimates, thresholds and annual schema v1. Phase 5.1 adds a separate personal live API. Migration 005 preserves edition records and their `legacy_instance_all_recorded` meaning. [Listening Sources architecture](LISTENING_SOURCES.md)

Before importing the complete Spotify history beginning in 2019 into production, validate source separation and safe deduplication on disposable data. Confirm that the existing Navidrome history remains independently accessible and that reimports, legitimate overlaps, ambiguous recording matches and unknown provenance behave as documented.

## Phase 5 source-aware Wrapped readiness

Phase 4.6B completed desktop acceptance. Phase 5 follows four checkpoints for scoped live generation, edition persistence, Studio and presentation, and independent acceptance. Phase 5.1 completes the scoped live API locally. Phase 5.2 adds personal edition persistence and a development preview. Phase 5.3 integrates personal previews and both archive formats with Studio, presentation and exports. Phase 5.4 completed independent desktop acceptance on 20 December 2026.

- The live `/apis/web/v1/wrapped` route builds schema v1 from `GetWrappedYear`. Its transaction scans the annual period for totals, rankings, Profile and Album Score input, then runs earlier-history readers for discovery, careers and certification crossing stories. Studio and exports consume that report. The live route keeps its existing instance-wide contract.
- The annual window begins at local 1 January and excludes the next local 1 January. Current-year data are bounded by the exact recorded-second cutoff and forced timezone rules. Lifetime reads used by historical stories include earlier events through the same cutoff. They need the same ownership/source predicate as the annual pass.
- Start with a private session-only report contract. Resolve the account and canonical source union using the existing analytics scope. Apply it to the main event scan and every supporting history, first-recorded, certification, Evolution and snapshot read before catalog aggregation. Verify shared tracks and collaboration attribution with synthetic partitions. Preserve the existing Wrapped story definitions and historical chart rules.
- Reuse the existing Profile builder and verified-edition score loader with scoped counts, and the existing certification rules with scoped historical timestamps. Add explicit source and metric provenance when supported. Keep catalog-estimated totals and the existing thresholds intact. Report measured and best-available coverage separately from metadata coverage and baseline estimates.
- Extend saved-edition creation only after live reconciliation. The current archive stores a compressed report, methodology and threshold manifest and metadata in `wrapped_editions`. Reads, renames and deletes already use the archive owner's ID. Future personal editions need an explicit typed source scope and breakdown computed in the same transaction as the report. Old editions remain immutable; `legacy_instance_all_recorded` and raw-client breakdowns preserve their existing meaning. Opening or exporting a saved edition always uses that edition's data and scope.
- Verify cutoff consistency, all-recorded versus explicit source unions, source reclassification after saving, two-account isolation, schema-v1 consumer compatibility, and archive/export parity on a disposable database before candidate validation. Keep the separate soundtrack cue-point branch independent.

### Phase 5.1 · Personal live generation

`GET /apis/web/v1/analytics/wrapped?year=2024&tz=Europe%2FBerlin&source=navidrome&source=spotify&rank_by=time&duration_mode=hybrid` generates a private annual schema-v1 report. The server derives the owner from the signed-in session. The request explicitly fixes the selected year, ranking, duration mode and source union. Omitting source selects the owner's entire recorded history, including unclassified records. Use `source=unknown` for unclassified events alone. Repeated sources canonicalize to a sorted, deduplicated array. The year defaults to the current local year, play ranking and catalog estimates remain the defaults, and the server's forced timezone takes precedence. Invalid filters, unknown sources, invalid modes, duplicate scalar parameters and caller-supplied owners are rejected.

- `sources` records the canonical source selection. `generation` identifies the personal scope, exact exclusive cutoff, requested duration mode, chapter time basis and methodology revisions. `period` supplies the resolved year, timezone, annual bounds, observed second and completion state.
- `duration` and `hourly_duration` report estimated, measured, fallback and hybrid evidence for the annual population and each of the 24 local clock hours. Both occurrences of a repeated local hour contribute to its bucket. The existing `musical_identity.hourly_plays` still counts recorded events.
- Personal top track, album and artist rows carry their own duration breakdowns. Time rankings use the requested exact millisecond total, omit unavailable totals, include known zero and break ties by lower entity ID. Play rank and eligibility stay independent of duration preferences. Each event contributes once to the total, track and current album and once to each credited artist. The older `estimated_seconds` fields still hold catalog estimates, even when a list ranks by measured or hybrid time.
- The annual totals, Identity activity, bookends, annual chart buckets, Evolution, album/genre/mood/tempo analytics and awards use the same source union. The separate historical pass scopes first recorded encounters, prior-year comparisons, memories, lifetime cards and award crossing lookbacks before applying their established formulas. This includes a full artist credit for collaborations and the existing collision rules and cutoffs for Repeat Sessions and Daily Loops.
- Existing chapter-specific duration metrics, including time-based historical charts and daypart favorites, release age and metadata weights, repeat estimates, lifetime estimates and timed awards, remain catalog-based. Annual artist cards and featured song stories follow the new top ranking, while their historical statistics retain their original metric. Album Score stays play-only revision 1. General dashboard milestones retain their existing Phase 4 endpoint and targets. Wrapped has no dashboard milestone chapter, so it adds no separate lifetime milestone scan.

Measured milliseconds can exceed the catalog duration. Measured zero is shown as `"0"`; missing evidence produces `null`. Hybrid uses catalog time only for events without measures. Report measured coverage and unavailable-event counts with the totals. Millisecond values are exact decimal strings. Catalog seconds stay integer seconds.

Annual bounds start at the first instant of local January 1 and end at the first instant of the next local January 1. A provisional recap includes its observed recorded second and clips the exclusive cutoff to the end of the year. Recorded chronology governs all reports; Spotify's offline timestamp remains separate evidence. Weekly Wrapped charts clip at the annual boundary, unlike full ISO week standings. The Time Machine year list can include later years through `period.as_of`, as before. Annual results, lifetime on artist cards, first encounters for the recap and award crossings exclude events beyond the recap cutoff. Scoped historical calendar cutoffs use the same civil-day boundary resolver for unusual local midnights.

The legacy live path shares the two-request, 60-second generation limit with the new path. It retains its login gate and original response shape. Legacy saved editions keep their existing limits and v1 snapshot. Both paths and the scoped endpoint are covered by disposable tests. Phase 5.3 uses this same generation contract for personal reports in Studio. The legacy live route remains available.

### Phase 5.2 · Personal edition persistence

Independent acceptance reran the scoped Wrapped and legacy archive suites. They confirmed owner isolation, source unions, original recorded chronology, year boundaries and cutoff, measured zero and missing evidence, exact large values, catalog attribution and reconciliation with Phase 4. Time Machine and chapter-level catalog estimates keep their existing definitions.

Each personal generation creates a fresh UUID, including when settings match a prior edition. This UUID is also the opaque preview reference. During preview, one SQLite read transaction produces the exact annual report, typed per-source duration breakdown, selected annual tracks’ metadata and edition references, calculation revisions, and effective thresholds. The server compresses that snapshot once and stores it with the preview. The saved manifest records year, annual interval, exclusive cutoff, observed second, generation time, save time, resolved timezone, source scope, duration mode and coverage. SQLite binds its owner to the authenticated account. The response omits the user ID.

All routes below are under `/apis/web/v1/wrapped/personal-editions`, require a session, and return private, non-cacheable responses. The enclosing web API uses the existing cross-origin protection.

| Operation | Request and result |
| --- | --- |
| Preview | `POST /preview?tz=Europe%2FBerlin` takes JSON `year`, `sources`, `duration_mode` and `rank_by`. It returns the report, reference and expiry. An omitted or empty source list selects personal all-recorded. |
| Reopen | `GET /preview/{id}` returns the same staged report to its owner during the review window. |
| Save | `POST /` takes only JSON `reference` and `name`. The first promotion returns 201. A replay after the commit returns 200 with the existing edition and original name. |
| Inspect | `GET /` lists saved manifests. `GET /{id}` returns the full immutable archive, including the report and evidence. Download the JSON for inspection. |
| Discard | `DELETE /preview/{id}` removes an unsaved preview. If a concurrent save has already promoted it, discard returns 404 and leaves the saved edition available. |
| Delete | `DELETE /{id}` explicitly removes a saved edition. A later retry of its Save receives 404. |

Preview and Save are separate operations. Save promotes the existing owner-bound row by writing its name and save timestamp in one quota-checked transaction. Both concurrent requests and retries after a lost response converge on the same saved ID, including after restart. Failed promotions leave the preview available while it is still valid. A missing, expired, discarded or unowned preview receives 404. Historical imports, source reclassification, preferences, catalog changes and methodology revisions affect future generations. The already staged and saved statistical payloads remain byte-for-byte stable. Explicit regeneration means requesting a new preview and saving its new ID.

Previews expire after ten minutes. The staging area holds up to four previews, at most two per owner and 64 MiB compressed in total. Expired previews are pruned at startup and before another preview starts. Until pruning, the same limits bound retained staging data. Saving changes the staged row in place and does not keep a second application-level payload. The shared saved quota remains 32 editions and 64 MiB compressed per owner across both archive types, with a 32 MiB uncompressed limit per snapshot. Preview generation shares the two live-generation slots and 60-second timeout. Promotion has a 15-second request deadline. SQLite can retain freed pages or a WAL after cleanup.

Archive v2 stores personal scopes and the typed source breakdown separately from v1's raw-client breakdown. The annual report schema stays at v1 with the Phase 5.1 optional fields. Migration 020 adds `wrapped_personal_editions`; the existing table and legacy read, rename, save and delete routes retain their UUID-based behavior. The published legacy workflow has no year-based overwrite. Both formats still allow multiple independent editions of the same year. The v2 collection has distinct list, load and deletion paths, so v1 readers only receive v1 manifests. Phase 5.3 adds presentation and comparison support for personal editions. Personal archive import remains outside the supported contract.

The disposable migration rehearsal opened schema 019 with an existing v1 archive, took a consistent SQLite backup, applied migration 020, and verified byte-for-byte v1 replay after saving personal editions. Reopening the schema-019 backup restored the historical archive without applying migration 020. Integrity and foreign-key checks passed. The migration rejects a direct Down while saved personal editions exist. Use the compatible pre-upgrade backup for application rollback, and keep the newer database for recovery of post-upgrade saves. Portable listening history stays v4 and transfers listening data. Recover saved Wrapped editions from a full SQLite backup. Downloaded archive JSON is for inspection; archive import remains a separate feature.

For development, `/wrapped/archive-preview` exercises the v2 endpoints against a signed-in local API. Use a disposable database for testing. It displays the generated scope, duration coverage and cutoff, then supports explicit save, JSON inspection and deletion without applying global selection preferences. The development screen is gated outside development builds. The integrated workflow is now available in the normal Studio route.

### Phase 5.1 · Desktop measurements

This two-iteration benchmark reused the 260,000-event, 9,000-track fixture on a Ryzen 7 5800X with SQLite on tmpfs, a local metadata snapshot and a completed 2021 time-ranked recap. Legacy estimate averaged 1.33 s, personal all-recorded estimate 1.54 s, Spotify measured 0.59 s and combined Navidrome plus Spotify hybrid 1.40 s. The isolated combined Evolution pass averaged 0.46 s and the certification/memory lookback pass 0.41 s. The partial benchmarks omit the surrounding report assembly. Source populations differ, so these timings do not isolate duration-mode overhead.

Peak RSS was 129.6 MiB for the test process including fixture construction and all cases. On this data SQLite enumerated catalog tracks and used the existing track/time index for the annual and ordered historical rows. The annual scan collects totals, track evidence and hourly coverage in one pass. The existing Evolution and historical passes remain scoped. No schema migration, index, persistent cache or library dependency is needed. Native ARM64 and physical Pi 4 performance remain open.

```sh
go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkAnalyticsOverview$/^wrapped$' -benchtime=2x -v
```

### Phase 5.2 · Desktop measurements

The existing 260,000-event, 9,000-track fixture on a Ryzen 7 5800X used tmpfs SQLite and local metadata. Two timed combined-source hybrid recaps averaged about 1.35 s from generation through archive promotion, including 0.57 ms for promotion. Listing two saved manifests averaged 0.093 ms and loading/decompressing one archive averaged 3.80 ms. The snapshot occupied 122,803 compressed bytes and 957,673 JSON bytes. Peak process RSS was 119.4 MiB including the synthetic fixture, SQLite caches and all cases. These are direct database timings for a small archive collection, excluding HTTP rendering, storage-device latency and other users. Native ARM64 and physical Raspberry Pi measurements remain pending.

```sh
go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkAnalyticsOverview$/^wrapped-archive$' -benchtime=2x -v
```

### Phase 5.3 · Studio and presentation integration

**Updated 20 December 2026.** Open `/wrapped/studio` to choose the reporting year, personal all-recorded history or an individual or combined source, time method and ranking. Estimated is the default. The separate legacy option uses instance-wide history and catalog estimates. The annual interval starts on local January 1 and ends at the next January 1 or the captured cutoff for an incomplete year. Koito’s forced timezone takes precedence. Studio settings are local to recap generation. Changing global preferences or editing Studio settings leaves the reviewed snapshot as generated.

Generation creates a server-staged preview. The private GET path at `/apis/web/v1/wrapped/personal-editions/preview/{id}` returns its report and review expiry for the signed-in owner. The staged UUID lets Studio, the presentation and the playground share the same review through navigation and refresh. The view keeps its original year, rank, sources, duration mode and cutoff while the form changes. A successful explicit regeneration replaces the review with a fresh UUID and discards the prior staged entry. A failed generation keeps the existing preview. Canceled or disconnected requests can leave a staged row until its ten-minute expiry. A staged link is unavailable after expiry, discard or promotion. Studio can check whether the same ID is already saved.

Save sends the preview reference and name. SQLite promotes the authoritative snapshot once. Retrying a successful request returns the same edition, including after a lost response. Studio opens the stable saved ID after confirmation. Personal and legacy manifests appear together, and browsing the list does not load all reports. Personal URLs use `edition=<id>&archive=2`; legacy `edition=<id>` URLs keep their original meaning. Deletion is explicit and uses the appropriate archive collection. Legacy name edits and fresh instance-wide saves use their original endpoints. Personal edition renaming and importing archived JSON are outside this workflow.

| Presentation data | Basis |
|---|---|
| Annual totals and time-ranked songs, artists and albums | Chosen duration method and exact millisecond evidence. Whole-minute totals are for display. Annual song and artist cards show selected duration and coverage. |
| Play rankings and counts | Recorded plays in the snapshot scope, independent of the duration method. |
| Chart Race, song distributions and historical stories | Existing chart and calendar definitions. Their time series and historical comparisons use catalog estimates. Historical lookbacks use the report’s owner and source selection. Time Machine retains its existing cross-year observation semantics. |
| Repeat Sessions, Daily Loops and Musical Identity | Existing event, catalog-duration and calendar rules applied to the selected population. |
| Certifications and milestones | Existing play-count and catalog-estimated time thresholds with earlier history where the award definition requires it. |
| Musical Profile and Album Score | Existing fractional attribution, metadata coverage and weighting. Album Score retains methodology revision 1. |

Measured mode shows observed evidence, including known zero. Missing evidence is unavailable, and partial measurements show the number of covered plays. Hybrid mode reports measured plays, catalog fallback and unavailable plays separately. Exports read the same report as the chapters. PNG and ZIP exports label personal source and cutoff, and annual JSON retains schema v1. Archive v1 and v2 remain separate. Artwork rendering, available audio and presentation code can change independently of the saved statistics. Playback still resolves current recordings and keeps the existing authorization and playback behavior.

The independent acceptance reran owner, source-union, cutoff, exact-duration and Phase 4 reconciliation tests. Archive tests covered review-to-save equality, separate preview IDs, independent editions, race-safe promotion, repeated saves, failed promotion, expiry, authorization and archive v1 compatibility. The existing migration 020 upgrade and backup-based rollback rehearsal also reran. The added preview read was tested for owner isolation, expiry, identical report content and rejection after promotion. The full Go suite, focused race tests, frontend suites, TypeScript and production build passed. Desktop and mobile Chromium exercised a delayed generation with edited controls, preview refresh, archive navigation, sticky saved results after source and catalog changes, differing time modes, measured zero, missing evidence and empty history. The synthetic personal edition opened all 33 chapters, including playback continuity between adjacent steps. Keyboard navigation, reduced motion and immersive mode passed. A second synthetic Chromium run verified unchanged saved statistics after changing global preferences, retry after an injected HTTP 503, and confirmed deletion by stable edition ID. A portrait PNG passed the format and dimensions check, and the complete ZIP contained 59 readable PNGs. Existing development hydration messages and expected HTTP errors remain visible in dev logs.

**Desktop timings.** On the same Ryzen 7 5800X with the 260,000-event and 9,000-track tmpfs SQLite fixture, the two-iteration benchmark measured 1.56 s for backend staging, 0.83 ms for save, 8.75 ms for staged preview loading, 0.11 ms for listing two saved editions and 3.81 ms for loading a saved edition. Peak benchmark subprocess RSS was 119.2 MiB, including fixture construction and all cases. This excludes browser rendering and network transfer. Chromium’s purposely delayed small-fixture check took about 1.95 s end to end with an injected 1.8 s response delay. The smaller synthetic demo opened a combined-source hybrid preview in 0.82 s including Chromium and the test driver. It downloaded the portrait PNG in 0.22 s and the 59-image ZIP in 4.4 s (67,253,615 bytes). These single-run browser measurements use fictional history and local artwork. Browser performance on a 260,000-event report and on a Pi 4 remains unmeasured.

### Phase 5.4 · Independent desktop acceptance

**Completed 20 December 2026.** Phase 5.1 generation and Phase 5.2 archive tests reran against disposable databases. The fixtures verified owner-derived all-recorded and source unions, measured zero and missing duration, over-catalog playback, collaborations, Berlin’s repeated DST hour, Kathmandu’s civil-year boundary, recorded chronology, and exclusive annual cutoffs. Phase 4 comparisons covered overview, hourly evidence, rankings, the certification timeline, and fractional Musical Profile weighting. The scoped Album Score fixture remained revision 1 with the expected score of 87.5. Dashboard milestone definitions remain on their existing Phase 4 contract. Wrapped has no independent dashboard milestone total. Historical charts retain their catalog time metrics.

The archive checks verified owner-bound preview reads and mutations, replay-safe concurrent promotion, retry after losing the first save response, independent previews and same-configuration editions, expiry, quota and deletion behavior, and saved bytes after history and catalog changes. The migration 020 rehearsal verified that an existing archive v1 payload is unchanged after upgrade, the schema-019 backup still opens separately, and integrity and foreign-key checks pass. Portable v4 protects listening history. A consistent full SQLite backup also preserves saved Wrapped archives.

Phase 5.3 verification used both the synthetic demo and the production bundle against a fresh SQLite database. The demo verified delayed generation with edited controls, legacy and personal archive navigation, all 33 chapters, keyboard and reduced-motion navigation, synthetic soundtrack continuity, transport and mute controls, retry after an injected 503, global preference independence, and explicit deletion. The production bundle independently reconciled 67,840 annual events in a 260,000-event database, including track, album and artist ranks, 33,920 known playback measurements, active metadata chapters and exact duration. The opened presentation and client exports read the bound report. Current artwork and soundtrack availability remain separate from the saved statistics.

Acceptance corrected measured and hybrid rank labels on artist cards and static export captions. Studio now asks for `Prefer: return=minimal` on personal preview creation. The server returns HTTP 201 with an owner-scoped preview `Location` and an empty body. A normal POST still includes the report. Personal presentation and playground request `GET /wrapped/personal-editions/{id}?view=report` under the web API prefix for the saved manifest and exact report. Full archive JSON retains its shape and evidence. This reduces the saved-presentation transfer in the large fixture from approximately 2.38 MB to 206 KB. Legacy v1 and annual JSON v1 remain compatible. No migration was added.

PNG inspection covered the selected-method Totals card, annual artist rankings and collectible, estimated historical charts, Album Score, and certification exports. The selected-duration labels and partial measured coverage were visible. The browser harness also captured the painted Totals text, verified source and cutoff labels, validated the portrait dimensions of every ZIP entry, checked filenames and CRCs, and compared the rendered annual total with the reviewed report.

#### Large report in production Chromium

Linux AMD64, Ryzen 7 5800X, local disposable SQLite, 9,000 tracks and 260,000 recorded events. Each viewport generated and saved an independent edition of the same completed historical year. The stage request time includes backend generation and staging plus loopback overhead. Preview-ready, saved Studio, presentation-ready and chapter timings include browser navigation and polling to detect the rendered view. Times are single samples.

| Observation | Desktop 1440 × 960 | Emulated mobile 390 × 850 |
|---|---:|---:|
| Generation and staging HTTP | 1.24 s | 1.42 s |
| Frozen preview GET | 17.9 ms, 205,137 B | 21.7 ms, 205,137 B |
| Studio preview visible | 1.31 s | 1.48 s |
| Save through reopened Studio | 82 ms | 96 ms |
| Saved edition GET for Studio | 26.8 ms, 2,375,942 B | 28.3 ms, 2,375,943 B |
| Presentation report GET | 20.3 ms, 206,131 B | 18.2 ms, 206,132 B |
| Presentation visible | 55 ms | 59 ms |
| Keyboard chapter change | 22 ms | 22 ms |
| Archive manifest list | 1.7–8.4 ms | 1.5–8.5 ms |
| Totals PNG | 90 ms, 924,827 B | 84 ms, 924,827 B |
| Collection ZIP | 2.61 s, 49,538,167 B | 2.68 s, 49,538,167 B |
| Chrome DevTools JavaScript heap after export | 8.2 MiB | 8.1 MiB |

Each production ZIP contained 47 distinct valid portrait PNGs. The benchmark backend reached 96.6 MiB peak RSS including fixture loading and metadata sync. The JavaScript heap sample excludes browser and renderer native allocations, decoded images held outside the JavaScript heap, and peak memory during export. Viewport emulation uses desktop CPU and storage. These timings do not establish mobile-device or Pi performance.

```sh
(cd client && corepack yarn build)
go build -o /tmp/koito-wrapped-check ./cmd/api
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/test_wrapped_browser.py /tmp/koito-wrapped-check --artifacts /tmp/koito-wrapped-browser-artifacts
```

The full Go suite, focused race suites, 54 frontend tests, TypeScript, production build and Git whitespace checks passed. Existing Node dependency deprecation and synthetic development hydration warnings remain documented. Actual Navidrome playback remains a Phase 6 test. [Mixed desktop workload and release-validation plan](ANALYTICS_SCOPE.md#phase-54--final-desktop-acceptance)

## Spotify history and data quality

The [compatibility importer](internal/importer/spotify.go) reads an entire JSON file into memory, keeps `trackdone` music rows and stores optional `ms_played` as measured event milliseconds. Older Koito versions could seed catalog durations from whole seconds of playback. The reviewed writer has separate eligibility, identity and recovery rules and remains off by default. [Spotify import contract](SPOTIFY_PREVIEW.md) · [Portable history](PORTABLE_HISTORY.md)

Keep the initial Wrapped work independent of the requested Spotify archive. The source work should profile representative large JSON fixtures, stream input, define which events qualify, preserve original per-listen milliseconds and stable provenance, and add source filters. Plan idempotent imports and a dry-run reconciliation report before any database migration. Match recordings using stable identifiers or reviewed evidence so alternative versions and remixes retain distinct identities. Preserve unmatched entries for review. Where an original archive is unavailable, show catalog-based estimates and incomplete coverage clearly.

## Development phases

1. **Foundation, implemented locally.** Contract v1, annual totals and top rankings, reusable chapters, synthetic demo and responsive navigation.
2. **More listening stories, in progress.** Evolution highlights, annual award events, the timeline, Musical Identity, Listening Rhythm, Listening Patterns and year-over-year comparisons are implemented locally. Additional certification stories and standalone history views remain planned. Measure query cost on Pi 4 before release.
3. **Interactive expansion, in progress.** Historical charts, the interactive race, song stories, Time Machine and artist collectibles are implemented locally. Optional contextual Navidrome audio is implemented locally.
4. **Static export and archive, implemented locally.** Studio provides live recaps, private snapshots, explicit regeneration, comparisons and galleries with client-side exports.

Keep v0.5.0 focused on a usable private recap. The full catalogue is the longer-term direction. Private comparisons use your own history. Configurable Listening Evolution thresholds are a separate roadmap follow-up.
