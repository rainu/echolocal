# JSON Feed media sources

Enable and configure the optional JSON Feed provider in Photos settings on-device
or in the web UI under **Settings → Display → JSON Feed**. Choose it explicitly and independently for the Photos app,
wallpaper and screen saver; enabling it never changes Immich/Google selection.

The complete wire format, JSON example with image/video attachments and pagination,
refresh/cache limits and shared image behavior are documented in the pinned
[shared media provider](https://github.com/rainu/libcountertop/blob/ef1e7d9d4fda32ccd6ca6d0a1f0534802b576b7b/docs/json-feed.md).

Video cards open the existing video playback UI. CDN links are kept behind an
opaque in-process URL so player errors, metadata and diagnostics cannot expose
signed media URLs. Playback retains the normal range/seek and decoder resource
limits, with a 15-second response-header deadline, 20-second no-progress deadline,
five-redirect limit and 512 MiB transfer budget per opened feed video.
Codec support is unchanged; unsupported content is reported by the existing player.

The feed URL is an ordinary text setting. It is readable and writable through
the shared settings API, Home Assistant text entity and the permission-gated Node
settings API (`photos` / `feed.url`). This includes query parameters; granting
settings access also grants read access to the configured URL.
