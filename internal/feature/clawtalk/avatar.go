//go:build !board_biscuit

package clawtalk

import (
	"errors"
	"sync"
	"time"

	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/avatarlab"
	shellfeature "github.com/ygelfand/echolocal/internal/feature/shell"
	"github.com/ygelfand/echolocal/internal/hardware/speaker"
	"github.com/ygelfand/echolocal/internal/layout"
	connection "github.com/ygelfand/echolocal/internal/openclaw"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/echolocal/internal/openclaw/talk"
)

// AvatarPage owns only rendering. It reuses the one existing Talk controller,
// audio lane and status page, never a second transport or microphone listener.
type avatarRenderer interface {
	Snapshot() avatar.State
	Start()
	Stop()
	SetViewport(avatar.Viewport)
}

type AvatarPage struct {
	*CaptionPage
	Renderer            avatarRenderer
	started             bool
	epoch               uint64
	mu                  sync.Mutex
	closed              bool
	Fullscreen          bool
	Conversation        ConversationView
	BoundConversation   func() (chatapp.Session, uint64)
	LiveConversation    func() chatapp.LiveTalk
	ConversationBinding func() (chatapp.RPC, error)
	TurnIndicator       func() TurnIndicator
	InputMuted          func() bool
	AgentActivity       func() talk.AgentActivity
	SessionTitle        func() string
	MicrophoneStatus    func() string
	activityPaused      bool
	activityStarted     time.Time
	activityDots        int
	activityRepaint     func()
}

func (p *AvatarPage) Keeps() bool { return true }

// Close is a visibility notification, not conversation teardown: a temporary
// cover must release its surface but must not permanently disable this page.
func (p *AvatarPage) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.started = false
	p.activityRepaint = nil
	p.epoch++
	p.Renderer.Stop()
}
func (p *AvatarPage) Finish() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closed = true
	p.started = false
	p.activityRepaint = nil
	p.epoch++
	p.Renderer.Stop()
	if p.Conversation != nil {
		p.Conversation.Close()
	}
}
func (p *AvatarPage) Start(v avatar.Viewport) {
	p.mu.Lock()
	if p.closed || p.started {
		p.mu.Unlock()
		return
	}
	p.started = true
	p.epoch++
	epoch := p.epoch
	p.mu.Unlock()
	go func() {
		// A previously covered native process may still be retiring. Do not overlap
		// its surface or consume the only start attempt while Stop is asynchronous.
		deadline := time.Now().Add(3 * time.Second)
		for p.Renderer.Snapshot().Running {
			p.mu.Lock()
			retired := p.closed || p.epoch != epoch
			p.mu.Unlock()
			if retired || time.Now().After(deadline) {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.closed || p.epoch != epoch {
			return
		}
		p.Renderer.SetViewport(v)
		p.Renderer.Start()
	}()
}
func (m *Manager) standalonePage() sharedshell.View {
	captions := m.conversationPage()
	if component.Board().Codename != "athena" {
		return captions
	}
	c := avatar.New(layout.AvatarDir, nil, func() bool { return false }, shellfeature.Get().Redraw)
	c.SetSource(func() string { return config.AvatarSection.Read().Path })
	saved := config.AvatarSection.Read()
	c.SetBackground(func() string { return saved.Background })
	c.EnableTalkLayout()
	c.SetForeground(func() string { return saved.Foreground })
	full := true
	c.Configure(avatarlab.Options(saved.Presentation()))
	c.SetOutput(speaker.Get().VoiceLevel, 24*time.Hour)
	c.SetAgentWorking(func() bool { return m.agentActivity().Working })
	m.mu.Lock()
	m.avatarRenderer = c
	m.mu.Unlock()
	return &AvatarPage{
		CaptionPage:         captions,
		Renderer:            c,
		Fullscreen:          full,
		BoundConversation:   m.BoundConversation,
		LiveConversation:    m.AppTalkState,
		ConversationBinding: m.BindConversation,
		AgentActivity:       m.agentActivity,
		TurnIndicator:       m.turnIndicator,
		SessionTitle:        m.sessionTitle,
		MicrophoneStatus:    m.microphoneStatus,
		InputMuted:          func() bool { return m.state() == talk.Muted },
	}
}

// SwitchMode changes only presentation. A visibility-capable renderer keeps
// its model and layers resident while the conversation app is shown; Close and
// Finish still release it when covered or when the activation ends.
func (p *AvatarPage) SwitchMode() {
	p.Fullscreen = !p.Fullscreen
	if renderer, ok := p.Renderer.(interface{ SetVisible(bool) }); ok {
		renderer.SetVisible(p.Fullscreen)
	} else if !p.Fullscreen {
		p.Close()
	}
}

// BoundConversation follows the current transport and generation after transfer
// or recovery. It never falls back to configured or previously viewed sessions.
func (m *Manager) BoundConversation() (chatapp.Session, uint64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active {
		return chatapp.Session{}, 0
	}
	if m.lastBackend == nil {
		return chatapp.Session{}, m.generation
	}
	key, id := m.lastBackend.BoundIdentity()
	return chatapp.Session{Key: key, SessionID: id}, m.generation
}

func (m *Manager) BindConversation() (chatapp.RPC, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.active && m.lastBackend != nil {
		if b, ok := m.lastBackend.Client.(*connection.TalkBinding); ok {
			return b.BindApp()
		}
	}
	return nil, errors.New("talk_not_ready")
}

// ConversationView has visibility lifetime only, never Talk ownership.
type ConversationView interface {
	Open()
	Close()
}

// OpenConversation fences late GUI frames against final activation teardown.
func (p *AvatarPage) OpenConversation(create func() ConversationView) ConversationView {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed {
		return nil
	}
	if p.Conversation == nil {
		p.Conversation = create()
	}
	p.Conversation.Open()
	return p.Conversation
}
