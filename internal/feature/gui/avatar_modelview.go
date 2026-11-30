//go:build !board_biscuit

package gui

import (
	"github.com/ygelfand/echolocal/internal/avatar"
	"github.com/ygelfand/echolocal/internal/config"
	"github.com/ygelfand/echolocal/internal/feature/avatarlab"
)

// Model-camera navigation is transient. It is never saved as scene placement.
func modelViewOptions(o avatar.Options) avatar.Options {
	o.Mouth = avatar.MouthClosed
	o.Zoom, o.Yaw, o.Pitch, o.PanX, o.PanY = 1, 0, 0, 0, 0
	return o
}
func expressionOptions(camera, expression avatar.Options) avatar.Options {
	camera.Idle, camera.Blink, camera.Animation = expression.Idle, expression.Blink, expression.Animation
	camera.MouthIntensity, camera.Mouth, camera.Fixed = expression.MouthIntensity, expression.Mouth, expression.Fixed
	return camera
}
func (v *avatarView) compositionOptions() avatar.Options {
	if !v.compositionReady {
		v.composition = avatarlab.Options(config.AvatarSection.Read().Presentation())
		v.compositionReady = true
	}
	return expressionOptions(v.composition, v.app.Snapshot().Options)
}
func (v *avatarView) restoreModelExpression(o avatar.Options) {
	camera := expressionOptions(v.app.Snapshot().Options, o)
	v.returnMouth = o.Mouth
	v.returnMouthPending = true
	camera.Mouth = avatar.MouthClosed
	v.app.Configure(camera)
}
