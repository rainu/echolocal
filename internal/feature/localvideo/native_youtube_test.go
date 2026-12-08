//go:build !board_biscuit

package localvideo

import "testing"

func TestNativeVersusLegacyAccountRouting(t *testing.T) {
	for _, state := range []string{"connected", "linking", "checking", "error", "disconnected", "expired", "future"} {
		for _, native := range []bool{false, true} {
			want := !native && state != "disconnected" && state != "expired"
			if got := browserRoute(state, native); got != want {
				t.Fatal(state, native, got, want)
			}
		}
	}
}
