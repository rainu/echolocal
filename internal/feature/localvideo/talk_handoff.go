//go:build !board_biscuit

package localvideo

import (
	"errors"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	shared "github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/youtubeurl"
)

// The handoff sits below the playlist so node, speaker, HA and web requests
// share the same ordering. Pause, stop, seek and volume never end Talk.
type talkHandoffPlayer struct {
	shared.Player
	before func() error
}

func (p *talkHandoffPlayer) Load(m cast.Media, start time.Duration, autoplay bool) error {
	// Reject invalid input before interrupting an otherwise healthy conversation.
	if !shared.ValidURL(m.URL()) {
		return errors.New("invalid video URL")
	}
	if _, recognized, err := youtubeurl.Parse(m.URL()); recognized && err != nil {
		return err
	}
	if autoplay {
		if err := p.before(); err != nil {
			return err
		}
	}
	return p.Player.Load(m, start, autoplay)
}

func (p *talkHandoffPlayer) Play() error {
	switch p.Player.Snapshot().State {
	case "loading", "playing", "paused":
		if err := p.before(); err != nil {
			return err
		}
	}
	return p.Player.Play()
}
