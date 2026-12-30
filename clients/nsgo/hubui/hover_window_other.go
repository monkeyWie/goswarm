//go:build !darwin || ios

package hubui

import "github.com/nsgo-dev/nsgo/core"

func trackHoverWindow(*core.Scope) {}
