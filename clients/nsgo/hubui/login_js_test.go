package hubui

import (
	"syscall/js"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Exercise the popup lifecycle and a real same-origin BroadcastChannel,
// without navigating a browser to a live OAuth provider.
func TestWebLoginPopup(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("requires a browser")
	}
	window := js.Global()
	original := window.Get("open")
	var opened, closed bool
	var visited string
	replace := js.FuncOf(func(_ js.Value, args []js.Value) any { visited = args[0].String(); return nil })
	closePopup := js.FuncOf(func(_ js.Value, args []js.Value) any { closed = true; return nil })
	open := js.FuncOf(func(_ js.Value, args []js.Value) any {
		opened = true
		return map[string]any{"closed": false, "location": map[string]any{"replace": replace}, "close": closePopup}
	})
	defer func() {
		window.Set("open", original)
		open.Release()
		closePopup.Release()
		replace.Release()
	}()
	window.Set("open", open)
	var cx *core.Scope
	app := startRenderedView(t, func(scope *core.Scope) core.Node { cx = scope; return core.View{} }, nsgotest.Size(480, 700))
	var b *loginBrowser
	app.Post(func() { b = platformLoginBrowser(cx, "fixture") })
	app.Settle()
	if !opened || visited != "" || b == nil {
		t.Fatal("popup was not reserved for the press")
	}
	const provider = "https://github.com/login/oauth/authorize?state=example"
	callback := b.redirect + "?state=fixture&error=access_denied"
	var result string
	app.Post(func() {
		b.open(provider, func(raw string, err error) { result = raw; b.close() })
	})
	app.Settle()
	if visited != provider {
		t.Fatal("popup did not navigate directly to provider")
	}
	channel := window.Get("BroadcastChannel").New("nsgo-auth:" + b.redirect)
	defer channel.Call("close")
	channel.Call("postMessage", b.redirect+"?state=other")
	channel.Call("postMessage", callback)
	app.WaitUntil(3*time.Second, func() bool { return result == callback && closed })
}
