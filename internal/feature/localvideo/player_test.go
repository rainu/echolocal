//go:build !noscreen

package localvideo

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	esphome "github.com/ygelfand/go-esphome-device"
	"github.com/ygelfand/go-esphome-device/api"
	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"

	"github.com/ygelfand/echolocal/internal/networkmedia"
)

type fakePlayer struct {
	state  string
	ended  bool
	loaded string
	calls  []string
}

func (p *fakePlayer) Load(m cast.Media, _ time.Duration, _ bool) error {
	p.ended = false
	p.loaded = m.URL()
	p.state = "playing"
	p.calls = append(p.calls, "load")
	return nil
}

func (p *fakePlayer) Play() error { p.state = "playing"; p.calls = append(p.calls, "play"); return nil }
func (p *fakePlayer) Pause() error {
	p.state = "paused"
	p.calls = append(p.calls, "pause")
	return nil
}

func (p *fakePlayer) Stop() error              { p.state = "idle"; p.calls = append(p.calls, "stop"); return nil }
func (p *fakePlayer) Seek(time.Duration) error { return nil }
func (p *fakePlayer) Snapshot() urlplayer.Snapshot {
	return urlplayer.Snapshot{State: p.state, Ended: p.ended}
}

type fakeVolume struct {
	level int
	muted bool
}

func (v *fakeVolume) Level() int     { return v.level }
func (v *fakeVolume) SetLevel(n int) { v.level = n }
func (v *fakeVolume) Muted() bool    { return v.muted }
func (v *fakeVolume) Mute(b bool)    { v.muted = b }
func TestVideoEntityPassesOriginalURLWithoutAudioProxy(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	v := &fakeVolume{level: 23}
	r := newReceiver(p, v)
	if r.entity.ObjectID != "video" || len(r.entity.SupportedFormats) != 0 {
		t.Fatal("video entity must not request audio transcoding")
	}
	raw := "https://example.com/opaque?id=1"
	r.entity.OnCommand(esphome.MediaCommand{HasMediaURL: true, MediaURL: raw})
	r.syncState()
	if p.loaded != raw || r.entity.State() != esphome.MediaPlayerPlaying {
		t.Fatal("original URL not routed or state not published")
	}
	r.command(esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerPause})
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerPaused {
		t.Fatal("pause missing")
	}
	r.command(esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerPlay})
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerPlaying {
		t.Fatal("resume missing")
	}
	r.command(esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerStop})
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerIdle {
		t.Fatal("stop missing")
	}
}
func TestVideoEntityRejectsAnnouncementAndNonHTTPURL(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	for _, c := range []esphome.MediaCommand{{HasMediaURL: true, MediaURL: "file:///private"}, {HasMediaURL: true, MediaURL: "https://example.com/a.wav", Announcement: true}} {
		r.command(c)
	}
	if len(p.calls) != 0 {
		t.Fatal("invalid request reached video player")
	}
}
func TestVideoEntityTracksWebControlsErrorsAndMediaVolume(t *testing.T) {
	p := &fakePlayer{state: "playing"}
	v := &fakeVolume{level: 23}
	r := newReceiver(p, v)
	p.state = "paused"
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerPaused {
		t.Fatal("external pause missing")
	}
	p.state = "error"
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerIdle {
		t.Fatal("error left entity playing")
	}
	r.command(
		esphome.MediaCommand{
			HasVolume:  true,
			Volume:     .37,
			HasCommand: true,
			Command:    esphome.MediaPlayerMute,
		},
	)
	r.syncState()
	if v.level != 37 || r.entity.Volume() != .37 || !r.entity.Muted() {
		t.Fatal("media volume/mute missing")
	}
}

func TestSpeakerYouTubeRoutingAndOrdinaryAudioFallback(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	for _, raw := range []string{"https://youtube.com/watch?v=M7lc1UVf-VE", "https://youtu.be/M7lc1UVf-VE", "https://music.youtube.com/watch?v=M7lc1UVf-VE", "https://music.youtube.com/podcast/cJjMmDeOAZ4", "https://youtube.com/live/M7lc1UVf-VE", "https://youtu.be/M7lc1UVf-VE#t=30"} {
		handled, err := r.speaker(
			esphome.MediaCommand{
				HasMediaURL: true,
				MediaURL:    raw,
				HasCommand:  true,
				Command:     esphome.MediaPlayerPlay,
			},
		)
		if !handled || err != nil || p.loaded != raw {
			t.Fatal("YouTube request lost", handled, err)
		}
		if p.calls[len(p.calls)-1] != "load" {
			t.Fatal("new load incorrectly resumed previous player")
		}
	}
	calls := len(p.calls)
	for _, raw := range []string{"https://youtube.com/playlist?list=x", "https://youtu.be/invalid"} {
		handled, err := r.speaker(esphome.MediaCommand{HasMediaURL: true, MediaURL: raw})
		if !handled || err == nil || len(p.calls) != calls {
			t.Fatal("bad link reached player")
		}
	}
	if handled, err := r.speaker(
		esphome.MediaCommand{HasMediaURL: true, MediaURL: "https://example.com/music.wav"},
	); handled ||
		err != nil {
		t.Fatal("ordinary media intercepted")
	}
	if handled, err := r.speaker(
		esphome.MediaCommand{
			HasMediaURL:  true,
			MediaURL:     "https://example.com/voice.wav",
			Announcement: true,
		},
	); handled ||
		err != nil {
		t.Fatal("announcement intercepted")
	}
	if handled, err := r.speaker(
		esphome.MediaCommand{
			HasMediaURL:  true,
			MediaURL:     "https://youtu.be/M7lc1UVf-VE",
			Announcement: true,
		},
	); !handled ||
		err == nil {
		t.Fatal("YouTube announcement accepted")
	}
}

func TestHomeAssistantVideoPlaylistStringAndValidation(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	raw := `["smb://media/first.mp4","smb://media/second.mp4"]`
	if err := r.Command(
		esphome.MediaCommand{HasMediaURL: true, MediaURL: raw},
	); err != nil ||
		p.loaded != "smb://media/first.mp4" {
		t.Fatal("HA list not accepted", err)
	}
	for _, bad := range []string{"[]", "[null]", "[1]", "[", ""} {
		if err := r.Command(esphome.MediaCommand{HasMediaURL: true, MediaURL: bad}); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	if err := r.Command(
		esphome.MediaCommand{HasMediaURL: true, MediaURL: raw, Announcement: true},
	); err == nil {
		t.Fatal("announcement accepted")
	}
	if p.loaded != "smb://media/first.mp4" {
		t.Fatal("invalid request changed playback")
	}
	r.playlist.Tick()
	if p.loaded != "smb://media/first.mp4" {
		t.Fatal("advanced without EOF")
	}
	p.ended = true
	r.playlist.Tick()
	if p.loaded != "smb://media/second.mp4" {
		t.Fatal("HA queue did not advance")
	}
	if err := r.Command(
		esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerStop},
	); err != nil {
		t.Fatal(err)
	}
	r.playlist.Tick()
	if p.state != "idle" {
		t.Fatal("HA stop left playlist playing")
	}
}

func TestHomeAssistantNavigationButtonsFollowHostPlaylist(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	if len(r.Entities()) != 3 || r.nextButton.ObjectID != "video_next" ||
		r.previousButton.ObjectID != "video_previous" {
		t.Fatal("HA buttons not exposed")
	}
	if r.entity.Features&(esphome.MediaPlayerFeatureNextTrack|esphome.MediaPlayerFeaturePreviousTrack) != 0 {
		t.Fatal("unsupported native enum commands advertised")
	}
	if err := r.Command(
		esphome.MediaCommand{
			HasMediaURL: true,
			MediaURL:    `["smb://media/a.mp4","https://example.com/b.mp4"]`,
		},
	); err != nil {
		t.Fatal(err)
	}
	waitSelection := func(index int) {
		t.Helper()
		deadline := time.Now().Add(time.Second)
		for time.Now().Before(deadline) {
			r.playlist.Tick()
			if r.Snapshot().PlaylistIndex == index {
				return
			}
			time.Sleep(time.Millisecond)
		}
		t.Fatal("HA navigation missed selection", index)
	}
	r.nextButton.OnPress()
	waitSelection(2)
	r.previousButton.OnPress()
	waitSelection(1)
	if err := r.player.Stop(); err != nil {
		t.Fatal(err)
	}
	r.playlist.Stop()
	r.nextButton.OnPress()
	time.Sleep(30 * time.Millisecond)
	r.playlist.Tick()
	if r.Snapshot().PlaylistLength != 0 {
		t.Fatal("HA navigation resurrected stopped queue")
	}
}

func TestHomeAssistantPlaylistContinuesAfterPlaybackError(t *testing.T) {
	p := &fakePlayer{state: "idle"}
	r := newReceiver(p, &fakeVolume{})
	if err := r.Command(
		esphome.MediaCommand{
			HasMediaURL: true,
			MediaURL:    `["https://example.com/a","https://example.com/b","https://example.com/c"]`,
		},
	); err != nil {
		t.Fatal(err)
	}
	for _, next := range []string{"https://example.com/b", "https://example.com/c"} {
		p.state = "error"
		r.playlist.Tick()
		r.syncState()
		if p.loaded != next || r.entity.State() != esphome.MediaPlayerPlaying {
			t.Fatal("failed item ended HA playlist")
		}
	}
	p.state = "error"
	r.playlist.Tick()
	r.syncState()
	if r.entity.State() != esphome.MediaPlayerIdle || r.playlist.Snapshot().State != "error" {
		t.Fatal("failed final item did not finish")
	}
}

func TestReceiverSingleDisabledSMBPreservesPublicDiagnostic(t *testing.T) {
	store := networkmedia.New(filepath.Join(t.TempDir(), "disabled.json"))
	backend := &fakePlayer{}
	network := networkmedia.Wrap(backend, store, networkmedia.NewTransport(store, nil))
	// Include the production handoff wrapper: it must not erase public markers.
	r := newReceiver(network, &fakeVolume{}, func() error { return nil })
	w := httptest.NewRecorder()
	r.handler.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(
		`{"action":"load","url":"smb://media/movie.mp4"}`)))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "SOURCE_DISABLED") {
		t.Fatal("HTTP diagnostic lost", w.Code, w.Body.String())
	}
	if len(backend.calls) != 2 || backend.calls[0] != "stop" || backend.calls[1] != "stop" {
		t.Fatal("disabled source reached decoder", backend.calls)
	}
	for range 3 {
		r.playlist.Tick()
	}
	if s := r.Snapshot(); s.State != "error" || !strings.Contains(s.Error, "SOURCE_DISABLED") {
		t.Fatal("receiver diagnostic lost", s)
	}
	w = httptest.NewRecorder()
	r.handler.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	var status urlplayer.Snapshot
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(status.Error, "SOURCE_DISABLED") ||
		strings.Contains(w.Body.String(), "smb:") {
		t.Fatal("status diagnostic lost or private", w.Body.String())
	}
}

func TestReceiverReservedSMBHostRetainsBadRequest(t *testing.T) {
	store := networkmedia.New(filepath.Join(t.TempDir(), "disabled.json"))
	network := networkmedia.Wrap(&fakePlayer{}, store, networkmedia.NewTransport(store, nil))
	r := newReceiver(network, &fakeVolume{}, func() error { return nil })
	w := httptest.NewRecorder()
	r.handler.ServeHTTP(w, httptest.NewRequest("POST", "/", strings.NewReader(
		`{"action":"load","url":"https://smb.media.invalid/private?token=secret"}`)))
	if w.Code != 400 || strings.Contains(w.Body.String(), "secret") ||
		strings.Contains(w.Body.String(), "Playback command is not available") {
		t.Fatal("SMB validation mapping lost", w.Code, w.Body.String())
	}
}

// The asynchronous button and queue worker share this fake, so it must also
// serialize status reads instead of relying on the test goroutine's timing.
type loadingButtonPlayer struct {
	mu      sync.Mutex
	state   string
	loads   int
	loading chan struct{}
}

func (p *loadingButtonPlayer) Load(cast.Media, time.Duration, bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loads++
	p.state = "playing"
	if p.loads > 1 {
		p.state = "loading"
		select {
		case p.loading <- struct{}{}:
		default:
		}
	}
	return nil
}
func (p *loadingButtonPlayer) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = "idle"
	return nil
}
func (*loadingButtonPlayer) Play() error              { return nil }
func (*loadingButtonPlayer) Pause() error             { return nil }
func (*loadingButtonPlayer) Seek(time.Duration) error { return nil }
func (p *loadingButtonPlayer) Snapshot() urlplayer.Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return urlplayer.Snapshot{State: p.state}
}
func TestHomeAssistantLoadingNavigationDispatchesAndStopCancels(t *testing.T) {
	p := &loadingButtonPlayer{loading: make(chan struct{}, 1)}
	r := newReceiver(p, &fakeVolume{})
	if err := r.Command(
		esphome.MediaCommand{
			HasMediaURL: true,
			MediaURL:    `["https://example.com/a","https://example.com/b"]`,
		},
	); err != nil {
		t.Fatal(err)
	}
	defer r.player.Stop()
	entities := esphome.NewEntities()
	if err := entities.Add(r.nextButton, r.previousButton); err != nil {
		t.Fatal(err)
	}
	returned := make(chan error, 1)
	go func() {
		returned <- entities.Handle(context.Background(), nil,
			&api.ButtonCommandRequest{Key: r.nextButton.Key()})
	}()
	select {
	case <-returned:
	case <-time.After(200 * time.Millisecond):
		t.Fatal("HA API button blocked")
	}
	select {
	case <-p.loading:
	case <-time.After(time.Second):
		t.Fatal("button not dispatched")
	}
	if err := r.Command(
		esphome.MediaCommand{HasCommand: true, Command: esphome.MediaPlayerStop},
	); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		r.playlist.Tick()
	}
	if s := r.Snapshot(); s.State != "idle" || s.PlaylistLength != 0 {
		t.Fatal("stop did not cancel", s)
	}
}
func TestReceiverNavigationHonorsCallerContext(t *testing.T) {
	p := &loadingButtonPlayer{loading: make(chan struct{}, 1)}
	r := newReceiver(p, &fakeVolume{})
	_ = r.Command(
		esphome.MediaCommand{
			HasMediaURL: true,
			MediaURL:    `["https://example.com/a","https://example.com/b"]`,
		},
	)
	defer r.player.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := r.NavigateContext(ctx, false); err == nil || time.Since(start) > time.Second {
		t.Fatal("receiver ignored deadline", err)
	}
	_ = r.player.Stop()
	if r.Snapshot().PlaylistLength != 0 {
		t.Fatal("pending receiver navigation survived stop")
	}
}
