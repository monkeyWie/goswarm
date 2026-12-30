//go:build windows || android || ios

package hubui

import "github.com/nsgo-dev/nsgo/core"

// The native input can keep focus while dragging or long-pressing a
// selection area. Release it so Ctrl+C and Ctrl+A reach the selected text.
func beginTextSelection(cx *core.Scope) { cx.DismissKeyboard() }
