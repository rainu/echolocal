//go:build !board_biscuit

package clawtalk

import (
	"github.com/ygelfand/echolocal/internal/avatar"
	"sync/atomic"
	"testing"
	"time"
)

func TestViewSwitchNeverStartsOrEndsTalk(t *testing.T) {
	r := &fakeAvatar{}
	p := &AvatarPage{Renderer: r, Fullscreen: true}
	for i := 0; i < 100; i++ {
		p.SwitchMode()
		if p.Fullscreen {
			t.Fatal("not conversation")
		}
		p.SwitchMode()
		if !p.Fullscreen {
			t.Fatal("not fullscreen")
		}
	}
	if r.starts != 0 {
		t.Fatal("view switch started renderer or call")
	}
}

type warmAvatar struct {
	fakeAvatar
	stops  atomic.Int32
	hidden atomic.Bool
}

func (r *warmAvatar) Stop()                       { r.stops.Add(1); r.fakeAvatar.Stop() }
func (r *warmAvatar) SetTalkVisible(visible bool) { r.hidden.Store(!visible) }
func TestConversationRoundTripsKeepLoadedRenderer(t *testing.T) {
	r := &warmAvatar{}
	p := &AvatarPage{Renderer: r, Fullscreen: true}
	p.Start(avatar.Viewport{Width: 1280, Height: 800})
	deadline := time.Now().Add(time.Second)
	for !r.Snapshot().Running && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !r.Snapshot().Running {
		t.Fatal("not started")
	}
	for i := 0; i < 100; i++ {
		start := time.Now()
		p.SwitchMode()
		if !r.hidden.Load() || !r.Snapshot().Running {
			t.Fatal("conversation discarded loaded renderer")
		}
		p.SwitchMode()
		if r.hidden.Load() || !r.Snapshot().Running {
			t.Fatal("return did not reveal loaded renderer")
		}
		if time.Since(start) > 100*time.Millisecond {
			t.Fatal("view switch waited for rendering")
		}
	}
	if r.starts != 1 || r.stops.Load() != 0 {
		t.Fatal("view navigation restarted renderer")
	}
	p.Finish()
	if r.Snapshot().Running || r.stops.Load() != 1 {
		t.Fatal("finished Talk retained renderer")
	}
}
