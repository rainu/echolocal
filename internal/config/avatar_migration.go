package config

import "encoding/json"

// Avatar JSON has one versioned presentation. Historical names are accepted
// only here, never exposed as settings, UI controls or renderer modes.
type avatarJSON Avatar
type avatarEnvelope struct {
	avatarJSON
	Version int `json:"presentation_version"`
}

func (a Avatar) MarshalJSON() ([]byte, error) {
	return json.Marshal(avatarEnvelope{avatarJSON: avatarJSON(a), Version: 1})
}

func (a *Avatar) UnmarshalJSON(data []byte) error {
	var current avatarEnvelope
	if err := json.Unmarshal(data, &current); err != nil {
		return err
	}
	next := Avatar(current.avatarJSON)
	if current.Version >= 1 {
		*a = next
		return nil
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	identified := false
	for _, key := range []string{"talk_mode", "fullscreen_background", "fullscreen_foreground", "fullscreen_zoom", "fullscreen_yaw", "fullscreen_pitch", "fullscreen_x", "fullscreen_y"} {
		if _, ok := keys[key]; ok {
			identified = true
			break
		}
	}
	// Older single-presentation files have no alternate-view marker.
	if !identified {
		*a = next
		return nil
	}
	// Preserve the composition displayed by the preceding release, including
	// explicit zero positions and cleared layers. Do not revive retired data.
	var prior struct {
		Background string `json:"fullscreen_background"`
		Foreground string `json:"fullscreen_foreground"`
		Zoom       int    `json:"fullscreen_zoom"`
		Yaw        int    `json:"fullscreen_yaw"`
		Pitch      int    `json:"fullscreen_pitch"`
		X          int    `json:"fullscreen_x"`
		Y          int    `json:"fullscreen_y"`
	}
	if err := json.Unmarshal(data, &prior); err != nil {
		return err
	}
	next.Background, next.Foreground = prior.Background, prior.Foreground
	next.Zoom, next.Yaw, next.Pitch, next.X, next.Y = prior.Zoom, prior.Yaw, prior.Pitch, prior.X, prior.Y
	*a = next
	return nil
}
