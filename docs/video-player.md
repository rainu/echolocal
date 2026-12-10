# Standalone video playback

The **Video** page in the device's authenticated web interface plays a direct HTTP(S) media URL or a public YouTube / YouTube Music video URL on the Echo display and speakers. It does not use Google Cast discovery, device authentication, or a sender app.

## Use

1. Open the device web interface and sign in with its existing admin password.
2. Select **Video**.
3. Paste a media URL (a direct stream, a YouTube watch link, or a YouTube Music video) and choose **Play on device**.
4. Use **Pause / Resume**, **Stop**, or **Jump to (seconds)**. Seeking is available only when the source supports it. The Echo's existing fullscreen video controls remain available.

The browser is a remote control: the Echo fetches the media itself. A local media server must therefore be reachable from the Echo. URLs are not saved as settings. Stop playback before leaving the device unattended; closing the browser does not stop the video.

## Transition from OpenClaw Talk

Starting or resuming local video ends OpenClaw Talk on that same device first.
This applies to the Video page/API, Home Assistant Video entity, and Node video
commands, including YouTube URLs sent through the Speaker action. The player
waits up to five seconds for local voice/audio/avatar cleanup; if cleanup fails
or another Talk activation remains busy, the video command fails instead of
starting competing playback. The underlying text conversation is not deleted,
reset or aborted. Talk does not automatically resume when the video ends.
Pause, stop, seek, volume changes and rejected URLs do not end Talk. Ordinary
Speaker audio and announcements retain their existing behavior.

## Scope and limitations

- Start with MP4 containing H.264 video and AAC audio.
- The underlying player also has HLS support; codec, server and stream compatibility must be tested for the particular source.
- This is not a browser-tab or screen-mirroring receiver.
- Public individual YouTube videos use the upstream native YouTube player. Arbitrary website pages are not supported.
- DRM-protected streaming services and URL-embedded login credentials are not supported by this entry point.
- The existing Cast functionality is unchanged. This feature does not fix or bypass Google's Cast device trust checks.
- The Video page is offered only by display-capable builds.

The playback API is mounted under the existing authenticated admin API at `/api/v1/video/`: GET returns status; POST accepts `load` (with `url`), `play`, `pause`, `stop`, or `seek` (with a nonnegative `position` in seconds). Status contains no source URL or raw upstream error. Do not expose the admin API publicly.

Refs #68.

## Home Assistant (no HACS or custom integration)

Display-capable devices expose an additional **Video** media-player entity through the existing ESPHome native integration. Home Assistant discovers it when the device reconnects after this update.

Use the standard service/action with the new Video entity:

```yaml
action: media_player.play_media
target:
  entity_id: media_player.your_device_video
data:
  media_content_type: video
  media_content_id: https://example.com/video.mp4
```

Replace the example entity ID with the Video entity discovered for your device. `media_player.media_pause`, `media_player.media_play` and `media_player.media_stop` control the same playback as the web interface and native fullscreen controls. Its volume and mute controls address the existing media audio channel.

The original **Speaker** entity is unchanged, including Home Assistant's audio conversion and announcement handling. The separate Video entity deliberately advertises no audio-conversion format: Home Assistant otherwise turns MP4 into WAV and drops the picture. No REST login, extra service, HA configuration patch, HACS installation or `bypass_proxy` flag is required.

Pass direct HTTP(S) media URLs or the supported individual YouTube video links described below. Home Assistant's ESPHome native media protocol does not carry a seek command; seeking remains available on the device and web interface rather than being advertised as an unsupported HA feature. The Video entity does not handle announcements; send those to Speaker.


### Existing Speaker proxy prerequisite

The original Speaker entity still uses Home Assistant's WAV/announcement proxy. That proxy needs a Home Assistant internal URL which is reachable from the device; an automatically detected container-only address may not be reachable. If direct Video playback and a correctly formatted direct WAV work but normal Speaker conversion does not, check this HA URL setting separately. This update does not rewrite HA's global URL configuration.

## YouTube and YouTube Music URLs

The existing Video web page, authenticated `POST /api/v1/video/` load action,
Video media-player entity, and Node `audio.control.video` accept:

- `https://www.youtube.com/watch?v=M7lc1UVf-VE`
- `https://youtu.be/M7lc1UVf-VE`
- `https://music.youtube.com/watch?v=M7lc1UVf-VE`

The existing Speaker Node action `audio.control.speaker` also routes these URLs
to the same YouTube player. Its ordinary audio URLs and announcements remain on
the original audio path. This does not change Home Assistant's Speaker WAV proxy:
use the Video entity to pass the original YouTube URL through Home Assistant.
The standalone diagnostic `echod media` command still accepts WAV audio only.

Podcast episode links (`music.youtube.com/podcast/VIDEO_ID`), live links (`/live/VIDEO_ID`), legacy `/v/VIDEO_ID` and `/e/VIDEO_ID`, privacy-enhanced `youtube-nocookie.com/embed/VIDEO_ID`, trailing slashes, timestamp fragments (`#t=90`) and YouTube-owned share redirects are recognized without manual rewriting. Redirect wrappers are unwrapped locally (at most three levels), never fetched and never followed to non-YouTube sites.

Mobile watch links, `/embed/VIDEO_ID` and `/shorts/VIDEO_ID` also identify a
single video. Optional `t=90`, `t=1m30s` or `start=90` selects the initial
position (at most 24 hours). Playlist-only, channel, search, clip, credential-bearing,
nonstandard-port YouTube URLs are rejected before playback
changes. A watch link with a playlist still plays only its selected video.

YouTube and YouTube Music URLs are delegated to the upstream native YouTube
resolver/player, decoder and fullscreen controls. They do not start an embedded
browser, watch-page fallback or TV website. Video/Speaker actions, the Video API,
Home Assistant and Node all retain the same URL queue, controls and status.

Manage accounts inside the native **YouTube app → Accounts**, including adding,
selecting and removing accounts. There is no separate YouTube entry under
Connected services and no browser-account API at `/api/v1/youtube/`.
If you previously signed in only via Connected services, add that account again
in the native app; the browser sign-in is not transferred. Native anonymous
selection stays available. Previously stored Chromium site data
is left untouched but is no longer used by this URL path; no cookies or OAuth
credentials are copied, converted or deleted during this change.

Loading is asynchronous: command acceptance is not playback success. Inspect
`audio.status.video` or the Video API for loading/playing/paused/idle/error,
position, duration, decoder frames, dimensions and sanitized failures. Native
startup is bounded to 45 seconds; non-paused video without decoder progress
fails after 30 seconds, including continuous buffering: a waiting flag does not
extend this stall deadline. This intentionally bounds a stuck network/decoder
rather than waiting indefinitely; retry after connectivity recovers. Pictured
tracks require decoder frames. Picture-less tracks instead require actual audio
output-clock advancement, including their 45-second startup and 30-second stall
checks. Pause/resume, seek, stop, queue bounds and natural EOF
use the same source. A failed item is skipped once and the next item starts in
the original order; there is no browser fallback.
Closing the controlling browser does not stop device playback.

This integration uses the upstream account semantics. A selected account and
successful public playback do not prove authenticated stream resolution, Premium
entitlement or restricted-content access. No ad-free, private, age-gated,
region-locked or universal codec support is promised. Music links identify the
corresponding video, not a separate Music account/session. Internet access to
YouTube and its media hosts is required. Service restart stops playback while
native account settings persist. Status counters do not prove physical audibility.

Refs #71, #138.

## Configured SMB source

[SMB network videos](smb-network-video.md) use the same player and controls, with credential-free `smb://media/path` references.

## Legacy on-device formats (Athena)

See [legacy video formats](legacy-video.md) for the native FFmpeg fallback, exact codec/profile limits, reproducible fixture matrix, licenses and update procedure. The same URL/SMB interfaces and fullscreen controls are used. Other boards retain their existing codec coverage.


## Ordered video playlists

The existing Video action accepts either one link (unchanged) or 1–100 ordered
individual video links. HTTP(S), configured SMB references, and supported
individual YouTube links can be mixed; this does not add codecs or support
YouTube playlist-only URLs.

- **Web Video page:** enter one URL as before, or one URL per line. Blank lines
  are ignored. The same Play on device button submits the ordered list.
- **REST:** POST to the existing authenticated `/api/v1/video/` endpoint:

  ```json
  {"action":"load","urls":["https://example.com/first.mp4","smb://media/second.mp4"]}
  ```

  The original `{"action":"load","url":"https://example.com/first.mp4"}`
  remains supported. Supply exactly one of `url` (string) or `urls` (array of
  strings). Empty/null lists, invalid elements, and both fields together return
  HTTP 400 **without altering current playback**. Maximum JSON body: 1 MiB.
- **Node:** `audio.control.video` accepts `{"urls":["https://example.com/first.mp4","smb://media/second.mp4"]}` as an alternative to its existing `url` field. Acceptance is asynchronous; use `audio.status` for video errors.
- **Home Assistant:** the existing ESPHome Video media-player entity transports
  a single string. Encode the list as a JSON-array string in that same field:

  ```yaml
  action: media_player.play_media
  target:
    entity_id: media_player.your_device_video
  data:
    media_content_type: video
    media_content_id: '["https://example.com/first.mp4","smb://media/second.mp4"]'
  ```

  An ordinary URL string still works. Do not send a YAML list in this string
  field. Announcements remain unsupported. Invalid media requests are rejected
  without changing playback; ESPHome does not return command errors to HA, so
  use Video status/the device warning for feedback.

The device owns the queue; keeping the browser or HA connection open is not
required. Normal drained end-of-video advances exactly once. Pause/resume and
seek affect the current item without reordering. Stop (including fullscreen
Stop) clears the remainder; a valid new load replaces the entire queue.
Other playback taking the output also cancels the queue rather than resuming it
later. After the last video, playback returns to idle. Service restart discards
the in-memory queue; links are never persisted.

Failed loads/decodes and 100-second loading timeouts skip to the next item.
Exhaustion stops the queue with a sanitized error; a new request recovers without
a restart. See "Playlist failure handling" below. Replacement cancels the old
list even when the new entries fail. Validation errors leave it untouched.
GET/status does not expose playlist URLs.

### Previous and next video

The fullscreen device player and Web Video page expose previous/next controls
when an adjacent item exists. REST uses the same endpoint with
`{"action":"next"}` or `{"action":"previous"}`. Node
`audio.control.video` accepts `{"command":"next"}` / `{"command":"previous"}`
without URL/volume fields. Status includes 1-based `playlist_index`,
`playlist_length`, `has_next` and `has_previous`; URLs are not disclosed.

Navigation starts the adjacent list item at time zero, playing (also when the
old item was paused). Failed starts, including asynchronous loading errors and
100-second loading timeouts, skip in the requested direction without wrapping.
HTTP and Node navigation wait for selection to play/pause (or complete), for
at most two seconds or until the caller context ends, whichever comes first.
If an accepted selection is still loading, HTTP returns 202 and Node returns
`{"accepted":true,"pending":true}`, not playback success. Navigation continues
independently; inspect video status for the result. A context cancelled before
acceptance does not start navigation (HTTP 408). HA buttons and UI navigation
dispatch asynchronously so slow sources cannot stall their connection.
The bound applies to waiting for asynchronous startup, not synchronous player
load/teardown work, which retains the player's own cancellation contract.
If no playable item exists in that direction, it returns ErrNavigation
(HTTP 409) and restores the original item at its saved position and playing/paused
state (from the beginning for a non-seekable source); the queue and history
remain available. Restoration reloads the original
source once, so a brief interruption is possible. If that source itself can no
longer load, normal sanitized playback failure handling applies.
Status reads, stop and replacement remain available while navigation waits;
stop, replacement or output handoff cancels the pending navigation without
restoring the old item.

Once an item plays/pauses, subsequent playback errors and natural EOF progress
forward again. No active playlist or a direct list boundary returns HTTP 409
without altering playback. Stop, replacement, handoff and exhausted automatic
progression clear history as well as future items; navigation cannot resurrect
an old list. Natural EOF after a manual step continues from the selected position.

ESPHome's media-player command enum does not support next/previous track.
Home Assistant therefore gets two real button entities, **Video next** and
**Video previous**, on the playback device. Use `button.press`, for example:

```yaml
action: button.press
target:
  entity_id: button.your_device_video_next
```

Use the discovered `video_previous` button for the reverse direction. These
are not `media_player.media_next_track` / `media_player.media_previous_track`;
unsupported native commands are not advertised. At a boundary, a button press
leaves playback unchanged; REST/status provides explicit feedback.

Refs #130.


The native GUI and URL entry points share one account/session/visitor provider.
Resetting the anonymous identity in the app invalidates the URL provider's cached
visitor too, without a restart; existing in-flight requests are not retroactively
revoked. Both resolvers use the native app's bounded fetch timeout.

## Playlist failure handling

The existing load action accepts either one `url` or an ordered `urls` array
(up to 100 entries). Home Assistant carries the array as a JSON string in
`media_content_id`; the web Video page and Node video action use the same queue.

An entry that cannot load, reports a playback error, or remains loading for
100 seconds is skipped once. Consecutive failures advance without retrying or
wrapping. During automatic progression or a new load, if the final entry fails
(including an entirely unplayable list),
playback stops with a sanitized error and no remaining navigation. A later
load request can start normally. If a later entry plays successfully, the
skipped entry does not leave that healthy playback in an error state.

Logs identify the one-based item position, list length and a fixed failure
category, not the source URL or raw provider error. Already sanitized public
diagnostics (for example `SOURCE_DISABLED`, `VIDEO_DECODE_FAILED` and
`SEEK_UNSUPPORTED`) survive the queue, including single-URL loads; unknown
provider errors use a fixed generic message. Stop, output handoff, and
a replacement request cancel the old queue; they never schedule its later
entries. Invalid requests are rejected before changing the current queue.

Refs #145.

## Independent brightness profiles

Display settings contain **Non-video brightness / Non-video auto brightness**
and **Video brightness / Video auto brightness**. Both pairs are persistent and
independent. Existing brightness settings remain the non-video profile; an
upgraded installation starts the new video profile at 70% with automatic mode.

When the player displays video, it applies the Video profile. Reveal the player
controls to adjust its brightness or tap the current mode to switch between
Manual and Automatic. Dragging the player brightness slider selects Manual;
the settings slider can instead adjust the bias while Automatic stays enabled.
The mode and saved percentage are shown only with the normal transient controls.
Automatic mode uses the existing ambient-light algorithm and requires a working
ambient-light sensor.

Completion, stop, errors, leaving the player, or an interrupting foreground view
restore the Non-video profile. Returning to a still-running video or starting
another video reapplies the saved Video profile. Buffering and pause retain it.
Neither profile changes hardware volume controls. A service restart starts in
the Non-video profile; playback itself is not resumed.

The same settings are available through the existing authenticated settings API
and reviewed Node settings: domain `screen`, names `backlight`, `auto`,
`video.backlight`, and `video.auto`. Brightness values are decimal strings
0–100; automatic toggles accept `on` or `off`. The generic display brightness
command still configures the Non-video profile. Display power-off is a temporary
runtime override and does not erase either profile.

Refs #144.
