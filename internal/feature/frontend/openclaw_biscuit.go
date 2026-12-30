//go:build noscreen

package frontend

import "net/http"

func addOpenClaw(map[string]http.Handler) {}
