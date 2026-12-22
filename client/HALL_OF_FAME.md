# Hall of Fame

Open Hall of Fame from the trophy icon in the sidebar, or `/hall-of-fame`.
The default Artists tab combines every artist with at least one currently
certified song. Songs lists the certified tracks themselves. The Plays / Listening
time switch selects which award category the lists, counts, filters and histories use.

- Global counters show certified songs, credited artists, and songs by current tier.
  Search and tier filters do not change those counters.
- Each song counts once under its current certificate. A collaboration counts
  once for each credited artist, so artist totals can exceed the song total.
- In Plays mode, existing 200/400/1,000-play rules and 200-play steps apply. A song at 1,200
  plays is currently 3× Platinum, with its earlier Diamond in its track history.
- In Listening time mode, Gold requires 500 estimated minutes and Platinum 1,000.
  Diamond repeats every 2,500 minutes (2× Diamond at 5,000, and so on). The award date is the
  recorded listen that first crosses that threshold.
- Gold/Platinum/Diamond filters match the current tier. Artist filters include
  artists with at least one song in that tier; their breakdown still shows all
  their certified songs. Count sorting uses the selected tier when filtering.
- Song search matches titles or artist names; artist search matches artist names.
- Sort by count (artist certified songs / song plays), name, or date, ascending
  or descending. Songs can sort by estimated time in Listening time mode. Artist dates show the latest current award across all tiers.
- Results use 20 entries per page. Equal sort values use ascending IDs for stable
  pagination. Filters, tabs, sorting and pages are stored in the URL for browser
  navigation and sharing. Changing filters resets to page one.
- Dates use browser-local time. Expand a song's history to see its first and
  current certifications and every award in between, newest first. A search
  returning one song opens its history automatically. History loads on demand
  from the existing track certification endpoint.

The **History** tab adds a monthly calendar and a paginated timeline for both
award metrics. Monthly totals, previously held awards, the most decorated
artists and fastest first upgrades use the selected month. Progress lists use
recorded listening through that month’s cutoff. The combined dashboard counts
the award events once, while each credited collaborator receives artist credit.
[Methodology and tie-breaking](../WRAPPED.md#certification-analytics)

The read-only `GET /apis/web/v1/hall-of-fame/history` endpoint accepts
`month=YYYY-MM`, `tz`, `metric=plays|time` and `page`. It defaults to the
current local month, plays and page one, and uses the standard web login gate.

The read-only `GET /apis/web/v1/hall-of-fame` endpoint is protected by the existing
login gate. Query parameters: `metric=plays|time` (defaults to plays),
`view=artists|songs`, `q` (up to 200 Unicode code points),
`tier=gold|platinum|diamond` (omit for all), `sort=count|name|date`,
`order=asc|desc`, and `page` (1–1,000,000). Defaults: artists, count, descending,
page one. Out-of-range pages are clamped to the final available page.

The database counts plays before joining artist credits. Within the same read
transaction, an indexed lookup finds the award date. Play awards are at most 199
listens back from the latest eligible listen. Time awards look up the first listen
that reaches the threshold using the stored track duration. A single timestamp cutoff
excludes future-dated listens from both counts and award dates. The browser loads
one page per request and does not poll. No migration or response cache is needed.
Imports, deletions and metadata corrections are reflected on the next page load.

Synthetic development mode supports the page without accessing real listening data:

```sh
cd ~/Projects/Koito/client
VITE_KOITO_DEMO=true corepack yarn dev --host 127.0.0.1 --port 5187 --strictPort
```

Validation:

```sh
go test ./...
go test ./internal/db/sqlite ./engine/handlers -run HallOfFame -race
cd client
corepack yarn test:hall-of-fame
corepack yarn typecheck
corepack yarn build
```

Run the benchmark from the repository root.

```sh
GOMAXPROCS=2 go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkHallOfFame$' -benchtime=9x
```

The fixture uses Koito's migrations and creates disposable SQLite files with WAL,
a long tail of less-played tracks, several award tiers and shared artist credits.
The numbers below are Go store call averages on an AMD Ryzen 7 5800X, in
milliseconds per request (original query → indexed lookup). The first load opens a
fresh SQLite connection. Other operations reuse a warmed connection.

| Listens | Initial Artists | Songs by date | Artist search + Gold | Songs page 3 |
| ---: | ---: | ---: | ---: | ---: |
| 40,000 | 55.5 → 7.3 | 54.0 → 6.2 | 54.0 → 6.3 | 54.0 → 5.8 |
| 160,000 | 233.6 → 27.9 | 229.9 → 24.7 | 230.4 → 24.2 | 229.6 → 23.9 |
| 640,000 | 957.0 → 105.4 | 932.8 → 99.9 | 923.2 → 99.8 | 928.4 → 99.2 |

The temp files were on tmpfs. The benchmark excludes HTTP, rendering, physical
disk I/O and concurrent ingestion. Work still grows with the amount of recorded
history, since each request recalculates all-time counters. Measurements on
Raspberry Pi hardware remain outstanding.

## Personal source scope · 20 December 2026

The global source selector switches between instance-wide awards, personal
all-recorded awards and a personal source selection. A combined selection
counts the union of matching events under one award ladder. The active source
is shown in the Hall of Fame, including History, and on entity boards. The
directory's counters cover the selected lifetime scope regardless of list
filters.

Plays use recorded event counts, with Gold at 200, Platinum at 400, Diamond at
1,000 and one award per completed 200-play step. Listening time uses current
catalog estimates, with Gold at 500 minutes, Platinum at 1,000 and a Diamond
award every 2,500 minutes. Estimated, Measured and Hybrid preferences apply
to personal listening analytics; certification listening time always uses the
catalog estimate. A track without valid catalog duration still earns play
credit.

Albums in personal mode list song awards on the current release. This uses the
existing song thresholds. Artist totals count the current tier once per
credited song. Monthly history derives held awards, crossings and progress
from the selected history through the month cutoff. Current and historical
award views are computed from recorded events and current catalog
relationships. Historical imports, corrections and track merges can change
the calculated view. Saved Wrapped archives preserve their original data and
scope.

Session-only endpoints under `/apis/web/v1`:

- `/analytics/hall-of-fame` uses the directory filters above.
- `/analytics/hall-of-fame/history` uses the month, timezone, metric and page filters above.
- `/analytics/certifications/{track|album|artist}/{id}` accepts `metric=plays|time`.

Each accepts repeated `source` values. The server takes ownership from the
session and includes canonical `sources` in the private, non-cacheable
response. Omitting `source` on these endpoints selects the session owner's
entire history. The existing instance-wide endpoints retain their defaults
and response shapes.
