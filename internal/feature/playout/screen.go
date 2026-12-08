//go:build !board_biscuit

package playout

import (
	"context"

	"github.com/ygelfand/libcountertop/pkg/display/geometry"
	"github.com/ygelfand/libcountertop/pkg/display/playoutscreen"
	"github.com/ygelfand/libcountertop/pkg/display/video"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/playout"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"

	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/feature/videoplayer"
	"github.com/ygelfand/echolocal/internal/hardware/display"
)

func screen(navigation ...*playback.Navigation) playout.Screen {
	var nav *playback.Navigation
	if len(navigation) > 0 {
		nav = navigation[0]
	}
	return observedScreen(nav, nil)
}

func observedScreen(
	nav *playback.Navigation,
	observe func(context.Context, playback.Pictures, videostream.Stream) videostream.Stream,
) playout.Screen {
	base := playoutscreen.New(playoutscreen.Options{
		Navigation: nav,
		NewPage:    videoplayer.NewPage,
		NewUnder: func() *videostream.Beneath {
			return &videostream.Beneath{
				Rotation: func() geometry.Orientation { return display.Get().Orientation() },
				Size:     func() (int, int) { return display.Get().Native() },
			}
		},
		Video: func(ctx context.Context, b *videostream.Beneath, s videostream.Stream) (videostream.Report, error) {
			if observe != nil {
				pics, _ := ctx.Value(observedSourceKey{}).(playback.Pictures)
				s = observe(ctx, pics, s)
			}
			player := video.Player{
				Helper:         display.Get().Helper(),
				SecureDecoders: component.Board().SecureDecoders,
			}
			return player.On(ctx, b, s)
		},
	})
	return &sourceScreen{Screen: base}
}

// The source identity travels with the exact Play call, never a global current
// source sampled later when the decoder finally starts.
type observedSourceKey struct{}
type sourceScreen struct{ playout.Screen }

func (s *sourceScreen) Play(
	ctx context.Context,
	c playout.Controls,
	pics playback.Pictures,
	f playout.Feed,
) error {
	return s.Screen.Play(context.WithValue(ctx, observedSourceKey{}, pics), c, pics, f)
}

// Owns preserves the optional page-ownership contract used by feed autoplay.
// Embedding playout.Screen alone does not promote this concrete-screen method.
func (s *sourceScreen) Owns(view any) bool {
	owner, ok := s.Screen.(interface{ Owns(any) bool })
	return ok && owner.Owns(view)
}

// NewObserved uses the same native player screen with source-scoped decoder telemetry.
func NewObserved(
	nav *playback.Navigation,
	observe func(context.Context, playback.Pictures, videostream.Stream) videostream.Stream,
) *playout.Output {
	return newOutput(observedScreen(nav, observe))
}
