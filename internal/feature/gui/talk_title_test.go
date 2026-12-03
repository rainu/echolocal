//go:build !board_biscuit

package gui

import (
	"testing"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/avatar"
)

func TestFullscreenHasNoObsoleteSplitHeader(t *testing.T) {
	old := say.Chosen()
	defer say.Use(old)
	for _, lang := range say.Languages() {
		say.Use(lang)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
			p := captionTestPage(nil, func() {}, func() {}, avatar.State{})
			p.Fullscreen = true
			p.SessionTitle = func() string { return "Not fullscreen chrome" }
			w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]})
			root := w.TestRender(func(w *gogui.Window) gogui.View { return talkAvatarView(w, p) })
			if avatarCaptionFind(root, "talk-session-title") != nil ||
				avatarCaptionFind(root, "talk-microphone-status") != nil {
				t.Fatal("obsolete split header")
			}
			avatarCaptionShape(t, root, "talk-fullscreen-switch")
			avatarCaptionShape(t, root, "talk-fullscreen-stop")
		}
	}
}
