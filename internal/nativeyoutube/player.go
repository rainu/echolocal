// Package nativeyoutube adapts the upstream YouTube player to the URL-free
// local-video contract. It owns no account store and never converts credentials.
package nativeyoutube

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/sponsorblock"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"
	"github.com/ygelfand/libcountertop/pkg/media/youtube"
	"github.com/ygelfand/libcountertop/pkg/media/youtubeurl"
)

const startupLimit = 45 * time.Second
const progressLimit = 30 * time.Second

var errIdle = errors.New("no native YouTube video is loaded")

type driver interface {
	Play([]youtube.Video, int)
	Stop()
}

// Options uses only the upstream native player and its canonical account store.
type Options struct {
	Skips    func(context.Context, string) []sponsorblock.Segment
	Resolver *youtube.Resolver
	Output   playback.Output
}
type Player struct {
	control   sync.Mutex
	o         Options
	session   *session
	active    atomic.Pointer[session]
	newDriver func(context.Context, playback.Output) driver
}
type session struct {
	// Serializes output admission, replacement and cancellation. A retired
	// asynchronous open cannot claim the output or mutate the next session.
	gate             sync.Mutex
	output           playback.Output
	driver           driver
	cancel           context.CancelFunc
	closed           bool
	desiredPause     bool
	source           playback.Source
	wrapped          *source
	current          atomic.Pointer[source]
	status           urlplayer.Snapshot
	opened, progress time.Time
}

func New(o Options) *Player {
	p := &Player{o: o}
	p.newDriver = func(ctx context.Context, out playback.Output) driver {
		return youtube.NewPlayer(
			ctx,
			youtube.PlayerOptions{
				Resolver: o.Resolver,
				Output:   out,
				Label:    "YouTube",
				Skips:    o.Skips,
			},
		)
	}
	return p
}
func (p *Player) Load(m cast.Media, at time.Duration, play bool) error {
	v, recognized, err := youtubeurl.Parse(m.URL())
	if err != nil {
		return err
	}
	if !recognized {
		return youtubeurl.ErrURL
	}
	if at < 0 || at > 24*time.Hour {
		return errors.New("invalid YouTube position")
	}
	p.control.Lock()
	defer p.control.Unlock()
	p.stopLocked()
	if p.o.Output == nil {
		return errors.New("native YouTube output unavailable")
	}
	if at == 0 {
		at = v.Start
	}
	slog.Info("YouTube URL backend", "backend", "native")
	ctx, cancel := context.WithCancel(context.Background())
	s := &session{output: p.o.Output, cancel: cancel, desiredPause: !play,
		status: urlplayer.Snapshot{State: "loading"}, opened: time.Now(), progress: time.Now()}
	s.driver = p.newDriver(ctx, s)
	p.active.Store(s)
	p.session = s
	s.driver.Play([]youtube.Video{{ID: v.ID, Resume: at}}, 0)
	go s.watch(ctx)
	return nil
}
func (p *Player) stopLocked() {
	s := p.session
	p.session = nil
	p.active.Store(nil)
	if s == nil {
		return
	}
	s.gate.Lock()
	if s.wrapped != nil {
		at, _ := s.output.Position(s.wrapped)
		s.status.Position = at.Seconds()
	}
	s.closed = true
	s.cancel()
	if s.wrapped != nil {
		s.output.Stop(s.wrapped)
	}
	s.gate.Unlock()
	s.driver.Stop()
}
func (p *Player) Stop() error {
	p.control.Lock()
	defer p.control.Unlock()
	p.stopLocked()
	return nil
}
func (p *Player) Play() error  { return p.pause(false) }
func (p *Player) Pause() error { return p.pause(true) }
func (p *Player) pause(held bool) error {
	p.control.Lock()
	defer p.control.Unlock()
	s := p.session
	if s == nil {
		return errIdle
	}
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || s.status.State == "error" || s.status.State == "idle" {
		return errIdle
	}
	s.desiredPause = held
	if s.wrapped != nil {
		if held {
			s.output.Pause(s.wrapped)
		} else {
			s.output.Resume(s.wrapped)
			s.wrapped.progress.Store(time.Now().UnixNano())
		}
	}
	return nil
}
func (p *Player) Seek(at time.Duration) error {
	if at < 0 || at > 24*time.Hour {
		return errors.New("invalid YouTube position")
	}
	p.control.Lock()
	defer p.control.Unlock()
	s := p.session
	if s == nil {
		return errIdle
	}
	s.gate.Lock()
	src := s.source
	valid := !s.closed && s.wrapped != nil && s.status.State != "error" && s.status.State != "idle"
	s.gate.Unlock()
	if !valid {
		return errIdle
	}
	seek, ok := src.(playback.Seeker)
	if !ok {
		return errors.New("YouTube seeking unavailable")
	}
	// Upstream seek schedules a reopen, which will call Handoff/Play on this session.
	seek.Seek(at)
	return nil
}
func (p *Player) Snapshot() urlplayer.Snapshot {
	p.control.Lock()
	defer p.control.Unlock()
	s := p.session
	if s == nil {
		return urlplayer.Snapshot{State: "idle"}
	}
	return s.snapshot()
}
func (s *session) snapshot() urlplayer.Snapshot {
	s.gate.Lock()
	defer s.gate.Unlock()
	out := s.status
	if w := s.wrapped; w != nil {
		out.Frames = w.frames.Load()
		out.Width = int(w.width.Load())
		out.Height = int(w.height.Load())
	}
	if s.wrapped == nil || s.closed || out.State == "error" || out.State == "idle" {
		return out
	}
	if active, ok := s.output.(interface{ Active(playback.Source) bool }); ok &&
		!active.Active(s.wrapped) {
		out.State = "idle"
		out.Ended = s.wrapped.completed.Load()
		return out
	}
	at, paused := s.output.Position(s.wrapped)
	out.Position = at.Seconds()
	if s.startedLocked() {
		out.State = "playing"
		if s.wrapped.waiting.Load() {
			out.State = "loading"
		}
	}
	if paused {
		out.State = "paused"
	}
	return out
}
func (s *session) watch(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tick.C:
			s.gate.Lock()
			s.checkLocked(now)
			done := s.closed || s.status.State == "idle" || s.status.State == "error"
			s.gate.Unlock()
			if done {
				return
			}
		}
	}
}

// startedLocked requires frames for pictured tracks; audio-only tracks must
// advance the real output clock beyond their requested starting offset.
func (s *session) startedLocked() bool {
	w := s.wrapped
	if w == nil {
		return false
	}
	if w.frames.Load() > 0 {
		return true
	}
	if w.Pictured() {
		return false
	}
	at, _ := s.output.Position(w)
	return at > w.Start()
}

func (s *session) checkLocked(now time.Time) {
	switch {
	case s.closed || s.status.State == "idle" || s.status.State == "error":
		return
	case s.wrapped != nil && s.desiredPause:
		s.opened = now
		s.wrapped.progress.Store(now.UnixNano())
	case !s.startedLocked():
		if now.Sub(s.opened) > startupLimit {
			s.failLocked("Native YouTube did not start. Try a different public video.")
		}
	default:
		at, paused := s.output.Position(s.wrapped)
		if paused || (!s.wrapped.Pictured() && at.Seconds() > s.status.Position) {
			s.wrapped.progress.Store(now.UnixNano())
		}
		s.status.Position = at.Seconds()
		// Buffering is not progress: a persistent waiting flag must not disable
		// the bounded stall deadline (also applies to picture-less tracks).
		if !paused && now.Sub(time.Unix(0, s.wrapped.progress.Load())) > progressLimit {
			s.failLocked("Native YouTube playback stopped making progress.")
		}
	}
}

func (s *session) failLocked(message string) {
	s.status.State = "error"
	s.status.Error = message
	s.status.PublicError = message
	s.status.Ended = false
	s.cancel()
	if s.wrapped != nil {
		s.output.Stop(s.wrapped)
	}
	// Never call driver.Stop while holding the output gate: it calls us back.
	go s.driver.Stop()
}
func (s *session) Attend(_ *playback.Session) {}
func (s *session) Failed(_ error) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.closed && s.status.State != "error" {
		s.failLocked(
			"Native YouTube could not open this video. It may be unavailable or require a different playback path.",
		)
	}
}
func (s *session) Play(src playback.Source) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || s.status.State == "error" {
		return
	}
	w := &source{Source: src, s: s}
	s.source, s.wrapped = src, w
	s.current.Store(w)
	w.progress.Store(time.Now().UnixNano())
	s.status = urlplayer.Snapshot{
		State:    "loading",
		Position: src.Start().Seconds(),
		Duration: src.Showing().Length.Seconds(),
	}
	_, s.status.Seekable = src.(playback.Seeker)
	s.opened, s.progress = time.Now(), time.Now()
	s.output.Play(w)
	if s.desiredPause {
		s.output.Pause(w)
	}
}
func (s *session) Stop(src playback.Source) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || src != s.source || s.wrapped == nil {
		return
	}
	w := s.wrapped
	ended := !w.stopped.Load() && w.eof.Load() && s.output.Behind(w) <= 0
	at, _ := s.output.Position(w)
	if s.status.State != "error" {
		s.status.State = "idle"
		s.status.Position = at.Seconds()
		s.status.Ended = ended || w.completed.Load()
	}
	s.output.Stop(w)
}
func (s *session) Handoff(src playback.Source) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || src != s.source || s.wrapped == nil || s.status.State == "error" {
		return
	}
	_, s.desiredPause = s.output.Position(s.wrapped)
	s.output.Handoff(s.wrapped)
	s.source, s.wrapped = nil, nil
	s.current.Store(nil)
	s.status = urlplayer.Snapshot{State: "loading"}
	s.opened, s.progress = time.Now(), time.Now()
}
func (s *session) Pause(src playback.Source)  { s.setPause(src, true) }
func (s *session) Resume(src playback.Source) { s.setPause(src, false) }
func (s *session) setPause(src playback.Source, paused bool) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if s.closed || src != s.source || s.wrapped == nil || s.status.State == "error" {
		return
	}
	s.desiredPause = paused
	if paused {
		s.output.Pause(s.wrapped)
	} else {
		s.output.Resume(s.wrapped)
		s.wrapped.progress.Store(time.Now().UnixNano())
	}
}
func (s *session) Position(src playback.Source) (time.Duration, bool) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.closed && src == s.source && s.wrapped != nil {
		return s.output.Position(s.wrapped)
	}
	if src == s.source {
		return time.Duration(s.status.Position * float64(time.Second)), s.desiredPause
	}
	return src.Start(), false
}
func (s *session) Behind(src playback.Source) time.Duration {
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.closed && src == s.source && s.wrapped != nil {
		return s.output.Behind(s.wrapped)
	}
	return 0
}
func (s *session) Changed(src playback.Source) {
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.closed && src == s.source && s.wrapped != nil {
		s.output.Changed(s.wrapped)
	}
}

// Observe binds decoder telemetry to the source present when this video starts.
// Cancelled streams and old seeks cannot update a replacement session.
func (p *Player) Observe(
	ctx context.Context,
	pics playback.Pictures,
	stream videostream.Stream,
) videostream.Stream {
	s := p.active.Load()
	if s == nil || ctx.Err() != nil {
		return stream
	}
	w, ok := pics.(*source)
	if !ok || w == nil || w != s.current.Load() {
		return stream
	}
	original := stream.Played
	stream.Played = func(shown, dropped int) {
		if original != nil {
			original(shown, dropped)
		}
		if ctx.Err() != nil || w != s.current.Load() || p.active.Load() != s {
			return
		}
		if int64(shown) > w.frames.Load() {
			w.progress.Store(time.Now().UnixNano())
		}
		w.frames.Store(int64(shown))
		w.width.Store(int64(stream.Width))
		w.height.Store(int64(stream.Height))
	}
	return stream
}

type source struct {
	playback.Source
	s                                *session
	eof, completed, stopped, waiting atomic.Bool
	frames, width, height, progress  atomic.Int64
}

func (w *source) Read(ctx context.Context, pcm []int16) (int, error) {
	n, err := w.Source.Read(ctx, pcm)
	if errors.Is(err, io.EOF) {
		w.eof.Store(true)
	}
	return n, err
}
func (w *source) Stop()      { w.stopped.Store(true); w.Source.Stop() }
func (w *source) Completed() { w.completed.Store(true) }
func (w *source) Fail(_ error) {
	s := w.s
	s.gate.Lock()
	defer s.gate.Unlock()
	if !s.closed && s.wrapped == w && s.status.State != "error" {
		s.failLocked("Native YouTube video decoding failed. Try another public video.")
	}
}
func (w *source) Seek(at time.Duration) {
	if seek, ok := w.Source.(playback.Seeker); ok {
		seek.Seek(at)
	}
}
func (w *source) Pictured() bool {
	pics, ok := w.Source.(playback.Pictures)
	return ok && pics.Pictured()
}
func (w *source) Pictures(ctx context.Context) (io.ReadCloser, time.Duration, error) {
	if pics, ok := w.Source.(playback.Pictures); ok {
		return pics.Pictures(ctx)
	}
	return nil, 0, errors.New("native YouTube source has no pictures")
}
func (w *source) Live(ctx context.Context) (playback.Picture, error) {
	if live, ok := w.Source.(playback.Live); ok {
		return live.Live(ctx)
	}
	return playback.Picture{}, nil
}

// Native drivers produce *youtube.Track. These assertions deliberately pin the
// optional-interface contract; re-evaluate the wrapper if that driver changes.
var (
	_ playback.Fast     = (*youtube.Track)(nil)
	_ playback.Seeker   = (*youtube.Track)(nil)
	_ playback.Live     = (*youtube.Track)(nil)
	_ playback.Pictures = (*youtube.Track)(nil)
	_ playback.Marked   = (*youtube.Track)(nil)
)

func (w *source) Fast() {
	if fast, ok := w.Source.(playback.Fast); ok {
		fast.Fast()
	}
}
func (w *source) Marks() []playback.Mark {
	if m, ok := w.Source.(playback.Marked); ok {
		return m.Marks()
	}
	return nil
}
func (w *source) Logo() string {
	if b, ok := w.Source.(playback.Branded); ok {
		return b.Logo()
	}
	return ""
}

func (w *source) Waiting(waiting bool) { w.waiting.Store(waiting) }

// Active includes a pending native open so ordinary media can cancel it.
func (p *Player) Active() bool {
	s := p.Snapshot()
	return s.State != "idle" && s.State != "error"
}
