package openclaw

import (
	"encoding/json"
	"testing"
	"time"
)

// Characterize the existing privacy boundary until a negotiated structured
// progress contract exists. Raw outer-tool payloads cannot become UI activity.
func TestTalkRawToolProgressRemainsUnavailable(t *testing.T) {
	r := newRPCLink(nil)
	ch, stop, err := r.subscribe()
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	bodies := []string{
		`{"name":"web_search","status":"working","args":{"query":"private-marker"}}`,
		`{"category":"search","category":"private-marker","title":"private-marker"}`,
		`{"result":{"token":"Bearer private-marker","url":"https://user:private-marker@example.invalid/?token=private-marker"}}`,
		`{"command":"echo private-marker","reasoning":"private-marker","nested":{"private_key":"-----BEGIN PRIVATE KEY----- private-marker"}}`,
		`{"category":{"text":"private-marker"},"runId":"unrelated","delegationId":"old"}`,
	}
	for _, body := range bodies {
		r.event(frame{Event: "talk.event", Payload: json.RawMessage(
			`{"voiceSessionId":"synthetic","talkEvent":{"type":"tool.progress","payload":` + body + `}}`)})
	}
	// The first delivered event must be the barrier, not any raw tool progress.
	r.event(frame{Event: "talk.event", Payload: json.RawMessage(
		`{"voiceSessionId":"synthetic","talkEvent":{"type":"session.ready"}}`)})
	select {
	case got := <-ch:
		if got.Event.Type != "session.ready" || len(got.Event.Payload) != 0 {
			t.Fatal("unnegotiated tool progress crossed the subscriber boundary")
		}
	case <-time.After(time.Second):
		t.Fatal("event barrier was not delivered")
	}
	select {
	case <-ch:
		t.Fatal("unexpected extra progress delivery")
	default:
	}
}

func TestTalkRawToolLifecycleScrubsActivityLookalikes(t *testing.T) {
	for _, kind := range []string{"tool.call", "tool.result", "tool.error"} {
		t.Run(kind, func(t *testing.T) {
			raw := json.RawMessage(`{"voiceSessionId":"synthetic","talkEvent":{"type":"` + kind +
				`","callId":"synthetic-call","payload":{"category":"search","title":"private-marker","args":{"password":"private-marker"},"result":"private-marker","runId":"unrelated"}}}`)
			got, ok := DecodeTalkEvent(raw)
			if !ok || got.Event.Type != kind || got.Event.CallID != "synthetic-call" {
				t.Fatal("existing lifecycle contract changed")
			}
			if len(got.Event.Payload) != 0 {
				t.Fatal("activity-shaped raw payload survived scrubbing")
			}
		})
	}
}
