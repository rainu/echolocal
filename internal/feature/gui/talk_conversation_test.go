//go:build !board_biscuit

package gui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sync/atomic"
	"testing"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
	featureshell "github.com/ygelfand/echolocal/internal/feature/shell"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
)

type conversationTestRPC struct{}

func (conversationTestRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (conversationTestRPC) Call(_ context.Context, method string, params, result any) error {
	raw := map[string]any{}
	switch method {
	case "sessions.list":
		raw["sessions"] = []chatapp.Session{
			{Key: "agent:test:bound", SessionID: "incarnation", Label: "Bound talk"},
			{Key: "agent:test:unrelated", SessionID: "other", Label: "Unrelated"},
		}
	case "chat.history":
		if params.(map[string]any)["sessionKey"] != "agent:test:bound" {
			return fmt.Errorf("unrelated transcript")
		}
		raw["sessionId"] = "incarnation"
		messages := []chatapp.Message{}
		for i := 0; i < 30; i++ {
			messages = append(
				messages,
				chatapp.Message{
					Role: "assistant",
					Content: json.RawMessage(
						fmt.Sprintf("%q", fmt.Sprintf("Synthetic transcript message %d", i)),
					),
				},
			)
		}
		raw["messages"] = messages
	}
	if result != nil {
		b, _ := json.Marshal(raw)
		return json.Unmarshal(b, result)
	}
	return nil
}
func TestTalkUsesExistingAppAndRoundTripsWithoutCallOwnership(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			p := &clawtalk.AvatarPage{Renderer: &captionTestAvatar{state: avatar.State{}}}
			p.Fullscreen = true
			p.BoundConversation = func() (chatapp.Session, uint64) {
				return chatapp.Session{Key: "agent:test:bound", SessionID: "incarnation"}, 7
			}
			p.LiveConversation = func() chatapp.LiveTalk {
				s, id := p.BoundConversation()
				return chatapp.LiveTalk{Session: s, Generation: id, Active: id != 0}
			}
			p.ConversationBinding = func() (chatapp.RPC, error) { return conversationTestRPC{}, nil }
			look := widgets.NewUI(config.ScreenSection)
			o := &screens.Options{}
			extendTalkAvatar(look, o, nil)
			screen := o.Views[0](p)
			w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]})
			w.TestRender(screen.Build)
			for i := 0; i < 5; i++ {
				if err := w.TestClick(avatarCaptionID(t, w, "talk-fullscreen-switch")); err != nil {
					t.Fatal(err)
				}
				root := w.TestRender(nil)
				v, ok := p.Conversation.(*clawAppView)
				if !ok {
					t.Fatal("not existing app")
				}
				deadline := time.Now().Add(time.Second)
				for !v.app.Snapshot().HistoryReady && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				root = w.TestRender(nil)
				state := v.app.Snapshot()
				if state.Selected.Key != "agent:test:bound" || len(state.Messages) != 30 ||
					state.TalkGeneration != 7 {
					t.Fatal("not exact current transcript", state.Selected, len(state.Messages))
				}
				for _, id := range []string{"claw-app", "claw-sidebar", "claw-title", "claw-avatar", "claw-talk", "claw-talk-state"} {
					avatarCaptionShape(t, root, id)
				}
				for _, id := range []string{"claw-microphone", "claw-model", "claw-new-session", "claw-send", fmt.Sprintf("claw-compose-%d", state.Generation)} {
					if avatarCaptionFind(root, id) != nil {
						t.Fatal("Talk still shows text composer", id)
					}
				}
				back := avatarCaptionShape(t, root, "claw-avatar")
				if math.Abs(float64(back.X+back.Width/2-float32(size[0])/2)) > 1 ||
					back.Y < float32(size[1])-100 {
					t.Fatal("return button is not bottom center", back)
				}
				if avatarCaptionFind(root, "talk-avatar-canvas") != nil {
					t.Fatal("split avatar retained")
				}
				for _, id := range []string{"claw-avatar", "claw-talk"} {
					s := avatarCaptionShape(t, root, id)
					if s.Y < 0 || s.Y+s.Height > float32(size[1])+.5 || s.X < 0 ||
						s.X+s.Width > float32(size[0])+.5 {
						t.Fatal("control unreachable", id, s)
					}
				}
				if err := w.TestClick(avatarCaptionID(t, w, "claw-sessions")); err != nil {
					t.Fatal(err)
				}
				root = w.TestRender(nil)
				back = avatarCaptionShape(t, root, "claw-avatar")
				if math.Abs(float64(back.X+back.Width/2-float32(size[0])/2)) > 1 {
					t.Fatal("sidebar moved return target", back)
				}
				if err := w.TestClick(avatarCaptionID(t, w, "claw-sessions")); err != nil {
					t.Fatal(err)
				}
				w.TestRender(nil)
				if err := w.TestClick(avatarCaptionID(t, w, "claw-avatar")); err != nil {
					t.Fatal(err)
				}
				root = w.TestRender(nil)
				avatarCaptionShape(t, root, "talk-fullscreen")
				if !v.app.Snapshot().Talk {
					t.Fatal("view navigation stopped talk")
				}
			}
			p.Finish()
		})
	}
}

func TestUnifiedTalkButtonBrowsesWithoutMovingVoiceAndPassesSelectedTarget(t *testing.T) {
	for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			live := chatapp.LiveTalk{
				Session:    chatapp.Session{Key: "agent:test:bound", SessionID: "incarnation"},
				Generation: 7,
				Active:     true,
			}
			v := newClawAppView(
				widgets.NewUI(config.ScreenSection),
				func() (chatapp.RPC, error) { return conversationTestRPC{}, nil },
			)
			calls := make(chan chatapp.Session, 1)
			v.app.SessionTalk(
				func() chatapp.LiveTalk { return live },
				func(_ context.Context, s chatapp.Session, observed chatapp.LiveTalk) (string, error) {
					if observed.Generation != 7 {
						return "", errors.New("wrong_call")
					}
					calls <- s
					return "", errors.New("rejected_without_teardown")
				},
			)
			v.app.Open()
			defer v.app.Close()
			deadline := time.Now().Add(time.Second)
			for !v.app.Snapshot().HistoryReady && time.Now().Before(deadline) {
				time.Sleep(time.Millisecond)
			}
			w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]})
			w.TestRender(v.build)
			// Find a semantic row, not a row-index assumption.
			state := v.app.Snapshot()
			id := ""
			for i, s := range state.Sessions {
				if s.Key == "agent:test:unrelated" {
					id = fmt.Sprintf("claw-session-0-%d", i)
				}
			}
			if id == "" {
				t.Fatal("missing target row")
			}
			if err := w.TestClick(avatarCaptionID(t, w, id)); err != nil {
				t.Fatal(err)
			}
			root := w.TestRender(nil)
			state = v.app.Snapshot()
			if state.Selected.Key != "agent:test:unrelated" ||
				state.Live.Session.Key != "agent:test:bound" ||
				state.Talk {
				t.Fatal(state)
			}
			for _, id := range []string{"claw-talk", "claw-stop", "claw-avatar"} {
				s := avatarCaptionShape(t, root, id)
				if s.Y < 0 || s.Y+s.Height > float32(size[1])+.5 || s.X < 0 ||
					s.X+s.Width > float32(size[0])+.5 {
					t.Fatal("unreachable control", id, s)
				}
			}
			// Active-call actions belong beside the composer, never in the toolbar.
			// All four icon hit targets remain equal, disjoint and reachable with
			// the sidebar both expanded and collapsed.
			for _, sidebar := range []bool{true, false} {
				v.sidebar = sidebar
				root = w.TestRender(nil)
				composer := avatarCaptionShape(t, root, "claw-composer")
				toolbar := avatarCaptionShape(t, root, "claw-toolbar")
				var previous float32 = -1
				for _, id := range []string{"claw-send", "claw-talk", "claw-avatar", "claw-stop"} {
					s := avatarCaptionShape(t, root, id)
					if s.Width != 72 || s.Height != 72 || s.Y < composer.Y ||
						s.Y < toolbar.Y+toolbar.Height || s.Y+s.Height > float32(size[1])+.5 ||
						s.X < previous || s.X+s.Width > float32(size[0])+.5 {
						t.Fatal("inconsistent or unreachable footer icon", id, s)
					}
					previous = s.X + s.Width
				}
			}
			if err := w.TestClick(avatarCaptionID(t, w, "claw-talk")); err != nil {
				t.Fatal(err)
			}
			select {
			case s := <-calls:
				if s.Key != "agent:test:unrelated" || s.SessionID != "other" {
					t.Fatal(s)
				}
			case <-time.After(time.Second):
				t.Fatal("button did not invoke selected target")
			}
		})
	}
}

type chatAppCover struct{}

func (chatAppCover) Covers() bool { return true }

func TestChatAppResumesObserverAfterTalkCoverButNotAfterRemoval(t *testing.T) {
	var binds atomic.Int32
	v := newClawAppView(widgets.NewUI(config.ScreenSection), func() (chatapp.RPC, error) {
		binds.Add(1)
		return conversationTestRPC{}, nil
	})
	v.app.SessionTalk(func() chatapp.LiveTalk { return chatapp.LiveTalk{} }, nil)
	sh := featureshell.Get()
	sh.Push(v)
	defer func() { sh.Remove(v); v.Close() }()
	v.Open()
	deadline := time.Now().Add(time.Second)
	for !v.app.Snapshot().Connected && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !v.app.Snapshot().Connected {
		t.Fatal("initial observer did not bind")
	}
	cover := chatAppCover{}
	sh.Push(cover)   // actual shell close of the covered app
	sh.Remove(cover) // actual Opened notification on returning to it
	w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: 1280, Height: 800})
	w.TestRender(v.build)
	deadline = time.Now().Add(time.Second)
	for (!v.app.Snapshot().Connected || binds.Load() < 2) && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !v.app.Snapshot().Connected || binds.Load() != 2 {
		t.Fatal("covered app remained disconnected", binds.Load())
	}
	sh.Remove(v)
	v.Close()
	w.TestRender(v.build) // a stale frame cannot reopen a removed app
	time.Sleep(10 * time.Millisecond)
	if v.app.Snapshot().Connected || binds.Load() != 2 {
		t.Fatal("retired frame resurrected observer", binds.Load())
	}
}
