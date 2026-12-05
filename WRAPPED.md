# Koito Wrapped

Koito JR v0.5.0 · Target 31 December 2026

I want a musical year-in-review that feels like an experience and shows me what made each year different. Spotify Wrapped inspired the pacing and interaction. Koito uses its own visual identity and the listening history already in the instance. Wrapped has its own route, and Rewind remains available for regular period summaries.

## What works today

- The versioned annual JSON report, download and presentation at `/wrapped` cover annual totals, top-five music rankings, monthly and weekly charts, year bookends, Repeat Sessions, Daily Loops, monthly certification events and fastest first awards by tier. The top five songs get their own countdown, with details and monthly distributions for each song.
- Each chapter has its own composition and palette. Open **Presentation** to hide the application chrome and press Escape or use the exit button to return. Navigate with buttons, chapter dots, arrow keys or a horizontal swipe. Reduced-motion mode skips counter and slide animations.
- The synthetic demo feeds fictional, dated listening history into the same presentation and labels its JSON as synthetic. Koito’s Rewind, Hall of Fame and Listening Evolution views remain separate.

## Feature catalogue

### Annual statistics

- **In the first slice:** Recorded plays, active days, estimated listening time in seconds with hours and minutes in the UI, and unique tracks, artists and albums.
- **Planned:** Average daily listening time, most active day and month, listening streaks, hourly patterns, annual heatmaps, personal records and year-over-year comparisons. Define the average’s calendar-day denominator for complete years and previews.

### Favorite music

- **Implemented locally:** Top five songs, artists and albums by plays or estimated listening time. Songs count down individually from #5 to #1 (or from the lowest available rank), then appear together. The reveals use cover art and individually selected facts.
- **Planned:** Individual artist reveals, artwork collages, artist and album detail distributions, genre and release-decade views where metadata is reliable, and album completion. Separate albums, EPs and singles when release data supports it.
- **Planned:** A transparent Koito Album Score based on listening frequency, track coverage and distribution of plays across tracks. Publish the formula and handle unknown track lists before comparing scores.
- **Inspiration:** Spotify Wrapped, stats.fm, Last.fm Album Quilt and ListenBrainz.

### Listening Evolution

- **Implemented locally:** Longest and top five Repeat Sessions, highest daily play count and top five Daily Loops. The JSON includes thresholds, first and last plays, and hourly counts for qualifying daily highlights.
- **Planned:** Multi-day Obsession Periods, most obsessive month, replay concentration, songs played on the most distinct days, and discovery versus repeat listening. Show personal notes when the notes feature is available.

### Historical charts and personal stories

- **Implemented locally:** Personal monthly and Monday-start weekly top-ten charts for songs and artists, monthly number ones, longest consecutive reign, peak positions, top climbs and leader changes. The chart race has play/pause, a timeline scrubber, and manual period controls.
- **Implemented locally:** Each featured song gets a story grounded in award events, repeat runs, single-day records, chart results, first recorded plays or the monthly distribution. Story selection is deterministic and tries to assign distinct categories across the countdown before repeating an angle. Song details show monthly plays and estimated listening time, both types of certified awards earned during the recap, and replay and chart records.
- **Planned:** Longer-term chart history beyond one Wrapped year and a dedicated historical chart view.
- **Inspiration:** Spotify Wrapped 2026 and Billboard.

### Hall of Fame and certifications

- **Implemented locally:** Monthly Gold, Platinum and Diamond events for play-count and estimated listening-time awards within Wrapped. An independent Hall of Fame view is planned.
- **Implemented locally:** Top five fastest songs to first earn each tier in the selected year. **Planned:** Fastest upgrades, newly discovered tracks that earned awards, first award of the year, most decorated artists, highest multipliers and Road to Diamond.
- **Definition:** Certification speed is elapsed time from the first recorded listen to the actual threshold-crossing event. Use earlier history when a track was first played before the selected year. For upgrades, define and label the interval between awards separately. Reuse the existing [threshold and award engine](internal/db/certifications.go).

### Musical memories and Time Machine

- **Implemented locally:** First and last recorded songs of the selected year with local timestamps. Song stories can also highlight first recorded listens in the year. **Planned:** A dedicated discoveries view, first encounters with favorite artists and each artist’s biggest listening year.
- **Planned:** A defining song, artist or album for historical years, an interactive multi-year timeline, evergreen songs, forgotten and returning favorites, songs still in rotation, On This Day and long-term artist loyalty.
- **Inspiration:** Spotify Time Machine, Last.fm and our own listening-history ideas.

### Musical identity

- **Planned:** Explainable listening archetypes such as Explorer, Loyalist, Obsessive, Night Listener and Album Purist. Your Musical World uses available music metadata and verified listening patterns to inspire visual scenes.
- **Planned:** Genre, mood, decade and tempo stories using the standalone [Musical Profile](ROADMAP.md#musical-profile) analytics. Also planned are listening-weighted release age, Past You Twin comparisons with your prior years, morning versus evening comparisons, Spotify versus Navidrome when source data is reliable, rediscovery suggestions and emerging favorites.
- **Optional later:** A local language model could help word stories. The deterministic analytics calculate all statistics, and the recap works without AI.

### Interactive collectibles

- **Planned:** Top-five artist cards with artwork, rank and annual stats on the front and historical stats and achievements on the reverse. Explore swipeable stacks, flips, holographic effects and optional certification finishes.
- **Planned:** Song and achievement collectibles, individual and full collection exports, and collections from previous years.
- **Inspiration:** Spotify Wrapped 2026 artist cards.

### Interactive presentation

- **Implemented locally:** Responsive guided and immersive presentation, dynamic chapters, animated counters, artwork arrivals, staggered ranking reveals, swipe and keyboard navigation, and reduced motion.
- **Planned:** Artwork collages, richer chart animation and optional automatic progression.
- **Optional later:** Contextual Navidrome background music with an explicit play action, playback indicator, mute, pause, volume and transitions. Slides work silently when a track is unavailable. Verify that playback generates no scrobbles before enabling it.

### Export and archival

- **In the first slice:** Versioned annual JSON download for the separate 2026 Wrapped project.
- **Planned:** Dedicated static compositions and PNG exports in portrait (1080×1920), landscape (1920×1080) and square (1080×1080), multiple final-summary layouts, individual cards, full collections and a ZIP of all slides. Static rendering uses the completed composition so navigation controls and animation frames stay out of exports.
- **Planned:** Historical archive with explicit regeneration after imports or corrections. Store the schema and metric definitions, thresholds, timezone, generation metadata and data coverage with each archived recap.

## Annual contract and architecture

`GET /apis/web/v1/wrapped?year=2026&tz=Europe/Berlin&rank_by=plays` returns schema version **1**. The year defaults to the current year in the selected timezone, and a forced server timezone takes precedence. The supported ranking metrics are `plays` and `time`. The endpoint shares the existing web analytics login gate and sends `Cache-Control: no-store`. The same report feeds the slides and JSON download.

| Metric or field | Definition |
|---|---|
| Annual window | Local 1 January inclusive to the next local 1 January exclusive. Current-year results include recorded seconds through `as_of`. December is part of the window. |
| Completion and coverage | `calendar_year_complete` says whether the calendar window has ended. `history_coverage` is `unknown` because Koito cannot infer whether older history is complete. |
| Plays and active days | Stored listens in the window and distinct local calendar dates with at least one listen. Existing instance visibility rules apply. |
| Estimated listening | Sum of positive catalog track durations, once per recorded play. `plays_with_known_duration` shows coverage. Missing durations contribute zero and are omitted from time rankings. |
| Unique counts and rankings | Distinct Koito track, release and credited artist IDs. Each credited artist gets the full play in artist rankings. Total plays count the event once. Tied ranks sort by entity ID for a stable top five. |
| Listening Evolution | The recap detects runs using only listens inside its annual window. A run crossing New Year can appear as separate pieces if each qualifies for three consecutive plays. Daily Loops require 50 plays of one track on the same local date by one listener. Both use the standalone detection rules within that window. |
| Certification events | Count every threshold crossing in its local calendar month for each metric and tier, including upgrades. Fastest awards rank one result per track and tier if its first crossing of that tier occurred in the selected year. Speed starts at the first stored listen, including earlier years. Ties use track ID. Time awards use current catalog duration, so later metadata or history corrections can change historical results. |
| Historical charts | `historical_charts` contains monthly and weekly top-ten frames for songs and artists and deduplicated name and artwork catalogs keyed by ID. Period dates are local, with an exclusive end date. Weekly frames start on Monday and clip at the selected year boundaries. Current-year charts stop at the current period and flag it as partial, including its standings through `as_of`. Both rankings use the selected metric, break ties by lower entity ID, and credit every artist on a track. |
| Chart highlights | Peaks retain the earliest best rank for published and featured entities. Climbs compare the full ranks of the same entity in consecutive periods and keep up to five improvements that land in the top ten. Leader changes compare adjacent periods with leaders. An empty period breaks a reign and has no number one. The earliest equal-length reign wins. |
| Bookends | `bookends.first` and `bookends.last` identify the first and last stored plays inside the annual window. The lower track ID breaks timestamp ties. Both are null for an empty year. Look up their titles and covers in `historical_charts.track_catalog`. |
| Song details | `song_details` is keyed by featured track ID. It includes 12 local-month counts and catalog-duration estimates, the first-ever recorded play timestamp where available, and annual award summaries with crossing dates. Biggest days count one track per listener per local day. Longest consecutive runs use the existing gap and interruption rules with a minimum of two plays and clip at the year bounds. Both can be below the standalone Daily Loops and Repeat Sessions thresholds. Tied records use the earliest date or start time. |
| Sources and artwork | `dataset` distinguishes recorded from synthetic history. Artwork paths are Koito references. A consumer of the JSON resolves relative artwork against its Koito instance or supplies its own assets. |

The [annual contract](internal/db/wrapped.go) and [SQLite reader](internal/db/sqlite/wrapped.go) share one read transaction for a consistent recap. Totals, chart buckets, and bookends share the annual listen scan. Evolution keeps its year-bounded scans and reports below-threshold details for the featured tracks in the same passes. The award query reads older listens only for the songs played that year to establish where their thresholds were crossed. It consumes events per track and keeps at most five entries per award ranking. Large histories can still increase query time, especially when many songs were already in heavy rotation before the selected year. Benchmark a representative disposable dataset on Pi 4 before release. The new JSON fields extend schema version 1. This increment requires no database migration or external service.

## Spotify history and data quality

The [current importer](internal/importer/spotify.go) reads an entire JSON file into memory, keeps `trackdone` rows, and uses whole seconds from `ms_played` as catalog duration input. Koito stores a client label on the listen, but the listen has no measured-duration field. The [ingest key](internal/db/sqlite/listen.go) currently ignores a second row with the same Koito track and Unix second.

Keep the initial Wrapped work independent of the requested Spotify archive. The source work should profile representative large JSON fixtures, stream input, define which events qualify, preserve original per-listen milliseconds and stable provenance, and add source filters. Plan idempotent imports and a dry-run reconciliation report before any database migration. Match recordings using stable identifiers or reviewed evidence so alternative versions and remixes retain distinct identities. Preserve unmatched entries for review. Where an original archive is unavailable, show catalog-based estimates and incomplete coverage clearly.

## Development phases

1. **Foundation, implemented locally.** Contract v1, annual totals and top rankings, reusable chapters, synthetic demo and responsive navigation.
2. **More listening stories, in progress.** Evolution highlights, annual award events and speed are implemented locally. Annual activity and discoveries remain planned. Validate Pi 4 query cost before adding more chapter queries.
3. **Interactive expansion, in progress.** The charts, interactive race and per-song stories are implemented locally. Time Machine, collectibles and optional Navidrome audio remain separate slices.
4. **Static export and archive.** Render and export finished compositions, then add recorded recap versions and explicit regeneration.

Keep v0.5.0 focused on a usable private recap. The full catalogue is the longer-term direction. Private comparisons use your own history. Configurable Listening Evolution thresholds are a separate roadmap follow-up.
