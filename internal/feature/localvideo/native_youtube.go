//go:build !board_biscuit

package localvideo

import (
	"context"
	"sync"

	"github.com/ygelfand/libcountertop/pkg/audio/resample"
	"github.com/ygelfand/libcountertop/pkg/display/video"
	"github.com/ygelfand/libcountertop/pkg/fetch"
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/sponsorblock"
	"github.com/ygelfand/libcountertop/pkg/media/youtube"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"

	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/hardware/display"
	"github.com/ygelfand/echolocal/internal/hardware/speaker"
)

func nativeResolver() *youtube.Resolver {
	client := fetch.Client(0)
	r := youtube.NewResolver(client, func() playback.Target {
		return video.Target(display.Get(), component.Board().MaxFPS)
	})
	r.Resample = func(from int) func([]int16) []int16 {
		return resample.NewRational(from, speaker.Rate, speaker.Channels).Run
	}
	// Shares the native app's canonical settings section, not the browser profile.
	// Credential-bearing values never leave this callback or enter diagnostics.
	var mu sync.Mutex
	var saved schema.YouTubeAccount
	var session *youtube.Session
	r.Account = func() *youtube.Session {
		acc, ok := config.YouTubeAccountsSection.Read().Current()
		mu.Lock()
		defer mu.Unlock()
		if !ok {
			saved = schema.YouTubeAccount{}
			session = nil
			return nil
		}
		if session == nil || saved != acc {
			session = youtube.NewSession(client, youtube.Account{
				Client: youtube.Client{ID: acc.Client, Secret: acc.Secret}, Refresh: acc.Refresh,
			})
			saved = acc
		}
		return session
	}
	visitor := youtube.NewVisitor(config.YouTubeAccountsSection.Read().Visitor, func(id string) {
		_ = config.YouTubeAccountsSection.Update(func(s *schema.YouTubeAccounts) { s.Visitor = id })
	})
	r.Profile = func() *youtube.Visitor {
		if config.YouTubeAccountsSection.Read().Anonymous() {
			return visitor
		}
		return nil
	}
	return r
}

// nativeSkips delegates segment selection to the same upstream service as the app.
func nativeSkips(ctx context.Context, id string) []sponsorblock.Segment {
	segs, err := sponsorblock.Segments(ctx, fetch.Client(0), sponsorblock.URL, id, config.Get().Cast.YouTube.Skip)
	if err != nil {
		return nil
	}
	return segs
}
