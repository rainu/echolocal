# JSON Feed media sources

Enable and configure the optional JSON Feed provider in Photos settings on-device
or in the web UI under **Settings → Display → JSON Feed**. Choose it explicitly and independently for the Photos app,
wallpaper and screen saver; enabling it never changes Immich/Google selection.

The complete wire format, JSON example with image/video attachments and pagination,
refresh/cache limits and shared image behavior are documented in the pinned
[shared media provider](https://github.com/rainu/libcountertop/blob/15374b98f25f4b04f5ba6f34814d20bd9aa177b4/docs/json-feed.md).

Video entries automatically open the existing video playback UI while Photos is
active, then advance after natural completion. Pause remains pause; manual stop
does not immediately restart the same entry. Failed videos advance after a
five-second delay. App switches cancel only the owned feed playback. CDN links are kept behind an
opaque in-process URL so player errors, metadata and diagnostics cannot expose
signed media URLs. Playback retains the normal range/seek and decoder resource
limits, with a 15-second response-header deadline, 20-second no-progress deadline,
five-redirect limit and 512 MiB transfer budget per opened feed video.
Codec support is unchanged; unsupported content is reported by the existing player.

## Videos in the screen saver

Select the **native screen saver**, set one of its visual slots to **Photos**, and
select **JSON Feed** (or explicit mixed sources) as the screen-saver photo source.
The normal idle delay determines when it appears. No extra video switch is needed.

Feed images use the existing screen-saver interval, fit and transition settings.
Video entries autoplay silently inside their allocated visual slot, beneath the
clock and normal wake/navigation targets. Natural video completion advances to
the next entry; a failed video is skipped after five seconds. Delayed next batches
are retried without restarting the finished clip, and full traversals reload.

At most one saver video is decoded at a time, even with two Photos slots. Pending
video slots take turns. Playback stops on wake, a covering page, source changes,
screen-off or a quiet night mode. Saver video does not claim the foreground player,
speaker output, volume or now-playing session. Tessera/Lovelace retain their own
screen-saver behavior. Wallpaper remains image-only.

Feed video requests use a browser-compatible User-Agent, incremental Priority and
a self-referrer without query parameters. Cross-origin redirects remove the
referrer. Cookies and authorization are not forwarded; ordinary player requests
are unchanged.

The feed URL is an ordinary text setting. It is readable and writable through
the shared settings API, Home Assistant text entity and the permission-gated Node
settings API (`photos` / `feed.url`). This includes query parameters; granting
settings access also grants read access to the configured URL.

After the selected surface consumes a complete ranked traversal, the provider
reloads the first feed page on the next provider tick (up to five seconds),
renewing the media links and starting the full list again. Empty, invalid or
unusable feeds keep a one-minute retry backoff rather than polling every tick.
