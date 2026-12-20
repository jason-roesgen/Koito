---
title: Installation
description: Guide on how to install Koito to start tracking your listening history.
---

## Docker

By far the easiest way to get up and running with Koito is using docker. Here is an example Docker Compose file to get you up and running in minutes:

```yaml title="compose.yaml"
services:
  koito:
    image: ghcr.io/jason-roesgen/koito@sha256:<published-arm64-digest>
    container_name: koito
    ports:
      - "127.0.0.1:4110:4110"
    volumes:
      - ./koito:/etc/koito
    restart: unless-stopped
```

Replace the digest placeholder with the published ARM64 digest from the Koito JR release. The example binds to localhost. For browser access from another machine, use an HTTPS reverse proxy or an SSH tunnel. When using a reverse proxy, preserve the public `Host` header and configure the proxy to add `Secure` to the `koito_session` cookie.

### First login

Koito JR stores its SQLite database in the mounted `/etc/koito` directory. To choose your initial password, set `KOITO_DEFAULT_PASSWORD` or `KOITO_DEFAULT_PASSWORD_FILE` before the first startup. The password must have at least 8 characters and fit in 72 bytes.

If you leave the initial password unset, Koito creates an account with a random password. Once the container is ready, generate a login password with:

```sh
docker compose exec koito ./app reset-password
```

Use the username shown by the command. The default username is `admin`. Keep the password shown in the terminal private. On an existing installation the command changes the admin password and revokes its sessions.

### Privacy and shared instances

:::caution
Koito JR analytics are instance-wide. Wrapped, Musical Profile, rankings, certifications and other statistics combine every listen stored in the instance, whichever account recorded it.

`KOITO_LOGIN_GATE` defaults to `false`. While it is disabled, anyone who can reach the instance can view these statistics, including the live Wrapped report at `/wrapped`. Set `KOITO_LOGIN_GATE=true` before exposing Koito beyond a trusted network.

Saved Wrapped editions belong to the account that created them, and other accounts cannot open them. Ownership does not isolate the listening history inside an edition. Each edition captures the same instance-wide history as the live report.

Do not host listeners who expect their analytics to stay private from each other on one instance. Give each listener a separate Koito container and database.
:::

### Upgrade from Koito JR v0.2.0

Keep your existing data mount. Before upgrading, back up the stopped service's full data directory and keep the previous image digest. Existing credentials and ListenBrainz keys carry over. If you used the old default password, change it in Account settings. Set `KOITO_LOGIN_GATE=true` if your listening history should require authentication.

You can find a full list of configuration options in the [configuration reference](/reference/configuration).

### Upgrade from Koito JR v0.4.0 to v0.5.0

Stop the Koito service before copying its complete mounted `/etc/koito` directory. Keep the Compose configuration, environment files and previous image digest with the backup. Use a consistent SQLite backup or copy the stopped data directory intact, including any SQLite sidecars. Keep the same mount and environment and point Compose at the verified new digest. The new version applies migrations 003 (Navidrome metadata) and 004 (saved Wrapped editions) on startup.

Check startup, sign in using the existing credentials, verify your listening counts and rankings, and confirm your scrobbler's existing token still works. For rollback, stop Koito, preserve the post-upgrade data directory separately, and restore the full pre-upgrade backup with the original image digest. Listens recorded and editions saved after the backup remain in the newer copy. Reconcile later listens before discarding that copy.

The disposable AMD64 rehearsal upgraded 1,202 synthetic listens from the released v0.4.0 binary to the v0.5.0 development build. It checked catalog relationships, users, password, an existing session, API key, configuration, certifications and rankings. Both versions imported the other's general JSON v1 export. Restoring the backup recovered the pre-upgrade data and login. The older binary also read history from a separate migrated clone in this test. Use backup-based rollback, since that probe does not establish write safety or preservation of newer features under the older binary.

The [release candidate testing guide](/guides/release-candidate-testing/) covers the isolated Pi 4 Docker rehearsal, live Navidrome results and desktop latency measurements.

To reproduce, build the v0.4.0 `cmd/api` binary from `f0fddb5` and the candidate binary from the source under review, then run the following from the repository root. The script creates its own loopback installations and SQLite data.

```sh
PYTHONDONTWRITEBYTECODE=1 python3 .github/scripts/test_wrapped_upgrade.py /path/to/koito-v0.4.0 /path/to/koito-candidate
```

### Upgrade to a build with Listening Sources

For the migration-020 release candidate, use the [Listening Sources release-validation guide](/guides/listening-sources-release-validation/) for the isolated upgrade, binary checks and backup rehearsal.

Keep the previous image digest, Compose configuration and a verified backup of the stopped service's complete data directory. Allow room for a replacement listens table, indexes and the SQLite journal. Migrations 005–012 preserve listens, owners, track references, timestamps and client labels. Migration 008 adds listening-source preferences to API keys and leaves existing keys unconfigured. Migration 009 adds portable identity fields for v2 transfers. Migration 010 persists collision-resistant identities and replay evidence. Migration 011 preserves optional fractional timestamps for portable v3 exports. Migration 012 adds owner-scoped Spotify Preview account settings. Rehearse startup, login, scrobbling and SQLite integrity on a disposable copy before upgrading a live instance.

Use backup-based rollback only.

1. Stop the upgraded service and retain its complete data directory, SQLite sidecars and post-upgrade events.
2. Restore the verified pre-upgrade backup into a separate compatible directory or volume.
3. Configure the previous image digest and inspect the effective Compose configuration to verify its data mount points at the restored copy. Keep the upgraded directory out of that configuration.
4. Start the previous image and verify login, scrobbling, event counts, and SQLite integrity and foreign keys. Retain the upgraded copy for later reconciliation.

Do not point an older image at a database upgraded to schema 005 or later. In a disposable test, v0.4.0 started, inserted duplicate events and deleted multiple events via a single legacy delete. A successful health check cannot detect that incompatibility. An older image already shipped cannot be guarded by new startup code.

Use a consistent SQLite backup for lossless recovery. Portable history JSON v1 omits immutable event identity, classification provenance, replay namespace and measured milliseconds. Updated v1 tooling reports those losses and refuses known ambiguous restores. Portable history v3 preserves the signed-in listener’s event data, including any fractional timestamp precision. The v3 reader accepts compatible v2 files. Older v2 endpoints cannot export recorded fractional precision. Use the full SQLite backup for accounts, settings, artwork and archives.

### Manage listening sources

Sign in and open **Settings → Listening Sources**. Choose **All unclassified** or select specific client groups, choose the destination, and review the preview before confirming. To correct a group, select it with its current source and choose another source or Unknown. A stale preview requires a fresh review.

To attribute future Navidrome scrobbles, find the API key you gave Navidrome under **ListenBrainz connections**, select **Navidrome**, and save. A key can be returned to **Unconfigured**. Existing history can be assigned through the preview separately. Spotify remains a historical classification. The global dashboard and rankings continue to use all recorded history.

## Build from source

If you don't want to use docker, you can also build the application from source.

**Note that no support is provided when running Koito built from source.**

First, you need to install dependencies. Koito relies on `make`, `yarn` for building the client, and `libvips-dev` to process images.

```sh
sudo apt install libvips-dev make npm
sudo npm install --global yarn
```

If you aren't installing on an Ubuntu or Debian based system, you can easily find ways to install make, npm, and yarn by googling, and you can find other ways to install `libvips-dev` on the [libvips wiki](https://github.com/libvips/libvips/wiki/).

Then, clone the repository and execute the build command using the included Makefile:

```sh
git clone https://github.com/jason-roesgen/Koito && cd Koito
make build
```

When the build is finished, you can run the executable at the root of the directory.

```sh
./koito
```

Then, navigate your browser to `localhost:4110` to enter your Koito instance.
Run `./koito reset-password` with the same configuration directory if you omitted the initial password.
