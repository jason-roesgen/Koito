# Personal Music Charts

Last updated 20 December 2026 · Phase 4.6A independent acceptance.

Open **Charts** in Koito, or visit `/charts`. Each combination of songs, artists or albums, weekly, monthly or yearly periods, and recorded plays or a listening-time methodology has an independent chart history within the selected source scope. Standings, Records, Number Ones and Race use the same selectors. Expand **Chart History** on an individual song, artist or album to see its career and follow a date back to the full chart.

## Methodology revision 1

- Weekly charts start on Monday and end the following Monday. Monthly and yearly charts start on the first day of their month or January 1. Starts are inclusive and ends exclusive. Dates are local to the browser-selected timezone, with Koito's forced timezone taking precedence. A week spanning New Year remains one weekly chart. Wrapped uses annual frames clipped at the recap's year boundaries.
- Recorded plays count each qualifying listen for its song and album. Every credited artist gets a full artist credit, including on collaborations. Charts do not change global listen totals. Estimated listening time sums positive stored track durations in seconds. Unknown or non-positive durations retain play credit and contribute zero seconds. Estimated-time charts require positive credited catalog duration, as before. Personal measured charts sum actual measured milliseconds and admit a known zero as evidence. Hybrid uses measured milliseconds where present and positive catalog estimates for events without measurements. Both exclude entities without evidence for that metric. The browser shows measured coverage for personal listening-time charts. Changing the duration preference leaves play-based charts and careers unchanged.
- Rank by the selected metric descending, then by Koito entity ID ascending. Each period has up to 100 sequential positions. Pagination and the race's top 10 are display choices.
- Movement compares the immediately preceding calendar period. Numeric climbs and falls require a Top 100 position in both periods. A first recorded appearance is a debut. A charted entry returning after at least one absent period is a re-entry. An exit retains the previous rank. An empty period breaks chart runs and no leader is assigned to it.
- Peak is the lowest rank, retaining the earliest period on ties. A period on chart counts one appearance. Consecutive runs end with any absence and a No. 1 reign also ends when rank changes. The archive lists each leader with its consecutive reign length through that period. The career graph and period list show breaks in chart and No. 1 runs.
- Standings peaks and period counts use completed periods through the selected chart. All-time records and career totals use completed periods only. Current period positions and movements are provisional as of the response timestamp. Current career runs refer to the latest completed period. A provisional leader can show its provisional reign length in the archive or career history with a provisional label.
- All-time records keep all ties and sort them by record date and then entity ID. Repeated record-setting movements and separate tied reigns can be shown independently. A recorded chart debut may follow the first listen and can move earlier after an import.
- Results are recalculated from current listening data and catalog information. Imports, deletions, duration corrections and credit changes can change historical results. Chart-specific persistent snapshots and caches are outside this revision.

## Web API

`GET /apis/web/v1/charts` uses the existing analytics login gate and instance-wide history. Personal scope uses the session-only `GET /apis/web/v1/analytics/charts` with the same view parameters and repeatable `source` values. It returns canonical sources and the duration mode. An empty source list selects the signed-in listener’s complete recorded history. It returns `methodology_revision`, `timezone`, `as_of`, current and earliest recorded period starts, page and total, output frames or records, and a compact catalog keyed by entity ID. History also returns a completed-period career summary, with optional `provisional_appearance` indicating a current Top 100 appearance even when that period is on another page. A frame gives local start and exclusive end dates, a provisional flag and its ranked rows. The existing `estimated_seconds` field always remains estimated seconds. Personal listening-time rows additionally carry the exact duration breakdown and coverage. Missing ranks indicate an absent entry or prior position, with rank zero reserved for exit rows. Empty periods have empty rows.

With `KOITO_FORCE_TZ=Local`, Koito uses server-local calendar boundaries and sends the server-local offset in `as_of`. The live cutoff displays that wall time and offset.

| Parameter | Values |
|---|---|
| `kind` | `songs` (default), `artists`, `albums` |
| `period` | `weekly` (default), `monthly`, `yearly` |
| `rank_by` | `plays` (default), `time` |
| `duration_mode` | Personal endpoint only. `estimated` (default), `measured`, `hybrid`. Effective only for `rank_by=time`. |
| `view` | `standings` (default), `history`, `records`, `leaders`, `race` |
| `tz` | IANA timezone. Forced server timezone takes precedence. |
| `at` | Standings period start, defaulting to the current period. |
| `from`, `to` | Inclusive display range for history, leaders and race. Supply period starts in `YYYY-MM-DD` form. Race defaults to up to 24 periods and allows up to 60. A history `to` also sets the career cutoff. |
| `id` | Positive Koito entity ID required for history. An ID without a chart career returns empty appearances. |
| `movement` | Standings filter `up`, `down`, `same`, `new`, `reentry` or `exit`. Omit for all ranked entries. |
| `page`, `limit` | Page from 1 to 10,000, limit from 1 to 100. Default 1 and 25. History and leaders paginate periods newest-page first, then return the page in chronological order. |

Invalid parameters return HTTP 400. An overlapping chart calculation returns HTTP 429 with `Retry-After: 1`. Calculations exceeding 20 seconds return HTTP 503. Chart requests have no persistent side effects. Each scope calculates its own standings and careers. Combined sources select the union before ranking. Both endpoints share one process slot.

## Query strategy and validation

SQLite streams events in recorded order. Personal charts use the existing owner/time index, with source filtering before catalog attribution. A chart needs a single history stream over its calculation window, plus a first-listen lookup and batched metadata for displayed rows. Careers, Number Ones and records include preceding scoped periods for consecutive runs, debuts and re-entries. Races scan only the requested range. The 100 positions, maximum 60 race periods, single concurrent calculation and 20-second deadline stay in place. Wrapped retains its existing calculation and snapshots.

Run the desktop database and HTTP workloads from the repository root:

```sh
go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkAnalyticsOverview$/^charts$' -benchtime=1x -v
go test ./engine -run '^$' -bench '^BenchmarkAnalyticsMixedWithChartsHTTP$' -benchtime=1x -v
```

Two desktop database operations per case on the reused 9,000-track, 260,000-event Ryzen 7 5800X fixture gave these ranges. Combined scope was Navidrome + Spotify.

| Chart query | Time |
| --- | ---: |
| Weekly plays | 268–283 ms |
| Monthly hybrid artist standings | 330–353 ms |
| Yearly measured album standings | 217–245 ms |
| Weekly song career | 223–237 ms |
| Weekly Number Ones | 214–219 ms |
| Weekly estimated album records | 245–261 ms |
| 60-week hybrid race | 312–319 ms |

Peak benchmark RSS was 81.2 MiB including the tmpfs fixture. SQLite used the existing owner/time/track index for the earliest-event lookup and chronological stream, with track primary-key catalog lookup. The desktop ext4 mixed HTTP run completed 48 authenticated reads alongside 40 successfully acknowledged and exactly-once persisted synthetic scrobbles. A three-request chart flow took 921–1,133 ms under that workload. Scrobble acknowledgement was 156.6 ms p95 with no HTTP 503 responses. Peak process RSS was 115.5 MiB. The shared guard test verified a concurrent scoped request returns retryable HTTP 429 while a legacy calculation holds the slot. Native ARM64, real Navidrome retry behavior and an isolated Pi 4 workload on physical storage remain open.

## Phase 4.6A acceptance

The original standalone branch was compared against the integrated API and browser implementation. The focused suites rechecked the legacy login gate, authenticated owner/source isolation, exact time scoring, stable chart movement and career calculations, provisional-only pagination, and the shared calculation guard. The 2020 week 53 chart spans 28 December through 3 January. Its exclusive end is 4 January. Charts take an aligned date key and the shared numeric ISO-week selector accepts 2020 week 53 and rejects 2021 week 53. Desktop and mobile Chromium rechecked scope switching, cancellation, career pagination, records and race controls. No chart methodology or limits changed. Phase 4.6B rechecked chart requests on the production frontend and included weekly standings, monthly hybrid standings and the race in the final mixed desktop workload. Native ARM64 and physical Pi 4 verification remain open. [Final desktop acceptance](../ANALYTICS_SCOPE.md#phase-46b--final-desktop-acceptance)

## Synthetic demo

Start from `client/` with `VITE_KOITO_DEMO=true corepack yarn dev --host 127.0.0.1 --port 5218 --strictPort`, then visit `http://127.0.0.1:5218/charts`. Use an early date such as 2000 to see an empty chart, or use the current period for provisional standings. To compare metrics, open a chart with an unknown-duration track or choose a week with collaboration plays. Browse the Number Ones archive and click through to a chart or song. Open Race, select a range, then try Play, Pause, Restart, speed and the timeline. Entity chart history can be opened directly from any standings row.
