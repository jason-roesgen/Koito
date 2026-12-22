---
title: Importing Data
description: How to import your existing listening history from other services into Koito.
---

Koito currently supports the following sources to import data from:

- Spotify
- Maloja
- LastFM (using https://lastfm.ghan.nl/export/)
- ListenBrainz

:::note
ListenBrainz and LastFM imports can take a long time for large imports due to MusicBrainz requests being throttled at one per second. If you want these imports to go faster, you can [disable MusicBrainz](/reference/configuration/#koito_disable_musicbrainz) in the config while running the importer.
However, this means that artist aliases will not be automatically fetched for imported artists.
You can also use [your own MusicBrainz mirror](https://musicbrainz.org/doc/MusicBrainz_Server/Setup) and [disable MusicBrainz rate limiting](/reference/configuration/#koito_musicbrainz_url) in the config if you want imports to be faster.
:::

## Koito JR portable listening history

Sign in on the source server and open **Settings → Export → Download portable history v3**. On the target server, sign in to the destination account, choose the `.ndjson` file, select **Preview restore**, then confirm **Restore to** the displayed account. A successful restore preserves event identity, sources, measured durations and any recorded fractional timestamps. Repeat restores of current files recognize existing events. V3 restore also accepts compatible v2 files. Older v2 files can report ambiguous replays when the file has no identity evidence. A confirmation is single-use and covers only the previewed file. Conflicts and interrupted uploads leave the destination unchanged.

For a large restore, pause the sender during a maintenance window if possible. Preview and restore can temporarily block scrobbles. Requests that hit SQLite writer contention return a retryable 503. Verify how the sender handles failed scrobbles before resuming.

Legacy v1 downloads and startup imports remain available for older Koito versions. Use a consistent SQLite backup to restore a complete installation, including users, archives and configuration. Allow temporary disk space for large v2 transfers and verify the [backup-based rollback procedure](/guides/installation/#upgrade-to-a-build-with-listening-sources) before upgrading a server.

## Spotify

Koito JR can preview Spotify Extended Streaming History from **Settings → Listening Sources → Preview Spotify history**. Create or select a local account scope, use it for exports from the same Spotify account, and select one or more JSON files to compare completed, minimum-duration, or positive-duration play policies and review possible duplicates and catalog matches. The preview uploads one audio JSON file at a time. One temporary draft can hold up to 128 files, 16 MiB per file, 2 GiB in aggregate and 1.2 million observations. Keep extracted video JSON separate. Settings saves a review plan. You can resolve or exclude groups and confirm the plan, but confirmed plans do not create listens or catalog entries during this checkpoint. The existing startup workflow below still uses the legacy import policy.


To get your data from Spotify, you first need to request your extended streaming history from [the Spotify privacy page](https://www.spotify.com/us/account/privacy/).
The export could take up to 30 days, according to Spotify. Then, all you have to do is put the `.json` files from your data export into the `import` folder in your config directory, and restart Koito. The data import will then start automatically.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `Streaming_History_Audio` in the file name.

![The Spotify data export page](../../../assets/spotify_export.png)

## Maloja

You can download your data from Maloja by clicking the `Export` button under Download Data on the `/admin_overview` page of your Maloja instance.
Then, put the resuling `.json` file into the `import` folder in your config directory, and restart Koito. The data import will then start automatically.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `maloja` in the file name.

:::note
Maloja may have missing or inconsistent track duration information, which means that the 'Hours Listened' statistic may be incorrect after a Maloja import. However, track durations will be filled in as you submit listens using the API.
:::

## LastFM

First, create an export file using [this tool from ghan.nl](https://lastfm.ghan.nl/export/) in JSON format. Then, place the resulting file into the `import` folder in your config directory.
Once you restart Koito, it will automatically detect the file as a Last FM import, and begin adding your listen activity immediately.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `recenttracks` in the file name.

:::note
LastFM exports do not include track duration information, which means that the 'Hours Listened' statistic may be incorrect after importing.
However, track durations will be filled in as you submit listens using the API.
:::

## ListenBrainz

Create a ListenBrainz export file using [the export tool on the ListenBrainz website](https://listenbrainz.org/settings/export/). Then, place the resulting `.zip` file into the `import`
folder in your config directory. Once you restart Koito, your ListenBrainz activity will immediately start being imported.

Koito relies on file names to find files to import. If the files aren't being imported automatically, make sure they contain `listenbrainz` in the file name.
