package chatapp

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
)

func TestFollowTalkSelectsExactSessionAndNeverOwnsCall(t *testing.T) {
	f := &fakeRPC{}
	a := fixture(f)
	starts, stops := 0, 0
	a.startTalk = func(Session) (uint64, error) { starts++; return 1, nil }
	a.stopTalk = func(uint64) bool { stops++; return true }
	target := Session{Key: "agent:test:a", SessionID: "existing-id"}
	generation := uint64(7)
	a.FollowTalk(func() (Session, uint64) { return target, generation })
	a.reload(context.Background(), a.epoch, f)
	s := a.Snapshot()
	if s.Selected.Key != target.Key || s.Selected.SessionID != target.SessionID ||
		len(s.Messages) != 1 ||
		!s.Talk ||
		s.TalkGeneration != 7 {
		t.Fatal("wrong bound history", s)
	}
	for i := 0; i < 100; i++ {
		a.Select("agent:test:b")
		a.Talk()
		a.Close()
		a.SyncTalk()
	}
	if starts != 0 || stops != 0 {
		t.Fatal("observer affected call", starts, stops)
	}
	// Transfer to a different incarnation must clear the old transcript immediately,
	// including a stale Talk generation whose routing key has not changed.
	target = Session{Key: "agent:test:b", SessionID: "transferred"}
	generation = 8
	s = a.Snapshot()
	if s.Selected != target || len(s.Messages) != 0 || s.HistoryReady || s.TalkGeneration != 8 {
		t.Fatal("stale transfer", s)
	}
	target = Session{} // exact-socket metadata missing during reconnect: no fallback.
	s = a.Snapshot()
	if s.Selected.Key != "" || len(s.Messages) != 0 {
		t.Fatal("reconnect guessed last session", s)
	}
}

type followRPC struct {
	mu               sync.Mutex
	title            string
	entered, release chan struct{}
}

func (f *followRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (f *followRPC) Call(ctx context.Context, method string, params, result any) error {
	f.mu.Lock()
	title := f.title
	f.mu.Unlock()
	raw := map[string]any{}
	switch method {
	case "sessions.list":
		raw["sessions"] = []Session{{Key: "unrelated", SessionID: "unrelated-id"}}
	case "sessions.describe":
		raw["session"] = Session{Key: "agent:test:a", SessionID: "exact", Label: title}
	case "chat.history":
		if f.entered != nil {
			close(f.entered)
			<-f.release
		}
		raw["sessionId"] = "exact"
		raw["messages"] = []Message{{Role: "assistant", Content: json.RawMessage(`"current tail"`)}}
	}
	if result != nil {
		b, _ := json.Marshal(raw)
		return json.Unmarshal(b, result)
	}
	return nil
}
func TestFollowTalkFindsExcludedSessionAndRenameWithoutRebinding(t *testing.T) {
	f := &followRPC{title: "Original"}
	a := New(nil, func() {}, nil, nil, func() bool { return true })
	target := Session{Key: "agent:test:a", SessionID: "exact"}
	a.FollowTalk(func() (Session, uint64) { return target, 1 })
	a.reload(context.Background(), a.epoch, f)
	before := a.Snapshot()
	if before.Selected.Label != "Original" || len(before.Messages) != 1 {
		t.Fatal(before)
	}
	f.title = "Renamed"
	a.reload(context.Background(), a.epoch, f)
	after := a.Snapshot()
	if after.Selected.Label != "Renamed" || after.Generation != before.Generation ||
		len(after.Messages) != 1 {
		t.Fatal("rename reset call selection", after)
	}
}
func TestFollowTalkLateHistoryCannotRestorePreviousTranscript(t *testing.T) {
	f := &followRPC{entered: make(chan struct{}), release: make(chan struct{})}
	a := New(nil, func() {}, nil, nil, func() bool { return true })
	var mu sync.Mutex
	target := Session{Key: "agent:test:a", SessionID: "exact"}
	a.FollowTalk(func() (Session, uint64) { mu.Lock(); defer mu.Unlock(); return target, 1 })
	s := a.Snapshot()
	done := make(chan struct{})
	go func() { defer close(done); a.history(context.Background(), a.epoch, s.Generation, f, s.Selected, "") }()
	<-f.entered
	mu.Lock()
	target = Session{Key: "agent:test:b", SessionID: "new"}
	mu.Unlock()
	close(f.release)
	<-done
	s = a.Snapshot()
	if s.Selected.Key != "agent:test:b" || len(s.Messages) != 0 || s.HistoryReady {
		t.Fatal("late old transcript", s)
	}
}
