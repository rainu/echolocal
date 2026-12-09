//go:build !board_biscuit

package control

import (
	"context"
	"errors"
	"sync"
	"time"

	"encoding/json"
	"github.com/ygelfand/libcountertop/pkg/media/cast"
	sharedvideo "github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
	"strings"
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
)

func TestMediaURLReceiptIsNotPlaybackSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, id     string
		announcement bool
	}{
		{"regular", "test-request", false}, {"video", "", false}, {"announcement", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := nodeMediaReceipt(
				esphome.MediaCommand{
					HasMediaURL:  true,
					MediaURL:     "https://example.invalid/private?token=secret",
					Announcement: tc.announcement,
				},
				tc.id,
			)
			if r["accepted"] != true || r["done"] != nil {
				t.Fatal(r)
			}
			if tc.id != "" && !strings.Contains(r["message"].(string), "echolocal.audio.status") {
				t.Fatal("missing exact status wire command")
			}
			if tc.id != "" && r["requestId"] != tc.id {
				t.Fatal(r)
			}
			raw, _ := json.Marshal(r)
			if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secret") {
				t.Fatal("source leaked")
			}
		})
	}
	if nodeMediaReceipt(esphome.MediaCommand{}, "")["done"] != true {
		t.Fatal("synchronous controls changed")
	}
	description, _ := nodeContract("audio.status")
	if !strings.Contains(description, "requestId") || !strings.Contains(description, "last 32") {
		t.Fatal("missing caller contract")
	}
}

type loadingNodeVideo struct {
	mu    sync.Mutex
	state string
	loads int
	queue *sharedvideo.Playlist
}

func (p *loadingNodeVideo) Load(cast.Media, time.Duration, bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.loads++
	p.state = "playing"
	if p.loads > 1 {
		p.state = "loading"
	}
	return nil
}
func (p *loadingNodeVideo) Stop() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = "idle"
	return nil
}
func (*loadingNodeVideo) Play() error              { return nil }
func (*loadingNodeVideo) Pause() error             { return nil }
func (*loadingNodeVideo) Seek(time.Duration) error { return nil }
func (p *loadingNodeVideo) Snapshot() urlplayer.Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()
	return urlplayer.Snapshot{State: p.state}
}
func (p *loadingNodeVideo) NavigateContext(ctx context.Context, previous bool) error {
	return sharedvideo.NavigateContext(ctx, p.queue, previous)
}
func TestNodeVideoLoadingNavigationReturnsPendingAndStopCancels(t *testing.T) {
	p := &loadingNodeVideo{}
	p.queue = sharedvideo.NewPlaylist(p)
	_ = p.queue.LoadLinks([]string{"https://example.com/a", "https://example.com/b"})
	defer p.queue.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	start := time.Now()
	result, err := nodeVideoNavigate(ctx, p, false)
	if err != nil || time.Since(start) > time.Second {
		t.Fatal("Node ignored context", err)
	}
	r, ok := result.(map[string]bool)
	if !ok || !r["accepted"] || !r["pending"] || r["done"] {
		t.Fatal("ambiguous pending receipt", result)
	}
	if p.queue.Snapshot().State != "loading" {
		t.Fatal("deadline cancelled accepted work")
	}
	if err := p.queue.Stop(); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		p.queue.Tick()
	}
	if s := p.queue.Snapshot(); s.State != "idle" || s.PlaylistLength != 0 {
		t.Fatal("stop failed", s)
	}
}
func TestNodeVideoPreCancelledDoesNotStart(t *testing.T) {
	p := &loadingNodeVideo{}
	p.queue = sharedvideo.NewPlaylist(p)
	_ = p.queue.LoadLinks([]string{"https://example.com/a", "https://example.com/b"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := nodeVideoNavigate(ctx, p, false); !errors.Is(err, context.Canceled) ||
		p.loads != 1 {
		t.Fatal(err)
	}
}
