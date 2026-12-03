//go:build !board_biscuit

package control

import (
	"encoding/json"
	"strings"
	"testing"

	esphome "github.com/ygelfand/go-esphome-device"
)

func TestMediaURLReceiptIsNotPlaybackSuccess(t *testing.T) {
	for _, tc := range []struct {
		name, id     string
		announcement bool
	}{
		{"regular", "test-request", false}, {"video", "", false}, {"announcement", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := nodeMediaReceipt(
				esphome.MediaCommand{
					HasMediaURL:  true,
					MediaURL:     "https://example.invalid/private?token=secret",
					Announcement: tc.announcement,
				},
				tc.id,
			)
			if r["accepted"] != true || r["done"] != nil {
				t.Fatal(r)
			}
			if tc.id != "" && !strings.Contains(r["message"].(string), "echolocal.audio.status") {
				t.Fatal("missing exact status wire command")
			}
			if tc.id != "" && r["requestId"] != tc.id {
				t.Fatal(r)
			}
			raw, _ := json.Marshal(r)
			if strings.Contains(string(raw), "private") || strings.Contains(string(raw), "secret") {
				t.Fatal("source leaked")
			}
		})
	}
	if nodeMediaReceipt(esphome.MediaCommand{}, "")["done"] != true {
		t.Fatal("synchronous controls changed")
	}
	description, _ := nodeContract("audio.status")
	if !strings.Contains(description, "requestId") || !strings.Contains(description, "last 32") {
		t.Fatal("missing caller contract")
	}
}
