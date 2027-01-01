//go:build !windows && !linux && (!darwin || ios)

package hubui

import "github.com/nsgo-dev/nsgo/core"

const nativeAppUpdates = false

type appUpdates struct{}

func (*appUpdates) init(*core.Scope)                {}
func (*appUpdates) observe(*core.Scope)             {}
func (*State) sidebarUpdate(*core.Scope) core.Node  { return nil }
func (*State) updateSettings(*core.Scope) core.Node { return nil }
func (*State) updateDialog(*core.Scope) core.Node   { return nil }
