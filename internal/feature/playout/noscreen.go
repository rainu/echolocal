//go:build board_biscuit

package playout

import (
	"context"

	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/playout"
	"github.com/ygelfand/libcountertop/pkg/media/videostream"
)

func screen(_ ...*playback.Navigation) playout.Screen { return nil }

func observedScreen(
	_ *playback.Navigation,
	_ func(context.Context, playback.Pictures, videostream.Stream) videostream.Stream,
) playout.Screen {
	return nil
}
