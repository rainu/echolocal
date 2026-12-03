//go:build !board_biscuit

package gui

import (
	"fmt"
	"testing"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
)

func TestPreviewGeometryExitAndLabRestore(t *testing.T) {
	old := say.Chosen()
	defer say.Use(old)
	for _, lang := range []string{"en", "de", "it", "vi"} {
		say.Use(lang)
		for _, size := range [][2]int{{1280, 800}, {800, 480}} {
			t.Run(fmt.Sprintf("%s-%d", lang, size[0]), func(t *testing.T) {
				options := avatar.Options{
					Zoom:  9.99,
					Yaw:   33,
					Pitch: 20,
					PanX:  2,
					PanY:  3,
					Mouth: avatar.MouthMicrophone,
					Idle:  true,
				}
				lab := &avatarGestureController{
					state: avatar.State{Options: options, Running: true},
				}
				v := &avatarView{app: lab}
				c := avatar.New(t.TempDir(), nil, func() bool { return false }, func() {})
				c.Configure(avatar.Options{Zoom: 9.99})
				p := &avatarPreview{
					renderer:  c,
					lifecycle: &clawtalk.AvatarPage{Renderer: c},
					lab:       v,
					options:   options,
					running:   true,
					controls:  true,
				}
				w := gogui.NewWindow(
					gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]},
				)
				root := w.TestRender(p.build)
				canvas := avatarCaptionShape(t, root, "avatar-preview-edit-canvas")
				if canvas.Width != float32(size[0]) || canvas.Height != float32(size[1]) {
					t.Fatal("not full canvas", canvas)
				}
				exit := avatarCaptionShape(t, root, "avatar-preview-exit")
				if exit.Y < 0 || exit.Y+exit.Height > float32(size[1]) {
					t.Fatal("exit unreachable", exit)
				}
				p.Close()
				want := options
				want.Mouth = avatar.MouthClosed
				if lab.state.Options != want || v.composition != options || !v.loaded.Load() ||
					!v.resume.Load() {
					t.Fatal("unsaved lab state lost")
				}
			})
		}
	}
}
