---
title: Listening Sources release validation
description: Koito JR candidate validation, Raspberry Pi evidence, desktop Spotify privacy checks and portable recovery.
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

Use a signed-in browser for draft PR actions. Open the [comparison in the fork](https://github.com/jason-roesgen/Koito/compare/main...feat/listening-sources?expand=1), with `main` as base and `feat/listening-sources` as compare. Reuse an existing open PR when present. Otherwise choose **Create draft pull request** and use the proposed title **feat: integrate Listening Sources and Koito Wrapped for v0.5.0**. Record the PR URL and head SHA. Opening a draft on this branch triggers the pull-request checks.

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

## Phase 6.2B · Integrated candidate CI acceptance

On 20 December 2026, the approved candidate was `537492093811271a726e665f29cf93ae951087a5`. The two earlier Phase 6.2 candidates were superseded before CI acceptance. The fork's live `main` was `b6d536d050b290b31139664a955a7645d5af9ff4`, and the feature branch was `179fb6297d46d9d30c69a8a9fb3ee07237794424`. Both are ancestors of the approved candidate. Existing branch and PR triggers do not publish registry images or deploy Pages. A normal push over SSH failed with public-key authentication, and HTTPS had no usable credential. No matching open PR or pull-request runs for the candidate were found at this checkpoint.

After the owner ran the authenticated terminal push, a live reference check confirmed `feat/listening-sources` at the exact approved candidate and `main` at the previously verified SHA. The terminal reported `Everything up-to-date`. The GitHub integration returned HTTP 403 when creating the draft PR. No matching PR or PR runs were found during preflight. The owner subsequently opened PR #19 from the signed-in comparison. The SHA-qualified push below records the operation that keeps local documentation commits separate.

```sh
git -C /home/jason/Projects/Koito-listening-sources push origin 537492093811271a726e665f29cf93ae951087a5:refs/heads/feat/listening-sources
```

Local acceptance from Phase 6.2A includes the full Go and focused race suites, 54 frontend tests, TypeScript, production build and synthetic desktop and mobile Chromium. Phase 6.2B rechecked the controlled server clock, named timezone configuration, all source scopes, the exact unlock boundary, archive ownership and untouched saved snapshots. Eight offline release-packaging tests passed. The smoke harness's eight Listening Sources HTTP checks also passed against a disposable local AMD64 binary, including portable v4, replay-safe Wrapped saving and default-disabled Spotify execution. The Docker-mode frontend bundle excluded synthetic demo messages and the development-only Wrapped archive preview. The local Docker socket rejected access. Enabling the lock at server startup was verified with the disposable binary. The run evidence below supplies the native container result.

Phase 6.2B completed on 20 December 2026. [PR #19](https://github.com/jason-roesgen/Koito/pull/19) was open for review with head `537492093811271a726e665f29cf93ae951087a5` and base `b6d536d050b290b31139664a955a7645d5af9ff4`. All four jobs checked out the GitHub-generated merge revision `0ea6860e16b12907ce420eec2f4c70f7ea0c1d63`. The two commit parents matched those refs and GitHub's merge tree matched the local head tree exactly at `a62687e081ac165e8450e8e21ef23e617955d8d3`. The local documentation checkpoints are outside the tested source.

| Workflow | Result and evidence |
|---|---|
| [Test #17](https://github.com/jason-roesgen/Koito/actions/runs/50683296824) | AMD64 Go build and suite passed with 15 packages reporting success. The scanner reported no vulnerabilities. The frontend passed 54 tests and 80 additional calendar executions across four timezones, TypeScript, production build and the development-preview exclusion assertion. |
| [Build and test (publishing disabled) #35](https://github.com/jason-roesgen/Koito/actions/runs/50683296827) | AMD64 Go build and suite passed with 15 packages reporting success. |
| [Native ARM64 Docker smoke #16](https://github.com/jason-roesgen/Koito/actions/runs/50683296825) | An `aarch64` host on `ubuntu-24.04-arm` passed the native Docker daemon architecture check, built and loaded `linux/arm64`, passed eight packaging tests and all 35 smoke checks, and cleaned up the disposable resources. |

The ARM64 [evidence artifact](https://github.com/jason-roesgen/Koito/actions/runs/50683296825/artifacts/17389251663) matched its advertised archive digest. It records startup, readiness, image and runtime version `ci-arm64-0ea6860e16b1`, image revision `0ea6860e16b12907ce420eec2f4c70f7ea0c1d63`, and local image config ID `sha256:70df8925d8fb7c8ff2cf9cd4c19c1b94e78d38276aa78166e880043b9b91c38a`. It also records successful portable v4, replay-safe Wrapped saving and default-disabled Spotify execution checks. The workflow built an ephemeral local image without a registry manifest. Premiere Lock was covered by the controlled-clock Go suite and disposable AMD64 startup. A named-timezone startup and lock smoke on the exact separately approved ARM64 TEST image remain Phase 6.3 gates.


## Phase 6.3 · Proposed pre-merge TEST image

The current release workflow is manual, requires `refs/heads/main`, and checks that an existing SemVer Git tag resolves to the selected source. It cannot publish the feature branch directly. The PR workflow uploads diagnostics and keeps its Docker image on the runner. After Phase 6.2B passes and with separate approval, use a trusted disposable native Linux ARM64 builder to build and smoke-test the exact accepted PR head. Use a detached checkout of that full SHA. Verify `git rev-parse HEAD`, the clean tree, `uname -m` and the local Docker daemon architecture before building. The example uses the current candidate. Substitute a later SHA only after that candidate passes the same checks.

```bash
set -euo pipefail
candidate=537492093811271a726e665f29cf93ae951087a5
version="ci-arm64-${candidate:0:12}"
image="ghcr.io/jason-roesgen/koito-test:sha-${candidate}"
test "$(git rev-parse HEAD)" = "$candidate"
test -z "$(git status --porcelain)"
case "$(uname -m):$(docker info --format '{{.OSType}}/{{.Architecture}}')" in
  aarch64:linux/aarch64|aarch64:linux/arm64|arm64:linux/aarch64|arm64:linux/arm64) ;;
  *) exit 1 ;;
esac
docker buildx build --builder default --platform linux/arm64 --load \
  --build-arg "KOITO_VERSION=$version" \
  --label "org.opencontainers.image.revision=$candidate" \
  --label "org.opencontainers.image.version=$version" --tag "$image" .
image_id=$(docker image inspect --format '{{.Id}}' "$image")
smoke_dir=$(mktemp -d)
python3 .github/scripts/docker_smoke.py --image "$image_id" --work-dir "$smoke_dir" \
  --architecture arm64 --expected-revision "$candidate" --expected-version "$version"
```

Before the separately approved push, verify the Premiere Lock against that image on a separate disposable synthetic volume. Confirm the configured timezone is accepted at startup, the public status shows December 31 at 00:00 local, current-year direct access returns HTTP 423 before the boundary, and historical access works. Use the injected-clock Go regressions for exact boundary and rollover. Use a future synthetic schedule to exercise locking if the December premiere has already occurred.

Use a separate GHCR package `jason-roesgen/koito-test` with a single authorized writer and restricted package access where supported. Confirm absence of the exact source-SHA tag using authenticated registry evidence. Proceed only on a definite missing-manifest response. A denial, network error or ambiguous response blocks publication. The existing release helper is hard-coded to the release package and tag format. Verify the local tag still resolves to the smoke-tested config ID, then push once and record the remote manifest immediately.

```bash
set -euo pipefail
test "$(docker image inspect --format '{{.Id}}' "$image")" = "$image_id"
docker push "$image"
docker buildx imagetools inspect "$image" --format '{{json .Manifest}}'
```

Record the registry digest, config ID, revision label, platform, build and smoke evidence. For an index, resolve its `linux/arm64` descriptor and verify the referenced manifest config matches the smoke-tested ID. Pull the immutable manifest digest on the authorized builder and confirm the pulled architecture, config ID, revision and version. Set `arm64_digest` to the verified ARM64 manifest digest from the registry response.

```bash
set -euo pipefail
deployment="ghcr.io/jason-roesgen/koito-test@$arm64_digest"
docker pull --platform linux/arm64 "$deployment"
observed=$(docker image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}} {{index .Config.Labels "org.opencontainers.image.revision"}} {{index .Config.Labels "org.opencontainers.image.version"}}' "$deployment")
test "$observed" = "linux/arm64 $image_id $candidate $version"
```

Supply only that digest to the isolated TEST procedure. This proposal requires no Git release tag or merge and leaves the release package and existing workflow alone. Registry writes and Pi access each require separate approval.

### Phase 6.3A · Dedicated ARM64 TEST publisher

On 20 December 2026 the authorized source remained `537492093811271a726e665f29cf93ae951087a5`, tree `a62687e081ac165e8450e8e21ef23e617955d8d3`. A live GitHub check confirmed the accepted feature ref and identical `0ea6860` PR merge tree. This host is AMD64 and Docker denied access to its socket. The existing Koito Actions publisher only accepts tagged `main` commits. PR #19's CI artifact contains evidence for an ephemeral image and cannot supply the authorized candidate image. No native build or registry push was performed during local preparation.

The local implementation under `ops/koito-test-publisher` is a standalone template. A hosted run needs a separate private repository named `jason-roesgen/koito-test-publisher`. Its workflow uses a hosted native Linux ARM64 runner, checks out the pinned public Koito source separately, and uses that repository's ephemeral `GITHUB_TOKEN` to publish exclusively to the authorized TEST package. The image links the private publisher for package access and records the Koito source URL, exact revision and CI-only binary version separately. The accepted product SHA and version files stay unchanged. GitHub requires a manually triggered workflow to exist on its own default branch. [Manual dispatch](https://docs.github.com/en/actions/how-tos/manage-workflow-runs/manually-run-a-workflow) · [Hosted runners](https://docs.github.com/en/actions/reference/runners/github-hosted-runners) · [Package permissions](https://docs.github.com/en/packages/learn-github-packages/configuring-a-packages-access-control-and-visibility)

#### Installation checkpoint, 20 December 2026

The owner reported creating the private publisher and explicitly approved installation and dispatch. The GitHub integration returned HTTP 404 for the repository and workflow, and SSH returned `Permission denied (publickey)` in this session. The private badge, default branch and run state need to be verified in the owner's signed-in GitHub session. No workflow installation or dispatch was verified and no registry result is available.

The separate local checkout `/tmp/koito-test-publisher.yOPzmg` contains publisher commit `f3855d99ac21ec11638b5bce4911e22865a8299d`. Its Git tree is identical to the reviewed template in `24f02ba`. After confirming the **Private** badge, install it with:

```bash
git -C /tmp/koito-test-publisher.yOPzmg push -u origin main
```

Open [the reviewed workflow](https://github.com/jason-roesgen/koito-test-publisher/actions/workflows/publish.yml), select `main`, and choose **Run workflow**. The workflow declares the necessary job permissions. For an existing TEST package, verify its private visibility and the dedicated publisher's package write access before dispatch. If the run remains inaccessible through the integration, download the run's evidence artifact and provide the ZIP and run URL for verification.

#### Workflow #1 acceptance

Phase 6.3A passed on 20 December 2026. The owner supplied the original evidence ZIP from [publisher run 50688428035, attempt 1](https://github.com/jason-roesgen/koito-test-publisher/actions/runs/50688428035). The ZIP passed integrity checks and its SHA-256 is `a8434c162a3a1ef28d9a0b2113f217dd6f2ad85f2a9cc0fd4745cda20c9e87f6`. The GitHub integration returned HTTP 404 for the private run and artifact API, so this acceptance uses the supplied archive and the authenticated registry readback and digest pull recorded by that run.

| Evidence | Verified result |
|---|---|
| Source | `537492093811271a726e665f29cf93ae951087a5`, tree `a62687e081ac165e8450e8e21ef23e617955d8d3`. The publisher revision was `f3855d99ac21ec11638b5bce4911e22865a8299d`. |
| Build | Native `aarch64` host, Docker 28.0.4 client and daemon on `linux/arm64`, buildx 0.39.1 and BuildKit 0.20.2. The build log records resolved Node, Go and Debian base-image digests. Both runs reported binary version `ci-arm64-537492093811` and config ID `sha256:3bb9efa75078d3d72ce849410cf2aaeddc4a471b7b4be360954d99b216dfa474`. |
| Registry | Only `ghcr.io/jason-roesgen/koito-test:sha-537492093811271a726e665f29cf93ae951087a5` appears in the push log. The push digest and registry readback match. The registry manifest and ARM64 platform manifest share `sha256:bcf896392fe456fb5c06b27b45b9f9e245c5f16369647c1152144fe67d1b9f90`. The digest-pulled container used the same image config ID as the tested local build. |
| Container checks | Both pre-push and digest-pulled runs passed all 35 checks and cleanup. Checks covered startup and readiness, image and binary version, auth, ingestion, portable history v4, replay-safe personal Wrapped saving, and Spotify execution off by default. |
| Premiere and database | Both passes recorded 29 passing checks on synthetic fixtures. They verified migration 020 and SQLite quick check, production packaging exclusions, December 31 at 00:00 in Europe/Berlin at first startup, real server-time unlock at a controlled schedule, protected current-year responses, past-year access without spoilers, and unchanged legacy and personal snapshots. |

Immutable Phase 6.3B reference:

```text
ghcr.io/jason-roesgen/koito-test@sha256:bcf896392fe456fb5c06b27b45b9f9e245c5f16369647c1152144fe67d1b9f90
```

#### Remote setup after review

1. In GitHub, create an empty **private** repository `jason-roesgen/koito-test-publisher`. If it already exists, confirm ownership, trusted content and Actions settings before changing it. Keep repository permissions restricted. Do not give the new repository access to the production package.
2. If `jason-roesgen/koito-test` already exists, check its visibility and authorized writers. Give only the private publisher the necessary write access in the TEST package's **Manage Actions access** settings. For a first publication, GitHub uses private visibility by default. Keep the TEST package private and ensure no other writer can race the guarded push. If authenticated GHCR does not explicitly return `MANIFEST_UNKNOWN` for the target, stop. A package-creation or permission limitation needs resolution in the TEST package before retrying. [Container Registry visibility](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry)
3. From an authenticated terminal, copy the reviewed template into a new checkout and push it only to the private publisher's default branch. For an empty repository:

```bash
set -euo pipefail
koito=/home/jason/Projects/Koito-listening-sources
publisher_dir=$(mktemp -d)
git -C "$koito" archive HEAD:ops/koito-test-publisher | tar -xf - -C "$publisher_dir"
git -C "$publisher_dir" init -b main
git -C "$publisher_dir" add -- .github/workflows/publish.yml premiere_smoke.py registry.py test_registry.py
git -C "$publisher_dir" commit -m 'ci: add dedicated Koito ARM64 TEST publisher'
git -C "$publisher_dir" remote add origin git@github.com:jason-roesgen/koito-test-publisher.git
git -C "$publisher_dir" push -u origin main
```

4. In that private repository's **Actions** tab, open **Publish immutable Koito ARM64 TEST candidate**, select `main`, and choose **Run workflow**. The workflow has no push trigger or free-form destination input. It will only run from the named repository and owner account. It checks native host and Docker architecture, builds the fixed Koito SHA, records base dependencies and image identity, tests the actual build, authenticates to GHCR, checks tag absence, pushes the single authorized SHA-specific tag, verifies the registry's manifest against the push and tested config ID, then pulls and repeats smoke tests by ARM64 digest. Capture the run URL and inspect `registry.json` and both smoke reports. If a failure occurs after push, retain the result and investigate the existing immutable digest before doing anything else.

The new smoke checks enable Premiere Lock on the image's first startup with a blank synthetic volume, verify the Berlin timezone and the December 31 midnight default, check SQLite migration 020 and production packaging, then use a near-future schedule to observe the actual image lock and unlock against its server clock. They exercise protected live, personal, preview, saved, soundtrack and export/report responses, verify that earlier years remain accessible, and compare the saved snapshots after unlocking. The application clock and image contents are left intact. The approved candidate's existing injected-clock Go tests cover the exact December boundary and rollover. The HTTP rehearsal on the disposable AMD64 binary passed named-timezone startup, migration 020, protected routes, automatic scheduled unlock and snapshot comparison. Five offline TEST registry regressions and eight existing packaging tests passed, and the publisher YAML and shell blocks passed offline validation. Native pre- and post-publication smoke, registry authorization and tag availability, and the final immutable image reference are pending.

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

### Phase 6.3B host inspection and deployment preparation

Read-only inspection on 21 December 2026 confirmed the approved SSH endpoint as `pi-4-node-02`, Raspberry Pi 4 Model B Rev 1.5.

| Area | Observed on Pi 4 #2 |
|---|---|
| OS and CPU | Debian GNU/Linux 13 (Trixie), kernel `6.18.60+rpt-rpi-v8` on `aarch64`, 64-bit `arm64` userspace. Four Cortex-A72 cores, reported range 600–1800 MHz. |
| Memory and swap | 3.7 GiB RAM visible, with 3.5 GiB available at inspection. 2 GiB zram swap active, with no usage. |
| Docker and access | Docker CLI, daemon, Compose and containerd services were absent. Neither the system nor user Docker socket was present. No `docker` group or existing Docker data directory was found. Docker version, daemon architecture, access, containers and networks are unavailable at this checkpoint. |
| Listening ports | TCP 22 on IPv4 and IPv6. TCP 14110 had no listener. UDP listeners were on 5353, 546, 52013 and 57476 at the time of inspection. |
| Storage | One 59.5 GiB SD device (`mmcblk0`, product `SN64G`). The 59 GiB ext4 root at `/` had 52 GiB free and 3.61 million free inodes. The vfat boot volume at `/boot/firmware` had 430 MiB free. `/srv`, `/opt`, `/mnt` and `/media` are on root, and `/tmp` is a 1.9 GiB tmpfs. No SSD was visible. |
| Application paths | `/srv/koito-test` is available for provisioning. No Koito directories were found in the inspected application paths. The top-level `/srv` is root-owned. |
| Thermal and storage health | 39.9 °C and `get_throttled=0x0` at idle. The readable current-boot kernel journal had no matching SD, ext4, I/O or undervoltage warnings. No SD wear counters or drive-health utility were available. Card endurance and loaded thermals remain unverified. |

The microSD meets the capacity and inode requirements for startup and small synthetic smoke testing. Its 52 GiB free exceeds the 12 GiB campaign planning floor. Use an approved USB 3 SSD for sustained import, restore and recovery writes, and keep a verified backup on separate media. Mount the SSD at a verified location and update the data and scratch bind paths before a heavy run. Confirm Docker's actual data root once installed.

On 21 December 2026, the owner approved Docker provisioning and deployment. The APT key fingerprint, signed Trixie release metadata and SHA-256 of its stable ARM64 package index were verified on the workstation. The owner ran the reviewed installer in an authenticated terminal. A follow-up SSH check confirmed `docker.service` enabled and active, Docker CLI 29.10.2, Compose v2.40.3, and the local socket owned by `root:docker`. Daemon access requires interactive sudo. The Docker and containerd storage paths and `/srv` all had 52 GiB free on the root ext4 filesystem. Port 14110 and `/srv/koito-test` were available before deployment. Daemon architecture, the private digest pull and physical smoke remain pending.

GitHub reported PR #19 open and unmerged, with head `e06183ffb0515b27c18e8f473fd99359c52ea8fe` on the fork and base `main`. Compared with accepted source `537492093811271a726e665f29cf93ae951087a5`, the PR head adds release documentation and the isolated publisher workflow template, registry guard and Premiere smoke tooling under `ops/koito-test-publisher`. The app, migrations, production workflows, Dockerfile and build context rules are identical to the accepted source. Local commit `3ee7c10` follows the PR head and adds digest acceptance evidence to the roadmap and this guide. Use the accepted ARM64 digest for this checkpoint. [PR #19](https://github.com/jason-roesgen/Koito/pull/19)

#### Docker provisioning on Pi 4 #2

The reviewed installer is `ops/koito-test-pi/install-docker.sh`. From the repository root on the workstation, use the approved OpenSSH agent to copy it to Pi #2, then run it from an interactive SSH terminal so sudo can prompt locally. The installer verifies the official key and signed release, selects Docker Engine and the newest available official Compose 2.x plugin, and stops if the APT simulation proposes removals or upgrades of installed packages. It provisions the system Docker socket for use through sudo. Adding a user to the `docker` group would grant root-equivalent Docker access. [Docker Engine installation on Debian](https://docs.docker.com/engine/install/debian/) · [Docker access and permissions](https://docs.docker.com/engine/install/linux-postinstall/#manage-docker-as-a-non-root-user)

```bash
scp -o StrictHostKeyChecking=yes -o UpdateHostKeys=no \
  ops/koito-test-pi/install-docker.sh jason@192.168.178.55:koito-install-docker.sh
ssh -t -o StrictHostKeyChecking=yes -o UpdateHostKeys=no jason@192.168.178.55 \
  'bash ~/koito-install-docker.sh'
```

Before pulling the TEST image, require Engine 28.0.0 or newer, a native Linux ARM64 daemon, expected cgroup resource controls, and free space on the actual Docker storage filesystem. Docker Engine 29 on fresh installations can store image data under `/var/lib/containerd`; check that filesystem alongside Docker's data root. Confirm the proposed port and container and network names are still available. [Docker daemon data directory](https://docs.docker.com/engine/daemon/#daemon-data-directory)

#### Isolated TEST Compose plan

Use Docker Engine 28.0.0 or newer for this loopback-published configuration. On older engines, pause and agree on a verified isolation plan before publishing the port. Reserve port 14110 for TEST and keep it out of reverse proxy and router configurations. Use an empty, TEST-only data directory. If heavier testing moves to SSD, keep the same protections and point the bind paths at the verified SSD mount. Use a separate verified backup destination for recovery from media failure. [Docker localhost publishing](https://docs.docker.com/engine/network/port-publishing/)

After approval, verify that `/srv/koito-test` is available for TEST and provision the directories using the approved operator account:

```bash
set -euo pipefail
test ! -e /srv/koito-test
test ! -L /srv/koito-test
sudo install -d -m 0700 -o "$(id -u)" -g "$(id -g)" /srv/koito-test
install -d -m 0700 /srv/koito-test/{config,data,scratch,backups}
cd /srv/koito-test/config
(umask 077; set -o noclobber; {
  printf 'KOITO_DEFAULT_USERNAME=koito-test-synthetic\nKOITO_DEFAULT_PASSWORD='
  openssl rand -hex 24
} > koito-test.env)
chmod 0600 koito-test.env
```

Save the following as `/srv/koito-test/config/compose.yaml`. The 2-vCPU, 1 GiB RAM and 1 GiB combined RAM-plus-swap budget is an initial smoke limit. Revisit it using measured Pi headroom before large jobs.

```yaml
name: koito-jr-test
services:
  koito:
    container_name: koito-jr-test-koito
    image: ghcr.io/jason-roesgen/koito-test@sha256:bcf896392fe456fb5c06b27b45b9f9e245c5f16369647c1152144fe67d1b9f90
    platform: linux/arm64
    pull_policy: never
    restart: "no"
    cpus: 2.0
    mem_limit: 1g
    memswap_limit: 1g
    env_file: ./koito-test.env
    environment:
      KOITO_BIND_ADDR: "0.0.0.0"
      KOITO_CONFIG_DIR: /etc/koito
      KOITO_LISTEN_PORT: "4110"
      KOITO_LOGIN_GATE: "true"
      KOITO_SKIP_IMPORT: "true"
      KOITO_DISABLE_MUSICBRAINZ: "true"
      KOITO_DISABLE_DEEZER: "true"
      KOITO_DISABLE_COVER_ART_ARCHIVE: "true"
      KOITO_ENABLE_LBZ_RELAY: "false"
      KOITO_NAVIDROME_METADATA: "false"
      KOITO_WRAPPED_SOUNDTRACK: "false"
      KOITO_WRAPPED_PREMIERE_LOCK: "true"
      KOITO_WRAPPED_PREMIERE_TZ: Europe/Berlin
      KOITO_WRAPPED_PREMIERE_AT: "12-31T00:00"
      KOITO_EXPERIMENTAL_SPOTIFY_IMPORT: "false"
      TMPDIR: /var/koito-test-scratch
      SQLITE_TMPDIR: /var/koito-test-scratch
    ports:
      - "127.0.0.1:14110:4110"
    volumes:
      - type: bind
        source: /srv/koito-test/data
        target: /etc/koito
        bind:
          create_host_path: false
      - type: bind
        source: /srv/koito-test/scratch
        target: /var/koito-test-scratch
        bind:
          create_host_path: false
    networks: [default]
    logging:
      driver: local
      options:
        max-size: "10m"
        max-file: "3"
networks:
  default:
    name: koito-jr-test_default
    driver: bridge
```

#### Private GHCR pull and first startup

Use an already authorized registry credential or a short-lived personal access token **(classic)** with only `read:packages`, owned by a GitHub account that can read the private TEST package. The package stays private. Enter the token at the hidden terminal prompt on Pi #2. The temporary Docker config is removed when the pull block exits. [GitHub Container Registry authentication](https://docs.github.com/en/packages/working-with-a-github-packages-registry/working-with-the-container-registry#authenticating-to-the-container-registry) · [Docker password input](https://docs.docker.com/reference/cli/docker/login/#provide-a-password-using-stdin---password-stdin)

The first digest pull and logout succeeded on Pi #2. Startup stopped before creating `/srv/koito-test` because Docker 29's containerd image store reports the manifest digest as the image ID. The original publisher ZIP was rechecked. The before and after smoke records and registry evidence agree on the OCI config digest. The corrected check verifies both digests using the local image store and verifies the running container's selected manifest. If the accepted image is already present, reuse it and skip registry login and pull. [Moby image inspection implementation](https://github.com/moby/moby/blob/master/daemon/containerd/image_inspect.go)

```bash
set -euo pipefail
cd /srv/koito-test/config
sudo -v
docker_cli=(sudo -n docker --host unix:///var/run/docker.sock)
compose=("${docker_cli[@]}" compose --project-name koito-jr-test --file compose.yaml)
"${compose[@]}" config --quiet
image=ghcr.io/jason-roesgen/koito-test@sha256:bcf896392fe456fb5c06b27b45b9f9e245c5f16369647c1152144fe67d1b9f90
test "$("${compose[@]}" config --images)" = "$image"
existing_data=$(find /srv/koito-test/data -mindepth 1 -maxdepth 1 -print -quit)
test -z "$existing_data"
live_ports=$(ss -H -ltn 'sport = :14110')
test -z "$live_ports"
containers=$("${docker_cli[@]}" ps -a --format '{{.Names}}')
networks=$("${docker_cli[@]}" network ls --format '{{.Name}}')
if grep -Fxq koito-jr-test-koito <<< "$containers" || grep -Fxq koito-jr-test_default <<< "$networks"; then
  printf '%s\n' 'The planned TEST container or network name is already in use.' >&2
  exit 1
fi
if ! "${docker_cli[@]}" image inspect --format '{{.Id}}' "$image" >/dev/null 2>&1; then
  (
    set +x
    umask 077
    auth_dir=$(mktemp -d)
    trap 'unlink "$auth_dir/config.json"; rmdir "$auth_dir"' EXIT
    printf '%s\n' '{"auths":{"ghcr.io":{}}}' > "$auth_dir/config.json"
    read -r -p 'Authorized GitHub username: ' gh_user
    read -r -s -p 'GHCR read token: ' gh_token
    printf '\n'
    printf '%s' "$gh_token" | "${docker_cli[@]}" --config "$auth_dir" login ghcr.io -u "$gh_user" --password-stdin
    unset gh_token
    "${docker_cli[@]}" --config "$auth_dir" pull --platform linux/arm64 "$image"
    "${docker_cli[@]}" --config "$auth_dir" logout ghcr.io
  )
fi
"${docker_cli[@]}" image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$image" | grep -Fx "$image"
manifest_digest=${image##*@}
config_digest=sha256:3bb9efa75078d3d72ce849410cf2aaeddc4a471b7b4be360954d99b216dfa474
observed=$("${docker_cli[@]}" image inspect --format '{{.Os}}/{{.Architecture}} {{.Id}} {{.Descriptor.Digest}} {{index .Config.Labels "org.opencontainers.image.revision"}} {{index .Config.Labels "org.opencontainers.image.version"}}' "$image")
test "$observed" = "linux/arm64 $manifest_digest $manifest_digest 537492093811271a726e665f29cf93ae951087a5 ci-arm64-537492093811"
ctr_content=(sudo -n ctr --address /run/containerd/containerd.sock --namespace moby content get)
"${ctr_content[@]}" "$manifest_digest" | python3 -c '
import hashlib, json, sys
manifest, config = sys.argv[1:]
raw = sys.stdin.buffer.read()
if "sha256:" + hashlib.sha256(raw).hexdigest() != manifest or json.loads(raw)["config"]["digest"] != config:
    sys.exit("Local manifest or its OCI config digest differs from publisher evidence.")
' "$manifest_digest" "$config_digest"
config_hash=$("${ctr_content[@]}" "$config_digest" | sha256sum)
test "${config_hash%% *}" = "${config_digest#sha256:}"
"${compose[@]}" up -d --no-build --pull never
running=$("${docker_cli[@]}" container inspect --format '{{.State.Running}} {{.Image}} {{.ImageManifestDescriptor.Digest}}' koito-jr-test-koito)
if [[ "$running" != "true $manifest_digest $manifest_digest" ]]; then
  "${compose[@]}" stop koito
  exit 1
fi
bound_port=$("${docker_cli[@]}" port koito-jr-test-koito 4110/tcp)
if [[ "$bound_port" != 127.0.0.1:14110 ]]; then
  "${compose[@]}" stop koito
  exit 1
fi
"${docker_cli[@]}" inspect --format '{{range .Mounts}}{{println .Source .Destination}}{{end}}{{range $name, $network := .NetworkSettings.Networks}}{{println $name}}{{end}}' koito-jr-test-koito
curl --noproxy '*' -fsS --retry 10 --retry-connrefused http://127.0.0.1:14110/apis/web/v1/health
curl --noproxy '*' -fsS http://127.0.0.1:14110/apis/web/v1/wrapped/premiere
"${docker_cli[@]}" logs --tail 100 koito-jr-test-koito 2>&1 | grep -F 'Koito ci-arm64-537492093811'
```

Require the port output to be exactly `127.0.0.1:14110` and confirm only the planned mounts and network. Verify failed access to port 14110 over the Pi's LAN address from the workstation. Open a separate terminal on the workstation and keep the tunnel running while using `http://127.0.0.1:14110`:

```bash
ssh -N -o StrictHostKeyChecking=yes -o ExitOnForwardFailure=yes \
  -L 127.0.0.1:14110:127.0.0.1:14110 jason@192.168.178.55
```

Sign in as `koito-test-synthetic` with the locally generated password. Use the account's API-key settings to generate a TEST-only ingestion key and label it `Synthetic TEST scrobbles`. Keep passwords, cookie jars and keys local. Send synthetic fixture events only to this tunnel. Leave production integrations disconnected.

#### Smoke, logs and recovery

1. Save a stopped copy and verify applied Goose migration 020, `wrapped_personal_editions`, SQLite integrity and foreign keys before adding load. For Premiere, check the timing-only status against the server clock in Europe/Berlin. Before the boundary, confirm the countdown on Wrapped, Studio and Playground, HTTP 423 with `Cache-Control: private, no-store` on protected current-year routes, and access to a synthetic past year without current-year Time Machine data. Use a distinct synthetic fixture for a near-future boundary after the annual premiere, without changing the host clock. The publisher's `premiere_smoke.py` and the accepted source's `.github/scripts/docker_smoke.py` document the HTTP probes. Preserve the baseline December schedule and keep every fixture synthetic.
2. Submit one small fixture through `/apis/listenbrainz/1/submit-listens`. Reconcile counts and replay, then generate a historical personal Wrapped edition, retry saving the same preview, and verify archive and report data after restart. Check the portable history v4 export separately from the SQLite archive backup.
3. Before scaling, record `sudo docker stats --no-stream koito-jr-test-koito`, host memory and swap, temperature and `vcgencmd get_throttled`, disk headroom, WAL growth and cgroup limits. Use `sudo docker compose -p koito-jr-test logs --tail 100 koito` from the config directory and review logs locally. On a failed start, capture exit and OOM state, keep the failed data and stop the project service. Avoid full container or Compose dumps because they can include credentials.
4. Only after explicit synthetic execution approval, set `KOITO_EXPERIMENTAL_SPOTIFY_IMPORT: "true"` in the TEST Compose file and recreate the service with `sudo docker compose -p koito-jr-test up -d --no-build --pull never`. Preview first and execute the reviewed fixture plan. Restore `"false"` and recreate once the rehearsal ends. Follow the workload progression below for the large import, portable restore, upgrade and rollback.

For the stopped backup and SQLite checks, use an approved local terminal on Pi #2. The archive includes private TEST config, data and any SQLite sidecars.

```bash
set -euo pipefail
umask 077
cd /srv/koito-test/config
sudo docker compose -p koito-jr-test stop koito
backup=$(mktemp -d /srv/koito-test/backups/snapshot.XXXXXXXX)
sudo tar -C /srv/koito-test -cf - config data > "$backup/koito-test.tar"
(cd "$backup" && sha256sum koito-test.tar > SHA256SUMS && sha256sum -c SHA256SUMS)
mkdir "$backup/check"
tar -xf "$backup/koito-test.tar" -C "$backup/check" data
python3 - "$backup/check/data/koito.db" <<'PY_SQL'
import sqlite3
import sys
from pathlib import Path

with sqlite3.connect(Path(sys.argv[1]).as_uri() + '?mode=ro', uri=True) as db:
    assert db.execute('SELECT version_id, is_applied FROM goose_db_version ORDER BY id DESC LIMIT 1').fetchone() == (20, 1)
    assert db.execute("SELECT COUNT(*) FROM sqlite_schema WHERE type='table' AND name='wrapped_personal_editions'").fetchone() == (1,)
    assert db.execute('PRAGMA integrity_check').fetchall() == [('ok',)]
    assert db.execute('PRAGMA foreign_key_check').fetchone() is None
PY_SQL
```

Record the image digest with the backup and retain the verified archive on separate approved storage. From `/srv/koito-test/config`, restart the unchanged TEST baseline with `sudo docker compose -p koito-jr-test up -d --no-build --pull never` or remove only this project’s containers and bridge with `sudo docker compose -p koito-jr-test down`. The TEST data, scratch, local backup files and pulled image persist. For a recovery drill, unpack a verified archive to a fresh path, use a distinct project and free loopback port if running both, and validate login, counts and archives against the compatible digest. For an upgrade rollback, use the matching pre-upgrade backup and its separately approved prior digest on the restored path. Keep the failed or newer dataset available for reconciliation.

### Phase 6.3C.1 · Physical ARM64 functional acceptance

Accepted on 21 December 2026 on the existing Pi 4 #2 TEST deployment, using the approved ARM64 manifest and migration 020. The fixture contained 1,200 generated observations across 24 recordings. The execution ledger recorded 960 commits and 240 policy exclusions. Reanalysis and execution of the exact archive replayed all 960 occurrences and committed zero additional events.

Authenticated Spotify analytics and the 676,338-byte portable v4 export agreed on 960 events and 58,294,080 measured milliseconds. Every exported event matched the fixture's timestamp, fractional precision, duration and Spotify import attribution. The export preserved 320 validated offline instants. SQLite quick check and the foreign-key check passed. The restored TEST instance returned HTTP 200 for health, HTTP 403 for disabled Spotify execution, and spoiler-free HTTP 423 for current-year Wrapped, with the unlock set to December 31 at 00:00 Europe/Berlin.

The terminal output was not retained with the run evidence, so C.1 throughput and peak resource observations remain unrecorded. Phase 6.3C.2 retains its timing and resource measurements separately. See the extended campaign below for the final physical scope.

### Phase 6.3C.2 · Bounded mixed workload

Accepted on 21 December 2026 on Pi 4 #2 using the approved ARM64 TEST image, ext4 microSD, a two-CPU quota, 1 GiB memory limit and zero container swap. The fixture staged 1,200 synthetic Spotify observations covering 24 recordings in four files totaling 413,600 bytes. The reviewed job committed 960 events and excluded 240. Its terminal status arrived after 8.45 s, about 113.5 committed events/s including polling. Upload, analysis and review-to-confirm took 0.08 s, 3.70 s and 0.32 s respectively.

| Observation | Result |
|---|---|
| ListenBrainz acknowledgement latency | 45 requests, with p50 27.48 ms, p95 1,480.72 ms and max 1,671.04 ms. 12 distinct submissions began while the writer reported running. There were five deliberate repeat submissions and no HTTP 503 responses or automatic retries. |
| Authenticated analytics latency | 161 source-aware overview and hourly requests, with p50 18.48 ms, p95 35.49 ms and max 46.05 ms. 130 began while the writer reported running. |
| Memory | 32.95 MiB peak container cgroup memory. |
| SQLite and storage | Database grew from 3.21 MiB to 3.79 MiB. WAL grew from 12.10 KiB to a sampled peak of 8.00 MiB. Sampled allocated data and scratch bytes grew by up to 9.13 MiB. End-of-run filesystem free space was 8.74 MiB below the starting reading. |
| Temperature and throttling | 39.92 °C at the first sample and 43.82 °C at peak across 76 samples. Throttling flags were `0x0` before and after. |

The 45 acknowledged scrobble requests reconciled to 40 distinct persisted events with zero lost acknowledgements and zero duplicates. One acknowledged warm-up listen was verified separately. Portable v4 retained all 960 new Spotify events, 58,294,080 measured milliseconds and 320 offline instants, with source and provenance correct. Source-aware totals and the execution ledger agreed with the export. SQLite quick check and foreign-key checks passed. The container returned to the baseline configuration and verified HTTP 200 for health, HTTP 403 for disabled Spotify execution and a spoiler-free HTTP 423 for current-year Wrapped.

The single-run scrobble latency tail is an unresolved performance observation. The later SSD result also shows elevated latency. Its cause remains unverified. This checkpoint covers the bounded microSD workload. Long runs, larger import and restore campaigns, and recovery under sustained load remain pending.

### Phase 6.3C.3 · Cancellation and recovery

Accepted on 21 December 2026 on Pi 4 #2. The campaign used the cached ARM64 TEST manifest, separate loopback-only disposable containers and data paths, the same resource limits as TEST, and 1,200 synthetic observations across 24 recordings. The original TEST instance and its backups were preserved.

| Check | Observed result |
|---|---|
| Cancellation | The worker paused after 128 commits, with 832 pending and 240 excluded. It took 0.92 s from initial start to the paused observation. |
| Interrupted execution | A deliberate SIGKILL exited with status 137. SQLite retained 192 commits and 768 pending. After restart the expired lease became resumable in 29.73 s. |
| Resume and replay | Resumption completed with 960 committed, 240 excluded and zero pending. A second exact-file plan replayed all 960 occurrences and added zero events. |
| Staged portable v4 restore | The 676,338-byte export restored 960 events in 8.94 s. Applying it again on a copy replayed 960 in 0.93 s and added zero events. Re-exports matched every event and catalog reference, including fractional timestamps, 58,294,080 measured milliseconds, and 320 offline timestamps. The portable destination had zero writer jobs. |
| SQLite backup recovery | The 3,379,200-byte snapshot passed its recorded SHA-256. A separate copy booted with migration 020, 960 events and both completed writer jobs. Its portable re-export matched the source. SQLite integrity and foreign-key checks passed on the restore and backup destinations. |
| Resource peaks | Across the runs, container memory peaked at 36.40 MiB, SQLite at 3.22 MiB, WAL at 4.63 MiB, sampled disposable allocation at 8.63 MiB, and CPU temperature at 43.82 °C. Throttling flags were `0x0` before and after. |

Two launcher checks needed correction. The first upload sent the wrong content type. The next launcher used a source-only execution-ledger assertion on the portable destination, where restored events exist independently of writer jobs. The completed checks reused the verified artifacts and preserved the first restored database.

The disposable containers were removed and the original TEST service again returned HTTP 200 for health, HTTP 403 for disabled Spotify execution and a spoiler-free HTTP 423 for current-year Wrapped. This completes the bounded microSD recovery gate. The later shared-host SSD comparison stopped at a safety guard.

### Extended microSD run and SSD comparison

On 21 December 2026, the Pi 4 #2 microSD passed the 10,000-observation extended fixture. Its 50,000-observation run stopped at the scrobble contention guard and paused at a committed batch boundary. The pause remains in the retained disposable database. The original TEST instance is healthy, with Spotify execution disabled and Premiere Lock enforced.

| Observation | 10,000 microSD | 50,000 microSD, partial |
|---|---:|---:|
| Committed / excluded / pending | 7,930 / 2,070 / 0 | 24,896 / 10,175 / 14,929 |
| Writer | 124.34 s, 63.8 commits/s | Paused, with no recorded full-run throughput |
| Exact Spotify replay | 1,586 replays, zero new commits | Zero replays before pause |
| Scrobble p50 / p95 / max during writer | 356.09 / 1,261.37 / 3,035.52 ms | 505.51 / 2,894.28 / 6,114.08 ms |
| Control scrobble p95 | 36.61 ms | 35.97 ms |
| Analytics p95 during writer | 125.23 ms | 382.60 ms |
| Peak cgroup memory / peak WAL | 193.62 MiB / 144.80 MiB | 503.18 MiB / 390.37 MiB |
| Peak temperature | 50.15 °C | 53.07 °C |

The 10,000 run reconciled 215 acknowledged scrobble requests to 199 distinct events. Its observed single-batch progress intervals were 499.20 ms at p50 and 840.75 ms at p95, including polling and worker delay. For the retained 50,000 run, a read-only SQLite check matched all 24,896 committed events against their synthetic timestamps, measured durations, and Spotify provenance. It verified 8,298 offline instants and 4,689,683,531 measured milliseconds. Quick check and foreign keys passed. The 459 acknowledged scrobble requests included 35 deliberate repeats, consistent with 424 stored distinct timestamps. The partial run retained aggregate request evidence. Both runs saw zero HTTP 503s, no logged kernel storage errors and no Raspberry Pi throttling flags. The latency difference between control and mixed traffic establishes contention during the tested workload. Its cause remains open.

#### Pi 1 SSD partial run acceptance

**Physical synthetic campaign closed, 21 December 2026.** Accept the persisted subset and its correctness. Full SSD completion and production concurrency remain open. The shared-host stop does not establish a defect or a storage bottleneck. Preserve retained fixtures and verified backups. Keep the guards unchanged and schedule no further Pi runs under this campaign.

Pi 4 #1 shared the SanDisk boot SSD with existing services. The disposable benchmark used the accepted ARM64 digest, its own network, fresh SSD data and scratch paths, loopback HTTP, two CPUs, 1 GiB RAM and zero container swap. The host swap guard stopped the 10,000-observation workload at a committed batch boundary. The following evidence comes from the operator’s independent read-only audit of the retained database.

| Check | Result |
|---|---|
| Input | 7,930 planned writes + 2,070 excluded = 10,000 observations |
| Writer | 7,264 committed + 666 pending + 0 replayed = 7,930 planned |
| Spotify evidence | 1,342,716,664 measured milliseconds and 2,418 offline timestamps |
| Persisted history | 7,264 Spotify + 124 distinct ListenBrainz = 7,388 listens. Zero missing or unexpected events in the audited subset |
| Database | Migration 020, SQLite integrity and foreign keys passed |
| Scrobble p95 | Control 39.49 ms, mixed 1,852.19 ms. Zero HTTP 503 responses |
| Existing services | Both Koito services remained healthy |

Pi #2 completed the comparable 10,000 run with 36.61 ms control and 1,261.37 ms mixed p95. Different host activity and the shorter SSD run prevent attributing the difference to storage or application code. No full-run SSD throughput, replay pass or 50,000-observation SSD result is claimed. The SSD campaign used no existing Koito data mounts. Defer a verified STAGING database and configuration backup to immediately before the actual authorized upgrade.

### Physical storage and workload progression

The following sizing evidence remains useful for planning desktop storage. The Pi campaign has ended.

Treat sizes below as desktop artifacts. Peak observations can occur at different instants. Sum them conservatively when budgeting shared storage, then measure actual allocations on the Pi.

| Workload | Storage decision |
|---|---|
| Initial startup | Allow for the image pull and unpack on the Docker filesystem, fresh SQLite migration and the capped container logs. Check both Docker's storage and the data mount. |
| Synthetic smoke | The existing microSD is a candidate for the small disposable fixture if the live check confirms free blocks and inodes, stable power and no observed storage errors. Sample WAL growth and keep the first backup off-card where possible. |
| Large Spotify execution | Use an approved USB 3 SSD with a Linux filesystem such as ext4 for the archive, data and scratch. The writer needs the source input, plan and index state, DB and temporary allocations at the same time. |
| SQLite WAL | Budget DB and peak WAL together on the data filesystem. Measure allocated WAL and free blocks during import, mixed reads and restore, including while readers delay checkpoints. |
| Portable v4 export and restore | Budget both exports, upload staging, restore scratch and the distinct destination DB and WAL. Verify the destination mount before writing. |
| Upgrade and recovery | Allow simultaneous space for the source, verified backup, upgrade or failed copy and a fresh restored copy. Run recovery using synthetic data and separate mounts. |
| Backup retention | Keep a verified copy on a separate approved physical device or backup destination. A same-device copy is useful for a drill and remains exposed to media failure. |

| Component | Measured artifact or allocation |
|---|---:|
| Million-observation synthetic input across 100 files | 274 MiB |
| Writer final SQLite DB, peak allocated WAL and open scratch | 828 MiB, 629 MiB, 1.51 GiB |
| Portable v4 source export and destination re-export | About 395 MiB each |
| Restore destination DB, peak allocated WAL and open scratch | 548 MiB, 552 MiB, 904 MiB |
| Restore upload staging file | 395 MiB |

The components total about **6.3 GiB** if retained together, plus roughly **1.35 GiB** for one copy of each final database. Use **12 GiB usable free space** as an initial planning floor for this disposable run on one filesystem. Add the actual backup size if existing TEST data is larger, and budget the comparison database, image layers, logs, temp filesystem and growth of archived plans separately where they share storage. Confirm free space and inodes for every mount and temporary directory. Record `df`, allocated bytes for DB, WAL, upload staging, scratch, backup and container logs. Scratch can be open but unlinked. Check process open files or filesystem free space during the run when directory totals miss it. Avoid memory-backed scratch for the full campaign on a constrained Pi. The planning floor is not a claim about Pi consumption.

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

## Phase 6.4 desktop archive readiness

**Desktop TEST ingestion accepted on owner evidence.** The setup and review steps below document the completed procedure. Continue at [Phase 6.5](#phase-65-preservation-and-destination-reconciliation) with TEST stopped. On 21 December 2026, a synthetic native AMD64 rehearsal passed on Arch Linux. No personal archive or destination data was used in the rehearsal. Keep real Wrapped unopened and ungenerated, including older editions. Never use early open. Premiere Lock protects recap endpoints. Ordinary dashboards, review groups, analytics, logs, exports, database access and saved files can still reveal personal information. Keep real-data review output restricted to structural flags and pass/fail decisions.

### Candidate and isolation

The launcher exports the backend, migration files and assets directly from local commit `537492093811271a726e665f29cf93ae951087a5` using `git archive`. Against the starting HEAD `1847a8b`, the differences were ROADMAP, VERSIONING, this guide, the Pi installer and private TEST publisher tooling. Application, database, client, Dockerfile and repository CI trees matched. Phase 6.4 adds operator tooling and documentation only. The build uses the native API, without Docker or a browser frontend. It is separate from exact ARM64 image acceptance.

From the checkout, with locally cached Go modules, Python 3, pkg-config and libvips available, use these commands for synthetic validation.

```bash
./ops/koito-desktop-test/run.sh rehearse
./ops/koito-desktop-test/run.sh prepare
```

The first command creates and removes disposable synthetic instances. The second initializes a separate empty instance, verifies the disabled writer, lock metadata, migration and SQLite checks, stops it and prints its private temporary build directory. Run `python3 -I -B /path/to/build/rehearse.py --serve` only to reopen that empty API in the foreground. Ctrl-C stops it. The local username is `phase64`. The random password stays in `empty-test/password` with mode 0600. Do not paste it into support requests. Each instance binds a free IPv4 loopback port, uses its own SQLite data directory and scratch (`TMPDIR` and `SQLITE_TMPDIR`), and receives an explicit environment. Startup import, relay, remote metadata and artwork integrations and Wrapped soundtrack are disabled. Login is required. Before first startup the launcher sets `KOITO_WRAPPED_PREMIERE_LOCK=true`, `KOITO_WRAPPED_PREMIERE_TZ=Europe/Berlin` and `KOITO_WRAPPED_PREMIERE_AT=12-31T00:00`. It stops if the premiere is already open.

This host ran Go 1.27.5 and libvips 8.19.0. The installed headers lack `vips7compat.h`. A build-local header maps bimg’s legacy debug call to the installed `vips_object_print_all`. No system headers, modules or candidate sources are patched. This test covers listening history. Image processing was outside its scope. The temporary environment under `/tmp` is disposable. Before any real staging, agree a durable, access-restricted desktop location outside the checkout for data, WAL, scratch, exports and backups. Check free space, available RAM, storage encryption, retention and the maintenance window. Keep private history off shared, synced and memory-backed scratch.

### Phase 6.4.1 owner-run offline sanitization

The owner confirmed this is a single-owner export with no prior Koito import. **The owner runs the sanitizer outside Codex.** No archive, file path, manifest, example records or screenshots are needed in chat. This replaces the earlier Go inspection and sanitization commands for private files. The earlier synthetic API exercise remains useful for staged import and transfer testing. Keep the service stopped during sanitization.

Run this single command in a private Arch Linux terminal. The standalone script requires only Python 3 and its standard library. It runs without Git, Go, Koito, databases, network access or telemetry. Isolated mode and disabled site initialization avoid loading local project modules, user startup customizations or third-party packages.

```bash
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/sanitize_spotify.py
```

Enter a local absolute path or a path starting with `~/` at the hidden prompt, without quotes or shell escaping. Choose one owner-only ZIP or one audio JSON array. Use a private, non-synced home filesystem with enough free space. The input is opened read-only. The tool rejects symlink inputs. It checks the original file digest again before publishing output.

- ZIP mode reads regular `Streaming_History_Audio*.json` and legacy `endsong.json` or `endsong_N.json` members in archive order. It never extracts member paths. Other members, including video and account data, are outside the selection. Check coverage privately if exports use different names. Run individual audio JSON files separately if needed. Preserve the resulting directories separately.
- Success prints only a generated `~/koito-sanitized-…/verified/` location. The `audio/` subdirectory holds one generically named JSON file per selected member. The adjacent private `manifest.json` records the serialization profile, generated names and original-member and output SHA-256 digests. Only audio files are candidates for future staging. Preserve the manifest locally. Never publish it or share the sanitized files. Private music metadata, chronology and reasons remain sensitive.
- The program verifies every saved byte, reparses the result and checks the exact retained key set, types and values at every original position. It preserves exclusions, repeated observations, JSON nulls, omitted values, numeric spelling and file boundaries. Identical input files stay separate in the output, even though Koito treats exact copies as repeated uploads. Different originals collapsing to one output digest stop the entire operation. No silent merging or artificial changes to make files distinct.
- A schema stop reports only safe field identifiers when available. Unknown fields, duplicate or case-aliased keys, unexpected types, invalid timestamps or unsafe ZIP entries require review. Share at most the field names. Never send values. Failed processing publishes no verified set. Disregard any `.incomplete` directory after abrupt termination.
- The utility enforces the staged file and row bounds conservatively. Koito allows 128 files, 16 MiB per file, 2 GiB total input, 128 KiB per record and 1.2 million observations per draft. A later private staging check must also verify the 512 MiB internal spool, 30-minute draft lifetime and combined limits across separate runs. The portable restore upload limit is 1 GiB. Do not split or reorder files automatically.

#### Field review for profile v1

| Decision | Fields and reason |
|---|---|
| Keep chronology | Preserve `ts` including original offset and up to nine fractional digits. It is the authoritative exported stream end. Preserve nullable `offline` and the exact numeric `offline_timestamp` token. Validated seconds and milliseconds can separate evidence. Missing, null, zero and out-of-range values have different meanings. |
| Keep recording evidence | Preserve `spotify_track_uri`, `master_metadata_track_name`, `master_metadata_album_artist_name` and `master_metadata_album_album_name`. Preserve version text. A URI identifies a recording across plays. Missing URI or album weakens matching. |
| Keep playback evidence | Preserve nullable integer `ms_played`, `reason_start`, `reason_end` and nullable `skipped`. Completion and minimum-time policies differ. Measured playback and catalog duration are distinct. |
| Keep eligibility markers | Preserve episode name, show name, episode URI, audiobook title and URI, chapter title and URI. Their presence can exclude non-music rows. Removing those rows would shift ordinals. |
| Drop account and context metadata | The reviewed list covers username and user ID variants, IP and country fields, platform, device and user-agent information. None participates in the accepted staged importer’s eligibility or identity rules. |
| Drop optional flags | `shuffle` and `incognito_mode` are unused by the accepted parser and replay logic. Removing the flags preserves every observation, including private-session rows. If those rows need separate handling, stop before staging. |
| Stop for new fields | Review additions against the pinned importer before extending the allowlist. The sanitizer does not scan retained catalog strings for personal information or anonymize listening history. |

#### Stable reimport strategy

The accepted `internal/spotifyhistory/plan.go` derives both the occurrence token and portable origin from the account scope, SHA-256 of the exact uploaded JSON file and original ordinal including exclusions. The ZIP envelope and filename do not enter that seed. Removing only an unused field or changing whitespace still changes the digest. A URI and precise UTC instant yield a candidate. Fingerprints include recording evidence, measured time, start and end reasons, skip and validated offline time. Matching playback evidence alone cannot prove occurrence identity.

1. Since no prior import exists, choose **one frozen profile-v1 derivative set** as the first and continuing input. Profile v1 writes compact UTF-8, sorted keys, unchanged scalar evidence, array order and a final LF. Keep the original immutable, the exact sanitized files, manifest and utility version in private backup storage.
2. At a later authorized staging step, use one persistent owner and Spotify account scope. Compare each upload receipt with the corresponding output digest. Use the same files, scope and reviewed policy for retries. Resume an interrupted job through its existing ledger. Preserve SQLite backups for plan state. Recreating a label cannot recover a lost scope.
3. Never alternate original and sanitized bytes, mix the Go and Python serializations or substitute a regenerated set without checking every digest. Separate runs can have repeating generated filenames. Check all manifests together before staging multiple packages. Stop on conflicting original-to-output mappings. Compare a later overlapping export as new evidence in the existing scope. Preserve multiplicity and require explicit review of changed, ambiguous or near-time matches.
4. After restore use the Spotify scope recovered from the committed v4 events. Verify immutable identities, source and catalog evidence on a disposable copy before any further import. Portable replay protects known identities. A separately recorded Navidrome listen may still survive alongside a Spotify event.

Synthetic-only checks covered strict field handling, stable output, exact repeats, redaction collisions, malformed inputs, privacy-safe prompts and original preservation. A separate comparison through the accepted Go parser matched event evidence, replay candidates, fingerprints and all three policy outcomes. Original and sanitized occurrence tokens and portable origins differed as expected. Repeated sanitized outputs matched. No real archive was inspected or processed as part of this preparation.

### Phase 6.4.2 owner-run Desktop TEST review

The owner reported verified Phase 6.4.1 output after 36 seconds. Run the following **outside Codex**, from a private Arch terminal with a local, non-synced home directory. The native build uses the dependencies above and the local Go cache. No Docker, SSH, browser or external credentials are needed.

```bash
/home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/run.sh review
```

1. At the hidden prompt enter the absolute or `~/` path to the sanitizer's **`verified/` directory** containing `manifest.json` and `audio/`. Use no quotes or escaping. Never enter the ZIP, an individual audio path or a directory belonging to anyone else. Do not send any paths or output files to chat.
2. The launcher checks the v1 manifest format, one-to-one digest mappings, complete file set and every output SHA-256 before parsing history. It verifies the retained schema and exact canonical bytes in memory. It opens inputs read-only and rechecks digests at upload and after shutdown. The manifest is unsigned. This checks consistency with the owner's saved output. It cannot authenticate a jointly replaced manifest and audio set or verify the original-member digests without reading originals.
3. Choose **one** review policy. `completed` requires `trackdone` and can include zero or unknown measured time. `positive` requires positive measured playback and can include skips. `minimum` prompts for a whole-second threshold and includes measurements at or above it. Media and validity exclusions still apply. Enter cancels at the policy prompt. No policy selection approves an import.
4. Allow several minutes for a cold build and budget roughly 5–15 minutes for planning and verification. This is a planning allowance based on synthetic exercises. The private runtime is unknown. Coarse percentages and estimated remaining time cover the current step only. Database staging, plan publication and integrity checks may run quietly. Draft lifetime is 30 minutes, analysis has a 12-minute deadline and the launcher limits its API session to 45 minutes. Avoid sleep during the session.
5. Expect **Unapproved review saved** and **TEST is stopped** on success. The owner sees only review flags for eligibility exclusions, duplicate or replay evidence, unresolved catalog choices and possible timestamp overlap. Stop here even if no flags appear. Do not open the dashboard or issue decisions, challenges, confirmations or start requests. A failure or interruption is never approval. Keep the state and retry with the identical inputs and policy after resolving the cause.

The mode-0700 directory `~/.koito-jr-desktop-test/` contains private `data/koito.db` and its SQLite sidecars, `scratch/`, `identity.json` (random password, pinned build, manifest digest and persistent scope) and `review.json` (last successful plan reference, revision, expiry, policy and flags). Allow at least 12 GiB free at startup. Keep this entire directory private and preserve it when stopped. Plan rows contain sensitive metadata. The temporary build is discarded. The launcher rejects concurrent use, a changed manifest, a missing bound database or an already populated listening catalog. It never recreates a missing bound account by label.

The loopback API receives only explicit settings. It requires login, disables startup imports, external metadata, artwork fetching, relays and Spotify execution, and sets the Berlin December 31 midnight lock before startup. The launcher refuses startup in the hour before premiere or after unlock that year. It checks lock metadata and the disabled writer without requesting a recap. The review client allows only the specific session, status, scope, draft, plan-read and disabled-gate probe routes it needs.

The launcher reconciles upload receipts against the saved plan, including exact-file retries. It checks eligibility partitions, SQLite integrity, foreign keys and migration 020. After shutdown it verifies the absence of approvals, executions, catalog tracks and listens, checks every eligible occurrence is pending and recomputes both identities from the original ordinal, file digest and account scope. Unapproved plans expire after 24 hours. Repeat with the same frozen set and policy to reuse a current plan or regenerate an expired one within that scope. The saved reference alone cannot authorize execution.

The overlap screen flags distinct eligible occurrences with the same recording key within two stored seconds, comparing both exported and validated offline times. This heuristic can flag valid separate observations and miss other versions, larger offsets or different keys. It never removes rows. Repeated observations across different files may still be kept by the writer. **Destination overlap remains unassessed.** No Navidrome history is available to this isolated instance. Hold decisions requiring destination evidence for the separate owner-only comparison below.

Regression check for maintainers using generated fixtures and a disposable home only: `python3 -I -S -B ops/koito-desktop-test/test_review.py --native`. This exercises the hidden terminal prompts twice, stable identities, privacy-safe output, disabled execution and unchanged inputs.

### Phase 6.4.3 private review diagnostics

The owner reported that Phase 6.4.2 finished in 4 minutes 7 seconds with the 30-second minimum. TEST stopped with an unapproved plan and no committed events. Leave the API stopped. Run the following command privately outside Codex using the same desktop account. It takes no arguments or archive paths.

```bash
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/diagnose.py
```

The standard-library diagnostic uses the private Desktop TEST state. At the hidden prompt, press Enter for plan-only diagnostics or give the frozen sanitizer `verified/` directory for the optional completion comparison below. Use an absolute or `~/` path without quoting or escaping. Noninteractive runs skip file access. The tool never builds Koito, starts a service, contacts a provider, requests Wrapped, opens the original archive or changes the plan. It takes the existing directory lock and checks the pinned identity, matching manifest references, single owner and scope, migration, policy, revision, pending outcomes and empty catalog and history. It recomputes the plan's sorted file-set digest and each pending occurrence and portable identity.

The stopped database opens read-only and immutable when no nonempty WAL exists. If the WAL contains data, the tool copies the database and WAL to a private temporary directory under the same home, reads that copy using SQLite's read-only mode and removes only its own temporary files. Allow room for that copy. Sorts use memory. The tool checks source file metadata again before reporting. Keep the API stopped throughout. Never move or delete sidecars. A retained expired plan can still inform decisions. Its lifetime is never extended. Starting Koito may prune expired rows. If validation fails, preserve the stopped state and investigate before rebuilding a plan.

Only fixed structural categories and broad bands are shown. The command makes no decisions. Keep files, paths, hashes and private examples off chat. The following definitions are from `ops/koito-desktop-test/review.py`, `internal/spotifyhistory/{history,preview,plan}.go` and `internal/db/sqlite/{spotify_preview,spotify_plans}.go` at the accepted application revision.

| Phase 6.4.2 flag | Exact trigger and interpretation |
|---|---|
| Eligibility exclusions | The exclusion map is nonempty. Invalid fields or timestamps, unsupported media or URI, missing title or artist and invalid measurements take precedence over the policy. For the minimum policy, missing, zero and positive below-threshold measurements are separate exclusions. |
| Duplicate files or replay candidates | Repeated upload digest, positive cross-file excess, recognized replay or legacy match. For each evidence fingerprint the preview treats total multiplicity minus the largest multiplicity within a single file as excess. A repeated upload is staged once. Repeated evidence within one file alone does not trigger this flag. |
| Ambiguous occurrence evidence | A missing URI, multiple observations with the same fingerprint, or competing evidence. Distinct fingerprints compete when they share candidate and offline instant (including both absent), a shared candidate has missing offline evidence, or the same recording reuses a validated offline instant. In a populated destination, competing or inconsistent stored replay evidence, conflicting recording identity or timestamp precision can also flag ambiguity. |
| Catalog decisions | A group is still in review. The empty TEST catalog normally requires new recording decisions. Missing albums, inconsistent labels and competing identifiers need separate checks. This flag alone cannot establish a conflict. |
| Possible timestamp overlap | Distinct fingerprints share an exported whole second even across recordings, an identical fingerprint repeats within one file, Koito finds a same-track other-ingestion match, or distinct observations of the same recording have exported or validated offline seconds within two seconds. This screen does not measure concurrent playback. |

#### Private import decision

The owner completed the structural review without approving an import. Use the same command above for a single decision pass. There is no need to restage the files for diagnostics. The only prevalence outputs are None, Below 0.01%, 0.01% to below 0.1%, 0.1% to below 1%, 1% to below 5%, and 5% or greater. Threshold comparisons use integer arithmetic. None means no affected members, including an empty population.

| Section | Denominator and counting rule |
|---|---|
| Exclusions and optional completion comparison | All detected source observations in distinct file digests, retaining every original ordinal. Each row has one first exclusion reason. Completion rows are subsets, so do not add them to exclusions. |
| Catalog | Saved decision groups. Each group counts once per condition. A group contains a recording key and a common assessment and target. A label conflict can leave only a representative label tuple in the plan. |
| Playback and timing | All minimum-eligible occurrences. Mark each participant once per signal, including both ends of a pair. These measure affected observations, not redundant copies or pairs. Same-key timing uses adjacent distinct exported ends and original precision. The offline screen includes both kinds of instant. |
| Combined impact | Same eligible denominator. Any caution signal is the union of catalog and observation warnings, excluding ordinary creation and separated repeats alone. Direct holds are the conservative subset below. Additional observations are the disjoint remainder of held groups. Whole-group footprint is their union. Never add rounded bands. |

**Optional file check.** The diagnostic verifies the saved manifest digest before processing audio, checks the full v1 file set and hashes, validates the canonical bytes in memory and compares the minimum-policy classification against saved file digests, ordinals and exclusion categories. A mismatch stops reporting. The original ZIP and sanitizer are unchanged. `reason_end=trackdone` is explicit provider evidence. A natural recording length, uninterrupted playback or the reason for a short measurement cannot be inferred from it.

**Eligibility choice.** The modeled `completed_or_minimum` admits valid music with either `trackdone` or a measurement meeting the inclusive minimum. Its increment consists solely of marked positive subthreshold, zero or missing measurements. Marked invalid or unsupported rows remain excluded. These are prospective eligibility changes before ambiguity review. This combined mode is unavailable in the pinned application. Keep minimum as the fastest compatible option. If preserving marked short completions is essential, decide separately how to treat zero and unknown measurements and implement and test a new policy before relying on it. Do not concatenate two imports or edit files. Policy changes require a new reviewed plan. They leave occurrence tokens and portable origins unchanged for the same account, exact file digest and ordinal. Prior commits are never retroactively removed.

**Conservative proposed holds.** Hold missing URIs, identical evidence, competing or mixed candidates, reused offline instants with differing evidence, same-key identical export instants, conflicting labels and competing catalog identities. Distinct validated offline times can support separate plays even at a shared exported end. Preserve evidence pending adjudication. A marker mismatch, nearby times, inferred interval overlap, shared labels or album variants alone do not justify merging or discarding observations. Keep exported chronology and legitimate repeats. Every group touched by a direct hold is included in the whole-group footprint. These bands are a proposal only. No decisions or hold list are written.

#### Desktop TEST observation deferral

The owner retained the inclusive minimum of 30 seconds. Whole-group exclusion affected independently supported observations. The accepted application decides a group at a time. It groups by recording key, flags and suggested track. Different validated offline instants can share an otherwise ordinary unmatched group. Neither a decision on that entire group nor an edited JSON subset preserves the intended selection and exact occurrence identities.

**Completed owner preparation, for reference only.** Leave Desktop TEST stopped. Run outside Codex in the same private, local, non-synced desktop account with at least 12 GiB free. This step uses the stopped review only, without the archive, Go build, HTTP, decisions, approval or execution.

```bash
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/ingest.py
```

The diagnostic and preparation share the revised footprint, measured over minimum-eligible observations. It counts each held occurrence once. The earlier whole-group figure remains a comparison. Exact-instant conflicts, repeats with identical evidence, competing evidence and reused offline instants remain held. A recording-level conflict or missing recording key holds that recording's groups. Native review flags outside plain unmatched are never silently accepted. Shared labels, different editions, near times, inferred playback intervals or an online marker with an offline instant alone cannot cause exclusion or merging. The revised band must be measured locally. An old aggregate band cannot predict it exactly.

The tool requires the pristine initial owner review, pinned source, matching scope, manifest, policy, revision and migration 020. It rejects existing history, approvals, jobs, stale plans and existing import workspaces. An expired retained plan can still report the band. It cannot be approved or have its lifetime extended. If expired before preparation, use the existing owner review procedure again with exactly the frozen v1 set, same scope and minimum, then prepare the fresh plan. Do not start a replacement for an approved or partially executed job.

**What changes.** Only a separate copy under `~/.koito-jr-desktop-import/` is prepared. The original review stays in `~/.koito-jr-desktop-test/`. The private directory includes a read-only SQLite backup (`before.db`), account credentials, session checksums, `data/koito.db`, scratch and `deferrals.json`. The latter binds original plan, revision, scope, manifest, file digests, ordinal, occurrence token, portable origin and reason categories. Keep all of these and the original frozen files private. Preserve the complete directory and sidecars together when stopped. Checksums detect unintended changes and are not signatures.

The tool uses a single offline SQLite transaction on the copy to subdivide **untouched, pending, unmatched** groups. It clones the original recording labels and flags, moves held rows by their original primary key, adjusts membership counts and advances the unapproved revision. It never changes archive bytes, ordinals, occurrence or portable identities, catalog records, listening events, execution outcomes, decisions, approval or expiry. It rejects outstanding challenges. Checks compare every immutable observation and recording fact across source, backup and partition, verify separate homogeneous membership, pending identity derivation, integrity and foreign keys. This adapter is specific to the checked schema and empty Desktop TEST. It is not a general database-editing procedure or an added server endpoint. Do not apply it to an installed service.

**Separate authorization required for execution.** After owner acceptance of the proposal and explicit authorization, use the launcher's `ingest` mode from this checkout in a private interactive terminal. The owner must enter the requested confirmation phrase. This mode builds only the pinned backend. It checks private state, backup, ledger and original identities before starting a loopback process. With the writer disabled, it submits the supported revision-checked `new_recording` and `exclude` actions. The new-recording path keeps distinct recording keys separate and checks artist and release aliases. Conflicting labels cannot be resolved by choosing a representative label. Approval uses the normal session challenge, current revision and confirmation endpoint. Only an explicitly authorized run enables the writer for execution. The ordinary non-writing launch checks the disabled gate again afterward. All launches require the Berlin premiere lock and use no external integrations. Coarse progress and estimates are private. Decision throughput depends on the number of groups because the API handles them individually.

**Recovery.** Press Enter during writing to request cancellation at a committed batch boundary. Preserve the workspace and use the same separately authorized launcher mode to resume. It checks any already applied decisions, verifies committed identities, waits for interrupted leases and uses the existing job. A completed run verifies without starting a writer again. Stop on a failed or stale job, missing scope, changed file or failed invariant. Never overwrite a partially committed database with the initial backup. If an unapproved copy expires during review, preserve it and verify that no approval, job or history exists before moving it aside for a fresh review. The backup is for independent recovery on a separate path.

**Acceptance.** Reconcile committed listens with original IDs, measured and timestamp evidence, source, provenance, scope, external key and recording mapping. Check all held ordinals remain unwritten, migration and SQLite checks pass and the API stops. Exclusions are final for this job. To revisit held observations, use a separately authorized new review of the identical canonical files on the populated working database, with the same account. Match ledger identities, never group IDs. Verify existing events as exact replays and resolve only the intended holds. The initial preparation launcher will not operate on a populated database. Portable v4 carries committed events, not held rows, job state or the private ledger. Back up the database and ledger separately from exports. Destination reconciliation remains outstanding.

Synthetic regression `test_ingest.py` uses a disposable home and the accepted native API. It covers a highly repeated recording, different offline instants at one exported time, identical evidence, conflicting labels, shared labels across keys, cancellation, a killed worker, restart, later recovery of held rows and repeated exact replay. It verifies byte preservation of the reviewed inputs, the original database and ledger. The pinned image, application code, migration 020 and portable v4 contract are unchanged.

#### Eligibility and provenance

Keep the existing minimum as the comparison baseline. It is inclusive, uses measured playback and can admit skips. A completion reporting less measured playback than the threshold is excluded. Missing duration is unknown. A positive policy includes short partial plays. A completed policy requires `trackdone` even with unknown or zero time and can exclude longer partial plays. The current selector cannot combine minimum and completion. Only exclusion categories survive for rejected rows. Use the optional owner-only file check for completion markers. Preserve all original ordinals.

Koito's `engine/handlers/lbz_submit_listen.go` accepts submitted ListenBrainz listens, skips persistence for playing-now, uses the supplied Unix second or falls back to receipt time, and treats supplied duration as catalog information. It does not apply Spotify's measured-time rule. Navidrome attribution depends on the connection. The client's reporting threshold, timestamp convention and past settings cannot be inferred here. Preserve existing submissions and avoid retroactive filtering. A common eligibility rule across providers remains unverified.

#### Identity and decision rules

- A Spotify track URI supplies the recording key. Without one, Koito groups by trimmed title, artist and album and has no precise replay candidate. The candidate uses the URI and precise UTC end instant in the account scope. Fingerprints include the recording key, instant, measured value, start and end reasons, skip state and validated offline milliseconds when available. Equal fingerprints indicate identical importer evidence. They do not prove identical source JSON or one physical play. Distinct file ordinals have separate identities even when fingerprints agree.
- Preserve distinct, well-separated repeats. Hold identical evidence, competing observations or missing identity for explicit review. Accept a replay only with corroborated prior scoped occurrence identity and agreeing immutable evidence. Never infer a replay from proximity or a shared title. The writer can retain every eligible occurrence in a group. Use the isolated subdivision above only where recording identity is resolved. Otherwise defer the entire group.
- Exported end time retains its precision. Valid offline seconds and milliseconds are supporting evidence. Different validated instants can distinguish observations sharing an export candidate. Reused, invalid or partly missing evidence needs review. Never replace exported chronology with an assumed offline start. The diagnostic screens distinct exported ends by subtracting measured playback from the later end and comparing it with the preceding end. It also checks coincident ends and nearby offline instants separately. Pauses, seeking, offline synchronization and clock precision make interval intersections inconclusive. Separated intervals also cannot prove independence.
- The staged matcher compares trimmed input to exact title and credited-artist aliases. One matching nonempty album alias among plausible tracks is required for a confident suggestion. Missing or competing album matches are ambiguous. Multiple labels under one recording key and distinct identified keys claiming one track require review. The diagnostic also flags different keys with identical saved labels and album variants in an empty catalog. A group can retain only one representative label tuple. Preserve remix, live, edit and version qualifiers. Do not merge alternate recordings based on similar titles.
- The staged Spotify matcher does not join on ISRC, MusicBrainz ID, Spotify URI or measured duration against the destination. The URI groups provider evidence. ISRC is absent from the v1 plan. Separately authorized, already available ISRC or MusicBrainz recording evidence can corroborate a proposed mapping. Conflicts block automatic association. Navidrome metadata linking and portable catalog matching have separate contracts. Desktop TEST has no destination evidence.

#### Future cross-source comparison

On a separately authorized owner-only disposable destination copy, resolve the recording and edition first. Compare exact UTC instants, unknown versus explicit fractional precision, whole-second matches and a symmetric two-second neighborhood around exported and validated offline times. This includes the demonstrated one-second discrepancy. Compare plausible start-versus-end shifts separately using measured playback and verified client conventions. Require corroboration for wider offsets. Keep all candidates for review, including legacy and unattributed ingestion. A one-to-many match or competing version blocks automatic pairing. Preserve the original Navidrome event. Hold a confirmed duplicate on the Spotify side only when that particular decision can be represented without losing other plays. Preserve independent repeats. Portable v4 replay alone cannot settle different origin identities. Do not authorize a transfer with unresolved pairs.

Synthetic verification covers the offline CLI with generated SQLite fixtures and a real pinned API plan in a disposable home. Checks include retained expiry, WAL, lock contention, mismatched identities, rejected approvals, unchanged files, fixed output, catalog collisions, repeated evidence, fractional and offline boundaries. No owner data is needed for these tests.

### Review, execution and transfer gates

1. After separate staging approval, keep the writer disabled. Use a signed-in private owner, a single persistent account scope per provider account and the staged `/apis/spotify-history/drafts` flow. Never drop files in the startup import directory. Check upload receipts against the frozen manifest. Choose completed (`trackdone`, including unknown or zero time), minimum measured duration, or positive measured time explicitly. The synthetic 30-second threshold is only a test choice. Keep counts and group labels out of console, chat and screenshots.
2. Review possible replays, competing versions, missing URIs, inconsistent metadata, repeated files, ambiguous multiplicity and cross-source matches before confirming. A URI plus exact UTC time within the scope is a candidate. Compare duration, reasons, skip, offline evidence and timestamp precision. Ambiguity needs a decision. The writer can retain every eligible occurrence in a group even when preview estimates repeated copies. Recheck after selecting a target. Defer a whole group when the desired per-event decision cannot be represented safely. Never auto-keep an unresolved overlap.
3. Only with execution approval, take a verified private snapshot, enable `KOITO_EXPERIMENTAL_SPOTIFY_IMPORT=true` on this isolated desktop instance, recheck the plan and obtain the one-use challenge for its current revision. Confirm and start that revision. Reanalyze stale plans. Check committed, replayed, excluded and pending outcomes, precision, offline evidence, source and measured duration internally. Stop at a committed boundary on anomalies. Restore default-off and verify HTTP 403. A SQLite backup retains jobs, cursors, empty scopes and labels that portable files omit.
4. Before transfer, get separate authorization for an isolated, owner-only destination rehearsal. Use a fresh, compatible copy of the intended owner’s Navidrome history, never a multi-user snapshot containing another person’s data. Back up the actual destination and configuration immediately before any approved upgrade or change. Preserve identity continuity. Validate the destination owner and account scope. Existing source classification and ingestion are separate. A ListenBrainz connection assignment affects future submissions. Explicitly review legacy or unclassified rows. Reclassification cannot remove duplicate events.
5. **Screen for semantic duplicates before applying to a live destination.** Compare both catalogs via MBIDs, aliases, primary credits, album and edition. File-local track references cannot be joined across exports. Resolve competing matches manually. Include unknown or reclassified ingestion, legacy second-only timestamps, exact seconds, fractional instants and normalized offline seconds. Compare nearby times and plausible start/end offsets using measured playback and client timestamp conventions. Pauses, skips, clock drift, offline reporting and different editions make proximity inconclusive. Unknown nanos differ from explicit zero. Use a disposable merge to inspect the resulting catalog associations privately. Only the synthetic example has an automated overlap assertion. Real equivalence and ambiguous groups require private adjudication before transfer.
6. Export the entire reviewed owner’s v4 stream. Stage `application/x-ndjson` at `/apis/portable-restore/` with the session owner’s confirmed ID and restore header. Verify SHA-256, analyze, check the proposed changes and confirm only the reviewed digest and revision. Apply is atomic across the file. A unique exact catalog match can be reused, missing entries can be created, and competing exact matches or contradictory MBIDs can block restore. Identity replay uses `(origin,id)` with agreeing immutable evidence, scoped external keys and replay links. Different identities at the same track and second can both survive. Repeat the file and compare a fresh export, including original destination events, references resolved to catalog evidence, timestamps, measured durations and source. Expect zero extra events. If risks remain, discard the disposable merge and rebuild the approved source set or defer transfer. Do not hand-edit NDJSON, delete existing history, or interpret a successful restore as semantic deduplication.

### Synthetic transfer evidence

The offline inspector read a generated ZIP. The pinned native API accepted the sanitized audio JSON. Original bytes stayed unchanged, the IP field was absent from the derivative and the upload digest matched. Five synthetic observations yielded four commits and one policy exclusion. Exact reanalysis replayed all four without inserts. The run verified nanoseconds, measured duration, offline milliseconds, Spotify attribution, HTTP 423 with no recap payload and disabled execution after restart.

A distinct synthetic destination contained three ListenBrainz submissions attributed to Navidrome through its connection revision. Direct Spotify review flagged an exported-second match and a validated offline-second match. A one-second offset defaulted to keep. The fourth recording was unmatched. Staged v4 analysis left the destination unchanged. The disposable negative control then inserted all four, producing seven events with three shared catalog tracks and three potential overlap signals. Repeat restore replayed four and added zero. This demonstrates why portable idempotence alone cannot prevent cross-source double counting.

A separate fresh synthetic branch held back the three candidate groups at source. The writer committed one and excluded four including the policy exclusion. A new seeded destination retained its three original events, added one and replayed one on retry. Both branches passed migration 020, integrity and foreign keys. No real transfer or production concurrency acceptance follows from these examples.

See the repository contracts [Spotify review](https://github.com/jason-roesgen/Koito/blob/537492093811271a726e665f29cf93ae951087a5/SPOTIFY_PREVIEW.md), [portable v4](https://github.com/jason-roesgen/Koito/blob/537492093811271a726e665f29cf93ae951087a5/PORTABLE_HISTORY.md) and [Premiere Lock](https://github.com/jason-roesgen/Koito/blob/537492093811271a726e665f29cf93ae951087a5/WRAPPED.md). STAGING upgrade, final release, publication and production rollout each remain separately authorized gates.

## Phase 6.5 preservation and destination reconciliation

### Desktop TEST acceptance

The owner reported successful completion of decision application and commitment for the supported minimum-policy observations, followed by successful verification and a zero exit status. The owner reported a wall-clock runtime of 30 minutes and 13 seconds. The launcher checked the approved plan and ledger, committed occurrence identities, source and provenance, recording mapping, original precision, measured and offline evidence, SQLite integrity, foreign keys and migration 020. The owner reported TEST stopped, execution disabled and the Berlin premiere locked. This acceptance relies on the owner's terminal evidence. Codex did not inspect private artifacts.

This closes the isolated import checkpoint only. Policy exclusions and deferred rows are outside the committed set. Deferred cases still need private adjudication. The operator tools use the accepted source and leave the ARM64 image, migration 020 and v4 contract unchanged.

### Owner preservation acceptance

Accepted on owner evidence. The owner verified the 2.4 GiB recovery bundle including the SQLite snapshots, canonical files, deferrals and portable v4 export. The independent SSD backup used GnuPG symmetric AES-256. Decryption with the saved passphrase succeeded and the decrypted archive SHA-256 matched the original. The owner created a separate ciphertext checksum and retained all original recovery artifacts. No private files were independently inspected. This accepts preservation and export. Real restore, destination migration, catalog equivalence, cross-source reconciliation and production concurrency remain open.

The original procedure below is retained for recovery planning. There is no need to repeat preservation for the snapshot.

Keep both TEST workspaces stopped. Do not refresh or discard the unapproved review, enable a writer or open Wrapped. Use the same private desktop account, offline Go module cache and Python environment. Choose an existing local, non-synced, preferably encrypted backup directory outside the source directories, ideally on independent storage. Use a filesystem supporting private Unix modes. The launcher checks the desktop free-space reserve and estimates space for the copies and export. It cannot verify encryption or physical independence.

```bash
/home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/run.sh preserve
```

Enter the frozen sanitizer **verified/** directory and the **backup parent** at the hidden prompts. Use absolute or home-relative paths without shell quoting. The launcher creates a fresh private `koito-preserved-…` directory under that parent. Retain its generated name privately. Never share this directory, its inventory, the export, paths, hashes or credentials. The bundle is plaintext on disk. Preserve the original Spotify archive separately and unchanged.

| Bundle item | Recovery purpose |
|---|---|
| `committed/data/koito.db` | Consolidated completed store with account, scoped keys, execution mappings, decisions, plan occurrences, playback facts and catalog. |
| `review/data/koito.db`, `review/review.json`, `review/identity.json` | Original unapproved plan reference, policy, account scope and credentials. Retaining a snapshot does not extend the plan lifetime. Startup may prune an expired review. |
| `committed/before.db`, `committed/identity.json`, `committed/session.json`, `committed/deferrals.json` | Exact verified pre-import backup, credentials, scope, checksums, review binding, held identities, source file digests, ordinals and reason categories. |
| `verified/manifest.json` and `verified/audio/` | Unchanged sanitizer-v1 bytes and boundaries including policy exclusions. Retain the same serialization and scope for future review. |
| `history-v4.ndjson` | Owner-scoped committed portable stream only. Not a database backup. |
| `recovery.json` | Source pin and per-file SHA-256 inventory. Protect an independent copy of this inventory. Checksums detect corruption, not replacement of the entire bundle. |

The launcher locks both stopped workspaces and reads the sources without starting an API. If committed pages reside in a WAL, SQLite reads a private copy of the database and WAL. The backup API produces standalone snapshots. The launcher verifies the saved plan and pre-import facts, committed outcomes and deferrals, scope, file identities, schema, SQLite integrity and foreign keys. It runs the accepted export projection and codec against the new immutable committed copy, then reads back the header, catalog references, event facts, precision, timestamp evidence and trailer. No restore is attempted. The exporter has no service, authentication, metadata, artwork, relay or Wrapped endpoint. Existing Premiere Lock settings remain untouched.

Only the final success message accepts the full bundle. A recovery-only result preserves the verified recovery set but does not authorize use of any partial stream. A failed run without a valid inventory is incomplete. Retain originals and any incomplete directory. Never overwrite or splice files. A subsequent run creates another directory. The pinned codec allows a maximum file size of 1 GiB and line size of 32 MiB. An export limit failure needs separate resolution before transfer.

### Verification and recovery

After copying the complete bundle to independent private storage, use the same launcher in `verify-preservation` mode and select the bundle itself at the hidden prompt. The check needs no live source or API. It verifies the exact file set against the inventory, then repeats the database, identity, ledger and canonical file checks. Preserve permissions. Never open the only preserved database as a running instance.

For recovery, first validate the inventory against its independently kept copy. Work only on a fresh, private clone. Restore the committed and original review directories into separate empty paths with their own identity files, preserving relative layout. Create private empty scratch directories. Do not copy stale WAL or SHM files into a consolidated snapshot. Keep the pre-import backup offline for rollback rehearsal. Never replace committed history with it. Keep the canonical directory and ledger together for separately reviewed deferrals. Recheck integrity and plan outcomes before considering startup. Any later authorized API must bind only to loopback with isolated credentials, skip startup imports, disable the writer, external services and soundtrack, and set Premiere Lock for December 31 at midnight Europe/Berlin before first start. Stop if lock metadata is not closed. Do not generate a recap.

### What portable v4 can transfer

V4 is sufficient for committed event evidence within its limits, subject to a destination preview and replay check. It carries immutable origin and event identity, recording evidence, source, provenance, ingestion, client, scoped replay namespace and external key, measured milliseconds, nullable precision, exported timestamp, offline evidence and applicable replay links. It includes linked aliases, artist credits, release relationships, known catalog lengths and available MusicBrainz IDs. A file-local reference has meaning only inside that stream.

It omits the review and job databases, held and policy-excluded observations, file-to-ordinal mapping, decisions, credentials, empty account scopes and labels. The opaque recording evidence is not a reusable provider ID. The v4 catalog does not expose a general Spotify URI or ISRC mapping. Playback reasons and skip evidence incorporated in a fingerprint cannot be reconstructed from the hash. Preserve the canonical inputs, importer state and approved occurrence mapping for those facts. Portable replay guards existing identities. A separately recorded Navidrome scrobble can survive beside the Spotify event.

### Owner-operated PROD snapshot

Accepted on owner-provided terminal evidence. The owner reported successful verification in eight seconds with a private baseline saved and an empty, stopped rehearsal. Codex did not inspect the private snapshot or access PROD. Keep this baseline unchanged. Do not repeat acquisition for the desktop comparison.

The acquisition procedure is retained for reference. Keep Spotify TEST stopped. Use a private, non-synced home with Unix permissions. Confirm the **entire** PROD database is yours, including any historical or deleted accounts. A single current user cannot prove that. If uncertain, stop and arrange an owner-scoped alternative.

```bash
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/snapshot_prod.py
```

Type `OWNER ONLY` to proceed. Enter the Pi SSH password and, if prompted, the Pi sudo password privately. The command uses one password-authenticated SSH session with the existing trusted host key, no forwarding and no remote script installation. It requires standard Python 3 with SQLite, Docker and sudo on Pi #1. No credentials are command arguments. Do not share the files, receipt or passwords.

- **Source selection.** Inspect only the running `koito` container. Resolve its configured `koito.db` against its bind or volume mount. Match the host database and live WAL sidecars to the container namespace and the database inode to an open descriptor of the main process. Reject an ambiguous source, missing active WAL, incompatible schema or multiple users. Recheck the container, process, image and database identity before transfer. No service restarts, migrations, source checkpoints or production settings changes.
- **Pi scratch storage.** The owner identified `/var/tmp` as Folder2RAM. Use only a new, randomly named root-owned directory directly under `/srv` on the SSD. Verify the device number against `/dev/sda2`, the active writable ext4 mount and the root-owned parent. Refuse symlinks, redirected subtrees and group or other write access. Require directory mode `0700` and temporary database mode `0600`. Keep the plaintext copy outside existing Koito data. Require twice the logical database size plus 4 GiB free before copying and monitor the reserve during backup. No fallback or host configuration change.
- **Consistent copy.** Open SQLite with `mode=ro` and query-only enforcement, with normal WAL coordination. Back up in paced steps without pinning a long read transaction. Only the standalone destination switches to DELETE journal mode. Bound backup stepping to five minutes and the helper to fifteen. Active writes may restart steps. Defer to a quieter period if the guard trips. This is a point-in-time cut and later scrobbles remain on PROD.
- **Verification and privacy.** Check ownership, SQLite integrity and foreign keys on both copies. Unlink the Pi copy before streaming its open file. Require matching SHA-256 after desktop readback, exact framing and successful SSH exit. Clean temporary directories on normal completion or handled failures. Hard interruption can leave private scratch behind. Unlinking is not secure erasure. The local baseline is plaintext and can contain password hashes, sessions and API keys. Keep it offline and private.
- **Desktop isolation.** Retain 10 GiB free during receipt. Existing `~/.koito-jr-reconciliation` blocks another run. Accept only the final verified message. The fresh private directory holds read-only `baseline/koito.db` and `baseline/verified.json` with the checksum, Docker image ID and applied schema version. Empty `control/`, `rehearsal/` and `scratch/` are reserved for later work. Nothing starts or imports. Never launch against the baseline. Check its checksum and capacity again before creating working copies. Do not reuse production sessions, keys or authentication. Require local-only credentials, disabled integrations and Spotify execution, loopback binding and Premiere Lock for December 31 at 00:00 Europe/Berlin before any later start.

Failures use fixed messages for connection or authentication, Pi or desktop storage, source verification, interruption, transfer, checksum and local database verification. Never share raw logs or bypass a failed check. Synthetic tests exercise mount selection, ownership, private modes, interrupted cleanup, a committed WAL-only change, a concurrent writer between backup steps, foreign-key rejection, wrong container and changed source, private workspace creation, space guards and failed transfers.

### Offline combined-history comparison

The owner runs this once from a private Arch terminal in the same desktop account. Keep both Spotify workspaces stopped. No SSH, new snapshot, API startup or external service is needed.

```bash
/home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/run.sh reconcile
```

At the hidden prompt enter the existing private **bundle directory** containing `recovery.json` and `history-v4.ndjson`. Use an absolute or `~/` path without quotes. Keep the independent encrypted archive offline. No password, import confirmation or live database path is requested. Allow several minutes for local validation. The event comparison reports coarse progress and a processing ETA. Keep paths, checksums and all files private.

1. Verify the stopped baseline against its private receipt and check the complete recovery inventory, owner, account namespace, execution mappings, canonical file digests, held occurrences and ledger. Only the preserved committed events participate. The working Spotify database stays untouched.
2. Read the actual v4 stream with the accepted codec. Compare its SHA-256 with a fresh deterministic export streamed directly into a digest from the immutable committed store. This tests the stream, catalog and occurrence evidence. The destination restore preview is a separate step because it uses a write transaction even when rolled back.
3. Use only a verified copy under private scratch. Require space for four baseline sizes plus a 10 GiB reserve before migration. Run the embedded Goose migrations from `537492093811271a726e665f29cf93ae951087a5` through 020 without the server constructor. Check SQLite integrity and foreign keys, the single owner, every original event and catalog link, the expected legacy field defaults, existing source and replay facts, catalog tables, metadata and opaque saved edition bytes. Never render Wrapped. Legacy row IDs become event IDs. Unclassified history stays unclassified.
4. Retain the verified migrated copy and receipt under `~/.koito-jr-reconciliation/control/migrated/`. Reuse it after checksum and invariant checks on rerun. Earlier schemas can allocate random portable identities during migration. Keep this control private and offline, including its original authentication material. Never start Koito against it. The separate `rehearsal/` directory remains empty. Helpers receive an isolated environment with the experimental writer, startup imports, artwork, external metadata, relay and soundtrack disabled and Premiere Lock enabled for December 31 at 00:00 Europe/Berlin. No HTTP service starts.
5. Compare the immutable histories and recheck digests before showing the report. An interruption can leave a verified control for reuse. Stop on any failed check. Never overwrite the baseline or regenerate a different control to bypass a mismatch.

**Reading the bands.** Catalog bands use distinct incoming track records referenced by committed events. Event bands use all committed incoming events. Each contributes once per applicable category. Categories overlap and must never be added. Reports use the same broad prevalence bands as the earlier diagnostics. Missing identifiers limit the comparison. The importer can preserve a Spotify URI in execution mappings even when portable v4 carries no such mapping. Recording evidence is an opaque replay marker. An identical portable identity requires immutable facts to agree. A conflicting identity, external key or account-scoped occurrence claim blocks transfer.

Recording candidates use available provider keys, recording MBIDs, local ISRC corroboration or normalized title stems with artist, credit or album support. Inspect credit, release and version differences separately. Time-only coincidences stay separate. The symmetric two-second comparison distinguishes precise equality, unknown fractions, uncertain edges, validated offline instants and hypothetical starts from measured playback. It flags competing pairings in both directions. Separated repeat candidates remain intact. Missing metadata, edits and clock shifts can hide overlaps. A match never deletes, merges or classifies an event.

**Owner comparison accepted.** The owner reported successful completion in one minute. Migration, original destination preservation, v4 evidence and control digests passed with no new events or service startup. No conflicting replay claims, shared provider identifiers or competing event pairings were reported. Independently keyed possible overlaps were below 0.01%, with offline and start/end hypotheses against unclassified history. Exact and nearby exported candidates were absent. Multiple destination catalog candidates were in the 1% to below 5% band. No private inputs were inspected by Codex. These results establish a usable control without settling semantic identity.

### Recording identifier audit

| Layer at the accepted revision | Evidence retained or used |
|---|---|
| Spotify Extended Streaming History and sanitizer v1 | The supported audio schema includes `spotify_track_uri`, title, album artist and album. The sanitizer keeps them. It has no MBID or ISRC field in its supported contract and stops on unfamiliar keys. The dropped account, network and device fields would not establish recording identity. The real original archive was not inspected. |
| Spotify importer | `internal/spotifyhistory` uses URI when available for recording keys and fingerprints, with a label fallback. Occurrences also have canonical file and ordinal evidence. `spotify_preview.go` checks title and artist aliases and album support. `spotify_batch.go` retains provider-to-track mappings in execution state. New tracks have no inferred MBID and unknown catalog length. Playback milliseconds belong to events. |
| Koito and ListenBrainz | Core artist, release and track records can store their respective MBIDs. The submission handler and export importer read supplied recording, release and artist MBIDs with mapping fallbacks. Catalog resolution can use a recording MBID and fall back to descriptive evidence. Release-group identity is distinct from release identity. The typed ListenBrainz payload does not carry ISRC or Spotify URI through to a catalog key. A client string alone does not classify legacy events. |
| Navidrome and Picard | Existing authorized sync metadata can supply recording and release MBIDs, ISRC, editions, versions and credits. The screen uses stored track and album metadata and core artist IDs. It does not resolve Navidrome-local IDs across libraries or index every nested artist identifier. Picard-tagged files could improve destination evidence if tags actually reach the scrobble or verified sync path. Check recording versus release-track IDs, release versus release-group IDs, editions and credit roles separately. No tag reading, lookup, sync or retagging occurs here. |
| Portable v4 and reconciliation | The stream includes available core MBIDs, aliases, primary credits, release links, durations and immutable event evidence. It omits the Spotify execution map, raw provider URIs, general ISRC mappings and Navidrome metadata tables. The private comparison separately uses execution mappings and stored ISRCs. An opaque recording marker checks replay consistency. It cannot identify a recording across unrelated origins. Missing shared IDs do not show which destination tags exist or prove that a scrobbler stripped them. |

### Disposable v4 restore rehearsal

Only the desktop owner runs this in a private terminal. Keep TEST stopped. Use the already verified migrated control and preserved bundle. No new snapshot or migration is needed.

```bash
/home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/run.sh restore-rehearsal
```

Enter the private directory containing `recovery.json` and `history-v4.ndjson` at the hidden prompt. Review the overlap band. Type `RESTORE DISPOSABLE` to accept one **unfiltered** rehearsal. Any other input cancels. The pinned restore applies an atomic stream with no per-event hold setting. A sidecar flags candidates for review only. All committed source events remain in the canonical input. Policy exclusions and deferred observations remain outside it. Never edit the stream to resolve a possible duplicate.

- **Isolation.** Recheck the preserved source, stream, baseline and existing control. Refuse identity conflicts. Budget a 10 GiB reserve plus twice the control size and four times the combined committed source database and stream sizes. Work under private scratch. Use the corrected native SQLite restore session with no HTTP startup, migrations or background jobs. The isolated environment retains the Berlin premiere lock and disables writer and integrations. No browser storage is touched. Dashboard, analytics and theme preferences stored in the browser are outside SQLite.
- **Restore.** Require the same stream digest on all passes. Roll back preview and check the fork digest and event cardinality. Apply on the same connection with a destination revision guard. Read the identical stream again without a job receipt shortcut. Require every event recognized as replay, no additional rows and no rejected records. Progress estimates describe the checking step only.
- **Verification.** Check migration 020, integrity and foreign keys. Compare every original event column, original catalog rows, aliases, credits, owner, keys, sessions, Navidrome metadata, saved editions and replay mappings. Join incoming occurrences by portable origin and event under the verified destination owner. Verify scoped keys, recording evidence, client, source, provenance, ingestion, nullable precision, measurement and offline evidence against the store whose pinned v4 encoding matched the input. Verify one-to-one recording and release mappings, catalog projections and source-grouped counts and measured sums internally. No API or UI analytics are exercised.
- **Report.** Track bands use incoming recording identities. Reuse means a pre-existing destination track. Creation with a plausible old match flags possible fragmentation. Reuse lacking an unambiguous match and recording MBID warrants review. Structural mismatches stop acceptance. Artist and album fragmentation bands flag newly created entities sharing a normalized alias with the prior catalog, divided by incoming referenced artists or albums respectively. Namesakes and alternate editions can be legitimate. Event bands use incoming committed events. Categories overlap. A pass establishes structural consistency only.
- **Recovery.** Only a verified run retains a fresh private directory under `~/.koito-jr-reconciliation/rehearsal/restore-…`. It holds `koito.db`, the digest receipt and `overlaps.json` keyed by scoped incoming and destination portable identities with timing reasons. Keep these sensitive plaintext files offline. Never launch the copied authentication material. The ledger does not remove or suppress events. Reversal means setting aside the entire disposable fork and retaining the pristine control. A handled failure discards only the new scratch work. No existing fork is overwritten.

### Catalog duration correction

The owner reported that the first real disposable rehearsal stopped during destination preview after 1 minute and 29 seconds. The original matcher returned a track catalog detail conflict. The restore and replay passes never started. Preview runs in a rollback transaction on the disposable fork. The failure message alone cannot prove the direction of the mismatch or the integrity of any private file. The owner retry above checks both before proceeding.

At `5374920`, a track without an MBID could trigger this message when a destination candidate also lacked an MBID, belonged to the resolved release, shared the exact nonempty ordered alias list and primary flags and had identical resolved artist credits, but differed in catalog seconds. Alias source is ignored. Already assigned candidates are excluded. The error required no successful exact candidate. Track projections always have the same false various-artists flag. An MBID mismatch in catalog details uses a separate error. Multiple eligible matches remain a conflict.

The shared SQLite restore matcher at `c5f0c0761bff73c251c3498f06211cf71a70f6fc` retains positive destination lengths when the incoming catalog length is unknown. All non-duration checks and candidate uniqueness still apply. Require matching recording MBID and catalog details, or an exact resolved match with a primary title, an identified primary artist and an identified release. Empty evidence cannot justify a relaxed duration comparison. The matcher never updates a destination track. Event identity, replay, classification and playback checks are unchanged.

| Incoming and destination catalog lengths | Handling for otherwise matching records |
|---|---|
| Unknown incoming, known destination | Reuse only with the independent identity checks above. Preserve the existing length. |
| Known incoming, unknown destination | Retain the conflict. No implicit enrichment and no loss of the supplied length. |
| Both unknown or both equal and known | Existing exact-match rules. |
| Different known lengths | Retain the conflict. No tolerance, rounding or unit guessing. |
| Negative values | Flag separately. They do not qualify for the new unknown-length rule. |

`tracks.duration` is a non-null integer in seconds with zero as the unknown sentinel. Canonical portable encoding omits a zero `duration_seconds`. The current typed decoder also reads explicit zero and JSON null as zero. Fractional seconds and quoted numbers are rejected. Some upstream paths truncate milliseconds to seconds before storage. Even a small disagreement between positive integers remains significant because conversion history is unavailable. Event `measured_ms` is playback evidence only.

Keep both original desktop workspaces stopped. The same command re-creates temporary SQLite backups of the original review and working databases under owner locks, includes committed WAL pages and compares the snapshots and private side files to the verified recovery inventory. It rechecks the baseline and migrated control receipts, catalog and event invariants, canonical files, deferrals and v4 digest. A failed check stops the rehearsal. Keep all originals for investigation.

Before confirmation, the launcher groups each distinct committed incoming recording once by its exact non-duration catalog projection against the control. Missing and multiple matches have separate bands. This screen precedes allocation of file-local references and cannot identify the original failing row. The final retention band uses the actual restored mapping and requires the complete prior track row to remain unchanged. The owner can cancel after the screen. A successful synthetic retry verified the formerly failing case, preserved measured and offline evidence and confirmed zero additional replay events. Tampered synthetic source state was rejected.

The recovery bundle, migrated control and old image retain their original source identity. The fork receipt separately records the corrected restore revision. No database migration or portable format bump is required. The matcher is shared across supported portable versions. The existing ARM64 image does not contain this correction. Carry it into a new candidate and validate a newly built ARM64 digest before promotion. Preserve existing tags and published digests.

**Technical restore accepted on owner evidence.** The corrected desktop retry verified the original baseline, control, recovery inventory and stopped databases. Transactional preview and restore passed. Identical replay added zero events. The owner confirmed existing events, owner, saved editions, catalog, source aggregates and SQLite checks. The unfiltered combined fork and overlap ledger remain private. No services started. This confirms the correction on the real disposable rehearsal without identifying the original failing row.

| Owner-reported screen | Band |
|---|---|
| Unknown incoming with known destination, existing recording reuse, retained known length and uncertain reuse | Each 0.1% to below 1% |
| Known incoming with unknown destination, differing known lengths, negatives and multiple exact projections | Each none |
| New recordings and potential recording fragmentation | Each at least 5% |
| New artists and new releases sharing prior aliases | Each 1% to below 5% |
| Independently keyed possible overlaps and time-only coincidences | Each below 0.01% |

### Retained catalog assessment

Leave everything stopped. Run once in the owner's private desktop terminal.

```sh
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/assess_catalog.py
```

Enter the existing recovery bundle directory containing `recovery.json` at the hidden prompt. If several successful forks exist, select the intended `restore-…` directory under `~/.koito-jr-reconciliation/rehearsal/` at the second hidden prompt. Use absolute or `~/` paths without quotes. On failure check those paths, intact receipts and stopped state. Never remove a WAL or recreate a control to force a pass.

The command verifies revision bindings and digests for the retained database, ledger, control, committed recovery snapshot and canonical stream. It opens only immutable, query-only SQLite connections, checks the single-owner mapping by portable identity, compares incoming event facts and source aggregates again, then checks file state before reporting. No restore, application startup, network, catalog changes or edition queries occur. Leave Premiere Lock and integrations as configured. This is a structural screen, with no computation of personal rankings.

**How to read the earlier result**

- In `restore_rehearsal.catalog_bands`, the recording denominator is distinct incoming tracks referenced by committed events. A new assigned track with **any** prior candidate flags potential fragmentation. A reused ID flags uncertain reuse if the incoming core recording MBID is absent **or** the prior candidate set differs from exactly that ID. Even a single exact descriptive match can therefore be uncertain. A candidate may have no prior plays.
- `reconcile.compare_catalog` accepts a common Spotify track URI from execution mappings, recording MBID or ISRC, or a shared title stem plus a shared artist alias, album alias, artist MBID or release MBID. Labels use Unicode NFKC, case folding and collapsed whitespace. Stems can drop bracketed, dash and featured-credit suffixes. A different mix on the same release can qualify. The earlier floor of 5% says nothing about the share of events or proven errors.
- The original artist and album screens divide new IDs with any normalized alias in the old catalog by distinct incoming artist IDs referenced through track or release credits and by distinct incoming release IDs respectively. The new event-weighted artist screen uses actual track credits because those drive artist rankings.

**Reading the new bands**

Every pair shows recording share followed by event share. Bands are `None`, `<0.01%`, `0.01–<0.1%`, `0.1–<1%`, `1–<5%`, `5–<10%`, `10–<25%`, `25–<50%` and `>=50%`. The incoming partition assigns each played source track once and weights it by all its committed events. The separate screens use sets, so multiple aliases, credits or candidate pairings cannot multiply a contribution within a row. **Never add rows across screens.**

1. Reused tracks receive a contrary-evidence, corroborated or weak classification. Separate tracks with no match, multiple choices or a single candidate contested by other incoming tracks have distinct categories. The supplemental search compares punctuation-normalized lead titles and credits before featured suffixes. For a single candidate check provider conflicts and version signals first. Strong evidence requires a shared recording MBID or Spotify URI with compatible title and artist evidence. A release difference gets its own category. An ISRC alone cannot establish equivalence. Credit separators and version words are heuristics and can occur in real names.
2. Focused splits require a new track and one uncontested, previously played candidate with compatible recording evidence, metadata, ISRC support or a likely credit difference. Compare credited IDs, release assignments and metadata coverage. The combined section uses all distinct played track IDs and all events on the fork. It counts both sides of focused splits once and checks repeated primary labels even within one source. These bands measure exposure. They cannot establish the size or direction of a chart change.
3. Ledger rows divide affected incoming tracks and **only participating incoming events** by their respective incoming populations. Pairing uses scoped portable keys. Separate catalog-supported and time-only pairs, same restored track, competing assignments, stored source and ingestion route. Compare direct instants symmetrically within two seconds, uncertain fractional boundaries, validated offline evidence including contradictory online markers, and hypothetical starts from measured playback. The previous comparison found sparse indirect candidates against unclassified history. A ListenBrainz route cannot identify the player. Preserve both occurrences absent independent duplicate evidence.

### Impact on combined statistics

SQLite assigns each track one release. Artists have many-to-many track and release credits with primary flags. Core entity MBIDs are optional and unique per entity type. Aliases support resolution, search and display. They do not pool statistics across IDs. The event identity and recording replay marker serve different purposes from the local track ID.

| Code under `internal/db/sqlite` | Consequence of a split or false reuse |
|---|---|
| `analytics_rankings.go` | Plays group by track, its release or every linked track artist. A common artist ID still gets both tracks. Distinct artist IDs divide credit. Each credited artist gets the full play. Scoped event counts and measured sums survive a pure split. Catalog estimates need positive lengths and hybrid mode falls back for missing measurements. |
| `personal_charts.go` | The same IDs compete within each chart period. Peaks, movement, entries, returns and streaks can diverge even with correct event counts. |
| `certifications.go`, `achievements.go` | Per-track thresholds use plays or catalog time. Splits can delay awards or create separate progress. Collections depend on credit and release membership. Global play milestones count scoped events independently of grouping. Minute milestones depend on positive catalog lengths. A duplicated occurrence can inflate both. |
| `wrapped.go` | Fresh calculations use track, release and credited artist identities for rankings, diversity, discovery and repeat features. Measured modes do not repair catalog-based components. Existing saved editions remain opaque and unchanged. |
| `repeat_sessions.go`, `daily_loops.go` | A changed track ID breaks an adjacent same-owner run. Catalog length plus grace or a fallback bounds the gap. Same-second collisions interrupt the run. Daily loops accumulate by owner, local day and track, so splits divide the day's plays. |
| `musical_profile.go`, `internal/profile` | Plays and positive catalog time supply weights. Linked Navidrome metadata supplies dimensions. An unlinked split can reduce coverage and a false reuse can inherit unrelated tags. A stored link alone cannot guarantee valid metadata for the active source. |
| `album_score.go` | Scoring requires a coherent linked edition and complete unique membership. Splitting a release or introducing unlinked tracks can separate contributions or make a score unavailable. |

**Merge decision.** `MergeTracks` redirects every owner's event to one survivor, retaining individual event keys, classification, timestamps and measurements. It cannot retain two release associations. Adding secondary release credits does not transfer track credits, aliases, identifiers or metadata links. Orphan cleanup can remove unplayed tracks and unused credits elsewhere. `MergeAlbums` moves tracks and adds secondary credits. `MergeArtists` removes colliding relationships and redirects others, potentially changing primary roles. Neither establishes equivalence or resolves independently keyed duplicate events. Preserve the fork. Consider a separately authorized same-release correction only with corroborated identity, compatible credits, no evidence loss and a fresh clone replay check. Keep different releases distinct. Cross-release grouping can wait.

Picard tags already retained in local Navidrome metadata can corroborate versions and distinguish recording, release-track, release, release-group and artist IDs. Compare the correct namespaces. Spotify's supported archive supplies no corresponding MBID or ISRC, so destination tags alone cannot prove a match. No external lookup or sync is needed for this assessment.

### Catalog attribution and duration coverage

The owner completed the retained-fork diagnostic. Potential fragmentation touched 5–<10% of incoming recordings and 25–<50% of their events. The narrower focused screen touched 0.1–<1% and 5–<10% respectively. At least half the incoming events involved a new track credit sharing an old alias. At least half lacked a positive catalog length and at least half lacked linked Navidrome metadata. These screens overlap. The owner reported no strong recording corroboration, no contrary reuse and no catalog-supported direct timing pairs. Ledger exposure remained below 0.01% of incoming events. Retain the indirect, unclassified cases. No specific erroneous merge, duplicate listen or ranking change follows from these bands.

**Why one mismatch can matter**

1. Ordinary submission resolves artist mappings, names and aliases, then release and track. SQLite can find a name with an exact alias lookup. A title lookup uses the release and requested artist IDs. The historical catalog can contain alternate credits and existing splits. A historical snapshot cannot reconstruct every submission decision.
2. The Spotify writer reuses a saved plan/recording mapping. A separate recording uses a unique literal artist alias and a unique literal release alias linked to that artist, or creates the missing entities. The supplied album artist becomes a primary credit. The writer does not decompose featured credits. Different provider keys can legitimately produce different track IDs with identical labels.
3. Portable export projects referenced entities, MBIDs, aliases, primary flags and credit edges. It keeps file-local references distinct. It exports neither the execution mapping nor a cross-library equivalence graph. Occurrence evidence protects replay.
4. Restore resolves credits before matching the dependent release or track. An incoming artist without a core MBID searches only untagged IDs. Even there the complete ordered aliases and primary flags must match literally. Alias provenance is ignored. Extra destination aliases can prevent reuse. A different resolved artist ID changes the release and track projections. Even one such artist can affect many recordings and every event credited to them. A multi-credit event counts once in the collision band. Full artist rankings credit every linked artist. The reported share cannot establish which mechanism predominates.

**Owner comparison.** Keep all databases stopped and enter the existing recovery bundle directory at the hidden prompt. The command reuses the successful fork and receipts. It needs no new export or restore.

```sh
python3 -I -S -B /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/assess_catalog.py --impact
```

- The first partition classifies incoming recordings with new artist alias collisions. Multiple candidates take precedence, followed by identifier and alias differences. Mixed causes occupy their own row. Exact descriptions can also be unavailable because another incoming reference already claimed that destination ID.
- The all-history and target-year sections use the same normalized primary labels as the original combined screen. Artist checks include every track credit. Release checks pair the album name with a primary track artist. Track checks also require the title. Each population uses its own played IDs and events. Combined-only excludes tracks already exposed in either input, mapped through verified event identities. It measures newly visible collisions, including both sides. A collision can be a legitimate namesake. The target year uses the half-open 2026 Europe/Berlin calendar interval on this snapshot, without opening editions or calculating a chart.
- The hypothetical comparison changes only in-memory grouping keys. It tests a sole uncontested prior candidate, literal primary title, artist and album, sole matching primary credit roles on the track and release, compatible lengths and no detected provider or version conflict. Artist projections require a reciprocal one-to-one pairing and affect all tracks credited to that identity. Release IDs never change. The denominator stays fixed. Residual and removed exposure compare label collisions before and after this sensitivity check. They cannot establish equivalence or quantify actual ranking movement. No proposed grouping is saved.
- Gap rows count recordings with any uncovered event and only the uncovered events. Incoming coverage uses the actual restored track length. The combined denominator includes the destination. Positive playback outside estimates measures event exposure, never a fraction of listening time. Separate rows must not be added.

**Tested behavior and limits.** The synthetic minimum-policy writer and actual v4 round trip in `internal/db/sqlite/catalog_identity_test.go` reproduce reuse on identical untagged projections and separation on destination-only artist MBID or extra alias. The latter splits all three ranking populations, Charts, certification progress and Wrapped. Separate releases and versions can still share artist totals. Alternating split IDs break Repeat Sessions and can miss the Daily Loops threshold. A separate fixture preserves different Spotify URIs with otherwise identical labels. No grouping is justified from shared spelling alone.

Ordinary scrobble lookup previously compared a distinct credit count to a possibly repeated input list. The correction checks distinct IDs without reordering caller data. The newly eligible case requires a unique full credit set and matching primary artist. Explicit conflicting artist MBID mappings now keep namesakes separate. The established fallback after an unsuccessful recording lookup returns the stored identifier consistently. Unverified title fallbacks can still select an existing recording or release. These fixes affect future submissions. They cannot repair historical rows or establish what caused a private collision. Portable matching stays unchanged.

**Duration decision.** Estimated time counts positive natural catalog seconds. Measured time uses available playback milliseconds including explicit zero. Hybrid uses a measurement first and a positive catalog fallback only when the measurement is absent. Missing evidence can leave a selected value unavailable. Unknown lengths systematically omit measured plays from catalog time, but the percentage of time lost cannot be inferred from event shares. Positive estimates can also exceed actual playback. Prefer plays for counts and explicit hybrid with coverage for mixed-source time comparisons. Keep measured-only available for evidence-only comparisons.

Time certifications, milestone minutes, Musical Profile time weights and the catalog-based Wrapped history and identity components still use positive catalog time. Play progress is independent of length. Unlinked profile tracks lack tag attribution. Album Score uses play counts and verified edition membership without needing a positive track length. Scoped Wrapped supports selected duration modes on its duration-aware totals and rankings. Legacy estimates and frozen editions remain unchanged. Disclose coverage before interpreting awards or time features. Never copy playback evidence into the catalog.

**Release decision.** Keep weak matches separate. Resolve confirmed material attribution errors before relying on combined statistics. If the private comparison reveals material unresolved cases, review only those identities against independently corroborated local evidence before any correction. Name-based retrospective cleanup, a new equivalence layer and additional time-based award modes are outside this release. The diagnostic requires no migration, service, network or lock change.

### Corroborated catalog restore comparison

The owner's impact report identified a dominant mechanism. At least half the incoming events touched new artist credits whose sole prior alias candidate had the exact aliases and a destination-only MusicBrainz identifier. The standard portable matcher excludes that tagged destination artist. A different artist ID can then change both release and track matching. These are screening exposures. Even an exact name and a unique candidate can describe a namesake.

| Owner-reported event exposure | All history | Target year |
|---|---|---|
| Artist collisions visible only after combining | >=50% | >=50% |
| Release collisions visible only after combining | 25–<50% | >=50% |
| Track collisions visible only after combining | 10–<25% | 25–<50% |
| Artist exposure removed in the earlier hypothetical model | 25–<50% | 25–<50% |
| Track exposure removed in that model | 5–<10% | 5–<10% |
| Estimated gap | >=50% | 25–<50% |
| Measured gap | 5–<10% | 25–<50% |
| Hybrid gap | None | None |

Hybrid is the owner's preference for personal combined comparisons and scoped Wrapped 2026. Select it explicitly when applicable. It combines measurements with catalog fallback, so complete coverage does not guarantee exact playback time. No global setting, award formula or edition has changed.

**Run the owner comparison once.** Keep the original desktop environments and retained rehearsal stopped. Use the existing verified recovery bundle and enough free space for another fork and the existing reserve.

```bash
bash /home/jason/Projects/Koito-listening-sources/ops/koito-desktop-test/run.sh compare-restore
```

Enter the recovery directory containing `recovery.json` at the hidden prompt. If several prior `restore-…` directories exist, select the successful unfiltered fork at the next hidden prompt. Enter `COMPARE DISPOSABLE` to proceed. Anything else cancels before restore. No credentials, archive paths or database output need to be shared.

The launcher builds the offline SQLite helper at `86dac168a7c0866b403b32d638908cb7011d15ab`, including `c2533ec`. It accepts the earlier `c5f0c07` fork receipt. It verifies the baseline, migrated control, recovery inventory, canonical v4 stream, old fork and ledger. It needs no live source database. Only a fresh copy of the control receives writes. Transactional preview must roll back, restore must match the verified population and identical replay must insert nothing. The previous replay result comes from the successful prior run. The old fork is never restored again.

The comparison preserves the original overlap ledger and checks every prior event, prior catalog row, owner, saved edition and source aggregate. It verifies incoming event facts by portable identity, injective artist, release and track assignments, literal aliases, primary credits, retained destination identifiers and lengths, SQLite integrity and foreign keys. A failure prevents acceptance. A success retains a new private `reconciled-…` directory under the same rehearsal root with a receipt and ledger. Keep it offline with the old fork. No API, external integration or Wrapped report starts. Premiere Lock stays configured for December 31 at 00:00 Europe/Berlin.

**Opt-in rules**

- Only the comparison helper requests `ReconcileSpotify`. The standard HTTP restore and ordinary desktop restore keep their previous policy. The new path expects a fresh single-account, native Spotify v4 stream, untagged source entities, unknown catalog lengths and compatible single-primary credits. It rejects mixed replay and new events. Full replay still checks immutable occurrence facts. The canonical stream stays byte-for-byte unchanged.
- Resolve against the original destination before inserting any events. Require unique compatible aliases on both sides, a literal single primary name and compatible credit roles. Normalization can veto ambiguous aliases. It cannot authorize reuse. Only already played destination tracks for that owner and played incoming tracks provide support.
- Reusing a tagged artist requires at least two distinct corroborating titles with exact release and credit support. Repeated plays and duplicate provider keys with identical descriptions cannot supply additional support. Artist evidence may span releases. To bridge tagged identities at release and track level, require at least two independent matches on that particular release. A single previously supported, exact, entirely untagged artist, release and track projection can still qualify. Other children stay separate even after resolving the artist.
- Exclude ambiguous titles, mismatched roles and recognized version or edition qualifiers from support. Conflicting stored metadata, conflicting edition links or an opaque destination Spotify mapping on a matching track can veto the artist assignment. No provider lookup occurs. Portable v4 does not carry an authoritative cross-source recording key. Coincidental matching catalogs and unmarked alternate versions remain possible. A supported artist assignment affects all its incoming credits. Treat this as a conservative rehearsal hypothesis.
- All mappings live in transaction-local staging. Existing IDs and metadata survive. No migration, persistent crosswalk or new portable format is involved. No events are filtered, deduplicated or merged. No change to measured playback, source attribution or eligibility is allowed.

**Read the comparison.** Every pair is previous / corrected event share. The all-history and target-year populations use the same event identities, Berlin calendar bounds, normalized label screens and combined-only exclusion as the impact diagnostic. Combined rows use all events in that scope. Incoming rows use committed Spotify events in that scope. No rate divides by a changing number of surviving catalog IDs. The original uncertain-reuse rule still flags any reused track lacking an incoming core recording MBID or a unique matching prior candidate. That band can increase even for corroborated reuse. Contrary reuse keeps the earlier identifier, version and release screen. Neither fewer collisions nor more retained lengths establishes semantic correctness.

### Catalog verdict and application freeze

**Accept the comparative rehearsal and freeze v0.5.0 application scope.** The owner reported a successful 14 min 6 s comparison following the earlier 15 min 54 s rehearsal. Both private forks remain available. Preview, restoration, unchanged inputs, allocation, destination and incoming events, and exact replay passed. Neither run added events on replay. No service started. The runtimes describe separate runs, with no performance conclusion.

| Event-weighted screen, previous → corrected | All history | Target year in Berlin |
|---|---|---|
| Artist, combined and combined only | ≥50% → 25–<50% | ≥50% → 25–<50% |
| Release, combined and combined only | 25–<50% → 25–<50% | ≥50% → ≥50% |
| Track, combined | 25–<50% → 25–<50% | 25–<50% → 25–<50% |
| Track, combined only | 10–<25% → 10–<25% | 25–<50% → 25–<50% |
| Incoming uncertain recording reuse | 1–<5% → 5–<10% | 10–<25% → 10–<25% |
| Contrary reuse, allocation mismatch and Hybrid gap | None → None | None → None |
| Estimated gap | ≥50% → ≥50% | 25–<50% → 25–<50% |
| Measured gap | 5–<10% → 5–<10% | 25–<50% → 25–<50% |

**Why uncertainty rose.** In `compare_restore.py`, `comparison` flags a prior track assignment if the source lacks a core recording MBID **or** the prior candidate set differs from the singleton assignment. The successful `verify_graph` requires all source recording MBIDs to be absent. Consequently the screen measures **all incoming events assigned to existing tracks** on both forks. It cannot distinguish support from the newer credit and release checks. The fixed denominator and disjoint all-history bands establish a net increase in reuse. Unchanged bands cannot show whether individual assignments changed.

The original matcher excludes tagged rows for untagged inputs. The opt-in matcher can bridge that gap only with unique, compatible identities and independent support. In particular a tagged artist can qualify across releases, but recording reuse through a tagged projection still requires two distinct matching titles on that release. A single exact untagged projection remains possible. Repeated plays cannot provide the second title. The positive and negative fixtures in `portable_spotify_catalog_test.go` exercise these distinctions, vetoes and scoped statistics. No alias-only route to a prior recording was found for this input. The separate contrary-evidence screen found no conflict. Neither check can exclude an unmarked edition or two namesakes with coincident catalogs. The bands do not isolate gross gains, losses or false positives.

**Acceptance boundary.** Some remaining splits can be legitimate versions, independent provider keys or different credits. Others reflect sparse identifiers, competing aliases or deliberate refusal to propagate an artist match to a release. The evidence cannot apportion those causes or establish a material false assignment. A confirmed contradiction, unsupported reuse, lost evidence or replay regression would reopen the decision. No extra private diagnostic, restoration campaign, zero-collision target, new mapping layer or migration is warranted. Reversible analytical grouping can wait for a demonstrated need.

**Change review from `5374920`.** The runtime changes through `86dac16` retain known lengths on identified restores, protect resolved credits and stored identifiers in ordinary submissions, and add transaction-local opt-in Spotify assignments and edition vetoes. The existing x/text version became a direct dependency. No frontend, migration, wire format, certification or default HTTP policy changed. Other changes cover tests, documentation and isolated operations. The freeze corrects the synthetic HTTP stale-preview fixture to identify the recording whose catalog length changes. It now asserts both original track reuse and preservation of the known length. Anonymous projections still fail the duration guard. The freeze also fixes a malformed JSON tag in the API-key test caught by Go vet. Neither test change alters the runtime.

**Local regression evidence.** Linux AMD64, Go 1.27.5, the desktop build-local libvips compatibility header, Node 26 and locked Yarn 4.14.1. The application build, vet and complete Go suite passed, including upgrade, catalog, authenticated staged restore, replay and lock checks. The focused race suite passed for catalog, SQLite and portable history. The four-package selection below passed on AMD64. The frontend passed immutable installation, all 54 tests, calendar checks in four zones, type checking, production and Docker-mode builds, compressed asset checks and development preview exclusion. All 57 synthetic desktop tests, eight release packaging tests and five publisher registry tests passed. Docker-mode assets do not verify a container. Hosted Node 22, current vulnerability scanning, immutable image and native ARM64 checks remain outstanding.

### Recommended transfer policy

1. Preserve every existing destination event, source evidence, owner, preference, identifier and saved edition. Keep unknown history unclassified. Use the verified, unchanged committed v4 stream, original Spotify account scope, occurrence keys, recording evidence and timestamp precision. Retain the canonical files, deferrals, review, import state and backups separately. A later deferred decision needs its own review. The opt-in policy rejects mixed old and new occurrences.
2. Keep independently keyed events unless independent evidence confirms a duplicate. Carry the overlap ledger forward and check it against the current destination. Do not infer duplication from time proximity, offline markers, inferred intervals or labels. Obtain owner acceptance of the residual risk before combining. If a duplicate is confirmed, preserve the destination and block the affected transfer until there is an approved identity-preserving resolution. Never edit NDJSON.
3. Prefer the corroborated policy on a **fresh offline copy** of the final destination. Require the same explicit option in preview, apply and exact replay. Validate this route separately before use. The ordinary authenticated HTTP route uses exact projections and cannot select that option. Neither old fork is a deployment database. Application-only STAGING can proceed independently of personal transfer.
4. Use Hybrid explicitly for personal combined comparisons and scoped Wrapped. It falls back to catalog length when measurement is absent. Complete coverage does not guarantee exact playback time. Catalog-based time certifications and milestone minutes can undercount unknown lengths or credit a full length for partial playback. Preserve existing defaults and formulas.
5. For cutover, first rehearse the upgrade and rollback on a private copy. Arrange a controlled writer pause with verified upstream buffering or a tested catch-up path. Take a final WAL-consistent backup with configuration and prior image digest, verify integrity and foreign keys, and reconcile every post-snapshot scrobble against it. Migrate a fresh copy, rescreen changes, verify the approved restore, zero-addition replay, source aggregates and re-export before switching. Invalidate stale previews on any intervening write. Keep writers paused until checks pass. Roll back with the prior binary, matching configuration and pre-upgrade backup, then reconcile queued submissions once. If writes resumed, preserve and reconcile those new events before any rollback. Without reliable catch-up, defer cutover.

## Phase 6.6 reviewed candidate CI

The owner accepted the four checks for PR #19 on the frozen candidate below. The tested synthetic merge was `af5372caa925467c3772df0051fa8b69843fa35a` with the same tree. See [Go and frontend tests](https://github.com/jason-roesgen/Koito/actions/runs/51040084986), [build and security checks](https://github.com/jason-roesgen/Koito/actions/runs/51040085332) and [ARM64 smoke](https://github.com/jason-roesgen/Koito/actions/runs/51040085008).

## Phase 6.7 corrected ARM64 TEST publication

**Accepted from the original owner-supplied evidence** for [private publisher run 51043664325, attempt 1](https://github.com/jason-roesgen/koito-test-publisher/actions/runs/51043664325). Preserve the ZIP and both immutable TEST images. This acceptance applies only to the corrected TEST artifact.

| Check | Evidence |
| --- | --- |
| ZIP | `koito-test-arm64-evidence-51043664325-1.zip`, SHA-256 `6ac272ffb1e39ed277aab75ea5459a4aad573a97d693f9447e4f00624713794c`. CRC passed for all 21 distinct entries. |
| Source | `jason-roesgen/Koito` commit `2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9`, tree `0c9bbf4652669a7ebee0b87f244ccbbd1c571316` verified against local Git. |
| Publisher | `jason-roesgen/koito-test-publisher` commit `e93ae14d4f6d3b11262887ede60fa59e1fe1482b`. Nine publisher and eight packaging checks passed. |
| Build | Native `aarch64`, Docker client and server `linux/arm64`, revision and runtime version `ci-arm64-2e0761fe1894` verified before push and after pull. |
| Registry and ARM64 platform | Push, authenticated registry readback and subsequent pull agree on `ghcr.io/jason-roesgen/koito-test@sha256:fbe2ecfc4035f47f2029d7fe55064f8a4ba1d7ff17443737aab0b3e1e355bc3b`. |
| OCI configuration | `sha256:44fbd8801bb7162f7d326aacb14d29bce7e73276581ba023ad4947f2ec7aeb83` agrees across build, registry and both image identity reports. |

Each pass recorded **35/35 smoke** and **29/29 Premiere checks**, successful cleanup and zero container restarts. Coverage includes migration 020, SQLite quick check, authenticated portable v4 export, Spotify execution disabled by default, production bundle exclusions, Berlin December 31 midnight from first boot, controlled lock and unlock, spoiler-free responses and preserved saved editions. Restore remains a separate gate.

The private artifact API returned 404 to this session. The ZIP hash is a local preservation fingerprint. Registry evidence comes from the authenticated publisher logs. There was no independent live registry pull or GitHub artifact checksum comparison during this review.

## Phase 6.8 focused Pi 2 rehearsal

**Accepted on owner-provided terminal evidence, 1 minute 33 seconds, successful exit.** The owner ran the launcher on Pi #2 against the Phase 6.7 TEST digest and frozen application `2e0761f`. Native ARM64, manifest, serialized configuration, revision and version passed. All three independent controls below passed. The offline helper explicitly verified preview, restore and replay. The existing TEST container stayed healthy with identical container and restart state. Disposable cleanup passed. This covers bounded synthetic restore behavior. Shared-host performance, a tagged RC and personal transfer remain separate gates.

Historical invocation from the desktop checkout with the cached dependencies. No rerun required.

```bash
bash ops/koito-test-pi/restore/validate.sh --pi2
```

The launcher builds synthetic controls and a static ARM64 helper offline from the frozen source, verifies the tree and checksums the transfer. It uses the existing pinned SSH host key, interactive sudo and Docker on Pi #2. Only a cache miss needs a GitHub username and a classic token with package read access (`read:packages`) at the hidden terminal prompt. Temporary Docker authentication lives in RAM and is removed after the pull. Never send credentials in chat. The approved digest must match Docker's repository digest. Hash the serialized configuration independently because Docker may report either the manifest or configuration as image ID.

Require a healthy unchanged baseline container before and after the run. Use a unique bridge, loopback-only random ports, two CPUs, 1 GiB memory, no container swap or restart, and new private data and scratch paths. Use no baseline mounts, saved credentials, recovery data or personal inputs. Require 12 GiB free, at least 512 MiB available RAM, temperature below 75 °C and clear throttling indicators at guard checks. Leave the existing TEST deployment and cached images in place. Remove only this run's disposable resources.

| Independent synthetic control | Expected behavior |
| --- | --- |
| Authenticated staged HTTP, plain destination | Exact catalog matches reuse recordings and retain known destination lengths when incoming lengths are unknown. |
| Authenticated staged HTTP, tagged destination | Ordinary matching keeps the untagged incoming projections separate. |
| Offline, fresh copy of the same tagged control | The separate helper explicitly selects `ReconcileSpotify` for preview, apply and replay while the server is stopped. Corroborated recordings reuse tagged identities. Open the result with the digest-pinned image to verify re-export. |

Each case must preserve original catalog rows, account, Navidrome and unclassified events, distinct repeats and alternate versions. Require preview without committed additions, exact application, zero additions on replay, v4 re-export with the expected identity mapping, source, measured playback, timestamp precision and offline evidence, SQLite integrity, foreign keys and migration 020. Keep integrations and Spotify execution off, verify HTTP 403 for execution and HTTP 423 for locked Wrapped. Stop if the configured premiere has already unlocked. The HTTP API cannot select the offline policy.

Local evidence covers all three cases on native AMD64 (`--local`), a cross-built static Linux ARM64 helper and synthetic Docker identity and isolation tests. No additional workload benchmark is planned.

### Separate native regression coverage

The ARM64 smoke job and physical restore controls do not establish native Go suite coverage. Retain the focused selection below for a disposable ARM64 build environment with synthetic fixtures and isolated networking. It is independent of the read-only STAGING inventory.

   ```bash
   go test ./internal/catalog ./internal/db/sqlite ./internal/portable ./engine -count=1 \
     -run 'Test(SubmitListen|CatalogResolved|CatalogConflicting|Portable|CatalogDuration|RejectDuplicatePortable|ScopedWrapped|PersonalChart|AnalyticsRankings|SpotifyExecution|SpotifyOfflineMigration|ReplayIdentityUpgrade)'
   ```

The existing synthetic negative control in `ops/koito-desktop-test/rehearse.py` demonstrated that independently keyed exact, nearby and offline candidates can coexist. The preservation regression compares an offline export byte-for-byte with the authenticated native API on generated data and verifies a WAL-backed snapshot and corruption rejection. The retained-fork tests in `test_assess_catalog.py` check band boundaries, identity and timing categories, private terminal output, unchanged synthetic files and rejection of altered or uncheckpointed inputs.

## Phase 6.9 STAGING preparation

**Inventory accepted from the owner's six-second inspection at `1cc8617`.** Pi #1 reported Bookworm ARM64, OMV, Docker 29.9.1 overlay2 and Compose 5.6.0. Available RAM was 1988 MiB with no swap activity in that sample. The SanDisk SSD had 61.5 GiB free under `/srv` on ext4 `/dev/sda2`. Folder2RAM backed `/var/tmp`. The unrelated Gluetun condition predates this rehearsal.

Both running Koito services returned 200 with zero restarts. PROD uses a separate SSD bind and port 4110. STAGING uses an HDD bind on `/dev/sdb1` at `/etc/koito` and loopback 4111. The stopped historical container shares the STAGING mount and database inode. Never start it as a recovery service. The three containers share a Docker network. STAGING has no resource caps, restart policy `no`, login gate off, Subsonic configured, metadata and soundtrack on, and no explicit Spotify execution or Premiere settings. No Compose files label was reported. Management remains unconfirmed.

### Owner inventory

Historical procedure, already completed. Use the existing trusted Pi #1 host key and enter SSH and sudo passwords only in the terminal. Stop on any host-key mismatch.

```bash
python3 -I -S -B ops/koito-test-pi/staging_inspect.py
```

The single connection checks the destination account and address, board, architecture, OS, SSD, RAM, swap activity, Docker and Compose. It sends the inspection code inline, creates no remote script, opens no database, starts no container and issues no backup or write command. Only the health endpoint is probed on expected published loopback-accessible ports. No login, application logs, history, secrets or Wrapped endpoints are requested. The script processes Docker metadata on the host. Share only the structural report. Do not send raw inspect output, env files or passwords.

Review the following before authorizing changes.

- Confirm Pi 4 Model B, ARM64, Debian 12, effective memory, Docker architecture, driver and versions. Reconcile any drift from Engine 29.9.1, overlay2 and Compose 5.6.0. Validate the SSD identity and capacity again. Expect root and `/srv` on ext4 `/dev/sda2`. Folder2RAM and `/var/tmp` are unsuitable for backups. The prior 62 GiB free is historical. A short pressure sample cannot establish sustained headroom.
- Identify exactly `koito-rc`, `koito` and `koito-rc-before-subsonic`. Check lifecycle, restart count, optional health status, active and configured ports, resource and restart limits. Expect STAGING only on IPv4 loopback 4111, PROD on 4110 and the historical instance stopped. Check for additional bindings, host networking, auto-removal, shared namespaces, privileged mode and unexpected unhealthy services. Track pre-existing `arr-gluetun` separately. Missing Docker health metadata says nothing about readiness.
- The STAGING reference, local image ID, available repository digests, platform, OCI revision and version label describe the installed image. A tag alone cannot prove its contents. Unknown labels require private confirmation against the original build evidence. Compose and Portainer labels are hints. Locate the authoritative service definition, external secrets and any auto-updater or supervisor before stopping anything. Never infer standalone ownership just because Compose labels are absent.
- Database mount index is zero-based in the respective inspect response. The report gives the target when recognized, type, access, numeric owner/group, modes, aggregate storage and sidecar presence. It compares device/inode pairs with the container view and checks the live process has the database open. A stopped container has no live descriptor proof. Network numbers are temporary aliases within this report. Empty or shared networks, broad mounts and host-specific aliases need manual review. A shared network shows connectivity risk, independent of file sharing.
- Treat absent or unresolved identities, missing active descriptors, shared database or sidecar inodes, overlapping writable roots, an unexpected writer, unhealthy Koito, drift during inspection or uncertain backup storage as holds. Confirm the full STAGING data tree is exclusive, including nested mounts and external volume drivers. A stopped historical container can still point at STAGING data. Never start it for rollback by assumption. Repeat identity checks immediately before any separately approved action.

### Phase 6.9 rollback only

**Accepted on owner evidence from the physical run of `af27741`.** The desktop RC1 archive matched live STAGING. The WAL-aware STAGING backup, configuration, independent extraction and SQLite comparison passed. The pinned candidate pull and isolated startup succeeded. Migration 020 preserved existing data, the login gate denied anonymous access and Premiere Lock passed. Both original Koito services remained healthy with unchanged IDs, mounts and restart state. Keep the desktop archive and the private Pi backup.

**Superseded stop.** The full run stopped during RC1 rollback. The final interval had 2087 MiB available RAM, 1053 pages out, a rolling logical swap-out rate of 1.0212 MiB/s, 20.13% iowait and 41.868 °C. The page count independently tripped the immediate 1024-page guard. One iowait flag cannot meet the three-interval rule. The rolling rate alone does not establish the other window conditions or identify the swap device. Keep all limits unchanged.

**Phase 6.9 complete on owner evidence.** The 12-second rollback-only run using `1c93853` passed pinned inventory, configuration, SQLite and cached RC1 checks. A fresh schema 004 extraction booted on private loopback with no external interfaces or published ports. The clean shutdown and recovery comparison passed. Original Koito health, IDs, mounts and restart state stayed unchanged. No service switched. Preserve the verified backup, desktop RC1 archive and root-private rollback receipt. No image reload was attempted. Do not repeat this rehearsal for Phase 6.10.

### Online backup and isolated RC1 rehearsal

**Guarded stop on the first owner run.** Both live Koito services passed their final checks. The old launcher reached the RC1 image stage after the online snapshot and file checks, but never confirmed independent extraction. No candidate or rollback boot was reached. It retained no pressure samples. The precise trigger and any causal connection to Docker cannot be reconstructed from that message.

The owner’s second stop was caused by the old three-interval swap-out rule. The exact replay (35, 723 and 208 pages at 4096 bytes over 6.249 seconds) averaged 0.604 MiB/s with no swap-in. Available RAM rose from 1989 to 2021 MiB. Neither disk nor iowait crossed its limit. These measurements do not establish harmful pressure or identify the swap target. The revised guard accepts the sequence in synthetic replay. Physical acceptance remains pending.

The third run stopped during paced Docker image save at 1.0334 MiB/s logical swap-out over 6.199 seconds with no corroborating flags. Service checks passed. Keep the pressure policy unchanged. Pacing the CLI output cannot limit the Docker daemon’s own export preparation. No further Pi-side RC1 image save is attempted.

**Historical full rehearsal.** Do not rerun this for rollback verification. The owner confirmed successful archival and verification of RC1 on the desktop. Keep the private desktop directory containing `rc1.tar` and `identity.json` unchanged.

```bash
python3 -I -S -B ops/koito-test-pi/staging_desktop.py
```

1. The launcher selects the only complete `~/.koito-rc1-*` pair or prompts for its directory if the choice is missing or ambiguous. It rechecks ownership, private modes, the original SHA-256, tar completeness, ARM64 config, version, revision and ordered filesystem layer hashes locally. It uses the manifest identities recorded at archival time. No RC1 registry request, archive upload, image save or image load occurs.
2. One interactive SSH session sends the helper and only the validated image identity receipt as application input. Enter SSH and sudo passwords locally when prompted. The Pi checks the actual running STAGING image against the pinned repository digest, cached overlay2 config ID, labels and ordered layer identities before backing up. Any mismatch stops the rehearsal. The launcher does not scan or reuse previous Pi archives in this path.
3. The fresh Pi backup seals the desktop receipt, including the archive checksum, inside `backup/metadata.json` alongside the deployment metadata. Keep the private desktop archive and receipt together with the corresponding Pi backup and record both displayed checksums independently. The Pi backup alone cannot replace a lost RC1 image. The rehearsal proceeds directly to both isolated boots after independent backup verification.
4. If a resource gate stops the run, preserve the workspace and read the reported phase, reason and measurements. Retry transient contention only during a quieter period. If the private candidate pull caused sustained pressure, let the host settle and check whether it completed before retrying. For persistent shared-host contention, rehearse on an isolated desktop copy under separate authorization and keep physical acceptance open. Never relax the guards to obtain a pass.

For read-only inspection alone, `python3 -I -S -B ops/koito-test-pi/staging_rehearsal.py --diagnose` checks the retained databases, file inventories, markers and image archives without downloading, extracting or starting anything.

**Interpreting the guard.** The report lists active swap targets by descending priority, capacity and current use. It identifies zRAM and reports whether a backing device is configured when readable. Swapfile paths are withheld. Priority and occupancy cannot attribute individual pages. Global swap counters measure logical pages across all targets. The same memory protections apply with zRAM, disk or mixed swap. Physical disk utilization is monitored separately.

- Sample every two seconds plus probe time. Keep actual elapsed time and the last eight samples. The initial quiet check still requires both RAM readings at least 1280 MiB, no swap-out and no pressure flags. Immediate stops remain available RAM below 768 MiB or at least 1024 swap-out pages in an interval. Preserve 75 °C, 4 GiB SSD reserve and service health gates.
- Three consecutive intervals with available RAM below 1024 MiB, swap-in above 256 pages/s, either disk above 85% busy or CPU iowait above 20% still stop, including mixed causes. Raw swap-out no longer advances that streak.
- Evaluate logical swap-out over the shortest recent window covering at least three intervals and six seconds. Require at least two intervals at or above 0.25 MiB/s out. Stop at a time-weighted mean of 1 MiB/s out, or at 0.25 MiB/s out if at least two intervals show RAM below 1280 MiB, swap-in at or above 0.25 MiB/s or an independent pressure flag. The report names those signals and prints the window duration and mean. These are conservative operating choices for this rehearsal. The high threshold corresponds to the existing 256 pages/s swap-in threshold at 4 KiB per page. The corroborated threshold is one quarter of that rate, allowing earlier intervention when other pressure is present.

**Isolated rehearsal.** Only a cache miss for the corrected private TEST image needs a separate GitHub username and classic token with `read:packages` on the Pi. Temporary authentication stays in RAM. The launcher prints structural progress, a private workspace path and an inventory checksum. Save the checksum independently. Never paste passwords, database files, metadata JSON, raw inspect responses or archives.

**Fixed identities.** RC1 is `v0.5.0-rc.1`, revision `b6d536d050b290b31139664a955a7645d5af9ff4`, `ghcr.io/jason-roesgen/koito@sha256:7380a7f03e48a4f2123e5ff384b8cb5411736a3c5aa421730619da9d1bed9ce4`. The candidate is the frozen Phase 6.7 TEST digest and configuration above. Require the expected platform, repository digest, labels and overlay2 identities. The old container must still use that local image ID. No tag pull or rebuild.

1. Recheck both Koito HTTP endpoints, IDs, lifecycle, mounts, live database descriptors, historical alias, SSD, RAM and swap. Refuse ambiguous layouts, extra STAGING mounts, external Koito file references, missing WAL coordination files, nested mounts or unsupported file types. Preserve at least 4 GiB free plus space for the archive, image, extracted copies and scratch. A monitor samples host RAM, swap, SSD/HDD utilization, CPU iowait and temperature and rechecks Koito health. It rejects low headroom, significant swap-out, sustained pressure, overheating or service drift at guard checks. In-flight filesystem operations can take time to finish. The prior Gluetun health status is outside the Koito gates.
2. Keep the original services running. Use a unique root-owned mode-0700 directory under `/srv/koito-staging-v050-*`. Open RC1 SQLite read-only with existing WAL and SHM. Take an incremental online backup into a new standalone file, including committed WAL content. Convert only that copy to DELETE journal mode. Do not copy the live main file, journal, WAL or SHM into the separate file archive. Check the non-database inventory for concurrent changes. The backup represents a point in time. Later writes remain on the live source.
3. Preserve the private container, network and image definitions, effective environment, bind metadata, ownership, permissions, extended attributes and non-database files. Include the verified desktop RC1 identity and archive checksum. Seal `backup/` with SHA-256 checksums. Extract files independently, compare contents and metadata, restore the database's owner and permissions, verify byte equality, SQLite integrity and foreign keys. Only then write `backup-verified.json`. This is a private plaintext recovery bundle. Restrict root access and arrange independently encrypted retention before relying on it for cutover. An external supervisor's source files cannot be recovered from Docker metadata alone.
4. Use only a verified extraction. Run both images sequentially and unprivileged with `--network none`, no published ports, two CPUs, 1 GiB memory, equal memory-plus-swap limit and no restart. Verify effective mounts, limits and settings before starting. The clone's working directory and database are remapped to the disposable UID. Original ownership stays in the archive. Apply the integration-off settings below from first boot, with no inherited application environment. Require the candidate’s locked Berlin premiere metadata and rejection of an anonymous request. Both processes bind only to their own namespace’s `127.0.0.1:4110`. Verify Docker network mode, attachments and absent port mappings. Host Python enters only the disposable network namespace via `nsenter`. Check its inode against the running PID, reject the host namespace and require only loopback interfaces and no non-loopback routes before and after the probes. This excludes routes to PROD, live STAGING, Navidrome and the Internet without sending test traffic to those services. Existing service health checks and any required GHCR pull run separately on the host. No report, owner login or listening API is needed. Stop before personal testing if the annual lock is open.
5. After stopping the candidate, compare the upgraded database against the backup. Require migration 020, integrity and foreign keys, preserved legacy rowids as event IDs, original account, track, client and time, valid portable identities, unknown source for legacy rows and API keys, unchanged users, key material, catalog, credits, Navidrome metadata and saved edition payloads. Validate the new personal-edition table is empty. The rehearsal does not submit scrobbles or restore Spotify events.
6. Reverify the sealed checksums and extract again to a different directory. Require schema 004 immediately before starting the matching cached RC1 image. Rollback exercises the independently extracted database against the cached RC1 image. The saved image tar stays on the desktop for its separate configuration and layer integrity checks. No cache eviction or archive reload is attempted. **RC1 has no Premiere Lock implementation.** It runs only with Docker networking disabled, bound to namespace-local loopback and no published port. The owner helper enters that network namespace solely for the health probe. No Wrapped route is opened. Stop the clone and recheck schema 004, original event and catalog evidence, saved editions, SQLite and the archive. Never downgrade a migrated file.
7. Only the newly labeled containers are removed. No bridge is created. Retain the backup and stopped data copies. Require a final success line and unchanged existing services before accepting. A failed stage or interruption is not acceptance. Preserve its workspace, check for residual rehearsal resources by exact session label and review the reported stage before retrying. Do not restart or recycle a live container as a recovery shortcut.

Local synthetic evidence includes native AMD64 builds of both exact revisions running on separate generated controls with loopback-only networking, the SQL migrations, committed WAL recovery, archive extraction, tamper rejection, missing sidecars, stale-copy rejection and simulated Docker isolation and cleanup. Local Linux namespace probes also passed with a synthetic loopback server. Owner evidence for Pi #1 covers backup, upgrade and rollback.

## Phase 6.10 combined-history STAGING validation

**Desktop accepted on owner evidence.** The combined restore, identical replay and verification passed. The first transfer stopped at 40% with original PROD and STAGING unchanged. The owner reported 2162 MiB available RAM, 1203 pages out and one in, 1.5286 MiB/s rolling logical swap-out, 8.93% SSD busy, 1.28% iowait, 38.946 °C and no corroborating pressure intervals. This met the old burst limit without establishing harmful memory pressure. Pi acceptance remains open.

**Resume only the transfer and isolated validation.** Run in a private desktop terminal.

```bash
python3 -I -S -B ops/koito-desktop-test/stage_combined.py --resume-transfer
```

- The resume command requires the retained desktop snapshot, migration and comparison receipts, overlap ledger, credential-stripped database and matching checksums. It rechecks SQLite and Hybrid evidence. It has no snapshot, migration, combination, restore or replay fallback. Enter `STAGE COPY` and authenticate privately. A missing or mismatched copy stops the run.
- Leave the interrupted workspace untouched. Transfer from byte zero into a fresh private SSD directory. The receiver requests one 256 KiB block at a time at up to 2 MiB/s. It syncs every MiB and requires the exact length, end of stream, SHA-256 during receipt and a matching full SSD readback before renaming the partial file. Require another complete host sample before boot.
- Only during receipt and readback, an isolated burst or high rolling swap-out with no corroborating interval pauses block requests. Keep monitoring all services and hard limits. Resume at 1 MiB/s after three quiet samples spanning at least six seconds. Quiet requires less than 0.25 MiB/s out and no corroborating signals. Increase by 0.25 MiB/s per three further quiet intervals up to 2 MiB/s. Stop for three consecutive active swap-out intervals during a pause, corroborated pressure, a pause reaching 30 seconds or a fifth pause request. The transfer deadline allows five minutes plus one second per MiB. The usual entry, startup and validation guards remain in effect.
- Synthetic replay used generated preceding intervals to reproduce the reported rolling mean. Local pipe and frozen AMD64 tests covered transfer and verification. They provide no physical Pi acceptance.

**Original preparation procedure.** Already completed. Use the desktop checkout and a private terminal. The helper builds offline from `2e0761fe1894f2a99e48ec0629f97bd5e48c2bb9`, tree `0c9bbf4652669a7ebee0b87f244ccbbd1c571316`. The portable implementation is unchanged from the accepted corroborated comparison. The only Pi image eligible is the cached `ghcr.io/jason-roesgen/koito-test@sha256:fbe2ecfc4035f47f2029d7fe55064f8a4ba1d7ff17443737aab0b3e1e355bc3b`. This is a separate rehearsal. Neither STAGING-only data nor historical mounts are inputs to the combined database.

```bash
bash ops/koito-desktop-test/run.sh staging
```

1. Enter the private recovery **directory** containing `recovery.json` at the hidden prompt. Keep the prior reconciliation workspace available. The launcher checks the bundle, canonical manifest and file identities, account, deferrals, committed evidence and v4 digest against the accepted comparison receipt. Leave the original archive, ingestion workspace and encrypted backup alone.
2. Confirm `OWNER ONLY` for one read-only-source, WAL-aware snapshot over SSH. Enter SSH and sudo passwords only in the terminal. The launcher uses a new private workspace under `~/.koito-jr-staging-610`, preserves the previous baseline, requires matching PROD image and schema and checks the previous owner and listen rows against the fresh snapshot. Image, ownership, schema or event drift halts preparation. New scrobbles in this snapshot become part of the rehearsal. Subsequent scrobbles continue on PROD. Never copy a rehearsal database over live data.
3. Migration 020 runs on a separate desktop copy. The fresh control retains original credentials privately. Only its working derivative has the login replaced with a non-authenticating account, copied sessions and API keys removed and freed pages excluded by SQLite `VACUUM INTO`. Check unchanged account ID, role, events, releases, credits, metadata and opaque saved editions. Verify v4 re-export against the committed Spotify snapshot. Review the structural overlap signal. Conflicting identities or an already imported stream stop this fresh-restore path.
4. Type `COMBINE` to preserve independently keyed candidates in this disposable copy and record the uncertain pairs in a private desktop ledger. Use offline `ReconcileSpotify=true` for transactional preview, apply and exact replay. Ordinary HTTP restore cannot select this policy. Verify the destination rows and incoming portable identities, catalog graph, source evidence, timestamp precision, offline evidence, measured playback and no replay additions. Compare Hybrid by source using measured milliseconds including zero, otherwise positive catalog seconds converted to milliseconds. Missing evidence stays uncovered. No listening values are printed.
5. Type `STAGE COPY` for the second SSH session or press Enter to stop with the verified desktop result. Only the credential-stripped database travels to a new private `/srv/koito-combined-*` directory. The receiver checks the rollback receipt, cached config and immutable digest, PROD image, existing services and storage isolation before authorizing a paced transfer. Require declared size, SHA-256 on reception and SSD readback. The desktop reserve is 10 GiB plus working space. The Pi allows at most 4 GiB per database, reserves 4 GiB plus working space, and retains the Phase 6.9 safeguards with the transfer-only pause policy above.
6. Start one unprivileged candidate with no published ports, Docker network disabled, two CPUs, 1 GiB memory, no swap or restart. The login gate and December 31 midnight Europe/Berlin Premiere Lock are mandatory before startup. Spotify execution, metadata, artwork, soundtrack, import scanning and relay stay disabled. Require the lock window, namespace-local health and lock metadata plus anonymous denial. Never open a Wrapped report. Stop and remove only the disposable container. Verify schema, integrity, foreign keys and matching logical digests of events, catalog, source evidence, editions and Hybrid aggregates. Recheck original service health and lifecycle. Require successful exit and `PASS · combined copy verified and stopped. No service switched.`

**Resumption and limits.** Use the transfer-only command above for the verified desktop result. It does not silently refresh the snapshot or replay the large restore after a Pi guard stop. Preserve the isolated, stopped data and private receipts. Treat these copies as sensitive plaintext. The local synthetic test used a generated stream, a newer synthetic listen, tagged destination, saved edition and real frozen AMD64 binary. Local pipes and fixtures replaced the Pi and the owner recovery envelope. Physical validation and real overlap disposition remain open. No UI, cutover, positive external integration test or production concurrency claim follows from this rehearsal.

### Later work requiring separate approval

**Actual STAGING replacement.** First identify the managing service, its original deployment files, secret sources and auto-updaters. Obtain a fresh backup at a controlled writer boundary and independently verify restoration. Only then consider an approved switch at loopback 4111. The rehearsal never uses this port for its clones. Never replace the old database in place.

**Production continuity.** A cutover needs a fresh verified snapshot at a controlled writer boundary or explicit reconciliation of all later writes. Recheck owner scope, overlap disposition, account credentials, launch settings and recovery. Preserve independently supported events and the separate Spotify recovery bundle. Never promote the credential-stripped rehearsal database. Preserve the distinction between ordinary HTTP and corroborated offline matching.

### Later validation and cutover rollback

- Before first candidate startup set `KOITO_WRAPPED_PREMIERE_LOCK=true`, `KOITO_WRAPPED_PREMIERE_TZ=Europe/Berlin`, `KOITO_WRAPPED_PREMIERE_AT=12-31T00:00`, `KOITO_EXPERIMENTAL_SPOTIFY_IMPORT=false`, `KOITO_LOGIN_GATE=true` and `KOITO_SKIP_IMPORT=true`. Inspect the effective settings privately before starting. Confirm disabled execution (403), locked metadata and spoiler-free 423 before scheduled unlock. If already unlocked, stop personal validation without requesting any report. Never alter host time.
- Set `KOITO_ENABLE_LBZ_RELAY=false`, `KOITO_NAVIDROME_METADATA=false` and `KOITO_WRAPPED_SOUNDTRACK=false`. Remove inherited relay, Subsonic, Last.fm and external credentials and file references from the clone. Disable MusicBrainz, Deezer, Cover Art Archive and import artwork. Block outgoing service access. Metadata and soundtrack additionally require configured Subsonic URL and params. Verify disabled behavior here. Any positive integration test needs a separate synthetic server and credentials.
- Require applied migration 020, integrity and foreign keys, unchanged original event identities, source and provenance, preferences, owner and saved Wrapped editions. Compare saved payloads privately and exercise archive rendering only with synthetic editions. Verify v4 digests, exact event sets, repeated plays, timestamp precision, offline evidence, known catalog lengths, credit and release links and zero replay additions. Preserve alternate versions and unknown sources. Reconcile all-source and per-source aggregates without displaying values.
- Use explicit Hybrid for the comparison. Verify measured playback including zero takes priority, with positive catalog length only when measurement is absent. Check chart ordering, credit splits, rankings, certification thresholds and milestone progress with synthetic expectations. Keep catalog-based time formulas separate from Hybrid. Report only pass/fail for private comparisons.
- Test one synthetic ListenBrainz submission and an exact retry on a separate disposable clone with a new isolated key and explicit loopback endpoint. Require one new identity, correct source attribution, and no outbound relay or production endpoint. Do not connect real scrobblers. Discard synthetic results from any transferable copy.
- On failure stop the replacement only, isolate its complete data tree with sidecars and preserve post-upgrade writes. Verify the old image, settings and untouched pre-upgrade data or restore the sealed backup to an empty matched location. Recheck mount separation, ownership, permissions and port exclusivity before starting the prior STAGING service. Never open a migrated database with an older binary. Verify readiness, authentication, baseline event and edition equality, SQLite, normal STAGING routing and unchanged PROD health. Reconcile any later STAGING writes separately.
- A rehearsal has no write-back path to PROD. PROD continues to advance after every snapshot. Any eventual cutover requires separate authorization, a tested buffer or catch-up path, a final writer boundary, a fresh verified backup and replay of queued submissions exactly once. Reconcile all intervening events by identity, not timestamps alone. Invalidate stale previews. Without demonstrated continuity, leave PROD in place.
