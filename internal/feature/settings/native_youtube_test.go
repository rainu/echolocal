//go:build !noscreen

package settings

import "testing"

func TestLegacyYouTubeSettingsPageRemoved(t *testing.T) {
	if _, exists := pages["youtube"]; exists {
		t.Fatal("duplicate YouTube account settings page remains")
	}
}
