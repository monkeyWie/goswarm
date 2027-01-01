package hubui

import "github.com/nsgo-dev/nsgo/core"

func deletePreviewStore(cx *core.Scope, profile string, done func(error)) {
	// WebKit can crash on WebsiteDataStoreIO if removing a store by ID
	// is its first operation. Clear that named store first so WebKit has
	// initialized its run loop before we request removal. Never clear the
	// shared store, which ClearWebsiteDataIn selects for an empty name.
	if profile == "" {
		done(nil)
		return
	}
	cx.ClearWebsiteDataIn(profile, func(err error) {
		if err != nil {
			done(err)
			return
		}
		cx.DeleteWebsiteDataStore(profile, done)
	})
}
