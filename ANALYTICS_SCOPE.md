# Source-aware analytics

Last updated 20 December 2026 · Phase 5.4 final Wrapped desktop acceptance.

Phase 4.1 adds a personal dashboard overview, activity calendar and listening history and preserves the existing instance-wide dashboard as the default. It requires no schema migration. The existing migration 019 and portable history v4 remain in use.

## API and authorization

- `GET /apis/web/v1/stats?period=all_time` keeps its existing response, date behavior and login gate. With the login gate off, legacy reading endpoints can be public. With it on, their existing session and API-key rules apply. Signing in does not change legacy statistics to personal totals.
- `GET /apis/web/v1/analytics/overview` requires a session and reads only the authenticated listener's events. An omitted `source` selects all that owner's recorded sources, including unclassified history. Repeat `source` for a union, for example `?source=navidrome&source=spotify`. Accepted identifiers are `navidrome`, `spotify` and `unknown`. Duplicate values within the bounded request are canonicalized. Invalid sources and unexpected query fields, including owner IDs, return HTTP 400. An administrator receives their own overview. An API key alone does not grant access.
- The overview accepts a rolling `period` of `day`, `week`, `month`, `year` or `all_time` using the existing period helpers. It also accepts a paired inclusive `from` and `to` in recorded Unix seconds in place of a period. Active days and streaks both use the same event window and local civil dates, following the normal request timezone resolution. Legacy activity keeps its existing definitions.
- The overview returns distinct track IDs, album IDs and artist credits, without multiplying plays or estimated seconds by collaboration credits. It returns sorted `sources`, whole `minutes_listened`, precise `estimated_seconds` and `measured_events`, plus scoped active days, streak and averages. An empty scope returns zero counts and averages. Responses are private and non-cacheable.
- `GET /apis/web/v1/analytics/preference-key` returns a browser namespace derived from the existing installation identifier and authenticated account identity. It takes no ownership input and does not expose the database origin or any credentials.
- `GET /apis/web/v1/analytics/history` and `/analytics/activity` use the same session and source validation. All three reports accept rolling periods, inclusive `from`/`to` seconds, or a calendar year with an optional month or ISO week in the resolved timezone. The history endpoint also supports existing artist, album and track filters, `page`, `limit` (up to 500), and `order=asc|desc`. It returns each event's source and its original decimal-string event ID. The legacy `/listens` and `/listen-activity` contracts are unchanged.

The reusable `db.AnalyticsScope` has a validated owner and optional source union. The HTTP handler derives the owner from the session. SQLite applies one parameterized event predicate to both aggregate and calendar queries inside a read transaction. Source classification uses `listens.source`. Raw client strings, ingestion methods, account namespaces, portable IDs and replay keys play no part in filtering. Catalog corrections affect current catalog aggregates and source reclassification affects what appears in each scope.

## Selector and browser preferences

The global toolbar offers the instance-wide legacy view, all of the signed-in listener's events, each registered source and each two-source combination. The personal all-recorded view includes the union of all three sources. Individual scopes stay selectable when empty, so people can distinguish an empty source from a removed source. Unsupported stored values fall back to the saved valid choice or the instance-wide default.

The current choice lives in session storage and survives in-app navigation and refresh. **Save as default** explicitly updates local storage for that browser. **Use default** restores the saved selection without changing it. The namespace distinguishes accounts, database installations, browser origins and demo fixtures. A username change starts a fresh preference namespace. Browser preferences do not sync across devices or profiles. When browser storage is unavailable, the current selection works in memory.

The personal dashboard period controls the overview, calendar, hourly listening, recent listens and top artists, albums and tracks. The full history page uses the global source and its own URL date filters. Changing source resets history to page one. Query keys identify account, source and filters, and requests consume cancellation signals. Event deletion continues through the existing authorized event-ID API. Successful deletion refreshes the affected statistics and listings. Milestones follow the source choice and stay all-time. The instance-wide option retains the legacy dashboard and full chart queries. The legacy now-playing indicator appears in instance-wide recent history. See Phases 4.3C and 4.3D below for other pages that share the personal scope.

## Initial query inventory and integration plan

| Surface | Phase 4.1 boundary and integration |
| --- | --- |
| Dashboard | `/stats` and `/summary` use `counts.go`, catalog counts and activity queries. The separate analytics overview, activity and recent-history reads apply owner and source together. The legacy `/top/*`, `/listen-activity`, `/listening-by-hour` and `/first-activity` endpoints keep their instance scope. Personal hourly and ranking cards use `/analytics/hourly` and `/analytics/rankings`. |
| Artist, album and track detail | Entity totals, interest, rankings and history in `artist.go`, `album.go`, `track.go` and `counts.go` start from instance-wide listens and join the shared catalog. Scope the listens before credit expansion. Artwork, aliases and catalog records are shared. |
| History and calendar | `/listens`, calendar activity and Rewind use recorded timestamps. The dedicated history and activity APIs apply one scope to page rows, totals and calendar counts. Rewind and media detail remain instance-wide. |
| Hall of Fame and certifications | Instance-wide. Apply one scope to threshold crossings, rankings, historical dates and progress. Keep existing play and estimated-time thresholds. |
| Evolution, Musical Profile, Album Score | Their listening queries start from instance history. Repeat/session logic already separates owner streams, but the report covers all owners. Apply an explicit scope before grouping, then preserve existing date boundaries, credits and metric rules. |
| Live Wrapped and saved editions | Live reports use instance history. Saved edition CRUD is owner-scoped, but saved datasets reflect the original report scope. Phase 5 can attach an explicit scope to future editions and must leave prior data intact. |
| Personal Music Charts | Separate branch. Its first-date query and period scan feed standings, charts and movement. Bind the same scope to both before ranking and preserve ties, calendars and catalog estimates. The branch was inspected locally and remains independent. |

For the next checkpoint, start detail statistics with the track page, where the event filter can constrain the existing track ID directly. Then use each event's current release for albums and credit membership for artists. Reconcile each page's counts, recent history, activity and duration against the same timeframe and source scope before adding related rankings. Keep shared catalog metadata separate and preserve the existing access rules. Certification formulas, saved Wrapped editions and Personal Music Charts remain outside this checkpoint.

## Duration and chronology

Phase 4.2 adds optional `duration_mode=estimated|measured|hybrid` to the authenticated `GET /apis/web/v1/analytics/overview`. Estimated is the default. Unknown, empty and duplicate mode parameters receive HTTP 400. The existing `estimated_seconds`, `minutes_listened`, counts and coverage count retain their values and types in every mode. History, activity, legacy rankings, certifications and Wrapped retain their existing duration contracts. The personal hourly endpoint uses the same breakdown as the overview.

The additive `duration` object is calculated on the same eligible events as the overview:

- **Estimated** uses positive catalog seconds for each event, multiplied by 1,000. Zero or negative catalog seconds indicate an unavailable estimate. `estimated_events` counts events with a positive estimate regardless of whether playback was measured.
- **Measured** sums non-null `measured_ms` without capping playback at catalog length. A recorded zero is valid. `measured_events` and `unmeasured_events` partition `events`.
- **Hybrid** adds the measured total to `fallback_ms`, the catalog-estimated contribution for events with a positive estimate and no measurement. A measured zero contributes zero to hybrid and never triggers fallback. `fallback_events` counts only the events that actually use a catalog estimate.

The duration object returns `mode`, `selected_ms`, `estimated_ms`, `measured_ms`, `fallback_ms`, and `hybrid_ms`. Millisecond totals are decimal strings so large exact integers survive JavaScript. A null means there is no evidence for that total. In particular, measured time is null when nothing was measured and is `"0"` when measured evidence sums to zero. Hybrid is null when neither measured playback nor a catalog fallback is available. The coverage percentage is `100 × measured_events / events`; it is null for an empty event set. The legacy estimated numeric fields retain their zero fallback for missing catalog estimates.

All modes use one grouped event scan with the existing owner and timestamp filter, plus the same calendar scan already used by the overview. Exact measured totals use three integer limbs and are combined into a wide integer in Go. This avoids signed 64-bit overflow for measured and hybrid totals in large histories, and estimated seconds are widened before conversion to milliseconds. Invalid catalog aggregates outside the legacy signed-seconds representation fail rather than wrapping. Display formatting happens in the browser.

The global duration selector has a separate current choice and explicitly saved default under the existing account and installation namespace. Switching the duration mode does not change the source, period, events, or playback evidence. The personal dashboard labels the mode, shows coverage by play count, and explains fallback or incomplete data. Browser storage errors and invalid values recover through the existing preference fallback. Demo preferences are isolated from real sessions.

Recorded timestamps continue to determine chronology. A future offline chronology option would need an explicit policy for validated offline timestamps, unknown timing meaning, fallback to recorded time and historical day boundaries. Keep that choice out of event identity and replay evidence.

### Duration validation and performance

Focused database and authenticated HTTP tests cover mixed and empty scopes, multiple owners, null versus zero, fractional playback, playback beyond catalog duration, missing catalog estimates, reclassification, catalog corrections and measured sums above signed 64-bit range. Duration selection keeps play and unique counts invariant. Chromium verified keyboard switching, mobile and desktop layout, navigation, refresh, saved preferences, invalid values and delayed responses. The production browser preference hook was also tested with synthetic account and installation switches, separately from the demo. An independent synthetic history check summed 365 plays with 162 measurements, including 20 zeros, 75 shorter plays and 67 longer plays. All three overview totals matched exactly.

On the 260,000-event disposable Linux AMD64 workload, seven iterations of the combined Navidrome and Spotify scope averaged 371 ms estimated, 360 ms measured and 385 ms hybrid, including coverage and calendar counts. These modes run identical SQL and differ only in which field is selected. Benchmark process peak RSS was 84.8 MiB including fixture setup. In a separate baseline/current run on the same fixture, personal all-recorded moved from 341 to 417 ms, Spotify from 201 to 225 ms, and Navidrome from 275 to 331 ms. This measures the extra exact breakdown work against the previous overview. SQLite continues to use the owner/time index with a temporary track grouping. No index or migration was added. These desktop results do not establish Raspberry Pi performance.

## Local performance and checks

The disposable benchmark uses 260,000 events, two owners, 9,000 tracks, 3,000 albums and 1,200 artists. Five iterations per scope on Linux AMD64 with an AMD Ryzen 7 5800X measured approximately 392 ms for the existing instance-wide stats calls, 309 ms for personal all-recorded, 186 ms for Spotify and 276 ms for Navidrome. Legacy calls include all owners and legacy calendar rules. The filtered scans use the existing `idx_listens_owner_time_track` index for owner/time and apply source as a residual predicate. SQLite uses a temporary B-tree for the track grouping. This adds no persistent index or write-path work. Each request holds a read snapshot while both aggregates run, with a 15-second database request deadline. Open the possibility of a source-specific index only after measuring selective scopes and concurrent ingestion on the target hardware.

Peak benchmark process RSS was 83.1 MiB, including setup and all query cases. Go allocations per scoped query ranged from about 0.7 to 3.4 MiB. These desktop measurements use a disposable tmpfs database and do not establish Raspberry Pi performance. The benchmark is reproducible with `go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkAnalyticsOverview$' -benchtime 5x -benchmem -v`.


## Activity and history acceptance

The foundation review confirmed server-derived owner scope, validated canonical unions, inclusion of unknown events in all-recorded totals, and legacy endpoint compatibility. Preference keys isolate accounts and installations. Current and saved choices use separate browser stores, invalid stored selections fall back, and the demo has a separate namespace. The preference load and scoped query responses use request cancellation and keys that prevent reuse across active scopes.

History counts and page membership share a SQLite snapshot and event predicate. Pages sort by recorded seconds, fractional nanoseconds and event ID, with oldest/newest direction applied to the full tuple. Calendar days count the same recorded events in the configured civil timezone. The activity API totals cover the entire selected interval; its graph returns up to 252 days ending at the range cutoff, and narrower screens show fewer columns. For longer periods the visible cells therefore cover only part of the total. The calendar streak is the run ending on the last day or the preceding day if the last day has no plays. The overview's longest streak is a separate measure. Separate requests can reflect new scrobbles or different rolling cutoffs. Compare reports with identical explicit bounds for exact reconciliation.

Disposable database tests reconciled counts and ordering across a leap day, DST transition, year boundary, identical recorded seconds, an empty period, multiple owners and source reclassification. HTTP tests covered owner isolation and rejects for anonymous or caller-supplied owner requests. Chromium checked keyboard switching, desktop and mobile layouts, navigation, refresh, saved defaults, rapid switching with a deliberately delayed response, empty results and page reset. Its independent demo check counted 130 events in each of the overview, activity and history APIs for one combined-source window. The early theme background script's hydration warning and the chart sizing warning both reproduced on `333f956`, before Phase 4.1.

On the 260,000-event disposable benchmark, five iterations averaged 87 ms for a 30-row Spotify history page at page 1, 255 ms at page 1000, and 100 ms for Spotify activity. History times include the pagination total; Go allocation was roughly 88–105 KB per page and 754 KB per activity response. The whole benchmark peaked at 81.4 MiB RSS, including setup and all query cases. SQLite used the existing owner/time/track index for count, page and calendar scans and a temporary B-tree for the final two sort keys on tied timestamps. No migration or index was added. Deep offset pages still cost more and these desktop measurements do not establish Raspberry Pi performance.


## Phase 4.3A · Scoped hourly listening

The Phase 4.2 acceptance review and targeted regression tests verified coverage, exact large totals, missing versus zero evidence, catalog corrections, owner/source isolation and independent preferences. No correctness blocker was found. When switching duration mode, the dashboard overview and hourly card select the requested total from the responses they already have.

`GET /apis/web/v1/analytics/hourly` is session-only and takes the same source union, timeframe, timezone and optional `duration_mode` as the personal overview. It returns the resolved `timezone`, canonical `sources`, and 24 ordered buckets with `hour`, `plays` and the shared `duration` object. Each event's entire duration belongs to its original recorded hour. Repeated hours during a fall-back clock change share a bucket; a skipped hour receives no listens from that transition. Fractional timezone offsets use the resolved IANA rules. The browser personal view uses the same timezone resolution as the overview, including a forced server timezone. An hour with a measured zero has a decimal-string zero. An hour with no measured evidence has a null measured total.

Disposable SQLite and HTTP checks verified DST fall-back, midnight exclusion, same-second events, owner separation, empty buckets, reclassification and catalog corrections. With identical explicit bounds, summed plays and measured coverage counts match the overview and the play totals in activity and history. The measured, estimated and hybrid milliseconds reconcile exactly. The demo additionally reconciled 130 mixed-source plays in a Berlin window and 365 all-recorded plays using Kathmandu time, plus an empty Spotify interval. Separate live rolling requests can reflect different cutoffs or newly written listens.

The existing dashboard Plays/Time preference still controls the chart metric and legacy ranking order. Duration mode changes the hourly time calculation and breakdown, and leaves plays and ranking order unchanged. Phase 4.3B extends source-aware rankings through the shared contract below.

Hourly scanning is single-pass with 24 duration accumulators. It reuses the owner/time index and the catalog track primary key, with source tested as a residual filter. The overview, activity, recent history and hourly cards remain independent requests. Session and source are part of the query keys, and source/window changes cancel obsolete reads. No new index or migration was added.

Seven iterations on the 260,000-event Ryzen 7 5800X desktop fixture averaged 126 ms for legacy hourly plays and estimates, 208 ms for scoped Spotify with the full duration breakdown, and 256 ms for the combined Navidrome + Spotify report. A combined play-only query probe took 127 ms. The four personal dashboard reads together averaged 684 ms when executed sequentially, excluding instance-wide cards. This is cumulative database work rather than measured browser latency. Peak benchmark process RSS was 83.2 MiB including fixture setup. These measurements use desktop tmpfs. Native ARM64 and mixed Pi 4 workloads remain unverified. Existing theme hydration and chart sizing warnings retain their previously documented status.


## Phase 4.3B · Shared source-aware rankings

Targeted Phase 4.3A acceptance reran the disposable hourly reconciliation and authentication tests. These cover owner/source isolation, DST fall-back, recorded-hour grouping, exact sums, measured zero and unavailable values. The hourly frontend retains scope- and window-keyed queries and cancellation of obsolete responses.

`GET /apis/web/v1/analytics/rankings` requires an authenticated session. It uses the overview's source union, recorded-time filters and optional `duration_mode`. `rank_by=plays|time` selects the metric and defaults to plays. Omit `kind` to return all three leaderboards in one response or specify `tracks`, `albums` or `artists`. Page numbers start at one. The per-kind `limit` defaults to 10 and is capped at 100. The response includes canonical sources, ranking metric, duration mode and per-kind pages with total entity counts. Each row includes catalog display data, event counts, estimated seconds, and the shared exact duration and coverage object.

Rankings group scoped events per track before projecting their catalog associations. A track contributes once to itself and once to its current release. The catalog has a single current release per track. Release aliases and credited album artists do not add listening events. Every distinct artist credited on the track receives its full contribution, including featured artists. Artist totals can therefore exceed the overall total, while track and album play and duration totals are additive across their complete rankings. Aliases are resolved after ranking and never multiply events. Catalog corrections affect attribution on future reads. Pagination rows and totals come from the same ranking population; subsequent catalog hydration can reflect concurrent catalog edits.

Time order uses exact integer milliseconds. An unavailable total comes after every available value, including zero; unavailable results tie with each other. The leaderboard uses competition ranks, with ascending catalog ID to order ties. Coverage measures the share of events carrying measured playback evidence. Play order uses counts in every duration mode. The personal dashboard fetches all three leaderboards together and reuses play-ranked results when the duration selection changes. Changing source, timeframe, or the active time metric cancels obsolete queries. At Phase 4.3B this applied only to the dashboard. Legacy `/top/*` still retain their instance-wide scope. Personal dashboard rank rows continue to link to catalog detail pages.

Disposable fixtures verified collaborative versus album-only attribution, repeated timestamps, unknown sources, exact measured values, ties, missing evidence, catalog correction and reclassification, multiple owners, and empty periods. Chromium checked keyboard switching, refresh and saved defaults, period changes, delayed responses, mobile/desktop layouts, and the empty state. The independent demo calculation counted 130 plays across the complete displayed track and album rankings and 133 across credited artists. The additional contributions came from collaborations. Existing theme hydration and chart sizing warning status remains documented above.

### Ranking performance

Seven iterations on the 260,000-event Ryzen 7 5800X tmpfs fixture used the combined Navidrome and Spotify scope. Track-only requests averaged 209 ms by plays and 218 ms by hybrid duration. Album-only requests averaged 198 and 221 ms. Artist-only requests averaged 212 and 198 ms. The single request for all three leaderboards averaged 235 ms by plays and 242 ms by hybrid duration. Ranking allocation fell from about 19.9 MB to 6.0 MB by plays and 7.2 MB by hybrid after deferring duration formatting to the returned page. The five sequential scoped dashboard reads averaged 906 ms, compared with the previously reported 684 ms for the four-read dashboard under the comparable synthetic workload. This measures cumulative query work. Peak benchmark process RSS was 89.0 MiB including fixture setup.

The query plan used the existing owner/time index for one event scan, the track primary key, and temporary grouping structures for track and entity totals. SQLite may build a query-local covering index for credit expansion. No persistent index or migration was added. Real ARM64 storage, concurrent ingest and full-dashboard workload validation remain outstanding.

## Phase 4.3C · Source-aware track, album and artist details

Independent acceptance of Phase 4.3B checked the ranking diff and reran the owner-isolation, source-union, credit attribution, duration, tie-order, page and legacy checks. Play-ranked rows keep the same order when duration mode changes. Personal requests use account-, source- and interval-specific query keys and abort superseded reads.

`GET /apis/web/v1/analytics/entity` accepts exactly one positive `track_id`, `album_id` or `artist_id`. The authenticated session determines ownership. It accepts the same source union, rolling or calendar period, explicit inclusive Unix-second range, timezone and optional duration mode as other personal endpoints. The result includes canonical sources, entity identity, resolved bounds, exact first and last timestamps, duration and evidence coverage, a civil-day activity series and a 16-bucket interest series. The activity series shows up to 36 weeks while its total covers the complete period. Interest counts cover the full period and are placed into fixed-width buckets from the first recorded listen through the requested cutoff.

Activity and rankings also accept one entity filter. For artist details, `kind=tracks,albums` reuses one grouped ranking scan. History continues to use the existing entity filter and stable timestamp, precision and event ID ordering. The detail page passes the resolved summary bounds to history and related rankings, including when following the link to paginated history. Year 1 is a valid explicit lower bound and preserves the submitted end cutoff. Under a fixed event population, detail totals equal the corresponding dashboard ranking contribution, history total and activity total. Separate requests can observe concurrent listening, classification or catalog changes even with identical bounds.

Album figures use the current release of each recording. Artist figures use individual track credits, including featured artists. Several credited artists can each receive one play from the same event. Personal artist album rankings count the artist's credited tracks on each release. An album credit alone grants no track plays on the personal artist page. Alias changes affect catalog presentation, and association corrections change future attribution without modifying event identity.

Track, album and artist pages keep catalog data and controls independent of personal statistics. Empty source selections retain the catalog page with zero recorded plays and unavailable duration. Source changes update totals, coverage, dates, activity, recent history and relevant rankings. Duration changes update the displayed duration and time-ranked ordering. The global catalog rank and now-playing card are suppressed in personal mode. The legacy instance-wide option retains the existing detail analytics. Certifications, milestones and Album Score continue to use instance-wide analytics. Phase 4.3D extends personal scope to the standalone catalog rankings.

### Entity query performance

The Ryzen 7 5800X desktop tmpfs fixture had 9,000 tracks and 260,000 listens. The following are rounded ranges of mean query times across two warm benchmark runs using combined Navidrome and Spotify history.

| Entity | Summary with duration and activity | History, first page | Standalone activity | Cumulative page queries |
| --- | ---: | ---: | ---: | ---: |
| Track | 0.24–0.25 ms | 1.96–2.13 ms | 0.18 ms | 2.35–2.51 ms |
| Album | 0.32–0.33 ms | 2.24–2.36 ms | 0.24–0.25 ms | 3.54–3.84 ms |
| Artist | 0.61 ms | 2.49–2.61 ms | 0.41–0.42 ms | 6.43–6.62 ms |

The cumulative workload runs summary and history and adds related hybrid-time rankings for albums and artists. Summary walks the matching event stream once to calculate duration, dates, interest and civil-day activity. This is backend query work for representative fixture entities. It excludes catalog page loads, browser rendering and mixed scrobbling. Peak benchmark process RSS was 84.8 MiB including database seeding. SQLite used the existing track/time index, the release or artist credit index where applicable, and a temporary sort for chronological ordering. No migration, persistent cache or index was added.

Desktop and mobile Chromium passed demo checks for all three pages, period and scope changes, saved preferences, history pagination, rapid switching and empty results. A separate production-bundle browser test with two synthetic accounts verified preference and display isolation; disposable HTTP tests verified authorization with two actual test sessions. The demo's anonymous user probe and the previously documented theme hydration and chart sizing warnings retain their existing status. Native ARM64 and mixed workloads on Pi 4 remain open.

Next, reuse this scope for historical statistics and Listening Evolution. Reconcile range boundaries and source-filtered repeat detection before offering those selectors on the remaining pages.

## Phase 4.3D · Historical statistics, Evolution and full catalog rankings

### Acceptance and inventory

The four checkpoints `9cfcd07`, `c1e55f2`, `8f6325f` and `fde95b3` were reviewed together. The disposable HTTP and SQLite coverage verifies session-derived ownership, combined-source union, identical timestamps, competition ranks, one contribution per track and current release, and one contribution per credited artist. The artist totals are intentionally non-additive. Entity history, activity and dashboard rank counts agree over identical explicit bounds. The fixtures cover zero versus missing measurements, a release reassignment, source reclassification and an empty personal report. Previous and current Chromium checks cover account-specific preferences, stable catalog titles and artwork, rapid source switching, pagination and the legacy option. The Phase 4.3C measurements above were recovered from the benchmark log. The track, album and artist page flows took 2.35–2.51 ms, 3.54–3.84 ms and 6.43–6.62 ms respectively on that desktop fixture.

Historically, Rewind selected a calendar month, a calendar year or browser-local year to date. Its summary contains instance-wide rankings, first-recorded catalog entities, play counts and estimated time. Its legacy plays-per-day calculation uses elapsed 24-hour blocks. The dashboard activity calendar and entity interest curves already expose scoped historical counts. The full catalog rankings previously called the legacy `/top/*` APIs with browser-local day, ISO week, month, year or explicit timestamp windows. Evolution has duration-aware consecutive repeat runs and local calendar-day totals. Wrapped contains deeper period comparisons, memories, listening intelligence and thresholds used by annual stories. These Wrapped calculations, saved editions, Musical Profile, Album Score, certifications, milestones and Personal Music Charts are outside this integration.

### Personal Rewind and trends

`GET /apis/web/v1/analytics/trends` accepts the shared timeframe, source union, optional `duration_mode` and `step=day|week|month|year`. It additionally accepts `period=ytd`, resolved from January 1 in the server-resolved timezone through the request's current recorded second. Calendar ranges use the first actual instant of each boundary date, including when DST skips local midnight. The response returns exact decimal-string durations, coverage, inclusive epoch bounds, distinct counts, first-recorded counts and ordered nonempty buckets. Dates label the civil bucket start; weeks start Monday. Bucket counts and duration components reconcile with overview and history for identical bounds. An empty period returns an empty series and unavailable duration. A known zero remains zero. Neither offline playback evidence nor elapsed gaps are substituted for recorded chronology.

Rewind requests daily buckets for a month and monthly buckets for a year or YTD. It uses the returned bounds for the related shared rankings. Its personal plays-per-day denominator is the number of local calendar dates in the selected interval, including both boundary dates. A first-recorded track, album or artist has its first event in the selected history during the period. Current release and track-credit associations govern album and artist rollups. An earlier event in an excluded source does not affect those first-recorded counts. These are observations in the available history. The date ranges are shown in the Rewind controls and the trends report labels its timezone. The legacy summary and estimated-time behavior remain available through the instance-wide option.

### Personal Evolution and rankings

The session-authenticated `/apis/web/v1/analytics/repeat-sessions` and `/apis/web/v1/analytics/daily-loops` report only the session owner's selected events. The original endpoints continue to use their instance-wide logic. After excluding other sources, Repeat Sessions applies the existing three-play minimum, track duration plus five-minute grace, ten-minute missing-duration fallback, and conservative same-second collision handling. A selected intervening event still breaks a run. An excluded event can remove an interruption, but the elapsed gap is calculated from the original recorded seconds. Search and date filters run after detection. Date filters select session starts by civil day and leave all-time metrics unchanged for the current source selection. Repeat duration remains an estimated sum of catalog duration and elapsed span remains a separate measure.

Daily Loops counts independent selected events per track and local calendar day. The same-second rule belongs to Repeat Sessions only. The 50-play minimum and inclusive calendar dates remain in place. Fall-back hours are combined in the hourly display; a skipped hour receives no events during the transition. Overview counts and records are calculated across the full selected scope before applying search, date, sort and page controls. Requests cancel on superseded scope and page changes. Selecting another scope resets pagination.

The full artist, album and track rankings retain the existing calendar controls, use the session-scoped shared ranking API and report coverage when ranked by time. The dashboard links pass the resolved snapshot bounds to the corresponding full page. Position in a play-ranked list does not depend on duration mode. Rows and counts can change on a subsequent request if events, classification or catalog credits change. Legacy pages still call `/top/*` in the instance-wide option.

### Verification and performance

The Phase 4.3D regression fixtures cover leap day, ISO weeks, January and December boundaries, DST, same-second events, owner isolation, release corrections, reclassification, missing and measured zero evidence, over-catalog evidence and independent Repeat Session and Daily Loop semantics. Chromium covered 1440 px and 390 px layouts, keyboard selection, refresh, Rewind month and YTD, demo reconciliation, Evolution date filters and full rankings pagination and rapid switching. Existing anonymous demo user, theme hydration and chart sizing browser warnings retain their previous status.

Three measured operations per case on the 260,000-event, 9,000-track Ryzen 7 5800X tmpfs fixture gave the following desktop ranges for combined Navidrome and Spotify. Each case used a seeded database.

| Workload | Time |
| --- | ---: |
| January trends, daily buckets and first-recorded counts | 123–125 ms |
| January Rewind, trends plus three top-five rankings | 230–233 ms |
| All-time Repeat Sessions | 225–235 ms |
| All-time Daily Loops | 257–259 ms |
| All-time hybrid Track rankings, page 10 with 20 rows | 211–218 ms |

Peak benchmark process RSS was 76.3 MiB including setup. Daily Loops allocated about 47 MB cumulatively per operation on this fixture. The January Rewind figure is sequential backend query work. Trend data uses a period scan plus one grouped first/last scan through the cutoff; the isolated plan probes used existing track/time and owner/time indexes. SQLite used the time index to stream Repeat Sessions in chronological order and the owner/time index with a temporary track sort for Daily Loops. No index, cache or migration was added. The synthetic fixture has a distributed catalog and does not model every high-repeat listener or concurrent workload. Native ARM64 and mixed Pi 4 workloads remain open.

Phase 4.3E should independently accept the shared range and ownership rules, reconcile legacy and personal dates around timezone changes, and assess deep ranking pages and Evolution alongside ordinary ingestion on ARM64 before extending additional analytics.

## Phase 4.3E · Cross-page acceptance

**Local verdict** Rankings, entity details, Rewind and Evolution passed independent acceptance of `255b63d..526950a` with the calendar corrections below. The shared owner/source predicate and recorded chronology are ready for Phase 4.4 source-specific certification work. Native ARM64, physical Raspberry Pi storage, actual Navidrome retry behavior and production validation remain release gates.

### Reconciliation and authorization

A single disposable HTTP fixture covers two owners and all three sources. The first listener's leap-day Navidrome + Spotify union has 52 plays, 3 tracks, 2 releases and 3 credited artists. The independently expected totals are 6,180,000 estimated ms, 135,013 measured ms and 6,075,013 hybrid ms. Two of 52 events carry measurements, including a known zero and one value above catalog duration. Navidrome and Spotify alone have 26 plays each. Personal all-recorded adds one unclassified event for 53 plays. The second listener has three measured-zero plays, while the same interval has 56 plays through legacy instance-wide history.

Overview, the activity calendar, hourly distribution, recent listens, paginated history and daily Rewind totals reconcile when requested with the same explicit bounds. The test also checks the Rewind first-recorded rollups against prior scoped history. The equivalent full and dashboard track, album and artist rankings use the same counts and preserve play order under all duration modes. The leading track, release and credited artist contribute 50, 51 and 51 events respectively; those counts agree with entity totals, activity and history. The two one-play tracks share a competition rank and sort by ID. Album-only credit yields an empty personal artist report. Search, ranking page size and top-N cards intentionally show subsets. Independent live requests can use different cutoffs or see intervening database changes. Artist credits are non-additive across artists.

The same fixture has a 50-play repeat run and one qualifying Daily Loop under the combined scope. Including an unclassified same-second interruption splits that run into 3 and 46 attributed repeat plays. The excluded events affect the selected event sequence, while the elapsed gaps remain based on the original timestamps. Daily Loops count both independently addressable events in the same second and keep the 50-play calendar-day threshold. Offline evidence attached to an event on a different day does not change either its recorded day or repeat placement. Catalog and classification corrections update the aggregates while the event IDs, portable identity, replay keys, timestamps, playback durations and offline evidence remain unchanged.

All ten analytics endpoints reject anonymous and API-key-only requests. Report endpoints reject caller-supplied owner IDs. Legacy history, summary, aggregate, ranking and Evolution routes continue to respond with their existing instance-wide semantics. The preference key stays session-derived. Chromium production-bundle fixtures used the same browser for two accounts and two installation keys and verified that source and duration defaults remain independent of each other and of active tab choices. Live browser checks used the synthetic demo at 1440 px and 390 px and covered keyboard selection, dashboard ranking links and exact bounds, navigation, refresh, rapid scope and duration switching, history and ranking pagination, and empty or unavailable results. Existing demo anonymous-user, theme hydration and chart sizing warnings retain their documented status.

### Calendar fixes

- An explicit ISO week 53 now requires a year that actually has week 53. Previously, the 2021 request selected January 3–9, 2022. The scoped API and demo now reject that request and retain the valid 2020 week across the year boundary.
- Personal Repeat Sessions treats a valid date skipped by a timezone transition as an empty history range. Previously, Pacific/Apia on December 30, 2011 resolved to equal timestamps and returned 400. The API now distinguishes equal resolved boundaries from reversed date labels. The personal form sends the labels for server timezone resolution; the legacy form still follows its existing browser-local behavior.

### Desktop measurements

Recovered isolated measurements on the 9,000-track, 260,000-event tmpfs fixture include a 906 ms combined dashboard query flow, 2.35–2.51 ms for a representative track, 3.54–3.84 ms for an album, 6.43–6.62 ms for an artist, 211–218 ms for a deep hybrid ranking page and 230–233 ms for Rewind. The earlier plans and peak RSS are recorded above.

The final mixed HTTP run used the equivalent distribution on an ext4 database on the Ryzen 7 5800X desktop with Arch Linux 7.3.8 and Go 1.27.5. Four authenticated readers each ran three page flows, for 39 successful requests, while a FIFO writer sent 40 synthetic ListenBrainz submissions with a Navidrome-configured test key. Each flow used serial requests for its constituents and overlapped with the other workers.

| Mixed page flow | Observed latency |
| --- | ---: |
| Dashboard, five scoped reads | 1.10–1.24 s |
| Artist entity, history and related rankings | 15.5–39.1 ms |
| Full hybrid track ranking, page 10 | 253–301 ms |
| Trends, rankings, Repeat Sessions and Daily Loops | 840–970 ms |

All 40 submissions returned success and persisted exactly once. Acknowledgement latency was 116.3 ms p50, 142.8 ms p95 and 149.4 ms max. No HTTP 503 contention responses were observed in this run. Peak process RSS was 102.6 MiB including setup. Retained SQLite probes used the owner/time and track/time indexes for scoped scans, temporary grouping/sorting for rankings and Daily Loops, and the time index for chronological repeats. The mixed timings include HTTP and normal catalog resolution. This bounded desktop test establishes neither retry behavior of an actual Navidrome client nor performance on physical Pi storage.

Hall of Fame and certifications, milestones, Musical Profile, Album Score, Wrapped, legacy/public analytics and the separate Personal Music Charts branch retain their existing instance-wide scope. No migration, index or persistent cache was introduced. The full Go suite, focused race tests, frontend test scripts, the calendar suite under America/Santiago, TypeScript, production build and Chromium passed. The optional second demo launch stopped on a port conflict; Chromium used the already-running synthetic demo.

## Phase 4.4 · Source-specific certifications

The global source preference now applies to Hall of Fame Songs, Artists and History, expanded song histories, and track and artist certification boards. Album pages in personal mode show certifications of tracks currently on that release. Album Score has its own methodology and remains instance-wide. The legacy album layout has no album-wide award. The track and artist boards and directory work in legacy instance-wide mode.

The session-only APIs under `/apis/web/v1` are `/analytics/hall-of-fame`, `/analytics/hall-of-fame/history` and `/analytics/certifications/{track|album|artist}/{id}`. [Hall of Fame API details](client/HALL_OF_FAME.md) All three accept the standard repeated `source` filter, use the authenticated owner and return a canonical source selection. Legacy URLs and result shapes remain available. A mixed scope runs the existing award ladder over the union of events. Artist boards count each certified track once per credited artist; album boards use the current release relationship. Collaboration totals are non-additive across artists.

Plays are qualifying recorded events. Listening-time awards always use the current positive catalog duration per listen. The global Estimated, Measured and Hybrid display preference does not change award calculations, dates, ordering or cache keys. Progress remains a lifetime calculation in track/artist/album boards and the directory. Rewind-style date filters in the entity statistics control apply to personal analytics; the separate board is labeled All time. The monthly Hall of Fame tab recomputes held awards and crossings as of the selected month cutoff and uses earlier scoped history for upgrades and progress. It uses the recorded timestamp and includes each event once.

Live awards and their displayed historical dates are derived on read and can change after an import, classification correction, catalog duration change or merge. The reviewed Spotify writer establishes its source on the event. The legacy compatibility importer leaves its events unclassified until confirmation through Listening Sources. Importing or assigning Spotify events cannot advance a Navidrome-only award. Saved Wrapped editions keep their existing snapshot and scope. Dashboard milestones, Musical Profile, Album Score, legacy contexts and live/archived Wrapped retain their previous calculations.

The disposable HTTP checks reconcile Hall rows, historical crossings and entity boards across two owners, source unions and exact play/time boundaries. Tests cover a known measured zero and over-catalog measurements, historical compatibility import followed by explicit classification, Navidrome event insertion, correction and merge behavior, immutable playback/replay evidence, anonymous and API-key rejection, and deterministic pagination. Chromium checked 1440 px and 390 px layouts, keyboard scope control, saved preference refresh, rapid switching, monthly history, entity boards, lazy song histories and empty lists. Changing the global duration caused no certification request and left the time award unchanged.

### Desktop certification performance

Two measured operations per case used the retained 260,000-event Hall of Fame fixture on Ryzen 7 5800X Linux/amd64 with tmpfs. The categorized fixture has 8,190 tracks, 10 tracks per representative release, and combined Navidrome + Spotify selects about 80% of rows.

| Scope query | Plays | Catalog-estimated time |
| --- | ---: | ---: |
| Songs directory, page 2 | 273–274 ms | 475–476 ms |
| Monthly history | 545–575 ms | 575–583 ms |
| One certified track | 2.7–2.8 ms | 2.9–7.6 ms |
| One 10-track release | 22.6–23.1 ms | 24.4–24.6 ms |
| Featured artist with catalog-wide credits | 147–149 ms | 154–155 ms |

Peak process RSS was 173.3 MiB including fixture creation, SQLite caches and all cases. Eligibility used the existing owner/time index and temporary grouping. Crossing lookups and the history probe used the existing track/time index. Catalog duration eligibility joins after grouping listens by track. No migration, extra index or persisted award cache was introduced. Native ARM64 and real mixed storage workloads remain open.

Phase 4.5 audited Personal Music Charts against the accepted scope, calendar and ranking contracts before integrating the separate branch. Chart history definitions and publication gates remain independently reviewable.

## Phase 4.5 · Source-aware Personal Music Charts

Targeted certification acceptance reran the Hall of Fame, scoped track, artist and album boards, threshold/crossing, import/reclassification, merge and Wrapped archive regressions against the Phase 4.4 checkpoint. The existing award calculations and saved editions are unchanged by chart integration.

The target branch imported only the reviewed chart-specific files from `e8b37ca` and `3c3179c` and adapted shared files manually. The original branch and checkout retain their existing commits and data. Weekly Monday-based, monthly and yearly chart keys, completed-period careers, provisional standings, movement, Number Ones, records and races follow the original chart rules. The provisional-only career pagination fix, forced Local timezone formatting and demo validation were retained. The standalone legacy chart endpoint keeps its prior login gate and estimated-time semantics.

Personal charts use one session-derived owner and the shared repeated-source event predicate. The same selection and calendar apply to all views. Credits are counted once per catalog relationship, including full artist credit for collaborators. The first scoped recorded period anchors a career; preceding empty periods contain no retroactive ranks. Recorded seconds govern ordering and calendar membership. Estimated charts keep their positive-duration eligibility. Measured and hybrid charts retain known zero evidence and exclude unavailable totals. Their exact scores reconcile in order and value with the eligible rows of the equivalent full ranking, using sequential chart positions resolved by entity ID. Play-based results are independent of the duration preference.

The existing one-calculation guard is shared across legacy and personal requests. Locally tested mixed HTTP activity included 48 analytics reads and 40 successful scrobbles persisted exactly once with no retryable 503 responses. The guard returned 429 for an overlapping chart request. No migration, index or persistent chart cache was added. The full methodology, query plans and desktop measurements are in [Personal Music Charts](client/PERSONAL_CHARTS.md).

Phase 4.6A completed targeted chart acceptance on disposable SQLite and Chromium. Native ARM64 and mixed Pi 4 workloads remain release gates.

## Phase 4.6A · Chart acceptance and remaining personal analytics

The original chart branch at `3c3179c` remains independent. The integrated backend and UI were compared with the original, including provisional-only career pagination, explicit offsets for server-local cutoffs and invalid-demo-filter handling. Focused regressions and browser checks covered weekly, monthly and yearly calendars, owner and source isolation, exact time ranks, known zero versus unavailable time, Top 100 depth and deterministic ties, movement and re-entries, career pagination, Number Ones, records and race. The weekly chart for 2020 ISO week 53 starts on 28 December and ends on 4 January. The shared calendar API rejects week 53 of 2021. Chart requests continue to use aligned calendar start dates. The legacy chart login gate and shared single-calculation guard passed, and Chromium verified that delayed results cannot replace a newer scoped report.

| Surface | Listening-dependent input | Shared or persisted state |
| --- | --- | --- |
| Dashboard milestones | All recorded plays and accumulated positive catalog duration through the current recorded second. First crossing is the recorded timestamp of the event that meets each existing target. The dashboard period and duration preference are independent. | Derived from current history on every read. Imports, corrections, reclassification, merges or deletion can change the displayed crossing. There is no separate persisted milestone ledger. |
| Musical Profile | Calendar-bounded plays and estimated seconds feed the original genre, mood, decade, age and tempo weights, dayparts, trends and drill-downs. The page has its own play/estimated-time ranking control. | The active local Navidrome metadata snapshot describes shared catalog tracks regardless of their listening source. Tag normalization, fractional shares, optional full-credit ranks, unknown, missing and uninformative fields, original release date precedence and credited artists retain their prior interpretation. Coverage measures usable metadata among selected plays or their catalog estimates. Measured playback coverage is a separate statistic. |
| Album Score | Current release plays through the request cutoff. Revision 1 frequency, track coverage and play balance use scoped plays and per-track counts. All selected played tracks must map to the verified edition. | Edition size, tracklist, metadata provider, catalog relationships and conflict checks stay shared. A verified edition can include unheard tracks. An empty or unscorable result retains the legacy null meaning. |
| Other surfaces | Charts, personal dashboard, history, rankings, entity statistics, Rewind, Evolution, certifications and Hall of Fame use their documented scope rules. | Legacy API paths and now-playing stay instance-wide. Catalog search, artwork, aliases and synced library metadata describe the shared catalog. Admin metadata coverage weights remain instance-wide. At the Phase 4 checkpoint, live Wrapped, Studio previews, annual storytelling and exports still used legacy instance scope. See Phase 5 below for personal Wrapped. |

The new private, session-only endpoints are `/apis/web/v1/analytics/milestones`, `/apis/web/v1/analytics/musical-profile` and `/apis/web/v1/analytics/album/{id}/score`. They accept repeated `source` values and return canonical `sources`; an empty array means all records owned by the session account. Milestones and Profile include their existing fields alongside the array. Album Score returns `{sources, score}` with a nullable score. Personal requests reject a caller-specified owner or duration mode. Legacy endpoints keep their original login gate, payload and meaning. Combined values come from one filtered population, including independent same-second listens. The UI uses account/filter query keys and aborts requests when switching sources or pages. Changing the global duration setting does not trigger a reload for these components.

A disposable two-owner fixture independently verifies exact 100-play and one-hour milestone boundaries, same-second independent events, historical imports and replacements, source reclassification, a 23-hour reporting day, estimated-time credit despite recorded zero or unavailable measured duration, fractional/full genre weights, collaboration credit, unclassified and empty views, and edition scoring after a catalog merge. HTTP tests verify session ownership, anonymous/API-key rejection and legacy response shape. Chromium covers scope and duration independence, reload, rapid cancellation, Profile drill-down and empty results, milestones and Album Score on desktop and mobile. Anonymous demo authentication probes and the previously documented theme hydration and chart sizing warnings retain their status.

### Desktop performance

The 9,000-track, 260,000-event fixture on a Ryzen 7 5800X used SQLite on tmpfs, combined Navidrome and Spotify, and a verified local metadata snapshot. Two runs of two operations per case measured these ranges:

| Workload | Desktop latency |
| --- | ---: |
| Milestone progress and crossings | 157–160 ms |
| Musical Profile, all-time estimated-time genre drill-down | 439–441 ms |
| Musical Profile, calendar-month genre drill-down | 97–99 ms |
| Album Score for one three-track edition | 2.8–3.1 ms |
| Personal overview and milestones, sequential database calls | 413–418 ms |
| Album entity summary and Album Score, sequential database calls | 3.1–3.5 ms |

Peak RSS was 78.3 MiB for the benchmark process, including fixture construction and SQLite caches. Milestones used the owner/time index in recorded order. The Profile plan scanned the catalog and probed the track/time index; Album Score used the release-to-track and track/time indexes. The cumulative cases are database work, excluding the rest of each page, browser rendering and network time. No new migration, index, persisted cache or write path was added.

## Phase 4.6B · Final desktop acceptance

Phase 4 is locally complete. Independent review of `b709bdc..5080db9` confirmed that the added routes derive ownership from the session, canonically combine source filters and preserve legacy instance-wide responses. The original Charts branch remains at `3c3179c`. The focused Charts suite covers its Top 100 boundary, tie ordering, ISO boundaries, provisional standings, movement and careers, race, single-calculation guard and exact measured availability. The production bundle accepted stale-response cancellation and rebuilt the report from the current selection.

Two confirmed defects were corrected. The personal Album page showed an obsolete instance-wide notice even though its Album Score card used the personal API. Musical Profile could reject a real civil day when midnight was skipped, or resolve the wrong boundary when midnight repeated. Profile now resolves both boundaries independently through the shared civil calendar rule. Regressions cover São Paulo's missing midnight, Havana's repeated midnight and the last valid day before Apia's skipped date. Explicitly selecting an entirely skipped custom date still returns an invalid-date error.

The extended disposable cross-feature fixture covers two owners, independent listens sharing a timestamp, Navidrome, Spotify and unclassified events, duplicate source filters, measured zero and absent evidence, and a leap-day boundary. The 52-event combined day has 6,180 estimated seconds and 135,013 measured milliseconds. The full rankings, entity details, history, activity, hourly view and Rewind trends reconcile within that same interval. A separate historical backfill moved lifetime milestones and certification crossings without changing the day's Profile or the weekly standings count. The test reconciles Gold with both the Hall of Fame and its monthly timeline. It checks the 51 plays eligible for Album Score against the verified edition and its 88.0 revision 1 score. Musical Profile accounts for one track with usable tags but no estimated time and preserves fractional and full credit, explicit unknown coverage and collaboration credit. Repeat Sessions and Daily Loops retain their own counting rules and use the same event scope.

The focused tests verify session-only access, account isolation, canonical source unions, rejection of owner-supplied filters, estimated duration by default and fixed achievement metrics. SQLite reported `integrity_check=ok` and zero foreign-key violations on the reconciled disposable database. Full-suite regressions cover portable v2/v3/v4, immutable identities, original and offline timestamps, Spotify import eligibility policies, preserved replay evidence and links, and saved Wrapped archive persistence and legacy results. Experimental Spotify execution still requires explicit opt-in.

Chromium tested the production build against read-only API fixtures at desktop and mobile widths. It exercised personal all-recorded, individual and combined sources, legacy mode, navigation, refresh, keyboard selection, independent active and saved preferences, rapid source switching, cancellation, and loading, error and empty states. Playback evidence and account/installation selection were supplemented with synthetic responses. Real authorization and installation-derived preference namespaces were verified separately with disposable Go HTTP and SQLite tests. The existing demo authentication and theme hydration warnings retain their documented status. The built-bundle browser run also observed the known Recharts sizing warning.

Legacy endpoints and the explicit instance-wide view remain supported. Legacy now-playing, admin metadata coverage and live Wrapped remain instance-wide. Shared catalog records, aliases, search and artwork are independent of the selected listening population. Existing saved Wrapped editions retain their original report scope even when another source is selected. Remaining source-aware work is the separate Wrapped phase. [Wrapped integration readiness](WRAPPED.md#phase-5-source-aware-wrapped-readiness)

### Final mixed workload

On the Ryzen 7 5800X desktop, one HTTP run used the 260,000-event, 9,000-track SQLite fixture on ext4, with 9,000 locally staged metadata records and one heavily played track for nonempty certification results. No live metadata retrieval ran. Seven concurrent read workers each ran three sequential cycles, for 60 reads. A separate writer sent 40 synthetic ListenBrainz submissions with a 30 ms pacing ticker and bounded 503 retries. The SQLite busy timeout was 5 seconds.

| Sequential flow within the concurrent workload | Observed range across three cycles |
| --- | ---: |
| Dashboard overview, activity, hourly, history and rankings | 1.02–1.48 s |
| Entity summary, history and related rankings | 20–45 ms |
| Full hybrid track ranking | 309–416 ms |
| Rewind trends/rankings and Evolution reports | 928–1,233 ms |
| Weekly chart, monthly hybrid chart and chart race | 920–1,237 ms |
| Hall of Fame and monthly award history | 247–354 ms |
| All-time genre and calendar-month mood profiles | 762–1,025 ms |

All 40 acknowledgements matched distinct stored events, with 40 total inserted rows. Scrobble acknowledgement was 117 ms p50, 162 ms p95 and 189 ms maximum. There were zero retryable HTTP 503s and no logged SQLite busy or locked errors. The run did not instrument SQLite lock-wait duration or test a restore maintenance window. Peak process RSS was 144.9 MiB, including fixture setup, SQLite caches and the loopback services. This is one desktop run, without browser rendering, and it uses a single FIFO submitter rather than modeling Navidrome retry behaviour. The individual query plans and isolated report measurements appear in earlier checkpoints.

Reproduce the workload from the repository root:

```sh
KOITO_TEST_ANALYTICS_METADATA=1 go test ./engine -run '^$' -bench '^BenchmarkAnalyticsFinalMixedHTTP$' -benchtime=1x -v
```

Native ARM64 CI, exact-image isolated Pi 4 testing on physical storage, real Navidrome retry behaviour, real Spotify archive ingestion, and production release validation remain pending. Migration 019 and portable history v4 remain current.

## Phase 5.1 · Scoped Wrapped generation

The private `/apis/web/v1/analytics/wrapped` endpoint reuses session-derived ownership, canonical source unions, the shared SQLite predicates and exact duration breakdowns. The annual scan, Evolution scans and lookback use the same selected population with their respective time bounds. Annual totals, local hours and top rankings support estimated, measured and hybrid time. Existing chapter-specific estimates, achievements, Profile and Album Score retain their separate metrics. Fixtures reconcile Phase 4 overview, hourly evidence, rankings, monthly crossings and genre weighting with the same recorded window. Existing instance-wide live reports and owner-managed archived snapshots remain available under their original routes. Studio offers that workflow explicitly alongside personal previews. [Generation contract, performance and Phase 5.2 plan](WRAPPED.md#phase-51--personal-live-generation)

## Phase 5.2 · Saved personal Wrapped editions

The staged preview uses the Phase 5.1 scope and freezes its exact report, source breakdown, measured coverage and metadata in the same SQLite snapshot. A session-bound save promotes the staged row without rerunning analytics. Personal editions use archive v2 in their own table, and legacy APIs retain archive v1. Migration 020 leaves portable history v4 and prior archive payloads intact. The preview API and disposable browser fixture exercise persistence. The normal Studio integrates this API in Phase 5.3. [Archive binding, migration, verification and timings](WRAPPED.md#phase-52--personal-edition-persistence)

## Phase 5.3 · Wrapped Studio and presentation

Studio fixes its own explicit year, scope, duration and ranking when it generates a preview. The owner-bound staged report is used throughout review, presentation, exports and saving. Global source and duration preferences can change without changing the preview or any opened edition. Legacy live reports remain instance-wide. Saved v1 and v2 editions retain their original provenance and use distinct routes over stable IDs. Annual charts, historical song distributions, award thresholds, Profile and Album Score keep their established metrics. The selected duration method applies to annual totals and top rankings with coverage labels. Phase 5.4 completed desktop acceptance. Native ARM64 validation remains open. [Studio lifecycle, chapter definitions and measurements](WRAPPED.md#phase-53--studio-and-presentation-integration)

## Phase 5.4 · Final desktop acceptance

Personal Wrapped reconciled with the accepted Phase 4 overview, hourly, rankings, certification timeline, Profile and Album Score definitions. The production Chromium run independently checked the source-filtered annual dataset and saved report. The reviewed preview, archive and presentation show the same scope and cutoff after global preferences change. Historical charts and the existing chart-based stories retain catalog estimates. No dashboard milestone formula changed. [Browser, archive and export evidence](WRAPPED.md#phase-54--independent-desktop-acceptance)

The mixed benchmark reused the 260,000-event, 9,000-track Phase 4 workload on Linux AMD64 with a Ryzen 7 5800X and a disposable SQLite database in the test environment. It ran live personal Wrapped plus one staged/save/load/delete flow alongside dashboard, entity, ranking, Rewind, Evolution, Charts, Hall of Fame and Musical Profile requests. The two simultaneous saves returned 201 and 200 for the same manifest. The saved report matched the reviewed bytes and the final list contained one edition before explicit deletion.

| Mixed operation | Result |
|---|---:|
| Live Wrapped | 2.88 s |
| Personal staging | 3.28 s |
| Preview GET | 14.6 ms |
| Concurrent promotion responses | 4.49 ms and 4.60 ms |
| Manifest list and full edition GET | 0.37 ms and 11.82 ms |
| Entire dashboard page flow | 1.07–2.10 s |
| Historical page flow | 1.06–1.76 s |
| Charts page flow | 0.96–1.84 s |
| Musical Profile page flow | 0.98–1.57 s |
| Scrobble acknowledgement p50 / p95 / max | 133 / 217 / 304 ms |
| Peak process RSS | 226.4 MiB |

All 40 acknowledgements corresponded to exactly 40 stored events with distinct submission timestamps. There were zero HTTP 503 responses and no logged SQLite busy or locked failures. SQLite returned integrity `ok` and zero foreign-key violations. A separate deterministic HTTP test held both generation slots and verified that the personal live and preview paths return 429 and `Retry-After: 5` under pressure. The mixed test did not instrument lock-wait time, simulate real Navidrome retry behavior, or run the restore maintenance window under this load.

```sh
KOITO_TEST_ANALYTICS_METADATA=1 go test ./engine -run '^$' -bench '^BenchmarkWrappedFinalMixedHTTP$' -benchtime=1x -v
```

### Phase 6 release-validation plan

1. **Candidate CI.** Review the exact candidate commit, run the required CI checks including the fork’s non-publishing native ARM64 Docker smoke, and retain source and workflow evidence. An authorized RC can be published after candidate CI passes. Identify the OCI digest and native ARM64 platform, and test that exact image before final release.
2. **Isolated Raspberry Pi TEST.** Use a separate config directory, volume, port and disposable database or an explicitly approved data copy. Confirm source commit and digest on the Pi. Check free space and peak DB, WAL and staging growth on the actual storage medium. Measure ingestion, analytics and Wrapped together. Run representative Spotify preview, import and atomic portable recovery with storage and contention monitoring. Use a maintenance window for Apply and verify recorded responses and stored events.
3. **Navidrome interoperability.** Verify actual ListenBrainz retry behavior during writer contention and confirm that failures can be reconciled without duplicate events. Independently test authentic soundtrack search, stream playback, track changes and unavailable recordings against an authorized TEST Navidrome library. Synthetic playback supplies no evidence about those deployments.
4. **Upgrade and rollback.** Rehearse migration from the supported source versions on isolated storage. Verify event counts and identities, source classification, credentials, archive v1/v2, and SQLite integrity and foreign keys. Check that a full SQLite backup preserves archives. Rehearse backup-based rollback to a separate path and keep the migrated database for reconciliation. Portable v4 transfers listening history within its documented scope.
5. **Spotify opt-in.** Keep experimental execution disabled by default. After TEST safety, storage and rollback checks pass, request separate authorization for the real Spotify archive. Run a dry preview using the proven owner/account and eligibility policy, reconcile decisions, record a backup and estimated space, and only then run an explicitly approved execution. Reconcile committed events and repeat-import behavior.
6. **STAGING and production approval.** Validate auth, source-specific results, scrobbling, Wrapped and operating recovery in STAGING with the same candidate digest. Record disk and concurrency results. Obtain approval before tagging the final release, publishing or deploying to production. If the image changes after validation, test the replacement candidate digest.

The separate Wrapped Soundtrack Cue Points branch remains an optional feature outside this candidate. Its local commits `521513b` and `c847161` would need a future integration and compatibility checkpoint if selected. Existing soundtrack behavior stays in the release plan. [Candidate operator procedure](docs/src/content/docs/guides/release-candidate-testing.md) · [Versioning](VERSIONING.md)
