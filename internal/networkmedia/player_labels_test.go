package networkmedia

import (
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
)

type labelPlayer struct {
	media cast.Media
	state urlplayer.Snapshot
}

func (p *labelPlayer) Load(m cast.Media, _ time.Duration, _ bool) error {
	p.media = m
	p.state = urlplayer.Snapshot{State: "playing", Seekable: true}
	return nil
}
func (p *labelPlayer) Snapshot() urlplayer.Snapshot { return p.state }
func (p *labelPlayer) Play() error                  { p.state.State = "playing"; return nil }
func (p *labelPlayer) Pause() error                 { p.state.State = "paused"; return nil }
func (p *labelPlayer) Stop() error {
	p.state = urlplayer.Snapshot{State: "idle"}
	p.media = cast.Media{}
	return nil
}
func (p *labelPlayer) Seek(time.Duration) error { return nil }

func TestNetworkVideoFilenameReproduction(t *testing.T) {
	backend := &labelPlayer{}
	store := configured(t)
	player := Wrap(backend, store, NewTransport(store, nil))
	for _, name := range []string{"First movie.mp4", "Second movie.mp4"} {
		if err := player.Load(
			cast.Media{
				ContentID: "smb://media/folder/" + name,
				Metadata:  cast.Metadata{Title: "Video"},
			},
			0,
			true,
		); err != nil {
			t.Fatal(err)
		}
		if got := backend.media.Metadata.Title; got != name {
			t.Fatalf("title = %q, want %q", got, name)
		}
	}
}

func TestNetworkVideoTitles(t *testing.T) {
	store := configured(t)
	backend := &labelPlayer{}
	p := Wrap(backend, store, NewTransport(store, nil))
	long := strings.Repeat("映", 200) + ".mp4"
	cases := []struct{ name, raw, metadata, want string }{
		{"metadata", "smb://media/folder/movie.mp4", "A meaningful movie", "A meaningful movie"},
		{
			"unicode metadata",
			"smb://media/folder/movie.mp4",
			"Über den Wolken – 日本語 🎬",
			"Über den Wolken – 日本語 🎬",
		},
		{"whitespace", "smb://media/movie.mp4", "  A   movie  ", "A movie"},
		{"missing metadata", "smb://media/folder/My%20movie.mp4", "", "My movie.mp4"},
		{"placeholder", "smb://media/folder/movie.mp4", "Network video", "movie.mp4"},
		{
			"unicode file",
			"smb://media/旅行/Über%20den%20Wolken%20日本語.mp4",
			"Video",
			"Über den Wolken 日本語.mp4",
		},
		{
			"long metadata",
			"smb://media/movie.mp4",
			strings.Repeat("映", 200),
			strings.Repeat("映", 159) + "…",
		},
		{"long file", "smb://media/" + long, "", strings.Repeat("映", 159) + "…"},
		{"absolute metadata", "smb://media/movie.mp4", "/private/movies/title.mp4", "movie.mp4"},
		{"windows metadata", "smb://media/movie.mp4", "C:\\private\\movie.mp4", "movie.mp4"},
		{
			"signed url",
			"smb://media/movie.mp4",
			"https://private.example/movie?token=synthetic-secret",
			"movie.mp4",
		},
		{"encoded url", "smb://media/movie.mp4", "https%3A%2F%2Fprivate.example", "movie.mp4"},
		{"userinfo", "smb://media/movie.mp4", "somebody@private.example", "movie.mp4"},
		{"query", "smb://media/movie.mp4", "signature=synthetic-secret", "movie.mp4"},
		{"fragment", "smb://media/movie.mp4", "movie#secret", "movie.mp4"},
		{"newline", "smb://media/movie.mp4", "Movie\nsecret", "movie.mp4"},
		{"bidi", "smb://media/movie.mp4", "Movie\u202esecret", "movie.mp4"},
		{"invalid utf8", "smb://media/movie.mp4", string([]byte{0xff}), "movie.mp4"},
		{
			"hidden unsafe suffix",
			"smb://media/movie.mp4",
			strings.Repeat("A", 200) + "/private",
			"movie.mp4",
		},
		{"hostname", "smb://media/movie.mp4", "Movie on SERVER.EXAMPLE", "movie.mp4"},
		{"share", "smb://media/movie.mp4", "videos", "movie.mp4"},
		{"username", "smb://media/movie.mp4", "reader", "movie.mp4"},
		{"password", "smb://media/movie.mp4", "synthetic-password", "movie.mp4"},
		{"unsafe filename", "smb://media/token=synthetic-secret.mp4", "", "Video"},
		{"private filename", "smb://media/server.example.mp4", "", "Video"},
		{"unsafe folder omitted", "smb://media/private/folder/movie.mp4", "", "movie.mp4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := cast.Media{ContentID: tc.raw, Metadata: cast.Metadata{
				Title: tc.metadata, Artist: "synthetic-password", Subtitle: "server.example",
				Images: []cast.Image{{URL: "https://private.example/?auth=synthetic-secret"}},
			}}
			if err := p.Load(m, 0, true); err != nil {
				t.Fatal(err)
			}
			if got := backend.media.Metadata; !reflect.DeepEqual(
				got,
				cast.Metadata{Title: tc.want},
			) {
				t.Fatalf("unexpected sanitized metadata: %#v", got)
			}
			if backend.media.ContentURL != "" ||
				!strings.HasPrefix(backend.media.ContentID, "https://smb.media.invalid/") {
				t.Fatal("internal URL contract changed")
			}
		})
	}
}

func TestNetworkVideoPlaylistIdentityAndControls(t *testing.T) {
	store := configured(t)
	backend := &labelPlayer{}
	p := Wrap(backend, store, NewTransport(store, nil))
	queue := localvideo.NewPlaylist(p)
	names := []string{"First movie.mp4", "旅行.mp4"}
	links := []string{"smb://media/folder/First%20movie.mp4", "smb://media/folder/旅行.mp4"}
	assertTitle := func(index int) {
		t.Helper()
		if got := backend.media.Metadata.Title; got != names[index] {
			t.Fatalf("title = %q", got)
		}
		s := queue.Snapshot()
		if s.PlaylistIndex != index+1 || s.PlaylistLength != 2 {
			t.Fatalf("wrong playlist position: %+v", s)
		}
	}
	if err := queue.LoadLinks(links); err != nil {
		t.Fatal(err)
	}
	assertTitle(0)
	if err := queue.Pause(); err != nil || queue.Snapshot().State != "paused" {
		t.Fatal("pause changed")
	}
	assertTitle(0)
	if err := queue.Play(); err != nil || queue.Snapshot().State != "playing" {
		t.Fatal("play changed")
	}
	if err := queue.Seek(time.Second); err != nil {
		t.Fatal("seek changed")
	}
	if err := queue.Next(); err != nil {
		t.Fatal(err)
	}
	assertTitle(1)
	if err := queue.Next(); err != localvideo.ErrNavigation {
		t.Fatal("queue boundary changed")
	}
	assertTitle(1)
	if err := queue.Previous(); err != nil {
		t.Fatal(err)
	}
	assertTitle(0)
	backend.state.Ended = true
	queue.Tick()
	assertTitle(1)
	backend.state.Ended = true
	queue.Tick()
	if backend.media.Metadata.Title != "" || queue.Snapshot().State != "idle" {
		t.Fatal("EOF left stale identity")
	}
	if err := queue.LoadLinks(links); err != nil {
		t.Fatal(err)
	}
	if err := queue.Stop(); err != nil {
		t.Fatal(err)
	}
	if backend.media.Metadata.Title != "" || p.Active() {
		t.Fatal("stop left stale identity")
	}
	if err := queue.LoadLinks(links); err != nil {
		t.Fatal(err)
	}
	backend.state.State = "error"
	queue.Tick()
	assertTitle(1)
	backend.state.State = "error"
	queue.Tick()
	if backend.media.Metadata.Title != "" || queue.Snapshot().State != "error" {
		t.Fatal("final error left stale identity")
	}
	// Read API remains URL/metadata-free; no credentials or private source data.
	handler := localvideo.New(queue)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	for _, forbidden := range []string{"smb:", "server.example", "synthetic-password", "private.example", "folder/"} {
		if strings.Contains(w.Body.String(), forbidden) {
			t.Fatal("private source identity in read API")
		}
	}
}

func TestNetworkVideoNonNetworkMediaUnchanged(t *testing.T) {
	store := configured(t)
	backend := &labelPlayer{}
	p := Wrap(backend, store, NewTransport(store, nil))
	for _, raw := range []string{"http://example.org/movie.mp4", "https://example.org/movie.mp4", "https://www.youtube.com/watch?v=dQw4w9WgXcQ"} {
		if err := p.Load(cast.Media{ContentID: "smb://media/old.mp4"}, 0, true); err != nil {
			t.Fatal(err)
		}
		want := cast.Media{
			ContentID: raw,
			Metadata: cast.Metadata{
				Title:  "Original label",
				Artist: "Artist",
				Images: []cast.Image{{URL: "https://example.org/art"}},
			},
		}
		if err := p.Load(want, time.Second, false); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(backend.media, want) || p.Active() {
			t.Fatal("non-network playback was modified")
		}
	}
	for _, raw := range []string{"smb://user:password@server.example/videos/movie.mp4", "smb://media/../private.mp4", "smb://media/movie.mp4?token=secret", "https://smb.media.invalid/movie.mp4"} {
		previous := backend.media
		if err := p.Load(cast.Media{ContentID: raw}, 0, true); err == nil {
			t.Fatal("unsafe request accepted")
		}
		if !reflect.DeepEqual(previous, backend.media) {
			t.Fatal("rejected request replaced current media")
		}
	}
}

func TestNetworkSeekRefusalKeepsControlsAndSanitizesDiagnostic(t *testing.T) {
	store := configured(t)
	backend := &labelPlayer{}
	p := Wrap(backend, store, NewTransport(store, nil))
	if err := p.Load(cast.Media{ContentID: "smb://media/synthetic.mpg"}, 0, true); err != nil {
		t.Fatal(err)
	}
	backend.state.Seekable = false
	if err := p.Seek(
		6 * time.Second,
	); err == nil ||
		!strings.Contains(err.Error(), "SEEK_UNSUPPORTED") {
		t.Fatal("missing seek explanation")
	}
	if p.Snapshot().State != "playing" {
		t.Fatal("refusal disrupted playback")
	}
	if err := p.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	backend.state = urlplayer.Snapshot{
		State: "error",
		Error: "Seeking is unavailable. [ SEEK_UNSUPPORTED ]",
	}
	if s := p.Snapshot(); !strings.Contains(s.Error, "SEEK_UNSUPPORTED") ||
		strings.Contains(s.Error, "VIDEO_DECODE_FAILED") {
		t.Fatal("seek failure misclassified")
	}
	_ = p.transport.fail("synthetic transport failure")
	if s := p.Snapshot(); s.Error != "synthetic transport failure" {
		t.Fatal("transport cause lost")
	}
	if err := p.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := p.Load(cast.Media{ContentID: "smb://media/synthetic.mpg"}, 0, true); err != nil {
		t.Fatal(err)
	}
	if p.Snapshot().State != "playing" {
		t.Fatal("later load wedged")
	}
}

func TestNetworkQueuePreservesSanitizedAsyncDiagnostics(t *testing.T) {
	for _, kind := range []string{"decode", "seek", "transport"} {
		t.Run(kind, func(t *testing.T) {
			store := configured(t)
			backend := &labelPlayer{}
			tr := NewTransport(store, nil)
			q := localvideo.NewPlaylist(Wrap(backend, store, tr))
			if err := q.LoadLinks([]string{"smb://media/movie.mp4"}); err != nil {
				t.Fatal(err)
			}
			backend.state = urlplayer.Snapshot{State: "error", Error: "private URL token=secret"}
			code := "VIDEO_DECODE_FAILED"
			if kind == "seek" {
				backend.state.Error = "[ SEEK_UNSUPPORTED ]"
				code = "SEEK_UNSUPPORTED"
			}
			if kind == "transport" {
				_ = tr.fail(
					playbackDiagnostic("missing", "metadata", "STATUS_OBJECT_NAME_NOT_FOUND"),
				)
				code = "STATUS_OBJECT_NAME_NOT_FOUND"
			}
			for range 2 {
				s := q.Snapshot()
				if !strings.Contains(s.Error, code) || strings.Contains(s.Error, "secret") {
					t.Fatal("public diagnostic lost", s)
				}
				q.Tick()
			}
			if err := q.LoadLinks([]string{"https://example.com/good.mp4"}); err != nil ||
				q.Snapshot().Error != "" {
				t.Fatal("old diagnostic retained", err)
			}
		})
	}
}
