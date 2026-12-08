package playout

import (
	"context"

	"github.com/ygelfand/libcountertop/pkg/media/pcm"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/playout"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"

	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/media"
	"github.com/ygelfand/echolocal/internal/hardware/speaker"
)

func New(navigation ...*playback.Navigation) *playout.Output {
	return newOutput(screen(navigation...))
}

// NewObserved uses the same native player screen with source-scoped decoder telemetry.
func NewObserved(
	nav *playback.Navigation,
	observe func(context.Context, playback.Pictures, videostream.Stream) videostream.Stream,
) *playout.Output {
	return newOutput(observedScreen(nav, observe))
}
func newOutput(screen playout.Screen) *playout.Output {
	a := speaker.Sound().Backgrounds()
	return playout.New(
		playout.Options{
			Queue:    speaker.Get().Lane(config.StreamMedia),
			Rate:     speaker.Rate,
			Channels: speaker.Channels,
			DuckDB:   func() float64 { return config.Get().Media.DuckDB },
			Media:    func() playout.Media { return media.Get() },
			Took:     func(p pcm.Producer) { a.Took(p) },
			Gave:     func(p pcm.Producer) { a.Gave(p) },
			Screen:   screen,
		},
	)
}
