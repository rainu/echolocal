//go:build !board_biscuit

package clawtalk

import (
	"encoding/json"
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
	sharedcomponent "github.com/ygelfand/libcountertop/pkg/runtime/component"
)

func TestLifecycleExposureDiscoverySnapshotsAndPrivateEvents(t *testing.T) {
	var events []sharedcomponent.Event
	l := newLifecycleExposure(func(e sharedcomponent.Event) { events = append(events, e) })
	m := &Manager{lifecycle: l}
	snapshot := func(want bool) {
		t.Helper()
		// New entity registries model API rebuild/reconnection. State replay is not
		// a transition and never fabricates historical start/end events.
		registry := esphome.NewEntities()
		if err := registry.Add(m.Entities()...); err != nil {
			t.Fatal(err)
		}
		states := registry.States()
		if len(states) != 1 || states[0].Object != "openclaw_talk_active" {
			t.Fatalf("states: %+v", states)
		}
		var state struct{ State bool }
		if err := json.Unmarshal(states[0].Value, &state); err != nil {
			t.Fatal(err)
		}
		if state.State != want {
			t.Fatalf("state = %v want %v", state.State, want)
		}
	}
	snapshot(false)
	l.changed(false)
	if len(events) != 0 {
		t.Fatal("initial false emitted end")
	}
	l.changed(true)
	l.changed(true)
	snapshot(true)
	snapshot(true)
	if len(events) != 1 || events[0].Name != TalkStartedEvent {
		t.Fatalf("events: %+v", events)
	}
	l.changed(false)
	l.changed(false)
	snapshot(false)
	if len(events) != 2 || events[1].Name != TalkEndedEvent {
		t.Fatalf("events: %+v", events)
	}
	for _, e := range events {
		if len(e.Data) != 0 {
			t.Fatal("lifecycle must not contain identifiers or content")
		}
	}
	// Process restart starts inactive, without claiming a clean end happened.
	restarted := newLifecycleExposure(
		func(sharedcomponent.Event) { t.Fatal("restart replayed event") },
	)
	if restarted.sensor.Get() {
		t.Fatal("stale active state")
	}
}
