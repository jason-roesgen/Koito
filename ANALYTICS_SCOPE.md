# Source-aware analytics

Last updated 19 December 2026.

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

The personal dashboard period controls the overview, calendar and recent listens. The full history page uses the global source and its own URL date filters. Changing source resets history to page one. Query keys identify account, source and filters, and requests consume cancellation signals. Event deletion continues through the existing authorized event-ID API. Successful deletion refreshes the affected statistics and listings. Rankings, milestones and hourly charts retain instance-wide results. The legacy now-playing indicator appears in instance-wide recent history. Other analytics pages retain their instance-wide scope.

## Query inventory and next checkpoints

| Surface | Phase 4.1 boundary and integration |
| --- | --- |
| Dashboard | `/stats` and `/summary` use `counts.go`, catalog counts and activity queries. The separate analytics overview, activity and recent-history reads apply owner and source together. `/top/*`, `/listen-activity`, `/listening-by-hour` and `/first-activity` retain their existing instance scope. |
| Artist, album and track detail | Entity totals, interest, rankings and history in `artist.go`, `album.go`, `track.go` and `counts.go` start from instance-wide listens and join the shared catalog. Scope the listens before credit expansion. Artwork, aliases and catalog records are shared. |
| History and calendar | `/listens`, calendar activity and Rewind use recorded timestamps. The dedicated history and activity APIs apply one scope to page rows, totals and calendar counts. Rewind and media detail remain instance-wide. |
| Hall of Fame and certifications | Instance-wide. Apply one scope to threshold crossings, rankings, historical dates and progress. Keep existing play and estimated-time thresholds. |
| Evolution, Musical Profile, Album Score | Their listening queries start from instance history. Repeat/session logic already separates owner streams, but the report covers all owners. Apply an explicit scope before grouping, then preserve existing date boundaries, credits and metric rules. |
| Live Wrapped and saved editions | Live reports use instance history. Saved edition CRUD is owner-scoped, but saved datasets reflect the original report scope. Phase 5 can attach an explicit scope to future editions and must leave prior data intact. |
| Personal Music Charts | Separate branch. Its first-date query and period scan feed standings, charts and movement. Bind the same scope to both before ranking and preserve ties, calendars and catalog estimates. The branch was inspected locally and remains independent. |

Start the next checkpoint with duration intelligence on the reconciled overview and activity populations. Keep estimated time as the existing default, expose measured coverage, and verify measured zero and hybrid fallback against identical owner/source/date scopes. Then extend scope through rankings and calendar views together. Follow with scoped detail, award and Evolution reports. Reuse scoped event predicates, and keep legacy access as a distinct, documented API path. Shared catalog mutations, instance-wide analytics and archive contents still require additional privacy work before independent multi-user hosting. Source filtering is independent of authorization.

## Duration and chronology

The dashboard uses catalog-estimated time. Future duration modes should be explicit per request and reported in the response:

- **Estimated** sums positive catalog seconds for every eligible event with a known catalog duration.
- **Measured** sums known measured milliseconds. Zero is observed evidence and counts toward coverage. If no measurements exist, the measured total is unavailable.
- **Hybrid** uses measured milliseconds where present, including zero, and valid catalog estimates for missing measurements. Responses should report the measured and estimated contributions and the count with neither.

Measured coverage is the number of eligible events with non-null `measured_ms` divided by the total eligible events in the same scope and time range. Coverage for an empty denominator is unavailable. The new API exposes the count for this definition and keeps the selected metric fixed to estimated time. Display units should be explicit, with rounding deferred to presentation. No certification thresholds or metrics change.

Recorded timestamps continue to determine chronology. A future offline chronology option would need an explicit policy for validated offline timestamps, unknown timing meaning, fallback to recorded time and historical day boundaries. Keep that choice out of event identity and replay evidence.

## Local performance and checks

The disposable benchmark uses 260,000 events, two owners, 9,000 tracks, 3,000 albums and 1,200 artists. Five iterations per scope on Linux AMD64 with an AMD Ryzen 7 5800X measured approximately 392 ms for the existing instance-wide stats calls, 309 ms for personal all-recorded, 186 ms for Spotify and 276 ms for Navidrome. Legacy calls include all owners and legacy calendar rules. The filtered scans use the existing `idx_listens_owner_time_track` index for owner/time and apply source as a residual predicate. SQLite uses a temporary B-tree for the track grouping. This adds no persistent index or write-path work. Each request holds a read snapshot while both aggregates run, with a 15-second database request deadline. Open the possibility of a source-specific index only after measuring selective scopes and concurrent ingestion on the target hardware.

Peak benchmark process RSS was 83.1 MiB, including setup and all query cases. Go allocations per scoped query ranged from about 0.7 to 3.4 MiB. These desktop measurements use a disposable tmpfs database and do not establish Raspberry Pi performance. The benchmark is reproducible with `go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkAnalyticsOverview$' -benchtime 5x -benchmem -v`.


## Activity and history acceptance

The foundation review confirmed server-derived owner scope, validated canonical unions, inclusion of unknown events in all-recorded totals, and legacy endpoint compatibility. Preference keys isolate accounts and installations. Current and saved choices use separate browser stores, invalid stored selections fall back, and the demo has a separate namespace. The preference load and scoped query responses use request cancellation and keys that prevent reuse across active scopes.

History counts and page membership share a SQLite snapshot and event predicate. Pages sort by recorded seconds, fractional nanoseconds and event ID, with oldest/newest direction applied to the full tuple. Calendar days count the same recorded events in the configured civil timezone. The activity API totals cover the entire selected interval; its graph returns up to 252 days ending at the range cutoff, and narrower screens show fewer columns. For longer periods the visible cells therefore cover only part of the total. The calendar streak is the run ending on the last day or the preceding day if the last day has no plays. The overview's longest streak is a separate measure. Separate requests can reflect new scrobbles or different rolling cutoffs. Compare reports with identical explicit bounds for exact reconciliation.

Disposable database tests reconciled counts and ordering across a leap day, DST transition, year boundary, identical recorded seconds, an empty period, multiple owners and source reclassification. HTTP tests covered owner isolation and rejects for anonymous or caller-supplied owner requests. Chromium checked keyboard switching, desktop and mobile layouts, navigation, refresh, saved defaults, rapid switching with a deliberately delayed response, empty results and page reset. Its independent demo check counted 130 events in each of the overview, activity and history APIs for one combined-source window. The early theme background script's hydration warning and the chart sizing warning both reproduced on `333f956`, before Phase 4.1.

On the 260,000-event disposable benchmark, five iterations averaged 87 ms for a 30-row Spotify history page at page 1, 255 ms at page 1000, and 100 ms for Spotify activity. History times include the pagination total; Go allocation was roughly 88–105 KB per page and 754 KB per activity response. The whole benchmark peaked at 81.4 MiB RSS, including setup and all query cases. SQLite used the existing owner/time/track index for count, page and calendar scans and a temporary B-tree for the final two sort keys on tied timestamps. No migration or index was added. Deep offset pages still cost more and these desktop measurements do not establish Raspberry Pi performance.
