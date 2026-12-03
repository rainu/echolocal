//go:build !board_biscuit

package gui

import (
	"image"

	gogui "github.com/go-gui-org/go-gui/gui"
	"github.com/ygelfand/libcountertop/pkg/display/screens"
	sharedshell "github.com/ygelfand/libcountertop/pkg/display/shell"
	"github.com/ygelfand/libcountertop/pkg/display/widgets"
	"github.com/ygelfand/libcountertop/pkg/say"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/feature/clawtalk"
)

func extendTalkAvatar(look *widgets.UI, o *screens.Options, _ func() *screens.App) {
	o.Views = append(o.Views, func(view sharedshell.View) *screens.Screen {
		p, ok := view.(*clawtalk.AvatarPage)
		if !ok {
			return nil
		}
		return &screens.Screen{View: p, Fixed: true, Build: func(w *gogui.Window) gogui.View {
			if !p.Fullscreen {
				view := p.OpenConversation(func() clawtalk.ConversationView {
					v := newClawAppView(look, p.ConversationBinding)
					v.returnAvatar = p.SwitchMode
					v.talkPage = p
					if p.LiveConversation != nil {
						v.watchTalk(p.LiveConversation)
					}
					return v
				})
				if view == nil {
					return gogui.Column(gogui.ContainerCfg{})
				}
				v := view.(*clawAppView)
				return v.build(w)
			}
			return talkAvatarView(w, p)
		}}
	})
}

func talkAvatarView(w *gogui.Window, p *clawtalk.AvatarPage) gogui.View {
	p.SetActivityRepaint(w.InvalidateRender)
	if c, ok := p.Renderer.(interface{ SetOverlay(func() image.Rectangle) }); ok {
		c.SetOverlay(talkVolumeBounds)
	}
	width, height := w.WindowSize()
	if width/2 >= 128 && height >= 128 {
		p.Start(avatar.Viewport{Width: width, Height: height})
	}
	return fullscreenActivityComposition(p, width, height, p.SwitchMode, func() {
		if len(p.Actions) > 0 {
			p.Actions[len(p.Actions)-1].Do()
		}
	}, p.InputMuted != nil && p.InputMuted(), p.AgentActivity != nil && p.AgentActivity().Working)
}

func talkAvatarHint(text string) gogui.View {
	st := gogui.CurrentTheme().TextStyleDef
	st.Size = 15
	return gogui.Text(gogui.TextCfg{Text: text, TextStyle: st, Mode: gogui.TextModeWrap})
}
func talkAvatarAction(id, label string, do func(), stop bool) gogui.View {
	color := gogui.Hex(0x283C42)
	if stop {
		color = gogui.Hex(0x713B40)
	}
	st := gogui.CurrentTheme().TextStyleDef
	st.Size = 19
	st.Color = gogui.Hex(0xEEF3F4)
	return gogui.Button(gogui.ButtonCfg{
		ID:        id,
		MinHeight: 72,
		Height:    72,
		Sizing:    gogui.FillFit,
		Color:     color,
		Content: []gogui.View{
			gogui.Text(gogui.TextCfg{Text: label, TextStyle: st, Mode: gogui.TextModeWrap}),
		},
		OnClick: func(e gogui.EventCtx) {
			if do != nil {
				do()
			}
			e.Window.InvalidateLayout()
		},
	})
}

// Must match native ControlCutouts: 72px circles, 24px gap, 20px bottom inset.
// Optional status flags are input-muted and verified agent-working, respectively.
func fullscreenComposition(width, height int, switchMode, end func(), status ...bool) gogui.View {
	return fullscreenActivityComposition(nil, width, height, switchMode, end, status...)
}

func fullscreenActivityComposition(
	p *clawtalk.AvatarPage,
	width, height int,
	switchMode, end func(),
	status ...bool,
) gogui.View {
	text := func(k string) string { return avatar.Text(say.Chosen(), k) }
	badgeWidth := float32(talkActivityWidth)
	rightContent := []gogui.View{}
	if len(status) > 1 && status[1] {
		rightContent = append(rightContent, talkActivityBadge(p))
	}
	switchButton := talkModeButton(
		"talk-fullscreen-switch",
		gogui.IconColumns,
		text("open_conversation"),
		false,
		switchMode,
		len(status) > 0 && status[0],
	)
	if p != nil && p.TurnIndicator != nil {
		switchButton = talkTurnButton(p.TurnIndicator(), switchMode)
	}
	controls := gogui.Row(
		gogui.ContainerCfg{
			SizeBorder: gogui.NoBorder,
			Radius:     gogui.NoRadius,
			ID:         "talk-fullscreen-controls",
			Width:      168,
			Height:     72,
			Sizing:     gogui.FixedFixed,
			Padding:    gogui.NoPadding,
			Spacing:    gogui.SpacingPx(24),
			Content: []gogui.View{
				switchButton,
				talkModeButton(
					"talk-fullscreen-stop",
					gogui.IconPhone,
					text("end_talk"),
					true,
					end,
				),
			},
		},
	)
	return gogui.Column(
		gogui.ContainerCfg{
			SizeBorder: gogui.NoBorder,
			Radius:     gogui.NoRadius,
			ID:         "talk-fullscreen",
			Width:      float32(width),
			Height:     float32(height),
			Sizing:     gogui.FixedFixed,
			Padding:    gogui.PadAll(0),
			Spacing:    gogui.NoSpacing,
			Content: []gogui.View{
				gogui.Column(
					gogui.ContainerCfg{
						SizeBorder: gogui.NoBorder,
						Radius:     gogui.NoRadius,
						Height:     float32(height - 92),
						Sizing:     gogui.FillFixed,
						Padding:    gogui.NoPadding,
					},
				),
				gogui.Row(
					gogui.ContainerCfg{
						SizeBorder: gogui.NoBorder,
						Radius:     gogui.NoRadius,
						Sizing:     gogui.FillFit,
						Padding:    gogui.NoPadding,
						Spacing:    gogui.NoSpacing,
						Content: []gogui.View{
							gogui.Column(
								gogui.ContainerCfg{
									SizeBorder: gogui.NoBorder,
									Radius:     gogui.NoRadius,
									Width:      float32(width/2 - 84),
									Height:     72,
									Sizing:     gogui.FixedFixed,
									Padding:    gogui.NoPadding,
								},
							),
							controls,
							gogui.Column(
								gogui.ContainerCfg{
									SizeBorder: gogui.NoBorder,
									Radius:     gogui.NoRadius,
									Width:      float32(width/2 - 84),
									Height:     72,
									Sizing:     gogui.FixedFixed,
									Padding: gogui.NewPadding(
										14,
										20,
										14,
										float32(width/2-104)-badgeWidth,
									),
									Content: rightContent,
								},
							),
						},
					},
				),
			},
		},
	)
}

func talkModeButton(id, icon, label string, stop bool, do func(), muted ...bool) gogui.View {
	st := gogui.CurrentTheme().TextStyleIconLarge
	st.Size = 32
	st.Color = gogui.Hex(0xFFFFFF)
	color := gogui.Hex(0x23383F)
	if stop {
		color = gogui.Hex(0x74343D)
	}
	content := []gogui.View{gogui.Text(gogui.TextCfg{Text: icon, TextStyle: st})}
	if len(muted) > 0 && muted[0] {
		color = gogui.Hex(0x74343D)
		label = say.T("camera.muted") + " · " + label
		st.Size = 26
		content = []gogui.View{
			gogui.Row(
				gogui.ContainerCfg{
					Sizing:  gogui.FitFit,
					Padding: gogui.NoPadding,
					Spacing: gogui.NoSpacing,
					Content: []gogui.View{
						gogui.Text(gogui.TextCfg{Text: icon, TextStyle: st}),
						gogui.DrawCanvas(
							gogui.DrawCanvasCfg{
								ID:     "talk-muted-badge",
								Width:  22,
								Height: 28,
								OnDraw: func(dc *gogui.DrawContext) {
									dc.RoundedRect(8, 2, 7, 13, 3, gogui.White, 2)
									dc.Polyline(
										[]float32{4, 10, 4, 14, 7, 19, 15, 19, 19, 14, 19, 10},
										gogui.White,
										2,
									)
									dc.Line(11, 19, 11, 24, gogui.White, 2)
									dc.Line(6, 25, 16, 25, gogui.White, 2)
									dc.Line(2, 2, 21, 26, gogui.Hex(0x74343D), 5)
									dc.Line(2, 2, 21, 26, gogui.White, 2)
								},
							},
						),
					},
				},
			),
		}
	}
	return gogui.Button(
		gogui.ButtonCfg{
			ID:        id,
			A11YCfg:   gogui.A11YCfg{A11YLabel: label},
			Width:     72,
			Height:    72,
			MinWidth:  72,
			MinHeight: 72,
			Sizing:    gogui.FixedFixed,
			Radius:    gogui.RadiusPx(36),
			Color:     color,
			Content:   content,
			OnClick: func(e gogui.EventCtx) {
				if do != nil {
					do()
				}
				e.Window.InvalidateLayout()
			},
		},
	)
}

const talkActivityWidth = 64
const talkActivityHeight = 44

// Only the dots repaint on the existing Talk tick; geometry and accessible name
// stay fixed. Tapping freezes three dots without canceling the underlying task.
func talkActivityBadge(p *clawtalk.AvatarPage) gogui.View {
	dots := func() int {
		if p == nil {
			return 3
		}
		return p.ActivityDots()
	}
	return gogui.Button(gogui.ButtonCfg{
		ID:        "talk-agent-activity",
		A11YCfg:   talkActivityAccessibility(p),
		Width:     talkActivityWidth,
		Height:    talkActivityHeight,
		MinWidth:  talkActivityWidth,
		MinHeight: talkActivityHeight,
		Sizing:    gogui.FixedFixed,
		Padding:   gogui.NoPadding,
		Radius:    gogui.RadiusPx(22),
		Color: gogui.Hex(
			0x23383F,
		),
		HAlign: gogui.Some(gogui.HAlignCenter),
		VAlign: gogui.Some(gogui.VAlignMiddle),
		Content: []gogui.View{gogui.DrawCanvas(gogui.DrawCanvasCfg{
			ID: "talk-agent-dots", Width: 40, Height: 16,
			VersionFn: func() uint64 { return uint64(dots()) },
			OnDraw: func(dc *gogui.DrawContext) {
				for i := 0; i < dots(); i++ {
					dc.FilledCircle(8+float32(i)*12, 8, 3, gogui.Hex(0xEEF3F4))
				}
			},
		})},
		OnClick: func(e gogui.EventCtx) {
			if p != nil {
				p.ToggleActivityMotion()
				e.Window.InvalidateLayout()
			}
		},
	})
}

func talkActivityAccessibility(p *clawtalk.AvatarPage) gogui.A11YCfg {
	label := avatar.Text(say.Chosen(), "agent_working")
	action := avatar.Text(say.Chosen(), "activity_pause")
	if p != nil && p.ActivityPaused() {
		action = avatar.Text(say.Chosen(), "activity_resume")
	}
	return gogui.A11YCfg{A11YLabel: label, A11YDescription: action}
}
