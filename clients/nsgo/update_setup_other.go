//go:build nsgo_release && !nsgo_noupdates && (linux || (darwin && !ios))

package main

import "github.com/nsgo-dev/nsgo/updater"

func windowsUpdateSetup() *updater.WindowsSetup { return nil }
