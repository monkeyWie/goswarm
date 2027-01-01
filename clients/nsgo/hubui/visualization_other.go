//go:build !android

package hubui

import "github.com/nsgo-dev/nsgo/core"

func inlinePreviewLoaded(*core.Scope) func() { return nil }
