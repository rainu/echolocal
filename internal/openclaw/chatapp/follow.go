package chatapp

// FollowTalk makes this app an observer, not an owner of the ongoing call.
// Close, hide, reconnect and navigation can never stop or start that call.
func (a *App) FollowTalk(bound func() (Session, uint64)) {
	a.mu.Lock()
	a.followTalk = bound
	a.mu.Unlock()
	a.SyncTalk()
}
func (a *App) SyncTalk() {
	if a.liveTalk != nil {
		a.syncLiveTalk()
		return
	}
	if a.followTalk == nil {
		return
	}
	s, id := a.followTalk()
	a.mu.Lock()
	changed := !a.state.FollowingTalk || a.state.Selected.Key != s.Key ||
		a.state.Selected.SessionID != s.SessionID ||
		a.state.TalkGeneration != id
	a.state.FollowingTalk = true
	a.state.Talk = id != 0
	if changed {
		a.drafts[a.state.Selected.Key] = a.state.Draft
		a.state.Selected = s
		a.state.TalkGeneration = id
		a.state.Messages = nil
		a.state.Conversation = nil
		a.state.InFlight = nil
		a.state.HistoryReady = false
		a.state.Active = false
		a.state.Draft = a.drafts[s.Key]
		a.state.Older = ""
		a.olderMessages = nil
		a.state.Models = nil
		a.state.ModelsReady = false
		a.state.Notice = ""
		a.state.Generation++
	}
	a.mu.Unlock()
	if changed {
		a.Refresh()
	}
}
