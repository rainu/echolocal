//go:build !board_biscuit

// Package youtubeidentity shares the native account provider across entry points.
package youtubeidentity

import (
	"sync"

	"github.com/ygelfand/libcountertop/pkg/display/musicapp"
	"github.com/ygelfand/libcountertop/pkg/display/youtubeapp"
	"github.com/ygelfand/libcountertop/pkg/fetch"

	"github.com/ygelfand/echolocal/internal/config"
)

// Get never initializes GUI or playback, so either entry point may call it first.
var Get = sync.OnceValue(func() *youtubeapp.AccountProvider {
	return youtubeapp.NewAccountProvider(
		fetch.Client(musicapp.FetchTime),
		config.YouTubeAccountsSection,
	)
})
