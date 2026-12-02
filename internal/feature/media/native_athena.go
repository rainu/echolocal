//go:build board_athena

package media

import "github.com/ygelfand/echolocal/internal/layout"

func nativeAudioDecoder() string { return layout.LegacyDecoder }
