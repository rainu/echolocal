//go:build noscreen

package voice

func routeTalk(v *Voice, slot int) bool { return false }
func stopTalk() bool                    { return false }
