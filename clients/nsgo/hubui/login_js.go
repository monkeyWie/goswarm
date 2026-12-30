package hubui

import (
	"net/url"
	"syscall/js"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const canCancelBrowserLogin = true

// Reserve a popup during the press. Navigating it after the asynchronous
// authorize request keeps browsers' user activation checks intact.
func platformLoginBrowser(cx *core.Scope, state string) (browser *loginBrowser) {
	defer func() {
		if recover() != nil {
			if browser != nil {
				browser.close()
			}
			browser = nil
		}
	}()
	window := js.Global()
	channelClass := window.Get("BroadcastChannel")
	if channelClass.Type() != js.TypeFunction {
		return nil
	}
	popup := window.Call("open", "", "_blank", "popup,width=520,height=680")
	if !popup.Truthy() {
		return nil
	}
	browser = &loginBrowser{redirect: serviceOrigin() + loginCallbackPath}
	var channel js.Value
	var listener js.Func
	var stop func() bool
	browser.close = func() {
		if stop != nil {
			stop()
		}
		if channel.Truthy() {
			channel.Set("onmessage", js.Null())
			channel.Call("close")
			listener.Release()
		}
		if !popup.Get("closed").Bool() {
			popup.Call("close")
		}
	}
	popup.Set("opener", js.Null())
	browser.open = func(raw string, done func(string, error)) {
		defer func() {
			if recover() != nil {
				done("", core.AuthUnavailable)
			}
		}()
		if popup.Get("closed").Bool() {
			done("", core.AuthCancelled)
			return
		}
		channel = channelClass.New("nsgo-auth:" + browser.redirect)
		listener = js.FuncOf(func(_ js.Value, args []js.Value) any {
			if len(args) == 0 {
				return nil
			}
			callback := args[0].Get("data").String()
			u, err := url.Parse(callback)
			if err == nil && u.Query().Get("state") == state {
				channel.Call("postMessage", "nsgo-auth-close")
				cx.Post(func() { done(callback, nil) })
			}
			return nil
		})
		channel.Set("onmessage", listener)
		popup.Get("location").Call("replace", raw)
		// COOP can make a live provider window appear closed. Allow time
		// for the same-origin return page to deliver its result.
		var check func()
		check = func() {
			if popup.Get("closed").Bool() {
				stop = cx.AfterFunc(5*time.Minute, func() { done("", core.AuthCancelled) })
				return
			}
			stop = cx.AfterFunc(time.Second, check)
		}
		check()
	}
	return browser
}
