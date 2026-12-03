package chatapp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func wireMessages(t *testing.T, raw string) []Message {
	t.Helper()
	var out []Message
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		t.Fatal(err)
	}
	return out
}
func allTools(rows []ConversationEntry) []*Tool {
	var out []*Tool
	for _, row := range rows {
		out = append(out, row.Tools...)
	}
	return out
}
func TestToolsStayBetweenMessagesAndResultsUpdateOriginalCall(t *testing.T) {
	messages := wireMessages(t, `[
 {"id":"u","role":"user","content":"Question"},
 {"id":"a","role":"assistant","content":[
 {"type":"text","text":"Checking"},
 {"type":"toolCall","id":"one","name":"read","arguments":{"path":"sample"}},
 {"type":"tool_use","id":"two","name":"search","input":{"query":"example"}},
 {"type":"thinking","text":"HIDDEN_REASONING"},
 {"type":"text","text":"Still checking"}]},
 {"id":"r","role":"toolResult","toolCallId":"one","isError":false,"content":[{"type":"text","text":"Found"}]},
 {"id":"r2","role":"tool_result","tool_call_id":"two","isError":true,"content":[{"type":"text","text":"Unavailable"}]},
 {"id":"last","role":"assistant","content":"Answer"}]`)
	rows := Conversation(messages, nil)
	if len(rows) != 5 || rows[0].Text != "Question" || rows[1].Text != "Checking" ||
		len(rows[2].Tools) != 2 ||
		rows[3].Text != "Still checking" ||
		rows[4].Text != "Answer" {
		t.Fatalf("wrong chronology: %+v", rows)
	}
	tools := allTools(rows)
	if tools[0].Output != "Found" || tools[0].Status != "completed" || tools[1].Status != "failed" {
		t.Fatalf("lost outcomes: %+v %+v", tools[0], tools[1])
	}
	// A re-used provider ID in another user turn is a distinct call.
	messages = append(
		messages,
		wireMessages(
			t,
			`[{"id":"u2","role":"user","content":"Again"},{"id":"a2","role":"assistant","content":[{"type":"tool_call","id":"one","name":"read","args":{"path":"other"}}]}]`,
		)...)
	tools = allTools(Conversation(messages, nil))
	if len(tools) != 3 || tools[2].Status != "unknown" || tools[2].Key == tools[0].Key {
		t.Fatal("turn identities collapsed")
	}
}
func TestLiveToolsRefreshWithoutDuplicatesOrInferredSuccess(t *testing.T) {
	messages := wireMessages(
		t,
		`[{"id":"u","role":"user","content":"Check"},{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"c","name":"exec","arguments":{"command":"true"}}]}]`,
	)
	snapshot := func(events string) json.RawMessage { return json.RawMessage(`{"runId":"run","events":` + events + `}`) }
	start := snapshot(
		`[{"stream":"tool","data":{"phase":"start","name":"exec","toolCallId":"c","args":{"command":"true"}}},{"stream":"tool","data":{"phase":"update","name":"exec","toolCallId":"c","partialResult":{"text":"progress"}}}]`,
	)
	tools := allTools(Conversation(messages, start))
	if len(tools) != 1 || tools[0].Status != "running" || tools[0].Output != "progress" {
		t.Fatalf("live start: %+v", tools)
	}
	result := snapshot(
		`[{"stream":"tool","data":{"phase":"result","name":"exec","toolCallId":"c","isError":false,"result":{"content":[{"type":"text","text":"finished"}],"details":{"status":"completed","exitCode":2}}}},{"stream":"item","data":{"kind":"tool","phase":"end","toolCallId":"c","title":"Run check","status":"failed"}}]`,
	)
	tools = allTools(Conversation(messages, result))
	if len(tools) != 1 || tools[0].Status != "failed" || tools[0].Output != "finished" ||
		tools[0].Title != "Run check" {
		t.Fatalf("live end: %+v", tools[0])
	}
	tools = allTools(Conversation(messages, nil))
	if tools[0].Status != "unknown" {
		t.Fatal("missing snapshot fabricated success")
	}
	messages = append(
		messages,
		wireMessages(
			t,
			`[{"id":"r","role":"toolResult","toolCallId":"c","isError":true,"content":"finished"}]`,
		)...)
	tools = allTools(Conversation(messages, nil))
	if len(tools) != 1 || tools[0].Status != "failed" {
		t.Fatal("reopened history lost result")
	}
}
func TestGatewayActivityIsAuthoritativeAndPrivateFieldsStayUnavailable(t *testing.T) {
	messages := wireMessages(
		t,
		`[{"id":"u","role":"user","content":"Check"},{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"a","name":"exec","arguments":{"command":"true"}},{"type":"toolCall","id":"hidden","name":"HIDDEN_TOOL","arguments":{"secret":"HIDDEN_ARGS"}}]}]`,
	)
	messages[1].ActivityProvided = true
	messages[1].Activity = []ToolActivity{
		{ToolCallID: "a", Title: "Check outcome", Status: "blocked", Summary: "Awaiting approval"},
	}
	tools := allTools(Conversation(messages, nil))
	if len(tools) != 1 || tools[0].Status != "blocked" || tools[0].Title != "Check outcome" {
		t.Fatalf("ignored projection: %+v", tools)
	}
	messages[1].Activity = nil
	if len(allTools(Conversation(messages, nil))) != 0 {
		t.Fatal("empty projection exposed hidden tools")
	}
	messages[1].ActivityProvided = false
	hidden := json.RawMessage(
		`{"events":[{"stream":"item","data":{"kind":"tool","toolCallId":"hidden","hideFromChannelProgress":true}},{"stream":"tool","data":{"toolCallId":"hidden","phase":"start","name":"HIDDEN_TOOL"}}]}`,
	)
	for _, tool := range allTools(Conversation(messages, hidden)) {
		if tool.Name == "HIDDEN_TOOL" {
			t.Fatal("hidden item reappeared")
		}
	}
}
func TestToolDetailsRedactionAndBoundedUnicode(t *testing.T) {
	raw := json.RawMessage(
		`{"query":"safe","token":"TOKEN_SENTINEL","nested":[{"password":"PASSWORD_SENTINEL","apiKey":"KEY_SENTINEL","__internal":"INTERNAL_SENTINEL","reasoning":"THOUGHT_SENTINEL","url":"https://example.test/?access=URL_SENTINEL"}],"authorization":"Bearer AUTH_SENTINEL"}`,
	)
	input := toolInput("search", raw)
	for _, secret := range []string{"TOKEN_SENTINEL", "PASSWORD_SENTINEL", "KEY_SENTINEL", "INTERNAL_SENTINEL", "THOUGHT_SENTINEL", "URL_SENTINEL", "AUTH_SENTINEL"} {
		if strings.Contains(input, secret) {
			t.Fatalf("leaked %s", secret)
		}
	}
	if !strings.Contains(input, "safe") || !strings.Contains(input, "[redacted]") {
		t.Fatal("ordinary content lost")
	}
	if toolInput(
		"openclaw_direct.sessions_yield",
		json.RawMessage(`{"message":"PRIVATE_CONTEXT"}`),
	) != "" {
		t.Fatal("private yield context")
	}
	output := safeToolText(
		"Bearer AUTH_SENTINEL\npassword=PASS_SENTINEL\n-----BEGIN PRIVATE KEY-----\nPEM_SENTINEL\n-----END PRIVATE KEY-----\nhttps://user:USERPASS_SENTINEL@example.test/path?x=QUERY_SENTINEL\n",
	)
	for _, secret := range []string{"AUTH_SENTINEL", "PASS_SENTINEL", "PEM_SENTINEL", "USERPASS_SENTINEL", "QUERY_SENTINEL"} {
		if strings.Contains(output, secret) {
			t.Fatalf("output leaked %s", secret)
		}
	}
	output = safeToolText(strings.Repeat("界", 12000))
	if !utf8.ValidString(output) || len(output) > toolDetailLimit+20 ||
		!strings.Contains(output, "[truncated]") {
		t.Fatal("unbounded or broken output")
	}
	if got := toolOutput(
		json.RawMessage(
			`[{"type":"image","data":"IMAGE_SENTINEL"},{"type":"thinking","text":"THINK_SENTINEL"},{"type":"text","text":"visible"}]`,
		),
		"",
	); got != "visible" {
		t.Fatal("unsupported content exposed", got)
	}
	if toolInput("x", json.RawMessage(`{"partial":`)) != "" {
		t.Fatal("partial JSON exposed")
	}
}
func TestNestedProjectedToolBlocksWithoutRawCustomDetails(t *testing.T) {
	messages := wireMessages(t, `[
 {"id":"u","role":"user","content":"Question"},
 {"id":"n","role":"custom","customType":"openclaw.nested-tool.v1","display":true,"details":{"input":"PRIVATE_RAW_DETAILS"},"content":[{"type":"toolCall","id":"nested","name":"read","arguments":{"path":"example"}},{"type":"toolResult","toolCallId":"nested","isError":false,"content":[{"type":"text","text":"nested output"}]}]},
 {"id":"hidden","role":"custom","customType":"other","display":true,"content":[{"type":"toolCall","id":"x","name":"PRIVATE_CUSTOM"}]}]`)
	tools := allTools(Conversation(messages, nil))
	if len(tools) != 1 || tools[0].Output != "nested output" {
		t.Fatalf("nested display failed: %+v", tools)
	}
}
func TestKnownLiveOutcomes(t *testing.T) {
	for _, tt := range []struct{ raw, want string }{
		{`{"details":{"status":"approval-pending"}}`, "blocked"},
		{`{"details":{"status":"approval-unavailable"}}`, "blocked"},
		{`{"details":{"status":"skipped","deniedReason":"steering"}}`, "skipped"},
		{`{"details":{"status":"skipped"}}`, "blocked"},
		{`{"isError":true,"details":{"exitCode":0}}`, "failed"},
		{`{"isError":false,"details":{"status":"completed","exitCode":3}}`, "failed"},
		{`{"isError":false}`, "completed"},
		{`{"content":"some output"}`, "unknown"},
	} {
		if got := liveToolStatus(json.RawMessage(tt.raw), nil); got != tt.want {
			t.Errorf("%s: %s != %s", tt.raw, got, tt.want)
		}
	}
}

type toolHistoryRPC struct{ payload string }

func (r toolHistoryRPC) Call(_ context.Context, method string, params, result any) error {
	return json.Unmarshal([]byte(r.payload), result)
}
func (r toolHistoryRPC) Updates() (<-chan struct{}, func(), error) {
	return make(chan struct{}), func() {}, nil
}
func TestHistoryLoadsActivitySnapshotAndRefreshesPagedCalls(t *testing.T) {
	a := fixture(&fakeRPC{})
	page := toolHistoryRPC{
		`{"sessionId":"existing-id","messages":[{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"c","name":"exec","arguments":{"command":"true"}}]}],"activity":[{"messageId":"a","items":[{"toolCallId":"c","title":"Run check","status":"failed"}]}],"inFlightRun":{"runId":"live","events":[]}}`,
	}
	a.history(context.Background(), 0, 0, page, a.state.Selected, "")
	if len(a.state.Messages) != 1 || !a.state.Messages[0].ActivityProvided ||
		len(a.state.InFlight) == 0 {
		t.Fatal("history contract discarded activity")
	}
	if got := allTools(Conversation(a.Snapshot().Messages, nil))[0]; got.Title != "Run check" ||
		got.Status != "failed" {
		t.Fatal("projection not attached", got)
	}
	original, revision := a.state.Conversation[0].Tools[0], a.state.HistoryRevision
	a.history(context.Background(), 0, 0, page, a.state.Selected, "")
	if a.state.HistoryRevision != revision || a.state.Conversation[0].Tools[0] != original {
		t.Fatal("identical refresh reprocessed history")
	}
	a.olderMessages = append([]Message(nil), a.state.Messages...)
	page.payload = strings.ReplaceAll(page.payload, "failed", "skipped")
	a.history(context.Background(), 0, 0, page, a.state.Selected, "")
	if len(a.state.Messages) != 1 || a.state.Messages[0].Activity[0].Status != "skipped" {
		t.Fatal("paged prefix shadowed refreshed call")
	}
	if a.state.HistoryRevision <= revision || a.state.Conversation[0].Tools[0].Status != "skipped" {
		t.Fatal("projection did not refresh with paged history")
	}
	a.Select("agent:test:b")
	if len(a.state.Conversation) != 0 {
		t.Fatal("projection crossed session selection")
	}
	if len(a.state.InFlight) != 0 {
		t.Fatal("live activity crossed session selection")
	}
}
func TestDisclosureKeysSurvivePagingWithDurableUserIdentity(t *testing.T) {
	messages := wireMessages(
		t,
		`[{"id":"u","role":"user","content":"Question"},{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"c","name":"read","arguments":{}}]}]`,
	)
	key := allTools(Conversation(messages, nil))[0].Key
	prefix := wireMessages(t, `[{"id":"old","role":"user","content":"Older"}]`)
	if got := allTools(Conversation(append(prefix, messages...), nil))[0].Key; got != key {
		t.Fatal("paging lost disclosure identity")
	}
}

func TestResultFailureCannotBeDowngradedToSuccess(t *testing.T) {
	messages := wireMessages(
		t,
		`[{"id":"u","role":"user","content":"Check"},{"id":"a","role":"assistant","content":[{"type":"toolUse","id":"c","name":"read","input":{}}]},{"id":"r","role":"tool_result","tool_use_id":"c","tool_name":"read","is_error":true,"content":"failed"}]`,
	)
	messages[2].ActivityProvided = true
	messages[2].Activity = []ToolActivity{{ToolCallID: "c", Status: "completed"}}
	tools := allTools(
		Conversation(
			messages,
			json.RawMessage(
				`{"events":[{"stream":"tool","data":{"toolCallId":"c","phase":"result","isError":true,"result":{"text":"failed"}}},{"stream":"item","data":{"kind":"tool","phase":"end","toolCallId":"c","status":"completed"}}]}`,
			),
		),
	)
	if len(tools) != 1 || tools[0].Status != "failed" {
		t.Fatal("failure downgraded", tools)
	}
}

func TestSerializedMediaPayloadsAreNotDisplayedAsToolText(t *testing.T) {
	for _, body := range []string{
		`{"base64":"BINARY_SENTINEL","width":800}`,
		`{"base64":"BINARY_SENTINEL`,
		`data:image/png;base64,BINARY_SENTINEL`,
	} {
		if got := safeToolText(body); strings.Contains(got, "BINARY_SENTINEL") {
			t.Fatal("encoded media exposed", got)
		}
	}
	input := toolInput("camera", json.RawMessage(`{"base64":"BINARY_SENTINEL","format":"png"}`))
	if strings.Contains(input, "BINARY_SENTINEL") || !strings.Contains(input, "png") {
		t.Fatal("binary call body not omitted", input)
	}
}

func TestItemOnlyLiveSnapshotSupportsNativeRuntimes(t *testing.T) {
	messages := wireMessages(t, `[{"id":"u","role":"user","content":"Check"}]`)
	live := json.RawMessage(`{"events":[
 {"stream":"item","data":{"kind":"tool","phase":"start","itemId":"native-c","name":"exec","title":"Run native check","args":{"private":"ITEM_ARGUMENT_SENTINEL"}}},
 {"stream":"item","data":{"kind":"tool","phase":"end","itemId":"blocked","title":"Protected command","status":"blocked"}},
 {"stream":"item","data":{"kind":"analysis","phase":"start","itemId":"hidden","title":"PRIVATE_REASONING"}}]}`)
	tools := allTools(Conversation(messages, live))
	if len(tools) != 2 || tools[0].Status != "running" || tools[0].Title != "Run native check" ||
		tools[0].Input != "" ||
		tools[1].Status != "blocked" {
		t.Fatalf("native live items lost: %+v", tools)
	}
	messages = append(
		messages,
		wireMessages(
			t,
			`[{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"native-c","name":"exec","arguments":{"command":"true"}}]},{"id":"r","role":"toolResult","toolCallId":"native-c","isError":false,"content":"done"}]`,
		)...)
	tools = allTools(Conversation(messages, live))
	if len(tools) != 2 || tools[0].Status != "completed" || tools[0].Output != "done" {
		t.Fatal("native history duplicated/downgraded", tools)
	}
}

func TestSuppressedDuplicateDoesNotHideVisibleCanonicalTool(t *testing.T) {
	messages := wireMessages(
		t,
		`[{"id":"u","role":"user","content":"Check"},{"id":"a","role":"assistant","content":[{"type":"toolCall","id":"c","name":"exec","arguments":{}}]}]`,
	)
	messages[1].ActivityProvided = true
	messages[1].Activity = []ToolActivity{
		{ToolCallID: "c", SuppressChannelProgress: true},
		{ToolCallID: "c", Title: "Run check", Status: "unknown", UnpairedCall: true},
	}
	live := json.RawMessage(`{"events":[
 {"stream":"item","data":{"kind":"tool","phase":"start","itemId":"internal-c","toolCallId":"c","status":"running","suppressChannelProgress":true}},
 {"stream":"item","data":{"kind":"tool","phase":"start","itemId":"public-c","toolCallId":"c","title":"Run check","status":"running"}},
 {"stream":"tool","data":{"phase":"start","name":"exec","toolCallId":"c"}},
 {"stream":"item","data":{"kind":"analysis","phase":"end","toolCallId":"c","hideFromChannelProgress":true}},
 {"stream":"item","data":{"kind":"tool","phase":"end","itemId":"internal-c","toolCallId":"c","status":"completed","suppressChannelProgress":true}}
 ]}`)
	tools := allTools(Conversation(messages, live))
	if len(tools) != 1 || tools[0].Status != "running" || tools[0].Title != "Run check" {
		t.Fatalf("suppressed duplicate hid visible call: %+v", tools)
	}
}

func TestEmptyHistoryPublishesReadyProjection(t *testing.T) {
	a := fixture(&fakeRPC{})
	a.history(
		context.Background(),
		0,
		0,
		toolHistoryRPC{`{"sessionId":"existing-id","messages":[]}`},
		a.state.Selected,
		"",
	)
	if !a.state.HistoryReady || a.state.HistoryRevision != 1 || len(a.state.Conversation) != 0 {
		t.Fatal("empty history never became ready")
	}
}
