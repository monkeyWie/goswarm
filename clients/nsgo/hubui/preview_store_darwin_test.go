package hubui

import (
	"crypto/rand"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// Run this test on its own to make removal the process's first WebKit call.
func TestNativeForgetDeviceBeforeFirstPreview(t *testing.T) {
	if nsgotest.Target() == "" {
		t.Skip("requires native WebKit")
	}
	var scope *core.Scope
	app := startRenderedView(t, func(cx *core.Scope) core.Node {
		scope = cx
		return core.View{}
	})
	profile := previewProfile("fixture-" + rand.Text())
	var finished bool
	var result error
	app.Post(func() {
		deletePreviewStore(scope, profile, func(err error) {
			result, finished = err, true
		})
	})
	app.WaitUntil(8*time.Second, func() bool { return finished })
	if result != nil {
		t.Fatal(result)
	}
}
