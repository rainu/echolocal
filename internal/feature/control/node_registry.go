//go:build !board_biscuit

package control

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/url"

	esphome "github.com/ygelfand/go-esphome-device"
	sharedvideo "github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/smburl"

	"github.com/ygelfand/echolocal/internal/component"
	"github.com/ygelfand/echolocal/internal/feature/localvideo"
	"github.com/ygelfand/echolocal/internal/feature/media"
	"github.com/ygelfand/echolocal/internal/feature/tones"
	connection "github.com/ygelfand/echolocal/internal/openclaw"
)

func registerNodeRegistry(a *connection.NodeAccess) {
	for _, action := range component.Default().Actions() {
		group := nodeActionGroup(action.Name)
		if group == "" {
			continue
		}
		description, parameters := nodeActionContract(action)
		_ = nodeRegister(
			a,
			connection.NodeOperation{
				Command:     "action." + action.Name,
				Description: description,
				Parameters:  parameters,
				Group:       group,
				Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
					var p struct {
						Args map[string]any `json:"args"`
					}
					if decodeNode(raw, &p) != nil {
						return nil, errors.New("invalid_params")
					}
					for k, v := range p.Args {
						known := false
						for _, arg := range action.Args {
							if arg.Name != k {
								continue
							}
							known = true
							switch arg.Type {
							case esphome.ArgString:
								s, ok := v.(string)
								if !ok || len(s) > 48000 {
									return nil, errors.New("invalid_params")
								}
							case esphome.ArgBool:
								if _, ok := v.(bool); !ok {
									return nil, errors.New("invalid_params")
								}
							case esphome.ArgInt:
								n, ok := v.(float64)
								if !ok || n != math.Trunc(n) || n < -2147483648 || n > 2147483647 {
									return nil, errors.New("invalid_params")
								}
							case esphome.ArgFloat:
								n, ok := v.(float64)
								if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
									return nil, errors.New("invalid_params")
								}
							}
						}
						if !known {
							return nil, errors.New("invalid_params")
						}
					}
					// Node uploads are finite, complete operations: no partial transfer can
					// survive a permission revocation or a replacement authenticated socket.
					if action.Name == "tone_write" &&
						(p.Args["page"] != float64(0) || p.Args["pages"] != float64(1)) {
						return nil, errors.New("invalid_params")
					}
					c, e := esphome.NewCall(p.Args)
					if e != nil {
						return nil, errors.New("invalid_params")
					}
					if ctx.Err() != nil || !a.Granted(group) {
						return nil, errors.New("cancelled")
					}
					before := nodeCallID()
					out, e := action.Run(c)
					if group == "intercom" {
						nodeTrackCall(before)
					}
					if e != nil {
						return nil, errors.New("operation_failed")
					}
					// Only vetted registry actions may return their structured answers.
					return out, nil
				},
			},
		)
	}
	_ = nodeRegister(
		a,
		connection.NodeOperation{
			Command: "tones.list",
			Group:   "tones",
			Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
				if e := nodeEmpty(raw); e != nil {
					return nil, e
				}
				return tones.Get().List(), nil
			},
		},
	)
	for _, entity := range component.Default().Entities() {
		switch e := entity.(type) {
		case *esphome.MediaPlayer:
			if e.OnCommand == nil {
				continue
			}

			_ = nodeRegister(
				a,
				connection.NodeOperation{
					Command:     "audio.control." + e.ObjectID,
					Group:       "audio",
					Description: "Control speaker media: play/pause/stop/mute/unmute/volume_up/volume_down/toggle; optional HTTP(S) url (public YouTube included) or smb://media/path; volume 0..1. announcement requires url and excludes YouTube/SMB. Video accepts ordered urls instead of url and next/previous. Failed entries skip once; automatic exhaustion ends playback. Navigation skips in the requested direction without wrapping. Exhaustion returns 409 and restores position/pause state (non-seekable: from zero), retaining the queue. Wait is bounded by caller context or 2s; accepted/pending means navigation continues, not playback success. Stop/replacement/handoff cancels it. Progression after startup is forward. Safe diagnostics survive. Starting/resuming video ends local OpenClaw Talk. Speaker mute is not microphone mute. URL replies acknowledge acceptance; ordinary speaker URLs include requestId for actual result in audio.recent from echolocal.audio.status",
					Parameters:  nodeMediaParameters(e.ObjectID),
					Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
						var p struct {
							Command      string          `json:"command"`
							Volume       *float32        `json:"volume"`
							URL          string          `json:"url"`
							URLs         json.RawMessage `json:"urls"`
							Announcement bool            `json:"announcement"`
						}
						if decodeNode(raw, &p) != nil {
							return nil, errors.New("invalid_params")
						}
						if e.ObjectID == "video" &&
							(p.Command == "next" || p.Command == "previous") {
							if p.URL != "" || len(p.URLs) > 0 || p.Volume != nil || p.Announcement {
								return nil, errors.New("invalid_params")
							}
							if ctx.Err() != nil || !a.Granted("audio") {
								return nil, errors.New("cancelled")
							}
							return nodeVideoNavigate(ctx, localvideo.Get(), p.Command == "previous")
						}
						cmd := esphome.MediaCommand{}
						if p.Command != "" {
							commands := map[string]esphome.MediaPlayerCommand{
								"play":        esphome.MediaPlayerPlay,
								"pause":       esphome.MediaPlayerPause,
								"stop":        esphome.MediaPlayerStop,
								"mute":        esphome.MediaPlayerMute,
								"unmute":      esphome.MediaPlayerUnmute,
								"volume_up":   esphome.MediaPlayerVolumeUp,
								"volume_down": esphome.MediaPlayerVolumeDown,
								"toggle":      esphome.MediaPlayerToggle,
							}
							v, ok := commands[p.Command]
							if !ok {
								return nil, errors.New("invalid_params")
							}
							cmd.HasCommand = true
							cmd.Command = v
						}
						if p.Volume != nil {
							if *p.Volume < 0 || *p.Volume > 1 {
								return nil, errors.New("invalid_params")
							}
							cmd.HasVolume = true
							cmd.Volume = *p.Volume
						}
						if p.URL != "" {
							u, err := url.Parse(p.URL)
							_, smbErr := smburl.Parse(p.URL)
							if err != nil ||
								((u.Scheme != "https" && u.Scheme != "http") && smbErr != nil) ||
								u.Host == "" ||
								u.User != nil ||
								len(p.URL) > 2048 {
								return nil, errors.New("invalid_params")
							}
							cmd.HasMediaURL = true
							cmd.MediaURL = p.URL
							cmd.HasAnnouncement = true
							cmd.Announcement = p.Announcement
						}
						if len(p.URLs) > 0 {
							if e.ObjectID != "video" || p.URL != "" {
								return nil, errors.New("invalid_params")
							}
							// Receiver validation is authoritative and atomic, exactly as for HA.
							cmd.HasMediaURL = true
							cmd.MediaURL = string(p.URLs)
							cmd.Announcement = p.Announcement
						}
						if ctx.Err() != nil || !a.Granted("audio") {
							return nil, errors.New("cancelled")
						}
						var err error
						var requestID string
						switch e.ObjectID {
						case "speaker":
							requestID, err = media.Get().CommandTracked(cmd)
						case "video":
							err = localvideo.Get().Command(cmd)
						default:
							e.OnCommand(cmd)
						}
						if err != nil {
							return nil, err
						}
						return nodeMediaReceipt(cmd, requestID), nil
					},
				},
			)
		case *esphome.Button:
			if e.ObjectID != "test_playback" || e.OnPress == nil {
				continue
			}
			_ = nodeRegister(
				a,
				connection.NodeOperation{
					Command: "audio.test",
					Group:   "audio",
					Run: func(ctx context.Context, raw json.RawMessage) (any, error) {
						if err := nodeEmpty(raw); err != nil {
							return nil, err
						}
						e.OnPress()
						return map[string]bool{"done": true}, nil
					},
				},
			)
		}
	}
}
func nodeActionGroup(name string) string {
	switch name {
	case "youtube_tv":
		return "audio"
	case "call", "call_answer", "call_hangup":
		return "intercom"
	case "alarm_list",
		"alarm_set",
		"alarm_enable",
		"alarm_delete",
		"alarm_stop",
		"alarm_snooze",
		"alarm":
		return "alarms"
	case "dashboard_show_page",
		"dashboard_show_alert",
		"dashboard_show_alert_choice",
		"dashboard_dismiss_alert",
		"dashboard_screen_message",
		"screen_show_page",
		"screen_show_alert",
		"screen_show_alert_choice",
		"screen_dismiss_alert",
		"screen_screen_message",
		"show_message",
		"clear_message":
		return "display"
	case "tone_write", "tone_rename", "tone_remove":
		return "tones"
	}
	// Future registry additions are not silently executable.

	return ""
}

// nodeMediaReceipt never treats queue acceptance as playback success.
func nodeMediaReceipt(cmd esphome.MediaCommand, requestID string) map[string]any {
	if requestID != "" {
		return map[string]any{
			"accepted":  true,
			"status":    "accepted",
			"requestId": requestID,
			"message":   "Call echolocal.audio.status and match requestId in audio.recent; acceptance is not playback success",
		}
	}
	if cmd.HasMediaURL {
		if cmd.Announcement {
			return map[string]any{
				"accepted": true,
				"status":   "accepted",
				"message":  "Announcement queued asynchronously; regular-audio receipts do not cover announcements",
			}
		}
		return map[string]any{
			"accepted": true,
			"status":   "loading",
			"message":  "Playback is asynchronous; inspect the video field from echolocal.audio.status for source and decoder errors",
		}
	}
	return map[string]any{"done": true}
}

func nodeMediaParameters(id string) nodeSchema {
	mediaParams := nodeSchema{
		"command": nodeEnum(
			"",
			"play",
			"pause",
			"stop",
			"mute",
			"unmute",
			"volume_up",
			"volume_down",
			"toggle",
		),
		"volume": nodeNumber("number", 0, 1),
		"url": nodeString(
			2048,
			"HTTP(S) URL without credentials or smb://media/folder/video.mp4; empty means no media change.",
		),
		"announcement": nodeBool(),
	}
	if id == "video" {
		mediaParams["command"] = nodeEnum(
			"",
			"play",
			"pause",
			"stop",
			"mute",
			"unmute",
			"volume_up",
			"volume_down",
			"toggle",
			"next",
			"previous",
		)
		mediaParams["urls"] = nodeSchema{
			"type":     "array",
			"minItems": 1,
			"maxItems": 100,
			"items": nodeString(
				8192,
				"Video URL; ordered playback. Supply url or urls, not both.",
			),
		}
	}
	return nodeObject(mediaParams)
}

// The receipt distinguishes a completed selection from accepted navigation
// that outlived the caller's context or the queue's two-second waiting bound.
func nodeVideoNavigate(ctx context.Context, player interface {
	NavigateContext(context.Context, bool) error
}, previous bool) (any, error) {
	err := player.NavigateContext(ctx, previous)
	if errors.Is(err, sharedvideo.ErrNavigationPending) {
		return map[string]bool{"accepted": true, "pending": true}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]bool{"done": true}, nil
}
