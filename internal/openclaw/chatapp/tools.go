package chatapp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// ToolActivity is the Gateway's display projection, not a raw agent event.
// In particular, its status preserves blocked/skipped/unknown outcomes.
type ToolActivity struct {
	ItemID, ToolCallID, Kind, Name, Title, Phase, Status, Summary  string
	UnpairedCall, HideFromChannelProgress, SuppressChannelProgress bool
}
type HistoryActivity struct {
	MessageID string
	Items     []ToolActivity
}

// Tool contains only supported display fields. Never render a raw message,
// event, result.details, provider replay, reasoning, or arbitrary metadata.
type Tool struct {
	Key, CallID, Name, Title, Status, Input, Output, Summary string
}
type ConversationEntry struct {
	Role, Text string
	Timestamp  time.Time
	Tools      []*Tool
}
type toolBlock struct {
	Type, ID, Name, ToolName, ToolCallID, ToolUseID  string
	AlternateCallID                                  string `json:"tool_call_id"`
	AlternateUseID                                   string `json:"tool_use_id"`
	AlternateError                                   *bool  `json:"is_error"`
	AlternateToolName                                string `json:"tool_name"`
	Arguments, Args, Input, Content                  json.RawMessage
	Text                                             string
	IsError                                          *bool
	Display                                          *bool
	HideFromChannelProgress, SuppressChannelProgress bool
}

func (b toolBlock) callID() string {
	for _, s := range []string{b.ToolCallID, b.AlternateCallID, b.ToolUseID, b.AlternateUseID, b.ID} {
		if s != "" {
			return s
		}
	}
	return ""
}
func callType(t string) bool {
	t = strings.ToLower(t)
	return t == "toolcall" || t == "tool_call" || t == "tooluse" || t == "tool_use"
}
func resultType(t string) bool {
	t = strings.ToLower(t)
	return t == "toolresult" || t == "tool_result" || t == "tool" || t == "function"
}
func (m Message) Identity() string {
	if m.Meta.ID != "" {
		return m.Meta.ID
	}
	return m.ID
}

// Conversation preserves text/tool block order, then joins consecutive tool
// rows. Matching results update the original call instead of moving it after a
// later message. A user turn scopes provider call IDs that may be reused.
func Conversation(messages []Message, inFlight json.RawMessage) []ConversationEntry {
	var rows []ConversationEntry
	calls := map[string]*Tool{}
	scope := ""
	hidden := map[string]bool{}
	appendTool := func(t *Tool) {
		if len(rows) > 0 && len(rows[len(rows)-1].Tools) > 0 {
			rows[len(rows)-1].Tools = append(rows[len(rows)-1].Tools, t)
		} else {
			rows = append(rows, ConversationEntry{Tools: []*Tool{t}})
		}
	}
	text := func(role, body string, stamp time.Time) {
		if body != "" {
			rows = append(rows, ConversationEntry{Role: role, Text: body, Timestamp: stamp})
		}
	}
	consume := func(b toolBlock, m Message, index int, isResult bool) {
		if b.Display != nil && !*b.Display || b.HideFromChannelProgress ||
			b.SuppressChannelProgress {
			hidden[scope+"\x00"+b.callID()] = true
			return
		}
		if b.IsError == nil {
			b.IsError = b.AlternateError
		}
		if b.ToolName == "" {
			b.ToolName = b.AlternateToolName
		}
		id := b.callID()
		var activity *ToolActivity
		for i := range m.Activity {
			a := &m.Activity[i]
			if a.ToolCallID == id && id != "" && !a.HideFromChannelProgress &&
				!a.SuppressChannelProgress {
				activity = a
				break
			}
		}
		// An explicit projection (even an empty one) is authoritative for visibility.
		if m.ActivityProvided &&
			(activity == nil || activity.HideFromChannelProgress || activity.SuppressChannelProgress) {
			return
		}
		if id == "" {
			id = fmt.Sprintf("message:%s:%d", m.Identity(), index)
		}
		key := scope + "\x00" + id
		t := calls[key]
		if t == nil {
			name := b.Name
			if name == "" {
				name = b.ToolName
			}
			if name == "" {
				name = "Tool"
			}
			t = &Tool{
				Key:    key,
				CallID: b.callID(),
				Name:   safeToolText(name),
				Title:  safeToolText(name),
				Status: "unknown",
			}
			calls[key] = t
			appendTool(t)
		}
		if !isResult {
			for _, raw := range []json.RawMessage{b.Arguments, b.Args, b.Input} {
				if len(raw) > 0 && string(raw) != "null" {
					t.Input = toolInput(t.Name, raw)
					break
				}
			}
		} else {
			t.Output = toolOutput(b.Content, b.Text)
			if b.IsError != nil {
				if *b.IsError {
					t.Status = "failed"
				} else {
					t.Status = "completed"
				}
			}
		}
		if activity != nil {
			if activity.Title != "" {
				t.Title = safeToolText(activity.Title)
			}
			t.Summary = safeToolText(activity.Summary)
			if activity.UnpairedCall {
				t.Status = "unknown"
			} else {
				status := toolStatus(activity.Status)
				if t.Status != "failed" || status != "completed" {
					t.Status = status
				}
			}
		}
	}
	for mi, m := range messages {
		if m.Display != nil && !*m.Display {
			continue
		}
		if m.Role == "user" {
			scope = "turn:" + m.Identity()
			if m.Identity() == "" {
				scope = fmt.Sprintf("turn-row:%d", mi)
			}
			text(m.Role, m.Text(), m.Time())
			continue
		}
		if m.IsError == nil {
			m.IsError = m.AlternateError
		}
		if m.ToolName == "" {
			m.ToolName = m.AlternateToolName
		}
		if m.Identity() == "" {
			m.ID = fmt.Sprintf("row:%d", mi)
		}
		if resultType(m.Role) {
			// Older unsupported envelopes without a call/name cannot be safely paired.
			if m.ToolCallID == "" && m.AlternateCallID == "" && m.ToolUseID == "" &&
				m.AlternateUseID == "" &&
				m.ToolName == "" &&
				m.Name == "" {
				continue
			}
			consume(
				toolBlock{
					ToolCallID:      m.ToolCallID,
					AlternateCallID: m.AlternateCallID,
					ToolUseID:       m.ToolUseID,
					AlternateUseID:  m.AlternateUseID,
					Name:            m.Name,
					ToolName:        m.ToolName,
					Content:         m.Content,
					IsError:         m.IsError,
				},
				m,
				0,
				true,
			)
			continue
		}
		nested := m.Role == "custom" && m.CustomType == "openclaw.nested-tool.v1" &&
			m.Display != nil &&
			*m.Display
		if m.Role != "assistant" && !nested {
			continue
		}
		var blocks []toolBlock
		if json.Unmarshal(m.Content, &blocks) != nil {
			if !nested {
				text(m.Role, m.Text(), m.Time())
			}
			continue
		}
		for bi, b := range blocks {
			switch {
			case b.Type == "text" && !nested && (b.Display == nil || *b.Display):
				text(m.Role, b.Text, m.Time())
			case callType(b.Type):
				consume(b, m, bi, false)
			case resultType(b.Type):
				consume(b, m, bi, true)
			}
		}
	}
	// Live snapshots come from the same authorized history read. Never subscribe
	// to raw agent/tool payloads or infer successful completion from a missing run.
	var live struct {
		RunID  string
		Events []struct {
			Stream string
			Data   struct {
				Phase, Name, ToolCallID                          string
				Args, Result, PartialResult                      json.RawMessage
				IsError                                          *bool
				Display                                          *bool
				Kind, ItemID, Title, Status, Summary             string
				HideFromChannelProgress, SuppressChannelProgress bool
			}
		}
	}
	if json.Unmarshal(inFlight, &live) == nil {
		// Native runtimes may publish an internal/suppressed item and a public
		// item for the same provider call. Suppression belongs to the item,
		// not to its visible canonical sibling (or to unrelated analysis).
		visibleItems := map[string]bool{}
		for _, e := range live.Events {
			d := e.Data
			if e.Stream != "item" || d.Kind != "tool" || d.HideFromChannelProgress ||
				d.SuppressChannelProgress ||
				d.Display != nil && !*d.Display {
				continue
			}
			id := d.ToolCallID
			if id == "" {
				id = d.ItemID
			}
			if id != "" {
				visibleItems[id] = true
			}
		}
		for _, e := range live.Events {
			d := e.Data
			if e.Stream != "tool" && !(e.Stream == "item" && d.Kind == "tool") {
				continue
			}
			if e.Stream == "item" && d.Kind == "tool" && d.ToolCallID == "" {
				d.ToolCallID = d.ItemID
			}
			if d.ToolCallID == "" {
				continue
			}
			if d.Display != nil && !*d.Display || d.HideFromChannelProgress ||
				d.SuppressChannelProgress {
				if !visibleItems[d.ToolCallID] {
					hidden[scope+"\x00"+d.ToolCallID] = true
				}
				continue
			}
			key := scope + "\x00" + d.ToolCallID
			t := calls[key]
			if e.Stream == "item" && d.Kind == "tool" && t == nil {
				title, name := safeToolText(d.Title), safeToolText(d.Name)
				if title == "" {
					title = name
				}
				if title == "" {
					title = "Tool"
				}
				t = &Tool{
					Key:    key,
					CallID: d.ToolCallID,
					Name:   name,
					Title:  title,
					Status: "unknown",
				}
				calls[key] = t
				appendTool(t)
			}
			if e.Stream == "tool" {
				if d.Phase != "start" && d.Phase != "update" && d.Phase != "result" &&
					d.Phase != "input_delta" &&
					d.Phase != "review" {
					continue
				}
				if t == nil {
					t = &Tool{
						Key:    key,
						CallID: d.ToolCallID,
						Name:   safeToolText(d.Name),
						Title:  safeToolText(d.Name),
						Status: "unknown",
					}
					if t.Title == "" {
						t.Title = "Tool"
					}
					calls[key] = t
					appendTool(t)
				}
				if d.Phase == "start" && t.Input == "" {
					t.Input = toolInput(t.Name, d.Args)
				}
				if d.Phase == "result" {
					if t.Output == "" {
						t.Output = liveToolOutput(d.Result)
					}
					status := liveToolStatus(d.Result, d.IsError)
					if t.Status != "failed" {
						t.Status = status
					}
				} else if t.Status != "completed" && t.Status != "failed" {
					t.Status = "running"
					if d.Phase == "update" {
						t.Output = liveToolOutput(d.PartialResult)
					}
				}
			}
		}
		// Apply the server's canonical item outcome after result flags. This
		// preserves blocked/skipped and command failures (even isError=false).
		for _, e := range live.Events {
			d := e.Data
			if d.HideFromChannelProgress || d.SuppressChannelProgress ||
				d.Display != nil && !*d.Display {
				continue
			}
			if e.Stream == "item" && d.Kind == "tool" && d.ToolCallID == "" {
				d.ToolCallID = d.ItemID
			}
			t := calls[scope+"\x00"+d.ToolCallID]
			if e.Stream == "item" && d.Kind == "tool" && t != nil {
				if d.Title != "" {
					t.Title = safeToolText(d.Title)
				}
				status := toolStatus(d.Status)
				if status == "unknown" && (d.Phase == "start" || d.Phase == "update") {
					status = "running"
				}
				if (t.Status != "failed" || status != "completed") &&
					(status != "running" || (t.Status == "running" || t.Status == "unknown")) {
					t.Status = status
				}
				t.Summary = safeToolText(d.Summary)
			}
		}
	}
	out := rows[:0]
	for _, row := range rows {
		if len(row.Tools) > 0 {
			keep := row.Tools[:0]
			for _, tool := range row.Tools {
				if !hidden[tool.Key] {
					keep = append(keep, tool)
				}
			}
			row.Tools = keep
			if len(keep) == 0 {
				continue
			}
		}
		out = append(out, row)
	}
	return out
}
func toolStatus(s string) string {
	switch s {
	case "running", "completed", "failed", "blocked", "skipped":
		return s
	}
	return "unknown"
}

// Plain text only; binary/media and unknown result fields are intentionally not
// expanded. Tool result envelopes may contain nested text content.
func toolOutput(raw json.RawMessage, fallback string) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return safeToolText(s)
	}
	var blocks []struct{ Type, Text string }
	if json.Unmarshal(raw, &blocks) == nil {
		var out []string
		for _, b := range blocks {
			if b.Type == "text" {
				out = append(out, b.Text)
			}
		}
		return safeToolText(strings.Join(out, "\n"))
	}
	return safeToolText(fallback)
}
func liveToolOutput(raw json.RawMessage) string {
	var v struct {
		Content json.RawMessage
		Text    string
	}
	if json.Unmarshal(raw, &v) == nil && (len(v.Content) > 0 || v.Text != "") {
		return toolOutput(v.Content, v.Text)
	}
	return toolOutput(raw, "")
}

const toolDetailLimit = 24000

var secretField = regexp.MustCompile(
	`(?i)(password|passwd|secret|token|authorization|credential|private.?key|api.?key|cookie|pairing.?code|client.?key)`,
)

var secretAssignment = regexp.MustCompile(
	`(?im)((?:password|passwd|secret|token|authorization|api[_-]?key|cookie|pairing[_-]?code)\s*["']?\s*[:=]\s*)[^\r\n,;]+`,
)

var binaryPayload = regexp.MustCompile(
	`(?im)((?:base64|blob|pcm|(?:audio|image|video)_?(?:data|bytes))\s*["']?\s*[:=]\s*)[^\r\n,;]+`,
)

var mediaDataURL = regexp.MustCompile(
	`(?i)data:(?:image|audio|video)/[^\s;,]+;base64,[A-Za-z0-9+/=_-]*`,
)
var bearerSecret = regexp.MustCompile(`(?i)\bBearer\s+[A-Za-z0-9._~+/-]+=*`)

var privateKey = regexp.MustCompile(
	`(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?(?:-----END [^-]*PRIVATE KEY-----|$)`,
)
var urlSecrets = regexp.MustCompile(`(https?://)[^\s/@]+:[^\s/@]+@`)
var urlQuery = regexp.MustCompile(`(https?://[^\s?"<>]+)\?[^\s"<>]+`)

func safeToolText(s string) string {
	// Bound work before scanning; never cut a UTF-8 rune.
	if len(s) > toolDetailLimit {
		s = s[:toolDetailLimit]
		for !utf8.ValidString(s) {
			s = s[:len(s)-1]
		}
		s += "\n[truncated]"
	}
	s = binaryPayload.ReplaceAllString(s, "${1}[binary content omitted]")
	s = mediaDataURL.ReplaceAllString(s, "[binary content omitted]")
	s = privateKey.ReplaceAllString(s, "[redacted private key]")
	s = bearerSecret.ReplaceAllString(s, "Bearer [redacted]")
	s = secretAssignment.ReplaceAllString(s, "${1}[redacted]")
	s = urlSecrets.ReplaceAllString(s, "${1}[redacted]@")
	return urlQuery.ReplaceAllString(s, "${1}?[redacted]")
}
func toolInput(name string, raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	// sessions_yield.message is private assistant context, not a chat detail.
	if name == "sessions_yield" || strings.HasSuffix(name, ".sessions_yield") ||
		strings.HasSuffix(name, "__sessions_yield") {
		return ""
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return ""
	} // Never display partial/raw JSON.
	var clean func(any, int) any
	clean = func(v any, depth int) any {
		if depth > 16 {
			return "[nested content omitted]"
		}
		switch x := v.(type) {
		case map[string]any:
			out := map[string]any{}
			for k, v := range x {
				lower := strings.ToLower(k)
				if strings.EqualFold(k, "base64") || strings.EqualFold(k, "blob") ||
					strings.EqualFold(k, "pcm") {
					out[k] = "[binary content omitted]"
					continue
				}
				if secretField.MatchString(k) {
					out[k] = "[redacted]"
					continue
				}
				if strings.HasPrefix(k, "__") || lower == "thinking" || lower == "reasoning" ||
					lower == "providerreplay" ||
					lower == "internal" {
					continue
				}
				out[k] = clean(v, depth+1)
			}
			return out
		case []any:
			out := make([]any, 0, len(x))
			for _, v := range x {
				out = append(out, clean(v, depth+1))
			}
			return out
		case string:
			return safeToolText(x)
		}
		return v
	}
	b, _ := json.MarshalIndent(clean(v, 0), "", "  ")
	return safeToolText(string(b))
}

// Status is read from a narrow typed envelope, never from arbitrary output text.
func liveToolStatus(raw json.RawMessage, flag *bool) string {
	var r struct {
		IsError *bool
		Details struct {
			Status, DeniedReason, ExitReason string
			ExitCode                         *int
		}
	}
	_ = json.Unmarshal(raw, &r)
	if flag != nil && *flag || r.IsError != nil && *r.IsError {
		return "failed"
	}
	switch r.Details.Status {
	case "approval-pending", "approval-unavailable":
		return "blocked"
	case "skipped":
		if r.Details.DeniedReason == "steering" {
			return "skipped"
		}
		return "blocked"
	case "failed", "error":
		return "failed"
	}
	if r.Details.ExitCode != nil && *r.Details.ExitCode != 0 &&
		r.Details.ExitReason != "manual-cancel" {
		return "failed"
	}
	if flag != nil || r.IsError != nil {
		return "completed"
	}
	return "unknown"
}
