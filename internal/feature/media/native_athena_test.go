//go:build board_athena

package media

import (
	"testing"

	"github.com/ygelfand/echolocal/internal/layout"
)

func TestAthenaAudioUsesInstalledMediaDecoder(t *testing.T) {
	if nativeAudioDecoder() != layout.LegacyDecoder {
		t.Fatal("native audio decoder not wired")
	}
}
