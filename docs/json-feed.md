# JSON Feed media sources

Enable and configure the optional JSON Feed provider in Photos settings on-device
or in the web UI. Choose it explicitly and independently for the Photos app,
wallpaper and screen saver; enabling it never changes Immich/Google selection.

The complete wire format, JSON example with image/video attachments and pagination,
refresh/cache limits and shared image behavior are documented in the pinned
[shared media provider](https://github.com/rainu/libcountertop/blob/c932e5c13a2e2cd993721539ee74829200d494fe/docs/json-feed.md).

Video cards open the existing video playback UI. CDN links are kept behind an
opaque in-process URL so player errors, metadata and diagnostics cannot expose
signed media URLs. Playback retains the normal range/seek and decoder resource
limits, with a 15-second response-header deadline, 20-second no-progress deadline,
five-redirect limit and 512 MiB transfer budget per opened feed video.
Codec support is unchanged; unsupported content is reported by the existing player.
