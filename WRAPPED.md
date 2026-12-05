# Koito Wrapped

Koito JR v0.5.0 · Target 31 December 2026

I want a musical year-in-review that feels like an experience and shows me what made each year different. Spotify Wrapped inspired the pacing and interaction. Koito uses its own visual identity and the listening history already in the instance. Wrapped has its own route, and Rewind remains available for regular period summaries.

## What works today

- The first slice provides a versioned annual JSON report, a download, and an interactive presentation at `/wrapped`. It includes calendar-year selection, annual totals, play-count and estimated-time rankings for the top five songs, artists and albums, an animated intro and finale, and chapter navigation by button, arrow keys and swipe. Reduced-motion mode keeps chapter changes immediate.
- The synthetic demo runs the same presentation with fictional listening history. Its JSON identifies the dataset as synthetic.
- Koito already has yearly and year-to-date Rewind, calendar rankings, hourly activity, play-count and listening-time certifications, historical award dates, Repeat Sessions and Daily Loops. Those are foundations for later Wrapped chapters. Each chapter’s year-specific calculation still needs to be defined and tested.

## Feature catalogue

### Annual statistics

- **In the first slice:** Recorded plays, active days, estimated listening time in seconds with hours and minutes in the UI, and unique tracks, artists and albums.
- **Planned:** Average daily listening time, most active day and month, listening streaks, hourly patterns, annual heatmaps, personal records and year-over-year comparisons. Define the average’s calendar-day denominator for complete years and previews.

### Favorite music

- **In the first slice:** Top five songs, artists and albums by play count or estimated listening time, with an artwork-led reveal for the leader in each category.
- **Planned:** Individual cinematic reveals for top songs and artists, animated artwork collages, expandable monthly stats and peak months for tracks, artists and albums, genre and release-decade views where metadata is reliable, and album completion. Separate albums, EPs and singles when release data supports it.
- **Planned:** A transparent Koito Album Score based on listening frequency, track coverage and distribution of plays across tracks. Publish the formula and handle unknown track lists before comparing scores.
- **Inspiration:** Spotify Wrapped, stats.fm, Last.fm Album Quilt and ListenBrainz.

### Listening Evolution

- **Planned from existing analytics:** Longest and top five Repeat Sessions, highest daily play count and top five Daily Loops, and hourly details for notable loops. Reuse the detection rules and record the thresholds in archived recap metadata. Define the year attribution of a session that crosses midnight on New Year’s Eve.
- **Planned:** Multi-day Obsession Periods, most obsessive month, replay concentration, songs played on the most distinct days, and discovery versus repeat listening. Show personal notes when the notes feature is available.

### Historical charts and personal stories

- **Planned:** Weekly and monthly chart positions and animated chart races, monthly number-one songs and artists, longest reign, dethroned songs, climbers, peak positions and time on chart.
- **Planned:** One story for each top song, with expandable details. Select remarkable facts from verified metrics and vary the story by what the track actually achieved. Define tie handling, chart eligibility and period boundaries before selecting stories.
- **Inspiration:** Spotify Wrapped 2026 and Billboard.

### Hall of Fame and certifications

- **Planned:** Awards earned in the selected year and monthly award history, also available independently in Hall of Fame. Show Gold, Platinum and Diamond breakdowns for both play-count and listening-time awards.
- **Planned:** Top five fastest songs to each certification, fastest upgrades and newly discovered tracks to earn awards, first award of the year, most decorated artists, highest multipliers, and Road to Diamond with progress toward upcoming awards.
- **Definition:** Certification speed is elapsed time from the first recorded listen to the actual threshold-crossing event. Use earlier history when a track was first played before the selected year. For upgrades, define and label the interval between awards separately. Reuse the existing [threshold and award engine](internal/db/certifications.go).

### Musical memories and Time Machine

- **Planned:** First and last recorded songs of the year with timestamps, favorite new discoveries, first recorded encounters with favorite artists, and each artist’s biggest listening year.
- **Planned:** A defining song, artist or album for historical years, an interactive multi-year timeline, evergreen songs, forgotten and returning favorites, songs still in rotation, On This Day and long-term artist loyalty.
- **Inspiration:** Spotify Time Machine, Last.fm and our own listening-history ideas.

### Musical identity

- **Planned:** Explainable listening archetypes such as Explorer, Loyalist, Obsessive, Night Listener and Album Purist. Your Musical World uses available music metadata and verified listening patterns to inspire visual scenes.
- **Planned:** Listening-weighted release age, Past You Twin comparisons with your prior years, morning versus evening comparisons, Spotify versus Navidrome when source data is reliable, rediscovery suggestions and emerging favorites.
- **Optional later:** A local language model could help word stories. The deterministic analytics calculate all statistics, and the recap works without AI.

### Interactive collectibles

- **Planned:** Top-five artist cards with artwork, rank and annual stats on the front and historical stats and achievements on the reverse. Explore swipeable stacks, flips, holographic effects and optional certification finishes.
- **Planned:** Song and achievement collectibles, individual and full collection exports, and collections from previous years.
- **Inspiration:** Spotify Wrapped 2026 artist cards.

### Interactive presentation

- **In the first slice:** Dedicated responsive presentation, year selection, dynamic chapter inclusion, animated transitions, navigation and reduced motion.
- **Planned:** More visual treatments, animated counters and charts, artwork collages, parallax, richer introduction and finale, and optional automatic progression. Use the same reusable chapter framework for future stories.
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
| Sources and artwork | `dataset` distinguishes recorded from synthetic history. Artwork paths are Koito references. A consumer of the JSON resolves relative artwork against its Koito instance or supplies its own assets. |

The [annual contract](internal/db/wrapped.go) and [SQLite reader](internal/db/sqlite/wrapped.go) sit below the presentation. SQLite uses one read transaction and one year-bounded listen scan through the existing timestamp index. It aggregates totals per track and album, folds artist credits from the catalog, and loads artwork and names for displayed results. Memory scales with distinct entities rather than raw plays. It reuses Koito’s calendar range and track metadata code. Rewind’s current summary path stays intact. The slice works without a database migration, Navidrome playback, Spotify API access or external AI.

## Spotify history and data quality

The [current importer](internal/importer/spotify.go) reads an entire JSON file into memory, keeps `trackdone` rows, and uses whole seconds from `ms_played` as catalog duration input. Koito stores a client label on the listen, but the listen has no measured-duration field. The [ingest key](internal/db/sqlite/listen.go) currently ignores a second row with the same Koito track and Unix second.

Keep the initial Wrapped work independent of the requested Spotify archive. The source work should profile representative large JSON fixtures, stream input, define which events qualify, preserve original per-listen milliseconds and stable provenance, and add source filters. Plan idempotent imports and a dry-run reconciliation report before any database migration. Match recordings using stable identifiers or reviewed evidence so alternative versions and remixes retain distinct identities. Preserve unmatched entries for review. Where an original archive is unavailable, show catalog-based estimates and incomplete coverage clearly.

## Development phases

1. **Foundation, implemented locally.** Contract v1, annual totals and top rankings, reusable chapters, synthetic demo and responsive navigation.
2. **More listening stories.** Add annual activity and discoveries, Evolution highlights, then year-specific award history and speed. Validate boundaries, provenance and Pi 4 query cost before adding more chapter queries.
3. **Interactive expansion.** Build historical charts, Time Machine, personal stories, collectibles, and optional Navidrome audio as independent slices.
4. **Static export and archive.** Render and export finished compositions, then add recorded recap versions and explicit regeneration.

Keep v0.5.0 focused on a usable private recap. The full catalogue is the longer-term direction. Private comparisons use your own history. Configurable Listening Evolution thresholds are a separate roadmap follow-up.
