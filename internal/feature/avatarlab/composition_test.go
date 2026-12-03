package avatarlab

import (
	"path/filepath"
	"testing"

	"github.com/ygelfand/echolocal/internal/config"
)

func TestSingleCompositionPersistsAcrossSettingsAndLab(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	config.Use(path)
	a := config.Avatar{Zoom: 230, Yaw: 20, Pitch: 10, X: 30, Y: 40, Background: "image.png"}
	if err := config.AvatarSection.Update(func(v *config.Avatar) { *v = a }); err != nil {
		t.Fatal(err)
	}
	o := Options(a)
	o.Zoom = 1.75
	o.Yaw = -30
	o.PanY = -.5
	if err := SavePresentation(o); err != nil {
		t.Fatal(err)
	}
	config.Use(path)
	got := config.AvatarSection.Read()
	if got.Zoom != 175 || got.Yaw != -30 || got.Y != -50 || got.Background != a.Background {
		t.Fatal("composition lost", got)
	}
	for _, name := range []string{"zoom", "yaw", "pitch", "x", "y", "background", "foreground"} {
		if NewTable().MustRow(name).Name != name {
			t.Fatal("missing canonical setting", name)
		}
	}
}

func TestOnlyCanonicalAvatarSettingsAreExposed(t *testing.T) {
	expected := map[string]bool{}
	for _, name := range []string{"path", "background", "foreground", "zoom", "yaw", "pitch", "x", "y", "idle", "blink", "animation", "mouth_intensity"} {
		expected[name] = true
	}
	for _, row := range NewTable().Rows() {
		if !expected[row.Name] {
			t.Fatal("unexpected setting", row.Name)
		}
		delete(expected, row.Name)
	}
	if len(expected) > 0 {
		t.Fatal("missing settings", expected)
	}
}

func TestModelExpressionSaveDoesNotOverwriteScene(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	config.Use(path)
	before := config.Avatar{
		Zoom:       468,
		Yaw:        -10,
		Pitch:      1,
		X:          -5,
		Y:          168,
		Background: "scene.png",
		Foreground: "front.png",
	}
	if err := config.AvatarSection.Update(func(a *config.Avatar) { *a = before }); err != nil {
		t.Fatal(err)
	}
	camera := Options(before)
	camera.Zoom = 1
	camera.Yaw = 90
	camera.PanX = 2
	camera.PanY = 0
	camera.MouthIntensity = 0
	camera.Animation = false
	if err := SaveExpression(camera); err != nil {
		t.Fatal(err)
	}
	got := config.AvatarSection.Read()
	if got.Zoom != before.Zoom || got.Yaw != before.Yaw || got.X != before.X || got.Y != before.Y ||
		got.Background != before.Background ||
		got.Foreground != before.Foreground ||
		got.MouthPercent() != 0 ||
		!got.AnimationDisabled {
		t.Fatal("model expression save moved the scene", got)
	}
}
