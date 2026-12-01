//go:build !board_biscuit

package gui

import (
	"fmt"
	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
	"strings"
)

func (v *clawAppView) creationView(w *gogui.Window, s chatapp.State, height float32, controls []gogui.View) gogui.View {
	c := s.Creation
	frozen := c.Submitted || c.Loading || c.Busy
	content := []gogui.View{v.text(appText("new_session")), v.text(appText("create_hint"))}
	if c.AgentID != "" {
		content = append(content, v.text("Agent: "+c.AgentID))
	}
	if c.Notice != "" {
		content = append(content, v.text(appText(c.Notice)))
	}
	switch v.createPicker {
	case "model":
		content = append(content, v.button("claw-create-default-model", appText("default")+" · "+c.DefaultModel, frozen, func() { v.app.CreationModel(""); v.createPicker = "" }))
		for i, m := range c.Models {
			key := m.Key()
			label := key
			if !m.Selectable() {
				label += " · " + appText("model_unavailable")
			}
			content = append(content, v.button(fmt.Sprintf("claw-create-model-%d", i), label, frozen || !m.Selectable(), func() { v.app.CreationModel(key); v.createPicker = "" }))
		}
	case "effort":
		content = append(content, v.button("claw-create-default-effort", appText("default"), frozen, func() { v.app.CreationEffort(""); v.createPicker = "" }))
		for i, l := range c.Levels() {
			id, label := l.ID, l.Label
			if label == "" {
				label = id
			}
			content = append(content, v.button(fmt.Sprintf("claw-create-effort-%d", i), label, frozen, func() { v.app.CreationEffort(id); v.createPicker = "" }))
		}
	default:
		model, effort := c.Model, c.Effort
		if model == "" {
			model = appText("default") + " · " + c.DefaultModel
		}
		if effort == "" {
			effort = appText("default")
			defaultEffort := c.DefaultEffort
			for _, m := range c.Models {
				if m.Key() == c.Model {
					defaultEffort = m.ThinkingDefault
				}
			}
			if defaultEffort != "" {
				effort += " · " + defaultEffort
			}
		}
		content = append(content,
			v.button("claw-create-model", appText("model")+": "+model, frozen || !c.Ready, func() { v.createPicker = "model" }),
			v.button("claw-create-effort", appText("effort")+": "+effort, frozen || !c.Ready || len(c.Levels()) == 0, func() { v.createPicker = "effort" }))
		if len(c.Levels()) == 0 && c.Ready {
			content = append(content, v.text(appText("effort_unavailable")))
		}
		style := appSmallStyle(v)
		style.Size = 22
		content = append(content, v.look.Input(gogui.InputCfg{
			ID: "claw-create-message", Text: c.Message, Placeholder: appText("initial_message"),
			TextStyle: style, Sizing: gogui.FillFit, Height: 72, MinHeight: 72, MaxHeight: 72,
			Disabled: frozen, OnTextChanged: func(text string, e gogui.EventCtx) { v.app.CreationDraft(text); e.Window.InvalidateLayout() },
		}, func() {}))
	}
	label := "create_empty"
	if strings.TrimSpace(c.Message) != "" {
		label = "create_start"
	}
	if c.Submitted {
		label = "create_retry"
	}
	actions := []gogui.View{}
	if v.createPicker != "" {
		actions = append(actions, v.button("claw-create-back", appText("back"), c.Busy, func() { v.createPicker = "" }))
	} else {
		actions = append(actions, v.button("claw-create-submit", appText(label), c.Busy || c.Loading || (!c.Ready && !c.Submitted) || !s.Connected, func() { v.app.CreateSession() }))
	}
	actions = append(actions, v.button("claw-create-cancel", appText("back"), c.Busy || c.Loading, func() { v.app.CancelCreation(); v.createPicker = "" }))
	if !c.Ready && !c.Submitted {
		actions = append(actions, v.button("claw-create-reload", appText("refresh"), c.Loading || c.Busy, v.app.NewSession))
	}
	return gogui.Column(gogui.ContainerCfg{ID: "claw-create-screen", Sizing: gogui.FillFixed, Height: height, Padding: gogui.PaddingSmall, Spacing: gogui.SpacingSmall, Content: []gogui.View{
		gogui.Wrap(gogui.ContainerCfg{Sizing: gogui.FillFit, Content: controls}),
		gogui.Column(gogui.ContainerCfg{ID: "claw-create-form", Sizing: gogui.FillFill, Scrollable: true, DragScroll: true, ScrollMode: gogui.ScrollVerticalOnly, Spacing: gogui.SpacingSmall, Content: content}),
		gogui.Wrap(gogui.ContainerCfg{ID: "claw-create-actions", Sizing: gogui.FillFit, Content: actions}),
	}})
}
