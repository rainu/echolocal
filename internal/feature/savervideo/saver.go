package savervideo

import (
	"context"
	"errors"

	"github.com/ygelfand/libcountertop/pkg/audio/resample"
	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/idleview"
	"github.com/ygelfand/libcountertop/pkg/display/playoutscreen"
	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/display/video"
	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/photos"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/playout"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"

	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/feedvideo"
	"github.com/ygelfand/echolocal/internal/hardware/display"
)

// Start renders silently beneath the saver clock and wake targets. It has
// no foreground player page, media session, speaker lane or shared-player scope.
func Start(pic photos.Picture, area func() ui.Rect) (idleview.VideoSession, error) {
	client := fetch.Client(0)
	transport := feedvideo.New(client.Transport)
	client.Transport = transport
	target, err := transport.Select(pic.URL)
	if err != nil {
		return nil, err
	}
	screen := playoutscreen.New(playoutscreen.Options{
		Inline: true,
		NewUnder: func() *videostream.Beneath {
			return &videostream.Beneath{
				Rotation: func() geometry.Orientation { return display.Get().Orientation() },
				Size:     func() (int, int) { return display.Get().Native() },
				Area:     func() geometry.Rect { r := area(); return geometry.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H} },
			}
		},
		Video: func(ctx context.Context, b *videostream.Beneath, st videostream.Stream) (videostream.Report, error) {
			return (video.Player{Helper: display.Get().Helper(), SecureDecoders: component.Board().SecureDecoders}).On(
				ctx,
				b,
				st,
			)
		},
	})
	p := urlplayer.New(urlplayer.Options{
		Output:   playout.NewSilent(screen),
		Screen:   true,
		HTTP:     client,
		Native:   nativeDecoder(),
		Target:   func() playback.Target { return video.Target(display.Get(), component.Board().MaxFPS) },
		Resample: func(from int) func([]int16) []int16 { return resample.NewRational(from, 48000, 2).Run },
	})
	if err = p.Load(
		cast.Media{
			ContentID:   target,
			ContentType: pic.MIME,
			StreamType:  cast.StreamBuffered,
			Metadata:    cast.Metadata{Title: "Feed saver video"},
		},
		0,
		true,
	); err != nil {
		return nil, err
	}
	scope := p.ScopeFor(target)
	if scope == nil {
		_ = p.Stop()
		return nil, errors.New("saver video unavailable")
	}
	return &saverPlayback{scope: scope}, nil
}

type saverPlayback struct{ scope *urlplayer.Scope }

func (p *saverPlayback) State() string {
	s := p.scope.Snapshot()
	if s.Ended {
		return "ended"
	}
	return s.State
}
func (p *saverPlayback) Stop() { p.scope.Stop() }
