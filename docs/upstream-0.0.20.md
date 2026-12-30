# EchoLocal 0.0.20 integration

Tracks [rainu/echolocal#150](https://github.com/rainu/echolocal/issues/150).
The application merge is bounded by upstream tag **0.0.20**, commit
`8fb2bbdd69b38f60136b8cda994e14edb763eabd`, starting from fork integration
`bb857fd88ed8e49d59870d6ae7e09363cc5c80dc`.
The matching upstream library is **5f4ce57ef49f**, not upstream main.
The library work starts from the fork integration containing its accepted video-brightness changes.

## Release coverage

| Area | Status and resolution |
| --- | --- |
| Apps and media | Integrated upstream launcher/dock groups, custom dashboards, IPTV/Xtream and Stremio, subtitles, playback and codec updates. Fork Files, SMB, native YouTube convergence, standalone video and legacy decoder paths retained. |
| Cast and output routing | Integrated Cast groups/handoff, Bluetooth output and shared mix engine. Fork native Cast routing, command receipts, transport protections and Talk routing retained. Ducking now follows upstream's linear bus gain/ramp rather than reapplying a device volume curve. |
| Photos and display | Integrated photo details/captions, cache cursor persistence, display/dock and visual fixes. Fork JSON Feed, independent app/wallpaper/saver selection, video autoplay, silent saver, video brightness and overlays retained. |
| Intercom and assistant | Integrated upstream intercom/peer, RTC/STUN and stop-word updates. Fork audio-only RTC, alternate assistant routing, selected-slot HA feedback ownership and interruption handling retained. |
| Localization | Integrated upstream localized date presets and new Traditional Chinese locale. Custom date patterns and all existing fork catalogues remain. New locale: upstream text is translated; additive fork text has explicit **English fallback**, not a claim of full Traditional Chinese coverage. Translation review remains open. |
| Settings and web | Integrated upstream tiers/tabs, launcher/dock editors, timers, sounds, updates and restart UI. Fork owner configuration, microphone test, Files, DAV guidance, SMB, reset/help controls and write-only credentials retained; embedded assets rebuilt from merged sources. |
| Stability and boards | Integrated upstream update/rollback, firewall/startup, microphone, output, logging and Donut support. Fork screen-only code now follows upstream `noscreen` capability tags. |
| Already covered | German localization, custom date patterns, full-width keyboard, native video/audio fallbacks, owner file access, avatar and Talk/Node integrations already existed in the fork and are carried forward rather than replaced. |
| Legacy replacements | Upstream's retired local Tessera implementation follows the release replacement with firmware/custom dashboards. There was no separate fork code delta in the removed legacy clock widget. |
| Exclusions and limits | No post-0.0.20 application or post-5f4ce57 library commits are selected. No intentional release feature omission. English fallback for new-locale fork strings is an explicit review gap. No rollout or device-level claim from automated tests. |

## Application conflict matrix

Every textual conflict from the initial merge is covered below. Upstream is the baseline;
fork behavior is adapted additively, not recovered by choosing the old file wholesale.

| File(s) | Upstream baseline and retained fork behavior |
| --- | --- |
| `Makefile` | New boards, native build orchestration and `noscreen` tags; retain static `nodynamic`, avatar and isolated legacy-decoder staging. |
| `go.mod`, `go.sum` | Release Go/dependency baseline; preserve direct fork dependencies, SMB replacement and a concrete published fork-library replacement. |
| `internal/config/snapshot_test.go` | Keep upstream exhaustive clone check and fork collection-mutation regression. Upstream storage returns read-only shared values; application `Store.Get` preserves detached fork snapshots. |
| `internal/feature/frontend/frontend.go`, `screen.go` | New upstream timers/firmware/sounds/apps/IPTV endpoints; retain Files, filesystem/DAV, microphone, video and owner integrations. |
| `internal/feature/gui/cameras.go` | New photo palette/details; retain selected source and scoped video autoplay hooks. |
| `internal/feature/media/player.go` | Shared upstream routing/ducking; retain optional native decoder. |
| `internal/feature/playout/playout.go` | New pause arbitration; retain navigation-aware and observed-screen construction. |
| `internal/feature/settings/features.go` | New Cast toggle/groups, Bluetooth output and application pages; retain SMB. Sponsor controls remain reachable through basic settings. |
| `internal/feature/videoplayer/page.go` | New controls-aware leave callback; retain page-scoped brightness. |
| `internal/hardware/speaker/speaker.go` | Use upstream `mix.Engine`, routes, taps and timing. Move voice-level telemetry to rendered voice periods after successful hardware writes; invalidate on voice-lane drain. |
| `internal/hardware/speaker/queue_test.go` (modify/delete) | Upstream removed old queue implementation; port fork regressions to engine ducking and mixing instead of restoring the retired queue. |

## Library conflict matrix

Paths below are relative to `rainu/libcountertop`.

| File(s) | Upstream baseline and retained fork behavior |
| --- | --- |
| `native/surface/protocol.h`, `pkg/display/surface/surface.go` | Preserve upstream MPEG-4 codec ID 5; assign additive RGBA codec ID 6 consistently in native and Go protocols. Regression checks both definitions and noncollision. |
| `native/surface/video.c` | Keep upstream MPEG-4 and codec-configuration flags; retain bounded raw-RGBA playback. |
| `pkg/assistant/satellite/satellite.go` | Upstream boolean interruption/stop-word logging; check alternate assistant stop before HA handling. |
| `pkg/display/clockview/reading.go`, `pkg/say/date.go`, `date_test.go` | Upstream typed date presets, localized names/time and tests. Add a separate `DatePattern` API for fork reference-date patterns; retain custom-format tests and callers. |
| `pkg/display/photosview/photosview.go` | Upstream palette/details; retain source selection, manual video and autoplay state machine, including natural EOF and failure handling. |
| `pkg/display/playerview/video.go` | Upstream cast corners, captions and adaptive next-item layout; retain brightness/volume rails and overlay layers. |
| `pkg/display/playoutscreen/screen_test.go` | Keep upstream cast-handoff and fork ownership/inline-screen regressions. |
| `pkg/display/settings/assistant.go` | Upstream follow-up chime; preserve route-specific pipeline/known-voice visibility and feedback ownership with aligned row/action lists. |
| `pkg/display/settings/display.go` | Upstream dock/display options; retain independently persisted video brightness/auto controls. |
| `pkg/display/videopage/page.go` | Upstream controls-aware navigation; retain brightness acquisition/release lifecycle. |
| `pkg/fetch/ranged.go`, `ranged_test.go` | Upstream concurrent/adaptive range fetching and sanitized errors; retain bounded aligned cache, cancellation and distant unaligned seek/EOF tests. |
| `pkg/media/cast/protocols/webreceiver/webreceiver.go` | Upstream Network/Runtime/Page activation; retain native receiver interception and fork transport hooks. |
| `pkg/media/mediaplayer/player.go` | Upstream ownership/arbitration and intentional-stop behavior; retain command acceptance receipts and redact private media addresses. |
| `pkg/media/pcm/stream.go` | Upstream arbitration/ducking; retain request status, native audio decoder, transport validation and timeouts. |
| `pkg/media/photos/photos.go`, `provider.go` | Upstream captions and durable cursor/index format; retain feed URL/MIME metadata, ordered child libraries and consumer selection. Selection implements the new collection-emptiness contract. |
| `pkg/media/playback/playback.go` | Keep upstream artwork capability and fork natural-completion notification as separate interfaces. |
| `pkg/media/playout/output.go` | Upstream playback clocks/pause/queue contract; retain scoped completion/failure and bounded silent output. Adapt silent output to heard/pulled frame counters. |
| `pkg/media/urlplayer/picture.go` | Upstream generalized codec framing; retain authoritative in-band AVC/HEVC parameters inside that new framing function, covered by existing regressions. |
| `pkg/media/urlplayer/player.go`, `track.go` | Upstream shown/current track, seeking and muxed video; preserve scoped loads/stops/seeks, native fallback and result telemetry. |
| `pkg/runtime/webapi/sections.go` | Upstream section tiers; retain avatar settings and existing fork owner endpoints. |
| `pkg/runtime/webui/dist/assets/index.js` | Neither generated side selected: rebuild from integrated web sources. |
| `pkg/say/messages/{de,en,it,nl,vi}.yaml` | Structured catalogue merge, upstream values for overlapping keys, additive fork keys retained. New zh-TW fork strings explicitly fall back to English; placeholders remain tested. |
| `pkg/settings/describe.go` | Upstream help/sound metadata; retain localized explicit reset labels. |
| `pkg/settings/schema/photos.go`, `pkg/settings/settingtest/shared.go` | Upstream photo-details/dashboard schema and detached-clone coverage; retain feed and per-consumer source settings/metadata. |
| `web/src/Field.tsx` | Upstream extra/sound controls; retain draft lifecycle, reset/help and write-only credential semantics. |
| `web/src/Settings.tsx` | Upstream grouped tabs and restart notes; retain SMB service cards, microphone UI and DAV connection guidance. |
| `web/src/Shell.tsx` | Upstream tiers, launcher, timers, speaker/update/restart routes; retain OpenClaw, Files and standalone video routes. |
| `web/src/sections.ts`, `web/tests/settings.test.jsx` | Upstream tiers/notes and all new tests; retain synthetic SMB section and existing service/help regressions. |

## Additional semantic integration checks

Textual merge success was not treated as correctness. Tests additionally exposed and repaired:
RTC constructor propagation of upstream STUN options alongside fork audio-only links;
new photo-source emptiness methods for selected feeds and private file previews;
shared-engine interface compatibility; detached configuration snapshots;
and screen capability tags in fork UI extensions.
The new engine drain hook is configured before the engine runs and keeps queue/telemetry
invalidation isolated to the selected stream.

## Review and device follow-up

Automated source, browser and build results are recorded in the PRs for the exact candidates.
Browser tests use synthetic services and establish UI/API contracts, not actual media-provider
or hardware behavior. The process-group tests require normal orphan reaping; a Linux
child-subreaper wrapper is used when the test container has no reaping init.

Before any rollout, obtain owner acceptance of the concrete commits and review:
the new-locale English fallback; the upstream linear ducking/routing semantics; and the
release's UI/dashboard changes. A later explicitly authorized device phase must establish
a compatible rollback, build identity and persistence, then check display/crop/brightness,
photo/video autoplay, native media controls, Talk/interruptions, microphone/audio output,
Cast/intercom and settings/web parity. None of those hardware checks is inferred from CI.

Race instrumentation was attempted but cannot execute on the build kernel: ThreadSanitizer reports an unsupported 39-bit VMA range. Standard Go tests and native UBSan/protocol tests are reported separately; this is not a successful race check.

## CI qualification

CI formatting findings are normalized without changing formatter or linter rules.
The application also reports a substantial backlog in pre-existing fork code
(e.g. unchecked fixture operations and English spell-check reports on Italian
translations). Representative Avatar/filesystem source files are byte-unchanged
from the integration baseline. Those reports are not represented as a clean CI
run, and broad unrelated cleanup is not silently folded into this release merge.
The PR records the current distinction between passing functional/build checks
and remaining lint findings for owner review.
