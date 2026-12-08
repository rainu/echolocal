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
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/echolocal/internal/openclaw/talk"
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
					map[string]any{
						"type": "toolCall",
						"id":   "c",
						"name": "read",
						"arguments": map[string]any{
							"path":  "sample",
							"token": "TOOL_SECRET_SENTINEL",
						},
					},
					map[string]any{
						"type":      "toolCall",
						"id":        "c2",
						"name":      "search",
						"arguments": map[string]any{"query": "safe"},
					},
				}},
				map[string]any{
					"id":         "r",
					"role":       "toolResult",
					"toolCallId": "c",
					"isError":    true,
					"content":    output,
				},
				map[string]any{
					"id":      "answer",
					"role":    "assistant",
					"content": "The conversation remains readable.",
				},
			},
			"activity": []any{
				map[string]any{
					"messageId": "a",
					"items": []any{
						map[string]any{"toolCallId": "c", "title": "Read example", "status": stage},
						map[string]any{
							"toolCallId":   "c2",
							"title":        "Search example",
							"unpairedCall": true,
						},
					},
				},
				map[string]any{
					"messageId": "r",
					"items": []any{
						map[string]any{"toolCallId": "c", "title": "Read example", "status": stage},
					},
				},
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
				v := newClawAppView(
					widgets.NewUI(config.ScreenSection),
					func() (chatapp.RPC, error) { return rpc, nil },
				)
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
				w := gogui.NewWindow(
					gogui.WindowCfg{State: new(int), Width: size[0], Height: size[1]},
				)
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
				if strings.Contains(layoutText(*root), "Read example") ||
					strings.Contains(layoutText(*root), "Wrapped nested") {
					t.Fatal("default disclosure expanded")
				}
				reveal := func(id string) {
					t.Helper()
					history := fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation)
					target := avatarCaptionShape(t, root, id)
					viewport := avatarCaptionShape(t, root, history)
					if target.Y < viewport.Y ||
						target.Y+target.Height > viewport.Y+viewport.Height {
						hid := avatarCaptionID(t, w, history)
						v.followTail = false
						w.ScrollVerticalTo(
							hid,
							w.ScrollVerticalOffset(
								hid,
							)+viewport.Y+viewport.Height/2-target.Y-target.Height/2,
						)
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
				if !strings.Contains(layoutText(*root), "Read example") ||
					strings.Contains(layoutText(*root), "Wrapped nested") {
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
				if !strings.Contains(layoutText(*root), "Wrapped nested") ||
					strings.Contains(layoutText(*root), "TOOL_SECRET_SENTINEL") {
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
				if avatarCaptionFind(root, item+"-details") != nil ||
					avatarCaptionFind(root, second) == nil {
					t.Fatal("item collapse removed siblings")
				}
				click(item)
				// An authoritative refresh changes status but preserves stable disclosures.
				revision := v.app.Snapshot().HistoryRevision
				rpc.stage.Store(1)
				v.app.Refresh()
				deadline = time.Now().Add(2 * time.Second)
				refreshed := false
				for time.Now().Before(deadline) {
					// Raw history can arrive before the asynchronous projection used by
					// the renderer. Await that published projection by stable tool key.
					snapshot := v.app.Snapshot()
					if snapshot.HistoryRevision > revision {
						for _, row := range snapshot.Conversation {
							for _, tool := range row.Tools {
								if tool.Key == tools[0].Key && tool.Status == "failed" {
									refreshed = true
								}
							}
						}
					}
					if refreshed {
						break
					}
					time.Sleep(time.Millisecond)
				}
				if !refreshed {
					t.Fatal("refreshed tool outcome was not published to the UI")
				}
				root = w.TestRender(nil)
				if v.followTail {
					t.Fatal("live refresh interrupted tool inspection")
				}
				if !strings.Contains(layoutText(*root), appText("tool_failed")) ||
					avatarCaptionFind(root, item+"-details") == nil {
					t.Fatal("refresh lost outcome/disclosure")
				}
				// Native scrolling in the bounded output must not scroll the outer transcript.
				reveal(item + "-details")
				before := w.ScrollVerticalOffset(
					avatarCaptionID(
						t,
						w,
						fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation),
					),
				)
				inner := avatarCaptionID(t, w, item+"-details")
				innerBefore := w.ScrollVerticalOffset(inner)
				if err := w.TestScroll(inner, 0, -10); err != nil {
					t.Fatal(err)
				}
				root = w.TestRender(nil)
				after := w.ScrollVerticalOffset(
					avatarCaptionID(
						t,
						w,
						fmt.Sprintf("claw-history-%d", v.app.Snapshot().Generation),
					),
				)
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

func TestToolProjectionCacheInvalidationAndCaptions(t *testing.T) {
	v := &clawAppView{}
	s := chatapp.State{Generation: 1, HistoryRevision: 1, Messages: []chatapp.Message{
		{ID: "u", Role: "user", Content: json.RawMessage(`"Question"`)},
		{
			ID:   "a",
			Role: "assistant",
			Content: json.RawMessage(
				`[{"type":"toolCall","id":"c","name":"read","arguments":{"token":"CACHE_SECRET"}}]`,
			),
		},
	}, InFlight: json.RawMessage(`{"events":[{"stream":"tool","data":{"toolCallId":"c","phase":"start","name":"read"}}]}`)}
	s.Conversation = chatapp.Conversation(s.Messages, s.InFlight)
	first := v.messageEntries(s, nil)
	tool := first[1].tools[0]
	if strings.Contains(tool.Input, "CACHE_SECRET") {
		t.Fatal("cache bypassed redaction")
	}
	if v.messageEntries(s, nil)[1].tools[0] != tool {
		t.Fatal("unchanged frame rebuilt projection")
	}
	// Unrelated state changes, disclosure and snapshot copies must reuse it.
	s.Draft, s.Active = "draft", true
	s.Messages = append([]chatapp.Message(nil), s.Messages...)
	if v.messageEntries(s, nil)[1].tools[0] != tool {
		t.Fatal("unrelated change rebuilt projection")
	}
	captions := []talk.Caption{{Role: "assistant", Text: "live one"}}
	live := v.messageEntries(s, captions)
	if live[len(live)-1].text != "live one" || len(v.messageEntries(s, nil)) != len(first) {
		t.Fatal("caption mutated cached history")
	}
	captions[0].Text = "live two"
	live = v.messageEntries(s, captions)
	if live[len(live)-1].text != "live two" || live[1].tools[0] != tool {
		t.Fatal("caption stale or history rebuilt")
	}
	s.HistoryRevision++
	s.InFlight = nil
	s.Messages = append(
		s.Messages,
		chatapp.Message{
			Role:       "toolResult",
			ToolCallID: "c",
			IsError:    new(bool),
			Content:    json.RawMessage(`"done"`),
		},
	)
	s.Conversation = chatapp.Conversation(s.Messages, s.InFlight)
	next := v.messageEntries(s, nil)[1].tools[0]
	if next == tool || next.Status != "completed" || next.Output != "done" {
		t.Fatal("history/live revision left stale tool")
	}
	// Session switches invalidate even before their first history arrives.
	s.Generation++
	s.Messages, s.InFlight, s.Conversation = nil, nil, nil
	if len(v.messageEntries(s, nil)) != 0 {
		t.Fatal("previous session leaked into selection")
	}
}

func benchmarkToolHistory() chatapp.State {
	s := chatapp.State{
		Generation:      1,
		HistoryRevision: 1,
		Messages: []chatapp.Message{
			{ID: "u", Role: "user", Content: json.RawMessage(`"Question"`)},
		},
	}
	body, _ := json.Marshal(
		strings.Repeat("Long tool output remains private until inspected. ", 400),
	)
	for i := 0; i < 100; i++ {
		id := fmt.Sprint(i)
		s.Messages = append(
			s.Messages,
			chatapp.Message{
				ID:   "a" + id,
				Role: "assistant",
				Content: json.RawMessage(
					fmt.Sprintf(
						`[{"type":"toolCall","id":%q,"name":"read","arguments":{"path":"sample","token":"SECRET"}}]`,
						id,
					),
				),
			},
			chatapp.Message{
				ID:         "r" + id,
				Role:       "toolResult",
				ToolCallID: id,
				IsError:    new(bool),
				Content:    body,
			},
		)
	}
	return s
}

var toolProjectionSink []appMessageEntry

func BenchmarkToolProjection(b *testing.B) {
	s := benchmarkToolHistory()
	b.Run("reparse-every-frame", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			toolProjectionSink = appMessageEntries(s.Messages, nil, s.InFlight)
		}
	})
	b.Run("cached-frame", func(b *testing.B) {
		v := &clawAppView{}
		s.Conversation = chatapp.Conversation(s.Messages, s.InFlight)
		v.messageEntries(s, nil)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			toolProjectionSink = v.messageEntries(s, nil)
		}
	})
}
