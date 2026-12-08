# Native YouTube convergence

Refs #138. YouTube URL playback now uses the upstream native resolver/player.
This replaces the fork-only browser path rather than keeping two account and
playback systems alive.

## Retained contracts

- The touchscreen YouTube app retains browsing, search, accounts and its queue.
- Video/Speaker URL actions, authenticated Video API, Home Assistant and Node
  retain URL parsing, offsets, ordered queues, pause/resume, seek, stop,
  next/previous, safe failures and URL-free output telemetry.
- A host adapter maps the native source-oriented player to that URL/playlist
  contract. It does not duplicate stream resolution, account activation or
  source decoding. Queue advancement occurs only on natural EOF.
- Native decoder progress drives frame counters and watchdogs. Direct video,
  configured SMB, ordinary audio and generic Cast retain their own paths.

## Removed duplicate implementation

- Dedicated YouTube webreceiver, IFrame/watch/TV scripts, browser account
  activation/status/sign-out implementation and browser-specific watchdog.
- YouTube Connected services cards on device and web, activation QR component,
  legacy browser-account API registration and obsolete tests/translations.
- Native-versus-browser route selection and browser forwarding in the adapter.

Accounts are managed only through **YouTube app → Accounts**, using the existing
native settings section. Existing Chromium data is not read, migrated, cleared
or used by URL playback. Removing the duplicate API is intentional; clients
must no longer use `/api/v1/youtube/` for account management. The existing
`/api/v1/video/` playback API is unchanged. No hidden compatibility backend or
automatic browser retry remains. Browser-only users must add their account
again in the native app; the browser connection does not authorize native playback.

## Account and support limits

Native account selection is used with the same upstream semantics as the app.
The resolver uses VISIONOS stream resolution; its Account callback is used for
watch reporting. Public playback with an account selected does not establish
Premium/authenticated stream parity, private-content or age-restricted access.
Removing the TV browser backend is an explicit product decision, not a claim
that all of its potential capabilities have been reproduced.

## Previous candidate evidence

The earlier candidate `c38a9066` was installed and smoke-tested; its runtime
parent `5c2e12bf` passed native 720p URL playback, pause/seek/resume/stop,
YouTube-to-Music natural queue advancement, next/previous, safe failure without
queue advancement, ordinary-audio handoff and direct MP4 playback on one Athena.
Native account selection survived application replacement. These observations
are historical, not verification of the native-only cleanup.

Focused adapter/receiver/control/GUI/network/parser tests and vet passed for that
candidate. Race tests could not execute on the host's unsupported 39-bit VMA
layout. Physical audibility, Premium/private/age-restricted content, live
runtime, sign-out, independent HA/HTTP wire checks and a second device were not
verified. Cleanup checks passed against the pinned library: adapter, receiver, settings,
frontend compilation, control/Node, GUI, network-media and feed-video tests;
changed-path vet, module verification and board_biscuit playout compilation.
The library passed Cast/native YouTube/parser/localvideo/settings tests and vet,
20 web unit tests, TypeScript/Vite build and Video/SMB Playwright checks.
Fresh hardware checks and the exact installed candidate are reported separately
in the PR; historical results above are not relabeled as cleanup verification.

No merge or issue closure occurs without owner acceptance of the tested commit.


## Review follow-up

The shared native account provider now owns the GUI and URL visitor/session
caches. Anonymous reset invalidates both consumers, and a late pre-reset response
cannot repopulate the stored visitor. URL fetching uses the same bounded timeout
as the native GUI. The URL wrapper forwards native speed capability, checks its
native Track interface invariant, and rejects unrelated-source telemetry.
Picture-less output is checked using actual audio clock progress; pictured
tracks retain frame-based startup/stall bounds even during buffering.

The installed and hardware-tested pair documented above is historical evidence,
not a hardware test of the review follow-up. No follow-up device installation
is implied by automated tests or the library pin change.
