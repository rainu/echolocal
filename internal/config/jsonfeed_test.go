package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

func TestJSONFeedPersistsWithoutChangingExistingProviderSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	legacy := `{"photos":{"immich":{"enabled":true,"server":"https://photos.example","key":"synthetic","memories":true},"google":{"enabled":true,"albums":[{"url":"https://photos.example/album","weight":7}]}}}`
	if e := os.WriteFile(path, []byte(legacy), 0600); e != nil {
		t.Fatal(e)
	}
	st, e := Load(path)
	if e != nil {
		t.Fatal(e)
	}
	before := st.Get().Photos
	if before.Feed.Enabled || before.AppSource != schema.SourceExisting {
		t.Fatal("existing config enabled/mixed the feed")
	}
	e = st.Update(func(c *Config) {
		c.Photos.Feed = schema.JSONFeed{
			Enabled: true,
			URL:     "https://feed.example/ranked?q=ordinary",
		}
		c.Photos.AppSource = schema.SourceFeed
	})
	if e != nil {
		t.Fatal(e)
	}
	again, e := Load(path)
	if e != nil {
		t.Fatal(e)
	}
	after := again.Get().Photos
	if after.Feed.URL != "https://feed.example/ranked?q=ordinary" || !after.Feed.Enabled ||
		after.AppSource != schema.SourceFeed ||
		after.Immich != before.Immich ||
		after.Google != before.Google {
		t.Fatal("settings lost during feed persistence")
	}
}
