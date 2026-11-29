package savervideo

import (
	"testing"

	"github.com/ygelfand/libcountertop/pkg/display/ui"
	"github.com/ygelfand/libcountertop/pkg/media/photos"
)

func TestInvalidSaverSourceFailsBeforeOpeningHardware(t *testing.T) {
	for _, raw := range []string{"", "file:///private", "https://user:password@media.example/video", "https://media.example/video#fragment"} {
		session, err := Start(
			photos.Picture{URL: raw, MIME: "video/mp4"},
			func() ui.Rect { return ui.Rect{W: 1280, H: 800} },
		)
		if err == nil || session != nil {
			t.Fatal("invalid source started playback")
		}
	}
}
