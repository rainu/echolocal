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

## Next implementation gate

Complete the first-party signed-in comparison with the owner's participation,
without collecting credentials or copying session data. Then implement the
smallest source/control/status adapter making proven native playback primary,
while retaining a justified signed-in browser adapter where necessary.
Preserve existing URL parsing, host playlist navigation, Talk handoff, safe
errors and actual output telemetry. Freeze a concrete commit, run focused
regressions, build and test it on the target device before requesting final
acceptance. The owner has authorized controlled test deployment separately;
that is not merge or issue-closure approval.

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

## Candidate verification status

Initial adapter/receiver/output package checks passed, including URL shapes,
controls, output telemetry, safe errors, cancelled loads, stale seek callbacks,
EOF versus user stop/failure, account-route selection and watchdog behavior.
A race-instrumented attempt could not execute: ThreadSanitizer rejected the
host's 39-bit VMA layout (requires 48-bit). The remaining race compilation was
cancelled; this is not a passed race check.

Candidate build, installation, end-to-end remote controls, Music URL playback,
queue transitions and actual decoder progress are still pending. Baseline
device results above must not be represented as candidate validation.
