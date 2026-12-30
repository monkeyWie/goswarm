//go:build darwin && !ios

package nativecap

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// NSGo mounts a new multiline NSTextView when the conversation changes.
// The default window undo manager outlives those views and can send undo to
// a released editor. Tie each manager to the native view that made the edits.
func installEditorUndo(class objc.Class) {
	sel := objc.RegisterName
	var get func(objc.ID, objc.SEL) objc.ID
	var set func(objc.ID, objc.SEL, objc.ID, uintptr)
	purego.RegisterLibFunc(&get, purego.RTLD_DEFAULT, "objc_getAssociatedObject")
	purego.RegisterLibFunc(&set, purego.RTLD_DEFAULT, "objc_setAssociatedObject")
	key := sel("goswarmEditorUndoManager")
	class.AddMethod(sel("undoManager"), objc.NewIMP(func(view objc.ID, _ objc.SEL) objc.ID {
		if manager := get(view, key); manager != 0 {
			return manager
		}
		manager := objc.ID(objc.GetClass("NSUndoManager")).Send(sel("new"))
		const retainNonatomic = 1
		set(view, key, manager, retainNonatomic)
		manager.Send(sel("release"))
		return manager
	}), "@@:")

	// NSGo assigns a new value with setString: on draft restoration or
	// after sending. Old text ranges are invalid even if the view survives.
	var setString func(objc.ID, objc.SEL, objc.ID)
	replace := sel("setString:")
	purego.RegisterFunc(&setString, uintptr(objc.ID(class).Send(sel("instanceMethodForSelector:"), replace)))
	class.AddMethod(replace, objc.NewIMP(func(view objc.ID, cmd objc.SEL, text objc.ID) {
		if manager := get(view, key); manager != 0 {
			view.Send(sel("breakUndoCoalescing"))
			manager.Send(sel("removeAllActions"))
		}
		setString(view, cmd, text)
	}), "v@:@")

	// AppKit otherwise routes these actions up to NSWindow's own manager.
	for action, available := range map[string]string{"undo": "canUndo", "redo": "canRedo"} {
		class.AddMethod(sel(action+":"), objc.NewIMP(func(view objc.ID, _ objc.SEL, _ objc.ID) {
			manager := view.Send(sel("undoManager"))
			if !objc.Send[bool](manager, sel(available)) {
				return
			}
			view.Send(sel("breakUndoCoalescing"))
			manager.Send(sel(action))
			// A manager can change the backing text without notifying NSGo.
			view.Send(sel("didChangeText"))
		}), "v@:@")
	}
}
