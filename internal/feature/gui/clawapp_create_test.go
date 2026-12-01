//go:build !board_biscuit

package gui

import (
	"fmt"
	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"
	"strings"
	"testing"
)

func TestCreationFormTouchLayoutAndDynamicChoices(t *testing.T) {
	previous := say.Chosen()
	defer say.Use(previous)
	for _, language := range []string{"en", "de"} {
		say.Use(language)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 320}} {
			for _, picker := range []string{"", "model", "effort"} {
				t.Run(fmt.Sprintf("%s-%dx%d-%s", language, size[0], size[1], picker), func(t *testing.T) {
					v := &clawAppView{look: widgets.NewUI(config.ScreenSection), createPicker: picker}
					state := chatapp.State{Connected: true, Creation: chatapp.Creation{Open: true, Ready: true, AgentID: "test", Model: "provider/current", DefaultModel: "provider/default", Models: []chatapp.Model{{ID: "current", Provider: "provider", ThinkingLevels: []chatapp.ThinkingLevel{{ID: "dynamic", Label: "Dynamic choice"}}}}}}
					w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]})
					root := w.TestRender(func(w *gogui.Window) gogui.View { return v.creationView(w, state, float32(size[1]), nil) })
					actions := avatarCaptionShape(t, root, "claw-create-actions")
					if actions.Y < 0 || actions.Y+actions.Height > float32(size[1])+.5 {
						t.Fatal("actions outside keyboard-contracted viewport", actions)
					}
					id := "claw-create-submit"
					if picker != "" {
						id = "claw-create-back"
					}
					button := avatarCaptionShape(t, root, id)
					if button.Height < 44 || button.Width < 44 {
						t.Fatal("small touch target", button)
					}
					if picker == "model" && !strings.Contains(layoutText(*root), "provider/current") {
						t.Fatal("model catalog missing")
					}
					if picker == "effort" && !strings.Contains(layoutText(*root), "Dynamic choice") {
						t.Fatal("effort catalog missing")
					}
				})
			}
		}
	}
}
