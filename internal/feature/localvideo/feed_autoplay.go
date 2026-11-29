//go:build !board_biscuit

package localvideo

import (
	"errors"

	"github.com/ygelfand/libcountertop/pkg/display/photosview"
	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/photos"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"

	featureshell "github.com/ygelfand/echolocal/internal/feature/shell"
)

type feedPlayback struct {
	scope    *urlplayer.Scope
	ownsPage func(any) bool
}

func (r *Receiver) AutoplayFeed(pic photos.Picture) (photosview.VideoSession, error) {
	if r.direct == nil || r.feed == nil || r.ownsPage == nil {
		return nil, errors.New("feed player unavailable")
	}
	target, err := r.feed.Select(pic.URL)
	if err != nil {
		return nil, err
	}
	err = r.player.Load(cast.Media{
		ContentID: target, ContentType: pic.MIME, StreamType: cast.StreamBuffered,
		Metadata: cast.Metadata{Title: "Feed video"},
	}, 0, true)
	if err != nil {
		return nil, err
	}
	scope := r.direct.ScopeFor(target)
	if scope == nil {
		return nil, errors.New("feed playback replaced")
	}
	return &feedPlayback{scope: scope, ownsPage: r.ownsPage}, nil
}

func (p *feedPlayback) State() string {
	s := p.scope.Snapshot()
	if s.Ended {
		return "ended"
	}
	return s.State
}
func (p *feedPlayback) Foreground() bool {
	return p.scope.Current() && p.ownsPage != nil && p.ownsPage(featureshell.Get().Top())
}
func (p *feedPlayback) Stop() { p.scope.Stop() }
