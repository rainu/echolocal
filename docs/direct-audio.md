# Direct audio URLs on Athena

The regular speaker media lane accepts compressed HTTP(S) audio directly on
Athena/API 28. No external conversion service is needed. YouTube retains its
separate player; announcements retain the existing WAV/PCM fetch path.

## Decoder choice

Reuse the already shipped, pinned FFmpeg 9.1 helper rather than adding a second
codec stack. Android MediaCodec is not a complete HTTP/container player for
this non-Java daemon, and legacy WMA/ADPCM/MP2/container coverage varies by
firmware. GStreamer/libav would add another plugin/pipeline integration and
distribution/security surface. The existing Go MP3 decoder alone cannot
provide the requested legacy coverage.

The new `--audio` mode reads source bytes from stdin and emits only 48 kHz stereo
signed 16-bit little-endian PCM. FFmpeg never receives a URL, transport headers
or credentials. File/network protocols remain disabled. The Go transport owns
HTTP redirects, TLS policy, cancellation and ICY metadata removal, so absent or
misleading MIME types do not select a decoder. There is no codec/container
implementation from scratch.

Regular audio requests identify the player as `libcountertop`, including after
HTTP redirects. Some radio servers deliver only a short initial clip and then
stall for Go's generic User-Agent. This identity contains no device, platform
or installation details; it does not impersonate a browser. The change is
limited to regular audio requests, not the shared HTTP client or announcements.

Canonical 48 kHz stereo PCM16 WAV keeps its zero-helper fast path. Other
supported WAV encodings and compressed streams use the same media sink,
volume, mute, ducking, pause, interruption and stop controls as before. FFmpeg
handles downmixing/resampling; it does not re-encode compressed media.

### Home Assistant

ESPHome supported formats are **conversion targets**, not a general codec
capability list. Home Assistant's `_get_proxy_url` selects the first default
target and proxies *every* URL, even an already compatible MP3 stream.
Therefore Athena advertises the unchanged WAV announcement target but **no
default music conversion target**. Regular URLs reach the player unconverted;
announcements can still be converted to their existing mono voice format.
Other boards keep their existing WAV targets. Reconnect/reload the integration
if it has cached old entity information. No Home Assistant setting or server
configuration is changed by this implementation.

## Reproducible support matrix

`native/legacy/audio_fixtures.py` generates original two-second 440 Hz fixtures,
with actual stream metadata and SHA256 hashes in its manifest. The opt-in PCM
matrix runs each through a redirect with missing, octet-stream and deliberately
incorrect WAV MIME types. These are representative combinations, not a promise
that every profile or arbitrary file with that extension plays.

| Container / stream | Representative audio |
| --- | --- |
| MP3 elementary / internet radio | MPEG Layer III |
| MP2 elementary | MPEG Layer II |
| ADTS | AAC-LC |
| FLAC | FLAC |
| Ogg | Vorbis, Opus |
| ASF | WMA v2 |
| WAV | PCM16/24, mu-law, IMA ADPCM |
| AIFF | Big-endian PCM16 |
| MP4/M4A, progressive/fast-start | AAC-LC, ALAC |
| AC-3 elementary | AC-3 |
| E-AC-3 elementary | E-AC-3 |

The generated fixtures use 44.1 kHz stereo input and exercise conversion to the
48 kHz stereo sink. The existing canonical WAV tests separately cover direct
PCM preservation, unknown RIFF lengths and extra chunks. The candidate PR
records which checks actually passed on hardware and a representative public
MP3 radio URL, rather than inferring success from a command acknowledgement.

## Limits and failure behavior

- Athena only in this change. Other boards are unchanged.
- Sequential audio streams/files, not playlists, DRM, adaptive HLS/DASH, or
  arbitrary video URLs. Non-progressive MP4 requiring backwards seeks is not
  supported by this sequential input mode. ASF/WMA v2 does not imply WMA Pro,
  Lossless, Voice or DRM; RealAudio, APE and WavPack are not enabled.
- Input audio: 8–192 kHz, one to eight channels, fixed stream parameters.
  Mid-stream sample rate/layout/format changes fail rather than reuse an
  incompatible converter. Output is always stereo PCM16 at 48 kHz.
- Process address-space limit 512 MiB, individual FFmpeg allocation cap 64 MiB,
  two codec threads, 64 KiB probing and 0.5 s stream analysis. Pipe, decoder and
  media queues provide bounded backpressure; no whole-radio buffering.
- HTTP response/header and active output reads have the existing 30 s
  inactivity deadline. A deliberately paused stream does not run that read
  watchdog. Resume can fail if a remote station expired the paused connection.
- Stop/replacement/service shutdown cancel HTTP input and kill/reap the helper.
  EOF drains queued audio and becomes idle. Failure becomes idle, without a
  blind reconnect loop. Supplying the URL again starts a fresh request, as in
  the existing controls. Persistent radio reconnect policy is not added here.
- ICY metadata intervals are stripped; no metadata-title UI is added.
  Legacy Shoutcast non-HTTP `ICY 200 OK` response lines are not supported.
- This is not universal codec support or a claim of subjective listening
  quality. Playback receipts and sanitized asynchronous failures are described below.

## Maintenance and licensing

The helper grows only by selected demuxers; it reuses already enabled codecs
and libswresample. Compare exact stripped binary sizes, CPU and RSS in the PR's
device evidence. There is no new runtime service, listening port, Go codec
dependency or framework/JNI dependency.

This extends the existing AGPL-3.0-or-later helper with statically linked
LGPL-2.1-or-later FFmpeg, with GPL/nonfree/version3 disabled. Keep the existing
licenses, notices, pinned archive/hash and corresponding-source release
artifacts described in [legacy video](legacy-video.md). Patent obligations are
separate. FFmpeg parses untrusted media: follow its
[security advisories](https://ffmpeg.org/security.html), verify release
signatures when updating, update the pin/hash together, rebuild and repeat both
audio and video regression matrices. A version pin and process limits are not
a substitute for security maintenance.

## Reproduce

On a development machine with Python, FFmpeg and ffprobe:

```sh
python3 native/legacy/audio_fixtures.py audio-fixtures
```

With the built helper and fixtures available to the test process:

```sh
PCM_NATIVE_HELPER=<decoder> PCM_FIXTURES=<audio-fixtures> \
  go test ./pkg/media/pcm -run TestNativeAudio -v
```

Run that command in the libcountertop checkout (or cross-compile the package's
test binary for the target device). It covers actual decode/output, HTTP MIME
and redirects, pause/resume, replacement/stop/reload, damage and stalled-source
cancellation. Also run `go test ./pkg/media/pcm ./pkg/media/mediaplayer
./pkg/media/youtube ./pkg/media/urlplayer`, plus actual installed speaker
playback/control checks. Decoder tests alone are not physical listening tests.

Refs #124.


## Observe actual playback (Node API)

For regular speaker URLs, `echolocal.audio.control.speaker` returns
`{"accepted":true,"status":"accepted","requestId":"<opaque-id>"}`.
This means queued, **not** started or successfully played. Retain the returned
ID and call the wire command `echolocal.audio.status` with `{}`. Read
`audio.current` for the active regular request, and match the ID in
`audio.recent` for its eventual result, even after another request replaces it.
Do not infer success from the latest request or the media entity's legacy state.

States:
- `starting`: accepted; HTTP request/response is pending.
- `buffering`: reading/probing the response before the first output, or
  temporarily displaced by another audio owner.
- `playing`: PCM frames have actually been handed to the media output.
- `paused`: explicitly paused.
- `stopped`: terminal, with reason `completed`, `stopped`, `superseded`, or
  `cancelled`. Completion with zero playable frames is a failure instead.
- `failed`: terminal; `error.code` and `error.message` give a safe diagnosis.
  Codes include `http_error` (numeric `httpStatus`), `network_error`,
  `decode_error`, `decoder_unavailable`, and `unavailable_media`.

`frames` counts PCM frames submitted to the output, not proof of physical
audibility. A later error remains a failure even after nonzero frames.
Results contain no source URL, response body, headers or raw decoder errors.
The regular playback logs likewise report only fixed failure categories.
No blind retries are added.

Poll at a modest interval while interested (for example 500 ms–1 s), stopping
on a terminal result. Storage is bounded to the last 32 regular requests in
oldest-first order, including the current one. Results are in memory only:
after eviction or a daemon restart an absent ID means **unknown**, never success.
Short-lived intermediate states may be missed between polls; `frames` and the
terminal result remain available within that retention window.

YouTube/video retains the existing separate `video` field in that status response and
routing. Announcements retain their separate WAV/voice path; their response
now explicitly says asynchronous acceptance, but they do not have regular
speaker request receipts. Noise layers are not URL requests.

Refs #125.
