# YouTube convergence investigation

Refs #138. This records the investigation and native URL adapter. It does not claim
account/Premium parity. No settings conversion is performed.

## Compared baseline

EchoLocal `96287944a3e5b7f3b867998e5baff5f8bc469c45`, with the effective
libcountertop replacement pinned to `f1fc5300d93c`. Tests against that module
pin must not be confused with tests against a library checkout's merge commit.

The native app wiring in `internal/feature/gui/youtube.go` is unchanged from
the compared upstream main `eef87e347fd2ff432865340de89135aa37576415`.
The native library app, resolver/player and account schema are unchanged from
the compared upstream library main `c3e5d509b85ac35a43e0ec06be6fb9a923ef494a`.

## Paths and contracts

- Native touchscreen app: `youtubeapp.App` owns its browsing feeds, selected
  account and `youtube.Player`. Its resolver opens adaptive audio/video or live
  HLS, with the shared playout output and native player page. It supports
  browsing, search, Shorts and an app-owned upcoming queue.
- Existing Video URL interfaces: authenticated `/api/v1/video/`, the web Video
  page, Home Assistant Video entity and Node video action all reach
  `localvideo.Receiver`, its host-owned playlist, and the shared URL router.
  Speaker YouTube requests also reach that receiver, without changing ordinary
  audio or announcement handling.
- The router currently selects `webreceiver.YouTube` for recognized YouTube
  links. That adapter uses the IFrame player, official watch-page fallback and
  signed-in TV website, with the native decoder/output bridge.
- URL recognition is deliberately broader than a native app search box:
  watch, short-share, Music, Shorts, live, podcast and bounded owned redirects,
  including offsets. Playlist-only links are rejected; an ordered URL array
  is a separate host-owned queue. These contracts must survive convergence.
- `youtube.Player` is not a drop-in `localvideo.Player`: its source-oriented
  controls, asynchronous error delivery, app-owned queue and output lifetime
  need an adapter for the existing URL-free status/playlist contract.
  Native fullscreen controls and remote controls must address the same source.
- Fork status includes output position, dimensions, frames, seekability,
  queue bounds, natural completion and sanitized errors. The browser route
  additionally has startup/progress watchdogs. A page/player saying "playing"
  is not proof of decoding, audible output or progressing frames.

## Accounts are not interchangeable

The native app persists `schema.YouTubeAccounts` and uses first-party device
activation with locally stored OAuth refresh credentials. The fork's Connected
services page and `/api/v1/youtube/` instead manage a browser-profile TV
connection, including a bounded status check and confirmed local sign-out.
Neither store may be silently overwritten, deleted, exported or converted into
the other. A browser session is not an OAuth account.

A particularly important source distinction: `Resolver.watch` uses the
VISIONOS request in `resolve.go`; the selected `Resolver.Account` is consumed
by `report.go` for signed-in playback/watch reporting. Setting an account on
that resolver alone does **not** establish authenticated stream resolution,
Premium entitlement or parity with the signed-in TV website.

Until signed-in behavior is actually compared, retain the browser account
adapter for existing connections. Do not silently downgrade a saved connection
to anonymous playback. No account/settings migration or rollback is needed for
this documentation-only change.

## Observed hardware baseline (2026-12-08)

One Echo Show 8 (2nd generation, Athena), already running the exact EchoLocal
baseline above; no candidate was installed for these checks.

Native app, existing anonymous selection:
- Search returned public results.
- Played public video `4Sdxpry5pp4` from the native search results.
- Composed-screen observations showed different moving video content; player
  elapsed time advanced from 8 to 16 seconds and onward.
- Touch pause was observed as `playing=false, paused=true`; resume returned
  to playing.
- Touch seek moved the elapsed position to 1m16s with the corresponding changed
  picture. The resulting paused state was visible.
- Touch stop returned to the local queue with `playing=false` and no active
  external source.
- Physical audibility was not independently verified.

Existing Speaker URL entry point, same public video:
- `https://www.youtube.com/watch?v=4Sdxpry5pp4` was accepted asynchronously.
- Repeated URL-free video status remained loading with position, duration,
  dimensions and frames all zero.
- It eventually returned the sanitized startup failure:
  "Video playlist stopped: YouTube did not start. The video may be unavailable
  or blocked".
- This proves failure of that attempt, not failure of all browser content,
  identification of its cause, or an account-state diagnosis.
- Playback was explicitly stopped after the test.

At the initial baseline, not yet verified: Music URLs, native URL adaptation,
both paths' failure matrix, signed-in activation/completion and persistence, Premium behavior, local
sign-out, a service restart, the second device, authenticated API/HA end-to-end
controls and a changed candidate's hardware regression. No screenshots, raw
device logs, activation codes or account data are published here.

## Focused checks actually run

From the EchoLocal module, using its pinned fork dependency:

```sh
go test github.com/ygelfand/libcountertop/pkg/media/youtube \
  github.com/ygelfand/libcountertop/pkg/media/youtubeurl \
  github.com/ygelfand/libcountertop/pkg/media/localvideo
```

All three packages passed. These are unit/contract checks, not hardware,
account or audible-output evidence. No new runtime implementation has been
built or tested.

## Design gate

The owner completed first-party native account activation and separately
authorized controlled candidate installation. The adapter below now makes the
proven native player primary when a native account is selected, while retaining
legacy browser connections without converting their credentials. This is not
merge or issue-closure approval.

## Native URL adapter

Recognized YouTube URLs can now use the same upstream Resolver, Player, Track
and native decoder/output page as the touchscreen app. A small host adapter
preserves the existing local-video contract; it does not reimplement stream
resolution or maintain another account store.

- Individual watch/share/Music/Shorts/live/podcast parsing and offsets still use
  the common URL parser. Host-owned ordered URL queues retain next/previous
  navigation; upstream related-video autoplay is intentionally not enabled for
  these queues.
- Pause/resume, seek, stop, natural EOF and failure are mapped back to the
  existing HTTP, Node and Home Assistant Video/Speaker interfaces.
- Decoder acknowledgements supply frame counts and dimensions; output position,
  not a fabricated wall clock, supplies elapsed time. Startup and non-paused
  video progress have bounded watchdogs and URL-free failure messages.
- Every native load has its own upstream player/context and output admission
  gate. Old opens, seek sources, decoder reports and failures cannot take over a
  replacement load. User stop, replacement and failure do not advance the queue.
- Native URL playback reads the native app's selected account from its existing
  settings section. It neither exports nor copies account credentials into a
  browser profile. Account selection is used with the same upstream semantics:
  signed-in reporting is not authenticated stream/Premium entitlement proof.
- A selected signed-in native app account explicitly selects native URL
  playback. Without that native selection, connected/linking or uncertain
  legacy browser state retains the browser path for the entire load.
  Confirmed disconnected/expired browser state permits native public playback.
  Existing browser credentials remain available if the native account is no
  longer selected; no stored connection is removed.
- There is no automatic browser retry after native failure, and no account
  deletion, sign-out or conversion. The existing browser connection UI/API
  still describes that separate legacy connection, not the native app account.

Rollback requires only the previous application binary: settings formats and
both account stores are unchanged. Sign-out was not exercised because deleting
the owner's newly connected account is not part of this test.

## Signed-in baseline follow-up

The owner completed first-party activation successfully. The native account
selector showed the selected non-anonymous account. The same public test video
started in the native app and advanced beyond one minute with changed picture
content. This confirms usable native playback with that account selected, not
Premium entitlement, private-content access or physical audibility.

## Candidate verification

Runtime source commit `5c2e12bf61d5a1bc51d3730fa2801571c1dc3d97` was built
for Athena/API28 and installed using the official installer without a device
reboot. Installed binary hash matched the built artifact; embedded VCS metadata
reported the exact clean commit.

Passed focused checks:
- Adapter and receiver tests, including malformed/alternate URL forms, offsets,
  controls, real-output telemetry, cancelled opens, stale seek callbacks,
  startup/progress watchdogs, natural EOF versus user stop/failure, host queue
  advancement and native-to-ordinary-audio handoff.
- Existing control/Node, GUI, network-media, feed-video and pinned upstream
  YouTube/parser/local-video package tests.
- Vet for changed adapter/receiver/output paths; GUI/control vet and module
  verification also passed during the implementation.
- No-screen output package check with `board_biscuit`; clean diff checks.

A race-instrumented attempt could not execute: ThreadSanitizer rejected the
host's 39-bit VMA layout (requires 48-bit). Remaining race compilation was
cancelled. This is not a passed race check.

Hardware observations on the changed candidate:
- The existing Speaker URL action started public video `4Sdxpry5pp4` through
  the native backend. Status showed 1280x720, increasing frame counts and output
  time rather than remaining at zero.
- Remote pause reported paused; touch seek reached 76.465s with paused state
  retained. Remote resume advanced to 79.494s and increased frames. Speaker stop
  returned the URL player to idle and cleared its queue.
- A two-item queue started the public tutorial at 130s, reached natural EOF,
  and advanced to `music.youtube.com/watch?v=dQw4w9WgXcQ&t=10`, showing the
  actual song, duration 213s and advancing 720p output. Explicit previous/next
  commands returned the expected queue index and playback.
- An unavailable but syntactically valid video stopped the queue with a safe
  error, did not play its next item, and the Video stop command cleared the
  failure/queue. A malformed video ID was rejected during validation.
- Ordinary speaker audio replaced native URL playback: video became idle and a
  matching ordinary-audio receipt completed with nonzero output frames.
- Direct MP4 playback remained functional with the MDN CC0 flower fixture:
  960x540, duration 5.056s and progressing frames/time. A separate Google sample
  returned HTTP 403 and was not counted as a decoder regression or success.
- The selected native account remained present after application replacement/
  restart. No sign-out, credential conversion or account/settings migration was
  performed. Volumes and mute states were unchanged; test playback ended idle.

Limits: physical audibility still requires owner confirmation; authenticated
HTTP and Home Assistant network transport were not independently exercised
against the hardware (their common receiver/handler contracts were tested).
Premium/private/age-restricted content, live-stream runtime behavior, owner
sign-out and a second device remain unverified. Legacy browser retention is
contract-tested, not a new successful signed-in browser playback claim.

The final documentation-only update does not alter runtime sources. Final
acceptance/merge remains the owner's decision.
