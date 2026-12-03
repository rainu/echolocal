//go:build board_biscuit

package playout

import (
	"github.com/ygelfand/libcountertop/pkg/media/playback"
	"github.com/ygelfand/libcountertop/pkg/media/playout"
)

func screen(_ ...*playback.Navigation) playout.Screen { return nil }
