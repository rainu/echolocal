# OpenClaw chat application

Refs #32. The home action rail and app launcher open a dedicated native app,
not a settings page. The left sidebar lists existing non-archived sessions,
using the Gateway's custom group catalog/category and order. Groups collapse
locally; session selection and drafts survive reconnects while the app is open.
The sidebar can be hidden explicitly. Home/back exits only the app; the current Talk continues. Existing connection/pairing settings are unchanged.

## Protocol and authority

Verified against the installed Gateway protocol and Control UI implementation:

- `sessions.list` with full rows and offset pagination (`hasMore`/`nextOffset`);
  compact/sidebar projections intern category/model fields in `sharedFacts`,
  so this adapter deliberately requests the full supported projection.
  `sessions.groups.list` returns `{groups:[{name,position}],sectionOrder}`.
- `sessions.subscribe` invalidates the list; `sessions.messages.subscribe`
  binds the current conversation observer. `session.message`, `chat`, status,
  and session-change events trigger authoritative bounded history reads.
  Ten-second polling recovers missed invalidations. Closing unsubscribes the
  message observer. Reconnect uses a new operator binding, not the Node client.
- `chat.history` reads 50 messages / 128 KiB at a time. Older messages use the
  returned opaque `olderCursor`. User/assistant text blocks render as native
  Markdown (including code). Its block adapter uses native Text primitives
  because the embedded renderer lacks the optional RichText layout interface.
  Tool payloads/thinking blocks are not rendered.
  Remote/local images and external math/diagram APIs are disabled.
- `chat.send` includes the selected key, existing session ID and a random
  idempotency key. No mutation is automatically replayed on reconnect. An
  unconfirmed send keeps its draft; explicit retry of identical text to the same
  session reuses the idempotency key. Changed text is a new message.
- The controller retains its session-model RPC contracts, but the chat view
  does not expose a model-change action for an existing session. Model selection
  is available only in the independent new-session form below.
- The operator adapter checks current authenticated read/write grants and fences
  each operation to its original socket. It does not request new grants,
  enable Talk, alter connection settings, or borrow Node capabilities.

Unavailable scopes/actions, lost connections, history errors and uncertain sends
are visible. Session identity replacement/removal disables actions until the user
selects a current row again. Sending, model mutation, and an in-flight Talk action block session switching.
An established Talk does not lock browsing; selection never retargets speech. Late callbacks are fenced by view and selection epochs.

## Talk

Refs #115. One touch action resolves the selected existing session and current
Talk generation when activated. With no Talk it uses the established call/start
path, copying assistant 1 preferences without creating a text session or changing
stored defaults. With Talk elsewhere it submits the existing device-local
handoff: audible confirmation, close/create and recovery on failed target setup.
The acceptance receipt is not completion. Pending, completed, recovered and failed
outcomes are observed separately. No public stop/start actions are chained.

The selected transcript and live voice target are distinct. Browsing another
session does not move speech; the live target remains visible, and only its
matching transcript receives transient captions. Actual target/generation changes
(including external transfer) select the new target and clear stale history.
Temporary metadata gaps never fall back to another transcript. Selecting the
already active target shows “Talk active”; pressing it cannot hang up, duplicate
or redundantly transfer the call. Explicit Stop and microphone controls remain
separate. Avatar navigation keeps the same activation running.

Start/transfer validate the selected session incarnation on the exact operator
socket. Generation fences reject a call replaced during lookup, and the manager's
existing reservation prevents parallel starts/transfers. Target identity is
rechecked before transfer teardown and target opening; recovery remains available
when it changes. Failed setup does not report an active call. View/selection epochs
reject stale callbacks; hiding/closing the app never stops an established Talk.
A covered app resumes its operator observer when shown again after avatar
navigation or call teardown; a retired frame cannot reopen a removed app.

The Talk protocol accepts `sessionKey`, not an expected session ID. External resets
racing the final create request remain governed by the Gateway's Talk lifecycle;
preflight checks cannot make this protocol interval atomic.

## Verification

Focused controller tests cover uncertain send/retry identity, in-flight switching,
late acknowledgment after close, drafts by session, Talk stop fencing, group/history
wire shapes, session replacement, and filtering non-text blocks. Adapter tests
cover separate Node authority, scopes, socket replacement, and content-free events.
Existing Talk and native GUI tests remain required. A successful build alone does
not prove real voice/audio behavior; device evidence and remaining limits belong
in the issue/PR report for the exact tested commit.

## Compact touch layout

The chat app uses the complete native viewport without a settings-page frame.
The session sidebar uses compact text rows, and can still be hidden or folded.
A single-line session/model title leaves the remaining height for the vertically
scrollable conversation. User text is right-aligned on blue panels; assistant
Markdown is left-aligned on contrasting dark panels, with explicit role labels.
The fixed-height composer and Send control share a baseline. The app contracts
above the on-screen keyboard while editing, keeping the composer visible. Clipboard controls
and oldest/latest navigation buttons are omitted; drag the history itself to
scroll, reaching the top fetches older messages. New messages follow the tail
only while the reader is already there; changing sessions opens its latest page.
The native Markdown adapter reuses the cached parser without returning the
upstream document toolbar or its reserved first-line spacing.

## Message ordering and time

History retains its authoritative oldest-to-newest transcript order. Current
Talk captions follow the loaded history; initial selection opens at the bottom.
Tail-follow also tracks growing live captions, but does not pull a reader away
from older messages. Headers show role plus date/time in the configured device
timezone. Gateway millisecond timestamps and ISO import timestamps are accepted;
unknown dates are omitted. Live captions retain their first-received time when
a provisional contribution becomes final.

## Session status text colors

Sidebar labels use the Gateway's authoritative unread and hasActiveRun fields.
Unread is muted turquoise (#6ED4CB); working is warm orange (#E6B46A) and
takes priority when both apply. Group titles and ordinary rows retain the theme.
Status follows the existing event invalidations and ten-second recovery poll.

Opening a session does not immediately clear unread: a successful history
read and display at the newest end are required. Read acknowledgements use
the existing operator sessions.patch scope, expected session identity and
conditional expectedMarkedUnreadAt. View/epoch/revision fencing rejects stale
display callbacks; each revision is attempted only once. Flags remain server
authoritative after ack; failures remain visible and never optimistically clear
unread. No read acknowledgement is sent for another selected session or while
the reader remains above the newest loaded messages.

## Talk control placement

The session-bound Talk start/stop control lives at the bottom right, immediately
after Send in the composer row. It remains there for start, active and stopping
states, including when the keyboard raises the composer. Existing callbacks,
labels and availability/teardown fences are unchanged.

The composer input and its Send/Talk actions are 72px high (previously 44px).
Input/placeholder use 22px type; action labels are 22px bold, with 20px
horizontal padding and a 112px minimum target width. The existing shared muted
teal action color is retained; compact top-toolbar controls remain unchanged.

## Live Talk message backgrounds

Only transient Talk captions use the live palette (assistant: muted deep teal
#203A3D, user: muted blue #283B4B). Authoritative persisted history retains the
existing charcoal/slate panels, even when that history originated from speech.
Provenance is carried explicitly by the history/caption adapter rather than
inferred from role, message text or provisional/final status. Role alignment,
timestamps, typography and message padding remain unchanged.

The top toolbar starts with Home at the far left, then Sessions, Refresh and
New session. Refs #121: neither the idle nor the live-Talk chat view exposes an
on-screen microphone-mute action or an existing-session model picker. Removed
actions leave no placeholder targets or extra footer controls. Hardware microphone
muting, input gating, Talk start/transfer/hang-up and session browsing are unchanged.
A read-only Talk state remains visible even while browsing a different session;
the muted label describes the microphone, not an ended conversation. The
new-session form retains its separate model/effort choices.

## Creating independent sessions

Refs #120. The touch toolbar exposes **New session** even when no session is
selected. The creation form uses the connected operator's default agent from
`agents.list`; if agent selection is required or no default is accessible, it
does not guess. `models.list({agentId,includeDetails:true})` provides current
models, availability/manual-selection flags, per-model `thinkingLevels` and
defaults. Agent defaults are shown explicitly. Missing effort metadata exposes
only the default, never a hard-coded list. Changing models preserves an explicit
effort selection; unsupported combinations are rejected rather than substituted.

An optional message distinguishes **Create empty session** from **Create and
send**. The app submits `sessions.create` with a random explicit dashboard key,
an idempotency key, the agent, and only the selected model/thinking overrides.
The optional initial message is part of the same request; no separate send or
voice call is started. Creation requires the existing operator write grant;
catalog reads use the existing read grant. Older/unsupported APIs fail visibly.

Before dispatch, an owner-only, atomically replaced and synced local journal
stores the pending request, including its optional draft. Fields freeze after
submission. Double taps are serialized. Explicit retries, including after app
close or process restart, reuse the exact key, idempotency key and payload.
Reconnect never automatically replays a mutation. Invalid/corrupt or unwritable
journal state blocks creation. The journal is removed only after a confirmed
receipt. Unconfirmed/rejected requests remain frozen and retryable; navigating
back does not discard them or manufacture a new request.

Only a matching receipt with a non-empty session incarnation is adopted. The
session is inserted, selected and loaded through the existing history observer.
Run acceptance and initial-run failure/unconfirmed state are distinct. A
returned model/effort mismatch is visible, not presented as the chosen settings
being applied. Stale list reads cannot overwrite a newly selected session.
A late receipt after leaving the view cannot retarget that retired view.
Creating a text session never starts, stops or transfers Live Talk.

Controller tests cover empty creation, dynamic choices, invalid/unavailable
selections, oversized messages, double taps, immutable uncertain retries,
wrong receipts, initial-run failure, late replies, unchanged Talk, and journal
restart/recovery boundaries. Native layout tests cover English/German forms and
model/effort pickers at normal and keyboard-contracted sizes. Hardware evidence
and platform-specific test limitations belong to the PR for the tested commit.


A short, non-interactive creation receipt absorbs the second tap across the
form-to-conversation transition. Selection/send/Talk callbacks are fenced during
this interval; history still loads and ordinary browsing resumes automatically.
The pending journal budget accounts for JSON escaping of the full allowed draft.
The avatar-bound Talk transcript does not expose a second creation form or own
the main app's pending journal; session creation remains in the independent app.
