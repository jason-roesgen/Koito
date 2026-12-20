# Local synthetic listening history

Set `VITE_KOITO_DEMO=true` in `client/.env.local`, then run `corepack yarn dev`
from `client/`. Refresh the browser after switching modes. Set the flag to
`false` and restart Vite to return to the local backend data.

The Vite development middleware generates 451 calendar days of fictional
listens, with varied play counts, gaps, timestamps, and track durations.
Statistics, rankings, activity, detail pages, search, and rewind all derive
from the same in-memory history. Artwork is generated locally as SVG data URLs.
The date window is anchored when Vite starts and moves forward on restart.

A banner labels the demo. Most API mutations are rejected. Wrapped archives and the Listening Sources manager simulate changes in Vite memory. Demo requests never reach the Go backend. No database or production instance is accessed.
The middleware only runs during Vite development; production builds do not
serve these fixtures. This is a read-only UI fixture, not a backend analytics
correctness test. Date grouping follows the development server's timezone.

## Wrapped Studio demo

Open `/wrapped/studio` for a fictional legacy archive and a personal Navidrome + Spotify archive. Generate a new personal preview using a source combination and choose how to count listening time. Use Spotify with Measured, Navidrome with Measured, or both with Hybrid to compare evidence and fallback. Change the controls while the preview is open to see the original scope and cutoff stay fixed. Save the preview to open a separate edition for the same year. The playground, chapter presentation, synthetic soundtrack, PNG exports and archive navigation use those same fixtures. Saved and staged demo editions reset when Vite restarts.

## Dashboard analytics demo

Use **Analytics source** above the dashboard. The personal overview partitions the fictional listens into Navidrome, Spotify and unclassified events. Try a combination, change the overview period, and navigate away or refresh to check that the choice persists. Use **Save as default** to change the preference for future tabs. Demo preferences have their own browser namespace. Other dashboard cards and pages continue to use instance-wide data. The separate Settings manager uses its own synthetic classification fixtures.

In the personal dashboard overview, switch **Listening duration** between Estimated, Measured and Hybrid. Spotify's fictional events include zero, shorter and over-catalog playback, and Navidrome and unclassified events have no measured values. Try Navidrome in Measured mode for unavailable evidence, and combine sources in Hybrid for the measured and catalog fallback contributions. Each mode uses the same recorded events. Save a duration default independently of the source default.

## Listening Sources demo

Open **Settings → Listening Sources**. Review Navidrome, Spotify and Unknown totals. The fixture includes an empty client label, a long label and one client shared by multiple sources. Try a client-group preview, cancel it, confirm a new preview, then correct the group back to Unknown. Try **All unclassified** and the fictional ListenBrainz connection. Restart Vite to reset these simulations.

Run `corepack yarn test:sources` from `client/` to check the simulated API behavior.

Portable listening-history v2, v3 and v4 downloads, previews and restore confirmations are disabled in synthetic demo mode. Requests are handled by the demo server so they cannot reach a real local Koito instance.

**Spotify preview.** Open **Settings → Listening Sources → Preview Spotify history** to analyze three fictional files covering 2019–2026. Try the two fictional account scopes, overlapping files, each eligibility policy and canceling a preview. Demo requests accept only fictional scopes and file selections. The demo exercises cancellation, reopened selected-track review, two-step confirmation and abandonment. Select the recent fictional file, then open Timestamp samples on an Offline Signals group to compare exported and offline times or see a malformed timestamp warning. The second fictional Spotify account simulates a stale approved plan. For execution, use the first fictional account, resolve and confirm the plan, and select Complete, Interrupt and resume, or Require renewed review before starting. The demo keeps fictional jobs in memory until Vite restarts and never executes a real import. Staged upload and draft cleanup have separate disposable HTTP coverage.

To repeat the browser keyboard regression while the demo runs locally, use Chromium and ChromeDriver and run `python3 .github/scripts/test_spotify_preview_keyboard.py http://127.0.0.1:5202/ --review` from the repository root. Use `--execution` to check interruption and resume.
