package hubui

import "github.com/nsgo-dev/nsgo/core"

// The chat owns native rendering setup. Keep host access out of the page
// sandbox and wait for a mounted WebView before looking up its native view.
func inlinePreviewLoaded(cx *core.Scope) func() {
	loaded := core.NewSignal(cx, false)
	cx.Effect(func() {
		if loaded.Get() {
			cx.CallHost("goswarm.prepare-inline-preview", nil, nil)
		}
	})
	return func() { loaded.Set(true) }
}
