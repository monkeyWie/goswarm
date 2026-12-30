//go:build !windows

package hubui

import _ "embed"

//go:embed assets/tray.png
var trayIcon []byte
