//go:build js && wasm

package hubui

import (
	"syscall/js"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// Match NSGo's Web hardware-keyboard cutoff. Browser controls can leave a
// small visual viewport inset even after the software keyboard closes.
const loginKeyboardThreshold = 120

func loginKeyboardHeight(cx *core.Scope) core.Points {
	if h := cx.Env().KeyboardHeight(); h > loginKeyboardThreshold {
		return h
	}
	return 0
}

func bindLoginInput(cx *core.Scope, address func() string) {
	win := js.Global()
	doc := win.Get("document")
	if !doc.Truthy() {
		return
	}
	// Some autofill and IME commits only deliver change or blur. Route the
	// final value through NSGo's normal input handling, including validation.
	syncEmail := func(field js.Value) {
		if field.Truthy() && field.Get("tagName").String() == "INPUT" && field.Call("getAttribute", "data-testid").String() == "account-email" &&
			!field.Get("disabled").Bool() && field.Get("value").String() != address() {
			field.Call("dispatchEvent", win.Get("Event").New("input"))
		}
	}
	commit := js.FuncOf(func(_ js.Value, args []js.Value) any {
		event := args[0]
		if event.Get("type").String() != "keydown" || event.Get("key").String() == "Enter" {
			syncEmail(event.Get("target"))
		}
		return nil
	})
	events := []string{"change", "blur", "keydown"}
	for _, name := range events {
		doc.Call("addEventListener", name, commit, true)
	}
	cx.Cleanup(func() {
		for _, name := range events {
			doc.Call("removeEventListener", name, commit, true)
		}
		commit.Release()
	})

	// Android Back can dismiss the keyboard without blurring the field or
	// delivering the last resize. Check only while the login keyboard is up.
	viewport := win.Get("visualViewport")
	if !viewport.Truthy() {
		return
	}
	cx.Effect(func() {
		if loginKeyboardHeight(cx) == 0 || cx.Env().Lifecycle() == core.LifecycleBackground {
			return
		}
		const interval = 250 * time.Millisecond
		var check func()
		check = func() {
			syncEmail(doc.Get("activeElement"))
			inset := win.Get("innerHeight").Float() - viewport.Get("height").Float() - viewport.Get("offsetTop").Float()
			if inset <= loginKeyboardThreshold {
				viewport.Call("dispatchEvent", win.Get("Event").New("resize"))
				return
			}
			cx.AfterFunc(interval, check)
		}
		cx.AfterFunc(interval, check)
	})
}
