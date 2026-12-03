//go:build !board_biscuit

package settings

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/say"
)

func TestYouTubeConnectionLabelsAndServiceEntryAreLocalized(t *testing.T) {
	before := say.Chosen()
	t.Cleanup(func() { say.Use(before) })
	for _, lang := range []string{"en", "de", "it", "vi"} {
		say.Use(lang)
		for _, key := range []string{"checking_hint", "status_unknown", "no_code", "load_failed", "browser_failed", "checking", "disconnected", "linking", "connected", "expired", "error", "status", "premium", "code", "connect", "refresh", "cancel", "disconnect", "confirm", "remove", "back"} {
			if youtubeText(key) == "" {
				t.Errorf("missing %s/%s", lang, key)
			}
		}
		if say.T("features.youtube") != "YouTube" {
			t.Errorf("service entry missing for %s", lang)
		}
	}
}

func TestYouTubeNativeFailureCategories(t *testing.T) {
	before := say.Chosen()
	t.Cleanup(func() { say.Use(before) })
	for _, lang := range []string{"en", "de", "it", "vi"} {
		say.Use(lang)
		noCode := youtubeFailureText("No activation code received. Try again.")
		load := youtubeFailureText("YouTube could not load. Check the network and try again.")
		browser := youtubeFailureText("Could not open YouTube. Try again.")
		unknown := youtubeFailureText(
			"YouTube sign-in status could not be confirmed. Check again; your saved sign-in is unchanged.",
		)
		if unknown != youtubeText("status_unknown") || unknown == load || unknown == browser {
			t.Fatal("unclear status confused with a loading or browser failure", lang)
		}
		if noCode == load || load == browser || browser == noCode {
			t.Fatal("failure categories indistinguishable", lang)
		}
		if youtubeFailureText("unknown private detail") != youtubeText("connect") {
			t.Fatal("raw detail disclosed")
		}
	}
}
