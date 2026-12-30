package networkmedia

import (
	"bytes"
	"encoding/binary"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
)

// Exercise the actual URL player and its UI-facing source, not only a mock
// Load call. A synthetic in-memory PCM container avoids SMB/decoder hardware
// dependencies; it does not claim to test a real video picture or network share.
func TestNetworkVideoUIFacingIdentity(t *testing.T) {
	var wav bytes.Buffer
	wav.WriteString("RIFF")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(36+4096))
	wav.WriteString("WAVEfmt ")
	for _, value := range []any{uint32(16), uint16(1), uint16(2), uint32(48000), uint32(192000), uint16(4), uint16(16)} {
		_ = binary.Write(&wav, binary.LittleEndian, value)
	}
	wav.WriteString("data")
	_ = binary.Write(&wav, binary.LittleEndian, uint32(4096))
	wav.Write(make([]byte, 4096))
	output := &labelOutput{sources: make(chan playback.Source, 4), failures: make(chan error, 4)}
	client := &http.Client{Transport: titleRoundTrip(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    200,
			Header:        http.Header{"Content-Type": []string{"audio/wav"}},
			Body:          io.NopCloser(bytes.NewReader(wav.Bytes())),
			ContentLength: int64(wav.Len()),
			Request:       r,
		}, nil
	})}
	direct := urlplayer.New(urlplayer.Options{HTTP: client, Output: output, Screen: true})
	source := configured(t)
	player := Wrap(direct, source, NewTransport(source, nil))
	defer player.Stop()
	for _, tc := range []struct{ raw, title, want string }{
		{"smb://media/folder/First%20movie.mp4", "Video", "First movie.mp4"},
		{"smb://media/folder/旅行.mp4", "", "旅行.mp4"},
		{"smb://media/folder/movie.mp4", "A meaningful movie", "A meaningful movie"},
	} {
		if err := player.Load(
			cast.Media{ContentID: tc.raw, Metadata: cast.Metadata{Title: tc.title}},
			0,
			true,
		); err != nil {
			t.Fatal(err)
		}
		select {
		case s := <-output.sources:
			if got := s.Showing(); got.Title != tc.want || got.Art != "" || got.Artist != "" {
				t.Fatalf("unexpected UI-facing identity: %+v", got)
			}
		case <-output.failures:
			t.Fatal("synthetic decoder failed")
		case <-time.After(5 * time.Second):
			t.Fatal("UI-facing source was not published")
		}
		if err := player.Stop(); err != nil {
			t.Fatal(err)
		}
		if s := player.Snapshot(); s.State != "idle" {
			t.Fatalf("stop state = %s", s.State)
		}
	}
}

type titleRoundTrip func(*http.Request) (*http.Response, error)

func (f titleRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type labelOutput struct {
	sources  chan playback.Source
	failures chan error
}

func (o *labelOutput) Play(s playback.Source)                       { o.sources <- s }
func (o *labelOutput) Failed(e error)                               { o.failures <- e }
func (*labelOutput) Attend(*playback.Session)                       {}
func (*labelOutput) Stop(playback.Source)                           {}
func (*labelOutput) Handoff(playback.Source)                        {}
func (*labelOutput) Pause(playback.Source)                          {}
func (*labelOutput) Resume(playback.Source)                         {}
func (*labelOutput) Changed(playback.Source)                        {}
func (*labelOutput) Position(playback.Source) (time.Duration, bool) { return 0, false }
func (*labelOutput) Behind(playback.Source) time.Duration           { return 0 }
