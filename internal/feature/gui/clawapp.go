//go:build !board_biscuit

package gui

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	gogui "github.com/go-gui-org/go-gui/gui"
	sharedapps "github.com/ygelfand/libcountertop/pkg/display/apps"
	shareddrawer "github.com/ygelfand/libcountertop/pkg/display/drawer"
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"
	tz "github.com/ygelfand/libcountertop/pkg/timezone"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/feature/apps"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
	"github.com/ygelfand/echolocal/internal/feature/drawer"
	claw "github.com/ygelfand/echolocal/internal/feature/openclaw"
	featureshell "github.com/ygelfand/echolocal/internal/feature/shell"
	"github.com/ygelfand/echolocal/internal/feature/timesync"
	"github.com/ygelfand/echolocal/internal/feature/voice"
	"github.com/ygelfand/echolocal/internal/layout"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"github.com/ygelfand/echolocal/internal/openclaw/talk"
)

type clawAppView struct {
	entryCacheValid                bool
	entryGeneration, entryRevision uint64
	entryCache                     []appMessageEntry
	app                            *chatapp.App
	look                           *widgets.UI
	folded                         map[string]bool
	toolOpen                       map[string]bool
	toolSession                    string
	sidebar                        bool
	historyGeneration              uint64
	historyCount                   int
	historySize                    int
	historyHeight                  float32
	followTail                     bool
	returnAvatar                   func()
	talkPage                       *clawtalk.AvatarPage
}

func (*clawAppView) Covers() bool           { return true }
func (*clawAppView) Timeout() time.Duration { return 30 * time.Minute }
func (v *clawAppView) Open()                { v.app.Open() }
func (v *clawAppView) Opened()              { v.app.Open() }
func (v *clawAppView) Close()               { v.app.Close() }

func newClawAppView(look *widgets.UI, bindings ...func() (chatapp.RPC, error)) *clawAppView {
	v := &clawAppView{look: look, folded: map[string]bool{}, sidebar: true}
	m := clawtalk.Get()
	bind := func() (chatapp.RPC, error) { return claw.Get().BindApp() }
	if len(bindings) > 0 {
		bind = bindings[0]
	}
	v.app = chatapp.New(bind, featureshell.Get().Redraw,
		func(s chatapp.Session) (uint64, error) {
			return m.StartSession(s.Key, voice.Get().Turn().Busy() || voice.Get().Turn().Pending())
		}, m.StopOwned, m.Busy)
	if len(bindings) == 0 {
		v.app.CreationJournal(layout.StateDir + "/openclaw-pending-creation.json")
	}
	v.watchTalk(m.AppTalkState)
	return v
}
func (v *clawAppView) watchTalk(observe func() chatapp.LiveTalk) {
	m := clawtalk.Get()
	v.app.SessionTalk(
		observe,
		func(ctx context.Context, s chatapp.Session, live chatapp.LiveTalk) (string, error) {
			return m.ActivateAppTalk(
				ctx,
				s,
				live,
				voice.Get().Turn().Busy() || voice.Get().Turn().Pending(),
			)
		},
	)
}
func extendClawApp(look *widgets.UI, o *screens.Options, _ func() *screens.App) {
	v := newClawAppView(look)

	apps.Get().
		Add(sharedapps.App{ID: "openclaw", Name: func() string { return "OpenClaw" }, Icon: "mdi:chat", Open: func() { v.app.Open(); featureshell.Get().Push(v) }})
	drawer.Get().
		Add(shareddrawer.Entry{Order: 32, Icon: "mdi:chat", Name: func() string { return "OpenClaw" }, Open: func() { v.app.Open(); featureshell.Get().Push(v) }})
	o.Views = append(o.Views, func(view sharedshell.View) *screens.Screen {
		if view != v {
			return nil
		}
		return &screens.Screen{View: v, Fixed: true, Build: v.build}
	})
}

var appWords = map[string][2]string{
	"created_options_unverified": {
		"Session created, but the selected model/effort was not confirmed. Check its current settings before sending more.",
		"Sitzung erstellt, gewähltes Modell/Stufe aber nicht bestätigt. Vor weiteren Nachrichten aktuelle Einstellungen prüfen.",
	},
	"create_state_failed": {
		"Pending creation could not be stored/read. Creation is blocked; check device storage before retrying.",
		"Offene Erstellung konnte nicht gespeichert/gelesen werden. Erstellung gesperrt; Gerätespeicher prüfen.",
	},
	"new_session":     {"New session", "Neue Sitzung"},
	"initial_message": {"Initial message (optional)", "Erste Nachricht (optional)"},
	"effort":          {"Thinking effort", "Thinking-Stufe"},
	"effort_unavailable": {
		"No explicit effort choices advertised; using the agent/model default.",
		"Keine expliziten Stufen gemeldet; Agent-/Modell-Standard wird verwendet.",
	},
	"model_unavailable": {"Unavailable", "Nicht verfügbar"},
	"create_empty":      {"Create empty session", "Leere Sitzung erstellen"},
	"create_start":      {"Create and send", "Erstellen und senden"},
	"create_retry":      {"Retry same request", "Dieselbe Anfrage erneut prüfen"},
	"create_options_failed": {
		"Creation options unavailable. Check permissions/agent availability and Refresh.",
		"Erstellungsoptionen fehlen. Berechtigung/Agent prüfen und aktualisieren.",
	},
	"create_invalid": {
		"Invalid or unavailable model/effort, or message too long. Review the form.",
		"Modell/Stufe ungültig oder nicht verfügbar, oder Nachricht zu lang. Formular prüfen.",
	},
	"creating": {"Creating…", "Wird erstellt…"},
	"create_uncertain": {
		"Creation not confirmed. Retry uses the same request, never a new session. Check connection and permissions. Fields stay locked until confirmed.",
		"Erstellung nicht bestätigt. Wiederholung nutzt dieselbe Anfrage, nie eine neue Sitzung. Verbindung/Berechtigungen prüfen. Felder bleiben bis zur Bestätigung gesperrt.",
	},
	"created": {"Session created", "Sitzung erstellt"},
	"created_check_message": {
		"Session confirmed. Initial run not confirmed; check its history before sending again.",
		"Sitzung bestätigt. Erster Lauf unbestätigt; vor erneutem Senden Verlauf prüfen.",
	},
	"back":  {"Back", "Zurück"},
	"tools": {"Tools", "Werkzeuge"},
	"tool_input": {
		"Call",
		"Aufruf",
	},
	"tool_output": {"Result / latest output", "Ergebnis / letzte Ausgabe"},
	"tool_unavailable": {
		"Details unavailable or withheld.",
		"Details nicht verfügbar oder ausgeblendet.",
	},
	"tool_running":   {"Running", "Läuft"},
	"tool_completed": {"Completed", "Abgeschlossen"},
	"tool_failed":    {"Failed", "Fehlgeschlagen"},
	"tool_blocked":   {"Blocked", "Blockiert"},
	"tool_skipped": {
		"Skipped",
		"Übersprungen",
	},
	"tool_unknown": {"Outcome unknown", "Ausgang unbekannt"},

	"talk_changed": {
		"Talk changed while the action was pending. Check its current target and try again.",
		"Talk wurde während der Aktion geändert. Aktuelles Ziel prüfen und erneut versuchen.",
	},
	"talk_not_ready": {
		"Talk is connecting or recovering. Wait before switching sessions.",
		"Talk verbindet sich oder wird wiederhergestellt. Vor dem Wechsel warten.",
	},
	"talk_transfer": {"Talk here", "Hier sprechen"},
	"talk_current":  {"Talk active", "Talk aktiv"},
	"talk_pending":  {"Connecting…", "Verbinden…"},
	"talk_transfer_accepted": {
		"Transfer accepted; waiting for confirmation and reconnect.",
		"Wechsel angenommen; Bestätigung und Verbindung werden abgewartet.",
	},
	"talk_transferred": {
		"Talk moved to the selected session.",
		"Talk in die ausgewählte Sitzung gewechselt.",
	},
	"talk_recovered": {
		"Transfer failed; Talk restored in the previous session.",
		"Wechsel fehlgeschlagen; Talk in der bisherigen Sitzung wiederhergestellt.",
	},
	"talk_transfer_failed": {
		"Talk transfer did not complete. Check the current target before retrying.",
		"Talk-Wechsel nicht abgeschlossen. Vor erneutem Versuch aktuelles Ziel prüfen.",
	},
	"avatar": {"Avatar", "Avatar"},
	"read_failed": {
		"Read status could not be saved.",
		"Lesestatus konnte nicht gespeichert werden.",
	},
	"activity": {
		"Assistant is working…",
		"Assistent arbeitet…",
	},
	"sessions":  {"Sessions", "Sitzungen"},
	"home":      {"Home", "Startseite"},
	"send":      {"Send", "Senden"},
	"talk":      {"Talk", "Sprechen"},
	"stop":      {"Stop Talk", "Talk beenden"},
	"stopping":  {"Stopping…", "Wird beendet…"},
	"model":     {"Model", "Modell"},
	"refresh":   {"Refresh", "Aktualisieren"},
	"older":     {"Older messages", "Ältere Nachrichten"},
	"tail":      {"Latest messages", "Neueste Nachrichten"},
	"empty":     {"No sessions", "Keine Sitzungen"},
	"choose":    {"Choose a session on the left", "Links eine Sitzung auswählen"},
	"compose":   {"Message to selected session", "Nachricht an ausgewählte Sitzung"},
	"ungrouped": {"Ungrouped", "Ohne Gruppe"},
	"loading":   {"Loading…", "Wird geladen…"},
	"disconnected": {
		"Disconnected. Check the existing connection settings.",
		"Getrennt. Bestehende Verbindungseinstellungen prüfen.",
	},
	"unavailable": {
		"Unavailable or missing operator permissions. Refresh to retry.",
		"Nicht verfügbar oder Operator-Berechtigung fehlt. Zum Wiederholen aktualisieren.",
	},
	"session_changed": {
		"Session changed or removed. Select it again before continuing.",
		"Sitzung geändert oder entfernt. Vor dem Fortsetzen erneut auswählen.",
	},
	"stop_first": {
		"Wait for the current action before switching sessions.",
		"Vor dem Sitzungswechsel die laufende Aktion abwarten.",
	},
	"history_failed": {
		"History unavailable. Refresh to retry.",
		"Verlauf nicht verfügbar. Zum Wiederholen aktualisieren.",
	},
	"action_failed": {
		"Action unavailable or rejected; no automatic retry.",
		"Aktion nicht verfügbar oder abgelehnt; keine automatische Wiederholung.",
	},
	"sending": {"Sending…", "Wird gesendet…"},
	"sent":    {"Message accepted", "Nachricht angenommen"},
	"delivery_uncertain": {
		"Delivery not confirmed. Check history. Send again retries the same message ID.",
		"Zustellung unbestätigt. Verlauf prüfen. Erneutes Senden verwendet dieselbe Nachrichten-ID.",
	},
	"model_changed": {"Model changed", "Modell geändert"},
	"talk_ended": {
		"Talk ended. Check Talk settings/diagnostics if unexpected.",
		"Talk beendet. Bei unerwartetem Ende Talk-Einstellungen/Diagnose prüfen.",
	},
	"talk_active": {"Talk is running in this session.", "Talk läuft in dieser Sitzung."},
	"talk_failed": {
		"Talk unavailable. Check Talk permissions/settings.",
		"Talk nicht verfügbar. Talk-Berechtigung/Einstellungen prüfen.",
	},
	"default":   {"Agent default", "Agent-Standard"},
	"user":      {"You", "Du"},
	"assistant": {"Assistant", "Assistent"},
}

func appText(key string) string {
	if w, ok := appWords[key]; ok {
		if say.Chosen() == "de" {
			return w[1]
		}
		return w[0]
	}
	return key
}
func (v *clawAppView) button(id, label string, disabled bool, do func()) gogui.View {
	// A single muted teal ties the app's actions together.
	color := gogui.Hex(0x2D4546)
	style := appSmallStyle(v)
	style.Color = gogui.Hex(0xE0E3E6)
	icon := ""
	switch id {
	case "claw-send":
		icon = gogui.IconPaperPlane
	case "claw-talk":
		icon = gogui.IconPhone
		switch label {
		case appText("talk_transfer"):
			icon = gogui.IconArrowRight
		case appText("talk_current"):
			icon = gogui.IconCheck
		case appText("talk_pending"):
			icon = gogui.IconClock
		}
	case "claw-avatar":
		icon = gogui.IconUser
	case "claw-stop":
		icon = gogui.IconPhone
		color = gogui.Hex(0x74343D)
	}
	cfg := gogui.ButtonCfg{
		ID:        id,
		A11YCfg:   gogui.A11YCfg{A11YLabel: label},
		Variant:   gogui.ButtonGhost,
		Color:     color,
		Content:   []gogui.View{gogui.Text(gogui.TextCfg{Text: label, TextStyle: style})},
		MinHeight: 44,
		Height:    44,
		Padding:   gogui.PaddingSmall,
		Disabled:  disabled,
		OnClick:   func(e gogui.EventCtx) { do(); e.Window.InvalidateLayout() },
	}
	if icon != "" {
		style = gogui.CurrentTheme().TextStyleIconLarge
		style.Size = 32
		style.Color = gogui.Hex(0xEEF3F4)
		cfg.Content = []gogui.View{gogui.Text(gogui.TextCfg{Text: icon, TextStyle: style})}
		cfg.Width, cfg.Height, cfg.MinWidth, cfg.MinHeight = 72, 72, 72, 72
		cfg.Sizing, cfg.Padding = gogui.FixedFixed, gogui.NoPadding
		cfg.HAlign, cfg.VAlign = gogui.Some(gogui.HAlignCenter), gogui.Some(gogui.VAlignMiddle)
	}
	return gogui.Button(cfg)
}
func (v *clawAppView) text(text string) gogui.View {
	return gogui.Text(gogui.TextCfg{Text: text, Mode: gogui.TextModeWrap})
}
func (v *clawAppView) build(w *gogui.Window) gogui.View {
	s := v.app.Snapshot()
	toolSession := s.Selected.Key + "\x00" + s.Selected.SessionID
	if v.toolSession != toolSession {
		v.toolOpen = nil
		v.toolSession = toolSession
	}
	_, vh := w.WindowSize()
	height := float32(vh)
	if v.look.Editor.Typing(w) && v.look.Editor.Top > 0 {
		height = v.look.Editor.Top
	}
	if s.CreationGuard {
		return gogui.Column(
			gogui.ContainerCfg{
				ID:      "claw-create-receipt",
				Sizing:  gogui.FillFixed,
				Height:  height,
				Padding: gogui.PaddingSmall,
				Content: []gogui.View{v.text(appText("created"))},
			},
		)
	}
	resized := v.historyHeight != height
	v.historyHeight = height
	locked := s.Busy || s.Live.Active || s.Live.Pending
	selectionLocked := s.Busy || s.Live.Pending
	controls := []gogui.View{
		v.button("claw-sessions", appText("sessions"), false, func() { v.sidebar = !v.sidebar }),
		v.button("claw-refresh", appText("refresh"), s.Busy, v.app.Refresh),
	}
	if v.returnAvatar == nil {
		controls = append([]gogui.View{v.navigationButton()}, controls...)
	}
	talkLabel := appText(s.TalkAction)
	talkButton := v.button(
		"claw-talk",
		talkLabel,
		s.Live.Pending || s.Busy || !s.Connected || s.Selected.Key == "",
		func() { v.app.Talk(s.Generation) },
	)
	footerActions := []gogui.View{}
	if s.Live.Active || s.Live.Pending {
		if v.returnAvatar == nil {
			footerActions = append(
				footerActions,
				v.button(
					"claw-avatar",
					appText("avatar"),
					false,
					func() { clawtalk.Get().ShowAppAvatar(s.TalkGeneration) },
				),
			)
		}
		footerActions = append(
			footerActions,
			v.button(
				"claw-stop",
				appText("stop"),
				false,
				func() { clawtalk.Get().StopOwned(s.TalkGeneration) },
			),
		)
	}

	if v.returnAvatar == nil {
		controls = append(
			controls,
			v.button(
				"claw-new-session",
				appText("new_session"),
				s.Busy || s.Live.Pending,
				v.app.NewSession,
			),
		)
	}
	if s.Creation.Open {
		return v.creationView(w, s, height, controls)
	}
	title := s.Selected.Title()
	if title == "" {
		title = appText("choose")
	}
	if s.Selected.Model != "" {
		title += " · " + s.Selected.Model
	}
	main := []gogui.View{
		gogui.Text(
			gogui.TextCfg{
				ID:        "claw-title",
				Sizing:    gogui.FillFit,
				Clip:      true,
				Text:      title,
				TextStyle: appSmallStyle(v),
				Mode:      gogui.TextModeSingleLine,
			},
		),
	}

	if s.Live.Active && s.Live.Session.Key != "" {
		main = append(main, v.text("Talk: "+s.Live.Session.Title()))
	}
	if s.Live.Active || s.Talk {
		// Read-only, including while browsing a different session. Do not use
		// the legacy muted-state translation which claims the call has ended.
		main = append(
			main,
			gogui.Text(
				gogui.TextCfg{
					ID:   "claw-talk-state",
					Text: appTalkStateLabel(clawtalk.Get().Status().State),
					Mode: gogui.TextModeWrap,
				},
			),
		)
	}
	if s.Active {
		main = append(main, v.text(appText("activity")))
	}
	if s.Loading {
		main = append(main, v.text(appText("loading")))
	}
	if s.Notice != "" {
		main = append(main, v.text(appText(s.Notice)))
	}
	messages := []gogui.View{}
	var captions []talk.Caption
	if s.Talk {
		captions = clawtalk.Get().CaptionsFor(s.TalkGeneration)
	}
	entries := v.messageEntries(s, captions)
	size := 0
	inspectTools := false
	loc, err := tz.Location(timesync.Get().Zone())
	if err != nil || loc == nil {
		loc = time.UTC
	}
	for i, m := range entries {
		if len(m.tools) > 0 {
			inspectTools = inspectTools || v.toolOpen[toolViewID("group:"+m.tools[0].Key)]
			for _, tool := range m.tools {
				size += len(tool.Input) + len(tool.Output) + len(tool.Status)
			}
			messages = append(messages, v.toolGroup(m.tools))
			continue
		}
		size += len(m.text)
		messages = append(
			messages,
			v.message(
				w,
				fmt.Sprintf("claw-message-%d", i),
				m.role,
				m.text,
				appMessageLabel(m.role, m.timestamp, loc),
				m.live,
			),
		)
	}

	historyID := fmt.Sprintf("claw-history-%d", s.Generation)
	changed := v.historyGeneration != s.Generation
	tail := changed ||
		(v.followTail && !inspectTools && (resized || v.historyCount != len(entries) || v.historySize != size))
	v.historyGeneration = s.Generation
	v.historyCount = len(entries)
	v.historySize = size
	main = append(
		main,
		gogui.Column(
			gogui.ContainerCfg{
				ID:         historyID,
				Sizing:     gogui.FillFill,
				Padding:    gogui.PaddingSmall,
				Spacing:    gogui.SpacingSmall,
				Scrollable: true,
				DragScroll: true,
				ScrollMode: gogui.ScrollVerticalOnly,
				Content:    messages,
				AmendLayout: func(e gogui.EventCtx) {
					if !tail && v.followTail && s.HistoryReady {
						e.Window.QueueCommand(
							func(*gogui.Window) { v.app.ReadVisible(s.Generation, s.Selected) },
						)
					}
					if tail {
						e.Window.QueueCommand(func(w *gogui.Window) {
							for _, id := range w.ResolveID(historyID) {
								w.ScrollVerticalTo(id, -1e9)
							}
							v.followTail = true
							if s.HistoryReady {
								v.app.ReadVisible(s.Generation, s.Selected)
							}
						})
					}
				},
				OnScroll: func(e gogui.EventCtx) {
					ids := e.Window.ResolveID(historyID)
					if len(ids) != 1 {
						return
					}
					id := ids[0]
					offset := e.Window.ScrollVerticalOffset(id)
					v.followTail = !inspectTools && e.Window.ScrollVerticalPct(id) >= 0.98
					if v.followTail && s.HistoryReady {
						v.app.ReadVisible(s.Generation, s.Selected)
					}
					if offset >= 0 && s.Older != "" && !locked && !s.Loading {
						v.app.Older()
					}
				},
			},
		),
	)
	if v.returnAvatar == nil {
		composerStyle := appSmallStyle(v)
		composerStyle.Size = 22
		placeholderStyle := composerStyle
		placeholderStyle.Color = gogui.Hex(0xAAB4B6)
		input := v.look.Input(
			gogui.InputCfg{
				TextStyle:        composerStyle,
				PlaceholderStyle: placeholderStyle,
				ID:               fmt.Sprintf("claw-compose-%d", s.Generation),
				Text:             s.Draft,
				Placeholder:      appText("compose"),
				Sizing:           gogui.FillFit,
				Height:           72,
				MinHeight:        72,
				MaxHeight:        72,
				Padding:          gogui.NewPadding(16, 20, 16, 20),
				Disabled:         locked || !s.Connected || s.Selected.Key == "",
				OnTextChanged:    func(text string, e gogui.EventCtx) { v.app.Draft(text, s.Generation); e.Window.InvalidateLayout() },
			},
			func() {},
		)
		sendButton := v.button(
			"claw-send",
			appText("send"),
			locked || !s.Connected || s.Selected.Key == "" || s.Draft == "",
			func() { v.app.Send(s.Generation) },
		)
		composerContent := []gogui.View{input, sendButton, talkButton}
		vw, _ := w.WindowSize()
		if v.sidebar && vw < 900 {
			main = append(main, input)
			composerContent = []gogui.View{sendButton, talkButton}
		}
		composerContent = append(composerContent, footerActions...)
		main = append(
			main,
			gogui.Row(
				gogui.ContainerCfg{
					ID:      "claw-composer",
					Sizing:  gogui.FillFit,
					VAlign:  gogui.VAlignMiddle,
					Padding: gogui.NoPadding,
					Spacing: gogui.SpacingSmall,
					Content: composerContent,
				},
			),
		)

	}

	body := []gogui.View{}
	if v.sidebar {
		groups := append([]string(nil), s.Groups...)
		groups = append(groups, "")
		known := map[string]bool{}
		for _, g := range groups {
			known[g] = true
		}
		for _, session := range s.Sessions {
			if !known[session.Category] {
				groups = append(groups, session.Category)
				known[session.Category] = true
			}
		}
		side := []gogui.View{}
		if len(s.Sessions) == 0 {
			side = append(side, v.text(appText("empty")))
		}
		for gi, group := range groups {
			groupRows := []chatapp.Session{}
			for _, session := range s.Sessions {
				if session.Category == group {
					groupRows = append(groupRows, session)
				}
			}
			if len(groupRows) == 0 {
				continue
			}
			name := group
			if name == "" {
				name = appText("ungrouped")
			}
			arrow := "▾ "
			if v.folded[group] {
				arrow = "▸ "
			}
			side = append(
				side,
				v.listButton(
					w,
					fmt.Sprintf("claw-group-%d", gi),
					arrow+name,
					false,
					func() { v.folded[group] = !v.folded[group] },
				),
			)
			if !v.folded[group] {
				for si, session := range groupRows {
					key := session.Key
					label := session.Title()
					if s.Selected.Key == key {
						label = "● " + label
					}
					side = append(
						side,
						v.listButton(
							w,
							fmt.Sprintf("claw-session-%d-%d", gi, si),
							label,
							selectionLocked,
							func() { v.app.Select(key) },
							appSessionColor(
								session,
								s.Selected.Key == key && s.Active,
								widgets.Color(v.look.Palette().Text),
							),
						),
					)
				}
			}
		}
		width := float32(280)
		vw, _ := w.WindowSize()
		if vw < 900 {
			width = 220
		}
		body = append(
			body,
			gogui.Column(
				gogui.ContainerCfg{
					ID:         "claw-sidebar",
					Sizing:     gogui.FixedFill,
					Width:      width,
					Scrollable: true,
					DragScroll: true,
					ScrollMode: gogui.ScrollVerticalOnly,
					Padding:    gogui.NoPadding,
					Spacing:    gogui.NoSpacing,
					Content:    side,
				},
			),
		)
	}
	body = append(
		body,
		gogui.Column(
			gogui.ContainerCfg{
				Sizing:  gogui.FillFill,
				Padding: gogui.NoPadding,
				Spacing: gogui.SpacingSmall,
				Content: main,
			},
		),
	)
	content := []gogui.View{
		gogui.Wrap(
			gogui.ContainerCfg{
				ID:      "claw-toolbar",
				Sizing:  gogui.FillFit,
				Padding: gogui.NoPadding,
				Spacing: gogui.SpacingSmall,
				Content: controls,
			},
		),
		gogui.Row(
			gogui.ContainerCfg{
				Sizing:  gogui.FillFill,
				Padding: gogui.NoPadding,
				Spacing: gogui.SpacingSmall,
				Content: body,
			},
		),
	}
	if v.returnAvatar != nil {
		// Span the whole display, not only the conversation column: the return
		// target stays bottom-center even when the session sidebar is toggled.
		content = append(content, gogui.Row(gogui.ContainerCfg{
			ID: "claw-talk-footer", Sizing: gogui.FillFit, Padding: gogui.NoPadding,
			VAlign: gogui.VAlignMiddle, Content: []gogui.View{
				gogui.Row(
					gogui.ContainerCfg{
						Sizing:  gogui.FillFit,
						Padding: gogui.NoPadding,
						Content: footerActions,
					},
				),
				v.navigationButton(),
				gogui.Column(
					gogui.ContainerCfg{
						Sizing:  gogui.FillFit,
						HAlign:  gogui.HAlignEnd,
						Padding: gogui.NoPadding,
						Content: []gogui.View{talkButton},
					},
				),
			},
		}))
	}
	return gogui.Column(
		gogui.ContainerCfg{ID: "claw-app", Height: height, AmendLayout: func(e gogui.EventCtx) {
			if v.look.Editor.Typing(e.Window) && v.look.Editor.Top > 0 &&
				height > v.look.Editor.Top {
				e.Window.QueueCommand(func(w *gogui.Window) { w.InvalidateLayout() })
			}
		}, Padding: gogui.PaddingSmall, Sizing: gogui.FillFixed, Spacing: gogui.SpacingSmall, Content: content},
	)
}

// The embedded device theme predates go-gui's document-role ladder. Do not
// inherit zero-sized role fonts from it: materialize the complete public grid.
func appMarkdownStyle(ink ...gogui.Color) gogui.MarkdownStyle {
	style := gogui.DefaultMarkdownStyle()
	base := gogui.CurrentTheme().Cfg.TextStyleDef
	base.Color = gogui.White
	if len(ink) > 0 {
		base.Color = ink[0]
	}
	if base.Size < 18 {
		base.Size = 18
	}
	style.Text = base
	style.Bold = base.Bold()
	style.Italic = base.Italic()
	style.BoldItalic = base.Bold().Italic()
	style.H1 = base.Bold()
	style.H1.Size = base.Size * 1.5
	style.H2 = base.Bold()
	style.H2.Size = base.Size * 1.3
	style.H3 = base.Bold()
	style.H3.Size = base.Size * 1.15
	style.H4 = base.Bold()
	style.H5 = base.Bold()
	style.H6 = base.Bold()
	style.Code = base
	return style
}

// The native renderer supplies LayoutText, but not LayoutRichText. Lower
// Markdown blocks to supported Text views instead of invisible RTF layouts.
func (v *clawAppView) markdown(w *gogui.Window, id, text string) gogui.View {
	style := appMarkdownStyle(gogui.White)
	// Use the cached Markdown parser, but return only our native block views.
	// The stock document widget always adds a clipboard toolbar and reserves
	// room for it; neither belongs on this touch-only chat surface.
	return gogui.ViewFunc(func(w *gogui.Window) gogui.View {
		blocks := []gogui.View{}
		w.Markdown(gogui.MarkdownCfg{ID: id, Source: text, Style: style, DisableExternalAPIs: true,
			RenderBlock: func(_ *gogui.Window, el gogui.MarkdownElement) (gogui.View, bool) {
				blocks = append(blocks, v.markdownBlock(el, style))
				return nil, true
			},
		}).GenerateLayout(w)
		return gogui.Column(
			gogui.ContainerCfg{
				ID:      id + "-native",
				Sizing:  gogui.FillFit,
				Padding: gogui.NoPadding,
				Spacing: gogui.SpacingSmall,
				Content: blocks,
			},
		)
	})
}

func (v *clawAppView) markdownBlock(
	el gogui.MarkdownElement,
	style gogui.MarkdownStyle,
) gogui.View {
	if el.Kind == gogui.MarkdownKindHeading {
		st := style.H4
		switch el.HeaderLevel {
		case 1:
			st = style.H1
		case 2:
			st = style.H2
		case 3:
			st = style.H3
		}
		return gogui.Text(
			gogui.TextCfg{Text: el.PlainText, TextStyle: st, Mode: gogui.TextModeWrap},
		)
	}
	if el.Kind == gogui.MarkdownKindImage {
		return v.text(el.ImageAlt)
	}
	if el.Kind == gogui.MarkdownKindMath {
		return v.text(el.MathLatex)
	}
	if el.Kind == gogui.MarkdownKindHR {
		return v.text("────────────────")
	}
	if el.Kind == gogui.MarkdownKindCode {
		st := style.Code
		st.Color = gogui.White
		return gogui.Column(
			gogui.ContainerCfg{
				Sizing:  gogui.FillFit,
				Padding: gogui.PaddingMedium,
				Color:   gogui.Hex(0x30343A),
				Content: []gogui.View{
					gogui.Text(
						gogui.TextCfg{Text: el.PlainText, TextStyle: st, Mode: gogui.TextModeWrap},
					),
				},
			},
		)
	}
	if el.Kind == gogui.MarkdownKindTable && el.TableData != nil {
		rows := [][]gogui.RichText{el.TableData.Headers}
		rows = append(rows, el.TableData.Rows...)
		body := []gogui.View{}
		for ri, row := range rows {
			cells := []gogui.View{}
			for _, cell := range row {
				text := ""
				for _, run := range cell.Runs {
					text += run.Text
				}
				st := style.Text
				if ri == 0 {
					st = st.Bold()
				}
				cells = append(
					cells,
					gogui.Column(
						gogui.ContainerCfg{
							Sizing:  gogui.FillFit,
							Padding: gogui.PaddingSmall,
							Content: []gogui.View{
								gogui.Text(
									gogui.TextCfg{
										Text:      text,
										TextStyle: st,
										Mode:      gogui.TextModeWrap,
									},
								),
							},
						},
					),
				)
			}
			body = append(
				body,
				gogui.Row(gogui.ContainerCfg{Sizing: gogui.FillFit, Content: cells}),
			)
		}
		return gogui.Column(gogui.ContainerCfg{Sizing: gogui.FillFit, Content: body})
	}
	spans := []gogui.View{}
	if el.ListPrefix != "" {
		spans = append(
			spans,
			gogui.Text(
				gogui.TextCfg{
					Text:      el.ListPrefix + " ",
					TextStyle: style.Text,
					Sizing:    gogui.FitFit,
				},
			),
		)
	}
	if el.IsTaskItem {
		mark := "☐ "
		if el.TaskChecked {
			mark = "☑ "
		}
		spans = append(
			spans,
			gogui.Text(gogui.TextCfg{Text: mark, TextStyle: style.Text, Sizing: gogui.FitFit}),
		)
	}
	if el.Kind == gogui.MarkdownKindBlockquote {
		spans = append(
			spans,
			gogui.Text(gogui.TextCfg{Text: "› ", TextStyle: style.Text, Sizing: gogui.FitFit}),
		)
	}
	words := 0
	for _, run := range el.Content.Runs {
		st := run.Style
		st.Color = style.Text.Color
		if st.Size < 18 {
			st.Size = 18
		}
		for _, word := range strings.Fields(run.Text) {
			words++
			if words > 300 {
				return gogui.Text(
					gogui.TextCfg{
						Text:      el.PlainText,
						TextStyle: style.Text,
						Mode:      gogui.TextModeWrap,
					},
				)
			}
			spans = append(
				spans,
				gogui.Text(gogui.TextCfg{Text: word + " ", TextStyle: st, Sizing: gogui.FitFit}),
			)
		}
	}
	if len(spans) == 0 {
		return v.text(el.PlainText)
	}
	return gogui.Wrap(
		gogui.ContainerCfg{
			Sizing:  gogui.FillFit,
			Padding: gogui.NoPadding,
			Spacing: gogui.NoSpacing,
			Content: spans,
		},
	)
}
func appSmallStyle(v *clawAppView) gogui.TextStyle {
	st := appMarkdownStyle(widgets.Color(v.look.Palette().Text)).Text
	st.Size = 18
	return st
}

func (v *clawAppView) listButton(
	w *gogui.Window,
	id, label string,
	disabled bool,
	do func(),
	ink ...gogui.Color,
) gogui.View {
	style := appSmallStyle(v)
	if len(ink) > 0 {
		style.Color = ink[0]
	}
	style.Align = gogui.TextAlignLeft
	align := gogui.HAlignStart
	padding := gogui.NewPadding(4, 8, 4, 16)
	if strings.HasPrefix(id, "claw-group-") {
		style = style.Bold()
		padding = gogui.NewPadding(4, 8, 4, 4)
	}
	width := float32(280)
	vw, _ := w.WindowSize()
	if vw < 900 {
		width = 220
	}
	// Reserve the row padding and scroll gutter before measuring the label.
	label = appEllipsize(
		label,
		width-padding.Width()-16,
		func(text string) float32 { return w.TextWidth(text, style) },
	)
	return gogui.Button(
		gogui.ButtonCfg{
			ID:      id,
			Variant: gogui.ButtonGhost,
			HAlign:  gogui.Some(align),
			Sizing:  gogui.FillFit,
			Content: []gogui.View{
				gogui.Text(
					gogui.TextCfg{
						Sizing:    gogui.FillFit,
						Text:      label,
						TextStyle: style,
						Mode:      gogui.TextModeSingleLine,
						Clip:      true,
					},
				),
			},
			MinHeight: 40,
			Height:    40,
			Padding:   padding,
			Disabled:  disabled,
			OnClick:   func(e gogui.EventCtx) { do(); e.Window.InvalidateLayout() },
		},
	)
}

// appEllipsize fits labels using the active renderer's font metrics, not a
// character-count estimate. Rune slicing keeps UTF-8 titles intact.
func appEllipsize(text string, width float32, measure func(string) float32) string {
	text = strings.Join(strings.Fields(text), " ")
	if measure(text) <= width {
		return text
	}
	const suffix = "..."
	if measure(suffix) > width {
		return ""
	}
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if measure(string(runes[:mid])+suffix) <= width {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	return strings.TrimRight(string(runes[:lo]), " ") + suffix
}

func (v *clawAppView) message(
	w *gogui.Window,
	id, role, text, heading string,
	live bool,
) gogui.View {
	user := role == "user"
	color := appMessageColor(role, live)
	align := gogui.HAlignStart
	if user {
		align = gogui.HAlignEnd
	}
	label := appSmallStyle(v)
	label.Color = gogui.Hex(0xCBD5E1)
	var content gogui.View = v.markdown(w, id+"-md", text)
	if user {
		st := appMarkdownStyle(gogui.White).Text
		st.Align = gogui.TextAlignRight
		content = gogui.Text(gogui.TextCfg{Text: text, TextStyle: st, Mode: gogui.TextModeWrap})
		label.Align = gogui.TextAlignRight
	}
	bubble := gogui.Column(
		gogui.ContainerCfg{
			ID:      id,
			Sizing:  gogui.FillFit,
			Padding: gogui.NewPadding(12, 16, 12, 16),
			Spacing: gogui.SpacingSmall,
			Color:   color,
			Content: []gogui.View{
				gogui.Text(gogui.TextCfg{Sizing: gogui.FillFit, Text: heading, TextStyle: label}),
				content,
			},
		},
	)
	spacer := gogui.Column(
		gogui.ContainerCfg{Sizing: gogui.FixedFit, Width: 40, Padding: gogui.NoPadding},
	)
	children := []gogui.View{bubble, spacer}
	if user {
		children = []gogui.View{spacer, bubble}
	}
	return gogui.Row(
		gogui.ContainerCfg{
			ID:      id + "-row",
			Sizing:  gogui.FillFit,
			HAlign:  align,
			Padding: gogui.NoPadding,
			Content: children,
		},
	)
}

// Keep authoritative history in transcript order. Live Talk captions belong
// AFTER that history, never before it; server timestamps may be absent/imported.
type appMessageEntry struct {
	role, text string
	timestamp  time.Time
	live       bool
	tools      []*chatapp.Tool
}

// Only authorized history replacements invalidate the expensive JSON/redaction
// projection. Touch, scrolling and repainting reuse it, including collapsed tools.
// Captions are volatile and deliberately appended outside the history cache.
func (v *clawAppView) messageEntries(s chatapp.State, captions []talk.Caption) []appMessageEntry {
	if !v.entryCacheValid || v.entryGeneration != s.Generation ||
		v.entryRevision != s.HistoryRevision {
		v.entryCache = make([]appMessageEntry, 0, len(s.Conversation))
		for _, row := range s.Conversation {
			v.entryCache = append(
				v.entryCache,
				appMessageEntry{
					role:      row.Role,
					text:      row.Text,
					timestamp: row.Timestamp,
					tools:     row.Tools,
				},
			)
		}
		v.entryGeneration, v.entryRevision = s.Generation, s.HistoryRevision
		v.entryCacheValid = true
	}
	if len(captions) == 0 {
		return v.entryCache
	}
	out := make([]appMessageEntry, len(v.entryCache), len(v.entryCache)+len(captions))
	copy(out, v.entryCache)
	return appendAppCaptions(out, captions)
}

func appMessageEntries(
	history []chatapp.Message,
	captions []talk.Caption,
	inFlight ...json.RawMessage,
) []appMessageEntry {
	var live json.RawMessage
	if len(inFlight) > 0 {
		live = inFlight[0]
	}
	out := []appMessageEntry{}
	for _, row := range chatapp.Conversation(history, live) {
		out = append(
			out,
			appMessageEntry{
				role:      row.Role,
				text:      row.Text,
				timestamp: row.Timestamp,
				tools:     row.Tools,
			},
		)
	}
	return appendAppCaptions(out, captions)
}

func appendAppCaptions(out []appMessageEntry, captions []talk.Caption) []appMessageEntry {
	for _, c := range captions {
		if (c.Role == "user" || c.Role == "assistant") && c.Text != "" {
			out = append(
				out,
				appMessageEntry{role: c.Role, text: c.Text, timestamp: c.Timestamp, live: true},
			)
		}
	}
	return out
}

func appMessageLabel(role string, t time.Time, loc *time.Location) string {
	label := appText(role)
	if t.IsZero() {
		return label
	}
	return label + " · " + t.In(loc).Format("02.01.2006 15:04")
}

// Working takes priority over unread; when work ends the unread color remains
// until the Gateway acknowledges that the newest loaded history was viewed.
func appSessionColor(s chatapp.Session, active bool, normal gogui.Color) gogui.Color {
	if s.HasActiveRun || active {
		return gogui.Hex(0xE6B46A)
	}
	if s.Unread {
		return gogui.Hex(0x6ED4CB)
	}
	return normal
}

// Provenance, not role or matching text, distinguishes volatile Talk captions
// from durable history. Saved voice transcripts use the normal history palette.
func appMessageColor(role string, live bool) gogui.Color {
	if live {
		if role == "user" {
			return gogui.Hex(0x283B4B)
		}
		return gogui.Hex(0x203A3D)
	}
	if role == "user" {
		return gogui.Hex(0x2B3033)
	}
	return gogui.Hex(0x232526)
}

func (v *clawAppView) navigationButton() gogui.View {
	if v.returnAvatar != nil {
		return talkModeButton(
			"claw-avatar",
			gogui.IconUser,
			avatar.Text(say.Chosen(), "switch_fullscreen"),
			false,
			v.returnAvatar,
		)
	}
	return v.button(
		"claw-home",
		appText("home"),
		false,
		func() { v.app.Close(); featureshell.Get().Close() },
	)
}

// Group and item disclosure state are independent and stable across history
// refreshes. Hash keys keep provider IDs out of native accessibility identifiers.
func toolViewID(
	key string,
) string {
	return fmt.Sprintf("claw-tool-%x", sha256.Sum256([]byte(key)))
}
func (v *clawAppView) toolDisclosure(id, title string) gogui.View {
	if v.toolOpen == nil {
		v.toolOpen = map[string]bool{}
	}
	prefix := "▸ "
	if v.toolOpen[id] {
		prefix = "▾ "
	}
	style := appSmallStyle(v)
	style.Size = 20
	return gogui.Button(gogui.ButtonCfg{
		ID:        id,
		A11YCfg:   gogui.A11YCfg{A11YLabel: prefix + title},
		Sizing:    gogui.FillFit,
		MinHeight: 48,
		Padding:   gogui.PaddingSmall,
		Variant:   gogui.ButtonGhost,
		Content: []gogui.View{
			gogui.Text(
				gogui.TextCfg{
					Text:      prefix + title,
					TextStyle: style,
					Mode:      gogui.TextModeWrap,
					Sizing:    gogui.FillFit,
				},
			),
		},
		OnClick: func(e gogui.EventCtx) {
			v.toolOpen[id] = !v.toolOpen[id]
			v.followTail = false
			e.Window.InvalidateLayout()
		},
	})
}
func (v *clawAppView) toolGroup(tools []*chatapp.Tool) gogui.View {
	groupID := toolViewID("group:" + tools[0].Key)
	label := fmt.Sprintf("%s · %d", appText("tools"), len(tools))
	counts := map[string]int{}
	for _, tool := range tools {
		counts[tool.Status]++
	}
	for _, status := range []string{"running", "failed", "blocked", "skipped", "unknown"} {
		if counts[status] > 0 {
			label += fmt.Sprintf(" · %d %s", counts[status], appText("tool_"+status))
			break
		}
	}
	children := []gogui.View{v.toolDisclosure(groupID, label)}
	if v.toolOpen[groupID] {
		for _, tool := range tools {
			id := toolViewID("entry:" + tool.Key)
			title := tool.Title + " · " + appText("tool_"+tool.Status)
			children = append(children, v.toolDisclosure(id, title))
			if !v.toolOpen[id] {
				continue
			}
			details := []gogui.View{}
			if tool.Summary != "" {
				details = append(details, v.toolDetailText(tool.Summary))
			}
			input, output := tool.Input, tool.Output
			if input == "" {
				input = appText("tool_unavailable")
			}
			if output == "" {
				output = appText("tool_unavailable")
			}
			details = append(
				details,
				v.toolDetailText(appText("tool_input")+"\n"+input),
				v.toolDetailText(appText("tool_output")+"\n"+output),
			)
			// Bounded inner viewport keeps a long result from displacing the composer,
			// session navigation or sibling tools; native drag/wheel scroll stays local.
			children = append(
				children,
				gogui.Column(gogui.ContainerCfg{
					ID:         id + "-details",
					Sizing:     gogui.FillFit,
					MaxHeight:  200,
					Scrollable: true,
					DragScroll: true,
					ScrollMode: gogui.ScrollVerticalOnly,
					Padding: gogui.NewPadding(
						8,
						12,
						8,
						12,
					),
					Spacing: gogui.SpacingSmall,
					Content: details,
				}),
			)
		}
	}
	return gogui.Column(gogui.ContainerCfg{
		ID:      groupID + "-row",
		Sizing:  gogui.FillFit,
		Padding: gogui.PaddingSmall,
		Spacing: gogui.SpacingSmall,
		Color:   gogui.Hex(0x243033),
		Content: children,
	})
}
func (v *clawAppView) toolDetailText(body string) gogui.View {
	style := appSmallStyle(v)
	style.Size = 20
	// Plain text intentionally avoids executing embedded widgets, media or links.
	return gogui.Text(
		gogui.TextCfg{
			Text:      body,
			TextStyle: style,
			Mode:      gogui.TextModeWrap,
			Sizing:    gogui.FillFit,
		},
	)
}

// Muting cuts input, not the live conversation or its output.
func appTalkStateLabel(state talk.State) string {
	if state == talk.Muted {
		return say.T("camera.muted")
	}
	return say.T("clawtalk.state." + string(state))
}
