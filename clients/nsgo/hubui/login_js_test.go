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

func TestWebLoginAutofill(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("requires a browser input")
	}
	f := newWelcomeFixture()
	app, _ := welcomeApp(t, f, false)
	doc := js.Global().Get("document")
	field := doc.Call("querySelector", `input[data-testid="account-email"]`)
	enabled := func(want bool) {
		t.Helper()
		app.WaitUntil(time.Second, func() bool {
			return app.Find("id:account-start").Props.Disabled != want && app.Find("id:account-have-code").Props.Disabled != want
		})
	}
	enabled(false)
	field.Call("focus")
	field.Set("value", "alex@example.com")
	field.Call("dispatchEvent", js.Global().Get("Event").New("change"))
	enabled(true)
	field.Set("value", "unfinished@")
	field.Call("blur")
	enabled(false)
	field.Call("focus")
	field.Set("value", "new@example.org")
	field.Call("dispatchEvent", js.Global().Get("KeyboardEvent").New("keydown", map[string]any{"key": "Enter"}))
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if req := <-f.login; req["email"] != "new@example.org" || len(f.login) != 0 {
		t.Fatal("submit must use the visible address exactly once")
	}
	f.result <- nil
	app.WaitFor("id:account-otp", time.Second)
}

func TestWebLoginChromiumAutofill(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("requires a browser input")
	}
	f := newWelcomeFixture()
	app, _ := welcomeApp(t, f, false)
	win := js.Global()
	field := win.Get("document").Call("querySelector", `input[data-testid="account-email"]`)
	field.Call("focus")
	// Edge and Chrome send plain Event objects, without keyboard modifiers.
	dispatch := func(name string) {
		field.Call("dispatchEvent", win.Get("Event").New(name, map[string]any{"bubbles": true}))
	}
	dispatch("keydown")
	field.Set("value", "saved@example.com")
	dispatch("input")
	dispatch("change")
	dispatch("keyup")
	app.WaitUntil(time.Second, func() bool {
		return !app.Find("id:account-start").Props.Disabled && !app.Find("id:account-have-code").Props.Disabled
	})
	if len(f.login) != 0 {
		t.Fatal("autofill requested a code without a press")
	}
	app.Press("id:account-start")
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if req := <-f.login; req["email"] != "saved@example.com" || len(f.login) != 0 {
		t.Fatal("press did not submit the selected address exactly once")
	}
	f.result <- nil
	app.WaitFor("id:account-otp", time.Second)
}

func TestWebLoginSilentAutofill(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("requires a browser input")
	}
	f := newWelcomeFixture()
	app, _ := welcomeApp(t, f, false)
	field := js.Global().Get("document").Call("querySelector", `input[data-testid="account-email"]`)
	// Password managers can set the live value without dispatching any
	// input/change event, even before focus or without a software keyboard.
	fill := func(address string, valid bool) {
		t.Helper()
		field.Set("value", address)
		app.Advance(300 * time.Millisecond)
		app.Settle()
		if app.Find("id:account-start").Props.Disabled == valid || app.Find("id:account-have-code").Props.Disabled == valid {
			t.Fatal("login actions do not reflect the autofilled address")
		}
		if len(f.login) != 0 {
			t.Fatal("autofill submitted without a press")
		}
	}
	fill("first@example.com", true)
	field.Call("focus")
	fill("unfinished@", false)
	field.Call("dispatchEvent", js.Global().Get("CompositionEvent").New("compositionstart"))
	field.Set("value", "draft@example.org")
	app.Advance(300 * time.Millisecond)
	app.Settle()
	if !app.Find("id:account-start").Props.Disabled {
		t.Fatal("a pending composition was treated as autofill")
	}
	field.Call("dispatchEvent", js.Global().Get("CompositionEvent").New("compositionend"))
	app.WaitUntil(time.Second, func() bool { return !app.Find("id:account-start").Props.Disabled })
	fill("second@example.org", true)
	fill("", false)
	fill("third@example.com", true)
	// Switch accounts and press before the next clock tick.
	field.Set("value", "last@example.net")
	start := js.Global().Get("document").Call("querySelector", `[data-testid="account-start"]`)
	start.Call("dispatchEvent", js.Global().Get("PointerEvent").New("pointerdown"))
	app.Press("id:account-start")
	app.WaitUntil(time.Second, func() bool { return len(f.login) > 0 })
	if req := <-f.login; req["email"] != "last@example.net" || len(f.login) != 0 {
		t.Fatal("send must use the latest autofilled address exactly once")
	}
	f.result <- nil
	app.WaitFor("id:account-otp", time.Second)
}

func TestWebLoginKeyboardDismissal(t *testing.T) {
	if nsgotest.Target() != "web" {
		t.Skip("requires a visual viewport")
	}
	setLoginBuild(t, "google,github")
	app, _ := welcomeApp(t, newWelcomeFixture(), true)
	window := js.Global()
	viewport := window.Get("visualViewport")
	resize := func() { viewport.Call("dispatchEvent", window.Get("Event").New("resize")) }
	defer func() { viewport.Delete("height"); resize() }()
	inset := func(h int) {
		window.Get("Object").Call("defineProperty", viewport, "height", map[string]any{
			"configurable": true, "value": window.Get("innerHeight").Int() - h,
		})
	}
	field := window.Get("document").Call("querySelector", `input[data-testid="account-email"]`)
	field.Call("focus")
	start := globalBounds(app.Find("id:account-email"))
	inset(310)
	resize()
	app.WaitUntil(time.Second, func() bool { return !app.Exists("id:welcome-art") })
	// Back dismisses the keyboard. The field remains focused, and a small
	// browser inset remains without a final visualViewport resize event.
	field.Set("value", "alex@example.com")
	inset(24)
	app.Advance(350 * time.Millisecond)
	app.WaitUntil(2*time.Second, func() bool {
		return app.Exists("id:welcome-art") &&
			globalBounds(app.Find("id:account-email")) == start && !app.Find("id:account-start").Props.Disabled
	})
	for _, id := range []string{"account-social-google", "account-social-github"} {
		if globalBounds(app.Find("id:"+id)).Size.Height == 0 {
			t.Fatalf("%s still hidden after keyboard dismissal", id)
		}
	}
}
