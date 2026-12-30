//go:build darwin && !ios

package workspace

import (
	"os"
	"path/filepath"
	"strings"
)

// Check the recorded path before even resolving symlinks. Opening Git files
// in these folders can trigger a macOS Files and Folders consent prompt.
func protectedSessionPath(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	path = filepath.Clean(path)
	prefix := filepath.Clean(home) + "/"
	if len(path) <= len(prefix) || !strings.EqualFold(path[:len(prefix)], prefix) {
		return false
	}
	folder, _, _ := strings.Cut(path[len(prefix):], "/")
	return strings.EqualFold(folder, "Documents") || strings.EqualFold(folder, "Desktop") || strings.EqualFold(folder, "Downloads")
}
