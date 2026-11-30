# OpenClaw conversation tool activity

The native conversation uses the existing operator-bound `chat.history` read.
It does not read transcript files, use Node authority, widen RPC scopes, or
subscribe to raw agent/tool payloads.

## Display contract

- `messages` supply chronological text and supported tool-call/result blocks.
  Results update the original call by provider call ID within the user turn.
  Consecutive calls share a collapsed group; visible messages separate groups.
- `activity[{messageId, items}]` supplies the Gateway's display titles,
  visibility and canonical outcomes. An explicitly empty projection hides
  that message's tools. Unpaired history calls have an unknown outcome.
- `inFlightRun.events` supplies live tool snapshots through the same authorized
  read. Existing content-free notifications trigger a debounced refresh.
  Native item-only tool snapshots are supported, including item IDs when no
  separate provider call ID is supplied. Suppressed internal items do not hide
  a separate visible canonical item for the same call. Starts/updates are running; result flags and canonical item outcomes preserve
  failures, blocked approvals and skipped calls. Missing snapshots never imply
  success. Saved history replaces transient entries without duplicate cards.
- Supported aliases include `toolCall`, `tool_call`, `tool_use`,
  `toolResult`, `tool_result`, and result-role envelopes. The known projected
  `openclaw.nested-tool.v1` custom record renders its supported content blocks,
  never the raw custom details. Unknown custom records remain hidden.
- Overlapping history pages replace matching durable message IDs in place,
  so a paged prefix cannot shadow an updated call or its visibility projection.

## Detail boundary

Only supported call arguments and plain-text result blocks are displayed.
Reasoning, replay metadata, arbitrary result details, media bodies, partial
argument JSON, and private `sessions_yield.message` context are not rendered.
The Gateway remains authoritative for access and visibility; unsupported or
withheld details remain explicitly unavailable. Older servers without a
canonical outcome do not receive a fabricated success state.

An additional presentation filter redacts credential-shaped argument keys,
common credential assignments, bearer values, PEM private keys, URL userinfo,
and URL queries. Serialized base64/blob/PCM and media data URLs are omitted. This is defense in depth, not a general secret detector or a
replacement for server-side authorization/redaction. No omitted detail is
recovered from another source.

Details are plain wrapped text (no embedded widgets or active links), limited
to 24,000 bytes per field with an explicit truncation marker. Nested JSON depth
is bounded. Each expanded item has a 200-pixel native scroll viewport. Group
and item disclosure state are independent, preserved across refreshes and
cleared on session-incarnation changes. While a tool group is open, live
refreshes do not re-enable tail following and interrupt detail reading.

## Checks

`internal/openclaw/chatapp/tools_test.go` covers chronology, pairing, aliases,
live-to-history replacement, reused call IDs, canonical outcomes, nested
projected content, visibility, redaction, Unicode limits, pagination and session
reset. `internal/feature/gui/clawapp_tools_test.go` exercises both disclosure
levels, refresh, long-result scrolling and composer reachability at touchscreen
sizes in English and German. Device deployment and physical/runtime checks
must be reported separately for the exact candidate commit.
