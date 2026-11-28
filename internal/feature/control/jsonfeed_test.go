//go:build !board_biscuit

package control

import "testing"

func TestNodeJSONFeedPolicyExcludesURLButAllowsExplicitSelection(t *testing.T) {
	for _, name := range []string{"feed.enabled", "feed.refresh", "app.source", "wallpaper.source", "saver.source"} {
		if !nodeReviewedSetting("photos", name) {
			t.Fatalf("missing reviewed field %s", name)
		}
	}
	if nodeReviewedSetting("photos", "feed.url") {
		t.Fatal("feed URL became readable")
	}
	if _, ok := nodeSettingsExclusions["photos/feed.url"]; !ok {
		t.Fatal("sensitive feed URL has no explicit exclusion")
	}
}
