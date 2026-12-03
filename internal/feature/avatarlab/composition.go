package avatarlab

import (
	"errors"
	"strconv"

	"github.com/ygelfand/libcountertop/pkg/say"
	setting "github.com/ygelfand/libcountertop/pkg/settings"

	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/config"
)

func compositionSettings() []setting.Setting[config.Avatar] {
	rows := []setting.Setting[config.Avatar]{
		{
			Name:  "background",
			Kind:  setting.Text,
			Group: "composition",
			Read:  func(a *config.Avatar) string { return a.Background },
			Write: func(a *config.Avatar, v string) error {
				if e := avatar.ValidateBackground(v); e != nil {
					return errors.New(avatar.Text(say.Chosen(), e.Error()))
				}
				a.Background = v
				return nil
			},
		},
	}
	rows = append(
		rows,
		setting.Setting[config.Avatar]{Name: "foreground", Kind: setting.Text, Group: "composition",
			Read: func(a *config.Avatar) string { return a.Foreground },
			Write: func(a *config.Avatar, v string) error {
				if e := avatar.ValidateForeground(v); e != nil {
					return errors.New(avatar.Text(say.Chosen(), e.Error()))
				}
				a.Foreground = v
				return nil
			}},
	)

	for _, f := range []struct {
		name     string
		min, max int
		unit     string
		ptr      func(*config.Avatar) *int
	}{
		{"zoom", 50, 999, "%", func(a *config.Avatar) *int { return &a.Zoom }},
		{"yaw", -180, 180, "°", func(a *config.Avatar) *int { return &a.Yaw }},
		{"pitch", -85, 85, "°", func(a *config.Avatar) *int { return &a.Pitch }},
		{"x", -500, 500, "%", func(a *config.Avatar) *int { return &a.X }},
		{"y", -500, 500, "%", func(a *config.Avatar) *int { return &a.Y }},
	} {
		rows = append(
			rows,
			setting.Setting[config.Avatar]{
				Name:  f.name,
				Kind:  setting.Number,
				Group: "composition",
				Min:   f.min,
				Max:   f.max,
				Unit:  f.unit,
				Read: func(a *config.Avatar) string {
					v := a.Presentation()
					switch f.name {
					case "zoom":
						return strconv.Itoa(v.Zoom)
					case "yaw":
						return strconv.Itoa(v.Yaw)
					case "pitch":
						return strconv.Itoa(v.Pitch)
					case "x":
						return strconv.Itoa(v.X)
					default:
						return strconv.Itoa(v.Y)
					}
				},
				Write: func(a *config.Avatar, v string) error {
					n, e := strconv.Atoi(v)
					if e != nil || n < f.min || n > f.max {
						return errors.New(avatar.Text(say.Chosen(), "presentation_invalid"))
					}
					*f.ptr(a) = n
					return nil
				},
			},
		)
	}
	return rows
}
