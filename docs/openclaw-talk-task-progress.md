# Delegated voice-task activity: transport investigation

Refs #148. **Status: design proposal; detailed progress is not implemented.**
The existing generic working indicator remains the only supported task activity.
This document does not establish hardware acceptance.

## Verified baseline

The source comparison used EchoLocal `bb857fd8` and OpenClaw
2026.12.5 (`7dea2a3`). These are observations, not minimum
supported versions or a promise about later releases.

- `internal/openclaw/talk/session.go` requests native client media using
  `voice-transcript` / `voice-selection`, WebRTC and agent-consult.
- `talk/native.go` receives provider events on `oai-events`. Client-targeted
  delegation creation establishes busy; the matching result releases that
  delegation. Neither event identifies individual inner agent tool calls.
- `talk/activity.go` combines outstanding native delegations with exact-socket,
  freshness- and session-incarnation-fenced activity metadata. Metadata supplies
  booleans, not trustworthy tool categories.
- The separate authenticated `talk.event` channel enters through
  `internal/openclaw/events.go`. `DecodeTalkEvent` rejects `tool.progress`
  and strips tool-call/result/error payloads before subscription delivery.
  The native legacy path additionally ignores nonterminal mirrored events.
  Merely adding a UI callback cannot bridge these boundaries.
- In the inspected OpenClaw source,
  `extensions/openai/realtime-quicksilver-session.ts` creates
  `OpenAIQuicksilverDelegationController`.
  `extensions/openai/realtime-quicksilver-delegation-controller.ts` awaits
  `runAgentConsult` and appends the final result to the provider.
  Its request carries prompt, abort signal and final-reply ownership, not a
  structured nested-tool progress observer.
- The Gateway client-control owner (`src/gateway/talk/client-gateway-control.ts`)
  broadcasts owner-scoped Talk events; the client consult runner
  (`src/gateway/talk/client-agent-consult.ts`) owns actual run admission.
  These are the appropriate ownership boundaries for a new projection.
- The separate relay working-result submission emits `tool.progress` with
  the outer consultation tool name and `status: working`. It is not evidence
  of an inner search/read/device operation. Spoken status-control responses
  are a different feature and must not be used for visual updates.

OpenClaw's documented agent tool stream
([agent loop](https://docs.openclaw.ai/concepts/agent-loop)) establishes an
upstream event source, **not** an existing voice transport contract.

## Blocking dependency and implementation order

Detailed native progress requires a Gateway-owned, owner-scoped event contract
connecting admitted agent-run tool events to the corresponding voice delegation.
There is no verified such contract in the inspected release. Do not patch the
installed Gateway, scrape transcripts, subscribe to unrelated raw agent traffic,
or switch voice protocols as an EchoLocal workaround.

1. Agree and implement the Gateway contract below, with upstream raw-event tests.
   Track that dependency in #148 until a separately authorized Gateway change
   has a concrete source revision and release/deployment plan.
2. Add a typed, content-free decoder projection in `events.go` and route it
   through the existing exact-socket Talk binding. Native legacy filtering must
   explicitly admit only this negotiated event, not arbitrary mirrored events.
3. Project verified current activity in `talk/activity.go`; expose only a local
   enum to presentation. Extend the existing working capsule in both Talk
   layouts, retaining its busy dots and reduced-motion behavior.
4. Freeze a candidate, build Athena, and perform the hardware matrix below.
   No live detailed-status claim is valid before that dependency and test.

No runtime rollout or production configuration change is part of this
investigation.

## Proposed contract (not an accepted wire API)

Use a versioned capability and an owner-only `talk.event` type rather than
provider context/commentary or final-answer text. The Gateway must advertise
support only when the exact consultation path can supply correlated events.

The bounded envelope needs activation/voice-session identity, conversation
incarnation, delegation identity, admitted run identity, an opaque work-item
identity, monotonically increasing sequence, a bounded phase and a category enum.
All identities are backend-only; none belongs in visible labels or diagnostics.
Validate lengths, types, enum values, nesting and total bytes before retaining
anything. The client must construct a new typed projection, never retain a raw
JSON payload after decoding. Server output must be constructed from allowlisted
fields, not copied from the originating tool event.

Suggested categories: `search`, `read`, `device`, `wait`, `unknown`.
Derive them deterministically from the trusted canonical tool registration and
explicit execution state. General web search means “Searching”, not “Searching
for news”; that topic cannot be inferred without inspecting private arguments.
Only recognized device-reading tools may mean “Checking the device”. Arbitrary
shell execution must remain generic. A timer or a quiet stream never establishes
“Waiting for a tool”; use only an explicit verified wait state.

Never include tool arguments/results, prompts, reasoning, arbitrary tool names,
titles, error messages, commands, URLs or addresses. No additional language-model
call, speech, provider context append, history entry, percentage or ETA is needed.

## Correlation and lifecycle rules

- Bind an admitted run to the current voice activation, socket, conversation
  incarnation and delegation before accepting detail. Out-of-order progress
  cannot establish a binding by itself.
- New delegation, steering retarget, transfer, reconnect, cancellation or terminal
  error revokes the old detail owner. Steering can retain an operational run
  while changing its provider delegation: this requires an explicit new binding.
- Reject stale sequence numbers and mismatched identities. A newer activation
  never adopts a previous projection, even for the same conversation key.
- Concurrent tools require a bounded active-item set. Show the most recently
  started recognized active item; when it ends, select a remaining active item
  or generic busy. Overflow or an uncertain/missing boundary invalidates detail,
  not the independently verified busy state.
- One tool ending is not task completion. Task termination must come from the
  admitted run/delegation lifecycle. Clear detail before accepting later events.
- Use bounded freshness with a negotiated refresh/heartbeat policy. On expiry,
  drop the label, not the existing independently verified busy indicator.
  No events means detail unavailable, never idle or failure.
- Unknown categories/unsupported versions produce generic working while work is
  independently verified. Do not synthesize searches from elapsed time.
- UI receives only the enum; deterministic labels are translated in English,
  German, Italian and Vietnamese. Labels must fit both layouts without hiding
  captions or fixed actions. Keep accessibility and reduced motion intact.

## Required verification

### Gateway and transport

Test raw agent start/update/end events through admission, owner binding,
privacy projection and authenticated owner-only delivery. Include concurrent
calls, updates before admission, unrelated sessions/runs, duplicate/out-of-order
events, supersession, steering, cancellation, detach and socket replacement.
Test the actual native consultation path and the relay separately; label a path
unsupported until it passes. Provider-facing writes and final speech must be
byte-for-byte unaffected by visual activity.

### EchoLocal

Feed raw serialized transport events through frame dispatch, decoding, exact
binding, Talk lifecycle, projection and real GUI rendering, not only direct
callbacks. Test all terminal paths and transfers; expired or late events must
never resurrect detail. Include missing capability, unknown enums/versions,
malformed/oversized payloads, sequence gaps and concurrent tool completion.

Privacy fixtures must include nested and duplicate fields, credential-shaped
keys, bearer/private-key strings, URL userinfo/query data, private addresses,
shell commands and adversarial text disguised as category/title/status.
Assert that subscriber projections, captions, speech/provider sends, UI,
accessibility, logs and retained diagnostics contain none of those contents.

### Hardware acceptance (still open)

On a concrete frozen EchoLocal commit and identified Gateway dependency:
verify an actual multistep delegated request visibly changes deterministic
labels, without spoken filler. Check captions, both layouts, all languages,
input mute, playback, interruption, cancellation, completion/error, session
transfer and late events. Verify fallback with a transport lacking detail.
Touch/visual and acoustic claims require actual corresponding observations.

The investigation's regression tests only characterize the existing fail-closed
tool-payload boundary and native generic-working fallback. They do not prove
new structured progress, rendering or hardware voice acceptance.

## Checks performed for this investigation

- `go test ./internal/openclaw ./internal/openclaw/talk`: passed.
- `go test -count=20 ./internal/openclaw ./internal/openclaw/talk -run 'TestTalkRawTool|TestNativeUnnegotiated'`: passed.
- `git diff --check`: passed.

No Athena build, installation, new-label rendering or spoken/acoustic acceptance
was performed: there is no runtime implementation or verified upstream progress
transport to deploy yet.
