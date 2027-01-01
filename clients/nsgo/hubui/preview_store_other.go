//go:build !darwin

package hubui

import "github.com/nsgo-dev/nsgo/core"

func deletePreviewStore(cx *core.Scope, profile string, done func(error)) {
	cx.DeleteWebsiteDataStore(profile, done)
}
