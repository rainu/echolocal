//go:build !board_biscuit

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
)

func TestCreationFormTouchLayoutAndDynamicChoices(t *testing.T) {
	previous := say.Chosen()
	defer say.Use(previous)
	for _, language := range []string{"en", "de"} {
		say.Use(language)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 320}} {
			for _, picker := range []string{"", "model", "effort"} {
				t.Run(
					fmt.Sprintf("%s-%dx%d-%s", language, size[0], size[1], picker),
					func(t *testing.T) {
						v := &clawAppView{look: widgets.NewUI(config.ScreenSection)}
						state := chatapp.State{
							Connected: true,
							Creation: chatapp.Creation{
								Open:         true,
								Ready:        true,
								AgentID:      "test",
								Model:        "provider/current",
								DefaultModel: "provider/default",
								Models: []chatapp.Model{
									{
										ID:       "current",
										Provider: "provider",
										ThinkingLevels: []chatapp.ThinkingLevel{
											{ID: "dynamic", Label: "Dynamic choice"},
										},
									},
								},
							},
						}
						w := gogui.NewWindow(
							gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]},
						)
						root := w.TestRender(
							func(w *gogui.Window) gogui.View { return v.creationView(w, state, float32(size[1]), nil) },
						)
						model := avatarCaptionShape(t, root, "claw-create-model")
						effort := avatarCaptionShape(t, root, "claw-create-effort")
						if model.Y != effort.Y || model.X+model.Width > effort.X+.5 ||
							effort.X+effort.Width > float32(size[0]) {
							t.Fatal("dropdowns not in one row", model, effort)
						}
						if model.Height < 44 || effort.Height < 44 {
							t.Fatal("small dropdown touch targets", model, effort)
						}
						if strings.Contains(layoutText(*root), appText("create_hint")) ||
							strings.Contains(layoutText(*root), "Agent:") {
							t.Fatal("unrequested help text")
						}
						if picker != "" {
							if err := w.TestClick(
								avatarCaptionID(t, w, "claw-create-"+picker),
							); err != nil {
								t.Fatal(err)
							}
							root = w.TestRender(nil)
						}
						actions := avatarCaptionShape(t, root, "claw-create-actions")
						if actions.Y < 0 || actions.Y+actions.Height > float32(size[1])+.5 {
							t.Fatal("actions outside keyboard-contracted viewport", actions)
						}
						id := "claw-create-submit"

						button := avatarCaptionShape(t, root, id)
						cancel := avatarCaptionShape(t, root, "claw-create-cancel")
						if cancel.Y != button.Y || button.Y < float32(size[1])-80 {
							t.Fatal("actions not in bottom footer", cancel, button)
						}
						if button.Height < 44 || button.Width < 44 {
							t.Fatal("small touch target", button)
						}
						if picker == "model" &&
							!strings.Contains(layoutText(*root), "provider/current") {
							t.Fatal("model catalog missing")
						}
						if picker == "effort" &&
							!strings.Contains(layoutText(*root), "Dynamic choice") {
							t.Fatal("effort catalog missing")
						}
					},
				)
			}
		}
	}
}

type creationViewRPC struct{}

func (creationViewRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (creationViewRPC) Call(_ context.Context, method string, _ any, result any) error {
	payload := "{}"
	switch method {
	case "agents.list":
		payload = `{"defaultId":"test","agents":[{"id":"test","model":{"primary":"provider/default"},"thinkingLevels":[{"id":"low","label":"Low"}]}]}`
	case "models.list":
		payload = `{"models":[{"provider":"provider","id":"current","thinkingLevels":[{"id":"dynamic","label":"Dynamic choice"}]},{"provider":"provider","id":"blocked","available":false}]}`
	}
	if result != nil {
		return json.Unmarshal([]byte(payload), result)
	}
	return nil
}
func TestNewSessionToolbarWithoutSelectedSession(t *testing.T) {
	v := newClawAppView(
		widgets.NewUI(config.ScreenSection),
		func() (chatapp.RPC, error) { return creationViewRPC{}, nil },
	)
	defer v.Close()
	v.Open()
	deadline := time.Now().Add(2 * time.Second)
	for !v.app.Snapshot().Connected && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !v.app.Snapshot().Connected || v.app.Snapshot().Selected.Key != "" {
		t.Fatal("expected connected empty session list")
	}
	w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	root := w.TestRender(v.build)
	button := avatarCaptionShape(t, root, "claw-new-session")
	avatarSwipe(
		w,
		button.X+button.Width/2,
		button.Y+button.Height/2,
		button.X+button.Width/2,
		button.Y+button.Height/2,
	)
	if !v.app.Snapshot().Creation.Open {
		t.Fatal("new session action requires a selected session")
	}
}

func TestCreationDropdownSelections(t *testing.T) {
	v := newClawAppView(
		widgets.NewUI(config.ScreenSection),
		func() (chatapp.RPC, error) { return creationViewRPC{}, nil },
	)
	defer v.Close()
	v.Open()
	deadline := time.Now().Add(2 * time.Second)
	for !v.app.Snapshot().Connected && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	v.app.NewSession()
	deadline = time.Now().Add(2 * time.Second)
	for !v.app.Snapshot().Creation.Ready && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !v.app.Snapshot().Creation.Ready {
		t.Fatal("catalog not ready")
	}
	w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	w.TestRender(v.build)
	for _, choice := range []struct{ id, label string }{
		{"claw-create-model", "provider/current"}, {"claw-create-effort", "Dynamic choice"},
	} {
		if err := w.TestClick(avatarCaptionID(t, w, choice.id)); err != nil {
			t.Fatal(err)
		}
		root := w.TestRender(nil)
		target := poseTextShape(root, choice.label)
		if target == nil {
			t.Fatal("missing dropdown choice", choice)
		}
		avatarSwipe(
			w,
			target.X+target.Width/2,
			target.Y+target.Height/2,
			target.X+target.Width/2,
			target.Y+target.Height/2,
		)
		w.TestRender(nil)
	}
	c := v.app.Snapshot().Creation
	if c.Model != "provider/current" || c.Effort != "dynamic" {
		t.Fatal("dropdown selection lost", c)
	}
}
func TestNewSessionFormReachableBeforeConnection(t *testing.T) {
	v := newClawAppView(
		widgets.NewUI(config.ScreenSection),
		func() (chatapp.RPC, error) { return nil, fmt.Errorf("offline") },
	)
	defer v.Close()
	v.Open()
	w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	root := w.TestRender(v.build)
	b := avatarCaptionShape(t, root, "claw-new-session")
	avatarSwipe(w, b.X+b.Width/2, b.Y+b.Height/2, b.X+b.Width/2, b.Y+b.Height/2)
	if !v.app.Snapshot().Creation.Open ||
		v.app.Snapshot().Creation.Notice != "create_options_failed" {
		t.Fatal(v.app.Snapshot().Creation)
	}
}
