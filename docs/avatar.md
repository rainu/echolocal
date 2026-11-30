# Native avatars and Avatar Lab

Native avatar rendering is a regular Athena feature. The feasibility phase is
complete. The renderer and application are normal project code, built, shipped
and checked through the standard build and installation paths.

## Components

- `internal/avatar`: owned renderer lifecycle, bounded scalar IPC, readiness and
  error handling, microphone-level adapter, validated local asset selection.
- `native/avatar`: separate AGPL-3.0 native GLES3 executable; its license and
  third-party notices remain separate from the Go application.
- `internal/feature/gui/avatar.go`: Avatar Lab under **Settings → Avatar Lab**
  (**Einstellungen → Avatar-Labor**) and **Apps → Avatar Lab**.
- `internal/parts/avatar.go`: Athena payload installation and license delivery.
- `echolocal avatar import`: local model/motion provisioning through the host CLI.

No debug artifact directory, hardcoded Seed filename, manually copied renderer,
background shell launcher or main-service pause is required by the feature.
Other boards are not enabled until their native surface ABI is implemented.

## Build and install

`make build-echod BOARD=athena NDK=/path/to/ndk` builds and embeds the avatar
helper automatically. `make build-avatar` builds it independently.
`make test-avatar` runs the native scalar-protocol and Go controller/asset tests.
The existing installer and `parts.Ensure` install/update it at
`/system/app/echod/echolocal-avatar`, together with `.LICENSE` and
`.THIRD_PARTY.md`. No new service, port, firmware, or framework component is added.

The host CLI is built by `make build-echolocal`. Import assets with:

```sh
echolocal avatar import --serial DEVICE --model avatar.vrm --animation motion.vrma
```

`--animation` is optional. Import never downloads remote resources or copies
third-party assets into Git. Use models/motions you are entitled to use.
Embedded model name and authors are displayed in the app; Seed is credited to
VirtualCast, Inc. Model data remains local to the selected device.

The selection lives in `/data/misc/echolocal/avatar/current.json`. Files are named
by SHA-256; the manifest contains hashes, not arbitrary paths. Import verifies
self-contained GLB/VRM/VRMA, rejects external resource URIs, checks transfer
hashes and replaces the selection atomically only after all files are present.
`previous.json` retains the previous selection. Restore it atomically to
`current.json` for an asset-selection rollback; content-addressed files remain
available. A running renderer keeps its loaded model until Stop/Start.

## Operation

The normal EchoLocal capture/service stays running. Avatar Lab provides live
idle, blink and VRMA controls, 15-degree left/right rotation with front-view reset, plus closed/manual/synthetic/microphone mouth
sources. The local shared microphone stream is calibrated for one quiet second;
hardware mute is respected, and stale levels close the mouth after 200 ms.
Neither raw audio nor recordings leave the capture process through this feature.
Only bounded scalar state is sent to the helper; no shell or network listener
is involved. The helper does not open ALSA independently.

Each lab run is bounded to five minutes. Stop, Back, hiding the app, parent exit
or stdin EOF ends its owned renderer. Readiness must arrive within ten seconds;
a stuck stop is escalated after two seconds. Layout uses the current physical
preview viewport, not a fixed 1280×800 assumption. Model, motion, graphics and
protocol errors have bounded user-facing states.

Metrics report FPS, rendered frames, elapsed time, mouth level, RMS, microphone
blocks and >100-ms delivery gaps. Delivery gaps are **not ALSA XRUN counters**.
This is an engineering/test application built on the production renderer, not
a permanently enabled assistant avatar. Talk/TTS phoneme alignment is not
implicitly enabled by opening it.

## Rendering contract

Supported: VRM 0/1 embedded GLB, textured GPU skinning, expression morphs for
mouth/blink, selected node constraints and VRMA rotation/hips translation with
linear/step/cubic interpolation. Input and GPU-memory budgets are enforced;
model selection verifies file integrity before starting. Camera fitting uses
skinned bind-pose geometry including morph defaults and authored accessories.
Full MToon, spring-bone simulation, expression overrides and phoneme/viseme
alignment are outside the advertised feature set, not blockers to feasibility.

**Correction to the earlier test report:** Seed's additional mechanical arm is
an authored `robo_arm` mesh. The embedded author thumbnail shows the same
accessory behind the shoulder. It must not be removed as duplicate geometry.
The earlier interpretation as a renderer geometry defect was not justified.
Camera clipping is addressed by skinning-aware camera fitting.

The scalar control contract is version 4; daemon and bundled helper are updated together. Rotation is live, wraps at ±180 degrees and uses a fixed pivot. Camera framing includes the horizontal rotation radius to keep authored props in view.

In Avatar Lab’s fullscreen editor only, one-finger dragging inside the visible running canvas
rotates horizontally and tilts vertically (180 degrees per preview width;
pitch limited to ±85°). Diagonal drags combine both. Two fingers starting
inside the preview choose either pinch zoom (50–999%) or screen-plane pan.
Spreading enlarges the avatar; parallel dragging moves it without rotation or
zoom. After a 12-pixel classification threshold, gesture ownership stays fixed
until lift, preventing spacing jitter from changing pan into zoom. Ambiguous
movement waits for more travel (32 pixels). Pan is bounded to ±five preview widths
per axis and is independent of zoom and model orientation.
The second finger cancels one-finger rotation. Lifting either finger ends
pinch ownership until all fingers lift; outside-origin or three-finger gestures
cannot zoom or pan. Leaving/stopping the lab or resetting the view invalidates gestures.
Arrow buttons remain; **Front** resets yaw, pitch, zoom and position together.

Pinch uses a view-gated raw-contact observer chained on the UI window, preserving
other handlers. One-finger input retains widget-local press/absolute capture
conversion, slop, final release coordinates and cancellation. No global hardware
listener is added. Daemon and bundled helper use scalar protocol 5 and must be
updated together. Pitch rotates the whole fitted model around its center;
orthographic zoom scales screen-plane coordinates without modifying depth.

IPC versioning is independent of the GLSL language version: both shaders remain
`#version 300 es` for the Athena GLES3 GPU. Native host protocol tests do not
compile GPU shaders; verify a rendered frame on the target after shader changes.

## Custom model selection (Athena)

**Avatar Lab → Model file** selects one persistent `avatar/path` setting. The
same field is under **Display → Avatar Lab** in the owner HTTPS web UI and in
settings discovery/API, ESPHome controls, and the permission-gated Node settings
commands. This is an absolute path **on the Echo**, not on the browser computer.
Only the existing settings grant is used; no new file-reading Node command is
added. The setting is preserved across EchoLocal service restarts.

Upload a model through the existing **Files** filesystem browser into a writable
device directory, or use the existing authenticated WebDAV interface. Enter the
full destination path, including the `.vrm` filename, in the model field. Managed
Files assets can also be selected using their existing device-side path; there
is no additional uploader, public model endpoint, or network model downloader.
The existing CLI asset import remains available for the default model/motion.

Example local configuration: `echod ctl settings avatar.path /data/local/tmp/avatar.vrm`.
The owner configuration endpoint is `PUT /api/v1/settings/avatar/path` with
`{"value":"/data/local/tmp/avatar.vrm"}`; GET reads the same field. Empty `value`
or **Use default avatar** restores the installed default catalog selection and
its animation. No setting change preserves the previous behavior and catalog;
no bundled model is overwritten. Stop/Start reloads the selected model. Changes
from any settings surface apply on the next Start, not midway through a run;
the model name/credit identify the actually loaded model. The native file editor
stops the preview before opening. Reset is explicit; failures never silently
fall back. Correct the path/file, choose another model, or reset, then Start.

Custom models must be self-contained GLB: VRM 0 (`VRM.specVersion=0.0`) or VRM 1
(`VRMC_vrm.specVersion=1.0`), strictly below 64 MiB, with no buffer/image URI references (including data URIs). Paths are limited to 255 UTF-8 bytes for existing text-control parity;
relative/traversal/control-character paths and non-.vrm names are rejected.
File access shares the owner browser's canonical-root and pinned regular-file
opener; production root is the real filesystem `/`, with unchanged OS permissions.
Symlinks follow that existing policy, cannot escape a restricted test root, and
special files are rejected before any device open callback is invoked.

Before parsing, the file is copied to one 0600 snapshot that is immediately
unlinked and held open only for the renderer lifetime. Neither model replacement
nor restart accumulates model copies. Stop, renderer failure, startup failure,
and parent exit release the snapshot; a crash also releases its anonymous inode.
The renderer sees only that snapshot, never the configurable source path.
The default VRMA is reused when valid; custom selection does not import motion.
Compatible humanoid names/rigs are necessary for retargeting. Existing rendering
limitations above still apply: full MToon, spring bones and expression overrides
are not advertised, and compatibility with unrelated avatar applications is not
assumed. Scene limits include fewer than 4096 nodes, 256 meshes/materials,
500000 vertices, 128 MiB decoded texture memory, and existing morph budgets.
Model/version/resource errors are recoverable lab states, not daemon failures.

## Standalone Talk presentation and playback mouth envelope

On Athena, standalone OpenClaw Talk starts in the fullscreen avatar. The view
switch opens the **existing OpenClaw app**, with its session sidebar on the left
and the bound conversation on the right. Returning to the avatar preserves the
same call, transport, microphone and audio lane. This is a presentation switch,
not a new Talk activation.

The conversation app follows the current Talk's observed session key and
incarnation, including after transfer, rename or reconnect. It never opens the
last-viewed or a guessed session. Missing/stale metadata leaves the selection
empty until the binding can be verified. Full session history is loaded through
the existing operator read grant and live captions use the existing Talk cache.
The observer is tied to the Talk socket, not a newly configured connection.
Closing that observer cannot stop Talk; the explicit end-call control can.
Session selection, sending and model changes remain locked while Talk is active.
The app also retains input mute and a return-to-avatar control. Hardware mute and
the fullscreen turn/activity indicators keep their existing behavior.

Avatar Lab edits **only the fullscreen composition**. Its small right-hand avatar
is a read-only quick preview; open Preview for one-/two-finger rotation,
translation and zoom on the actual fullscreen canvas. Save and Front use the
existing fullscreen placement fields. Background, foreground and shared
expression settings remain persistent. The split view, split editing selector
and default Talk-mode setting are no longer offered on device, web/API or Node
discovery. Legacy split fields remain in storage for rollback compatibility but
are neither migrated over the fullscreen placement nor exposed for editing.

The mouth uses a local amplitude envelope of **StreamVoice periods successfully
submitted to ALSA**, after stream mute and output gain. Scalar levels are scheduled
against ALSA playback delay, after the existing jitter buffer and speaker queue;
received text/packets do not drive animation. The Talk renderer never subscribes
to microphone audio. Feedback sounds and media do not animate it. Silence,
stale playback, stream drain/interruption and conversation teardown reset the
envelope; a generation counter rejects output periods racing a drain. The bounded
queue holds no PCM or recordings. Hardware/DSP and frame scheduling introduce
approximately one audio/render period of timing uncertainty. This is amplitude
animation using the model's existing compatible mouth expression, **not phoneme
or viseme alignment**; models lacking that expression cannot show it.

Renderer loading happens asynchronously and does not gate audio readiness.
Model/graphics/renderer failure displays a localized recovery hint while Talk
remains usable. Stop Talk, correct the model/presentation in Avatar Lab, then
activate again. No silent model fallback or second Talk connection is created.
Conversation completion/failure removes its temporary page, stops the owned
renderer and releases the model snapshot, revealing the previous display.
Existing acknowledgment/progress/readiness/error/end sounds and end phrase
behavior use their unchanged audio paths.

### Extended close-up zoom contract

The shared range is **50–999%**, inclusive, with unchanged 100% default.
Lab gestures, native numeric settings, owner web/API and Node settings all use
this range. The native control accepts scale 0.5–9.99; no consumer may clamp to
3. Save rounds preview scale to integer percent. A saved face close-up is loaded
unchanged on the next Lab entry and standalone Talk activation.

Fullscreen/background consumers must load
`avatarlab.Options(config.AvatarSection.Read().Composition(true))` and use the same native
zoom/pan/projection path. Do not add editor-only or 300% limits. Width-relative
framing remains consistent; a wider viewport naturally scales the model with
its width and a taller viewport reveals additional vertical area.

At high zoom, model-centered scaling can move the head beyond the former ±100%
translation reach. Position range is therefore extended additively to ±500%;
units, signs, screen-space ordering and previously valid saved values are
unchanged. The native scalar bounds are ±5. This lets a full-body model's face
remain reachable at 999% instead of merely enlarging its torso.

### Saved background and fullscreen composition

The shared native/web/owner API field is avatar.fullscreen_background. Use Files or
WebDAV to upload a PNG or JPEG, then enter its full **device path**, not a path
on the browser computer. Empty restores the existing default background.
Changing or clearing the image never resets model selection, zoom, rotation,
position or motion toggles. Changes apply on the next Lab Start, fullscreen
preview or standalone conversation activation, and survive restart.

Images use **centered cover** within the avatar panel: preserve aspect ratio,
fill the panel and crop surplus edges symmetrically. Transparent PNG pixels
show the normal default clear color. The avatar is rendered in front. The
fullscreen preview and conversation share both panel geometry and the native
background/projection path; neither adds a separate camera or transform.

The fullscreen Preview is an editable, silent composition workspace. Drag with
one finger to rotate, two fingers to position, or pinch to zoom. The reference is
the smaller side of the actual canvas. The compact editor offers zoom/rotation,
Save, Reset and Back to Lab; Hide controls reveals the unobscured composition.
Gestures cannot start on editor or exit controls.

There is one fullscreen draft. Back returns it to the Lab without saving.
Save persists it for subsequent Talk activations; Reset restores centered,
front-facing 100% framing as an unsaved draft. Pending/saved feedback remains.
The small Lab preview cannot edit or maintain a second placement.

Preview never starts Talk, captures microphone audio, sends a message, places a
call or changes the active conversation. Lab mouth-source options cannot enable
preview capture. Returning restores the Lab's prior running/stopped state. The
session-specific chat Live Talk view is unchanged.

Limits: 8 MiB encoded, 4096 pixels per side and 4 megapixels decoded. Only PNG
and JPEG are accepted. File access uses the existing pinned-regular-file policy;
no permissions or roots are expanded. A bounded immutable encoded snapshot is
header-checked before full decode, then converted to a texture of at most 2048
pixels per side. One temporary RGBA snapshot is unlinked immediately and its
descriptor released on stop; no permanent imported copies accumulate. Invalid
selection is rejected without losing the previous setting. Files subsequently
removed, made unreadable or corrupted fall back to the default background with
a localized recovery message, without blocking Talk.

### Speech mouth intensity

`avatar.mouth_intensity` is the same integer setting in on-device Presentation,
owner web settings, settings API and existing Node settings commands. Invalid,
fractional and nonfinite writes fail without changing storage. Old installations
without the field use **50%**. Explicit **0%** survives save/restart and keeps the
speech mouth at rest; **100%** restores the old strength. Reset presentation or
the Lab mouth reset returns to 50%. Manual hand-edited storage is bounded.

The Lab has live ±10% controls, a 50% reset and **Speech preview (silent)**. The
preview replays an amplitude envelope derived from an offline synthesized speech
recording, including pauses, without playing audio, capturing the microphone or
connecting to an agent. Start/Stop and the other mouth-source buttons remain
available. Preview/source choice is temporary; **Save presentation** persists the
intensity for the next standalone wake-word Talk activation. Fullscreen remains
a silent, closed-mouth composition preview, never a Talk session.

Intensity multiplies the final bounded playback expression, after the existing
speaker level calculation and before renderer smoothing. It never changes PCM,
speaker volume, microphone gain, VAD or audio sent to an agent. The range cannot
amplify above the old maximum or introduce extra clipping; rest remains zero.
Existing interruption, stale-period and teardown resets are unchanged. Both VRM
0/1 mouth bindings use their existing authored weights, clamped by the renderer;
models without a compatible A/aa expression stay unchanged rather than failing.
Different authored mouth shapes can still warrant a different saved percentage.

### Avatar Lab editing workspace

The left side is divided into four workflow sections; the right side keeps
a read-only quick preview of the fullscreen composition:

- **Assets**: model file, background and saved presentation settings.
- **Framing**: current rotation, zoom/position readout and front-view reset.
- **Expression**: speech mouth intensity, silent speech preview and motion toggles.
- **Advanced**: mouth-source tests, fixed mouth value and renderer/microphone diagnostics.

Only the selected section scrolls. Section navigation, Back, Start/Stop,
Fullscreen and Save stay visible outside the scrolling region. The selected
section has a filled/marked button and a full heading. Long localized button
labels wrap and grow rather than being clipped. Each section has independent
scroll state. Credits remain visible; one-/two-finger gestures are available in fullscreen Preview.

Save is the existing Save presentation operation (including mouth intensity);
it does not persist the temporary mouth source. Front retains its existing
reset-and-save behavior. Asset selection, presentation settings and fullscreen
preview still use the existing pages/lifecycle. No rendering, configuration or
microphone behavior is changed by selecting a section.


## Fullscreen settings contract

The existing `avatar` domain uses `fullscreen_background`,
`fullscreen_foreground`, `fullscreen_zoom` (50–999%), `fullscreen_yaw`
(−180…180°), `fullscreen_pitch` (−85…85°), and `fullscreen_x` /
`fullscreen_y` (−500…500% of the smaller panel dimension). Missing/zero zoom
still means 100%. Positive X moves right; positive Y moves down. Model selection,
mouth intensity and idle/blink/animation flags remain shared.

These canonical fields are used by native settings, the owner-authenticated
web/API and permission-gated Node settings. API paths remain
`/api/v1/settings/avatar/FIELD`. The old `talk_mode` and split composition
fields are not offered. The fullscreen placement already on disk is preserved;
old split mode values cannot reinstate the removed view. Reset fullscreen
presentation affects its scene and framing, not model selection or shared
expression settings.

The fullscreen canvas retains the native control apertures: two 72-pixel
controls, a 24-pixel gap and a 20-pixel bottom inset. On opening the conversation
app the owned avatar surface is released; returning restarts only that renderer.
No Talk/controller/audio restart is involved.

## Direct pose editing

See [Avatar Lab pose library](avatar-poses.md) for local joint handles, camera
navigation, model-bound named poses and current experimental limitations.


### Transient volume feedback during Talk

Fullscreen and conversation Talk views expose the same transient volume card as other
views when volume buttons are used. Its actual arranged bounds are passed to the
native avatar as a transparent aperture; the renderer and conversation continue.
Both edges, channel selection, expansion, slider interaction and the existing
auto-dismiss timer remain owned by the normal volume widget. No saved avatar
framing, output routing or volume-button targeting is changed.


## Discover and preview VRMA files in Avatar Lab

On supported Echo displays, open **Avatar Lab → Assets → Preview animation
(Lab only)**. Use the existing owner **Files** browser or WebDAV to create
/data/misc/echolocal/avatar/animations and upload .vrma files there.
The directory is fixed: no path setting, recursive scan, uploader or additional
file server is introduced. A missing/empty directory is a normal empty state.

The list refreshes on opening the Lab and with **Refresh**, without restarting
the device. Names are exact filenames (so similarly named clips stay distinct),
sorted case-insensitively with a filename tie-break. Only direct regular files
with a case-insensitive .vrma extension are listed. Symlinks (including the
directory and its ancestors), directories and special files are rejected.
Scanning is bounded to 8192 directory entries; larger folders show an explicit
limit instead of a nondeterministic partial catalog.

Selecting a clip snapshots up to 8 MiB and loads it into the currently displayed
avatar, starting the Lab renderer if needed. **Play**/**Pause** controls this
Lab-only motion independently of the saved animation switch. Pause freezes the
clip; choose **No Lab animation** to remove it. Selection does not reload the
model, reframe the camera, change backgrounds, discard joint edits, or write
settings. It exits pose editing; entering pose editing again suspends motion.
A removed file disappears after refresh, but an already loaded snapshot keeps
working and is labeled removed. Select another entry to release the snapshot.

Supported clips are self-contained GLB VRMA 1.0 with exactly one animation and
humanoid rotation/hips-translation tracks (LINEAR, STEP or CUBICSPLINE).
Expression/look-at-only clips are not supported. A clip with no mapped target
bones reports incompatibility. Invalid buffers, resource references, excessive
budgets, unreadable files and parser failures report localized recoverable
errors; the model and controls remain usable. A rejected replacement does not
replace the prior native clip; Play is disabled until a valid selection.

The new selection is transient and confined to the ordinary Lab workspace.
The conversation-layout **Preview** continues to show the saved Talk animation,
not the Lab clip. Live Talk and saved motion switches are unchanged.


## Foreground scene layers

Avatar Lab's **Foreground image** picker selects an optional PNG (including
partial alpha) or JPEG independently of the model and background. Clear removes
only that layer. The owner settings API and granted Node settings expose
`avatar.fullscreen_foreground`, alongside the fullscreen background and framing.
All selections survive an application restart and apply at the next renderer
Start; a conversation freezes its composition until its renderer restarts.

Rendering order is background → avatar → foreground → editing/accessible
controls. The existing bounded image decoder, descriptor-backed RGBA snapshots,
texture upload and centered-cover shader are shared by both image layers.
Foreground snapshots carry straight RGB, premultiplied once before GPU filtering\nto avoid dark cutout fringes, then composited with source-over blending; transparent pixels
reveal the scene, and partial alpha blends without making the native surface
itself translucent over the application.

**Registration:** author a background and cutout on the same canvas proportions
(and preferably the same pixel dimensions). A different foreground resolution
is normalized to the background canvas, not independently cropped. Without a
background, the foreground defines the canvas. With a foreground selected, the
square Lab composition is centered-covered as one scene: the images, avatar zoom
and avatar translation scale together when the panel aspect changes. Small Lab
previews and wide fullscreen views may crop different edges but image landmarks and
the avatar remain registered. Stored framing is never rewritten. An opaque
foreground can intentionally obscure the model; use a PNG cutout for a desk.
Without a valid foreground, legacy background/framing behavior is unchanged.

Limits are shared with backgrounds: 8 MiB encoded, 4096 pixels per side,
4 megapixels decoded, and a maximum 2048-pixel texture dimension. A missing,
unreadable or invalid foreground is reported without stopping the avatar or
discarding its background; invalid settings writes keep the previous selection.
Static layer snapshots/textures are created only at Start and released on Stop.
Animated layers use the bounded frame path described below.

## Animated scene layers

Both background and foreground pickers also accept **WebP**, including lossy,
lossless, full-canvas and subrectangle animations with disposal/blending and
per-frame alpha. PNG/JPEG and empty selections retain their previous behavior.
The fullscreen background/foreground fields keep the existing
settings/API/Node permissions and persistence. No new upload endpoint,
audio path, network decoder or transcoding service is introduced.

The maintained **gen2brain/webp v0.6.4** package uses libwebp compiled/transpiled
to Go, including its animation compositor; it works with the existing CGo-free
32-bit daemon. Device/CLI builds use the nodynamic build tag so no host Linux
libc interpreter or device-installed libwebp is required. Cross-compiled test
binaries must also use -tags nodynamic. A RIFF container inspection enforces allocation budgets before
full decoding; damaged input must still pass libwebp. Assets are decoded only
during validation/renderer preparation, not during the render loop.
Descriptors contain complete immutable RGBA frames, not caller-controlled
paths. The native helper keeps a single frame buffer and texture per animated
layer, reads/uploads only changed visible frames, and releases everything when
the renderer stops. Settings changes apply on the next Start, as for static
layers. The composition is frozen for a running conversation.

WebP limits (in addition to the existing 8 MiB encoded limit):

- Maximum 1024 pixels per side; 120 frames.
- At most 32 MiB total decoded RGBA per asset, computed as width × height × 4 ×
  frame count before decoder allocation. This is a decoded-pixel budget, not a
  promise that total decoder process memory equals 32 MiB.
- 40–10000 ms per frame and at most 30 seconds per cycle. Faster/zero-duration
  frames are rejected, not silently retimed. The scene renders at up to 30 fps;
  late frames catch up to the authored clock without accumulating drift.
- Loop count zero repeats indefinitely; finite counts hold the final frame.
  Switching presentation or revealing a hidden scene starts its loop at zero.
  Hidden/inactive-mode layers do no frame reads, conversions or uploads.

Start with a short 320 × 200 decorative loop. Author both layers on matching
canvas proportions: the same centered-cover crop and foreground registration
rules apply to every frame in Lab and fullscreen Preview/Talk.
Foreground alpha is premultiplied once before GPU filtering; it is never
flattened. Invalid input is rejected by settings writes, preserving the previous
selection. A missing/damaged stored asset omits only that layer and reports a
localized notice; the avatar and remaining layers continue.

### Evaluated alternatives

**APNG is not supported in this implementation.** Go's standard PNG decoder
does not animate acTL/fcTL/fdAT chunks; accepting those files would misleadingly
show only the default image. The loader explicitly rejects APNG, including
animation saved with a .png suffix. A future APNG implementation needs a
maintained compositor plus the same disposal, timing, alpha and on-device
budget tests; merely allowing the suffix is insufficient.

Android API 28 has platform animation facilities, but this renderer owns a
native GLES surface rather than an Android image widget. The selected Go
decoder fits the existing process and descriptor boundary without adding a
Java/JNI UI path. No platform APNG capability is assumed.

**Transparent video remains a later path** for longer/high-resolution motion.
It could reduce decoded-frame storage, but requires measured codec/profile/
pixel-format support, reliable alpha transport, GPU composition and visibility
lifecycle on the actual device. No VP9/AV1/HEVC alpha hardware-decoder support,
transparent-video performance or server-side transcoding is promised or
claimed tested here.


### Silent background video (MP4)

The existing `fullscreen_background` selection also accepts local
`.mp4` files. Both Avatar Lab and Talk use the same background renderer, centered
cover/crop and fullscreen selection. PNG/JPEG/WebP and all
foreground image behavior remain unchanged. **Foreground video is rejected.**

Supported video: MP4 containing one H.264 video track, 8-bit YUV420,
no rotation, at most 1280×800, 30 fps, 120 seconds and 64 MiB encoded. Audio tracks
are discarded without opening an audio decoder or connecting to any audio output.
The clip loops indefinitely; a scene becoming visible restarts its video. Hidden
or inactive-mode video workers stop and release their decoding contexts. Playback
uses bounded streaming software decoding via the existing FFmpeg 9.1 dependency,
not a hardware-decoder promise or an all-frames-in-memory animation conversion.
Only the current/pending RGBA pictures and bounded codec buffers are retained.

A private unlinked encoded snapshot pins each selection at Start. Validation
probes metadata and decodes the first picture through the same native decoder
without opening graphics/audio. Bad selections preserve the previous setting.
Damage discovered later disables only the background, leaving the avatar/Talk
path alive with its default background. File paths and decoder output are not
included in errors. No remote URLs, external data references or new network
protocols are accepted. Upload with Files/WebDAV, select **Background image /
video**, then Start again. Fullscreen has its own background selection.

Non-square pixels are normalized to a bounded square-pixel RGBA texture before
applying the usual centered-cover rules. For example, 1280×800 encoded at pixel
aspect 10:9 becomes a 1280×720 texture (16:9 display aspect), not a vertically
stretched 16:10 picture. The source-resolution limits still apply before decode;
this normalization does not upscale or allocate an unbounded display canvas.
