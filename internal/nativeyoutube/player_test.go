package nativeyoutube

import (
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	shared "github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"
	"github.com/ygelfand/libcountertop/pkg/media/youtube"
)

type fakeOutput struct {
	mu             sync.Mutex
	cur            playback.Source
	at, timeBehind time.Duration
	paused         bool
	plays, stops   int
}

func (*fakeOutput) Attend(*playback.Session) {}
func (*fakeOutput) Failed(error)             {}
func (o *fakeOutput) Play(s playback.Source) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cur = s
	o.at = s.Start()
	o.paused = false
	o.plays++
}
func (o *fakeOutput) Stop(s playback.Source) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cur == s {
		o.cur = nil
		o.stops++
	}
}
func (o *fakeOutput) Handoff(s playback.Source) { o.Stop(s) }
func (o *fakeOutput) Pause(s playback.Source) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cur == s {
		o.paused = true
	}
}
func (o *fakeOutput) Resume(s playback.Source) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.cur == s {
		o.paused = false
	}
}
func (o *fakeOutput) Position(s playback.Source) (time.Duration, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.at, o.paused
}
func (o *fakeOutput) Behind(playback.Source) time.Duration {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.timeBehind
}
func (*fakeOutput) Changed(playback.Source) {}
func (o *fakeOutput) Active(s playback.Source) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return s == o.cur
}

type fakeDriver struct{ list []youtube.Video }

func (d *fakeDriver) Play(v []youtube.Video, _ int) { d.list = v }
func (*fakeDriver) Stop()                           {}

type fakeSource struct {
	playback.Source
	start time.Duration
	seek  time.Duration
}

func (s *fakeSource) Start() time.Duration { return s.start }

func (*fakeSource) Showing() playback.Showing                  { return playback.Showing{Length: 2 * time.Minute} }
func (*fakeSource) Read(context.Context, []int16) (int, error) { return 0, io.EOF }
func (s *fakeSource) Seek(at time.Duration)                    { s.seek = at }
func (*fakeSource) Pictured() bool                             { return true }
func (*fakeSource) Pictures(context.Context) (io.ReadCloser, time.Duration, error) {
	return io.NopCloser(&empty{}), 0, nil
}

type empty struct{}

func (*empty) Read([]byte) (int, error) { return 0, io.EOF }

func setup(t *testing.T) (*Player, *fakeOutput, *fakeDriver) {
	t.Helper()
	out := &fakeOutput{}
	p := New(Options{Output: out})
	d := &fakeDriver{}
	p.newDriver = func(context.Context, playback.Output) driver { return d }
	t.Cleanup(func() { _ = p.Stop() })
	return p, out, d
}
func load(t *testing.T, p *Player, raw string, play bool) *session {
	t.Helper()
	if err := p.Load(cast.Media{ContentID: raw}, 0, play); err != nil {
		t.Fatal(err)
	}
	return p.session
}
func TestNativeURLShapesAndOffsets(t *testing.T) {
	for _, raw := range []string{
		"https://youtu.be/4Sdxpry5pp4?t=7",
		"https://music.youtube.com/watch?v=4Sdxpry5pp4&t=7",
		"https://youtube.com/shorts/4Sdxpry5pp4#t=7",
		"https://youtube.com/live/4Sdxpry5pp4?t=7",
		"https://music.youtube.com/podcast/4Sdxpry5pp4?t=7",
	} {
		t.Run(raw, func(t *testing.T) {
			p, _, d := setup(t)
			load(t, p, raw, true)
			if len(d.list) != 1 || d.list[0].ID != "4Sdxpry5pp4" ||
				d.list[0].Resume != 7*time.Second {
				t.Fatal(d.list)
			}
		})
	}
}
func TestInvalidURLsNeverStartAndDoNotDestroyCurrent(t *testing.T) {
	p, _, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	for _, raw := range []string{"file:///private", "https://youtube.com/playlist?list=x", "https://youtube.com.evil/watch?v=4Sdxpry5pp4", "https://youtube.com/watch?v=x"} {
		if err := p.Load(cast.Media{ContentID: raw}, 0, true); err == nil {
			t.Fatal("accepted", raw)
		}
		if p.session != s {
			t.Fatal("destroyed active session")
		}
	}
}
func TestControlsTelemetryAndExternalReplacement(t *testing.T) {
	p, out, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", false)
	original := &fakeSource{start: 7 * time.Second}
	s.Play(original)
	if q := p.Snapshot(); q.State != "paused" || q.Position != 7 || q.Duration != 120 ||
		!q.Seekable {
		t.Fatal(q)
	}
	if err := p.Play(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream := p.Observe(ctx, s.wrapped, videostream.Stream{Width: 640, Height: 360})
	stream.Played(12, 0)
	if q := p.Snapshot(); q.State != "playing" || q.Frames != 12 || q.Width != 640 ||
		q.Height != 360 {
		t.Fatal(q)
	}
	s.wrapped.Waiting(true)
	if q := p.Snapshot(); q.State != "loading" {
		t.Fatal(q)
	}
	s.wrapped.Waiting(false)
	if err := p.Pause(); err != nil {
		t.Fatal(err)
	}
	if q := p.Snapshot(); q.State != "paused" {
		t.Fatal(q)
	}
	if err := p.Seek(33 * time.Second); err != nil || original.seek != 33*time.Second {
		t.Fatal(err, original.seek)
	}
	if err := p.Seek(-time.Second); err == nil {
		t.Fatal("negative seek")
	}
	out.Play(&fakeSource{})
	if q := p.Snapshot(); q.State != "idle" || q.Ended {
		t.Fatal(q)
	}
}
func TestCancelledOpenAndLateFramesCannotReclaimOutput(t *testing.T) {
	p, out, _ := setup(t)
	old := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	src := &fakeSource{}
	old.Play(src)
	ctx, cancel := context.WithCancel(context.Background())
	stale := p.Observe(ctx, old.wrapped, videostream.Stream{Width: 800, Height: 600})
	current := load(t, p, "https://youtu.be/M7lc1UVf-VE", true)
	old.Play(&fakeSource{})
	old.Failed(errors.New("https://private.invalid/?token=do-not-expose"))
	stale.Played(100, 0)
	if out.plays != 1 {
		t.Fatal("old open reclaimed output", out.plays)
	}
	if q := p.Snapshot(); q.State != "loading" || q.Frames != 0 || q.Error != "" {
		t.Fatal(q)
	}
	current.Play(&fakeSource{})
	fresh := p.Observe(ctx, current.wrapped, videostream.Stream{Width: 640, Height: 360})
	fresh.Played(2, 0)
	cancel()
	fresh.Played(90, 0)
	if q := p.Snapshot(); q.Frames != 2 {
		t.Fatal(q)
	}
}
func TestSeekHandoffRejectsOldSourceFailureAndFrames(t *testing.T) {
	p, _, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	a := &fakeSource{}
	s.Play(a)
	old := s.wrapped
	st := p.Observe(context.Background(), s.wrapped, videostream.Stream{Width: 800, Height: 600})
	s.Handoff(a)
	s.Play(&fakeSource{start: 30 * time.Second})
	old.Fail(errors.New("old decoder failed"))
	st.Played(90, 0)
	if q := p.Snapshot(); q.State != "loading" || q.Frames != 0 || q.Position != 30 {
		t.Fatal(q)
	}
}
func TestNaturalEOFVersusStopFailureAndDraining(t *testing.T) {
	for _, mode := range []string{"natural", "user", "draining", "failure", "completed"} {
		t.Run(mode, func(t *testing.T) {
			p, out, _ := setup(t)
			s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
			src := &fakeSource{}
			s.Play(src)
			w := s.wrapped
			_, _ = w.Read(context.Background(), nil)
			switch mode {
			case "user":
				w.stopped.Store(true)
			case "draining":
				out.timeBehind = time.Second
			case "failure":
				s.Failed(errors.New("secret source URL"))
			case "completed":
				w.Completed()
			}
			s.Stop(src)
			q := p.Snapshot()
			want := mode == "natural" || mode == "completed"
			if q.Ended != want {
				t.Fatal(mode, q)
			}
			if mode == "failure" && (q.State != "error" || q.Error == "secret source URL") {
				t.Fatal(q)
			}
		})
	}
}

func TestNativeFailureStopsOutput(t *testing.T) {
	p, out, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	s.Failed(errors.New("raw server URL and credential"))
	if out.plays != 0 {
		t.Fatal("failed source reached output")
	}
	if q := p.Snapshot(); q.State != "error" || q.Error == "" ||
		q.Error == "raw server URL and credential" {
		t.Fatal(q)
	}
}
func TestConcurrentSnapshotStopAndLateOutput(t *testing.T) {
	p, _, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				p.Snapshot()
				s.Play(&fakeSource{})
				s.Failed(nil)
			}
		}()
	}
	_ = p.Stop()
	wg.Wait()
	if q := p.Snapshot(); q.State != "idle" {
		t.Fatal(q)
	}
}

func TestStartupAndProgressWatchdogsPreserveSafeFailure(t *testing.T) {
	for _, mode := range []string{"startup", "progress", "paused"} {
		t.Run(mode, func(t *testing.T) {
			p, _, _ := setup(t)
			s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
			s.gate.Lock()
			s.opened = time.Now().Add(-2 * startupLimit)
			s.gate.Unlock()
			if mode != "startup" {
				s.Play(&fakeSource{})
				s.wrapped.frames.Store(1)
				s.wrapped.progress.Store(time.Now().Add(-2 * progressLimit).UnixNano())
			}
			if mode == "paused" {
				_ = p.Pause()
			}
			deadline := time.After(4 * time.Second)
			tick := time.NewTicker(20 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-deadline:
					if mode == "paused" {
						return
					}
					t.Fatal("watchdog never failed")
				case <-tick.C:
					q := p.Snapshot()
					if q.State == "error" {
						if mode == "paused" {
							t.Fatal("paused video timed out", q)
						}
						if q.Ended || q.Error == "" {
							t.Fatal(q)
						}
						return
					}
				}
			}
		})
	}
}

func TestHostPlaylistAdvancesOnlyOnDrainedNaturalEOF(t *testing.T) {
	p, out, d := setup(t)
	q := shared.NewPlaylist(p)
	if err := q.LoadLinks(
		[]string{"https://youtu.be/4Sdxpry5pp4", "https://music.youtube.com/watch?v=M7lc1UVf-VE"},
	); err != nil {
		t.Fatal(err)
	}
	s := p.session
	original := &fakeSource{}
	s.Play(original)
	_, _ = s.wrapped.Read(context.Background(), nil)
	out.timeBehind = time.Second
	q.Tick()
	if len(d.list) != 1 || d.list[0].ID != "4Sdxpry5pp4" {
		t.Fatal(d.list)
	}
	out.timeBehind = 0
	s.wrapped.Completed()
	s.Stop(original)
	q.Tick()
	if len(d.list) != 1 || d.list[0].ID != "M7lc1UVf-VE" {
		t.Fatal(d.list)
	}
	current := p.session
	current.Play(&fakeSource{})
	current.wrapped.stopped.Store(true)
	current.Stop(current.source)
	q.Tick()
	if snap := q.Snapshot(); snap.PlaylistLength != 0 || snap.Ended {
		t.Fatal(snap)
	}
}

type audioSource struct{ fakeSource }

func (*audioSource) Pictured() bool { return false }

type fastSource struct {
	fakeSource
	fast bool
}

func (s *fastSource) Fast() { s.fast = true }

func (*fastSource) Live(
	context.Context,
) (playback.Picture, error) {
	return playback.Picture{}, nil
}

func (*fastSource) Marks() []playback.Mark { return []playback.Mark{{From: time.Second}} }

func TestWrapperForwardsNativeTrackCapabilities(t *testing.T) {
	src := &fastSource{}
	w := &source{Source: src}
	var _ playback.Fast = w
	var _ playback.Seeker = w
	var _ playback.Live = w
	var _ playback.Pictures = w
	var _ playback.Marked = w
	w.Fast()
	w.Seek(time.Second)
	if !src.fast || src.seek != time.Second || len(w.Marks()) != 1 || !w.Pictured() {
		t.Fatal("native source capabilities lost")
	}
	if _, _, err := w.Pictures(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Live(context.Background()); err != nil {
		t.Fatal(err)
	}
	bare := &source{Source: nil}
	if _, _, err := bare.Pictures(context.Background()); err == nil {
		t.Fatal("missing pictures must fail safely")
	}
}

func TestObserveRejectsUnrelatedSource(t *testing.T) {
	p, _, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	s.Play(&fakeSource{})
	other := &fakeSource{}
	called := false
	st := p.Observe(context.Background(), other, videostream.Stream{
		Played: func(int, int) { called = true },
	})
	st.Played(9, 0)
	if !called || p.Snapshot().Frames != 0 {
		t.Fatal("unrelated telemetry attached")
	}
}

func TestAudioOnlyClockAndBufferingDeadlines(t *testing.T) {
	p, out, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	s.Play(&audioSource{})
	s.gate.Lock()
	out.mu.Lock()
	out.at = time.Second
	out.mu.Unlock()
	now := time.Now()
	s.opened = now.Add(-2 * startupLimit)
	s.checkLocked(now)
	s.gate.Unlock()
	if q := p.Snapshot(); q.State != "playing" || q.Frames != 0 {
		t.Fatal(q)
	}
	s.gate.Lock()
	s.wrapped.Waiting(true)
	s.wrapped.progress.Store(now.Add(-2 * progressLimit).UnixNano())
	s.checkLocked(now)
	s.gate.Unlock()
	if q := p.Snapshot(); q.State != "error" {
		t.Fatal("buffering disabled deadline", q)
	}
}

func TestPicturedBufferingStillTimesOut(t *testing.T) {
	p, _, _ := setup(t)
	s := load(t, p, "https://youtu.be/4Sdxpry5pp4", true)
	s.Play(&fakeSource{})
	s.gate.Lock()
	s.wrapped.frames.Store(1)
	s.wrapped.Waiting(true)
	s.wrapped.progress.Store(time.Now().Add(-2 * progressLimit).UnixNano())
	s.checkLocked(time.Now())
	s.gate.Unlock()
	if q := p.Snapshot(); q.State != "error" {
		t.Fatal(q)
	}
}

func TestNativeFailureRemainsPublicThroughQueue(t *testing.T) {
	p, _, _ := setup(t)
	q := shared.NewPlaylist(p)
	if err := q.LoadLinks([]string{"https://youtu.be/4Sdxpry5pp4"}); err != nil {
		t.Fatal(err)
	}
	p.session.Failed(errors.New("private upstream token=secret"))
	const message = "Native YouTube could not open this video. It may be unavailable or require a different playback path."
	if s := q.Snapshot(); s.Error != message {
		t.Fatal("pending diagnostic lost", s)
	}
	q.Tick()
	if s := q.Snapshot(); s.Error != message {
		t.Fatal("terminal diagnostic lost", s)
	}
	if err := q.LoadLinks([]string{"https://youtu.be/4Sdxpry5pp4"}); err != nil ||
		q.Snapshot().Error != "" {
		t.Fatal("stale diagnostic", err)
	}
}
