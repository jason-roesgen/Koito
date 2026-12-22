# Koito JR roadmap

Last updated 22 December 2026 · Phase 6.9 complete · Phase 6.10 desktop verified · Pi transfer pending

Koito JR is my self-hosted Koito fork for exploring my listening history, mainly from Navidrome. This roadmap records where the project stands, what I’d like to add, and what each idea depends on. Version numbers are tentative. The scope is private listening analytics.

Use this file alongside the code when researching or brainstorming. **Merged** means the code has landed on main. **Implemented** means the feature is ready for review. **Planned** means there’s an idea to build. **Research** means feasibility or permission is still open. Inspiration names describe the idea, and each feature should fit Koito’s own design.

## What’s already in the fork

- Dashboard visibility settings, listening milestones, and listening-by-hour statistics.
- Monthly, yearly, and year-to-date Rewind, plus calendar navigation for track, album, and artist rankings.
- Rankings by plays or estimated listening time for tracks, albums, and artists.
- Play-count and estimated listening-time certifications, including per-track award history and next-award progress. Hall of Fame already shows certified songs and artists and can expand individual songs’ award history. [Hall of Fame](client/HALL_OF_FAME.md)
- Spotify file imports and general Koito JSON history export. The annual recap export and the listening-source work below build on these. [Spotify importer](internal/importer/spotify.go) · [Koito export](internal/export/export.go)

## v0.4.0 — Listening Evolution

| Feature | Status | What it does |
|---|---|---|
| Repeat Sessions | **Merged** in PR #16 | Finds consecutive replays in one run. Comes with an all-time overview, a featured longest run, and searchable, sortable session history. |
| Daily Loops | **Merged in v0.4.0** | Finds 50 or more plays of one track by one listener in one calendar day, including imported history. Includes an all-time overview and record, searchable and sortable calendar history, and expandable first play, last play, and hourly activity. |

Daily Loops uses the browser timezone or Koito’s forced timezone. Repeat Sessions uses a minimum of 3 consecutive plays. [Listening Evolution](client/LISTENING_EVOLUTION.md)

### Follow-up — Listening Evolution settings

**Planned.** Add a Listening Evolution section with independent minimum play counts and a Restore defaults action. The defaults are 50 plays per calendar day and 3 consecutive plays. Existing dashboard preferences live in the browser. Shared settings that survive container restarts need durable server storage and a write API.

- Store both values in a small, instance-level SQLite settings record on the existing persistent volume. Read defaults when there is no override.
- Require an authenticated account with permission to change instance settings. Use the same session-cookie authentication as account settings. Validate both fields server-side as integers within documented bounds and save or reset them atomically.
- Read the relevant value once per analytics request. Apply it after forming complete days or consecutive runs, against all recorded history. Use the same qualifying set for the overview, record, filtered counts, pagination, and details. Preserve the recorded listens.
- Reload the Listening Evolution results after a successful save or reset. Test restart persistence, independent changes, invalid input, unauthorized writes, restoring defaults, and recalculation of historical results.

## v0.5.0 — Koito Wrapped, Listening Sources and Personal Music Charts

The integrated v0.5.0 milestone includes the planned Wrapped and Hall of Fame features, source-aware Wrapped and analytics, the reviewed Spotify import workflow and Personal Music Charts. The optional 2026 Wrapped premiere opens on December 31 at 00:00 in the configured premiere timezone. The [Wrapped specification](WRAPPED.md) tracks the full catalogue, annual contract and development phases.

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Monthly certification history | **Implemented locally** | Hall of Fame calendar navigation, paginated crossings, period leaders and cutoff-based progress for both metrics. Wrapped adds Gold Rush, first and highest awards, tier upgrades, an animated timeline and collectible exports. [Definitions](WRAPPED.md#certification-analytics) |
| Annual statistics and JSON export | **Implemented locally** | Versioned totals, rankings, Repeat Sessions, Daily Loops, awards, historical charts, year bookends and featured-song details. The export can feed my separate 2026 Wrapped project. |
| Interactive annual Wrapped | **In development** | Themed chapters, immersive mode, a five-song countdown with verified stories, and an interactive monthly and weekly chart race. The presentation and export use the same annual report. |
| Musical Memories and Time Machine | **Implemented locally in Wrapped** | Multi-year archive with defining favorites, first recorded encounters, favorite returns and year-over-year comparisons. Standalone history and comparison views remain planned. |
| Musical Identity | **Implemented locally in Wrapped** | Evidence-based profiles, first recorded versus repeat plays, loyalty and concentration, listening diversity, and daypart favorites. Includes a listener identity PNG. Adds evidence from Musical Profile where metadata coverage supports it. |
| Listening Rhythm and Patterns | **Implemented locally in Wrapped** | Annual activity and records, multi-day Obsession Periods, most obsessive month, songs played on the most distinct days, emerging favorites and rediscovery suggestions. |
| Interactive artist collectibles | **Implemented locally in Wrapped** | Top-five cards with artwork, annual stats, and lifetime highlights through the selected recap cutoff. Swipe, keyboard control, reduced motion and award finishes are included. |
| Optional Navidrome soundtrack | **Implemented locally in Wrapped** | Session-only streaming through a server-side recording match, with explicit play, contextual track selection, volume, mute and fades. Live interoperability remains to be verified on a disposable Navidrome instance. [Navidrome Subsonic API](https://navidrome.org/docs/developers/subsonic-api/) |
| Static Wrapped exports | **Implemented locally** | Browser-rendered portrait, landscape and square PNGs, song and award collectibles, artist card faces, summary compositions and a collection ZIP. |
| Wrapped Studio and saved editions | **Implemented locally** | Studio opens live recaps and private saved editions, links to chapters, compares saved totals and provides galleries and downloads. Additive migration 004 stores immutable report snapshots. [Archive format and limits](WRAPPED.md#wrapped-studio-and-archives) |
| Wrapped Premiere Lock | **Implemented locally** | Optional server-timed annual unlock with a spoiler-free countdown, earlier-year access and explicit administrator confirmation for early access. Premiere availability and the reporting cutoff are independent. [Settings and scope](WRAPPED.md#annual-premiere-lock) |
| Wrapped presentation playground | **Experimental** | Compare Cosmic, Kinetic editorial, Prestige and Digital soundscape on six chapters before choosing what to carry into the main presentation. [Creative directions](WRAPPED.md#presentation-playground) |
| Album Score | **Implemented locally** | An independent, revisioned score for verified album editions. Uses recorded plays, track coverage and play balance. Available on album pages and in Wrapped. [Methodology](WRAPPED.md#album-score) |

The separate Wrapped project can use the annual contract independently of the Koito slides. Existing Rewind and its summary engine remain available. [Annual contract](internal/db/wrapped.go) · [Rewind](client/app/routes/RewindPage.tsx)

### Release gates for v0.5.0

- [x] Accept SemVer prereleases in the manual GHCR workflow and bind each build to its Git tag and selected main commit.
- [x] Serialize image publication and block reused or unverifiable GHCR tags in the release workflow.
- [x] Compare the installed version with the fork's stable GitHub release using SemVer precedence.
- [x] Add compatibility tests for general JSON v1, annual Wrapped JSON v1 and archive v1.
- [x] Rehearse v0.4.0 to v0.5.0 upgrade and backup-based rollback with disposable SQLite data on AMD64.
- [x] Pass non-publishing AMD64 and native ARM64 CI on candidate `5374920` in [PR #19](https://github.com/jason-roesgen/Koito/pull/19). CI tested the matching Git tree in `0ea6860`.
- [x] Publish and verify the pre-merge ARM64 TEST candidate by digest under the dedicated package. Both native image smoke passes and both synthetic Premiere smoke passes succeeded in [publisher workflow #1](https://github.com/jason-roesgen/koito-test-publisher/actions/runs/50688428035). [Phase 6.3A evidence](docs/src/content/docs/guides/listening-sources-release-validation.md#workflow-1-acceptance)
- [x] Reconcile the accepted TEST image source, PR #19 head and local documentation. Prepare the digest-pinned Compose configuration and synthetic hardware acceptance runbook. [Phase 6.3B plan](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-63b-host-inspection-and-deployment-preparation)
- [x] Inspect Pi 4 #2 read-only. Confirmed 64-bit Debian 13, 52 GiB free on the microSD root filesystem, and no listener on proposed TCP port 14110. Docker was absent at inspection. [Host findings](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-63b-host-inspection-and-deployment-preparation)
- [x] Verify the official Docker APT signing key and signed Debian 13 ARM64 package index. Reconfirm Pi 4 #2 over the approved SSH agent.
- [x] Provision Docker Engine and Compose on Pi 4 #2. Verified Docker service active and enabled, Docker CLI 29.10.2, and Compose v2.40.3 on 21 December 2026. [Provisioning runbook](docs/src/content/docs/guides/listening-sources-release-validation.md#docker-provisioning-on-pi-4-2)
- [x] Verify the ARM64 daemon, deploy the accepted immutable TEST digest on Pi 4 #2, and verify isolation, health, Premiere Lock, migration 020 and the initial backup.
- [x] Accept Phase 6.3C.1. Reconciled 960 Spotify events, 240 policy exclusions, and 960 exact replays with zero additional events. Verified portable v4, Spotify analytics, Premiere Lock and default-off restoration. [Physical acceptance](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-63c1--physical-arm64-functional-acceptance)
- [x] Accept Phase 6.3C.2. Pi 4 #2 reconciled 960 Spotify events and 40 distinct ListenBrainz submissions during the timed run, with no lost acknowledgements or duplicates. Scrobble p95 was 1.48 s. Premiere Lock and default-off restoration passed. [Mixed workload evidence](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-63c2--bounded-mixed-workload)
- [x] Accept Phase 6.3C.3. Verified partially committed cancellation, process interruption, exact replay, staged portable v4 restore and SQLite backup recovery on Pi 4 #2. The existing TEST instance stayed healthy, default-off and premiere-locked. [Recovery evidence](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-63c3--cancellation-and-recovery)
- [x] Accept the extended 10,000-observation microSD run on Pi 4 #2 and reconcile the guarded 50,000-observation stop at 24,896 of 39,825 planned commits. [Extended physical evidence](docs/src/content/docs/guides/listening-sources-release-validation.md#extended-microsd-run-and-ssd-comparison)
- [x] Close the physical synthetic campaign. Pi #1 passed the [partial SSD persistence audit](docs/src/content/docs/guides/listening-sources-release-validation.md#pi-1-ssd-partial-run-acceptance) after a guarded pause at 7,264 of 7,930 planned commits. Preserve both hosts’ fixtures and backups. Leave the safeguards in place.
- [ ] Full SSD workload and production concurrency acceptance remain open. No further Pi benchmarks are scheduled. Take and verify the STAGING backup immediately before its separately approved upgrade.
- [x] Prepare [Phase 6.4 desktop TEST](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-64-desktop-archive-readiness) from `5374920`. Synthetic inspection, sanitization, reviewed execution, mixed v4 restore and replay passed. A same-second overlap persisted as two events. Review cross-source candidates before transfer.
- [x] Prepare the [standalone offline Python sanitizer](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-641-owner-run-offline-sanitization) and verify deterministic output and replay identity on synthetic data only.
- [x] Phase 6.4.1 owner reported verified private sanitizer output after 36 seconds. Keep the archive, derivative and manifest inaccessible to the agent.
- [x] Prepare [Phase 6.4.2 Desktop TEST review](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-642-owner-run-desktop-test-review). Synthetic repeat runs reused one scope and unapproved plan with the writer disabled.
- [x] Owner completed Phase 6.4.2 privately with the minimum policy. TEST stopped with the unapproved review saved and no events committed.
- [x] Prepare [Phase 6.4.3 offline diagnostics](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-643-private-review-diagnostics). Synthetic checks cover read-only reuse, expiry, WAL, eligibility, evidence conflicts, timing and catalog uncertainty.
- [x] Owner completed private structural diagnostics with no import. Added [prevalence bands and an optional completion check](docs/src/content/docs/guides/listening-sources-release-validation.md#private-import-decision). Verified explicit group exclusion and later reanalysis with the frozen set on synthetic data.
- [x] Retain the minimum policy and prepare [Desktop TEST observation deferral](docs/src/content/docs/guides/listening-sources-release-validation.md#desktop-test-observation-deferral) on a private copy. Synthetic partial-group execution, interruption recovery and exact replay passed against the pinned API.
- [x] Accept the supported Desktop TEST Spotify import on owner-provided evidence. Decisions and commitment completed, the final identity, playback and SQLite checks passed, TEST stopped, the writer was disabled and Premiere Lock remained active. Deferred observations remain separate.
- [x] Prepare [Phase 6.5 preservation and destination reconciliation](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-65-preservation-and-destination-reconciliation) with a synthetic offline v4 export and recovery verification. No application or image change.
- [x] Accept preservation on owner evidence. Recovery snapshots, canonical inputs, deferrals and portable v4 passed verification. The independent encrypted SSD copy decrypted successfully and matched the original archive SHA-256. Originals remain intact.
- [x] Prepare the [owner-operated PROD SQLite snapshot](docs/src/content/docs/guides/listening-sources-release-validation.md#owner-operated-prod-snapshot) and separate stopped reconciliation workspace. Synthetic WAL and simulated transfer checks passed.
- [x] Accept the private PROD snapshot on owner-provided evidence. The owner confirmed successful verification, a saved baseline and an empty, stopped rehearsal.
- [x] Prepare the [offline combined-history comparison](docs/src/content/docs/guides/listening-sources-release-validation.md#offline-combined-history-comparison). Synthetic migration to 020, control reuse, portable v4 checks and overlap screening exercise the pinned revision without restoring events.
- [x] Accept the isolated migration and comparison on owner evidence. Destination, v4 and control checks passed. No conflicting replay claims or shared provider identifiers were reported. Sparse overlap candidates and competing catalog matches remain unresolved.
- [x] Prepare the [disposable v4 restore rehearsal](docs/src/content/docs/guides/listening-sources-release-validation.md#disposable-v4-restore-rehearsal). Synthetic preview rollback, unfiltered restore, exact replay and a catalog duration conflict exercised the pinned SQLite implementation.
- [x] Record the owner's first disposable restore as blocked in preview by a catalog length mismatch. The exact values and direction remain private and unconfirmed. Implement the [directional catalog length correction](docs/src/content/docs/guides/listening-sources-release-validation.md#catalog-duration-correction) locally. Synthetic rollback, restore, replay and unchanged input checks passed.
- [x] Accept the corrected disposable v4 restore on owner evidence. Original inputs, rollback preview, restore, zero-addition replay, retained known lengths, destination preservation, source aggregates and SQLite checks passed. Keep the unfiltered fork and private ledger offline.
- [x] Prepare the [read-only catalog assessment](docs/src/content/docs/guides/listening-sources-release-validation.md#retained-catalog-assessment) with synthetic fixtures. Technical acceptance leaves semantic accuracy open.
- [x] Record the owner's [event-weighted catalog screens](docs/src/content/docs/guides/listening-sources-release-validation.md#catalog-attribution-and-duration-coverage). Material exposure warrants review. No incorrect real identity or duplicate event has been established.
- [x] Reproduce the artist-to-release-to-track split and its statistical effects synthetically. Fix repeated resolved credits, explicit artist ID conflicts and inconsistent returned recording IDs for future ordinary submissions. Preserve portable v4 matching and duration formulas.
- [x] Record the owner's private impact comparison. Destination-only artist MBIDs with exact aliases dominate incoming collision exposure. Hybrid had no reported coverage gap in either scope and is the owner's preference for personal comparisons and Wrapped 2026. Preserve global defaults and certification formulas.
- [x] Prepare the [opt-in corroborated restore comparison](docs/src/content/docs/guides/listening-sources-release-validation.md#corroborated-catalog-restore-comparison). Synthetic v4 preview, cancellation, restore, replay, edition safeguards and scoped analytics tests passed. No persistent mapping or schema change.
- [x] Accept the owner's [comparative restoration and close the catalog assessment](docs/src/content/docs/guides/listening-sources-release-validation.md#catalog-verdict-and-application-freeze). The old uncertainty screen counts all reuse for this untagged input. No detected contradiction, event loss, replay addition or Hybrid gap. Freeze the application scope with migration 020 and portable v4. Do not infer identity correctness from collision bands.
- [x] Accept PR #19 CI and the [corrected private ARM64 TEST publication](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-67-corrected-arm64-test-publication) for frozen application `2e0761f`. The original publisher ZIP reconciles the native build, registry and digest-pulled checks. Preserve the earlier TEST image.
- [x] Accept the [physical Pi #2 rehearsal](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-68-focused-pi-2-rehearsal) on owner evidence. Digest and config matched. Plain and tagged HTTP plus corroborated offline v4 restore, replay, re-export, lock, attribution, migration and integrity passed. TEST remained healthy and disposable resources were removed.
- [x] Record the owner's [Pi #1 STAGING inspection](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-69-staging-preparation). RC1 uses a separate HDD bind shared with the stopped historical container. That container provides no independent recovery copy.
- [x] Accept the [STAGING backup and isolated upgrade](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-69-rollback-only) on owner evidence. Desktop RC1 identity, WAL-aware backup, extraction, pinned candidate, migration 020, preservation, anonymous denial and Premiere Lock passed. Existing PROD and STAGING remained healthy and unchanged.
- [x] Close Phase 6.9 on owner evidence. The 12-second rollback-only run verified the sealed backup, independent schema 004 recovery, cached RC1 isolation and unchanged original services. No service switched.
- [x] Prepare the [Phase 6.10 combined-history STAGING rehearsal](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-610-combined-history-staging-validation) with the frozen candidate, a fresh PROD snapshot, corroborated offline v4 restore, Hybrid checks and a credential-stripped isolated copy.
- [x] Accept the combined desktop copy, restore, replay and verification on owner evidence. The first transfer stopped at 40% with original services unchanged.
- [ ] Resume transfer from the verified copy and validate the isolated candidate on Pi #1. Preserve later PROD writes and keep the original STAGING control separate.
- [ ] Separately review a fresh desktop-prepared combined-history copy, overlap disposition, writer continuity and backup-based rollback before cutover. Production concurrency acceptance remains open.
- [ ] After review and authorized merge, verify the exact tagged commit on native ARM64 before manually publishing the next approved, unused v0.5.0 prerelease. Retain source and digest evidence. The existing `v0.5.0-rc.1` remains immutable.
- [x] Validate metadata sync and soundtrack against disposable Navidrome on AMD64. Benchmark 9,000 library tracks and 260,000 listens on desktop.
- [ ] Use the published RC digest for the isolated Pi 4 rehearsal. Successful Pi validation is required before the final production release. If candidate code changes, validate a new RC. Measure Wrapped and export workloads on Pi-class hardware before claiming production performance.

[Compatibility policy](VERSIONING.md) · [Upgrade and rollback](docs/src/content/docs/guides/installation.md#upgrade-from-koito-jr-v040-to-v050) · [Integration evidence and Pi rehearsal](docs/src/content/docs/guides/release-candidate-testing.md)

### Listening Sources, source-aware analytics and charts

The event foundation, its data-integrity hardening and the Phase 2 Settings manager are implemented locally on `feat/listening-sources` from the Wrapped RC1 baseline `b6d536d`. The RC1 tag is present locally, and the owner reports v0.4.0 in production. The original Personal Music Charts and soundtrack cue points branches remain available locally. Phase 2.1 hardens connection saves and group selection and improves keyboard access. Phase 3A implements portable v2 export and repeatable restore. Phase 3A.1 verifies identity across backup copies, binds restore tokens to the previewed file, preserves trusted catalog provenance, and makes restore-related SQLite contention explicitly retryable. Disposable round trips and backup compatibility checks are covered locally. Phase 3B.1 adds the read-only Spotify Import Manager preview. Phase 3B.1.1 hardens replay matching, owner-scoped account selection, recording ambiguity, stream handling and keyboard cancellation. Migration 011 preserves optional nanosecond precision through portable v3 and migration 012 persists account scopes. Phase 3B.2 has a tested staged archive preview, persistent review groups, an occurrence ledger and secure plan confirmation. Selected-track reassessment, conservative timestamp precision matching, scoped catalog invalidation and owner-scoped abandonment are verified locally. An off-by-default, fenced SQLite writer now resumes from atomic batch checkpoints and reconciles committed plays and portable replay links. Migration 017 limits destination-history invalidation to pending conflicting evidence and excludes retired jobs. The million-observation desktop writer run reconciled all events. Migration 018 removes the observed pending-conflict scan growth in paired desktop checkpoints through 500,000 commits. Migration 019 records atomic restore receipts. Staged HTTP recovery passed a 600,164-event desktop restore. Receipt reconciliation now runs before expiry and Settings retries transient status failures. Phase 3B.2 is complete locally. The optimized million-observation campaign reconciled 600,001 Spotify events and restored the same source's 600,164-event v4 export through authenticated staged HTTP. The re-export matched exactly. Large atomic restores still require a maintenance window. Native ARM64 CI, isolated Pi 4 storage and mixed workloads, actual Navidrome retries and production release checks remain open. Phase 4.1 adds the global source selector, owner-scoped overview, activity calendar, recent listens and paginated history. Phase 4.2 adds duration intelligence to the personal overview. Phase 4.3A applies the shared source and duration modes to hourly listening. Phase 4.3B adds personal track, album and artist dashboard rankings. Phase 4.3C extends the personal scope to track, album and artist details, including totals, activity, history and related rankings. Phase 4.3D applies personal scope to monthly, yearly and year-to-date Rewind, its historical trends, the full catalog rankings, Repeat Sessions and Daily Loops. Phase 4.3E completes Phase 4.3 locally after unified cross-page reconciliation, calendar fixes, desktop browser verification and a mixed desktop scrobbling benchmark. Phase 4.4 adds independently calculated owner/source certifications, Hall of Fame directory and monthly history, and scoped track, album and artist boards. Phase 4.5 integrates Personal Music Charts into this branch with independent owner/source series, exact measured and hybrid time rankings, and the original calendar, careers, records and races. Phase 4.6A independently verifies charts and applies personal source scopes to dashboard milestones, Musical Profile and Album Score while preserving their formulas. Live Wrapped, legacy APIs and admin metadata coverage retain their instance-wide meaning. Saved editions retain their stored scope. Phase 4.6B completes Phase 4 locally after independent cross-feature reconciliation, production-bundle browser checks and the final mixed desktop workload. Subsequent hardware and owner-run Desktop TEST checkpoints are recorded above. Live Navidrome retry and production acceptance remain open. Phase 5.1 adds and tests the authenticated scoped Wrapped live API locally. Phase 5.2 adds tested personal edition persistence in archive v2 with migration 020, immutable review-to-save binding and replay-safe promotion. Phase 5.3 integrates reviewed personal previews and both archive formats into Studio, presentation and exports locally. Phase 5.4 completes independent desktop acceptance, including large-report Chromium and a mixed scrobbling, analytics and Wrapped workload. The bounded ARM64 TEST campaign is complete. Production concurrency, actual Navidrome retries and playback, private destination reconciliation, STAGING and production remain release gates. The independent soundtrack cue-points branch remains optional. Phase 6.1 completed the local candidate audit, CI preparation, and disposable v0.4.0 and RC1 migration 020 rehearsals. Phase 6.2 verified the revised approved remote candidate `179fb62` on 20 December 2026. Only the roadmap and release-validation guide changed after `e4e56bf`. Phase 6.2B subsequently verified PR #19 and the AMD64 and native ARM64 CI runs. [Listening Sources release validation](docs/src/content/docs/guides/listening-sources-release-validation.md) [Phase 6 release-validation plan](ANALYTICS_SCOPE.md#phase-6-release-validation-plan) [Wrapped contract and persistence plan](WRAPPED.md#phase-51--personal-live-generation) [Analytics verification and measurements](ANALYTICS_SCOPE.md#phase-46b--final-desktop-acceptance) All-recorded remains the default until a user explicitly selects a source. Native ARM64, mixed restore, classification and scrobbling on an isolated Pi 4, and lossless portable restoration remain release gates. [Design, approved decisions and integration gates](LISTENING_SOURCES.md) · [Desktop writer validation](SPOTIFY_VALIDATION.md)

Local hardening covers non-destructive catalog merges, independent concurrent ListenBrainz writes, v1 restore warnings and backup-only rollback. The owner-scoped manager supports previews, batch assignments, corrections and explicit Navidrome attribution via existing ListenBrainz keys. [Recovery and compatibility](LISTENING_SOURCES.md#migration-and-recovery)

| Feature | Status | What exists and what’s needed |
|---|---|---|
| Better Spotify Extended Streaming History imports | **Opt-in durable execution implemented locally** | The manager analyzes multi-file eligibility, owner-scoped replays and overlaps, catalog matches and duration coverage. The startup importer keeps its existing behavior. Phase 3B.2 owns the write workflow and reconciliation. [Preview details](SPOTIFY_PREVIEW.md) |
| Spotify offline timestamps | **Implemented locally** | Migration 015 preserves separate exported and validated offline evidence, updates occurrence and overlap review, and transfers the evidence through portable v4. Exported time remains the default chronology. The experimental writer preserves evidence at commit time. |
| Actual listening duration | **Storage and personal dashboard analytics implemented locally** | The compatibility importer saves nullable event milliseconds without populating catalog duration from playback. Estimated time still uses catalog duration. Measured and hybrid dashboard rankings are available. Reconciliation for older imports remains planned. Lossless portable v3 preserves existing measured duration. |
| Source identification and filtering | **Management, overview, activity and history implemented locally** | History starts unclassified. The Settings manager classifies the owner’s events and migration 008 stores attribution for future plays. The selector filters personal overview, hourly listening, dashboard rankings, activity and listening history. Other analytics retain their instance-wide scope. [Phase 4.1 API and rollout](ANALYTICS_SCOPE.md) |
| Improved duplicate detection | **Event identity implemented locally** | Stable event IDs, immutable owner-and-origin replay identity and safe same-second deletion are in place. Source assignment leaves replay identity intact. Spotify reconciliation and cross-source overlap review remain planned. |
| Automatic Spotify scrobbling for a friend | **Research** | Check whether a user-authorized scrobbler or relay can send real plays through Koito’s existing ListenBrainz-compatible endpoint. Spotify has a Recently Played endpoint, and its developer policy restricts transfers and derived listening analytics. Confirm permission for the exact use case, API access, and consent before choosing an integration. [Spotify Recently Played](https://developer.spotify.com/documentation/web-api/reference/get-recently-played) · [Spotify Developer Policy](https://developer.spotify.com/policy) |

[Spotify importer](internal/importer/spotify.go) · [Listen storage](internal/db/sqlite/listen.go) · [Replay identity migration](db/migrations_sqlite/007_listening_replay_identity.sql)

**Production import prerequisite.** Validate the portable v2/v3 compatibility contract on the exact release candidate and implement source separation and safe, repeatable deduplication before importing the complete Spotify history dating back to 2019. The original Navidrome listening statistics must remain available independently. Verify source-specific counts, unknown legacy provenance, same-second legitimate plays, ambiguous recordings, repeated import, and backup-based rollback with disposable data first.

Provide Navidrome-only, Spotify-only and combined perspectives through a consistent source selector across the dashboard, rankings, certifications, Listening Evolution, Musical Profile, historical analytics and Wrapped. Studio should save editions separately for each scope. Preserve the selected scope, breakdown, cutoff and methodology. Treat archives without typed source information as legacy all-recorded snapshots with the meaning they had when saved. [Wrapped source compatibility](WRAPPED.md#listening-sources-compatibility)

Phase 6.2A adds the optional premiere lock locally. Phase 6.2B completed on 20 December 2026 when all three non-publishing workflows passed on the approved `5374920` tree in [PR #19](https://github.com/jason-roesgen/Koito/pull/19). The earlier `e4e56bf` and `179fb62` checkpoints were superseded before CI acceptance. Phase 6.3A published the accepted TEST digest. Phase 6.3B used that digest on Pi #2. Phase 6.4 keeps Wrapped verification synthetic and moves archive preparation to the desktop. [Phase 6 validation](docs/src/content/docs/guides/listening-sources-release-validation.md#phase-62b--integrated-candidate-ci-acceptance)

## v0.6.0 — Open for future development

Scope remains open. The existing Listening Sources work is part of the integrated v0.5.0 milestone.

## v0.7.0 — Extended Listening Evolution

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Historical chart positions | **Implemented locally in Wrapped** | Monthly and weekly personal charts for songs and artists, with peaks, reigns, climbs and leader changes. A dedicated history view across multiple years and total time on chart remain planned. Inspired by Billboard chart histories. |
| Editable listening notes | **Planned** | Inspired by Spotify Notes. Add personal notes to individual Repeat Sessions, Daily Loops, and Obsession Periods, with editing and deletion. The existing `MediaItemNote` component displays notes. Persisting user-authored notes and keeping their links valid after history changes are new work. [Current note component](client/app/components/MediaItemNote.tsx) |
| Multi-day listening obsessions | **Implemented locally in Wrapped** | The recap detects multi-day periods including non-consecutive plays. Add a standalone Listening Evolution view, define any cross-year behavior it needs, and support notes later. |

## v0.8.0 — Achievements and Notifications

| Feature | Status | Inspiration and dependencies |
|---|---|---|
| Telegram certification notifications | **Planned** | Send optional alerts for newly earned awards. Needs server-side credentials, persistent delivery tracking to prevent repeated alerts, and a way to handle historical imports without sending a backlog. Scrobble ingestion should succeed independently of notification delivery. |
| Personal listening records | **Annual records implemented locally in Wrapped** | Inspired by stats.fm. Build a standalone all-time view for listening days, runs and other personal bests using the existing metrics and calendar rules. |
| Global progress toward upcoming certifications | **Implemented locally in Hall of Fame and Wrapped** | Cross-track next-award and first-Diamond rankings in both metrics, as of the selected period cutoff. An independent dashboard view remains optional. |

## v0.9.0 — Advanced Listening Intelligence

The features below are **planned**. Calendar rankings, recent history, and Rewind provide some of the underlying queries.

| Feature | Inspiration or direction | Main dependency |
|---|---|---|
| Artist momentum | Last.fm Artist Velocity | Compare recent artist listening with a prior baseline and account for sparse histories. |
| Listening Time Machine | Revisit past periods outside Wrapped | Reuse the annual Wrapped timeline and add shorter periods and more standout events. |
| Forgotten favorites | Surface former favorites outside Wrapped | Reuse the history and cutoff rules from Musical Memories. |
| On This Day | Revisit this local calendar date in previous years | Handle calendar boundaries and leap days. |
| Period comparisons | Compare listening across two chosen periods | Extend Wrapped’s year-over-year comparison to user-selected windows. |
| Discovery versus repeat listening | Annual shares implemented locally in Wrapped | Extend to other date ranges and decide whether to cover entities beyond songs. |
| Artist loyalty | Annual returning-artist and leading-artist shares implemented locally in Wrapped | Extend to longer trends. Define how artist aliases count. |

## Musical Profile

**Implemented locally · Inspired by stats.fm.** The permanent Musical Profile page covers genres, moods, release decades and tempo. It includes calendar filters, play/time rankings, fractional shares, optional full credit, tag drill-downs, monthly trends, daypart favorites and weighted coverage. Wrapped reuses the same analytics for six optional chapters and its Musical Identity notes. [Definitions and validation](WRAPPED.md#musical-profile)

Treat multi-value tags as lists. For share charts, divide each listen's weight among its known tags and show an Unknown share. Keep date precision and show whether the decade uses the original release or the specific edition. Put missing BPM in Unknown and show the coverage denominator for every metric.

### Navidrome metadata enrichment

**Implemented locally.** The admin Metadata tab inventories the visible Navidrome library, previews conservative matches and field coverage, and applies the reviewed snapshot on request. Koito keeps source IDs, metadata and refresh timestamps separate from existing tracks and listens. [Setup and matching rules](WRAPPED.md#navidrome-metadata-foundation)

**Next:** Verify field coverage and runtime cost on a representative staging library. Musical Profile, Album Score and Wrapped now read the saved metadata. Manual match overrides and queued refresh remain follow-ups.

## Proposed v1.0.0 readiness

- Publish the supported API, authentication, UI, config, export and statistical contracts. Version changes to definitions and verify both export formats against release fixtures.
- Demonstrate supported upgrades and recovery on representative disposable SQLite databases. Verify preservation of listening events and user ownership, and document exactly what rollback retains.
- Validate session and integration authentication, permissions, export isolation, metadata access and recovery. Close release-blocking security findings and document remaining limitations.
- Smoke-test the tagged build on native ARM64 and measure representative workloads on Pi 4 or equivalent staging hardware. Validate live Navidrome integration and browser flows against disposable data.
- Publish operator documentation for supported versions, migrations, backup and rollback, deprecation and immutable image references. Verify release provenance and the digest of each supported image.

Base stabilization on these gates. Album Score, saved recaps and other roadmap features can ship once their own contracts are ready. [Versioning policy](VERSIONING.md)

## Future backlog

| Feature | Status and dependencies |
|---|---|
| Album collages | **Planned.** Inspired by Last.fm Album Quilt. Reuse rankings and artwork, with a layout that handles missing covers. |
| Library coverage statistics | **Planned.** Use a Navidrome library inventory as the denominator and match it to recorded listens. |
| Rediscovery and discovery playlists | **Planned.** Inspired by ListenBrainz. Agree on what gets recommended, using listening history for rediscovery and a suitable catalog signal for discovery. |
| Navidrome playlist generation | **Planned.** Build on Navidrome’s playlist support. Match Koito tracks to library IDs and use authorized playlist creation. [Navidrome Subsonic API](https://www.navidrome.org/docs/developers/subsonic-api/) |
| Private hosted beta for Gardevoir | **Planned.** Give Gardevoir a separate Koito JR container and database, with authenticated remote browser access over a private connection or trusted HTTPS. This deployment can proceed independently of shared-instance multi-user support and automatic Spotify integration. |
| Optional live Spotify integration | **Research.** Any integration depends on the exact use case, user consent, API access, and current Spotify policy. This is a broader idea than the scrobbling investigation. [Spotify Developer Policy](https://developer.spotify.com/policy) |
| Potential hosted multi-user support | **Research.** User accounts and listen ownership already exist. Hosting private analytics for multiple users needs end-to-end data isolation across queries, caches, exports, and access controls. |

**Exploratory Koito JR Social research, unassigned.** Private accounts, user-specific analytics, opt-in shareable profiles, privacy controls, friends and following, music compatibility and potential community charts require end-to-end ownership and authorization. No social feature or shared-hosting release is approved.
