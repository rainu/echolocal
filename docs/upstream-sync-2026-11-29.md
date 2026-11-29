# Upstream integration snapshot

Refs #111.

- EchoLocal upstream: `ygelfand/echolocal@db01f7ff1f12fc8542912f458dc4943795dba81a`.
- Fork base: `0137f953d0de15c069c7aaa39b528f63e8e04414`.
- The companion library merges upstream `6d51cf87b4b9fb72e4b0da2befc8240669903528`, the dependency snapshot required by that EchoLocal revision, into the existing fork. It does not import later, unrelated library timer changes.
- The Go replacement remains a concrete published `rainu/libcountertop` module version, not a local checkout.

## Compatibility decisions

Keep the fork's OpenClaw activation routes and pending-start accounting while carrying upstream wake-detection scores and verification metadata through the Home Assistant path. Home Assistant-only known-voice verification stays out of alternate assistant routes.

Combine dynamic video picture dimensions and animation offsets with the fork's screen-saver viewport boundaries. Keep native decoding, immutable playback snapshots, silent screen-saver playback, avatar configuration/reset, Files/WebDAV, SMB and the existing YouTube account/site integrations. Restore the fork's Cast settings page alongside the new DIAL page.

Settings metadata accepts both upstream `domain.setting.name.help/example` keys and the fork's existing optional guidance keys. Render guidance once and retain explicit reset controls. Clone the newly introduced calendar color map rather than allowing a returned settings snapshot to mutate stored configuration.

## Settings and rollout notes

Upstream replaces the legacy calendar `span` selector with day/week/month views, opening behavior, colors, weather and week-start controls. Legacy calendar entities still load, but `span` no longer selects a range: the upstream default opens the month view. Users wanting a week should choose that opening/view explicitly. A synthetic legacy-file load/save/reload regression verifies this behavior without losing fork avatar settings.

Other new service settings are additive. Existing OpenClaw stores and device settings are not rewritten by this PR. The new Dutch catalogue includes English fallback entries for fork-specific strings; a few previously missing entries in other languages also use explicit English fallback. Existing translated fork controls remain available.

This is a source integration candidate, not a deployment. No device install, restart, conversation, touch, audio or live-service smoke test is implied by host tests or an Athena cross-build. Hardware behavior, paired integrations and rollback compatibility must be checked separately before any later rollout. In particular, do not downgrade a newly written settings file blindly after enabling new service options.
