//go:build board_athena

package media

import (
	"github.com/ygelfand/echolocal/internal/layout"
	"testing"
)

func TestAthenaAudioUsesInstalledMediaDecoder(t *testing.T) {
	if nativeAudioDecoder() != layout.LegacyDecoder {
		t.Fatal("native audio decoder not wired")
	}
}
