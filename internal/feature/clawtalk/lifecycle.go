//go:build !board_biscuit

package clawtalk

import (
	esphome "github.com/ygelfand/go-esphome-device"
	sharedcomponent "github.com/ygelfand/libcountertop/pkg/runtime/component"
)

const (
	TalkStartedEvent = "esphome.echolocal_talk_started"
	TalkEndedEvent   = "esphome.echolocal_talk_ended"
)

// lifecycleExposure contains only a readiness boolean. Native entity discovery
// and state subscription replay its current value, never historical events.
// The controller serializes changed calls, including across activations.
type lifecycleExposure struct {
	sensor *esphome.BinarySensor
	emit   func(sharedcomponent.Event)
}

func newLifecycleExposure(emit func(sharedcomponent.Event)) *lifecycleExposure {
	return &lifecycleExposure{
		sensor: &esphome.BinarySensor{Base: esphome.Base{
			ObjectID: "openclaw_talk_active",
			Name:     "OpenClaw Talk active",
			Icon:     "mdi:account-voice",
		}},
		emit: emit,
	}
}

func (l *lifecycleExposure) changed(active bool) {
	if l.sensor.Get() == active {
		return
	}
	l.sensor.Set(active)
	name := TalkEndedEvent
	if active {
		name = TalkStartedEvent
	}
	l.emit(sharedcomponent.Event{Name: name})
}

func (m *Manager) Entities() []esphome.Entity {
	return []esphome.Entity{m.lifecycle.sensor}
}
