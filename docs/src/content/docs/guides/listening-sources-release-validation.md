---
title: Listening Sources release validation
description: Phase 6 candidate approval, image identity, isolated Raspberry Pi testing, and recovery for Koito JR.
---

## Phase 6.1 · Local candidate audit

Updated 20 December 2026. The release comparison base is `b6d536d050b290b31139664a955a7645d5af9ff4`, the commit peeled from the local `v0.5.0-rc.1` tag and the recorded local `main` and `origin/main` refs. The Phase 5 accepted product tree is `27c61f1eefd325d2926946221ef2b2cdb0d3d144`. That comparison contains 85 commits, 291 changed files, 29,242 insertions and 1,208 deletions. The release-engineering tree verified in this checkpoint is `496cf6325b0570c52c2ed1a4cddd25e83adacbf3`. The next commit adds the operator documentation. Before an approved push, record the actual full reviewed HEAD and compare it with the remote PR head after publication. Use the tested source shown by the CI checkout when interpreting its artifacts.

The checkout tracks `origin/feat/listening-sources` at the stored local ref `03453bb`. The remote URL is the owner's fork, `git@github.com:jason-roesgen/Koito.git`. Local refs do not establish current GitHub branch or tag state. The original checkout at `3c3179c`, soundtrack cue-points branch at `c847161`, both stashes and the original untracked readiness report were preserved. The candidate includes source-aware Personal Music Charts through its own integration commits. Soundtrack Cue Points remains an optional branch for a separate integration decision.

| Release scope | Compatibility and limits |
|---|---|
| Listening events and Sources Manager | Stable event IDs, owner and source classification, preserved recorded chronology and replay identity. Legacy history starts unclassified. Existing keys work and receive explicit source attribution only through the connection settings. Personal scope is opt-in. |
| Portable listening history | v4 preserves the supported identity, source, duration, precision and replay contracts. Legacy portable versions remain supported where they can represent the data. Portable history excludes account settings, saved Wrapped archives and pending import jobs. |
| Spotify Extended Streaming History | Read-only preview, explicit review and approval, resumable execution and reconciliation. Execution is off by default and returns 403 without opt-in. Retired plans can retain database space. Review source ambiguity, overlaps, offline evidence and eligibility before applying. |
| Analytics, certifications and charts | Estimated, measured and hybrid evidence remain distinct. Coverage distinguishes zero from missing playback. Source-aware analytics and Personal Music Charts use their documented scopes. Certification thresholds and chronology are unchanged. Legacy instance-wide routes retain their original meaning. |
| Wrapped | Annual JSON v1, archived legacy v1 and personal v2, with personal snapshots bound to the reviewed report. Saved statistics are immutable. Artwork and current playback availability can change separately. |

The file inventory and common secret-marker scan found no new database, backup, private-key or raw history artifacts in the feature delta. Checked-in fixture archives under `test_assets` predate this branch and are excluded by `.dockerignore`. Candidate verification scripts and generated synthetic fixtures remain development tooling. The synthetic Vite middleware runs in serve mode, and the development Wrapped preview route and bundle are excluded from production. The final image copies the compiled app, production assets, public assets, migrations and the project license. Its build context ignores environment files, local database sidecars, dependency caches and the untracked readiness report.

The focused Go tests, eight offline packaging checks, 54 frontend tests, TypeScript, both normal and Docker-mode frontend builds, and the disposable AMD64 candidate HTTP smoke passed. The development preview still rendered locally in Chromium. The local Docker CLI could not open the daemon socket, so the container build, container smoke and native ARM64 execution remain unverified. Existing desktop Node deprecation, development hydration and optional libvips loader warnings remain recorded in the desktop evidence. There is no unresolved local correctness failure from these checks. Candidate CI and physical validation remain release gates.

## Phase 6.2 · Authorized PR and candidate CI

Only after approval, check `main` and the feature branch in the fork without changing local tracking. If the remote base moved or the remote head cannot be advanced normally, stop and review the new delta. Use an existing open PR for the same head/base when present.

```sh
git -C /home/jason/Projects/Koito-listening-sources rev-parse HEAD
git -C /home/jason/Projects/Koito-listening-sources ls-remote --heads origin \
  refs/heads/main refs/heads/feat/listening-sources
git -C /home/jason/Projects/Koito-listening-sources push origin HEAD:refs/heads/feat/listening-sources
gh pr list --repo jason-roesgen/Koito --state open \
  --base main --head feat/listening-sources
gh pr create --repo jason-roesgen/Koito --base main --head feat/listening-sources \
  --title 'feat: add Listening Sources and source-aware Wrapped' \
  --body 'Adds owner-scoped listening sources, portable history v4, reviewed Spotify import, source-aware analytics and charts, and personal Wrapped archives. Desktop acceptance and backup-based rollback passed. Native ARM64 CI and isolated Pi validation are release gates. See the release validation guide.'
gh pr checks "$pr_number" --repo jason-roesgen/Koito --watch
```

Only run the create command if needed. Set `pr_number` to the resulting PR number. Opening or updating the PR triggers the normal checks. Confirm that its head matches the reviewed local commit and the check run covers that head. The native workflow records its actual checkout, which may be a PR merge commit. Require a successful Go suite, frontend regressions and production build, and the non-publishing native ARM64 smoke. Review the run evidence before requesting merge approval.

The Go workflow installs Go 1.27.x and libvips on the AMD64 runner. The frontend uses Node 22 with Vite's minimum of 22.12 on the 22.x line and the locked Yarn 4.14.1 via Corepack. The Docker build enables CGO on Go 1.27 Bookworm with `libvips-dev` and `pkg-config`, and uses `libvips42` in the runtime. The native job requires both the runner and Docker daemon to report ARM64. It builds a `linux/arm64` image with local loading. The smoke uses the local image ID and checks Linux/ARM64 metadata, source revision and binary startup version, frontend assets, libvips linkage, login, scrobbling, default-disabled Spotify execution, portable v4 and exact personal Wrapped save and replay. This is native runtime smoke coverage. The full Go suite runs separately on the AMD64 job.

PR workflows have read-only repository permissions and the native smoke uses standalone disposable Docker resources and isolated credentials. It has no registry write step. The existing publish workflow has its own manual trigger, fork-and-main gate, and scoped package permission. Phase 6.2 authorization covers the fork push and PR checks only. Merge, RC tag, publish and hardware deployment each remain separately approved.

### Phase 6.2 · Remote preflight, 20 December 2026

The initial approved candidate was `e4e56bfda74597028af6330923d52290a805cf12`. The branch was clean at preflight. The fork's live `main` was `b6d536d050b290b31139664a955a7645d5af9ff4` and its feature branch was `03453bb7c5b5c5c789372603db36013853094ea9`, an ancestor of the candidate. A matching open PR was absent. The feature push and PR checks have no publishing or Pages deployment trigger. The production assets excluded the development preview and disposable smoke fixture names, and eight offline packaging checks passed.

The authenticated terminal push reached the fork. The owner approved `179fb6297d46d9d30c69a8a9fb3ee07237794424` as the revised Phase 6.2 candidate on 20 December 2026. Live refs confirm `feat/listening-sources` at that SHA and `main` at `b6d536d050b290b31139664a955a7645d5af9ff4`. The only differences from its parent `e4e56bf` are `ROADMAP.md` and this guide. The GitHub integration returned HTTP 403 `Resource not accessible by integration` when opening the draft PR against `main`. No matching open PR or pull-request workflow run was found for the revised candidate. The existing branch is ready for authenticated draft PR creation. AMD64 and native ARM64 CI remain pending.


## Phase 6.2A · Integrated v0.5.0 and Wrapped Premiere Lock

The release now includes Wrapped, source-aware Wrapped, the Spotify import workflow, source-aware analytics and Personal Music Charts under v0.5.0. Future v0.6.0 scope remains open. No published prerelease or application version identifier changes in this checkpoint.

Review the new candidate SHA and renew the existing non-publishing AMD64 and native ARM64 CI checks before advancing. Continue with the existing feature branch when separately authorized. Earlier Phase 6.2 preflight evidence applies to the SHA recorded above.

Use synthetic Wrapped data for every CI, desktop, TEST and STAGING verification. The optional lock should use the explicit premiere timezone and `12-31T00:00` for the December 30 to 31 transition. Check the locked screen, direct API denial, earlier-year access and the unlock boundary with synthetic fixtures. Do not generate, inspect or report real 2026 Wrapped statistics during rollout or acceptance, even to test the warning or override. Confirm configuration and the spoiler-free status response during any separately approved deployment.

The premiere controls availability. The annual reporting interval stays independent, so a partial December 31 edition and the separately generated full-year edition can coexist. See the [Wrapped premiere settings and limitations](https://github.com/jason-roesgen/Koito/blob/main/WRAPPED.md#annual-premiere-lock).

Local acceptance passed on 20 December 2026. The full Go suite, focused Wrapped race checks, 54 frontend tests, TypeScript, the production frontend build and `git diff --check` passed. Synthetic Chromium checks at 1440 × 960 and 390 × 850 covered direct presentation, Playground and Studio navigation, earlier years, source preference changes, refresh, a manipulated browser clock, reduced motion and the keyboard warning and confirmation. Synthetic HTTP tests covered saved and staged editions, archive ownership, the exact Berlin boundary, alternate zones, DST gaps and folds, the independent full-year cutoff and unchanged stored snapshots. With the lock enabled, the disposable Spotify execution scenario also passed replay, portable recovery and concurrent ListenBrainz submission checks. The frontend tools emitted the existing Node deprecation warning. CI and hardware results for the revised candidate are pending.

## Exact-image contract for later TEST and STAGING

1. After approved merge, verify the intended merged `main` source and its required checks. Agree on an unused SemVer prerelease tag, such as `v0.5.0-rc.2` if available. Keep the existing prerelease immutable. The manual ARM64 workflow requires the new Git tag to resolve to the selected `main` source and derives the image tag as `jr-<git-tag>`. The workflow builds and smoke-tests that exact local image ID before pushing.
2. Record fork, full Git SHA, Git tag, workflow run and attempt, tested image config ID, build log with resolved base images, registry digest and `linux/arm64` platform. Keep the `release.json`, registry manifest and smoke artifacts. A successful non-publishing PR job has a local image config ID. A registry manifest digest only exists after publication. Tool and base-image tags can move, so rebuilding the same source does not establish image identity.
3. Use `docker buildx imagetools inspect` on the recorded image reference. If the digest is an index, record both the index digest and the descriptor digest for `linux/arm64`. Test the exact ARM64 manifest. For a single manifest, the recorded digest is its deployment reference. After a pull by digest, use `docker image inspect` to verify platform, release label, source revision and the matching image config ID. After startup confirm the container's image ID, startup binary version and About version.
4. Record the actual digest in both environments and retain the tested evidence. A new image digest requires a new validation decision. Publication is not deployment, and TEST acceptance does not authorize STAGING or production.

[ARM64 PR workflow](https://github.com/jason-roesgen/Koito/blob/main/.github/workflows/arm64-docker-smoke.yml) · [Release versioning and recovery policy](https://github.com/jason-roesgen/Koito/blob/main/VERSIONING.md)

### Proposed publication operations, pending separate approval

After verified candidate CI and separately approved merge, record and revalidate the exact resulting `main` SHA and all checks covering it. Agree on an unused prerelease tag, tentatively `v0.5.0-rc.2` if available, and verify that both the Git tag and corresponding GHCR tag are absent. Create the annotated Git tag at that exact SHA and push only `refs/tags/<approved-rc>`. Confirm the peeled remote tag points to the same SHA. This tag may trigger the repository's existing tag-based workflows, including its documentation workflow. Then dispatch **Publish ARM64 release to GHCR (manual)** with `main` and `version=<approved-rc>`. The workflow refuses a tag that points at a different source.

Verify successful native smoke and publication, record the run, compare the released image config ID and source revision with the smoke evidence, and resolve the immutable `linux/arm64` deployment digest from the registry manifest before TEST. A successful PR image is ephemeral. CI acceptance or RC publication does not authorize hardware access or deployment.

## Isolated Raspberry Pi 4 #2 TEST

DEV stays on the desktop. TEST uses Raspberry Pi 4 #2. STAGING and PROD are separate environments on Raspberry Pi 4 #1. Before hardware work, obtain approval and confirm the Pi #2 host and access method, 64-bit OS and Docker daemon, RAM, storage medium, available capacity, desired local port and access path, new data/config/backup paths, and availability of a separate Navidrome TEST instance or approval to provision one. Ask for local credential setup, not secrets in chat. STAGING additionally needs its own mutually exclusive port, mount, database, user credentials and network route on Pi #1.

Use a unique Compose project such as `koito-jr-test`, a dedicated empty data mount at `/etc/koito`, and a private test network or loopback publication. Choose a verified free host port. Set independent login and API credentials, enable the login gate, disable unattended startup imports during fixture testing, and leave `KOITO_EXPERIMENTAL_SPOTIFY_IMPORT` unset or false. Start with restart policy `"no"` so failed starts and recovery signals are visible. Use an approved durable restart policy only after recovery and health behavior are verified. Keep the container image and backup paths separate, and inspect the running container's mounts and port before ingesting. Use fresh accounts and synthetic data. Provision a TEST-only connection and verify no production ingestion routes, tokens, mounts or database copies are in use.

For later approved TEST deployment, create the project in a dedicated directory. Supply an absolute writable data path, a free host port and a verified ARM64 digest. Set the initial username and password locally in a mode-0600 `koito-test.env`. Its bootstrap credentials are only needed for the initial setup.

```yaml
services:
  koito:
    image: "${KOITO_TEST_IMAGE:?Set the approved ARM64 digest reference}"
    platform: linux/arm64
    restart: "no"
    env_file: ./koito-test.env
    environment:
      KOITO_BIND_ADDR: "0.0.0.0"
      KOITO_CONFIG_DIR: /etc/koito
      KOITO_LISTEN_PORT: "4110"
      KOITO_LOGIN_GATE: "true"
      KOITO_SKIP_IMPORT: "true"
      KOITO_EXPERIMENTAL_SPOTIFY_IMPORT: "${KOITO_TEST_SPOTIFY_EXECUTION:-false}"
    ports:
      - "127.0.0.1:${KOITO_TEST_PORT:?Choose a free loopback port}:4110"
    volumes:
      - type: bind
        source: "${KOITO_TEST_DATA:?Use a new dedicated absolute directory}"
        target: /etc/koito
        bind:
          create_host_path: false
```

Use `docker compose -p koito-jr-test config --quiet` and `docker compose -p koito-jr-test config --images` to verify configuration and image selection before an approved start. Confirm the test dataset and mount through the running service's inspection. For access from another host use a separately approved private path to the loopback listener.

### Physical storage and workload progression

Treat sizes below as desktop artifacts. Peak observations can occur at different instants. Sum them conservatively when budgeting shared storage, then measure actual allocations on the Pi.

| Component | Measured artifact or allocation |
|---|---:|
| Million-observation synthetic input across 100 files | 274 MiB |
| Writer final SQLite DB, peak allocated WAL and open scratch | 828 MiB, 629 MiB, 1.51 GiB |
| Portable v4 source export and destination re-export | About 395 MiB each |
| Restore destination DB, peak allocated WAL and open scratch | 548 MiB, 552 MiB, 904 MiB |
| Restore upload staging file | 395 MiB |

The components total about **6.3 GiB** if retained together, plus roughly **1.35 GiB** for one copy of each final database. Use **12 GiB usable free space** as an initial planning floor for this disposable run on one filesystem. Add the actual backup size if existing TEST data is larger, and budget the comparison database, image layers, logs, temp filesystem and growth of archived plans separately where they share storage. Confirm free space and inodes for every mount and temporary directory. Record `df`, allocated bytes for DB, WAL, upload staging, scratch, backup and container logs. Scratch can be open but unlinked. Check process open files or filesystem free space during the run when directory totals miss it. Avoid memory-backed scratch for the full campaign on a constrained Pi. The planning floor is not a claim about Pi consumption.

1. Start with the native image smoke and a small synthetic scrobble and Wrapped fixture. Confirm schema 020, login and replay-safe defaults, monitor CPU, temperature, throttling, available memory, swap, cgroup memory peak where available, and disk/WAL growth.
2. Advance to a small reviewed Spotify fixture, such as the 5,000-observation and 120-recording configuration in the writer guide. Measure analysis, confirmation, batches, cancellation or restart, and exact replay. Rehearse authenticated portable restoration in a maintenance window and test contention separately from ordinary usage.
3. Use the desktop 260,000-listen dataset shape for rankings, charts, repeat sessions, certifications and Wrapped concurrent with synthetic ingestion. Sample first and warm latency, staging duration, scrobble p50/p95/max, statuses, stored counts, RSS and WAL. Check that SQLite integrity and foreign keys pass.
4. Only then reuse or regenerate the million-observation fixture with the same occurrence manifest and verified sizes. Retain one reconciled lineage from import through v4 export, atomic restore and re-export. The repository benchmark scripts launch a native binary and inspect disposable SQLite state. Use them to reproduce the fixture and diagnostics. For exact packaged-image acceptance, drive the reviewed flows against disposable containers running the recorded digest and collect equivalent measurements. Label native-binary measurements separately.

Pause scaling on unexplained event or replay differences, irreversible recovery failures, loss of endpoint responsiveness, repeated retryable failures outside the expected restore window, OOM or swapping pressure, thermal throttling, or space growth that exhausts the measured reserve. Review measured CPU or I/O contention and storage allocation before changing deployment or optimization targets. Phase 5’s desktop mixed result remains a comparison point, not a hardware threshold.

## Migration and backup recovery

Verified for disposable v0.4.0 schema 002 and RC1 schema 004 installations upgrading to 020. Phase 5 also covered a schema-019 backup, preservation of legacy Wrapped bytes, and reopening personal v2 snapshots. Rehearse again from the actual source image and data shape on isolated storage before any STAGING or PROD upgrade.

1. Record starting schema, image digest, configuration and data mount. Quiesce writers. Stop the isolated service before copying its entire data directory, with any SQLite sidecars. Alternatively use the SQLite backup API for a consistent database snapshot and separately back up the matching config and files. Take the backup outside the target directory and verify it independently.
2. Against the offline backup, run `PRAGMA integrity_check;`, `PRAGMA foreign_key_check;` and `SELECT MAX(version_id) FROM goose_db_version WHERE is_applied=1;`. Require `ok`, no foreign-key rows and the expected starting schema. Record counts and representative identities, user IDs, classifications and archived reports without logging private content.
3. Upgrade a copy. If startup or migration is interrupted, keep the failed copy and logs. Check the data path, space, schema and integrity before deciding whether to retry from the verified backup. Confirm the exact candidate, accepted logins and prior keys, expected event counts, original legacy archives and new personal archive persistence after restart.
4. For rollback, stop the candidate and retain its entire newer dataset separately, including post-upgrade archives and listens. Restore the matching pre-upgrade backup to a new path and point the previous image digest at that path alone. Run integrity and foreign-key checks and validate login and scrobbling. Do not boot the older image against the upgraded database. Keep the upgraded copy for reconciliation. Portable v4 alone cannot recover personal or legacy Wrapped archives, credentials or active job state.

```sh
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/test_wrapped_upgrade.py \
  /path/to/v0.4.0-koito /path/to/candidate-koito --rc1 /path/to/v0.5.0-rc.1-koito
```

## Actual Navidrome validation

On an approved TEST Navidrome instance, configure its ListenBrainz integration with a dedicated Koito token labeled and assigned to Navidrome. Play a known generated recording and reconcile the request, stored event owner and source. Repeat the same submission and check for one persisted event. With a small controlled TEST interruption, record Navidrome’s retry timing and whether it actually resubmits after a temporary failure. Repeat alongside analytics and Spotify execution. For portable restore, verify retryable 503 responses and `Retry-After`, use a maintenance window, and reconcile every acknowledged or retried controlled submission. Synthetic HTTP responses establish Koito behavior only. Navidrome may not automatically resubmit on a particular deployment.

Configure Wrapped’s TEST Subsonic integration separately. Verify unique recording matching, authenticated play, seek where the selected stream supports it, track changes, pause, mute, and missing or ambiguous audio fallback. Check no unauthorized stream access or new listening events from Wrapped playback. Keep the existing soundtrack behavior in scope. Cue Points remains outside this candidate.

## Private Spotify archive and final gates

After isolated synthetic acceptance, request separate permission to use the real archive in TEST. Confirm available space, backups, operating window, intended owner and Spotify account, and privacy controls for uploads, scratch and logs. Review the safely staged archive structure against the running version’s limits before applying. The current preview allows at most 128 files, 16 MiB per file, 2 GiB of total input, 512 MiB of internal spool and 1.2 million observations. The portable restore upload limit is 1 GiB. Validate reverse-proxy body and idle limits independently in TEST. Do not change or forward original files without agreement. Keep execution disabled during upload and analysis. Review eligibility counts across policies, ambiguities, competing recording identities, overlaps, replay and offline playback evidence. Choose policy after reviewing those results. Enable execution only in TEST when separately approved, then confirm and run exactly the reviewed plan after execution approval.

Reconcile committed events, exclusions, pending conflicts and exact measured totals. Verify source-aware analytics, certifications, charts and Wrapped, then export v4 and recover into a second isolated destination. Compare recorded identities and evidence, and verify archive preservation separately through SQLite backup. Retain or remove private artifacts according to the approved handling plan. Disable the experimental writer again after the agreed test.

Proceed to separately approved STAGING with the same digest only after TEST acceptance. Validate isolated mounts, storage, ingestion, migration and recovery. Then confirm the final release version, publication, backup and production rollout in a separate approval. No remote work or hardware deployment was performed in Phase 6.1.
