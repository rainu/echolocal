//go:build !board_biscuit

package localvideo

import (
	"errors"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
)

func TestVideoEntryPointsStopTalkBeforeLoading(t *testing.T) {
	for _, entry := range []string{"speaker", "video", "web", "playlist"} {
		t.Run(entry, func(t *testing.T) {
			p := &fakePlayer{state: "idle"}
			r := newReceiver(p, &fakeVolume{}, func() error {
				p.calls = append(p.calls, "talk-released")
				return nil
			})
			raw := "https://www.youtube.com/watch?v=zsRMl4Yv730"
			switch entry {
			case "speaker":
				handled, err := r.speaker(
					esphome.MediaCommand{
						HasMediaURL: true,
						MediaURL:    raw,
						HasCommand:  true,
						Command:     esphome.MediaPlayerPlay,
					},
				)
				if !handled || err != nil {
					t.Fatal(handled, err)
				}
			case "video":
				if err := r.Command(
					esphome.MediaCommand{HasMediaURL: true, MediaURL: raw},
				); err != nil {
					t.Fatal(err)
				}
			case "web":
				w := httptest.NewRecorder()
				r.handler.ServeHTTP(
					w,
					httptest.NewRequest(
						"POST",
						"/",
						strings.NewReader(`{"action":"load","url":"`+raw+`"}`),
					),
				)
				if w.Code != 204 {
					t.Fatal(w.Code, w.Body.String())
				}
			case "playlist":
				if err := r.Command(
					esphome.MediaCommand{
						HasMediaURL: true,
						MediaURL:    `["` + raw + `","https://example.com/next.mp4"]`,
					},
				); err != nil {
					t.Fatal(err)
				}
			}
			if !reflect.DeepEqual(p.calls, []string{"stop", "talk-released", "load"}) {
				t.Fatal(p.calls)
			}
		})
	}
}

func TestVideoHandoffFailureDoesNotStartPlayback(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{}, func() error { return errors.New("talk_stop_timeout") })
	if err := r.Command(
		esphome.MediaCommand{HasMediaURL: true, MediaURL: "https://example.com/video.mp4"},
	); err == nil ||
		p.loaded != "" {
		t.Fatal("started before Talk released", err, p.calls)
	}
	p.state = "paused"
	p.calls = nil
	if err := r.Command(
		esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerPlay},
	); err == nil ||
		p.loaded != "" {
		t.Fatal("resumed before Talk released", err, p.calls)
	}
}

func TestVideoNonStartingCommandsDoNotEndTalk(t *testing.T) {
	p := &fakePlayer{state: "playing"}
	stopped := 0
	r := newReceiver(p, &fakeVolume{}, func() error { stopped++; return nil })
	for _, c := range []esphome.MediaCommand{
		{HasCommand: true, Command: esphome.MediaPlayerPause},
		{HasCommand: true, Command: esphome.MediaPlayerStop},
		{HasCommand: true, Command: esphome.MediaPlayerMute},
		{HasVolume: true, Volume: .5},
		{HasMediaURL: true, MediaURL: "file:///invalid"},
		{HasMediaURL: true, MediaURL: "https://youtu.be/invalid"},
		{HasMediaURL: true, MediaURL: "https://example.com/video.mp4", Announcement: true},
	} {
		_ = r.Command(c)
	}
	if stopped != 0 {
		t.Fatal("interrupted Talk without video start", stopped)
	}
	if handled, err := r.speaker(
		esphome.MediaCommand{HasMediaURL: true, MediaURL: "https://example.com/audio.wav"},
	); handled ||
		err != nil {
		t.Fatal("ordinary audio intercepted", handled, err)
	}
	if stopped != 0 {
		t.Fatal(stopped)
	}
}

func TestVideoResumeAndToggleWaitForTalk(t *testing.T) {
	for _, command := range []esphome.MediaPlayerCommand{esphome.MediaPlayerPlay, esphome.MediaPlayerToggle} {
		p := &fakePlayer{state: "paused"}
		r := newReceiver(
			p,
			&fakeVolume{},
			func() error { p.calls = append(p.calls, "talk-released"); return nil },
		)
		if err := r.Command(esphome.MediaCommand{HasCommand: true, Command: command}); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(p.calls, []string{"talk-released", "play"}) {
			t.Fatal(p.calls)
		}
	}
}
