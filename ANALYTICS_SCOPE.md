# Source-aware analytics

Phase 4.1 adds a personal dashboard overview and preserves the existing instance-wide dashboard as the default. It requires no schema migration. The existing migration 019 and portable history v4 remain in use.

## API and authorization

- `GET /apis/web/v1/stats?period=all_time` keeps its existing response, date behavior and login gate. With the login gate off, legacy reading endpoints can be public. With it on, their existing session and API-key rules apply. Signing in does not change legacy statistics to personal totals.
- `GET /apis/web/v1/analytics/overview` requires a session and reads only the authenticated listener's events. An omitted `source` selects all that owner's recorded sources, including unclassified history. Repeat `source` for a union, for example `?source=navidrome&source=spotify`. Accepted identifiers are `navidrome`, `spotify` and `unknown`. Duplicate values within the bounded request are canonicalized. Invalid sources and unexpected query fields, including owner IDs, return HTTP 400. An administrator receives their own overview. An API key alone does not grant access.
- The overview accepts a rolling `period` of `day`, `week`, `month`, `year` or `all_time` using the existing period helpers. It also accepts a paired inclusive `from` and `to` in recorded Unix seconds in place of a period. Active days and streaks both use the same event window and local civil dates, following the normal request timezone resolution. Legacy activity keeps its existing definitions.
- The overview returns distinct track IDs, album IDs and artist credits, without multiplying plays or estimated seconds by collaboration credits. It returns sorted `sources`, whole `minutes_listened`, precise `estimated_seconds` and `measured_events`, plus scoped active days, streak and averages. An empty scope returns zero counts and averages. Responses are private and non-cacheable.
- `GET /apis/web/v1/analytics/preference-key` returns a browser namespace derived from the existing installation identifier and authenticated account identity. It takes no ownership input and does not expose the database origin or any credentials.

The reusable `db.AnalyticsScope` has a validated owner and optional source union. The HTTP handler derives the owner from the session. SQLite applies one parameterized event predicate to both aggregate and calendar queries inside a read transaction. Source classification uses `listens.source`. Raw client strings, ingestion methods, account namespaces, portable IDs and replay keys play no part in filtering. Catalog corrections affect current catalog aggregates and source reclassification affects what appears in each scope.

## Selector and browser preferences

The global toolbar offers the instance-wide legacy view, all of the signed-in listener's events, each registered source and each two-source combination. The personal all-recorded view includes the union of all three sources. Individual scopes stay selectable when empty, so people can distinguish an empty source from a removed source. Unsupported stored values fall back to the saved valid choice or the instance-wide default.

The current choice lives in session storage and survives in-app navigation and refresh. **Save as default** explicitly updates local storage for that browser. **Use default** restores the saved selection without changing it. The namespace distinguishes accounts, database installations, browser origins and demo fixtures. A username change starts a fresh preference namespace. Browser preferences do not sync across devices or profiles. When browser storage is unavailable, the current selection works in memory.

The dashboard overview card shows the applied source and offers its own period control. The dashboard's activity, recent history, rankings, milestones and hourly charts retain instance-wide results. Other pages say that their analytics are instance-wide. The selector carries its choice across those pages.

## Query inventory and next checkpoints

| Surface | Phase 4.1 boundary and integration |
| --- | --- |
| Dashboard | `/stats` and `/summary` use `counts.go`, catalog counts and activity queries. Only `/analytics/overview` uses owner and source together. `/top/*`, `/listen-activity`, `/listening-by-hour` and `/first-activity` retain their existing instance scope. |
| Artist, album and track detail | Entity totals, interest, rankings and history in `artist.go`, `album.go`, `track.go` and `counts.go` start from instance-wide listens and join the shared catalog. Scope the listens before credit expansion. Artwork, aliases and catalog records are shared. |
| History and calendar | `/listens`, calendar activity and Rewind use recorded timestamps. Apply access scope to both row queries and pagination totals or calendar aggregates. Keep timestamp precision and existing stable event ordering. |
| Hall of Fame and certifications | Instance-wide. Apply one scope to threshold crossings, rankings, historical dates and progress. Keep existing play and estimated-time thresholds. |
| Evolution, Musical Profile, Album Score | Their listening queries start from instance history. Repeat/session logic already separates owner streams, but the report covers all owners. Apply an explicit scope before grouping, then preserve existing date boundaries, credits and metric rules. |
| Live Wrapped and saved editions | Live reports use instance history. Saved edition CRUD is owner-scoped, but saved datasets reflect the original report scope. Phase 5 can attach an explicit scope to future editions and must leave prior data intact. |
| Personal Music Charts | Separate branch. Its first-date query and period scan feed standings, charts and movement. Bind the same scope to both before ranking and preserve ties, calendars and catalog estimates. The branch was inspected locally and remains independent. |

Start the next checkpoint with the other dashboard cards and the listening-history list, including its paging totals. Add rankings and calendar endpoints together so a page's counts and time windows agree. Follow with scoped detail, award and Evolution reports. Reuse scoped event predicates, and keep legacy access as a distinct, documented API path. Shared catalog mutations, instance-wide analytics and archive contents still require additional privacy work before independent multi-user hosting. Source filtering is independent of authorization.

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
