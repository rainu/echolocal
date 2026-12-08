//go:build !board_biscuit

package playout

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/playback"
	shared "github.com/ygelfand/libcountertop/pkg/media/playout"
)

type observedPictures struct{}

func (*observedPictures) Pictured() bool { return true }
func (*observedPictures) Pictures(context.Context) (io.ReadCloser, time.Duration, error) {
	return nil, 0, nil
}

type screenProbe struct {
	shared.Screen
	play func(context.Context, playback.Pictures) error
}

func (s screenProbe) Play(
	ctx context.Context,
	_ shared.Controls,
	pics playback.Pictures,
	_ shared.Feed,
) error {
	return s.play(ctx, pics)
}

func TestObservedScreenCarriesExactSourceAndCancellation(t *testing.T) {
	pics := &observedPictures{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	sentinel := errors.New("decoder failed")
	probe := screenProbe{play: func(got context.Context, source playback.Pictures) error {
		if got.Value(observedSourceKey{}) != pics || source != pics ||
			got.Err() != context.Canceled {
			t.Fatal("source/cancellation lost before decoder")
		}
		return sentinel
	}}
	screen := &sourceScreen{Screen: probe}
	if err := screen.Play(ctx, nil, pics, shared.Feed{}); !errors.Is(err, sentinel) {
		t.Fatal("decoder result lost", err)
	}
}
