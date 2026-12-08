//go:build !board_biscuit

package settings

import "testing"

func TestLegacyYouTubeSettingsPageRemoved(t *testing.T) {
	if _, exists := pages["youtube"]; exists {
		t.Fatal("duplicate YouTube account settings page remains")
	}
}
