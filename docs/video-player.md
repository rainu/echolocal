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
- Public individual YouTube videos are supported through the official YouTube IFrame Player API. Arbitrary website pages are not supported.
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

YouTube normally runs its official embedded web player. If YouTube refuses that
embedding context with code 101/150, EchoLocal opens the ordinary official
YouTube watch page and bridges its standard media controls to the same device
decoders. This does not import cookies, automate sign-in, extract stream URLs,
remove advertising or make restricted content available. The website fallback
uses a browser identity; the separate Cast receiver retains its Cast identity.
The website DOM is not a versioned API and may need compatibility updates.
EchoLocal does not resolve watch
pages as direct files, extract signed stream URLs, bypass Cast trust, or add a
public YouTube-only playback endpoint. YouTube chooses the stream and ads;
the existing device media adapter supplies the hardware decoders.
Pause/resume, stop, seeking when available, and the media volume/mute channel
address that same player, including the native fullscreen controls.
Closing the controlling browser does not stop playback.

Loading is asynchronous. Node acceptance is not playback success. Inspect
`audio.status.video`, the existing Video API GET, or the web page for
loading/playing/paused/idle/error, actual decoder video frames, and a sanitized
error. Startup times out after 90 seconds rather than remaining silently loading.
After decoder startup, a responsive YouTube page alone does not establish playback:
the native output position and video-frame counter are monitored independently.
If either applicable counter stops changing for five seconds, status becomes
`loading`; after 30 seconds the session stops with a safe, actionable error.
Audio-only media does not require video frames. Pause, natural end and output
handoff are not stalls; resume starts a fresh observation window. Seeking or a
decoder/ad transition may reset the relevant counters. This bounds a stalled
source/decoder; it does not identify its underlying cause or prove physical
audio/video output from status counters alone.
Malformed links are rejected immediately; removed/private videos, disabled
embedding, player identification failures, autoplay blocks and decoder failures
produce distinct safe errors without exposing source URLs.

Limitations: display-capable builds only; no guaranteed ad-free playback, restricted/age-gated/region-locked content,
or guarantee that every public video permits embedding or the device codecs.
YouTube Music links play the corresponding YouTube video, not a separate Music
account/session. Internet access to YouTube and its media hosts is required.
No playback URL or account settings are persisted. Service restart ends playback.

Refs #71.

### Diagnosing playback refusals

Error 101/150 reports refusal in the current embedded-player context; it is not
by itself proof that the uploader globally disabled embedding. Missing client
identification (153), sign-in/consent, regional and content restrictions are
different conditions. Test ordinary official-site playback in the actual device
network before attributing a refusal to missing cookies or recommending cookies.
A successful page/player state is not sufficient: verify decoder frames and
position, controls and the device output path. No cookie export is needed for
public content that the device can play anonymously.


### YouTube account connection

Manage the device connection under **Connected services → YouTube** in the web
frontend or **Settings → Connected services → YouTube** on the touchscreen.
A locally rendered QR code sits to the right of the activation website in both UIs.
It encodes only the public website URL, never the activation code, and needs no external QR service.
Sign in starts Google's official device activation: open `https://yt.be/activate`
on your phone/computer and confirm the short-lived code there. No Google password
is entered in EchoLocal. Status, retry/check and cancel are shared by both UIs.
Codes are memory-only, not settings or diagnostics; responses must not be logged.
The UI discards a displayed code after ten minutes (Google may expire it earlier).
Cancel closes the local flow but cannot undo a confirmation already made at Google.

A confirmed device connection routes existing YouTube and YouTube Music URL
requests through the official TV website using the same native decoder and media
controls. The normal website/embed and TV sessions are not interchangeable. The
connection status is checked on startup before selecting playback; a connection
error must be resolved or explicitly signed out rather than silently switching
an existing account to anonymous playback. Premium is reported only when the
signed-in first-party TV UI also shows its Premium logo. Benefits depend on the
membership and eligible content; EchoLocal does not remove ads or bypass access
restrictions. The TV website DOM is not a stable public API.

Session data remains in the device's existing persistent Chromium profile, which
is shared with its existing YouTube browser playback. The app never reads or
exports cookies, tokens, account identity or private browser-cookie files.
A service restart stops playback but must retain the connection. This is not a
separate Google account selector or a claim that all YouTube content is supported.

**Sign out on this device** asks for confirmation, stops playback and clears
YouTube-origin local site data (including consent state). It does not clear
unrelated Google-service data, delete the account/subscription, or revoke the
remote Google device authorization. The next sign-in may require a new code.
Account status/actions use owner-authenticated `/api/v1/youtube/`; this is a
connection-management endpoint, not a separate YouTube playback endpoint.

### Authenticated YouTube startup readiness

The TV page is probed immediately, then every 250 ms until its document and
signed-in profile are ready. No minimum startup delay is imposed. Initialization
has a 30-second timeout within the overall 90-second startup deadline; individual
browser probes are limited to 3 seconds. Cancellation interrupts initialization.
Decoder metadata is deliberately not a prerequisite: requesting the video and
initiating the TV application's media load must happen first.
A stalled route may be retried even if the page has not created a video element.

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

An item that fails to load/decode **stops the entire playlist**, not skips it.
Status becomes `error` with a sanitized message; no later item is started.
Loading for 100 seconds also cancels the queue. A new valid request recovers
without a restart. A valid replacement whose first item is unreachable cancels
the previous playlist, too. Validation errors leave the old playlist untouched.
GET/status does not expose playlist URLs.

### Previous and next video

The fullscreen device player and Web Video page expose previous/next controls
when an adjacent item exists. REST uses the same endpoint with
`{"action":"next"}` or `{"action":"previous"}`. Node
`audio.control.video` accepts `{"command":"next"}` / `{"command":"previous"}`
without URL/volume fields. Status includes 1-based `playlist_index`,
`playlist_length`, `has_next` and `has_previous`; URLs are not disclosed.

Navigation starts the adjacent list item at time zero, playing (also when the
old item was paused). It never wraps. No active playlist or a list boundary
returns HTTP 409 without altering playback. Stop, replacement, handoff and
failure clear history as well as future items; navigation cannot resurrect an
old list. Natural EOF after a manual step continues from the selected position.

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
