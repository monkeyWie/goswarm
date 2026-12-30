//go:build darwin && !ios

package hubui

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// The macOS test host sends Cmd+Z directly to the responder. Its synthetic
// keys don't cover Shift+Cmd+Z, so dispatch redo through the same responder.
var editorCanUndo atomic.Bool
var undoProbeClass = sync.OnceValue(func() objc.Class {
	sel := objc.RegisterName
	cls, err := objc.RegisterClass("GoswarmUndoProbe", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{
		{Cmd: sel("inspect:"), Fn: func(_ objc.ID, _ objc.SEL, redo objc.ID) {
			app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
			windows := app.Send(sel("windows"))
			for i := range objc.Send[uint](windows, sel("count")) {
				w := windows.Send(sel("objectAtIndex:"), i)
				v := w.Send(sel("firstResponder"))
				if !objc.Send[bool](v, sel("isKindOfClass:"), objc.GetClass("NSTextView")) {
					continue
				}
				if redo != 0 {
					v.Send(sel("tryToPerform:with:"), sel("redo:"), objc.ID(0))
				}
				editorCanUndo.Store(objc.Send[bool](v.Send(sel("undoManager")), sel("canUndo")))
				return
			}
		}},
	})
	if err != nil {
		panic(err)
	}
	return cls
})

func TestMacComposerUndoAfterSessionSwitch(t *testing.T) {
	if nsgotest.Target() != "macos" {
		t.Skip("requires AppKit undo and native editing actions")
	}
	var state *State
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		state = newState(cx, &localDemo{newDemoAPI()})
		state.initialize()
		return state.workspaceView(cx)
	}, nsgotest.Size(1200, 820))
	app.WaitFor("id:home-input", 3*time.Second)
	app.Type("id:home-input", "home")
	openDemoChat(t, app)
	const field = "id:chat-input"
	focus := func() {
		t.Helper()
		app.WaitFor(field, 3*time.Second)
		app.Focus(field)
		app.WaitUntil(2*time.Second, func() bool { return app.Find(field).Focused })
	}
	expect := func(text string) {
		t.Helper()
		app.WaitUntil(2*time.Second, func() bool { return app.Find(field).Text == text })
	}
	sel := objc.RegisterName
	probe := objc.ID(undoProbeClass()).Send(sel("new"))
	defer probe.Send(sel("release"))
	inspect := func(redo bool) bool {
		probe.Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("inspect:"), choose(redo, probe, objc.ID(0)), true)
		return editorCanUndo.Load()
	}
	focus()
	if inspect(false) {
		t.Fatal("conversation inherited the home editor's undo actions")
	}
	app.Type(field, "draft")
	expect("draft")
	app.Key("mod+a")
	app.Key("Backspace")
	expect("")
	if !inspect(false) {
		t.Fatal("missing native edit history")
	}
	pressDemoSession(app, "pi", "demo-pi")
	focus()
	if inspect(false) {
		t.Fatal("the second session inherited the first editor's undo actions")
	}
	app.Type(field, "other")
	expect("other")
	pressDemoSession(app, "codex-app", "demo-chat")
	focus()
	if inspect(false) {
		t.Fatal("the new editor can still undo an edit to a detached text view")
	}
	app.Key("mod+z")
	expect("")
	app.Type(field, "x")
	expect("x")
	app.Key("mod+z")
	expect("")
	inspect(true)
	expect("x")
	app.Post(func() { state.draft.Set("") })
	expect("")
	if inspect(false) {
		t.Fatal("the app replaced the draft but its edits are still undoable")
	}
	pressDemoSession(app, "pi", "demo-pi")
	focus()
	app.Key("mod+z")
	expect("other")
}
