# OpenClaw Talk lifecycle in Home Assistant

Refs #110.

EchoLocal sends lifecycle events and a current-state binary sensor over the
device's existing authenticated ESPHome connection. Home Assistant's built-in
ESPHome integration is sufficient; no HACS companion, MQTT broker, extra
OpenClaw permission, or new credential is needed. Existing voice assistants
and [Talk actions](homeassistant-talk.md) are unchanged.

## Discovery and permissions

After updating the device, find **OpenClaw Talk active** under its ESPHome
device. Its stable object ID is `openclaw_talk_active`; Home Assistant assigns
the final entity ID (copy it rather than guessing its device prefix).
The sensor is enabled by default and read-only.

The built-in ESPHome integration accepts native events under the
`esphome.*` namespace and adds the originating device ID. Its separate
**Allow the device to perform Home Assistant actions** option controls service
calls, not these events; this feature does not require enabling service calls.

| Event type | Meaning |
| --- | --- |
| `esphome.echolocal_talk_started` | A Talk became ready: transport and audio have opened successfully. |
| `esphome.echolocal_talk_ended` | That ready activation finished and released its voice resources. |

Home Assistant adds `device_id` to each event. EchoLocal sends no other event
data: no audio, transcripts, prompts, routing/session identifiers or provider
diagnostics. Filter by the actual ESPHome device ID when several devices exist.

## Lifetime and reconnection

All on-device, wake-word, web, Node tool and HA starts use the same controller.
A requested/connecting Talk is not active. Failed or cancelled setup emits
neither start nor end. Repeated Stop and late callbacks do not duplicate events.
Mute, speaking/listening and agent activity are not new Talks.

Normal hang-up, end phrase, inactivity timeout, cancellation and terminal
transport/provider failure all end the ready activation. A recoverable transport
interruption stays part of the same logical Talk during its finite retry budget:
successful recovery emits no second start; exhaustion ends it once. A session
transfer retires the old voice activation and opens a new one, so it produces
end/start only if the replacement actually becomes ready.

The binary sensor starts off on process startup and is replayed with the current
value on every native state subscription, including reconnect while Talk is
active. Historical bus events are **not** queued/replayed. HA marks the entity
unavailable when its ESPHome connection is lost; that means **unknown**, not an
observed clean end. A crash cannot send an end event. After a device restart the
new off snapshot removes the old active state without inventing a clean-end event.
A HA-only disconnect/reconnect during an ongoing Talk recovers on, not a new
start. Event delivery is best effort, not a durable exactly-once message queue.

## Automation examples

Use the actual ESPHome device ID below. These two triggers are suitable for
separate automations that save/mute a media player and restore its saved state:

```yaml
# Start automation trigger
triggers:
  - trigger: event
    event_type: esphome.echolocal_talk_started
    event_data:
      device_id: YOUR_ESPHOME_DEVICE_ID
```

```yaml
# End automation trigger
triggers:
  - trigger: event
    event_type: esphome.echolocal_talk_ended
    event_data:
      device_id: YOUR_ESPHOME_DEVICE_ID
```

For recovery from missed events or HA restarts, prefer an idempotent desired-state
automation based on the sensor (replace the example entity ID):

```yaml
triggers:
  - trigger: state
    entity_id: binary_sensor.YOUR_DEVICE_openclaw_talk_active
    to: "on"
    id: active
  - trigger: state
    entity_id: binary_sensor.YOUR_DEVICE_openclaw_talk_active
    to: "off"
    id: inactive
  - trigger: homeassistant
    event: start
    id: reconcile
```

In its actions, read the current sensor: `on` means save/mute if not already
saved; `off` means restore only if a saved state exists. Keep the saved media
state in a suitable persistent helper/scene for your player, and serialize the
automation (`mode: queued`) so fast end/start transitions cannot race a restore.
Do not overwrite the saved pre-Talk state on repeated reconciliation.
`unknown`/`unavailable` requires an explicit policy (for example a bounded
restore timeout); do not treat it as evidence that Talk ended cleanly.
On HA startup the ESPHome entity may still be unavailable: the later on/off
snapshot triggers reconciliation once it is known. Do not depend on observing
a particular off-to-on transition during reconnect.
