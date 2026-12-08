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
	"github.com/ygelfand/libcountertop/pkg/media/videostream"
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

type ownershipProbe struct {
	shared.Screen
	page any
}

func (s ownershipProbe) Owns(view any) bool { return view == s.page }

func TestScreenConstructorsPreserveOwnershipCapability(t *testing.T) {
	for name, candidate := range map[string]shared.Screen{
		"ordinary": screen(),
		"observed": observedScreen(nil, func(_ context.Context, _ playback.Pictures, stream videostream.Stream) videostream.Stream {
			return stream
		}),
	} {
		t.Run(name, func(t *testing.T) {
			owner, ok := candidate.(interface{ Owns(any) bool })
			if !ok {
				t.Fatal("screen hides optional page ownership")
			}
			if owner.Owns(nil) {
				t.Fatal("unopened screen owns nil page")
			}
		})
	}
}

func TestSourceScreenPreservesOutputPageOwnership(t *testing.T) {
	page, other := new(int), new(int)
	wrapped := &sourceScreen{Screen: ownershipProbe{page: page}}
	output := shared.New(shared.Options{Screen: wrapped})
	if !output.OwnsPage(page) {
		t.Fatal("wrapped output lost its player page")
	}
	if output.OwnsPage(other) || output.OwnsPage(nil) {
		t.Fatal("wrapped output claimed another page")
	}
	output = shared.New(shared.Options{Screen: &sourceScreen{Screen: screenProbe{}}})
	if output.OwnsPage(page) {
		t.Fatal("screen without ownership claimed a page")
	}
}
