//go:build !board_biscuit

package clawtalk

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"

	"github.com/ygelfand/echolocal/internal/avatar"
	shellfeature "github.com/ygelfand/echolocal/internal/feature/shell"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/echolocal/internal/openclaw/talk"
)

func TestAppTalkGenerationFenceRejectsRetiredCommands(t *testing.T) {
	m := &Manager{generation: 10}
	target := chatapp.Session{Key: "agent:test:b", SessionID: "existing"}
	for _, active := range []bool{false, true} {
		_, err := m.ActivateAppTalk(
			context.Background(),
			target,
			chatapp.LiveTalk{Generation: 9, Active: active},
			false,
		)
		if err == nil || err.Error() != "talk_changed" {
			t.Fatal(active, err)
		}
		if m.active || m.transfer != nil {
			t.Fatal("stale command reserved activation")
		}
	}
}
func TestAppTalkRejectsMissingIncarnationAndActiveRace(t *testing.T) {
	m := &Manager{generation: 10, active: true}
	_, err := m.ActivateAppTalk(
		context.Background(),
		chatapp.Session{Key: "agent:test:b"},
		chatapp.LiveTalk{Generation: 10},
		false,
	)
	if err == nil {
		t.Fatal("missing incarnation")
	}
	_, err = m.ActivateAppTalk(
		context.Background(),
		chatapp.Session{Key: "agent:test:b", SessionID: "existing"},
		chatapp.LiveTalk{Generation: 10},
		false,
	)
	if err == nil || err.Error() != "talk_already_active" {
		t.Fatal(err)
	}
	if !m.active || m.transfer != nil {
		t.Fatal("race changed existing Talk")
	}
}

type appIdentityFake struct {
	key, id string
	fail    bool
}

func (f appIdentityFake) Call(_ context.Context, method string, params, out any) error {
	if method != "sessions.describe" || params.(map[string]any)["key"] != "agent:test:b" {
		return errors.New("wrong_lookup")
	}
	if f.fail {
		return errors.New("offline")
	}
	b, _ := json.Marshal(map[string]any{"session": map[string]any{"key": f.key, "sessionId": f.id}})
	return json.Unmarshal(b, out)
}
func TestAppTalkValidatesExactAccessibleIncarnation(t *testing.T) {
	target := chatapp.Session{Key: "agent:test:b", SessionID: "existing"}
	for _, tc := range []struct {
		f  appIdentityFake
		ok bool
	}{
		{appIdentityFake{"agent:test:b", "existing", false}, true},
		{appIdentityFake{"agent:test:b", "replaced", false}, false},
		{appIdentityFake{"agent:test:elsewhere", "existing", false}, false},
		{appIdentityFake{"", "", false}, false},
		{appIdentityFake{"agent:test:b", "existing", true}, false},
	} {
		err := validateAppIdentity(context.Background(), tc.f, target)
		if (err == nil) != tc.ok {
			t.Fatal(tc, err)
		}
	}
}
func TestAppTransferRechecksIdentityBeforeRetiringOldTalk(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var retired atomic.Int32
	b := &talk.Session{}
	r := &transferRequest{
		ctx:        ctx,
		cancel:     cancel,
		generation: 7,
		backend:    b,
		delivered:  make(chan bool, 1),
	}
	r.delivered <- true
	r.announce = func(context.Context, string) error { return nil }
	r.validate = func(context.Context) error { return errors.New("session_replaced") }
	m := &Manager{
		active:      true,
		generation:  7,
		lastBackend: b,
		transfer:    r,
		cancel:      func() { retired.Add(1) },
	}
	m.runTransfer(r)
	if retired.Load() != 0 || !m.active || m.transfer != nil || m.transferState != "failed" {
		t.Fatal("identity change ended old call", m.transferState)
	}
}
func TestAppStopCancelsReservedGapButNotNewerGeneration(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := &Manager{generation: 7, transfer: &transferRequest{generation: 7, cancel: cancel}}
	if m.StopOwned(6) || ctx.Err() != nil {
		t.Fatal("stale stop cancelled transfer")
	}
	if !m.StopOwned(7) || ctx.Err() == nil {
		t.Fatal("gap stop did not cancel transfer")
	}
}

type appAvatarRenderer struct{}

func (appAvatarRenderer) Snapshot() avatar.State      { return avatar.State{} }
func (appAvatarRenderer) Start()                      {}
func (appAvatarRenderer) Stop()                       {}
func (appAvatarRenderer) SetViewport(avatar.Viewport) {}

type appReentrantView struct{ close func() }

func (appReentrantView) Covers() bool { return true }
func (v *appReentrantView) Close()    { v.close() }
func TestAppAvatarNavigationAllowsSynchronousObserverReentryAndPromotion(t *testing.T) {
	p := &AvatarPage{
		CaptionPage: &CaptionPage{Page: &sharedshell.Page{}},
		Renderer:    appAvatarRenderer{},
	}
	m := &Manager{active: true, generation: 7, avatarPage: p}
	sh := shellfeature.Get()
	cover := &appReentrantView{close: func() { m.AppTalkState() }}
	sh.Push(cover)
	defer func() { sh.Remove(cover); sh.Remove(p); p.Finish() }()
	done := make(chan bool, 1)
	go func() { done <- m.ShowAppAvatar(7) }()
	select {
	case ok := <-done:
		if !ok {
			t.Fatal("navigation rejected")
		}
	case <-time.After(time.Second):
		t.Fatal("Talk lock held across observer teardown")
	}
	if sh.Top() != p {
		t.Fatal("avatar not shown")
	}
	sh.Push(cover)
	if !m.ShowAppAvatar(7) || sh.Top() != p {
		t.Fatal("stacked avatar was not promoted")
	}
	p.Finish()
	if m.ShowAppAvatar(7) {
		t.Fatal("retired page reopened")
	}
}
