//go:build !board_biscuit

package gui

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"
)

type toolConversationRPC struct{ stage atomic.Int32 }

func (r *toolConversationRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func (r *toolConversationRPC) Call(_ context.Context, method string, _ any, result any) error {
	payload := `{}`
	switch method {
	case "sessions.list":
		payload = `{"sessions":[{"key":"test","sessionId":"fixture","label":"Test conversation"}]}`
	case "chat.history":
		output := strings.Repeat("Wrapped nested output line with useful information. ", 300)
		stage := "running"
		if r.stage.Load() > 0 {
			stage = "failed"
		}
		obj := map[string]any{
			"sessionId": "fixture",
			"messages": []any{
				map[string]any{"id": "u", "role": "user", "content": "Question"},
				map[string]any{"id": "a", "role": "assistant", "content": []any{
					map[string]any{"type": "toolCall", "id": "c", "name": "read", "arguments": map[string]any{"path": "sample", "token": "TOOL_SECRET_SENTINEL"}},
					map[string]any{"type": "toolCall", "id": "c2", "name": "search", "arguments": map[string]any{"query": "safe"}},
				}},
				map[string]any{"id": "r", "role": "toolResult", "toolCallId": "c", "isError": true, "content": output},
				map[string]any{"id": "answer", "role": "assistant", "content": "The conversation remains readable."},
			},
			"activity": []any{
				map[string]any{"messageId": "a", "items": []any{map[string]any{"toolCallId": "c", "title": "Read example", "status": stage}, map[string]any{"toolCallId": "c2", "title": "Search example", "unpairedCall": true}}},
				map[string]any{"messageId": "r", "items": []any{map[string]any{"toolCallId": "c", "title": "Read example", "status": stage}}},
			},
		}
		b, _ := json.Marshal(obj)
		payload = string(b)
	}
	if result != nil {
		return json.Unmarshal([]byte(payload), result)
	}
	return nil
}
func layoutText(l gogui.Layout) string {
	var text []string
	var walk func(gogui.Layout)
	walk = func(n gogui.Layout) {
		if n.Shape != nil && n.Shape.TC != nil {
			text = append(text, n.Shape.TC.Text)
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(l)
	return strings.Join(text, " ")
}
func TestToolTouchDisclosureKeepsComposerAndLongDetailsBounded(t *testing.T) {
	previous := say.Chosen()
	defer say.Use(previous)
	for _, language := range []string{"en", "de"} {
		say.Use(language)
		for _, size := range [][2]int{{1280, 800}, {800, 480}, {640, 480}} {
			t.Run(fmt.Sprintf("%s-%dx%d", language, size[0], size[1]), func(t *testing.T) {
				rpc := &toolConversationRPC{}
				v := newClawAppView(widgets.NewUI(config.ScreenSection), func() (chatapp.RPC, error) { return rpc, nil })
				v.app.Open()
				defer v.app.Close()
				deadline := time.Now().Add(2 * time.Second)
				for len(v.app.Snapshot().Sessions) == 0 && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				v.app.Select("test")
				for !v.app.Snapshot().HistoryReady && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if !v.app.Snapshot().HistoryReady {
					t.Fatal("history did not load")
				}
				v.sidebar = size[0] == 640
				w := gogui.NewWindow(gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]})
				root := w.TestRender(v.build)
				// The real frame loop runs the initial queued tail-scroll before a tap.
				// TestRender alone intentionally does not flush queued commands.
				w.TestStep(0)
				root = w.TestRender(nil)
				rows := chatapp.Conversation(v.app.Snapshot().Messages, nil)
				tools := rows[1].Tools
				group := toolViewID("group:" + tools[0].Key)
				item := toolViewID("entry:" + tools[0].Key)
				second := toolViewID("entry:" + tools[1].Key)
				if strings.Contains(layoutText(*root), "Read example") || strings.Contains(layoutText(*root), "Wrapped nested") {
					t.Fatal("default disclosure expanded")
				}
				reveal := func(id string) {
					t.Helper()
					history := fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation)
					target := avatarCaptionShape(t, root, id)
					viewport := avatarCaptionShape(t, root, history)
					if target.Y < viewport.Y || target.Y+target.Height > viewport.Y+viewport.Height {
						hid := avatarCaptionID(t, w, history)
						v.followTail = false
						w.ScrollVerticalTo(hid, w.ScrollVerticalOffset(hid)+viewport.Y+viewport.Height/2-target.Y-target.Height/2)
					}
					root = w.TestRender(nil)
				}
				click := func(id string) {
					t.Helper()
					reveal(id)
					if err := w.TestClick(avatarCaptionID(t, w, id)); err != nil {
						t.Fatal(id, err)
					}
					root = w.TestRender(nil)
				}
				click(group)
				if !strings.Contains(layoutText(*root), "Read example") || strings.Contains(layoutText(*root), "Wrapped nested") {
					t.Fatal("group must show only titles")
				}
				click(item)
				if v.followTail {
					t.Fatal("tool inspection re-enabled tail following")
				}
				detail := avatarCaptionShape(t, root, item+"-details")
				if detail.Height > 201 || detail.Height < 48 {
					t.Fatal("unbounded/unreadable details", detail)
				}
				if !strings.Contains(layoutText(*root), "Wrapped nested") || strings.Contains(layoutText(*root), "TOOL_SECRET_SENTINEL") {
					t.Fatal("missing or unsafe details")
				}
				composer := avatarCaptionShape(t, root, "claw-composer")
				if composer.Y+composer.Height > float32(size[1])+.5 || composer.Y < 0 {
					t.Fatal("details obscured composer", composer)
				}
				// Collapsing the group does not reset the individual item's disclosure.
				click(group)
				if avatarCaptionFind(root, item) != nil {
					t.Fatal("collapsed group retained child controls")
				}
				click(group)
				if avatarCaptionFind(root, item+"-details") == nil {
					t.Fatal("group collapse reset item state")
				}
				click(item)
				if avatarCaptionFind(root, item+"-details") != nil || avatarCaptionFind(root, second) == nil {
					t.Fatal("item collapse removed siblings")
				}
				click(item)
				// An authoritative refresh changes status but preserves stable disclosures.
				rpc.stage.Store(1)
				v.app.Refresh()
				deadline = time.Now().Add(2 * time.Second)
				for time.Now().Before(deadline) {
					if chatapp.Conversation(v.app.Snapshot().Messages, nil)[1].Tools[0].Status == "failed" {
						break
					}
					time.Sleep(time.Millisecond)
				}
				root = w.TestRender(nil)
				if v.followTail {
					t.Fatal("live refresh interrupted tool inspection")
				}
				if !strings.Contains(layoutText(*root), appText("tool_failed")) || avatarCaptionFind(root, item+"-details") == nil {
					t.Fatal("refresh lost outcome/disclosure")
				}
				// Native scrolling in the bounded output must not scroll the outer transcript.
				reveal(item + "-details")
				before := w.ScrollVerticalOffset(avatarCaptionID(t, w, fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation)))
				inner := avatarCaptionID(t, w, item+"-details")
				innerBefore := w.ScrollVerticalOffset(inner)
				if err := w.TestScroll(inner, 0, -10); err != nil {
					t.Fatal(err)
				}
				root = w.TestRender(nil)
				after := w.ScrollVerticalOffset(avatarCaptionID(t, w, fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation)))
				if w.ScrollVerticalOffset(inner) == innerBefore {
					t.Fatal("inner content did not scroll")
				}
				if before != after {
					t.Fatal("nested scroll moved conversation")
				}
			})
		}
	}
}
