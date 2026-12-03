//go:build !board_biscuit

package gui

import (
	"strings"

	gogui "github.com/go-gui-org/go-gui/gui"

	"github.com/ygelfand/echolocal/internal/openclaw/chatapp"
)

func (v *clawAppView) creationView(
	w *gogui.Window,
	s chatapp.State,
	height float32,
	controls []gogui.View,
) gogui.View {
	c := s.Creation
	frozen := c.Submitted || c.Loading || c.Busy
	content := []gogui.View{}
	if c.Notice != "" {
		content = append(content, v.text(appText(c.Notice)))
	}
	modelOptions := []gogui.SelectOption{
		gogui.NewSelectOption(appText("default")+" · "+c.DefaultModel, ""),
	}
	selectable := map[string]bool{"": true}
	for _, m := range c.Models {
		if !m.Selectable() {
			modelOptions = append(
				modelOptions,
				gogui.NewSelectSubheading(m.Key()+" · "+appText("model_unavailable")),
			)
			continue
		}
		selectable[m.Key()] = true
		modelOptions = append(modelOptions, gogui.NewSelectOption(m.Key(), m.Key()))
	}
	// Preserve a frozen or removed selection visibly; never display another model.
	if !selectable[c.Model] && c.Model != "" {
		modelOptions = append(
			modelOptions,
			gogui.NewSelectOption(c.Model+" · "+appText("model_unavailable"), c.Model),
		)
	}
	defaultEffort := c.DefaultEffort
	for _, m := range c.Models {
		if m.Key() == c.Model {
			defaultEffort = m.ThinkingDefault
		}
	}
	effortDefault := appText("default")
	if defaultEffort != "" {
		effortDefault += " · " + defaultEffort
	}
	effortOptions := []gogui.SelectOption{gogui.NewSelectOption(effortDefault, "")}
	presentEffort := map[string]bool{"": true}
	for _, l := range c.Levels() {
		label := l.Label
		if label == "" {
			label = l.ID
		}
		presentEffort[l.ID] = true
		effortOptions = append(effortOptions, gogui.NewSelectOption(label, l.ID))
	}
	if !presentEffort[c.Effort] {
		effortOptions = append(
			effortOptions,
			gogui.NewSelectOption(c.Effort+" · "+appText("model_unavailable"), c.Effort),
		)
	}
	style := appSmallStyle(v)
	// Select derives option hit height from its text size; keep rows finger-sized.
	style.Size = 36
	style.Color = gogui.Hex(0xEEF3F4)
	selectCfg := func(id, label, value string, options []gogui.SelectOption, disabled bool, onSelect func(string)) gogui.View {
		return gogui.Select(gogui.SelectCfg{
			ID:               id,
			Label:            label,
			A11YCfg:          gogui.A11YCfg{A11YLabel: label},
			Options:          options,
			Selected:         []string{value},
			Sizing:           gogui.FillFit,
			MinWidth:         0,
			NoWrap:           true,
			Disabled:         disabled,
			TextStyle:        style,
			PlaceholderStyle: style,
			Padding: gogui.PadVH(
				12,
				12,
			),
			Color:             gogui.Hex(0x283C42),
			ColorSelectSubtle: gogui.Hex(0x3E706D),
			FloatZIndex:       100,
			OnSelect: func(values []string, e gogui.EventCtx) {
				if frozen || len(values) != 1 {
					return
				}
				onSelect(values[0])
				e.Window.InvalidateLayout()
			},
		})
	}
	content = append(content, gogui.Row(gogui.ContainerCfg{
		ID:      "claw-create-options",
		Sizing:  gogui.FillFit,
		Padding: gogui.NoPadding,
		Spacing: gogui.SpacingSmall,
		Content: []gogui.View{
			selectCfg(
				"claw-create-model",
				appText("model"),
				c.Model,
				modelOptions,
				frozen || !c.Ready,
				func(value string) {
					if selectable[value] {
						v.app.CreationModel(value)
					}
				},
			),
			selectCfg(
				"claw-create-effort",
				appText("effort"),
				c.Effort,
				effortOptions,
				frozen || !c.Ready || len(c.Levels()) == 0,
				v.app.CreationEffort,
			),
		},
	}))
	style.Size = 22
	content = append(content, v.look.Input(gogui.InputCfg{
		ID:            "claw-create-message",
		Text:          c.Message,
		Placeholder:   appText("initial_message"),
		TextStyle:     style,
		Sizing:        gogui.FillFit,
		Height:        72,
		MinHeight:     72,
		MaxHeight:     72,
		Disabled:      frozen,
		OnTextChanged: func(text string, e gogui.EventCtx) { v.app.CreationDraft(text); e.Window.InvalidateLayout() },
	}, func() {}))
	label := "create_empty"
	if strings.TrimSpace(c.Message) != "" {
		label = "create_start"
	}
	if c.Submitted {
		label = "create_retry"
	}
	actions := []gogui.View{
		avatarButton(
			"claw-create-cancel",
			appText("back"),
			false,
			c.Busy || c.Loading,
			v.app.CancelCreation,
		),
		avatarButton(
			"claw-create-submit",
			appText(label),
			true,
			c.Busy || c.Loading || (!c.Ready && !c.Submitted),
			v.app.CreateSession,
		),
	}
	if !c.Ready && !c.Submitted {
		actions = append(
			actions,
			avatarButton(
				"claw-create-reload",
				appText("refresh"),
				false,
				c.Loading || c.Busy,
				v.app.NewSession,
			),
		)
	}
	return gogui.Column(
		gogui.ContainerCfg{
			ID:      "claw-create-screen",
			Sizing:  gogui.FillFixed,
			Height:  height,
			Padding: gogui.PaddingSmall,
			Spacing: gogui.SpacingSmall,
			Content: []gogui.View{
				gogui.Wrap(gogui.ContainerCfg{Sizing: gogui.FillFit, Content: controls}),
				gogui.Column(
					gogui.ContainerCfg{
						ID:         "claw-create-form",
						Sizing:     gogui.FillFill,
						Scrollable: true,
						DragScroll: true,
						ScrollMode: gogui.ScrollVerticalOnly,
						Spacing:    gogui.SpacingSmall,
						Content:    content,
					},
				),
				gogui.Row(
					gogui.ContainerCfg{
						ID:      "claw-create-actions",
						Sizing:  gogui.FillFit,
						Padding: gogui.NoPadding,
						Spacing: gogui.SpacingSmall,
						Content: actions,
					},
				),
			},
		},
	)
}
