//go:build !linux || android

package hubui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/nsgotest"
)

func composerUndoAction(_ *testing.T, app *nsgotest.App) func() {
	return func() { app.Key("mod+z") }
}
