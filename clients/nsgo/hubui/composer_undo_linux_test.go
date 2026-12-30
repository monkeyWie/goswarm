//go:build linux && !android

package hubui

import (
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// NSGo's Linux test host synthesizes select-all and backspace but does not
// forward Ctrl+Z to GTK. Invoke the focused widget's undo action on GTK's loop.
func composerUndoAction(t *testing.T, app *nsgotest.App) func() {
	t.Helper()
	lib, err := purego.Dlopen("libgtk-4.so.1", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { purego.Dlclose(lib) })
	var idleAdd func(uintptr, uintptr) uint32
	var windows func() uintptr
	var item func(uintptr, uint32) uintptr
	var unref func(uintptr)
	var focus func(uintptr) uintptr
	var activate func(uintptr, string, uintptr) int32
	purego.RegisterLibFunc(&idleAdd, lib, "g_idle_add")
	purego.RegisterLibFunc(&windows, lib, "gtk_window_get_toplevels")
	purego.RegisterLibFunc(&item, lib, "g_list_model_get_item")
	purego.RegisterLibFunc(&unref, lib, "g_object_unref")
	purego.RegisterLibFunc(&focus, lib, "gtk_window_get_focus")
	purego.RegisterLibFunc(&activate, lib, "gtk_widget_activate_action")
	done := make(chan bool, 1)
	dispatch := purego.NewCallback(func(uintptr) int32 {
		list := windows()
		for i := uint32(0); ; i++ {
			window := item(list, i)
			if window == 0 {
				done <- false
				return 0
			}
			editor := focus(window)
			ok := editor != 0 && activate(editor, "text.undo", 0) != 0
			unref(window)
			if ok {
				done <- true
				return 0
			}
		}
	})
	return func() {
		t.Helper()
		idleAdd(dispatch, 0)
		select {
		case ok := <-done:
			if !ok {
				t.Fatal("focused GTK editor has no undo action")
			}
		case <-time.After(3 * time.Second):
			t.Fatal("GTK undo action timed out")
		}
		app.Settle()
	}
}
