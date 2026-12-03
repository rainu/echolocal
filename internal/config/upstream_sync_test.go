package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestUpstreamCalendarLoadsLegacyFileWithoutLosingForkAvatar(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	legacy := []byte(
		`{"calendar":{"entities":"calendar.synthetic","span":"7"},"avatar":{"path":"/models/synthetic.vrm","zoom":150},"speaker":{"volume":3}}`,
	)
	if err := os.WriteFile(path, legacy, 0600); err != nil {
		t.Fatal(err)
	}
	st, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	check := func(c Config) {
		t.Helper()
		if c.Calendar.Entities != "calendar.synthetic" ||
			c.Calendar.Opens() != schema.CalendarMonth ||
			c.Avatar.Path != "/models/synthetic.vrm" ||
			c.Avatar.Zoom != 150 {
			t.Fatalf(
				"legacy settings did not survive calendar schema update: calendar=%+v avatar=%+v",
				c.Calendar,
				c.Avatar,
			)
		}
	}
	check(st.Get())
	if err = st.Set().Speaker().Volume(4); err != nil {
		t.Fatal(err)
	}
	st, err = Load(path)
	if err != nil {
		t.Fatal(err)
	}
	check(st.Get())
}
