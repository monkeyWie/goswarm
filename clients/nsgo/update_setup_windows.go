//go:build nsgo_release && !nsgo_noupdates

package main

import "github.com/nsgo-dev/nsgo/updater"

// Inno registers AppId + "_is1" under the current user's Uninstall key.
// scripts/windows/goswarm.iss only starts the app again on explicit restart.
func windowsUpdateSetup() *updater.WindowsSetup {
	return &updater.WindowsSetup{
		UninstallKey: "ai.goswarm.app_is1",
		SilentArgs:   []string{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"},
		RelaunchArgs: []string{"/STARTAPP=1"},
	}
}
