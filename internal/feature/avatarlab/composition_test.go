package avatarlab

import (
	"github.com/ygelfand/echolocal/internal/config"
	"path/filepath"
	"testing"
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
