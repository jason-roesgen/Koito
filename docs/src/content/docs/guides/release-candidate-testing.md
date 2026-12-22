---
title: Koito JR release candidate testing
description: Reproduce the disposable Navidrome, Wrapped, and Raspberry Pi checks for Koito JR v0.5.0.
---

The [Listening Sources release-validation guide](/guides/listening-sources-release-validation/) covers the later migration-020 candidate and isolated Pi TEST. The evidence and versioned example below describe the v0.5.0 release candidate.

## Desktop integration results

Native Linux AMD64 builds of Koito JR at `b5b4138` and Navidrome **0.64.2 (`10114574`)** ran on loopback with separate temporary directories. Navidrome scanned 251 generated FLAC files. The harness used paginated `search3` and authenticated `getAlbum` and `getSong`. The vendor binary was verified against the checksum published for that release. [Navidrome v0.64.2](https://github.com/navidrome/navidrome/releases/tag/v0.64.2) · [Navidrome API](https://navidrome.org/docs/developers/subsonic-api/)

| Fixture | Observed API behavior |
| --- | --- |
| Multiple genres and moods | `genres` contained Jazz and Soul as name objects. `moods` contained Warm and Reflective as strings. |
| BPM and dates | The track returned `bpm: 123`. The album returned the release and original-release dates as year, month and day objects. Both album tracks carried the same dates. |
| Recording IDs and editions | Navidrome returned ISRC, recording and release MusicBrainz IDs, distinct Navidrome album IDs, a two-song studio tracklist, an album release type and the tagged live edition version. |
| Artist identifiers | Song credits returned Navidrome artist IDs and names. The tagged MusicBrainz artist ID appeared in `getArtist`, but the paginated `search3` credits omitted it. Koito’s current sync uses `search3` and reported zero artist MBID coverage for this fixture. |
| Missing tags | The sparse song returned empty genre, mood and ISRC arrays, zero BPM and an empty recording MusicBrainz ID. These are absent track values. The server exposed the same fields on the tagged song. |
| Ambiguity and pagination | The second page held the 251st unique recording. Koito matched the studio, encore and live recordings, refused both ambiguous duplicates and reported 246 unrelated tracks as unmatched. |

The preview left persisted metadata untouched. Apply saved the reviewed snapshot and rejected using the same preview twice. A repeated synchronization retained the same catalog links and metadata. After changing a generated file’s BPM from 123 to 131 and rescanning, the next synchronization updated it without changing recorded listens.

Authenticated soundtrack requests returned decodable MP3 for the intended recordings. Guest, API-key and cross-site requests were denied. Missing or ambiguous recordings returned 404. Headless Chromium verified click-to-play, pause and resume, volume, mute, same-track continuity, transitions to another track, unavailable-track recovery and release of the media element when navigating away. The fixture’s Navidrome play counts, last-played timestamps and now-playing list stayed unchanged. The full Koito listen rows matched before and after playback. This run used the configured MP3 transcoder. Seeking on other transcoding setups remains unverified.

## Desktop workload

The larger run used an AMD Ryzen 7 5800X, 32 GiB RAM, Linux AMD64 and Go 1.27.4. An actual Navidrome instance scanned 9,000 generated FLAC files across 900 editions. Koito had 260,000 synthetic SQLite listens over 2022–2024 with varied catalog durations, a skew toward popular tracks and intentional metadata gaps. The generated audio was short and did not determine the benchmark's Koito listening durations.

Times include loopback HTTP, server computation and reading the response. The first request for each operation ran in a fresh Koito process after initialization. The OS filesystem cache was left warm. Warm figures are medians of three repeats. RSS reports Koito’s process memory through Linux `/proc`. The figures exclude browser and Navidrome memory.

| Operation | First | Warm |
| --- | ---: | ---: |
| 2024 Wrapped including Album Score rankings | 1.320 s | 1.103 s |
| All-time Musical Profile with genre drill-down | 0.749 s | 0.755 s |
| One album’s score and breakdown | 0.041 s | 0.040 s |
| Hall of Fame songs | 0.028 s | 0.027 s |
| A month of listening-time certification history | 0.205 s | 0.199 s |
| Save a 2024 archive | 1.339 s | 1.273 s |
| Read the saved archive | 0.031 s | 0.025 s |

Metadata preview and Apply took 0.870 s and 0.489 s on the first run, and 0.894 s and 0.156 s on repeat. All 9,000 tracks matched. A saved archive used about 660 KiB compressed. Four overlapping requests (two Wrapped reports, Musical Profile and Hall of Fame) finished in 1.224 s wall time. Koito’s peak RSS was 140.8 MiB for that burst, compared with 48–52 MiB while idle. These runs do not establish capacity, tail latency, export ZIP performance, or expected timings on a Raspberry Pi 4.

## Reproduce on a Linux desktop

From the repository root, use local Koito and Navidrome binaries. The browser check also needs matching Chromium and ChromeDriver and a production frontend build under `client/build/client`. Audio generation uses `ffmpeg` and `metaflac`.

```sh
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/test_navidrome_integration.py \
  /path/to/navidrome /path/to/koito --browser

PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/benchmark_wrapped.py \
  /path/to/koito --navidrome /path/to/navidrome
```

With Docker access, the integration script can use local image references in place of binaries. `--browser` remains optional. The script selects the local Unix socket, resolves the images to local IDs and uses a fresh temporary directory for each service’s data and the generated library. It gives its test containers unique names, binds both servers to loopback on separate free ports and removes its containers when finished. [Integration script](https://github.com/jason-roesgen/Koito/blob/main/.github/scripts/test_navidrome_integration.py)

## v0.5.0 RC1 release candidate sequence

1. Open the PR against the fork's `main` and require the native ARM64 build and smoke workflow and the rest of candidate CI to pass. After review and merge, identify the exact merged source and create the RC Git tag at that `main` commit.
2. Dispatch the manual ARM64 publishing workflow on that commit with the version `v0.5.0-rc.1`. The workflow builds and smoke-tests the exact candidate again before pushing. Confirm the source commit and immutable `jr-v0.5.0-rc.1` image digest in the release evidence.
3. Pull the RC by digest for the isolated Pi 4 rehearsal below. Successful Pi validation is mandatory before the final `v0.5.0` production release. A code change after validation requires a new RC and another validation run.

## Isolated Raspberry Pi 4 rehearsal

1. Confirm the Pi runs a 64-bit OS (`uname -m` returns `aarch64`) and has sufficient free memory and disk. Record the service state before testing. Pull the reviewed ARM64 RC by its recorded digest and keep it separate from the production Compose configuration. Check its platform, image ID and `org.opencontainers.image.revision` with `docker image inspect`. Use an official pinned Navidrome image already loaded locally. The test script never pulls images.
2. Run the 251-file integration fixture below. It needs Python 3, `ffmpeg` and `metaflac`. Set the image variables to the reviewed local image references. If Docker requires sudo, run `sudo -v` in your terminal and add `--sudo` to the command. The harness uses Linux host networking so the two apps can reach each other on loopback. It creates no Compose project and mounts only its own temporary data and music directories.

   ```sh
   PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/test_navidrome_integration.py \
     --docker "$navidrome_test_image" "$koito_candidate_image"
   ```

3. Record the results and confirm the production service state matches the initial check. Use a separate Pi or an agreed quiet window for the 9,000-file benchmark. Record the Pi model, RAM, storage, first and warm latency, RSS and any HTTP failures. Compare the measurements with the desktop baseline before choosing release limits.

The Docker procedure is prepared. Daemon permissions blocked its execution on the test desktop. Use the [backup-based rollback procedure](/guides/installation/#upgrade-from-koito-jr-v040-to-v050) for an eventual production upgrade.
