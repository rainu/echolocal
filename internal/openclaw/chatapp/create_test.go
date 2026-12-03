package chatapp

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
)

type createRPC struct {
	mu                          sync.Mutex
	calls                       []string
	requests                    []map[string]any
	fail, badIdentity, runError bool
	gate                        chan struct{}
}

func (f *createRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (f *createRPC) Call(ctx context.Context, method string, params, result any) error {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	var payload any = map[string]any{}
	switch method {
	case "agents.list":
		payload = map[string]any{
			"defaultId": "test",
			"agents": []any{
				map[string]any{
					"id":    "test",
					"model": map[string]any{"primary": "provider/default"},
					"thinkingLevels": []any{
						map[string]any{"id": "dynamic-default", "label": "Default effort"},
					},
				},
			},
		}
	case "models.list":
		p := params.(map[string]any)
		if p["agentId"] != "test" || p["sessionKey"] != nil || p["includeDetails"] != true {
			f.mu.Unlock()
			return errors.New("wrong_catalog")
		}
		payload = map[string]any{
			"models": []any{
				map[string]any{
					"id":       "current",
					"provider": "provider",
					"thinkingLevels": []any{
						map[string]any{"id": "dynamic-effort", "label": "Current effort"},
					},
				},
				map[string]any{"id": "disabled", "provider": "provider", "available": false},
			},
		}
	case "sessions.create":
		p := params.(map[string]any)
		f.requests = append(f.requests, p)
		key := p["key"].(string)
		if f.badIdentity {
			key = "other"
		}
		payload = map[string]any{
			"ok":         true,
			"key":        key,
			"sessionId":  "new-id",
			"entry":      map[string]any{"label": "New"},
			"runStarted": p["message"] != nil,
		}
		if p["model"] != nil {
			payload.(map[string]any)["resolved"] = map[string]any{
				"modelProvider": "provider",
				"model":         "current",
			}
		}
		if p["thinkingLevel"] != nil {
			payload.(map[string]any)["entry"].(map[string]any)["thinkingLevel"] = p["thinkingLevel"]
		}
		if f.runError {
			payload.(map[string]any)["runError"] = "not public"
		}
	}
	fail, gate := f.fail, f.gate
	f.mu.Unlock()
	if method == "sessions.create" {
		if gate != nil {
			<-gate
		}
		if fail {
			return errors.New("rpc_delivery_uncertain")
		}
	}
	if result != nil {
		b, _ := json.Marshal(payload)
		return json.Unmarshal(b, result)
	}
	return nil
}
func createFixture(f *createRPC) *App {
	a := New(
		func() (RPC, error) { return f, nil },
		func() {},
		func(Session) (uint64, error) { panic("Talk started") },
		nil,
		func() bool { return false },
	)
	a.ctx = context.Background()
	a.rpc = f
	a.state.Connected = true
	a.state.Selected = Session{Key: "old", SessionID: "old-id"}
	a.state.Sessions = []Session{a.state.Selected}
	return a
}
func readyCreate(t *testing.T, a *App) {
	t.Helper()
	a.NewSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Loading })
	if !a.Snapshot().Creation.Ready {
		t.Fatal(a.Snapshot().Creation)
	}
}
func TestCreateEmptyWithoutSelectionAndNoTalk(t *testing.T) {
	f := &createRPC{}
	a := createFixture(f)
	a.state.Selected = Session{}
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	s := a.Snapshot()
	if s.Selected.SessionID != "new-id" || s.Creation.Open || s.Notice != "created" {
		t.Fatal(s)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.requests[0]
	if p["message"] != nil || p["model"] != nil || p["thinkingLevel"] != nil {
		t.Fatal(p)
	}
	if len(s.Sessions) != 2 || s.Talk || s.Live.Active {
		t.Fatal("session adoption or voice")
	}
}
func TestCreateUsesCurrentCatalogAndFrozenIdentity(t *testing.T) {
	f := &createRPC{fail: true, gate: make(chan struct{})}
	a := createFixture(f)
	readyCreate(t, a)
	a.CreationModel("provider/current")
	a.CreationEffort("dynamic-effort")
	a.CreationDraft("hello")
	a.CreateSession()
	a.CreateSession()
	a.CreationDraft("changed")
	a.CreationModel("")
	a.Select("old")
	f.mu.Lock()
	gate := f.gate
	f.mu.Unlock()
	close(gate)
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Creation.Notice != "create_uncertain" || a.Snapshot().Selected.Key != "old" {
		t.Fatal("uncertain creation claimed")
	}
	a.CancelCreation()
	a.NewSession()
	f.mu.Lock()
	f.fail = false
	f.gate = nil
	f.mu.Unlock()
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.requests) != 2 || !reflect.DeepEqual(f.requests[0], f.requests[1]) {
		t.Fatal("retry changed request", f.requests)
	}
	p := f.requests[0]
	if p["message"] != "hello" || p["model"] != "provider/current" ||
		p["thinkingLevel"] != "dynamic-effort" {
		t.Fatal(p)
	}
	if a.Snapshot().Selected.SessionID != "new-id" || a.Snapshot().Notice != "sent" {
		t.Fatal("not selected")
	}
}
func TestCreateRejectsUnknownUnavailableEffortAndOversize(t *testing.T) {
	for _, tc := range []struct{ model, effort, message string }{
		{"stale", "", ""}, {"provider/disabled", "", ""}, {"provider/current", "stale", ""},
		{"", "", " " + string(make([]byte, 16001))},
	} {
		f := &createRPC{}
		a := createFixture(f)
		readyCreate(t, a)
		a.CreationModel(tc.model)
		a.CreationEffort(tc.effort)
		a.CreationDraft(tc.message)
		a.CreateSession()
		f.mu.Lock()
		n := len(f.requests)
		f.mu.Unlock()
		if n != 0 || a.Snapshot().Creation.Notice != "create_invalid" {
			t.Fatal("invalid setting dispatched", tc.model, tc.effort)
		}
	}
}
func TestCreateWrongReceiptAndInitialRunFailure(t *testing.T) {
	f := &createRPC{badIdentity: true}
	a := createFixture(f)
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Selected.Key != "old" || !a.Snapshot().Creation.Submitted {
		t.Fatal("wrong session adopted")
	}
	f.mu.Lock()
	f.badIdentity = false
	f.runError = true
	f.mu.Unlock()
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Notice != "created" {
		t.Fatal("empty run error affected empty session")
	}
	f = &createRPC{runError: true}
	a = createFixture(f)
	readyCreate(t, a)
	a.CreationDraft("hello")
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Notice != "created_check_message" ||
		a.Snapshot().Selected.SessionID != "new-id" {
		t.Fatal("partial success hidden")
	}
}
func TestCreateLateReceiptDoesNotRetargetClosedView(t *testing.T) {
	f := &createRPC{gate: make(chan struct{})}
	a := createFixture(f)
	readyCreate(t, a)
	a.CreateSession()
	a.Close()
	close(f.gate)
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Selected.Key != "old" || len(a.Snapshot().Sessions) != 2 {
		t.Fatal("retired view retargeted or receipt lost")
	}
}
func TestCreateDoesNotMoveActiveTalk(t *testing.T) {
	f := &createRPC{}
	a := createFixture(f)
	live := LiveTalk{Active: true, Generation: 7, Session: a.state.Selected}
	a.SessionTalk(
		func() LiveTalk { return live },
		func(context.Context, Session, LiveTalk) (string, error) { panic("Talk transfer") },
	)
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Live != live || a.Snapshot().Selected.SessionID != "new-id" {
		t.Fatal("live target changed")
	}
}

type staleCreationListRPC struct {
	a    *App
	base fakeRPC
}

func (r *staleCreationListRPC) Updates() (<-chan struct{}, func(), error) { return r.base.Updates() }
func (r *staleCreationListRPC) Call(ctx context.Context, method string, params, result any) error {
	if method == "sessions.groups.list" {
		r.a.mu.Lock()
		r.a.state.Generation++
		r.a.state.Selected = Session{Key: "created", SessionID: "new-id"}
		r.a.state.Sessions = append(r.a.state.Sessions, r.a.state.Selected)
		r.a.mu.Unlock()
	}
	return r.base.Call(ctx, method, params, result)
}
func TestOldSidebarReadCannotUndoCreationSelection(t *testing.T) {
	a := fixture(&fakeRPC{})
	rpc := &staleCreationListRPC{a: a}
	a.rpc = rpc
	a.reload(context.Background(), a.epoch, rpc)
	s := a.Snapshot()
	if s.Selected.Key != "created" || !s.Connected || len(s.Sessions) != 3 {
		t.Fatal("stale list overwrote creation", s.Selected, s.Notice)
	}
}

func TestCreationReceiptAbsorbsSubmitClickThrough(t *testing.T) {
	f := &createRPC{}
	a := createFixture(f)
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if !a.Snapshot().CreationGuard {
		t.Fatal("missing transition guard")
	}
	a.Select("old")
	a.NewSession()
	a.Draft("must not be sent")
	a.Send()
	a.Talk()
	if a.Snapshot().Selected.SessionID != "new-id" || a.Snapshot().Creation.Open {
		t.Fatal("submit click-through retargeted the view")
	}
	wait(t, func() bool { return !a.Snapshot().CreationGuard })
	a.Select("old")
	if a.Snapshot().Selected.Key != "old" {
		t.Fatal("transition guard locked browsing")
	}
}

func TestCreationGuardExpiresAfterExternalTargetChange(t *testing.T) {
	f := &createRPC{}
	a := createFixture(f)
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	a.mu.Lock()
	a.state.Generation++
	a.mu.Unlock()
	wait(t, func() bool { return !a.Snapshot().CreationGuard })
}

func TestCreationIndependentOfChangedTranscriptConnectionFence(t *testing.T) {
	f := &createRPC{}
	a := createFixture(f)
	a.state.Selected = Session{}
	a.state.Connected = false
	a.state.Notice = "session_changed"
	readyCreate(t, a)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	if a.Snapshot().Selected.SessionID != "new-id" {
		t.Fatal(a.Snapshot())
	}
}
