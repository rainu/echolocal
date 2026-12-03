//go:build !board_biscuit

package control

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygelfand/libcountertop/pkg/media/photos"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"

	"github.com/ygelfand/echolocal/internal/component"
	connection "github.com/ygelfand/echolocal/internal/openclaw"
)

func TestNodeJSONFeedPolicyAllowsURLAndExplicitSelection(t *testing.T) {
	for _, name := range []string{"feed.url", "feed.enabled", "feed.refresh", "app.source", "wallpaper.source", "saver.source"} {
		if !nodeReviewedSetting("photos", name) {
			t.Fatalf("missing reviewed field %s", name)
		}
	}
	if _, excluded := nodeSettingsExclusions["photos/feed.url"]; excluded {
		t.Fatal("ordinary feed URL must not be excluded")
	}
}

func TestNodeJSONFeedURLReadWriteRoundTrip(t *testing.T) {
	if !catalogIsolated(t) {
		return
	}
	component.Settings = setting.Registry{}
	config := schema.DefaultPhotos()
	component.Settings.Add(
		&photos.Controls{
			Table: photos.NewTable(),
			Read:  func() schema.Photos { return config },
			Save:  func(row photos.Setting, value string) error { return row.Write(&config, value) },
		},
	)
	access := connection.NewNodeAccess(filepath.Join(t.TempDir(), "permissions"))
	registerNodeSettings(access)
	invoke := func(command, raw string) (any, error) {
		return access.Execute(
			context.Background(),
			"echolocal.settings."+command,
			json.RawMessage(raw),
		)
	}
	const url = "https://example.com/feed?token=ordinary-test-value"
	if _, err := invoke(
		"set",
		`{"domain":"photos","name":"feed.url","value":"`+url+`"}`,
	); err != nil {
		t.Fatal(err)
	}
	value, err := invoke("get", `{"domain":"photos","name":"feed.url"}`)
	if err != nil || value.(map[string]any)["value"] != url {
		t.Fatal("URL round trip failed", err)
	}
	exported, err := invoke("export", "{}")
	encoded, _ := json.Marshal(exported)
	if err != nil || !strings.Contains(string(encoded), url) {
		t.Fatal("ordinary URL missing from export", err)
	}
	before := config.Feed.URL
	if _, err := invoke(
		"set",
		`{"domain":"photos","name":"feed.url","value":"file:///invalid"}`,
	); err == nil ||
		config.Feed.URL != before {
		t.Fatal("invalid URL saved")
	}
	if err := access.SetGrants(map[string]bool{"settings": false}); err != nil {
		t.Fatal(err)
	}
	if _, err := invoke(
		"get",
		`{"domain":"photos","name":"feed.url"}`,
	); err == nil ||
		err.Error() != "permission_denied" {
		t.Fatal("URL bypassed settings grant", err)
	}
}
