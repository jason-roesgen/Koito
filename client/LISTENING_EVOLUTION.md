# Listening Evolution

The v0.4.0 thresholds are 50 plays in one calendar day for Daily Loops and 3 consecutive plays for Repeat Sessions. Configurable thresholds are a [planned follow-up](../ROADMAP.md#follow-up--listening-evolution-settings).

## Daily Loops

Daily Loops shows songs with at least 50 recorded plays by one listener on one calendar day. For example, 20 morning plays plus 30 evening plays qualify even if other tracks were played in between. Older and imported history are included. Daily Loops uses the browser timezone unless Koito is configured to force a timezone, and shows the timezone used. Plays on opposite sides of midnight are counted on separate days.

The overview shows the all-time qualifying loop count, the highest daily play count, and the number of unique qualifying songs. The featured record is the day with the most plays, with the most recent date breaking ties. Search by track or artist and use inclusive calendar dates to narrow the history. Sort by play count or date in either direction. Filters leave the all-time overview and record intact.

Expand a daily loop to see its first and last play, peak listening hour, and plays by local clock hour. If hours tie for the peak, the earliest clock hour is shown. On a daylight saving transition, the skipped hour has zero plays and both occurrences of a repeated hour share one bar.

The read-only endpoint shares the existing web statistics visibility settings. Each request scans listening history once for the overview, filtered results, and hourly counts. Track metadata is loaded for the page and featured record together. Expanding a row uses the details already on the page. Counts can change when listens are imported, edited, or removed.

## Repeat Sessions

Repeat Sessions lists runs of at least three consecutive recorded plays of the same track by one user. The gap between adjacent plays can be up to the track’s stored duration plus five minutes. When the duration is unknown, the maximum gap is ten minutes. A different track ends the run. When one user has different tracks recorded in the same second, that second ends the run and those plays are excluded from both adjacent runs.

Detection uses the recorded timestamps, including imported history. The page can search track and artist names, filter on the local calendar date of the first play, and sort by first play, play count or estimated listening time. A run can cross midnight. Filtering leaves its boundaries and play count intact.

- **Recorded plays** is the number of listening events in the run.
- **Estimated listening time** is the stored track duration multiplied by the recorded play count. It is unavailable when the duration is unknown.
- **Elapsed span** is the time between the first and last recorded plays.

Repeat Sessions describes a pattern in the recorded history. Edits, imports, deletions and duration corrections can change the results. Viewing the page makes no changes to listening history. Detection is per user and the results share the instance’s existing web statistics visibility settings.

The read-only `GET /apis/web/v1/repeat-sessions` endpoint accepts `q`, `sort` (`plays`, `date`, `time`), `order` (`asc`, `desc`), `page`, and Unix-second `from` and `to` bounds. The start bound is inclusive and the end bound is exclusive. One chronological scan per request computes the all-time overview and finds matching runs under the same SQLite snapshot. Matching runs are kept in memory for sorting and pagination. Track metadata is loaded for the current page and the featured session together.

Search, sort and pagination each trigger a fresh scan. Large histories and simultaneous requests can take longer and use more memory, even when a filter matches no sessions. A long read can also delay SQLite WAL checkpoint progress. New or edited plays can change the ordering between requests. To benchmark the read path and concurrent writes with disposable databases, run `go test ./internal/db/sqlite -run '^$' -bench '^BenchmarkRepeatSessions' -benchmem`.

The overview and featured longest session cover all available history, including when the session history is filtered. The estimated total adds only sessions with known track duration. Ties for longest favor the more recent start, then the lower track ID. Expand a session in the history to see the first and last recorded timestamps and elapsed span.
