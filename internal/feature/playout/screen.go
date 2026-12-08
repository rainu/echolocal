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
func observedScreen(nav *playback.Navigation, observe func(context.Context, videostream.Stream) videostream.Stream) playout.Screen {
	return playoutscreen.New(playoutscreen.Options{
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
				s = observe(ctx, s)
			}
			player := video.Player{
				Helper:         display.Get().Helper(),
				SecureDecoders: component.Board().SecureDecoders,
			}
			return player.On(ctx, b, s)
		},
	})
}
