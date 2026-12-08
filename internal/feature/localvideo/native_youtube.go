//go:build !board_biscuit

package localvideo

import (
	"context"

	"github.com/ygelfand/libcountertop/pkg/audio/resample"
	"github.com/ygelfand/libcountertop/pkg/display/musicapp"
	"github.com/ygelfand/libcountertop/pkg/display/video"
	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/sponsorblock"
	"github.com/ygelfand/libcountertop/pkg/media/youtube"

	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/youtubeidentity"
	"github.com/ygelfand/echolocal/internal/hardware/display"
	"github.com/ygelfand/echolocal/internal/hardware/speaker"
)

func nativeResolver() *youtube.Resolver {
	client := fetch.Client(musicapp.FetchTime)
	r := youtube.NewResolver(client, func() playback.Target {
		return video.Target(display.Get(), component.Board().MaxFPS)
	})
	r.Resample = func(from int) func([]int16) []int16 {
		return resample.NewRational(from, speaker.Rate, speaker.Channels).Run
	}
	identity := youtubeidentity.Get()
	r.Account = identity.Account
	r.Profile = identity.Profile
	return r
}

// nativeSkips delegates segment selection to the same upstream service as the app.
func nativeSkips(ctx context.Context, id string) []sponsorblock.Segment {
	segs, err := sponsorblock.Segments(
		ctx,
		fetch.Client(0),
		sponsorblock.URL,
		id,
		config.Get().Cast.YouTube.Skip,
	)
	if err != nil {
		return nil
	}
	return segs
}
