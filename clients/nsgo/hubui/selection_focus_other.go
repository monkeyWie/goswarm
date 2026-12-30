//go:build !windows && !android && !ios

package hubui

import "github.com/nsgo-dev/nsgo/core"

func beginTextSelection(*core.Scope) {}
