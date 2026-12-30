//go:build !js

package hubui

import "github.com/nsgo-dev/nsgo/core"

func bindLoginInput(*core.Scope, func() string) {}

func loginKeyboardHeight(cx *core.Scope) core.Points { return cx.Env().KeyboardHeight() }
