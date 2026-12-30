//go:build darwin && !ios

package nativecap

import (
	"sync"
	"sync/atomic"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

var (
	composerEditorInstalled atomic.Bool
	composerEditorInstaller = sync.OnceValue(func() objc.ID {
		class, err := objc.RegisterClass("GoswarmComposerEditorInstaller", objc.GetClass("NSObject"), nil, nil, []objc.MethodDef{{
			Cmd: objc.RegisterName("install:"), Fn: installComposerEditor,
		}})
		if err != nil {
			panic(err)
		}
		return objc.ID(class).Send(objc.RegisterName("new"))
	})
)

// ConfigureComposerEditor installs the AppKit hooks once the first home
// or conversation composer has mounted its native multiline editor.
func ConfigureComposerEditor() {
	if composerEditorInstalled.Load() || objc.GetClass("NSApplication") == 0 {
		return
	}
	sel := objc.RegisterName
	composerEditorInstaller().Send(sel("performSelectorOnMainThread:withObject:waitUntilDone:"), sel("install:"), objc.ID(0), false)
}

var observingComposerWindow bool // AppKit main thread only

func installComposerEditor(installer objc.ID, cmd objc.SEL, _ objc.ID) {
	if composerEditorInstalled.Load() {
		return
	}
	sel := objc.RegisterName
	app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
	windows := app.Send(sel("windows"))
	center := objc.ID(objc.GetClass("NSNotificationCenter")).Send(sel("defaultCenter"))
	if !observingComposerWindow {
		// Layout can be reported before AppKit attaches the editor. Observe
		// completed window updates until that first native control is present.
		note := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "NSWindowDidUpdateNotification")
		center.Send(sel("addObserver:selector:name:object:"), installer, cmd, note, objc.ID(0))
		observingComposerWindow = true
	}
	fieldID := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "chat-input")
	homeID := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "home-input")
	textView := objc.GetClass("NSTextView")
	var find func(objc.ID, bool) objc.ID
	find = func(view objc.ID, inField bool) objc.ID {
		id := view.Send(sel("accessibilityIdentifier"))
		inField = inField || objc.Send[bool](id, sel("isEqual:"), fieldID) || objc.Send[bool](id, sel("isEqual:"), homeID)
		if inField && objc.Send[bool](view, sel("isKindOfClass:"), textView) {
			return view
		}
		children := view.Send(sel("subviews"))
		for i := range objc.Send[uint](children, sel("count")) {
			if editor := find(children.Send(sel("objectAtIndex:"), i), inField); editor != 0 {
				return editor
			}
		}
		return 0
	}
	for i := range objc.Send[uint](windows, sel("count")) {
		root := windows.Send(sel("objectAtIndex:"), i).Send(sel("contentView"))
		if editor := find(root, false); editor != 0 && objc.Class(editor.Send(sel("class"))).SuperClass() == textView {
			// Only extend the mounted control's subclass. Other editors of
			// that class still use NSTextView's normal drag handling.
			class := objc.Class(editor.Send(sel("class")))
			installEditorUndo(class)
			installComposerDragMethods(class, fieldID)
			composerEditorInstalled.Store(true)
			center.Send(sel("removeObserver:"), installer)
			return
		}
	}
}

func installComposerDragMethods(class objc.Class, fieldID objc.ID) {
	sel := objc.RegisterName
	fieldID.Send(sel("retain"))
	fileType := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "public.file-url").Send(sel("retain"))
	legacyType := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), "NSFilenamesPboardType").Send(sel("retain"))
	destination := func(editor, info objc.ID) objc.ID {
		types := info.Send(sel("draggingPasteboard")).Send(sel("types"))
		if info != 0 && !objc.Send[bool](types, sel("containsObject:"), fileType) && !objc.Send[bool](types, sel("containsObject:"), legacyType) {
			return 0
		}
		inField := false
		for v := editor.Send(sel("superview")); v != 0; v = v.Send(sel("superview")) {
			if inField && objc.Send[bool](v.Send(sel("registeredDraggedTypes")), sel("containsObject:"), fileType) {
				return v
			}
			inField = inField || objc.Send[bool](v.Send(sel("accessibilityIdentifier")), sel("isEqual:"), fieldID)
		}
		return 0
	}
	forwardComposerDrag[uint](class, destination, "Q@:@", "draggingEntered:", "draggingUpdated:")
	forwardComposerDrag[bool](class, destination, "B@:@", "prepareForDragOperation:", "performDragOperation:")
	for _, method := range []string{"draggingExited:", "draggingEnded:", "concludeDragOperation:"} {
		if !objc.Send[bool](objc.ID(class), sel("instancesRespondToSelector:"), sel(method)) {
			continue
		}
		var original func(objc.ID, objc.SEL, objc.ID)
		purego.RegisterFunc(&original, uintptr(objc.ID(class).Send(sel("instanceMethodForSelector:"), sel(method))))
		class.AddMethod(sel(method), objc.NewIMP(func(editor objc.ID, cmd objc.SEL, info objc.ID) {
			if dest := destination(editor, info); dest != 0 {
				if objc.Send[bool](dest, sel("respondsToSelector:"), cmd) {
					dest.Send(cmd, info)
				}
				if info != 0 {
					return
				}
			}
			original(editor, cmd, info)
		}), "v@:@")
	}
}

// Keep the original implementation for text drags, including when AppKit
// supplies a further runtime subclass of this control.
func forwardComposerDrag[T bool | uint](class objc.Class, destination func(objc.ID, objc.ID) objc.ID, encoding string, methods ...string) {
	sel := objc.RegisterName
	for _, name := range methods {
		method := sel(name)
		var original func(objc.ID, objc.SEL, objc.ID) T
		purego.RegisterFunc(&original, uintptr(objc.ID(class).Send(sel("instanceMethodForSelector:"), method)))
		class.AddMethod(method, objc.NewIMP(func(editor objc.ID, cmd objc.SEL, info objc.ID) T {
			if dest := destination(editor, info); dest != 0 {
				return objc.Send[T](dest, cmd, info)
			}
			return original(editor, cmd, info)
		}), encoding)
	}
}
