//go:build !board_biscuit

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"math"
	"testing"
	"time"
)

type conversationTestRPC struct{}

func (conversationTestRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (conversationTestRPC) Call(_ context.Context, method string, params, result any) error {
	raw := map[string]any{}
	switch method {
	case "sessions.list":
		raw["sessions"] = []chatapp.Session{{Key: "agent:test:bound", SessionID: "incarnation", Label: "Bound talk"}, {Key: "agent:test:unrelated", SessionID: "other", Label: "Unrelated"}}
	case "chat.history":
		if params.(map[string]any)["sessionKey"] != "agent:test:bound" {
			return fmt.Errorf("unrelated transcript")
		}
		raw["sessionId"] = "incarnation"
		messages := []chatapp.Message{}
		for i := 0; i < 30; i++ {
			messages = append(messages, chatapp.Message{Role: "assistant", Content: json.RawMessage(fmt.Sprintf("%q", fmt.Sprintf("Synthetic transcript message %d", i)))})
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
				if state.Selected.Key != "agent:test:bound" || len(state.Messages) != 30 || state.TalkGeneration != 7 {
					t.Fatal("not exact current transcript", state.Selected, len(state.Messages))
				}
				for _, id := range []string{"claw-app", "claw-sidebar", "claw-title", "claw-avatar", "claw-microphone", "claw-talk"} {
					avatarCaptionShape(t, root, id)
				}
				for _, id := range []string{"claw-send", fmt.Sprintf("claw-compose-%d", state.Generation)} {
					if avatarCaptionFind(root, id) != nil {
						t.Fatal("Talk still shows text composer", id)
					}
				}
				back := avatarCaptionShape(t, root, "claw-avatar")
				if math.Abs(float64(back.X+back.Width/2-float32(size[0])/2)) > 1 || back.Y < float32(size[1])-100 {
					t.Fatal("return button is not bottom center", back)
				}
				if avatarCaptionFind(root, "talk-avatar-canvas") != nil {
					t.Fatal("split avatar retained")
				}
				for _, id := range []string{"claw-avatar", "claw-talk", "claw-microphone"} {
					s := avatarCaptionShape(t, root, id)
					if s.Y < 0 || s.Y+s.Height > float32(size[1])+.5 || s.X < 0 || s.X+s.Width > float32(size[0])+.5 {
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
