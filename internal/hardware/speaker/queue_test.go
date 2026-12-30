package speaker

import (
	"testing"

	"github.com/ygelfand/echolocal/internal/config"
)

func TestDuckingQueuedAudioNeverPlaysSilence(t *testing.T) {
	const periods = 200

	p := newTestPlayer()
	queued := make([]int16, period*Channels*periods)
	for i := range queued {
		queued[i] = 1000
	}
	p.engine.Push(config.StreamMedia, queued)

	ducked := make(chan struct{})
	go func() {
		defer close(ducked)
		for range periods {
			p.engine.Duck(config.StreamMedia, .5)
		}
	}()

	for range periods / 2 {
		out := played(t, p)
		for _, sample := range out {
			if sample == 0 {
				t.Fatal("silence played while audio was queued")
			}
		}
	}
	<-ducked
}

// Upstream linear bus gain must affect queued and future
// media, without replacing the fork's voice-lane interruption handling.
func TestLaneDuckingAppliesAtMixTimeAndCanBeReleased(t *testing.T) {
	p := newTestPlayer()
	p.engine.Ramp = 0
	p.engine.Push(config.StreamMedia, []int16{1000, 1000})
	p.engine.Duck(config.StreamMedia, .5)
	want := int16(500)
	got := played(t, p)
	if got[0] != want || got[1] != want {
		t.Fatalf("queued media = %v, want %d on both channels", got[:2], want)
	}
	p.engine.Push(config.StreamMedia, []int16{1000, 1000})
	got = played(t, p)
	if got[0] != want || got[1] != want {
		t.Fatalf("new media = %v, want %d on both channels", got[:2], want)
	}
	p.engine.Duck(config.StreamMedia, 1)
	p.engine.Push(config.StreamMedia, []int16{1000, 1000})
	got = played(t, p)
	if got[0] != 1000 || got[1] != 1000 {
		t.Fatalf("released media = %v, want 1000 on both channels", got[:2])
	}
}
