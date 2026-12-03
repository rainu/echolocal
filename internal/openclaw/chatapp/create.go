package chatapp

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// Creation is independent of the selected transcript and the live voice target.
// Once submitted, all fields are frozen until the exact request is confirmed.
type Creation struct {
	DefaultEffort                                         string
	Open, Loading, Ready, Busy, Submitted                 bool
	AgentID, DefaultModel, Model, Effort, Message, Notice string
	Models                                                []Model
	DefaultLevels                                         []ThinkingLevel
}
type ThinkingLevel struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}
type createRequest struct{ Key, ID, AgentID, Model, Effort, Message string }

func (c Creation) Levels() []ThinkingLevel {
	if c.Model == "" {
		return c.DefaultLevels
	}
	for _, m := range c.Models {
		if m.Key() == c.Model {
			return m.ThinkingLevels
		}
	}
	return nil
}
func (m Model) Selectable() bool {
	return (m.Available == nil || *m.Available) &&
		(m.ManualSelectionAllowed == nil || *m.ManualSelectionAllowed)
}
func (a *App) NewSession() {
	a.mu.Lock()
	if a.creationJournalFailed {
		path := a.creationPath
		a.mu.Unlock()
		a.CreationJournal(path)
		a.mu.Lock()
		failed := a.creationJournalFailed
		a.mu.Unlock()
		if failed {
			a.redraw()
			return
		}
		a.NewSession()
		return
	}
	if a.state.CreationGuard || a.state.Busy || a.state.Live.Pending {
		a.mu.Unlock()
		return
	}
	c := &a.state.Creation
	c.Open = true
	// Opening this independent form must not depend on a selected transcript.
	// Connected also fences a changed/removed transcript, not just the transport.
	if a.rpc == nil || a.ctx == nil || a.ctx.Err() != nil {
		c.Ready, c.Notice = false, "create_options_failed"
		a.mu.Unlock()
		a.redraw()
		return
	}
	if a.creationJournalFailed || c.Submitted || c.Loading {
		a.mu.Unlock()
		a.redraw()
		return
	}
	c.Loading, c.Ready, c.Notice = true, false, "loading"
	rpc, ctx, epoch := a.rpc, a.ctx, a.epoch
	a.mu.Unlock()
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		var agents struct {
			DefaultID         string
			SelectionRequired bool
			Agents            []struct {
				ID              string
				Model           struct{ Primary string }
				ThinkingLevels  []ThinkingLevel
				ThinkingDefault string
			}
		}
		err := rpc.Call(ctx, "agents.list", map[string]any{}, &agents)
		var models struct{ Models []Model }
		agent, defaultModel, defaultEffort := "", "", ""
		var levels []ThinkingLevel
		if err == nil && !agents.SelectionRequired {
			for _, row := range agents.Agents {
				if row.ID == agents.DefaultID {
					agent, defaultModel, levels = row.ID, row.Model.Primary, row.ThinkingLevels
					defaultEffort = row.ThinkingDefault
				}
			}
		}
		if err == nil && agent != "" {
			err = rpc.Call(
				ctx,
				"models.list",
				map[string]any{"agentId": agent, "includeDetails": true},
				&models,
			)
		}
		a.mu.Lock()
		if a.epoch == epoch && a.rpc == rpc {
			c := &a.state.Creation
			c.Loading = false
			c.Ready = err == nil && agent != ""
			c.Notice = ""
			if !c.Ready {
				c.Notice = "create_options_failed"
			} else {
				c.AgentID, c.DefaultModel, c.Models, c.DefaultLevels = agent, defaultModel, models.Models, levels
				c.DefaultEffort = defaultEffort
				// Keep an unavailable selection visible, never silently replace it.
			}
		}
		a.mu.Unlock()
		a.redraw()
	}()
}
func (a *App) CancelCreation() {
	a.mu.Lock()
	if !a.state.Creation.Busy && !a.state.Creation.Loading {
		a.state.Creation.Open = false
	}
	a.mu.Unlock()
	a.redraw()
}
func (a *App) CreationDraft(message string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.state.Creation.Submitted && !a.state.Creation.Busy {
		a.state.Creation.Message = message
	}
}
func (a *App) CreationModel(model string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := &a.state.Creation
	if c.Submitted || c.Busy {
		return
	}
	c.Model = model
}
func (a *App) CreationEffort(effort string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.state.Creation.Submitted && !a.state.Creation.Busy {
		a.state.Creation.Effort = effort
	}
}
func validCreation(c Creation) bool {
	if !c.Ready || c.AgentID == "" || len(strings.TrimSpace(c.Message)) > 16000 {
		return false
	}
	if c.Model != "" {
		found := false
		for _, m := range c.Models {
			if m.Key() == c.Model && m.Selectable() {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if c.Effort != "" {
		found := false
		for _, l := range c.Levels() {
			if l.ID == c.Effort {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func (a *App) CreateSession() {
	a.mu.Lock()
	c := &a.state.Creation
	if a.creationJournalFailed {
		c.Notice = "create_state_failed"
		a.mu.Unlock()
		a.redraw()
		return
	}
	if a.state.CreationGuard || c.Busy || a.state.Busy || a.state.Live.Pending {
		a.mu.Unlock()
		return
	}
	if a.rpc == nil || a.ctx == nil || a.ctx.Err() != nil {
		c.Notice = "create_options_failed"
		a.mu.Unlock()
		a.redraw()
		return
	}
	if !c.Submitted {
		if !validCreation(*c) {
			c.Notice = "create_invalid"
			a.mu.Unlock()
			a.redraw()
			return
		}
		raw := make([]byte, 16)
		if _, err := rand.Read(raw); err != nil {
			c.Notice = "action_failed"
			a.mu.Unlock()
			a.redraw()
			return
		}
		id := hex.EncodeToString(raw)
		a.creation = &createRequest{
			Key:     "agent:" + c.AgentID + ":dashboard:" + id,
			ID:      id,
			AgentID: c.AgentID,
			Model:   c.Model,
			Effort:  c.Effort,
			Message: strings.TrimSpace(c.Message),
		}
		if err := a.saveCreation(); err != nil {
			a.creationJournalFailed = true
			c.Notice = "create_state_failed"
			a.mu.Unlock()
			a.redraw()
			return
		}
		c.Submitted = true
	}
	request := *a.creation
	c.Busy, c.Notice, a.state.Busy = true, "creating", true
	rpc, ctx, epoch := a.rpc, a.ctx, a.epoch
	a.mu.Unlock()
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		params := map[string]any{
			"key":            request.Key,
			"agentId":        request.AgentID,
			"idempotencyKey": request.ID,
		}
		if request.Model != "" {
			params["model"] = request.Model
		}
		if request.Effort != "" {
			params["thinkingLevel"] = request.Effort
		}
		if request.Message != "" {
			params["message"] = request.Message
		}
		var out struct {
			OK             bool
			Key, SessionID string
			Entry          Session
			RunStarted     bool
			RunError       any
			Resolved       struct{ Model, ModelProvider string }
		}
		err := rpc.Call(ctx, "sessions.create", params, &out)
		// A response without the exact requested identity is not a creation receipt.
		confirmed := err == nil && out.OK && out.Key == request.Key && out.SessionID != "" &&
			(out.Entry.Key == "" || out.Entry.Key == out.Key) &&
			(out.Entry.SessionID == "" || out.Entry.SessionID == out.SessionID)
		a.mu.Lock()
		c := &a.state.Creation
		c.Busy = false
		a.state.Busy = false
		if !confirmed {
			c.Notice = "create_uncertain"
			a.mu.Unlock()
			a.redraw()
			return
		}
		session := out.Entry
		session.Key, session.SessionID, session.AgentID = out.Key, out.SessionID, request.AgentID
		a.state.Sessions = appendSession(a.state.Sessions, session)
		// Keep the receipt across a close/reopen, but never let a late callback
		// switch a retired view or start/transfer a voice call.
		journalErr := a.clearCreation()
		if journalErr == nil {
			a.creation = nil
			*c = Creation{}
		} else {
			c.Open, c.Submitted, c.Notice = true, true, "create_state_failed"
		}
		if a.epoch == epoch {
			a.drafts[a.state.Selected.Key] = a.state.Draft
			a.state.Selected = session
			a.state.Generation++
			a.state.CreationGuard = true
			go a.releaseCreationGuard(epoch)
			a.state.Draft, a.state.Older = "", ""
			a.state.Messages, a.state.Conversation, a.olderMessages = nil, nil, nil
			a.state.InFlight = nil
			a.state.HistoryReady, a.state.ModelsReady, a.state.Active = false, false, out.RunStarted
			a.state.Models = nil
			a.state.Notice = "created"
			if request.Message != "" {
				a.state.Notice = "sent"
				if out.RunError != nil || !out.RunStarted {
					a.state.Notice = "created_check_message"
				}
			}
			if request.Model != "" {
				resolved := Model{
					ID:       out.Resolved.Model,
					Provider: out.Resolved.ModelProvider,
				}.Key()
				if resolved != request.Model {
					a.state.Notice = "created_options_unverified"
				}
			}
			if request.Effort != "" && out.Entry.ThinkingLevel != request.Effort {
				a.state.Notice = "created_options_unverified"
			}
		} else {
			c.Open, c.Notice = true, "created"
		}
		if journalErr != nil {
			c.Open, c.Submitted, c.Notice = true, true, "create_state_failed"
		}
		a.mu.Unlock()
		a.redraw()
		a.Refresh()
	}()
}
func appendSession(rows []Session, s Session) []Session {
	for i, row := range rows {
		if row.Key == s.Key {
			rows[i] = s
			return rows
		}
	}
	return append(rows, s)
}

// Absorb the second half of a submit double tap across the form/transcript
// transition. History can load underneath, but stale controls cannot act.
func (a *App) releaseCreationGuard(epoch uint64) {
	timer := time.NewTimer(1500 * time.Millisecond)
	defer timer.Stop()
	<-timer.C
	a.mu.Lock()
	current := a.epoch == epoch
	if current {
		a.state.CreationGuard = false
	}
	a.mu.Unlock()
	if current {
		a.redraw()
	}
}
