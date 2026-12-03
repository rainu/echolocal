package config

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestAvatarPresentationMigrationPreservesVisibleComposition(t *testing.T) {
	raw := `{"path":"/model.vrm","background":"retired.png","zoom":900,"yaw":180,"fullscreen_background":"visible.png","fullscreen_foreground":"front.png","fullscreen_zoom":468,"fullscreen_yaw":-10,"fullscreen_pitch":1,"fullscreen_x":-5,"fullscreen_y":168,"mouth_intensity":0,"idle_disabled":true,"talk_mode":"split_screen"}`
	var a Avatar
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	if a.Path != "/model.vrm" || a.Background != "visible.png" || a.Foreground != "front.png" ||
		a.Zoom != 468 ||
		a.Yaw != -10 ||
		a.Pitch != 1 ||
		a.X != -5 ||
		a.Y != 168 ||
		a.MouthPercent() != 0 ||
		!a.IdleDisabled {
		t.Fatal("visible presentation changed", a)
	}
	encoded, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, retired := range []string{"fullscreen_", "talk_mode", "retired.png", "split_screen"} {
		if strings.Contains(string(encoded), retired) {
			t.Fatal("retired storage survived", retired)
		}
	}
	var again Avatar
	if err := json.Unmarshal(encoded, &again); err != nil || !reflect.DeepEqual(again, a) {
		t.Fatal("canonical round trip", again, err)
	}
}
func TestAvatarMigrationPreservesClearedLayersAndZeroCoordinates(t *testing.T) {
	var a Avatar
	if err := json.Unmarshal(
		[]byte(
			`{"background":"retired.png","foreground":"retired-front.png","zoom":999,"x":250,"talk_mode":"fullscreen"}`,
		),
		&a,
	); err != nil {
		t.Fatal(err)
	}
	if a.Background != "" || a.Foreground != "" || a.Presentation().Zoom != 100 || a.X != 0 {
		t.Fatal("retired data revived", a)
	}
	b, _ := json.Marshal(Avatar{Zoom: 225, X: 40, Background: "current.png"})
	if err := json.Unmarshal(
		b,
		&a,
	); err != nil || a.Zoom != 225 || a.X != 40 ||
		a.Background != "current.png" {
		t.Fatal("canonical data migrated twice", a, err)
	}
}
