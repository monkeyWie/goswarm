package hubui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestComposerUndoAfterSessionSwitch(t *testing.T) {
	if nsgotest.Target() == "" {
		t.Skip("headless fields do not implement native undo")
	}
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		state := newState(cx, &localDemo{newDemoAPI()})
		state.initialize()
		return state.workspaceView(cx)
	}, nsgotest.Size(1200, 820))
	openDemoChat(t, app)
	undo := composerUndoAction(t, app)
	const field = "id:chat-input"
	expect := func(text string) {
		t.Helper()
		app.WaitUntil(3*time.Second, func() bool { return app.Find(field).Text == text })
	}
	switchTo := func(provider, session string) {
		t.Helper()
		old := app.Find(field).ID
		showSessionDirectory(t, app)
		pressDemoSession(app, provider, session)
		app.WaitUntil(3*time.Second, func() bool {
			return !app.Exists("id:mobile-sidebar") && app.Exists(field) && app.Find(field).ID != old
		})
		app.Focus(field)
		app.WaitUntil(3*time.Second, func() bool { return app.Find(field).Focused })
	}
	app.Type(field, "draft")
	expect("draft")
	app.Key("mod+a")
	app.Key("Backspace")
	expect("")
	// Leave the second editor untouched so a new edit can't obscure stale history.
	switchTo("pi", "demo-pi")
	expect("")
	switchTo("codex-app", "demo-chat")
	expect("")
	undo()
	expect("")

	// Verify that the shortcut actually reaches the new editor.
	app.Type(field, "x")
	expect("x")
	undo()
	expect("")

	// A restored nonempty draft must not become an undoable insertion.
	app.Type(field, "saved")
	expect("saved")
	switchTo("pi", "demo-pi")
	undo()
	expect("")
	switchTo("codex-app", "demo-chat")
	expect("saved")
	undo()
	expect("saved")
}
