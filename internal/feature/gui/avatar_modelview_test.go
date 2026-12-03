//go:build !board_biscuit

package gui

import (
	"path/filepath"
	"testing"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/avatarlab"
)

func TestSceneDraftReturnMustNotMoveQuickCamera(t *testing.T) {
	_, p := previewEditFixture(t, 1280, 800)
	camera := avatar.Options{Zoom: 1, Yaw: -60}
	p.lab.app.Configure(camera)
	scene := p.options
	scene.Zoom = 4.68
	scene.PanY = 1.68
	scene.Yaw = 30
	p.Configure(scene)
	p.Close()
	got := p.lab.app.Snapshot().Options
	if got.Zoom != camera.Zoom || got.Yaw != camera.Yaw || got.PanX != camera.PanX ||
		got.PanY != camera.PanY {
		t.Fatal("scene placement moved the model camera")
	}
}

func TestQuickModelCameraDoesNotInheritSceneFraming(t *testing.T) {
	source := avatar.Options{
		Zoom:           4.68,
		Yaw:            -10,
		Pitch:          1,
		PanX:           -.05,
		PanY:           1.68,
		Mouth:          avatar.MouthMicrophone,
		MouthIntensity: .7,
		Animation:      true,
		Blink:          true,
	}
	got := modelViewOptions(source)
	if got.Mouth != avatar.MouthClosed || got.Zoom != 1 || got.Yaw != 0 || got.Pitch != 0 ||
		got.PanX != 0 ||
		got.PanY != 0 ||
		got.Animation != source.Animation ||
		got.MouthIntensity != source.MouthIntensity {
		t.Fatal("not a neutral model-only view", got)
	}
}
func TestSceneEditorUsesCompositionDraftNotQuickCamera(t *testing.T) {
	config.Use(filepath.Join(t.TempDir(), "state.json"))
	if err := config.AvatarSection.Update(
		func(a *config.Avatar) { *a = config.Avatar{Zoom: 468, Yaw: -10, X: -5, Y: 168} },
	); err != nil {
		t.Fatal(err)
	}
	camera := avatar.Options{Zoom: 1.2, Yaw: 90, PanX: 2, MouthIntensity: .8, Animation: true}
	v := &avatarView{app: &avatarGestureController{state: avatar.State{Options: camera}}}
	scene := v.compositionOptions()
	if scene.Zoom != 4.68 || scene.Yaw != -10 || scene.PanY != 1.68 || scene.PanX != -.05 ||
		scene.MouthIntensity != .8 {
		t.Fatal("wrong composition draft", scene)
	}
	scene.Zoom = 2.25
	scene.PanY = -.3
	v.composition = scene
	v.app.Configure(avatar.Options{Zoom: 2, Yaw: -45, MouthIntensity: .4})
	next := v.compositionOptions()
	if next.Zoom != 2.25 || next.PanY != -.3 || next.Yaw != -10 || next.MouthIntensity != .4 {
		t.Fatal("quick camera replaced scene draft", next)
	}
	if avatarlab.Options(config.AvatarSection.Read()).Zoom != 4.68 {
		t.Fatal("navigation persisted draft")
	}
}

func TestLeavingLabDiscardsDeferredMicrophoneRestore(t *testing.T) {
	c := &avatarGestureController{
		state: avatar.State{Running: true, Options: avatar.Options{Mouth: avatar.MouthClosed}},
	}
	v := &avatarView{app: c, returnMouth: avatar.MouthMicrophone, returnMouthPending: true}
	v.Close()
	if v.returnMouthPending || c.state.Running {
		t.Fatal("closed Lab retained deferred microphone activation")
	}
}
