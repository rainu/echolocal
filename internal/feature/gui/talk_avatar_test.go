//go:build !board_biscuit

package gui

import (
	"testing"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/menu"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
)

type captionTestAvatar struct{ state avatar.State }

func (a *captionTestAvatar) Snapshot() avatar.State    { return a.state }
func (*captionTestAvatar) Start()                      {}
func (*captionTestAvatar) Stop()                       {}
func (*captionTestAvatar) SetViewport(avatar.Viewport) {}

func avatarCaptionShape(t *testing.T, root *gogui.Layout, id string) *gogui.Shape {
	t.Helper()
	if root.Shape != nil && root.Shape.ID == id {
		return root.Shape
	}
	for i := range root.Children {
		if s := avatarCaptionFind(&root.Children[i], id); s != nil {
			return s
		}
	}
	t.Fatal("missing layout", id)
	return nil
}
func avatarCaptionFind(root *gogui.Layout, id string) *gogui.Shape {
	if root.Shape != nil && root.Shape.ID == id {
		return root.Shape
	}
	for i := range root.Children {
		if s := avatarCaptionFind(&root.Children[i], id); s != nil {
			return s
		}
	}
	return nil
}
func avatarCaptionTexts(root *gogui.Layout) []string {
	var out []string
	var walk func(*gogui.Layout)
	walk = func(n *gogui.Layout) {
		if n.Shape != nil && n.Shape.TC != nil {
			out = append(out, n.Shape.TC.Text)
		}
		for i := range n.Children {
			walk(&n.Children[i])
		}
	}
	walk(root)
	return out
}
func avatarCaptionID(t *testing.T, w *gogui.Window, leaf string) string {
	t.Helper()
	ids := w.ResolveID(leaf)
	if len(ids) != 1 {
		t.Fatal(leaf, ids)
	}
	return ids[0]
}

func captionTestPage(
	build func() ([]menu.Row, []func(int)),
	history, stop func(),
	state avatar.State,
) *clawtalk.AvatarPage {
	p := &clawtalk.AvatarPage{CaptionPage: &clawtalk.CaptionPage{Page: &sharedshell.Page{
		Title: "OpenClaw", Build: build, Actions: []sharedshell.Action{
			{Label: say.T("clawtalk.history"), Do: history},
			{Label: say.T("clawtalk.end"), Do: stop},
		},
	}}, Renderer: &captionTestAvatar{state: state}}
	// Layout tests must not start a native process or an audio conversation.
	p.Finish()
	return p
}
func TestTalkAvatarOnlyFullscreenChrome(t *testing.T) {
	p := captionTestPage(
		func() ([]menu.Row, []func(int)) { return nil, nil },
		func() {},
		func() {},
		avatar.State{},
	)
	p.Fullscreen = true
	w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	root := w.TestRender(func(w *gogui.Window) gogui.View { return talkAvatarView(w, p) })
	avatarCaptionShape(t, root, "talk-fullscreen")
	for _, id := range []string{"talk-avatar-left", "talk-avatar-canvas", "talk-avatar-transcript"} {
		if avatarCaptionFind(root, id) != nil {
			t.Fatal("obsolete split layout", id)
		}
	}
}
