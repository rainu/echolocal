package speaker

import (
	"encoding/binary"
	"testing"

	"github.com/ygelfand/echolocal/internal/config"
)

func TestRescalingWhatIsQueuedNeverPlaysSilence(t *testing.T) {
	const periods = 200

	p := newTestPlayer()
	queued := make([]int16, period*Channels*periods)
	for i := range queued {
		queued[i] = 1000
	}
	p.bus.Push(config.StreamMedia, queued)

	ducked := make(chan struct{})
	go func() {
		defer close(ducked)
		for range periods {
			p.Adjust(func(queued []int16) {
				for i := range queued {
					queued[i] = 500
				}
			})
		}
	}()

	buf := make([]byte, period*Channels*2)
	for range periods / 2 {
		p.fill(buf)
		for at := 0; at < len(buf); at += 2 {
			if int16(binary.LittleEndian.Uint16(buf[at:])) == 0 {
				t.Fatal("silence played while audio was queued")
			}
		}
	}
	<-ducked
}

// Test the merged lane adapter: upstream gain must affect queued and future
// media, without replacing the fork's voice-lane interruption handling.
func TestLaneDuckingAppliesAtMixTimeAndCanBeReleased(t *testing.T) {
	p := newTestPlayer()
	lane := p.Lane(config.StreamMedia)
	p.bus.Push(config.StreamMedia, []int16{1000, 1000})
	lane.Duck(.5)
	want := int16(1000 * gainFor(p.Output(), .5))
	got := played(t, p)
	if got[0] != want || got[1] != want {
		t.Fatalf("queued media = %v, want %d on both channels", got[:2], want)
	}
	p.bus.Push(config.StreamMedia, []int16{1000, 1000})
	got = played(t, p)
	if got[0] != want || got[1] != want {
		t.Fatalf("new media = %v, want %d on both channels", got[:2], want)
	}
	lane.Duck(1)
	p.bus.Push(config.StreamMedia, []int16{1000, 1000})
	got = played(t, p)
	if got[0] != 1000 || got[1] != 1000 {
		t.Fatalf("released media = %v, want 1000 on both channels", got[:2])
	}
}
