//go:build !board_athena

package savervideo

import "github.com/ygelfand/libcountertop/pkg/media/urlplayer"

func nativeDecoder() *urlplayer.Native { return nil }
