//go:build !board_biscuit

package clawtalk

import (
	"context"
	"errors"

	shellfeature "github.com/ygelfand/echolocal/internal/feature/shell"
	connection "github.com/ygelfand/echolocal/internal/openclaw"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
)

func validateAppSession(
	ctx context.Context,
	bound *connection.TalkBinding,
	target chatapp.Session,
) error {
	if target.Key == "" || target.SessionID == "" {
		return errors.New("talk_invalid_session")
	}
	app, err := bound.BindApp()
	if err != nil {
		return errors.New("talk_connection_unavailable")
	}
	return validateAppIdentity(ctx, app, target)
}

type appIdentityReader interface {
	Call(context.Context, string, any, any) error
}

func validateAppIdentity(
	ctx context.Context,
	reader appIdentityReader,
	target chatapp.Session,
) error {
	var out struct{ Session chatapp.Session }
	if err := reader.Call(
		ctx,
		"sessions.describe",
		map[string]any{"key": target.Key, "includeDerivedTitles": true},
		&out,
	); err != nil {
		return errors.New("talk_connection_unavailable")
	}
	if target.Key == "" || target.SessionID == "" || out.Session.Key != target.Key ||
		out.Session.SessionID != target.SessionID {
		return errors.New("talk_session_changed")
	}
	return nil
}

func (m *Manager) AppTalkState() chatapp.LiveTalk {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := chatapp.LiveTalk{
		Generation: m.generation,
		Active:     m.active,
		Pending:    m.transfer != nil,
		Transfer:   m.transferState,
	}
	if m.active && m.lastBackend != nil {
		s.Session.Key, s.Session.SessionID = m.lastBackend.BoundIdentity()
		s.Session.Label = m.lastBackend.SessionTitle()
		if m.lastBackend.Diagnostics().Stage != "ready" ||
			(m.recovery != nil && m.recovery.Status().State != "connected") {
			s.Pending = true
		}
	}
	if m.active && m.lastBackend == nil {
		s.Pending = true
	}
	return s
}

// ActivateAppTalk never guesses from a stale button label. The captured Talk
// generation is checked under the same lock as start/transfer reservation.
func (m *Manager) ActivateAppTalk(
	ctx context.Context,
	target chatapp.Session,
	observed chatapp.LiveTalk,
	haBusy bool,
) (string, error) {
	if target.SessionID == "" {
		return "", errors.New("talk_invalid_session")
	}
	if observed.Active {
		receipt, err := m.prepareTransfer(ctx, target.Key, &target, observed.Generation)
		if err != nil {
			return "", err
		}
		// This is a local button, not a remote receipt: the UI explicitly accepts
		// the existing handoff and observes its eventual result separately.
		receipt.ActionResultDelivered(true)
		return "talk_transfer_accepted", nil
	}
	err := m.startAutomation(ctx, target.Key, "", haBusy, &target, observed.Generation)
	if err != nil {
		return "", err
	}
	return "talk_active", nil
}

// ShowAppAvatar changes only presentation of the current logical activation.
func (m *Manager) ShowAppAvatar(generation uint64) bool {
	m.mu.Lock()
	p := m.avatarPage
	current := m.active && m.generation == generation && p != nil
	m.mu.Unlock()
	if !current {
		return false
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return false
	}
	p.Fullscreen = true
	if renderer, ok := p.Renderer.(interface{ SetVisible(bool) }); ok {
		renderer.SetVisible(true)
	}
	p.mu.Unlock()
	// Shell notifications synchronously close the covered app. Never hold the
	// Talk lock across them: observer teardown may re-enter the manager.
	sh := shellfeature.Get()
	if !sh.Visible(p) {
		sh.Remove(p) // promote an already stacked page rather than pushing a duplicate
		sh.Hold(p)
	}
	// Teardown can race the navigation after the initial generation check.
	// Remove only this retired page, never a replacement call's page.
	p.mu.Lock()
	closed := p.closed
	p.mu.Unlock()
	if closed {
		sh.Remove(p)
	}
	return !closed
}
