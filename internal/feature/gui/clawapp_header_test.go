//go:build !board_biscuit

package gui

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/echolocal/internal/openclaw/talk"
)

func TestChatHeaderOnlyRelevantActions(t *testing.T) {
	previous := say.Chosen()
	defer say.Use(previous)
	for _, language := range []string{"en", "de"} {
		say.Use(language)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
			for _, mode := range []string{"idle", "active", "muted", "browsing", "pending"} {
				t.Run(
					fmt.Sprintf("%s-%dx%d-%s", language, size[0], size[1], mode),
					func(t *testing.T) {
						if mode == "muted" {
							controller := clawtalk.Get().Controller
							if err := controller.Start(
								context.Background(),
								headerTestBackend{},
								time.Minute,
							); err != nil {
								t.Fatal(err)
							}
							defer controller.Stop()
							controller.SetMuted(true)
						}
						live := chatapp.LiveTalk{}
						if mode != "idle" {
							live = chatapp.LiveTalk{
								Session: chatapp.Session{
									Key:       "agent:test:bound",
									SessionID: "incarnation",
								},
								Generation: 7,
								Active:     mode != "pending",
								Pending:    mode == "pending",
							}
						}
						v := newClawAppView(
							widgets.NewUI(config.ScreenSection),
							func() (chatapp.RPC, error) { return conversationTestRPC{}, nil },
						)
						v.app.SessionTalk(func() chatapp.LiveTalk { return live }, nil)
						defer v.Close()
						v.Open()
						deadline := time.Now().Add(2 * time.Second)
						for !v.app.Snapshot().Connected && time.Now().Before(deadline) {
							time.Sleep(time.Millisecond)
						}
						if !v.app.Snapshot().Connected {
							t.Fatal("not connected")
						}
						if mode == "idle" {
							v.app.Select("agent:test:bound")
						}
						if mode == "browsing" {
							v.app.Select("agent:test:unrelated")
						}
						w := gogui.NewWindow(
							gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]},
						)
						root := w.TestRender(v.build)
						for _, id := range []string{"claw-microphone", "claw-model", "claw-model-list"} {
							if avatarCaptionFind(root, id) != nil {
								t.Fatal("removed action remains", id)
							}
						}
						avatarCaptionShape(t, root, "claw-toolbar")
						rowY := avatarCaptionShape(t, root, "claw-home").Y
						var end float32
						for _, id := range []string{"claw-home", "claw-sessions", "claw-refresh", "claw-new-session"} {
							b := avatarCaptionShape(t, root, id)
							if b.X+.5 < end || (end > 0 && b.X-end > 16) ||
								math.Abs(float64(b.Y-rowY)) > .5 ||
								b.X+b.Width > float32(size[0])+.5 ||
								b.Height < 44 {
								t.Fatal("header gap/wrap/overlap", id, b)
							}
							end = b.X + b.Width
						}
						if err := w.TestFocus(avatarCaptionID(t, w, "claw-home")); err != nil {
							t.Fatal(err)
						}
						for _, id := range []string{"claw-sessions", "claw-refresh", "claw-new-session"} {
							if mode == "pending" && id == "claw-new-session" {
								break
							}
							got, err := w.TestTab(gogui.TabForward)
							if err != nil || got != avatarCaptionID(t, w, id) {
								t.Fatal("header focus order", id, got, err)
							}
						}
						before := v.sidebar
						if err := w.TestClick(avatarCaptionID(t, w, "claw-sessions")); err != nil {
							t.Fatal(err)
						}
						root = w.TestRender(nil)
						if v.sidebar == before || avatarCaptionFind(root, "claw-sidebar") != nil {
							t.Fatal("sessions action failed")
						}
						if err := w.TestClick(avatarCaptionID(t, w, "claw-refresh")); err != nil {
							t.Fatal(err)
						}
						if live.Active {
							root = w.TestRender(nil)
							state := avatarCaptionShape(t, root, "claw-talk-state")
							if state.Focusable {
								t.Fatal("Talk status must not be an action")
							}
							if mode == "muted" &&
								(state.TC == nil || state.TC.Text != say.T("camera.muted")) {
								t.Fatal("muted state missing from active chat")
							}
							avatarCaptionShape(t, root, "claw-stop")
						}
						if err := w.TestClick(avatarCaptionID(t, w, "claw-home")); err != nil {
							t.Fatal(err)
						}
						if v.app.Snapshot().Connected {
							t.Fatal("home did not close observer")
						}
					},
				)
			}
		}
	}
}

func TestChatMutedStateIsReadOnlyAndDoesNotClaimCallEnded(t *testing.T) {
	previous := say.Chosen()
	defer say.Use(previous)
	for _, language := range say.Languages() {
		say.Use(language)
		if got := appTalkStateLabel(
			talk.Muted,
		); got != say.T("camera.muted") ||
			got == "camera.muted" {
			t.Fatalf("unclear muted state in %s: %s", language, got)
		}
		if got := appTalkStateLabel(talk.Listening); got != say.T("clawtalk.state.listening") {
			t.Fatal("listening status changed", language, got)
		}
	}
}

type headerTestBackend struct{}

func (headerTestBackend) Open(context.Context) error { return nil }
func (headerTestBackend) Close() error               { return nil }
