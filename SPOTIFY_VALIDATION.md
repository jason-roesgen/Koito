# Spotify import writer acceptance

This campaign exercised the development writer at `1496018` with migration 017 on 15 December 2026. It used exclusively generated listening history and isolated localhost instances. The writer passed the desktop integrity and recovery checks. Scaling and full-size HTTP recovery were open at that checkpoint. The [optimized campaign](#final-optimized-campaign) records their later local acceptance and the remaining hardware gates. The writer remains disabled by default.

## Reproduce locally

Build from the repository root on Linux with Go and Python 3.11 or later. Use a fresh directory with room for the generated archive, the source and restore databases and WALs, both portable files and their comparison database. The harness starts loopback-only servers, supplies its own synthetic login and skips normal startup imports and external providers. Use the same storage class as the hardware under evaluation.

```sh
bench_dir=$(mktemp -d /tmp/koito-spotify-writer.XXXXXXXX)
python .github/scripts/spotify_benchmark_overlay.py "$bench_dir"
go build -overlay "$bench_dir/timings.json" -o "$bench_dir/koito" ./cmd/api
PYTHONDONTWRITEBYTECODE=1 python .github/scripts/benchmark_spotify_execution.py \
  "$bench_dir/koito" "$bench_dir/campaign" --portable \
  --execution-scrobbles 132 --scrobble-interval .3 --late-scrobbles 24 \
  > "$bench_dir/campaign.log" 2>&1
PYTHONDONTWRITEBYTECODE=1 python .github/scripts/test_spotify_execution_scenarios.py \
  "$bench_dir/koito" "$bench_dir/scenarios" > "$bench_dir/scenarios.log" 2>&1
```

An ordinary `go build -o "$bench_dir/koito" ./cmd/api` also works. The optional build overlay only logs elapsed time around the worker's batch commit call and leaves the repository source untouched. For a shorter trial, use `--observations 5000 --recordings 120 --files 5 --retired 2`. The application output and generated data stay in the selected directory.

## Correctness gate

Focused synthetic tests reproduced both failures on `c62b86b`. Contradictory offline evidence completed as a replay, and an unrelated same-second listen incorrectly stopped a partially committed import. Both now pass. The focused suite also covered exact immutable evidence after catalog or source corrections, owner isolation, lease fencing, atomic batch rollback, pending offline overlaps, portable replay links and older-format compatibility.

```sh
go test -count=1 -v ./internal/db/sqlite ./internal/portable ./engine \
  -run 'TestSpotify(Execution|Offline|StagedPreview)|TestPortable'
go test -count=1 ./internal/spotifyhistory ./internal/portable
```

The smaller HTTP scenarios verified exact-file retries in reverse file order, a lower eligibility threshold adding only the previously ineligible occurrence, and changed offline evidence remaining in review. An explicitly linked replay restored into a fresh database was recognized without its original job. In a 4,000-row import, an HTTP scrobble matching a pending recording and timestamp preserved 256 committed rows and returned the remaining 3,744 for review. Retiring that job preserved committed history. Its replacement plan replayed the 256 prior commits, excluded the one overlap and committed the other 3,743. Deleting or abandoning the retired job returned HTTP 404. Retired jobs are excluded from invalidation and remain stored, so long-term disk usage and a retention policy are separate work.

## Desktop workload

One run used Arch Linux, Linux 7.3.8-arch1-1 on x86-64, an AMD Ryzen 7 5800X with 16 logical CPUs, 31 GiB RAM and tmpfs under `/tmp`. These measurements are for disposable processes and loopback HTTP on memory-backed storage. Startup logged warnings for optional libvips OpenSlide and Poppler modules. The scenarios exercised neither format. Go SQLite connections used WAL, foreign keys and a 5-second busy timeout. Staging used disk-backed temporary tables. The benchmark reports peak RSS and logical scratch, database and WAL sizes separately. Peaks can occur at different times.

The generated archive contained 1,000,000 observations in 100 JSON files, 30,001 distinct Spotify URIs, 250,002 offline observations and 399,995 observations under 30 seconds. The seeded catalog contained 30,000 tracks, 4,200 artists and 10,000 albums. There were 300 pre-existing retired jobs. Fixtures covered competing URIs, overlapping files, duplicate observations, independent offline plays with the same exported timestamp and a cross-source overlap. Separate smaller fixtures exercised changed evidence and explicit replay links.

The 30-second policy made 600,005 observations eligible. Independent file digests, ordinals and expected outcomes were saved to a SQLite manifest before upload. The review resolved four explicit exclusions and authorized 600,001 new events. The analysis also reported one estimated repeat across files. That estimate overlaps the explicit exclusion of the duplicate group and does not add another persisted event or another excluded input.

| Stage | Desktop result |
| --- | --- |
| Archive generation | 11.91 s, 287,290,590 bytes total, largest file 2,874,586 bytes |
| Catalog and retired-job seed | 0.96 s |
| HTTP upload and staging | 7.16 s, exact digests and observation counts for all 100 files |
| Analysis and persisted plan | 178.27 s total, 14.64 s to first streamed progress, 147.74 s between first and last progress, 15.88 s from last progress to persisted report |
| Grouped review and confirmation | 30,001 groups over 601 pages, five decision requests, 2.57 s including confirmation |
| Review latency | Page p50 3.13 ms, p95 10.60 ms, p99 11.09 ms, max 14.07 ms. Challenge and confirmation together 58.32 ms |
| Draft deletion and concurrent scrobble | 44.01 ms combined |
| Worker wall time | 46 min 30 s from first logged batch to last, including pauses, client polling, cancellation and both restarts |
| Active batch time and throughput | 2,501.71 s across 18,752 successful batch-loop calls, approximately 240 committed events/s in those calls and 215/s across writer wall time |
| Batch latency | p50 133.12 ms, p95 235.38 ms, p99 244.24 ms, max 271.87 ms |
| Source resources | Peak RSS 98.48 MiB across the source processes. Peak open scratch estimate 1.51 GiB, peak allocated WAL 414.16 MiB, final main database 815.86 MiB |

The three analysis intervals use the public stream as their boundary. The last interval includes final analysis work and the persistent-plan commit. It is an upper bound on plan persistence alone, which was not separately instrumented.

The completed writer matched the independent occurrence ledger in both directions. There were 600,001 committed Spotify events, 399,995 ineligible observations, four reviewed exclusions, and zero replays, pending observations, conflicts or failed batches. The committed Spotify events totaled exactly 150,957,744,320 measured milliseconds, with the intended recording and provenance on every event. The plan’s four excluded ledger rows remained marked pending at the occurrence level because their parent decisions disallow execution. The application reported zero pending executable observations. SQLite integrity and foreign-key checks passed. All 300 seeded retired jobs remained present with zero invalidations.

### Writer scaling

Median batch times across consecutive windows of about 100,000 events were 40.06, 77.28, 113.84, 151.81, 190.51 and 227.52 ms. The first 100 batches after restart averaged 21.05 ms. At around 250,000 committed listens, batches averaged 113.10 ms over a 100-batch window. Early short-run throughput does not describe the full import.

A read-only SQLite 3.55.0 query probe at 261,120 commits used actual pending observations as inputs. The batch cursor query used `spotify_plan_groups_page` and the occurrences primary key in 0.28 ms. The exact replay check used both the portable identity and expression indexes. The Spotify branch of migration 017's insert invalidation predicate walked the active plan’s groups and their occurrence ranges before reaching the current pending occurrence. The sampled lookup used about 1.10 million SQLite virtual-machine steps and 51 ms. At 351,520 commits it used about 1.50 million steps and 70 ms. The deployed trigger can short-circuit after its plan becomes stale within the same transaction, so that lookup time must not be multiplied by every row of a batch. The probe isolates a growing scan in the pending-conflict check. It does not apportion all batch time.

An optimization follow-up should measure targeted probes by pending timestamp, offline timestamp, portable origin and occurrence identity. It must retain owner and account scope and still detect real conflicts between different active plans and normal ingestion. Repeat the varied desktop run and mix traffic on native ARM64 before allowing a production-scale import.

### Mixed traffic

The main run used 18 HTTP submissions at distinct generated times across upload, plan preparation, draft cleanup, execution and restart. A separate loopback client added 120 submissions at 300 ms spacing plus request latency while the writer advanced from 26,048 to 61,280 commits. It mixed existing and newly created catalog recordings. All 120 returned HTTP 200 and each had exactly one corresponding listening event. No HTTP 503, other errors or recovered retries occurred in that sample. Scrobble response latency was 41.05 ms at p50, 763.48 ms at p95, 1,779.64 ms at p99 and 3,656.43 ms at maximum. A late wave of 24 more requests advanced from 414,240 to 420,544 commits. All 24 persisted without a retry. Late response p50 was 1,073 ms, p95 2,616 ms, p99 2,922 ms and maximum 3,115 ms. Across all waves there were 162 successful submissions with 162 distinct persisted listens and no 503s or other errors.

In separate small rehearsals, creating an unrelated catalog item during initial preparation changed the global preparation snapshot. The plan was rejected as stale, and analyzing the same staged files again created the plan. This occurs before confirmation and is distinct from the approved writer's pending-conflict checks. The measured million-row plan completed during the scheduled HTTP activity without retrying. The harness respects HTTP 503 with `Retry-After: 5` when it does occur. These synthetic clients do not establish Navidrome's real retry behavior.

### Recovery

The main worker paused at 288 committed and 599,713 pending. The paused instance exported 295 events, including the generated scrobbles and seeded overlap. The 213,154-byte v4 export took 10 ms. Preview took 174 ms, restore 175 ms and re-export 6 ms. The comparison checked the portable identity, all event evidence and referenced core catalog records by value.

The worker then resumed. The harness killed the application process during execution and reopened the same SQLite database. Before restart the cursor and rows both showed 512 commits. Recovery waited 29.32 seconds for the lease to expire. The runner resumed the same approved plan through the HTTP API. The original controller reached its 30-minute observation timeout while the worker was healthy. After the controller stopped its disposable server, the follow-on verifier reopened that exact database, waited for the lease and resumed at 472,992 commits. The published harness now defaults to a two-hour observation limit.

The portable format records committed history, source and catalog provenance, measured milliseconds, offline timestamp evidence and explicit replay links. Full SQLite backups remain necessary for approvals, execution state and pending observations. Keep the complete upgraded database when rehearsing rollback so that committed results can be reconciled after returning to a compatible earlier backup. [Portable contract and recovery](PORTABLE_HISTORY.md)

### Complete portable transfer

The full v4 export contained 600,164 events in 414,631,809 bytes, including the 162 acknowledged scrobbles and the seeded overlap. A fresh GET downloaded the identical stream in 11.49 seconds, verified by SHA-256. The destination's HTTP preview hit its five-minute limit while checking event 401,374. The connection closed before Apply. The destination retained zero listens and zero tracks, and its integrity and foreign-key checks passed. Destination peaks during the preview were 84.10 MiB RSS, 508.16 MiB of open scratch files and 371.62 MiB of allocated WAL. The v2 and v3 endpoints each returned HTTP 409 against the exact completed source. The retired plan could still report its final totals and had no supported purge route.

A diagnostic test exercised the unchanged SQLite restore implementation with a longer test deadline, bypassing HTTP. It restored all 600,164 events in 6 min 9.66 s and re-exported them in 8.35 s. A disk-backed comparison matched all 600,164 portable identities, event evidence and core catalog associations. The restored database passed integrity and foreign-key checks and contained no import jobs. Operator-supported recovery of this file remains outside the current HTTP preview budget.

### Isolated ARM64 gate

Use an exact candidate image on a separate Pi 4 container with its own generated archive, database, storage mount and local-only test account. Start with the small recovery and mixed writer fixtures. Measure the large workload separately with representative storage, scrobbling and browsing pressure. Compare all persisted events with the independent ledger, verify accuracy after an interruption, and record HTTP tails, 503 responses with retries, RSS, WAL and temporary storage. Check the real Navidrome retry behavior against the isolated instance before relying on it. Keep portable restore in a separate test window because its preview and apply hold the SQLite writer. Preserve both databases during backup-based rollback. Pi capacity and latency require isolated measurements on the intended storage.

## Writer lookup optimization · 17 December 2026

Migration 017 evaluated incoming evidence inside a correlated group-first scan. SQLite entered `spotify_plan_groups_decision (plan=?)` and then probed the occurrence primary key or one of the group-first time indexes. In the Spotify case it visited more committed prefixes before reaching the matching pending group. Even ordinary unrelated scrobbles could walk the group list.

Migration 018 replaces the two group-first watch indexes with seven partial evidence indexes on pending observations. The trigger uses independently indexable branches for exported seconds, offline seconds, legacy fingerprints, reviewed replay keys, portable origin, occurrence ID and exact offline milliseconds. Each branch joins a candidate group by its integer primary key. Owner, plan, account, selected recording, decision, time-window and retired-state conditions still apply. The indexes omit nulls for optional evidence, and committed or replayed rows leave the indexes in their existing batch transaction. Catalog invalidation and owner/day revision updates stay outside this change.

### Paired checkpoint benchmark

The original disposable databases were unavailable. The benchmark rebuilt synthetic paused jobs with 600,000 observations across 30,000 recordings, 25% with offline timestamp evidence and 300 retired plans. Each test pair shared the same migration-017 seed at 100k, 300k or 500k committed observations. Startup upgraded the second copy to 018. Both then resumed through the HTTP API and ran the same 24 back-to-back scrobbles for an unrelated existing track while the writer was active. Checkpoint setup was outside the timings. The host was the same Arch Linux AMD64 Ryzen 7 5800X with 31 GiB RAM and tmpfs used for the earlier desktop campaign. The SQL probes used Python SQLite and the HTTP and batch runs used the application's Go SQLite driver. The SQL lookup samples include the VM-step counter. The rolled-back ordinary insert timings exclude commit and HTTP work.

Each cell shows migration 017 → migration 018.

| Committed before resume | Conflict lookup p50 (ms) | Ordinary insert p50 (ms) | Batch p50 / p95 (ms) | HTTP scrobble p95 (ms) |
| --- | ---: | ---: | ---: | ---: |
| 100,000 | 19.71 → 0.011 | 48.32 → 0.028 | 59.5 / 1485.8 → 37.3 / 44.0 | 1234 → 142 |
| 300,000 | 58.46 → 0.006 | 34.18 → 0.031 | 134.1 / 677.1 → 35.0 / 44.5 | 2548 → 166 |
| 500,000 | 97.48 → 0.006 | 20.60 → 0.050 | 196.1 / 543.4 → 35.2 / 41.0 | 4091 → 303 |

The conflict probe rose from approximately 435,000 to 2.18 million SQLite VM steps in 017. The indexed probe stayed around 95 steps at all three checkpoints. All 144 concurrent HTTP requests were acknowledged and reconciled with persisted listens. Each of the six paired worker runs stopped at a committed boundary and passed database checks. An extra migration-017-only repetition at 500,000 commits returned a retryable HTTP 503 and was excluded from the paired table.

| Committed before resume | Watch indexes (MiB) | End database (MiB) | Peak WAL (MiB) | Peak RSS (MiB) |
| --- | ---: | ---: | ---: | ---: |
| 100,000 | 88.6 → 235.7 | 494.9 → 642.2 | 4.7 → 237.1 | 71.9 → 70.4 |
| 300,000 | 53.2 → 141.4 | 625.0 → 711.8 | 4.7 → 142.3 | 81.8 → 76.0 |
| 500,000 | 17.7 → 47.2 | 756.9 → 782.9 | 4.7 → 47.5 | 82.5 → 71.7 |

Index sizes use SQLite `dbstat` at the start of each test. The end database sizes reflect the short writer runs, which advanced by different numbers of batches during the HTTP requests. Peak WAL on migration 018 includes the index build.

The checkpoint fixtures use a fixed 20 observations per recording. They isolate the effect of completed progress, so their times should be compared within each pair. Pending evidence collisions can still yield multiple candidates. Extra indexes require temporary WAL space during upgrade and add storage per pending row. The full million-observation campaign was not repeated.

### Upgrade, backup and release gates

A migration-017 paused import was upgraded, checked on repeated migration startup and resumed from its original cursor. A separate recovery reopened its pre-018 SQLite backup under migration 017 and resumed independently. Both produced the same portable v4 history, passed integrity and foreign-key checks and rejected in-place downgrade of the upgraded copy. Keep the pre-upgrade backup separately from the database containing later progress.

New catalog items can still change the global catalog revision between analysis and plan persistence. This is a conservative check that protects matches made before confirmation. A new analysis of the staged files takes a fresh snapshot. Scoped pending-evidence lookup does not replace this preparation check.

Validation passed on migration 018 with the full Go suite, focused Spotify and portable-history race tests, and the loopback HTTP replay, replacement-plan and portable restore scenarios. Calendar, Hall of Fame, Wrapped, update and Listening Sources frontend tests passed, as did TypeScript checks and the production build. Node reported a deprecation warning for the build tooling's module registration hook.

The remaining release gates are native ARM64 testing with representative storage and mixed scrobbling, and a representative maintenance-window rehearsal. The staged workflow below completed full-size HTTP recovery. The legacy five-minute endpoint remains available for small files.

### Reproduce the checkpoint comparison

Build instrumented `cmd/api` binaries from `f394041` and the migration-018 revision in separate checkouts, using [the optional batch timing overlay](.github/scripts/spotify_benchmark_overlay.py). Pass the resulting binaries in baseline-first order. Use a fresh output directory with several GiB free for the generated SQLite copies and WALs.

```sh
PYTHONDONTWRITEBYTECODE=1 python .github/scripts/benchmark_spotify_pending_lookup.py \
  /path/to/koito-17 /path/to/koito-18 /path/to/new-synthetic-checkpoints
```


## Staged HTTP recovery

The original disposable export had expired. The replacement fixture was generated with the migration-018 checkpoint harness using 30,000 recordings and 600,000 generated Spotify events, plus 164 generated ListenBrainz events. The v4 export held 600,164 events and measured 407,795,393 bytes. Upload, analysis, confirmation, Apply, and re-export all used actual authenticated localhost HTTP on the Ryzen 7 5800X desktop and tmpfs. Each background stage was observed through separate status requests.

| Stage | Observed |
| --- | --- |
| Upload and durable staging | 0.42 s, with exact SHA-256 and byte count verified |
| Background analysis | 9 min 3.44 s |
| Apply confirmation response | 0.51 ms |
| Background restoration | 9 min 16.45 s |
| Re-export | 8.38 s |
| Terminal summary dismissal | 0.49 ms. Payload removal had already occurred and was not timed separately |

These were independent synthetic fixtures. The million-observation writer campaign reconciled 600,001 Spotify commits and 150,957,744,320 measured milliseconds against its occurrence manifest. The staged HTTP campaign used 600,000 generated Spotify events plus 164 ListenBrainz events and 39,000,000,000 measured milliseconds. Its comparison used that campaign's own export and restored re-export.

The destination restored 600,164 events, zero replays and zero conflicts. The source fixture contained 39,000,000,000 measured milliseconds and 150,000 events with offline timestamps. A disk-backed comparison matched every portable identity, event body and referenced catalog association after re-export. Integrity and foreign-key checks passed. Peak restore-destination process RSS was 89.6 MiB. Peak open temporary SQLite files totaled 897 MiB, allocated WAL reached 552 MiB, and the final main database was 548 MiB. The staged payload occupied 389 MiB. These peaks can occur at different times.

Four sequential ListenBrainz-compatible requests during the writer-held checking phase of Apply returned HTTP 503 with `Retry-After: 5` in 5.004–5.006 seconds. They wrote no events. The same generated submission retried twice after Apply returned HTTP 200 both times and persisted once. This is synthetic-client evidence. Navidrome retry behavior and Pi performance remain unverified. The staged flow resolves the request deadline, and the atomic transaction still requires a maintenance window.

A 12,000-event rehearsal cancelled during analysis and Apply, restarted before Apply, and killed the process during Apply. Each uncommitted attempt left zero tracks and listens in the destination. Substitution of a different valid portable file failed SHA-256 verification. An explicit Spotify replay link survived the compact staged restore and exact re-export. Replacing the terminal manifest with its restoring state simulated losing the final status update. Startup reported the committed receipt without inserting a second copy.

The full Go suite, focused races, staged v2/v3/v4 HTTP tests, frontend suites, typecheck and production build passed. Headless Chromium refreshed during the fictional analysis and completed the Settings restore flow after reopening Export. The migration 018 gate passed the pending-evidence, execution and portable-history regressions before the staged workflow was added.

To repeat the HTTP run against a generated portable fixture, build the candidate `cmd/api` and run the harness from the repository root. Both harnesses create disposable localhost instances and require a fresh output directory.

```sh
PYTHONDONTWRITEBYTECODE=1 python .github/scripts/benchmark_portable_restore.py \
  /path/to/koito /path/to/synthetic-v4.ndjson /path/to/new-restore-run --events 600164
PYTHONDONTWRITEBYTECODE=1 python .github/scripts/test_portable_restore_recovery.py \
  /path/to/koito /path/to/synthetic-v4.ndjson /path/to/new-interruption-run
```


### Final optimized campaign

Run the optimized writer with the original deterministic fixture and independent occurrence manifest. The second command reopens that completed disposable source database, links one reviewed replay without adding any plays, and exports its actual v4 history. It then restores the file over the authenticated staged HTTP workflow and compares all re-exported events and their catalog associations by value.

```sh
bench_dir=$(mktemp -d /tmp/koito-unified.XXXXXXXX)
python .github/scripts/spotify_benchmark_overlay.py "$bench_dir"
go build -overlay "$bench_dir/timings.json" -o "$bench_dir/koito" ./cmd/api
export PYTHONDONTWRITEBYTECODE=1
python -u .github/scripts/benchmark_spotify_execution.py \
  "$bench_dir/koito" "$bench_dir/writer" \
  --execution-scrobbles 132 --scrobble-interval .3 --late-scrobbles 24 --late-after 410000 \
  > "$bench_dir/writer.jsonl"
python -u .github/scripts/benchmark_spotify_recovery.py \
  "$bench_dir/koito" "$bench_dir/writer" "$bench_dir/recovery" \
  > "$bench_dir/recovery.jsonl"
```

Use this sequence only on generated fixtures. Run the second command after the writer exits successfully and keep the output directories separate. Omit the legacy `--portable` switch in the writer command so the large export uses staged HTTP recovery. The optional Go overlay logs source batch calls and the destination payload unlink call. Job completion, payload unlink and terminal summary dismissal are different measurements. An unlink timing measures the application call and does not measure physical storage reclamation. A short staging smoke uses `--observations 5000 --recordings 120 --files 5 --retired 2` on the writer and `--contending-scrobbles 0` on recovery.

### Optimized writer results

The 17 December 2026 run used migration 019, the migration-018 pending-evidence indexes and the cancellation fix in `ab365de`. The desktop was the same Arch Linux AMD64 Ryzen 7 5800X with 31 GiB RAM and tmpfs used for the migration-017 baseline. The original fixture matched its published size of 287,290,590 bytes across 100 files, 1,000,000 observations, 30,001 Spotify URIs and 250,002 offline observations. The 30-second eligibility rule excluded 399,995 observations, and review excluded four more. The persisted plan took 213.97 seconds to prepare and 2.73 seconds to review and confirm. The matched catalog and all 300 seeded retired plans were preserved.

| Writer metric | Migration 017 baseline | Optimized run |
| --- | ---: | ---: |
| Writer wall time | 46m 30s | 14m 45s |
| Committed events per wall second | 215 | 678 |
| Time in 18,752 successful batch calls | 2,501.71 s | 626.51 s |
| Batch p50 / p95 / p99 / max | 133.12 / 235.38 / 244.24 / 271.87 ms | 33.32 / 37.86 / 39.70 / 47.45 ms |
| First / middle / last 100k-window median | 40.06 / 113.84–151.81 / 227.52 ms | 34.92 / 31.79–32.50 / 31.64 ms |
| Late 24-request HTTP scrobble p95 | 2,616 ms | 189.36 ms |
| Source process peak RSS | 98.48 MiB | 98.37 MiB |
| Source peak open scratch | 1.51 GiB | 1.51 GiB |
| Source peak allocated WAL | 414.16 MiB | 629.16 MiB |
| Source final database | 815.86 MiB | 828.14 MiB |

The optimized first-to-last logged batch span and first start through completed HTTP status both rounded to 885 seconds. Cancellation paused at 192 committed events. Forced termination left 352 commits and the same execution checkpoint. Recovery waited 29.64 seconds for lease expiry and resumed the confirmed plan. The wall time also includes worker pacing and controller polling. The batch timings measure successful worker calls, including the terminal call. The intermediate medians for all six windows were 34.92, 34.87, 32.50, 31.79, 31.79 and 31.64 ms.

Each campaign issued 162 successful source scrobbles. The optimized controller scheduled 132 immediately after resume and 24 after 410,000 commits, with the other six around staging, planning, cleanup and initial execution. The baseline's 120-request side client started later relative to resume, so those overall wave timings are not a paired comparison. The optimized source returned no HTTP 503s. Across all 162 requests, p50 was 38.53 ms, p95 185.71 ms, p99 380.85 ms and max 1,154.14 ms. The manifest reconciled the 162 submissions exactly once, separately from the seeded overlap.

The seven evidence indexes and the execution-pending index together used 367.15 MiB at start, 353.99 MiB at 101,056 commits, 274.52 MiB at 300,448 and 92.95 MiB at 500,576. They occupied 32 KiB after completion. SQLite retained freed space for reuse in the main file. These `dbstat` totals are from a read-only snapshot near each checkpoint. Allocated WAL remained 629.16 MiB across the sampled writer checkpoints, and source RSS and storage are separate peaks.

The bidirectional manifest check matched all 600,001 committed identities, occurrence tokens, track assignments, exported seconds and offline milliseconds. The events accounted for 150,957,744,320 measured milliseconds and 150,001 validated offline instants. There were zero pending events, conflicts, failures or main-plan replays. The source passed SQLite integrity and foreign-key checks, refused lossy v2/v3 exports, and retained the 300 seeded retired plans with zero invalidations.

### Recovery of the actual writer output

The source added one explicit replay link by reviewing an observation already in the campaign. The replay added zero plays. The download had 600,164 events: 600,001 Spotify imports, 162 acknowledged synthetic HTTP scrobbles and one seeded ListenBrainz overlap. The original generated albums, artists and tracks were the ones imported in this run. This export came from the completed writer rather than the earlier independent restore fixture.

| Phase | Observed |
| --- | ---: |
| Source v4 download, 414,631,744 bytes | 10.33 s |
| Authenticated upload and durable staging, digest and bytes verified | 0.42 s |
| Rollback-only background analysis | 9m 2.41s |
| Apply confirmation HTTP response | 0.482 ms |
| Atomic restore through completed status | 9m 22.43s |
| Destination v4 re-export | 9.21 s |
| Staged payload unlink call | 49.665 ms |
| Terminal summary dismissal | 0.549 ms |

The staged job inserted 600,164 events with zero replays, rejected events or conflicts. The independent disk-backed comparison matched the exact portable identity set and every event body after resolving local catalog references by value. It preserved 150,957,744,320 measured milliseconds, 163 unknown measurements, the distinction between absent precision and explicitly recorded zero nanoseconds, 150,001 offline instants with their raw evidence, one reviewed replay link, and source and ingestion provenance. All Spotify exported times were whole seconds in this fixture. Separate compact regressions cover nonzero nanosecond precision. Both databases passed integrity and foreign-key checks. The destination had one atomic restore receipt and zero Spotify plans or execution cursors.

The restore-destination process peaked at 85.8 MiB RSS and 903.9 MiB of open SQLite scratch. Peak sampled main database and allocated WAL were 548.0 MiB and 552.0 MiB. The final destination database after retries was 548.0 MiB. Upload staging held a separate 395.4 MiB archive. The reopened source's export and replay session peaked at 80.2 MiB RSS, separate from the writer's 98.37 MiB peak. Scratch, WAL, database and RSS peaks can occur at different points. The timings exclude any reverse proxy and use desktop tmpfs.

An independent reader saw no listens or receipt during Apply. Four sequential concurrent ListenBrainz submissions returned HTTP 503 with `Retry-After: 5`, in 5.004–5.005 seconds. They added no events. After restoration and exact re-export, the same synthetic submission received HTTP 200 twice and produced one additional ListenBrainz event. Keep the maintenance window. Koito has no durable scrobble queue, and Navidrome retry behaviour remains unverified.

The full Go suite, focused race tests, frontend calendar, Hall of Fame, Wrapped, update and Listening Sources suites, TypeScript, production build, and `git diff --check` passed. Additional disposable checks covered both late-cancellation orderings, digest substitution, interrupted HTTP recovery, default-disabled execution returning HTTP 403, and backup-based rollback across migrations 018 and 019. The frontend tooling emitted a Node `module.register()` deprecation warning.

Phase 3B.2 is complete locally. Native ARM64 CI, physical Pi 4 storage and mixed workloads, actual Navidrome retries and production release validation are still open. The experimental execution flag remains off by default.

### Change inventory

- Staged API and lifecycle. `engine/handlers/portable_restore_jobs.go`, `engine/handlers/portable_history.go`, `engine/routes.go`, `engine/engine.go`.
- SQLite session and receipt. `internal/portable/history.go`, `internal/db/db.go`, `internal/db/sqlite/portable_restore.go`, `db/migrations_sqlite/019_portable_restore_receipts.sql`.
- Backend verification. `engine/portable_history_test.go`, `engine/handlers/portable_restore_jobs_test.go`, `internal/db/sqlite/portable_history_test.go`, `.github/scripts/test_wrapped_upgrade.py`.
- Settings and synthetic demo. `client/app/components/modals/ExportModal.tsx`, `client/app/components/modals/SettingsModal.tsx`, `client/demo.ts`, `client/portableRestoreDemo.ts`.
- HTTP validation. `.github/scripts/benchmark_portable_restore.py`, `.github/scripts/test_portable_restore_recovery.py`.
- Recovery documentation. `PORTABLE_HISTORY.md`, `LISTENING_SOURCES.md`, `ROADMAP.md`, `SPOTIFY_VALIDATION.md`.
