//go:build !board_biscuit

package clawtalk

import "testing"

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
