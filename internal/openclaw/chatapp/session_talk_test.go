package chatapp

import (
	"context"
	"errors"
	"sync"
	"testing"
)

type liveFixture struct {
	mu    sync.Mutex
	state LiveTalk
	calls []Session
	seen  []LiveTalk
	gate  chan struct{}
	err   error
}

func (f *liveFixture) observe() LiveTalk { f.mu.Lock(); defer f.mu.Unlock(); return f.state }
func (f *liveFixture) set(s LiveTalk)    { f.mu.Lock(); f.state = s; f.mu.Unlock() }
func (f *liveFixture) activate(ctx context.Context, s Session, live LiveTalk) (string, error) {
	f.mu.Lock()
	f.calls = append(f.calls, s)
	f.seen = append(f.seen, live)
	gate, err := f.gate, f.err
	f.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	if err != nil {
		return "", err
	}
	if live.Active {
		return "talk_transfer_accepted", nil
	}
	f.set(LiveTalk{Session: s, Generation: live.Generation + 1, Active: true})
	return "talk_active", nil
}
func unified(f *liveFixture) *App {
	a := fixture(&fakeRPC{})
	a.SessionTalk(f.observe, f.activate)
	return a
}
func TestSessionTalkStartsSelectedExistingAndNeverStopsOnSameTarget(t *testing.T) {
	f := &liveFixture{}
	a := unified(f)
	a.Select("agent:test:b")
	s := a.Snapshot()
	a.Talk(s.Generation)
	wait(t, func() bool { return !a.Snapshot().Busy })
	s = a.Snapshot()
	if !s.Talk || s.Selected.SessionID != "other" || s.TalkAction != "talk_current" {
		t.Fatal(s)
	}
	a.Talk(s.Generation)
	a.Close()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 || f.calls[0].Key != "agent:test:b" || f.calls[0].SessionID != "other" {
		t.Fatal(f.calls)
	}
}
func TestSessionTalkBrowseTransferAcceptedThenActualTarget(t *testing.T) {
	f := &liveFixture{
		state: LiveTalk{
			Session:    Session{Key: "agent:test:a", SessionID: "existing-id"},
			Generation: 7,
			Active:     true,
		},
	}
	a := unified(f)
	a.Select("agent:test:b")
	s := a.Snapshot()
	if s.Selected.Key != "agent:test:b" || s.Talk || s.TalkAction != "talk_transfer" ||
		s.Live.Session.Key != "agent:test:a" {
		t.Fatal(s)
	}
	a.Talk(s.Generation)
	wait(t, func() bool { return !a.Snapshot().Busy })
	s = a.Snapshot()
	if s.Notice != "talk_transfer_accepted" || s.Talk {
		t.Fatal("receipt reported completion", s)
	}
	f.set(
		LiveTalk{
			Session:    Session{Key: "agent:test:a", SessionID: "existing-id"},
			Generation: 7,
			Active:     true,
			Pending:    true,
			Transfer:   "confirming",
		},
	)
	a.Snapshot()
	a.Select("agent:test:a")
	if a.Snapshot().Selected.Key != "agent:test:b" {
		t.Fatal("selection changed during handoff")
	}
	f.set(
		LiveTalk{
			Session:    Session{Key: "agent:test:b", SessionID: "other"},
			Generation: 8,
			Active:     true,
			Transfer:   "completed",
		},
	)
	s = a.Snapshot()
	if !s.Talk || s.Selected.Key != "agent:test:b" || s.TalkGeneration != 8 ||
		s.Notice != "talk_transferred" {
		t.Fatal(s)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 || f.seen[0].Generation != 7 {
		t.Fatal(f.calls, f.seen)
	}
}
func TestSessionTalkStaleFrameConcurrentClickAndFailure(t *testing.T) {
	f := &liveFixture{gate: make(chan struct{}), err: errors.New("offline")}
	a := unified(f)
	stale := a.Snapshot().Generation
	a.Select("agent:test:b")
	a.Talk(stale)
	if a.Snapshot().Busy {
		t.Fatal("stale action")
	}
	a.Talk(a.Snapshot().Generation)
	a.Talk()
	a.Select("agent:test:a")
	if a.Snapshot().Selected.Key != "agent:test:b" {
		t.Fatal("selection changed during lookup")
	}
	close(f.gate)
	wait(t, func() bool { return !a.Snapshot().Busy })
	s := a.Snapshot()
	if s.Talk || s.Notice != "talk_failed" {
		t.Fatal(s)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 {
		t.Fatal("duplicate", f.calls)
	}
}
func TestSessionTalkExternalChangeRecoveryAndMetadataGap(t *testing.T) {
	aSession := Session{Key: "agent:test:a", SessionID: "existing-id"}
	f := &liveFixture{state: LiveTalk{Session: aSession, Generation: 7, Active: true}}
	a := unified(f)
	a.Select("agent:test:b")
	f.set(LiveTalk{Generation: 7, Active: true})
	if s := a.Snapshot(); s.Selected.Key != "agent:test:b" || s.Talk {
		t.Fatal(s)
	}
	f.set(LiveTalk{Session: aSession, Generation: 7, Active: true})
	if a.Snapshot().Selected.Key != "agent:test:b" {
		t.Fatal("fresh metadata undid browsing")
	}
	f.set(LiveTalk{Session: aSession, Generation: 8, Active: true, Transfer: "recovered"})
	s := a.Snapshot()
	if s.Selected.Key != aSession.Key || !s.Talk || s.Notice != "talk_recovered" {
		t.Fatal(s)
	}
	f.set(
		LiveTalk{
			Session:    Session{Key: "agent:test:b", SessionID: "new-incarnation"},
			Generation: 9,
			Active:     true,
		},
	)
	s = a.Snapshot()
	if s.Selected.SessionID != "new-incarnation" || len(s.Messages) != 0 || s.HistoryReady {
		t.Fatal(s)
	}
}
func TestSessionTalkCloseAndLateResultCannotMutateReopenedView(t *testing.T) {
	f := &liveFixture{gate: make(chan struct{}), err: errors.New("failed")}
	a := unified(f)
	a.Talk()
	a.Close()
	a.mu.Lock()
	a.state.Notice = "new_view"
	a.mu.Unlock()
	close(f.gate)
	wait(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) == 1 })
	if a.Snapshot().Notice != "new_view" {
		t.Fatal("late result changed view")
	}
}

func TestSessionTalkFailedSetupKeepsFailureInsteadOfEndedNotice(t *testing.T) {
	f := &liveFixture{}
	a := unified(f)
	a.activateTalk = func(context.Context, Session, LiveTalk) (string, error) {
		f.set(LiveTalk{Generation: 1, Active: true, Pending: true})
		a.SyncTalk()
		f.set(LiveTalk{Generation: 1})
		return "", errors.New("setup_failed")
	}
	a.Talk()
	wait(t, func() bool { return !a.Snapshot().Busy })
	if s := a.Snapshot(); s.Notice != "talk_failed" || s.Live.Active {
		t.Fatal(s)
	}
}
