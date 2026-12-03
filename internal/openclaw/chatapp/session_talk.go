package chatapp

import (
	"context"
	"time"
)

// LiveTalk separates the selected transcript from the one real voice target.
// Generation includes stopped generations, fencing a call replaced during lookup.
type LiveTalk struct {
	Session         Session
	Generation      uint64
	Active, Pending bool
	Transfer        string
}

// SessionTalk enables the unified, device-local action. Navigation never owns
// the call. A selected transcript may differ from the live speech target.
func (a *App) SessionTalk(
	observe func() LiveTalk,
	activate func(context.Context, Session, LiveTalk) (string, error),
) {
	a.liveTalk, a.activateTalk = observe, activate
	a.SyncTalk()
}
func sameSession(a, b Session) bool {
	return a.Key != "" && a.Key == b.Key && a.SessionID != "" && a.SessionID == b.SessionID
}
func (a *App) syncLiveTalk() {
	live := a.liveTalk()
	a.mu.Lock()
	previous := a.observedTalk
	repaint := live != a.state.Live
	// Follow actual target changes, not every repaint: browsing B must not move
	// speech out of A or snap selection back to A before pressing Talk.
	changed := live.Active && live.Session.Key != "" && live.Session.SessionID != "" &&
		(!sameSession(previous.Session, live.Session) || previous.Generation != live.Generation)
	if changed {
		a.drafts[a.state.Selected.Key] = a.state.Draft
		a.state.Selected = live.Session
		a.state.Draft = a.drafts[live.Session.Key]
		a.state.Messages = nil
		a.state.Conversation = nil
		a.state.InFlight = nil
		a.state.HistoryReady = false
		a.state.Models, a.olderMessages = nil, nil
		a.state.ModelsReady, a.state.Active = false, false
		a.state.Older = ""
		a.state.Generation++
	}
	// Retain the last known identity during metadata gaps in the same generation;
	// never display its captions as another selected session's captions.
	if live.Session.Key != "" || !live.Active || live.Generation != previous.Generation {
		a.observedTalk = live
	} else {
		a.observedTalk.Active, a.observedTalk.Pending, a.observedTalk.Transfer = live.Active, live.Pending, live.Transfer
	}
	a.state.Live = live
	a.state.Talk = live.Active && sameSession(a.state.Selected, live.Session)
	a.state.TalkGeneration = live.Generation
	a.state.TalkAction = "talk"
	if live.Active {
		a.state.TalkAction = "talk_transfer"
	}
	if a.state.Talk {
		a.state.TalkAction = "talk_current"
	}
	if live.Pending {
		a.state.TalkAction = "talk_pending"
	}
	if previous.Transfer != live.Transfer {
		switch live.Transfer {
		case "completed":
			a.state.Notice = "talk_transferred"
		case "recovered":
			a.state.Notice = "talk_recovered"
		case "failed", "cancelled":
			a.state.Notice = "talk_transfer_failed"
		}
	}
	if previous.Active && !live.Active && !live.Pending {
		a.state.Notice = "talk_ended"
	}
	a.mu.Unlock()
	if changed {
		a.Refresh()
	}
	if repaint {
		a.redraw()
	}
}
func (a *App) sessionTalk(expected ...uint64) {
	a.SyncTalk()
	a.mu.Lock()
	if len(expected) > 0 && expected[0] != a.state.Generation {
		a.mu.Unlock()
		return
	}
	if a.ctx == nil || a.ctx.Err() != nil || !a.state.Connected || a.state.Selected.Key == "" ||
		a.state.Selected.SessionID == "" ||
		a.state.Busy ||
		a.state.Live.Pending {
		a.state.Notice = "unavailable"
		a.mu.Unlock()
		a.redraw()
		return
	}
	if a.state.Talk {
		a.state.Notice = "talk_active"
		a.mu.Unlock()
		a.redraw()
		return
	}
	ctx, selected, live, epoch := a.ctx, a.state.Selected, a.state.Live, a.epoch
	a.state.Busy = true
	a.state.Notice = "talk_pending"
	a.mu.Unlock()
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
		defer cancel()
		notice, err := a.activateTalk(ctx, selected, live)
		a.SyncTalk()
		a.mu.Lock()
		if a.epoch == epoch {
			a.state.Busy = false
			a.state.Notice = notice
			if err != nil {
				a.state.Notice = talkFailure(err)
			}
		}
		a.mu.Unlock()
		a.Refresh()
		a.redraw()
	}()
}

// Only fixed, translated outcomes reach the screen, never remote diagnostics.
func talkFailure(err error) string {
	switch err.Error() {
	case "talk_changed", "talk_already_active", "talk_transfer_busy":
		return "talk_changed"
	case "talk_session_changed", "talk_invalid_session":
		return "session_changed"
	case "talk_not_ready":
		return "talk_not_ready"
	case "talk_connection_unavailable", "talk_connection_changed":
		return "disconnected"
	default:
		return "talk_failed"
	}
}
