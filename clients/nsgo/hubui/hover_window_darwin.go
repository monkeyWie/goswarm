//go:build darwin && !ios

package hubui

import (
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// NSGo 0.7 reports LifecycleActive for every visible window of the active
// app. Ordering a hint's child panel can raise its parent over the key window.
func trackHoverWindow(cx *core.Scope) {
	focused := core.NewSignal(cx, true)
	hoverWindowFocused.Provide(cx, focused.Get)
	cx.Effect(func() {
		handle, ok := desktop.NativeWindow(cx)
		if !ok || handle.Kind != desktop.NativeHandleAppKit {
			return
		}
		focused.Set(false)
		owner := cx.Child()
		sel := objc.RegisterName
		// Resolve the live window and manage both observers on AppKit's queue.
		var center, becameKey, resignedKey objc.ID
		onHoverMainQueue(func() {
			if owner.Disposed() {
				return
			}
			app := objc.ID(objc.GetClass("NSApplication")).Send(sel("sharedApplication"))
			window := app.Send(sel("windowWithWindowNumber:"), handle.Handle)
			if window == 0 || uintptr(window) != handle.Object {
				return
			}
			center = objc.ID(objc.GetClass("NSNotificationCenter")).Send(sel("defaultCenter"))
			report := func(key bool) { owner.Post(func() { focused.Set(key) }) }
			observe := func(name string, key bool) objc.ID {
				note := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), name)
				block := objc.NewBlock(func(objc.Block, objc.ID) { report(key) })
				defer block.Release()
				return center.Send(sel("addObserverForName:object:queue:usingBlock:"), note, window, objc.ID(0), block)
			}
			becameKey = observe("NSWindowDidBecomeKeyNotification", true)
			resignedKey = observe("NSWindowDidResignKeyNotification", false)
			report(objc.Send[bool](window, sel("isKeyWindow")))
		})
		owner.Cleanup(func() {
			onHoverMainQueue(func() {
				if center != 0 {
					center.Send(sel("removeObserver:"), becameKey)
					center.Send(sel("removeObserver:"), resignedKey)
				}
			})
		})
	})
}

func onHoverMainQueue(fn func()) {
	block := objc.NewBlock(func(objc.Block) { fn() })
	defer block.Release()
	queue := objc.ID(objc.GetClass("NSOperationQueue")).Send(objc.RegisterName("mainQueue"))
	queue.Send(objc.RegisterName("addOperationWithBlock:"), block)
}
