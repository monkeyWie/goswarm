//go:build nsgo_release && !nsgo_noupdates && (windows || linux || (darwin && !ios))

package main

import (
	"net/http"
	"time"

	"github.com/nsgo-dev/nsgo/updater"
	"github.com/nsgo-dev/nsgo/updater/updatehttp"
)

// Install the release-only configuration before nsgo.Run. The build supplies
// the trust key and feed. NSGo retains control of verification and consent.
func init() {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ResponseHeaderTimeout = 8 * time.Second
	updatehttp.Use(&http.Client{Transport: updateTransport{base: transport, checkTimeout: 10 * time.Second}})
	if err := updater.Configure(updater.Config{
		// Goswarm uses Find to offer releases quietly in the sidebar.
		Schedule:     &updater.Schedule{},
		WindowsSetup: windowsUpdateSetup(),
	}); err != nil {
		panic(err)
	}
}
