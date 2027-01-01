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
	// An account manager can replace the live value without an input event,
	// even before focus. Keep NSGo's edit state and validation in sync.
	const selector = `input[data-testid="account-email"]`
	composing := false
	syncEmail := func(field js.Value) {
		if !composing && field.Truthy() && !field.Get("disabled").Bool() && field.Get("value").String() != address() {
			field.Call("dispatchEvent", win.Get("Event").New("input"))
		}
	}
	checkValue := func() { syncEmail(doc.Call("querySelector", selector)) }
	commit := js.FuncOf(func(_ js.Value, args []js.Value) any {
		event := args[0]
		kind := event.Get("type").String()
		if kind == "pointerdown" {
			// An immediate press after switching accounts must use the new address.
			checkValue()
			return nil
		}
		field := event.Get("target")
		if field.Get("tagName").String() != "INPUT" || !field.Call("matches", selector).Bool() {
			return nil
		}
		// Chromium autofill wraps input/change in plain Events named keydown
		// and keyup. NSGo's document capture reads KeyboardEvent modifiers
		// unconditionally, so stop only these markers at the window first.
		if (kind == "keydown" || kind == "keyup") && !event.InstanceOf(win.Get("KeyboardEvent")) {
			event.Call("stopPropagation")
			return nil
		}
		switch kind {
		case "compositionstart":
			composing = true
		case "compositionend", "blur":
			composing = false
			syncEmail(field)
		case "change":
			syncEmail(field)
		case "keydown":
			if event.Get("key").String() == "Enter" {
				syncEmail(field)
			}
		}
		return nil
	})
	events := []string{"change", "blur", "keydown", "keyup", "pointerdown", "compositionstart", "compositionend"}
	for _, name := range events {
		win.Call("addEventListener", name, commit, true)
	}
	cx.Cleanup(func() {
		for _, name := range events {
			win.Call("removeEventListener", name, commit, true)
		}
		commit.Release()
	})

	// The address step owns the timer. It stops during verification, when
	// the form closes, and while the document is in the background.
	viewport := win.Get("visualViewport")
	cx.Effect(func() {
		if cx.Env().Lifecycle() == core.LifecycleBackground {
			return
		}
		const interval = 200 * time.Millisecond
		var check func()
		check = func() {
			checkValue()
			// Android Back can dismiss the keyboard without blur or a final resize.
			if viewport.Truthy() && loginKeyboardHeight(cx) > 0 {
				inset := win.Get("innerHeight").Float() - viewport.Get("height").Float() - viewport.Get("offsetTop").Float()
				if inset <= loginKeyboardThreshold {
					viewport.Call("dispatchEvent", win.Get("Event").New("resize"))
				}
			}
			cx.AfterFunc(interval, check)
		}
		cx.AfterFunc(interval, check)
	})
}
