//go:build !board_biscuit

package localvideo

import (
	esphome "github.com/ygelfand/go-esphome-device"
	"testing"
)

func TestNativeVersusLegacyAccountRouting(t *testing.T) {
	for _, state := range []string{"connected", "linking", "checking", "error", "disconnected", "expired", "future"} {
		for _, native := range []bool{false, true} {
			want := !native && state != "disconnected" && state != "expired"
			if got := browserRoute(state, native); got != want {
				t.Fatal(state, native, got, want)
			}
		}
	}
}

func TestNativeSpeakerControlsAndOrdinaryAudioHandoff(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	if err := r.Command(esphome.MediaCommand{HasMediaURL: true, MediaURL: "https://youtu.be/4Sdxpry5pp4"}); err != nil {
		t.Fatal(err)
	}
	r.nativeActive = func() bool { return p.state == "playing" || p.state == "paused" }
	handled, err := r.speaker(esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerPause})
	if !handled || err != nil || p.state != "paused" {
		t.Fatal(handled, err, p.state)
	}
	handled, err = r.speaker(esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerPlay})
	if !handled || err != nil || p.state != "playing" {
		t.Fatal(handled, err, p.state)
	}
	handled, err = r.speaker(esphome.MediaCommand{HasMediaURL: true, MediaURL: "https://example.com/song.mp3"})
	if handled || err != nil || p.state != "idle" {
		t.Fatal("native playback survived regular media handoff", handled, err, p.state)
	}
}
