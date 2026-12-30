package hubui

import (
	"errors"

	"github.com/monkeyWie/goswarm/clients/nsgo/hubui/locales"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"
)

func scanView(cx *core.Scope, close func(), accept func(Object)) core.Node {
	l := locales.For(cx)
	mounted := true
	cx.Cleanup(func() { mounted = false })
	deliver := func(code Object) {
		if mounted {
			accept(code)
		}
	}
	errorText := core.NewSignal(cx, "")
	pending := core.NewSignal(cx, "")
	start := func() {
		if pending.GetUntracked() != "" {
			return
		}
		pending.Set("camera")
		errorText.Set("")
		cx.ScanCode(core.ScanOptions{Kinds: []core.CodeKind{core.CodeQR}}, func(code *core.ScannedCode, err error) {
			if !mounted {
				return
			}
			pending.Set("")
			switch {
			case errors.Is(err, core.ErrNoScanner):
				errorText.Set(l.ScanCameraUnavailable())
			case err != nil:
				errorText.Set(userErrorText(l, err))
			case code != nil && !acceptQR(code.Text, deliver):
				errorText.Set(l.ScanInvalidDevice())
			}
		})
	}
	// The picker and its callbacks belong to this dialog's mounted scope.
	cx.Post(start)
	camera := busyButton(cx, "scan-camera", l.ScanOpenCamera(), lucide.ScanLine, "primary", func() bool {
		return pending.Get() == "camera"
	}, start).(core.View)
	gallery := busyButton(cx, "scan-gallery", l.ScanFromPhotos(), lucide.Image, "outline", func() bool {
		return pending.Get() == "gallery"
	}, func() {
		if pending.GetUntracked() != "" {
			return
		}
		pending.Set("gallery")
		errorText.Set("")
		scanPhoto(cx, deliver, func(message string) {
			errorText.Set(message)
			pending.Set("")
		})
	}).(core.View)
	busy := func() bool { return pending.Get() != "" }
	camera.Disabled, gallery.Disabled = busy, busy
	manual := button(cx, "scan-manual", l.ScanEnterID(), lucide.Keyboard, "ghost", func() {
		accept(nil)
	})
	return modalDialog(cx, ui.Dialog{
		TestID: "dialog-scan", Title: l.ScanDeviceCode(), Open: func() bool { return true },
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				close()
			}
		},
		Children: []core.Node{
			core.Show{When: func() bool { return errorText.Get() != "" }, Then: func(cx *core.Scope) core.Node {
				return dynamicText(cx, errorText.Get, 13, true)
			}},
			camera, gallery, manual,
		},
	}, close)
}
