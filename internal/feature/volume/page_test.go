package volume

import (
	"testing"

	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/videopage"

	"github.com/ygelfand/echolocal/internal/config"
)

func TestVideoMediaControlsDoNotOpenVolumePopup(t *testing.T) {
	video := &videopage.Page{}
	if !inlineMedia(video, config.StreamMedia) {
		t.Fatal("video media control would be obscured")
	}
	for _, s := range config.Streams() {
		if s != config.StreamMedia && inlineMedia(video, s) {
			t.Fatal("unrelated stream lost popup")
		}
	}
	if inlineMedia(&sharedshell.Page{}, config.StreamMedia) {
		t.Fatal("other pages lost popup")
	}
}
