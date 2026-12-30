//go:build android || darwin

package hubui

import "github.com/nsgo-dev/nsgo/core"

const canCancelBrowserLogin = false

func platformLoginBrowser(cx *core.Scope, state string) *loginBrowser {
	return schemeLoginBrowser(cx, state)
}
