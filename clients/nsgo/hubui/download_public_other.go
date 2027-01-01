//go:build !android

package hubui

import "github.com/nsgo-dev/nsgo/core"

func publicDownloadDirectory(*core.Scope) string { return "" }
func forgetDownloadGrant(*core.Scope)            {}
