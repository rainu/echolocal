//go:build !board_athena

package media

import "testing"

func TestOtherBoardsKeepTheirAudioPath(t *testing.T) {
	if nativeAudioDecoder() != "" {
		t.Fatal("unexpected native audio dependency")
	}
}
